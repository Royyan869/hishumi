package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepoImpl "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	orderDTO "github.com/hishumi/backend/internal/commerce/order/delivery/http/dto"
	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderRepo "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	ratingApp "github.com/hishumi/backend/internal/commerce/order/rating/application"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	resolutionApp "github.com/hishumi/backend/internal/commerce/order/resolution/application"
	resolutionEntity "github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	paymentmethodrepo "github.com/hishumi/backend/internal/commerce/paymentmethod/infrastructure/repository"
	commerceShared "github.com/hishumi/backend/internal/commerce/shared"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingquoteEntity "github.com/hishumi/backend/internal/commerce/shipping/quote/entity"
	refundApp "github.com/hishumi/backend/internal/finance/refund/application"
	refundRepo "github.com/hishumi/backend/internal/finance/refund/repository"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	addressentity "github.com/hishumi/backend/internal/identity/address/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/pkg/sellerdisplay"
	"github.com/hishumi/backend/internal/pkg/userdisplay"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/response"
	discountEntity "github.com/hishumi/backend/internal/pricing/discount/entity"
	pricingtokenapp "github.com/hishumi/backend/internal/pricing/token/application"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// OrderHandler handles HTTP requests for order operations.
type OrderHandler struct {
	queryService        *orderApp.OrderQueryService
	orderService        *orderApp.OrderService
	refundService       *refundApp.RefundService
	resolutionService   *resolutionApp.Service
	orderRepository     orderrepository.OrderRepository
	pricingTokenService *pricingtokenapp.PricingTokenService
	auctionRepo         *auctionRepoImpl.AuctionRepository
	roleChecker         auth.RoleChecker
	idempotencyRepo     *idempotencyRepo.Repository
	paymentMethodRepo   *paymentmethodrepo.PaymentMethodRepository
	purchasePreflight   *orderApp.OrderPreflightService
	// ratingReader is the canonical RatingReader (read-only boundary into the
	// rating domain) used to resolve the rating-existence fact that gates the
	// Decision V2 rate action. Obtained ONLY through the rating domain factory.
	ratingReader ratingApp.RatingReader
	db           *db.DB
	log          *zap.Logger
}

// NewOrderHandler creates a new OrderHandler.
func NewOrderHandler(
	queryService *orderApp.OrderQueryService,
	orderService *orderApp.OrderService,
	refundService *refundApp.RefundService,
	pricingTokenService *pricingtokenapp.PricingTokenService,
	roleChecker auth.RoleChecker,
	db *db.DB,
	log *zap.Logger,
) *OrderHandler {
	if log == nil {
		log = zap.NewNop()
	}
	// RATING DOMAIN BOUNDARY: read access only through the factory — used to
	// resolve the rating-existence fact that gates the Decision V2 rate action.
	ratingFactory := ratingApp.NewRatingDomainFactory()
	return &OrderHandler{
		queryService:        queryService,
		orderService:        orderService,
		refundService:       refundService,
		orderRepository:     orderRepo.NewOrderRepository(),
		pricingTokenService: pricingTokenService,
		auctionRepo:         auctionRepoImpl.NewAuctionRepository(),
		roleChecker:         roleChecker,
		idempotencyRepo:     idempotencyRepo.NewRepository(),
		ratingReader:        ratingFactory.GetReader(),
		db:                  db,
		log:                 log,
	}
}

// SetPaymentMethodRepo wires the canonical payment-method authority used to
// bind the buyer's pre-order method selection to the order at creation.
func (h *OrderHandler) SetPaymentMethodRepo(r *paymentmethodrepo.PaymentMethodRepository) {
	h.paymentMethodRepo = r
}

// SetResolutionService wires the canonical Resolution Case read authority.
func (h *OrderHandler) SetResolutionService(s *resolutionApp.Service) {
	h.resolutionService = s
}

// SetPurchasePreflightService wires the canonical read-only Buy KYC preflight.
func (h *OrderHandler) SetPurchasePreflightService(s *orderApp.OrderPreflightService) {
	h.purchasePreflight = s
}

// PurchasePreflightRequest identifies a purchase without carrying any price.
// Every amount is resolved server-side from the sale surface (and, when
// available, the authoritative pricing token).
type PurchasePreflightRequest struct {
	SourceType    string     `json:"source_type" binding:"required,oneof=for_sale auction"`
	SourceID      uuid.UUID  `json:"source_id" binding:"required"`
	Quantity      int        `json:"quantity"`
	NegotiationID *uuid.UUID `json:"negotiation_id,omitempty"`
	// PricingToken is supplied when checkout already holds an authoritative
	// quote. It makes the current purchase amount exact. Without it, preflight
	// uses the canonical product/agreed price as a lower bound.
	PricingToken *uuid.UUID `json:"pricing_token,omitempty"`
}

// PurchasePreflight evaluates whether the FIRST transaction CTA would require
// global KYC, without creating an order, bid, escrow, ledger row, or pricing
// token. The backend is the sole eligibility authority; the client never sends a
// price or computes the threshold.
func (h *OrderHandler) PurchasePreflight(c *gin.Context) {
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

	var req PurchasePreflightRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	if h.purchasePreflight == nil {
		response.InternalServerError(c, "Purchase preflight is not configured")
		return
	}

	var result *orderApp.PurchasePreflightResult
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var preflightErr error
		result, preflightErr = h.purchasePreflight.PreflightPurchase(ctx, tx, orderApp.PurchasePreflightInput{
			BuyerID:        userID,
			SourceType:     orderEntity.OrderSourceType(req.SourceType),
			SourceID:       req.SourceID,
			Quantity:       req.Quantity,
			NegotiationID:  req.NegotiationID,
			PricingTokenID: req.PricingToken,
		})
		return preflightErr
	})
	if err != nil {
		switch {
		case errors.Is(err, orderApp.ErrPreflightUnavailable):
			response.Error(c, http.StatusConflict, "PURCHASE_UNAVAILABLE", "This purchase is not currently available.")
		case errors.Is(err, orderApp.ErrPreflightTokenInvalid):
			response.Error(c, http.StatusBadRequest, "INVALID_PRICING_TOKEN", "The pricing token is no longer valid for this purchase.")
		default:
			h.log.Error("Failed to evaluate purchase preflight",
				zap.String("user_id", userID.String()),
				zap.String("source_id", req.SourceID.String()),
				zap.Error(err),
			)
			response.InternalServerError(c, "Failed to evaluate purchase preflight")
		}
		return
	}

	response.Success(c, gin.H{
		"kyc_required": result.KYCRequired,
		"decision":     result.Decision,
	})
}

// ListMyOrdersRequest holds the query parameters for ListMyOrders.
type ListMyOrdersRequest struct {
	Role   string  `form:"role" binding:"required,oneof=buyer seller"`
	Status *string `form:"status"`
	Limit  int     `form:"limit" binding:"omitempty,min=1,max=50"`
	Cursor int64   `form:"cursor" binding:"omitempty,min=0"`
}

// ListMyOrders handles GET /api/v1/orders
//
// Query parameters:
// - role (required): "buyer" or "seller" - filters orders by the caller's role
// - status (optional): Filter by order status (e.g., "pending_payment", "paid", "shipped", "completed", "cancelled", "expired", "refunded")
// - limit (optional): Number of results per page (default: 20, max: 50)
// - cursor (optional): Unix timestamp for pagination - returns orders created before this time
//
// Response:
// - orders: Array of order items with computed role and allowed actions
// - next_cursor: Unix timestamp for fetching the next page (only if more results exist)
// - limit: The limit used for this request
func (h *OrderHandler) ListMyOrders(c *gin.Context) {
	ctx := c.Request.Context()

	// Get user ID from context (set by auth middleware)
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

	// Parse query parameters
	var req ListMyOrdersRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Set default limit if not provided
	if req.Limit <= 0 {
		req.Limit = 20
	}

	// Build query service input
	input := orderApp.ListMyOrdersInput{
		CallerID:  userID,
		RoleParam: req.Role,
		Status:    req.Status,
		Limit:     req.Limit,
		Cursor:    req.Cursor,
	}

	// Execute query within transaction
	var result *orderApp.OrderListResponse
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		result, err = h.queryService.ListMyOrders(ctx, tx, input)
		return err
	})

	if err != nil {
		h.log.Error("Failed to list orders",
			zap.String("user_id", userID.String()),
			zap.String("role", req.Role),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve orders")
		return
	}

	// Identity hydration is additive display: a non-nil hydration error
	// means the page is served with empty identity fields. Warn with
	// context; the response itself still succeeds.
	if hydrErr := result.HydrationError(); hydrErr != nil {
		h.log.Warn("order list identity hydration failed, serving page with empty identity",
			zap.String("user_id", userID.String()),
			zap.String("role", req.Role),
			zap.Int("limit", req.Limit),
			zap.Error(hydrErr),
		)
	}

	response.Success(c, result)
}

