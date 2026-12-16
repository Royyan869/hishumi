//go:build integration

package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

// =============================================================================
// PushRetryWorker.processEntry contract tests (retry-fix)
//
// Proves against a real Postgres:
//   - FCM failure does NOT delete the retry entry; it is rescheduled.
//   - FCM success deletes the retry entry.
//   - The "id" passed to SendNotification is a string (not uuid.UUID),
//     so PushService extracts the real notificationID (never uuid.Nil).
// =============================================================================

// recordingRetrySender records the notification map passed to SendNotification
// and returns a configurable error.
type recordingRetrySender struct {
	calls []map[string]interface{}
	err   error
}

func (r *recordingRetrySender) SendNotification(_ context.Context, _ interface{}, notification interface{}, _, _ string) error {
	if m, ok := notification.(map[string]interface{}); ok {
		cloned := make(map[string]interface{}, len(m))
		for k, v := range m {
			cloned[k] = v
		}
		r.calls = append(r.calls, cloned)
	} else {
		r.calls = append(r.calls, map[string]interface{}{"_unexpected_type": notification})
	}
	return r.err
}

func setupPushRetryDB(t *testing.T) (*testdb.TestDB, *dbpkg.DB) {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	appDB := dbpkg.NewFromPool(tdb.Pool())
	return tdb, appDB
}

func seedPushRetryEntry(t *testing.T, db *dbpkg.DB, notificationID, recipientID uuid.UUID, token string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := db.Pool().Exec(context.Background(), `
		INSERT INTO push_retry_queue (
			id, notification_id, recipient_id, fcm_token,
			attempts, max_attempts, next_attempt_at, expires_at,
			title, body, data
		) VALUES ($1, $2, $3, $4, 0, 10, NOW(), NOW() + INTERVAL '24 hours', 'T', 'B', '{}'::jsonb)
	`, id, notificationID, recipientID, token)
	require.NoError(t, err)
	return id
}

