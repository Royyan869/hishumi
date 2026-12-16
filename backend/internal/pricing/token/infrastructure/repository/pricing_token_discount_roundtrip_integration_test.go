//go:build integration

package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"
	discountentity "github.com/hishumi/backend/internal/pricing/discount/entity"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func testToken(discountID *uuid.UUID) *pricingtokenentity.PricingToken {
	var code *string
	var dtype *discountentity.DiscountType
	var value *decimal.Decimal
	discountAmount := money.Zero()

	if discountID != nil {
		c := "SAVE10"
		code = &c
		dt := discountentity.DiscountTypePercentage
		dtype = &dt
		v := decimal.NewFromInt(10)
		value = &v
		discountAmount = money.New(10000)
	}

	return pricingtokenentity.NewPricingToken(
		uuid.New(),
		uuid.New(),
		"for_sale",
		uuid.New(),
		1,
		money.New(100000),
		money.New(5000),
		5,
		money.New(4500),
		money.New(95000),
		money.Zero(),
		uuid.New(),
		"JNE",
		"courier",
		uuid.New(),
		[]byte(`{}`),
		discountID,
		code,
		dtype,
		value,
		discountAmount,
		nil,
		90000,
	)
}

func TestPricingTokenRepository_DiscountIDRoundTrip(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewPricingTokenRepository()

	discountID := uuid.New()
	withDiscount := testToken(&discountID)
	withoutDiscount := testToken(nil)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if err := repo.CreateTx(ctx, tx, withDiscount); err != nil {
			return err
		}
		return repo.CreateTx(ctx, tx, withoutDiscount)
	}))

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		loaded, err := repo.GetByToken(ctx, tx, withDiscount.Token)
		require.NoError(t, err)
		require.NotNil(t, loaded.DiscountID)
		require.Equal(t, discountID, *loaded.DiscountID)
		require.Equal(t, "SAVE10", *loaded.DiscountCode)
		require.Equal(t, int64(10000), loaded.DiscountAmount.Int64())
		require.Equal(t, int64(90000), loaded.DiscountedProductAmount)

		locked, err := repo.GetByTokenForUpdate(ctx, tx, withDiscount.Token)
		require.NoError(t, err)
		require.NotNil(t, locked.DiscountID)
		require.Equal(t, discountID, *locked.DiscountID)

		plain, err := repo.GetByToken(ctx, tx, withoutDiscount.Token)
		require.NoError(t, err)
		require.Nil(t, plain.DiscountID)
		require.Nil(t, plain.DiscountCode)
		return nil
	}))
}