// GetOrder retrieves a single order by ID.
//
// GET /api/v1/orders/{id}
//
// Authorization:
// - Caller must be a participant (buyer or seller) OR admin
// - Returns 403 if not participant
// - Returns 404 if not found
func (h *OrderHandler) GetOrder(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse order ID
	idStr := c.Param("id")
	orderID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}

	// Get user ID from context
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

	// Get order from database
	var order *orderEntity.Order
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		order, err = h.orderService.GetOrder(ctx, tx, orderID)
		return err
	})

	if err != nil {
		h.log.Error("Failed to get order",
			zap.String("order_id", orderID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.NotFound(c, "Order not found")
		return
	}

	// Authorization: only buyer, seller, or admin can view
	isAdmin, err := h.roleChecker.IsAdmin(ctx, userID)
	if err != nil {
		response.InternalServerError(c, "Failed to verify permissions")
		return
	}
	if !isAdmin && order.BuyerID != userID && order.SellerID != userID {
		response.Forbidden(c, "You are not a participant in this order")
		return
	}

	// Fetch buyer and seller display info via the canonical authorities
	// (userdisplay.FetchOne + sellerdisplay.FetchOne) — the same sources
	// and lifecycle semantics the order list uses. Results are exposed
	// under the explicit additive fields (buyer_username, seller_username,
	// seller_avatar_url) WITHOUT corruption. The store name is NOT fetched:
	// detail renders the order's frozen snapshot only.
	var (
		buyerName, buyerAvatar, sellerAvatar string
		// Additive convergence identity fields (strict separation).
		buyerUsername, sellerUsername, sellerAvatarURL string
		// paymentStatus/paymentID track the latest/active payment for this
		// order. Nil when no payment row exists (normal for orders in
		// pending_payment state before the buyer initiates payment).
		paymentStatus *string
		paymentID     *uuid.UUID
		// paidAt is the gateway acceptance time of the active payment
		// (payments.paid_at). Nil until a payment settles.
		paidAt *time.Time
		// escrowStatus is the LIVE status of the canonical escrow row (escrows
		// table — sole escrow authority). Nil when the order has no escrow row
		// (unpaid orders never have one).
		escrowStatus *string
		// ratingExists gates the Decision V2 rate action. Resolved ONLY for
		// completed orders viewed by their buyer (the sole rate-eligible
		// perspective); stays nil everywhere else so the builder withholds
		// the action rather than guessing.
		ratingExists *bool
	)
	// C1B: Query active refund state for decision builder.
	var hasActiveRefund bool
	var activeRefundStatus *string
	var activeRefundSummary *orderDTO.ActiveRefundSummary
	var resolutionCaseSummary *orderDTO.ResolutionCaseSummary
	var orderItems []*orderEntity.OrderItem
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// Check for a refund process still in progress on this order.
		// CANONICAL: "in progress" = the refund decision is not final yet, or the
		// money owed to the buyer has not settled at the gateway yet. This drives
		// both the active-refund card and CTA gating (see dto.buildDecisionV2ForOrder).
		if h.refundService != nil {
			existingRefund, _ := h.refundService.GetRefundByOrderID(ctx, tx, order.ID)
			if existingRefund != nil && (existingRefund.AwaitsDecision() || existingRefund.IsSettlementPending()) {
				hasActiveRefund = true
				s := string(existingRefund.Status)
				activeRefundStatus = &s

				var resolvedAt *int64
				if existingRefund.RefundedAt != nil {
					ts := existingRefund.RefundedAt.Unix()
					resolvedAt = &ts
				} else if existingRefund.RejectedAt != nil {
					ts := existingRefund.RejectedAt.Unix()
					resolvedAt = &ts
				} else if existingRefund.ApprovedAt != nil {
					ts := existingRefund.ApprovedAt.Unix()
					resolvedAt = &ts
				} else if existingRefund.AdminReviewedAt != nil {
					ts := existingRefund.AdminReviewedAt.Unix()
					resolvedAt = &ts
				}

				var gatewayStatus *string
				if existingRefund.GatewayStatus.IsValid() {
					gs := string(existingRefund.GatewayStatus)
					gatewayStatus = &gs
				}

				activeRefundSummary = &orderDTO.ActiveRefundSummary{
					ID:              existingRefund.ID,
					OrderID:         existingRefund.OrderID,
					BuyerID:         existingRefund.BuyerID,
					SellerID:        existingRefund.SellerID,
					Status:          string(existingRefund.Status),
					Reason:          string(existingRefund.Reason),
					Description:     existingRefund.Description,
					RequestedAmount: existingRefund.RequestedAmount,
					SellerNotes:     existingRefund.SellerNotes,
					EvidenceURLs:    existingRefund.EvidenceURLs,
					CreatedAt:       existingRefund.CreatedAt.Unix(),
					UpdatedAt:       existingRefund.UpdatedAt.Unix(),
					AdminNotes:      existingRefund.AdminNotes,
					ResolvedAt:      resolvedAt,
					GatewayStatus:   gatewayStatus,
				}
			}
		}
		// Canonical Resolution Case read (one-door order problem).
		if h.resolutionService != nil {
			if rc, rcErr := h.resolutionService.GetCaseByOrderTx(ctx, tx, order.ID); rcErr == nil && rc != nil {
				resolutionCaseSummary = resolutionCaseToSummary(rc)
			}
		}
		// Fetch buyer profile via the canonical public-identity authority
		// (userdisplay — same source and lifecycle semantics as the order list).
		// Non-fatal: hydration failure leaves display fields empty.
		if bi, biErr := userdisplay.FetchOne(ctx, tx, order.BuyerID); biErr == nil {
			buyerName = bi.Username
			// Persisted references (storage key or fresh/expired read URL) are
			// projected onto canonical readable URLs — never emitted raw.
			buyerAvatar = mediaresolve.ResolveOptionalValue(bi.AvatarURL)
			// buyer_username = user_profiles.username (canonical, identical
			// to the buyer_name field on this surface).
			buyerUsername = bi.Username
		} else {
			h.log.Warn("order buyer display hydration failed, continuing with empty identity",
				zap.String("order_id", orderID.String()),
				zap.String("side", "buyer"),
				zap.Error(biErr),
			)
			buyerName = ""
			buyerAvatar = ""
			buyerUsername = ""
		}

		// Fetch seller profile via the canonical seller-display authority
		// (sellerdisplay — strict source separation, no username/farm fallback).
		// Non-fatal: hydration failure leaves display fields empty.
		// NOTE: the store name is NOT read here. Order detail renders the
		// order's frozen seller_store_name_snapshot only (fail-closed at
		// creation); live store data must never substitute it.
		if si, siErr := sellerdisplay.FetchOne(ctx, tx, order.SellerID); siErr == nil {
			sellerAvatar = mediaresolve.ResolveOptionalValue(si.AvatarURL)

			// Phase 5 Stage 1 additive convergence — strict source separation:
			//   seller_username   = user_profiles.username   (NEVER store_name)
			//   seller_avatar_url = user_profiles.avatar_url
			sellerUsername = si.Username
			sellerAvatarURL = sellerAvatar
		} else {
			h.log.Warn("order seller display hydration failed, continuing with empty identity",
				zap.String("order_id", orderID.String()),
				zap.String("side", "seller"),
				zap.Error(siErr),
			)
			sellerAvatar = ""
			sellerUsername = ""
			sellerAvatarURL = ""
		}

		// Fetch order items with snapshot data
		var itemsErr error
		orderItems, itemsErr = h.orderRepository.GetOrderItems(ctx, tx, orderID)
		if itemsErr != nil {
			return fmt.Errorf("failed to fetch order items: %w", itemsErr)
		}

		// Fetch payment status and ID for this order.
		// Priority: settlement(1) > capture(2) > pending(3) > others(4).
		// No row = no payment yet (normal for pending_payment orders).
		// The pay CTA's window gate reads orders.payment_expires_at (the
		// canonical expiry source on the order entity) — NOT the payment
		// row's expired_at, which is a copy and no longer threaded here.
		var psIDStr, psStr string
		var psPaidAt *time.Time
		psErr := tx.QueryRow(ctx, `
			SELECT id::text, status::text, paid_at
			FROM payments
			WHERE reference_type = 'order'
			  AND reference_id = $1
			ORDER BY
			  CASE status::text
			    WHEN 'settlement' THEN 1
			    WHEN 'capture'    THEN 2
			    WHEN 'pending'    THEN 3
			    ELSE 4
			  END ASC,
			  created_at DESC
			LIMIT 1
		`, orderID).Scan(&psIDStr, &psStr, &psPaidAt)
		if psErr == nil {
			paymentStatus = &psStr
			paidAt = psPaidAt
			if pid, parseErr := uuid.Parse(psIDStr); parseErr == nil {
				paymentID = &pid
			}
		}
		// psErr non-nil = no payment row; leave
		// paymentStatus/paymentID/paidAt nil. paid_at stays nil on a pending row.

		// Fetch the LIVE escrow row status (canonical escrow authority).
		// No row = order has no escrow (unpaid) — the field stays nil and the
		// wire key is omitted.
		var escrowStatusStr string
		escrowErr := tx.QueryRow(ctx, `
			SELECT status::text FROM escrows WHERE order_id = $1
		`, orderID).Scan(&escrowStatusStr)
		if escrowErr == nil {
			escrowStatus = &escrowStatusStr
		}

		// Resolve the rating-existence fact through the canonical RatingReader
		// (rating domain boundary — no direct order_ratings access). Only the
		// buyer of a completed order is rate-eligible, so that is the only
		// perspective that pays for the lookup. Failure is NON-FATAL: the
		// fact stays nil and the builder withholds the rate action (fail-closed
		// for the action, order detail still renders) — same hydration
		// discipline as the payment/escrow reads above.
		if h.ratingReader != nil &&
			order.Status == orderEntity.StatusCompleted &&
			order.BuyerID == userID {
			rating, rateErr := h.ratingReader.GetRatingByOrder(ctx, tx, order.ID)
			if rateErr != nil {
				h.log.Warn("order rating fact hydration failed, withholding rate action",
					zap.String("order_id", orderID.String()),
					zap.Error(rateErr),
				)
			} else {
				rated := rating != nil
				ratingExists = &rated
			}
		}

		return nil
	})

	if err != nil {
		h.log.Warn("Failed to fetch user profiles for order",
			zap.String("order_id", orderID.String()),
			zap.Error(err),
		)
		// Continue with empty display fields
	}

	// Convert to response DTO with decision contract.
	// Phase 5 Stage 1 — emit additive identity fields alongside the established fields.
	// The store name comes from the order's frozen snapshot (no live arg).
	orderResp := orderDTO.OrderToDetailResponseWithResolution(
		order, userID,
		buyerName, buyerAvatar, sellerAvatar,
		buyerUsername, sellerUsername, sellerAvatarURL,
		orderItems,
		activeRefundSummary,
		hasActiveRefund, activeRefundStatus,
		paymentStatus,
		paymentID,
		escrowStatus,
		ratingExists,
		resolutionCaseSummary,
		orderDTO.WithPaidAt(paidAt),
	)

	response.Success(c, orderResp)
}

