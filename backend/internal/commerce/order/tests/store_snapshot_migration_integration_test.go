//go:build integration

package tests

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	orderinfra "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/migration"
	"github.com/hishumi/backend/pkg/testdb"
)

// ============================================================================
// STORE SNAPSHOT INVARIANT — MIGRATION 000140/000141 PROOF
// ============================================================================
//
// Runs against the freshly migrated disposable database and proves, on real
// PostgreSQL rather than by inspection:
//  1. 000140 + 000141 are applied and the snapshot column is NOT NULL.
//  2. Inserting an order without a snapshot is rejected by the database.
//  3. 000141's backfill resolves NULL rows from seller_profiles.store_name.
//  4. 000141's guard aborts with an explicit, deterministic error (naming the
//     orphan order ids) instead of silently inventing a store name, and leaves
//     no '' backfill behind.
//
// The orphan simulation temporarily drops NOT NULL on the scratch database
// only, and restores it before returning, so the canonical schema is left
// intact for every other test in this binary.
func TestStoreSnapshotMigration000141_EnforcedAndExplicit(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	// ---- 1. Migration ledger + column state ----
	var appliedCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM schema_migrations WHERE version IN (140,141)`).Scan(&appliedCount))
	require.Equal(t, 2, appliedCount, "migrations 000140 and 000141 must both be applied")

	var isNullable string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT is_nullable FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'orders'
		  AND column_name = 'seller_store_name_snapshot'`).Scan(&isNullable))
	require.Equal(t, "NO", isNullable, "snapshot column must be NOT NULL after 000141")

	// ---- 2. NULL snapshot rejected by the database ----
	sellerID, buyerID := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{sellerID, buyerID} {
		_, err := tdb.Pool().Exec(ctx,
			`INSERT INTO users (id, firebase_uid, email, created_at, updated_at)
			 VALUES ($1, $2, $3, NOW(), NOW())`,
			id, "snap-"+id.String()[:8], "snap-"+id.String()[:8]+"@example.test")
		require.NoError(t, err)
	}
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id,
			quantity, unit_price, subtotal, shipping_total,
			commission_percent, commission_amount,
			status, created_at, updated_at
		) VALUES ($1, $2, $3, 'for_sale', $4, 1, 100000, 100000, 0, 0, 0, 'paid', NOW(), NOW())
	`, uuid.New(), buyerID, sellerID, uuid.New())
	require.Error(t, err, "order without a store snapshot must be rejected")
	require.Contains(t, err.Error(), "seller_store_name_snapshot")

	// ---- 3+4. Orphan guard: execute 000141's real statements ----
	// Simulate the pre-000141 state on scratch only.
	_, err = tdb.Pool().Exec(ctx,
		`ALTER TABLE orders ALTER COLUMN seller_store_name_snapshot DROP NOT NULL`)
	require.NoError(t, err)
	t.Cleanup(func() {
		// Restore the canonical constraint even if the test fails midway.
		_, _ = tdb.Pool().Exec(context.Background(),
			`ALTER TABLE orders ALTER COLUMN seller_store_name_snapshot SET NOT NULL`)
	})

	// Seller WITH a profile (resolvable) and seller WITHOUT one (orphan).
	goodSeller, orphanSeller := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{goodSeller, orphanSeller} {
		_, err := tdb.Pool().Exec(ctx,
			`INSERT INTO users (id, firebase_uid, email, created_at, updated_at)
			 VALUES ($1, $2, $3, NOW(), NOW())`,
			id, "snap-"+id.String()[:8], "snap-"+id.String()[:8]+"@example.test")
		require.NoError(t, err)
	}
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO seller_profiles (id, user_id, store_name, tier, created_at, updated_at)
		VALUES ($1, $2, 'Authority Store', 'basic', NOW(), NOW())`,
		uuid.New(), goodSeller)
	require.NoError(t, err)

	insertNullOrder := func(seller uuid.UUID) uuid.UUID {
		t.Helper()
		id := uuid.New()
		// Contact columns are NOT NULL since 000142; this test focuses on
		// 000141's store snapshot, so dummy contacts are fine.
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO orders (
				id, buyer_id, seller_id, source_type, source_id,
				quantity, unit_price, subtotal, shipping_total,
				commission_percent, commission_amount,
				status, created_at, updated_at,
				seller_store_name_snapshot,
				sender_name, sender_phone, recipient_name, recipient_phone
			) VALUES ($1, $2, $3, 'for_sale', $4, 1, 100000, 100000, 0, 0, 0, 'paid', NOW(), NOW(), NULL,
			          'Test Seller', '081234567890', 'Test Buyer', '081234567891')
		`, id, buyerID, seller, uuid.New())
		require.NoError(t, err)
		return id
	}
	resolvedID := insertNullOrder(goodSeller)
	orphanID := insertNullOrder(orphanSeller)

	// Load 000141's real statements (no SQL duplication: the test executes
	// the migration file itself).
	migrationsDir, err := migration.ResolveDir(".")
	require.NoError(t, err, "locate canonical migration chain")
	raw, err := os.ReadFile(filepath.Join(migrationsDir, "000141_order_store_snapshot_not_null.up.sql"))
	require.NoError(t, err)
	statements := migration.Split(string(raw))
	require.Len(t, statements, 3, "000141 must be exactly: backfill UPDATE, guard DO block, SET NOT NULL")

	// Step 1 (backfill UPDATE): the resolvable row takes the authority name.
	_, err = tdb.Pool().Exec(ctx, statements[0])
	require.NoError(t, err, "backfill UPDATE must succeed")
	var resolvedName string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT seller_store_name_snapshot FROM orders WHERE id = $1`, resolvedID).Scan(&resolvedName))
	require.Equal(t, "Authority Store", resolvedName,
		"backfill must copy seller_profiles.store_name, not invent one")

	// Step 2 (guard DO block): must abort naming the orphan, inventing nothing.
	guardErr := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, execErr := tx.Exec(ctx, statements[1])
		return execErr
	})
	require.Error(t, guardErr, "guard must abort on unresolvable rows")
	require.Contains(t, guardErr.Error(), "migration 000141 blocked")
	require.Contains(t, guardErr.Error(), orphanID.String(),
		"guard error must name the offending order id (deterministic)")

	var invented int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM orders WHERE seller_store_name_snapshot = ''`).Scan(&invented))
	require.Equal(t, 0, invented, "no silent empty-string backfill may exist")
	var stillNull string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*)::text FROM orders WHERE seller_store_name_snapshot IS NULL`).Scan(&stillNull))
	require.Equal(t, "1", stillNull, "orphan row must remain NULL (aborted, not rewritten)")
}

