package application

import (
	"context"
	"fmt"
	"math"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/config/entity"
	"github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/shopspring/decimal"
)

// ConfigService provides strongly-typed getters for platform configuration.
// Values are read at domain entity creation time and snapshotted.
// This ensures historical transactions are not affected by config changes.
type ConfigService struct {
	repo repository.Repository
}

// NewConfigService creates a new ConfigService.
func NewConfigService(repo repository.Repository) *ConfigService {
	return &ConfigService{
		repo: repo,
	}
}

// Config keys - centralized to avoid typos
const (
	KeyForSaleCommissionPercent = "for_sale_commission_percent"
	KeyAuctionCommissionPercent = "auction_commission_percent"

	// KeySellerWithdrawalFeeRupiah is the canonical admin-configurable seller
	// withdrawal fee, in Rupiah. Owner decision: default Rp5,000 baseline,
	// Rp0 allowed, no hardcoded runtime authority.
	KeySellerWithdrawalFeeRupiah = "seller_withdrawal_fee_rupiah"

	// Promotion config keys (PROMOTION_FINANCIAL_FOUNDATION, migration 000064).
	// Delivery is DISABLED by default: these values are inert until a later
	// phase enables promotion delivery.
	KeyPromotionCPM             = "promotion_cpm"
	KeyPromotionMinDailyBudget  = "promotion_min_daily_budget"
	KeyPromotionDeliveryEnabled = "promotion_delivery_enabled"
)

// ============================================================================
// ORDER COMMISSION GETTERS
// ============================================================================

// GetForSaleCommission returns the commission percentage for for-sale orders.
// Panics if config is missing or has wrong type - fail fast for misconfiguration.
func (s *ConfigService) GetForSaleCommission(ctx context.Context, tx db.Tx) decimal.Decimal {
	return s.getNumericPercent(ctx, tx, KeyForSaleCommissionPercent)
}

// GetAuctionCommission returns the commission percentage for auction orders.
// Panics if config is missing or has wrong type - fail fast for misconfiguration.
func (s *ConfigService) GetAuctionCommission(ctx context.Context, tx db.Tx) decimal.Decimal {
	return s.getNumericPercent(ctx, tx, KeyAuctionCommissionPercent)
}

// GetOrderForSaleCommission is an alias for GetForSaleCommission for order creation context.
// Panics if config is missing or has wrong type - fail fast for misconfiguration.
func (s *ConfigService) GetOrderForSaleCommission(ctx context.Context, tx db.Tx) decimal.Decimal {
	return s.GetForSaleCommission(ctx, tx)
}

// GetOrderAuctionCommission is an alias for GetAuctionCommission for order creation context.
// Panics if config is missing or has wrong type - fail fast for misconfiguration.
func (s *ConfigService) GetOrderAuctionCommission(ctx context.Context, tx db.Tx) decimal.Decimal {
	return s.GetAuctionCommission(ctx, tx)
}

// ============================================================================
// SELLER WITHDRAWAL FEE GETTER
// ============================================================================

// GetSellerWithdrawalFee returns the canonical configured seller withdrawal
// fee (Rupiah) inside an existing transaction. The fee is snapshotted at
// withdrawal request time and deducted from the requested amount at final
// settlement (net_payout = amount - fee).
// Rp0 is valid (free withdrawal). Negative values are invalid and panic
// (fail-fast, canonical codebase behavior).
func (s *ConfigService) GetSellerWithdrawalFee(ctx context.Context, tx db.Tx) int64 {
	value := s.getNumeric(ctx, tx, KeySellerWithdrawalFeeRupiah)
	if value.IsNegative() {
		panic(fmt.Sprintf("platform config invalid withdrawal fee for %s: %s (must be >= 0)", KeySellerWithdrawalFeeRupiah, value.String()))
	}
	return value.IntPart()
}

// ============================================================================
// PROMOTION CONFIG GETTERS
// ============================================================================

