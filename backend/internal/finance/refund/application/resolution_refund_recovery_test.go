package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	escretity "github.com/hishumi/backend/internal/core/escrow/entity"
	"github.com/hishumi/backend/internal/finance/refund/entity"
	"github.com/hishumi/backend/pkg/midtrans"
	"github.com/hishumi/backend/pkg/money"
)

// recoveryGateway implements both the write path and the read-only inquiry.
type recoveryGateway struct {
	inquiry     *midtrans.RefundInquiry
	inquiryErr  error
	refundErr   error
	inquiryCall int
	refundCall  int
	lastKey     string
}

func (g *recoveryGateway) RefundWithKey(_ context.Context, _ string, refundKey string, _ int64, _ string) (*midtrans.RefundResponse, error) {
	g.refundCall++
	g.lastKey = refundKey
	if g.refundErr != nil {
		return nil, g.refundErr
	}
	return &midtrans.RefundResponse{StatusCode: "200"}, nil
}

func (g *recoveryGateway) QueryRefundStatus(_ context.Context, _ string, _ string) (*midtrans.RefundInquiry, error) {
	g.inquiryCall++
	return g.inquiry, g.inquiryErr
}

func newRecoveryHarness(t *testing.T, status entity.GatewayRefundStatus) (
	*RefundService,
	*recoveryGateway,
	*mockRefundRepo,
	*mockEscrowRepo,
	*entity.Refund,
	*orderEntity.Order,
) {
	t.Helper()
	orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New()
	refundID := uuid.New()
	key := "resolution_case_" + uuid.NewString()

	order := buildTestOrder(orderID, buyerID, sellerID, 1000, 0, 0)
	escrow, err := escretity.NewEscrow(orderID, 1000)
	require.NoError(t, err)
	escrows := map[uuid.UUID]*escretity.Escrow{orderID: escrow}
	escrowRepo := &mockEscrowRepo{escrows: escrows}

	refund := entity.NewSystemRefund(orderID, buyerID, sellerID, uuid.Nil, entity.RefundReasonItemDamaged, 1000, 0, nil)
	refund.ID = refundID
	now := time.Now()
	switch status {
	case entity.GatewayRefundPending:
		require.NoError(t, refund.MarkGatewayDispatched(key, nil, now))
	case entity.GatewayRefundSucceeded:
		require.NoError(t, refund.MarkGatewayDispatched(key, nil, now))
		require.NoError(t, refund.MarkGatewayAckSucceeded("charge-1", now))
	case entity.GatewayRefundFailed:
		require.NoError(t, refund.MarkGatewayDispatched(key, nil, now))
		require.NoError(t, refund.MarkGatewayRequestFailed("declined", now))
	}

	refundRepo := newMockRefundRepo()
	refundRepo.refundByIdempotencyKey[key] = refund
	refundRepo.refundByID[refund.ID] = refund

	svc := buildRefundService(refundRepo, &mockOrderRepo{order: order}, buildEscrowService(escrows), &spyFinanceReverser{})
	svc.gatewayClient = &recoveryGateway{}
	return svc, svc.gatewayClient.(*recoveryGateway), refundRepo, escrowRepo, refund, order
}

func recoveryInput(order *orderEntity.Order, key string) ResolutionRefundInput {
	return ResolutionRefundInput{
		OrderID: order.ID, BuyerID: order.BuyerID, SellerID: order.SellerID,
		ProductAmount: 1000, ShippingAmount: 0, PD: 1000, S: 0, C: 0,
		Reason: entity.RefundReasonItemDamaged, IdempotencyKey: key,
	}
}

