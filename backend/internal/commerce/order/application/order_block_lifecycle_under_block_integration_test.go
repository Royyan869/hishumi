//go:build integration

package application

// TASK 4F-5C §7: EXISTING ORDER LIFECYCLE UNDER ACTIVE BLOCK (real Postgres).
//
// An order created before Block became active must remain fully operable
// after Block: the Block gates live exclusively on NEW-transaction initiation
// boundaries (order creation, bid placement, negotiation start) and must not
// appear in read/ship/complete/settlement/resolution/refund/cancel paths.
// Proven here by direct execution through the real services with a real
// bilateral Block active between buyer and seller:
//
//   - read: order detail remains accessible to the participant;
//   - ship: seller MarkShipped on the pre-block paid order;
//   - complete: buyer Complete releases escrow + posts ledger transitions;
//   - auto-release: CompleteDueAutoRelease on a due pre-block shipped order;
//   - refund intake: buyer CreateRefund on a pre-block shipped order;
//   - resolution: buyer CreateCase → seller accept (full refund) → Execute
//     closes the case with a settled refund — all while Block is active.
//
// Cancel-after-Block is proven by execution in tests/
// (TestOrderBlock_ExistingOrder_LifecyclePreserved); settlement/webhook
// finalization shares the exact MarkPaid path proven there and carries no
// Block gate by construction (see §7 matrix in the task report).

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepoimpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	resolutionentity "github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	resolutionrepoimpl "github.com/hishumi/backend/internal/commerce/order/resolution/infrastructure/repository"
	resolutionapp "github.com/hishumi/backend/internal/commerce/order/resolution/application"
	escrowapp "github.com/hishumi/backend/internal/core/escrow/application"
	escrowentity "github.com/hishumi/backend/internal/core/escrow/entity"
	escrowrepoimpl "github.com/hishumi/backend/internal/core/escrow/infrastructure/repository"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	refundapp "github.com/hishumi/backend/internal/finance/refund/application"
	refundentity "github.com/hishumi/backend/internal/finance/refund/entity"
	refundrepoimpl "github.com/hishumi/backend/internal/finance/refund/infrastructure/repository"
	socialapp "github.com/hishumi/backend/internal/social/graph/application"
	socialrepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

type blockLifecycleAccountChecker struct{}

func (blockLifecycleAccountChecker) EnsureActive(context.Context, uuid.UUID) error { return nil }
func (blockLifecycleAccountChecker) GetStatus(context.Context, uuid.UUID) (string, error) {
	return "active", nil
}
func (blockLifecycleAccountChecker) IsBanned(context.Context, uuid.UUID) (bool, error) { return false, nil }

// blockLifecycleCompletionSvc wires the real completion service with a
// non-nil account checker (buyer/seller-initiated paths enforce it) and the
// canonical resolution + refund guards.
func blockLifecycleCompletionSvc(t *testing.T, tdb *testdb.TestDB) *OrderCompletionService {
	t.Helper()
	database := db.NewFromPool(tdb.Pool())
	escrowService := escrowapp.NewEscrowService(database, zap.NewNop())
	paymentService := NewOrderPaymentService(escrowService)
	paymentService.SetFinanceReleaseRecorder(financeapp.NewFinanceService())

	svc := NewOrderCompletionService(
		blockLifecycleAccountChecker{},
		outboxrepo.NewOutboxRepository(database),
		paymentService,
		nil,
		escrowService,
		zap.NewNop(),
	)
	svc.SetResolutionCaseGuard(resolutionrepoimpl.NewResolutionCaseRepository())
	svc.refundReleaseGuard = refundrepoimpl.NewRefundRepository()
	return svc
}

func blockLifecycleSocialSvc(t *testing.T, tdb *testdb.TestDB) *socialapp.SocialService {
	t.Helper()
	database := db.NewFromPool(tdb.Pool())
	return socialapp.NewSocialService(
		database,
		socialrepo.NewSocialRepository(),
		outboxrepo.NewOutboxRepository(database),
	)
}