// GetPromotionCPM returns the promotion CPM as a positive whole-Rupiah price
// per 1000 Qualified Impressions. Consumption uses the canonical cumulative
// integer arithmetic in finance.PromotionCumulativeSpend / PromotionCharge, so
// a CPM that does not divide evenly into 1000 never drifts.
//
// Unlike the legacy fail-fast fee getters, this getter returns a controlled
// error (never panics) when the config is missing, mistyped, non-positive,
// fractional, or out of int64 range, so Create/PreviewFunding can reject the
// operation instead of crashing the process.
func (s *ConfigService) GetPromotionCPM(ctx context.Context, tx db.Tx) (int64, error) {
	value, err := s.getNumericResult(ctx, tx, KeyPromotionCPM)
	if err != nil {
		return 0, err
	}
	return positiveWholeRupiah(KeyPromotionCPM, value)
}

// GetPromotionMinDailyBudget returns the minimum daily budget (Rupiah) a seller
// promotion must carry as a positive whole integer. It returns a controlled
// error (never panics) for the same failure modes as GetPromotionCPM.
func (s *ConfigService) GetPromotionMinDailyBudget(ctx context.Context, tx db.Tx) (int64, error) {
	value, err := s.getNumericResult(ctx, tx, KeyPromotionMinDailyBudget)
	if err != nil {
		return 0, err
	}
	return positiveWholeRupiah(KeyPromotionMinDailyBudget, value)
}

// positiveWholeRupiah enforces the canonical "positive whole Rupiah" invariant
// shared by promotion pricing and minimum-budget config without panicking.
func positiveWholeRupiah(key string, value decimal.Decimal) (int64, error) {
	if !value.IsPositive() || !value.Equal(value.Floor()) {
		return 0, fmt.Errorf("platform config %s must be a positive whole Rupiah integer (got %s)", key, value.String())
	}
	if value.GreaterThan(decimal.NewFromInt(math.MaxInt64)) {
		return 0, fmt.Errorf("platform config %s is out of int64 range (got %s)", key, value.String())
	}
	return value.IntPart(), nil
}

// IsPromotionDeliveryEnabled reports whether platform promotion delivery is
// enabled. Promotion delivery is DISABLED by default (migration 000064 seeds
// value_text = 'disabled'); the flag gates delivery workers, never financial
// accounting.
//
// It returns a controlled error (never panics) when the config is missing or
// mistyped, so Create/selection/RecordQualifiedView can fail closed.
func (s *ConfigService) IsPromotionDeliveryEnabled(ctx context.Context, tx db.Tx) (bool, error) {
	return s.IsPromotionDeliveryEnabledResult(ctx, tx)
}

func (s *ConfigService) IsPromotionDeliveryEnabledResult(ctx context.Context, tx db.Tx) (bool, error) {
	config, err := s.repo.Get(ctx, tx, KeyPromotionDeliveryEnabled)
	if err != nil {
		return false, fmt.Errorf("platform config %s: %w", KeyPromotionDeliveryEnabled, err)
	}
	value, err := config.TextValue()
	if err != nil {
		return false, fmt.Errorf("platform config %s: %w", KeyPromotionDeliveryEnabled, err)
	}
	switch value {
	case "enabled":
		return true, nil
	case "disabled":
		return false, nil
	default:
		return false, fmt.Errorf("platform config %s has invalid value %q (must be enabled or disabled)", KeyPromotionDeliveryEnabled, value)
	}
}

// ============================================================================
// GENERIC GETTERS
// ============================================================================

// getNumeric retrieves a numeric config value, panicking on error.
// This fail-fast approach ensures configuration errors are caught early.
func (s *ConfigService) getNumeric(ctx context.Context, tx db.Tx, key string) decimal.Decimal {
	config, err := s.repo.Get(ctx, tx, key)
	if err != nil {
		if _, ok := err.(*entity.ConfigNotFoundError); ok {
			panic(fmt.Sprintf("platform config missing: %s", key))
		}
		panic(fmt.Sprintf("platform config error for %s: %v", key, err))
	}

	value, err := config.NumericValue()
	if err != nil {
		panic(fmt.Sprintf("platform config type error for %s: %v", key, err))
	}

	return value
}

