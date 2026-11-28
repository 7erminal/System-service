package observability

import (
    "bufio"
    "context"
    "encoding/json"
    "log/slog"
    "net"
    "net/http"
    "os"
    "strconv"
    "runtime"
    "strings"
    "time"

    "system_service/trace"
    beego "github.com/beego/beego/v2/server/web"
    beecontext "github.com/beego/beego/v2/server/web/context"
)

type stateKey struct{}
type state struct { businessCode string; outcome string }

// BusinessError must be called at the point a legacy business error is built.
func BusinessError(ctx context.Context, code string) {
    if s, ok := ctx.Value(stateKey{}).(*state); ok { s.businessCode, s.outcome = code, "error" }
}

func initialize(ctx *beecontext.Context) {
    if trace.From(ctx.Request.Context()).RequestID != "" { return }
    // Multiple header values are ambiguous and are rejected rather than combined.
    get := func(name string) string { values := ctx.Request.Header.Values(name); if len(values) != 1 { return "" }; return trace.Sanitize(values[0]) }
    ids := trace.IDs{SessionID: get("X-Session-Id"), TraceID: get("X-Trace-Id"), RequestID: get("X-Request-Id")}
    if ids.RequestID == "" { ids.RequestID = trace.NewID() }
    if ids.TraceID == "" { ids.TraceID = ids.RequestID }
    requestCtx := context.WithValue(trace.With(ctx.Request.Context(), ids), stateKey{}, &state{outcome:"success"})
    ctx.Request = ctx.Request.WithContext(requestCtx)
    ctx.ResponseWriter.Header().Set("X-Request-Id", ids.RequestID)
    ctx.ResponseWriter.Header().Set("X-Trace-Id", ids.TraceID)
}

func BeforeRouter(ctx *beecontext.Context) { initialize(ctx) }

type responseCounter struct { http.ResponseWriter; status, bytes int }
func (w *responseCounter) WriteHeader(status int) { if w.status != 0 { return }; w.status = status; w.ResponseWriter.WriteHeader(status) }
func (w *responseCounter) Write(b []byte) (int, error) { if w.status == 0 { w.WriteHeader(http.StatusOK) }; n, err := w.ResponseWriter.Write(b); w.bytes += n; return n, err }
func (w *responseCounter) Flush() { if w.status == 0 { w.WriteHeader(http.StatusOK) }; if f, ok := w.ResponseWriter.(http.Flusher); ok { f.Flush() } }
func (w *responseCounter) Hijack() (net.Conn, *bufio.ReadWriter, error) { return http.NewResponseController(w.ResponseWriter).Hijack() }
func (w *responseCounter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Stack is a frame-only stack: panic values and stack arguments may contain secrets.
func stack() []string {
    pcs := make([]uintptr, 64); n := runtime.Callers(3, pcs); frames := runtime.CallersFrames(pcs[:n]); out := []string{}
    for { frame, more := frames.Next(); out = append(out, frame.Function); if !more { break } }; return out
}

func Chain(next beego.FilterFunc) beego.FilterFunc {
    return func(ctx *beecontext.Context) {
        start := time.Now()
        counter := &responseCounter{ResponseWriter: ctx.ResponseWriter.ResponseWriter}
        ctx.ResponseWriter.ResponseWriter = counter
        initialize(ctx)
        defer func() {
            if p := recover(); p != nil && p != beego.ErrAbort {
                trace.Logger(ctx.Request.Context()).Error("request panic", "stack", stack())
                BusinessError(ctx.Request.Context(), "internal_error")
                if counter.status == 0 && !ctx.ResponseWriter.Started {
                    ctx.ResponseWriter.Header().Del("Content-Length")
                    ctx.ResponseWriter.Header().Set("Content-Type", "application/json; charset=utf-8")
                    ctx.ResponseWriter.WriteHeader(http.StatusInternalServerError)
                    _ = json.NewEncoder(ctx.ResponseWriter).Encode(map[string]any{"error": map[string]string{"code":"internal_error", "message":"Internal server error", "request_id":trace.From(ctx.Request.Context()).RequestID}})
                }
            }
            route, _ := ctx.Input.GetData("RouterPattern").(string)
            if route == "" { route = "unmatched" }
            // Do not log concrete path parameters; templates cannot contain request data.
            path := route
            status := counter.status; if status == 0 { status = http.StatusOK }
            s, _ := ctx.Request.Context().Value(stateKey{}).(*state)
            outcome, code := "success", ""; if s != nil { outcome, code = s.outcome, s.businessCode }
            if status >= 400 && outcome == "success" { outcome = "error" }
            method := ctx.Request.Method
            switch method { case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS": default: method = "OTHER" }
            record := slog.NewRecord(time.Now(), slog.LevelInfo, "access", 0)
            record.Add("method", method, "path", path, "route", route, "status", status, "duration_ms", time.Since(start).Milliseconds(), "bytes", counter.bytes, "business_code", code, "outcome", outcome)
            // Access records must be emitted even when the configured diagnostic level is higher.
            _ = trace.Logger(ctx.Request.Context()).Handler().Handle(ctx.Request.Context(), record)
            ctx.ResponseWriter.ResponseWriter = counter.ResponseWriter
        }()
        next(ctx)
    }
}

// RespondError is for new errors; legacy controller response DTOs remain unchanged.
func RespondError(ctx *beecontext.Context, status int, code, message string) {
    BusinessError(ctx.Request.Context(), code)
    ctx.Output.SetStatus(status)
    _ = ctx.Output.JSON(map[string]any{"error":map[string]string{"code":code, "message":message, "request_id":trace.From(ctx.Request.Context()).RequestID}}, false, false)
}

// IsInternalHost requires an exact origin match; redirects must be checked separately.
func IsInternalHost(requestURL, allowed string) bool { return strings.EqualFold(requestURL, allowed) }

// LegacyCode is called while constructing a legacy DTO, not from its serialized body.
func LegacyCode(ctx context.Context, code int) int {
    if s, ok := ctx.Value(stateKey{}).(*state); ok {
        if code >= 400 { s.outcome = "error"; s.businessCode = strconv.Itoa(code) } else { s.outcome = "success"; s.businessCode = strconv.Itoa(code) }
    }
    return code
}

// PrepareLegacy adds an opt-in field without changing the default response.
// Non-object legacy bodies cannot accept an additional field without changing shape.
func PrepareLegacy(c *beego.Controller) {
    if !strings.EqualFold(os.Getenv("INCLUDE_REQUEST_ID_IN_LEGACY_BODY"), "true") { return }
    s, _ := c.Ctx.Request.Context().Value(stateKey{}).(*state)
    if s == nil || s.outcome != "error" { return }
    b, err := json.Marshal(c.Data["json"]); if err != nil { return }
    var obj map[string]json.RawMessage
    if json.Unmarshal(b, &obj) != nil || obj == nil { return }
    id, _ := json.Marshal(trace.From(c.Ctx.Request.Context()).RequestID)
    obj["trace_request_id"] = id
    c.Data["json"] = obj
}
