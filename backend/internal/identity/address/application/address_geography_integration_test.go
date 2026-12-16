//go:build integration

package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	forSaleRepoImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	addressRepo "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	geography "github.com/hishumi/backend/internal/platform/geography"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TestAddressService_GeographyGate proves the address book cannot persist a
// geographic identity outside the canonical Geography Master.
func TestAddressService_GeographyGate(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	svc := &AddressService{
		repo: addressRepo.NewAddressRepository(),
		geo:  geography.NewValidator(),
		log:  zap.NewNop(),
		// GEO healing runs inside every address mutation: wire the real
		// For Sale repository so integration runs exercise the same path
		// as production.
		forSaleRepo: forSaleRepoImpl.NewForSaleRepository(),
	}

	userID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		seedPrimaryInvariantUser(t, ctx, tx, userID)
		return nil
	}))

	// Unknown city: rejected before the row is written.
	invalid := newSenderAddressInput(userID, "Bad")
	invalid.CityID = "9999"
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, e := svc.CreateAddress(ctx, tx, invalid)
		return e
	})
	require.ErrorIs(t, err, geography.ErrInvalidGeography)

	// City whose province parent does not match: rejected.
	mismatch := newSenderAddressInput(userID, "Mismatch")
	mismatch.ProvinceID = "31"
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		_, e := svc.CreateAddress(ctx, tx, mismatch)
		return e
	})
	require.ErrorIs(t, err, geography.ErrInvalidGeography)

	// Valid canonical chain: accepted, and the persisted names/postal code are
	// the MASTER values. The input contract carries no labels at all, so a
	// client label cannot even reach the writer.
	valid := newSenderAddressInput(userID, "Good")
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		_, e := svc.CreateAddress(ctx, tx, valid)
		return e
	})
	require.NoError(t, err)

	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM addresses WHERE user_id = $1`, userID).Scan(&count))
	require.Equal(t, 1, count, "only the valid address is persisted")

	var storedProvince, storedCity, storedDistrict, storedVillage, storedPostal string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT province_name, city_name, district_name, village_name, postal_code
		FROM addresses WHERE user_id = $1
	`, userID).Scan(&storedProvince, &storedCity, &storedDistrict, &storedVillage, &storedPostal))

	var canonicalProvince, canonicalCity, canonicalDistrict, canonicalVillage, canonicalPostal string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT
			(SELECT name FROM canonical_geographies WHERE code = '33' AND level = 'province'),
			(SELECT name FROM canonical_geographies WHERE code = '3301' AND level = 'regency'),
			(SELECT name FROM canonical_geographies WHERE code = '330101' AND level = 'district'),
			(SELECT name FROM canonical_geographies WHERE code = '3301012001' AND level = 'village'),
			(SELECT postal_code FROM canonical_geographies WHERE code = '3301012001' AND level = 'village')
	`).Scan(&canonicalProvince, &canonicalCity, &canonicalDistrict, &canonicalVillage, &canonicalPostal))

	require.Equal(t, canonicalProvince, storedProvince)
	require.Equal(t, canonicalCity, storedCity)
	require.Equal(t, canonicalDistrict, storedDistrict)
	require.Equal(t, canonicalVillage, storedVillage)
	require.Equal(t, canonicalPostal, storedPostal)
}

// TestAddressGeographyForeignKeysExistAndAreValidated locks the final 000163 +
// 000165 contract: the four FKs exist with their canonical names, point at the
// ONE geography master, and are VALIDATED for every row (000163 added them
// NOT VALID; 000165 validated them after reconciliation).
func TestAddressGeographyForeignKeysExistAndAreValidated(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	wantColumns := map[string]string{
		"addresses_province_id_fkey": "province_id",
		"addresses_city_id_fkey":     "city_id",
		"addresses_district_id_fkey": "district_id",
		"addresses_village_id_fkey":  "village_id",
	}

	rows, err := tdb.Pool().Query(ctx, `
		SELECT conname, convalidated, pg_get_constraintdef(oid)
		FROM pg_constraint
		WHERE conrelid = 'public.addresses'::regclass
		  AND contype = 'f'
		  AND conname::text = ANY($1)
	`, []string{
		"addresses_province_id_fkey",
		"addresses_city_id_fkey",
		"addresses_district_id_fkey",
		"addresses_village_id_fkey",
	})
	require.NoError(t, err)
	defer rows.Close()

	found := 0
	for rows.Next() {
		var name, definition string
		var validated bool
		require.NoError(t, rows.Scan(&name, &validated, &definition))
		column, ok := wantColumns[name]
		require.True(t, ok, "unexpected FK %q", name)
		require.True(t, validated, "%s must be validated after 000165", name)
		require.Contains(t, definition, "FOREIGN KEY ("+column+")")
		require.Contains(t, definition, "REFERENCES")
		require.Contains(t, definition, "canonical_geographies(code)")
		require.NotContains(t, definition, "NOT VALID")
		found++
	}
	require.NoError(t, rows.Err())
	require.Equal(t, 4, found, "all four address geography FKs must exist")
}
