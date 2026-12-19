package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/outbox"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type mockTx struct {
	execFunc     func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	queryFunc    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	queryRowFunc func(ctx context.Context, sql string, args ...any) pgx.Row
	execCalled   int
	queryCalled  int
}

func (m *mockTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	m.execCalled++
	if m.execFunc != nil {
		return m.execFunc(ctx, sql, args...)
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}
func (m *mockTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	m.queryCalled++
	if m.queryFunc != nil {
		return m.queryFunc(ctx, sql, args...)
	}
	return &mockRows{}, nil
}
func (m *mockTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if m.queryRowFunc != nil {
		return m.queryRowFunc(ctx, sql, args...)
	}
	return &mockRow{}
}
func (m *mockTx) Commit(context.Context) error   { return nil }
func (m *mockTx) Rollback(context.Context) error { return nil }

type mockRows struct {
	values [][]any
	err    error
	index  int
}

func (m *mockRows) Close()                                       {}
func (m *mockRows) Err() error                                   { return m.err }
func (m *mockRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("") }
func (m *mockRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (m *mockRows) Next() bool {
	if m.values == nil {
		return false
	}
	m.index++
	return m.index <= len(m.values)
}
func (m *mockRows) Scan(dest ...any) error {
	if m.values == nil || m.index > len(m.values) || m.index < 1 {
		return pgx.ErrNoRows
	}
	row := m.values[m.index-1]
	for i, val := range row {
		if i >= len(dest) {
			continue
		}
		switch ptr := dest[i].(type) {
		case *uuid.UUID:
			*ptr, _ = val.(uuid.UUID)
		case *string:
			*ptr, _ = val.(string)
		case *int:
			*ptr, _ = val.(int)
		case *int64:
			*ptr, _ = val.(int64)
		case *time.Time:
			if t, ok := val.(time.Time); ok {
				*ptr = t
			}
		case *[]byte:
			if b, ok := val.([]byte); ok {
				*ptr = b
			}
		case *stringAlias:
			if s, ok := val.(string); ok {
				*ptr = stringAlias(s)
			}
		case *EventStatus:
			if s, ok := val.(string); ok {
				*ptr = EventStatus(s)
			} else if s, ok := val.(EventStatus); ok {
				*ptr = s
			}
		}
	}
	return nil
}
func (m *mockRows) Values() ([]any, error) { return nil, nil }
func (m *mockRows) RawValues() [][]byte    { return nil }
func (m *mockRows) Conn() *pgx.Conn        { return nil }

type stringAlias string

type mockRow struct{ err error }

func (m *mockRow) Scan(dest ...any) error {
	if m.err != nil {
		return m.err
	}
	return pgx.ErrNoRows
}

func TestNewOutboxRepository(t *testing.T) {
	if NewOutboxRepository(nil) == nil {
		t.Fatal("expected non-nil repository")
	}
}

func TestAppend_UsesCanonicalEnvelopeAndPreservesIdempotency(t *testing.T) {
	ctx := context.Background()
	aggregateID := uuid.New()
	payload := map[string]any{"test": "data"}
	env := outbox.NewEnvelope("payment.completed", aggregateID, payload)

	t.Run("insert success", func(t *testing.T) {
		var args []any
		tx := &mockTx{execFunc: func(_ context.Context, _ string, a ...any) (pgconn.CommandTag, error) {
			args = a
			return pgconn.NewCommandTag("INSERT 0 1"), nil
		}}
		repo := NewOutboxRepository(nil)
		if err := repo.Append(ctx, tx, env); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if tx.execCalled != 1 {
			t.Fatalf("expected Exec once, got %d", tx.execCalled)
		}
		if got, _ := args[11].(string); got != env.IdempotencyKey {
			t.Fatalf("idempotency key = %q, want %q", got, env.IdempotencyKey)
		}
		if got, _ := args[5].(string); got != "payment" {
			t.Fatalf("producer = %q, want payment", got)
		}
		if got, _ := args[4].(int); got != 1 {
			t.Fatalf("event_version = %v, want 1", args[4])
		}
	})

	t.Run("duplicate unique violation is idempotent no-op", func(t *testing.T) {
		pgErr := &pgconn.PgError{Code: "23505", Message: "duplicate key value"}
		tx := &mockTx{execFunc: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, pgErr
		}}
		if err := NewOutboxRepository(nil).Append(ctx, tx, env); err != nil {
			t.Fatalf("expected no error on unique violation, got %v", err)
		}
	})

	t.Run("database failure is returned", func(t *testing.T) {
		tx := &mockTx{execFunc: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, errors.New("database connection failed")
		}}
		err := NewOutboxRepository(nil).Append(ctx, tx, env)
		if err == nil || !strings.Contains(err.Error(), "failed to append outbox event") {
			t.Fatalf("expected append error, got %v", err)
		}
	})

	t.Run("unregistered event is rejected before SQL", func(t *testing.T) {
		tx := &mockTx{}
		bad := outbox.NewEnvelope("unknown.event", aggregateID, payload)
		if err := NewOutboxRepository(nil).Append(ctx, tx, bad); err == nil {
			t.Fatal("expected validation error")
		}
		if tx.execCalled != 0 {
			t.Fatal("invalid envelope must not reach SQL")
		}
	})

	t.Run("sensitive payload is rejected before SQL", func(t *testing.T) {
		tx := &mockTx{}
		bad := outbox.NewEnvelope("payment.completed", aggregateID, map[string]any{"access_token": "secret"})
		if err := NewOutboxRepository(nil).Append(ctx, tx, bad); err == nil {
			t.Fatal("expected sensitive-data validation error")
		}
		if tx.execCalled != 0 {
			t.Fatal("sensitive payload must not reach SQL")
		}
	})
}

