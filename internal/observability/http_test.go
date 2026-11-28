package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/beego/beego/v2/core/logs"
	beego "github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
	"github.com/beego/beego/v2/server/web/filter/cors"
	"github.com/msys/go-common/trace"
)

func capture(t *testing.T, level string) *bytes.Buffer {
	t.Helper()
	previous := slog.Default()
	var out bytes.Buffer
	Configure(&out, level)
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &out
}

func router(t *testing.T, extra func(*beego.ControllerRegister)) *beego.ControllerRegister {
	t.Helper()
	ConfigureFramework()
	cfg := *beego.BConfig
	cfg.RunMode = "dev" // exercise the development duplicate access-log path
	h := beego.NewControllerRegisterWithCfg(&cfg)
	Install(&cfg, h)
	h.Get("/ok/:id", func(c *beecontext.Context) {
		Logger(c.Request.Context()).Info("application event")
		c.WriteString("ok")
	})
	h.Get("/panic", func(c *beecontext.Context) { panic("PANIC_SECRET") })
	h.Get("/partial", func(c *beecontext.Context) { c.WriteString("partial"); panic("PANIC_SECRET") })
	h.Get("/abort", func(c *beecontext.Context) { panic(beego.ErrAbort) })
	h.Get("/new-error", func(c *beecontext.Context) { RespondError(c, 503, "unavailable", "Unavailable") })
	if extra != nil {
		extra(h)
	}
	h.Init()
	return h
}

func records(t *testing.T, out *bytes.Buffer) []map[string]interface{} {
	t.Helper()
	var result []map[string]interface{}
	d := json.NewDecoder(bytes.NewReader(out.Bytes()))
	for {
		var entry map[string]interface{}
		if err := d.Decode(&entry); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"service", "session_id", "trace_id", "request_id"} {
			if _, exists := entry[key]; !exists {
				t.Errorf("log lacks %s", key)
			}
		}
		if entry["service"] != Service {
			t.Errorf("wrong service: %v", entry)
		}
		result = append(result, entry)
	}
	return result
}

func oneAccess(t *testing.T, out *bytes.Buffer, w *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var found []map[string]interface{}
	for _, entry := range records(t, out) {
		if entry["msg"] == "access" {
			found = append(found, entry)
		}
	}
	if len(found) != 1 {
		t.Fatalf("got %d access events, want 1: %s", len(found), out.String())
	}
	entry := found[0]
	if entry["request_id"] != w.Header().Get(trace.HeaderRequestID) {
		t.Error("access request ID differs from header")
	}
	if entry["trace_id"] != w.Header().Get(trace.HeaderTraceID) {
		t.Error("access trace ID differs from header")
	}
	if entry["status"] != float64(w.Code) {
		t.Errorf("status = %v, response = %d", entry["status"], w.Code)
	}
	if entry["bytes"] != float64(w.Body.Len()) {
		t.Errorf("bytes = %v, body = %d", entry["bytes"], w.Body.Len())
	}
	if _, ok := entry["duration_ms"]; !ok {
		t.Error("missing duration")
	}
	return entry
}