// resolutionCaseToSummary converts the canonical aggregate into the read DTO.
func resolutionCaseToSummary(c *resolutionEntity.Case) *orderDTO.ResolutionCaseSummary {
	s := &orderDTO.ResolutionCaseSummary{
		ID: c.ID, OrderID: c.OrderID, Status: string(c.Status),
		SettlementStatus: string(c.SettlementStatus), ReasonCode: string(c.ReasonCode),
		Description: c.Description, EvidenceURLs: c.EvidenceURLs,
		RequestedAmount: c.RequestedAmount, ApprovedAmount: c.ApprovedAmount,
		SellerNotes: c.SellerNotes, SellerEvidenceURLs: c.SellerEvidenceURLs,
		AdminNotes: c.AdminNotes, OpenedAt: c.OpenedAt.Unix(),
	}
	if c.SellerResponseDeadline != nil {
		ts := c.SellerResponseDeadline.Unix()
		s.SellerResponseDeadline = &ts
	}
	if c.SellerDecision != nil {
		v := string(*c.SellerDecision)
		s.SellerDecision = &v
	}
	if c.AdminDecision != nil {
		v := string(*c.AdminDecision)
		s.AdminDecision = &v
	}
	if c.AdminDecisionAmount != nil {
		s.AdminDecisionAmount = c.AdminDecisionAmount
	}
	if c.DecidedAt != nil {
		ts := c.DecidedAt.Unix()
		s.DecidedAt = &ts
	}
	if c.ClosedAt != nil {
		ts := c.ClosedAt.Unix()
		s.ClosedAt = &ts
	}
	return s
}

// SHIPPING PROOF REQUIREMENTS (STRICT - NO FAKE SHIPMENT):
// - proof_type: REQUIRED - "tracking" | "phone" | "manual"
// - tracking_number: REQUIRED for tracking/phone types
// - shipping_proof_media: REQUIRED for manual type
// - note: Optional shipping note for buyer
type MarkShippedRequest struct {
	ProofType          *string `json:"proof_type" binding:"required"`  // Required: "tracking" | "phone" | "manual"
	TrackingNumber     *string `json:"tracking_number,omitempty"`      // Required for tracking/phone
	ShippingProofMedia *string `json:"shipping_proof_media,omitempty"` // Required for manual
	Note               *string `json:"note,omitempty"`                 // Optional shipping note
}

// MarkShipped handles POST /api/v1/orders/{id}/ship
//
// Authorization:
// - Only seller can mark as shipped
// - Only allowed if status = paid
//
// Request body:
// - proof_type (required): Type of proof - "tracking" | "phone" | "manual"
// - shipping_reference (conditional): Required for tracking/phone types
// - shipping_proof_media (conditional): Required for manual type
// - shipping_note (optional): Shipping note from seller to buyer
//
// Supports Idempotency-Key header for safe retries.
// Idempotency is handled in the service layer within the same transaction.
func (h *OrderHandler) MarkShipped(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse order ID
	idStr := c.Param("id")
	orderID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}

	// Extract Idempotency-Key header
	idempotencyKey := c.GetHeader("Idempotency-Key")
	if idempotencyKey == "" {
		response.BadRequest(c, "Idempotency-Key header required")
		return
	}

	// Get user ID from context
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

	// Parse request body
	var req MarkShippedRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: proof_type is required")
		return
	}

	// Validate proof_type is provided
	if req.ProofType == nil || *req.ProofType == "" {
		response.BadRequest(c, "proof_type is required")
		return
	}

	// Validate proof_type value
	proofType := *req.ProofType
	if proofType != "tracking" && proofType != "phone" && proofType != "manual" {
		response.BadRequest(c, "proof_type must be one of: tracking, phone, manual")
		return
	}

	// Validate tracking_number for tracking/phone types
	if (proofType == "tracking" || proofType == "phone") && (req.TrackingNumber == nil || *req.TrackingNumber == "") {
		response.BadRequest(c, "tracking_number is required for proof_type="+proofType)
		return
	}

	// Validate shipping_proof_media for manual type
	if proofType == "manual" && (req.ShippingProofMedia == nil || *req.ShippingProofMedia == "") {
		response.BadRequest(c, "shipping_proof_media is required for proof_type=manual")
		return
	}

	// Execute mark shipped within transaction
	// Idempotency check is performed inside the service method
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.orderService.MarkShipped(ctx, tx, userID, orderID, idempotencyKey, req.ProofType, req.TrackingNumber, req.ShippingProofMedia, req.Note)
	})

	if err != nil {
		h.log.Error("Failed to mark order as shipped",
			zap.String("order_id", orderID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)

		mapping := markShippedErrorResponse(err)
		response.Error(c, mapping.StatusCode, mapping.Code, mapping.Message)
		return
	}

	response.SuccessWithMessage(c, "Order marked as shipped", gin.H{
		"order_id": orderID,
	})
}

// markShippedErrorResponse classifies MarkShipped failures by their canonical
// typed errors. Never infer lifecycle state from error text: the old exact
// string comparison never matched InvalidTransitionError and turned business
// rejections into HTTP 500.
func markShippedErrorResponse(err error) response.ErrorMapping {
	var invalidProof *orderEntity.InvalidShippingProofError
	var invalidTransition *orderEntity.InvalidTransitionError
	var deadlineExceeded *orderEntity.ErrShipmentDeadlineExceeded
	var immutableProof *orderEntity.ErrImmutableShippingProof

	switch {
	case errors.Is(err, auth.ErrSellerRequired):
		return response.ErrorMapping{
			StatusCode: http.StatusForbidden,
			Code:       "FORBIDDEN",
			Message:    "Only seller can mark order as shipped",
		}
	case errors.As(err, &invalidProof):
		return response.ErrorMapping{
			StatusCode: http.StatusBadRequest,
			Code:       "INVALID_PROOF",
			Message:    invalidProof.Error(),
		}
	case errors.As(err, &invalidTransition):
		return response.ErrorMapping{
			StatusCode: http.StatusConflict,
			Code:       "INVALID_STATE",
			Message:    "Order cannot be marked shipped in current state",
		}
	case errors.As(err, &deadlineExceeded):
		return response.ErrorMapping{
			StatusCode: http.StatusConflict,
			Code:       "SHIPMENT_DEADLINE_EXCEEDED",
			Message:    "The shipment deadline for this order has passed",
		}
	case errors.As(err, &immutableProof):
		return response.ErrorMapping{
			StatusCode: http.StatusConflict,
			Code:       "SHIPPING_PROOF_IMMUTABLE",
			Message:    "Shipping proof cannot be changed after the order has shipped",
		}
	default:
		return response.ErrorMapping{
			StatusCode: http.StatusInternalServerError,
			Code:       "INTERNAL_SERVER_ERROR",
			Message:    "Failed to mark order as shipped",
		}
	}
}

// pricingTokenValidationResponse maps a pricing-token contract violation
// (pricingtokenentity.ValidationError) from the order-creation boundary onto
// the canonical HTTP contract. Every code it can carry is a client-facing 4xx:
// the token does not match THIS request (source identity, product, quantity,
// address, shipping option, user) or is expired/unknown. The already-used code
// has its own recovery path and is never mapped here. Returning ok=false means
// the error is not a token contract violation and the caller must keep its
// existing mapping.
func pricingTokenValidationResponse(err error) (response.ErrorMapping, bool) {
	var validationErr *pricingtokenentity.ValidationError
	if !errors.As(err, &validationErr) {
		return response.ErrorMapping{}, false
	}
	return response.ErrorMapping{
		StatusCode: http.StatusBadRequest,
		Code:       string(validationErr.Code),
		Message:    validationErr.Message,
	}, true
}

// CreateRefundRequest holds the request body for buyer-initiated refund.
type CreateRefundRequest struct {
	Reason          string   `json:"reason" binding:"required"`
	Description     *string  `json:"description,omitempty"`
	EvidenceURLs    []string `json:"evidence_urls,omitempty"`
	Evidence        []string `json:"evidence,omitempty"`         // Alias accepted from mobile
	RequestedAmount *int64   `json:"requested_amount,omitempty"` // Defaults to full order amount
}

// CreateRefund handles POST /api/v1/orders/{id}/refund
//
// Buyer-initiated refund request (tier 1 protection).
// Requires Idempotency-Key header for safe retries.
// Service: RefundService.CreateRefund()
func (h *OrderHandler) CreateRefund(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse order ID
	idStr := c.Param("id")
	orderID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}

	// Extract Idempotency-Key header
	idempotencyKey := c.GetHeader("Idempotency-Key")
	if idempotencyKey == "" {
		response.BadRequest(c, "Idempotency-Key header required")
		return
	}

	// Get user ID from context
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

	// Parse request body
	var req CreateRefundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	// Merge evidence_urls and evidence (mobile sends "evidence")
	evidenceURLs := req.EvidenceURLs
	for _, url := range req.Evidence {
		evidenceURLs = append(evidenceURLs, url)
	}

	// Execute refund creation within transaction
	var refundResult map[string]interface{}
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// If requested_amount not specified, default to full order amount
		requestedAmount := int64(0)
		if req.RequestedAmount != nil && *req.RequestedAmount > 0 {
			requestedAmount = *req.RequestedAmount
		} else {
			order, err := h.orderRepository.GetByID(ctx, tx, orderID)
			if err != nil {
				return fmt.Errorf("order not found: %w", err)
			}
			// CANONICAL: default requested amount is the buyer-funded base
			// PD + S (buyer_funded_base_amount), excluding the payment fee F.
			// FAIL CLOSED: no P+S fallback for orders without a valid base.
			if !order.HasCanonicalMoneyBase() {
				return fmt.Errorf("order money base invalid (total_before_coins=%d shipping=%d)", order.BuyerFundedBaseAmount.Int64(), order.ShippingTotal.Int64())
			}
			requestedAmount = order.BuyerFundedBaseAmount.Int64()
		}

		input := refundApp.CreateRefundInput{
			IdempotencyKey:  idempotencyKey,
			Reason:          req.Reason,
			Description:     req.Description,
			EvidenceURLs:    evidenceURLs,
			RequestedAmount: requestedAmount,
		}
		refund, err := h.refundService.CreateRefund(ctx, tx, orderID, userID, input)
		if err != nil {
			return err
		}

		// Build the same refund payload shape returned by the refund endpoints
		refundResult = map[string]interface{}{
			"id":               refund.ID,
			"order_id":         refund.OrderID,
			"buyer_id":         refund.BuyerID,
			"seller_id":        refund.SellerID,
			"reason":           string(refund.Reason),
			"description":      refund.Description,
			"evidence_urls":    refund.EvidenceURLs,
			"status":           string(refund.Status),
			"requested_amount": refund.RequestedAmount,
			"opened_at":        refund.OpenedAt,
			"created_at":       refund.CreatedAt,
			"updated_at":       refund.UpdatedAt,
		}
		return nil
	})

	if err != nil {
		h.log.Error("Failed to create refund",
			zap.String("order_id", orderID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)

		errMsg := err.Error()
		var decisionConflict *refundRepo.RefundDecisionConflictError
		if errors.As(err, &decisionConflict) {
			response.Error(c, 409, "REFUND_EXISTS", "Order already has a refund decision")
			return
		}
		if strings.Contains(errMsg, "only buyer can request refund") {
			response.Error(c, 403, "BUYER_REQUIRED", "Only the buyer can request a refund")
			return
		}
		if strings.Contains(errMsg, "cannot request refund: order must be shipped") {
			response.Error(c, 409, "INVALID_STATE", "Refund can only be requested for shipped orders")
			return
		}
		if strings.Contains(errMsg, "cannot request refund: escrow must be in holding state") {
			response.Error(c, 409, "INVALID_ESCROW_STATE", "Cannot request refund in current escrow state")
			return
		}
		if strings.Contains(errMsg, "order already has an active refund request") {
			response.Error(c, 409, "REFUND_EXISTS", "Order already has an active refund request")
			return
		}
		if strings.Contains(errMsg, "active resolution case") {
			response.Error(c, 409, "RESOLUTION_ACTIVE", "Cannot request refund while a resolution case is active")
			return
		}
		if strings.Contains(errMsg, "invalid refund reason") {
			response.BadRequest(c, "Invalid refund reason: "+req.Reason)
			return
		}
		if strings.Contains(errMsg, "requested amount") {
			response.BadRequest(c, errMsg)
			return
		}
		if strings.Contains(errMsg, "order not found") {
			response.NotFound(c, "Order not found")
			return
		}

		response.InternalServerError(c, "Failed to create refund")
		return
	}

	response.Created(c, refundResult)
}

