//go:build integration

package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	resolutionEntity "github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	resolutionRepoImpl "github.com/hishumi/backend/internal/commerce/order/resolution/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

type scriptedRefundExecutor struct {
	result    RefundExecutionResult
	err       error
	calls     int
	lastInput RefundExecutionInput
}

func (s *scriptedRefundExecutor) EnsureResolutionRefund(_ context.Context, _ db.Tx, in RefundExecutionInput) (RefundExecutionResult, error) {
	s.calls++
	s.lastInput = in
	return s.result, s.err
}

type fixedOrderRepo struct{ order *orderEntity.Order }

func (r *fixedOrderRepo) GetByID(context.Context, db.Tx, uuid.UUID) (*orderEntity.Order, error) {
	return r.order, nil
}
func (r *fixedOrderRepo) GetForUpdate(context.Context, db.Tx, uuid.UUID) (*orderEntity.Order, error) {
	return r.order, nil
}

type noopOutbox struct{}

func (noopOutbox) InsertEvent(context.Context, db.Tx, string, uuid.UUID, []byte) error { return nil }
func (noopOutbox) InsertEventWithSuffix(context.Context, db.Tx, string, uuid.UUID, []byte, string) error {
	return nil
}

type noopOrderReleaser struct{}

func (noopOrderReleaser) CompleteFromResolution(context.Context, db.Tx, uuid.UUID, uuid.UUID) error {
	return nil
}

type executionFixture struct {
	orderID  uuid.UUID
	buyerID  uuid.UUID
	sellerID uuid.UUID
	caseID   uuid.UUID
	order    *orderEntity.Order
}

func seedExecutionCase(t *testing.T, tdb *testdb.TestDB, status resolutionEntity.Status) executionFixture {
	return seedExecutionCaseAmounts(t, tdb, status, 10000, 0, 0)
}

func seedExecutionCaseAmounts(
	t *testing.T,
	tdb *testdb.TestDB,
	status resolutionEntity.Status,
	subtotal, shipping, commission int64,
) executionFixture {
	t.Helper()
	ctx := context.Background()
	orderID, buyerID, sellerID, caseID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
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
			1,$4,$4,$5,
			0,$6,$7,
			$7,'shipped',NOW()+INTERVAL '1 hour',
			'Resolution Test Store','1_3_days',
			'Seller Name','081200000001','Buyer Name','081200000002'
		)
	`, orderID, buyerID, sellerID, subtotal, shipping, commission, subtotal+shipping)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO resolution_cases (
			id, order_id, buyer_id, seller_id,
			status, settlement_status, reason_code, evidence_urls,
			requested_amount, opened_at, updated_at
		) VALUES (
			$1,$2,$3,$4,$5,'none','item_damaged',ARRAY[]::text[],
			$6,NOW(),NOW()
		)
	`, caseID, orderID, buyerID, sellerID, string(status), subtotal+shipping)
	require.NoError(t, err)

	order := &orderEntity.Order{
		ID: orderID, BuyerID: buyerID, SellerID: sellerID,
		Status:                orderEntity.StatusShipped,
		Subtotal:              money.New(subtotal),
		ShippingTotal:         money.New(shipping),
		CommissionAmount:      money.New(commission),
		BuyerFundedBaseAmount: money.New(subtotal + shipping),
	}
	return executionFixture{orderID: orderID, buyerID: buyerID, sellerID: sellerID, caseID: caseID, order: order}
}

func newExecutionService(t *testing.T, tdb *testdb.TestDB, fx executionFixture, refunds *scriptedRefundExecutor) *Service {
	t.Helper()
	database := db.NewFromPool(tdb.Pool())
	return NewService(
		database,
		resolutionRepoImpl.NewResolutionCaseRepository(),
		&fixedOrderRepo{order: fx.order},
		nil,
		refunds,
		&noopOrderReleaser{},
		noopOutbox{},
	)
}

func loadExecutionCase(t *testing.T, tdb *testdb.TestDB, caseID uuid.UUID) *resolutionEntity.Case {
	t.Helper()
	var status, settlement string
	var closedAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT status, settlement_status, closed_at FROM resolution_cases WHERE id=$1`, caseID).
		Scan(&status, &settlement, &closedAt))
	return &resolutionEntity.Case{
		ID: caseID, Status: resolutionEntity.Status(status),
		SettlementStatus: resolutionEntity.SettlementStatus(settlement), ClosedAt: closedAt,
	}
}

func countCaseEvents(t *testing.T, tdb *testdb.TestDB, caseID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM resolution_case_events WHERE case_id=$1`, caseID).Scan(&n))
	return n
}

