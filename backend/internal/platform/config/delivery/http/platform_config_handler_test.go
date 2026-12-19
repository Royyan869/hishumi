package http

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/hishumi/backend/internal/audit"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap/zaptest"

	"github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	platformconfigCatalog "github.com/hishumi/backend/internal/platform/config/catalog"
	"github.com/hishumi/backend/pkg/db"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// ============================================================================
// Test helpers
// ============================================================================

// noopAuditLogger satisfies audit.Port without any I/O.
type noopAuditLogger struct{}

func (n *noopAuditLogger) Record(ctx context.Context, entry audit.Entry) error { return nil }

func (n *noopAuditLogger) RecordTx(ctx context.Context, tx db.Tx, entry audit.Entry) error {
	return nil
}

// newTestHandler builds a handler with nil db/service — safe for validation-layer tests.
func newTestHandler(t *testing.T) *PlatformConfigHandler {
	t.Helper()
	return &PlatformConfigHandler{
		log:              zaptest.NewLogger(t),
		adminAuditLogger: &noopAuditLogger{},
	}
}

// makeActor creates a minimal actor with the given capabilities.
func makeActor(caps ...string) *capabilityEntity.Actor {
	return &capabilityEntity.Actor{
		ID:           uuid.New(),
		Role:         "admin",
		Capabilities: caps,
	}
}

// makeUpdateCtx wires up a gin context for PUT /admin/config/:key.
func makeUpdateCtx(t *testing.T, key, value string, actor *capabilityEntity.Actor) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	body, _ := json.Marshal(map[string]string{"value": value})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/config/"+key, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	if actor != nil {
		req = req.WithContext(capability.WithActor(req.Context(), actor))
	}

	c.Request = req
	c.Params = gin.Params{{Key: "key", Value: key}}

	return c, w
}

// ============================================================================
// Capability tests
// ============================================================================

// TestUpdateConfig_CommissionPercent_RequiresFinancialCap verifies both commission
// keys require financial capability.
func TestUpdateConfig_CommissionPercent_RequiresFinancialCap(t *testing.T) {
	keys := []string{"for_sale_commission_percent", "auction_commission_percent"}
	actor := makeActor(capability.CapConfigUpdateGeneral.String())
	h := newTestHandler(t)

	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			c, w := makeUpdateCtx(t, key, "5", actor)
			h.UpdateConfig(c)
			assert.Equal(t, http.StatusForbidden, w.Code)
		})
	}
}

// ============================================================================
// Value validation tests
// ============================================================================

// TestUpdateConfig_CommissionPercent_TooHigh rejects values > 100.
func TestUpdateConfig_CommissionPercent_TooHigh(t *testing.T) {
	actor := makeActor(capability.CapConfigUpdateFinancial.String())
	h := newTestHandler(t)

	cases := []struct{ key, value string }{
		{"for_sale_commission_percent", "101"},
		{"for_sale_commission_percent", "100.01"},
		{"auction_commission_percent", "200"},
	}
	for _, tc := range cases {
		t.Run(tc.key+"/"+tc.value, func(t *testing.T) {
			c, w := makeUpdateCtx(t, tc.key, tc.value, actor)
			h.UpdateConfig(c)
			assert.Equal(t, http.StatusBadRequest, w.Code)
		})
	}
}

