//go:build integration

package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/discount/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func createInputFor(code string, sellerID uuid.UUID) CreateDiscountInput {
	return CreateDiscountInput{
		Code:            code,
		Description:     "",
		Type:            entity.DiscountTypePercentage,
		Value:           decimal.NewFromInt(10),
		MinPurchase:     decimal.Zero,
		AppliesTo:       entity.DiscountAppliesToForSale,
		SellerID:        &sellerID,
		ValidUntil:      time.Now().Add(time.Hour),
		TotalUsageLimit: 0,
	}
}

// TestCanonicalCodeGoSQLEquality proves the Go canonical helper and the SQL
// canonical expression used by migration 000176 / the CHECK constraint produce
// the SAME result, including ASCII whitespace, non-ASCII case characters
// (ß/ẞ/ı/İ), symbols and non-ASCII whitespace. The SQL expression is
// locale-independent: explicit translate(), never upper().
func TestCanonicalCodeGoSQLEquality(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	inputs := []string{
		"SAVE10",
		" save10 ",
		"\tsave10\n",
		"\vsave10\v",
		" save10\r\n",
		" \t\n\v\f\rsave10 \t\n\v\f\r",
		"\u00A0SAVE10", // NBSP edge: neither Go ASCII-trim nor SQL btrim removes it
		"SAVE10\u3000", // ideographic space edge
		"SAVE-10",
		"SAVE_10",
		"save.10",
		"ß",
		"ẞ",
		"ı",
		"İ",
		"ÄBC",
		"ＡＢＣ",
		"😀😀😀",
	}
	for _, in := range inputs {
		goCanon := entity.CanonicalDiscountCode(in)
		var sqlCanon string
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			return tx.QueryRow(ctx, `
				SELECT translate(btrim($1, E' \t\n\r\f' || chr(11)),
				                 'abcdefghijklmnopqrstuvwxyz',
				                 'ABCDEFGHIJKLMNOPQRSTUVWXYZ')`, in).Scan(&sqlCanon)
		}))
		require.Equal(t, goCanon, sqlCanon, "Go and SQL canonical must agree for %q", in)
	}
}

