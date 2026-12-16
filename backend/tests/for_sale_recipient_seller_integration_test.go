//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func TestForSaleRecipientMustDifferFromSeller(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	var constraintExists bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM pg_constraint
		WHERE conrelid = 'for_sales'::regclass AND conname = 'for_sales_recipient_not_seller_check'
	)`).Scan(&constraintExists))
	require.True(t, constraintExists)

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishSeller(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "private", "active")

	_, err := pool.Exec(ctx, `UPDATE for_sales SET recipient_buyer_id = seller_id WHERE id = $1`, forSaleID)
	require.Error(t, err, "a Private listing cannot target its seller")

	var visibility, gotRecipient, gotSeller string
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT visibility, recipient_buyer_id::text, seller_id::text
		FROM for_sales WHERE id = $1`, forSaleID).Scan(&visibility, &gotRecipient, &gotSeller))
	require.Equal(t, "private", visibility)
	require.Equal(t, buyer.String(), gotRecipient)
	require.NotEqual(t, gotSeller, gotRecipient)
}
