package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/shipping/entity"
	"github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// ============================================================================
// CITY-OVER-PROVINCE RATE AUTHORITY
//
// These tests lock the single resolver used by /shipping/check, pricing
// preview, and order creation. A city override REPLACES the province rate;
// it is never added. A city without an override inherits the province rate.
// An excluded city is unavailable even when the province is served.
// ============================================================================

type rateCoverageRepo struct {
	repository.ShippingCoverageRepository
	coverage *entity.ShippingCoverage
	err      error
}

func (r *rateCoverageRepo) GetByOptionAndProvince(
	context.Context, db.Tx, uuid.UUID, string,
) (*entity.ShippingCoverage, error) {
	return r.coverage, r.err
}

type rateCityOverrideRepo struct {
	repository.CityOverrideRepository
	override *entity.CityOverride
	err      error
}

func (r *rateCityOverrideRepo) GetByCoverageAndCity(
	context.Context, db.Tx, uuid.UUID, string,
) (*entity.CityOverride, error) {
	return r.override, r.err
}

type rateProductShippingRepo struct {
	repository.ProductShippingSetupRepository
	options []*entity.ShippingSetup
}

func (r *rateProductShippingRepo) GetByProduct(
	context.Context, db.Tx, uuid.UUID,
) ([]*entity.ShippingSetup, error) {
	return r.options, nil
}

func shippingRateCoverage(rate int64, available bool) *entity.ShippingCoverage {
	return &entity.ShippingCoverage{
		ID:           uuid.New(),
		ProvinceCode: "31",
		ProvinceName: "DKI Jakarta",
		ProvinceRate: money.New(rate),
		IsAvailable:  available,
	}
}

func shippingRateMoney(v int64) *money.Money {
	m := money.New(v)
	return &m
}

func shippingRateBool(v bool) *bool {
	return &v
}

func TestShippingRate_CityWithoutOverride_InheritsProvinceRate(t *testing.T) {
	coverage := shippingRateCoverage(15_000, true)

	rate, available, err := ResolveEffectiveRate(
		context.Background(), nil, &rateCityOverrideRepo{override: nil}, coverage, "3172",
	)

	require.NoError(t, err)
	require.Equal(t, int64(15_000), rate.Int64())
	require.True(t, available)
}

func TestShippingRate_CityOverride_ReplacesProvinceRate(t *testing.T) {
	coverage := shippingRateCoverage(15_000, true)
	override := &entity.CityOverride{
		ID:                 uuid.New(),
		ShippingCoverageID: coverage.ID,
		CityCode:           "3171",
		Rate:               shippingRateMoney(17_500),
	}

	rate, available, err := ResolveEffectiveRate(
		context.Background(), nil, &rateCityOverrideRepo{override: override}, coverage, "3171",
	)

	require.NoError(t, err)
	require.Equal(t, int64(17_500), rate.Int64(),
		"city override must REPLACE the province rate")
	require.NotEqual(t, int64(32_500), rate.Int64(),
		"city override must never be added to the province rate")
	require.True(t, available)
}

func TestShippingRate_ExcludedCity_IsUnavailable(t *testing.T) {
	coverage := shippingRateCoverage(15_000, true)
	override := &entity.CityOverride{
		ID:          uuid.New(),
		CityCode:    "3173",
		Rate:        nil, // inherit rate, but availability is overridden
		IsAvailable: shippingRateBool(false),
	}

	rate, available, err := ResolveEffectiveRate(
		context.Background(), nil, &rateCityOverrideRepo{override: override}, coverage, "3173",
	)

	require.NoError(t, err)
	require.Equal(t, int64(15_000), rate.Int64(),
		"an excluded city with no rate override still inherits the province rate")
	require.False(t, available,
		"an explicitly excluded city must never be available")
}

func TestShippingRate_UnavailableProvince_IsUnavailable(t *testing.T) {
	coverage := shippingRateCoverage(15_000, false)

	rate, available, err := ResolveEffectiveRate(
		context.Background(), nil, &rateCityOverrideRepo{}, coverage, "",
	)

	require.NoError(t, err)
	require.Equal(t, int64(15_000), rate.Int64())
	require.False(t, available)
}

func TestShippingRate_UnavailableProvince_CannotBeReenabledByCityOverride(t *testing.T) {
	coverage := shippingRateCoverage(15_000, false)
	override := &entity.CityOverride{
		ID:                 uuid.New(),
		ShippingCoverageID: coverage.ID,
		CityCode:           "3171",
		Rate:               shippingRateMoney(17_500),
		IsAvailable:        shippingRateBool(true),
	}

	rate, available, err := ResolveEffectiveRate(
		context.Background(), nil, &rateCityOverrideRepo{override: override}, coverage, "3171",
	)

	require.NoError(t, err)
	require.Equal(t, int64(15_000), rate.Int64())
	require.False(t, available,
		"province unavailability is a hard gate; a city row cannot re-enable it")
}