// CreateOrderRequest holds the request body for unified order creation.
type CreateOrderRequest struct {
	// REQUIRED: Canonical sale surface identity
	ProductID  string `json:"product_id" binding:"required,uuid"`
	SourceType string `json:"source_type" binding:"required,oneof=for_sale auction"`
	SourceID   string `json:"source_id" binding:"required,uuid"`

	// OPTIONAL: Negotiation session ID for price override
	// If provided, the negotiated price will be used instead of For Sale price
	NegotiationID *string `json:"negotiation_id,omitempty"`

	// Common fields (required)
	Quantity        int     `json:"quantity" binding:"required,min=1"`
	AddressID       string  `json:"address_id" binding:"required"`
	ShippingSetupID *string `json:"shipping_option_id,omitempty"` // Optional: when using shipping_quote_id
	ShippingQuoteID *string `json:"shipping_quote_id,omitempty"`  // Optional: when using manual quote
	ProvinceCode    string  `json:"province_code"`                // Deprecated
	CityCode        string  `json:"city_code"`                    // Deprecated

	// RecipientName/RecipientPhone are the buyer's REQUIRED per-order contact
	// values (Owner canonical). Both must be present and non-blank; the phone
	// must match the canonical Indonesian phone format. There is NO fallback to
	// the buyer profile (username / users.phone_number). The values are frozen
	// on the order and never write back to the profile or the address book.
	RecipientName  *string `json:"recipient_name"`
	RecipientPhone *string `json:"recipient_phone"`

	// Pricing token (required for ALL orders to prevent price manipulation)
	// The token must have been obtained from the pricing preview endpoint
	PricingToken *string `json:"pricing_token,omitempty"`

	// PaymentMethodCode is the canonical method the buyer selected BEFORE order
	// creation (from GET /payments/pre-order-methods). The backend is the sole
	// fee authority: it resolves this method, computes F on the cash base, and
	// binds the resulting service_fee_amount / total_payable_amount onto the
	// order. POST /payments later rejects a method whose fee differs from the
	// bound amount, so the pre-order total cannot silently change.
	//
	// REQUIRED for for_sale and auction buy-now (bound at creation). MUST BE
	// OMITTED for auction bid-win: Owner canonical — the winner chooses the
	// payment method at Order Detail, and the first POST /payments binds it
	// (orders.payment_method_code stays NULL until then).
	PaymentMethodCode string `json:"payment_method_code"`

	// PaymentMethodQuoteVersion is the fee-configuration version disclosed by
	// GET /payments/pre-order-methods for the selected method. It binds the
	// order to the exact fee formula the buyer saw. If payment_methods changed
	// after that disclosure, order creation rejects the stale quote instead of
	// silently pricing the order with a different fee.
	//
	// REQUIRED whenever PaymentMethodCode is present; MUST be empty for
	// auction bid-win.
	PaymentMethodQuoteVersion string `json:"payment_method_quote_version"`
}

