//go:build integration

package application

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	resolutionEntity "github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	resolutionRepoImpl "github.com/hishumi/backend/internal/commerce/order/resolution/infrastructure/repository"
	escrowEntity "github.com/hishumi/backend/internal/core/escrow/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

// recordedResolutionEvent is one outbox insert made by the Resolution producer.
type recordedResolutionEvent struct {
	EventType string
	EntityID  uuid.UUID
	Suffix    string
	Payload   map[string]any
}

type recordingResolutionOutbox struct {
	events    []recordedResolutionEvent
	failTypes map[string]bool
}

func (o *recordingResolutionOutbox) InsertEvent(_ context.Context, _ db.Tx, eventType string, entityID uuid.UUID, payload []byte) error {
	return o.record(eventType, entityID, "", payload)
}

func (o *recordingResolutionOutbox) InsertEventWithSuffix(_ context.Context, _ db.Tx, eventType string, entityID uuid.UUID, payload []byte, suffix string) error {
	return o.record(eventType, entityID, suffix, payload)
}

func (o *recordingResolutionOutbox) record(eventType string, entityID uuid.UUID, suffix string, payload []byte) error {
	if o.failTypes[eventType] {
		return fmt.Errorf("forced outbox failure for %s", eventType)
	}
	var m map[string]any
	if err := json.Unmarshal(payload, &m); err != nil {
		return err
	}
	o.events = append(o.events, recordedResolutionEvent{
		EventType: eventType,
		EntityID:  entityID,
		Suffix:    suffix,
		Payload:   m,
	})
	return nil
}

func (o *recordingResolutionOutbox) byType(eventType string) []recordedResolutionEvent {
	var out []recordedResolutionEvent
	for _, ev := range o.events {
		if ev.EventType == eventType {
			out = append(out, ev)
		}
	}
	return out
}

type fixedEscrowReader struct{ row *escrowEntity.Escrow }

func (r fixedEscrowReader) GetEscrowForOrder(context.Context, db.Tx, uuid.UUID) (*escrowEntity.Escrow, error) {
	return r.row, nil
}

type failingRefundExecutor struct{ err error }

func (e *failingRefundExecutor) EnsureResolutionRefund(context.Context, db.Tx, RefundExecutionInput) (RefundExecutionResult, error) {
	return RefundExecutionResult{}, e.err
}

func newProducerService(t *testing.T, tdb *testdb.TestDB, order *orderEntity.Order, refunds RefundExecutor, outbox Outbox) *Service {
	t.Helper()
	database := db.NewFromPool(tdb.Pool())
	return NewService(
		database,
		resolutionRepoImpl.NewResolutionCaseRepository(),
		&fixedOrderRepo{order: order},
		fixedEscrowReader{row: &escrowEntity.Escrow{Status: escrowEntity.EscrowStatusHolding}},
		refunds,
		&noopOrderReleaser{},
		outbox,
	)
}

// seedOpenableResolutionOrder creates a shipped order with a canonical
// buyer-funded base and no active case, ready for the buyer's one-door intake.
func seedOpenableResolutionOrder(t *testing.T, tdb *testdb.TestDB) (orderID, buyerID, sellerID uuid.UUID, order *orderEntity.Order) {
	t.Helper()
	ctx := context.Background()
	orderID, buyerID, sellerID = uuid.New(), uuid.New(), uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email)
		VALUES ($1,$2,$3),($4,$5,$6)
	`, buyerID, buyerID.String(), buyerID.String()+"@resolution.test",
		sellerID, sellerID.String(), sellerID.String()+"@resolution.test")
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id,
			quantity, unit_price, subtotal, shipping_total,
			commission_percent, commission_amount, total_payable_amount,
			buyer_funded_base_amount, status, payment_expires_at,
			seller_store_name_snapshot, preparation_time_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone
		) VALUES (
			$1,$2,$3,'for_sale',$1,
			1,10000,10000,0,
			0,0,10000,
			10000,'shipped',NOW()+INTERVAL '1 hour',
			'Resolution Test Store','1_3_days',
			'Seller Name','081200000001','Buyer Name','081200000002'
		)
	`, orderID, buyerID, sellerID)
	require.NoError(t, err)
	order = &orderEntity.Order{
		ID: orderID, BuyerID: buyerID, SellerID: sellerID,
		Status:                orderEntity.StatusShipped,
		Subtotal:              money.New(10000),
		ShippingTotal:         money.New(0),
		CommissionAmount:      money.New(0),
		BuyerFundedBaseAmount: money.New(10000),
	}
	return orderID, buyerID, sellerID, order
}

func requireEventTypes(t *testing.T, outbox *recordingResolutionOutbox, want ...string) {
	t.Helper()
	got := make([]string, 0, len(outbox.events))
	for _, ev := range outbox.events {
		got = append(got, ev.EventType)
	}
	require.Equal(t, want, got)
}

