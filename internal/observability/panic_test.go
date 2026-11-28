package observability

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
	"github.com/msys/go-common/trace"
)

type dangerousPanic struct{}

func (dangerousPanic) String() string { panic("STRINGER_SECRET") }

func TestPanicValuesNeverFormatted(t *testing.T) {
	for name, action := range map[string]func(){
		"nil":      func() { panic(nil) },
		"stringer": func() { panic(dangerousPanic{}) },
		"map":      func() { panic(map[string]string{"SECRET": "VALUE_SECRET"}) },
		"slice":    func() { panic([]string{"SLICE_SECRET"}) },
	} {
		t.Run(name, func(t *testing.T) {
			out := capture(t, "error")
			h := router(t, func(h *beego.ControllerRegister) { h.Get("/bad", func(c *beecontext.Context) { action() }) })
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/bad", nil))
			if w.Code != 500 {
				t.Errorf("status=%d", w.Code)
			}
			var body trace.ErrorBody
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Error.RequestID != w.Header().Get(trace.HeaderRequestID) {
				t.Error("panic ID mismatch")
			}
			oneAccess(t, out, w)
			if strings.Contains(out.String(), "SECRET") || strings.Contains(w.Body.String(), "SECRET") {
				t.Error("panic value leaked")
			}
		})
	}
}

func TestStaticAndBeforeStaticResponses(t *testing.T) {
	oldStatic := beego.BConfig.WebConfig.StaticDir
	t.Cleanup(func() { beego.BConfig.WebConfig.StaticDir = oldStatic })
	for _, early := range []bool{false, true} {
		out := capture(t, "error")
		cfg := *beego.BConfig
		cfg.RunMode = "prod"
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "asset.txt"), []byte("asset"), 0600); err != nil {
			t.Fatal(err)
		}
		cfg.WebConfig.StaticDir = map[string]string{"/assets": dir}
		beego.BConfig.WebConfig.StaticDir = cfg.WebConfig.StaticDir
		h := beego.NewControllerRegisterWithCfg(&cfg)
		Install(&cfg, h)
		path := "/assets/asset.txt"
		if early {
			path = "/early-static"
			h.InsertFilter("/early-static", beego.BeforeStatic, func(c *beecontext.Context) { c.ResponseWriter.WriteHeader(418); c.WriteString("early") })
		}
		h.Init()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		oneAccess(t, out, w)
		if !trace.IsValidID(w.Header().Get(trace.HeaderRequestID)) {
			t.Error("static/early response lacks ID")
		}
		if early && w.Code != 418 {
			t.Errorf("early status=%d", w.Code)
		}
		if !early && (w.Code != 200 || w.Body.String() != "asset") {
			t.Errorf("static response changed: status=%d", w.Code)
		}
	}
}

func TestNewErrorEnvelope(t *testing.T) {
	out := capture(t, "error")
	h := router(t, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/new-error", nil))
	var body trace.ErrorBody
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != 503 || body.Error.Code != "unavailable" || body.Error.Message != "Unavailable" || body.Error.RequestID != w.Header().Get(trace.HeaderRequestID) {
		t.Error("new error contract mismatch")
	}
	oneAccess(t, out, w)
}

func TestHeaderIDsAreUniqueWhenMissing(t *testing.T) {
	out := capture(t, "error")
	h := router(t, nil)
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		out.Reset()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/ok/1", nil))
		id := w.Header().Get(trace.HeaderRequestID)
		if seen[id] {
			t.Error("missing IDs reused")
		}
		seen[id] = true
		oneAccess(t, out, w)
	}
}

func TestFlushIsACommittedResponse(t *testing.T) {
	out := capture(t, "error")
	h := router(t, func(h *beego.ControllerRegister) {
		h.Get("/flush", func(c *beecontext.Context) { c.ResponseWriter.Flush(); panic("FLUSH_SECRET") })
	})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/flush", nil))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), nil) {
		t.Error("flushed response rewritten")
	}
	if oneAccess(t, out, w)["panic"] != true {
		t.Error("flush panic lost")
	}
}