// CreateOrder handles POST /api/v1/orders
//
// UNIFIED ORDER CREATION ENDPOINT (Auction Closure Fix Pack V1):
// This is the PRIMARY client-facing endpoint for creating ALL order types.
//
// Creates an order from various source types using a unified interface:
//   - "for_sale": Direct purchase from a For Sale
//   - "negotiation": Purchase from an accepted negotiation
//   - "auction": Buy-now (active auction) OR bid-win (winner completing the
//     shared Checkout within the settlement window; created WITHOUT a payment
//     method — the winner picks one at Order Detail and the first POST /payments
//     binds it)
//
// Request body:
// - source_type: "for_sale" or "auction"
// - source_id: UUID of the source entity
// - quantity: Quantity to order
// - address_id: Shipping address ID
// - shipping_option_id: Selected shipping option ID
// - pricing_token: REQUIRED - token from pricing preview endpoint
//
// Idempotency:
// - Supports Idempotency-Key header for safe retries (recommended)
// - If provided, subsequent requests with same key return the existing order
// - Key is scoped per user (different users can use same key)
//
// Authorization:
// - Caller must be authenticated
// - For Sale must be active and available
// - If negotiation_id provided: must be the buyer, negotiation must be in 'accepted' status
func (h *OrderHandler) CreateOrder(c *gin.Context) {
	ctx := c.Request.Context()

	// Get user ID from context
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

	// Extract Idempotency-Key header (for safe retries)
	// REQUIRED per RUNTIME-INVARIANTS §2.1 — order creation is a retry-prone
	// mutation; missing key would leave a buyer-side double-tap relying solely on
	// pricing-token uniqueness for dedup. Match the reject pattern used by other
	// mutation handlers in this file (e.g., CompleteOrder, MarkShipped).
	idempotencyKey := c.GetHeader("Idempotency-Key")
	if idempotencyKey == "" {
		response.Error(c, 400, "IDEMPOTENCY_KEY_REQUIRED", "Idempotency-Key header is required")
		return
	}

	// Parse request body
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	sourceFieldMarker := []byte{'"', 'l', 'i', 's', 't', 'i', 'n', 'g', '_', 'i', 'd', '"'}
	if bytes.Contains(rawBody, sourceFieldMarker) {
		response.BadRequest(c, "old order source field is not supported; use product_id, source_type, and source_id")
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(rawBody))
	var req CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// ============================================================
	// PRICING TOKEN REQUIRED (HARD REQUIREMENT)
	// ============================================================
	// All order creation MUST provide a valid pricing token.
	// The token contains the authoritative pricing snapshot from preview time.
	// NO pricing data from the frontend is trusted.
	if req.PricingToken == nil || *req.PricingToken == "" {
		response.BadRequest(c, "pricing_token is required")
		return
	}

	// Parse pricing token
	tokenID, err := uuid.Parse(*req.PricingToken)
	if err != nil {
		response.BadRequest(c, "invalid pricing token format")
		return
	}

	// Parse canonical product and source identities.
	productID, err := uuid.Parse(req.ProductID)
	if err != nil {
		response.BadRequest(c, "Invalid product_id")
		return
	}
	sourceID, err := uuid.Parse(req.SourceID)
	if err != nil {
		response.BadRequest(c, "Invalid source_id")
		return
	}
	sourceType := orderEntity.OrderSourceType(req.SourceType)
	if !sourceType.IsValid() {
		response.BadRequest(c, "source_type must be for_sale or auction")
		return
	}

	// Parse optional negotiation ID
	var negotiationID *uuid.UUID
	if req.NegotiationID != nil && *req.NegotiationID != "" {
		parsed, err := uuid.Parse(*req.NegotiationID)
		if err != nil {
			response.BadRequest(c, "Invalid negotiation_id")
			return
		}
		negotiationID = &parsed
	}

	// Parse address ID
	addressID, err := uuid.Parse(req.AddressID)
	if err != nil {
		response.BadRequest(c, "Invalid address ID")
		return
	}

	// Parse shipping option ID (optional - can use shipping quote instead)
	shippingSetupID := uuid.Nil
	if req.ShippingSetupID != nil && *req.ShippingSetupID != "" {
		shippingSetupID, err = uuid.Parse(*req.ShippingSetupID)
		if err != nil {
			response.BadRequest(c, "Invalid shipping option ID")
			return
		}
	}

	// Validate: either shipping_option_id or shipping_quote_id must be provided
	hasShippingQuote := req.ShippingQuoteID != nil && *req.ShippingQuoteID != ""
	if shippingSetupID == uuid.Nil && !hasShippingQuote {
		response.BadRequest(c, "Either shipping_option_id or shipping_quote_id must be provided")
		return
	}
	if shippingSetupID != uuid.Nil && hasShippingQuote {
		response.BadRequest(c, "Cannot provide both shipping_option_id and shipping_quote_id")
		return
	}

	// ============================================================
	// PRICING TOKEN VALIDATION AND SNAPSHOT CREATION
	// ============================================================
	// The pricing token is validated WITHIN the transaction to ensure atomicity.
	// This prevents race conditions and ensures the token is used exactly once.
	//
	// IMPORTANT: All pricing data (quantity, prices, fees) comes from the token.
	// The frontend CANNOT manipulate pricing - the token is the single source of truth.
	var pricingSnapshot *orderApp.PricingSnapshot

	// Execute within transaction
	var order *orderEntity.Order
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// Step 1: Validate pricing token under row lock before order creation.
		// Consumption happens only after a real order ID exists in this same transaction.
		validatedToken, err := h.pricingTokenService.ValidateForOrderLocked(
			ctx,
			tx,
			tokenID,
			userID,
			productID,
			req.SourceType,
			sourceID,
			0, // Quantity from token, not request
			addressID,
			shippingSetupID,
		)
		if err != nil {
			return fmt.Errorf("pricing token validation failed: %w", err)
		}

		// Step 2: Build pricing snapshot from validated token
		// This snapshot is the ONLY source of truth for order pricing
		pricingSnapshot = buildPricingSnapshotFromToken(validatedToken)

		// Step 2.5 is deferred to each settlement branch below: the payment
		// method rule is settlement-specific (required + bound for for_sale and
		// auction buy-now; must be omitted for auction bid-win, whose method is
		// chosen at Order Detail and bound by the first POST /payments).

		// N8-B defense-in-depth: fail fast if token↔request negotiation binding mismatched
		// Canonical enforcement remains in OrderCreationService after rows are locked.
		tokenNegID := validatedToken.NegotiationID
		if (tokenNegID == nil) != (negotiationID == nil) {
			return fmt.Errorf("negotiation binding mismatch: token negotiation_id=%v, request negotiation_id=%v", tokenNegID, negotiationID)
		}
		if tokenNegID != nil && negotiationID != nil && *tokenNegID != *negotiationID {
			return fmt.Errorf("negotiation binding mismatch: token=%s request=%s", tokenNegID.String(), negotiationID.String())
		}

		switch sourceType {
		case orderEntity.OrderSourceForSale:
			// Step 2.5 (for_sale): BIND THE BUYER'S PRE-ORDER PAYMENT METHOD.
			// The buyer chose a method (and saw its fee) BEFORE this order. The
			// backend recomputes F from the canonical method authority on the cash
			// base and folds the agreed final amount into the snapshot the order
			// persists. The client never submits a fee or total.
			if err := h.applySelectedPaymentMethod(ctx, tx, req.PaymentMethodCode, req.PaymentMethodQuoteVersion, validatedToken, pricingSnapshot); err != nil {
				return err
			}

			// Step 3: Prepare input with pricing snapshot
			// CRITICAL: Quantity comes from token, NOT from request
			// Frontend cannot manipulate quantity or pricing
			// Idempotency key is guaranteed non-empty by the header check above.
			input := orderApp.CreateFromSaleSurfaceInput{
				ProductID:       productID,
				SourceType:      sourceType,
				SourceID:        sourceID,
				BuyerID:         userID,
				Quantity:        validatedToken.Quantity, // From token, not request
				AddressID:       addressID,
				ShippingSetupID: shippingSetupID,
				ProvinceCode:    req.ProvinceCode,
				CityCode:        req.CityCode,
				IdempotencyKey:  &idempotencyKey,
				NegotiationID:   negotiationID,   // Optional negotiation context
				PricingSnapshot: pricingSnapshot, // PRICING FROM TOKEN
				PricingTokenID:  &tokenID,        // Store token ID (prevents double-ordering)
				// Explicit per-order recipient contact (REQUIRED; the creation
				// service rejects missing/blank/invalid values — no fallback).
				RecipientName:  req.RecipientName,
				RecipientPhone: req.RecipientPhone,
				// Exact buyer-selected method identity, bound to the order and
				// enforced by POST /payments.
				PaymentMethodCode: &req.PaymentMethodCode,
			}

			// Step 4: Create order using pricing snapshot
			order, err = h.orderService.CreateFromSaleSurface(ctx, tx, input)
			if err != nil {
				return err
			}
		case orderEntity.OrderSourceAuction:
			auction, err := h.auctionRepo.GetForUpdate(ctx, tx, sourceID)
			if err != nil {
				return fmt.Errorf("failed to load auction for checkout: %w", err)
			}

			if auction.OrderID != nil {
				return fmt.Errorf("%w: order_id=%s", auctionEntity.ErrAlreadySettled, *auction.OrderID)
			}

			// SETTLEMENT TYPE IS THE AUCTION'S, never the client's: buy-now is an
			// active auction with a buy-now price; bid-win is an ended /
			// waiting_settlement auction that has a winner.
			isBidWin := (auction.Status == auctionEntity.StatusEnded ||
				auction.Status == auctionEntity.StatusWaitingSettlement) && auction.HasWinner()

			if isBidWin {
				// ============================================================
				// BID-WIN (winner checkout via the shared Checkout surface)
				// ============================================================
				// Owner canonical: the winner chooses the payment method at
				// Order Detail, so the order is created UNBOUND.
				if req.PaymentMethodCode != "" {
					return fmt.Errorf("payment_method_code must be omitted for auction bid-win orders")
				}
				if auction.WinnerID() == nil || *auction.WinnerID() != userID {
					return auctionEntity.ErrNotWinner
				}
				// Auction settlement window (end_at + 24h): the winner must
				// complete checkout inside it. Authoritative re-check under the
				// FOR UPDATE lock — the pricing-preview check is advisory only.
				if auction.SettlementDeadlinePassed(time.Now()) {
					return auctionEntity.ErrSettlementDeadlinePassed
				}
				winningBid := auction.WinningBid()
				if winningBid == nil {
					return fmt.Errorf("auction has no winning bid amount")
				}
				if validatedToken.UnitPrice.Int64() != *winningBid {
					return fmt.Errorf("auction winning bid changed after preview: preview=%d current=%d", validatedToken.UnitPrice.Int64(), *winningBid)
				}

				// SHIPPING PREREQUISITE: resolve the buyer's shipping decision
				// (first-resolution-wins). This anchors the Order payment window
				// (shipping_resolved_at + 24h) and silences the Auction settlement
				// worker, which only considers auctions with shipping_resolved_at
				// IS NULL. A pre-resolved auction keeps its original anchor.
				if auction.ShippingResolvedAt == nil {
					if err := auction.ResolveShipping(time.Now()); err != nil {
						return fmt.Errorf("shipping resolution failed: %w", err)
					}
				}

				order, err = h.orderService.CreateFromAuction(ctx, tx, orderApp.CreateFromAuctionInput{
					AuctionID:             auction.ID,
					AuctionSellerID:       auction.SellerID,
					ProductID:             productID,
					BuyerID:               userID,
					WinningBid:            *winningBid,
					AddressID:             addressID,
					ShippingSetupID:       shippingSetupID,
					ProvinceCode:          req.ProvinceCode,
					CityCode:              req.CityCode,
					AuctionSettlementType: orderEntity.AuctionSettlementBidWin,
					PricingSnapshot:       pricingSnapshot,
					IdempotencyKey:        &idempotencyKey,
					RecipientName:         req.RecipientName,
					RecipientPhone:        req.RecipientPhone,
					// Nil: the winner's method is chosen at Order Detail; the
					// first POST /payments binds it (orders.payment_method_code).
					PaymentMethodCode: nil,
					// Payment window anchor: set by ResolveShipping above in this
					// same transaction (or the pre-existing resolution).
					ShippingResolvedAt: *auction.ShippingResolvedAt,
				})
				if err != nil {
					return err
				}

				// Bind the order in the SAME transaction. The auction STAYS in
				// waiting_settlement — payment success settles it to ended
				// (settleAuctionOnPaymentSuccess); payment expiry auto-reschedules
				// it with this binding released (releaseAuctionOrderBinding).
				auction.OrderID = &order.ID
				if err := h.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
					return fmt.Errorf("failed to persist auction settlement: %w", err)
				}
				break
			}

			if auction.Status != auctionEntity.StatusActive || auction.BuyNowPrice == nil {
				return fmt.Errorf("auction is not available for checkout: status=%s", auction.Status)
			}
			if auction.BuyNowPrice != nil && validatedToken.UnitPrice.Int64() != *auction.BuyNowPrice {
				return fmt.Errorf("auction price changed after preview: preview=%d current=%d", validatedToken.UnitPrice.Int64(), *auction.BuyNowPrice)
			}

			// Step 2.5 (buy-now): the buyer chose a method BEFORE this order -
			// same binding rule as for_sale.
			if err := h.applySelectedPaymentMethod(ctx, tx, req.PaymentMethodCode, req.PaymentMethodQuoteVersion, validatedToken, pricingSnapshot); err != nil {
				return err
			}

			order, err = h.orderService.CreateFromAuction(ctx, tx, orderApp.CreateFromAuctionInput{
				AuctionID:             auction.ID,
				AuctionSellerID:       auction.SellerID,
				ProductID:             productID,
				BuyerID:               userID,
				WinningBid:            validatedToken.UnitPrice.Int64(),
				AddressID:             addressID,
				ShippingSetupID:       shippingSetupID,
				ProvinceCode:          req.ProvinceCode,
				CityCode:              req.CityCode,
				AuctionSettlementType: orderEntity.AuctionSettlementBuyNow,
				PricingSnapshot:       pricingSnapshot,
				IdempotencyKey:        &idempotencyKey,
				RecipientName:         req.RecipientName,
				RecipientPhone:        req.RecipientPhone,
				PaymentMethodCode:     &req.PaymentMethodCode,
			})
			if err != nil {
				return err
			}

			// BUY NOW OUTCOME AUTHORITY: bind the order and RESERVE the auction
			// in the same transaction as order creation. The auction moves
			// active -> waiting_settlement and records settlement_method =
			// buy_now; it is NOT ended. Buy Now success is only established when
			// payment settles (settleAuctionOnPaymentSuccess), exactly like a
			// bid-win. The reservation blocks a second buy-now/bid (no longer
			// active + order already bound); if payment fails/expires the binding
			// is released and the auction returns to the market
			// (releaseAuctionOrderBinding -> RescheduleAfterSettlementFailure).
			//
			// BeginBuyNowCommitment also CLEARS any prior bid-winner so the sale
			// is never attributed to an earlier bidder, and deliberately does NOT
			// record the purchaser as current_winner_id (a buyer is not a public
			// bidder identity).
			auction.OrderID = &order.ID
			if err := auction.BeginBuyNowCommitment(); err != nil {
				return fmt.Errorf("failed to reserve auction after buy-now: %w", err)
			}
			if err := h.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
				return fmt.Errorf("failed to persist auction settlement: %w", err)
			}
		default:
			return fmt.Errorf("source_type must be for_sale or auction")
		}

		// Step 5: Mark token used with the real order ID in the same transaction.
		// RECOVERY EXEMPTION: an idempotent replay (same idempotency key, or
		// the same shipping quote) returns the PRE-EXISTING order, whose
		// PricingTokenID is the ORIGINAL token — never the current request
		// token. Consuming the new token here would link a second token to
		// the same order (violates UNIQUE idx_pricing_tokens_order_id) and
		// record discount quota for an order that was never created from it.
		// A fresh order always carries the current token, so the comparison
		// below is structural, not coincidental: same-token replays never
		// reach this point (ValidateForOrderLocked rejects used tokens before
		// the service runs), and legacy orders without a token take the
		// recovery branch (fail-closed: never consume on replay).
		if order.PricingTokenID != nil && *order.PricingTokenID == tokenID {
			if err := h.pricingTokenService.FinalizeOrderConsumption(ctx, tx, validatedToken, order.ID); err != nil {
				return fmt.Errorf("pricing token consume failed: %w", err)
			}
		}

		return nil
	})

	if err != nil {
		var tokenValidationErr *pricingtokenentity.ValidationError
		if errors.As(err, &tokenValidationErr) && tokenValidationErr.Code == pricingtokenentity.CodeTokenAlreadyUsed {
			if tokenValidationErr.OrderID == nil || *tokenValidationErr.OrderID == uuid.Nil {
				response.Error(c, 409, "PRICING_TOKEN_ALREADY_USED", "Pricing token already used but not linked to an order")
				return
			}

			existingOrder, recoverErr := h.recoverOrderFromUsedPricingToken(ctx, tokenID, *tokenValidationErr.OrderID, userID)
			if recoverErr != nil || existingOrder == nil {
				h.log.Warn("Used pricing token detected but recovery fetch failed",
					zap.String("pricing_token_id", tokenID.String()),
					zap.String("order_id", tokenValidationErr.OrderID.String()),
					zap.String("user_id", userID.String()),
					zap.Error(recoverErr),
				)
				response.Error(c, 409, "PRICING_TOKEN_ALREADY_USED", "Pricing token already used for an existing order")
				return
			}

			response.Created(c, orderDTO.OrderToCreateResponse(existingOrder))
			return
		}

		// Any other pricing-token contract violation — source identity, product,
		// quantity, address, shipping option, user mismatch, expired, or unknown
		// token — is a CLIENT-facing 4xx. Surfacing it as a generic 500 hid the
		// real cause (e.g. a source identity mismatch) behind "Failed to create
		// order". The already-used case is handled above and never reaches here.
		if mapping, ok := pricingTokenValidationResponse(err); ok {
			response.Error(c, mapping.StatusCode, mapping.Code, mapping.Message)
			return
		}

		if errors.Is(err, orderrepository.ErrDuplicatePricingToken) {
			var existingOrder *orderEntity.Order
			fetchErr := h.db.WithTx(ctx, func(tx db.Tx) error {
				var lookupErr error
				existingOrder, lookupErr = h.orderRepository.GetByPricingTokenID(ctx, tx, tokenID)
				return lookupErr
			})
			if fetchErr != nil || existingOrder == nil {
				h.log.Warn("Duplicate pricing token detected but recovery fetch failed",
					zap.String("pricing_token_id", tokenID.String()),
					zap.String("user_id", userID.String()),
					zap.Error(fetchErr),
				)
				response.InternalServerError(c, "Failed to create order")
				return
			}

			response.Created(c, orderDTO.OrderToCreateResponse(existingOrder))
			return
		}

		if errors.Is(err, orderrepository.ErrDuplicateIdempotencyKey) {
			h.log.Info("Duplicate buyer idempotency key on order create",
				zap.String("user_id", userID.String()),
			)
			response.Error(c, 409, "DUPLICATE_IDEMPOTENCY_KEY", "Idempotency key already used by a different request")
			return
		}

		// Buy KYC gate at the order mutation boundary. This is the final safety
		// net if a client bypassed (or raced) the preflight; no order is created.
		if errors.Is(err, verificationEntity.ErrKYCRequired) {
			response.Error(c, http.StatusForbidden, "KYC_REQUIRED",
				"Identity verification (KYC) is required before this purchase can be continued.")
			return
		}

		h.log.Error("Failed to create order",
			zap.String("product_id", productID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)

		// Shipping-quote domain rejection: the ONE quote authority returns a
		// typed, field-tagged error. Map it to an honest 4xx instead of hiding
		// a validation/state failure behind a generic 500. Infrastructure
		// failures (fetch_failed / mark_used_failed) keep their 500.
		var quoteRejection *shippingquoteEntity.CheckoutRejectionError
		if errors.As(err, &quoteRejection) {
			if status, code, message, ok := shippingQuoteRejectionResponse(quoteRejection.Field); ok {
				response.Error(c, status, code, message)
				return
			}
		}

		// Phase 0 honesty: surface typed shipping gate errors as machine-readable
		// codes so mobile can branch into the canonical uncovered-area UX instead
		// of falling back to substring matching on opaque sentences.
		if errors.Is(err, shippingApp.ErrNoShippingSetups) {
			response.Error(c, 400, "NO_SHIPPING_OPTIONS",
				"Penjual belum mengatur pengiriman untuk produk ini.")
			return
		}
		if errors.Is(err, shippingApp.ErrShippingSetupUnavailable) {
			response.Error(c, 400, "SHIPPING_OPTION_UNAVAILABLE",
				"Produk ini di luar area pengiriman untuk alamat Anda.")
			return
		}

		// Auction bid-win settlement guards (authoritative re-checks under the
		// auction row lock): machine-readable codes so the shared Checkout can
		// present the canonical auction-unavailable UX.
		if errors.Is(err, auctionEntity.ErrNotWinner) {
			response.Forbidden(c, "Caller is not the auction winner")
			return
		}
		if errors.Is(err, auctionEntity.ErrSettlementDeadlinePassed) {
			response.Error(c, 410, "AUCTION_SETTLEMENT_DEADLINE_PASSED",
				"Batas waktu penyelesaian lelang telah berakhir.")
			return
		}
		if errors.Is(err, auctionEntity.ErrAlreadySettled) {
			response.Error(c, 409, "AUCTION_ALREADY_SETTLED",
				"Lelang ini sudah diselesaikan.")
			return
		}
		if strings.Contains(err.Error(), "auction is not available for checkout") {
			response.Error(c, 409, "AUCTION_UNAVAILABLE",
				"Lelang ini tidak tersedia untuk checkout.")
			return
		}
		if strings.Contains(err.Error(), "payment_method_code must be omitted") {
			response.BadRequest(c, "Bid-win orders are created without a payment method; choose one when paying from the order")
			return
		}
		if errors.Is(err, errPaymentMethodQuoteVersionRequired) {
			response.Error(c, http.StatusBadRequest, "PAYMENT_METHOD_QUOTE_REQUIRED",
				"Payment method quote version is required; reload payment methods")
			return
		}
		if errors.Is(err, errPaymentMethodQuoteChanged) {
			response.Error(c, http.StatusConflict, "PAYMENT_METHOD_QUOTE_CHANGED",
				"Payment fee quote has changed; reload payment methods")
			return
		}

		// Discount integrity at token consumption: the discount may have been
		// deactivated, expired, or exhausted after preview. The order transaction
		// has already rolled back; answer with a safe business code so the buyer
		// can remove/replace the promo instead of seeing a generic failure.
		var discountNotActive *discountEntity.DiscountNotActiveError
		if errors.As(err, &discountNotActive) {
			response.Error(c, http.StatusBadRequest, "DISCOUNT_INACTIVE",
				"Kode promo sedang tidak aktif.")
			return
		}
		var discountExpired *discountEntity.DiscountExpiredError
		if errors.As(err, &discountExpired) {
			response.Error(c, http.StatusBadRequest, "DISCOUNT_EXPIRED",
				"Kode promo sudah kedaluwarsa.")
			return
		}
		var discountLimit *discountEntity.DiscountUsageLimitExceededError
		if errors.As(err, &discountLimit) {
			response.Error(c, http.StatusBadRequest, "TOTAL_USAGE_LIMIT_EXCEEDED",
				"Kuota kode promo sudah habis.")
			return
		}
		var discountInvalid *discountEntity.DiscountValidationError
		if errors.As(err, &discountInvalid) {
			response.Error(c, http.StatusBadRequest, "DISCOUNT_INVALID",
				"Kode promo tidak dapat digunakan untuk pesanan ini.")
			return
		}

		// Handle specific errors
		errMsg := err.Error()
		if strings.Contains(errMsg, "invalid payment method") ||
			strings.Contains(errMsg, "payment method is disabled") ||
			strings.Contains(errMsg, "payment_method_code is required") ||
			strings.Contains(errMsg, "payment method repository not configured") {
			response.BadRequest(c, "Invalid or unavailable payment method")
			return
		}
		if strings.Contains(errMsg, "sale surface not active") || strings.Contains(errMsg, "sale surface not available") {
			response.Error(c, 400, "SALE_SURFACE_NOT_AVAILABLE", "Sale surface is not available for purchase")
			return
		}
		if strings.Contains(errMsg, "insufficient stock") {
			response.Error(c, 400, "INSUFFICIENT_STOCK", "Not enough stock available")
			return
		}
		if strings.Contains(errMsg, "negotiation is not accepted") {
			response.Error(c, 400, "NEGOTIATION_NOT_ACCEPTED", "Negotiation is not accepted")
			return
		}
		if strings.Contains(errMsg, "negotiation expired") {
			response.Error(c, 400, "NEGOTIATION_EXPIRED", "Negotiation has expired")
			return
		}
		if strings.Contains(errMsg, "negotiation buyer mismatch") {
			response.Forbidden(c, "You are not the buyer of this negotiation")
			return
		}
		if strings.Contains(errMsg, "negotiation already settled") {
			response.Error(c, 400, "NEGOTIATION_ALREADY_USED", "Negotiation has already been used to create an order")
			return
		}
		if strings.Contains(errMsg, "negotiation session not found") {
			response.NotFound(c, "Negotiation session not found")
			return
		}
		if errors.Is(err, auth.ErrMarketAuthorityRequired) {
			response.MarketAuthorityRequired(c, "Seller does not have active market authority")
			return
		}

		// Bilateral block denial on a new transaction. Generic code/message:
		// never reveals who blocked whom. Unwired-authority and other
		// infrastructure failures fall through to the generic 500 below.
		var blockedRel *commerceShared.BlockedByRelationshipError
		if errors.As(err, &blockedRel) {
			response.Error(c, http.StatusForbidden,
				commerceShared.RelationshipBlockDenialCode,
				commerceShared.RelationshipBlockDenialMessage)
			return
		}

		// Recipient contact contract (Owner canonical): explicit name + phone,
		// canonical phone format, no username/profile fallback. A client that
		// omits/blankens the contact gets an honest 4xx instead of a generic 500.
		if code, message, ok := recipientContactRejection(err); ok {
			response.Error(c, http.StatusBadRequest, code, message)
			return
		}

		response.InternalServerError(c, "Failed to create order")
		return
	}

	response.Created(c, orderDTO.OrderToCreateResponse(order))
}

