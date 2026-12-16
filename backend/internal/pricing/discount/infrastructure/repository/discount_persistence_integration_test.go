//go:build integration

package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/discount/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// repoScanProbeDiscount builds a discount with every column populated so a
// SELECT/Scan position mismatch surfaces as a wrong field value, not just a
// count error.
func repoScanProbeDiscount(sellerID uuid.UUID, code, description string) *entity.Discount {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &entity.Discount{
		ID:                uuid.New(),
		Code:              code,
		Description:       description,
		Type:              entity.DiscountTypeFlatAmount,
		Value:             decimal.NewFromInt(25000),
		MinPurchase:       decimal.NewFromInt(100000),
		AppliesTo:         entity.DiscountAppliesToAuction,
		SellerID:          &sellerID,
		ValidUntil:        now.Add(48 * time.Hour),
		TotalUsageLimit:   7,
		CurrentUsageCount: 2,
		IsActive:          true,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
}

func createProbeSeller(t *testing.T, tdb *testdb.TestDB, sellerID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO users (id, firebase_uid, email) VALUES ($1, $2, $3)`,
			sellerID, "probe-"+sellerID.String(), sellerID.String()+"@test.local",
		)
		return err
	}))
}

func requireDiscountFieldsMatch(t *testing.T, want, got *entity.Discount) {
	t.Helper()
	require.Equal(t, want.ID, got.ID)
	require.Equal(t, want.Code, got.Code)
	require.Equal(t, want.Description, got.Description)
	require.Equal(t, want.Type, got.Type)
	require.True(t, want.Value.Equal(got.Value), "value: got %s want %s", got.Value, want.Value)
	require.True(t, want.MinPurchase.Equal(got.MinPurchase), "min_purchase: got %s want %s", got.MinPurchase, want.MinPurchase)
	require.Equal(t, want.AppliesTo, got.AppliesTo)
	require.NotNil(t, got.SellerID)
	require.Equal(t, *want.SellerID, *got.SellerID)
	require.True(t, want.ValidUntil.Equal(got.ValidUntil), "valid_until: got %s want %s", got.ValidUntil, want.ValidUntil)
	require.Equal(t, want.TotalUsageLimit, got.TotalUsageLimit)
	require.Equal(t, want.CurrentUsageCount, got.CurrentUsageCount)
	require.Equal(t, want.IsActive, got.IsActive)
	require.True(t, want.CreatedAt.Equal(got.CreatedAt), "created_at: got %s want %s", got.CreatedAt, want.CreatedAt)
	require.True(t, want.UpdatedAt.Equal(got.UpdatedAt), "updated_at: got %s want %s", got.UpdatedAt, want.UpdatedAt)
}

func TestDiscountRepositoryGetBySellerScansAllColumns(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewDiscountRepository()
	ctx := context.Background()
	sellerID := uuid.New()
	want := repoScanProbeDiscount(sellerID, "SELLERSCAN"+strings.ToUpper(uuid.NewString()[:8]), "Weekend sale 25%")
	createProbeSeller(t, tdb, sellerID)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return repo.Create(ctx, tx, want)
	}))

	var got []*entity.Discount
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		got, err = repo.GetBySeller(ctx, tx, sellerID)
		return err
	}))

	require.Len(t, got, 1)
	requireDiscountFieldsMatch(t, want, got[0])
}

func TestDiscountRepositoryListActiveScansAllColumns(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewDiscountRepository()
	ctx := context.Background()
	sellerID := uuid.New()
	active := repoScanProbeDiscount(sellerID, "ACTIVESCAN"+strings.ToUpper(uuid.NewString()[:8]), "Active scan probe")
	inactive := repoScanProbeDiscount(sellerID, "INACTIVESCAN"+strings.ToUpper(uuid.NewString()[:8]), "Inactive scan probe")
	inactive.IsActive = false
	createProbeSeller(t, tdb, sellerID)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if err := repo.Create(ctx, tx, active); err != nil {
			return err
		}
		return repo.Create(ctx, tx, inactive)
	}))

	var got []*entity.Discount
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		got, err = repo.ListActive(ctx, tx)
		return err
	}))

	var found *entity.Discount
	for _, d := range got {
		require.NotEqual(t, inactive.ID, d.ID, "inactive discount must not be listed")
		if d.ID == active.ID {
			found = d
		}
	}
	require.NotNil(t, found, "active discount not listed")
	requireDiscountFieldsMatch(t, active, found)
}

func TestDiscountRepositoryCreateReadPreservesDescriptionAndActiveDefault(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewDiscountRepository()
	ctx := context.Background()
	for _, tc := range []struct {
		name        string
		description string
	}{
		{name: "empty", description: ""},
		{name: "filled", description: "Weekend sale"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			discount := &entity.Discount{
				ID:                uuid.New(),
				Code:              "TEST" + strings.ToUpper(uuid.NewString()[:8]),
				Description:       tc.description,
				Type:              entity.DiscountTypePercentage,
				Value:             decimal.NewFromInt(10),
				MinPurchase:       decimal.Zero,
				AppliesTo:         entity.DiscountAppliesToForSale,
				ValidUntil:        time.Now().Add(24 * time.Hour),
				TotalUsageLimit:   0,
				CurrentUsageCount: 0,
				IsActive:          true,
				CreatedAt:         time.Now(),
				UpdatedAt:         time.Now(),
			}
			require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
				return repo.Create(ctx, tx, discount)
			}))

			var read *entity.Discount
			require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
				var err error
				read, err = repo.GetByCode(ctx, tx, discount.Code)
				return err
			}))
			require.NotNil(t, read)
			require.Equal(t, tc.description, read.Description)
			require.True(t, read.IsActive)
		})
	}
}
