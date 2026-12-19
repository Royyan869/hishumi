package http

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/platform/capability"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	platformconfigEntity "github.com/hishumi/backend/internal/platform/config/entity"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

// PlatformConfigHandler handles HTTP requests for platform config operations.
//
// Platform Config manages system configuration such as platform settings and feature flags.
// This handler ONLY calls ConfigService - NO configuration logic is implemented here.
//
// SAFETY: This handler does NOT modify financial balances, ledger, or order state.
// Configuration updates only modify platform_config values.
//
// MANAGEMENT PRE-FIX M1: Authority hardening applied:
// - Handler-level capability checks (defense-in-depth)
// - Split capabilities for financial vs general config updates
// - Audit logging for all config mutations
// - No implicit admin fallback
type PlatformConfigHandler struct {
	configService    *platformconfigApp.ConfigService
	db               *db.DB
	log              *zap.Logger
	adminAuditLogger audit.Port
}

// financialConfigKeys require config.update.financial capability.
//
// Promotion pricing and minimum daily budget are financial policy: only the
// financial authority may change them. `promotion_delivery_enabled` is a
// platform DELIVERY policy, not pricing, so it stays under the general
// platform-config authority (config.update.general) and is intentionally NOT
// listed here.
var financialConfigKeys = map[string]bool{
	"for_sale_commission_percent":  true,
	"auction_commission_percent":   true,
	"seller_withdrawal_fee_rupiah": true,
	"min_withdrawal":               true,
	"max_withdrawal":               true,
	"withdrawal_threshold":         true,
	"promotion_cpm":                true,
	"promotion_min_daily_budget":   true,
}

// notEditableConfigKeys are declared in the schema but have no active runtime consumer.
// PUT requests for these keys are rejected with 400 until they are promoted to editable.
var notEditableConfigKeys = map[string]bool{
	"min_withdrawal":       true,
	"max_withdrawal":       true,
	"withdrawal_threshold": true,
}

// configValueValidators maps editable numeric keys to their value validation
// functions. A validator returns a non-nil error when the value is out of
// range or wrong type.
var configValueValidators = map[string]func(decimal.Decimal) error{
	"for_sale_commission_percent":  validatePercent,
	"auction_commission_percent":   validatePercent,
	"seller_withdrawal_fee_rupiah": validateNonNegativeInt,
	"promotion_cpm":                validatePositiveInt,
	"promotion_min_daily_budget":   validatePositiveInt,
}

// configTextValidators maps editable text-valued keys to their validators.
// Text keys are validated on the raw string, never through decimal parsing, so
// an enum value such as "1" is not silently accepted as a number.
var configTextValidators = map[string]func(string) error{
	"promotion_delivery_enabled": validatePromotionDeliveryMode,
}

// validatePromotionDeliveryMode accepts only the canonical platform delivery
// gate values. Empty and unknown values are rejected.
func validatePromotionDeliveryMode(v string) error {
	if v == "enabled" || v == "disabled" {
		return nil
	}
	return fmt.Errorf("value must be one of: enabled, disabled")
}

// validatePercent accepts decimals in [0, 100].
func validatePercent(v decimal.Decimal) error {
	if v.IsNegative() || v.GreaterThan(decimal.NewFromInt(100)) {
		return fmt.Errorf("value must be between 0 and 100")
	}
	return nil
}