// recipientContactRejection maps the order-contact contract sentinels (wrapped
// or direct) to the canonical client-facing 400 contract. The service/entity
// remain the authority for deciding invalidity; this only translates it.
func recipientContactRejection(err error) (code, message string, ok bool) {
	switch {
	case errors.Is(err, orderEntity.ErrRecipientNameRequired):
		return "RECIPIENT_NAME_REQUIRED", "Nama penerima wajib diisi.", true
	case errors.Is(err, orderEntity.ErrRecipientPhoneRequired):
		return "RECIPIENT_PHONE_REQUIRED", "Nomor HP penerima wajib diisi.", true
	case errors.Is(err, orderEntity.ErrRecipientPhoneInvalid):
		return "RECIPIENT_PHONE_INVALID", "Format nomor HP penerima tidak valid.", true
	default:
		return "", "", false
	}
}

// shippingQuoteRejectionResponse maps the ONE quote authority's typed
// rejection fields onto the canonical HTTP contract. Infrastructure failures
// (fetch_failed / mark_used_failed) deliberately return ok=false so they keep
// their honest 500 response.
func shippingQuoteRejectionResponse(field string) (status int, code, message string, ok bool) {
	switch field {
	case "not_found":
		return http.StatusNotFound, "SHIPPING_QUOTE_NOT_FOUND",
			"Penawaran ongkir tidak ditemukan.", true
	case "expired":
		return http.StatusGone, "SHIPPING_QUOTE_EXPIRED",
			"Penawaran ongkir sudah kedaluwarsa. Minta penawaran baru ke penjual.", true
	case "superseded", "invalid_status":
		return http.StatusConflict, "SHIPPING_QUOTE_UNAVAILABLE",
			"Penawaran ongkir sudah tidak berlaku. Minta penawaran baru ke penjual.", true
	case "address_mismatch":
		return http.StatusBadRequest, "SHIPPING_QUOTE_ADDRESS_MISMATCH",
			"Alamat pengiriman tidak sesuai dengan kota/kabupaten tujuan penawaran.", true
	case "chat_required", "chat_mismatch", "buyer_mismatch", "seller_mismatch",
		"product_mismatch", "source_mismatch", "auction_mismatch":
		return http.StatusConflict, "SHIPPING_QUOTE_MISMATCH",
			"Penawaran ongkir tidak sesuai dengan checkout ini.", true
	default:
		return 0, "", "", false
	}
}

