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
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderinfra "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	productinfra "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// TestAP04_OrderPaid_OutboxSettlesAuctionInAuctionLocalTx proves payment
// settlement no longer updates auctions inside the Order/Finance transaction:
// order.paid is emitted atomically with the order state change and the
// outbox consumer settles the auction in the Auction domain's own transaction.
// Duplicate delivery is idempotent.
func TestAP04_OrderPaid_OutboxSettlesAuctionInAuctionLocalTx(t *testing.T) {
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
	var auctionID, orderID uuid.UUID
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		product := &productentity.Product{
			Gender:   strPtr("unknown"),
			SellerID: sellerID, Title: "Paid Settlement Koi", Description: "desc",
			VarietyCustom: strPtr("Kohaku"), PreparationTime: "1_3_days",
		}
		if err := productRepo.Create(ctx, tx, product); err != nil {
			return err
		}
		auction := auctionentity.NewScheduled(
			sellerID, product.ID, 100000, 10000, &buyNowPrice,
			time.Now().Add(-time.Hour), time.Now().Add(time.Hour),
		)
		if err := auction.Activate(); err != nil {
			return err
		}
		if err := auctionRepo.CreateTx(ctx, tx, auction); err != nil {
			return err
		}
		auctionID = auction.ID

		order := newAuctionOrder(buyerID, sellerID, auctionID, buyNowPrice)
		order.PaymentExpiresAt = time.Now().Add(time.Hour)
		if err := orderRepo.CreateOrderTx(ctx, tx, order); err != nil {
			return err
		}
		orderID = order.ID

		auction.OrderID = &order.ID
		if err := auction.BeginBuyNowCommitment(); err != nil {
			return err
		}
		if err := auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO escrows (id, order_id, amount, status, created_at)
			VALUES ($1, $2, $3, 'holding', NOW())
		`, uuid.New(), orderID, buyNowPrice)
		return err
	}))

	// MarkPaid: Order local tx updates order + emits order.paid only.
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		return completionService.MarkPaid(ctx, tx, orderID)
	}))

	// Auction has NOT been mutated by the order transaction.
	var beforeStatus string
	var beforeOrderID *uuid.UUID
	require.NoError(t, testDB.Pool().QueryRow(ctx,
		`SELECT status::text, order_id FROM auctions WHERE id=$1`, auctionID).
		Scan(&beforeStatus, &beforeOrderID))
	assert.Equal(t, string(auctionentity.StatusWaitingSettlement), beforeStatus,
		"Order/Finance transaction must not settle Auction inline")
	require.NotNil(t, beforeOrderID)

	var orderStatus string
	require.NoError(t, testDB.Pool().QueryRow(ctx, `SELECT status::text FROM orders WHERE id=$1`, orderID).Scan(&orderStatus))
	assert.Equal(t, string(orderentity.StatusPaid), orderStatus)

	// Outbox consumer settles Auction in Auction local tx; duplicate is no-op.
	dispatchOrderLifecycleOutbox(t, ctx, testDB, orderID, "order.paid")
	dispatchOrderLifecycleOutbox(t, ctx, testDB, orderID, "order.paid")

	var afterStatus string
	require.NoError(t, testDB.Pool().QueryRow(ctx, `SELECT status::text FROM auctions WHERE id=$1`, auctionID).Scan(&afterStatus))
	assert.Equal(t, string(auctionentity.StatusEnded), afterStatus)
}
