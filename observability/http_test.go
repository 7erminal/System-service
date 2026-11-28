package observability

import (
    "bytes"
    "encoding/json"
    "log/slog"
    "net/http"
    "net/http/httptest"
    "os"
    "path/filepath"
    "reflect"
    "strings"
    "testing"

    "system_service/trace"
    "system_service/structs/responses"
    beego "github.com/beego/beego/v2/server/web"
    beecontext "github.com/beego/beego/v2/server/web/context"
    "github.com/beego/beego/v2/server/web/filter/cors"
)

func runChain(t *testing.T, req *http.Request, handler beego.FilterFunc) (*httptest.ResponseRecorder, []map[string]any) {
    t.Helper()
    var logs bytes.Buffer
    old := slog.Default()
    slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
    defer slog.SetDefault(old)
    rec := httptest.NewRecorder()
    ctx := beecontext.NewContext(); ctx.Reset(rec, req)
    Chain(handler)(ctx)
    var lines []map[string]any
    for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
        if line == "" { continue }; var v map[string]any
        if err := json.Unmarshal([]byte(line), &v); err != nil { t.Fatal(err) }; lines = append(lines, v)
    }
    return rec, lines
}

func TestHeadersAndSafeAccess(t *testing.T) {
    for _, tc := range []struct{name, requestID, traceID, session string; valid bool}{
        {"valid", "request_123", "trace-123", "session_123", true},
        {"missing", "", "", "", false},
        {"short", "short", "tiny", "abc", false},
        {"injection", "evil\r\nheader", "bad space", "secret?query", false},
        {"long", strings.Repeat("a", 65), strings.Repeat("b", 65), "!invalid!", false},
    } {
        t.Run(tc.name, func(t *testing.T) {
            req := httptest.NewRequest("GET", "/private-user?token=secret-query", nil)
            req.Header.Set("X-Request-Id", tc.requestID); req.Header.Set("X-Trace-Id", tc.traceID); req.Header.Set("X-Session-Id", tc.session)
            req.Header.Set("Authorization", "Bearer secret-token")
            rec, logs := runChain(t, req, func(ctx *beecontext.Context) { ctx.Input.SetData("RouterPattern", "/v1/items/:id"); _, _ = ctx.ResponseWriter.Write([]byte("ok")) })
            id := rec.Header().Get("X-Request-Id"); tid := rec.Header().Get("X-Trace-Id")
            if trace.Sanitize(id) == "" || trace.Sanitize(tid) == "" { t.Fatal("missing valid response IDs") }
            if tc.valid && (id != tc.requestID || tid != tc.traceID) { t.Fatal("valid IDs changed") }
            if !tc.valid && (id == tc.requestID || tid != id) { t.Fatal("invalid IDs not replaced") }
            if len(logs) != 1 || logs[0]["msg"] != "access" { t.Fatalf("expected one access log: %v", logs) }
            b, _ := json.Marshal(logs); for _, secret := range []string{"secret-query", "secret-token", "private-user", "evil"} { if strings.Contains(string(b), secret) { t.Fatalf("unsafe log: %s", b) } }
        })
    }
}

func TestResponseAndPanic(t *testing.T) {
    for _, tc := range []struct{name string; handler beego.FilterFunc; status int; access int}{
        {"success", func(c *beecontext.Context) { c.ResponseWriter.WriteHeader(204) }, 204, 1},
        {"error", func(c *beecontext.Context) { RespondError(c, 400, "new_error", "Bad request") }, 400, 1},
        {"panic", func(c *beecontext.Context) { panic("secret panic") }, 500, 2},
        {"already written", func(c *beecontext.Context) { _, _ = c.ResponseWriter.Write([]byte("original")); panic("secret panic") }, 200, 2},
        {"early exit", func(c *beecontext.Context) { c.ResponseWriter.WriteHeader(403) }, 403, 1},
        {"unmatched", func(c *beecontext.Context) { c.ResponseWriter.WriteHeader(404) }, 404, 1},
        {"static", func(c *beecontext.Context) { _, _ = c.ResponseWriter.Write([]byte("static")) }, 200, 1},
    } {
        t.Run(tc.name, func(t *testing.T) {
            rec, logs := runChain(t, httptest.NewRequest("GET", "/secret-path?value=secret", nil), tc.handler)
            if rec.Code != tc.status || rec.Header().Get("X-Request-Id") == "" || rec.Header().Get("X-Trace-Id") == "" { t.Fatalf("unexpected response %d %v", rec.Code, rec.Header()) }
            if strings.Contains(rec.Body.String(), "secret panic") { t.Fatal("panic value leaked") }
            access := 0; for _, l := range logs { if l["msg"] == "access" { access++; if tc.name == "unmatched" && l["route"] != "unmatched" { t.Fatal(l) } } }
            if access != 1 || len(logs) != tc.access { t.Fatalf("unexpected logs %v", logs) }
            if tc.name == "panic" || tc.name == "error" { if !strings.Contains(rec.Body.String(), rec.Header().Get("X-Request-Id")) { t.Fatal("missing error request id") } }
            if tc.name == "already written" && rec.Body.String() != "original" { t.Fatal("changed written response") }
        })
    }
}