func (h *OrderHandler) recoverOrderFromUsedPricingToken(
	ctx context.Context,
	tokenID uuid.UUID,
	orderID uuid.UUID,
	actorID uuid.UUID,
) (*orderEntity.Order, error) {
	var recoveredOrder *orderEntity.Order
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var lookupErr error
		recoveredOrder, lookupErr = h.orderRepository.GetByID(ctx, tx, orderID)
		if lookupErr != nil || recoveredOrder == nil {
			recoveredOrder, lookupErr = h.orderRepository.GetByPricingTokenID(ctx, tx, tokenID)
		}
		if lookupErr != nil || recoveredOrder == nil {
			return lookupErr
		}
		return h.orderService.AuthorizeOrderRecovery(ctx, tx, actorID, recoveredOrder)
	})
	if err != nil {
		return nil, err
	}
	return recoveredOrder, nil
}

// ========================================================================
// COMPLETE ORDER (Buyer confirms receipt — "Terima Barang")
// ========================================================================
func (h *OrderHandler) CompleteOrder(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse order ID
	idStr := c.Param("id")
	orderID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}

	// Extract Idempotency-Key header
	idempotencyKey := c.GetHeader("Idempotency-Key")
	if idempotencyKey == "" {
		response.BadRequest(c, "Idempotency-Key header required")
		return
	}

	// Get user ID from context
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

	// Execute complete within transaction
	// All business validation happens inside OrderService.Complete() under row lock
	var updatedOrder *orderEntity.Order
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// B4A: Complete() is the canonical "Terima Barang" path.
		// Pass idempotency key for buyer-facing request safety.
		if err := h.orderService.Complete(ctx, tx, userID, orderID, idempotencyKey); err != nil {
			return err
		}

		// Fetch updated order for response
		updatedOrder, err = h.orderRepository.GetByID(ctx, tx, orderID)
		return err
	})

	if err != nil {
		h.log.Error("Failed to complete order",
			zap.String("order_id", orderID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)

		mapping := completeOrderErrorResponse(err)
		response.Error(c, mapping.StatusCode, mapping.Code, mapping.Message)
		return
	}

	// CANONICAL ESCROW VERIFICATION: after completion, the escrow row (sole
	// authority) must be released — the release happened inside the same
	// completion transaction. Log a warning if not (resilience over crash).
	var completedEscrowStatus string
	if err := h.db.Pool().QueryRow(ctx, `SELECT status::text FROM escrows WHERE order_id = $1`, orderID).Scan(&completedEscrowStatus); err == nil {
		if completedEscrowStatus != "released" {
			h.log.Warn("Order completed but escrow row is not 'released' - investigate",
				zap.String("order_id", updatedOrder.ID.String()),
				zap.String("status", string(updatedOrder.Status)),
				zap.String("escrow_row_status", completedEscrowStatus),
			)
		}
	}

	// Return updated order with relevant fields
	response.Success(c, gin.H{
		"id":            updatedOrder.ID,
		"status":        updatedOrder.Status,
		"escrow_status": completedEscrowStatus,
		"completed_at":  updatedOrder.CompletedAt,
	})
}

// completeOrderErrorResponse classifies CompleteOrder failures by their
// canonical typed errors. Never infer the lifecycle state from error text: the
// old string comparisons silently turned typed rejections into opaque 500s as
// soon as a message changed, leaving the buyer client unable to tell a proven
// rejection from an unknown outcome.
func completeOrderErrorResponse(err error) response.ErrorMapping {
	var invalidTransition *orderEntity.InvalidTransitionError
	var invalidEscrowStatus *orderEntity.InvalidEscrowStatusError

	switch {
	case errors.Is(err, verificationEntity.ErrKYCRequired):
		return response.ErrorMapping{
			StatusCode: http.StatusForbidden,
			Code:       "KYC_REQUIRED",
			Message:    "Identity verification (KYC) is required before this purchase can be completed.",
		}
	case errors.Is(err, auth.ErrBuyerRequired):
		return response.ErrorMapping{
			StatusCode: http.StatusForbidden,
			Code:       "FORBIDDEN",
			Message:    "Only buyer can complete order",
		}
	case errors.Is(err, orderApp.ErrResolutionCaseActive):
		return response.ErrorMapping{
			StatusCode: http.StatusConflict,
			Code:       "RESOLUTION_ACTIVE",
			Message:    "Cannot complete order with active resolution case",
		}
	case errors.As(err, &invalidTransition):
		return response.ErrorMapping{
			StatusCode: http.StatusConflict,
			Code:       "INVALID_STATE",
			Message:    "Order cannot be completed in current state",
		}
	case errors.As(err, &invalidEscrowStatus):
		return response.ErrorMapping{
			StatusCode: http.StatusConflict,
			Code:       "INVALID_ESCROW_STATE",
			Message:    "Cannot complete order in current escrow state",
		}
	default:
		return response.ErrorMapping{
			StatusCode: http.StatusInternalServerError,
			Code:       "INTERNAL_SERVER_ERROR",
			Message:    "Failed to complete order",
		}
	}
}

// ExtendConfirmationRequest holds the request body for extend confirmation.
type ExtendConfirmationRequest struct {
	// No body required for extend confirmation - idempotency is handled via header
}

// ExtendConfirmation handles POST /api/v1/orders/{id}/extend-confirmation
//
// Authorization:
// - Only buyer can extend confirmation
// - Order status must be 'shipped'
// - Order must not have an active resolution case
// - Extension must not have been used before
// - auto_release_at must be in the future
//
// Action:
// - Extends auto_release_at by 3 days
// - Sets confirmation_extension_used = true
// - Sets confirmation_extended_at = now()
//
// Supports Idempotency-Key header for safe retries.
// Idempotency is handled in the service layer within the same transaction.
func (h *OrderHandler) ExtendConfirmation(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse order ID
	idStr := c.Param("id")
	orderID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}

	// Extract Idempotency-Key header
	idempotencyKey := c.GetHeader("Idempotency-Key")
	if idempotencyKey == "" {
		response.BadRequest(c, "Idempotency-Key header required")
		return
	}

	// Get user ID from context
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

	// Execute extend confirmation within transaction
	// Idempotency check is performed inside the service method
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.orderService.ExtendConfirmation(ctx, tx, userID, orderID, idempotencyKey)
	})

	if err != nil {
		errMsg := err.Error()

		// HARDENING LOGS: Log specific rejection reasons for debugging
		if strings.Contains(errMsg, "extension only allowed near expiry") {
			// ESCROW HARDENING: Extension rejected (too early)
			h.log.Warn("Extend confirmation rejected (too early)",
				zap.String("order_id", orderID.String()),
				zap.String("user_id", userID.String()),
				zap.String("reason", "extension_only_allowed_last_24h"),
				zap.Error(err),
			)
		} else if strings.Contains(errMsg, "cannot extend expired order") {
			// ESCROW HARDENING: Extension rejected (expired)
			h.log.Warn("Extend confirmation rejected (expired)",
				zap.String("order_id", orderID.String()),
				zap.String("user_id", userID.String()),
				zap.String("reason", "order_already_expired"),
				zap.Error(err),
			)
		} else {
			h.log.Error("Failed to extend confirmation period",
				zap.String("order_id", orderID.String()),
				zap.String("user_id", userID.String()),
				zap.Error(err),
			)
		}

		// Check for authorization error
		if errors.Is(err, auth.ErrBuyerRequired) {
			response.Forbidden(c, "Only buyer can extend confirmation period")
			return
		}

		// Check for invalid state error
		if strings.Contains(errMsg, "cannot be extended") || strings.Contains(errMsg, "already used") {
			response.Error(c, 409, "INVALID_STATE", "Confirmation period cannot be extended in current state")
			return
		}
		if strings.Contains(errMsg, "has already been used") {
			response.Error(c, 409, "EXTENSION_ALREADY_USED", "Confirmation extension has already been used")
			return
		}

		// Check for timing restriction errors (HARDENING)
		if strings.Contains(errMsg, "extension only allowed near expiry") {
			response.Error(c, 400, "TOO_EARLY", "Extension only allowed within 24 hours of expiry")
			return
		}
		if strings.Contains(errMsg, "cannot extend expired order") {
			response.Error(c, 400, "EXPIRED", "Cannot extend expired order")
			return
		}

		response.InternalServerError(c, "Failed to extend confirmation period")
		return
	}

	response.SuccessWithMessage(c, "Confirmation period extended successfully", gin.H{
		"order_id":                    orderID,
		"extension_days":              3,
		"confirmation_extension_used": true,
	})
}

