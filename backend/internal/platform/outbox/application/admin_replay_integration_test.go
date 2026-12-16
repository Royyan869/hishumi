//go:build integration

package application_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/audit"
	outboxApp "github.com/hishumi/backend/internal/platform/outbox/application"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func insertReplayTestEvent(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	status outboxRepo.EventStatus,
	retryCount int,
) (uuid.UUID, string, []byte, *time.Time) {
	t.Helper()

	id := uuid.New()
	idempotencyKey := "test.outbox.replay." + id.String()
	payload := []byte(`{"event":"replay-proof"}`)
	deadLetterAt := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)

	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO outbox (
			id, aggregate_type, aggregate_id, event_type, payload,
			status, retry_count, next_attempt_at, idempotency_key,
			last_error, dead_letter_at, created_at, updated_at
		) VALUES ($1, 'test', $2, 'test.outbox.replay', $3, $4, $5, NULL, $6, $7, $8, NOW(), NOW())
	`, id, id, payload, status, retryCount, idempotencyKey, "injected handler failure", deadLetterAt)
	require.NoError(t, err)
	return id, idempotencyKey, payload, &deadLetterAt
}

func newReplayHarness(t *testing.T) (*testdb.TestDB, *outboxApp.AdminReplayService, *outboxRepo.OutboxRepository) {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	appDB := db.NewFromPool(tdb.Pool())
	repo := outboxRepo.NewOutboxRepository(appDB)
	auditLogger := audit.NewAdminAuditLoggerDB(tdb.Pool())
	return tdb, outboxApp.NewAdminReplayService(appDB, repo, auditLogger), repo
}

func TestAdminReplay_ReplayPreservesIdentityAndWritesAudit(t *testing.T) {
	ctx := context.Background()
	tdb, svc, _ := newReplayHarness(t)
	actorID := uuid.New()
	id, idempotencyKey, payload, deadLetterAt := insertReplayTestEvent(t, ctx, tdb, outboxRepo.StatusDeadLetter, 5)

	rows, total, err := svc.ListDeadLetters(ctx, 1, 20)
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, rows, 1)
	require.Equal(t, id, rows[0].ID)
	require.Equal(t, "test.outbox.replay", rows[0].EventType)
	require.Equal(t, "injected handler failure", rows[0].LastError)

	replayed, err := svc.ReplayDeadLetter(ctx, actorID, id)
	require.NoError(t, err)
	require.Equal(t, id, replayed.ID)
	require.Equal(t, idempotencyKey, replayed.IdempotencyKey)
	require.Equal(t, "test.outbox.replay", replayed.EventType)

	var status string
	var retryCount int
	var storedKey string
	var storedPayload []byte
	var storedLastError string
	var storedDeadLetterAt *time.Time
	var nextAttemptAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT status::text, retry_count, idempotency_key, payload,
		       COALESCE(last_error, ''), dead_letter_at, next_attempt_at
		FROM outbox WHERE id = $1
	`, id).Scan(&status, &retryCount, &storedKey, &storedPayload,
		&storedLastError, &storedDeadLetterAt, &nextAttemptAt))
	require.Equal(t, "pending", status)
	require.Zero(t, retryCount)
	require.Equal(t, idempotencyKey, storedKey)
	require.JSONEq(t, string(payload), string(storedPayload))
	require.Equal(t, "injected handler failure", storedLastError,
		"dead-letter reason is history and must not be erased by replay")
	require.NotNil(t, storedDeadLetterAt)
	require.WithinDuration(t, *deadLetterAt, *storedDeadLetterAt, time.Microsecond)
	require.NotNil(t, nextAttemptAt)
	require.False(t, nextAttemptAt.After(time.Now().Add(2*time.Second)))

	var actionType, targetType, metadata string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT action_type, target_type, metadata::text
		FROM admin_audit_logs
		WHERE actor_id = $1 AND target_id = $2
	`, actorID, id).Scan(&actionType, &targetType, &metadata))
	require.Equal(t, "admin_outbox_dead_letter_replayed", actionType)
	require.Equal(t, "outbox", targetType)
	require.Contains(t, metadata, idempotencyKey)
	require.Contains(t, metadata, "replayed")

	// The replayed row is no longer in the terminal operator list.
	rows, total, err = svc.ListDeadLetters(ctx, 1, 20)
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, rows)
}

func TestAdminReplay_NonDeadLetterAndMissingAreRejected(t *testing.T) {
	ctx := context.Background()
	tdb, svc, _ := newReplayHarness(t)
	actorID := uuid.New()

	for _, status := range []outboxRepo.EventStatus{
		outboxRepo.StatusPending,
		outboxRepo.StatusProcessing,
		outboxRepo.StatusFailed,
		outboxRepo.StatusSucceeded,
	} {
		t.Run(string(status), func(t *testing.T) {
			id, _, _, _ := insertReplayTestEvent(t, ctx, tdb, status, 1)
			_, err := svc.ReplayDeadLetter(ctx, actorID, id)
			require.ErrorIs(t, err, outboxApp.ErrDeadLetterNotReplayable)

			var auditCount int
			require.NoError(t, tdb.Pool().QueryRow(ctx, `
				SELECT COUNT(*) FROM admin_audit_logs WHERE target_id = $1
			`, id).Scan(&auditCount))
			require.Zero(t, auditCount, "rejected replay must not write an audit record")
		})
	}

	_, err := svc.ReplayDeadLetter(ctx, actorID, uuid.New())
	require.ErrorIs(t, err, outboxApp.ErrDeadLetterNotFound)
}

func TestAdminReplay_ConcurrentRequestsClaimOnlyOnce(t *testing.T) {
	ctx := context.Background()
	tdb, svc, _ := newReplayHarness(t)
	actorID := uuid.New()
	id, _, _, _ := insertReplayTestEvent(t, ctx, tdb, outboxRepo.StatusDeadLetter, 5)

	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			<-start
			_, err := svc.ReplayDeadLetter(ctx, actorID, id)
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	conflicts := 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, outboxApp.ErrDeadLetterNotReplayable):
			conflicts++
		default:
			t.Fatalf("unexpected replay error: %v", err)
		}
	}
	require.Equal(t, 1, successes, "only one concurrent replay may claim the event")
	require.Equal(t, 1, conflicts, "the losing replay must be rejected")

	var status string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status::text FROM outbox WHERE id = $1`, id).Scan(&status))
	require.Equal(t, "pending", status)

	var auditCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM admin_audit_logs
		WHERE target_id = $1 AND action_type = 'admin_outbox_dead_letter_replayed'
	`, id).Scan(&auditCount))
	require.Equal(t, 1, auditCount)
}

func TestAdminReplay_ReplayAfterSuccessIsRejected(t *testing.T) {
	ctx := context.Background()
	tdb, svc, _ := newReplayHarness(t)
	actorID := uuid.New()
	id, _, _, _ := insertReplayTestEvent(t, ctx, tdb, outboxRepo.StatusDeadLetter, 5)

	_, err := svc.ReplayDeadLetter(ctx, actorID, id)
	require.NoError(t, err)

	// Simulate the existing worker finishing the replayed event.
	_, err = tdb.Pool().Exec(ctx, `UPDATE outbox SET status = 'succeeded', updated_at = NOW() WHERE id = $1`, id)
	require.NoError(t, err)

	_, err = svc.ReplayDeadLetter(ctx, actorID, id)
	require.ErrorIs(t, err, outboxApp.ErrDeadLetterNotReplayable)

	var status string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status::text FROM outbox WHERE id = $1`, id).Scan(&status))
	require.Equal(t, "succeeded", status, "rejected replay must not change the succeeded event")
}