func seedCanonicalSeller(t *testing.T, tdb *testdb.TestDB, sellerID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO users (id, firebase_uid, email, role) VALUES ($1, $2, $3, 'user')`,
			sellerID, "fb-"+sellerID.String()[:8], sellerID.String()+"@test.local")
		return err
	}))
}

// TestDiscountCodeCanonicalIntegration proves the end-to-end contract on the
// real schema (migrations 000174-000176): create stores the canonical form,
// duplicates are rejected by the database, invalid codes are rejected by the
// service, lookup resolves canonical-equivalent input, and a redeemed discount
// carries the canonical code into the application result (the value snapshotted
// on the pricing token).
func TestDiscountCodeCanonicalIntegration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	svc := NewDiscountService()
	sellerID := uuid.New()
	seedCanonicalSeller(t, tdb, sellerID)

	var created *entity.Discount
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		created, err = svc.CreateDiscount(ctx, tx, createInputFor("  save10  ", sellerID))
		return err
	}))
	require.Equal(t, "SAVE10", created.Code)

	var stored string
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT code FROM discounts WHERE id = $1`, created.ID).Scan(&stored)
	}))
	require.Equal(t, "SAVE10", stored, "storage must be canonical ASCII TRIM+UPPER")

	// Any canonical-equivalent variant is a database duplicate.
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := svc.CreateDiscount(ctx, tx, createInputFor("save10 ", sellerID))
		return err
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "23505", "canonical duplicate must hit the unique index")

	// Invalid codes are rejected by the service before storage.
	for _, bad := range []string{
		"AB", "SAV E10", "ABCDEFGHIJKLMNOPQRSTU",
		"SAVE-10", "SAVE_10", "SAVE10!", "ßßß", "😀😀😀",
		"\u00A0SAVE10", "SAVE10\u3000",
	} {
		err := tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := svc.CreateDiscount(ctx, tx, createInputFor(bad, sellerID))
			return err
		})
		var invalid *entity.InvalidDiscountCodeError
		require.Error(t, err, "code %q", bad)
		require.True(t, errors.As(err, &invalid), "code %q: %v", bad, err)
	}

	// Lookup resolves any canonical equivalent to the same row.
	var found *entity.Discount
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		found, err = svc.GetDiscountByCode(ctx, tx, " SAVE10 ")
		return err
	}))
	require.NotNil(t, found)
	require.Equal(t, "SAVE10", found.Code)

	// Lookup rejects a contract violation as invalid input before querying.
	rawErr := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := svc.GetDiscountByCode(ctx, tx, "SAVE-10")
		return err
	})
	var invalid *entity.InvalidDiscountCodeError
	require.Error(t, rawErr)
	require.True(t, errors.As(rawErr, &invalid))

	// Buyer checkout lookup (ValidateDiscount) canonicalizes the same way.
	var validation *ValidateDiscountResult
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		validation, err = svc.ValidateDiscount(ctx, tx, ValidateDiscountInput{
			UserID:      uuid.New(),
			Code:        "  save10  ",
			Subtotal:    100000,
			ContextType: entity.DiscountContextForSale,
			SellerID:    &sellerID,
		})
		return err
	}))
	require.NotNil(t, validation)
	require.True(t, validation.Valid, "canonical-equivalent buyer input must validate")

	// Apply/redeem returns the canonical code; pricing tokens snapshot this value.
	var applied *entity.DiscountApplicationResult
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		applied, err = svc.ApplyDiscountAtCheckout(ctx, tx, uuid.New(), " save10 ", 100000, entity.DiscountContextForSale, &sellerID)
		return err
	}))
	require.NotNil(t, applied)
	require.Equal(t, "SAVE10", applied.Code, "redeem path must expose the canonical code")

	// Invalid buyer input is reported as invalid input, not "not found".
	var invalidValidation *ValidateDiscountResult
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		invalidValidation, err = svc.ValidateDiscount(ctx, tx, ValidateDiscountInput{
			UserID:      uuid.New(),
			Code:        "SAVE-10",
			Subtotal:    100000,
			ContextType: entity.DiscountContextForSale,
			SellerID:    &sellerID,
		})
		return err
	}))
	require.NotNil(t, invalidValidation)
	require.False(t, invalidValidation.Valid)
	require.True(t, errors.As(invalidValidation.ValidationError, &invalid))

	// The canonical unique index and the canonical CHECK constraint exist, and
	// no non-canonical rows remain.
	var indexExists bool
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE tablename = 'discounts' AND indexname = 'discounts_code_canonical_key')`).Scan(&indexExists)
	}))
	require.True(t, indexExists)

	var checkExists bool
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'discounts_code_canonical_check')`).Scan(&checkExists)
	}))
	require.True(t, checkExists)

	var nonCanonical int
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT count(*) FROM discounts
			WHERE code <> translate(btrim(code, E' \t\n\r\f' || chr(11)),
			                        'abcdefghijklmnopqrstuvwxyz',
			                        'ABCDEFGHIJKLMNOPQRSTUVWXYZ')`).Scan(&nonCanonical)
	}))
	require.Equal(t, 0, nonCanonical)
}

// TestDatabaseRejectsNonCanonicalDirectWrites proves the database invariant
// holds for writers that bypass DiscountService entirely.
func TestDatabaseRejectsNonCanonicalDirectWrites(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	sellerID := uuid.New()
	seedCanonicalSeller(t, tdb, sellerID)

	insert := func(code string) error {
		return tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `
				INSERT INTO discounts (id, code, type, value, min_purchase, applies_to, seller_id, valid_until)
				VALUES (gen_random_uuid(), $1, 'percentage', 10, 0, 'for_sale', $2, now() + interval '1 hour')`,
				code, sellerID)
			return err
		})
	}

	// Canonical write succeeds.
	require.NoError(t, insert("SAVE10"))

	// Every non-canonical form is rejected by the CHECK constraint (23514).
	for _, code := range []string{
		"save10", "SAVE-10", "SAVE_10", "SAVE10 ", " SAVE10", "SAVE 10",
		"SAVE10!", "ßßß", "ＡＢＣ", "😀😀😀", "\u00A0SAVE10", "SAVE10\u3000",
		"AB", "ABCDEFGHIJKLMNOPQRSTU", "",
	} {
		err := insert(code)
		require.Error(t, err, "code %q must be rejected by the database", code)
		require.Contains(t, err.Error(), "23514", "code %q must fail the CHECK constraint, got %v", code, err)
	}

	// A canonical duplicate is rejected by the unique index (23505).
	err := insert("SAVE10")
	require.Error(t, err)
	require.Contains(t, err.Error(), "23505")
}
