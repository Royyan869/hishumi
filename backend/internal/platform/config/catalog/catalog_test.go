package catalog_test

import (
	"testing"

	"github.com/hishumi/backend/internal/platform/config/catalog"
	"github.com/stretchr/testify/require"
)

func TestKeyRegistry_Conformance(t *testing.T) {
	defs := catalog.All()
	require.NotEmpty(t, defs)
	seen := make(map[string]struct{}, len(defs))
	var public []string
	for _, def := range defs {
		_, dup := seen[def.Key]
		require.False(t, dup, "duplicate key %q", def.Key)
		seen[def.Key] = struct{}{}
		require.NoError(t, catalog.ValidateKeyName(def.Key), "registered key %q must have valid shape", def.Key)
		require.NotEmpty(t, def.Type)
		require.NotEmpty(t, def.Authority)
		if def.Editable {
			require.NotNil(t, def.ValidateValue, "editable key %q needs a value validator", def.Key)
		}
		if def.FeatureFlag {
			require.Equal(t, catalog.ValueTypeText, def.Type, "feature flag %q must be text", def.Key)
			require.NotNil(t, def.ParseFeatureFlag, "feature flag %q needs canonical value parser", def.Key)
		}
		if def.PublicFeatureFlag {
			require.True(t, def.FeatureFlag, "public flag %q must be a feature flag", def.Key)
			public = append(public, def.Key)
		}
	}
	require.Equal(t, []string{catalog.KeyPromotionDeliveryEnabled}, public,
		"public feature flag allowlist must not expand while OQ-P1A-13 is open")
}

func TestValidateKeyName(t *testing.T) {
	for _, name := range []string{"promotion_delivery_enabled", "a", "a1_b2", "terms_active_version"} {
		require.NoError(t, catalog.ValidateKeyName(name), name)
	}
	for _, name := range []string{"", " ", "Promotion_Delivery", "promotion-delivery", "1flag", "_flag", "flag name", "a\n", string(make([]byte, 65))} {
		require.Error(t, catalog.ValidateKeyName(name), "name %q", name)
	}
}

func TestValidateValue_ConfigContracts(t *testing.T) {
	valid := map[string][]string{
		catalog.KeyForSaleCommissionPercent:  {"0", "4", "100"},
		catalog.KeyAuctionCommissionPercent:  {"0", "100"},
		catalog.KeySellerWithdrawalFeeRupiah: {"0", "5000"},
		catalog.KeyPromotionCPM:              {"1", "7500"},
		catalog.KeyPromotionMinDailyBudget:   {"1", "10000"},
		catalog.KeyPromotionDeliveryEnabled:  {"enabled", "disabled"},
	}
	for key, values := range valid {
		for _, value := range values {
			require.NoError(t, catalog.ValidateValue(key, value), "%s=%q", key, value)
		}
	}

	invalid := map[string][]string{
		catalog.KeyForSaleCommissionPercent:  {"", "-1", "100.01", "abc"},
		catalog.KeyAuctionCommissionPercent:  {"101", "NaN"},
		catalog.KeySellerWithdrawalFeeRupiah: {"-1", "1.5", "x"},
		catalog.KeyPromotionCPM:              {"0", "-1", "1.5", "abc"},
		catalog.KeyPromotionMinDailyBudget:   {"0", "-1", "100.5", ""},
		catalog.KeyPromotionDeliveryEnabled:  {"", "true", "1", "ENABLED", "disabled "},
		catalog.KeyMinWithdrawal:             {"10000"},
		catalog.KeyMaxWithdrawal:             {"100000"},
		catalog.KeyWithdrawalThreshold:       {"50000"},
		catalog.KeyTermsActiveVersion:        {"2026-01-05"},
		"not_registered":                     {"1"},
		"Bad-Key":                            {"1"},
	}
	for key, values := range invalid {
		for _, value := range values {
			require.Error(t, catalog.ValidateValue(key, value), "%s=%q", key, value)
		}
	}
}

func TestFeatureFlagDefinitionRejectsNormalConfigKeysAndUnknownNames(t *testing.T) {
	_, ok := catalog.FeatureFlagDefinition(catalog.KeyPromotionDeliveryEnabled)
	require.True(t, ok)

	for _, name := range []string{
		catalog.KeyPromotionCPM,
		catalog.KeySellerWithdrawalFeeRupiah,
		catalog.KeyTermsActiveVersion,
		"unknown_flag",
		"",
		"Promotion_Delivery_Enabled",
	} {
		_, ok := catalog.FeatureFlagDefinition(name)
		require.False(t, ok, "name %q must not be accepted as a feature flag", name)
		require.False(t, catalog.IsPublicFeatureFlag(name), "name %q must not be public", name)
	}
}

func TestParseFeatureFlagValue_IsSingleCanonicalSemantics(t *testing.T) {
	enabled, err := catalog.ParseFeatureFlagValue(catalog.KeyPromotionDeliveryEnabled, "enabled")
	require.NoError(t, err)
	require.True(t, enabled)

	disabled, err := catalog.ParseFeatureFlagValue(catalog.KeyPromotionDeliveryEnabled, "disabled")
	require.NoError(t, err)
	require.False(t, disabled)

	for _, raw := range []string{"", "true", "false", "1", "0", "yes", "on", "ENABLED", "Enabled"} {
		value, err := catalog.ParseFeatureFlagValue(catalog.KeyPromotionDeliveryEnabled, raw)
		require.Error(t, err, "raw %q", raw)
		require.False(t, value, "raw %q must never evaluate enabled", raw)
	}

	_, err = catalog.ParseFeatureFlagValue(catalog.KeyPromotionCPM, "enabled")
	require.Error(t, err, "normal config key must not be evaluated as a flag")
}