// validatePositiveAmount accepts any decimal > 0.
func validatePositiveAmount(v decimal.Decimal) error {
	if !v.IsPositive() {
		return fmt.Errorf("value must be greater than 0")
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

// NewPlatformConfigHandler creates a new PlatformConfigHandler.
func NewPlatformConfigHandler(
	configService *platformconfigApp.ConfigService,
	db *db.DB,
	log *zap.Logger,
) *PlatformConfigHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &PlatformConfigHandler{
		configService:    configService,
		db:               db,
		log:              log,
		adminAuditLogger: audit.NewSQLPort(db.Pool()),
	}
}

// ============================================================================
// REQUEST/RESPONSE DTOs
// ============================================================================

// UpdateConfigRequest represents the request body for updating a config.
type UpdateConfigRequest struct {
	Value string `json:"value" binding:"required"`
}

// isFinancialConfigKey checks if a config key requires financial update capability.
func (h *PlatformConfigHandler) isFinancialConfigKey(key string) bool {
	return financialConfigKeys[key]
}

// getRequiredCapability returns the appropriate capability required for updating a config key.
func (h *PlatformConfigHandler) getRequiredCapability(key string) capability.Capability {
	if h.isFinancialConfigKey(key) {
		return capability.CapConfigUpdateFinancial
	}
	return capability.CapConfigUpdateGeneral
}

// validateConfigValue enforces per-key value constraints before any DB write.
//
// Returns an error when:
//   - the key is in notEditableConfigKeys (future-only / no runtime consumer)
//   - the key has no registered validator (no unvalidated keys are accepted)
//   - a text validator rejects the raw value
//   - a numeric key is empty, non-numeric, or fails its range/type validator
func (h *PlatformConfigHandler) validateConfigValue(key, rawValue string) error {
	if notEditableConfigKeys[key] {
		return fmt.Errorf("config key %q is not currently editable (no active runtime consumer)", key)
	}

	if validate, ok := configTextValidators[key]; ok {
		return validate(rawValue)
	}

	validator, ok := configValueValidators[key]
	if !ok {
		return fmt.Errorf("config key %q has no value validator", key)
	}

	if rawValue == "" {
		return fmt.Errorf("value must not be empty")
	}

	d, err := decimal.NewFromString(rawValue)
	if err != nil {
		return fmt.Errorf("value must be a valid number")
	}

	return validator(d)
}

// ============================================================================
// ADMIN ENDPOINTS - Get All Configs
// ============================================================================

// GetAllConfigs handles GET /api/v1/admin/config
//
// MANAGEMENT PRE-FIX M1: Requires config.view capability
//
// Returns all platform config values.
//
// Response includes:
//   - key: config key
//   - value_numeric: numeric value (if set)
//   - value_text: text value (if set)
//   - updated_by: user who last updated
//   - updated_at: last update timestamp
func (h *PlatformConfigHandler) GetAllConfigs(c *gin.Context) {
	ctx := c.Request.Context()

	// MANAGEMENT PRE-FIX M1: Handler-level capability check (defense-in-depth)
	// This provides secondary protection even if middleware is bypassed
	actor := capability.GetActor(ctx)
	if actor == nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	if !actor.HasCapability(capability.CapConfigView.String()) {
		response.Forbidden(c, "config.view capability required")
		return
	}

	// Get all configs from service
	var configs []*platformconfigEntity.Config
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		configs, err = h.configService.GetAllConfigs(ctx, tx)
		return err
	})

	if err != nil {
		h.log.Error("Failed to get all configs",
			zap.String("actor_id", actor.ID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve configs")
		return
	}

	// Convert to response format
	items := make([]gin.H, len(configs))
	for i, cfg := range configs {
		items[i] = h.configToResponse(cfg)
	}

	response.Success(c, gin.H{
		"configs": items,
		"count":   len(items),
	})
}

// ============================================================================
// ADMIN ENDPOINTS - Get Single Config
// ============================================================================

// GetConfig handles GET /api/v1/admin/config/:key
//
// MANAGEMENT PRE-FIX M1: Requires config.view capability
//
// Returns a specific platform config by key.
func (h *PlatformConfigHandler) GetConfig(c *gin.Context) {
	ctx := c.Request.Context()

	// MANAGEMENT PRE-FIX M1: Handler-level capability check (defense-in-depth)
	actor := capability.GetActor(ctx)
	if actor == nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	if !actor.HasCapability(capability.CapConfigView.String()) {
		response.Forbidden(c, "config.view capability required")
		return
	}

	// Get key from URL
	key := c.Param("key")
	if key == "" {
		response.BadRequest(c, "Config key is required")
		return
	}

	// Get config from service
	var config *platformconfigEntity.Config
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		config, err = h.configService.GetConfig(ctx, tx, key)
		return err
	})

	if err != nil {
		if _, ok := err.(*platformconfigEntity.ConfigNotFoundError); ok {
			response.NotFound(c, "Config key not found")
			return
		}
		h.log.Error("Failed to get config",
			zap.String("actor_id", actor.ID.String()),
			zap.String("key", key),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve config")
		return
	}

	response.Success(c, gin.H{
		"config": h.configToResponse(config),
	})
}

// ============================================================================
// ADMIN ENDPOINTS - Update Config
// ============================================================================