func TestEnsureResolutionRefund_AlreadySucceededReconcilesWithoutGatewayDispatch(t *testing.T) {
	svc, gw, _, escrowRepo, refund, order := newRecoveryHarness(t, entity.GatewayRefundSucceeded)
	spy := svc.financeReverser.(*spyFinanceReverser)

	res, err := svc.EnsureResolutionRefund(context.Background(), noopTx{}, recoveryInput(order, *refund.GatewayIdempotencyKey))
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, ResolutionRefundSucceeded, res.Outcome)
	assert.Zero(t, gw.refundCall, "already-succeeded refund must never be re-sent")
	assert.Zero(t, gw.inquiryCall, "already-succeeded local state needs no inquiry")
	assert.True(t, spy.reversalCalled, "escrow/ledger reconciliation must run")
	assert.Equal(t, escretity.EscrowStatusRefunded, escrowRepo.escrows[order.ID].Status)
	assert.Equal(t, entity.GatewayRefundSucceeded, refund.GatewayStatus)
}

func TestEnsureResolutionRefund_PendingWithGatewaySuccessReconcilesAndDoesNotRedispatch(t *testing.T) {
	svc, gw, _, escrowRepo, refund, order := newRecoveryHarness(t, entity.GatewayRefundPending)
	gw.inquiry = &midtrans.RefundInquiry{
		Found: true, RefundKey: *refund.GatewayIdempotencyKey,
		ChargeID: "charge-9", Amount: 1000, TransactionStatus: string(midtrans.StatusRefund),
	}
	spy := svc.financeReverser.(*spyFinanceReverser)

	res, err := svc.EnsureResolutionRefund(context.Background(), noopTx{}, recoveryInput(order, *refund.GatewayIdempotencyKey))
	require.NoError(t, err)
	assert.Equal(t, ResolutionRefundSucceeded, res.Outcome)
	assert.Equal(t, 1, gw.inquiryCall)
	assert.Zero(t, gw.refundCall, "gateway already recorded the refund; no second dispatch")
	assert.True(t, spy.reversalCalled)
	assert.Equal(t, escretity.EscrowStatusRefunded, escrowRepo.escrows[order.ID].Status)
	assert.Equal(t, entity.GatewayRefundSucceeded, refund.GatewayStatus)
	require.NotNil(t, refund.GatewayRefundID)
	assert.Equal(t, "charge-9", *refund.GatewayRefundID)
}

func TestEnsureResolutionRefund_PendingAbsentAtGatewayRetriesSameKey(t *testing.T) {
	svc, gw, _, escrowRepo, refund, order := newRecoveryHarness(t, entity.GatewayRefundPending)
	gw.inquiry = &midtrans.RefundInquiry{Found: false, RefundKey: *refund.GatewayIdempotencyKey}
	spy := svc.financeReverser.(*spyFinanceReverser)

	res, err := svc.EnsureResolutionRefund(context.Background(), noopTx{}, recoveryInput(order, *refund.GatewayIdempotencyKey))
	require.NoError(t, err)
	assert.Equal(t, ResolutionRefundPending, res.Outcome)
	assert.Equal(t, 1, gw.inquiryCall)
	assert.Equal(t, 1, gw.refundCall, "absent-at-gateway attempt is safely retried once")
	assert.Equal(t, *refund.GatewayIdempotencyKey, gw.lastKey, "retry must use the same refund_key")
	assert.False(t, spy.reversalCalled, "pending is not success; no ledger/escrow reversal")
	assert.Equal(t, escretity.EscrowStatusHolding, escrowRepo.escrows[order.ID].Status)
}

func TestEnsureResolutionRefund_FailedButGatewaySucceededReconciles(t *testing.T) {
	svc, gw, _, escrowRepo, refund, order := newRecoveryHarness(t, entity.GatewayRefundFailed)
	gw.inquiry = &midtrans.RefundInquiry{
		Found: true, RefundKey: *refund.GatewayIdempotencyKey,
		ChargeID: "charge-10", Amount: 1000, TransactionStatus: string(midtrans.StatusRefund),
	}
	spy := svc.financeReverser.(*spyFinanceReverser)

	res, err := svc.EnsureResolutionRefund(context.Background(), noopTx{}, recoveryInput(order, *refund.GatewayIdempotencyKey))
	require.NoError(t, err)
	assert.Equal(t, ResolutionRefundSucceeded, res.Outcome)
	assert.Zero(t, gw.refundCall)
	assert.True(t, spy.reversalCalled)
	assert.Equal(t, escretity.EscrowStatusRefunded, escrowRepo.escrows[order.ID].Status)
}

