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

	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	"github.com/hishumi/backend/internal/platform/outbox"
	outboxRepoPkg "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// T5A — RESOLUTION OUTBOX → DISPATCHER → NOTIFICATION PERSISTENCE.
//
// These tests drive the REAL canonical outbox worker, the REAL dispatcher
// registration, the REAL notification repository and a REAL PostgreSQL
// database. They do not assert runtime delivery from unit mocks.

type resolutionNotifFixture struct {
	tdb     *testdb.TestDB
	appDB   *dbpkg.DB
	worker  *OutboxWorker
	handler *NotificationEventHandler
	outbox  *outboxRepoPkg.OutboxRepository
	buyer   uuid.UUID
	seller  uuid.UUID
	admin1  uuid.UUID
	admin2  uuid.UUID
}

func newResolutionNotifFixture(t *testing.T, admins ...uuid.UUID) *resolutionNotifFixture {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	appDB := dbpkg.NewFromPool(tdb.Pool())

	worker := NewOutboxWorker(appDB, zap.NewNop(), DefaultOutboxWorkerConfig())
	_, handler := worker.SetupNotificationHandlers(appDB, nil, nil, nil, nil)
	if len(admins) > 0 {
		handler.SetCapabilityLister(&mockCapabilityLister{users: map[string][]uuid.UUID{
			resolutionAdminCapability: admins,
		}})
		// The notification actor/recipient FKs are real. Seed the capability
		// holders exactly like real admin users.
		for _, adminID := range admins {
			seedResolutionNotifUserWithID(t, appDB, adminID)
		}
	}

	return &resolutionNotifFixture{
		tdb:     tdb,
		appDB:   appDB,
		worker:  worker,
		handler: handler,
		outbox:  outboxRepoPkg.NewOutboxRepository(appDB),
		buyer:   seedResolutionNotifUser(t, appDB),
		seller:  seedResolutionNotifUser(t, appDB),
		admin1:  firstOrNil(admins, 0),
		admin2:  firstOrNil(admins, 1),
	}
}

func firstOrNil(ids []uuid.UUID, index int) uuid.UUID {
	if index < len(ids) {
		return ids[index]
	}
	return uuid.Nil
}

func seedResolutionNotifUser(t *testing.T, appDB *dbpkg.DB) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	seedResolutionNotifUserWithID(t, appDB, userID)
	return userID
}

func seedResolutionNotifUserWithID(t *testing.T, appDB *dbpkg.DB, userID uuid.UUID) {
	t.Helper()
	_, err := appDB.Pool().Exec(context.Background(),
		`INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
		 VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())`,
		userID, "fb-"+userID.String(), userID.String()+"@resolution.test",
	)
	require.NoError(t, err)
}

func (f *resolutionNotifFixture) emit(t *testing.T, eventType string, caseID uuid.UUID, p ResolutionPayload) uuid.UUID {
	t.Helper()
	payload, err := json.Marshal(p)
	require.NoError(t, err)
	var eventID uuid.UUID
	require.NoError(t, f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		if err := f.outbox.Append(context.Background(), tx, outbox.NewEnvelope(eventType, caseID, payload)); err != nil {
			return err
		}
		return tx.QueryRow(context.Background(),
			`SELECT id FROM outbox WHERE idempotency_key = $1`,
			eventType+"."+caseID.String()).Scan(&eventID)
	}))
	return eventID
}

func (f *resolutionNotifFixture) emitAttempt(t *testing.T, eventType string, caseID, attemptID uuid.UUID, p ResolutionPayload) {
	t.Helper()
	payload, err := json.Marshal(p)
	require.NoError(t, err)
	require.NoError(t, f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		return f.outbox.Append(context.Background(), tx, outbox.NewEnvelopeWithSuffix(eventType, caseID, payload, attemptID.String()))
	}))
}

func (f *resolutionNotifFixture) redeliver(t *testing.T, eventID uuid.UUID) {
	t.Helper()
	_, err := f.appDB.Pool().Exec(context.Background(), `
		UPDATE outbox
		SET status = 'pending', retry_count = 0, next_attempt_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, eventID)
	require.NoError(t, err)
	f.worker.processOutboxBatch()
}

func (f *resolutionNotifFixture) countFor(t *testing.T, userID uuid.UUID) int {
	var n int
	require.NoError(t, f.appDB.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM notifications WHERE recipient_id = $1`, userID).Scan(&n))
	return n
}

func (f *resolutionNotifFixture) rowsFor(t *testing.T, userID uuid.UUID) []resolutionInsertRecord {
	rows, err := f.appDB.Pool().Query(context.Background(),
		`SELECT recipient_id, type, entity_id, data FROM notifications WHERE recipient_id = $1 ORDER BY created_at`,
		userID)
	require.NoError(t, err)
	defer rows.Close()

	var out []resolutionInsertRecord
	for rows.Next() {
		var rec resolutionInsertRecord
		var typ string
		if err := rows.Scan(&rec.Recipient, &typ, &rec.EntityID, &rec.Data); err != nil {
			require.NoError(t, err)
		}
		rec.Type = typ
		out = append(out, rec)
	}
	require.NoError(t, rows.Err())
	return out
}