// getNumericResult retrieves a numeric config value without panicking. It is
// used by config getters on request paths where a misconfiguration must become
// a controlled error (never a process crash).
func (s *ConfigService) getNumericResult(ctx context.Context, tx db.Tx, key string) (decimal.Decimal, error) {
	config, err := s.repo.Get(ctx, tx, key)
	if err != nil {
		return decimal.Zero, fmt.Errorf("platform config %s: %w", key, err)
	}
	value, err := config.NumericValue()
	if err != nil {
		return decimal.Zero, fmt.Errorf("platform config %s: %w", key, err)
	}
	return value, nil
}

// getText retrieves a text config value, panicking on error (fail fast).
func (s *ConfigService) getText(ctx context.Context, tx db.Tx, key string) string {
	config, err := s.repo.Get(ctx, tx, key)
	if err != nil {
		if _, ok := err.(*entity.ConfigNotFoundError); ok {
			panic(fmt.Sprintf("platform config missing: %s", key))
		}
		panic(fmt.Sprintf("platform config error for %s: %v", key, err))
	}
	value, err := config.TextValue()
	if err != nil {
		panic(fmt.Sprintf("platform config type error for %s: %v", key, err))
	}
	return value
}

// getNumericPercent retrieves a percentage config value (0-100 scale).
// Panics if the value is invalid (e.g., negative, > 100).
func (s *ConfigService) getNumericPercent(ctx context.Context, tx db.Tx, key string) decimal.Decimal {
	value := s.getNumeric(ctx, tx, key)

	// Validate percentage range
	if value.IsNegative() || value.GreaterThan(decimal.NewFromInt(100)) {
		panic(fmt.Sprintf("platform config invalid percentage for %s: %s (must be 0-100)", key, value.String()))
	}

	return value
}

// ============================================================================
// RAW CONFIG ACCESS (for admin use)
// ============================================================================

// GetAllConfigs retrieves all platform configs.
// MANAGEMENT PRE-FIX M1: Added to support listing all configs in admin view.
// Authorization should be enforced at the handler layer.
func (s *ConfigService) GetAllConfigs(ctx context.Context, tx db.Tx) ([]*entity.Config, error) {
	return s.repo.GetAll(ctx, tx)
}

// GetConfig retrieves the raw config entity by key.
// Returns ConfigNotFoundError if key does not exist.
func (s *ConfigService) GetConfig(ctx context.Context, tx db.Tx, key string) (*entity.Config, error) {
	return s.repo.Get(ctx, tx, key)
}

// SetConfigNumeric sets a numeric config value.
// For admin use only - authorization should be enforced at the handler layer.
func (s *ConfigService) SetConfigNumeric(ctx context.Context, tx db.Tx, key string, value decimal.Decimal, updatedBy string) error {
	updatedByUUID, err := parseUUID(updatedBy)
	if err != nil {
		return fmt.Errorf("invalid updated_by UUID: %w", err)
	}
	return s.repo.SetNumeric(ctx, tx, key, value, updatedByUUID)
}

// SetConfigText sets a text config value.
// For admin use only - authorization should be enforced at the handler layer.
func (s *ConfigService) SetConfigText(ctx context.Context, tx db.Tx, key string, value string, updatedBy string) error {
	updatedByUUID, err := parseUUID(updatedBy)
	if err != nil {
		return fmt.Errorf("invalid updated_by UUID: %w", err)
	}
	return s.repo.SetText(ctx, tx, key, value, updatedByUUID)
}

// parseUUID is a helper to parse UUID from string.
func parseUUID(s string) (uuid.UUID, error) {
	return uuid.Parse(s)
}
