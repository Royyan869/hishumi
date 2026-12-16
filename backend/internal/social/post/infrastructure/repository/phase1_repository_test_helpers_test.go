package repository

import (
	"context"
	"fmt"
	"reflect"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type phase1ExecCall struct {
	sql  string
	args []any
}

// phase1RecordingTx is a minimal db.Tx fake for repository contract tests.
// It records Exec calls and serves a scripted row set for Query.
type phase1RecordingTx struct {
	execs     []phase1ExecCall
	querySQL  string
	queryArgs []any
	rows      pgx.Rows
	queryErr  error
}

func (t *phase1RecordingTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	t.execs = append(t.execs, phase1ExecCall{sql: sql, args: args})
	return pgconn.NewCommandTag("OK"), nil
}

func (t *phase1RecordingTx) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	t.querySQL = sql
	t.queryArgs = args
	return t.rows, t.queryErr
}

func (t *phase1RecordingTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return phase1ErrorRow{}
}

func (t *phase1RecordingTx) Commit(context.Context) error   { return nil }
func (t *phase1RecordingTx) Rollback(context.Context) error { return nil }

type phase1ErrorRow struct{}

func (phase1ErrorRow) Scan(...any) error {
	return fmt.Errorf("unexpected QueryRow call")
}

// phase1ScriptedRows serves a fixed set of rows to repository Scan calls.
type phase1ScriptedRows struct {
	data     [][]any
	index    int
	closed   bool
	closeErr error
}

func (r *phase1ScriptedRows) Close() { r.closed = true }

func (r *phase1ScriptedRows) Err() error { return r.closeErr }

func (r *phase1ScriptedRows) CommandTag() pgconn.CommandTag {
	return pgconn.NewCommandTag("SELECT 0")
}

func (r *phase1ScriptedRows) FieldDescriptions() []pgconn.FieldDescription { return nil }

func (r *phase1ScriptedRows) Next() bool {
	if r.index >= len(r.data) {
		r.closed = true
		return false
	}
	r.index++
	return true
}

func (r *phase1ScriptedRows) Scan(dest ...any) error {
	if r.index == 0 || r.index > len(r.data) {
		return fmt.Errorf("Scan called without a current row")
	}
	row := r.data[r.index-1]
	if len(dest) != len(row) {
		return fmt.Errorf("scan destination count %d does not match row width %d", len(dest), len(row))
	}
	for i := range dest {
		if dest[i] == nil {
			continue
		}
		target := reflect.ValueOf(dest[i])
		if target.Kind() != reflect.Ptr || target.IsNil() {
			return fmt.Errorf("scan destination %d is not a non-nil pointer", i)
		}
		value := reflect.ValueOf(row[i])
		if !value.IsValid() {
			target.Elem().SetZero()
			continue
		}
		if value.Type().AssignableTo(target.Elem().Type()) {
			target.Elem().Set(value)
			continue
		}
		if value.Type().ConvertibleTo(target.Elem().Type()) {
			target.Elem().Set(value.Convert(target.Elem().Type()))
			continue
		}
		return fmt.Errorf("cannot assign row value %d of type %s to %s", i, value.Type(), target.Elem().Type())
	}
	return nil
}

func (r *phase1ScriptedRows) Values() ([]any, error) { return nil, nil }
func (r *phase1ScriptedRows) RawValues() [][]byte    { return nil }
func (r *phase1ScriptedRows) Conn() *pgx.Conn        { return nil }
