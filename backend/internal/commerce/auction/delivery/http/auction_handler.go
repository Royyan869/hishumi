package http

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	forSaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	mediarequest "github.com/hishumi/backend/internal/commerce/media/request"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	productRepo "github.com/hishumi/backend/internal/commerce/product/repository"
	productviewEntity "github.com/hishumi/backend/internal/commerce/productview/entity"
	productviewRepo "github.com/hishumi/backend/internal/commerce/productview/repository"
	commercepromotion "github.com/hishumi/backend/internal/commerce/promotion"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/pkg/blockcheck"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/pkg/sellerdisplay"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/mediastaging"
	"github.com/hishumi/backend/internal/platform/response"
	pricingtokenapp "github.com/hishumi/backend/internal/pricing/token/application"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// AuctionHandler handles HTTP requests for auction operations.
type AuctionHandler struct {
	auctionService      *auctionApp.AuctionService
	productRepo         productRepo.ProductRepository
	pricingTokenService *pricingtokenapp.PricingTokenService
	// CANONICAL PRODUCT VIEW: records one Product View when this detail page
	// is successfully opened by an entitled viewer. Nil = recording disabled.
	productViews productviewRepo.ProductViewRepository
	db           *db.DB
	log          *zap.Logger
	// Canonical idempotency claim authority (same repository Content create
	// uses). nil = create rejects any Idempotency-Key (fails closed).
	idempotency *idempotencyRepo.Repository
	// promotion is the canonical Commerce promotion bridge for the Marketplace
	// Auction tab. Nil = no promoted sidecar (organic page served unchanged).
	promotion     *commercepromotion.Injector
	identityQuery identityquery.Reader
}

// SetIdentityQuery wires the Identity owner query contract used to resolve
// viewer geography for promotion eligibility.
func (h *AuctionHandler) SetIdentityQuery(reader identityquery.Reader) {
	h.identityQuery = reader
}

// SetPromotionInjector wires the canonical Commerce promotion bridge for the
// Auction tab. Optional: an unwired bridge simply serves organic results.
func (h *AuctionHandler) SetPromotionInjector(inj *commercepromotion.Injector) {
	h.promotion = inj
}

// errAuctionIdempotencyConflict marks a replayed key used with a different
// payload (fingerprint mismatch).
var errAuctionIdempotencyConflict = errors.New("idempotency conflict")

// SetIdempotencyRepository wires the canonical idempotency claim authority.
func (h *AuctionHandler) SetIdempotencyRepository(r *idempotencyRepo.Repository) {
	h.idempotency = r
}

// NewAuctionHandler creates a new AuctionHandler.
func NewAuctionHandler(
	auctionService *auctionApp.AuctionService,
	productRepo productRepo.ProductRepository,
	pricingTokenService *pricingtokenapp.PricingTokenService,
	database *db.DB,
	log *zap.Logger,
	productViews productviewRepo.ProductViewRepository,
) *AuctionHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &AuctionHandler{
		auctionService:      auctionService,
		productRepo:         productRepo,
		pricingTokenService: pricingTokenService,
		db:                  database,
		log:                 log,
		productViews:        productViews,
	}
}

