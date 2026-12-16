package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/shipping/entity"
	"github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// DeliveryOption represents a delivery option available for a product to a specific location.
// This is a read-only DTO returned by CheckDeliveryAvailability.
type DeliveryOption struct {
	// ShippingSetupID identifies the seller's shipping option
	ShippingSetupID uuid.UUID

	// Name is the display name of the shipping option
	Name string

	// TransportType is the general transport category (train, bus, travel, plane, custom)
	TransportType entity.TransportType

	// Rate is the final shipping rate for this location (province rate or city override)
	Rate int64

	// IsAvailable indicates whether delivery is available to the specified location
	IsAvailable bool
}

// CheckDeliveryAvailabilityInput contains the parameters for checking delivery availability.
type CheckDeliveryAvailabilityInput struct {
	// ProductID is the physical product to check shipping options for
	ProductID uuid.UUID

	// ProvinceCode is the 2-digit BPS province code (e.g., "31" for DKI Jakarta)
	ProvinceCode string

	// CityCode is the optional 4-digit BPS city code (e.g., "3171" for Jakarta Selatan)
	// If empty, only province-level coverage is checked
	CityCode string
}

// ShippingService provides delivery availability checking functionality.
// This is a read-only service - no mutations are performed.
type ShippingService struct {
	shippingSetupRepo   repository.ShippingSetupRepository
	coverageRepo        repository.ShippingCoverageRepository
	cityOverrideRepo    repository.CityOverrideRepository
	productShippingRepo repository.ProductShippingSetupRepository
}

// NewShippingService creates a new ShippingService with the provided repositories.
func NewShippingService(
	shippingSetupRepo repository.ShippingSetupRepository,
	coverageRepo repository.ShippingCoverageRepository,
	cityOverrideRepo repository.CityOverrideRepository,
	productShippingRepo repository.ProductShippingSetupRepository,
) *ShippingService {
	return &ShippingService{
		shippingSetupRepo:   shippingSetupRepo,
		coverageRepo:        coverageRepo,
		cityOverrideRepo:    cityOverrideRepo,
		productShippingRepo: productShippingRepo,
	}
}

// CheckDeliveryAvailability checks which delivery options are available for a product to a specific location.
//
// Query Flow (Single-Rate Model):
//  1. Load all shipping options linked to the product via product_shipping_options
//  2. For each shipping option:
//     a. Find shipping_coverage by provinceCode
//     b. Skip if no coverage exists or is_available = false
//     c. Use coverage.province_rate as base rate
//     d. If cityCode is provided:
//     - Check for city_override
//     - If override.rate exists: use override rate instead of province_rate
//     - If override.is_available exists: use override availability
//     e. Build DeliveryOption with final rate
//  3. Return slice of DeliveryOption (empty if no options available)
//
// SAVING AN OPTION MAKES IT AVAILABLE. Shipping options no longer carry a
// seller-facing active/inactive toggle; the legacy `is_active` column is not
// a gate here. A product chooses its own subset at creation time, and buyers
// see exactly that subset wherever coverage exists.
//
// This is a read-only operation - no mutations occur, no DB locks are used.
func (s *ShippingService) CheckDeliveryAvailability(
	ctx context.Context,
	tx db.Tx,
	input CheckDeliveryAvailabilityInput,
) ([]DeliveryOption, error) {
	// Step 1: Load shipping options linked to this product
	shippingSetups, err := s.productShippingRepo.GetByProduct(ctx, tx, input.ProductID)
	if err != nil {
		return nil, err
	}

	// If no shipping options linked to product, return empty slice (not an error)
	if len(shippingSetups) == 0 {
		return []DeliveryOption{}, nil
	}

	var results []DeliveryOption

	// Step 2: For each shipping option, check coverage and build delivery option
	for _, opt := range shippingSetups {
		// 2a. Find coverage by province
		coverage, err := s.coverageRepo.GetByOptionAndProvince(ctx, tx, opt.ID, input.ProvinceCode)
		if err != nil {
			if errors.Is(err, repository.ErrCoverageNotFound) {
				// The option does not serve this province — skip it.
				continue
			}
			// A real database failure must never masquerade as "outside
			// coverage"; that would show the buyer a false quote CTA.
			return nil, fmt.Errorf("failed to resolve coverage for option %s: %w", opt.ID, err)
		}

		// 2c-2e. Resolve the effective rate/availability for this location.
		// City override REPLACES the province default; an absent override
		// inherits it; an unavailable city stays unavailable.
		rate, isAvailable, err := ResolveEffectiveRate(ctx, tx, s.cityOverrideRepo, coverage, input.CityCode)
		if err != nil {
			return nil, err
		}

		// 2f. Skip unavailable locations (province or city).
		if !isAvailable {
			continue
		}

		// 2g. Build delivery option
		results = append(results, DeliveryOption{
			ShippingSetupID: opt.ID,
			Name:            opt.Name,
			TransportType:   opt.TransportType,
			Rate:            rate.Int64(),
			IsAvailable:     true,
		})
	}

	// Step 3: Return results (empty slice if no options available)
	return results, nil
}

