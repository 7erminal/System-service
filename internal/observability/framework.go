package observability

import (
	"context"
	"log"

	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/core/logs"
	beego "github.com/beego/beego/v2/server/web"
)

const frameworkAdapter = "safe_json"

func init() {
	logs.Register(frameworkAdapter, func() logs.Logger { return &frameworkLogger{} })
}

// Framework logs have no request context. Never bridge raw formatted messages:
// Beego/driver errors may contain SQL values, URLs, headers, or credentials.
// Application failures are separately logged at their context-aware call sites.
func ConfigureFramework() {
	logs.Reset()
	_ = logs.SetLogger(frameworkAdapter)
	logs.SetLevel(logs.LevelWarning) // also drops Beego's dev-mode debug access line
	beego.BConfig.Log.Outputs = map[string]string{frameworkAdapter: ""}
	orm.Debug = false
	orm.DebugLog.SetOutput(safeLegacyWriter{})
	log.SetOutput(safeLegacyWriter{})
	log.SetFlags(0)
}

type frameworkLogger struct{}

func (*frameworkLogger) Init(string) error              { return nil }
func (*frameworkLogger) Destroy()                       {}
func (*frameworkLogger) Flush()                         {}
func (*frameworkLogger) SetFormatter(logs.LogFormatter) {}
func (*frameworkLogger) WriteMsg(msg *logs.LogMsg) error {
	if msg.Level <= logs.LevelError {
		Logger(context.Background()).Error("framework event", "framework_level", msg.Level)
	} else if msg.Level == logs.LevelWarning {
		Logger(context.Background()).Warn("framework event", "framework_level", msg.Level)
	}
	return nil
}

type safeLegacyWriter struct{}

func (safeLegacyWriter) Write(p []byte) (int, error) {
	Logger(context.Background()).Warn("standard library event")
	return len(p), nil
}

// DriverLogger implements the MySQL driver's logger without leaking its arguments.
type DriverLogger struct{}

func (DriverLogger) Print(...interface{}) {
	Logger(context.Background()).Error("database driver event")
}