func TestPreflight(t *testing.T) {
    req := httptest.NewRequest("OPTIONS", "/v1/items", nil); req.Header.Set("Origin", "http://localhost:3000"); req.Header.Set("Access-Control-Request-Method", "POST")
    filter := cors.Allow(&cors.Options{AllowOrigins:[]string{"http://localhost:3000"}, AllowMethods:[]string{"POST"}})
    rec, lines := runChain(t, req, filter)
    if rec.Code != 200 || rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" || rec.Header().Get("X-Request-Id") == "" || len(lines) != 1 { t.Fatalf("preflight %d %v %v", rec.Code, rec.Header(), lines) }
}

func TestLegacyFields(t *testing.T) {
    for _, enabled := range []string{"false", "true"} {
        t.Run(enabled, func(t *testing.T) {
            t.Setenv("INCLUDE_REQUEST_ID_IN_LEGACY_BODY", enabled)
            rec, logs := runChain(t, httptest.NewRequest("GET", "/", nil), func(ctx *beecontext.Context) {
                c := &beego.Controller{Ctx:ctx, Data:map[interface{}]interface{}{}}
                c.Data["json"] = responses.StatusResponse{StatusCode: LegacyCode(ctx.Request.Context(), 608), StatusDesc: "legacy message", Result: nil}
                PrepareLegacy(c); _ = ctx.Output.JSON(c.Data["json"], false, false)
            })
            var body map[string]any; if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil { t.Fatal(err) }
            if body["StatusCode"] != float64(608) || body["StatusDesc"] != "legacy message" || body["Result"] != nil || rec.Code != 200 { t.Fatal(body) }
            if (body["trace_request_id"] != nil) != (enabled == "true") { t.Fatal(body) }
            if logs[0]["business_code"] != "608" || logs[0]["outcome"] != "error" { t.Fatal(logs) }
        })
    }
}

// Exercise the real Beego router as well as the isolated chain tests above.
func TestBeegoChainPreservesExistingResponses(t *testing.T) {
    staticDir := t.TempDir()
    if err := os.WriteFile(filepath.Join(staticDir, "asset.txt"), []byte("static asset"), 0600); err != nil { t.Fatal(err) }
    oldStatic := beego.BConfig.WebConfig.StaticDir
    beego.BConfig.WebConfig.StaticDir = map[string]string{"/test-assets":staticDir}
    defer func(){ beego.BConfig.WebConfig.StaticDir = oldStatic }()
    makeRouter := func(instrument bool) *beego.ControllerRegister {
        cfg := *beego.BConfig
        cfg.RunMode = "prod"; cfg.Log.AccessLogs = false; cfg.EnableErrorsRender = false; cfg.EnableErrorsShow = false
        cfg.RecoverFunc = func(_ *beecontext.Context, _ *beego.Config) { if p := recover(); p != nil { panic(p) } }
        r := beego.NewControllerRegisterWithCfg(&cfg)
        r.Get("/ok", func(c *beecontext.Context) { _ = c.Output.Body([]byte("ok")) })
        _ = r.InsertFilter("*", beego.BeforeRouter, cors.Allow(&cors.Options{AllowOrigins:[]string{"http://localhost:3000"}, AllowMethods:[]string{"POST"}}))
        _ = r.InsertFilter("/early", beego.BeforeRouter, func(c *beecontext.Context) { c.ResponseWriter.WriteHeader(403); _, _ = c.ResponseWriter.Write([]byte("early")) })
        if instrument { r.InsertFilterChain("*", Chain); _ = r.InsertFilter("*", beego.BeforeRouter, BeforeRouter) }
        r.Init(); return r
    }
    base, wrapped := makeRouter(false), makeRouter(true)
    for _, tc := range []struct{method, path string; preflight bool}{{"GET", "/not-found", false}, {"OPTIONS", "/ok", true}, {"GET", "/test-assets/asset.txt", false}, {"GET", "/early", false}, {"GET", "/ok", false}} {
        t.Run(tc.method+tc.path, func(t *testing.T) {
            request := func() *http.Request { r:=httptest.NewRequest(tc.method, tc.path, nil); if tc.preflight { r.Header.Set("Origin", "http://localhost:3000"); r.Header.Set("Access-Control-Request-Method", "POST") }; return r }
            a,b := httptest.NewRecorder(),httptest.NewRecorder()
            var out bytes.Buffer; old := slog.Default(); slog.SetDefault(slog.New(slog.NewJSONHandler(&out,nil))); defer slog.SetDefault(old)
            base.ServeHTTP(a, request()); wrapped.ServeHTTP(b, request())
            if b.Header().Get("X-Request-Id") == "" || b.Header().Get("X-Trace-Id") == "" { t.Fatal("missing response IDs") }
            b.Header().Del("X-Request-Id"); b.Header().Del("X-Trace-Id")
            if a.Code != b.Code || a.Body.String()!=b.Body.String() || !reflect.DeepEqual(a.Header(),b.Header()) { t.Fatalf("response changed: %d/%d %q/%q %v/%v",a.Code,b.Code,a.Body.String(),b.Body.String(),a.Header(),b.Header()) }
            lines := strings.Split(strings.TrimSpace(out.String()),"\n"); if len(lines)!=1 { t.Fatalf("expected one access line: %s",out.String()) }
            var line map[string]any; if json.Unmarshal([]byte(lines[0]), &line)!=nil || line["msg"]!="access" { t.Fatal(out.String()) }
            if tc.path == "/not-found" && line["route"] != "unmatched" { t.Fatal(line) }
        })
    }
}