func TestShippingRate_ResolverRepositoryError_IsNotSwallowed(t *testing.T) {
	coverage := shippingRateCoverage(15_000, true)
	repo := &rateCityOverrideRepo{err: context.Canceled}

	_, _, err := ResolveEffectiveRate(
		context.Background(), nil, repo, coverage, "3171",
	)

	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to resolve city override")
}

func TestShippingRate_CheckDelivery_PropagatesCoverageReadError(t *testing.T) {
	option := &entity.ShippingSetup{ID: uuid.New(), Name: "Bus Kencana"}
	service := NewShippingService(
		nil,
		&rateCoverageRepo{err: errors.New("db unavailable")},
		&rateCityOverrideRepo{},
		&rateProductShippingRepo{options: []*entity.ShippingSetup{option}},
	)

	_, err := service.CheckDeliveryAvailability(
		context.Background(), nil,
		CheckDeliveryAvailabilityInput{
			ProductID:    uuid.New(),
			ProvinceCode: "31",
			CityCode:     "3171",
		},
	)
	require.Error(t, err)
	require.Contains(t, err.Error(), "db unavailable")
}

func TestShippingRate_CheckDelivery_UsesCityOverride(t *testing.T) {
	option := &entity.ShippingSetup{ID: uuid.New(), Name: "Bus Kencana", IsActive: true}
	coverage := shippingRateCoverage(15_000, true)
	coverage.ShippingSetupID = option.ID
	override := &entity.CityOverride{
		ID:                 uuid.New(),
		ShippingCoverageID: coverage.ID,
		CityCode:           "3171",
		Rate:               shippingRateMoney(17_500),
	}

	service := NewShippingService(
		nil,
		&rateCoverageRepo{coverage: coverage},
		&rateCityOverrideRepo{override: override},
		&rateProductShippingRepo{options: []*entity.ShippingSetup{option}},
	)

	options, err := service.CheckDeliveryAvailability(
		context.Background(), nil,
		CheckDeliveryAvailabilityInput{
			ProductID:    uuid.New(),
			ProvinceCode: "31",
			CityCode:     "3171",
		},
	)

	require.NoError(t, err)
	require.Len(t, options, 1)
	require.Equal(t, int64(17_500), options[0].Rate)
}

func TestShippingRate_CheckDelivery_LegacyInactiveOption_RemainsDeliverable(t *testing.T) {
	// The seller-facing activate/deactivate toggle was removed. An option
	// saved before that change may still carry is_active=false in the legacy
	// column, but saving an option must make it available: the column is not
	// a delivery gate anymore.
	option := &entity.ShippingSetup{ID: uuid.New(), Name: "Bus Kencana", IsActive: false}
	coverage := shippingRateCoverage(15_000, true)
	coverage.ShippingSetupID = option.ID

	service := NewShippingService(
		nil,
		&rateCoverageRepo{coverage: coverage},
		&rateCityOverrideRepo{},
		&rateProductShippingRepo{options: []*entity.ShippingSetup{option}},
	)

	options, err := service.CheckDeliveryAvailability(
		context.Background(), nil,
		CheckDeliveryAvailabilityInput{
			ProductID:    uuid.New(),
			ProvinceCode: "31",
			CityCode:     "3172",
		},
	)

	require.NoError(t, err)
	require.Len(t, options, 1,
		"a saved option must stay deliverable regardless of the legacy is_active column")
	require.Equal(t, int64(15_000), options[0].Rate)
}

func TestShippingRate_CheckDelivery_ExcludedCity_NoOption(t *testing.T) {
	option := &entity.ShippingSetup{ID: uuid.New(), Name: "Bus Kencana", IsActive: true}
	coverage := shippingRateCoverage(15_000, true)
	coverage.ShippingSetupID = option.ID
	override := &entity.CityOverride{
		ID:                 uuid.New(),
		ShippingCoverageID: coverage.ID,
		CityCode:           "3173",
		IsAvailable:        shippingRateBool(false),
	}

	service := NewShippingService(
		nil,
		&rateCoverageRepo{coverage: coverage},
		&rateCityOverrideRepo{override: override},
		&rateProductShippingRepo{options: []*entity.ShippingSetup{option}},
	)

	options, err := service.CheckDeliveryAvailability(
		context.Background(), nil,
		CheckDeliveryAvailabilityInput{
			ProductID:    uuid.New(),
			ProvinceCode: "31",
			CityCode:     "3173",
		},
	)

	require.NoError(t, err)
	require.Empty(t, options,
		"an excluded city must never produce a delivery option")
}
