//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// TestCanonicalMigrationBaseline_SchemaFromZero proves the canonical chain
// bootstraps the final KYC/Bank Account/withdrawal schema from an empty public
// schema (testdb drops and recreates it before applying the migration chain).
func TestCanonicalMigrationBaseline_SchemaFromZero(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	// Applied ledger: baseline + terms acceptance, with retired version 2 absent.
	rows, err := pool.Query(ctx, `SELECT version, name FROM public.schema_migrations ORDER BY version`)
	require.NoError(t, err)
	defer rows.Close()
	var versions []int
	var names []string
	for rows.Next() {
		var version int
		var name string
		require.NoError(t, rows.Scan(&version, &name))
		versions = append(versions, version)
		names = append(names, name)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, []int{1, 3}, versions)
	require.Equal(t, []string{"canonical_schema", "terms_acceptance"}, names)

	// Legacy KYC authority columns must never have been created in their final
	// users table (the retired 000002 drop migration is not in the chain).
	var legacyColumnCount int
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND table_name = 'users'
		  AND column_name IN ('is_id_verified', 'is_farm_verified', 'id_verified_at', 'farm_verified_at')
	`).Scan(&legacyColumnCount))
	require.Zero(t, legacyColumnCount)

	// Final users table keeps the non-legacy identity/contact fields.
	finalUsersColumns := []string{
		"id", "firebase_uid", "email", "phone_number", "phone_verified",
		"account_status", "email_verified_at", "phone_verified_at",
		"created_at", "updated_at", "deleted_at", "role", "search_rev",
	}
	for _, column := range finalUsersColumns {
		var exists bool
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = 'public' AND table_name = 'users' AND column_name = $1
			)
		`, column).Scan(&exists))
		require.True(t, exists, "users.%s missing from final baseline schema", column)
	}

	// KYC authority table + constraints remain intact.
	for _, column := range []string{
		"user_id", "status", "full_name", "national_id_ciphertext", "national_id_nonce",
		"national_id_fingerprint", "national_id_last4", "nik_verified_at",
	} {
		var exists bool
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = 'public' AND table_name = 'user_verifications' AND column_name = $1
			)
		`, column).Scan(&exists))
		require.True(t, exists, "user_verifications.%s missing", column)
	}
	for _, constraintName := range []string{
		"user_verifications_user_id_key",
		"user_verifications_full_name_check",
		"user_verifications_national_id_cipher_pair_check",
		"user_verifications_national_id_last4_check",
	} {
		var exists bool
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_constraint
				WHERE conrelid = 'public.user_verifications'::regclass AND conname = $1
			)
		`, constraintName).Scan(&exists))
		require.True(t, exists, "constraint %s missing", constraintName)
	}

	// Bank account status enum + unique/default constraints remain intact.
	var statusEnum string
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT string_agg(t.value::text, ',' ORDER BY t.ordinality)
		FROM unnest(enum_range(NULL::public.bank_account_status_enum))
		     WITH ORDINALITY AS t(value, ordinality)
	`).Scan(&statusEnum))
	require.Equal(t, "pending_review,approved,rejected,deleted", statusEnum)

	var bankAccountUniqueDef string
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT pg_get_constraintdef(oid)
		FROM pg_constraint
		WHERE conrelid = 'public.bank_accounts'::regclass
		  AND conname = 'bank_accounts_user_id_id_key'
	`).Scan(&bankAccountUniqueDef))
	require.Contains(t, bankAccountUniqueDef, "UNIQUE (user_id, id)")

	var defaultIndexExists bool
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = 'public'
			  AND tablename = 'bank_accounts'
			  AND indexname = 'idx_bank_accounts_user_active_default_unique'
		)
	`).Scan(&defaultIndexExists))
	require.True(t, defaultIndexExists)

	// Stage 4B withdrawal schema: bank_account_id NOT NULL, index, and
	// owner-matching composite FK with ON DELETE RESTRICT.
	var bankAccountNullable string
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT is_nullable
		FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'withdrawals' AND column_name = 'bank_account_id'
	`).Scan(&bankAccountNullable))
	require.Equal(t, "NO", bankAccountNullable)

	var compositeFKDef string
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT pg_get_constraintdef(oid)
		FROM pg_constraint
		WHERE conrelid = 'public.withdrawals'::regclass
		  AND conname = 'withdrawals_seller_bank_account_fkey'
	`).Scan(&compositeFKDef))
	require.Contains(t, compositeFKDef, "FOREIGN KEY (seller_id, bank_account_id)")
	require.Contains(t, compositeFKDef, "REFERENCES bank_accounts(user_id, id)")
	require.Contains(t, compositeFKDef, "ON DELETE RESTRICT")

	var withdrawalIndexExists bool
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = 'public'
			  AND tablename = 'withdrawals'
			  AND indexname = 'idx_withdrawals_bank_account_id'
		)
	`).Scan(&withdrawalIndexExists))
	require.True(t, withdrawalIndexExists)

	// Terms acceptance migration applies after the baseline.
	var termsTableExists bool
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_tables
			WHERE schemaname = 'public' AND tablename = 'terms_acceptances'
		)
	`).Scan(&termsTableExists))
	require.True(t, termsTableExists)

	var termsVersionSeeds int
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM public.platform_configs WHERE key = 'terms_active_version'
	`).Scan(&termsVersionSeeds))
	require.Equal(t, 1, termsVersionSeeds)
}
