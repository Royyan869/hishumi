package http

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/platform/capability"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	platformconfigCatalog "github.com/hishumi/backend/internal/platform/config/catalog"
	platformconfigEntity "github.com/hishumi/backend/internal/platform/config/entity"
	"github.com/hishumi/backend/internal/platform/featureflag"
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
	featureFlags     featureflag.PublicEvaluator
	db               *db.DB
	log              *zap.Logger
	adminAuditLogger audit.Port
}

// NewPlatformConfigHandler creates a new PlatformConfigHandler.
// featureFlags is the canonical Platform feature-flag evaluation boundary;
// the composition root must wire it explicitly.
func NewPlatformConfigHandler(
	configService *platformconfigApp.ConfigService,
	featureFlags featureflag.PublicEvaluator,
	db *db.DB,
	log *zap.Logger,
) *PlatformConfigHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &PlatformConfigHandler{
		configService:    configService,
		featureFlags:     featureFlags,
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
	def, ok := platformconfigCatalog.Lookup(key)
	return ok && def.Authority == platformconfigCatalog.AuthorityFinancial
}

// getRequiredCapability returns the appropriate capability required for updating a config key.
func (h *PlatformConfigHandler) getRequiredCapability(key string) capability.Capability {
	if h.isFinancialConfigKey(key) {
		return capability.CapConfigUpdateFinancial
	}
	return capability.CapConfigUpdateGeneral
}

// validateConfigValue delegates to the single Platform config key registry
// and validator catalog before any DB write.
func (h *PlatformConfigHandler) validateConfigValue(key, rawValue string) error {
	return platformconfigCatalog.ValidateValue(key, rawValue)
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

	// Resolve the registered type after validation. Numeric keys are always
	// stored as numeric; text keys (including feature flags) are always stored
	// as text, never inferred from decimal parseability.
	def, ok := platformconfigCatalog.Lookup(key)
	if !ok {
		response.BadRequest(c, "Invalid config key")
		return
	}
	var err error
	var updated *platformconfigEntity.Config
	isNumeric := def.Type == platformconfigCatalog.ValueTypeNumeric
	var decimalValue decimal.Decimal
	if isNumeric {
		parsed, parseErr := decimal.NewFromString(req.Value)
		if parseErr != nil {
			response.BadRequest(c, "Invalid config value: value must be a valid number")
			return
		}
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

// GetFeatureFlag handles GET /api/v1/config/feature/:key
//
// The canonical featureflag boundary owns both the public allowlist and the
// boolean evaluation. Unknown/non-allowlisted keys fail closed with 404 without
// touching storage; registered public flags are evaluated through the same
// fail-closed semantic used by domain consumers. Missing/invalid storage rows
// and storage failures all fail closed as 503 (never as enabled).
func (h *PlatformConfigHandler) GetFeatureFlag(c *gin.Context) {
	ctx := c.Request.Context()

	key := c.Param("key")
	if key == "" {
		response.BadRequest(c, "Feature key is required")
		return
	}
	if !featureflag.IsPublicFlag(key) {
		response.Error(c, http.StatusNotFound, "FEATURE_FLAG_NOT_FOUND", "Feature flag not found")
		return
	}
	if h.featureFlags == nil || h.db == nil {
		h.log.Error("Feature flag evaluator is not configured", zap.String("key", key))
		response.Error(c, http.StatusServiceUnavailable, "FEATURE_FLAG_UNAVAILABLE", "Feature flag is temporarily unavailable")
		return
	}

	var enabled bool
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		enabled, err = h.featureFlags.EvaluatePublic(ctx, tx, key)
		return err
	})
	if err != nil {
		if errors.Is(err, featureflag.ErrUnknownFlag) || errors.Is(err, featureflag.ErrFlagNotPublic) {
			response.Error(c, http.StatusNotFound, "FEATURE_FLAG_NOT_FOUND", "Feature flag not found")
			return
		}
		h.log.Error("Failed to evaluate feature flag",
			zap.String("key", key),
			zap.Error(err),
		)
		response.Error(c, http.StatusServiceUnavailable, "FEATURE_FLAG_UNAVAILABLE", "Feature flag is temporarily unavailable")
		return
	}

	response.Success(c, gin.H{
		"key":     key,
		"enabled": enabled,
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
