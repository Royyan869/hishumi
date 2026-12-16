//go:build integration

package application

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// REFUND-AWARE LIFETIME ACCUMULATION — Batch 5B proof
//
// Net contribution per completed order =
//   max(buyer_funded_base_amount - gateway-succeeded refund cash, 0).
// Only refunds rows with gateway_status = 'succeeded' on a buyer-owing
// decision reduce accumulation; each order has at most one refunds row
// (ux_refunds_one_per_order), so a refund is counted exactly once.
// ============================================================================

func sumNet(t *testing.T, ctx context.Context, tdb *testdb.TestDB, buyerID uuid.UUID) int64 {
	t.Helper()
	repo := orderRepoImpl.NewOrderRepository()
	var total int64
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		total, err = repo.SumCompletedBuyerFundedBaseTx(ctx, tx, buyerID, uuid.Nil)
		return err
	}))
	return total
}

func TestRefundNet_RealDB_FullRefundZeroesContribution(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)

	completedID := uuid.New()
	seedGateOrder(t, ctx, tdb, completedID, buyerID, sellerID, 600_000, "completed", true)
	seedSucceededRefund(t, ctx, tdb, completedID, buyerID, sellerID, "seller_approved", 600_000, 600_000, 0)

	assert.Equal(t, int64(0), sumNet(t, ctx, tdb, buyerID),
		"a fully refunded purchase contributes nothing")

	currentID := uuid.New()
	seedGateOrder(t, ctx, tdb, currentID, buyerID, sellerID, 500_000, "shipped", false)
	svc := &OrderCompletionService{repo: orderRepoImpl.NewOrderRepository(), buyerKYCGuard: &stubBuyerKYCGuard{approved: false}}
	order := entityOrderStub{id: currentID, buyerID: buyerID, base: 500_000}.toEntity()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.enforcePurchaseKYC(ctx, tx, order)
	}), "net 0 + 500k is below the threshold; no KYC row is required")
}

func TestRefundNet_RealDB_PartialRefundReducesByExactAmount(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)

	completedID := uuid.New()
	seedGateOrder(t, ctx, tdb, completedID, buyerID, sellerID, 600_000, "completed", true)
	// Product/shipping split proves the component math: 150k + 50k = 200k.
	seedSucceededRefund(t, ctx, tdb, completedID, buyerID, sellerID, "seller_approved", 200_000, 150_000, 50_000)

	assert.Equal(t, int64(400_000), sumNet(t, ctx, tdb, buyerID),
		"partial refund must reduce the contribution by exactly the refunded cash")

	svc := &OrderCompletionService{repo: orderRepoImpl.NewOrderRepository(), buyerKYCGuard: &stubBuyerKYCGuard{approved: false}}

	belowID := uuid.New()
	seedGateOrder(t, ctx, tdb, belowID, buyerID, sellerID, 500_000, "shipped", false)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.enforcePurchaseKYC(ctx, tx, entityOrderStub{id: belowID, buyerID: buyerID, base: 500_000}.toEntity())
	}), "net 400k + 500k = 900k is below the threshold")

	atID := uuid.New()
	seedGateOrder(t, ctx, tdb, atID, buyerID, sellerID, 600_000, "shipped", false)
	require.ErrorIs(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.enforcePurchaseKYC(ctx, tx, entityOrderStub{id: atID, buyerID: buyerID, base: 600_000}.toEntity())
	}), verificationEntity.ErrKYCRequired, "net 400k + 600k reaches the threshold")
}

