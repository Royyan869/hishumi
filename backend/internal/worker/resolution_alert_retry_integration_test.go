//go:build integration

package worker

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	alertapp "github.com/hishumi/backend/internal/platform/alert/application"
	alertentity "github.com/hishumi/backend/internal/platform/alert/entity"
	alertrepoimpl "github.com/hishumi/backend/internal/platform/alert/infrastructure/repository"
)

// failFirstResolutionAlertCreator delegates to the real AlertService but fails
// the first N CreateAlert calls. It proves the outbox retry path when the T5B
// alert consumer fails AFTER the T5A notification consumer already committed.
type failFirstResolutionAlertCreator struct {
	delegate ResolutionAlertCreator

	mu       sync.Mutex
	attempts int
	failures int
}

func (f *failFirstResolutionAlertCreator) CreateAlert(
	ctx context.Context,
	alertType alertentity.AlertType,
	severity alertentity.AlertSeverity,
	entityType string,
	entityID uuid.UUID,
	message string,
	metadata alertentity.AlertMetadata,
	groupKey *string,
) (*alertapp.CreateAlertResult, error) {
	f.mu.Lock()
	f.attempts++
	failNow := f.attempts <= f.failures
	f.mu.Unlock()

	if failNow {
		return nil, assert.AnError
	}
	return f.delegate.CreateAlert(ctx, alertType, severity, entityType, entityID, message, metadata, groupKey)
}

func (f *failFirstResolutionAlertCreator) attemptCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.attempts
}

func (f *resolutionNotifFixture) resolutionAlertCount(t *testing.T, caseID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, f.appDB.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM system_alerts
		 WHERE entity_type = 'resolution_case' AND entity_id = $1`,
		caseID).Scan(&n))
	return n
}

func (f *resolutionNotifFixture) outboxState(t *testing.T, eventID uuid.UUID) (string, int) {
	t.Helper()
	var status string
	var retryCount int
	require.NoError(t, f.appDB.Pool().QueryRow(context.Background(),
		`SELECT status, retry_count FROM outbox WHERE id = $1`, eventID).
		Scan(&status, &retryCount))
	return status, retryCount
}

// T5 INTEGRATION — fanout ordering and retry idempotency.
//
// 1. notification handler succeeds and commits the buyer notification
// 2. alert handler fails, so the outbox event remains retryable
// 3. replay inserts no duplicate notification and creates the missing alert
// 4. a further replay keeps exactly one notification and one active alert.
func TestResolutionAlertIntegration_NotificationFirstThenAlertRetry(t *testing.T) {
	f := newResolutionNotifFixture(t, uuid.New())

	realAlerts := alertapp.NewAlertService(
		f.appDB,
		alertrepoimpl.NewAlertRepository(),
		zap.NewNop(),
	)
	flaky := &failFirstResolutionAlertCreator{delegate: realAlerts, failures: 1}
	f.worker.SetupResolutionAlertHandler(flaky)

	caseID, orderID := uuid.New(), uuid.New()
	p := ResolutionPayload{
		CaseID: caseID.String(), OrderID: orderID.String(),
		BuyerID: f.buyer.String(), SellerID: f.seller.String(),
		Status: "admin_review", Decision: "rejected",
	}
	eventID := f.emit(t, "resolution.seller_responded", caseID, p)

	// First dispatch: T5A notification commits, T5B alert fails.
	f.worker.processOutboxBatch()

	assert.Equal(t, 1, f.countFor(t, f.buyer),
		"notification handler must execute first and persist its row")
	assert.Zero(t, f.resolutionAlertCount(t, caseID),
		"failed alert must not create a partial alert row")
	// The outbox repository labels a handler failure as "failed" with an
	// incremented retry_count and a future next_attempt_at; it is still eligible
	// for the retry loop (dead_letter is the terminal state).
	status, retryCount := f.outboxState(t, eventID)
	assert.Equal(t, "failed", status, "alert failure must leave the event retryable")
	assert.GreaterOrEqual(t, retryCount, 1)

	// Retry: notification deduplicates at the DB unique constraint, alert now succeeds.
	f.redeliver(t, eventID)

	assert.Equal(t, 1, f.countFor(t, f.buyer),
		"replaying the event must not duplicate the committed notification")
	assert.Equal(t, 1, f.resolutionAlertCount(t, caseID),
		"retry must create the missing Resolution alert")
	assert.Equal(t, 2, flaky.attemptCount(), "alert consumer must be retried exactly once")
}

func TestResolutionAlertIntegration_ReplayAfterSuccessDoesNotDuplicate(t *testing.T) {
	f := newResolutionNotifFixture(t, uuid.New())

	realAlerts := alertapp.NewAlertService(
		f.appDB,
		alertrepoimpl.NewAlertRepository(),
		zap.NewNop(),
	)
	f.worker.SetupResolutionAlertHandler(realAlerts)

	caseID, orderID := uuid.New(), uuid.New()
	p := ResolutionPayload{
		CaseID: caseID.String(), OrderID: orderID.String(),
		BuyerID: f.buyer.String(), SellerID: f.seller.String(),
		Status: "admin_review", Decision: "rejected",
	}
	eventID := f.emit(t, "resolution.seller_responded", caseID, p)

	f.worker.processOutboxBatch()
	assert.Equal(t, 1, f.countFor(t, f.buyer))
	assert.Equal(t, 1, f.resolutionAlertCount(t, caseID))

	// Force a full redelivery with both consumers success-path replayed.
	f.redeliver(t, eventID)
	f.redeliver(t, eventID)

	assert.Equal(t, 1, f.countFor(t, f.buyer),
		"notification must deduplicate on repeated success replay")
	assert.Equal(t, 1, f.resolutionAlertCount(t, caseID),
		"alert dedup must keep exactly one active alert per case/class")
}
