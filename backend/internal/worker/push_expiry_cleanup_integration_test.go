//go:build integration

// Step 7D-2A proofs: expiry/cleanup race and durable token deactivation.
package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestCleanup_ExpiredNonTerminalRowsBecomePermanent(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	now := time.Now()

	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO push_retry_queue
			(id, notification_id, recipient_id, fcm_token, attempts, max_attempts,
			 next_attempt_at, expires_at, title, body, data, status)
		VALUES
			($1,$2,$3,'tok-pending',0,10,$4,$5,'T','B','{}','pending'),
			($6,$7,$8,'tok-retry',3,10,$9,$10,'T','B','{}','retry_pending')
	`,
		uuid.New(), uuid.New(), uuid.New(), now.Add(-time.Minute), now.Add(-time.Minute),
		uuid.New(), uuid.New(), uuid.New(), now.Add(-time.Minute), now.Add(-time.Minute),
	)
	require.NoError(t, err)

	cw := NewCleanupWorker(appDB, zap.NewNop())
	count := cw.cleanupPushRetryQueue(ctx)
	require.EqualValues(t, 2, count)

	var statuses []string
	rows, err := appDB.Pool().Query(ctx, `
		SELECT status FROM push_retry_queue WHERE fcm_token IN ('tok-pending','tok-retry') ORDER BY fcm_token
	`)
	require.NoError(t, err)
	defer rows.Close()
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		statuses = append(statuses, s)
	}
	require.Equal(t, []string{pushStatusPermanentlyFailed, pushStatusPermanentlyFailed}, statuses)
}

func TestCleanup_ProcessingLeaseActiveIsNotTouched(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	now := time.Now()
	id := uuid.New()

	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO push_retry_queue
			(id, notification_id, recipient_id, fcm_token, attempts, max_attempts,
			 next_attempt_at, expires_at, title, body, data, status)
		VALUES ($1,$2,$3,'tok-processing-live',1,10,$4,$5,'T','B','{}','processing')
	`, id, uuid.New(), uuid.New(), now.Add(5*time.Minute), now.Add(-time.Second))
	require.NoError(t, err)

	cw := NewCleanupWorker(appDB, zap.NewNop())
	require.Zero(t, cw.cleanupPushRetryQueue(ctx))

	var status string
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT status FROM push_retry_queue WHERE id=$1`, id).Scan(&status))
	require.Equal(t, pushStatusProcessing, status, "a live processing lease must not be cleaned")
}

func TestCleanup_ProcessingLeaseExpiredBecomesPermanent(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	now := time.Now()
	id := uuid.New()

	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO push_retry_queue
			(id, notification_id, recipient_id, fcm_token, attempts, max_attempts,
			 next_attempt_at, expires_at, title, body, data, status)
		VALUES ($1,$2,$3,'tok-processing-dead',1,10,$4,$5,'T','B','{}','processing')
	`, id, uuid.New(), uuid.New(), now.Add(-time.Minute), now.Add(-time.Minute))
	require.NoError(t, err)

	cw := NewCleanupWorker(appDB, zap.NewNop())
	require.EqualValues(t, 1, cw.cleanupPushRetryQueue(ctx))

	var status string
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT status FROM push_retry_queue WHERE id=$1`, id).Scan(&status))
	require.Equal(t, pushStatusPermanentlyFailed, status)
}

func TestCleanup_SkipsRowLockedByWorker(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	now := time.Now()
	id := uuid.New()

	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO push_retry_queue
			(id, notification_id, recipient_id, fcm_token, attempts, max_attempts,
			 next_attempt_at, expires_at, title, body, data, status)
		VALUES ($1,$2,$3,'tok-locked',0,10,$4,$5,'T','B','{}','retry_pending')
	`, id, uuid.New(), uuid.New(), now.Add(-time.Minute), now.Add(-time.Minute))
	require.NoError(t, err)

	tx, err := appDB.Pool().Begin(ctx)
	require.NoError(t, err)
	var locked uuid.UUID
	require.NoError(t, tx.QueryRow(ctx,
		`SELECT id FROM push_retry_queue WHERE id=$1 FOR UPDATE`, id).Scan(&locked))

	var wg sync.WaitGroup
	wg.Add(1)
	var cleaned int64
	go func() {
		defer wg.Done()
		cw := NewCleanupWorker(appDB, zap.NewNop())
		cleaned = cw.cleanupPushRetryQueue(ctx)
	}()
	wg.Wait()

	require.Zero(t, cleaned, "cleanup must skip a row locked by an active worker")
	require.NoError(t, tx.Rollback(ctx))

	var status string
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT status FROM push_retry_queue WHERE id=$1`, id).Scan(&status))
	require.Equal(t, pushStatusRetryPending, status)
}

func TestCleanup_ProviderAcceptedRetentionButTerminalKept(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	now := time.Now()
	oldAcc := uuid.New()
	oldFailed := uuid.New()

	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO push_retry_queue
			(id, notification_id, recipient_id, fcm_token, attempts, max_attempts,
			 next_attempt_at, expires_at, title, body, data, status, updated_at)
		VALUES
			($1,$2,$3,'tok-accepted-old',1,10,$4,$4,'T','B','{}','provider_accepted',$6),
			($5,$7,$8,'tok-failed-old',1,10,$4,$4,'T','B','{}','permanently_failed',$6)
	`,
		oldAcc, uuid.New(), uuid.New(), now.Add(-40*24*time.Hour),
		oldFailed, now.Add(-40*24*time.Hour), uuid.New(), uuid.New(),
	)
	require.NoError(t, err)

	cw := NewCleanupWorker(appDB, zap.NewNop())
	require.EqualValues(t, 1, cw.cleanupPushRetryQueue(ctx))

	var accepted, failed int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM push_retry_queue WHERE id=$1`, oldAcc).Scan(&accepted))
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM push_retry_queue WHERE id=$1`, oldFailed).Scan(&failed))
	require.Zero(t, accepted)
	require.Equal(t, 1, failed)
}

