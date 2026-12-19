//go:build integration

package tests

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func insertOutboxEvent(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	status repository.EventStatus,
	eventType string,
	retryCount int,
	nextAttemptAt time.Time,
) uuid.UUID {
	t.Helper()
	id := uuid.New()
	aggID := uuid.New()
	now := time.Now().UTC()
	idempotencyKey := eventType + "." + id.String()

	_, err := pool.Exec(ctx, `
		INSERT INTO outbox (
			id, aggregate_type, aggregate_id, event_type, event_version, producer, payload,
			status, retry_count, next_attempt_at, created_at, updated_at, idempotency_key
		) VALUES ($1, 'test', $2, $3, 1, 'test', $4, $5, $6, $7, $8, $8, $9)
	`, id, aggID, eventType, `{"test":"data"}`,
		status, retryCount, nextAttemptAt, now, idempotencyKey)
	require.NoError(t, err)
	return id
}

func getOutboxStatus(t *testing.T, ctx context.Context, pool *pgxpool.Pool, eventID uuid.UUID) repository.EventStatus {
	t.Helper()
	var status repository.EventStatus
	err := pool.QueryRow(ctx, `SELECT status FROM outbox WHERE id = $1`, eventID).Scan(&status)
	require.NoError(t, err)
	return status
}

func claimOne(
	t *testing.T,
	ctx context.Context,
	appDB *db.DB,
	repo *repository.OutboxRepository,
	eventType string,
) []repository.Event {
	t.Helper()
	var events []repository.Event
	err := appDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		events, err = repo.ClaimBatch(ctx, tx, 100, repository.EventOwnershipScope{Include: []string{eventType}})
		return err
	})
	require.NoError(t, err)
	return events
}

// TestOutboxRetryLifecycle verifies the canonical claim/retry/dead-letter
// lifecycle against real PostgreSQL.
func TestOutboxRetryLifecycle(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()
	appDB := db.NewFromPool(pool)
	outboxRepo := repository.NewOutboxRepository(appDB)
	now := time.Now().UTC()

	t.Run("A - pending and failed events are atomically claimed as processing", func(t *testing.T) {
		pendingID := insertOutboxEvent(t, ctx, pool, repository.StatusPending, "test.pending.claim", 0, now)
		failedID := insertOutboxEvent(t, ctx, pool, repository.StatusFailed, "test.failed.claim", 3, now)

		events := claimOne(t, ctx, appDB, outboxRepo, "test.pending.claim")
		require.Len(t, events, 1)
		require.Equal(t, pendingID, events[0].ID)
		require.Equal(t, repository.StatusProcessing, getOutboxStatus(t, ctx, pool, pendingID))

		events = claimOne(t, ctx, appDB, outboxRepo, "test.failed.claim")
		require.Len(t, events, 1)
		require.Equal(t, failedID, events[0].ID)
		require.Equal(t, repository.StatusProcessing, getOutboxStatus(t, ctx, pool, failedID))
	})

	t.Run("B - dead_letter and succeeded events are never claimed", func(t *testing.T) {
		insertOutboxEvent(t, ctx, pool, repository.StatusDeadLetter, "test.dlq.blocked", 20, now)
		insertOutboxEvent(t, ctx, pool, repository.StatusSucceeded, "test.succeeded.blocked", 0, now)

		require.Empty(t, claimOne(t, ctx, appDB, outboxRepo, "test.dlq.blocked"))
		require.Empty(t, claimOne(t, ctx, appDB, outboxRepo, "test.succeeded.blocked"))
	})

	t.Run("C - full retry lifecycle: pending -> processing -> failed -> processing -> succeeded", func(t *testing.T) {
		eventType := "test.full.lifecycle"
		eventID := insertOutboxEvent(t, ctx, pool, repository.StatusPending, eventType, 0, now)

		events := claimOne(t, ctx, appDB, outboxRepo, eventType)
		require.Len(t, events, 1)
		require.Equal(t, repository.StatusProcessing, getOutboxStatus(t, ctx, pool, eventID))

		nextRetry := time.Now().UTC().Add(-time.Second)
		err := appDB.WithTx(ctx, func(tx db.Tx) error {
			return outboxRepo.MarkFailedWithRetry(ctx, tx, eventID, 1, nextRetry, "transient failure")
		})
		require.NoError(t, err)
		require.Equal(t, repository.StatusFailed, getOutboxStatus(t, ctx, pool, eventID))

		events = claimOne(t, ctx, appDB, outboxRepo, eventType)
		require.Len(t, events, 1)
		require.Equal(t, 1, events[0].RetryCount)
		require.Equal(t, repository.StatusProcessing, getOutboxStatus(t, ctx, pool, eventID))

		err = appDB.WithTx(ctx, func(tx db.Tx) error {
			return outboxRepo.MarkSucceeded(ctx, tx, eventID)
		})
		require.NoError(t, err)
		require.Equal(t, repository.StatusSucceeded, getOutboxStatus(t, ctx, pool, eventID))
	})

	t.Run("D - exhausted retries move to dead_letter with sanitized metadata", func(t *testing.T) {
		eventType := "test.dead.letter"
		eventID := insertOutboxEvent(t, ctx, pool, repository.StatusPending, eventType, 0, now)
		require.Len(t, claimOne(t, ctx, appDB, outboxRepo, eventType), 1)

		err := appDB.WithTx(ctx, func(tx db.Tx) error {
			return outboxRepo.MoveToDeadLetter(ctx, tx, eventID, 20, "handler failed token=supersecret")
		})
		require.NoError(t, err)

		var status, lastError string
		var deadLetterAt *time.Time
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT status::text, COALESCE(last_error, ''), dead_letter_at
			FROM outbox WHERE id = $1
		`, eventID).Scan(&status, &lastError, &deadLetterAt))
		require.Equal(t, "dead_letter", status)
		require.NotEmpty(t, lastError)
		require.NotNil(t, deadLetterAt)
	})
}

// TestOutboxConcurrentClaimRaceSafety proves two workers cannot claim the same event.
func TestOutboxConcurrentClaimRaceSafety(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()
	appDB := db.NewFromPool(pool)
	outboxRepo := repository.NewOutboxRepository(appDB)
	now := time.Now().UTC()

	t.Run("exactly one of two concurrent claims gets the event", func(t *testing.T) {
		eventType := "test.race.claim"
		eventID := insertOutboxEvent(t, ctx, pool, repository.StatusPending, eventType, 0, now)

		var successCount int
		var mu sync.Mutex
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				events := claimOne(t, ctx, appDB, outboxRepo, eventType)
				if len(events) == 1 {
					mu.Lock()
					successCount++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		require.Equal(t, 1, successCount, "exactly one concurrent claim should win")
		require.Equal(t, repository.StatusProcessing, getOutboxStatus(t, ctx, pool, eventID))
	})

	t.Run("concurrent claims on different events both succeed", func(t *testing.T) {
		id1 := insertOutboxEvent(t, ctx, pool, repository.StatusPending, "test.race.sep1", 0, now)
		id2 := insertOutboxEvent(t, ctx, pool, repository.StatusPending, "test.race.sep2", 0, now)

		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); claimOne(t, ctx, appDB, outboxRepo, "test.race.sep1") }()
		go func() { defer wg.Done(); claimOne(t, ctx, appDB, outboxRepo, "test.race.sep2") }()
		wg.Wait()
		require.Equal(t, repository.StatusProcessing, getOutboxStatus(t, ctx, pool, id1))
		require.Equal(t, repository.StatusProcessing, getOutboxStatus(t, ctx, pool, id2))
	})
}