// recordProductView records exactly one canonical Product View for a
// successfully opened auction detail page.
//
// Canonical exclusions (never counted):
//   - seller opening their own auction,
//   - admin/moderator opening a product.
//
// Anonymous (uuid.Nil) and ordinary authenticated viewers are counted.
// Recording is best-effort and runs in its own transaction AFTER the detail
// read: a recording failure is logged and never changes the detail response.
func (h *AuctionHandler) recordProductView(
	ctx context.Context,
	c *gin.Context,
	productID, sellerID, viewerID uuid.UUID,
) {
	if h.productViews == nil || productID == uuid.Nil {
		return
	}
	// Admin/moderator exclusion (canonical administrative authority).
	if actor := middleware.GetActorFromContext(c); actor != nil && actor.IsAdmin() {
		return
	}

	var viewer *uuid.UUID
	if viewerID != uuid.Nil {
		// Seller self-view exclusion.
		if viewerID == sellerID {
			return
		}
		v := viewerID
		viewer = &v
	}

	event := &productviewEntity.ProductViewEvent{
		ProductID:    productID,
		ViewerUserID: viewer,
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

// CreateAuctionRequest holds the request body for creating an auction.
// A product is created inline — no pre-existing product_id is required.
type CreateAuctionRequest struct {
	// ProductID (optional) — Product identity reuse. When set, the auction
	// attaches to an existing Product owned by the seller. When omitted, a
	// Product is minted inline from the item fields below.
	ProductID *string `json:"product_id"`
	// Product fields (inline — created atomically with the auction unless reused).
	// Title/description share the canonical product-content bounds with For
	// Sale (title 1..200, description optional max 5000). Required koi fields
	// are enforced post-bind by productEntity.ValidateCreateProductContent
	// (mint path only — a reused product_id already owns validated content).
	Title         string                      `json:"title" binding:"required,min=1,max=200"`
	Description   string                      `json:"description" binding:"max=5000"`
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
	// Canonical wire key shared with For Sale: shipping_setup_ids.
	// OPTIONAL (owner canonical): empty publishes anyway; delivery is
	// covered via a manual shipping quote.
	ShippingSetupIDs []string `json:"shipping_setup_ids" binding:"omitempty"`
	// Auction-specific fields. StartPrice is a pointer so `required`
	// distinguishes "absent" from an explicit Rp0 start (gin's `required`
	// rejects zero value-types; owner decision allows Rp0 starts).
	StartPrice   *int64 `json:"start_price" binding:"required,min=0"`
	BidIncrement int64  `json:"bid_increment" binding:"required,min=1"`
	BuyNowPrice  *int64 `json:"buy_now_price" binding:"omitempty,min=0"`
	// Timing: the seller picks how the auction starts and the absolute instant
	// it ends (WIB wall-clock on the client, converted to an RFC3339 instant).
	// entity.ResolveAuctionTiming derives the initial duration and is the sole
	// authority for the 1 minute .. 96 hour bound. duration_hours is a rejected
	// legacy field — it is not part of this contract.
	StartMode        string  `json:"start_mode" binding:"required,oneof=now scheduled"`
	ScheduledStartAt *string `json:"scheduled_start_at" binding:"omitempty"` // RFC3339; required when start_mode=scheduled
	EndAt            string  `json:"end_at" binding:"required"`              // RFC3339 absolute instant
	// Shipping readiness
	PreparationTime *string `json:"preparation_time" binding:"omitempty,oneof=1_3_days 4_7_days 8_15_days"`
}

// CreateAuction handles POST /api/v1/auctions
//
// Creates a new auction. CREATE = PUBLISH: there is no draft stage — the
// response carries status=active or status=scheduled.
//
// The request must NOT contain a legacy for_sale_id/forSaleId (auction is
// never sourced from a ForSale). An optional product_id (Product identity
// reuse) IS supported: when set, the auction attaches to an existing Product
// owned by the seller; when absent, a Product is minted inline.
//
// Request body:
//   - product_id: Optional existing Product id to reuse (Product identity)
//   - title: Auction title
//   - description: Auction description
//   - start_price: Starting bid amount (in minor unit)
//   - bid_increment: Minimum increment between bids (in minor unit)
//   - buy_now_price: Optional price for immediate purchase
//   - start_mode: "now" (start immediately) or "scheduled" (custom future start)
//   - scheduled_start_at: Required when start_mode=scheduled (RFC3339 instant)
//   - end_at: Required absolute end instant (RFC3339); the backend derives the
//     initial duration and enforces 1 minute .. 96 hours
//
// Response: Created auction. status=active for start_mode=now,
// status=scheduled for start_mode=scheduled — never anything else.
func (h *AuctionHandler) CreateAuction(c *gin.Context) {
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

	// Reject any request body carrying a legacy for_sale_id/forSaleId field.
	// Auction must never be sourced from a ForSale — this is a hard guard
	// against the rejected "auction created from forSale" design, not a
	// silently-ignored field. (An explicit product_id for Product identity
	// reuse IS supported and parsed below.)
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	if bytes.Contains(rawBody, []byte(`"for_sale_id"`)) || bytes.Contains(rawBody, []byte(`"forSaleId"`)) ||
		bytes.Contains(rawBody, []byte(`"listing_id"`)) || bytes.Contains(rawBody, []byte(`"listingId"`)) {
		response.BadRequest(c, "auction cannot be created from a forSale/listing; use product_id for Product reuse or inline product fields")
		return
	}
	// Reject the removed duration contract explicitly: the seller chooses an
	// absolute end_at, and duration is derived+validated server-side. Silently
	// ignoring duration_hours would let a stale client believe it controls the
	// run length.
	if bytes.Contains(rawBody, []byte(`"duration_hours"`)) || bytes.Contains(rawBody, []byte(`"durationHours"`)) {
		response.BadRequest(c, "duration_hours is not supported; provide an absolute end_at (RFC3339)")
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(rawBody))

	// Parse request body
	var req CreateAuctionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	// Idempotency (creation-intent identity): the SAME client key + SAME
	// payload across retries of one intent returns the SAME auction. Claim
	// happens INSIDE the create transaction (canonical idempotency repo,
	// DB UNIQUE) so concurrent same-key requests cannot both create.
	idempotencyKey := c.GetHeader("Idempotency-Key")
	var claimKey, fingerprint string
	if idempotencyKey != "" {
		if h.idempotency == nil {
			response.InternalServerError(c, "Idempotency repository not configured")
			return
		}
		claimKey = fmt.Sprintf("auction.create.%s.%s", sellerID.String(), idempotencyKey)
		sum := sha256.Sum256(rawBody)
		fingerprint = hex.EncodeToString(sum[:])
	}

	var startMode entity.StartMode
	switch req.StartMode {
	case "now":
		startMode = entity.StartModeNow
	case "scheduled":
		startMode = entity.StartModeScheduled
	}

	var scheduledStartAt *time.Time
	if req.ScheduledStartAt != nil {
		t, err := parseTimingInstant(*req.ScheduledStartAt)
		if err != nil {
			response.BadRequest(c, "Invalid scheduled_start_at format, use RFC3339")
			return
		}
		scheduledStartAt = &t
	}
	endAt, err := parseTimingInstant(req.EndAt)
	if err != nil {
		response.BadRequest(c, "Invalid end_at format, use RFC3339")
		return
	}

	shippingSetupIDs := make([]uuid.UUID, 0, len(req.ShippingSetupIDs))
	for _, rawID := range req.ShippingSetupIDs {
		optionID, err := uuid.Parse(rawID)
		if err != nil {
			response.BadRequest(c, "Invalid shipping_setup_ids value")
			return
		}
		shippingSetupIDs = append(shippingSetupIDs, optionID)
	}

	// Parse optional product_id for Product identity reuse.
	var productID *uuid.UUID
	if req.ProductID != nil && *req.ProductID != "" {
		id, err := uuid.Parse(*req.ProductID)
		if err != nil {
			response.BadRequest(c, "Invalid product_id format")
			return
		}
		productID = &id
	}

	// Resolve write-side media before the transaction: typed XOR legacy.
	media, verr := mediarequest.ResolveProductMedia(req.Media, req.MediaURLs)
	if verr != nil {
		response.Error(c, 400, verr.Code, verr.Message)
		return
	}

	// Required product-content contract for the inline-mint path (no
	// product_id reuse): variety source (variety_id XOR variety_custom),
	// size, gender, and >=1 media. A reused product_id already owns
	// validated content, so only a provided gender is allowlist-checked.
	if productID == nil {
		if verr := productEntity.ValidateCreateProductContent(req.VarietyID, req.VarietyCustom, req.SizeCM, req.AgeMonths, req.Gender, len(media)); verr != nil {
			response.Error(c, 400, "INVALID_PRODUCT_CONTENT", verr.Error())
			return
		}
	} else if verr := productEntity.ValidateGenderOptional(req.Gender); verr != nil {
		response.Error(c, 400, "INVALID_PRODUCT_CONTENT", verr.Error())
		return
	}

	// Preparation time defaults when absent; an explicitly invalid value is
	// rejected here (never silently normalized) with a 400 the client can fix.
	if req.PreparationTime != nil {
		if pt := forSaleEntity.PreparationTime(*req.PreparationTime); !pt.IsValid() {
			response.BadRequest(c, "invalid preparation_time: allowed 1_3_days, 4_7_days, 8_15_days")
			return
		}
	}

	// Execute within transaction — idempotency claim + create share ONE tx.
	var auction *entity.Auction
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		if idempotencyKey != "" {
			rec, created, idemErr := h.idempotency.GetOrCreate(ctx, tx, claimKey, fingerprint, uuid.New())
			if idemErr != nil {
				if strings.Contains(idemErr.Error(), "different operation") {
					return errAuctionIdempotencyConflict
				}
				return idemErr
			}
			if lerr := mediastaging.LockIntent(ctx, tx, idempotencyKey); lerr != nil {
				return fmt.Errorf("media staging lock failed: %w", lerr)
			}
			if !created {
				existing, getErr := h.auctionService.GetAuction(ctx, tx, rec.EntityID)
				if getErr != nil {
					return getErr
				}
				auction = existing
				return nil
			}
		}

		var mediaURLs []string
		for _, m := range req.Media {
			mediaURLs = append(mediaURLs, m.URL)
		}
		mediaURLs = append(mediaURLs, req.MediaURLs...)
		mediaKeys := mediastaging.KeysFromReadURLs(mediaURLs, "", "")
		if serr := mediastaging.RequireKeysLive(ctx, tx, idempotencyKey, mediaKeys); serr != nil {
			return serr
		}

		var err error

		// Parse preparation time, default to the 1-3 day range if not provided.
		// Validity was enforced pre-transaction above; this only applies the
		// documented absent-means-default rule.
		preparationTime := forSaleEntity.PreparationTime1To3Days
		if req.PreparationTime != nil {
			preparationTime = forSaleEntity.PreparationTime(*req.PreparationTime)
		}

		auction, err = h.auctionService.Create(ctx, tx, auctionApp.CreateAuctionInput{
			SellerID: sellerID,
			// Product identity reuse (optional)
			ProductID: productID,
			// Product fields
			Title:            req.Title,
			Description:      req.Description,
			Media:            media,
			VarietyID:        req.VarietyID,
			VarietyCustom:    req.VarietyCustom,
			SizeCM:           req.SizeCM,
			AgeMonths:        req.AgeMonths,
			Gender:           req.Gender,
			Breeder:          req.Breeder,
			Bloodline:        req.Bloodline,
			Certificates:     req.Certificates,
			ShippingSetupIDs: shippingSetupIDs,
			// Auction-specific fields
			StartPrice:   *req.StartPrice,
			BidIncrement: req.BidIncrement,
			BuyNowPrice:  req.BuyNowPrice,
			// Timing
			StartMode:        startMode,
			ScheduledStartAt: scheduledStartAt,
			EndAt:            endAt,
			// Shipping readiness
			PreparationTime: preparationTime,
		})
		if err != nil {
			return err
		}
		if idempotencyKey != "" {
			if _, uerr := tx.Exec(ctx,
				`UPDATE idempotency_records SET entity_id = $1, user_id = $2 WHERE idempotency_key = $3`,
				auction.ID, sellerID, claimKey,
			); uerr != nil {
				return fmt.Errorf("idempotency entity link failed: %w", uerr)
			}
			if cerr := mediastaging.ConsumeIntent(ctx, tx, idempotencyKey); cerr != nil {
				return fmt.Errorf("media staging consume failed: %w", cerr)
			}
		}
		return nil
	})

	if err != nil {
		if errors.Is(err, errAuctionIdempotencyConflict) {
			response.Error(c, 409, "IDEMPOTENCY_CONFLICT",
				"Idempotency-Key already used with a different payload")
			return
		}
		if mediastaging.IsStagingExpired(err) {
			response.Error(c, 400, "MEDIA_STAGING_EXPIRED",
				"Media staged for this creation intent has expired; re-upload and retry")
			return
		}
		h.log.Error("Failed to create auction",
			zap.String("seller_id", sellerID.String()),
			zap.Error(err),
		)
		writeCreateAuctionError(c, err)
		return
	}

	// Fetch the associated Product for the response (Product owns title/description/media)
	// — also runs on idempotent replay so ONE response contract covers both paths.
	var product *productEntity.Product
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		product, err = h.productRepo.GetByID(ctx, tx, auction.ProductID)
		return err
	})
	if err != nil {
		h.log.Error("Failed to fetch product for response",
			zap.String("product_id", auction.ProductID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to fetch product")
		return
	}

	response.Created(c, auctionToResponse(auction, product, sellerID))
}

// parseTimingInstant is the SINGLE wire-time parser for auction timing.
// It accepts any RFC3339 instant (a "Z" UTC value or an explicit offset such
// as +07:00) and normalizes it to UTC so every downstream layer — domain,
// persistence, workers — works against the same absolute instant.
func parseTimingInstant(raw string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

// isAuctionTimingValidationError reports whether err is one of the
// auction timing/start-mode validation errors, which the client
// can fix by changing the request (400), rather than a server fault (500).
func isAuctionTimingValidationError(err error) bool {
	if errors.Is(err, entity.ErrEndAtNotAfterStartAt) ||
		errors.Is(err, entity.ErrScheduledStartRequired) ||
		errors.Is(err, entity.ErrInvalidStartMode) {
		return true
	}
	var durationErr *entity.ErrAuctionDurationOutOfRange
	if errors.As(err, &durationErr) {
		return true
	}
	var futureErr *entity.ErrScheduledStartMustBeFuture
	if errors.As(err, &futureErr) {
		return true
	}
	var endPassedErr *entity.ErrAuctionEndAlreadyPassed
	if errors.As(err, &endPassedErr) {
		return true
	}
	var horizonErr *entity.ErrScheduledStartBeyondHorizon
	return errors.As(err, &horizonErr)
}

// UpdateAuctionRequest holds the request body for updating an auction.
//
// Canonical update contract (scheduled is the only editable state):
//
//	Scheduled: title, description, start_at, end_at only
type UpdateAuctionRequest struct {
	Title           *string                      `json:"title" binding:"omitempty,min=1,max=200"`
	Description     *string                      `json:"description" binding:"omitempty,max=5000"`
	MediaURLs       *[]string                    `json:"media_urls"`
	Media           *[]mediarequest.MediaRequest `json:"media,omitempty"`
	Variety         *string                      `json:"variety"`
	SizeCM          *int                         `json:"size_cm"`
	AgeMonths       *int                         `json:"age_months"`
	Gender          *string                      `json:"gender"`
	Breeder         *string                      `json:"breeder"`
	Bloodline       *string                      `json:"bloodline"`
	Certificates    *[]string                    `json:"certificates"`
	PreparationTime *string                      `json:"preparation_time" binding:"omitempty,oneof=1_3_days 4_7_days 8_15_days"`
	StartPrice      *int64                       `json:"start_price" binding:"omitempty,min=0"`
	BidIncrement    *int64                       `json:"bid_increment" binding:"omitempty,min=1"`
	BuyNowPrice     *int64                       `json:"buy_now_price" binding:"omitempty,min=0"`
	StartAt         *string                      `json:"start_at" binding:"omitempty"` // RFC3339
	EndAt           *string                      `json:"end_at" binding:"omitempty"`   // RFC3339
}

// UpdateAuction handles PATCH /api/v1/auctions/:id
//
// Updates an auction. Allowed fields depend on auction status:
// - Scheduled: title, description, start_at, end_at only
// - Active: No updates allowed
// - Ended/Cancelled: Terminal, no updates
func (h *AuctionHandler) UpdateAuction(c *gin.Context) {
	ctx := c.Request.Context()

	// Get auction ID
	auctionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid auction ID")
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

	// Parse request body — raw read first to enforce unsupported-field guard
	// before ShouldBindJSON silently ignores them.
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	// Explicitly reject unsupported update fields that were carried by the
	// stale mobile DTO (images/category/condition/auto_extend*).
	// Canonical contract is title/description/start_price/bid_increment/buy_now_price/start_at/end_at only.
	if bytes.Contains(rawBody, []byte(`"images"`)) ||
		bytes.Contains(rawBody, []byte(`"category"`)) ||
		bytes.Contains(rawBody, []byte(`"condition"`)) ||
		bytes.Contains(rawBody, []byte(`"auto_extend"`)) ||
		bytes.Contains(rawBody, []byte(`"autoExtend"`)) {
		response.BadRequest(c, "unsupported field: images/category/condition/auto_extend are not supported for auction update")
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(rawBody))

	var req UpdateAuctionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	// Parse provided timing instants at the boundary with the one shared
	// parser, so an invalid timestamp is a 400 (client-fixable) and every
	// accepted instant is normalized to UTC before it reaches the domain.
	var startAtInput, endAtInput *time.Time
	if req.StartAt != nil {
		t, err := parseTimingInstant(*req.StartAt)
		if err != nil {
			response.BadRequest(c, "Invalid start_at format, use RFC3339")
			return
		}
		startAtInput = &t
	}
	if req.EndAt != nil {
		t, err := parseTimingInstant(*req.EndAt)
		if err != nil {
			response.BadRequest(c, "Invalid end_at format, use RFC3339")
			return
		}
		endAtInput = &t
	}

	// First get the auction to check status
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		auction, err := h.auctionService.GetAuction(ctx, tx, auctionID)
		if err != nil {
			return err
		}

		// Execute update based on status. There is no draft state (create =
		// publish): scheduled is the initial state and the only editable one.
		if auction.Status == entity.StatusScheduled {
			// Scheduled: only title/description/start_at/end_at allowed — reject pricing and media fields explicitly
			if req.MediaURLs != nil || req.Media != nil || req.Variety != nil || req.SizeCM != nil || req.AgeMonths != nil || req.Gender != nil || req.Breeder != nil || req.Bloodline != nil || req.Certificates != nil || req.PreparationTime != nil {
				return &entity.InvalidOperationError{Status: auction.Status, Reason: "media/variety/size/age/gender/breeder/bloodline/certificates/preparation not editable in scheduled status"}
			}
			if req.StartPrice != nil || req.BidIncrement != nil || req.BuyNowPrice != nil {
				return &entity.InvalidOperationError{Status: auction.Status, Reason: "pricing not editable in scheduled status"}
			}
			startAt := auction.StartAt
			endAt := auction.EndAt
			if startAtInput != nil {
				startAt = *startAtInput
			}
			if endAtInput != nil {
				endAt = *endAtInput
			}

			return h.auctionService.UpdateScheduled(ctx, tx, auctionApp.UpdateScheduledInput{
				AuctionID:   auctionID,
				CallerID:    callerID,
				Title:       req.Title,
				Description: req.Description,
				StartAt:     startAt,
				EndAt:       endAt,
			})

		} else {
			// Active, Ended, Cancelled, WaitingSettlement, Lapsed: cannot update.
			// Covers waiting_settlement as well — settlement lifecycle is immutable via edit.
			return &entity.InvalidOperationError{Status: auction.Status, Reason: "can only update scheduled auctions"}
		}
	})

	if err != nil {
		h.log.Error("Failed to update auction",
			zap.String("auction_id", auctionID.String()),
			zap.Error(err),
		)
		if isAuctionTimingValidationError(err) {
			response.BadRequest(c, err.Error())
			return
		}
		if strings.Contains(err.Error(), "title must be") || strings.Contains(err.Error(), "description must be") || strings.Contains(err.Error(), "certificate") || strings.Contains(err.Error(), "preparation_time") {
			response.BadRequest(c, err.Error())
			return
		}
		var opErr *entity.InvalidOperationError
		var transErr *entity.InvalidTransitionError
		if errors.As(err, &opErr) || errors.As(err, &transErr) {
			response.Conflict(c, err.Error())
			return
		}
		response.InternalServerError(c, "Failed to update auction")
		return
	}

	// Fetch updated auction — Product is joined into the auction entity
	var updatedAuction *entity.Auction
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		updatedAuction, err = h.auctionService.GetAuction(ctx, tx, auctionID)
		return err
	})

	if err != nil {
		response.InternalServerError(c, "Auction updated but failed to retrieve")
		return
	}

	response.Success(c, auctionToResponse(updatedAuction, updatedAuction.Product, callerID))
}

