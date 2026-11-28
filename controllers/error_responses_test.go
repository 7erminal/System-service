package controllers

import (
    "context"
    "database/sql"
    "database/sql/driver"
    "errors"
    "encoding/json"
    "net/http/httptest"
    "strings"
    "sync"
    "testing"

    "github.com/beego/beego/v2/client/orm"

    beecontext "github.com/beego/beego/v2/server/web/context"
)

// These failures do not require a database and exercise the actual controller
// serializers, including the legacy HTTP-200/business-code distinction.
func TestMalformedBodyReturnsGenericLegacyMessage(t *testing.T) {
    t.Setenv("INCLUDE_REQUEST_ID_IN_LEGACY_BODY", "false")
    for _, tc := range []struct {
        name string
        body string
        run func(*beecontext.Context)
        resultField string
    }{
        {"service post", `{"ServiceId":"sensitive-value"}`, func(ctx *beecontext.Context) {
            c := &ServicesController{}; c.Init(ctx, "ServicesController", "Post", c); c.Post()
        }, "Result"},
        {"service put", `{"ServiceId":"sensitive-value"}`, func(ctx *beecontext.Context) {
            c := &ServicesController{}; c.Init(ctx, "ServicesController", "Put", c); c.Put()
        }, "Result"},
        {"operator post", `{"OperatorId":"sensitive-value"}`, func(ctx *beecontext.Context) {
            c := &OperatorController{}; c.Init(ctx, "OperatorController", "Post", c); c.Post()
        }, "Operator"},
        {"operator put", `{"OperatorId":"sensitive-value"}`, func(ctx *beecontext.Context) {
            c := &OperatorController{}; c.Init(ctx, "OperatorController", "Put", c); c.Put()
        }, "Operator"},
    } {
        t.Run(tc.name, func(t *testing.T) {
            w := httptest.NewRecorder(); req := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
            ctx := beecontext.NewContext(); ctx.Reset(w, req); ctx.Input.RequestBody = []byte(tc.body); ctx.Input.SetParam(":id", "1")
            tc.run(ctx)
            var body map[string]json.RawMessage
            if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil { t.Fatal(err) }
            var code int; var message string
            if err := json.Unmarshal(body["StatusCode"], &code); err != nil { t.Fatal(err) }
            if err := json.Unmarshal(body["StatusDesc"], &message); err != nil { t.Fatal(err) }
            if w.Code != 200 || code != 400 || message != "Invalid request body" || len(body) != 3 || body[tc.resultField] == nil {
                t.Fatalf("unexpected legacy response: status=%d body=%s", w.Code, w.Body.String())
            }
            if strings.Contains(w.Body.String(), "sensitive-value") || strings.Contains(w.Body.String(), "cannot unmarshal") { t.Fatal("underlying error leaked") }
        })
    }
}

func TestObjectErrorsRemainJSONStringWithoutDetails(t *testing.T) {
    for _, action := range []string{"get", "put"} {
        t.Run(action, func(t *testing.T) {
            w := httptest.NewRecorder(); ctx := beecontext.NewContext(); ctx.Reset(w, httptest.NewRequest("GET", "/", nil))
            ctx.Input.SetParam(":objectId", "does-not-exist")
            c := &ObjectController{}; c.Init(ctx, "ObjectController", action, c)
            if action == "get" { c.Get() } else { ctx.Input.RequestBody = []byte(`{}`); c.Put() }
            var message string
            if err := json.Unmarshal(w.Body.Bytes(), &message); err != nil { t.Fatal(err) }
            if w.Code != 200 || message != "Internal server error" { t.Fatalf("status=%d body=%s", w.Code, w.Body.String()) }
        })
    }
}


// A deliberately failing database driver exercises the real ORM failure path
// without exposing a real DSN or requiring MySQL.
type errorDriver struct{}
type errorConn struct{}
const injectedDBDetail = "sensitive-database-password"
func (errorDriver) Open(string) (driver.Conn, error) { return errorConn{}, nil }
func (errorConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New(injectedDBDetail) }
func (errorConn) Close() error { return nil }
func (errorConn) Begin() (driver.Tx, error) { return nil, errors.New(injectedDBDetail) }
func (errorConn) Ping(context.Context) error { return nil }
func (errorConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) { return nil, errors.New(injectedDBDetail) }
func (errorConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) { return nil, errors.New(injectedDBDetail) }

var failingDBOnce sync.Once
var failingDBSetupErr error

func TestDatabaseErrorsAreNotExposed(t *testing.T) {
    t.Setenv("INCLUDE_REQUEST_ID_IN_LEGACY_BODY", "false")
    failingDBOnce.Do(func() {
        sql.Register("failing_response_test", errorDriver{})
        failingDBSetupErr = orm.RegisterDriver("failing_response_test", orm.DRMySQL)
        if failingDBSetupErr == nil { failingDBSetupErr = orm.RegisterDataBase("default", "failing_response_test", "") }
    })
    if failingDBSetupErr != nil { t.Fatal(failingDBSetupErr) }
    for _, tc := range []struct { name, resultField, message string; run func(*beecontext.Context) }{
        {"service insert", "Result", "Failed to add Service", func(ctx *beecontext.Context) {
            c := &ServicesController{}; c.Init(ctx, "ServicesController", "Post", c); c.Post()
        }},
        {"billers list", "Result", "Failed to fetch Billers", func(ctx *beecontext.Context) {
            c := &BillersController{}; c.Init(ctx, "BillersController", "GetAll", c); c.GetAll()
        }},
    } {
        t.Run(tc.name, func(t *testing.T) {
            w := httptest.NewRecorder(); ctx := beecontext.NewContext(); ctx.Reset(w, httptest.NewRequest("GET", "/", nil)); ctx.Input.RequestBody = []byte(`{}`)
            tc.run(ctx)
            var body map[string]json.RawMessage; if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil { t.Fatal(err) }
            var code int; var message string
            if err := json.Unmarshal(body["StatusCode"], &code); err != nil { t.Fatal(err) }
            if err := json.Unmarshal(body["StatusDesc"], &message); err != nil { t.Fatal(err) }
            if w.Code != 200 || code != 500 || message != tc.message || len(body) != 3 || body[tc.resultField] == nil { t.Fatalf("status=%d body=%s", w.Code, w.Body.String()) }
            if strings.Contains(w.Body.String(), injectedDBDetail) { t.Fatal("database error leaked") }
        })
    }
}