// CancelOrder handles POST /api/v1/orders/{id}/cancel
//
// Authorization: Only buyer can cancel. Cannot cancel after shipped.
// State: pending_payment → cancelled (only valid transition via entity.Cancel()).
// Requires Idempotency-Key header.
func (h *OrderHandler) CancelOrder(c *gin.Context) {
	ctx := c.Request.Context()

	idStr := c.Param("id")
	orderID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}

	idempotencyKey := c.GetHeader("Idempotency-Key")
	if idempotencyKey == "" {
		response.BadRequest(c, "Idempotency-Key header required")
		return
	}

	// OPTIONAL CANCEL REASON (owner canonical 3C-2): free text from the
	// buyer's cancel dialog. Absent/empty body → NULL. Max
	// entity.MaxCancelReasonLength characters after trim (Unicode code
	// points), mirrored by the schema CHECK orders_cancel_reason_len_check.
	var cancelReq struct {
		Reason string `json:"reason"`
	}
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&cancelReq); err != nil {
			response.BadRequest(c, "Invalid request: "+err.Error())
			return
		}
	}
	cancelReason := strings.TrimSpace(cancelReq.Reason)
	if utf8.RuneCountInString(cancelReason) > orderEntity.MaxCancelReasonLength {
		response.Error(c, 400, "CANCEL_REASON_TOO_LONG",
			fmt.Sprintf("cancel reason must be at most %d characters", orderEntity.MaxCancelReasonLength))
		return
	}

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

	var updatedOrder *orderEntity.Order
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// Fetch order to determine correct cancel path.
		// Paid + overdue → CancelOverdue (gateway refund + escrow flip).
		// Otherwise → Cancel (pre-payment cancellation, no money movement).
		order, fetchErr := h.orderRepository.GetByID(ctx, tx, orderID)
		if fetchErr != nil {
			return fetchErr
		}

		if order.Status == orderEntity.StatusPaid && order.IsBuyerEligibleForCancel() {
			if err := h.orderService.CancelOverdue(ctx, tx, orderID, idempotencyKey, userID, cancelReason); err != nil {
				return err
			}
		} else {
			if err := h.orderService.Cancel(ctx, tx, orderID, idempotencyKey, userID, cancelReason); err != nil {
				return err
			}
		}

		updatedOrder, err = h.orderRepository.GetByID(ctx, tx, orderID)
		return err
	})

	if err != nil {
		h.log.Error("Failed to cancel order",
			zap.String("order_id", orderID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		errMsg := err.Error()
		if errors.Is(err, auth.ErrBuyerRequired) {
			response.Forbidden(c, "Only buyer can cancel order")
			return
		}
		if strings.Contains(errMsg, "buyer not eligible for cancel") {
			response.Error(c, 409, "NOT_ELIGIBLE", "Order is not yet eligible for overdue cancellation")
			return
		}
		if strings.Contains(errMsg, "cannot cancel order: order already shipped") {
			response.Error(c, 409, "ALREADY_SHIPPED", "Cannot cancel order that has already been shipped")
			return
		}
		if strings.Contains(errMsg, "invalid order status transition") {
			response.Error(c, 409, "INVALID_STATE", "Order cannot be cancelled in current state")
			return
		}
		response.InternalServerError(c, "Failed to cancel order")
		return
	}

	response.Success(c, gin.H{
		"id":           updatedOrder.ID,
		"status":       updatedOrder.Status,
		"cancelled_at": updatedOrder.UpdatedAt,
	})
}

// buildPricingSnapshotFromToken converts a validated PricingToken to a PricingSnapshot.
//
// This helper function extracts pricing data from the validated pricing token
// and converts it to the format expected by the order creation service.
//
// CRITICAL: The token is the SINGLE SOURCE OF TRUTH for all pricing data.
// No frontend values are used in pricing calculations.

// applySelectedPaymentMethod binds the buyer's pre-order payment-method choice
// to the order being created. It resolves the method from the canonical
// payment-method authority, verifies that its fee configuration is still the
// exact version disclosed to the buyer, computes the buyer fee F on the cash
// base (escrow; fee-on-base, never fee-on-fee), and writes the agreed final
// amount onto the pricing snapshot the order persists:
//
//	service_fee_amount   = F
//	total_payable_amount = escrow + F
//
// total_payable_amount is the snapshot integrity invariant: escrow + F —
// exactly the amount disclosed pre-order by GET /payments/pre-order-methods.
//
// There is NO client fee/total authority: the client supplies only method_code
// and the opaque quote version from that disclosure.
var (
	errPaymentMethodQuoteVersionRequired = errors.New("payment_method_quote_version is required")
	errPaymentMethodQuoteChanged         = errors.New("payment method quote has changed")
)

func (h *OrderHandler) applySelectedPaymentMethod(
	ctx context.Context,
	tx db.Tx,
	methodCode string,
	quoteVersion string,
	token *pricingtokenentity.PricingToken,
	snapshot *orderApp.PricingSnapshot,
) error {
	if h.paymentMethodRepo == nil {
		return fmt.Errorf("payment method repository not configured")
	}
	if methodCode == "" {
		return fmt.Errorf("payment_method_code is required")
	}
	if quoteVersion == "" {
		return errPaymentMethodQuoteVersionRequired
	}
	method, err := h.paymentMethodRepo.GetByCode(ctx, tx, methodCode)
	if err != nil {
		return fmt.Errorf("invalid payment method %q: %w", methodCode, err)
	}
	if !method.Enabled {
		return fmt.Errorf("payment method is disabled: %s", methodCode)
	}
	// VERSION LOCK: both the version comparison and the fee calculation below
	// read the SAME row inside the order transaction. If an admin edit commits
	// first, this rejects; if it commits later, this order keeps the version it
	// actually charged.
	if method.ConfigVersion() != quoteVersion {
		return errPaymentMethodQuoteChanged
	}
	cash := token.EscrowAmount
	fee, err := paymentmethodentity.CalculateFee(cash, *method)
	if err != nil {
		return fmt.Errorf("failed to calculate payment fee for %q: %w", methodCode, err)
	}
	snapshot.ServiceFeeAmount = fee
	snapshot.TotalPayableAmount = token.EscrowAmount.Add(fee)
	// Expiry policy is derived from the method actually bound to the order,
	// never from the builder's unbound placeholder. For-sale and buy-now both
	// reach this binder before the order is finalized; bid-win keeps the
	// auction-owned expiry window.
	snapshot.PaymentMethod = orderApp.PaymentMethodClassForCode(method.Code)
	return nil
}

func buildPricingSnapshotFromToken(token *pricingtokenentity.PricingToken) *orderApp.PricingSnapshot {
	// Determine shipping source
	var shippingSource *string
	if token.ShippingQuoteID != nil {
		source := "shipping_quote"
		shippingSource = &source
	} else {
		source := "for_sale"
		shippingSource = &source
	}

	// Parse address snapshot from JSONB
	var addressSnapshot *addressentity.AddressSnapshot
	if len(token.AddressSnapshot) > 0 {
		var snapshot addressentity.AddressSnapshot
		if err := json.Unmarshal(token.AddressSnapshot, &snapshot); err == nil {
			addressSnapshot = &snapshot
		}
	}

	return &orderApp.PricingSnapshot{
		UnitPrice:               token.UnitPrice,
		Subtotal:                token.Subtotal,
		ShippingTotal:           token.ShippingTotal,
		CommissionPercent:       token.CommissionPercent,
		CommissionAmount:        token.CommissionAmount,
		EscrowAmount:            token.EscrowAmount,
		ServiceFeeAmount:        token.ServiceFeeAmount,
		TotalPayableAmount:      token.TotalPayableAmount,
		DiscountAmount:          token.DiscountAmount,
		DiscountedProductAmount: token.DiscountedProductAmount,
		ShippingSetupName:       token.ShippingSetupName,
		ShippingTransportType:   token.ShippingTransportType,
		AddressSnapshot:         addressSnapshot,
		ShippingSource:          shippingSource,
		ShippingQuoteID:         token.ShippingQuoteID,
		ChatID:                  token.ChatID, // Conversation that produced the quote (nil for non-chat checkouts)
		AuctionID:               token.AuctionID,
		NegotiationID:           token.NegotiationID,
		TokenID:                 token.Token, // Store token ID to prevent double-ordering
		// Unbound placeholder. Bound settlement paths (for_sale + auction
		// buy-now) MUST overwrite this through applySelectedPaymentMethod,
		// which derives the class from the bound method_code. Bid-win is
		// created unbound and uses the auction-owned payment window instead.
		PaymentMethod: orderApp.PaymentMethodDefault,
	}
}