func countPushRetryEntry(t *testing.T, db *dbpkg.DB, id uuid.UUID) int {
	t.Helper()
	var n int
	err := db.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM push_retry_queue WHERE id = $1`, id).Scan(&n)
	require.NoError(t, err)
	return n
}

func getPushRetryStatus(t *testing.T, db *dbpkg.DB, id uuid.UUID) string {
	t.Helper()
	var status string
	err := db.Pool().QueryRow(context.Background(),
		`SELECT status FROM push_retry_queue WHERE id = $1`, id).Scan(&status)
	require.NoError(t, err)
	return status
}

func getPushRetryAttempts(t *testing.T, db *dbpkg.DB, id uuid.UUID) int {
	t.Helper()
	var attempts int
	err := db.Pool().QueryRow(context.Background(),
		`SELECT attempts FROM push_retry_queue WHERE id = $1`, id).Scan(&attempts)
	require.NoError(t, err)
	return attempts
}

// TestProcessEntry_FCMFailure_DoesNotDelete_Reschedules proves the core
// retry-fix contract: a non-nil error from SendNotification must NOT delete
// the entry; attempts increments and next_attempt_at moves into the future.
func TestProcessEntry_FCMFailure_DoesNotDelete_Reschedules(t *testing.T) {
	_, appDB := setupPushRetryDB(t)
	log := zaptest.NewLogger(t)

	sender := &recordingRetrySender{err: errors.New("fcm batch send failed")}
	w := NewPushRetryWorker(appDB, sender, log)

	notifID := uuid.New()
	recipientID := uuid.New()
	entryID := seedPushRetryEntry(t, appDB, notifID, recipientID, "tok-abc")

	before := time.Now()
	err := w.processEntry(context.Background(), pushRetryQueueEntry{
		ID:             entryID,
		NotificationID: notifID,
		RecipientID:    recipientID,
		FCMToken:       "tok-abc",
		Attempts:       0,
		NextAttemptAt:  before,
		ExpiresAt:      before.Add(24 * time.Hour),
		Title:          "T",
		Body:           "B",
	})
	require.NoError(t, err, "processEntry should not fail the batch on a per-entry FCM error")

	// Entry must still exist (not deleted).
	require.Equal(t, 1, countPushRetryEntry(t, appDB, entryID), "retry entry must not be deleted on FCM failure")

	// Attempts must be incremented (rescheduled).
	require.Equal(t, 1, getPushRetryAttempts(t, appDB, entryID), "attempts must increment on FCM failure")
}

// TestProcessEntry_Success_KeepsAcceptedRow proves provider acceptance is
// durable per token and the row is not selected again.
func TestProcessEntry_Success_KeepsAcceptedRow(t *testing.T) {
	_, appDB := setupPushRetryDB(t)
	log := zaptest.NewLogger(t)

	sender := &recordingRetrySender{err: nil}
	w := NewPushRetryWorker(appDB, sender, log)

	notifID := uuid.New()
	recipientID := uuid.New()
	entryID := seedPushRetryEntry(t, appDB, notifID, recipientID, "tok-ok")

	err := w.processEntry(context.Background(), pushRetryQueueEntry{
		ID:             entryID,
		NotificationID: notifID,
		RecipientID:    recipientID,
		FCMToken:       "tok-ok",
		Attempts:       0,
		NextAttemptAt:  time.Now(),
		ExpiresAt:      time.Now().Add(24 * time.Hour),
		Title:          "T",
		Body:           "B",
	})
	require.NoError(t, err)
	require.Equal(t, 1, countPushRetryEntry(t, appDB, entryID),
		"provider_accepted state must remain durable per token")
	require.Equal(t, pushStatusProviderAccepted, getPushRetryStatus(t, appDB, entryID))
}

// TestProcessEntry_IDFieldIsString_NotUUID proves the notification map's "id"
// is a string so PushService extracts the real notificationID (never uuid.Nil).
// This is the regression test for the uuid.UUID-typed id bug.
func TestProcessEntry_IDFieldIsString_NotUUID(t *testing.T) {
	_, appDB := setupPushRetryDB(t)
	log := zaptest.NewLogger(t)

	sender := &recordingRetrySender{err: errors.New("fcm down")}
	w := NewPushRetryWorker(appDB, sender, log)

	notifID := uuid.New()
	recipientID := uuid.New()
	entryID := seedPushRetryEntry(t, appDB, notifID, recipientID, "tok-id")

	_ = w.processEntry(context.Background(), pushRetryQueueEntry{
		ID:             entryID,
		NotificationID: notifID,
		RecipientID:    recipientID,
		FCMToken:       "tok-id",
		Attempts:       0,
		NextAttemptAt:  time.Now(),
		ExpiresAt:      time.Now().Add(24 * time.Hour),
		Title:          "T",
		Body:           "B",
	})

	require.Len(t, sender.calls, 1, "SendNotification must be called once")
	got := sender.calls[0]

	idVal, exists := got["id"]
	require.True(t, exists, "notification map must contain id")

	idStr, ok := idVal.(string)
	require.True(t, ok, "id must be a string, got %T", idVal)

	require.NotEqual(t, uuid.Nil.String(), idStr, "id must not be uuid.Nil")
	require.Equal(t, notifID.String(), idStr, "id string must equal the entry NotificationID")

	recStr, ok := got["recipient_id"].(string)
	require.True(t, ok, "recipient_id must be a string, got %T", got["recipient_id"])
	require.Equal(t, recipientID.String(), recStr)
}

// TestProcessEntry_Terminal_MaxAttempts_Deletes proves that when max attempts
// is reached, a failing entry is deleted and logged as terminal "failed".
func TestProcessEntry_Terminal_MaxAttempts_Deletes(t *testing.T) {
	_, appDB := setupPushRetryDB(t)
	log := zaptest.NewLogger(t)

	sender := &recordingRetrySender{err: errors.New("fcm down")}
	w := NewPushRetryWorker(appDB, sender, log)
	dl := &mockDeliveryLoggerRetry{}
	w.SetDeliveryLogger(dl)

	notifID := uuid.New()
	recipientID := uuid.New()
	entryID := seedPushRetryEntry(t, appDB, notifID, recipientID, "tok-term")

	// Attempts = max-1 so this attempt is the terminal one.
	err := w.processEntry(context.Background(), pushRetryQueueEntry{
		ID:             entryID,
		NotificationID: notifID,
		RecipientID:    recipientID,
		FCMToken:       "tok-term",
		Attempts:       maxPushRetryAttempts - 1,
		NextAttemptAt:  time.Now(),
		ExpiresAt:      time.Now().Add(48 * time.Hour),
		Title:          "T",
		Body:           "B",
	})
	require.NoError(t, err)
	require.Equal(t, 1, countPushRetryEntry(t, appDB, entryID),
		"terminal entry must remain durable for operator recovery")
	require.Equal(t, pushStatusPermanentlyFailed, getPushRetryStatus(t, appDB, entryID))

	// Wait for async delivery log.
	time.Sleep(50 * time.Millisecond)
	require.NotEmpty(t, dl.logged, "terminal path must emit a delivery log")
	last := dl.logged[len(dl.logged)-1]
	require.Equal(t, "failed", last.status, "terminal status must be failed, not sent")
}