func TestEnsureResolutionRefund_InquiryUnavailableStaysUnknown(t *testing.T) {
	svc, gw, _, escrowRepo, refund, order := newRecoveryHarness(t, entity.GatewayRefundPending)
	gw.inquiryErr = assert.AnError
	spy := svc.financeReverser.(*spyFinanceReverser)

	res, err := svc.EnsureResolutionRefund(context.Background(), noopTx{}, recoveryInput(order, *refund.GatewayIdempotencyKey))
	require.NoError(t, err)
	assert.Equal(t, ResolutionRefundUnknown, res.Outcome)
	assert.Zero(t, gw.refundCall, "unknown status must not trigger a speculative resend")
	assert.False(t, spy.reversalCalled)
	assert.Equal(t, escretity.EscrowStatusHolding, escrowRepo.escrows[order.ID].Status)
}

func TestEnsureResolutionRefund_ProductPriceOnlyStillRecovers(t *testing.T) {
	svc, gw, _, escrowRepo, refund, order := newRecoveryHarness(t, entity.GatewayRefundPending)
	order.Subtotal = money.New(1000)
	order.ShippingTotal = money.New(200)
	order.BuyerFundedBaseAmount = money.New(1200)
	escrowRepo.escrows[order.ID].Amount = 1200
	product := int64(1000)
	shipping := int64(0)
	refund.RefundedProductAmount = &product
	refund.RefundedShippingAmount = &shipping
	key := *refund.GatewayIdempotencyKey
	gw.inquiry = &midtrans.RefundInquiry{
		Found: true, RefundKey: key,
		ChargeID: "charge-product", Amount: 1000, TransactionStatus: string(midtrans.StatusPartialRefund),
	}
	spy := svc.financeReverser.(*spyFinanceReverser)

	in := recoveryInput(order, key)
	in.ProductAmount = 1000
	in.ShippingAmount = 0
	in.PD = 1000
	in.S = 200
	res, err := svc.EnsureResolutionRefund(context.Background(), noopTx{}, in)
	require.NoError(t, err)
	assert.Equal(t, ResolutionRefundSucceeded, res.Outcome)
	assert.Zero(t, gw.refundCall)
	assert.True(t, spy.reversalCalled)
	assert.True(t, spy.partialReleaseCalled, "product-only refund must release the seller remainder")
	require.NotNil(t, refund.FinalRefundAmount)
	assert.Equal(t, int64(1000), *refund.FinalRefundAmount, "product-only refund must not include shipping")
	assert.Equal(t, escretity.EscrowStatusReleased, escrowRepo.escrows[order.ID].Status)
}

func TestEnsureResolutionRefund_SucceededWithTerminalEscrowDoesNotReapply(t *testing.T) {
	svc, gw, _, escrowRepo, refund, order := newRecoveryHarness(t, entity.GatewayRefundSucceeded)
	require.NoError(t, escrowRepo.escrows[order.ID].Release())
	spy := svc.financeReverser.(*spyFinanceReverser)

	res, err := svc.EnsureResolutionRefund(context.Background(), noopTx{}, recoveryInput(order, *refund.GatewayIdempotencyKey))
	require.NoError(t, err)
	assert.Equal(t, ResolutionRefundSucceeded, res.Outcome)
	assert.Zero(t, gw.refundCall)
	assert.Zero(t, gw.inquiryCall)
	assert.False(t, spy.reversalCalled, "terminal escrow must not be reversed again")
	assert.Equal(t, escretity.EscrowStatusReleased, escrowRepo.escrows[order.ID].Status)
}