func TestRefundNet_RealDB_SecondRefundRowRejected(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)

	completedID := uuid.New()
	seedGateOrder(t, ctx, tdb, completedID, buyerID, sellerID, 600_000, "completed", true)
	seedSucceededRefund(t, ctx, tdb, completedID, buyerID, sellerID, "seller_approved", 200_000, 200_000, 0)

	// A second refunds row for the same order must be rejected by the schema,
	// so a refund can never be deducted twice.
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO refunds (
			order_id, buyer_id, seller_id, reason, requested_amount, status,
			final_refund_amount, refunded_product_amount, refunded_shipping_amount,
			gateway_status, refunded_at
		) VALUES (
			$1,$2,$3,'item_damaged',100000,'seller_approved',
			100000,100000,0,
			'succeeded',NOW()
		)
	`, completedID, buyerID, sellerID)
	require.Error(t, err, "one refunds row per order must be enforced")
	assert.Contains(t, err.Error(), "ux_refunds_one_per_order")

	assert.Equal(t, int64(400_000), sumNet(t, ctx, tdb, buyerID),
		"the rejected duplicate must not change accumulation")
}

func TestRefundNet_RealDB_OverRefundClampedAtZero(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)

	completedID := uuid.New()
	seedGateOrder(t, ctx, tdb, completedID, buyerID, sellerID, 100_000, "completed", true)
	// A refund row larger than the order base (data anomaly) must not drive
	// accumulation negative: the per-order floor is zero.
	seedSucceededRefund(t, ctx, tdb, completedID, buyerID, sellerID, "system_refunded", 5_000_000, 5_000_000, 0)

	assert.Equal(t, int64(0), sumNet(t, ctx, tdb, buyerID),
		"refund larger than the order must clamp that order to zero, never negative")
}

func TestRefundNet_RealDB_NonSettledAndNonOwingRefundsIgnored(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)

	completedID := uuid.New()
	seedGateOrder(t, ctx, tdb, completedID, buyerID, sellerID, 800_000, "completed", true)

	// Each refunds row needs its own (non-completed) order: one row per order.
	seedNonCompletedOrderWithRefund := func(gateway, decision string) {
		t.Helper()
		orderID := uuid.New()
		seedGateOrder(t, ctx, tdb, orderID, buyerID, sellerID, 800_000, "shipped", false)
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO refunds (
				order_id, buyer_id, seller_id, reason, requested_amount, status,
				final_refund_amount, refunded_product_amount, refunded_shipping_amount,
				gateway_status, refunded_at
			) VALUES (
				$1,$2,$3,'item_damaged',800000,$4::refund_status_enum,
				800000,800000,0,
				$5::text,NOW()
			)
		`, orderID, buyerID, sellerID, decision, gateway)
		require.NoError(t, err)
	}

	// Pending/failed/unsubmitted gateway rows: money never moved.
	seedNonCompletedOrderWithRefund("pending", "seller_approved")
	seedNonCompletedOrderWithRefund("failed", "seller_approved")
	seedNonCompletedOrderWithRefund("unsubmitted", "seller_approved")
	// Succeeded gateway row on a non-owing decision (seller wins): no money
	// to the buyer.
	seedNonCompletedOrderWithRefund("succeeded", "admin_released")

	assert.Equal(t, int64(800_000), sumNet(t, ctx, tdb, buyerID),
		"only gateway-succeeded refunds on buyer-owing decisions reduce accumulation")
}

