//go:build integration

package tests

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	auctionentity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctioninfra "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	orderinfra "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	productinfra "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// S6-2D-B — Buy Now outcome authority. These tests prove the canonical model:
// a Buy Now purchase RESERVES the auction (active -> waiting_settlement,
// settlement_method = buy_now), becomes a completed sale only when payment
// settles (ended), and returns to the market when the purchase fails — never
// exposed as sold while pending and never attributed to a prior bidder.

func buyNowFixtureProduct(t *testing.T, ctx context.Context, testDB *testdb.TestDB, productRepo *productinfra.ProductRepositoryImpl, sellerID uuid.UUID, title string) *productentity.Product {
	t.Helper()
	var product *productentity.Product
	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		product = &productentity.Product{
			Gender:   strPtr("unknown"),
			SellerID: sellerID, Title: title, Description: "desc",
			VarietyCustom: strPtr("Kohaku"), PreparationTime: "1_3_days",
		}
		return productRepo.Create(ctx, tx, product)
	})
	require.NoError(t, err, "product fixture failed")
	return product
}

// insertAuctionFixtureUser inserts a single user fixture (the 2-arg helper in
// auction_settlement_test.go inserts a seller + buyer; tests needing a third
// participant use this to avoid re-inserting the seller).
func insertAuctionFixtureUser(ctx context.Context, t *testing.T, testDB *testdb.TestDB, userID uuid.UUID) {
	t.Helper()
	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email, role) VALUES ($1, $2, $3, 'user')`,
			userID, "fb-"+userID.String()[:8], userID.String()+"@test.local")
		return err
	})
	require.NoError(t, err, "user fixture failed")
}

// TestAuctionBuyNow_AfterBidder_ClearsPriorWinner proves a Buy Now purchase on
// an auction that already has a bidder does not attribute the sale to the prior
// bidder: the bid-winner is cleared and settlement_method records buy_now.
func TestAuctionBuyNow_AfterBidder_ClearsPriorWinner(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	auctionRepo := auctioninfra.NewAuctionRepository()
	productRepo := productinfra.NewProductRepository()
	orderRepo := orderinfra.NewOrderRepository()

	sellerID := uuid.New()
	buyerID := uuid.New()
	bidderID := uuid.New()
	insertAuctionFixtureUsers(ctx, t, testDB, sellerID, buyerID)
	insertAuctionFixtureUser(ctx, t, testDB, bidderID)

	buyNowPrice := int64(900000)
	product := buyNowFixtureProduct(t, ctx, testDB, productRepo, sellerID, "Buy Now After Bid")
	var auctionID uuid.UUID
	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		auction := auctionentity.NewScheduled(
			sellerID, product.ID,
			100000, 10000, &buyNowPrice,
			time.Now().Add(-1*time.Hour), time.Now().Add(1*time.Hour),
		)
		if err := auction.Activate(); err != nil {
			return err
		}
		if err := auctionRepo.CreateTx(ctx, tx, auction); err != nil {
			return err
		}
		auctionID = auction.ID
		return nil
	})
	require.NoError(t, err)

	// A bidder takes the lead.
	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		auction, err := auctionRepo.GetForUpdate(ctx, tx, auctionID)
		if err != nil {
			return err
		}
		if err := auction.PlaceBid(bidderID, 150000, time.Now()); err != nil {
			return err
		}
		return auctionRepo.UpdateTx(ctx, tx, auction)
	})
	require.NoError(t, err)

	// Buy Now supersedes the bid.
	var orderID uuid.UUID
	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		auction, err := auctionRepo.GetForUpdate(ctx, tx, auctionID)
		if err != nil {
			return err
		}
		require.NotNil(t, auction.CurrentWinnerID, "precondition: bidder should be current winner")

		order := newAuctionOrder(buyerID, sellerID, auctionID, buyNowPrice)
		if err := orderRepo.CreateOrderTx(ctx, tx, order); err != nil {
			return err
		}
		orderID = order.ID

		auction.OrderID = &order.ID
		if err := auction.BeginBuyNowCommitment(); err != nil {
			return err
		}
		return auctionRepo.UpdateTx(ctx, tx, auction)
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		auction, err := auctionRepo.GetByID(ctx, tx, auctionID)
		require.NoError(t, err)
		assert.Equal(t, auctionentity.StatusWaitingSettlement, auction.Status)
		assert.Equal(t, auctionentity.SettlementMethodBuyNow, auction.SettlementMethod)
		assert.Nil(t, auction.CurrentWinnerID, "prior bidder must NOT remain the winner of a Buy Now sale")
		require.NotNil(t, auction.OrderID)
		assert.Equal(t, orderID, *auction.OrderID)
		return nil
	})
	require.NoError(t, err)
}

// TestAuctionBuyNow_PendingThenSold proves the pending/sold distinction: a Buy
// Now reservation is NOT a completed sale (waiting_settlement), and payment
// settlement concludes it (ended) with the Buy Now method preserved.
func TestAuctionBuyNow_PendingThenSold(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	auctionRepo := auctioninfra.NewAuctionRepository()
	productRepo := productinfra.NewProductRepository()
	orderRepo := orderinfra.NewOrderRepository()

	sellerID := uuid.New()
	buyerID := uuid.New()
	insertAuctionFixtureUsers(ctx, t, testDB, sellerID, buyerID)

	buyNowPrice := int64(500000)
	product := buyNowFixtureProduct(t, ctx, testDB, productRepo, sellerID, "Pending Then Sold")
	var auctionID uuid.UUID
	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		auction := auctionentity.NewScheduled(
			sellerID, product.ID,
			100000, 10000, &buyNowPrice,
			time.Now().Add(-1*time.Hour), time.Now().Add(1*time.Hour),
		)
		if err := auction.Activate(); err != nil {
			return err
		}
		if err := auctionRepo.CreateTx(ctx, tx, auction); err != nil {
			return err
		}
		auctionID = auction.ID
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		auction, err := auctionRepo.GetForUpdate(ctx, tx, auctionID)
		if err != nil {
			return err
		}
		order := newAuctionOrder(buyerID, sellerID, auctionID, buyNowPrice)
		if err := orderRepo.CreateOrderTx(ctx, tx, order); err != nil {
			return err
		}
		auction.OrderID = &order.ID
		if err := auction.BeginBuyNowCommitment(); err != nil {
			return err
		}
		return auctionRepo.UpdateTx(ctx, tx, auction)
	})
	require.NoError(t, err)

	// Pending: NOT sold.
	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		auction, err := auctionRepo.GetByID(ctx, tx, auctionID)
		require.NoError(t, err)
		assert.Equal(t, auctionentity.StatusWaitingSettlement, auction.Status, "pending buy-now must not be reported as sold")
		assert.Equal(t, auctionentity.SettlementMethodBuyNow, auction.SettlementMethod)
		return nil
	})
	require.NoError(t, err)

	// Payment settlement (settleAuctionOnPaymentSuccess calls Settle()).
	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		auction, err := auctionRepo.GetForUpdate(ctx, tx, auctionID)
		if err != nil {
			return err
		}
		if err := auction.Settle(); err != nil {
			return err
		}
		return auctionRepo.UpdateTx(ctx, tx, auction)
	})
	require.NoError(t, err)

	// Sold: ended + buy_now preserved, no public buyer UUID.
	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		auction, err := auctionRepo.GetByID(ctx, tx, auctionID)
		require.NoError(t, err)
		assert.Equal(t, auctionentity.StatusEnded, auction.Status, "settled buy-now must be ended")
		assert.Equal(t, auctionentity.SettlementMethodBuyNow, auction.SettlementMethod)
		assert.Nil(t, auction.CurrentWinnerID, "buy-now must not expose a buyer UUID")
		return nil
	})
	require.NoError(t, err)
}

// TestAuctionBuyNow_ExpireReturnsToMarket proves a failed Buy Now returns the
// auction to the market (rescheduled) with no stale outcome and no buyer
// penalty.
func TestAuctionBuyNow_ExpireReturnsToMarket(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	auctionRepo := auctioninfra.NewAuctionRepository()
	productRepo := productinfra.NewProductRepository()
	orderRepo := orderinfra.NewOrderRepository()
	completionService := newTestOrderCompletionService(t)

	sellerID := uuid.New()
	buyerID := uuid.New()
	insertAuctionFixtureUsers(ctx, t, testDB, sellerID, buyerID)

	buyNowPrice := int64(500000)
	product := buyNowFixtureProduct(t, ctx, testDB, productRepo, sellerID, "Expire Returns")
	var auctionID, orderID uuid.UUID
	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		auction := auctionentity.NewScheduled(
			sellerID, product.ID,
			100000, 10000, &buyNowPrice,
			time.Now().Add(-1*time.Hour), time.Now().Add(1*time.Hour),
		)
		if err := auction.Activate(); err != nil {
			return err
		}
		if err := auctionRepo.CreateTx(ctx, tx, auction); err != nil {
			return err
		}
		auctionID = auction.ID

		order := newAuctionOrder(buyerID, sellerID, auctionID, buyNowPrice)
		if err := orderRepo.CreateOrderTx(ctx, tx, order); err != nil {
			return err
		}
		orderID = order.ID

		auction.OrderID = &order.ID
		if err := auction.BeginBuyNowCommitment(); err != nil {
			return err
		}
		return auctionRepo.UpdateTx(ctx, tx, auction)
	})
	require.NoError(t, err, "buy-now fixture failed")

	// Payment window elapses before the buyer pays.
	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		return completionService.Expire(ctx, tx, orderID)
	})
	require.NoError(t, err, "expiring an unpaid buy-now order must not fail")
	dispatchOrderLifecycleOutbox(t, ctx, testDB, orderID, "order.expired")

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		auction, err := auctionRepo.GetByID(ctx, tx, auctionID)
		require.NoError(t, err)
		assert.Nil(t, auction.OrderID, "auction.OrderID must be released after expire")
		assert.Equal(t, auctionentity.StatusScheduled, auction.Status, "a failed buy-now must return the auction to the market")
		assert.Equal(t, auctionentity.SettlementMethod(""), auction.SettlementMethod, "released auction must carry no settlement method")
		assert.Nil(t, auction.CurrentWinnerID)

		order, err := orderRepo.GetByID(ctx, tx, orderID)
		require.NoError(t, err)
		assert.Equal(t, "expired", string(order.Status))
		return nil
	})
	require.NoError(t, err)
}

// TestAuctionOutcome_EndedWithoutSaleVsBuyNow proves an ended-without-sale run
// carries no settlement method, so it is distinguishable from a Buy Now sale.
func TestAuctionOutcome_EndedWithoutSaleVsBuyNow(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	auctionRepo := auctioninfra.NewAuctionRepository()
	productRepo := productinfra.NewProductRepository()

	sellerID := uuid.New()
	buyerID := uuid.New()
	insertAuctionFixtureUsers(ctx, t, testDB, sellerID, buyerID)

	var noSaleID, buyNowID uuid.UUID
	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		noSaleProduct := &productentity.Product{Gender: strPtr("unknown"), SellerID: sellerID, Title: "No Sale", Description: "d", VarietyCustom: strPtr("Kohaku"), PreparationTime: "1_3_days"}
		if err := productRepo.Create(ctx, tx, noSaleProduct); err != nil {
			return err
		}
		noSale := auctionentity.NewScheduled(sellerID, noSaleProduct.ID, 100000, 10000, nil, time.Now().Add(-2*time.Hour), time.Now().Add(-1*time.Hour))
		if err := noSale.Activate(); err != nil {
			return err
		}
		if err := noSale.End(); err != nil {
			return err
		}
		if err := auctionRepo.CreateTx(ctx, tx, noSale); err != nil {
			return err
		}
		noSaleID = noSale.ID

		buyNowPrice := int64(500000)
		buyNowProduct := &productentity.Product{Gender: strPtr("unknown"), SellerID: sellerID, Title: "Buy Now", Description: "d", VarietyCustom: strPtr("Kohaku"), PreparationTime: "1_3_days"}
		if err := productRepo.Create(ctx, tx, buyNowProduct); err != nil {
			return err
		}
		buyNow := auctionentity.NewScheduled(sellerID, buyNowProduct.ID, 100000, 10000, &buyNowPrice, time.Now().Add(-1*time.Hour), time.Now().Add(1*time.Hour))
		if err := buyNow.Activate(); err != nil {
			return err
		}
		if err := buyNow.BeginBuyNowCommitment(); err != nil {
			return err
		}
		if err := buyNow.Settle(); err != nil {
			return err
		}
		if err := auctionRepo.CreateTx(ctx, tx, buyNow); err != nil {
			return err
		}
		buyNowID = buyNow.ID
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		noSale, err := auctionRepo.GetByID(ctx, tx, noSaleID)
		require.NoError(t, err)
		buyNow, err := auctionRepo.GetByID(ctx, tx, buyNowID)
		require.NoError(t, err)

		assert.Equal(t, auctionentity.StatusEnded, noSale.Status)
		assert.Equal(t, auctionentity.SettlementMethod(""), noSale.SettlementMethod, "ended-without-sale must carry no settlement method")
		assert.Equal(t, auctionentity.StatusEnded, buyNow.Status)
		assert.Equal(t, auctionentity.SettlementMethodBuyNow, buyNow.SettlementMethod, "buy-now sale must be distinguishable")
		assert.NotEqual(t, noSale.SettlementMethod, buyNow.SettlementMethod)
		return nil
	})
	require.NoError(t, err)
}

// TestAuctionBidWin_NoRegression proves the bid-win outcome is unchanged: a
// winning bid records bid_win, the run reserves in waiting_settlement and
// settles to ended on payment, retaining the winner.
func TestAuctionBidWin_NoRegression(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	auctionRepo := auctioninfra.NewAuctionRepository()
	productRepo := productinfra.NewProductRepository()

	sellerID := uuid.New()
	bidderID := uuid.New()
	insertAuctionFixtureUsers(ctx, t, testDB, sellerID, bidderID)

	product := buyNowFixtureProduct(t, ctx, testDB, productRepo, sellerID, "Bid Win")
	var auctionID uuid.UUID
	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		auction := auctionentity.NewScheduled(sellerID, product.ID, 100000, 10000, nil, time.Now().Add(-1*time.Hour), time.Now().Add(1*time.Hour))
		if err := auction.Activate(); err != nil {
			return err
		}
		if err := auctionRepo.CreateTx(ctx, tx, auction); err != nil {
			return err
		}
		auctionID = auction.ID
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		auction, err := auctionRepo.GetForUpdate(ctx, tx, auctionID)
		if err != nil {
			return err
		}
		if err := auction.PlaceBid(bidderID, 150000, time.Now()); err != nil {
			return err
		}
		if err := auction.TransitionToWaitingSettlement(); err != nil {
			return err
		}
		if err := auction.Settle(); err != nil {
			return err
		}
		return auctionRepo.UpdateTx(ctx, tx, auction)
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		auction, err := auctionRepo.GetByID(ctx, tx, auctionID)
		require.NoError(t, err)
		assert.Equal(t, auctionentity.StatusEnded, auction.Status)
		assert.Equal(t, auctionentity.SettlementMethodBidWin, auction.SettlementMethod)
		require.NotNil(t, auction.CurrentWinnerID)
		assert.Equal(t, bidderID, *auction.CurrentWinnerID)
		return nil
	})
	require.NoError(t, err)
}
