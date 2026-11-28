// Package observability integrates the immutable gateway trace primitives with this service.
// It deliberately does not implement a second trace package.
package observability

import (
	"context"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/msys/go-common/trace"
)

const Service = "system_service"

func Logger(ctx context.Context) *slog.Logger { return trace.Logger(ctx, Service) }

// Reads remain cancellable by the caller. Each mutation gets a fresh, bounded
// lifetime, retaining trace values but not the caller's cancellation/deadline.
// No background context is substituted for an incoming request context.
func ReadContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 5*time.Second)
}

func WriteContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
}

// levelHandler keeps access events unconditional, even at LOG_LEVEL=error.
// All other application events respect the configured minimum level.
type levelHandler struct {
	slog.Handler
	minimum slog.Level
}

func (h levelHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h levelHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Message != "access" && r.Level < h.minimum {
		return nil
	}
	return h.Handler.Handle(ctx, r)
}
func (h levelHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return levelHandler{h.Handler.WithAttrs(attrs), h.minimum}
}
func (h levelHandler) WithGroup(name string) slog.Handler {
	return levelHandler{h.Handler.WithGroup(name), h.minimum}
}

// Configure writes JSON to stdout only. The writer argument is a test seam;
// production always calls ConfigureStdout.
func Configure(w io.Writer, level string) {
	var minimum slog.Level
	if minimum.UnmarshalText([]byte(level)) != nil {
		minimum = slog.LevelInfo
	}
	slog.SetDefault(slog.New(levelHandler{
		Handler: slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug}),
		minimum: minimum,
	}))
}

func ConfigureStdout(level string) { Configure(os.Stdout, level) }