// UpdateConfig handles PUT /api/v1/admin/config/:key
//
// MANAGEMENT PRE-FIX M1: Requires config.update.general or config.update.financial capability + audit logging
//
// Updates a platform config value.
//
// Request body:
//   - value: string value (will be parsed as numeric if possible, otherwise stored as text)
//
// The value is parsed as decimal if it's a valid number, otherwise stored as text.
func (h *PlatformConfigHandler) UpdateConfig(c *gin.Context) {
	ctx := c.Request.Context()

	// Get key from URL first to determine required capability
	key := c.Param("key")
	if key == "" {
		response.BadRequest(c, "Config key is required")
		return
	}

	// MANAGEMENT PRE-FIX M1: Handler-level capability check (defense-in-depth)
	actor := capability.GetActor(ctx)
	if actor == nil {
		response.Unauthorized(c, "Authentication required")
		return
	}

	// STEP 3: Map config keys to capabilities
	requiredCapability := h.getRequiredCapability(key)
	if !actor.HasCapability(requiredCapability.String()) {
		response.Forbidden(c, requiredCapability.String()+" capability required")
		return
	}

	// Parse request body
	var req UpdateConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	// Validate value against key-specific rules (range, type, editability)
	if err := h.validateConfigValue(key, req.Value); err != nil {
		response.BadRequest(c, "Invalid config value: "+err.Error())
		return
	}

	// Try to parse as decimal first, fall back to text. The old-value read,
	// the config mutation, the audit record, and the response read all run in
	// ONE transaction: an audit failure rolls back the config change.
	var err error
	var updated *platformconfigEntity.Config
	isNumeric := false
	var decimalValue decimal.Decimal
	if parsed, parseErr := decimal.NewFromString(req.Value); parseErr == nil {
		isNumeric = true
		decimalValue = parsed
	}

	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var previousValue interface{}
		valueType := "text"
		oldConfig, getErr := h.configService.GetConfig(ctx, tx, key)
		if getErr != nil {
			if _, ok := getErr.(*platformconfigEntity.ConfigNotFoundError); !ok {
				return getErr
			}
		} else if oldConfig != nil {
			if oldConfig.ValueNum != nil {
				previousValue = oldConfig.ValueNum.String()
				valueType = "numeric"
			} else if oldConfig.ValueText != nil {
				previousValue = *oldConfig.ValueText
				valueType = "text"
			}
		}

		if isNumeric {
			if err := h.configService.SetConfigNumeric(ctx, tx, key, decimalValue, actor.ID.String()); err != nil {
				return err
			}
			valueType = "numeric"
		} else {
			if err := h.configService.SetConfigText(ctx, tx, key, req.Value, actor.ID.String()); err != nil {
				return err
			}
			valueType = "text"
		}

		if err := h.adminAuditLogger.RecordTx(ctx, tx, audit.AdminEntry(actor.ID, "config_updated", audit.TargetTypePlatformConfig, uuid.Nil, map[string]interface{}{
			"key":            key,
			"previous_value": previousValue,
			"new_value":      req.Value,
			"value_type":     valueType,
		})); err != nil {
			return fmt.Errorf("record config audit: %w", err)
		}

		config, readErr := h.configService.GetConfig(ctx, tx, key)
		if readErr != nil {
			return readErr
		}
		updated = config
		return nil
	})

	if err != nil {
		h.log.Error("Failed to update config",
			zap.String("actor_id", actor.ID.String()),
			zap.String("key", key),
			zap.String("value", req.Value),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to update config")
		return
	}

	response.Success(c, gin.H{
		"config":  h.configToResponse(updated),
		"message": "Config updated successfully",
	})
}

// ============================================================================
// PUBLIC ENDPOINTS - Feature Flag Check
// ============================================================================

// publicFeatureFlagKeys is the closed allowlist of platform config keys that
// may be projected through the authenticated client feature-flag endpoint.
// Financial, commission, fee, and other internal config keys must never be
// probed through this surface.
var publicFeatureFlagKeys = map[string]bool{
	"promotion_delivery_enabled": true,
}

// GetFeatureFlag handles GET /api/v1/config/feature/:key
//
// Only allowlisted public feature keys are readable. Unknown or non-allowlisted
// keys fail closed with 404 (never leaking value types or financial config).
// Text flags are enabled only for the exact canonical "enabled" value; missing
// config or any other value is disabled.
func (h *PlatformConfigHandler) GetFeatureFlag(c *gin.Context) {
	ctx := c.Request.Context()

	key := c.Param("key")
	if key == "" {
		response.BadRequest(c, "Feature key is required")
		return
	}
	if !publicFeatureFlagKeys[key] {
		response.Error(c, http.StatusNotFound, "FEATURE_FLAG_NOT_FOUND", "Feature flag not found")
		return
	}

	var config *platformconfigEntity.Config
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		config, err = h.configService.GetConfig(ctx, tx, key)
		return err
	})

	if err != nil {
		if _, ok := err.(*platformconfigEntity.ConfigNotFoundError); ok {
			response.Success(c, gin.H{
				"key":     key,
				"enabled": false,
			})
			return
		}
		h.log.Error("Failed to get feature flag",
			zap.String("key", key),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to check feature flag")
		return
	}

	response.Success(c, gin.H{
		"key":     key,
		"enabled": h.isFeatureEnabled(config),
	})
}

// ============================================================================
// HELPER METHODS
// ============================================================================

// configToResponse converts a Config entity to a response map.
func (h *PlatformConfigHandler) configToResponse(cfg *platformconfigEntity.Config) gin.H {
	resp := gin.H{
		"key":        cfg.Key,
		"updated_at": cfg.UpdatedAt,
	}

	if cfg.ValueNum != nil {
		resp["value_numeric"] = cfg.ValueNum.String()
	}

	if cfg.ValueText != nil {
		resp["value_text"] = *cfg.ValueText
	}

	if cfg.UpdatedBy != nil {
		resp["updated_by"] = *cfg.UpdatedBy
	}

	return resp
}

// isFeatureEnabled determines if an allowlisted feature flag config is
// enabled. Only the exact canonical text value "enabled" is true; numeric
// config values are never interpreted as booleans on this public surface.
func (h *PlatformConfigHandler) isFeatureEnabled(cfg *platformconfigEntity.Config) bool {
	if cfg == nil || cfg.ValueText == nil {
		return false
	}
	return *cfg.ValueText == "enabled"
}
