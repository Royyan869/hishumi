//go:build integration

package worker

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/platform/outbox"
	outboxRepoPkg "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// Batch 6C — PROMOTION OUTBOX → DISPATCHER → NOTIFICATION PERSISTENCE.
//
// Drives the REAL canonical outbox worker, the REAL dispatcher registration,
// the REAL notification repository and a REAL PostgreSQL database for the five
// new promotion.campaign.* events. Proves every new event is consumed, lands
// on the seller with promotion-list routing data, and deduplicates on worker
// redelivery. The copy itself (Indonesian, consistent across push and in-app)
// is pinned by TestPromotion6C_CopyIsConsistent; the HTTP content surface by
// the notification_handler promotion tests.

type promotionNotifFixture struct {
	tdb     *testdb.TestDB
	appDB   *dbpkg.DB
	worker  *OutboxWorker
	handler *NotificationEventHandler
	outbox  *outboxRepoPkg.OutboxRepository
	seller  uuid.UUID
}

func newPromotionNotifFixture(t *testing.T) *promotionNotifFixture {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	appDB := dbpkg.NewFromPool(tdb.Pool())

	worker := NewOutboxWorker(appDB, zap.NewNop(), DefaultOutboxWorkerConfig())
	_, handler := worker.SetupNotificationHandlers(appDB, nil, nil, nil, nil)

	seller := uuid.New()
	_, err := appDB.Pool().Exec(context.Background(),
		`INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
		 VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())`,
		seller, "fb-"+seller.String(), seller.String()+"@promotion.test",
	)
	require.NoError(t, err)

	return &promotionNotifFixture{
		tdb: tdb, appDB: appDB, worker: worker, handler: handler,
		outbox: outboxRepoPkg.NewOutboxRepository(appDB), seller: seller,
	}
}

func (f *promotionNotifFixture) emit(t *testing.T, eventType string, contractID uuid.UUID, p PromotionCampaignPayload) uuid.UUID {
	t.Helper()
	payload, err := json.Marshal(p)
	require.NoError(t, err)
	var eventID uuid.UUID
	require.NoError(t, f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		if err := f.outbox.Append(context.Background(), tx, outbox.NewEnvelope(eventType, contractID, payload)); err != nil {
			return err
		}
		return tx.QueryRow(context.Background(),
			`SELECT id FROM outbox WHERE idempotency_key = $1`,
			eventType+"."+contractID.String()).Scan(&eventID)
	}))
	return eventID
}

func (f *promotionNotifFixture) redeliver(t *testing.T, eventID uuid.UUID) {
	t.Helper()
	_, err := f.appDB.Pool().Exec(context.Background(), `
		UPDATE outbox
		SET status = 'pending', retry_count = 0, next_attempt_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, eventID)
	require.NoError(t, err)
	f.worker.processOutboxBatch()
}

func (f *promotionNotifFixture) countFor(t *testing.T, userID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, f.appDB.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM notifications WHERE recipient_id = $1`, userID).Scan(&n))
	return n
}

type promotionNotifRow struct {
	Type     string
	EntityID uuid.UUID
	Data     map[string]interface{}
}

func (f *promotionNotifFixture) rowsByType(t *testing.T, userID uuid.UUID, notifyType string) []promotionNotifRow {
	t.Helper()
	rows, err := f.appDB.Pool().Query(context.Background(),
		`SELECT type, entity_id, data FROM notifications WHERE recipient_id = $1 AND type = $2 ORDER BY created_at`,
		userID, notifyType)
	require.NoError(t, err)
	defer rows.Close()
	var out []promotionNotifRow
	for rows.Next() {
		var rec promotionNotifRow
		require.NoError(t, rows.Scan(&rec.Type, &rec.EntityID, &rec.Data))
		out = append(out, rec)
	}
	require.NoError(t, rows.Err())
	return out
}

