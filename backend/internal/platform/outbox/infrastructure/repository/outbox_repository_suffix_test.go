package repository

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/outbox"
	"github.com/jackc/pgx/v5/pgconn"
)

// REPEATED-EVENT PROOF: an event type that fires more than once on the same
// aggregate must carry a unique key per occurrence, otherwise ON CONFLICT
// (idempotency_key) DO NOTHING drops it silently.
func TestAppendWithSuffix_KeyIsPerOccurrence(t *testing.T) {
	var gotKey string
	tx := &mockTx{
		execFunc: func(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
			gotKey, _ = args[11].(string) // idempotency_key is the 12th INSERT column
			return pgconn.NewCommandTag("INSERT 0 1"), nil
		},
	}
	repo := NewOutboxRepository(nil)
	sessionID := uuid.New()

	env := outbox.NewEnvelopeWithSuffix("negotiation.message_sent", sessionID, []byte(`{}`), "3")
	if err := repo.Append(context.Background(), tx, env); err != nil {
		t.Fatalf("Append() error: %v", err)
	}
	want := fmt.Sprintf("negotiation.message_sent.%s.3", sessionID)
	if gotKey != want {
		t.Fatalf("idempotency_key = %q, want %q", gotKey, want)
	}

	gotKey = ""
	plain := outbox.NewEnvelope("negotiation.started", sessionID, []byte(`{}`))
	if err := repo.Append(context.Background(), tx, plain); err != nil {
		t.Fatalf("Append() error: %v", err)
	}
	want = fmt.Sprintf("negotiation.started.%s", sessionID)
	if gotKey != want {
		t.Fatalf("idempotency_key = %q, want %q", gotKey, want)
	}
}
