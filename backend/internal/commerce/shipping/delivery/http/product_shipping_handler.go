package http

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingEntity "github.com/hishumi/backend/internal/commerce/shipping/entity"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// ProductShippingHandler handles HTTP requests for product-shipping operations.
type ProductShippingHandler struct {
	productShippingService *shippingApp.ProductShippingService
	db                     *db.DB
	log                    *zap.Logger
}

// NewProductShippingHandler creates a new ProductShippingHandler.
func NewProductShippingHandler(
	productShippingService *shippingApp.ProductShippingService,
	database *db.DB,
	log *zap.Logger,
) *ProductShippingHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &ProductShippingHandler{
		productShippingService: productShippingService,
		db:                     database,
		log:                    log,
	}
}

// SetProductShippingSetupsRequest holds the request body for setting shipping options.
type SetProductShippingSetupsRequest struct {
	// Canonical wire key shared with the create endpoints: shipping_setup_ids.
	// Pointer so an explicit empty array (clear all) is distinguishable from a
	// missing field. Shipping is optional, so an empty selection is valid.
	ShippingSetupIDs *[]string `json:"shipping_setup_ids" binding:"required"`
}

// GetProductShippingSetups handles GET /api/v1/products/:id/shipping.
//
// Returns the current product-level shipping selection for the owning seller.
// This is the prefill authority for shipping-only edit.
func (h *ProductShippingHandler) GetProductShippingSetups(c *gin.Context) {
	ctx := c.Request.Context()

	productID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid product ID")
		return
	}

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	sellerID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var setups []*shippingEntity.ShippingSetup
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var innerErr error
		setups, innerErr = h.productShippingService.GetProductShippingSetups(
			ctx,
			tx,
			productID,
			sellerID,
		)
		return innerErr
	})
	if err != nil {
		h.writeServiceError(c, "get product shipping options", productID, sellerID, err)
		return
	}

	ids := make([]string, 0, len(setups))
	for _, setup := range setups {
		if setup != nil {
			ids = append(ids, setup.ID.String())
		}
	}

	response.Success(c, gin.H{
		"product_id":         productID.String(),
		"shipping_setup_ids": ids,
	})
}

// SetProductShippingSetups handles PUT /api/v1/products/:id/shipping.
//
// Sets shipping options for a product.
//
// Request body:
// - shipping_setup_ids: Array of shipping option IDs (empty = clear all)
//
// Behavior:
// 1. Parse product ID from path
// 2. Validate ownership and lifecycle; reject active transactions
// 3. Validate selection with the SAME rule as create
// 4. Replace the full product selection (overwrite model)
func (h *ProductShippingHandler) SetProductShippingSetups(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse product ID from path
	productID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid product ID")
		return
	}

	// Get user ID from context (seller)
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	sellerID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	// Parse request body
	var req SetProductShippingSetupsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	if req.ShippingSetupIDs == nil {
		response.BadRequest(c, "shipping_setup_ids is required (use [] to clear)")
		return
	}
	shippingSetupIDs := make([]uuid.UUID, 0, len(*req.ShippingSetupIDs))
	for _, idStr := range *req.ShippingSetupIDs {
		id, err := uuid.Parse(idStr)
		if err != nil {
			response.BadRequest(c, "Invalid shipping_setup_ids format: "+idStr)
			return
		}
		shippingSetupIDs = append(shippingSetupIDs, id)
	}

	// Execute within transaction
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.productShippingService.SetProductShippingSetups(
			ctx,
			tx,
			shippingApp.SetProductShippingSetupsInput{
				ProductID:        productID,
				ShippingSetupIDs: shippingSetupIDs,
				SellerID:         sellerID,
			},
		)
	})

	if err != nil {
		h.writeServiceError(c, "set product shipping options", productID, sellerID, err)
		return
	}

	response.SuccessWithMessage(c, "Shipping options updated successfully", gin.H{
		"product_id":         productID.String(),
		"shipping_setup_ids": *req.ShippingSetupIDs,
		"count":              len(shippingSetupIDs),
	})
}

// writeServiceError maps product-shipping domain failures to honest HTTP
// responses. Business conflicts are 409; invalid selection is 400.
func (h *ProductShippingHandler) writeServiceError(
	c *gin.Context,
	action string,
	productID uuid.UUID,
	sellerID uuid.UUID,
	err error,
) {
	h.log.Error("Failed to "+action,
		zap.String("product_id", productID.String()),
		zap.String("seller_id", sellerID.String()),
		zap.Error(err),
	)

	switch {
	case errors.Is(err, shippingApp.ErrShippingLockedByTransaction):
		response.Error(c, http.StatusConflict, "SHIPPING_LOCKED", err.Error())
	case errors.Is(err, shippingApp.ErrShippingNotEditable):
		response.Error(c, http.StatusConflict, "SHIPPING_NOT_EDITABLE", err.Error())
	case errors.Is(err, shippingApp.ErrInvalidSellableCreateShippingSelection):
		response.Error(c, http.StatusBadRequest, "INVALID_SHIPPING_SELECTION", err.Error())
	case contains(err.Error(), "not found"):
		response.NotFound(c, err.Error())
	case contains(err.Error(), "forbidden"):
		response.Forbidden(c, err.Error())
	default:
		response.InternalServerError(c, "Failed to "+action)
	}
}

// contains checks if a string contains a substring (case-insensitive).
// Shared across seller_shipping_handler.go and this handler for HTTP-layer error-string classification.
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && containsIgnoreCase(s, substr))
}

func containsIgnoreCase(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