func TestStatusUpdates_RowsAffectedZeroReturnsError(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	w := NewPushRetryWorker(appDB, newTokenSender(), zap.NewNop())

	require.Error(t, w.markProviderAccepted(ctx, uuid.New(), "mid"))
	require.Error(t, w.markRetryPending(ctx, uuid.New(), 1, time.Now(), "x"))
	require.Error(t, w.markPermanentlyFailed(ctx, pushRetryQueueEntry{ID: uuid.New()}, 1, "x", false))
}

func (s *tokenSender) deactivateCallCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deactivateCalls
}

// tokenSender extension for deactivation tests.
func (s *tokenSender) DeactivateToken(ctx context.Context, token string) error {
	s.mu.Lock()
	s.deactivateCalls++
	fail := s.deactivateFailures > 0
	if fail {
		s.deactivateFailures--
	}
	fn := s.deactivateFunc
	s.mu.Unlock()
	if fail {
		return errors.New("injected deactivation failure")
	}
	if fn != nil {
		return fn(ctx, token)
	}
	return nil
}

func TestInvalidToken_DeactivationFailureLeavesDurableObligationAndBlocksReuse(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-invalid", true)

	sender := newTokenSender()
	sender.queue("tok-invalid", notificationentity.TokenPushResult{
		Outcome:            notificationentity.TokenPushPermanent,
		Error:              "invalid token",
		InvalidToken:       true,
		DeactivationFailed: true,
	})
	h := newPerTokenHandler(appDB, sender, NewDBPushRetryQueue(appDB))
	info := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())

	w := NewPushRetryWorker(appDB, sender, zap.NewNop())
	require.NoError(t, w.ManualProcess(ctx))

	entry := obligationByToken(t, obligationsForNotification(t, ctx, appDB, info.notificationID), "tok-invalid")
	require.Equal(t, pushStatusPermanentlyFailed, entry.Status)
	require.True(t, entry.TokenDeactivationPending)

	// New notification must NOT create an obligation for the pending token.
	second := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())
	require.Zero(t, len(obligationsForNotification(t, ctx, appDB, second.notificationID)),
		"token with pending deactivation must not be used again")
}

