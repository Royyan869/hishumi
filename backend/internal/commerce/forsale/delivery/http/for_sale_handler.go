package http

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	for_saleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	mediarequest "github.com/hishumi/backend/internal/commerce/media/request"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	orderRepo "github.com/hishumi/backend/internal/commerce/order/repository"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	productviewEntity "github.com/hishumi/backend/internal/commerce/productview/entity"
	productviewRepo "github.com/hishumi/backend/internal/commerce/productview/repository"
	commercepromotion "github.com/hishumi/backend/internal/commerce/promotion"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/pkg/blockcheck"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/pkg/sellerdisplay"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/mediastaging"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"go.uber.org/zap"
)

// ForSaleHandler handles HTTP requests for for_sale operations.
type ForSaleHandler struct {
	for_saleService *for_saleApp.ForSaleService
	db              *db.DB
	log             *zap.Logger
	orderRepo       orderRepo.OrderRepository
	// DEAL BINDING (owner truth: deal price valid 24h): resolves THIS
	// viewer's settleable accepted negotiation so the detail CTA can carry
	// `viewer_negotiation_id` into checkout. Consumer-side narrow interface,
	// satisfied by the negotiation repository; nil = binding disabled.
	negotiationLookup negotiationDealLookup
	// CANONICAL PRODUCT VIEW: records one Product View when this detail page
	// is successfully opened by an entitled viewer. Nil = recording disabled.
	productViews  productviewRepo.ProductViewRepository
	createForSale *for_saleApp.CreateForSaleUseCase
	// promotion is the canonical Commerce promotion bridge for the Marketplace
	// For Sale tab. Nil = no promoted sidecar (organic page served unchanged).
	promotion     *commercepromotion.Injector
	identityQuery identityquery.Reader
}

// SetIdentityQuery wires the Identity owner query contract used to resolve
// viewer geography for promotion eligibility.
func (h *ForSaleHandler) SetIdentityQuery(reader identityquery.Reader) {
	h.identityQuery = reader
}

// SetPromotionInjector wires the canonical Commerce promotion bridge. Optional:
// an unwired bridge simply serves organic results.
func (h *ForSaleHandler) SetPromotionInjector(inj *commercepromotion.Injector) {
	h.promotion = inj
}

// negotiationDealLookup is the consumer-side view of the negotiation
// repository needed by the detail wire.
type negotiationDealLookup interface {
	GetAcceptedSessionByResourceAndBuyer(
		ctx context.Context,
		tx db.Tx,
		resourceType negotiationEntity.NegotiationResourceType,
		resourceID, buyerID uuid.UUID,
	) (*negotiationEntity.NegotiationSession, error)
}

// NewForSaleHandler creates a new ForSaleHandler.
func NewForSaleHandler(
	for_saleService *for_saleApp.ForSaleService,
	database *db.DB,
	log *zap.Logger,
	orderRepo orderRepo.OrderRepository,
	negotiationLookup negotiationDealLookup,
	productViews productviewRepo.ProductViewRepository,
) *ForSaleHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &ForSaleHandler{
		for_saleService:   for_saleService,
		db:                database,
		log:               log,
		orderRepo:         orderRepo,
		negotiationLookup: negotiationLookup,
		productViews:      productViews,
	}
}

// SetCreateForSaleUseCase wires application-level creation ownership.
func (h *ForSaleHandler) SetCreateForSaleUseCase(u *for_saleApp.CreateForSaleUseCase) {
	h.createForSale = u
}

// recordProductView records exactly one canonical Product View for a
// successfully opened product detail page.
//
// Canonical exclusions (never counted):
//   - seller opening their own product,
//   - admin/moderator opening a product.
//
// Anonymous and ordinary authenticated viewers are counted. Recording is
// best-effort and runs in its own transaction AFTER the detail read: a
// recording failure is logged and never changes the detail response.
func (h *ForSaleHandler) recordProductView(
	ctx context.Context,
	c *gin.Context,
	productID, sellerID uuid.UUID,
	callerID *uuid.UUID,
) {
	if h.productViews == nil || productID == uuid.Nil {
		return
	}
	// Admin/moderator exclusion (canonical administrative authority).
	if actor := middleware.GetActorFromContext(c); actor != nil && actor.IsAdmin() {
		return
	}
	// Seller self-view exclusion.
	if callerID != nil && *callerID == sellerID {
		return
	}

	event := &productviewEntity.ProductViewEvent{
		ProductID:    productID,
		ViewerUserID: callerID,
	}
	if err := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.productViews.Record(ctx, tx, event)
	}); err != nil {
		h.log.Warn("record product view failed",
			zap.String("product_id", productID.String()),
			zap.Error(err),
		)
	}
}

// writeForSaleAuthorityGateError maps the two separate seller-side gate axes
// to their canonical HTTP contracts: seller authority -> MARKET_AUTHORITY_REQUIRED
// and Commerce restriction -> COMMERCE_RESTRICTED (both 403). Returns false when
// err is neither, so the caller keeps its own mapping.
func writeForSaleAuthorityGateError(c *gin.Context, err error, action string) bool {
	switch {
	case errors.Is(err, auth.ErrCommerceRestricted):
		response.Error(c, http.StatusForbidden, "COMMERCE_RESTRICTED",
			"Your account has an active commerce restriction. Please wait for the restriction to expire.")
		return true
	case errors.Is(err, auth.ErrMarketAuthorityRequired):
		response.MarketAuthorityRequired(c, "Active seller subscription required to "+action)
		return true
	default:
		return false
	}
}