// ScheduleAuction was removed with the draft state (create = publish):
// an auction is scheduled by Create, and ended/lapsed reach scheduled only
// through Relist (republish).

// CancelAuction handles POST /api/v1/auctions/:id/cancel
//
// Cancels an auction.
// - Scheduled: Always allowed
// - Active: Only if no bids
func (h *AuctionHandler) CancelAuction(c *gin.Context) {
	ctx := c.Request.Context()

	auctionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid auction ID")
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

	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.auctionService.Cancel(ctx, tx, auctionApp.CancelInput{
			AuctionID: auctionID,
			CallerID:  callerID,
		})
	})

	if err != nil {
		h.log.Error("Failed to cancel auction",
			zap.String("auction_id", auctionID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to cancel auction")
		return
	}

	response.SuccessWithMessage(c, "Auction cancelled", nil)
}

// RelistAuctionRequest holds the request body for REPUBLISHING a finished
// auction (POST /api/v1/auctions/:id/relist).
//
// Create-like by owner decision: relist IS the create form run again
// (autofilled, end time re-chosen), so the body mirrors CreateAuctionRequest's
// run-shaping fields. Two create fields are deliberately ABSENT — and their
// absence is part of the contract, never silently ignored:
//   - product_id: the auction's Product identity is already bound; a relist
//     never re-homes the auction to another product.
//   - shipping_setup_ids: creation-only; shipping coverage is re-validated
//     by the schedule gate, not re-selected on relist.
type RelistAuctionRequest struct {
	// Product fields — patched onto the bound Product (omitted optionals keep
	// their current values; media is never wiped by an omitted payload).
	// Relist IS republish (owner truth): title/description/timing follow the
	// create contract exactly (description optional max 5000, end_at required).
	// Product fields are a patch (nil/blank keeps current values);
	// provided values are validated by ProductContentPatch.Validate.
	Title         string                      `json:"title" binding:"required,min=1,max=200"`
	Description   string                      `json:"description" binding:"max=5000"`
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
	// Auction-specific fields. StartPrice is a pointer so `required`
	// distinguishes "absent" from an explicit Rp0 start (gin's `required`
	// rejects zero value-types; owner decision allows Rp0 starts).
	StartPrice   *int64 `json:"start_price" binding:"required,min=0"`
	BidIncrement int64  `json:"bid_increment" binding:"required,min=1"`
	BuyNowPrice  *int64 `json:"buy_now_price" binding:"omitempty,min=0"`
	// Timing — exact create-form behavior: the seller re-chooses the absolute
	// end_at on relist (backend derives+validates the 1 minute .. 96 hour bound).
	StartMode        string  `json:"start_mode" binding:"required,oneof=now scheduled"`
	ScheduledStartAt *string `json:"scheduled_start_at" binding:"omitempty"` // RFC3339; required when start_mode=scheduled
	EndAt            string  `json:"end_at" binding:"required"`              // RFC3339 absolute instant
	// Shipping readiness
	PreparationTime *string `json:"preparation_time" binding:"omitempty,oneof=1_3_days 4_7_days 8_15_days"`
}

// RelistAuction handles POST /api/v1/auctions/:id/relist
//
// REPUBLISH: re-runs the create form's effect on a finished auction. Gate:
// ended with no bid/winner/order, OR lapsed (never went live). The auction
// becomes scheduled (start_mode=scheduled) or active (start_mode=now) with the
// payload's fresh timing/pricing — there is no draft detour.
func (h *AuctionHandler) RelistAuction(c *gin.Context) {
	ctx := c.Request.Context()

	auctionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid auction ID")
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

	// Same removed-duration guard as create: relist reuses the create timing
	// contract, so a legacy duration_hours payload must be rejected explicitly.
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	if bytes.Contains(rawBody, []byte(`"duration_hours"`)) || bytes.Contains(rawBody, []byte(`"durationHours"`)) {
		response.BadRequest(c, "duration_hours is not supported; provide an absolute end_at (RFC3339)")
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(rawBody))

	var req RelistAuctionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	var startMode entity.StartMode
	switch req.StartMode {
	case "now":
		startMode = entity.StartModeNow
	case "scheduled":
		startMode = entity.StartModeScheduled
	}

	var scheduledStartAt *time.Time
	if req.ScheduledStartAt != nil {
		t, err := parseTimingInstant(*req.ScheduledStartAt)
		if err != nil {
			response.BadRequest(c, "Invalid scheduled_start_at format, use RFC3339")
			return
		}
		scheduledStartAt = &t
	}
	endAt, err := parseTimingInstant(req.EndAt)
	if err != nil {
		response.BadRequest(c, "Invalid end_at format, use RFC3339")
		return
	}

	// Resolve write-side media before the transaction: typed XOR legacy.
	media, verr := mediarequest.ResolveProductMedia(req.Media, req.MediaURLs)
	if verr != nil {
		response.Error(c, 400, verr.Code, verr.Message)
		return
	}

	// Optional product content: patch only what the form actually sent.
	// Variety source (variety_id / variety_custom) is passed through as
	// optional wire values; the service validates the XOR and rewrites
	// source + display together.
	var certificates *[]string
	if len(req.Certificates) > 0 {
		certificates = &req.Certificates
	}
	var mediaSlots *[]productEntity.ProductMedia
	if len(media) > 0 {
		mediaSlots = &media
	}

	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		_, err := h.auctionService.Relist(ctx, tx, auctionApp.RelistInput{
			AuctionID: auctionID,
			CallerID:  callerID,
			// Timing
			StartMode:        startMode,
			ScheduledStartAt: scheduledStartAt,
			EndAt:            endAt,
			// Pricing
			StartPrice:   *req.StartPrice,
			BidIncrement: req.BidIncrement,
			BuyNowPrice:  req.BuyNowPrice,
			// Product content
			Title:           &req.Title,
			Description:     &req.Description,
			Media:           mediaSlots,
			VarietyID:       req.VarietyID,
			VarietyCustom:   req.VarietyCustom,
			SizeCM:          req.SizeCM,
			AgeMonths:       req.AgeMonths,
			Gender:          req.Gender,
			Breeder:         req.Breeder,
			Bloodline:       req.Bloodline,
			Certificates:    certificates,
			PreparationTime: req.PreparationTime,
		})
		return err
	})

	if err != nil {
		h.log.Error("Failed to relist auction",
			zap.String("auction_id", auctionID.String()),
			zap.Error(err),
		)
		writeRelistAuctionError(c, err)
		return
	}

	response.SuccessWithMessage(c, "Auction republished", nil)
}

