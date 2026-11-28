package observability

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	beego "github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
	"github.com/msys/go-common/trace"
)

type initializedKey struct{}

// initialize is idempotent. The outer chain covers paths that Beego handles
// before BeforeRouter (static files, malformed methods, body-size rejection).
func initialize(c *beecontext.Context) {
	if c.Request.Context().Value(initializedKey{}) != nil {
		return
	}
	header := func(name string) string {
		values := c.Request.Header.Values(name)
		if len(values) != 1 {
			return ""
		}
		return trace.SanitizeHeader(name, values[0])
	}
	ids := trace.IDs{
		SessionID: header(trace.HeaderSessionID),
		TraceID:   header(trace.HeaderTraceID),
		RequestID: header(trace.HeaderRequestID),
	}
	if ids.RequestID == "" {
		ids.RequestID = trace.NewID()
	}
	if ids.TraceID == "" {
		ids.TraceID = ids.RequestID
	}
	ctx := context.WithValue(trace.WithIDs(c.Request.Context(), ids), initializedKey{}, true)
	c.Request = c.Request.WithContext(ctx)
	c.ResponseWriter.Header().Set(trace.HeaderRequestID, ids.RequestID)
	c.ResponseWriter.Header().Set(trace.HeaderTraceID, ids.TraceID)
}

// Install must run before CORS/other filters, and before the router's Init.
// Legacy response rendering and framework error handlers are left untouched.
func Install(cfg *beego.Config, handlers *beego.ControllerRegister) {
	cfg.Log.AccessLogs = false
	cfg.RecoverPanic = true
	cfg.RecoverFunc = Recover
	handlers.InsertFilter("/*", beego.BeforeRouter, initialize)
	handlers.InsertFilterChain("/*", lifecycle)
}

func lifecycle(next beego.FilterFunc) beego.FilterFunc {
	return func(c *beecontext.Context) {
		initialize(c)
		start := time.Now()
		w := &responseWriter{ResponseWriter: c.ResponseWriter.ResponseWriter}
		c.ResponseWriter.ResponseWriter = w
		defer func() {
			// Covers panics in filters outside Beego's own recovery boundary too.
			if recovered := recover(); recovered != nil {
				handlePanic(c, recovered)
			}
			route, _ := c.Input.GetData("RouterPattern").(string)
			status := w.status
			if status == 0 {
				status = http.StatusOK
			}
			trace.AccessLog(c.Request.Context(), trace.AccessRecord{
				Service: Service, Method: safeMethod(c.Request.Method),
				Path: safePath(c.Request.URL.Path, route), MatchedRoute: route,
				Status: status, Duration: time.Since(start), Bytes: w.bytes,
				Panic: w.panicked,
			})
		}()
		next(c)
	}
}

// Recover is called directly as Beego's deferred recovery hook; recover must
// remain in this function, not in a nested helper. ErrAbort is normal Beego flow.
func Recover(c *beecontext.Context, cfg *beego.Config) {
	if recovered := recover(); recovered != nil {
		// Beego Abort("404"), etc. panic with a registered error code. Keep
		// their existing renderer byte-for-byte, not the new panic envelope.
		if code, ok := recovered.(string); ok && cfg.EnableErrorsShow {
			if _, registered := beego.ErrorMaps[code]; registered {
				if status, err := strconv.ParseUint(code, 10, 64); err == nil && int(status) == c.Output.Status {
					beego.Exception(status, c)
					return
				}
			}
		}
		handlePanic(c, recovered)
	}
}

func handlePanic(c *beecontext.Context, recovered interface{}) {
	if recovered == beego.ErrAbort {
		return
	}
	w, _ := c.ResponseWriter.ResponseWriter.(*responseWriter)
	if w != nil {
		w.panicked = true
	}
	// Do not format recovered: even Error()/String() may leak secrets or panic.
	// runtime/debug.Stack includes argument values; only log function/file/line.
	pcs := make([]uintptr, 48)
	n := runtime.Callers(2, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	var stack strings.Builder
	for {
		frame, more := frames.Next()
		fmt.Fprintf(&stack, "%s %s:%d\n", frame.Function, frame.File, frame.Line)
		if !more {
			break
		}
	}
	Logger(c.Request.Context()).Error("panic recovered", "stack", stack.String(),
		"response_committed", c.ResponseWriter.Started || (w != nil && w.status != 0))
	if c.ResponseWriter.Started || (w != nil && w.status != 0) {
		return // cannot rewrite an already committed response
	}
	RespondError(c, http.StatusInternalServerError, "internal_error", "Internal server error")
}

// RespondError is exclusively for panics and brand-new error paths. Never wrap,
// re-marshal, or add fields to a legacy response (including framework errors).
func RespondError(c *beecontext.Context, status int, code, message string) {
	c.Output.Header("Content-Type", "application/json; charset=utf-8")
	c.Output.SetStatus(status)
	c.ResponseWriter.WriteHeader(status)
	_ = json.NewEncoder(c.ResponseWriter).Encode(trace.StandardError(code, message,
		trace.FromContext(c.Request.Context()).RequestID))
}

func safeMethod(method string) string {
	switch method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE":
		return method
	default:
		return "OTHER"
	}
}

// Paths can themselves contain PII. Preserve only registered static segments
// and numeric IDs; mask other parameters. Unknown paths are never logged raw.
func safePath(path, route string) string {
	if route == "" {
		return "/_unmatched"
	}
	parts, pattern := strings.Split(path, "/"), strings.Split(route, "/")
	if len(parts) != len(pattern) {
		return route
	}
	for i, p := range pattern {
		if strings.ContainsAny(p, ":*?(") {
			if len(parts[i]) == 0 || len(parts[i]) > 20 || strings.Trim(parts[i], "0123456789") != "" {
				parts[i] = ":redacted"
			}
		} else {
			parts[i] = p
		}
	}
	return strings.Join(parts, "/")
}

type responseWriter struct {
	http.ResponseWriter
	status   int
	bytes    int
	panicked bool
}

func (w *responseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	// Informational headers do not commit the final response.
	if status >= 100 && status < 200 && status != http.StatusSwitchingProtocols {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func (w *responseWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += n
	return n, err
}
func (w *responseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *responseWriter) Flush() {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
func (w *responseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, errors.New("hijacking not supported")
}
func (w *responseWriter) Push(target string, opts *http.PushOptions) error {
	if p, ok := w.ResponseWriter.(http.Pusher); ok {
		return p.Push(target, opts)
	}
	return http.ErrNotSupported
}
func (w *responseWriter) CloseNotify() <-chan bool {
	if c, ok := w.ResponseWriter.(http.CloseNotifier); ok {
		return c.CloseNotify()
	}
	return nil
}