// CreateForSaleRequest holds the request body for creating a for_sale.
type CreateForSaleRequest struct {
	// ProductID (optional) — Product identity reuse. When set, the new
	// For Sale attaches to an existing Product owned by the seller.
	// When omitted, a Product is minted inline from the item fields below.
	ProductID *string `json:"product_id"`
	// Title and description share the canonical product-content bounds with
	// Auction (title 1..200, description optional max 5000). See
	// productentity.ValidateCreateProductContent for the required koi fields.
	Title       string `json:"title" binding:"required,min=1,max=200"`
	Description string `json:"description" binding:"max=5000"`
	// Floor: Rp 10.000 minor units (owner decision, entity.MinPricePerUnit).
	Price int64 `json:"price" binding:"required,min=10000"`
	// InventoryModel is the seller's persistent model choice. It is REQUIRED:
	// the backend never infers it from quantity.
	InventoryModel string `json:"inventory_model" binding:"required,oneof=unique inventory"`
	// Quantity is the initial stock. Unique requires exactly 1 (omitted means
	// 1); inventory requires an explicit quantity >= 1.
	Quantity           *int    `json:"quantity" binding:"omitempty,min=1"`
	NegotiationEnabled bool    `json:"negotiation_enabled"`
	ChatRoomID         *string `json:"chat_room_id"`
	Visibility         string  `json:"visibility"`
	// Optional product content
	MediaURLs     []string                    `json:"media_urls"`
	Media         []mediarequest.MediaRequest `json:"media,omitempty"`
	VarietyID     *string                     `json:"variety_id"`
	VarietyCustom *string                     `json:"variety_custom"`
	SizeCM        *int                        `json:"size_cm"`
	AgeMonths     *int                        `json:"age_months"`
	Gender        *string                     `json:"gender"`
	Breeder       *string                     `json:"breeder"`
	Bloodline     *string                     `json:"bloodline"`
	Certificates  []string                    `json:"certificates"`
	// Shipping selection (OWNER CANONICAL: optional — empty publishes anyway;
	// delivery is covered via a manual shipping quote. A non-empty selection
	// is still validated for ownership + active coverage.)
	ShippingSetupIDs []string `json:"shipping_setup_ids" binding:"omitempty,dive,uuid"`
	// Shipping readiness
	PreparationTime *string `json:"preparation_time" binding:"omitempty,oneof=1_3_days 4_7_days 8_15_days"`
}

func parseRequestedVisibility(raw string) (*entity.ForSaleVisibility, error) {
	if raw == "" {
		return nil, nil
	}
	v := entity.ForSaleVisibility(raw)
	if !v.IsValid() {
		return nil, fmt.Errorf("invalid visibility")
	}
	return &v, nil
}

// clientSuppliedCreationAuthority rejects request fields that would compete
// with authenticated identity or persisted Chat membership. They are not part
// of the creation DTO and must never become an alternate source of authority.
func clientSuppliedCreationAuthority(raw []byte) (string, bool) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return "", false // The normal request binder reports malformed JSON.
	}
	for _, field := range []string{
		"seller_id", "buyer_id", "recipient_buyer_id", "participant_ids",
		"participants", "from_chat", "room_type", "is_direct",
	} {
		if _, exists := fields[field]; exists {
			return field, true
		}
	}
	return "", false
}

// resolveCreateInventoryModel validates the explicit model/quantity pair.
//
// The model is a required business fact, never inferred from quantity:
//   - unique + quantity omitted/1 -> valid unique item
//   - inventory + quantity >= 1   -> valid stock-managed listing
//   - unique + quantity > 1       -> rejected
//   - inventory + quantity omitted -> rejected
func resolveCreateInventoryModel(
	rawModel string,
	quantity *int,
) (entity.InventoryModel, int, error) {
	model, err := entity.ParseInventoryModel(rawModel)
	if err != nil {
		return "", 0, err
	}

	resolvedQuantity := 1
	if quantity != nil {
		resolvedQuantity = *quantity
	}
	if resolvedQuantity < 1 {
		return "", 0, &entity.InvalidQuantityError{Amount: resolvedQuantity}
	}
	if model == entity.InventoryModelUnique && resolvedQuantity != 1 {
		return "", 0, &entity.InvalidInventoryModelError{
			Model:    string(model),
			Quantity: resolvedQuantity,
			Reason:   fmt.Sprintf("unique inventory model requires quantity 1, got %d", resolvedQuantity),
		}
	}
	if model == entity.InventoryModelInventory && quantity == nil {
		return "", 0, &entity.InvalidInventoryModelError{
			Model:  string(model),
			Reason: "inventory model requires explicit quantity",
		}
	}
	return model, resolvedQuantity, nil
}