// writeRelistAuctionError maps AuctionService.Relist failures to HTTP
// responses. Same canonical codes as create (market-authority,
// commerce-restriction and ownership denials are 403; request errors are
// 400) — never 500 for a service denial. Pure function (gin context +
// error only), unit-testable without a DB.
func writeRelistAuctionError(c *gin.Context, err error) {
	var invalidTransition *entity.InvalidTransitionError
	if errors.Is(err, entity.ErrAuctionNotRelistable) || errors.As(err, &invalidTransition) {
		response.BadRequest(c, err.Error())
		return
	}
	if isAuctionTimingValidationError(err) {
		response.BadRequest(c, err.Error())
		return
	}
	if errors.Is(err, auctionApp.ErrBuyNowBelowFloor) {
		response.BadRequest(c, err.Error())
		return
	}
	if errors.Is(err, auctionApp.ErrSellerOriginNotConfigured) {
		response.Error(c, http.StatusBadRequest, "SELLER_ORIGIN_NOT_CONFIGURED",
			"Seller must configure a primary address before republishing auctions")
		return
	}
	if errors.Is(err, shippingApp.ErrShippingNotConfigured) {
		response.Error(c, 400, "SHIPPING_NOT_CONFIGURED", err.Error())
		return
	}
	if errors.Is(err, auth.ErrCommerceRestricted) {
		response.Error(c, http.StatusForbidden, "COMMERCE_RESTRICTED",
			"Your account has an active commerce restriction. Please wait for the restriction to expire.")
		return
	}
	if errors.Is(err, auth.ErrMarketAuthorityRequired) {
		response.MarketAuthorityRequired(c, "Active seller subscription required to republish an auction")
		return
	}
	if errors.Is(err, auth.ErrSellerRequired) {
		response.Forbidden(c, "Only the auction owner can relist this auction")
		return
	}
	response.InternalServerError(c, "Failed to republish auction")
}

// BidPreflightRequest holds the proposed bid amount for the read-only KYC
// preflight. The amount is a candidate only; PlaceBid remains the final
// validation and mutation authority.
type BidPreflightRequest struct {
	Amount int64 `form:"amount" binding:"required,min=1"`
}

