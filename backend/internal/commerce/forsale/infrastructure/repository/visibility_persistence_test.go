//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func insertVisibilityUser(ctx context.Context, t *testing.T, tdb *testdb.TestDB, id uuid.UUID) {
	t.Helper()
	now := time.Now().UTC()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
			VALUES ($1, $2, $3, 'active', $4, $4, 'user')`, id, "fb-"+id.String(), id.String()+"@test.local", now)
		return err
	}))
}

func TestForSaleVisibilityConstraints(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	seller, buyer, missing := uuid.New(), uuid.New(), uuid.New()
	insertSellerFixture(ctx, t, tdb, seller)
	insertVisibilityUser(ctx, t, tdb, buyer)
	repo := NewForSaleRepository()

	cases := []struct {
		name       string
		visibility entity.ForSaleVisibility
		buyer      *uuid.UUID
		wantErr    bool
	}{
		{"private recipient", entity.ForSaleVisibilityPrivate, &buyer, false},
		{"private null", entity.ForSaleVisibilityPrivate, nil, true},
		{"public null", entity.ForSaleVisibilityPublic, nil, false},
		{"public recipient", entity.ForSaleVisibilityPublic, &buyer, true},
		{"missing recipient", entity.ForSaleVisibilityPrivate, &missing, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tdb.WithTx(ctx, func(tx db.Tx) error {
				id := uuid.New()
				product := seedQuantityProduct(ctx, t, tx, seller, tc.name)
				sale := &entity.ForSale{ID: id, ProductID: product, SellerID: seller, PricePerUnit: money.New(100),
					Status: entity.ForSaleStatusActive, Visibility: tc.visibility, RecipientBuyerID: tc.buyer,
					InventoryModel: entity.InventoryModelInventory, QuantityAvailable: 1, CreatedAt: time.Now(), UpdatedAt: time.Now()}
				if tc.name == "missing recipient" {
					_, err := tx.Exec(ctx, "SAVEPOINT visibility_case")
					require.NoError(t, err)
					err = repo.Create(ctx, tx, sale)
					require.Error(t, err)
					_, err = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT visibility_case")
					require.NoError(t, err)
					return nil
				}
				err := repo.Create(ctx, tx, sale)
				if tc.wantErr {
					require.Error(t, err)
					return nil
				}
				return err
			})
			require.NoError(t, err)
		})
	}
}

func TestForSaleVisibilityUpdateCannotChangeVisibility(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	seller, buyer := uuid.New(), uuid.New()
	insertSellerFixture(ctx, t, tdb, seller)
	insertVisibilityUser(ctx, t, tdb, buyer)
	repo := NewForSaleRepository()
	var id uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		sale := &entity.ForSale{SellerID: seller, ProductID: seedQuantityProduct(ctx, t, tx, seller, "update"), PricePerUnit: money.New(100), Status: entity.ForSaleStatusActive, Visibility: entity.ForSaleVisibilityPublic, InventoryModel: entity.InventoryModelInventory, QuantityAvailable: 2, CreatedAt: time.Now(), UpdatedAt: time.Now()}
		require.NoError(t, repo.Create(ctx, tx, sale))
		id = sale.ID
		return nil
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		got, err := repo.GetByID(ctx, tx, id)
		require.NoError(t, err)
		got.Visibility = entity.ForSaleVisibilityPrivate
		got.RecipientBuyerID = &buyer
		require.NoError(t, repo.Update(ctx, tx, got))
		return nil
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		got, err := repo.GetByID(ctx, tx, id)
		require.NoError(t, err)
		require.Equal(t, entity.ForSaleVisibilityPublic, got.Visibility)
		require.Nil(t, got.RecipientBuyerID)
		return nil
	}))
}

func TestForSaleVisibilityUpdateCannotRetargetPrivate(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	seller, buyer, replacement := uuid.New(), uuid.New(), uuid.New()
	insertSellerFixture(ctx, t, tdb, seller)
	insertVisibilityUser(ctx, t, tdb, buyer)
	insertVisibilityUser(ctx, t, tdb, replacement)
	repo := NewForSaleRepository()
	var id uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		sale := &entity.ForSale{SellerID: seller, ProductID: seedQuantityProduct(ctx, t, tx, seller, "retarget"), PricePerUnit: money.New(100), Status: entity.ForSaleStatusActive, Visibility: entity.ForSaleVisibilityPrivate, RecipientBuyerID: &buyer, InventoryModel: entity.InventoryModelInventory, QuantityAvailable: 1, CreatedAt: time.Now(), UpdatedAt: time.Now()}
		require.NoError(t, repo.Create(ctx, tx, sale))
		id = sale.ID
		return nil
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		got, err := repo.GetByID(ctx, tx, id)
		require.NoError(t, err)
		got.RecipientBuyerID = &replacement
		require.NoError(t, repo.Update(ctx, tx, got))
		return nil
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		got, err := repo.GetByID(ctx, tx, id)
		require.NoError(t, err)
		require.Equal(t, buyer, *got.RecipientBuyerID)
		return nil
	}))
}

func TestForSaleVisibilityRepositoryRoundTripAndPublish(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	seller, buyer := uuid.New(), uuid.New()
	insertSellerFixture(ctx, t, tdb, seller)
	insertVisibilityUser(ctx, t, tdb, buyer)
	repo := NewForSaleRepository()

	sale := &entity.ForSale{ProductID: uuid.Nil, SellerID: seller, PricePerUnit: money.New(100), Status: entity.ForSaleStatusActive,
		Visibility: entity.ForSaleVisibilityPrivate, RecipientBuyerID: &buyer, InventoryModel: entity.InventoryModelInventory, QuantityAvailable: 2, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	var id uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		sale.ProductID = seedQuantityProduct(ctx, t, tx, seller, "private")
		require.NoError(t, repo.Create(ctx, tx, sale))
		id = sale.ID
		return nil
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		got, err := repo.GetByID(ctx, tx, id)
		require.NoError(t, err)
		require.Equal(t, entity.ForSaleVisibilityPrivate, got.Visibility)
		require.Equal(t, buyer, *got.RecipientBuyerID)
		require.NoError(t, got.Publish())
		require.NoError(t, repo.Publish(ctx, tx, got))
		require.ErrorIs(t, repo.Publish(ctx, tx, got), entity.ErrForSalePublishConflict)
		return nil
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		got, err := repo.GetByID(ctx, tx, id)
		require.NoError(t, err)
		require.Equal(t, entity.ForSaleVisibilityPublic, got.Visibility)
		require.Nil(t, got.RecipientBuyerID)
		require.Equal(t, 2, got.QuantityAvailable)
		// Publish preserves identity and independent dimensions.
		require.Equal(t, id, got.ID)
		require.Equal(t, sale.ProductID, got.ProductID)
		require.Equal(t, entity.ForSaleStatusActive, got.Status)
		require.Equal(t, money.New(100), got.PricePerUnit)
		return nil
	}))
}