// seedBlockLifecycleOrder seeds a paid (shippable) or shipped order with a
// holding escrow, a settlement payment, and funded finance accounts — the
// canonical money shape the completion path requires.
func seedBlockLifecycleOrder(t *testing.T, tdb *testdb.TestDB, status orderentity.Status, autoReleaseAt *time.Time) (orderID, escrowID, buyerID, sellerID uuid.UUID) {
	t.Helper()
	ctx := context.Background()

	buyerID, sellerID = uuid.New(), uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email)
		VALUES ($1,$2,$3),($4,$5,$6)
	`, buyerID, buyerID.String(), buyerID.String()+"@block.lifecycle.test",
		sellerID, sellerID.String(), sellerID.String()+"@block.lifecycle.test")
	require.NoError(t, err)

	orderRepo := orderrepoimpl.NewOrderRepository()
	escrowRepo := escrowrepoimpl.NewEscrowRepository()
	order := &orderentity.Order{
		ID:                      uuid.New(),
		BuyerID:                 buyerID,
		SellerID:                sellerID,
		SourceType:              orderentity.OrderSourceForSale,
		SourceID:                uuid.New(),
		Quantity:                1,
		UnitPrice:               money.New(100_000),
		Subtotal:                money.New(100_000),
		ShippingTotal:           money.Zero(),
		CommissionPercent:       10,
		CommissionAmount:        money.New(10_000),
		ServiceFeeAmount:        money.Zero(),
		TotalPayableAmount:      money.New(100_000),
		BuyerFundedBaseAmount:   money.New(100_000),
		Status:                  status,
		PreparationTimeSnapshot: "1_3_days",
		AutoReleaseAt:           autoReleaseAt,
		CreatedAt:               time.Now(),
		UpdatedAt:               time.Now(),
	}
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return orderRepo.CreateOrderTx(ctx, tx, order)
	}))

	escrow, err := escrowentity.NewEscrow(order.ID, 100_000)
	require.NoError(t, err)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return escrowRepo.Create(ctx, tx, escrow)
	}))

	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO payments (
			id, user_id, payment_number, midtrans_order_id,
			gross_amount, status, reference_type, reference_id,
			expired_at, created_at, updated_at
		) VALUES (
			$1,$2,$3,$4,$5,'settlement','order',$6,NOW()+INTERVAL '1 hour',NOW(),NOW()
		)
	`, uuid.New(), buyerID, "PAY-"+uuid.New().String(), "MID-"+uuid.New().String(),
		100_000, order.ID)
	require.NoError(t, err)

	for _, account := range []struct {
		kind    string
		name    string
		balance int64
	}{
		{"GATEWAY_CLEARING", "Gateway Clearing", 100_000},
		{"PLATFORM_REVENUE", "Platform Revenue", 0},
	} {
		_, err = tdb.Pool().Exec(ctx, `
			INSERT INTO financial_accounts (
				id, user_id, account_type, balance, currency, name, is_active, created_at, updated_at
			)
			SELECT $1, NULL, $2::varchar, $4, 'IDR', $3::varchar, true, NOW(), NOW()
			WHERE NOT EXISTS (
				SELECT 1 FROM financial_accounts
				WHERE user_id IS NULL AND account_type = $2::varchar
			)
		`, uuid.New(), account.kind, account.name, account.balance)
		require.NoError(t, err)
	}

	return order.ID, escrow.ID, buyerID, sellerID
}

// TestOrderBlock_Lifecycle_ShipCompleteUnderBlock proves read + ship +
// complete (with escrow release and ledger transition) on a pre-block order
// while a real bilateral Block is active.
func TestOrderBlock_Lifecycle_ShipCompleteUnderBlock(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	orderID, escrowID, buyerID, sellerID := seedBlockLifecycleOrder(t, tdb, orderentity.StatusPaid, nil)
	socialSvc := blockLifecycleSocialSvc(t, tdb)
	require.NoError(t, socialSvc.Block(ctx, sellerID, buyerID))

	// 1. Read path: order detail remains accessible.
	repoOrder, err := func() (*orderentity.Order, error) {
		var o *orderentity.Order
		err := tdb.WithTx(ctx, func(tx db.Tx) error {
			var inner error
			o, inner = orderrepoimpl.NewOrderRepository().GetByID(ctx, tx, orderID)
			return inner
		})
		return o, err
	}()
	require.NoError(t, err)
	require.NotNil(t, repoOrder)
	require.Equal(t, orderID, repoOrder.ID)

	completionSvc := blockLifecycleCompletionSvc(t, tdb)

	// 2. Seller ships the pre-block order while Block is active.
	proofType := "tracking"
	trackingRef := "BLOCK-SHIP-123456"
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return completionSvc.MarkShipped(ctx, tx, sellerID, orderID, "ship-key-1", &proofType, &trackingRef, nil, nil)
	}))
	var shippedStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&shippedStatus))
	require.Equal(t, string(orderentity.StatusShipped), shippedStatus)

	// 3. Buyer completes: escrow releases + ledger posts, despite active Block.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return completionSvc.Complete(ctx, tx, buyerID, orderID, "complete-key-1")
	}))

	var finalStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&finalStatus))
	require.Equal(t, string(orderentity.StatusCompleted), finalStatus)

	var escrowStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM escrows WHERE id = $1`, escrowID).Scan(&escrowStatus))
	require.Equal(t, string(escrowentity.EscrowStatusReleased), escrowStatus, "buyer completion must release escrow even under Block")

	var ledgerCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1`,
		"order_release_"+orderID.String()).Scan(&ledgerCount))
	require.Equal(t, 1, ledgerCount, "exactly one canonical release ledger entry must post under Block")
}

// scriptedBlockLifecycleRefundExecutor settles the gateway refund by
// creating the REAL refund decision row (so resolution_cases.refund_id FK
// holds) and reporting success. Gateway I/O itself is out of scope:
// execution wiring under Block is under test, not the gateway.
type scriptedBlockLifecycleRefundExecutor struct{}