func TestClaimBatch_ScopeValidationAndSQL(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	eventID := uuid.New()
	aggID := uuid.New()

	makeRows := func() *mockRows {
		return &mockRows{values: [][]any{{
			eventID, "chat.room.created", 1, "chat", "chat.room", aggID, now,
			[]byte(`{}`), "chat.room.created." + aggID.String(), "", "",
			"processing", 0, now, now, now,
		}}}
	}

	t.Run("include scope restricts the claim", func(t *testing.T) {
		owned := []string{"chat.room.created", "chat.room.updated"}
		tx := &mockTx{queryFunc: func(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
			if !strings.Contains(sql, "event_type = ANY(") {
				t.Fatalf("expected include clause, got %s", sql)
			}
			if len(args) != 5 {
				t.Fatalf("expected 5 args, got %d: %v", len(args), args)
			}
			if got, ok := args[3].([]string); !ok || len(got) != 2 {
				t.Fatalf("unexpected include scope: %v", args[3])
			}
			return makeRows(), nil
		}}
		events, err := NewOutboxRepository(nil).ClaimBatch(ctx, tx, 10, EventOwnershipScope{Include: owned})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(events) != 1 || events[0].ID != eventID || events[0].EventType != "chat.room.created" {
			t.Fatalf("unexpected events: %+v", events)
		}
	})

	t.Run("all scope is unfiltered", func(t *testing.T) {
		tx := &mockTx{queryFunc: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
			if strings.Contains(sql, "event_type = ANY(") || strings.Contains(sql, "<> ALL(") {
				t.Fatalf("all scope must not filter event_type: %s", sql)
			}
			return makeRows(), nil
		}}
		events, err := NewOutboxRepository(nil).ClaimBatch(ctx, tx, 10, EventOwnershipScope{All: true})
		if err != nil || len(events) != 1 {
			t.Fatalf("unexpected result: %v, %v", events, err)
		}
	})

	t.Run("exclude scope filters excluded types", func(t *testing.T) {
		tx := &mockTx{queryFunc: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
			if !strings.Contains(sql, "event_type <> ALL(") {
				t.Fatalf("expected exclude clause: %s", sql)
			}
			return makeRows(), nil
		}}
		if _, err := NewOutboxRepository(nil).ClaimBatch(ctx, tx, 5, EventOwnershipScope{Exclude: []string{"payment.completed"}}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("empty scope rejected before SQL", func(t *testing.T) {
		queried := false
		tx := &mockTx{queryFunc: func(context.Context, string, ...any) (pgx.Rows, error) {
			queried = true
			return &mockRows{}, nil
		}}
		if _, err := NewOutboxRepository(nil).ClaimBatch(ctx, tx, 10, EventOwnershipScope{}); err == nil {
			t.Fatal("expected owner scope error")
		}
		if queried {
			t.Fatal("unscoped claim must not reach SQL")
		}
	})

	t.Run("contradictory scope rejected", func(t *testing.T) {
		tx := &mockTx{}
		_, err := NewOutboxRepository(nil).ClaimBatch(ctx, tx, 10, EventOwnershipScope{
			Include: []string{"chat.room.created"},
			Exclude: []string{"payment.completed"},
		})
		if err == nil || !strings.Contains(err.Error(), "exactly one of all/include/exclude") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestMarkSucceededAndTransitionGuards(t *testing.T) {
	ctx := context.Background()
	id := uuid.New()

	tx := &mockTx{execFunc: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
		return pgconn.NewCommandTag("UPDATE 1"), nil
	}}
	if err := NewOutboxRepository(nil).MarkSucceeded(ctx, tx, id); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	none := &mockTx{execFunc: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
		return pgconn.NewCommandTag("UPDATE 0"), nil
	}}
	if err := NewOutboxRepository(nil).MarkSucceeded(ctx, none, id); !errors.Is(err, ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition, got %v", err)
	}

	fail := &mockTx{execFunc: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
		return pgconn.CommandTag{}, errors.New("exec failed")
	}}
	if err := NewOutboxRepository(nil).MarkSucceeded(ctx, fail, id); err == nil {
		t.Fatal("expected exec error")
	}
}

func TestIsUniqueViolation(t *testing.T) {
	if !isUniqueViolation(&pgconn.PgError{Code: "23505"}) {
		t.Fatal("23505 must be recognized")
	}
	if isUniqueViolation(errors.New("x")) || isUniqueViolation(nil) {
		t.Fatal("non-unique errors must not match")
	}
	if isUniqueViolation(&pgconn.PgError{Code: "40001"}) {
		t.Fatal("serialization failure must not match")
	}
}

func TestEventStatusValues(t *testing.T) {
	for got, want := range map[EventStatus]EventStatus{
		StatusPending: StatusPending, StatusProcessing: StatusProcessing,
		StatusSucceeded: StatusSucceeded, StatusFailed: StatusFailed,
		StatusDeadLetter: StatusDeadLetter,
	} {
		if got != want {
			t.Fatalf("status %q != %q", got, want)
		}
	}
}