// CreateForSale handles POST /api/v1/for_sales
//
// Creates a new for_sale for the authenticated seller.
//
// Request body:
//   - title: ForSale title
//   - description: ForSale description
//   - price: Price per unit (in minor currency unit)
//   - inventory_model: REQUIRED "unique" or "inventory" (never inferred)
//   - quantity: Initial stock. Unique requires exactly 1 (omitted means 1);
//     inventory requires an explicit quantity >= 1.
//   - negotiation_enabled: Whether negotiation is allowed
//
// Headers:
// - Idempotency-Key: Optional key for safe retries (recommended for mobile clients)
//
// Returns created for_sale.
func (h *ForSaleHandler) CreateForSale(c *gin.Context) {
	ctx := c.Request.Context()

	// Get user ID from context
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

	// Reject any request body carrying a legacy for_sale_id/for_saleId alias.
	// The legacy "attach to for_sale" shape is rejected. An explicit
	// product_id (Product identity reuse) IS supported and parsed below.
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	if bytes.Contains(rawBody, []byte(`"for_sale_id"`)) || bytes.Contains(rawBody, []byte(`"for_saleId"`)) {
		response.BadRequest(c, "legacy for_sale_id field is not supported; use product_id for Product reuse or inline product fields")
		return
	}
	if bytes.Contains(rawBody, []byte(`"listing_id"`)) || bytes.Contains(rawBody, []byte(`"listingId"`)) {
		response.BadRequest(c, "legacy listing_id/listingId field is not supported; use product_id for Product reuse or inline product fields")
		return
	}
	if field, found := clientSuppliedCreationAuthority(rawBody); found {
		response.BadRequest(c, field+" is not supported; creation authority is resolved by the server")
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(rawBody))

	// Parse request body
	var req CreateForSaleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Idempotency (creation-intent identity): the SAME client key + SAME
	// payload across retries of one intent returns the SAME for_sale.
	// Claim happens INSIDE the create transaction via the canonical
	// idempotency repository (DB UNIQUE on idempotency_key) so two
	// concurrent same-key requests cannot both create. A same key with a
	// DIFFERENT payload fingerprint is a 409 conflict.
	idempotencyKey := c.GetHeader("Idempotency-Key")
	var fingerprint string
	if idempotencyKey != "" {
		sum := sha256.Sum256(rawBody)
		fingerprint = hex.EncodeToString(sum[:])
	}

	// Parse shipping selection IDs (optional — a listing may be created with
	// or without options; delivery without options is covered via quote).
	shippingSetupIDs := make([]uuid.UUID, 0, len(req.ShippingSetupIDs))
	for _, raw := range req.ShippingSetupIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.BadRequest(c, "Invalid shipping_setup_ids format")
			return
		}
		shippingSetupIDs = append(shippingSetupIDs, id)
	}

	// Parse optional product_id for Product identity reuse.
	var productID *uuid.UUID
	if req.ProductID != nil && *req.ProductID != "" {
		if id, err := uuid.Parse(*req.ProductID); err == nil {
			productID = &id
		} else {
			response.BadRequest(c, "Invalid product_id format")
			return
		}
	}

	// Resolve write-side media before the transaction: typed XOR legacy.
	media, verr := mediarequest.ResolveProductMedia(req.Media, req.MediaURLs)
	if verr != nil {
		response.Error(c, 400, verr.Code, verr.Message)
		return
	}

	// Required product-content contract for the inline-mint path (no
	// product_id reuse): variety source (variety_id XOR variety_custom),
	// size, gender, and >=1 media. When a product_id IS reused the Product
	// already exists with validated content, so these fields are not
	// re-required here.
	if productID == nil {
		if err := productentity.ValidateCreateProductContent(req.VarietyID, req.VarietyCustom, req.SizeCM, req.AgeMonths, req.Gender, len(media)); err != nil {
			response.Error(c, http.StatusBadRequest, "INVALID_PRODUCT_CONTENT", err.Error())
			return
		}
	} else if err := productentity.ValidateGenderOptional(req.Gender); err != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_PRODUCT_CONTENT", err.Error())
		return
	}

	// Preparation time defaults when absent; an explicitly invalid value is
	// rejected here (never silently normalized) with a 400 the client can fix.
	if req.PreparationTime != nil {
		if pt := entity.PreparationTime(*req.PreparationTime); !pt.IsValid() {
			response.Error(c, http.StatusBadRequest, "INVALID_PREPARATION_TIME", "invalid preparation_time: allowed 1_3_days, 4_7_days, 8_15_days")
			return
		}
	}

	var chatRoomID *uuid.UUID
	if req.ChatRoomID != nil {
		id, parseErr := uuid.Parse(*req.ChatRoomID)
		if parseErr != nil {
			response.BadRequest(c, "Invalid chat_room_id format")
			return
		}
		chatRoomID = &id
	}
	requestedVisibility, visibilityErr := parseRequestedVisibility(req.Visibility)
	if visibilityErr != nil {
		response.BadRequest(c, "Invalid visibility")
		return
	}
	// Explicit inventory model/quantity contract. The model is never inferred
	// from quantity, and a unique listing can never start with stock > 1.
	inventoryModel, quantity, modelErr := resolveCreateInventoryModel(req.InventoryModel, req.Quantity)
	if modelErr != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_INVENTORY_MODEL", modelErr.Error())
		return
	}

	// Execute through application use case.
	var for_sale *entity.ForSale
	preparationTime := entity.PreparationTime1To3Days
	if req.PreparationTime != nil {
		preparationTime = entity.PreparationTime(*req.PreparationTime)
	}
	mediaURLs := make([]string, 0, len(req.Media)+len(req.MediaURLs))
	for _, m := range req.Media {
		mediaURLs = append(mediaURLs, m.URL)
	}
	mediaURLs = append(mediaURLs, req.MediaURLs...)
	if h.createForSale == nil {
		response.InternalServerError(c, "Create for_sale use case not configured")
		return
	}
	for_sale, err = h.createForSale.Execute(ctx, for_saleApp.CreateForSaleInput{
		SellerID: sellerID, IdempotencyKey: idempotencyKey, Fingerprint: fingerprint,
		MediaURLs: mediaURLs,
		Command: for_saleApp.CreateForSaleCommand{
			SellerID: sellerID, ProductID: productID, Title: req.Title, Description: req.Description,
			Media: media, VarietyID: req.VarietyID, VarietyCustom: req.VarietyCustom, SizeCM: req.SizeCM,
			AgeMonths: req.AgeMonths, Gender: req.Gender, Breeder: req.Breeder, Bloodline: req.Bloodline,
			Certificates: req.Certificates, PricePerUnit: money.New(req.Price), InventoryModel: inventoryModel,
			QuantityAvailable: quantity, NegotiationEnabled: req.NegotiationEnabled, ChatRoomID: chatRoomID,
			RequestedVisibility: requestedVisibility, ShippingSetupIDs: shippingSetupIDs, PreparationTime: preparationTime,
		},
	})

	if err != nil {
		if errors.Is(err, for_saleApp.ErrCreateForSaleIdempotencyConflict) {
			response.Error(c, http.StatusConflict, "IDEMPOTENCY_CONFLICT",
				"Idempotency-Key already used with a different payload")
			return
		}
		if mediastaging.IsStagingExpired(err) {
			response.Error(c, http.StatusBadRequest, "MEDIA_STAGING_EXPIRED",
				"Media staged for this creation intent has expired; re-upload and retry")
			return
		}
		h.log.Error("Failed to create for_sale",
			zap.String("seller_id", sellerID.String()),
			zap.Error(err),
		)
		// The create transaction applies the canonical market/publish gates,
		// so the typed gate errors must surface as machine-readable codes
		// (never 400/500).
		if writeForSaleAuthorityGateError(c, err, "create for_sales") {
			return
		}
		if errors.Is(err, for_saleApp.ErrSellerOriginNotConfigured) {
			response.Error(c, http.StatusBadRequest, "SELLER_ORIGIN_NOT_CONFIGURED",
				"ForSale tidak bisa dibuat: atur alamat utama akun terlebih dahulu.")
			return
		}
		response.BadRequest(c, err.Error())
		return
	}

	// ONE response contract for fresh create AND idempotent replay.
	response.Created(c, for_saleToResponse(for_sale, sellerID))
}

// UpdateForSaleRequest holds the request body for updating a for_sale.
//
// Quantity is intentionally excluded — stock mutations follow canonical paths:
//   - ReduceQuantity: order creation (via OrderCreationService)
//   - RestoreQuantity: order cancel/expire (via OrderCompletionService)
//
// The handler does NOT bypass domain authority for quantity.
type UpdateForSaleRequest struct {
	Title              *string `json:"title"`
	Description        *string `json:"description"`
	Price              *int64  `json:"price" binding:"omitempty,min=10000"`
	NegotiationEnabled *bool   `json:"negotiation_enabled"`
	// Status is retained ONLY so a stale client gets an explicit rejection.
	// Visibility/status transitions are never performed by PUT: Publish is a
	// dedicated endpoint and lifecycle changes use their own canonical paths.
	Status *string `json:"status" binding:"omitempty,oneof=active withdrawn sold"`
	// Optional koi-specific fields
	MediaURLs    *[]string                    `json:"media_urls"`
	Media        *[]mediarequest.MediaRequest `json:"media,omitempty"`
	Variety      *string                      `json:"variety"`
	SizeCM       *int                         `json:"size_cm"`
	AgeMonths    *int                         `json:"age_months"`
	Gender       *string                      `json:"gender"`
	Breeder      *string                      `json:"breeder"`
	Bloodline    *string                      `json:"bloodline"`
	Certificates *[]string                    `json:"certificates"`
	// Shipping readiness
	PreparationTime *string `json:"preparation_time" binding:"omitempty,oneof=1_3_days 4_7_days 8_15_days"`
}

