package test

import (
	"bytes"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"

	"system_service/internal/observability"
	_ "system_service/routers"

	beego "github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
	"github.com/msys/go-common/trace"
)

// Real routed validation errors need no database. Capture their pre-integration
// bytes first, then prove tracing leaves status and body exactly untouched.
// This replaces the generated /v1/object smoke test: that route is not registered.
func TestLegacyBodiesByteForByte(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root, _ := filepath.Abs(filepath.Join(filepath.Dir(file), ".."))
	beego.TestBeegoInit(root)
	var logs bytes.Buffer
	observability.Configure(&logs, "error")
	observability.ConfigureFramework()
	h := beego.BeeApp.Handlers
	for path, body := range map[string]string{
		"/legacy-object": "{\n  \"StatusCode\": 608, \"StatusDesc\": \"unchanged\"\n}",
		"/legacy-string": `"legacy error text"`,
		"/legacy-empty":  `{}`,
	} {
		body := body
		h.Get(path, func(c *beecontext.Context) { c.ResponseWriter.WriteHeader(301); c.WriteString(body) })
	}
	h.Add("/legacy-abort", &abortController{})
	paths := []string{
		"/v1/branches?query=malformed", "/v1/countries?query=malformed", "/v1/currencies?query=malformed",
		"/v1/roles-and-permissions?query=malformed", "/framework-missing",
		"/legacy-object", "/legacy-string", "/legacy-empty", "/legacy-abort",
	}
	type result struct {
		status int
		body   []byte
	}
	before := map[string]result{}
	for _, path := range paths {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		before[path] = result{w.Code, append([]byte(nil), w.Body.Bytes()...)}
	}
	observability.Install(beego.BConfig, h)
	h.Init()
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			if w.Code != before[path].status || !bytes.Equal(w.Body.Bytes(), before[path].body) {
				t.Errorf("legacy response changed for %s", path)
			}
			if !trace.IsValidID(w.Header().Get(trace.HeaderRequestID)) || !trace.IsValidID(w.Header().Get(trace.HeaderTraceID)) {
				t.Error("missing tracing response headers")
			}
		})
	}
}

type abortController struct{ beego.Controller }

func (c *abortController) Get() { c.Abort("404") }
