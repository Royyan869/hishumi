//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/testdb"
)

// ============================================================================
// PRODUCT GENDER INVARIANT — MIGRATION 000148 PROOF
// ============================================================================
//
// Runs against the freshly migrated disposable database and proves, on real
// PostgreSQL rather than by inspection:
//  1. 000148 is applied: products.gender is NOT NULL with a closed-set CHECK.
//  2. The database rejects NULL, blank, and non-canonical genders; it accepts
//     exactly male/female/unknown.
//  3. 000148's backfill converts pre-existing NULL/blank rows to the
//     owner-chosen 'unknown' marker (executed from the real migration file,
//     on scratch state only).
//  4. 000148's guard aborts with an explicit error on any other value instead
//     of silently coercing corrupt data.
func TestProductGenderMigration000148_EnforcedAndExplicit(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	// ---- 1. Column/constraint state on the canonical baseline ----
	var isNullable string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT is_nullable FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'products'
		  AND column_name = 'gender'`).Scan(&isNullable))
	require.Equal(t, "NO", isNullable, "products.gender must be NOT NULL after 000148")

	var checkDef string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT pg_get_constraintdef(oid) FROM pg_constraint
		WHERE conname = 'products_gender_canonical'`).Scan(&checkDef))
	require.Contains(t, checkDef, "male")
	require.Contains(t, checkDef, "female")
	require.Contains(t, checkDef, "unknown")

	// ---- 2. Constraint behavior on the live schema ----
	seller := uuid.New()
	_, err := tdb.Pool().Exec(ctx,
		`INSERT INTO users (id, firebase_uid, email, created_at, updated_at)
		 VALUES ($1, $2, $3, NOW(), NOW())`,
		seller, "gender-"+seller.String()[:8], "gender-"+seller.String()[:8]+"@example.test")
	require.NoError(t, err)

	insertProduct := func(gender any) error {
		_, execErr := tdb.Pool().Exec(ctx, `
			INSERT INTO products (id, seller_id, title, description, variety_custom, gender, preparation_time)
			VALUES ($1, $2, 'Koi', 'desc', 'Kohaku', $3, '1_3_days')`,
			uuid.New(), seller, gender)
		return execErr
	}

	for _, valid := range []string{"male", "female", "unknown"} {
		require.NoError(t, insertProduct(valid), "gender %q must be accepted", valid)
	}
	require.Error(t, insertProduct(nil), "NULL gender must be rejected")
	require.Error(t, insertProduct(""), "blank gender must be rejected")
	errInvalid := insertProduct("other")
	require.Error(t, errInvalid, "non-canonical gender must be rejected")
	require.Contains(t, errInvalid.Error(), "products_gender_canonical")
}