func TestRefundNet_RealDB_ForSaleAndAuctionConsistent(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seedAuctionOrder := func(buyerID, sellerID uuid.UUID, base int64, refund *int64) {
		t.Helper()
		orderID := uuid.New()
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO orders (
				id, buyer_id, seller_id, source_type, source_id, quantity,
				unit_price, subtotal, shipping_total, commission_percent, commission_amount,
				buyer_funded_base_amount, service_fee_amount, total_payable_amount,
				status, completed_at, payment_expires_at, seller_store_name_snapshot,
				sender_name, sender_phone, recipient_name, recipient_phone,
				created_at, updated_at
			) VALUES (
				$1,$2,$3,'auction',$1,1,
				$4::bigint,$4::bigint,0,0,0,
				$4::bigint,0,($4::bigint + 100000),
				'completed',NOW(),NOW()+INTERVAL '1 hour','KYC Gate Store',
				'KYC Sender','0800000000','KYC Recipient','0811111111',
				NOW(),NOW()
			)
		`, orderID, buyerID, sellerID, base)
		require.NoError(t, err)
		if refund != nil {
			seedSucceededRefund(t, ctx, tdb, orderID, buyerID, sellerID, "system_refunded", *refund, *refund, 0)
		}
	}

	for _, tc := range []struct {
		name          string
		refundForSale *int64
		refundAuction *int64
	}{
		{"refund on for_sale", ptrInt64(200_000), nil},
		{"refund on auction", nil, ptrInt64(200_000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buyerID := seedKYCUser(t, ctx, tdb)
			sellerID := seedKYCUser(t, ctx, tdb)
			seedGateOrder(t, ctx, tdb, uuid.New(), buyerID, sellerID, 400_000, "completed", true)
			if tc.refundForSale != nil {
				forSaleID := uuid.New()
				seedGateOrder(t, ctx, tdb, forSaleID, buyerID, sellerID, 400_000, "completed", true)
				seedSucceededRefund(t, ctx, tdb, forSaleID, buyerID, sellerID, "seller_approved", *tc.refundForSale, *tc.refundForSale, 0)
				seedAuctionOrder(buyerID, sellerID, 400_000, nil)
			} else {
				seedGateOrder(t, ctx, tdb, uuid.New(), buyerID, sellerID, 400_000, "completed", true)
				seedAuctionOrder(buyerID, sellerID, 400_000, tc.refundAuction)
			}

			// Gross would be 1.0M+; net is 400k + 200k + 400k = 1.0M in both
			// variants, so a 1-rupiah current purchase reaches the threshold.
			assert.Equal(t, int64(1_000_000), sumNet(t, ctx, tdb, buyerID))
			svc := &OrderCompletionService{repo: orderRepoImpl.NewOrderRepository(), buyerKYCGuard: &stubBuyerKYCGuard{approved: false}}
			currentID := uuid.New()
			seedGateOrder(t, ctx, tdb, currentID, buyerID, sellerID, 1, "shipped", false)
			require.ErrorIs(t, tdb.WithTx(ctx, func(tx db.Tx) error {
				return svc.enforcePurchaseKYC(ctx, tx, entityOrderStub{id: currentID, buyerID: buyerID, base: 1}.toEntity())
			}), verificationEntity.ErrKYCRequired)
		})
	}
}

func TestRefundNet_RealDB_ThresholdComputedFromNet(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)

	completedID := uuid.New()
	seedGateOrder(t, ctx, tdb, completedID, buyerID, sellerID, 1_000_000, "completed", true)
	seedSucceededRefund(t, ctx, tdb, completedID, buyerID, sellerID, "seller_approved", 100_000, 100_000, 0)
	require.Equal(t, int64(900_000), sumNet(t, ctx, tdb, buyerID))

	svc := &OrderCompletionService{repo: orderRepoImpl.NewOrderRepository(), buyerKYCGuard: &stubBuyerKYCGuard{approved: false}}

	justBelowID := uuid.New()
	seedGateOrder(t, ctx, tdb, justBelowID, buyerID, sellerID, 99_999, "shipped", false)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.enforcePurchaseKYC(ctx, tx, entityOrderStub{id: justBelowID, buyerID: buyerID, base: 99_999}.toEntity())
	}), "net 900k + 99,999 = 999,999 is below the threshold")

	atThresholdID := uuid.New()
	seedGateOrder(t, ctx, tdb, atThresholdID, buyerID, sellerID, 100_000, "shipped", false)
	require.ErrorIs(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.enforcePurchaseKYC(ctx, tx, entityOrderStub{id: atThresholdID, buyerID: buyerID, base: 100_000}.toEntity())
	}), verificationEntity.ErrKYCRequired, "net 900k + 100k reaches the threshold")
}

func TestRefundNet_RealDB_ConcurrentUnrelatedRefundDoesNotDisturbGate(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)

	seedGateOrder(t, ctx, tdb, uuid.New(), buyerID, sellerID, 500_000, "completed", true)
	currentID := uuid.New()
	seedGateOrder(t, ctx, tdb, currentID, buyerID, sellerID, 500_000, "shipped", false)

	// An unrelated shipped order receives its gateway-settled refund while the
	// completion gate for the current order is being evaluated. The shipped
	// order was never in the accumulation, so the decision is unaffected.
	unrelatedID := uuid.New()
	seedGateOrder(t, ctx, tdb, unrelatedID, buyerID, sellerID, 300_000, "shipped", false)

	svc := &OrderCompletionService{repo: orderRepoImpl.NewOrderRepository(), buyerKYCGuard: &stubBuyerKYCGuard{approved: false}}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `
				INSERT INTO refunds (
					order_id, buyer_id, seller_id, reason, requested_amount, status,
					final_refund_amount, refunded_product_amount, refunded_shipping_amount,
					gateway_status, refunded_at
				) VALUES (
					$1,$2,$3,'item_damaged',300000,'seller_approved',
					300000,300000,0,
					'succeeded',NOW()
				)
			`, unrelatedID, buyerID, sellerID)
			return err
		})
	}()

	order := entityOrderStub{id: currentID, buyerID: buyerID, base: 500_000}.toEntity()
	err := tdb.WithTx(ctx, func(tx db.Tx) error { return svc.enforcePurchaseKYC(ctx, tx, order) })
	wg.Wait()
	require.ErrorIs(t, err, verificationEntity.ErrKYCRequired,
		"500k completed + 500k current reaches the threshold regardless of the concurrent unrelated refund")
}

func ptrInt64(v int64) *int64 { return &v }