// BidPreflight handles GET /api/v1/auctions/:id/bid-preflight?amount=...
//
// Read-only: it creates no bid, escrow, ledger row, or auction mutation. It
// answers whether the canonical Buy/Bid lifetime accumulation rule plus this
// proposed bid amount requires approved global KYC. Price, increment, auction
// status, and concurrency remain owned by PlaceBid, which re-runs the same
// canonical rule before writing the bid.
func (h *AuctionHandler) BidPreflight(c *gin.Context) {
	ctx := c.Request.Context()

	auctionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid auction ID")
		return
	}

	var req BidPreflightRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "amount is required and must be positive")
		return
	}

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	bidderID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var required bool
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var evalErr error
		required, evalErr = h.auctionService.EvaluateBidderKYC(ctx, tx, bidderID, req.Amount)
		return evalErr
	})
	if err != nil {
		h.log.Error("Failed to evaluate bid preflight",
			zap.String("auction_id", auctionID.String()),
			zap.String("bidder_id", bidderID.String()),
			zap.Int64("amount", req.Amount),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to evaluate bid eligibility")
		return
	}

	response.Success(c, gin.H{"kyc_required": required})
}

// PlaceBidRequest holds the request body for placing a bid.
type PlaceBidRequest struct {
	Amount         int64  `json:"amount" binding:"required,min=1"`
	IdempotencyKey string `json:"idempotency_key" binding:"required,min=1,max=100"`
}

// PlaceBid handles POST /api/v1/auctions/:id/bid
//
// Places a bid on an active auction.
//
// Request body:
// - amount: Bid amount (in minor unit)
// - idempotency_key: Unique key for idempotency
func (h *AuctionHandler) PlaceBid(c *gin.Context) {
	ctx := c.Request.Context()

	auctionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid auction ID")
		return
	}

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	bidderID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var req PlaceBidRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	var bid *entity.AuctionBid
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		bid, err = h.auctionService.PlaceBid(ctx, tx, auctionApp.PlaceBidInput{
			AuctionID:      auctionID,
			BidderID:       bidderID,
			Amount:         req.Amount,
			IdempotencyKey: req.IdempotencyKey,
		})
		return err
	})

	if err != nil {
		h.log.Error("Failed to place bid",
			zap.String("auction_id", auctionID.String()),
			zap.String("bidder_id", bidderID.String()),
			zap.Error(err),
		)
		writePlaceBidError(c, err)
		return
	}

	response.Created(c, bidToResponse(bid))
}

// writePlaceBidError maps AuctionService.PlaceBid failures to HTTP responses.
// The commerce-restriction denial is 403 COMMERCE_RESTRICTED (the bid path
// still enforces the bidder-side restriction inside the bid tx).
// Pure function (gin context + error only), unit-testable without a DB.
func writePlaceBidError(c *gin.Context, err error) {
	if errors.Is(err, auth.ErrMarketAuthorityRequired) {
		response.MarketAuthorityRequired(c, "Seller does not have active market authority")
		return
	}
	if errors.Is(err, auth.ErrCommerceRestricted) {
		response.Error(c, http.StatusForbidden, "COMMERCE_RESTRICTED",
			"Your account has an active commerce restriction. Please wait for the restriction to expire.")
		return
	}
	if errors.Is(err, verificationEntity.ErrKYCRequired) {
		response.Error(c, http.StatusForbidden, "KYC_REQUIRED",
			"Identity verification (KYC) is required before placing a bid.")
		return
	}
	// Bilateral block denial on a new bid. Generic code/message: never
	// reveals who blocked whom. Unwired-authority and other infrastructure
	// failures fall through to the generic 500 below.
	var blockedRel *commerceshared.BlockedByRelationshipError
	if errors.As(err, &blockedRel) {
		response.Error(c, http.StatusForbidden,
			commerceshared.RelationshipBlockDenialCode,
			commerceshared.RelationshipBlockDenialMessage)
		return
	}
	response.InternalServerError(c, "Failed to place bid")
}

// writeCreateAuctionError maps AuctionService.Create failures to HTTP
// responses. WS-AUCTION Q4/REQUIRED-2: market-authority, commerce-restriction,
// and ownership denials are 403 (canonical codes, consistent with Relist and
// the For-Sale publish mapping) — never 500. Pure function (gin context +
// error only), unit-testable without a DB. Idempotency and media-staging
// denials are handled by early returns in CreateAuction before this mapping
// and are therefore not duplicated here.
func writeCreateAuctionError(c *gin.Context, err error) {
	if errors.Is(err, shippingApp.ErrInvalidSellableCreateShippingSelection) {
		response.BadRequest(c, err.Error())
		return
	}
	if errors.Is(err, shippingApp.ErrShippingNotConfigured) {
		response.Error(c, 400, "SHIPPING_NOT_CONFIGURED", err.Error())
		return
	}
	if errors.Is(err, auctionApp.ErrBuyNowBelowFloor) {
		response.BadRequest(c, err.Error())
		return
	}
	if errors.Is(err, auctionApp.ErrSellerOriginNotConfigured) {
		response.Error(c, http.StatusBadRequest, "SELLER_ORIGIN_NOT_CONFIGURED",
			"Seller must configure a primary address before creating auctions")
		return
	}
	if isAuctionTimingValidationError(err) {
		response.BadRequest(c, err.Error())
		return
	}
	if errors.Is(err, auth.ErrMarketAuthorityRequired) {
		response.MarketAuthorityRequired(c, "Active seller subscription required to create auctions")
		return
	}
	if errors.Is(err, auth.ErrCommerceRestricted) {
		response.Error(c, http.StatusForbidden, "COMMERCE_RESTRICTED",
			"Your account has an active commerce restriction. Please wait for the restriction to expire.")
		return
	}
	if errors.Is(err, auth.ErrSellerRequired) {
		response.Forbidden(c, "Only the auction owner can create auctions")
		return
	}
	response.InternalServerError(c, "Failed to create auction")
}

// ListAuctionsRequest holds query parameters for forSale auctions.
type ListAuctionsRequest struct {
	Status   string `form:"status" binding:"omitempty,oneof=scheduled active ended cancelled"`
	SellerID string `form:"seller_id" binding:"omitempty"`
	Limit    int    `form:"limit" binding:"omitempty,min=1,max=50"`
	Cursor   string `form:"cursor" binding:"omitempty"` // RFC3339 timestamp
}

