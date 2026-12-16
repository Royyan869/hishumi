//go:build integration

// Step 7D-2 proofs: one durable obligation per (notification, FCM token).
package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	notificationrepository "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"go.uber.org/zap"
)

type staticNotificationStatus struct{}

func (staticNotificationStatus) GetStatus(context.Context, uuid.UUID) (string, error) {
	return "active", nil
}

type tokenSender struct {
	mu                 sync.Mutex
	outcomes           map[string][]notificationentity.TokenPushResult
	calls              map[string]int
	delay              time.Duration
	deactivateCalls    int
	deactivateFailures int
	deactivateFunc     func(context.Context, string) error
}

func newTokenSender() *tokenSender {
	return &tokenSender{
		outcomes: map[string][]notificationentity.TokenPushResult{},
		calls:    map[string]int{},
	}
}

func (s *tokenSender) queue(token string, results ...notificationentity.TokenPushResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outcomes[token] = append(s.outcomes[token], results...)
}

func (s *tokenSender) SendTokenNotification(
	_ context.Context,
	_ interface{},
	_, _, token string,
) notificationentity.TokenPushResult {
	s.mu.Lock()
	s.calls[token]++
	var result notificationentity.TokenPushResult
	if queue := s.outcomes[token]; len(queue) > 0 {
		result = queue[0]
		s.outcomes[token] = queue[1:]
	} else {
		result = notificationentity.TokenPushResult{Outcome: notificationentity.TokenPushAccepted, MessageID: "mid-" + token}
	}
	delay := s.delay
	s.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	return result
}

func (s *tokenSender) SendNotification(context.Context, interface{}, interface{}, string, string) error {
	return nil
}

func (s *tokenSender) callCount(token string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[token]
}

type failingDispatchQueue struct{}

func (failingDispatchQueue) EnqueueTokenObligationsTx(context.Context, dbpkg.Tx, uuid.UUID, uuid.UUID, string, string, map[string]interface{}) error {
	return errors.New("injected obligation enqueue failure")
}

func setupPerTokenDB(t *testing.T) (*testdb.TestDB, *dbpkg.DB) {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	return tdb, dbpkg.NewFromPool(tdb.Pool())
}

func insertTokenUser(t *testing.T, ctx context.Context, appDB *dbpkg.DB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, phone_verified, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), true, 'active', NOW(), NOW())
	`, id, id.String(), id.String()+"@test.invalid")
	require.NoError(t, err)
	return id
}

func insertFCMToken(t *testing.T, ctx context.Context, appDB *dbpkg.DB, userID uuid.UUID, token string, active bool) {
	t.Helper()
	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO fcm_tokens (user_id, token, device_id, is_active)
		VALUES ($1, $2, $3, $4)
	`, userID, token, "device-"+token, active)
	require.NoError(t, err)
}

func newPerTokenHandler(appDB *dbpkg.DB, sender PushSender, queue PushDispatchQueue) *NotificationEventHandler {
	h := NewNotificationEventHandler(
		appDB,
		nil,
		notificationrepository.NewNotificationRepository(),
		sender,
		staticNotificationStatus{},
		zap.NewNop(),
	)
	h.SetPushDispatchQueue(queue)
	return h
}

func insertPerTokenNotification(
	t *testing.T,
	ctx context.Context,
	h *NotificationEventHandler,
	recipientID uuid.UUID,
	notifyType notificationentity.NotificationType,
	entityID uuid.UUID,
) notificationInfo {
	t.Helper()
	info, err := h.insertNotificationWithPolicy(
		ctx, recipientID, notificationentity.SystemActor(), notifyType, entityID,
		map[string]interface{}{"sessionId": entityID.String()},
	)
	require.NoError(t, err)
	return info
}

