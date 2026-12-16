package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	shippingEntity "github.com/hishumi/backend/internal/commerce/shipping/entity"
)

// ============================================================================
// CITY OVERRIDE VALIDATION (ONE AUTHORITY: THE APPLICATION SERVICE)
//
// The HTTP binding cannot express "positive override OR inherit" or "excluded
// cannot also have a rate", so both create and update validate through
// validatePackageInput before touching persistence. A nil Rate is the ONLY
// representation of inheritance and must never become zero.
// ============================================================================

func validationInt64Ptr(v int64) *int64 { return &v }

func validationBoolPtr(v bool) *bool { return &v }

func shippingValidationInput() ShippingPackageInput {
	return ShippingPackageInput{
		SellerID:      uuid.New(),
		Name:          "Bus Kencana",
		TransportType: shippingEntity.TransportBus,
		Destinations: []ProvinceDestinationInput{
			{
				ProvinceCode: "31",
				ProvinceName: "DKI Jakarta",
				Rate:         15_000,
				IsAvailable:  true,
				CityQualifications: []CityQualificationInput{
					{CityCode: "3171", CityName: "Jakarta Pusat"},
				},
			},
		},
	}
}

func TestValidatePackageInput_CityOverrideRules(t *testing.T) {
	tests := []struct {
		name        string
		rate        *int64
		available   *bool
		wantErr     bool
		errContains string
	}{
		{
			name: "no override inherits province",
		},
		{
			name:      "excluded city without rate is valid",
			available: validationBoolPtr(false),
		},
		{
			name: "positive override inherits province availability",
			rate: validationInt64Ptr(17_500),
		},
		{
			name:      "positive override with explicit availability",
			rate:      validationInt64Ptr(17_500),
			available: validationBoolPtr(true),
		},
		{
			name:        "zero override rejected",
			rate:        validationInt64Ptr(0),
			wantErr:     true,
			errContains: "greater than 0",
		},
		{
			name:        "negative override rejected",
			rate:        validationInt64Ptr(-1),
			wantErr:     true,
			errContains: "greater than 0",
		},
		{
			name:        "excluded city with override rejected",
			rate:        validationInt64Ptr(17_500),
			available:   validationBoolPtr(false),
			wantErr:     true,
			errContains: "cannot be excluded",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := shippingValidationInput()
			input.Destinations[0].CityQualifications[0].Rate = tt.rate
			input.Destinations[0].CityQualifications[0].IsAvailable = tt.available

			svc := &SellerShippingService{}
			err := svc.validatePackageInput(input)

			if tt.wantErr {
				require.ErrorIs(t, err, ErrShippingPackageInvalid)
				require.Contains(t, err.Error(), tt.errContains)
				return
			}
			require.NoError(t, err)
		})
	}
}

// TestCanonicalizeGeography_FailsClosedWithoutValidator proves shipping can
// never silently skip the canonical geography gate.
func TestCanonicalizeGeography_FailsClosedWithoutValidator(t *testing.T) {
	svc := &SellerShippingService{}
	err := svc.canonicalizeGeography(context.Background(), nil, &ShippingPackageInput{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "validator is not configured")
}

func TestValidatePackageInput_DuplicateCityRejected(t *testing.T) {
	input := shippingValidationInput()
	input.Destinations[0].CityQualifications = append(
		input.Destinations[0].CityQualifications,
		CityQualificationInput{CityCode: "3171", CityName: "Jakarta Pusat"},
	)

	svc := &SellerShippingService{}
	err := svc.validatePackageInput(input)

	require.ErrorIs(t, err, ErrShippingPackageInvalid)
	require.Contains(t, err.Error(), "duplicate city qualification")
}

func TestValidatePackageInput_DuplicateProvinceRejected(t *testing.T) {
	input := shippingValidationInput()
	input.Destinations = append(input.Destinations, input.Destinations[0])

	svc := &SellerShippingService{}
	err := svc.validatePackageInput(input)

	require.ErrorIs(t, err, ErrShippingPackageInvalid)
	require.Contains(t, err.Error(), "duplicate destination")
}

func TestCreateShippingPackage_RejectsInvalidCityOverride(t *testing.T) {
	tests := []struct {
		name      string
		rate      *int64
		available *bool
	}{
		{name: "zero", rate: validationInt64Ptr(0)},
		{name: "negative", rate: validationInt64Ptr(-1)},
		{name: "excluded with rate", rate: validationInt64Ptr(17_500), available: validationBoolPtr(false)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := shippingValidationInput()
			input.Destinations[0].CityQualifications[0].Rate = tt.rate
			input.Destinations[0].CityQualifications[0].IsAvailable = tt.available

			svc := &SellerShippingService{}
			_, err := svc.CreateShippingPackage(context.Background(), nil, input)

			require.ErrorIs(t, err, ErrShippingPackageInvalid)
		})
	}
}

func TestUpdateShippingPackage_RejectsInvalidCityOverride(t *testing.T) {
	tests := []struct {
		name      string
		rate      *int64
		available *bool
	}{
		{name: "zero", rate: validationInt64Ptr(0)},
		{name: "negative", rate: validationInt64Ptr(-1)},
		{name: "excluded with rate", rate: validationInt64Ptr(17_500), available: validationBoolPtr(false)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := shippingValidationInput()
			input.Destinations[0].CityQualifications[0].Rate = tt.rate
			input.Destinations[0].CityQualifications[0].IsAvailable = tt.available

			svc := &SellerShippingService{}
			// validatePackageInput runs before any repository access, so nil tx
			// and empty repositories are safe here — and prove the update path
			// rejects before it could delete/replace existing destinations.
			_, err := svc.UpdateShippingPackage(context.Background(), nil, uuid.New(), input)

			require.ErrorIs(t, err, ErrShippingPackageInvalid)
		})
	}
}

func TestBuildCoverageEntities_NilCityRate_StaysInherit(t *testing.T) {
	input := shippingValidationInput()

	coverages := buildCoverageEntities(uuid.New(), input.Destinations)

	require.Len(t, coverages, 1)
	require.Len(t, coverages[0].CityOverrides, 1)
	override := coverages[0].CityOverrides[0]
	require.Nil(t, override.Rate,
		"a nil city rate must stay nil (inherit), never become zero")
	require.NotNil(t, override.IsAvailable)
	require.True(t, *override.IsAvailable,
		"an unqualified city inherits the province availability")
}

func TestBuildCoverageEntities_ExplicitCityRate_IsPreserved(t *testing.T) {
	input := shippingValidationInput()
	input.Destinations[0].CityQualifications[0].Rate = validationInt64Ptr(17_500)

	coverages := buildCoverageEntities(uuid.New(), input.Destinations)

	require.Len(t, coverages, 1)
	require.Len(t, coverages[0].CityOverrides, 1)
	override := coverages[0].CityOverrides[0]
	require.NotNil(t, override.Rate)
	require.Equal(t, int64(17_500), override.Rate.Int64())
}

func TestBuildCoverageEntities_ExcludedCity_KeepsRateNil(t *testing.T) {
	input := shippingValidationInput()
	input.Destinations[0].CityQualifications[0].IsAvailable = validationBoolPtr(false)

	coverages := buildCoverageEntities(uuid.New(), input.Destinations)

	override := coverages[0].CityOverrides[0]
	require.Nil(t, override.Rate)
	require.NotNil(t, override.IsAvailable)
	require.False(t, *override.IsAvailable)
}