// ListAuctions handles GET /api/v1/auctions
//
// Lists auctions with filtering and cursor-based pagination.
// Query parameters:
// - status: Filter by status (scheduled, active, ended, cancelled)
// - seller_id: Filter by seller ID
// - limit: Results per page (default 20, max 50)
// - cursor: RFC3339 timestamp for pagination
func (h *AuctionHandler) ListAuctions(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse query parameters
	var req ListAuctionsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	// Build filter
	filter := auctionApp.ListAuctionsFilter{
		Limit: req.Limit,
	}

	// Extract viewer ID (optional)
	var viewerID uuid.UUID
	if userIDVal, exists := c.Get("user_id"); exists {
		if id, ok := userIDVal.(uuid.UUID); ok {
			viewerID = id
		}
	}

	// Parse seller_id if provided (needed by the status gate below to decide
	// whether a non-public status query is the owning seller's own request).
	if req.SellerID != "" {
		sellerID, err := uuid.Parse(req.SellerID)
		if err != nil {
			response.BadRequest(c, "Invalid seller_id format")
			return
		}
		filter.SellerID = &sellerID
	}

	// Parse status if provided.
	// Non-public statuses (cancelled, ended, lapsed, ...) are owner-history
	// surfaces: an anonymous or non-owner caller must never query them.
	if req.Status != "" {
		status := entity.Status(req.Status)
		if !status.IsPublicDiscoverable() {
			isOwner := filter.SellerID != nil && viewerID != uuid.Nil && *filter.SellerID == viewerID
			if !isOwner {
				response.Success(c, gin.H{"data": []map[string]interface{}{}, "next_cursor": "", "has_more": false})
				return
			}
		}
		filter.Status = &status
	}

	// OWNER INVENTORY: a seller reading their OWN list always sees their
	// own rows — the read-side market-authority hide (listings invisible to
	// viewers) must never hide an owner from their own inventory. With no
	// explicit status this additionally means EVERY status — waiting_settlement,
	// ended, cancelled and lapsed included: the
	// seller's management surface. Anonymous and non-owner browse keeps the
	// repository default (public discovery).
	if filter.SellerID != nil && viewerID != uuid.Nil && *filter.SellerID == viewerID {
		filter.OwnerInventory = true
	}

	// Parse cursor if provided
	if req.Cursor != "" {
		cursorTime, err := time.Parse(time.RFC3339Nano, req.Cursor)
		if err != nil {
			response.BadRequest(c, "Invalid cursor format, use RFC3339")
			return
		}
		filter.Cursor = &cursorTime
	}

	// Block enforcement: if filtering by seller_id and viewer has blocked that seller,
	// return empty results.
	if filter.SellerID != nil && viewerID != uuid.Nil && *filter.SellerID != viewerID {
		var blocked bool
		_ = h.db.WithTx(ctx, func(tx db.Tx) error {
			var err error
			blocked, err = blockcheck.IsBidirectionallyBlocked(ctx, tx, viewerID, *filter.SellerID)
			return err
		})
		if blocked {
			response.Success(c, gin.H{"data": []map[string]interface{}{}, "next_cursor": "", "has_more": false})
			return
		}
	}

	// Execute query
	var result auctionApp.ListAuctionsResult
	var sellerInfoByID map[uuid.UUID]sellerdisplay.Info
	var bidCountByID map[uuid.UUID]int
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		result, err = h.auctionService.ListAuctions(ctx, tx, filter)
		if err != nil {
			return err
		}

		// Block enforcement: post-fetch filter for general auction browse.
		if viewerID != uuid.Nil && filter.SellerID == nil {
			sellerIDs := make([]uuid.UUID, 0, len(result.Auctions))
			for _, a := range result.Auctions {
				sellerIDs = append(sellerIDs, a.SellerID)
			}
			blockedSet, _ := blockcheck.BlockedSet(ctx, tx, viewerID, sellerIDs)
			if len(blockedSet) > 0 {
				filtered := make([]*entity.Auction, 0, len(result.Auctions))
				for _, a := range result.Auctions {
					if !blockedSet[a.SellerID] {
						filtered = append(filtered, a)
					}
				}
				result.Auctions = filtered
			}
		}

		// Phase 5 Stage 1 — batch-hydrate additive seller convergence
		// fields for all auctions on the page. Non-fatal: failure leaves
		// seller display empty for the page and is logged for observability.
		sellerIDs := make([]uuid.UUID, 0, len(result.Auctions))
		for _, a := range result.Auctions {
			sellerIDs = append(sellerIDs, a.SellerID)
		}
		var hydrErr error
		sellerInfoByID, hydrErr = sellerdisplay.FetchMany(ctx, tx, sellerIDs)
		if hydrErr != nil {
			h.log.Warn("auction list seller display hydration failed, serving page with empty identity",
				zap.Int("seller_count", len(sellerIDs)),
				zap.Error(hydrErr),
			)
		}

		// Public bid counts for the page in one query (never N+1). Non-fatal:
		// a count failure serves zero counts and never fails the list.
		auctionIDs := make([]uuid.UUID, 0, len(result.Auctions))
		for _, a := range result.Auctions {
			auctionIDs = append(auctionIDs, a.ID)
		}
		if counts, countErr := h.auctionService.CountBidsBatch(ctx, tx, auctionIDs); countErr == nil {
			bidCountByID = counts
		} else {
			h.log.Warn("auction list bid count hydration failed, serving zero counts", zap.Error(countErr))
		}
		return nil
	})

	if err != nil {
		h.log.Error("Failed to list auctions",
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve auctions")
		return
	}

	// Convert to response — Product is joined and attached to each auction.
	// Scope 3 — raw internal status is owner-only: when the listing is the
	// viewer's own seller workspace, rows carry `seller_status` with the exact
	// state-machine value; public rows carry the coarsened public phase in
	// `status` and null `seller_status`.
	var ownerID *uuid.UUID
	if filter.SellerID != nil && viewerID != uuid.Nil && *filter.SellerID == viewerID {
		ownerID = &viewerID
	}
	data := make([]map[string]interface{}, len(result.Auctions))
	for i, auction := range result.Auctions {
		row := auctionToResponseWithSeller(auction, auction.Product, sellerInfoByID[auction.SellerID], ownerID)
		// Public bid count — true total (canonical "jumlah bid").
		row["bid_count"] = bidCountByID[auction.ID]
		data[i] = row
	}

	// CANONICAL COMMERCE PROMOTION BRIDGE (Marketplace Auction tab).
	// The organic list is untouched; the bridge returns a `promoted_items`
	// sidecar with an explicit inject_at index. Anonymous viewers receive
	// nothing (a Delivery Ticket binds a viewer identity).
	//
	// GEOGRAPHY: resolved from the SAME canonical authority the Feed uses
	// (viewercontext.ResolveViewerGeography over the primary address). An
	// unhydrated overlay fails closed inside the bridge.
	var geo viewercontext.GeographyOverlay
	if viewerID != uuid.Nil {
		geo = viewercontext.ResolveViewerGeography(ctx, h.identityQuery, nil, viewerID)
	}
	promoted := h.promotion.Inject(
		ctx,
		viewerID,
		geo,
		commercepromotion.PlacementAuction,
		len(data),
	)

	payload := gin.H{
		"data":        data,
		"next_cursor": result.NextCursor,
		"has_more":    result.HasMore,
	}
	if len(promoted) > 0 {
		payload["promoted_items"] = commercepromotion.ToWire(promoted)
	}
	response.Success(c, payload)
}

// errAuctionAccessHidden marks a detail read that must be hidden from the
// caller (currently a mandatory bidirectional block). It maps to the same
// non-leaking 404 as a missing auction, so the caller cannot distinguish
// "does not exist" from "you may not see it".
var errAuctionAccessHidden = errors.New("auction access hidden")

// auctionReadErrorIsNotFound reports whether a GET /auctions/:id read error
// must produce a non-leaking 404: a missing auction row (entity.ErrAuctionNotFound)
// or a must-hide access denial (errAuctionAccessHidden). Every other error is a
// storage/internal failure and must surface as 5xx. Auction status is never a
// factor — a cancelled or lapsed auction that loads is not a not-found.
func auctionReadErrorIsNotFound(err error) bool {
	return errors.Is(err, entity.ErrAuctionNotFound) || errors.Is(err, errAuctionAccessHidden)
}

