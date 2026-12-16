//go:build integration

package tests

// STAGE 5A — real-Postgres proof for order_items identity/model snapshots.
//
// Proves:
//   1. Migration 000190 creates the snapshot columns;
//   2. NewOrderItem + CreateOrderItemTx persist variety/size_cm/inventory_model;
//   3. GetOrderItems reads them back;
//   4. A later Product edit no longer changes the historical Order identity.

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderinfra "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	productinfra "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestStage5A_OrderItemSnapshotRuntimeProof(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	// Migration/DDL truth.
	for _, col := range []string{"variety", "size_cm", "inventory_model"} {
		var exists bool
		require.NoError(t, tdb.Pool().QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM information_schema.columns
				WHERE table_schema='public' AND table_name='order_items' AND column_name=$1
			)
		`, col).Scan(&exists))
		require.True(t, exists, "order_items.%s must exist after 000190", col)
	}

	sellerID := uuid.New()
	buyerID := uuid.New()
	stage5User(t, ctx, tdb, sellerID)
	stage5User(t, ctx, tdb, buyerID)

	custom := "Kohaku"
	sizeCM := 40
	product := &productentity.Product{
		Gender:          strPtrLive("unknown"),
		SellerID:        sellerID,
		Title:           "Kohaku Premium",
		Description:     "desc",
		VarietyCustom:   &custom,
		SizeCm:          &sizeCM,
		PreparationTime: "1_3_days",
	}
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return productinfra.NewProductRepository().Create(ctx, tx, product)
	}))

	orderRepo := orderinfra.NewOrderRepository()
	order := orderentity.NewOrderFromSource(
		buyerID, sellerID, orderentity.OrderSourceForSale, uuid.New(), nil,
		1,
		money.New(100_000), money.New(100_000), money.New(15_000),
		5, money.New(5_000), money.New(3_000), money.New(115_000),
		nil, "JNE", "train",
		"1_3_days", nil, nil, nil, nil,
		time.Now().Add(time.Hour),
	)
	order.SellerStoreNameSnapshot = "Store"

	inventoryModel := "inventory"
	var itemID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if err := orderRepo.CreateOrderTx(ctx, tx, order); err != nil {
			return err
		}
		item := orderentity.NewOrderItem(
			order.ID, product.ID, money.New(100_000), 1,
			product.Title,
			product.VarietyDisplay(),
			product.SizeCm,
			&inventoryModel,
		)
		itemID = item.ID
		return orderRepo.CreateOrderItemTx(ctx, tx, item)
	}))

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		items, err := orderRepo.GetOrderItems(ctx, tx, order.ID)
		require.NoError(t, err)
		require.Len(t, items, 1)
		got := items[0]
		require.Equal(t, itemID, got.ID)
		require.Equal(t, "Kohaku", got.Variety)
		require.NotNil(t, got.SizeCM)
		require.Equal(t, 40, *got.SizeCM)
		require.NotNil(t, got.InventoryModel)
		require.Equal(t, "inventory", *got.InventoryModel)
		return nil
	}))

	// Historical identity must survive a later Product edit.
	updatedCustom := "Showa"
	updatedSize := 99
	product.VarietyCustom = &updatedCustom
	product.SizeCm = &updatedSize
	product.Title = "Showa Relisted"
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return productinfra.NewProductRepository().Update(ctx, tx, product)
	}))

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		items, err := orderRepo.GetOrderItems(ctx, tx, order.ID)
		require.NoError(t, err)
		require.Len(t, items, 1)
		got := items[0]
		require.Equal(t, "Kohaku", got.Variety,
			"historical variety must not follow the edited Product")
		require.NotNil(t, got.SizeCM)
		require.Equal(t, 40, *got.SizeCM,
			"historical size must not follow the edited Product")
		require.NotNil(t, got.InventoryModel)
		require.Equal(t, "inventory", *got.InventoryModel)
		require.Equal(t, "Kohaku Premium", got.Name,
			"historical title snapshot must not follow the edited Product")
		return nil
	}))
}