// TestUpdateConfig_CommissionPercent_Negative rejects negative values.
func TestUpdateConfig_CommissionPercent_Negative(t *testing.T) {
	actor := makeActor(capability.CapConfigUpdateFinancial.String())
	h := newTestHandler(t)
	c, w := makeUpdateCtx(t, "for_sale_commission_percent", "-1", actor)

	h.UpdateConfig(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// TestUpdateConfig_CommissionPercent_ValidBoundary accepts 0 and 100.
func TestUpdateConfig_CommissionPercent_ValidBoundary(t *testing.T) {
	actor := makeActor(capability.CapConfigUpdateFinancial.String())
	h := newTestHandler(t)

	for _, v := range []string{"0", "100"} {
		t.Run(v, func(t *testing.T) {
			assert.Panics(t, func() {
				c, _ := makeUpdateCtx(t, "for_sale_commission_percent", v, actor)
				h.UpdateConfig(c)
			}, "expected panic at nil db — value %s passed validation", v)
		})
	}
}

// ============================================================================
// Seller withdrawal fee tests
// ============================================================================

// TestUpdateConfig_WithdrawalFee_RequiresFinancialCap verifies the seller
// withdrawal fee key requires the financial capability.
func TestUpdateConfig_WithdrawalFee_RequiresFinancialCap(t *testing.T) {
	actor := makeActor(capability.CapConfigUpdateGeneral.String())
	h := newTestHandler(t)

	c, w := makeUpdateCtx(t, "seller_withdrawal_fee_rupiah", "5000", actor)
	h.UpdateConfig(c)
	assert.Equal(t, http.StatusForbidden, w.Code)
}

// TestUpdateConfig_WithdrawalFee_ValidValues accepts 0 (free withdrawal)
// and a positive baseline.
func TestUpdateConfig_WithdrawalFee_ValidValues(t *testing.T) {
	actor := makeActor(capability.CapConfigUpdateFinancial.String())
	h := newTestHandler(t)

	for _, v := range []string{"0", "5000"} {
		t.Run(v, func(t *testing.T) {
			assert.Panics(t, func() {
				c, _ := makeUpdateCtx(t, "seller_withdrawal_fee_rupiah", v, actor)
				h.UpdateConfig(c)
			}, "expected panic at nil db — value %s passed validation", v)
		})
	}
}

// TestUpdateConfig_WithdrawalFee_InvalidValues rejects negative and
// fractional values (whole Rupiah only).
func TestUpdateConfig_WithdrawalFee_InvalidValues(t *testing.T) {
	actor := makeActor(capability.CapConfigUpdateFinancial.String())
	h := newTestHandler(t)

	for _, v := range []string{"-1", "1.5"} {
		t.Run(v, func(t *testing.T) {
			c, w := makeUpdateCtx(t, "seller_withdrawal_fee_rupiah", v, actor)
			h.UpdateConfig(c)
			assert.Equal(t, http.StatusBadRequest, w.Code)
		})
	}
}

// ============================================================================
// Future-only key rejection tests
// ============================================================================

// TestUpdateConfig_FutureOnlyKeys_Rejected verifies withdrawal keys are rejected
// with 400 regardless of capability (Option A: not currently editable).
func TestUpdateConfig_FutureOnlyKeys_Rejected(t *testing.T) {
	// Even with full financial capability, future-only keys must be rejected.
	actor := makeActor(capability.CapConfigUpdateFinancial.String())
	h := newTestHandler(t)

	keys := []string{"min_withdrawal", "max_withdrawal", "withdrawal_threshold"}
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			c, w := makeUpdateCtx(t, key, "100000", actor)
			h.UpdateConfig(c)
			assert.Equal(t, http.StatusBadRequest, w.Code, "key %q must be rejected as not editable", key)
		})
	}
}

// ============================================================================
// Legacy non-editable keys
// ============================================================================

// TestNotEditableConfigKeys_CompleteCoverage locks the legacy keys as
// registered-but-non-editable in the single Platform config catalog.
func TestNotEditableConfigKeys_CompleteCoverage(t *testing.T) {
	expected := []string{
		platformconfigCatalog.KeyMinWithdrawal,
		platformconfigCatalog.KeyMaxWithdrawal,
		platformconfigCatalog.KeyWithdrawalThreshold,
	}
	for _, key := range expected {
		def, ok := platformconfigCatalog.Lookup(key)
		assert.True(t, ok, "key %q must be registered in the catalog", key)
		assert.False(t, def.Editable, "key %q must remain non-editable", key)
	}
}

// TestConfigCatalog_OnlyExistingPublicFeatureFlag proves the public feature
// flag allowlist is derived from the catalog and has not been expanded while
// OQ-P1A-13 remains open.
func TestConfigCatalog_OnlyExistingPublicFeatureFlag(t *testing.T) {
	var public []string
	for _, def := range platformconfigCatalog.All() {
		if def.PublicFeatureFlag {
			public = append(public, def.Key)
		}
	}
	assert.Equal(t, []string{platformconfigCatalog.KeyPromotionDeliveryEnabled}, public)
}