func TestExecute_SuccessClosesCaseAndIsIdempotent(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCase(t, tdb, resolutionEntity.StatusResolvedRefund)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
	svc := newExecutionService(t, tdb, fx, refunds)

	first, err := svc.Execute(context.Background(), fx.caseID)
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, 1, refunds.calls)

	persisted := loadExecutionCase(t, tdb, fx.caseID)
	assert.Equal(t, resolutionEntity.SettlementSucceeded, persisted.SettlementStatus)
	require.NotNil(t, persisted.ClosedAt)

	// Repeated Execute must be a no-op and must not call the refund executor.
	second, err := svc.Execute(context.Background(), fx.caseID)
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.Equal(t, 1, refunds.calls, "second Execute must not re-execute a closed case")
	assert.Equal(t, 1, countCaseEvents(t, tdb, fx.caseID))
}

func TestExecute_PendingDoesNotCloseCase(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCase(t, tdb, resolutionEntity.StatusResolvedRefund)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundPending}}
	svc := newExecutionService(t, tdb, fx, refunds)

	_, err := svc.Execute(context.Background(), fx.caseID)
	require.NoError(t, err)

	persisted := loadExecutionCase(t, tdb, fx.caseID)
	assert.Equal(t, resolutionEntity.SettlementPending, persisted.SettlementStatus)
	assert.Nil(t, persisted.ClosedAt, "pending gateway refund must not close the case")
}

func TestExecute_UnknownKeepsCasePendingAndOpen(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCase(t, tdb, resolutionEntity.StatusResolvedRefund)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundUnknown}}
	svc := newExecutionService(t, tdb, fx, refunds)

	_, err := svc.Execute(context.Background(), fx.caseID)
	require.NoError(t, err)

	persisted := loadExecutionCase(t, tdb, fx.caseID)
	assert.Equal(t, resolutionEntity.SettlementPending, persisted.SettlementStatus)
	assert.Nil(t, persisted.ClosedAt, "unknown gateway status must not close the case")
}

func TestExecute_FailedMarksCaseFailedButKeepsItOpen(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCase(t, tdb, resolutionEntity.StatusResolvedRefund)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundFailed}}
	svc := newExecutionService(t, tdb, fx, refunds)

	_, err := svc.Execute(context.Background(), fx.caseID)
	require.NoError(t, err)

	persisted := loadExecutionCase(t, tdb, fx.caseID)
	assert.Equal(t, resolutionEntity.SettlementFailed, persisted.SettlementStatus)
	assert.Nil(t, persisted.ClosedAt, "failed settlement must stay retryable")
}

func TestExecute_CallbackSuccessBeforeExecuteIsNotDowngraded(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCase(t, tdb, resolutionEntity.StatusResolvedRefund)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
	svc := newExecutionService(t, tdb, fx, refunds)

	// Gateway ack lands before Execute records pending.
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return svc.MarkSettlementSucceeded(context.Background(), tx, fx.orderID, uuid.Nil)
	}))
	closed := loadExecutionCase(t, tdb, fx.caseID)
	require.Equal(t, resolutionEntity.SettlementSucceeded, closed.SettlementStatus)
	require.NotNil(t, closed.ClosedAt)

	_, err := svc.Execute(context.Background(), fx.caseID)
	require.NoError(t, err)
	assert.Zero(t, refunds.calls, "Execute must not run after a callback already closed the case")

	persisted := loadExecutionCase(t, tdb, fx.caseID)
	assert.Equal(t, resolutionEntity.SettlementSucceeded, persisted.SettlementStatus)
	require.NotNil(t, persisted.ClosedAt)
}

func TestExecutePendingThenSuccessCallbackClosesCase(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCase(t, tdb, resolutionEntity.StatusResolvedRefund)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundPending}}
	svc := newExecutionService(t, tdb, fx, refunds)

	_, err := svc.Execute(context.Background(), fx.caseID)
	require.NoError(t, err)
	pending := loadExecutionCase(t, tdb, fx.caseID)
	require.Equal(t, resolutionEntity.SettlementPending, pending.SettlementStatus)

	// The success callback arrives after Execute wrote pending. It must win.
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return svc.MarkSettlementSucceeded(context.Background(), tx, fx.orderID, uuid.Nil)
	}))
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return svc.MarkSettlementSucceeded(context.Background(), tx, fx.orderID, uuid.Nil)
	}))

	persisted := loadExecutionCase(t, tdb, fx.caseID)
	assert.Equal(t, resolutionEntity.SettlementSucceeded, persisted.SettlementStatus)
	require.NotNil(t, persisted.ClosedAt)
	assert.Equal(t, 2, countCaseEvents(t, tdb, fx.caseID), "Execute pending event + one success event only")
}

