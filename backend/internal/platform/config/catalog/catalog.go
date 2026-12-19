// Package catalog is the single Platform-owned registry of configuration keys
// and feature flags backed by platform_configs.
//
// Ownership:
//   - Platform Config owns the key names, value types, validators, update
//     authority, editability, and public feature-flag visibility.
//   - Consumers read configuration only through the typed Platform Config
//     contracts (ConfigService getters or featureflag evaluator), never through
//     direct SQL over platform_configs.
//
// OQ-P1A-13 remains OPEN/TEKNIS: the public feature-flag allowlist policy is
// not expanded here. The only public flag below is the existing
// promotion_delivery_enabled key; adding public flags requires that decision.
package catalog

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/shopspring/decimal"
)

// Platform config keys. Keep this list aligned with backend/migrations seed
// data and the Platform Config key registry below.
const (
	KeyForSaleCommissionPercent  = "for_sale_commission_percent"
	KeyAuctionCommissionPercent  = "auction_commission_percent"
	KeySellerWithdrawalFeeRupiah = "seller_withdrawal_fee_rupiah"
	KeyPromotionCPM              = "promotion_cpm"
	KeyPromotionMinDailyBudget   = "promotion_min_daily_budget"
	KeyPromotionDeliveryEnabled  = "promotion_delivery_enabled"
	KeyTermsActiveVersion        = "terms_active_version"

	// Declared legacy keys. They remain non-editable until explicitly promoted
	// by an Owner decision; the keys stay registered so admin reads/denials are
	// explicit instead of falling through to an unvalidated path.
	KeyMinWithdrawal       = "min_withdrawal"
	KeyMaxWithdrawal       = "max_withdrawal"
	KeyWithdrawalThreshold = "withdrawal_threshold"
)

// ValueType is the canonical storage type of a platform config key.
type ValueType string

const (
	ValueTypeNumeric ValueType = "numeric"
	ValueTypeText    ValueType = "text"
)

// Authority identifies which admin capability may mutate a config key.
type Authority string

const (
	AuthorityGeneral   Authority = "general"
	AuthorityFinancial Authority = "financial"
)

// Definition describes one registered Platform config key.
type Definition struct {
	Key               string
	Type              ValueType
	Authority         Authority
	Editable          bool
	FeatureFlag       bool
	PublicFeatureFlag bool
	ValidateValue     func(raw string) error
	ParseFeatureFlag  func(raw string) (bool, error)
}

var keyNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// ValidateKeyName enforces the canonical config/feature-flag key shape. Empty,
// uppercase, whitespace, punctuation, or overly long names are rejected.
func ValidateKeyName(name string) error {
	if strings.TrimSpace(name) == "" || name != strings.TrimSpace(name) {
		return fmt.Errorf("invalid config key name %q", name)
	}
	if !keyNamePattern.MatchString(name) {
		return fmt.Errorf("invalid config key name %q", name)
	}
	return nil
}

// validatePercent accepts decimals in [0, 100].
func validatePercent(v decimal.Decimal) error {
	if v.IsNegative() || v.GreaterThan(decimal.NewFromInt(100)) {
		return fmt.Errorf("value must be between 0 and 100")
	}
	return nil
}

// validatePositiveInt accepts whole numbers > 0.
func validatePositiveInt(v decimal.Decimal) error {
	if !v.IsPositive() || !v.Equal(v.Floor()) {
		return fmt.Errorf("value must be a positive integer")
	}
	return nil
}

// validateNonNegativeInt accepts whole numbers >= 0 (Rp0 allowed).
func validateNonNegativeInt(v decimal.Decimal) error {
	if v.IsNegative() || !v.Equal(v.Floor()) {
		return fmt.Errorf("value must be a non-negative integer")
	}
	return nil
}

func validateNumericRaw(key string, raw string, validate func(decimal.Decimal) error) error {
	if raw == "" {
		return fmt.Errorf("value must not be empty")
	}
	d, err := decimal.NewFromString(raw)
	if err != nil {
		return fmt.Errorf("value must be a valid number")
	}
	return validate(d)
}

func validatePercentRaw(raw string) error {
	return validateNumericRaw(KeyForSaleCommissionPercent, raw, validatePercent)
}

func validateNonNegativeIntRaw(raw string) error {
	return validateNumericRaw(KeySellerWithdrawalFeeRupiah, raw, validateNonNegativeInt)
}

func validatePositiveIntRaw(key string) func(string) error {
	return func(raw string) error {
		return validateNumericRaw(key, raw, validatePositiveInt)
	}
}

// parsePromotionDeliveryMode is the ONE canonical interpretation of the
// promotion_delivery_enabled value. Only the exact canonical text values
// "enabled"/"disabled" are accepted; validation and evaluation both use it.
func parsePromotionDeliveryMode(raw string) (bool, error) {
	switch raw {
	case "enabled":
		return true, nil
	case "disabled":
		return false, nil
	default:
		return false, fmt.Errorf("value must be one of: enabled, disabled")
	}
}

func validatePromotionDeliveryMode(raw string) error {
	_, err := parsePromotionDeliveryMode(raw)
	return err
}