func TestEnsureResolutionRefund_RepeatedRecoveryDoesNotDoublePost(t *testing.T) {
	svc, gw, _, escrowRepo, refund, order := newRecoveryHarness(t, entity.GatewayRefundPending)
	key := *refund.GatewayIdempotencyKey
	gw.inquiry = &midtrans.RefundInquiry{
		Found: true, RefundKey: key,
		ChargeID: "charge-12", Amount: 1000, TransactionStatus: string(midtrans.StatusRefund),
	}
	spy := svc.financeReverser.(*spyFinanceReverser)

	first, err := svc.EnsureResolutionRefund(context.Background(), noopTx{}, recoveryInput(order, key))
	require.NoError(t, err)
	assert.Equal(t, ResolutionRefundSucceeded, first.Outcome)

	second, err := svc.EnsureResolutionRefund(context.Background(), noopTx{}, recoveryInput(order, key))
	require.NoError(t, err)
	assert.Equal(t, ResolutionRefundSucceeded, second.Outcome)
	assert.Equal(t, 1, gw.inquiryCall, "already-succeeded recovery needs no second inquiry")
	assert.Zero(t, gw.refundCall, "no gateway dispatch after success")
	assert.Equal(t, 1, spy.reversalCalls, "ledger reversal must be posted exactly once")
	assert.Equal(t, escretity.EscrowStatusRefunded, escrowRepo.escrows[order.ID].Status)
	require.NotNil(t, refund.FinalRefundAmount)
	assert.Equal(t, int64(1000), *refund.FinalRefundAmount, "recovery must preserve the decided amount")
	assert.Equal(t, int64(1000), refund.RequestedAmount, "recovery must not mutate the decision amount")
}

func TestEnsureResolutionRefund_DefinitiveDispatchFailureReportsFailed(t *testing.T) {
	svc, gw, _, escrowRepo, refund, order := newRecoveryHarness(t, entity.GatewayRefundPending)
	gw.inquiry = &midtrans.RefundInquiry{Found: false, RefundKey: *refund.GatewayIdempotencyKey}
	gw.refundErr = errors.New("gateway declined")
	spy := svc.financeReverser.(*spyFinanceReverser)

	res, err := svc.EnsureResolutionRefund(context.Background(), noopTx{}, recoveryInput(order, *refund.GatewayIdempotencyKey))
	require.NoError(t, err)
	assert.Equal(t, ResolutionRefundFailed, res.Outcome)
	assert.Equal(t, 1, gw.refundCall)
	assert.Equal(t, entity.GatewayRefundFailed, refund.GatewayStatus)
	assert.False(t, spy.reversalCalled)
	assert.Equal(t, escretity.EscrowStatusHolding, escrowRepo.escrows[order.ID].Status)
}

func TestEnsureResolutionRefund_AmountMismatchStaysUnknown(t *testing.T) {
	svc, gw, _, escrowRepo, refund, order := newRecoveryHarness(t, entity.GatewayRefundPending)
	gw.inquiry = &midtrans.RefundInquiry{
		Found: true, RefundKey: *refund.GatewayIdempotencyKey,
		ChargeID: "charge-11", Amount: 500, TransactionStatus: string(midtrans.StatusRefund),
	}
	spy := svc.financeReverser.(*spyFinanceReverser)

	res, err := svc.EnsureResolutionRefund(context.Background(), noopTx{}, recoveryInput(order, *refund.GatewayIdempotencyKey))
	require.NoError(t, err)
	assert.Equal(t, ResolutionRefundUnknown, res.Outcome)
	assert.Zero(t, gw.refundCall)
	assert.False(t, spy.reversalCalled)
	assert.Equal(t, escretity.EscrowStatusHolding, escrowRepo.escrows[order.ID].Status)
}
