// Package http provides HTTP handlers for admin order operations.
package http

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/application"
	ordermedia "github.com/hishumi/backend/internal/commerce/order/media"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/pkg/sellerdisplay"
	"github.com/hishumi/backend/internal/pkg/userdisplay"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// AdminOrderHandler handles HTTP requests for admin order operations.
type AdminOrderHandler struct {
	queryService *application.OrderQueryService
	db           *db.DB
	log          *zap.Logger
}

// resolveAdminAvatar projects a persisted avatar reference onto a
// browser-ready URL through the mediaresolve authority.
//
//   - empty input       -> nil (field omitted from the wire)
//   - resolution fails  -> nil (a raw storage key is NEVER leaked; the
//     global mediaresolve fail-open default is intentionally NOT used here)
func resolveAdminAvatar(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if resolved, err := mediaresolve.ResolveMediaReadURL(trimmed); err == nil {
		if out := strings.TrimSpace(resolved); out != "" {
			return &out
		}
	}
	return nil
}

// NewAdminOrderHandler creates a new AdminOrderHandler.
func NewAdminOrderHandler(
	queryService *application.OrderQueryService,
	db *db.DB,
	log *zap.Logger,
) *AdminOrderHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &AdminOrderHandler{
		queryService: queryService,
		db:           db,
		log:          log,
	}
}

// ============================================================================
// ADMIN ORDER LIST ENDPOINT
// ============================================================================