var definitions = map[string]Definition{
	KeyForSaleCommissionPercent: {
		Key:           KeyForSaleCommissionPercent,
		Type:          ValueTypeNumeric,
		Authority:     AuthorityFinancial,
		Editable:      true,
		ValidateValue: validatePercentRaw,
	},
	KeyAuctionCommissionPercent: {
		Key:           KeyAuctionCommissionPercent,
		Type:          ValueTypeNumeric,
		Authority:     AuthorityFinancial,
		Editable:      true,
		ValidateValue: validatePercentRaw,
	},
	KeySellerWithdrawalFeeRupiah: {
		Key:           KeySellerWithdrawalFeeRupiah,
		Type:          ValueTypeNumeric,
		Authority:     AuthorityFinancial,
		Editable:      true,
		ValidateValue: validateNonNegativeIntRaw,
	},
	KeyPromotionCPM: {
		Key:           KeyPromotionCPM,
		Type:          ValueTypeNumeric,
		Authority:     AuthorityFinancial,
		Editable:      true,
		ValidateValue: validatePositiveIntRaw(KeyPromotionCPM),
	},
	KeyPromotionMinDailyBudget: {
		Key:           KeyPromotionMinDailyBudget,
		Type:          ValueTypeNumeric,
		Authority:     AuthorityFinancial,
		Editable:      true,
		ValidateValue: validatePositiveIntRaw(KeyPromotionMinDailyBudget),
	},
	KeyPromotionDeliveryEnabled: {
		Key:               KeyPromotionDeliveryEnabled,
		Type:              ValueTypeText,
		Authority:         AuthorityGeneral,
		Editable:          true,
		FeatureFlag:       true,
		PublicFeatureFlag: true,
		ValidateValue:     validatePromotionDeliveryMode,
		ParseFeatureFlag:  parsePromotionDeliveryMode,
	},
	KeyTermsActiveVersion: {
		Key:       KeyTermsActiveVersion,
		Type:      ValueTypeText,
		Authority: AuthorityGeneral,
		// Active terms publication is not an admin config PUT surface today.
		Editable: false,
	},
	KeyMinWithdrawal: {
		Key:       KeyMinWithdrawal,
		Type:      ValueTypeNumeric,
		Authority: AuthorityFinancial,
		Editable:  false,
	},
	KeyMaxWithdrawal: {
		Key:       KeyMaxWithdrawal,
		Type:      ValueTypeNumeric,
		Authority: AuthorityFinancial,
		Editable:  false,
	},
	KeyWithdrawalThreshold: {
		Key:       KeyWithdrawalThreshold,
		Type:      ValueTypeNumeric,
		Authority: AuthorityFinancial,
		Editable:  false,
	},
}

// Lookup returns the registered definition for a key. Unknown keys are not
// resolved by prefix/type guessing.
func Lookup(key string) (Definition, bool) {
	if err := ValidateKeyName(key); err != nil {
		return Definition{}, false
	}
	d, ok := definitions[key]
	return d, ok
}

// All returns a copy of every registered definition for conformance tests and
// diagnostics.
func All() []Definition {
	out := make([]Definition, 0, len(definitions))
	for _, d := range definitions {
		out = append(out, d)
	}
	return out
}

// FeatureFlagDefinition returns the registered definition only when name is a
// valid feature flag key (not merely a normal config key).
func FeatureFlagDefinition(name string) (Definition, bool) {
	d, ok := Lookup(name)
	if !ok || !d.FeatureFlag {
		return Definition{}, false
	}
	return d, true
}

// IsPublicFeatureFlag reports whether name is a registered feature flag that
// may be projected through the client feature-flag surface.
func IsPublicFeatureFlag(name string) bool {
	d, ok := FeatureFlagDefinition(name)
	return ok && d.PublicFeatureFlag
}

// ValidateValue enforces the registered key/value contract before any config
// write. Unregistered, non-editable, wrong-type, empty, and out-of-range
// values are all rejected.
func ValidateValue(key, raw string) error {
	if err := ValidateKeyName(key); err != nil {
		return err
	}
	d, ok := definitions[key]
	if !ok {
		return fmt.Errorf("config key %q is not registered", key)
	}
	if !d.Editable {
		return fmt.Errorf("config key %q is not currently editable (no active runtime consumer)", key)
	}
	if d.ValidateValue == nil {
		return fmt.Errorf("config key %q has no value validator", key)
	}
	return d.ValidateValue(raw)
}

// ParseFeatureFlagValue evaluates the registered flag value with the same
// canonical semantics used for config mutation validation.
func ParseFeatureFlagValue(name, raw string) (bool, error) {
	d, ok := FeatureFlagDefinition(name)
	if !ok {
		return false, fmt.Errorf("feature flag %q is not registered", name)
	}
	if d.ParseFeatureFlag == nil {
		return false, fmt.Errorf("feature flag %q has no evaluator", name)
	}
	enabled, err := d.ParseFeatureFlag(raw)
	if err != nil {
		return false, fmt.Errorf("feature flag %q: %w", name, err)
	}
	return enabled, nil
}

// ErrUnknownKey is returned by helpers that require a registered key.
var ErrUnknownKey = errors.New("unknown platform config key")