// TestContactSnapshotMigration000142_EnforcedAndExplicit proves the contact
// snapshot migration (sender/recipient columns) is applied, enforced, and
// that addresses no longer carry contacts after 000143.
func TestContactSnapshotMigration000142_EnforcedAndExplicit(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	// ---- 1. Migration ledger + column state ----
	var appliedCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM schema_migrations WHERE version IN (142,143)`).Scan(&appliedCount))
	require.Equal(t, 2, appliedCount, "migrations 000142 and 000143 must both be applied")

	// ---- 2. Order contact columns are NOT NULL ----
	var isNullable string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT is_nullable FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'orders'
		  AND column_name = 'sender_name'`).Scan(&isNullable))
	require.Equal(t, "NO", isNullable, "sender_name must be NOT NULL after 000142")

	// ---- 3. Address contact columns are GONE ----
	var addrContactCols int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'addresses'
		  AND column_name IN ('recipient_name', 'phone')`).Scan(&addrContactCols))
	require.Equal(t, 0, addrContactCols,
		"addresses must no longer have recipient_name or phone columns after 000143")

	// ---- 4. Orders WITHOUT contacts are rejected ----
	sellerID, buyerID := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{sellerID, buyerID} {
		_, err := tdb.Pool().Exec(ctx,
			`INSERT INTO users (id, firebase_uid, email, created_at, updated_at)
			 VALUES ($1, $2, $3, NOW(), NOW())`,
			id, "ct-"+id.String()[:8], "ct-"+id.String()[:8]+"@example.test")
		require.NoError(t, err)
	}
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id,
			quantity, unit_price, subtotal, shipping_total,
			commission_percent, commission_amount,
			status, created_at, updated_at,
			seller_store_name_snapshot
		) VALUES ($1, $2, $3, 'for_sale', $4, 1, 100000, 100000, 0, 0, 0, 'paid', NOW(), NOW(), 'Store')
	`, uuid.New(), buyerID, sellerID, uuid.New())
	require.Error(t, err, "orders without contacts must be rejected (NOT NULL)")
	require.Contains(t, err.Error(), "sender_name")

	// ---- 5. A full order WITH contacts persists ----
	fullOrderID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id,
			quantity, unit_price, subtotal, shipping_total,
			commission_percent, commission_amount,
			status, created_at, updated_at,
			seller_store_name_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone,
			address_snapshot, shipping_origin_snapshot
		) VALUES ($1, $2, $3, 'for_sale', $4, 1, 100000, 100000, 0, 0, 0, 'paid', NOW(), NOW(),
		          'Test Store',
		          'selleruser', '081234567890', 'buyeruser', '081234567891',
		          '{"province_id":"32","province_name":"Jabar","city_id":"3204","city_name":"Bandung","street_address":"Jl A","postal_code":"40135","notes":"titip satpam"}'::jsonb,
		          '{"province_id":"31","province_name":"Jakarta","city_id":"3171","city_name":"Jaksel","street_address":"Jl B","postal_code":"12345","notes":"gudang"}'::jsonb)
	`, fullOrderID, buyerID, sellerID, uuid.New())
	require.NoError(t, err)

	// ---- 6. Full order reads back via repository ----
	repo := orderinfra.NewOrderRepository()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		order, err := repo.GetByID(ctx, tx, fullOrderID)
		require.NoError(t, err)
		require.NotNil(t, order)
		require.Equal(t, "selleruser", order.SenderName)
		require.Equal(t, "081234567890", order.SenderPhone)
		require.Equal(t, "buyeruser", order.RecipientName)
		require.Equal(t, "081234567891", order.RecipientPhone)
		require.Equal(t, "Test Store", order.SellerStoreNameSnapshot)
		require.NotNil(t, order.AddressSnapshot)
		require.Equal(t, "titip satpam", order.AddressSnapshot.Notes)
		require.NotNil(t, order.ShippingOrigin)
		require.Equal(t, "gudang", order.ShippingOrigin.Notes)
		return nil
	}))
}
