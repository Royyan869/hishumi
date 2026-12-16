package http

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/response"
	discountApp "github.com/hishumi/backend/internal/pricing/discount/application"
	discountEntity "github.com/hishumi/backend/internal/pricing/discount/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

// isCodeConflict reports whether err is a unique-constraint violation on the
// canonical discount-code index, so the API can answer a consistent 409 instead
// of a generic 500.
func isCodeConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// DiscountHandler handles HTTP requests for discount operations.
type DiscountHandler struct {
	discountService *discountApp.DiscountService
	contextResolver *discountApp.CheckoutContextResolver
	db              *db.DB
	roleChecker     auth.RoleChecker
	log             *zap.Logger
}

// NewDiscountHandler creates a NewDiscountHandler.
func NewDiscountHandler(db *db.DB, roleChecker auth.RoleChecker, log *zap.Logger) *DiscountHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &DiscountHandler{
		discountService: discountApp.NewDiscountService(),
		contextResolver: discountApp.NewCheckoutContextResolver(),
		db:              db,
		roleChecker:     roleChecker,
		log:             log,
	}
}

// CreateDiscountRequest represents the request body for creating a discount.
type CreateDiscountRequest struct {
	Code            string      `json:"code" binding:"required"`
	Description     string      `json:"description"`
	Type            string      `json:"type" binding:"required,oneof=percentage flat_amount"`
	Value           json.Number `json:"value" binding:"required"`
	MinPurchase     json.Number `json:"min_purchase"`
	AppliesTo       string      `json:"applies_to" binding:"required,oneof=for_sale auction both"`
	ValidUntil      string      `json:"valid_until" binding:"required"`
	TotalUsageLimit int         `json:"total_usage_limit"`
}

// UpdateDiscountRequest represents the request body for updating a discount.
//
// IsActive is a pointer so the handler can tell "status not supplied" (regular
// edit — preserve the stored status) apart from an explicit activation or
// deactivation. A plain bool would default an omitted field to false and
// silently deactivate the discount.
type UpdateDiscountRequest struct {
	Code            string      `json:"code" binding:"required"`
	Description     string      `json:"description"`
	Type            string      `json:"type" binding:"required,oneof=percentage flat_amount"`
	Value           json.Number `json:"value" binding:"required"`
	MinPurchase     json.Number `json:"min_purchase"`
	AppliesTo       string      `json:"applies_to" binding:"required,oneof=for_sale auction both"`
	ValidUntil      string      `json:"valid_until" binding:"required"`
	TotalUsageLimit int         `json:"total_usage_limit"`
	IsActive        *bool       `json:"is_active"`
}

// ValidateDiscountRequest represents the request body for validating a discount.
//
// Backend-resolved contract: the client identifies the sale surface and
// quantity; the backend resolves the seller, product, unit price, and product
// subtotal. The client never supplies seller_id or a trusted subtotal.
type ValidateDiscountRequest struct {
	Code       string `json:"code" binding:"required"`
	SourceType string `json:"source_type" binding:"required,oneof=for_sale auction"`
	SourceID   string `json:"source_id" binding:"required"`
	Quantity   int    `json:"quantity" binding:"required,min=1"`
}

func (h *DiscountHandler) GetDiscountByCode(c *gin.Context) {
	ctx := c.Request.Context()
	code := c.Param("code")
	if code == "" {
		response.BadRequest(c, "Code parameter is required")
		return
	}

	var discount *discountEntity.Discount
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		discount, err = h.discountService.GetDiscountByCode(ctx, tx, code)
		return err
	})
	if err != nil {
		var invalidCodeErr *discountEntity.InvalidDiscountCodeError
		if errors.As(err, &invalidCodeErr) {
			response.ErrorWithDetails(c, 400, "INVALID_DISCOUNT_CODE", invalidCodeErr.Error(), nil)
			return
		}
		var notFoundErr *discountEntity.DiscountNotFoundError
		if errors.As(err, &notFoundErr) {
			response.NotFound(c, "Discount not found")
			return
		}
		h.log.Error("Failed to get discount by code", zap.String("code", code), zap.Error(err))
		response.InternalServerError(c, "Failed to get discount")
		return
	}

	response.Success(c, discount)
}

