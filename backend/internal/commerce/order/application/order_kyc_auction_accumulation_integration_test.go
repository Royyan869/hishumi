//go:build integration

package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// A completed AUCTION purchase counts toward the SAME lifetime accumulation
// used by a For Sale (Buy) purchase. This is the Buy-side proof of the shared
// accumulation authority (the Bid-side proof lives in the auction package).
func TestBuyKYCGate_RealDB_AuctionCompletedCountsTowardBuyAccumulation(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)

	// Prior COMPLETED Auction purchase: canonical base 500k.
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
			500000,500000,0,0,0,
			500000,0,600000,
			'completed',NOW(),NOW()+INTERVAL '1 hour','KYC Auction Store',
			'KYC Sender','0800000000','KYC Recipient','0811111111',
			NOW(),NOW()
		)
	`, uuid.New(), buyerID, sellerID)
	require.NoError(t, err)

	// Proposed For Sale purchase: 500k. 500k + 500k reaches the threshold.
	currentID := uuid.New()
	seedGateOrder(t, ctx, tdb, currentID, buyerID, sellerID, 500_000, "shipped", false)

	svc := &OrderCompletionService{
		repo:          orderRepoImpl.NewOrderRepository(),
		buyerKYCGuard: &stubBuyerKYCGuard{approved: false},
	}
	order := entityOrderStub{id: currentID, buyerID: buyerID, base: 500_000}.toEntity()

	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.enforcePurchaseKYC(ctx, tx, order)
	})
	require.ErrorIs(t, err, verificationEntity.ErrKYCRequired,
		"completed Auction 500k + proposed For Sale 500k must require KYC")

	// Sanity: the auction order is really completed history.
	var completedTotal int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COALESCE(SUM(buyer_funded_base_amount), 0)
		FROM orders
		WHERE buyer_id = $1 AND completed_at IS NOT NULL
	`, buyerID).Scan(&completedTotal))
	require.Equal(t, int64(500_000), completedTotal)
}
