package models

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"system_service/internal/observability"

	"github.com/beego/beego/v2/client/orm"
	"github.com/msys/go-common/trace"
)

// A minimal stdlib SQL driver verifies context at the actual database/sql
// boundary, without a live database or a sqlmock dependency. It does not claim
// to test MySQL behavior, FK constraints, or production lock/cancellation timing.
var sqlSetup sync.Once
var sqlSetupErr error
var writeProbe func(context.Context)

type contextDriver struct{}

func (contextDriver) Open(string) (driver.Conn, error) { return contextConn{}, nil }

type contextConn struct{}

func (contextConn) Close() error { return nil }
func (contextConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions not used by these flows")
}
func (contextConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unexpected prepare") }
func (contextConn) Ping(context.Context) error          { return nil }
func (contextConn) ExecContext(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Result, error) {
	if writeProbe != nil {
		writeProbe(ctx)
	}
	return contextResult{}, ctx.Err()
}
func (contextConn) QueryContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch query {
	case "SELECT TIMEDIFF(NOW(), UTC_TIMESTAMP)":
		return &contextRows{columns: []string{"tz"}, row: []driver.Value{"00:00:00"}}, nil
	case "SELECT ENGINE, TRANSACTIONS FROM information_schema.engines WHERE SUPPORT = 'DEFAULT'":
		return &contextRows{columns: []string{"ENGINE", "TRANSACTIONS"}, row: []driver.Value{"InnoDB", true}}, nil
	default:
		return nil, errors.New("unexpected uncancelled read")
	}
}

type contextResult struct{}

func (contextResult) LastInsertId() (int64, error) { return 123, nil }
func (contextResult) RowsAffected() (int64, error) { return 1, nil }

type contextRows struct {
	columns []string
	row     []driver.Value
	done    bool
}

func (r *contextRows) Columns() []string { return r.columns }
func (r *contextRows) Close() error      { return nil }
func (r *contextRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	copy(dest, r.row)
	r.done = true
	return nil
}

func TestCriticalSQLWriteContexts(t *testing.T) {
	observability.Configure(io.Discard, "error")
	observability.ConfigureFramework()
	sqlSetup.Do(func() {
		sql.Register("trace_context_test", contextDriver{})
		if sqlSetupErr = orm.RegisterDriver("trace_context_test", orm.DRMySQL); sqlSetupErr == nil {
			sqlSetupErr = orm.RegisterDataBase("default", "trace_context_test", "")
		}
	})
	if sqlSetupErr != nil {
		t.Fatal(sqlSetupErr)
	}
	ctx, cancel := context.WithCancel(trace.WithIDs(context.Background(), trace.IDs{RequestID: "request_1234", TraceID: "trace_12345"}))
	cancel()
	writes := 0
	writeProbe = func(got context.Context) {
		writes++
		if got.Err() != nil {
			t.Error("write inherited cancellation")
		}
		if trace.FromContext(got) != trace.FromContext(ctx) {
			t.Error("SQL context lost IDs")
		}
		deadline, ok := got.Deadline()
		if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > 10*time.Second {
			t.Error("SQL write has no bounded timeout")
		}
	}
	t.Cleanup(func() { writeProbe = nil })
	if _, err := AddBranches(ctx, &Branches{Country: &Countries{CountryId: 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddCurrencies(ctx, &Currencies{}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddRole_permissions(ctx, &Role_permissions{Role: &Roles{RoleId: 1}, Permission: &Permissions{PermissionId: 1}, Action: &Actions{ActionId: 1}}); err != nil {
		t.Fatal(err)
	}
	if writes != 3 {
		t.Errorf("got %d writes", writes)
	}
	if _, err := GetBranchesById(ctx, 123); !errors.Is(err, context.Canceled) {
		t.Errorf("read lost cancellation: %v", err)
	}
}
