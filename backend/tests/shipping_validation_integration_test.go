//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	"github.com/hishumi/backend/internal/platform/geography"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// ============================================================================
// SHIPPING CITY-OVERRIDE VALIDATION — REAL DB PROOF
//
// The application service is the authority. A rejected package must leave no
// rows (create) and must not disturb the existing configuration (update).
// ============================================================================

func TestShippingValidation_Create_InvalidCityOverride_LeavesNoRows(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedLiveUser(t, ctx, tdb)
	svc := newSellerShippingService()

	tests := []struct {
		name      string
		rate      *int64
		available *bool
	}{
		{name: "zero", rate: int64Ptr(0)},
		{name: "negative", rate: int64Ptr(-1)},
		{name: "excluded with rate", rate: int64Ptr(50_000), available: boolPtr(false)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := samplePackageInput(seller, "Invalid "+tt.name)
			input.Destinations[0].CityQualifications[0].Rate = tt.rate
			input.Destinations[0].CityQualifications[0].IsAvailable = tt.available

			err := tdb.WithTx(ctx, func(tx db.Tx) error {
				_, e := svc.CreateShippingPackage(ctx, tx, input)
				return e
			})
			require.ErrorIs(t, err, shippingApp.ErrShippingPackageInvalid)

			var optionCount int
			require.NoError(t, tdb.Pool().QueryRow(ctx, `
				SELECT COUNT(*) FROM shipping_options
				WHERE seller_id = $1 AND name = $2
			`, seller, input.Name).Scan(&optionCount))
			require.Equal(t, 0, optionCount,
				"a rejected package must not persist an option row")
		})
	}
}

func TestShippingValidation_Update_InvalidCityOverride_LeavesExistingConfigUntouched(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedLiveUser(t, ctx, tdb)
	svc := newSellerShippingService()

	valid := samplePackageInput(seller, "Bus Handoyo")
	var optionID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		opt, err := svc.CreateShippingPackage(ctx, tx, valid)
		if err != nil {
			return err
		}
		optionID = opt.ID
		return nil
	}))

	beforeProvinceRate, beforeCityRate, beforeBandungAvailable := readShippingValidationRows(
		t, ctx, tdb, optionID,
	)

	invalid := samplePackageInput(seller, "Bus Handoyo")
	invalid.Destinations[0].CityQualifications[0].Rate = int64Ptr(0)

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, e := svc.UpdateShippingPackage(ctx, tx, optionID, invalid)
		return e
	})
	require.ErrorIs(t, err, shippingApp.ErrShippingPackageInvalid)

	afterProvinceRate, afterCityRate, afterBandungAvailable := readShippingValidationRows(
		t, ctx, tdb, optionID,
	)
	require.Equal(t, beforeProvinceRate, afterProvinceRate)
	require.Equal(t, beforeCityRate, afterCityRate)
	require.Equal(t, beforeBandungAvailable, afterBandungAvailable)

	var optionName string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT name FROM shipping_options WHERE id = $1`, optionID).Scan(&optionName))
	require.Equal(t, "Bus Handoyo", optionName)
}

func readShippingValidationRows(
	t *testing.T, ctx context.Context, tdb *testdb.TestDB, optionID uuid.UUID,
) (provinceRate int64, cityRate int64, bandungAvailable bool) {
	t.Helper()
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT province_rate FROM shipping_coverages
		WHERE shipping_option_id = $1 AND province_code = '31'
	`, optionID).Scan(&provinceRate))
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT o.rate FROM shipping_city_overrides o
		JOIN shipping_coverages c ON c.id = o.shipping_coverage_id
		WHERE c.shipping_option_id = $1 AND o.city_code = '3171'
	`, optionID).Scan(&cityRate))
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT o.is_available FROM shipping_city_overrides o
		JOIN shipping_coverages c ON c.id = o.shipping_coverage_id
		WHERE c.shipping_option_id = $1 AND o.city_code = '3273'
	`, optionID).Scan(&bandungAvailable))
	return provinceRate, cityRate, bandungAvailable
}