func TestResolutionOutboxIntegration_Opened_DeliveredAndRetryDeduplicates(t *testing.T) {
	f := newResolutionNotifFixture(t)
	caseID, orderID := uuid.New(), uuid.New()
	p := ResolutionPayload{
		CaseID: caseID.String(), OrderID: orderID.String(),
		BuyerID: f.buyer.String(), SellerID: f.seller.String(), Status: "awaiting_seller",
	}
	eventID := f.emit(t, "resolution.opened", caseID, p)

	f.worker.processOutboxBatch()

	require.Equal(t, 1, f.countFor(t, f.seller))
	assert.Zero(t, f.countFor(t, f.buyer), "buyer must not be notified when the seller is the recipient")
	rows := f.rowsFor(t, f.seller)
	require.Len(t, rows, 1)
	assert.Equal(t, string(notificationentity.TypeResolutionOpened), rows[0].Type)
	assert.Equal(t, orderID.String(), rows[0].Data["orderId"])

	// Outbox redelivery after a committed success must deduplicate.
	f.redeliver(t, eventID)
	assert.Equal(t, 1, f.countFor(t, f.seller), "retry must not create a duplicate notification")
}

func TestResolutionOutboxIntegration_SellerRejected_FansOutToBuyerAndAdmins(t *testing.T) {
	admin1, admin2 := uuid.New(), uuid.New()
	f := newResolutionNotifFixture(t, admin1, admin2)
	caseID, orderID := uuid.New(), uuid.New()
	p := ResolutionPayload{
		CaseID: caseID.String(), OrderID: orderID.String(),
		BuyerID: f.buyer.String(), SellerID: f.seller.String(),
		Status: "admin_review", Decision: "rejected",
	}
	f.emit(t, "resolution.seller_responded", caseID, p)

	f.worker.processOutboxBatch()

	assert.Equal(t, 1, f.countFor(t, f.buyer))
	assert.Equal(t, 1, f.countFor(t, admin1))
	assert.Equal(t, 1, f.countFor(t, admin2))
	assert.Zero(t, f.countFor(t, f.seller), "seller must not receive their own rejection")
	assert.Equal(t, string(notificationentity.TypeResolutionSellerRejected), f.rowsFor(t, f.buyer)[0].Type)
}

func TestResolutionOutboxIntegration_AdminDecidedRefund_NotifiesBuyerAndSeller(t *testing.T) {
	admin := uuid.New()
	f := newResolutionNotifFixture(t, admin)
	caseID, orderID := uuid.New(), uuid.New()
	p := ResolutionPayload{
		CaseID: caseID.String(), OrderID: orderID.String(),
		BuyerID: f.buyer.String(), SellerID: f.seller.String(),
		Status: "resolved_refund", Decision: "full_refund", DecidedBy: admin.String(), Amount: 20000,
	}
	f.emit(t, "resolution.admin_decided", caseID, p)

	f.worker.processOutboxBatch()

	assert.Equal(t, 1, f.countFor(t, f.buyer))
	assert.Equal(t, 1, f.countFor(t, f.seller))
	assert.Zero(t, f.countFor(t, admin), "the deciding admin is not a recipient of the refund-decision notification")
	assert.Equal(t, string(notificationentity.TypeResolutionAdminDecided), f.rowsFor(t, f.buyer)[0].Type)
}

func TestResolutionOutboxIntegration_SettlementFailures_KeepDistinctAttempts(t *testing.T) {
	admin := uuid.New()
	f := newResolutionNotifFixture(t, admin)
	caseID, orderID := uuid.New(), uuid.New()
	first, second := uuid.New(), uuid.New()
	base := ResolutionPayload{
		CaseID: caseID.String(), OrderID: orderID.String(),
		BuyerID: f.buyer.String(), SellerID: f.seller.String(),
		Status: "resolved_refund", SettlementStatus: "failed", Outcome: "failed", Error: "gateway_declined",
	}
	p1 := base
	p1.AttemptID = first.String()
	p2 := base
	p2.AttemptID = second.String()
	f.emitAttempt(t, "resolution.settlement_failed", caseID, first, p1)
	f.emitAttempt(t, "resolution.settlement_failed", caseID, second, p2)

	f.worker.processOutboxBatch()

	assert.Equal(t, 2, f.countFor(t, admin), "two distinct settlement attempts must produce two alerts")
	assert.Zero(t, f.countFor(t, f.buyer))
	assert.Zero(t, f.countFor(t, f.seller))
	rows := f.rowsFor(t, admin)
	seen := map[uuid.UUID]bool{}
	for _, row := range rows {
		seen[row.EntityID] = true
	}
	assert.True(t, seen[first])
	assert.True(t, seen[second])
}

func TestResolutionOutboxIntegration_Release_NoDuplicateFinalNotification(t *testing.T) {
	admin := uuid.New()
	f := newResolutionNotifFixture(t, admin)
	caseID, orderID := uuid.New(), uuid.New()
	base := ResolutionPayload{
		CaseID: caseID.String(), OrderID: orderID.String(),
		BuyerID: f.buyer.String(), SellerID: f.seller.String(),
		Status: "resolved_release",
	}
	decided := base
	decided.Decision = "release"
	decided.DecidedBy = admin.String()
	f.emit(t, "resolution.admin_decided", caseID, decided)
	settled := base
	settled.Outcome = "release"
	f.emit(t, "resolution.settled", caseID, settled)

	f.worker.processOutboxBatch()

	assert.Zero(t, f.countFor(t, f.buyer), "release final message is owned by order.completed")
	assert.Zero(t, f.countFor(t, f.seller))
	assert.Zero(t, f.countFor(t, admin))
}
