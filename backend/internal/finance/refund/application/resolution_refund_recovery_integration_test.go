//go:build integration

package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	escrowApp "github.com/hishumi/backend/internal/core/escrow/application"
	financeApp "github.com/hishumi/backend/internal/finance/application"
	"github.com/hishumi/backend/internal/finance/refund/entity"
	refundRepoImpl "github.com/hishumi/backend/internal/finance/refund/infrastructure/repository"
	outboxRepoImpl "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/midtrans"
	"github.com/hishumi/backend/pkg/testdb"
)

// TestEnsureResolutionRefund_RealDBLostAckRecovery proves the full recovery
// path against real persistence: a gateway-success refund that never received
// its internal webhook ack is reconciled once, then repeated calls are no-ops.
func TestEnsureResolutionRefund_RealDBLostAckRecovery(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())

	buyerID, sellerID, orderID, escrowID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email)
		VALUES ($1,$2,$3),($4,$5,$6)
	`, buyerID, buyerID.String(), buyerID.String()+"@refund-recovery.test",
		sellerID, sellerID.String(), sellerID.String()+"@refund-recovery.test")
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
			1,1000,1000,0,
			0,0,1000,
			1000,'shipped',NOW()+INTERVAL '1 hour',
			'Recovery Store','1_3_days',
			'Seller Name','081200000001','Buyer Name','081200000002'
		)
	`, orderID, buyerID, sellerID)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO escrows (id, order_id, amount, status, created_at)
		VALUES ($1,$2,1000,'holding',NOW())
	`, escrowID, orderID)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO financial_accounts (
			id, user_id, account_type, balance, currency, name, is_active, created_at, updated_at
		)
		SELECT $1, NULL, 'GATEWAY_CLEARING', 1000, 'IDR', 'Gateway Clearing', true, NOW(), NOW()
		WHERE NOT EXISTS (
			SELECT 1 FROM financial_accounts WHERE user_id IS NULL AND account_type = 'GATEWAY_CLEARING'
		)
	`, uuid.New())
	require.NoError(t, err)

	key := "resolution_case_" + uuid.NewString()
	refund := entity.NewSystemRefund(orderID, buyerID, sellerID, uuid.Nil, entity.RefundReasonItemDamaged, 1000, 0, nil)
	require.NoError(t, refund.MarkGatewayDispatched(key, nil, time.Now()))
	refundRepo := refundRepoImpl.NewRefundRepository()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := refundRepo.Create(ctx, tx, refund)
		return err
	}))

	gw := &recoveryGateway{inquiry: &midtrans.RefundInquiry{
		Found: true, RefundKey: key, ChargeID: "charge-real-db",
		Amount: 1000, TransactionStatus: string(midtrans.StatusRefund),
	}}
	svc := &RefundService{
		refundRepo:              refundRepo,
		orderRepo:               orderRepoImpl.NewOrderRepository(),
		escrowService:           escrowApp.NewEscrowService(database, zap.NewNop()),
		outboxRepo:              outboxRepoImpl.NewOutboxRepository(database),
		gatewayLogger:           zap.NewNop(),
		gatewayClient:           gw,
		financeReverser:         financeApp.NewFinanceService(),
		orderRefundStatusSyncer: &noopOrderRefundStatusSyncer{},
	}
	in := ResolutionRefundInput{
		OrderID: orderID, BuyerID: buyerID, SellerID: sellerID,
		ProductAmount: 1000, ShippingAmount: 0, PD: 1000, S: 0, C: 0,
		Reason: entity.RefundReasonItemDamaged, IdempotencyKey: key,
	}

	var first *ResolutionRefundResult
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var ensureErr error
		first, ensureErr = svc.EnsureResolutionRefund(ctx, tx, in)
		return ensureErr
	}))
	require.NotNil(t, first)
	assert.Equal(t, ResolutionRefundSucceeded, first.Outcome)
	assert.Zero(t, gw.refundCall, "gateway already recorded the refund; no second dispatch")

	var gatewayStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT gateway_status FROM refunds WHERE id=$1`, refund.ID).Scan(&gatewayStatus))
	assert.Equal(t, string(entity.GatewayRefundSucceeded), gatewayStatus)

	var escrowStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM escrows WHERE id=$1`, escrowID).Scan(&escrowStatus))
	assert.Equal(t, "refunded", escrowStatus)

	var ledgerCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key=$1`,
		"refund_reversal_"+refund.ID.String()).Scan(&ledgerCount))
	assert.Equal(t, 1, ledgerCount, "refund reversal must be posted exactly once")

	// Repeated recovery is a no-op: no second gateway call, no double ledger.
	var second *ResolutionRefundResult
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var ensureErr error
		second, ensureErr = svc.EnsureResolutionRefund(ctx, tx, in)
		return ensureErr
	}))
	require.NotNil(t, second)
	assert.Equal(t, ResolutionRefundSucceeded, second.Outcome)
	assert.Zero(t, gw.refundCall)
	assert.Equal(t, 1, gw.inquiryCall, "already-succeeded recovery must not re-inquire")
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key=$1`,
		"refund_reversal_"+refund.ID.String()).Scan(&ledgerCount))
	assert.Equal(t, 1, ledgerCount, "repeated recovery must not double-post the ledger")
}
