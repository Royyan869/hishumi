//go:build integration

package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	verificationApp "github.com/hishumi/backend/internal/governance/verification/application"
	verificationRepo "github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPurchasePreflight_RealDB_ExactAndReadOnly proves the preflight decision
// uses the real lifetime accumulation + real global KYC authority, and never
// creates an order (or otherwise mutates the order table).
func TestPurchasePreflight_RealDB_ExactAndReadOnly(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)
	database := db.NewFromPool(tdb.Pool())

	// Prior completed lifetime = Rp500,000. This is real persisted history.
	seedGateOrder(t, ctx, tdb, uuid.New(), buyerID, sellerID, 500_000, "completed", true)

	verificationService := verificationApp.NewVerificationService(
		database,
		verificationRepo.NewUserVerificationRepository(),
		nil, nil, nil,
	)
	orderRepo := orderRepoImpl.NewOrderRepository()
	sourceID := uuid.New()

	newPreflight := func(escrow int64) *OrderPreflightService {
		token := preflightToken(buyerID, sourceID, escrow, escrow+100_000)
		return &OrderPreflightService{
			orderRepo:     orderRepo,
			tokenRepo:     &preflightTokenRepo{token: token},
			buyerKYCGuard: verificationService,
		}
	}

	countOrders := func() int64 {
		var count int64
		require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM orders`).Scan(&count))
		return count
	}

	before := countOrders()

	tokenID := uuid.New()
	preflight := func(escrow int64) (*PurchasePreflightResult, error) {
		var res *PurchasePreflightResult
		err := tdb.WithTx(ctx, func(tx db.Tx) error {
			var callErr error
			res, callErr = newPreflight(escrow).PreflightPurchase(ctx, tx, PurchasePreflightInput{
				BuyerID:        buyerID,
				SourceType:     entity.OrderSourceForSale,
				SourceID:       sourceID,
				Quantity:       1,
				PricingTokenID: &tokenID,
			})
			return callErr
		})
		return res, err
	}

	// Missing verification row + exact 500k current → lifetime reaches 1M,
	// therefore KYC is required. Fail closed for a missing row.
	res, err := preflight(500_000)
	require.NoError(t, err)
	assert.True(t, res.KYCRequired)
	assert.Equal(t, PurchasePreflightDecisionRequired, res.Decision)
	assert.True(t, res.Exact)

	// Below threshold with the exact amount → eligible without KYC.
	res, err = preflight(499_999)
	require.NoError(t, err)
	assert.False(t, res.KYCRequired)
	assert.Equal(t, PurchasePreflightDecisionEligible, res.Decision)

	// Approved global KYC → eligible at/above the threshold.
	seedVerificationStatus(t, ctx, tdb, buyerID, "approved")
	res, err = preflight(500_000)
	require.NoError(t, err)
	assert.False(t, res.KYCRequired)
	assert.Equal(t, PurchasePreflightDecisionEligible, res.Decision)

	// Read-only: no order was created by any of the preflight calls.
	assert.Equal(t, before, countOrders())
}

// TestOrderCreationKYCGate_RealDB_MatchesPreflight proves creation consumes the
// same canonical rule and real KYC authority as preflight.
func TestOrderCreationKYCGate_RealDB_MatchesPreflight(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)
	database := db.NewFromPool(tdb.Pool())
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

	evaluate := func(current int64) error {
		return tdb.WithTx(ctx, func(tx db.Tx) error {
			return svc.enforceOrderCreationKYC(ctx, tx, buyerID, current)
		})
	}

	// Missing row at threshold → KYC required.
	err := evaluate(100_000)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "KYC")

	// Below threshold → allowed without KYC.
	require.NoError(t, evaluate(99_999))

	// Approved → allowed at threshold.
	seedVerificationStatus(t, ctx, tdb, buyerID, "approved")
	require.NoError(t, evaluate(100_000))
}
