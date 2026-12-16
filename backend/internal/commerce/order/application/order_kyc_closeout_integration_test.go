//go:build integration

package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	auctionRepoImpl "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	verificationApp "github.com/hishumi/backend/internal/governance/verification/application"
	verificationRepo "github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedCloseoutBuyNowAuction(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	sellerID uuid.UUID,
	buyNowPrice int64,
) uuid.UUID {
	t.Helper()

	productID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO products (
			id, seller_id, title, description, media_urls, variety_custom,
			gender, preparation_time, created_at, updated_at
		)
		VALUES ($1, $2, 'KYC Closeout Auction', 'desc', '[]', 'Kohaku',
			'unknown', '1_3_days', NOW(), NOW())
	`, productID, sellerID)
	require.NoError(t, err)

	auctionID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO auctions (
			id, seller_id, product_id, start_price, bid_increment, buy_now_price,
			start_at, end_at, status, created_at, updated_at,
			anti_snipe_extension_seconds
		)
		VALUES ($1, $2, $3, 10000, 1000, $4,
			NOW() - INTERVAL '1 hour', $5, 'active', NOW(), NOW(), 0)
	`, auctionID, sellerID, productID, buyNowPrice, time.Now().Add(time.Hour))
	require.NoError(t, err)

	return auctionID
}

// Scenario 3 from the closeout request: a completed For Sale purchase counts
// toward the same lifetime accumulation when the buyer starts an Auction Buy.
func TestBuyKYC_RealDB_ForSaleCompletedPlusAuctionBuyNowRequiresKYC(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)
	database := db.NewFromPool(tdb.Pool())

	// Prior completed For Sale purchase: Rp500.000.
	seedGateOrder(t, ctx, tdb, uuid.New(), buyerID, sellerID, 500_000, "completed", true)
	auctionID := seedCloseoutBuyNowAuction(t, ctx, tdb, sellerID, 500_000)

	verificationService := verificationApp.NewVerificationService(
		database,
		verificationRepo.NewUserVerificationRepository(),
		nil, nil, nil,
	)
	svc := &OrderPreflightService{
		orderRepo:     orderRepoImpl.NewOrderRepository(),
		auctionRepo:   auctionRepoImpl.NewAuctionRepository(),
		buyerKYCGuard: verificationService,
	}

	var result *PurchasePreflightResult
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var callErr error
		result, callErr = svc.PreflightPurchase(ctx, tx, PurchasePreflightInput{
			BuyerID:    buyerID,
			SourceType: orderEntity.OrderSourceAuction,
			SourceID:   auctionID,
			Quantity:   1,
		})
		return callErr
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.KYCRequired,
		"For Sale completed 500k + Auction Buy 500k must require KYC")
	assert.Equal(t, PurchasePreflightDecisionRequired, result.Decision)
	assert.Equal(t, int64(500_000), result.CurrentBase)
	assert.False(t, result.Exact, "Auction Buy Now preflight uses the server Buy Now price as a lower bound")
}

// Scenario 4 from the closeout request: Rp900.000 completed accumulation plus
// an exact Rp50.000 candidate stays below the threshold.
func TestBuyKYC_RealDB_900kPlus50kDoesNotRequireKYC(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)
	database := db.NewFromPool(tdb.Pool())

	// Prior completed lifetime: Rp900.000.
	seedGateOrder(t, ctx, tdb, uuid.New(), buyerID, sellerID, 900_000, "completed", true)

	verificationService := verificationApp.NewVerificationService(
		database,
		verificationRepo.NewUserVerificationRepository(),
		nil, nil, nil,
	)
	svc := &OrderCreationService{
		repo:          orderRepoImpl.NewOrderRepository(),
		buyerKYCGuard: verificationService,
	}

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.enforceOrderCreationKYC(ctx, tx, buyerID, 50_000)
	})
	require.NoError(t, err,
		"900k completed + 50k candidate is below the 1M threshold; no KYC required")
}
