package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	shippingentity "github.com/hishumi/backend/internal/commerce/shipping/entity"
	shippingrepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	addressentity "github.com/hishumi/backend/internal/identity/address/entity"
	addressrepo "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// ============================================================================
// PRICING PREVIEW SHIPPING RATE
//
// The preview token must use the SAME city-over-province resolver as
// /shipping/check. These tests prove the token path does not fall back to the
// province rate when a city override exists, and that an excluded city cannot
// produce a preview.
// ============================================================================

type tokenRateCoverageRepo struct {
	shippingrepo.ShippingCoverageRepository
	coverage *shippingentity.ShippingCoverage
	err      error
}

func (r *tokenRateCoverageRepo) GetByOptionAndProvince(
	context.Context, db.Tx, uuid.UUID, string,
) (*shippingentity.ShippingCoverage, error) {
	return r.coverage, r.err
}

type tokenRateCityOverrideRepo struct {
	shippingrepo.CityOverrideRepository
	override *shippingentity.CityOverride
	err      error
}

func (r *tokenRateCityOverrideRepo) GetByCoverageAndCity(
	context.Context, db.Tx, uuid.UUID, string,
) (*shippingentity.CityOverride, error) {
	return r.override, r.err
}

type tokenRateAddressRepo struct {
	addressrepo.AddressRepository
	address *addressentity.Address
}

func (r *tokenRateAddressRepo) GetByID(
	context.Context, db.Tx, uuid.UUID,
) (*addressentity.Address, error) {
	return r.address, nil
}

func tokenRateCoverage(rate int64, available bool) *shippingentity.ShippingCoverage {
	return &shippingentity.ShippingCoverage{
		ID:           uuid.New(),
		ProvinceCode: "31",
		ProvinceName: "DKI Jakarta",
		ProvinceRate: money.New(rate),
		IsAvailable:  available,
	}
}

func tokenRateMoneyPtr(v int64) *money.Money {
	m := money.New(v)
	return &m
}

func tokenRateBoolPtr(v bool) *bool {
	return &v
}

func tokenRateService(
	coverage *shippingentity.ShippingCoverage,
	override *shippingentity.CityOverride,
) *PricingTokenService {
	return &PricingTokenService{
		coverageRepo:     &tokenRateCoverageRepo{coverage: coverage},
		cityOverrideRepo: &tokenRateCityOverrideRepo{override: override},
	}
}

func TestPricingPreview_CityWithoutOverride_InheritsProvinceRate(t *testing.T) {
	coverage := tokenRateCoverage(15_000, true)
	svc := tokenRateService(coverage, nil)

	rate, err := svc.getShippingCostAndETA(
		context.Background(), nil, uuid.New(), "31", "3172",
	)

	require.NoError(t, err)
	require.Equal(t, int64(15_000), rate.Int64())
}

func TestPricingPreview_CityOverride_ReplacesProvinceRate(t *testing.T) {
	coverage := tokenRateCoverage(15_000, true)
	override := &shippingentity.CityOverride{
		ID:                 uuid.New(),
		ShippingCoverageID: coverage.ID,
		CityCode:           "3171",
		Rate:               tokenRateMoneyPtr(17_500),
	}
	svc := tokenRateService(coverage, override)

	rate, err := svc.getShippingCostAndETA(
		context.Background(), nil, uuid.New(), "31", "3171",
	)

	require.NoError(t, err)
	require.Equal(t, int64(17_500), rate.Int64(),
		"preview must use the city override rate")
	require.NotEqual(t, int64(32_500), rate.Int64(),
		"preview must never sum the city override with the province rate")
}

func TestPricingPreview_ExcludedCity_Rejected(t *testing.T) {
	coverage := tokenRateCoverage(15_000, true)
	override := &shippingentity.CityOverride{
		ID:                 uuid.New(),
		ShippingCoverageID: coverage.ID,
		CityCode:           "3173",
		IsAvailable:        tokenRateBoolPtr(false),
	}
	svc := tokenRateService(coverage, override)

	_, err := svc.getShippingCostAndETA(
		context.Background(), nil, uuid.New(), "31", "3173",
	)

	require.Error(t, err)
	require.Contains(t, err.Error(), "shipping not available")
}

func TestPricingPreview_UnavailableProvince_Rejected(t *testing.T) {
	coverage := tokenRateCoverage(15_000, false)
	svc := tokenRateService(coverage, nil)

	_, err := svc.getShippingCostAndETA(
		context.Background(), nil, uuid.New(), "31", "",
	)

	require.Error(t, err)
	require.Contains(t, err.Error(), "shipping not available")
}

func TestPricingPreview_AddressLocation_CarriesCityCode(t *testing.T) {
	svc := &PricingTokenService{
		addressRepo: &tokenRateAddressRepo{
			address: &addressentity.Address{
				ProvinceID:   "31",
				ProvinceName: "DKI Jakarta",
				CityID:       "3171",
			},
		},
	}

	provinceCode, cityCode, provinceName, err := svc.getAddressLocation(
		context.Background(), nil, uuid.New(),
	)

	require.NoError(t, err)
	require.Equal(t, "31", provinceCode)
	require.Equal(t, "3171", cityCode)
	require.Equal(t, "DKI Jakarta", provinceName)
}
