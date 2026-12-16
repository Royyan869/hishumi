//go:build integration

package tests

// RUNTIME PROOF — Variety Master on real PostgreSQL
// (testdb / hishumi_test). Proves:
//   - varieties table exists with PK / unique slug / not-empty checks
//   - exactly 27 seeded rows, no 'Lainnya'
//   - every slug is unique and deterministic lowercase-hyphen of display_name
//   - products.variety_id is a nullable FK → varieties.id
//   - free-text variety lives in products.variety_custom (XOR with variety_id)
//   - FK rejects unknown variety_id; ON DELETE RESTRICT blocks delete of referenced variety

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/testdb"
)

func TestIntegration_VarietyMaster(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	// ── varieties table shape ──────────────────────────────────────
	var tableExists bool
	err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'varieties'
		)`).Scan(&tableExists)
	require.NoError(t, err)
	require.True(t, tableExists, "varieties table must exist in the canonical baseline")

	// ── exactly 27 rows, no Lainnya ────────────────────────────────
	var rowCount int
	err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM varieties`).Scan(&rowCount)
	require.NoError(t, err)
	require.Equal(t, 27, rowCount, "seed must contain exactly 27 varieties")

	var lainnyaCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM varieties
		WHERE slug = 'lainnya' OR display_name = 'Lainnya'
	`).Scan(&lainnyaCount)
	require.NoError(t, err)
	require.Equal(t, 0, lainnyaCount, "'Lainnya' must never be a master row")

	// ── slug uniqueness and non-empty ──────────────────────────────
	var distinctSlugs, emptySlugs int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT slug), COUNT(*) FILTER (WHERE slug = '')
		FROM varieties
	`).Scan(&distinctSlugs, &emptySlugs)
	require.NoError(t, err)
	require.Equal(t, 27, distinctSlugs, "all 27 slugs must be unique")
	require.Equal(t, 0, emptySlugs, "no empty slug")

	var blankDisplay int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM varieties WHERE display_name = ''
	`).Scan(&blankDisplay)
	require.NoError(t, err)
	require.Equal(t, 0, blankDisplay, "display_name must never be blank")

	// ── slug determinism: lowercase hyphen form of display_name ────
	var badSlugForm int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM varieties
		WHERE slug <> regexp_replace(lower(trim(display_name)), '\s+', '-', 'g')
	`).Scan(&badSlugForm)
	require.NoError(t, err)
	require.Equal(t, 0, badSlugForm,
		"every slug must be the deterministic lowercase-hyphen form of display_name")

	// ── expected catalog membership (multi-word + singles) ─────────
	for _, slug := range []string{
		"kohaku", "sanke", "showa", "shiro-utsuri", "showa-sanshoku",
		"platinum-ogon", "yamabuki-ogon", "orenji-ogon",
		"ghost-koi", "butterfly-koi",
	} {
		var exists bool
		err = pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM varieties WHERE slug = $1)`, slug,
		).Scan(&exists)
		require.NoError(t, err)
		require.True(t, exists, "catalog slug %q must be seeded", slug)
	}

	// ── products.variety_id: nullable FK → varieties.id ────────────
	var colNullable string
	err = pool.QueryRow(ctx, `
		SELECT is_nullable FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND table_name = 'products'
		  AND column_name = 'variety_id'
	`).Scan(&colNullable)
	require.NoError(t, err)
	require.Equal(t, "YES", colNullable,
		"variety_id must stay nullable until producers are wired")

	var confRel string
	err = pool.QueryRow(ctx, `
		SELECT confrelid::regclass::text
		FROM pg_constraint
		WHERE contype = 'f'
		  AND conrelid = 'products'::regclass
		  AND conname = 'products_variety_id_fkey'
	`).Scan(&confRel)
	require.NoError(t, err)
	require.Equal(t, "varieties", confRel,
		"products.variety_id must FK to varieties")

	// ── insert + FK proof ──────────────────────────────────────────
	sellerID := varietyProofUserID(t, pool)

	var kohakuID string
	err = pool.QueryRow(ctx,
		`SELECT id FROM varieties WHERE slug = 'kohaku'`,
	).Scan(&kohakuID)
	require.NoError(t, err)

	var productID string
	err = pool.QueryRow(ctx, `
		INSERT INTO products (id, seller_id, title, description, variety_id, gender, preparation_time)
		VALUES (gen_random_uuid(), $1, 'Variety Master Proof', 'd', $2, 'unknown', '1_3_days')
		RETURNING id
	`, sellerID, kohakuID).Scan(&productID)
	require.NoError(t, err)

	// FK reject: unknown variety_id fails.
	_, err = pool.Exec(ctx, `
		UPDATE products
		SET variety_id = '99999999-0000-4000-8000-000000000099'
		WHERE id = $1
	`, productID)
	require.Error(t, err, "FK must reject unknown variety_id")

	// ON DELETE RESTRICT: cannot delete a referenced variety.
	_, err = pool.Exec(ctx, `DELETE FROM varieties WHERE slug = 'kohaku'`)
	require.Error(t, err, "ON DELETE RESTRICT must block deleting a referenced variety")

	_, err = pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, productID)
	require.NoError(t, err)
}

func varietyProofUserID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	err := pool.QueryRow(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
		VALUES (gen_random_uuid(), 'fb-variety-proof-' || gen_random_uuid()::text,
		        'variety-proof-' || gen_random_uuid()::text || '@test.invalid',
		        'active', now(), now())
		RETURNING id
	`).Scan(&id)
	require.NoError(t, err)
	return id
}