// CheckDeliveryAvailabilityForProduct is a convenience wrapper that checks delivery availability
// for a product.
func (s *ShippingService) CheckDeliveryAvailabilityForProduct(
	ctx context.Context,
	tx db.Tx,
	productID uuid.UUID,
	provinceCode string,
	cityCode string,
) ([]DeliveryOption, error) {
	return s.CheckDeliveryAvailability(ctx, tx, CheckDeliveryAvailabilityInput{
		ProductID:    productID,
		ProvinceCode: provinceCode,
		CityCode:     cityCode,
	})
}

// HasAnyShippingSetupsForProduct reports whether a product has at least one
// shipping option linked. The buyer-facing HTTP handler uses this to expose
// `product_configured` so the UI can distinguish "no product shipping link
// exists yet" from "the buyer's address is outside coverage".
func (s *ShippingService) HasAnyShippingSetupsForProduct(
	ctx context.Context,
	tx db.Tx,
	productID uuid.UUID,
) (bool, error) {
	count, err := s.productShippingRepo.CountByProduct(ctx, tx, productID)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// ResolveEffectiveRate is the ONE authority for the city-over-province shipping
// rule. It is shared by delivery checks (/shipping/check), pricing preview, and
// order creation so the rate shown to the buyer and the rate stored on the
// order can never diverge.
//
// Precedence:
//  1. An explicit city override rate REPLACES the province rate (never adds).
//  2. A city with no override inherits the province rate.
//  3. Province availability is a HARD GATE. Within a served province, an
//     explicit city availability replaces the province default; otherwise the
//     province default applies.
//
// A nil city override repository is a wiring error whenever a city code is
// supplied; it is never silently treated as "inherit".
func ResolveEffectiveRate(
	ctx context.Context,
	tx db.Tx,
	cityOverrideRepo repository.CityOverrideRepository,
	coverage *entity.ShippingCoverage,
	cityCode string,
) (money.Money, bool, error) {
	if coverage == nil {
		return money.Zero(), false, fmt.Errorf("shipping coverage is nil")
	}
	// Province availability is a hard gate: a city row can refine a SERVED
	// province, but it can never re-enable a province the seller turned off.
	if !coverage.IsAvailable {
		return coverage.ProvinceRate, false, nil
	}
	if cityCode == "" {
		return coverage.ProvinceRate, true, nil
	}
	if cityOverrideRepo == nil {
		return money.Zero(), false, fmt.Errorf("city override repository is not configured")
	}

	override, err := cityOverrideRepo.GetByCoverageAndCity(ctx, tx, coverage.ID, cityCode)
	if err != nil {
		return money.Zero(), false, fmt.Errorf("failed to resolve city override for %s: %w", cityCode, err)
	}
	if override == nil {
		return coverage.ProvinceRate, coverage.IsAvailable, nil
	}

	return override.GetEffectiveRate(coverage.ProvinceRate),
		override.GetEffectiveAvailability(coverage.IsAvailable),
		nil
}