// UpdateForSale handles PUT /api/v1/for_sales/:id
//
// Only the for_sale owner can update, and no field is mutable anymore:
// every persisted for_sale is live (LIVE_IMMUTABLE). Visibility is changed
// only by the dedicated publish endpoint; lifecycle mutations never travel
// through this endpoint — withdrawal uses DELETE, stock uses the order paths.
func (h *ForSaleHandler) UpdateForSale(c *gin.Context) {
	ctx := c.Request.Context()

	// Get for_sale ID
	for_saleID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid for_sale ID")
		return
	}

	// Get user ID from context
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	callerID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	// Parse request body
	var req UpdateForSaleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Resolve write-side media before the transaction: typed XOR legacy.
	var updateTyped []mediarequest.MediaRequest
	if req.Media != nil {
		updateTyped = *req.Media
	}
	var updateLegacy []string
	if req.MediaURLs != nil {
		updateLegacy = *req.MediaURLs
	}
	updateMedia, updateVerr := mediarequest.ResolveProductMedia(updateTyped, updateLegacy)
	if updateVerr != nil {
		response.Error(c, 400, updateVerr.Code, updateVerr.Message)
		return
	}
	var updateMediaPtr *[]productentity.ProductMedia
	if req.MediaURLs != nil || req.Media != nil {
		updateMediaPtr = &updateMedia
	}

	// No status may travel through this endpoint: there is no draft/edit state
	// and visibility changes only through the dedicated publish endpoint.
	// Withdrawal uses DELETE, stock uses the order paths.
	if req.Status != nil {
		response.BadRequest(c, "status change via update not allowed; use the dedicated lifecycle endpoint")
		return
	}

	var updatedForSale *entity.ForSale
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// Check if request contains seller-controlled content fields.
		hasContent := req.Title != nil || req.Description != nil || req.Price != nil || req.NegotiationEnabled != nil ||
			req.MediaURLs != nil || req.Media != nil || req.Variety != nil || req.SizeCM != nil || req.AgeMonths != nil ||
			req.Gender != nil || req.Breeder != nil || req.Bloodline != nil || req.Certificates != nil ||
			req.PreparationTime != nil

		if !hasContent {
			return fmt.Errorf("no fields to update")
		}

		// Content edit via the canonical seller-edit authority — which rejects
		// every persisted for_sale (live immutability, no draft/edit state).
		input := for_saleApp.UpdateSellerInput{
			ForSaleID:          for_saleID,
			SellerID:           callerID,
			Title:              req.Title,
			Description:        req.Description,
			Price:              req.Price,
			NegotiationEnabled: req.NegotiationEnabled,
			Media:              updateMediaPtr,
			SizeCM:             req.SizeCM,
			AgeMonths:          req.AgeMonths,
			Gender:             req.Gender,
			Breeder:            req.Breeder,
			Bloodline:          req.Bloodline,
			Certificates:       req.Certificates,
			PreparationTime:    req.PreparationTime,
		}
		saved, err := h.for_saleService.UpdateSeller(ctx, tx, input)
		if err != nil {
			return err
		}
		updatedForSale = saved
		return nil
	})

	if err != nil {
		h.log.Error("Failed to update for_sale",
			zap.String("for_sale_id", for_saleID.String()),
			zap.Error(err),
		)
		// Canonical live immutability
		if errors.Is(err, entity.ErrLiveImmutable) {
			response.Error(c, http.StatusConflict, "LIVE_IMMUTABLE",
				"ForSale is live (active/sold/withdrawn) — seller edit forbidden.")
			return
		}
		// Check for specific error types
		errMsg := err.Error()
		if errMsg == "forbidden: you can only update your own for_sales" {
			response.Forbidden(c, "You can only update your own for_sales")
			return
		}
		if writeForSaleAuthorityGateError(c, err, "update for_sales") {
			return
		}
		if strings.Contains(errMsg, "cannot update for_sale with status") {
			response.BadRequest(c, errMsg)
			return
		}
		if strings.Contains(errMsg, "title must be") || strings.Contains(errMsg, "description must be") || strings.Contains(errMsg, "certificate") || strings.Contains(errMsg, "preparation_time") {
			response.BadRequest(c, errMsg)
			return
		}
		response.InternalServerError(c, "Failed to update for_sale")
		return
	}

	response.Success(c, for_saleToResponse(updatedForSale, callerID))
}