func (h *DiscountHandler) ValidateDiscount(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var req ValidateDiscountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorWithDetails(c, 400, "INVALID_DISCOUNT_REQUEST",
			"Permintaan kode promo tidak valid.", nil)
		return
	}

	sourceID, err := uuid.Parse(req.SourceID)
	if err != nil {
		response.ErrorWithDetails(c, 400, "INVALID_DISCOUNT_REQUEST",
			"Konteks checkout tidak valid.", nil)
		return
	}

	// The code contract is a pure client input check; run it before touching
	// commerce rows so an invalid code is a stable INVALID_DISCOUNT_CODE answer.
	canonicalCode := discountEntity.CanonicalDiscountCode(req.Code)
	if err := discountEntity.ValidateDiscountCode(canonicalCode); err != nil {
		response.ErrorWithDetails(c, 400, "INVALID_DISCOUNT_CODE",
			"Kode promo tidak valid.", nil)
		return
	}

	var result *discountApp.ValidateDiscountResult
	var checkout *discountApp.CheckoutContext
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		resolved, err := h.contextResolver.Resolve(
			ctx,
			tx,
			userID,
			req.SourceType,
			sourceID,
			req.Quantity,
			time.Now(),
		)
		if err != nil {
			return err
		}
		checkout = resolved

		var validateErr error
		result, validateErr = h.discountService.ValidateDiscount(ctx, tx, discountApp.ValidateDiscountInput{
			UserID:      userID,
			Code:        canonicalCode,
			Subtotal:    resolved.Subtotal,
			ContextType: resolved.SourceType,
			SellerID:    &resolved.SellerID,
		})
		return validateErr
	})
	if err != nil {
		var unavailable *discountApp.DiscountContextUnavailableError
		if errors.As(err, &unavailable) {
			h.log.Info("Discount checkout context unavailable",
				zap.String("user_id", userID.String()),
				zap.String("source_type", req.SourceType),
				zap.String("source_id", req.SourceID),
				zap.String("reason", unavailable.Reason),
			)
			response.ErrorWithDetails(c, 400, "DISCOUNT_CONTEXT_UNAVAILABLE",
				"Produk tidak dapat dibeli untuk checkout ini.", nil)
			return
		}
		var invalidCodeErr *discountEntity.InvalidDiscountCodeError
		if errors.As(err, &invalidCodeErr) {
			response.ErrorWithDetails(c, 400, "INVALID_DISCOUNT_CODE",
				"Kode promo tidak valid.", nil)
			return
		}
		h.log.Error("Failed to validate discount",
			zap.String("user_id", userID.String()),
			zap.String("code", canonicalCode),
			zap.Error(err),
		)
		response.InternalServerError(c, "Gagal memeriksa kode promo. Silakan coba lagi.")
		return
	}

	if !result.Valid {
		statusCode, errorCode, message := discountValidationResponse(result.ValidationError)
		response.ErrorWithDetails(c, statusCode, errorCode, message, nil)
		return
	}

	discountAmount := result.Discount.CalculateDiscountAmount(decimal.NewFromInt(checkout.Subtotal))
	discountedProductAmount := checkout.Subtotal - discountAmount.IntPart()

	response.Success(c, gin.H{
		"valid":                     true,
		"discount":                  result.Discount,
		"source_type":               string(checkout.SourceType),
		"source_id":                 checkout.SourceID,
		"product_id":                checkout.ProductID,
		"seller_id":                 checkout.SellerID,
		"unit_price":                checkout.UnitPrice,
		"quantity":                  checkout.Quantity,
		"subtotal":                  checkout.Subtotal,
		"discount_amount":           discountAmount.IntPart(),
		"discounted_product_amount": discountedProductAmount,
	})
}

// discountValidationResponse maps a typed domain rejection to a safe,
// machine-readable API response. The domain error text is never returned to the
// buyer (it contains internal codes/amounts).
func discountValidationResponse(err error) (int, string, string) {
	switch err.(type) {
	case *discountEntity.DiscountNotActiveError:
		return 400, "DISCOUNT_INACTIVE", "Kode promo sedang tidak aktif."
	case *discountEntity.DiscountExpiredError:
		return 400, "DISCOUNT_EXPIRED", "Kode promo sudah kedaluwarsa."
	case *discountEntity.DiscountUsageLimitExceededError:
		return 400, "TOTAL_USAGE_LIMIT_EXCEEDED", "Kuota kode promo sudah habis."
	case *discountEntity.MinPurchaseNotMetError:
		return 400, "MIN_PURCHASE_NOT_MET", "Belum memenuhi minimum pembelian untuk kode promo ini."
	case *discountEntity.InvalidDiscountCodeError:
		return 400, "INVALID_DISCOUNT_CODE", "Kode promo tidak valid."
	default:
		return 400, "DISCOUNT_INVALID", "Kode promo tidak dapat digunakan untuk pesanan ini."
	}
}

