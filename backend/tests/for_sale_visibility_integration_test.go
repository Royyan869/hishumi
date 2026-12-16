//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func TestForSaleVisibilitySchema(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	for _, column := range []string{"visibility", "recipient_buyer_id"} {
		var exists bool
		require.NoError(t, pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='for_sales' AND column_name=$1)`, column).Scan(&exists))
		require.True(t, exists, column)
	}
	for _, constraint := range []string{"for_sales_visibility_check", "for_sales_visibility_recipient_check", "for_sales_recipient_buyer_id_fkey"} {
		var exists bool
		require.NoError(t, pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='for_sales'::regclass AND conname=$1)`, constraint).Scan(&exists))
		require.True(t, exists, constraint)
	}
	var count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM for_sales WHERE visibility='private' AND recipient_buyer_id IS NULL OR visibility='public' AND recipient_buyer_id IS NOT NULL`).Scan(&count))
	require.Zero(t, count)

	// Seed rows and verify the head-schema constraints reject invalid pairs.
	seller := seedPublishSeller(t, ctx, tdb)
	publishedID, _ := seedPublishListing(t, ctx, tdb, seller, uuid.Nil, "public", "active")
	_, err := pool.Exec(ctx, `UPDATE for_sales SET published_at = NOW() WHERE id = $1`, publishedID)
	require.NoError(t, err)

	var visibility string
	var recipientID *string
	require.NoError(t, pool.QueryRow(ctx, `SELECT visibility, recipient_buyer_id::text FROM for_sales WHERE id = $1`, publishedID).Scan(&visibility, &recipientID))
	require.Equal(t, "public", visibility)
	require.Nil(t, recipientID)

	// Verify the database, rather than just SQL source, rejects invalid pairs,
	// invalid visibility, and a recipient that does not reference a user.
	_, err = pool.Exec(ctx, `UPDATE for_sales SET visibility = 'invalid' WHERE id = $1`, publishedID)
	require.Error(t, err)
	_, err = pool.Exec(ctx, `UPDATE for_sales SET visibility = 'private' WHERE id = $1`, publishedID)
	require.Error(t, err, "private requires a recipient")
	_, err = pool.Exec(ctx, `UPDATE for_sales SET recipient_buyer_id = $2 WHERE id = $1`, publishedID, seller)
	require.Error(t, err, "public cannot have a recipient")
	_, err = pool.Exec(ctx, `UPDATE for_sales SET visibility = 'private', recipient_buyer_id = $2 WHERE id = $1`, publishedID, uuid.New())
	require.Error(t, err, "recipient must reference an existing user")

	var exists bool
	for _, tc := range []struct {
		table string
		name  string
	}{
		{"for_sales", "trg_for_sales_permanent_exclusivity"},
		{"for_sales", "trg_for_sales_single_row_per_product"},
	} {
		require.NoError(t, pool.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM pg_trigger
			WHERE NOT tgisinternal AND tgrelid = $1::regclass AND tgname = $2
		)`, tc.table, tc.name).Scan(&exists))
		require.True(t, exists, tc.name)
	}
	require.NoError(t, pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM pg_constraint
		WHERE conrelid = 'order_items'::regclass AND conname = 'order_items_product_id_fkey'
	)`).Scan(&exists))
	require.True(t, exists, "order_items product identity foreign key remains present")
}