func TestHeaderResolution(t *testing.T) {
	cases := []struct {
		name, request, traceID, session string
		duplicate                       bool
	}{
		{name: "valid", request: "request_1234", traceID: "trace_12345", session: "session_123"},
		{name: "missing"},
		{name: "valid_trace_without_request", traceID: "trace_12345", session: "session_123"},
		{name: "invalid_trace_with_request", request: "request_1234", traceID: "TRACE_SECRET!"},
		{name: "comma_joined", request: "request_1234,other_1234", traceID: "TRACE_SECRET!"},
		{name: "short", request: "short", traceID: "short", session: "short"},
		{name: "long", request: strings.Repeat("a", 65), traceID: strings.Repeat("b", 65), session: strings.Repeat("c", 65)},
		{name: "injection", request: "SECRET\r\nInjected: true", traceID: "SECRET\x00bad", session: "SECRET\tbad"},
		{name: "unicode", request: "unicode_é", traceID: " spaces_123 ", session: "../SECRET"},
		{name: "duplicates", request: "request_1234", traceID: "trace_12345", session: "session_123", duplicate: true},
		{name: "boundary8", request: "12345678", traceID: "12345678", session: "12345678"},
		{name: "boundary64", request: strings.Repeat("a", 64), traceID: strings.Repeat("b", 64), session: strings.Repeat("c", 64)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := capture(t, "debug")
			h := router(t, nil)
			r := httptest.NewRequest("GET", "/ok/123?token=QUERY_SECRET", nil)
			r.Header.Set(trace.HeaderRequestID, tc.request)
			r.Header.Set(trace.HeaderTraceID, tc.traceID)
			r.Header.Set(trace.HeaderSessionID, tc.session)
			if tc.duplicate {
				for _, key := range []string{trace.HeaderRequestID, trace.HeaderTraceID, trace.HeaderSessionID} {
					r.Header.Add(key, "another_1234")
				}
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			reqID, traceID := w.Header().Get(trace.HeaderRequestID), w.Header().Get(trace.HeaderTraceID)
			if !trace.IsValidID(reqID) || !trace.IsValidID(traceID) {
				t.Fatal("invalid response trace headers")
			}
			if trace.IsValidID(tc.request) && !tc.duplicate && reqID != tc.request {
				t.Error("request ID replaced")
			}
			if (!trace.IsValidID(tc.traceID) || tc.duplicate) && traceID != reqID {
				t.Error("missing trace fallback")
			}
			if trace.IsValidID(tc.traceID) && !tc.duplicate && traceID != tc.traceID {
				t.Error("trace ID replaced")
			}
			access := oneAccess(t, out, w)
			wantSession := trace.SanitizeHeader(trace.HeaderSessionID, tc.session)
			if tc.duplicate {
				wantSession = ""
			}
			if access["session_id"] != wantSession {
				t.Error("invalid session resolution")
			}
			if access["path"] != "/ok/123" || access["matched_route"] != "/ok/:id" {
				t.Errorf("wrong route/path: %v", access)
			}
			if strings.Contains(out.String(), "SECRET") {
				t.Fatal("secret leaked")
			}
		})
	}
}

func TestLifecycleSuccessEarlyErrorAndPanic(t *testing.T) {
	for _, path := range []string{"/ok/42", "/panic", "/partial", "/abort", "/early", "/new-error", "/missing/PII_SECRET"} {
		t.Run(path, func(t *testing.T) {
			out := capture(t, "error") // access is mandatory at every configured level
			h := router(t, func(h *beego.ControllerRegister) {
				h.InsertFilter("/early", beego.BeforeRouter, func(c *beecontext.Context) {
					c.ResponseWriter.WriteHeader(202)
					c.WriteString("early")
				})
			})
			r := httptest.NewRequest("GET", path+"?secret=QUERY_SECRET", strings.NewReader("BODY_SECRET"))
			r.Header.Set("Authorization", "Bearer AUTH_SECRET")
			r.Header.Set("Cookie", "COOKIE_SECRET")
			r.Header.Set("User-Agent", "USER_AGENT_SECRET")
			r.Header.Set(trace.HeaderRequestID, "request_1234")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Header().Get(trace.HeaderRequestID) != "request_1234" || w.Header().Get(trace.HeaderTraceID) != "request_1234" {
				t.Error("missing response IDs")
			}
			entry := oneAccess(t, out, w)
			if path == "/panic" {
				var body trace.ErrorBody
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if w.Code != 500 || body.Error.Code != "internal_error" || body.Error.RequestID != "request_1234" {
					t.Errorf("bad panic body: %s", w.Body.String())
				}
				if entry["panic"] != true || !strings.Contains(out.String(), "stack") {
					t.Error("panic not logged")
				}
				if strings.Contains(w.Body.String(), "stack") || strings.Contains(w.Body.String(), "SECRET") {
					t.Error("panic detail sent to client")
				}
			}
			if path == "/partial" && (w.Body.String() != "partial" || w.Code != 200 || entry["panic"] != true) {
				t.Error("committed response was rewritten")
			}
			if path == "/abort" && entry["panic"] != false {
				t.Error("ErrAbort treated as crash")
			}
			if strings.Contains(out.String(), "SECRET") {
				t.Fatal("sensitive request data leaked")
			}
		})
	}
}