// ============================================================================
// Promotion config authority tests (F4)
// ============================================================================

// TestPromotionConfig_RequiredCapability locks the authority split: pricing and
// minimum daily budget are financial; the delivery gate is general platform
// policy.
func TestPromotionConfig_RequiredCapability(t *testing.T) {
	h := newTestHandler(t)

	assert.Equal(t, capability.CapConfigUpdateFinancial, h.getRequiredCapability("promotion_cpm"))
	assert.Equal(t, capability.CapConfigUpdateFinancial, h.getRequiredCapability("promotion_min_daily_budget"))
	assert.Equal(t, capability.CapConfigUpdateGeneral, h.getRequiredCapability("promotion_delivery_enabled"))
}

// TestUpdateConfig_PromotionPricing_GeneralCapForbidden proves a general-only
// admin cannot mutate Promotion financial policy.
func TestUpdateConfig_PromotionPricing_GeneralCapForbidden(t *testing.T) {
	actor := makeActor(capability.CapConfigUpdateGeneral.String())
	h := newTestHandler(t)

	for _, key := range []string{"promotion_cpm", "promotion_min_daily_budget"} {
		t.Run(key, func(t *testing.T) {
			c, w := makeUpdateCtx(t, key, "7500", actor)
			h.UpdateConfig(c)
			assert.Equal(t, http.StatusForbidden, w.Code)
		})
	}
}

// TestUpdateConfig_PromotionPricing_FinancialCapPassesAuthAndValidation proves
// the financial authority is allowed through auth + validation (it reaches the
// db layer; nil db panics, which is the established proof pattern here).
func TestUpdateConfig_PromotionPricing_FinancialCapPassesAuthAndValidation(t *testing.T) {
	actor := makeActor(capability.CapConfigUpdateFinancial.String())
	h := newTestHandler(t)

	cases := []struct{ key, value string }{
		{"promotion_cpm", "7500"},
		{"promotion_min_daily_budget", "10000"},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			assert.Panics(t, func() {
				c, _ := makeUpdateCtx(t, tc.key, tc.value, actor)
				h.UpdateConfig(c)
			}, "expected panic at nil db — value passed auth and validation")
		})
	}
}

// TestUpdateConfig_PromotionPricing_InvalidValuesRejected proves non-positive,
// fractional, and non-numeric values are rejected before any write.
func TestUpdateConfig_PromotionPricing_InvalidValuesRejected(t *testing.T) {
	actor := makeActor(capability.CapConfigUpdateFinancial.String())
	h := newTestHandler(t)

	for _, key := range []string{"promotion_cpm", "promotion_min_daily_budget"} {
		for _, value := range []string{"0", "-1", "1.5", "abc"} {
			t.Run(key+"/"+value, func(t *testing.T) {
				c, w := makeUpdateCtx(t, key, value, actor)
				h.UpdateConfig(c)
				assert.Equal(t, http.StatusBadRequest, w.Code, "value %q must be rejected", value)
			})
		}
	}
}

// TestUpdateConfig_PromotionDeliveryEnabled_GeneralCapAndEnum proves the
// delivery gate uses the general platform authority and only accepts the
// canonical enum.
func TestUpdateConfig_PromotionDeliveryEnabled_GeneralCapAndEnum(t *testing.T) {
	actor := makeActor(capability.CapConfigUpdateGeneral.String())
	h := newTestHandler(t)

	for _, value := range []string{"enabled", "disabled"} {
		t.Run("valid/"+value, func(t *testing.T) {
			assert.Panics(t, func() {
				c, _ := makeUpdateCtx(t, "promotion_delivery_enabled", value, actor)
				h.UpdateConfig(c)
			}, "expected panic at nil db — valid enum passed auth and validation")
		})
	}

	for _, value := range []string{"true", "1", "ENABLED", "on"} {
		t.Run("invalid/"+value, func(t *testing.T) {
			c, w := makeUpdateCtx(t, "promotion_delivery_enabled", value, actor)
			h.UpdateConfig(c)
			assert.Equal(t, http.StatusBadRequest, w.Code, "enum %q must be rejected", value)
		})
	}
}