func TestPromotion6C_AllFiveEvents_DeliveredWithListRouting(t *testing.T) {
	f := newPromotionNotifFixture(t)

	cases := []struct {
		eventType string
		status    string
	}{
		{"promotion.campaign.activated", "active"},
		{"promotion.campaign.funding_expired", "finalized"},
		{"promotion.campaign.admin_stopped", "finalized"},
		{"promotion.campaign.completed", "finalized"},
		{"promotion.campaign.auto_paused", "paused"},
	}

	eventIDs := make([]uuid.UUID, 0, len(cases))
	contractIDs := make([]uuid.UUID, 0, len(cases))
	for _, tc := range cases {
		contractID := uuid.New()
		eventIDs = append(eventIDs, f.emit(t, tc.eventType, contractID, PromotionCampaignPayload{
			ContractID: contractID.String(),
			SellerID:   f.seller.String(),
			Kind:       "internal",
			Status:     tc.status,
		}))
		contractIDs = append(contractIDs, contractID)
	}

	f.worker.processOutboxBatch()

	require.Equal(t, len(cases), f.countFor(t, f.seller))
	for i, tc := range cases {
		rows := f.rowsByType(t, f.seller, tc.eventType)
		require.Len(t, rows, 1, "event %s must insert exactly one notification", tc.eventType)
		assert.Equal(t, contractIDs[i], rows[0].EntityID)
		// Promotion-list routing data (never analytics): the contract
		// reference the list screen re-reads backend truth from.
		assert.Equal(t, contractIDs[i].String(), rows[0].Data["promotionContractId"])
		assert.Equal(t, "internal", rows[0].Data["kind"])
		assert.Equal(t, tc.status, rows[0].Data["status"])
	}

	// Duplicate worker delivery must not create duplicate notifications.
	for _, eventID := range eventIDs {
		f.redeliver(t, eventID)
	}
	assert.Equal(t, len(cases), f.countFor(t, f.seller),
		"redelivery of every event must still leave exactly one notification each")
}

func TestPromotion6C_ExistingReviewEvents_RemainCorrect(t *testing.T) {
	f := newPromotionNotifFixture(t)

	submittedID := uuid.New()
	f.emit(t, "promotion.campaign.submitted", submittedID, PromotionCampaignPayload{
		ContractID: submittedID.String(), SellerID: f.seller.String(),
		Kind: "internal", Status: "pending_review",
	})
	approvedID := uuid.New()
	f.emit(t, "promotion.campaign.approved", approvedID, PromotionCampaignPayload{
		ContractID: approvedID.String(), SellerID: f.seller.String(),
		Kind: "internal", Status: "prepared",
		RequiresPayment: true, AmountDueRupiah: 20000, FundingExpiresAt: "2026-12-31T00:00:00Z",
	})
	rejectedID := uuid.New()
	f.emit(t, "promotion.campaign.rejected", rejectedID, PromotionCampaignPayload{
		ContractID: rejectedID.String(), SellerID: f.seller.String(),
		Kind: "internal", Status: "rejected", RejectionReason: "Konten tidak sesuai",
	})

	f.worker.processOutboxBatch()

	require.Equal(t, 3, f.countFor(t, f.seller))

	submitted := f.rowsByType(t, f.seller, "promotion.campaign.submitted")
	require.Len(t, submitted, 1)
	assert.Equal(t, submittedID, submitted[0].EntityID)

	approved := f.rowsByType(t, f.seller, "promotion.campaign.approved")
	require.Len(t, approved, 1)
	assert.Equal(t, true, approved[0].Data["requiresPayment"])
	assert.Equal(t, "2026-12-31T00:00:00Z", approved[0].Data["fundingExpiresAt"])

	rejected := f.rowsByType(t, f.seller, "promotion.campaign.rejected")
	require.Len(t, rejected, 1)
	assert.Equal(t, "Konten tidak sesuai", rejected[0].Data["reason"])
}
