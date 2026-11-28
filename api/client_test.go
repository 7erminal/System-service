package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/msys/go-common/trace"
)

var testIDs = trace.IDs{RequestID: "request_1234", TraceID: "trace_12345", SessionID: "session_123"}

func authority(raw string) string { u, _ := url.Parse(raw); return u.Host }

func TestSendRequestForwardingAndRedirects(t *testing.T) {
	type observed struct {
		path string
		ids  trace.IDs
	}
	seen := make(chan observed, 8)
	var externalURL string
	handler := func(w http.ResponseWriter, r *http.Request) {
		seen <- observed{r.URL.Path, trace.IDs{RequestID: r.Header.Get(trace.HeaderRequestID), TraceID: r.Header.Get(trace.HeaderTraceID), SessionID: r.Header.Get(trace.HeaderSessionID)}}
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, externalURL+"/external", 302)
			return
		}
		if r.URL.Path == "/same-host" {
			http.Redirect(w, r, "/final", 302)
			return
		}
		w.Write([]byte("ok"))
	}
	external := httptest.NewServer(http.HandlerFunc(handler))
	defer external.Close()
	externalURL = external.URL
	internal := httptest.NewServer(http.HandlerFunc(handler))
	defer internal.Close()
	t.Setenv("TRACE_INTERNAL_HOSTS", authority(internal.URL))
	ctx := trace.WithIDs(context.Background(), testIDs)
	for _, path := range []string{"/normal", "/same-host", "/redirect"} {
		req := NewRequest(internal.URL, path, GET)
		// Attempt to override trace values via arbitrary outbound headers.
		req.HeaderField[trace.HeaderRequestID] = "OVERRIDE_SECRET"
		res, err := (&Client{Request: req, Type_: "params"}).SendRequest(ctx)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
	}
	for i := 0; i < 5; i++ {
		o := <-seen
		if o.path == "/external" {
			if o.ids != (trace.IDs{}) {
				t.Errorf("IDs leaked to external destination: %v", o.ids)
			}
		} else if o.ids != testIDs {
			t.Errorf("IDs not retained: %v", o)
		}
	}
}

func TestSendRequestNoIDsNeverGenerates(t *testing.T) {
	seen := make(chan trace.IDs, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- trace.IDs{RequestID: r.Header.Get(trace.HeaderRequestID), TraceID: r.Header.Get(trace.HeaderTraceID), SessionID: r.Header.Get(trace.HeaderSessionID)}
	}))
	defer server.Close()
	t.Setenv("TRACE_INTERNAL_HOSTS", authority(server.URL))
	req := NewRequest(server.URL, "/", GET)
	req.HeaderField[trace.HeaderRequestID] = "arbitrary_123"
	res, err := (&Client{Request: req}).SendRequest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := <-seen; got != (trace.IDs{}) {
		t.Errorf("generated/copied IDs without context: %v", got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAllowlistIsExactAndFailClosed(t *testing.T) {
	for _, tc := range []struct {
		target string
		allow  bool
	}{
		{"http://internal.test:8083/", true},
		{"http://INTERNAL.TEST:8083/", true},
		{"http://internal.test/", false},
		{"http://internal.test:8084/", false},
		{"http://internal.test.attacker.test:8083/", false},
		{"http://internal.test.:8083/", false},
		{"http://user:pass@internal.test:8083/", false},
		{"http://external.test/", false},
	} {
		t.Run(tc.target, func(t *testing.T) {
			t.Setenv("TRACE_INTERNAL_HOSTS", "internal.test:8083")
			transport := forwardingTransport{hosts: internalHosts(), base: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if got := r.Header.Get(trace.HeaderRequestID); (got == testIDs.RequestID) != tc.allow {
					t.Errorf("forwarding = %q; allowed=%v", got, tc.allow)
				}
				if !tc.allow && (r.Header.Get(trace.HeaderTraceID) != "" || r.Header.Get(trace.HeaderSessionID) != "") {
					t.Error("other IDs leaked")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
			})}
			r, _ := http.NewRequestWithContext(trace.WithIDs(context.Background(), testIDs), "GET", tc.target, nil)
			trace.ApplyToHeader(r.Header, testIDs)
			res, err := transport.RoundTrip(r)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
		})
	}
	t.Setenv("TRACE_INTERNAL_HOSTS", "")
	if len(internalHosts()) != 0 {
		t.Error("empty allowlist must not default to trusted")
	}
}

func TestOutboundCancellationAndWriteDetachment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer server.Close()
	t.Setenv("TRACE_INTERNAL_HOSTS", authority(server.URL))
	ctx, cancel := context.WithCancel(trace.WithIDs(context.Background(), testIDs))
	cancel()
	_, err := (&Client{Request: NewRequest(server.URL, "/", GET)}).SendRequest(ctx)
	if err == nil {
		t.Error("read ignored cancellation")
	}
	res, err := (&Client{Request: NewRequest(server.URL, "/", POST)}).SendRequest(ctx)
	if err != nil {
		t.Fatal("write inherited cancellation:", err)
	}
	res.Body.Close()
}

func TestTimeoutCoversBodyAndCloseCancels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	res, err := (&Client{Request: NewRequest(server.URL, "/", GET)}).SendRequest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.ReadAll(res.Body)
	res.Body.Close()
	if err == nil {
		t.Error("body read outlived deadline")
	}
}

func TestRequestEncodingUnchanged(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Query().Get("a") != "a b" {
			t.Error("query encoding changed")
		}
		if r.Method == "POST" {
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), `"a":"a b"`) {
				t.Errorf("body encoding changed: %s", b)
			}
		}
	}))
	defer server.Close()
	for _, method := range []RequestMethod{GET, POST} {
		req := NewRequest(server.URL, "/", method)
		req.Params["a"] = "a b"
		kind := "params"
		if method == POST {
			kind = "body"
		}
		res, err := (&Client{Request: req, Type_: kind}).SendRequest(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
}