// ListOrders handles GET /api/v1/admin/orders
//
// Returns ALL orders with optional filtering and pagination.
// This is a read-only admin endpoint that returns ALL orders (not scoped to a user).
//
// Query parameters:
//   - status: Filter by order status (pending_payment, paid, shipped, completed, cancelled, expired, refunded)
//   - source: Filter by source type (for_sale, auction)
//   - date_from: Filter by creation date (RFC3339 format)
//   - date_to: Filter by creation date (RFC3339 format)
//   - page: Page number (default: 1)
//   - page_size: Items per page (default: 20, max: 100)
//
// Response includes:
//   - order id
//   - buyer info (id, username, avatar)
//   - seller info (id, username, avatar)
//   - status
//   - pricing (subtotal, shipping, commission)
//   - created_at
//
// Authorization: Admin only
func (h *AdminOrderHandler) ListOrders(c *gin.Context) {
	ctx := c.Request.Context()

	// Get admin ID from context for audit logging
	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	// Parse query parameters
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	status := c.Query("status")
	source := c.Query("source")
	dateFromStr := c.Query("date_from")
	dateToStr := c.Query("date_to")
	search := c.Query("search")

	// Validate pagination
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	// Build filters
	filters := application.AdminOrderListFilters{
		Page:     page,
		PageSize: pageSize,
	}

	if status != "" {
		filters.Status = &status
	}

	if source != "" {
		filters.SourceType = &source
	}

	if search != "" {
		filters.Search = &search
	}

	if dateFromStr != "" {
		if t, err := time.Parse(time.RFC3339, dateFromStr); err == nil {
			filters.DateFrom = &t
		}
	}

	if dateToStr != "" {
		if t, err := time.Parse(time.RFC3339, dateToStr); err == nil {
			filters.DateTo = &t
		}
	}

	// Execute query within transaction
	var result *application.AdminOrderListResponse
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		result, err = h.queryService.ListAllOrdersForAdmin(ctx, tx, filters)
		return err
	})

	if err != nil {
		h.log.Error("Failed to list orders for admin",
			zap.String("admin_id", adminID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to fetch orders")
		return
	}

	// Identity hydration is additive display: a non-nil hydration error
	// means the page is served with empty identity fields. Warn with
	// context; the response itself still succeeds.
	if hydrErr := result.HydrationError(); hydrErr != nil {
		h.log.Warn("admin order list identity hydration failed, serving page with empty identity",
			zap.String("admin_id", adminID.String()),
			zap.Int("page", page),
			zap.Int("page_size", pageSize),
			zap.Error(hydrErr),
		)
	}

	response.SuccessWithMeta(c, gin.H{
		"orders": result.Orders,
	}, &response.Meta{
		Page:       page,
		PerPage:    pageSize,
		Total:      int(result.Total),
		TotalPages: int((result.Total + int64(pageSize) - 1) / int64(pageSize)),
	})
}

// ============================================================================
// ADMIN ORDER DETAIL ENDPOINT
// ============================================================================

// OrderDetailResponse contains the full order details for admin.
type OrderDetailResponse struct {
	ID          uuid.UUID `json:"id"`
	OrderNumber string    `json:"order_number"`
	BuyerID     uuid.UUID `json:"buyer_id"`
	SellerID    uuid.UUID `json:"seller_id"`
	SourceType  string    `json:"source_type"`
	SourceID    uuid.UUID `json:"source_id"`
	// SourceStatus is the current governance status of the underlying For Sale or
	// auction at query time (read-only operator visibility). Nil for negotiation
	// orders or when the source row is not found.
	SourceStatus       *string `json:"source_status,omitempty"`
	Status             string  `json:"status"`
	EscrowStatus       string  `json:"escrow_status,omitempty"` // Live view of the canonical escrow row (empty = no escrow)
	Subtotal           int64   `json:"subtotal"`
	ShippingTotal      int64   `json:"shipping_total"`
	CommissionAmount   int64   `json:"commission_amount"`
	ServiceFeeAmount   int64   `json:"service_fee_amount"`
	TotalPayableAmount int64   `json:"total_payable_amount"`
	// BuyerFundedBaseAmount is the canonical buyer-funded base PD+S.
	BuyerFundedBaseAmount int64 `json:"buyer_funded_base_amount"`
	RefundedAmount        int64 `json:"refunded_amount"`
	// MediaThumbnailURL is derived from the immutable order media snapshot
	// (orders.media_snapshot) through the canonical resolver.
	MediaThumbnailURL *string `json:"media_thumbnail_url,omitempty"`
	// Media is the canonical typed media block from the same snapshot.
	Media          []map[string]interface{} `json:"media,omitempty"`
	ShippingSetup  *string                  `json:"shipping_option,omitempty"`
	TrackingNumber *string                  `json:"tracking_number,omitempty"`
	AutoReleaseAt  *time.Time               `json:"auto_release_at,omitempty"`
	CreatedAt      time.Time                `json:"created_at"`
	UpdatedAt      time.Time                `json:"updated_at"`

	// User info.
	//
	// Phase 5 Stage 1 — SELLER/FARM CONTRACT CONVERGENCE:
	// buyer_username  = user_profiles.username
	// seller_username = user_profiles.username   (strict; NEVER store_name)
	// seller_farm_name  = orders.seller_store_name_snapshot, frozen at
	//                     creation (NEVER live store data)
	// seller_avatar = user_profiles.avatar_url, browser-ready via mediaresolve
	// (personal avatar only; NEVER store image). The legacy
	// seller_avatar_url alias was removed: the admin frontend has no
	// consumer for it.
	BuyerUsername  *string `json:"buyer_username,omitempty"`
	BuyerAvatar    *string `json:"buyer_avatar,omitempty"`
	SellerUsername *string `json:"seller_username,omitempty"`
	SellerAvatar   *string `json:"seller_avatar,omitempty"`

	// Phase 5 Stage 1 additive fields with strict source separation.
	// SellerFarmName is the order's frozen snapshot (never live data).
	SellerFarmName *string `json:"seller_farm_name,omitempty"`

	// Items
	Items []OrderItemDetail `json:"items,omitempty"`

	// Shipping source + origin (I1-C1: where shipping cost originated + seller origin)
	ShippingSource *string               `json:"shipping_source,omitempty"`
	ShippingOrigin *ShippingOriginDetail `json:"shipping_origin,omitempty"`

	// Shipping address
	ShippingAddress *ShippingAddressDetail `json:"shipping_address,omitempty"`

	// Refund info (if exists) — surfaces refund_id for gateway retry
	Refund *RefundSummary `json:"refund,omitempty"`

	// Timeline events
	Timeline []TimelineEvent `json:"timeline,omitempty"`
}

// OrderItemDetail represents an order item for admin view.
type OrderItemDetail struct {
	ProductID    uuid.UUID `json:"product_id"`
	ProductTitle string    `json:"product_title"`
	Quantity     int       `json:"quantity"`
	// UnitPrice is orders_items.unit_price_snapshot (the frozen unit price).
	UnitPrice int64 `json:"unit_price"`
	// Subtotal is DERIVED (unit_price_snapshot × quantity) — order_items
	// persists no per-item subtotal column.
	Subtotal int64 `json:"subtotal"`
}

// ShippingAddressDetail represents the ORDER's shipping destination for
// admin view. Location comes from orders.address_snapshot; the recipient
// contact comes from the frozen orders.recipient_name/recipient_phone
// columns (the explicit checkout values — no profile fallback). It deliberately
// has no id: the immutable snapshot carries no address identity, and orders has
// no shipping_address_id pointing at a mutable identity row.
type ShippingAddressDetail struct {
	RecipientName  string `json:"recipient_name"`
	RecipientPhone string `json:"recipient_phone"`
	Province       string `json:"province"`
	City           string `json:"city"`
	Address        string `json:"address"`
	PostalCode     string `json:"postal_code"`
	Notes          string `json:"notes,omitempty"`
}

// ShippingOriginDetail represents the ORDER's shipping origin for admin
// view. Location comes from orders.shipping_origin_snapshot; the sender
// contact comes from the frozen orders.sender_name/sender_phone columns
// (seller profile at creation).
type ShippingOriginDetail struct {
	SenderName  string `json:"sender_name"`
	SenderPhone string `json:"sender_phone"`
	Province    string `json:"province"`
	City        string `json:"city"`
	District    string `json:"district,omitempty"`
	Village     string `json:"village,omitempty"`
	Address     string `json:"address"`
	PostalCode  string `json:"postal_code"`
	Notes       string `json:"notes,omitempty"`
}

// RefundSummary represents a refund linked to an order for admin view.
// Surfaces refund_id so the admin can trigger gateway retry via
// POST /admin/refunds/:refund_id/gateway/initiate.
type RefundSummary struct {
	ID               uuid.UUID `json:"id"`
	Status           string    `json:"status"`
	Reason           string    `json:"reason"`
	GatewayStatus    string    `json:"gateway_status"`
	GatewayAttempts  int       `json:"gateway_attempts"`
	GatewayRefundID  *string   `json:"gateway_refund_id,omitempty"`
	LastGatewayError *string   `json:"last_gateway_error,omitempty"`
	RequestedAmount  int64     `json:"requested_amount"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// TimelineEvent represents a timeline event in the order lifecycle.
type TimelineEvent struct {
	Event     string                 `json:"event"`
	Timestamp time.Time              `json:"timestamp"`
	ActorID   *uuid.UUID             `json:"actor_id,omitempty"`
	ActorName *string                `json:"actor_name,omitempty"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// GetOrderDetail handles GET /api/v1/admin/orders/:id
//
// Returns FULL order detail including:
//   - items
//   - pricing breakdown
//   - shipping info
//   - timeline (events)
//
// Authorization: Admin only
func (h *AdminOrderHandler) GetOrderDetail(c *gin.Context) {
	ctx := c.Request.Context()

	// Get admin ID from context
	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	// Parse order ID
	orderID, err := middleware.GetUUIDParam(c, "id")
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}

	// Execute query within transaction
	var detail *OrderDetailResponse
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// Get order from orders table (not projection, for full detail)
		//
		// CANONICAL SOURCES — no legacy orders columns are read here:
		//   shipping address → orders.address_snapshot (immutable creation snapshot)
		//   refunded amount  → refunds domain (gateway-succeeded refunds)
		// For financial truth, query the Ledger service.
		//
		// Payment = transaction record (what happened)
		// Ledger = financial source of truth (current state)
		var id, buyerID, sellerID, sourceID uuid.UUID
		var sourceType, status, escrowStatus string
		var subtotal, shippingTotal, commissionAmount, serviceFeeAmount, totalPayableAmount, buyerFundedBaseAmount int64
		// refundedAmount is the canonical refund-domain total (gateway-succeeded
		// refunds only), never the purged orders.refunded_amount column.
		var refundedAmount int64
		var shippingSetupName, shippingReference *string
		var shippingSource *string
		var storeNameSnapshot *string
		var senderName, senderPhone, recipientName, recipientPhone string
		var originSnapshotJSON, destinationSnapshotJSON []byte
		var autoReleaseAt *time.Time
		var createdAt, updatedAt time.Time
		var orderNumber *string
		var mediaSnapshotJSON []byte

		err := tx.QueryRow(ctx, `
			SELECT o.id, o.buyer_id, o.seller_id, o.source_type, o.source_id,
		       -- Pre-existing fix (found during store-snapshot verification):
		       -- e.status must be cast BEFORE coalescing. COALESCE(e.status, '')
		       -- resolves '' to escrow_status_enum and aborts with 22P02 on
		       -- every escrow-less order; the cast-first form yields ''.
		       o.status, COALESCE(e.status::text, ''),
		       o.subtotal, o.shipping_total, o.commission_amount, o.service_fee_amount, o.total_payable_amount,
		       o.buyer_funded_base_amount,
		       o.shipping_option_name, o.tracking_number,
			       o.shipping_source, o.shipping_origin_snapshot,
			       o.address_snapshot,
			       o.seller_store_name_snapshot,
			       o.sender_name, o.sender_phone,
			       o.recipient_name, o.recipient_phone,
			       o.auto_release_at, o.created_at, o.updated_at,
			       o.order_number,
			       o.media_snapshot
			FROM orders o
			LEFT JOIN escrows e ON e.order_id = o.id
			WHERE o.id = $1
		`, orderID).Scan(
			&id, &buyerID, &sellerID, &sourceType, &sourceID,
			&status, &escrowStatus,
			&subtotal, &shippingTotal, &commissionAmount, &serviceFeeAmount, &totalPayableAmount,
			&buyerFundedBaseAmount,
			&shippingSetupName, &shippingReference,
			&shippingSource, &originSnapshotJSON,
			&destinationSnapshotJSON,
			&storeNameSnapshot,
			&senderName, &senderPhone,
			&recipientName, &recipientPhone,
			&autoReleaseAt, &createdAt, &updatedAt,
			&orderNumber,
			&mediaSnapshotJSON,
		)

		if err != nil {
			return err
		}

		// Unmarshal shipping origin LOCATION from JSONB. The sender contact
		// comes from the frozen order columns, never from the snapshot.
		var shippingOriginDetail *ShippingOriginDetail
		if originSnapshotJSON != nil {
			var snap struct {
				ProvinceName  string `json:"province_name"`
				CityName      string `json:"city_name"`
				DistrictName  string `json:"district_name"`
				VillageName   string `json:"village_name"`
				StreetAddress string `json:"street_address"`
				PostalCode    string `json:"postal_code"`
				Notes         string `json:"notes"`
			}
			if err := json.Unmarshal(originSnapshotJSON, &snap); err == nil {
				shippingOriginDetail = &ShippingOriginDetail{
					SenderName:  senderName,
					SenderPhone: senderPhone,
					Province:    snap.ProvinceName,
					City:        snap.CityName,
					District:    snap.DistrictName,
					Village:     snap.VillageName,
					Address:     snap.StreetAddress,
					PostalCode:  snap.PostalCode,
					Notes:       snap.Notes,
				}
			}
		}

		// Canonical refunded total: orders.refunded_amount is purged, so the sum of
		// gateway-succeeded refunds IS the authority (same definition as the refund
		// domain's cumulative helpers and the order_summaries projection). It is
		// resolved before the response literal so RefundedAmount can never silently
		// fall back to the zero value.
		if qErr := tx.QueryRow(ctx, `
			SELECT COALESCE(SUM(COALESCE(rf.refunded_product_amount, rf.final_refund_amount)
			                  + COALESCE(rf.refunded_shipping_amount, 0)), 0)
			FROM refunds rf
			WHERE rf.order_id = $1
			  AND rf.gateway_status = 'succeeded'
		`, orderID).Scan(&refundedAmount); qErr != nil {
			return fmt.Errorf("canonical refunded amount for order failed: %w", qErr)
		}

		orderNumStr := ""
		if orderNumber != nil {
			orderNumStr = *orderNumber
		}

		mediaSnapshot := ordermedia.Decode(mediaSnapshotJSON)

		detail = &OrderDetailResponse{
			ID:                    id,
			OrderNumber:           orderNumStr,
			BuyerID:               buyerID,
			SellerID:              sellerID,
			SourceType:            sourceType,
			SourceID:              sourceID,
			Status:                status,
			EscrowStatus:          escrowStatus,
			Subtotal:              subtotal,
			ShippingTotal:         shippingTotal,
			CommissionAmount:      commissionAmount,
			ServiceFeeAmount:      serviceFeeAmount,
			TotalPayableAmount:    totalPayableAmount,
			BuyerFundedBaseAmount: buyerFundedBaseAmount,
			RefundedAmount:        refundedAmount,
			MediaThumbnailURL:     ordermedia.Thumbnail(mediaSnapshot),
			Media:                 ordermedia.WireItems(mediaSnapshot, createdAt),
			ShippingSetup:         shippingSetupName,
			TrackingNumber:        shippingReference,
			ShippingSource:        shippingSource,
			ShippingOrigin:        shippingOriginDetail,
			AutoReleaseAt:         autoReleaseAt,
			CreatedAt:             createdAt,
			UpdatedAt:             updatedAt,
		}

		// Fetch source governance status (read-only operator visibility).
		// for_sale → for_sales.status; auction → auctions.status; negotiation → nil.
		var sourceStatus string
		switch sourceType {
		case "for_sale":
			_ = tx.QueryRow(ctx, `SELECT status FROM for_sales WHERE id = $1`, sourceID).Scan(&sourceStatus)
		case "auction":
			_ = tx.QueryRow(ctx, `SELECT status FROM auctions WHERE id = $1`, sourceID).Scan(&sourceStatus)
		}
		if sourceStatus != "" {
			detail.SourceStatus = &sourceStatus
		}

		// Identity hydration via the canonical display authorities
		// (userdisplay + sellerdisplay) — same sources, lifecycle, and
		// source separation as every other order surface. Admin follows
		// the canonical rules; no fallback or compat query is kept.
		// Avatar URLs are browser-ready by contract: empty or unresolvable
		// references omit the field (a raw storage key is never leaked).
		var buyerUsername string
		var buyerAvatar *string
		if bi, biErr := userdisplay.FetchOne(ctx, tx, buyerID); biErr == nil {
			buyerUsername = bi.Username
			buyerAvatar = resolveAdminAvatar(bi.AvatarURL)
		} else {
			h.log.Warn("admin order buyer display hydration failed, continuing with empty identity",
				zap.String("order_id", orderID.String()),
				zap.String("side", "buyer"),
				zap.Error(biErr),
			)
		}

		var sellerUsername string
		var sellerAvatar *string
		if si, siErr := sellerdisplay.FetchOne(ctx, tx, sellerID); siErr == nil {
			// NOTE: the store name is NOT read here. Admin detail renders the
			// order's frozen seller_store_name_snapshot only (fail-closed at
			// creation); live store data must never substitute it.
			// The store image is likewise never a substitute for the personal
			// avatar: only user_profiles.avatar_url (si.AvatarURL) is used.
			sellerUsername = si.Username
			sellerAvatar = resolveAdminAvatar(si.AvatarURL)
		} else {
			h.log.Warn("admin order seller display hydration failed, continuing with empty identity",
				zap.String("order_id", orderID.String()),
				zap.String("side", "seller"),
				zap.Error(siErr),
			)
		}

		if buyerUsername != "" {
			detail.BuyerUsername = &buyerUsername
		}
		if buyerAvatar != nil {
			detail.BuyerAvatar = buyerAvatar
		}
		if sellerUsername != "" {
			detail.SellerUsername = &sellerUsername
		}
		if sellerAvatar != nil {
			detail.SellerAvatar = sellerAvatar
		}
		// SELLER STORE SNAPSHOT: orders.seller_store_name_snapshot (NOT NULL)
		// is the only source. No live fallback exists by design.
		detail.SellerFarmName = storeNameSnapshot

		// Fetch order items — admin projection only needs the immutable price
		// snapshot. Per-item subtotal is DERIVED from unit_price_snapshot ×
		// quantity. Product media is ORDER-level (orders.media_snapshot): one
		// canonical frozen snapshot serves every item on this order. Buyer/seller
		// identity snapshots (variety/size_cm/inventory_model) are not part of
		// this admin surface.
		rows, err := tx.Query(ctx, `
			SELECT product_id, name, quantity, unit_price_snapshot
			FROM order_items WHERE order_id = $1
		`, orderID)
		if err == nil {
			defer rows.Close()
			items := []OrderItemDetail{}
			for rows.Next() {
				var item OrderItemDetail
				if err := rows.Scan(
					&item.ProductID, &item.ProductTitle, &item.Quantity,
					&item.UnitPrice,
				); err == nil {
					item.Subtotal = item.UnitPrice * int64(item.Quantity)
					items = append(items, item)
				}
			}
			detail.Items = items
		}

		// Shipping destination — LOCATION from orders.address_snapshot;
		// recipient contact from the frozen order columns.
		if destinationSnapshotJSON != nil {
			var snap struct {
				ProvinceName  string `json:"province_name"`
				CityName      string `json:"city_name"`
				StreetAddress string `json:"street_address"`
				PostalCode    string `json:"postal_code"`
				Notes         string `json:"notes"`
			}
			if err := json.Unmarshal(destinationSnapshotJSON, &snap); err == nil {
				detail.ShippingAddress = &ShippingAddressDetail{
					RecipientName:  recipientName,
					RecipientPhone: recipientPhone,
					Province:       snap.ProvinceName,
					City:           snap.CityName,
					Address:        snap.StreetAddress,
					PostalCode:     snap.PostalCode,
					Notes:          snap.Notes,
				}
			}
		}

		// Fetch refund for this order (if exists) — surfaces refund_id for gateway retry.
		// Uses LIMIT 1 since an order can have at most one active refund row.
		{
			var rID uuid.UUID
			var rStatus, rReason, rGatewayStatus string
			var rGatewayAttempts int
			var rGatewayRefundID, rLastGatewayError *string
			var rRequestedAmount int64
			var rCreatedAt, rUpdatedAt time.Time
			rErr := tx.QueryRow(ctx, `
				SELECT id, status, reason, gateway_status, gateway_attempts,
				       gateway_refund_id, last_gateway_error, requested_amount,
				       created_at, updated_at
				FROM refunds WHERE order_id = $1 LIMIT 1
			`, orderID).Scan(
				&rID, &rStatus, &rReason, &rGatewayStatus, &rGatewayAttempts,
				&rGatewayRefundID, &rLastGatewayError, &rRequestedAmount,
				&rCreatedAt, &rUpdatedAt,
			)
			if rErr == nil {
				detail.Refund = &RefundSummary{
					ID:               rID,
					Status:           rStatus,
					Reason:           rReason,
					GatewayStatus:    rGatewayStatus,
					GatewayAttempts:  rGatewayAttempts,
					GatewayRefundID:  rGatewayRefundID,
					LastGatewayError: rLastGatewayError,
					RequestedAmount:  rRequestedAmount,
					CreatedAt:        rCreatedAt,
					UpdatedAt:        rUpdatedAt,
				}
			}
		}

		// Build basic timeline
		detail.Timeline = []TimelineEvent{
			{Event: "order_created", Timestamp: createdAt},
		}
		if shippingReference != nil {
			detail.Timeline = append(detail.Timeline, TimelineEvent{
				Event:     "order_shipped",
				Timestamp: updatedAt, // Approximation
			})
		}

		return nil
	})

	if err != nil {
		h.log.Error("Failed to get order detail for admin",
			zap.String("order_id", orderID.String()),
			zap.String("admin_id", adminID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to fetch order")
		return
	}

	response.Success(c, detail)
}

// ============================================================================
// ADMIN ORDER TIMELINE ENDPOINT
// ============================================================================

// GetOrderTimeline handles GET /api/v1/admin/orders/:id/timeline
//
// Returns timeline events for the order sourced from the outbox event log.
// Both the active outbox and the archive are queried so events are visible
// regardless of processing state.
//
// Response: []TimelineEvent sorted by timestamp ascending.
//
// Authorization: Admin only (order.read)
func (h *AdminOrderHandler) GetOrderTimeline(c *gin.Context) {
	ctx := c.Request.Context()

	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	orderID, err := middleware.GetUUIDParam(c, "id")
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}

	var events []TimelineEvent
	notFound := false

	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// Verify order exists.
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM orders WHERE id = $1)`, orderID,
		).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			notFound = true
			return nil
		}

		// The timeline is sourced from outbox events keyed by the order ID.
		aggregateIDs := []uuid.UUID{orderID}

		events = make([]TimelineEvent, 0)
		for _, aggID := range aggregateIDs {
			if err := func() error {
				rows, err := tx.Query(ctx, `
					SELECT event_type, created_at, payload
					FROM (
						SELECT event_type, created_at, payload
						FROM outbox
						WHERE aggregate_id = $1
						UNION ALL
						SELECT event_type, created_at, payload
						FROM outbox_archive
						WHERE aggregate_id = $1
					) combined
				`, aggID)
				if err != nil {
					return fmt.Errorf("failed to query timeline events: %w", err)
				}
				defer rows.Close()

				for rows.Next() {
					var eventType string
					var ts time.Time
					var payload []byte
					if err := rows.Scan(&eventType, &ts, &payload); err != nil {
						return fmt.Errorf("failed to scan timeline event: %w", err)
					}
					evt := TimelineEvent{
						Event:     eventType,
						Timestamp: ts,
					}
					if len(payload) > 0 {
						var meta map[string]interface{}
						if json.Unmarshal(payload, &meta) == nil && len(meta) > 0 {
							evt.Metadata = meta
						}
					}
					events = append(events, evt)
				}
				return rows.Err()
			}(); err != nil {
				return err
			}
		}

		// Sort merged events by timestamp ascending.
		sort.Slice(events, func(i, j int) bool {
			return events[i].Timestamp.Before(events[j].Timestamp)
		})

		return nil
	})

	if err != nil {
		h.log.Error("Failed to get order timeline",
			zap.String("order_id", orderID.String()),
			zap.String("admin_id", adminID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to fetch order timeline")
		return
	}

	if notFound {
		response.NotFound(c, "Order not found")
		return
	}

	response.Success(c, events)
}