type failingAuditLogger struct{}

func (failingAuditLogger) Log(context.Context, uuid.UUID, string, string, uuid.UUID, map[string]interface{}) error {
	return errors.New("audit unavailable")
}
func (failingAuditLogger) LogSafe(context.Context, uuid.UUID, string, string, uuid.UUID, map[string]interface{}) {
}
func (failingAuditLogger) LogTx(context.Context, db.Tx, uuid.UUID, string, string, uuid.UUID, map[string]interface{}) error {
	return errors.New("audit unavailable")
}

func TestAdminReplay_AuditFailureRollsBackAndPreservesHistory(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	appDB := db.NewFromPool(tdb.Pool())
	repo := outboxRepo.NewOutboxRepository(appDB)
	svc := outboxApp.NewAdminReplayService(appDB, repo, failingAuditLogger{})

	id, idempotencyKey, _, deadLetterAt := insertReplayTestEvent(t, ctx, tdb, outboxRepo.StatusDeadLetter, 5)

	_, err := svc.ReplayDeadLetter(ctx, uuid.New(), id)
	require.Error(t, err, "audit failure must fail the replay transaction")

	var status, storedKey, lastError string
	var storedDeadLetterAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT status::text, idempotency_key, COALESCE(last_error, ''), dead_letter_at
		FROM outbox WHERE id = $1
	`, id).Scan(&status, &storedKey, &lastError, &storedDeadLetterAt))
	require.Equal(t, "dead_letter", status, "failed replay must not erase the dead-letter row")
	require.Equal(t, idempotencyKey, storedKey)
	require.Equal(t, "injected handler failure", lastError)
	require.NotNil(t, storedDeadLetterAt)
	require.WithinDuration(t, *deadLetterAt, *storedDeadLetterAt, time.Microsecond)
}
