//go:build integration

package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

// TestForSaleRepository_DBRejectsUniqueWithQuantityGreaterThanOne proves the
// database constraint is the final guard, not just the Go constructor.
func TestForSaleRepository_DBRejectsUniqueWithQuantityGreaterThanOne(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	sellerID := uuid.New()
	insertSellerFixture(ctx, t, testDB, sellerID)

	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		productID := seedQuantityProduct(ctx, t, tx, sellerID, "Invalid Unique Koi")
		_, execErr := tx.Exec(ctx, `
			INSERT INTO for_sales (
				id, product_id, seller_id, price_per_unit, negotiation_enabled,
				status, published_at, quantity_available, inventory_model,
				created_at, updated_at
			)
			VALUES ($1, $2, $3, 100000, false, 'active', NOW(), 2, 'unique', NOW(), NOW())
		`, uuid.New(), productID, sellerID)
		return execErr
	})
	if err == nil {
		t.Fatal("DB must reject unique inventory_model with quantity > 1")
	}
}

// TestForSaleRepository_InventoryModel_SurvivesStockLifecycle proves the
// model is persisted independently of quantity: inventory 5 -> 1 -> 0 ->
// restored 1 must stay inventory, and unique must stay unique.
func TestForSaleRepository_InventoryModel_SurvivesStockLifecycle(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	sellerID := uuid.New()
	insertSellerFixture(ctx, t, testDB, sellerID)
	repo := NewForSaleRepository()

	var saleID uuid.UUID
	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		sale, err := entity.NewForSaleSurface(
			sellerID,
			money.New(300000),
			entity.InventoryModelInventory,
			5,
			false,
		)
		if err != nil {
			return err
		}
		sale.ProductID = seedQuantityProduct(ctx, t, tx, sellerID, "Inventory Koi")
		if err := repo.Create(ctx, tx, sale); err != nil {
			return err
		}
		saleID = sale.ID
		return nil
	})
	if err != nil {
		t.Fatalf("create inventory: %v", err)
	}

	assertModel := func(want entity.InventoryModel, wantQty int) {
		t.Helper()
		if err := testDB.WithTx(ctx, func(tx db.Tx) error {
			got, err := repo.GetByID(ctx, tx, saleID)
			if err != nil {
				return err
			}
			if got.InventoryModel != want {
				t.Fatalf("InventoryModel = %q, want %q (qty=%d)", got.InventoryModel, want, got.QuantityAvailable)
			}
			if got.QuantityAvailable != wantQty {
				t.Fatalf("QuantityAvailable = %d, want %d", got.QuantityAvailable, wantQty)
			}
			return nil
		}); err != nil {
			t.Fatalf("reload: %v", err)
		}
	}

	assertModel(entity.InventoryModelInventory, 5)

	reduce := func(amount int) {
		t.Helper()
		if err := testDB.WithTx(ctx, func(tx db.Tx) error {
			sale, err := repo.GetForUpdate(ctx, tx, saleID)
			if err != nil {
				return err
			}
			if err := sale.ReduceQuantity(amount); err != nil {
				return err
			}
			return repo.UpdateStock(ctx, tx, sale)
		}); err != nil {
			t.Fatalf("reduce %d: %v", amount, err)
		}
	}

	reduce(4)
	assertModel(entity.InventoryModelInventory, 1)

	reduce(1)
	assertModel(entity.InventoryModelInventory, 0)

	if err := testDB.WithTx(ctx, func(tx db.Tx) error {
		sale, err := repo.GetForUpdate(ctx, tx, saleID)
		if err != nil {
			return err
		}
		if err := sale.RestoreQuantity(1); err != nil {
			return err
		}
		return repo.UpdateStock(ctx, tx, sale)
	}); err != nil {
		t.Fatalf("restore: %v", err)
	}
	assertModel(entity.InventoryModelInventory, 1)

	var uniqueID uuid.UUID
	if err := testDB.WithTx(ctx, func(tx db.Tx) error {
		sale, err := entity.NewForSaleSurface(
			sellerID,
			money.New(400000),
			entity.InventoryModelUnique,
			1,
			false,
		)
		if err != nil {
			return err
		}
		sale.ProductID = seedQuantityProduct(ctx, t, tx, sellerID, "Unique Koi")
		if err := repo.Create(ctx, tx, sale); err != nil {
			return err
		}
		uniqueID = sale.ID
		return nil
	}); err != nil {
		t.Fatalf("create unique: %v", err)
	}
	if err := testDB.WithTx(ctx, func(tx db.Tx) error {
		got, err := repo.GetByID(ctx, tx, uniqueID)
		if err != nil {
			return err
		}
		if got.InventoryModel != entity.InventoryModelUnique || got.QuantityAvailable != 1 {
			t.Fatalf("unique reload = model:%q qty:%d", got.InventoryModel, got.QuantityAvailable)
		}
		return nil
	}); err != nil {
		t.Fatalf("reload unique: %v", err)
	}
}