// GetForSale handles GET /api/v1/for_sales/:id
//
// Retrieves a for_sale by ID.
// Public for_sales are accessible according to existing public lifecycle rules.
// Private for_sales are accessible only to the seller or exact recipient.
func (h *ForSaleHandler) GetForSale(c *gin.Context) {
	// The response contains viewer-scoped private data and capabilities. Never
	// allow a shared or browser cache to reuse it for a different viewer.
	c.Header("Cache-Control", "private, no-store")
	ctx := c.Request.Context()

	// Get for_sale ID
	for_saleID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid for_sale ID")
		return
	}

	// Get caller ID (optional - for auth check)
	var callerID *uuid.UUID
	if userIDVal, exists := c.Get("user_id"); exists {
		if id, ok := userIDVal.(uuid.UUID); ok {
			callerID = &id
		}
	}

	var for_sale *entity.ForSale
	var authorized bool
	var sellerInfo sellerdisplay.Info
	var publicOriginLine string
	// Seller's explicitly shared map location (nil = not shared).
	var publicMapLocation *addressEntity.PublicMapLocation
	// DEAL BINDING slot for this viewer (nil = no settleable deal).
	var viewerNegotiationID *uuid.UUID
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		for_sale, err = h.for_saleService.GetByID(ctx, tx, for_saleID)
		if err != nil {
			return err
		}

		// Block enforcement: hide for_sale from blocked seller's viewer
		if callerID != nil && for_sale.SellerID != *callerID {
			blocked, blockErr := blockcheck.IsBidirectionallyBlocked(ctx, tx, *callerID, for_sale.SellerID)
			if blockErr != nil {
				h.log.Warn("block check failed, fail-open", zap.Error(blockErr))
			}
			if blocked {
				return fmt.Errorf("blocked")
			}
		}

		// Phase 5 Stage 1 — hydrate additive seller convergence fields
		// (seller_username/seller_farm_name/seller_avatar_url) inside
		// the same transaction. Single query; no N+1. Non-fatal: failure
		// leaves seller display empty and is logged for observability.
		var hydrErr error
		sellerInfo, hydrErr = sellerdisplay.FetchOne(ctx, tx, for_sale.SellerID)
		if hydrErr != nil {
			h.log.Warn("for_sale seller display hydration failed, continuing with empty identity",
				zap.String("for_sale_id", for_saleID.String()),
				zap.String("side", "seller"),
				zap.Error(hydrErr),
			)
		}
		viewerUUID := uuid.Nil
		if callerID != nil {
			viewerUUID = *callerID
		}
		authorized = commerceshared.EvaluateForSaleViewAccess(commerceshared.ForSaleViewAccessInput{
			ViewerID:         viewerUUID,
			SellerID:         for_sale.SellerID,
			RecipientBuyerID: for_sale.RecipientBuyerID,
			Status:           string(for_sale.Status),
			Visibility:       string(for_sale.Visibility),
			Seller: commerceshared.SellerAccessSnapshot{
				AccountStatus: sellerInfo.AccountStatus,
				IsDeleted:     sellerInfo.IsDeleted,
			},
		})
		if !authorized {
			return nil
		}

		// Buyer-facing seller origin (city, province of the seller's primary
		// address), resolved in the same transaction as the seller block so the
		// detail card renders identity + origin from one read.
		publicOriginLine = h.for_saleService.PublicOriginLine(ctx, tx, for_sale)
		publicMapLocation = h.for_saleService.PublicMapLocation(ctx, tx, for_sale)

		// DEAL BINDING (owner truth): resolve THIS viewer's settleable
		// accepted session in the SAME transaction — fail-open: a lookup
		// problem never blocks the detail, it only omits the binding.
		if callerID != nil && h.negotiationLookup != nil {
			session, negErr := h.negotiationLookup.GetAcceptedSessionByResourceAndBuyer(
				ctx,
				tx,
				negotiationEntity.NegotiationResourceForSale,
				for_saleID,
				*callerID,
			)
			if negErr != nil {
				h.log.Warn("negotiation binding lookup failed, fail-open", zap.Error(negErr))
			} else {
				viewerNegotiationID = viewerNegotiationBinding(session)
			}
		}

		return nil
	})

	if err != nil {
		if err.Error() == "blocked" {
			response.NotFound(c, "ForSale not found")
			return
		}
		h.log.Error("Failed to get for_sale",
			zap.String("for_sale_id", for_saleID.String()),
			zap.Error(err),
		)
		response.NotFound(c, "ForSale not found")
		return
	}
	if !authorized {
		response.NotFound(c, "ForSale not found")
		return
	}

	if !respondForSaleDetail(c, for_sale, sellerInfo, publicOriginLine, publicMapLocation, viewerNegotiationID, callerID) {
		return
	}
	// CANONICAL PRODUCT VIEW: the detail page resolved successfully for an
	// entitled viewer. Record exactly one view (identity = Product).
	h.recordProductView(ctx, c, for_sale.ProductID, for_sale.SellerID, callerID)
}

// respondForSaleDetail constructs the protected detail projection after
// GetForSale has applied the canonical view-access evaluator.
func respondForSaleDetail(
	c *gin.Context,
	for_sale *entity.ForSale,
	sellerInfo sellerdisplay.Info,
	publicOriginLine string,
	publicMapLocation *addressEntity.PublicMapLocation,
	viewerNegotiationID *uuid.UUID,
	callerID *uuid.UUID,
) bool {
	resp := forSaleToDetailResponseWithViewerCapabilities(for_sale, sellerInfo, publicOriginLine, publicMapLocation, callerID)
	// Detail-only binding slot (mirrors viewer_capabilities): present ONLY
	// when the viewer holds a settleable deal for this listing.
	if viewerNegotiationID != nil {
		resp["viewer_negotiation_id"] = viewerNegotiationID.String()
	}
	response.Success(c, resp)
	return true
}

// DeleteForSale handles DELETE /api/v1/for_sales/:id
//
// Withdraws a for_sale from sale.
// Only the for_sale owner can withdraw their for_sale.
// This transitions the for_sale status to "withdrawn".
func (h *ForSaleHandler) DeleteForSale(c *gin.Context) {
	ctx := c.Request.Context()

	// Get for_sale ID
	for_saleID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid for_sale ID")
		return
	}

	// Get user ID from context
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	callerID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// Get the for_sale first for ownership check
		for_sale, err := h.for_saleService.GetByID(ctx, tx, for_saleID)
		if err != nil {
			return err
		}

		// Authorization check: only the seller can withdraw their for_sale
		if for_sale.SellerID != callerID {
			return fmt.Errorf("forbidden: you can only withdraw your own for_sales")
		}

		// Withdraw the for_sale
		return h.for_saleService.Withdraw(ctx, tx, for_saleID)
	})

	if err != nil {
		h.log.Error("Failed to withdraw for_sale",
			zap.String("for_sale_id", for_saleID.String()),
			zap.Error(err),
		)
		// Check if it's a forbidden error
		if err.Error() == "forbidden: you can only withdraw your own for_sales" {
			response.Forbidden(c, "You can only withdraw your own for_sales")
			return
		}
		response.InternalServerError(c, "Failed to withdraw for_sale")
		return
	}

	response.SuccessWithMessage(c, "ForSale withdrawn successfully", nil)
}

// PublishForSale handles POST /api/v1/for-sale/:id/publish.
//
// This is the canonical Private → Public transition. The server decides the
// transition and the actor identity: the request body is empty and can never
// supply a seller ID, recipient buyer ID, or a free visibility target.
//
// Only the listing's owning seller may publish. The transition, the outbox
// event, and the row lock are one transaction; a repeated publish is a 409 and
// never produces a second side effect.
func (h *ForSaleHandler) PublishForSale(c *gin.Context) {
	ctx := c.Request.Context()

	for_saleID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid for_sale ID")
		return
	}

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	callerID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var published *entity.ForSale
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var pubErr error
		published, pubErr = h.for_saleService.Publish(ctx, tx, for_saleApp.PublishForSaleInput{
			ForSaleID: for_saleID,
			SellerID:  callerID,
		})
		return pubErr
	})

	if err != nil {
		switch {
		case errors.Is(err, entity.ErrForSaleNotFound):
			response.NotFound(c, "ForSale not found")
		case errors.Is(err, for_saleApp.ErrForSalePublishForbidden):
			response.Forbidden(c, "You can only publish your own for_sales")
		case errors.Is(err, entity.ErrForSalePublishConflict):
			response.Error(c, http.StatusConflict, "CONFLICT",
				"ForSale is not a private listing and cannot be published")
		case errors.Is(err, auth.ErrMarketAuthorityRequired), errors.Is(err, auth.ErrCommerceRestricted):
			writeForSaleAuthorityGateError(c, err, "publish for_sales")
		default:
			h.log.Error("Failed to publish for_sale",
				zap.String("for_sale_id", for_saleID.String()),
				zap.Error(err),
			)
			response.InternalServerError(c, "Failed to publish for_sale")
		}
		return
	}

	response.Success(c, for_saleToResponse(published, callerID))
}