func (h *DiscountHandler) CreateDiscount(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var req CreateDiscountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	value, err := decimal.NewFromString(req.Value.String())
	if err != nil {
		response.BadRequest(c, "Invalid value: must be a valid decimal")
		return
	}

	minPurchase := decimal.Zero
	if req.MinPurchase.String() != "" {
		minPurchase, err = decimal.NewFromString(req.MinPurchase.String())
		if err != nil {
			response.BadRequest(c, "Invalid min_purchase: must be a valid decimal")
			return
		}
	}

	validUntil, err := time.Parse(time.RFC3339, req.ValidUntil)
	if err != nil {
		response.BadRequest(c, "Invalid valid_until: must be ISO8601 timestamp")
		return
	}

	appliesTo := discountEntity.DiscountAppliesTo(req.AppliesTo)
	sellerID := userID

	// MARKET AUTHORITY ENFORCEMENT:
	// Seller-owned discounts require active seller capability.
	hasCapability, err := h.roleChecker.HasActiveSellerCapability(ctx, sellerID)
	if err != nil {
		h.log.Error("Failed to verify seller market authority", zap.String("seller_id", sellerID.String()), zap.Error(err))
		response.InternalServerError(c, "Failed to verify seller authority")
		return
	}
	if !hasCapability {
		response.MarketAuthorityRequired(c, "Active seller subscription required to create discounts")
		return
	}

	var discount *discountEntity.Discount
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		discount, err = h.discountService.CreateDiscount(ctx, tx, discountApp.CreateDiscountInput{
			Code:            req.Code,
			Description:     strings.TrimSpace(req.Description),
			Type:            discountEntity.DiscountType(req.Type),
			Value:           value,
			MinPurchase:     minPurchase,
			AppliesTo:       appliesTo,
			SellerID:        &sellerID,
			ValidUntil:      validUntil,
			TotalUsageLimit: req.TotalUsageLimit,
		})
		return err
	})
	if err != nil {
		h.log.Error("Failed to create discount", zap.String("user_id", userID.String()), zap.Error(err))
		if isCodeConflict(err) {
			response.ErrorWithDetails(c, 409, "DISCOUNT_CODE_EXISTS", "A discount with this code already exists", nil)
			return
		}
		var invalidCodeErr *discountEntity.InvalidDiscountCodeError
		if errors.As(err, &invalidCodeErr) {
			response.ErrorWithDetails(c, 400, "INVALID_DISCOUNT_CODE", invalidCodeErr.Error(), nil)
			return
		}
		if strings.Contains(err.Error(), "invalid discount type") || strings.Contains(err.Error(), "invalid discount applies_to") {
			response.BadRequest(c, "Invalid request")
			return
		}
		response.InternalServerError(c, "Failed to create discount")
		return
	}

	response.Created(c, discount)
}