func TestMarkSettlementSucceeded_DuplicateCallbackDoesNotDuplicateEvent(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCase(t, tdb, resolutionEntity.StatusResolvedRefund)
	svc := newExecutionService(t, tdb, fx, &scriptedRefundExecutor{})

	for i := 0; i < 2; i++ {
		require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
			return svc.MarkSettlementSucceeded(context.Background(), tx, fx.orderID, uuid.Nil)
		}))
	}
	assert.Equal(t, 1, countCaseEvents(t, tdb, fx.caseID), "duplicate success ack must be deduplicated")
}

func TestSellerAcceptFull_UsesCanonicalFullAmount(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAwaitingSeller, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundPending}}
	svc := newExecutionService(t, tdb, fx, refunds)

	cs, err := svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerAccepted, RefundType: resolutionEntity.RefundTypeFull,
	})
	require.NoError(t, err)
	require.NotNil(t, cs)
	assert.Equal(t, resolutionEntity.StatusResolvedRefund, cs.Status)
	assert.Equal(t, int64(10000), refunds.lastInput.ProductAmount)
	assert.Equal(t, int64(2000), refunds.lastInput.ShippingAmount)
	assert.Equal(t, int64(12000), refunds.lastInput.ProductAmount+refunds.lastInput.ShippingAmount)
}

func TestSellerAcceptProductPrice_IsImpossible(t *testing.T) {
	// Canonical rule: seller acceptance is ALWAYS a full refund. Submitting a
	// Product-Only acceptance is rejected and must not execute anything.
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAwaitingSeller, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundPending}}
	svc := newExecutionService(t, tdb, fx, refunds)

	_, err := svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerAccepted, RefundType: resolutionEntity.RefundTypeProductPrice,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "always a full refund")
	assert.Zero(t, refunds.calls)
	loaded := loadExecutionCase(t, tdb, fx.caseID)
	assert.Equal(t, resolutionEntity.StatusAwaitingSeller, loaded.Status)
}

func TestSellerReject_GoesToAdminWithoutRefundExecution(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCase(t, tdb, resolutionEntity.StatusAwaitingSeller)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundPending}}
	svc := newExecutionService(t, tdb, fx, refunds)

	cs, err := svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerRejected, Notes: strPtr("barang sudah dikirim sesuai pesanan"),
	})
	require.NoError(t, err)
	require.NotNil(t, cs)
	assert.Equal(t, resolutionEntity.StatusAdminReview, cs.Status)
	assert.Zero(t, refunds.calls)
}

func TestAdminFullRefund_UsesCanonicalFullAmount(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAdminReview, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundPending}}
	svc := newExecutionService(t, tdb, fx, refunds)

	cs, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
		Decision: resolutionEntity.AdminFullRefund,
	})
	require.NoError(t, err)
	require.NotNil(t, cs)
	assert.Equal(t, resolutionEntity.StatusResolvedRefund, cs.Status)
	assert.Equal(t, int64(12000), refunds.lastInput.ProductAmount+refunds.lastInput.ShippingAmount)
	assert.Equal(t, int64(2000), refunds.lastInput.ShippingAmount)
}

func TestAdminProductPriceRefund_UsesProductAmount(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAdminReview, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundPending}}
	svc := newExecutionService(t, tdb, fx, refunds)

	cs, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
		Decision: resolutionEntity.AdminProductPriceRefund,
	})
	require.NoError(t, err)
	require.NotNil(t, cs)
	assert.Equal(t, resolutionEntity.StatusResolvedProductRefund, cs.Status)
	assert.Equal(t, int64(10000), refunds.lastInput.ProductAmount)
	assert.Equal(t, int64(0), refunds.lastInput.ShippingAmount)
}

func TestAdminRelease_DoesNotCallRefundExecutor(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAdminReview, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundPending}}
	svc := newExecutionService(t, tdb, fx, refunds)

	cs, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
		Decision: resolutionEntity.AdminRelease,
	})
	require.NoError(t, err)
	require.NotNil(t, cs)
	assert.Equal(t, resolutionEntity.StatusResolvedRelease, cs.Status)
	assert.Zero(t, refunds.calls)
}

func TestMarkSettlementFailed_DoesNotOverwriteSucceeded(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCase(t, tdb, resolutionEntity.StatusResolvedRefund)
	svc := newExecutionService(t, tdb, fx, &scriptedRefundExecutor{})

	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return svc.MarkSettlementSucceeded(context.Background(), tx, fx.orderID, uuid.Nil)
	}))
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return svc.MarkSettlementFailed(context.Background(), tx, fx.orderID, uuid.Nil, "late failure")
	}))

	persisted := loadExecutionCase(t, tdb, fx.caseID)
	assert.Equal(t, resolutionEntity.SettlementSucceeded, persisted.SettlementStatus)
	require.NotNil(t, persisted.ClosedAt)
}