func TestShippingValidation_CityWithoutOverride_PersistsNullRate(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedLiveUser(t, ctx, tdb)
	svc := newSellerShippingService()

	input := samplePackageInput(seller, "Bus Inherit")
	input.Destinations[0].CityQualifications = []shippingApp.CityQualificationInput{
		{CityCode: "3172", CityName: "Jakarta Timur"}, // no rate, no availability
	}

	var optionID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		opt, err := svc.CreateShippingPackage(ctx, tx, input)
		if err != nil {
			return err
		}
		optionID = opt.ID
		return nil
	}))

	var overrideRate *int64
	var overrideAvailable bool
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT o.rate, o.is_available FROM shipping_city_overrides o
		JOIN shipping_coverages c ON c.id = o.shipping_coverage_id
		WHERE c.shipping_option_id = $1 AND o.city_code = '3172'
	`, optionID).Scan(&overrideRate, &overrideAvailable))

	require.Nil(t, overrideRate,
		"absence of an override must persist as NULL (inherit), never zero")
	require.True(t, overrideAvailable,
		"an unqualified city inherits the province availability")

	var provinceRate int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT province_rate FROM shipping_coverages
		WHERE shipping_option_id = $1 AND province_code = '31'
	`, optionID).Scan(&provinceRate))
	require.Equal(t, int64(150_000), provinceRate)
}

func TestShippingValidation_CityFromDifferentProvince_Rejected(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedLiveUser(t, ctx, tdb)
	svc := newSellerShippingService()
	svc.SetGeographyValidator(geography.NewValidator())

	input := samplePackageInput(seller, "Wrong City Parent")
	input.Destinations = []shippingApp.ProvinceDestinationInput{
		{
			ProvinceCode: "32",
			ProvinceName: "Jawa Barat",
			Rate:         10_000,
			IsAvailable:  true,
			CityQualifications: []shippingApp.CityQualificationInput{
				{CityCode: "3171", CityName: "Jakarta Pusat"}, // child of 31, not 32
			},
		},
	}

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, e := svc.CreateShippingPackage(ctx, tx, input)
		return e
	})
	require.ErrorIs(t, err, geography.ErrInvalidGeography)

	var optionCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM shipping_options
		WHERE seller_id = $1 AND name = $2
	`, seller, input.Name).Scan(&optionCount))
	require.Equal(t, 0, optionCount,
		"a city that is not a child of the submitted province must leave no rows")
}

func TestShippingValidation_Update_DoesNotTouchAnotherOptionsCoverage(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedLiveUser(t, ctx, tdb)
	svc := newSellerShippingService()

	optionA := samplePackageInput(seller, "Bus A")
	optionB := samplePackageInput(seller, "Bus B")

	var optionAID, optionBID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		a, err := svc.CreateShippingPackage(ctx, tx, optionA)
		if err != nil {
			return err
		}
		optionAID = a.ID
		b, err := svc.CreateShippingPackage(ctx, tx, optionB)
		if err != nil {
			return err
		}
		optionBID = b.ID
		return nil
	}))

	bRateBefore, bCityBefore, bBandungBefore := readShippingValidationRows(
		t, ctx, tdb, optionBID,
	)

	updatedA := samplePackageInput(seller, "Bus A")
	updatedA.Destinations[0].Rate = 175_000
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := svc.UpdateShippingPackage(ctx, tx, optionAID, updatedA)
		return err
	}))

	bRateAfter, bCityAfter, bBandungAfter := readShippingValidationRows(
		t, ctx, tdb, optionBID,
	)
	require.Equal(t, bRateBefore, bRateAfter)
	require.Equal(t, bCityBefore, bCityAfter)
	require.Equal(t, bBandungBefore, bBandungAfter)

	var aRate int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT province_rate FROM shipping_coverages
		WHERE shipping_option_id = $1 AND province_code = '31'
	`, optionAID).Scan(&aRate))
	require.Equal(t, int64(175_000), aRate)
}