// RelistForSale handles POST /api/v1/for-sale/:id/relist.
//
// This is the canonical Withdrawn → Active transition. The server decides the
// transition and the actor identity: the request body is empty and can never
// supply a seller ID or a free status target. The listing identity (row, ID)
// is preserved; visibility is untouched.
//
// Only the listing's owning seller may relist. Sold listings are never
// relistable. Commerce restriction and market authority are enforced inside
// the transaction. A repeated relist of an active listing is a 409 and never
// produces a second side effect.
func (h *ForSaleHandler) RelistForSale(c *gin.Context) {
	ctx := c.Request.Context()

	for_saleID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid for_sale ID")
		return
	}

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	callerID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var relisted *entity.ForSale
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var relistErr error
		relisted, relistErr = h.for_saleService.Relist(ctx, tx, for_saleApp.RelistForSaleInput{
			ForSaleID: for_saleID,
			SellerID:  callerID,
		})
		return relistErr
	})

	if err != nil {
		switch {
		case errors.Is(err, entity.ErrForSaleNotFound):
			response.NotFound(c, "ForSale not found")
		case errors.Is(err, for_saleApp.ErrForSalePublishForbidden):
			response.Forbidden(c, "You can only relist your own for_sales")
		case errors.Is(err, entity.ErrForSalePublishConflict):
			response.Error(c, http.StatusConflict, "CONFLICT",
				"ForSale cannot be relisted in its current state")
		case errors.Is(err, auth.ErrMarketAuthorityRequired), errors.Is(err, auth.ErrCommerceRestricted):
			writeForSaleAuthorityGateError(c, err, "relist for_sales")
		default:
			h.log.Error("Failed to relist for_sale",
				zap.String("for_sale_id", for_saleID.String()),
				zap.Error(err),
			)
			response.InternalServerError(c, "Failed to relist for_sale")
		}
		return
	}

	response.Success(c, for_saleToResponse(relisted, callerID))
}

// ListForSalesRequest holds the query parameters for ListForSales.
//
// There is deliberately NO sort surface: public discovery ordering is
// backend-authoritative (newest first, `created_at DESC, id DESC`). A
// validated-but-unapplied `sort` parameter is a phantom capability and was
// removed as part of the S2 discovery convergence.
type ListForSalesRequest struct {
	Page             int    `form:"page" binding:"omitempty,min=1"`
	Limit            int    `form:"limit" binding:"omitempty,min=1,max=100"`
	SellerID         string `form:"seller_id" binding:"omitempty,uuid"`
	IncludeWithdrawn bool   `form:"include_withdrawn"` // Include withdrawn for_sales (default: false)
}