func countNotificationRows(t *testing.T, ctx context.Context, appDB *dbpkg.DB, recipientID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM notifications WHERE recipient_id = $1`, recipientID).Scan(&n))
	return n
}

func obligationsForNotification(t *testing.T, ctx context.Context, appDB *dbpkg.DB, notificationID uuid.UUID) []pushRetryQueueEntry {
	t.Helper()
	rows, err := appDB.Pool().Query(ctx, `
		SELECT id, notification_id, recipient_id, fcm_token,
		       attempts, next_attempt_at, expires_at, title, body, data,
		       status, provider_message_id, last_attempt_at, token_deactivation_pending
		FROM push_retry_queue
		WHERE notification_id = $1
		ORDER BY fcm_token
	`, notificationID)
	require.NoError(t, err)
	defer rows.Close()

	var out []pushRetryQueueEntry
	for rows.Next() {
		var e pushRetryQueueEntry
		require.NoError(t, rows.Scan(
			&e.ID, &e.NotificationID, &e.RecipientID, &e.FCMToken,
			&e.Attempts, &e.NextAttemptAt, &e.ExpiresAt,
			&e.Title, &e.Body, &e.Data, &e.Status,
			&e.ProviderMessageID, &e.LastAttemptAt, &e.TokenDeactivationPending,
		))
		out = append(out, e)
	}
	require.NoError(t, rows.Err())
	return out
}

func obligationByToken(t *testing.T, entries []pushRetryQueueEntry, token string) pushRetryQueueEntry {
	t.Helper()
	for _, e := range entries {
		if e.FCMToken == token {
			return e
		}
	}
	t.Fatalf("no obligation for token %s", token)
	return pushRetryQueueEntry{}
}

func TestPerTokenObligations_AtomicCreationAndInactiveTokenExclusion(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-a", true)
	insertFCMToken(t, ctx, appDB, recipient, "tok-b", true)
	insertFCMToken(t, ctx, appDB, recipient, "tok-inactive", false)

	queue := NewDBPushRetryQueue(appDB)
	h := newPerTokenHandler(appDB, newTokenSender(), queue)
	info := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())

	require.Equal(t, 1, countNotificationRows(t, ctx, appDB, recipient))
	obligations := obligationsForNotification(t, ctx, appDB, info.notificationID)
	require.Len(t, obligations, 2, "one obligation per active token only")
	for _, o := range obligations {
		require.Equal(t, pushStatusPending, o.Status)
	}
}

func TestPerTokenObligations_RollbackLeavesNothing(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-a", true)

	h := newPerTokenHandler(appDB, newTokenSender(), failingDispatchQueue{})
	_, err := h.insertNotificationWithPolicy(
		ctx, recipient, notificationentity.SystemActor(), "negotiation.cancelled", uuid.New(),
		map[string]interface{}{},
	)
	require.Error(t, err)
	require.Zero(t, countNotificationRows(t, ctx, appDB, recipient))
}

func TestPerTokenObligations_PartialSuccessRetriesOnlyFailedToken(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-ok", true)
	insertFCMToken(t, ctx, appDB, recipient, "tok-retry", true)

	sender := newTokenSender()
	sender.queue("tok-retry", notificationentity.TokenPushResult{
		Outcome: notificationentity.TokenPushRetryable,
		Error:   "UNAVAILABLE: temporary",
	})
	h := newPerTokenHandler(appDB, sender, NewDBPushRetryQueue(appDB))
	info := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())

	w := NewPushRetryWorker(appDB, sender, zap.NewNop())
	require.NoError(t, w.ManualProcess(ctx))

	entries := obligationsForNotification(t, ctx, appDB, info.notificationID)
	okEntry := obligationByToken(t, entries, "tok-ok")
	retryEntry := obligationByToken(t, entries, "tok-retry")
	require.Equal(t, pushStatusProviderAccepted, okEntry.Status)
	require.NotNil(t, okEntry.ProviderMessageID)
	require.Equal(t, pushStatusRetryPending, retryEntry.Status)
	require.Equal(t, 1, retryEntry.Attempts)
	require.Equal(t, 1, sender.callCount("tok-ok"))
	require.Equal(t, 1, sender.callCount("tok-retry"))

	// Make only the failed token due; success must not be sent again.
	_, err := appDB.Pool().Exec(ctx,
		`UPDATE push_retry_queue SET next_attempt_at = NOW() WHERE id = $1`, retryEntry.ID)
	require.NoError(t, err)
	require.NoError(t, w.ManualProcess(ctx))

	require.Equal(t, 1, sender.callCount("tok-ok"), "provider_accepted token must not be resent")
	require.Equal(t, 2, sender.callCount("tok-retry"))
	entries = obligationsForNotification(t, ctx, appDB, info.notificationID)
	require.Equal(t, pushStatusProviderAccepted, obligationByToken(t, entries, "tok-retry").Status)
}

func TestPerTokenObligations_PermanentAndInvalidTokensAreTerminal(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-invalid", true)
	insertFCMToken(t, ctx, appDB, recipient, "tok-permanent", true)

	sender := newTokenSender()
	sender.queue("tok-invalid", notificationentity.TokenPushResult{
		Outcome: notificationentity.TokenPushPermanent, Error: "invalid token",
	})
	sender.queue("tok-permanent", notificationentity.TokenPushResult{
		Outcome: notificationentity.TokenPushPermanent, Error: "sender mismatch",
	})
	h := newPerTokenHandler(appDB, sender, NewDBPushRetryQueue(appDB))
	info := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())

	w := NewPushRetryWorker(appDB, sender, zap.NewNop())
	require.NoError(t, w.ManualProcess(ctx))

	entries := obligationsForNotification(t, ctx, appDB, info.notificationID)
	for _, token := range []string{"tok-invalid", "tok-permanent"} {
		e := obligationByToken(t, entries, token)
		require.Equal(t, pushStatusPermanentlyFailed, e.Status)
		require.NotNil(t, e.LastAttemptAt)
	}
	require.Equal(t, 1, sender.callCount("tok-invalid"))
	require.Equal(t, 1, sender.callCount("tok-permanent"))

	// A second run must not retry terminal rows.
	require.NoError(t, w.ManualProcess(ctx))
	require.Equal(t, 1, sender.callCount("tok-invalid"))
	require.Equal(t, 1, sender.callCount("tok-permanent"))
}

func TestPerTokenObligations_RetrySucceedsAfterProviderRecovery(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-a", true)

	sender := newTokenSender()
	sender.queue("tok-a", notificationentity.TokenPushResult{
		Outcome: notificationentity.TokenPushRetryable, Error: "UNAVAILABLE",
	})
	h := newPerTokenHandler(appDB, sender, NewDBPushRetryQueue(appDB))
	info := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())

	w := NewPushRetryWorker(appDB, sender, zap.NewNop())
	require.NoError(t, w.ManualProcess(ctx))
	entry := obligationByToken(t, obligationsForNotification(t, ctx, appDB, info.notificationID), "tok-a")
	require.Equal(t, pushStatusRetryPending, entry.Status)

	_, err := appDB.Pool().Exec(ctx, `UPDATE push_retry_queue SET next_attempt_at = NOW() WHERE id = $1`, entry.ID)
	require.NoError(t, err)
	require.NoError(t, w.ManualProcess(ctx))

	entry = obligationByToken(t, obligationsForNotification(t, ctx, appDB, info.notificationID), "tok-a")
	require.Equal(t, pushStatusProviderAccepted, entry.Status)
	require.NotNil(t, entry.ProviderMessageID)
	require.Equal(t, 2, sender.callCount("tok-a"))
}

func TestPerTokenObligations_ConcurrentWorkersDoNotDoubleClaim(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-a", true)

	sender := newTokenSender()
	sender.delay = 50 * time.Millisecond
	h := newPerTokenHandler(appDB, sender, NewDBPushRetryQueue(appDB))
	_ = insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())

	w1 := NewPushRetryWorker(appDB, sender, zap.NewNop())
	w2 := NewPushRetryWorker(appDB, sender, zap.NewNop())
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _ = w1.ManualProcess(ctx) }()
	go func() { defer wg.Done(); _ = w2.ManualProcess(ctx) }()
	wg.Wait()

	require.Equal(t, 1, sender.callCount("tok-a"))
}

func TestPerTokenObligations_CrashAfterClaimRecovers(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-a", true)

	sender := newTokenSender()
	h := newPerTokenHandler(appDB, sender, NewDBPushRetryQueue(appDB))
	info := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())

	// Simulate a worker that claimed the row then died before sending: the row
	// is left processing with an expired lease.
	_, err := appDB.Pool().Exec(ctx, `
		UPDATE push_retry_queue
		SET status = 'processing', next_attempt_at = NOW() - INTERVAL '1 minute'
		WHERE notification_id = $1
	`, info.notificationID)
	require.NoError(t, err)

	w := NewPushRetryWorker(appDB, sender, zap.NewNop())
	require.NoError(t, w.ManualProcess(ctx))
	require.Equal(t, 1, sender.callCount("tok-a"))
	entry := obligationByToken(t, obligationsForNotification(t, ctx, appDB, info.notificationID), "tok-a")
	require.Equal(t, pushStatusProviderAccepted, entry.Status)
}

func TestPerTokenObligations_CrashAfterProviderAcceptanceBeforeStatusMayDuplicate(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-a", true)

	sender := newTokenSender()
	h := newPerTokenHandler(appDB, sender, NewDBPushRetryQueue(appDB))
	info := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())
	entry := obligationByToken(t, obligationsForNotification(t, ctx, appDB, info.notificationID), "tok-a")

	// Provider already accepted one out-of-band attempt, but the process died
	// before persisting provider_accepted. The row is still processing with an
	// expired lease.
	_ = sender.SendTokenNotification(ctx, map[string]interface{}{
		"id":           info.notificationID.String(),
		"recipient_id": recipient.String(),
		"type":         "negotiation.cancelled",
	}, "T", "B", "tok-a")
	_, err := appDB.Pool().Exec(ctx, `
		UPDATE push_retry_queue
		SET status = 'processing', next_attempt_at = NOW() - INTERVAL '1 minute'
		WHERE id = $1
	`, entry.ID)
	require.NoError(t, err)

	w := NewPushRetryWorker(appDB, sender, zap.NewNop())
	require.NoError(t, w.ManualProcess(ctx))

	// At-least-once: the provider is allowed to receive this token twice.
	require.Equal(t, 2, sender.callCount("tok-a"))
	entry = obligationByToken(t, obligationsForNotification(t, ctx, appDB, info.notificationID), "tok-a")
	require.Equal(t, pushStatusProviderAccepted, entry.Status)
}

func TestPerTokenObligations_TerminalRemainsVisibleAndReplayRecoversOnlyThatToken(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-fail", true)
	insertFCMToken(t, ctx, appDB, recipient, "tok-ok", true)

	sender := newTokenSender()
	for i := 0; i < maxPushRetryAttempts+2; i++ {
		sender.queue("tok-fail", notificationentity.TokenPushResult{
			Outcome: notificationentity.TokenPushRetryable,
			Error:   "UNAVAILABLE",
		})
	}
	h := newPerTokenHandler(appDB, sender, NewDBPushRetryQueue(appDB))
	info := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", uuid.New())
	w := NewPushRetryWorker(appDB, sender, zap.NewNop())

	// Drive the failing token to terminal while the other token succeeds.
	require.NoError(t, w.ManualProcess(ctx))
	for i := 0; i < maxPushRetryAttempts; i++ {
		_, err := appDB.Pool().Exec(ctx,
			`UPDATE push_retry_queue SET next_attempt_at = NOW() WHERE notification_id = $1 AND status = 'retry_pending'`,
			info.notificationID)
		require.NoError(t, err)
		require.NoError(t, w.ManualProcess(ctx))
	}
	entries := obligationsForNotification(t, ctx, appDB, info.notificationID)
	failed := obligationByToken(t, entries, "tok-fail")
	require.Equal(t, pushStatusPermanentlyFailed, failed.Status)

	queue := NewDBPushRetryQueue(appDB)
	list, total, err := queue.ListPushFailures(ctx, 1, 20, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, list, 1)
	require.Equal(t, info.notificationID, list[0].NotificationID)

	replayed, err := queue.ReplayPushFailure(ctx, failed.ID)
	require.NoError(t, err)
	require.True(t, replayed)
	require.Equal(t, 1, countNotificationRows(t, ctx, appDB, recipient), "replay must not create a notification")

	// Accepted token replay must be a safe no-op.
	okEntry := obligationByToken(t, entries, "tok-ok")
	replayed, err = queue.ReplayPushFailure(ctx, okEntry.ID)
	require.NoError(t, err)
	require.False(t, replayed)

	// The replayed token can now be delivered.
	sender.mu.Lock()
	sender.outcomes["tok-fail"] = nil
	sender.mu.Unlock()
	require.NoError(t, w.ManualProcess(ctx))
	entries = obligationsForNotification(t, ctx, appDB, info.notificationID)
	require.Equal(t, pushStatusProviderAccepted, obligationByToken(t, entries, "tok-fail").Status)
	require.Equal(t, 1, countNotificationRows(t, ctx, appDB, recipient))
}

func TestPerTokenObligations_DuplicateNotificationDoesNotDuplicateRows(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-a", true)

	h := newPerTokenHandler(appDB, newTokenSender(), NewDBPushRetryQueue(appDB))
	entityID := uuid.New()
	first := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", entityID)
	second := insertPerTokenNotification(t, ctx, h, recipient, "negotiation.cancelled", entityID)
	require.True(t, first.inserted)
	require.False(t, second.inserted)
	require.Len(t, obligationsForNotification(t, ctx, appDB, first.notificationID), 1)
}

func TestPerTokenObligations_IneligibleNotificationCreatesNone(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-a", true)

	h := newPerTokenHandler(appDB, newTokenSender(), NewDBPushRetryQueue(appDB))
	info := insertPerTokenNotification(t, ctx, h, recipient, "user.followed", uuid.New())
	require.False(t, info.allowPush)
	require.Zero(t, len(obligationsForNotification(t, ctx, appDB, info.notificationID)))
}
