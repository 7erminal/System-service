package observability

import (
    "context"
    "log/slog"
    "os"
    "strings"

    "system_service/trace"
    "github.com/beego/beego/v2/core/logs"
)

type beegoAdapter struct{}
func (*beegoAdapter) Init(string) error { return nil }
func (*beegoAdapter) Destroy() {}
func (*beegoAdapter) Flush() {}
func (*beegoAdapter) WriteMsg(msg *logs.LogMsg) error {
    // Framework messages can contain URLs, request data, SQL or secrets. Do not relay them.
    level := slog.LevelInfo
    if msg.Level <= logs.LevelError { level = slog.LevelError } else if msg.Level >= logs.LevelDebug { level = slog.LevelDebug }
    trace.Logger(context.Background()).Log(context.Background(), level, "beego event")
    return nil
}
func ConfigureLogging() {
    var level slog.Level
    switch strings.ToLower(os.Getenv("LOG_LEVEL")) { case "debug": level=slog.LevelDebug; case "warn", "warning": level=slog.LevelWarn; case "error": level=slog.LevelError; default: level=slog.LevelInfo }
    slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level:level})))
    logs.Register("slog_json", func() logs.Logger { return &beegoAdapter{} })
    logs.Reset()
    _ = logs.SetLogger("slog_json")
}
