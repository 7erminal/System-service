// Package trace is a temporary compatibility shim until go-common/trace is available.
package trace

import (
    "context"
    "crypto/rand"
    "encoding/hex"
    "log/slog"
)

type IDs struct { SessionID, TraceID, RequestID string }
type contextKey struct{}

func Sanitize(s string) string {
    if len(s) < 8 || len(s) > 64 { return "" }
    for _, c := range s {
        if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') { return "" }
    }
    return s
}

func NewID() string {
    var b [16]byte
    if _, err := rand.Read(b[:]); err != nil { panic("secure random ID generation failed") }
    return hex.EncodeToString(b[:])
}

func With(ctx context.Context, ids IDs) context.Context { return context.WithValue(ctx, contextKey{}, ids) }
func From(ctx context.Context) IDs { ids, _ := ctx.Value(contextKey{}).(IDs); return ids }
func Logger(ctx context.Context) *slog.Logger {
    ids := From(ctx)
    return slog.Default().With("service", "system_service", "session_id", ids.SessionID, "trace_id", ids.TraceID, "request_id", ids.RequestID)
}