func (scriptedBlockLifecycleRefundExecutor) EnsureResolutionRefund(ctx context.Context, tx db.Tx, in resolutionapp.RefundExecutionInput) (resolutionapp.RefundExecutionResult, error) {
	refund := refundentity.NewRefund(in.OrderID, in.BuyerID, in.SellerID,
		refundentity.RefundReason(in.Reason), in.Description, in.ProductAmount+in.ShippingAmount)
	_, created, err := refundrepoimpl.NewRefundRepository().Create(ctx, tx, refund)
	if err != nil {
		return resolutionapp.RefundExecutionResult{}, err
	}
	return resolutionapp.RefundExecutionResult{RefundID: created.ID, Outcome: resolutionapp.RefundSucceeded}, nil
}

// TestOrderBlock_Lifecycle_AutoReleaseRefundResolutionUnderBlock proves the
// worker auto-release path plus the refund-intake and resolution-accept
// execution paths on pre-block orders while Block is active.
func TestOrderBlock_Lifecycle_AutoReleaseRefundResolutionUnderBlock(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	socialSvc := blockLifecycleSocialSvc(t, tdb)
	completionSvc := blockLifecycleCompletionSvc(t, tdb)

	// --- Auto-release on a due pre-block shipped order. ---
	pastDeadline := time.Now().Add(-time.Hour)
	autoOrderID, autoEscrowID, _, autoSellerID := seedBlockLifecycleOrder(t, tdb, orderentity.StatusShipped, &pastDeadline)
	_ = autoSellerID
	autoBuyerID := func() uuid.UUID {
		var id uuid.UUID
		require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT buyer_id FROM orders WHERE id = $1`, autoOrderID).Scan(&id))
		return id
	}()
	var autoSeller uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT seller_id FROM orders WHERE id = $1`, autoOrderID).Scan(&autoSeller))
	require.NoError(t, socialSvc.Block(ctx, autoSeller, autoBuyerID))

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return completionSvc.CompleteDueAutoRelease(ctx, tx, autoOrderID)
	}))
	var autoStatus, autoEscrowStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM orders WHERE id = $1`, autoOrderID).Scan(&autoStatus))
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM escrows WHERE id = $1`, autoEscrowID).Scan(&autoEscrowStatus))
	require.Equal(t, string(orderentity.StatusCompleted), autoStatus, "due auto-release must complete under Block")
	require.Equal(t, string(escrowentity.EscrowStatusReleased), autoEscrowStatus)

	// --- Refund intake on a pre-block shipped order. ---
	refundOrderID, _, refundBuyerID, refundSellerID := seedBlockLifecycleOrder(t, tdb, orderentity.StatusShipped, nil)
	require.NoError(t, socialSvc.Block(ctx, refundSellerID, refundBuyerID))
	refundSvc := refundapp.NewRefundService(
		escrowapp.NewEscrowService(database, zap.NewNop()),
		outboxrepo.NewOutboxRepository(database),
	)
	refundSvc.SetResolutionCaseGuard(resolutionrepoimpl.NewResolutionCaseRepository())
	desc := "item arrived damaged"
	var createdRefund *refundentity.Refund
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		createdRefund, err = refundSvc.CreateRefund(ctx, tx, refundOrderID, refundBuyerID, refundapp.CreateRefundInput{
			IdempotencyKey:  "refund-block-1",
			Reason:          string(refundentity.RefundReasonItemDamaged),
			Description:     &desc,
			RequestedAmount: 100_000,
		})
		return err
	}))
	require.NotNil(t, createdRefund, "refund intake must stay operable under Block")

	// --- Resolution cycle on a pre-block shipped order (buyer case → seller
	// --- accept = full refund → Execute settles and closes). ---
	resOrderID, _, resBuyerID, resSellerID := seedBlockLifecycleOrder(t, tdb, orderentity.StatusShipped, nil)
	require.NoError(t, socialSvc.Block(ctx, resSellerID, resBuyerID))
	resolutionSvc := resolutionapp.NewService(
		database,
		resolutionrepoimpl.NewResolutionCaseRepository(),
		orderrepoimpl.NewOrderRepository(),
		escrowapp.NewEscrowService(database, zap.NewNop()),
		scriptedBlockLifecycleRefundExecutor{},
		nil,
		outboxrepo.NewOutboxRepository(database),
	)
	evidence := "https://cdn.example.test/evidence/photo.jpg"
	opened, err := resolutionSvc.CreateCase(ctx, resOrderID, resBuyerID, resolutionapp.CreateInput{
		ReasonCode:   resolutionentity.ReasonItemDamaged,
		Description:  &desc,
		EvidenceURLs: []string{evidence},
	})
	require.NoError(t, err, "resolution intake must stay operable under Block")
	require.NotNil(t, opened)
	decided, err := resolutionSvc.SellerRespond(ctx, opened.ID, resSellerID, resolutionapp.SellerResponseInput{
		Decision:     resolutionentity.SellerAccepted,
		EvidenceURLs: []string{evidence},
	})
	require.NoError(t, err, "seller accept must execute under Block")
	require.NotNil(t, decided)
	require.NotNil(t, decided.ClosedAt, "accepted resolution must close via Execute under Block")
}