// GetAuction handles GET /api/v1/auctions/:id
//
// Retrieves an auction by ID.
func (h *AuctionHandler) GetAuction(c *gin.Context) {
	ctx := c.Request.Context()

	auctionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid auction ID")
		return
	}

	// Extract viewer ID (optional)
	var viewerID uuid.UUID
	if userIDVal, exists := c.Get("user_id"); exists {
		if id, ok := userIDVal.(uuid.UUID); ok {
			viewerID = id
		}
	}

	var auction *entity.Auction
	var sellerInfo sellerdisplay.Info
	var publicOriginLine string
	// Seller's explicitly shared map location (nil = not shared).
	var publicMapLocation *addressEntity.PublicMapLocation
	var bidCount int
	var viewerRank *int
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		auction, err = h.auctionService.GetAuction(ctx, tx, auctionID)
		if err != nil {
			return err
		}

		// Block enforcement: hide auction from blocked seller's viewer
		if viewerID != uuid.Nil && auction.SellerID != viewerID {
			blocked, blockErr := blockcheck.IsBidirectionallyBlocked(ctx, tx, viewerID, auction.SellerID)
			if blockErr != nil {
				h.log.Warn("block check failed, fail-open", zap.Error(blockErr))
			}
			if blocked {
				return errAuctionAccessHidden
			}
		}

		// Phase 5 Stage 1 — hydrate additive seller convergence fields
		// inside the same transaction. Non-fatal: failure leaves seller
		// display empty and is logged for observability.
		var hydrErr error
		sellerInfo, hydrErr = sellerdisplay.FetchOne(ctx, tx, auction.SellerID)
		if hydrErr != nil {
			h.log.Warn("auction seller display hydration failed, continuing with empty identity",
				zap.String("auction_id", auctionID.String()),
				zap.String("side", "seller"),
				zap.Error(hydrErr),
			)
		}

		// Buyer-facing seller origin (city, province of the seller's primary
		// address), resolved in the same transaction as the seller block so the
		// detail card renders identity + origin from one read.
		publicOriginLine = h.auctionService.PublicOriginLine(ctx, tx, auction)
		publicMapLocation = h.auctionService.PublicMapLocation(ctx, tx, auction)

		// Public bid count (true total, never the capped page length of the bid
		// listing). Best-effort: a count failure leaves 0 and never fails the
		// detail read.
		if n, countErr := h.auctionService.CountBids(ctx, tx, auctionID); countErr == nil {
			bidCount = n
		}

		// Canonical viewer rank (1-based, best bid per bidder descending).
		// Detail-only additive field: null for anonymous viewers or when the
		// viewer has no bid. Best-effort: a rank failure leaves null and never
		// fails the detail read.
		if viewerID != uuid.Nil {
			if rank, rankErr := h.auctionService.ViewerRank(ctx, tx, auctionID, viewerID); rankErr == nil {
				viewerRank = rank
			}
		}
		return nil
	})

	if err != nil {
		// Missing row and must-hide access (bidirectional block) are the same
		// non-leaking 404; every other failure (storage/internal) is a 5xx.
		// Auction STATUS is never a factor here: a cancelled or lapsed auction
		// that loads successfully stays 200.
		if auctionReadErrorIsNotFound(err) {
			response.NotFound(c, "Auction not found")
			return
		}
		h.log.Error("Failed to get auction",
			zap.String("auction_id", auctionID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve auction")
		return
	}

	// Canonical detail projection — full Product content from auction.Product.
	resp := h.auctionDetailResponse(auction, sellerInfo, publicOriginLine, publicMapLocation, viewerID)
	// Public bid count — the true total number of bids (canonical "jumlah bid").
	resp["bid_count"] = bidCount
	// Canonical viewer rank — 1-based standing among distinct bidders (best
	// bid descending). Null for anonymous / no-bid viewers. Detail-only.
	resp["viewer_rank"] = viewerRank
	// CANONICAL PRODUCT VIEW: the detail page resolved successfully for an
	// entitled viewer. Record exactly one view (identity = Product).
	h.recordProductView(ctx, c, auction.ProductID, auction.SellerID, viewerID)
	response.Success(c, resp)
}

// ListBidsRequest holds query parameters for forSale bids.
type ListBidsRequest struct {
	Limit int `form:"limit" binding:"omitempty,min=1,max=100"`
}

// ListBids handles GET /api/v1/auctions/:id/bids
//
// Lists bids for an auction, ordered by creation time (newest first).
//
// D14 — Auction bid discovery governance convergence.
//
// Pattern A — Public Discovery ViewerContext propagation (mirrors
// /search/posts per docs/05-rollout/search-content-viewercontext-
// runtime-threading-task-design.md):
//
//   - ViewerContext is constructed at the HTTP boundary
//     (constructAuctionBidsViewerContext): AuthenticatedViewer when
//     user_id is present (the route is auth-middleware-gated, so this is
//     the production path), AnonymousViewer otherwise (defensive).
//   - Bidder identity is batched through publiccard.UserCard with
//     coarsened lifecycle via hydrateBidderLifecycleCards. The raw
//     account_status enum NEVER reaches the wire.
//   - Bidirectional user_blocks is enforced caller-side via
//     hydrateBidsBlockedSet; rows whose bidder is in the blocked set are
//     dropped before the response is written.
//   - The response wire shape removes the previously-leaked fields
//     (idempotency_key, flat bidder_username) and emits the canonical
//     publiccard.UserCard nested under `bidder`. Mobile already parses
//     `bidder` as UserBriefDto; the new shape is forward-compatible with
//     the additive identity fields landed in this batch.
//
// No evaluator is introduced on this surface — this is bounded visibility
// convergence per D14 spec, not an evaluator rollout.
func (h *AuctionHandler) ListBids(c *gin.Context) {
	ctx := c.Request.Context()

	auctionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid auction ID")
		return
	}

	var req ListBidsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.Limit <= 0 {
		req.Limit = 50
	}

	var bids []*entity.AuctionBid
	var bidderCardsByID map[uuid.UUID]publiccard.UserCard
	var blockedBidderSet map[uuid.UUID]struct{}
	var totalBids int
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// Canonical Pattern A ViewerContext construction inside the
		// transaction scope so overlay hydration reuses the request tx.
		vc := constructAuctionBidsViewerContext(c, tx)

		var err error
		bids, err = h.auctionService.ListBids(ctx, tx, auctionID, req.Limit)
		if err != nil {
			return err
		}

		// True total bid count (the page length below is capped by limit).
		// Best-effort: a count failure leaves 0.
		if n, countErr := h.auctionService.CountBids(ctx, tx, auctionID); countErr == nil {
			totalBids = n
		}

		// D14 — caller-batched bidder identity + lifecycle hydration.
		bidderCardsByID = hydrateBidderLifecycleCards(ctx, tx, bids)

		// D14 — caller-batched bidirectional block resolution. Anonymous
		// viewers receive an empty set (block semantics are viewer-
		// relative); DB hydration failures fail-OPEN per the D14 spec.
		blockedBidderSet = hydrateBidsBlockedSet(ctx, tx, vc, bids)
		return nil
	})

	if err != nil {
		h.log.Error("Failed to list bids",
			zap.String("auction_id", auctionID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve bids")
		return
	}

	bidResponses := make([]map[string]interface{}, 0, len(bids))
	for _, bid := range bids {
		if _, blocked := blockedBidderSet[bid.BidderID]; blocked {
			continue
		}
		bidResponses = append(bidResponses, bidToResponseWithBidderCard(bid, bidderCardsByID[bid.BidderID]))
	}

	response.Success(c, gin.H{
		"auction_id": auctionID.String(),
		"bids":       bidResponses,
		"count":      len(bidResponses),
		// True total number of bids for this auction (canonical "jumlah bid"),
		// independent of the page limit that bounds `count`/`bids`.
		"total": totalBids,
	})
}

// auctionDetailResponse builds the canonical detail response for
// GET /api/v1/auctions/:id. It is the ONLY serializer wired to the detail
// route and carries the full Product content (title, description, media,
// koi attributes, certificates, preparation) read from auction.Product,
// plus viewer_capabilities for the current viewer
// (nil viewerID = anonymous).
func (h *AuctionHandler) auctionDetailResponse(
	a *entity.Auction,
	seller sellerdisplay.Info,
	publicOriginLine string,
	publicMapLocation *addressEntity.PublicMapLocation,
	viewerID uuid.UUID,
) map[string]interface{} {
	var viewerIDPtr *uuid.UUID
	if viewerID != uuid.Nil {
		viewerIDPtr = &viewerID
	}
	return auctionToDetailResponseWithSeller(
		a,
		*buildAuctionSellerCard(a, seller),
		seller,
		a.Product,
		publicOriginLine,
		publicMapLocation,
		viewerIDPtr,
	)
}

// buildAuctionSellerCard constructs the canonical seller PublicCard for an
// auction. Lifecycle coarsening (user-identity axis from account_status /
// deleted_at, seller-trust axis from subscription_status) and tier gating
// live here so every auction read surface hydrating sellerdisplay.Info
// produces an identical card.
func buildAuctionSellerCard(
	a *entity.Auction,
	seller sellerdisplay.Info,
) *publiccard.SellerCard {
	var auctionSellerAvatar *string
	if a := strings.TrimSpace(seller.AvatarURL); a != "" {
		auctionSellerAvatar = mediaresolve.ResolveOptional(&a)
	}
	// Fail-closed unknown: users.account_status is NOT NULL in schema, so
	// an empty raw status means the users row was never read (missing user
	// or failed hydration) — never a confirmed-active seller. Mirror
	// buildForSaleSellerProjection: degrade to unavailable, never active.
	// "removed" is not used here: absence of data proves nothing deleted.
	auctionUserLifecycle := string(viewercontext.PublicLifecycleStateUnavailable)
	if seller.AccountStatus != "" {
		auctionUserLifecycle = string(viewercontext.CoarsenLifecycle(seller.AccountStatus, seller.IsDeleted))
	}
	auctionSellerTrustLifecycle := string(viewercontext.CoarsenSellerTrust(seller.SubscriptionStatus))
	card := publiccard.NewSellerCardWithBothLifecycles(
		a.SellerID, seller.Username, auctionSellerAvatar,
		seller.FarmName,
		auctionUserLifecycle,
		auctionSellerTrustLifecycle,
		seller.Tier,
	)
	card.User.IsKYCVerified = seller.IsKYCVerified
	if auctionUserLifecycle == string(viewercontext.PublicLifecycleStateActive) {
		if a := strings.TrimSpace(seller.StoreImageURL); a != "" {
			card.StoreImageURL = mediaresolve.ResolveOptional(&a)
		}
	}
	return &card
}

// sellerStatusForViewer returns the exact internal auction status only for
// the owning seller; every other viewer gets null. The raw state-machine
// value never crosses the public boundary (Scope 3).
func sellerStatusForViewer(a *entity.Auction, viewerID *uuid.UUID) *string {
	if viewerID == nil || *viewerID == uuid.Nil || *viewerID != a.SellerID {
		return nil
	}
	s := string(a.Status)
	return &s
}

// auctionToResponse converts an auction entity to API response.
// Used for create/update/cancel responses. Caller is responsible for
// passing the associated Product entity so title/description/media are
// included in the response. These are owner-only write surfaces, so the
// response carries the exact internal state as `seller_status`.
func auctionToResponse(a *entity.Auction, product *productEntity.Product, ownerID uuid.UUID) map[string]interface{} {
	return auctionToResponseWithSeller(a, product, sellerdisplay.Info{}, &ownerID)
}

// auctionToResponseWithSeller renders auction JSON with seller display
// fields hydrated from sellerdisplay.Info. Used by list/discovery and
// write (create/update/cancel) endpoints that batch-fetch seller info to
// avoid N+1. The detail endpoint (GET /api/v1/auctions/:id) uses the
// canonical superset auctionToDetailResponseWithSeller via
// (*AuctionHandler).auctionDetailResponse.
//
// Product content (title, description, media, fish attributes,
// preparation) is read from the Product entity — the auction entity no longer
// carries duplicate content fields. The SAME content block is emitted on list
// and detail payloads and matches for_saleToResponseWithSeller key-for-key
// (for_sale parity: discovery cards must render media from the same wire slot
// regardless of sale channel).
//
// Scope 3 — status boundary: `status` carries the coarsened public phase
// vocabulary ({scheduled, active, waiting_settlement, ended, cancelled});
// non-public internal states are never emitted. The exact internal state crosses the wire ONLY
// via `seller_status`, and only when viewerID is the owning seller — for
// every other viewer it is null. Anonymous callers pass nil.
func auctionToResponseWithSeller(
	a *entity.Auction,
	product *productEntity.Product,
	seller sellerdisplay.Info,
	viewerID *uuid.UUID,
) map[string]interface{} {
	auctionSellerCard := buildAuctionSellerCard(a, seller)

	title := ""
	description := ""
	var thumbnail *string
	// PRODUCT CONTENT BLOCK — one authority (Product storage keys), one shape,
	// both sale channels, both list and detail. Both wire slots carry the SAME
	// resolved CloudFront URLs. Kept non-nil so the wire never emits a null
	// media slot (cards treat null and [] differently).
	mediaURLs := []string{}
	var productMedia []productEntity.ProductMedia
	if product != nil {
		title = product.Title
		description = product.Description
		productMedia = product.MediaURLs
		if product.MediaURLs != nil {
			mediaURLs = commerceshared.ResolveReadableMediaReferences(productEntity.URLs(product.MediaURLs))
		}
		if t := commerceshared.ResolveReadableCardThumbnailURL(product.MediaURLs); t != "" {
			thumbnail = &t
		}
	}

	auctionCard := publiccard.NewAuctionCard(
		a.ID,
		title,
		thumbnail,
		a.CurrentBid,
		a.BuyNowPrice,
		a.EndAt.UTC().Format(time.RFC3339),
		a.Status.PublicLifecycle(),
		auctionSellerCard,
	)

	resp := map[string]interface{}{
		"id":            a.ID.String(),
		"seller_id":     a.SellerID.String(),
		"product_id":    a.ProductID.String(),
		"title":         title,
		"description":   description,
		"start_price":   a.StartPrice,
		"bid_increment": a.BidIncrement,
		"buy_now_price": a.BuyNowPrice,
		"start_at":      a.StartAt.UTC().Format(time.RFC3339),
		"end_at":        a.EndAt.UTC().Format(time.RFC3339),
		"current_bid":   a.CurrentBid,
		"current_winner_id": func() *string {
			if a.CurrentWinnerID != nil {
				s := a.CurrentWinnerID.String()
				return &s
			}
			return nil
		}(),
		// Settlement method — HOW this run was won (bid_win / buy_now). Null
		// when no settlement is committed (no winner yet, ended without a sale,
		// or released back to the market). This is the authority that lets a
		// consumer tell a Buy Now sale apart from a bid-win and from an auction
		// that ended without a sale.
		"settlement_method": func() *string {
			if a.SettlementMethod == "" {
				return nil
			}
			s := string(a.SettlementMethod)
			return &s
		}(),
		"status":            a.Status.PublicPhase(),
		"lifecycle":         a.Status.PublicLifecycle(),
		"seller_status":     sellerStatusForViewer(a, viewerID),
		"created_at":        a.CreatedAt.Format(time.RFC3339),
		"updated_at":        a.UpdatedAt.Format(time.RFC3339),
		"seller_username":   seller.Username,
		"seller_farm_name":  seller.FarmName,
		"seller_avatar_url": mediaresolve.ResolveOptionalValue(seller.AvatarURL),
		// Product content block (see doc comment). Identical key set to
		// for_saleToResponseWithSeller — proven by the parity contract test.
		"media":      commerceshared.MediaWireItems(productMedia, a.CreatedAt),
		"media_urls": mediaURLs,
		"auction":    auctionCard,
	}
	if product != nil {
		resp["variety"] = product.VarietyDisplay()
		resp["variety_id"] = nilOrUUIDString(product.VarietyID)
		resp["variety_custom"] = product.VarietyCustom
		resp["size_cm"] = product.SizeCm
		resp["age_months"] = product.AgeMonths
		resp["gender"] = product.Gender
		resp["breeder"] = product.Breeder
		resp["bloodline"] = product.Bloodline
		resp["certificates"] = product.Certificates
		resp["preparation_time"] = product.PreparationTime
	}
	return resp
}

// bidToResponse converts an auction bid entity to the public API
// response shape.
//
// D14 — Auction bid discovery governance convergence.
//
// The PlaceBid write path does NOT pre-fetch the bidder identity for
// the response (the bid was just created by the caller themselves, so
// the caller already has their own identity). The public response shape
// matches ListBids — the `bidder` nested card is emitted without
// lifecycle (caller can render their own identity from local state),
// and the previously-leaked fields (idempotency_key, flat
// bidder_username) are NEVER emitted.
//
// Removed (D14):
//   - "idempotency_key" — client-supplied token; was enumerable via the
//     read path and is not part of the public bid history contract.
//   - "bidder_username" (flat scalar) — superseded by the nested
//     `bidder` UserCard whose `username` field is the canonical
//     identity surface.
func bidToResponse(b *entity.AuctionBid) map[string]interface{} {
	return bidToResponseWithBidderCard(b, publiccard.UserCard{})
}

// bidToResponseWithBidderCard renders the canonical public bid JSON
// with the bidder identity nested as a publiccard.UserCard (carrying
// coarsened lifecycle when hydrated).
//
// The caller MUST batch-hydrate the bidder card via
// hydrateBidderLifecycleCards before invoking this builder. An empty
// (zero-value) card is acceptable for write paths (PlaceBid) where the
// caller is themselves the bidder — the card's `id` field defaults to
// the entity's BidderID via the fallback below so the wire shape stays
// uniform.
//
// Wire fields:
//   - id, auction_id, bidder_id, amount, created_at (unchanged from
//     pre-D14)
//   - bidder: nested UserCard {id, username, display_name, avatar_url,
//     lifecycle}
//
// Public boundary: raw account_status, deleted_at, email,
// idempotency_key NEVER reach this builder. UserCard fields are the
// only identity surface.
func bidToResponseWithBidderCard(
	b *entity.AuctionBid,
	bidder publiccard.UserCard,
) map[string]interface{} {
	if bidder.ID == uuid.Nil {
		// Write-path fallback: caller did not batch-hydrate. Emit a
		// username-empty card so the wire shape is uniform; the caller
		// already knows their own identity and does not need it echoed
		// back here. No UUID-derived username is ever formed.
		bidder = publiccard.Anonymous(b.BidderID)
	}
	return map[string]interface{}{
		"id":         b.ID.String(),
		"auction_id": b.AuctionID.String(),
		"bidder_id":  b.BidderID.String(),
		"amount":     b.Amount,
		"created_at": b.CreatedAt.Format(time.RFC3339),
		"bidder":     bidder,
	}
}

// nilOrUUIDString projects a nullable variety master id onto the wire.
func nilOrUUIDString(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}