// TestUpdateConfig_PromotionDeliveryEnabled_FinancialOnlyForbidden proves the
// delivery gate is not silently classified as financial pricing authority.
func TestUpdateConfig_PromotionDeliveryEnabled_FinancialOnlyForbidden(t *testing.T) {
	actor := makeActor(capability.CapConfigUpdateFinancial.String())
	h := newTestHandler(t)

	c, w := makeUpdateCtx(t, "promotion_delivery_enabled", "enabled", actor)
	h.UpdateConfig(c)
	assert.Equal(t, http.StatusForbidden, w.Code)
}

// TestUpdateConfig_UnvalidatedKeyRejected proves no key without a validator can
// be written through the admin config endpoint.
func TestUpdateConfig_UnvalidatedKeyRejected(t *testing.T) {
	actor := makeActor(
		capability.CapConfigUpdateGeneral.String(),
		capability.CapConfigUpdateFinancial.String(),
	)
	h := newTestHandler(t)

	c, w := makeUpdateCtx(t, "not_a_real_key", "1", actor)
	h.UpdateConfig(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// TestValidatePromotionConfigValues exercises the value rules directly.
func TestValidatePromotionConfigValues(t *testing.T) {
	h := newTestHandler(t)

	for _, v := range []string{"1", "7500", "100000"} {
		assert.NoError(t, h.validateConfigValue("promotion_cpm", v), "cpm %s", v)
		assert.NoError(t, h.validateConfigValue("promotion_min_daily_budget", v), "min daily %s", v)
	}
	for _, v := range []string{"", "0", "-1", "1.5", "abc"} {
		assert.Error(t, h.validateConfigValue("promotion_cpm", v), "cpm %s", v)
		assert.Error(t, h.validateConfigValue("promotion_min_daily_budget", v), "min daily %s", v)
	}
	for _, v := range []string{"enabled", "disabled"} {
		assert.NoError(t, h.validateConfigValue("promotion_delivery_enabled", v), "delivery %s", v)
	}
	for _, v := range []string{"", "true", "1", "ENABLED", "Enabled"} {
		assert.Error(t, h.validateConfigValue("promotion_delivery_enabled", v), "delivery %s", v)
	}
}

// ============================================================================
// Public feature-flag endpoint unit tests (no DB required)
// ============================================================================

func makeFeatureFlagCtx(t *testing.T, key string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/config/feature/"+key, nil)
	c.Request = req
	c.Params = gin.Params{{Key: "key", Value: key}}
	return c, w
}

func TestGetFeatureFlag_RejectsMissingMalformedAndNonAllowlistedKeys(t *testing.T) {
	h := newTestHandler(t)

	t.Run("empty key", func(t *testing.T) {
		c, w := makeFeatureFlagCtx(t, "")
		h.GetFeatureFlag(c)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	for _, key := range []string{
		"promotion_cpm",
		"seller_withdrawal_fee_rupiah",
		"for_sale_commission_percent",
		"unknown_flag",
		"BAD-NAME",
	} {
		t.Run(key, func(t *testing.T) {
			c, w := makeFeatureFlagCtx(t, key)
			h.GetFeatureFlag(c)
			assert.Equal(t, http.StatusNotFound, w.Code)
			assert.Contains(t, w.Body.String(), "FEATURE_FLAG_NOT_FOUND")
		})
	}
}

func TestGetFeatureFlag_MissingEvaluatorFailsClosedUnavailable(t *testing.T) {
	h := newTestHandler(t)
	c, w := makeFeatureFlagCtx(t, platformconfigCatalog.KeyPromotionDeliveryEnabled)
	h.GetFeatureFlag(c)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), "FEATURE_FLAG_UNAVAILABLE")
	assert.NotContains(t, w.Body.String(), `"enabled":true`)
}