func (h *DiscountHandler) UpdateDiscount(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid discount ID")
		return
	}

	var req UpdateDiscountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	value, err := decimal.NewFromString(req.Value.String())
	if err != nil {
		response.BadRequest(c, "Invalid value: must be a valid decimal")
		return
	}

	minPurchase := decimal.Zero
	if req.MinPurchase.String() != "" {
		minPurchase, err = decimal.NewFromString(req.MinPurchase.String())
		if err != nil {
			response.BadRequest(c, "Invalid min_purchase: must be a valid decimal")
			return
		}
	}

	validUntil, err := time.Parse(time.RFC3339, req.ValidUntil)
	if err != nil {
		response.BadRequest(c, "Invalid valid_until: must be ISO8601 timestamp")
		return
	}

	appliesTo := discountEntity.DiscountAppliesTo(req.AppliesTo)
	sellerID := userID

	// Ownership, immutability and existence are enforced by the service on the
	// locked discount row (single authoritative read). The delivery layer only
	// maps the resulting errors.
	var discount *discountEntity.Discount
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var txErr error
		discount, txErr = h.discountService.UpdateDiscount(ctx, tx, discountApp.UpdateDiscountInput{
			ID:              id,
			Code:            req.Code,
			Description:     strings.TrimSpace(req.Description),
			Type:            discountEntity.DiscountType(req.Type),
			Value:           value,
			MinPurchase:     minPurchase,
			AppliesTo:       appliesTo,
			SellerID:        &sellerID,
			ValidUntil:      validUntil,
			TotalUsageLimit: req.TotalUsageLimit,
			IsActive:        req.IsActive,
		})
		return txErr
	})
	if err != nil {
		h.log.Error("Failed to update discount", zap.String("user_id", userID.String()), zap.String("discount_id", id.String()), zap.Error(err))
		var immutableErr *discountEntity.DiscountImmutableFieldError
		if errors.As(err, &immutableErr) {
			response.ErrorWithDetails(c, 409, "DISCOUNT_FIELD_IMMUTABLE", immutableErr.Error(), []string{immutableErr.Field})
			return
		}
		if isCodeConflict(err) {
			response.ErrorWithDetails(c, 409, "DISCOUNT_CODE_EXISTS", "A discount with this code already exists", nil)
			return
		}
		var invalidCodeErr *discountEntity.InvalidDiscountCodeError
		if errors.As(err, &invalidCodeErr) {
			response.ErrorWithDetails(c, 400, "INVALID_DISCOUNT_CODE", invalidCodeErr.Error(), nil)
			return
		}
		if strings.Contains(err.Error(), "forbidden") {
			response.Forbidden(c, "Access denied")
			return
		}
		if strings.Contains(err.Error(), "not found") {
			response.NotFound(c, "Discount not found")
			return
		}
		response.InternalServerError(c, "Failed to update discount")
		return
	}

	response.Success(c, discount)
}

func (h *DiscountHandler) DeactivateDiscount(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid discount ID")
		return
	}

	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		existing, err := h.discountService.GetDiscountByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if existing == nil {
			return errors.New("discount not found")
		}
		if existing.SellerID == nil || *existing.SellerID != userID {
			return errors.New("forbidden: you can only deactivate your own discounts")
		}
		return h.discountService.DeactivateDiscount(ctx, tx, id)
	})
	if err != nil {
		h.log.Error("Failed to deactivate discount", zap.String("user_id", userID.String()), zap.String("discount_id", id.String()), zap.Error(err))
		if strings.Contains(err.Error(), "forbidden") {
			response.Forbidden(c, "Access denied")
			return
		}
		if strings.Contains(err.Error(), "not found") {
			response.NotFound(c, "Discount not found")
			return
		}
		response.InternalServerError(c, "Failed to deactivate discount")
		return
	}

	response.SuccessWithMessage(c, "Discount deactivated successfully", nil)
}

func (h *DiscountHandler) GetDiscountsBySeller(c *gin.Context) {
	ctx := c.Request.Context()

	sellerIDStr := c.Param("sellerId")
	sellerID, err := uuid.Parse(sellerIDStr)
	if err != nil {
		response.BadRequest(c, "Invalid seller ID")
		return
	}

	var discounts []*discountEntity.Discount
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		discounts, err = h.discountService.GetDiscountsBySeller(ctx, tx, sellerID)
		return err
	})
	if err != nil {
		h.log.Error("Failed to get seller discounts", zap.String("seller_id", sellerID.String()), zap.Error(err))
		response.InternalServerError(c, "Failed to retrieve discounts")
		return
	}

	response.Success(c, gin.H{
		"discounts": discounts,
		"count":     len(discounts),
	})
}

func (h *DiscountHandler) ListActiveDiscounts(c *gin.Context) {
	ctx := c.Request.Context()

	var discounts []*discountEntity.Discount
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		discounts, err = h.discountService.ListActiveDiscounts(ctx, tx)
		return err
	})
	if err != nil {
		h.log.Error("Failed to list active discounts", zap.Error(err))
		response.InternalServerError(c, "Failed to retrieve active discounts")
		return
	}

	response.Success(c, gin.H{
		"discounts": discounts,
		"count":     len(discounts),
	})
}
