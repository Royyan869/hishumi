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

// TestCreateDiscountIntegration_MobileRFC3339ValidUntil proves the payload the
// Flutter Create form now sends is accepted end-to-end.
//
// The mobile Create form seeds validUntil from a LOCAL DateTime and serializes
// it with DateTime.toIso8601String(), which omits the timezone designator for
// local times (e.g. "2026-11-13T00:00:00.000"). The HTTP handler parses the
// field with time.Parse(time.RFC3339, ...), which requires a zone — that
// mismatch produced "Invalid valid_until: must be ISO8601 timestamp".
//
// After the fix the mobile emits validUntil.toUtc().toIso8601String(), e.g.
// "2098-12-31T17:00:00.000Z". This test parses that exact wire string the same
// way the handler does and then creates the discount for real.
func TestCreateDiscountIntegration_MobileRFC3339ValidUntil(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	// Exact wire shape produced by CreateDiscountRequestDto after the fix.
	wireValidUntil := "2098-12-31T17:00:00.000Z"
	validUntil, err := time.Parse(time.RFC3339, wireValidUntil)
	require.NoError(t, err, "handler parse must accept the mobile valid_until")

	sellerID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO users (id, firebase_uid, email, role) VALUES ($1, $2, $3, 'user')`,
			sellerID, "fb-"+sellerID.String()[:8], sellerID.String()+"@test.local")
		return err
	}))

	service := NewDiscountService()
	var created *entity.Discount
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		created, err = service.CreateDiscount(ctx, tx, CreateDiscountInput{
			Code:            "MOBILE" + strings.ToUpper(uuid.NewString()[:8]),
			Description:     "",
			Type:            entity.DiscountTypePercentage,
			Value:           decimal.NewFromInt(10),
			MinPurchase:     decimal.Zero,
			AppliesTo:       entity.DiscountAppliesToBoth,
			SellerID:        &sellerID,
			ValidUntil:      validUntil,
			TotalUsageLimit: 0,
		})
		return err
	}))

	require.NotNil(t, created)
	require.WithinDuration(t, validUntil, created.ValidUntil, time.Second)
	require.Equal(t, entity.DiscountAppliesToBoth, created.AppliesTo)
	require.True(t, created.IsActive)
}