// ListForSales handles GET /api/v1/for-sale
//
// Query parameters:
// - page (optional): Page number for pagination (default: 1)
// - limit (optional): Number of results per page (default: 20, max: 100)
// - seller_id (optional): Filter by seller ID (UUID)
// - include_withdrawn (optional): Include withdrawn for_sales in seller view (default: false)
//
// Ordering is fixed: newest first with `id` as a deterministic tie-breaker so
// pagination cannot drift across pages.
//
// Response:
//   - for_sales: Array of for_sale items
//   - page: Current page number
//   - limit: Results per page
//   - total: Exact number of eligible rows for the current filter (a real
//     COUNT over the same predicate as the page query, never a page length)
//   - has_more: true iff another page exists past this one
func (h *ForSaleHandler) ListForSales(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse query parameters
	var req ListForSalesRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Set defaults
	page := req.Page
	if page <= 0 {
		page = 1
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	offset := (page - 1) * limit

	// Get optional seller filter
	var sellerID *uuid.UUID
	if req.SellerID != "" {
		id, err := uuid.Parse(req.SellerID)
		if err != nil {
			response.BadRequest(c, "Invalid seller_id format")
			return
		}
		sellerID = &id
	}

	// Extract viewer ID (optional — anonymous viewers see all)
	var viewerID uuid.UUID
	if userIDVal, exists := c.Get("user_id"); exists {
		if id, ok := userIDVal.(uuid.UUID); ok {
			viewerID = id
		}
	}

	// Block enforcement: if filtering by seller_id and viewer has blocked that seller,
	// return empty results (the seller is invisible to this viewer).
	if sellerID != nil && viewerID != uuid.Nil && *sellerID != viewerID {
		var blocked bool
		_ = h.db.WithTx(ctx, func(tx db.Tx) error {
			var err error
			blocked, err = blockcheck.IsBidirectionallyBlocked(ctx, tx, viewerID, *sellerID)
			return err
		})
		if blocked {
			// Same envelope shape as the normal path: a blocked seller has no
			// eligible rows, so `total` is 0 and there is no continuation.
			response.Success(c, gin.H{
				"for_sales": []map[string]interface{}{},
				"page":      page,
				"limit":     limit,
				"total":     0,
				"has_more":  false,
			})
			return
		}
	}

	// Execute query within transaction
	var for_sales []*entity.ForSale
	var sellerInfoByID map[uuid.UUID]sellerdisplay.Info
	var total int
	var err error

	txErr := h.db.WithTx(ctx, func(tx db.Tx) error {
		if sellerID != nil {
			// Owner-only inventory branch: full history (active/sold;
			// withdrawn excluded by default). Anonymous/non-owner callers must
			// never reach the seller-inventory query — they get the public
			// seller page (active + in-stock only).
			isOwner := viewerID != uuid.Nil && *sellerID == viewerID
			if isOwner {
				for_sales, err = h.for_saleService.GetBySellerIDPaginated(ctx, tx, *sellerID, limit, offset, req.IncludeWithdrawn)
				if err == nil {
					total, err = h.for_saleService.CountBySellerIDPaginated(ctx, tx, *sellerID, req.IncludeWithdrawn)
				}
			} else {
				for_sales, err = h.for_saleService.GetPublicBySellerID(ctx, tx, *sellerID, limit, offset)
				if err == nil {
					total, err = h.for_saleService.CountPublicBySellerID(ctx, tx, *sellerID)
				}
			}
		} else {
			// Get public for_sales (always excludes withdrawn)
			for_sales, err = h.for_saleService.GetPublic(ctx, tx, limit, offset)
			if err == nil {
				total, err = h.for_saleService.CountPublic(ctx, tx)
			}
		}
		if err != nil {
			return err
		}

		// Block enforcement: post-fetch filter for general for_sale browse.
		// Remove for_sales from sellers that the viewer has blocked.
		//
		// `total` is NOT rewritten here: it is the exact eligible-catalogue
		// count over the same predicate as the page query, computed before
		// this viewer-specific visibility layer. Shrinking it to the visible
		// page length is exactly the dishonest metadata this convergence
		// removed.
		if viewerID != uuid.Nil && sellerID == nil {
			sellerIDs := make([]uuid.UUID, 0, len(for_sales))
			for _, l := range for_sales {
				sellerIDs = append(sellerIDs, l.SellerID)
			}
			blockedSet, _ := blockcheck.BlockedSet(ctx, tx, viewerID, sellerIDs)
			if len(blockedSet) > 0 {
				filtered := make([]*entity.ForSale, 0, len(for_sales))
				for _, l := range for_sales {
					if !blockedSet[l.SellerID] {
						filtered = append(filtered, l)
					}
				}
				for_sales = filtered
			}
		}

		// Phase 5 Stage 1 — batch-hydrate additive seller convergence
		// fields. One query for all for_sales on the page; no N+1.
		// Non-fatal: failure leaves seller display empty for the page and
		// is logged for observability.
		sellerIDs := make([]uuid.UUID, 0, len(for_sales))
		for _, l := range for_sales {
			sellerIDs = append(sellerIDs, l.SellerID)
		}
		var hydrErr error
		sellerInfoByID, hydrErr = sellerdisplay.FetchMany(ctx, tx, sellerIDs)
		if hydrErr != nil {
			h.log.Warn("for_sale list seller display hydration failed, serving page with empty identity",
				zap.Int("seller_count", len(sellerIDs)),
				zap.Error(hydrErr),
			)
		}

		return nil
	})

	if txErr != nil {
		h.log.Error("Failed to list for_sales",
			zap.Error(txErr),
		)
		response.InternalServerError(c, "Failed to retrieve for_sales")
		return
	}

	// Convert to response format
	items := make([]map[string]interface{}, 0, len(for_sales))
	for _, for_sale := range for_sales {
		resp := for_saleToResponseWithSeller(for_sale, sellerInfoByID[for_sale.SellerID], &viewerID)
		items = append(items, resp)
	}

	// has_more is derived from the exact eligible count, not from whether
	// this page happened to come back full.
	hasMore := offset+limit < total

	// CANONICAL COMMERCE PROMOTION BRIDGE (Marketplace For Sale tab).
	// The organic list is untouched; the bridge returns a `promoted_items`
	// sidecar with an explicit inject_at index. Anonymous viewers receive
	// nothing (a Delivery Ticket binds a viewer identity). Fail-open for
	// delivery, fail-closed for billing: if anything errors, the page is
	// served organically.
	//
	// GEOGRAPHY: resolved from the SAME canonical authority the Feed uses
	// (viewercontext.ResolveViewerGeography over the primary address). An
	// unhydrated overlay fails closed inside the bridge — never treated as
	// nationwide.
	var geo viewercontext.GeographyOverlay
	if viewerID != uuid.Nil {
		geo = viewercontext.ResolveViewerGeography(ctx, h.identityQuery, nil, viewerID)
	}
	promoted := h.promotion.Inject(
		ctx,
		viewerID,
		geo,
		commercepromotion.PlacementForSale,
		len(items),
	)

	payload := gin.H{
		"for_sales": items,
		"page":      page,
		"limit":     limit,
		"total":     total,
		"has_more":  hasMore,
	}
	if len(promoted) > 0 {
		payload["promoted_items"] = commercepromotion.ToWire(promoted)
	}
	response.Success(c, payload)
}

// for_saleToResponse converts a for_sale entity to API response.
//
// Phase 5 Stage 1 — additive seller convergence fields:
//   - seller_username   (= user_profiles.username)
//   - seller_farm_name  (= seller_profiles.store_name)
//   - seller_avatar_url (= user_profiles.avatar_url)
//
// These fields are ALWAYS present (empty string when absent) so the
// shape is stable; existing fields are unchanged.
//
// Owner-only write surfaces (create/update): the response carries the exact
// internal state as `seller_status` for the owning seller (Scope 3).
func for_saleToResponse(l *entity.ForSale, ownerID uuid.UUID) map[string]interface{} {
	return for_saleToResponseWithSeller(l, sellerdisplay.Info{}, &ownerID)
}

// sellerStatusForViewer returns the exact internal for_sale status only for
// the owning seller; every other viewer gets null. The raw state-machine
// value never crosses the public boundary (Scope 3 parity with auction).
func sellerStatusForViewer(l *entity.ForSale, viewerID *uuid.UUID) *string {
	if viewerID == nil || *viewerID == uuid.Nil || *viewerID != l.SellerID {
		return nil
	}
	s := string(l.Status)
	return &s
}

// soldAtForViewer / withdrawnAtForViewer gate internal transition timestamps
// to the owning seller; every other viewer reads null.
func soldAtForViewer(l *entity.ForSale, viewerID *uuid.UUID) *time.Time {
	if viewerID == nil || *viewerID == uuid.Nil || *viewerID != l.SellerID {
		return nil
	}
	return l.SoldAt
}

func withdrawnAtForViewer(l *entity.ForSale, viewerID *uuid.UUID) *time.Time {
	if viewerID == nil || *viewerID == uuid.Nil || *viewerID != l.SellerID {
		return nil
	}
	return l.WithdrawnAt
}

// for_saleToResponseWithSeller renders for_sale JSON with seller display
// fields hydrated from sellerdisplay.Info. Used by list/search/detail
// endpoints that batch-fetch seller info to avoid N+1.
//
// Scope 3 — status boundary (parity with auction): `status` carries the
// coarsened public lifecycle vocabulary via entity.ForSaleStatus
// .PublicLifecycle() ({active, sold, unavailable}; internal enum values never
// cross the public boundary; sold is honest public business truth, withdrawn stays
// coarsened). The exact internal state crosses the wire ONLY via
// `seller_status`, and only when viewerID is the owning seller — for every
// other viewer it is null. Internal timestamps (sold_at/withdrawn_at) are
// likewise gated to the owning seller.
func for_saleToResponseWithSeller(
	l *entity.ForSale,
	seller sellerdisplay.Info,
	viewerID *uuid.UUID,
) map[string]interface{} {
	product := l.Product

	// Canonical media authority is Product.MediaURLs (storage keys). Both wire
	// slots carry the SAME resolved CloudFront URLs: `media` (typed) and
	// `media_urls` (flat, originals). They are projections of one source,
	// never raw keys. The card thumbnail is the Lambda thumbnail variant of
	// the first ref — list surfaces render it, detail renders originals.
	mediaURLs := []string{}
	var renderedMedia []map[string]interface{}
	var thumbnail *string
	if product != nil {
		mediaURLs = commerceshared.ResolveReadableMediaReferences(productentity.URLs(product.MediaURLs))
		renderedMedia = commerceshared.MediaWireItems(product.MediaURLs, l.CreatedAt)
		if t := commerceshared.ResolveReadableCardThumbnailURL(product.MediaURLs); t != "" {
			thumbnail = &t
		}
	} else {
		renderedMedia = []map[string]interface{}{}
	}

	// Canonical PublicCard ForSaleCard (Batch 2C).
	// Carries the coarsened public lifecycle vocabulary {active, sold,
	// unavailable, removed} via entity.ForSaleStatus.PublicLifecycle(); raw
	// enum (withdrawn) is intentionally NEVER read by the card.
	// Persisted references (storage key or fresh/expired read URL) are
	// projected onto canonical readable URLs — the card and the flat scalar
	// below carry the same resolved value.
	var sellerAvatarPtr *string
	if a := strings.TrimSpace(seller.AvatarURL); a != "" {
		sellerAvatarPtr = mediaresolve.ResolveOptional(&a)
	}
	sellerAvatarURL := ""
	if sellerAvatarPtr != nil {
		sellerAvatarURL = *sellerAvatarPtr
	}
	// E8.1 / expired-seller-visibility — Coarsen both axes from raw
	// sellerdisplay.Info truth via canonical mapping sites. user-identity
	// axis covers banned/suspended/deleted; seller-trust axis covers
	// subscription expired/lapsed. Both axes are emitted independently so
	// mobile applies distinct UI policies (block/redact vs badge+CTA-disable).
	//
	// Fail-closed unknown: users.account_status is NOT NULL in schema, so
	// an empty raw status means the users row was never read (missing user
	// or failed hydration) — never a confirmed-active seller. Mirror
	// buildForSaleSellerProjection: degrade to unavailable, never active.
	// "removed" is not used here: absence of data proves nothing deleted.
	userLifecycle := string(viewercontext.PublicLifecycleStateUnavailable)
	if seller.AccountStatus != "" {
		userLifecycle = string(viewercontext.CoarsenLifecycle(seller.AccountStatus, seller.IsDeleted))
	}
	sellerTrustLifecycle := string(viewercontext.CoarsenSellerTrust(seller.SubscriptionStatus))
	sellerCard := publiccard.NewSellerCardWithBothLifecycles(
		l.SellerID, seller.Username, sellerAvatarPtr,
		seller.FarmName,
		userLifecycle,
		sellerTrustLifecycle,
		seller.Tier,
	)
	sellerCard.User.IsKYCVerified = seller.IsKYCVerified
	if userLifecycle == string(viewercontext.PublicLifecycleStateActive) {
		if a := strings.TrimSpace(seller.StoreImageURL); a != "" {
			sellerCard.StoreImageURL = mediaresolve.ResolveOptional(&a)
		}
	}
	forSaleCard := publiccard.NewForSaleCard(
		l.ID,
		product.Title,
		thumbnail,
		l.PricePerUnit.Int64(),
		nil, // Currency not hydrated on this surface
		l.Status.PublicLifecycle(),
		&sellerCard,
	)

	resp := map[string]interface{}{
		"id":                  l.ID.String(),
		"product_id":          l.ProductID.String(),
		"seller_id":           l.SellerID.String(),
		"title":               product.Title,
		"description":         product.Description,
		"media":               renderedMedia,
		"media_urls":          mediaURLs,
		"variety":             product.VarietyDisplay(),
		"variety_id":          nilOrUUIDString(product.VarietyID),
		"variety_custom":      product.VarietyCustom,
		"size_cm":             product.SizeCm,
		"age_months":          product.AgeMonths,
		"gender":              product.Gender,
		"breeder":             product.Breeder,
		"bloodline":           product.Bloodline,
		"certificates":        product.Certificates,
		"price":               l.PricePerUnit.Int64(),
		"inventory_model":     string(l.InventoryModel),
		"quantity":            l.QuantityAvailable,
		"negotiation_enabled": l.NegotiationEnabled,
		"visibility":          string(l.Visibility),
		// PUBLIC BOUNDARY: `status` is the coarsened public lifecycle
		// ({active, sold, unavailable}); the raw internal enum crosses the
		// wire ONLY via `seller_status` for the owning seller (Scope 3 parity
		// with auction).
		"status":           l.Status.PublicLifecycle(),
		"lifecycle":        l.Status.PublicLifecycle(),
		"seller_status":    sellerStatusForViewer(l, viewerID),
		"preparation_time": product.PreparationTime,
		"published_at":     l.PublishedAt,
		// Internal transition timestamps are owner-scoped truth — hidden
		// from every other viewer (Scope 3 parity with auction).
		"sold_at":      soldAtForViewer(l, viewerID),
		"withdrawn_at": withdrawnAtForViewer(l, viewerID),
		"created_at":   l.CreatedAt.Format(time.RFC3339),
		"updated_at":   l.UpdatedAt.Format(time.RFC3339),
		// Phase 5 Stage 1 additive seller convergence fields.
		// seller_username   = user_profiles.username (NEVER store_name)
		// seller_farm_name  = seller_profiles.store_name (NEVER username)
		// seller_avatar_url = user_profiles.avatar_url
		"seller_username":   seller.Username,
		"seller_farm_name":  seller.FarmName,
		"seller_avatar_url": sellerAvatarURL,
		// Canonical PublicCard block (Batch 2C).
		"for_sale": forSaleCard,
	}
	return resp
}

// nilOrUUIDString projects a nullable variety master id onto the wire.
func nilOrUUIDString(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}