// -----------------------------------------------------------------------------
// resolution.opened
// -----------------------------------------------------------------------------

func TestProducer_CreateCase_EmitsOpened(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	orderID, buyerID, sellerID, order := seedOpenableResolutionOrder(t, tdb)
	outbox := &recordingResolutionOutbox{}
	svc := newProducerService(t, tdb, order, &scriptedRefundExecutor{}, outbox)

	cs, err := svc.CreateCase(context.Background(), orderID, buyerID, CreateInput{
		ReasonCode:   resolutionEntity.ReasonItemDamaged,
		EvidenceURLs: []string{"https://cdn.test/evidence-1.jpg"},
	})
	require.NoError(t, err)
	require.NotNil(t, cs)

	requireEventTypes(t, outbox, "resolution.opened")
	ev := outbox.events[0]
	assert.Equal(t, cs.ID, ev.EntityID)
	assert.Equal(t, cs.ID.String(), ev.Payload["case_id"])
	assert.Equal(t, orderID.String(), ev.Payload["order_id"])
	assert.Equal(t, buyerID.String(), ev.Payload["buyer_id"])
	assert.Equal(t, sellerID.String(), ev.Payload["seller_id"])
	assert.Equal(t, string(resolutionEntity.StatusAwaitingSeller), ev.Payload["status"])
}