func getDeactivationSchedule(t *testing.T, ctx context.Context, appDB *dbpkg.DB, notificationID uuid.UUID, token string) (int, time.Time) {
	t.Helper()
	var attempts int
	var next time.Time
	require.NoError(t, appDB.Pool().QueryRow(ctx, `
		SELECT token_deactivation_attempts, token_deactivation_next_at
		FROM push_retry_queue
		WHERE notification_id=$1 AND fcm_token=$2
	`, notificationID, token).Scan(&attempts, &next))
	return attempts, next
}

func TestInvalidToken_DeactivationBackoffSchedule(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-invalid", true)

	sender := newTokenSender()
	sender.deactivateFailures = 10
	sender.queue("tok-invalid", notificationentity.TokenPushResult{
		Outcome:            notificationentity.TokenPushPermanent,
		Error:              "invalid token",
		InvalidToken:       true,
		DeactivationFailed: true,
	})
	h := newPerTokenHandler(appDB, sender, NewDBPushRetryQueue(appDB))
	info := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())
	w := NewPushRetryWorker(appDB, sender, zap.NewNop())
	require.NoError(t, w.ManualProcess(ctx))

	attempts, next := getDeactivationSchedule(t, ctx, appDB, info.notificationID, "tok-invalid")
	require.Equal(t, 1, attempts)
	require.WithinDuration(t, time.Now().Add(1*time.Minute), next, 5*time.Second,
		"first deactivation failure schedules +1 minute")

	expected := []time.Duration{5 * time.Minute, 15 * time.Minute, time.Hour, time.Hour}
	for i, want := range expected {
		_, err := appDB.Pool().Exec(ctx, `
			UPDATE push_retry_queue
			SET token_deactivation_next_at = NOW()
			WHERE notification_id=$1 AND fcm_token=$2
		`, info.notificationID, "tok-invalid")
		require.NoError(t, err)
		require.NoError(t, w.ManualProcess(ctx))

		attempts, next = getDeactivationSchedule(t, ctx, appDB, info.notificationID, "tok-invalid")
		require.Equal(t, i+2, attempts)
		require.WithinDuration(t, time.Now().Add(want), next, 5*time.Second,
			"failure %d must schedule %s", i+2, want)
	}

	// Not due: no repeated attempt every 30s.
	callsBefore := sender.deactivateCallCount()
	require.NoError(t, w.ManualProcess(ctx))
	require.Equal(t, callsBefore, sender.deactivateCallCount())
}

func makeDeactivationDue(t *testing.T, ctx context.Context, appDB *dbpkg.DB, notificationID uuid.UUID, token string) {
	t.Helper()
	_, err := appDB.Pool().Exec(ctx, `
		UPDATE push_retry_queue
		SET token_deactivation_next_at = NOW()
		WHERE notification_id=$1 AND fcm_token=$2
	`, notificationID, token)
	require.NoError(t, err)
}