func TestPreRouterPaths(t *testing.T) {
	for _, method := range []string{"OPTIONS", "BAD_SECRET_METHOD"} {
		t.Run(method, func(t *testing.T) {
			out := capture(t, "error")
			h := router(t, func(h *beego.ControllerRegister) {
				h.InsertFilter("/*", beego.BeforeRouter, cors.Allow(&cors.Options{AllowOrigins: []string{"*"}, AllowMethods: []string{"GET"}}))
			})
			r := httptest.NewRequest(method, "/ok/1", nil)
			r.Header.Set("Origin", "https://example.test")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			oneAccess(t, out, w)
			if !trace.IsValidID(w.Header().Get(trace.HeaderRequestID)) {
				t.Error("early response lacks ID")
			}
			if strings.Contains(out.String(), "SECRET") {
				t.Error("invalid method logged raw")
			}
		})
	}
}

func TestContexts(t *testing.T) {
	parent, stop := context.WithCancel(trace.WithIDs(context.Background(), trace.IDs{RequestID: "request_1234"}))
	stop()
	read, readCancel := ReadContext(parent)
	defer readCancel()
	write, writeCancel := WriteContext(parent)
	defer writeCancel()
	if read.Err() != context.Canceled {
		t.Error("read lost cancellation")
	}
	if write.Err() != nil {
		t.Error("write inherited cancellation")
	}
	if trace.FromContext(write).RequestID != "request_1234" {
		t.Error("write lost trace")
	}
	deadline, ok := write.Deadline()
	if !ok || time.Until(deadline) > 10*time.Second || time.Until(deadline) <= 0 {
		t.Error("write not bounded")
	}
	writeCancel()
	if write.Err() != context.Canceled {
		t.Error("write cancel ineffective")
	}
}

// A synchronized capture proves concurrent requests cannot exchange IDs. No
// global logger is installed/changed while the goroutines are running.
type lockedBuffer struct {
	sync.Mutex
	bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.Lock()
	defer b.Unlock()
	return b.Buffer.Write(p)
}
func TestConcurrentIsolation(t *testing.T) {
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	var out lockedBuffer
	Configure(&out, "info")
	h := router(t, nil)
	var wg sync.WaitGroup
	for _, id := range []string{"request_1111", "request_2222", "request_3333"} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			r := httptest.NewRequest("GET", "/ok/123", nil)
			r.Header.Set(trace.HeaderRequestID, id)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Header().Get(trace.HeaderRequestID) != id {
				t.Error("cross-request ID leak")
			}
		}(id)
	}
	wg.Wait()
	counts := map[string]int{}
	for _, entry := range records(t, &out.Buffer) {
		if entry["msg"] == "access" {
			counts[entry["request_id"].(string)]++
		}
	}
	for _, id := range []string{"request_1111", "request_2222", "request_3333"} {
		if counts[id] != 1 {
			t.Errorf("%s: %d accesses", id, counts[id])
		}
	}
}

func TestFrameworkMessagesNeverExposeArguments(t *testing.T) {
	out := capture(t, "debug")
	_ = (&frameworkLogger{}).WriteMsg(&logs.LogMsg{Level: logs.LevelError, Msg: "DSN_SECRET", Args: []interface{}{"BODY_SECRET"}})
	_ = (&frameworkLogger{}).WriteMsg(&logs.LogMsg{Level: logs.LevelDebug, Msg: "duplicate access"})
	DriverLogger{}.Print("CREDENTIAL_SECRET")
	if _, err := (safeLegacyWriter{}).Write([]byte("URL_SECRET")); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "SECRET") || strings.Contains(out.String(), "duplicate access") {
		t.Fatal("unsafe framework bridge")
	}
	if len(records(t, out)) != 3 {
		t.Fatal("wrong bridge event count")
	}
}