func TestProducer_CreateCase_OutboxFailureRollsBackDomainMutation(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	orderID, buyerID, _, order := seedOpenableResolutionOrder(t, tdb)
	outbox := &recordingResolutionOutbox{failTypes: map[string]bool{"resolution.opened": true}}
	svc := newProducerService(t, tdb, order, &scriptedRefundExecutor{}, outbox)

	_, err := svc.CreateCase(context.Background(), orderID, buyerID, CreateInput{
		ReasonCode:   resolutionEntity.ReasonItemDamaged,
		EvidenceURLs: []string{"https://cdn.test/evidence-1.jpg"},
	})
	require.Error(t, err)

	var count int
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM resolution_cases WHERE order_id = $1`, orderID).Scan(&count))
	assert.Zero(t, count, "domain mutation must roll back when the outbox insert fails")
}

func TestProducer_CreateAdminCase_EmitsAdminReviewWithParticipantIdentity(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	orderID, buyerID, sellerID, order := seedOpenableResolutionOrder(t, tdb)
	actorID := buyerID // a real users row, required by the event actor FK
	outbox := &recordingResolutionOutbox{}
	svc := newProducerService(t, tdb, order, &scriptedRefundExecutor{}, outbox)

	cs, err := svc.CreateAdminCase(context.Background(), orderID, actorID, resolutionEntity.ReasonOther, nil)
	require.NoError(t, err)
	require.NotNil(t, cs)

	requireEventTypes(t, outbox, "resolution.admin_review")
	ev := outbox.events[0]
	assert.Equal(t, cs.ID, ev.EntityID)
	assert.Equal(t, buyerID.String(), ev.Payload["buyer_id"])
	assert.Equal(t, sellerID.String(), ev.Payload["seller_id"])
	assert.Equal(t, actorID.String(), ev.Payload["actor_id"])
	assert.Equal(t, "system", ev.Payload["reason"])
}

// -----------------------------------------------------------------------------
// seller response + settlement
// -----------------------------------------------------------------------------

func TestProducer_SellerAccept_Success_EmitsSellerRespondedAndSettled(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAwaitingSeller, 10000, 2000, 1000)
	refundID := uuid.Nil
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{RefundID: refundID, Outcome: RefundSucceeded}}
	outbox := &recordingResolutionOutbox{}
	svc := newProducerService(t, tdb, fx.order, refunds, outbox)

	cs, err := svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerAccepted, RefundType: resolutionEntity.RefundTypeFull,
	})
	require.NoError(t, err)
	require.NotNil(t, cs)

	requireEventTypes(t, outbox, "resolution.seller_responded", "resolution.settled")
	responded := outbox.events[0]
	assert.Equal(t, fx.caseID, responded.EntityID)
	assert.Equal(t, "accepted", responded.Payload["decision"])
	assert.Equal(t, "resolved_refund", responded.Payload["status"])
	assert.Equal(t, fx.buyerID.String(), responded.Payload["buyer_id"])
	assert.Equal(t, fx.sellerID.String(), responded.Payload["seller_id"])

	settled := outbox.events[1]
	assert.Equal(t, fx.caseID, settled.EntityID)
	assert.Equal(t, "refund", settled.Payload["outcome"])
	assert.Equal(t, "succeeded", settled.Payload["settlement_status"])
	assert.Equal(t, fx.buyerID.String(), settled.Payload["buyer_id"])
}

func TestProducer_SellerAccept_Pending_EmitsSettlementPending(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAwaitingSeller, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{RefundID: uuid.Nil, Outcome: RefundPending}}
	outbox := &recordingResolutionOutbox{}
	svc := newProducerService(t, tdb, fx.order, refunds, outbox)

	_, err := svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerAccepted, RefundType: resolutionEntity.RefundTypeFull,
	})
	require.NoError(t, err)

	requireEventTypes(t, outbox, "resolution.seller_responded", "resolution.settlement_pending")
	pending := outbox.events[1]
	assert.NotEmpty(t, pending.Suffix)
	assert.Equal(t, pending.Suffix, pending.Payload["attempt_id"])
	assert.Equal(t, "pending", pending.Payload["outcome"])
}

func TestProducer_SellerAccept_Failed_EmitsSettlementFailed(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAwaitingSeller, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{RefundID: uuid.Nil, Outcome: RefundFailed}}
	outbox := &recordingResolutionOutbox{}
	svc := newProducerService(t, tdb, fx.order, refunds, outbox)

	_, err := svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerAccepted, RefundType: resolutionEntity.RefundTypeFull,
	})
	require.NoError(t, err)

	requireEventTypes(t, outbox, "resolution.seller_responded", "resolution.settlement_failed")
	failed := outbox.events[1]
	assert.NotEmpty(t, failed.Suffix)
	assert.Equal(t, failed.Suffix, failed.Payload["attempt_id"])
	assert.Equal(t, "refund_failed", failed.Payload["error"])
}

func TestProducer_SellerReject_EmitsOneCanonicalAdminReviewTransition(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAwaitingSeller, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{}
	outbox := &recordingResolutionOutbox{}
	svc := newProducerService(t, tdb, fx.order, refunds, outbox)

	cs, err := svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerRejected, Notes: strPtr("barang sudah dikirim sesuai pesanan"),
	})
	require.NoError(t, err)
	require.Equal(t, resolutionEntity.StatusAdminReview, cs.Status)

	// The rejection transition is represented ONCE: seller_responded carries
	// status=admin_review. A second admin_review event here would duplicate the
	// same transition.
	requireEventTypes(t, outbox, "resolution.seller_responded")
	assert.Equal(t, "rejected", outbox.events[0].Payload["decision"])
	assert.Equal(t, "admin_review", outbox.events[0].Payload["status"])
	assert.Zero(t, refunds.calls)
}

// -----------------------------------------------------------------------------
// admin decision + settlement
// -----------------------------------------------------------------------------

func TestProducer_AdminDecideRefund_EmitsAdminDecidedAndSettled(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAdminReview, 10000, 2000, 1000)
	adminID := fx.buyerID
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{RefundID: uuid.Nil, Outcome: RefundSucceeded}}
	outbox := &recordingResolutionOutbox{}
	svc := newProducerService(t, tdb, fx.order, refunds, outbox)

	_, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, adminID, AdminDecisionInput{
		Decision: resolutionEntity.AdminFullRefund,
	})
	require.NoError(t, err)

	requireEventTypes(t, outbox, "resolution.admin_decided", "resolution.settled")
	decided := outbox.events[0]
	assert.Equal(t, "full_refund", decided.Payload["decision"])
	assert.Equal(t, adminID.String(), decided.Payload["decided_by"])
	settled := outbox.events[1]
	assert.Equal(t, "refund", settled.Payload["outcome"])
}

func TestProducer_AdminDecideRefund_Pending_EmitsAttemptScopedPending(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAdminReview, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{RefundID: uuid.Nil, Outcome: RefundUnknown}}
	outbox := &recordingResolutionOutbox{}
	svc := newProducerService(t, tdb, fx.order, refunds, outbox)

	_, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
		Decision: resolutionEntity.AdminProductPriceRefund,
	})
	require.NoError(t, err)

	requireEventTypes(t, outbox, "resolution.admin_decided", "resolution.settlement_pending")
	pending := outbox.events[1]
	assert.NotEmpty(t, pending.Suffix)
	assert.Equal(t, pending.Suffix, pending.Payload["attempt_id"])
	assert.Equal(t, "unknown", pending.Payload["outcome"])
	assert.Equal(t, fx.buyerID.String(), pending.Payload["buyer_id"])
}

func TestProducer_AdminDecideRefund_Failed_EmitsSettlementFailed(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAdminReview, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{RefundID: uuid.Nil, Outcome: RefundFailed}}
	outbox := &recordingResolutionOutbox{}
	svc := newProducerService(t, tdb, fx.order, refunds, outbox)

	_, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
		Decision: resolutionEntity.AdminFullRefund,
	})
	require.NoError(t, err)

	requireEventTypes(t, outbox, "resolution.admin_decided", "resolution.settlement_failed")
	failed := outbox.events[1]
	assert.NotEmpty(t, failed.Suffix)
	assert.Equal(t, failed.Suffix, failed.Payload["attempt_id"])
	assert.Equal(t, "refund_failed", failed.Payload["error"])
}

func TestProducer_AdminRelease_EmitsAdminDecidedButNoDuplicateFinal(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAdminReview, 10000, 2000, 1000)
	adminID := fx.buyerID
	outbox := &recordingResolutionOutbox{}
	svc := newProducerService(t, tdb, fx.order, &scriptedRefundExecutor{}, outbox)

	cs, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, adminID, AdminDecisionInput{
		Decision: resolutionEntity.AdminRelease,
	})
	require.NoError(t, err)
	require.Equal(t, resolutionEntity.StatusResolvedRelease, cs.Status)

	// order.completed (emitted by the canonical completion path) owns the final
	// user notification; the Resolution producer must not add a second one.
	requireEventTypes(t, outbox, "resolution.admin_decided")
	assert.Equal(t, "release", outbox.events[0].Payload["decision"])
}

// -----------------------------------------------------------------------------
// timeout + gateway callbacks
// -----------------------------------------------------------------------------

func TestProducer_TimeoutEscalation_EmitsAdminReview(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAwaitingSeller, 10000, 2000, 1000)
	_, err := tdb.Pool().Exec(context.Background(),
		`UPDATE resolution_cases SET seller_response_deadline = NOW() - INTERVAL '1 minute' WHERE id = $1`, fx.caseID)
	require.NoError(t, err)
	outbox := &recordingResolutionOutbox{}
	svc := newProducerService(t, tdb, fx.order, &scriptedRefundExecutor{}, outbox)

	n, err := svc.EscalateTimeoutCases(context.Background(), 10)
	require.NoError(t, err)
	require.Equal(t, 1, n)

	requireEventTypes(t, outbox, "resolution.admin_review")
	ev := outbox.events[0]
	assert.Equal(t, "seller_timeout", ev.Payload["reason"])
	assert.Equal(t, fx.buyerID.String(), ev.Payload["buyer_id"])
	assert.Equal(t, fx.sellerID.String(), ev.Payload["seller_id"])
}

func TestProducer_GatewayCallbacks_EmitSettledAndDistinctFailures(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	outbox := &recordingResolutionOutbox{}
	svc := newProducerService(t, tdb, &orderEntity.Order{}, &scriptedRefundExecutor{}, outbox)
	ctx := context.Background()

	// Success callback is idempotent: the second ack emits no second event.
	successFx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusResolvedRefund, 10000, 0, 0)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.MarkSettlementSucceeded(ctx, tx, successFx.orderID, uuid.Nil)
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.MarkSettlementSucceeded(ctx, tx, successFx.orderID, uuid.Nil)
	}))
	require.Len(t, outbox.byType("resolution.settled"), 1)
	settled := outbox.byType("resolution.settled")[0]
	assert.Equal(t, "refund", settled.Payload["outcome"])
	assert.Equal(t, successFx.buyerID.String(), settled.Payload["buyer_id"])

	// Distinct failure callbacks on the same case must both reach consumers.
	failFx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusResolvedRefund, 10000, 0, 0)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.MarkSettlementFailed(ctx, tx, failFx.orderID, uuid.Nil, "gateway_declined")
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.MarkSettlementFailed(ctx, tx, failFx.orderID, uuid.Nil, "gateway_declined")
	}))
	failures := outbox.byType("resolution.settlement_failed")
	require.Len(t, failures, 2, "distinct failure callbacks must not be swallowed by the outbox key")
	assert.NotEqual(t, failures[0].Suffix, failures[1].Suffix)
	assert.NotEqual(t, failures[0].Payload["attempt_id"], failures[1].Payload["attempt_id"])
}

func TestProducer_SettlementFailurePersistenceErrorIsNotSwallowed(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusResolvedRefund, 10000, 0, 0)
	outbox := &recordingResolutionOutbox{failTypes: map[string]bool{"resolution.settlement_failed": true}}
	svc := newProducerService(t, tdb, fx.order, &failingRefundExecutor{err: fmt.Errorf("gateway unreachable")}, outbox)

	_, err := svc.Execute(context.Background(), fx.caseID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "could not be persisted")

	// The failure transaction rolled back: the business decision remains and no
	// false failed state was committed.
	persisted := loadExecutionCase(t, tdb, fx.caseID)
	assert.Equal(t, resolutionEntity.StatusResolvedRefund, persisted.Status)
	assert.Equal(t, resolutionEntity.SettlementNone, persisted.SettlementStatus)
	assert.Nil(t, persisted.ClosedAt)
}