func TestInvalidToken_DeactivationRetrySucceedsAfterRecovery(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-invalid", true)

	sender := newTokenSender()
	sender.deactivateFailures = 1
	sender.deactivateFunc = func(ctx context.Context, token string) error {
		_, err := appDB.Pool().Exec(ctx,
			`UPDATE fcm_tokens SET is_active=false, updated_at=NOW() WHERE token=$1`, token)
		return err
	}
	sender.queue("tok-invalid", notificationentity.TokenPushResult{
		Outcome:            notificationentity.TokenPushPermanent,
		Error:              "invalid token",
		InvalidToken:       true,
		DeactivationFailed: true,
	})
	h := newPerTokenHandler(appDB, sender, NewDBPushRetryQueue(appDB))
	info := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())

	w := NewPushRetryWorker(appDB, sender, zap.NewNop())
	require.NoError(t, w.ManualProcess(ctx)) // push terminal; deactivation attempt fails
	entry := obligationByToken(t, obligationsForNotification(t, ctx, appDB, info.notificationID), "tok-invalid")
	require.True(t, entry.TokenDeactivationPending)

	// Next worker tick retries deactivation; this attempt fails and must keep
	// the durable obligation.
	makeDeactivationDue(t, ctx, appDB, info.notificationID, "tok-invalid")
	require.NoError(t, w.ManualProcess(ctx))
	entry = obligationByToken(t, obligationsForNotification(t, ctx, appDB, info.notificationID), "tok-invalid")
	require.True(t, entry.TokenDeactivationPending)

	// Following tick retries again; DB is healthy and the token is deactivated.
	makeDeactivationDue(t, ctx, appDB, info.notificationID, "tok-invalid")
	require.NoError(t, w.ManualProcess(ctx))
	entry = obligationByToken(t, obligationsForNotification(t, ctx, appDB, info.notificationID), "tok-invalid")
	require.False(t, entry.TokenDeactivationPending)
	var active bool
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT is_active FROM fcm_tokens WHERE token='tok-invalid'`).Scan(&active))
	require.False(t, active, "invalid token must be deactivated after recovery")
}

func TestInvalidToken_ConcurrentDeactivationIsIdempotent(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-invalid", true)

	sender := newTokenSender()
	sender.deactivateFunc = func(ctx context.Context, token string) error {
		_, err := appDB.Pool().Exec(ctx,
			`UPDATE fcm_tokens SET is_active=false, updated_at=NOW() WHERE token=$1`, token)
		return err
	}
	sender.queue("tok-invalid", notificationentity.TokenPushResult{
		Outcome:            notificationentity.TokenPushPermanent,
		Error:              "invalid token",
		InvalidToken:       true,
		DeactivationFailed: true,
	})
	h := newPerTokenHandler(appDB, sender, NewDBPushRetryQueue(appDB))
	info := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())

	w := NewPushRetryWorker(appDB, sender, zap.NewNop())
	require.NoError(t, w.ManualProcess(ctx))
	makeDeactivationDue(t, ctx, appDB, info.notificationID, "tok-invalid")

	w1 := NewPushRetryWorker(appDB, sender, zap.NewNop())
	w2 := NewPushRetryWorker(appDB, sender, zap.NewNop())
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _ = w1.ManualProcess(ctx) }()
	go func() { defer wg.Done(); _ = w2.ManualProcess(ctx) }()
	wg.Wait()

	entry := obligationByToken(t, obligationsForNotification(t, ctx, appDB, info.notificationID), "tok-invalid")
	require.False(t, entry.TokenDeactivationPending)
	var active bool
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT is_active FROM fcm_tokens WHERE token='tok-invalid'`).Scan(&active))
	require.False(t, active)
}

func TestInvalidToken_ReplayInactiveTokenRejected(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-invalid", false)

	sender := newTokenSender()
	h := newPerTokenHandler(appDB, sender, NewDBPushRetryQueue(appDB))
	info := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())
	// No obligation should exist for an inactive token.
	require.Zero(t, len(obligationsForNotification(t, ctx, appDB, info.notificationID)))

	// Seed a terminal row directly for the inactive token and prove replay rejects it.
	id := uuid.New()
	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO push_retry_queue
			(id, notification_id, recipient_id, fcm_token, attempts, max_attempts,
			 next_attempt_at, expires_at, title, body, data, status)
		VALUES ($1,$2,$3,'tok-invalid',10,10,NOW(),NOW()+INTERVAL '24 hours','T','B','{}','permanently_failed')
	`, id, info.notificationID, recipient)
	require.NoError(t, err)

	queue := NewDBPushRetryQueue(appDB)
	replayed, err := queue.ReplayPushFailure(ctx, id)
	require.NoError(t, err)
	require.False(t, replayed)
}
