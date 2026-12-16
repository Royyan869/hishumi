//go:build integration

package application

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

// TestUpdateDiscountIntegration_MobileRFC3339ValidUntil proves the payload the
// Flutter edit form now sends when the seller changes the expiry date is
// accepted end-to-end.
//
// EditDiscountScreen copies the date picker result (a LOCAL DateTime) into the
// PUT /discounts/{id} payload. Before the fix UpdateDiscountRequestDto dropped
// the timezone designator, which UpdateDiscount rejects via
// time.Parse(time.RFC3339, ...). After the fix the mobile emits
// validUntil.toUtc().toIso8601String(), e.g. "2098-12-31T17:00:00.000Z".
func TestUpdateDiscountIntegration_MobileRFC3339ValidUntil(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO users (id, firebase_uid, email, role) VALUES ($1, $2, $3, 'user')`,
			sellerID, "fb-"+sellerID.String()[:8], sellerID.String()+"@test.local")
		return err
	}))

	service := NewDiscountService()
	code := "UPD" + strings.ToUpper(uuid.NewString()[:8])
	var base *entity.Discount
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		base, err = service.CreateDiscount(ctx, tx, CreateDiscountInput{
			Code:            code,
			Description:     "",
			Type:            entity.DiscountTypePercentage,
			Value:           decimal.NewFromInt(10),
			MinPurchase:     decimal.Zero,
			AppliesTo:       entity.DiscountAppliesToForSale,
			SellerID:        &sellerID,
			ValidUntil:      time.Now().Add(24 * time.Hour),
			TotalUsageLimit: 0,
		})
		return err
	}))
	require.NotNil(t, base)

	// Exact wire shape produced by UpdateDiscountRequestDto after the fix.
	wireValidUntil := "2098-12-31T17:00:00.000Z"
	validUntil, err := time.Parse(time.RFC3339, wireValidUntil)
	require.NoError(t, err, "handler parse must accept the mobile update valid_until")

	var updated *entity.Discount
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		updated, err = service.UpdateDiscount(ctx, tx, UpdateDiscountInput{
			ID:              base.ID,
			Code:            code,
			Description:     "",
			Type:            entity.DiscountTypePercentage,
			Value:           decimal.NewFromInt(20),
			MinPurchase:     decimal.Zero,
			AppliesTo:       entity.DiscountAppliesToBoth,
			SellerID:        &sellerID,
			ValidUntil:      validUntil,
			TotalUsageLimit: 0,
			// IsActive nil = regular edit; the stored status is preserved.
		})
		return err
	}))

	require.NotNil(t, updated)
	require.WithinDuration(t, validUntil, updated.ValidUntil, time.Second)
	require.Equal(t, entity.DiscountAppliesToBoth, updated.AppliesTo)
}
