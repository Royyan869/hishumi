//go:build integration

package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/audit"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	outboxApp "github.com/hishumi/backend/internal/platform/outbox/application"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

type replayProofHandler struct {
	calls int
}

func (h *replayProofHandler) Handle(context.Context, platformevent.OutboxEvent) error {
	h.calls++
	return nil
}

type failingReplayProofHandler struct{}

func (failingReplayProofHandler) Handle(context.Context, platformevent.OutboxEvent) error {
	return errors.New("permanent handler failure")
}

// TestOutboxReplay_ReturnsEventToExistingWorker proves the replay endpoint's
// effect is only a state reset: the SAME outbox row (identity, payload) is
// claimed by the existing worker through its normal dispatch path.
func TestOutboxReplay_ReturnsEventToExistingWorker(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	appDB := db.NewFromPool(tdb.Pool())
	repo := outboxRepo.NewOutboxRepository(appDB)
	svc := outboxApp.NewAdminReplayService(
		appDB, repo, audit.NewSQLPort(tdb.Pool()),
	)

	eventID := uuid.New()
	payload := []byte(`{"proof":"replay-to-worker"}`)
	idempotencyKey := "test.outbox.replay." + eventID.String()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO outbox (
			id, aggregate_type, aggregate_id, event_type, event_version, producer, payload,
			status, retry_count, next_attempt_at, idempotency_key,
			last_error, dead_letter_at, created_at, updated_at
		) VALUES ($1, 'test', $1, 'test.outbox.replay', 1, 'test', $2, 'dead_letter', 5, NULL, $3,
		          'injected handler failure', NOW() - INTERVAL '1 hour', NOW(), NOW())
	`, eventID, payload, idempotencyKey)
	require.NoError(t, err)

	_, err = svc.ReplayDeadLetter(ctx, uuid.New(), eventID)
	require.NoError(t, err)

	w := NewOutboxWorker(appDB, zap.NewNop(), DefaultOutboxWorkerConfig())
	handler := &replayProofHandler{}
	w.dispatcher.Register("test.outbox.replay", handler)

	require.NoError(t, w.ManualProcess(ctx))
	require.Equal(t, 1, handler.calls, "the existing worker must dispatch the replayed event")

	var status, storedKey string
	var storedPayload []byte
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT status::text, idempotency_key, payload
		FROM outbox WHERE id = $1
	`, eventID).Scan(&status, &storedKey, &storedPayload))
	require.Equal(t, "succeeded", status)
	require.Equal(t, idempotencyKey, storedKey)
	require.JSONEq(t, string(payload), string(storedPayload))
}

// TestOutboxDeadLetter_PersistsLastErrorAndTimestamp proves the existing
// retry/dead-letter path now writes the operator metadata powered by migration
// 000181, without changing the retry policy itself.
func TestOutboxDeadLetter_PersistsLastErrorAndTimestamp(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	appDB := db.NewFromPool(tdb.Pool())
	eventID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO outbox (
			id, aggregate_type, aggregate_id, event_type, event_version, producer, payload,
			status, retry_count, next_attempt_at, idempotency_key,
			created_at, updated_at
		) VALUES ($1, 'test', $1, 'test.outbox.dead-letter', 1, 'test', '{"proof":true}',
		          'pending', 0, NOW(), $2, NOW(), NOW())
	`, eventID, "test.outbox.dead-letter."+eventID.String())
	require.NoError(t, err)

	cfg := DefaultOutboxWorkerConfig()
	cfg.MaxAttempts = 1
	w := NewOutboxWorker(appDB, zap.NewNop(), cfg)
	w.dispatcher.Register("test.outbox.dead-letter", failingReplayProofHandler{})

	require.NoError(t, w.ManualProcess(ctx))

	var status, lastError string
	var deadLetterAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT status::text, COALESCE(last_error, ''), dead_letter_at
		FROM outbox WHERE id = $1
	`, eventID).Scan(&status, &lastError, &deadLetterAt))
	require.Equal(t, "dead_letter", status)
	require.Contains(t, lastError, "permanent handler failure")
	require.NotNil(t, deadLetterAt)
}
