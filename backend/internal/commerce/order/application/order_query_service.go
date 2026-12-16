package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/delivery/http/dto"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	ordermedia "github.com/hishumi/backend/internal/commerce/order/media"
	paymentRepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/internal/pkg/sellerdisplay"
	"github.com/hishumi/backend/internal/pkg/userdisplay"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/projection"
	"github.com/hishumi/backend/pkg/db"
)

// projectionLister abstracts the projection read methods used by OrderQueryService.
// Package-private interface so unit tests can inject a stub without depending on
// the concrete *projection.Repository type.
//
// The Count* methods are required for Option-B count-comparison safety fallback:
// if projCount < writeModelCount the service falls back to the write model so
// that a lagging or partial projection never silently hides orders.
type projectionLister interface {
	ListOrderSummariesByBuyer(ctx context.Context, tx db.Tx, buyerID uuid.UUID, status *string, limit int, cursor int64) ([]*projection.OrderSummary, error)
	ListOrderSummariesBySeller(ctx context.Context, tx db.Tx, sellerID uuid.UUID, status *string, limit int, cursor int64) ([]*projection.OrderSummary, error)
	ListOrderSummariesForAdmin(ctx context.Context, tx db.Tx, filters projection.OrderListFilters) ([]*projection.OrderSummary, int64, error)
	// Count methods for Option-B completeness validation (cursor-independent totals).
	CountOrderSummariesByBuyer(ctx context.Context, tx db.Tx, buyerID uuid.UUID, status *string) (int64, error)
	CountOrderSummariesBySeller(ctx context.Context, tx db.Tx, sellerID uuid.UUID, status *string) (int64, error)
}

// OrderQueryService handles read-side queries for orders.
// This is a CQRS query service that reads from the projection tables.
//
// Escrow state is NOT projected onto orders; it lives only in the escrows
// table (sole authority) and is read live where needed.
type OrderQueryService struct {
	projection        projectionLister
	projectionEnabled bool
}

// NewOrderQueryService creates a new OrderQueryService.
// When projectionEnabled is false, the service skips projection table reads
// entirely and queries the orders write model directly (avoiding 2 wasted
// queries against an empty order_summaries table).
func NewOrderQueryService(projection projectionLister, projectionEnabled bool) *OrderQueryService {
	return &OrderQueryService{
		projection:        projection,
		projectionEnabled: projectionEnabled,
	}
}

// OrderListItem represents a single order in a list response.
//
// ARCHITECTURAL NOTES:
// - Escrow state is NOT carried here — it lives only in the escrows table
// - EscrowAmount and RefundedAmount removed - financial truth is in Ledger service
// - Contains only snapshot fields for display (Subtotal, ShippingTotal, CommissionAmount)
// - For financial amounts, query the Ledger service
type OrderListItem struct {
	ID           uuid.UUID `json:"id"`
	BuyerID      uuid.UUID `json:"buyer_id"`
	SellerID     uuid.UUID `json:"seller_id"`
	BuyerName    string    `json:"buyer_name"`
	BuyerAvatar  *string   `json:"buyer_avatar,omitempty"`
	SellerAvatar *string   `json:"seller_avatar,omitempty"`

	// Source identity — the order's own source authority. The detail surface
	// already emits these; the list MUST emit them too because the mobile
	// mapper parses source_type strictly (unknown/missing = contract
	// violation, never defaulted to for_sale).
	SourceType string     `json:"source_type"`
	SourceID   *uuid.UUID `json:"source_id,omitempty"`

	// Phase 5 Stage 1 — SELLER/FARM CONTRACT CONVERGENCE (additive).
	// Strict source separation (NEVER COALESCE):
	//   - buyer_username    ← user_profiles.username
	//   - seller_username   ← user_profiles.username   (NEVER store_name)
	//   - seller_farm_name  ← seller_profiles.store_name (NEVER username)
	//   - seller_avatar_url ← user_profiles.avatar_url
	BuyerUsername     string  `json:"buyer_username"`
	SellerUsername    string  `json:"seller_username"`
	SellerFarmName    string  `json:"seller_farm_name"`
	SellerAvatarURL   string  `json:"seller_avatar_url"`
	Status            string  `json:"status"`
	HasActiveRefund   bool    `json:"has_active_refund"` // true if order has active (non-terminal) refund
	MediaThumbnailURL *string `json:"media_thumbnail_url,omitempty"`

	// Overdue Display Layer (computed, not persisted) — the SAME wire
	// contract as OrderDetailResponse (dto/decision.go): filled only when
	// entity.ComputeOverdueInfo marks the order overdue; omitted otherwise.
	OverdueTier *string `json:"overdue_tier,omitempty"` // none, overdue, severely_overdue, critical_overdue
	OverdueDays *int    `json:"overdue_days,omitempty"` // Days past ready_to_ship_by (0 if not overdue)
	IsOverdue   *bool   `json:"is_overdue,omitempty"`   // Convenience boolean

	Subtotal      int64 `json:"subtotal"`
	ShippingTotal int64 `json:"shipping_total"`
	// CommissionAmount is a SELLER-side deduction. It is omitted from the
	// buyer list (zeroed + omitempty) so seller financials never leak into a
	// buyer payload.
	CommissionAmount   int64  `json:"commission_amount,omitempty"`
	ServiceFeeAmount   int64  `json:"service_fee_amount"`
	TotalPayableAmount int64  `json:"total_payable_amount"`
	ShippingSetupName  string `json:"shipping_option_name"`
	// ShippingTransportType is the checkout snapshot of the option's transport
	// type (train, bus, travel, plane, custom, manual). Buyer-facing label
	// surfaces combine it with the name: "Ongkir + Packing" tariff semantics.
	ShippingTransportType string     `json:"shipping_transport_type"`
	AutoReleaseAt         *int64     `json:"auto_release_at,omitempty"`
	PaymentID             *uuid.UUID `json:"payment_id,omitempty"` // V1.1 Payment Contract Refactor
	// PaymentStatus is the status of the active/latest payment for this order.
	// Priority: settlement > capture > pending > others. Nil when no payment exists.
	PaymentStatus *string `json:"payment_status,omitempty"`
	CreatedAt     int64   `json:"created_at"`
	UpdatedAt     int64   `json:"updated_at"`

	// Computed fields for the caller
	Role string `json:"role"` // "buyer" or "seller"

	// Decision Contract - Backend is SINGLE SOURCE OF TRUTH for business decisions
	Decision *dto.Decision `json:"decision,omitempty"`
}

// OrderListResponse represents the paginated list response.
type OrderListResponse struct {
	Orders     []*OrderListItem `json:"orders"`
	NextCursor *int64           `json:"next_cursor,omitempty"`
	Limit      int              `json:"limit"`

	// hydrationErr carries a NON-FATAL identity-hydration failure to the
	// HTTP handler for operator-visible Warn logging. It is unexported so
	// it never crosses the wire; a nil value means hydration succeeded
	// (or there was nothing to hydrate). Presence of an error never fails
	// the response — identity fields degrade to empty values.
	hydrationErr error
}

// HydrationError reports the non-fatal identity-hydration failure for this
// page, if any. Handlers log it and still serve the response.
func (r *OrderListResponse) HydrationError() error {
	if r == nil {
		return nil
	}
	return r.hydrationErr
}

// ListMyOrdersInput contains the parameters for ListMyOrders.
type ListMyOrdersInput struct {
	CallerID  uuid.UUID
	RoleParam string  // "buyer" or "seller"
	Status    *string // Optional status filter
	Limit     int     // Default 20, max 50
	Cursor    int64   // Unix timestamp for cursor pagination
}

// ListMyOrders retrieves orders for the authenticated user based on their role.
//
// Rules:
// - roleParam must be "buyer" or "seller"
// - If roleParam="buyer": returns orders where buyer_id=callerID
// - If roleParam="seller": returns orders where seller_id=callerID
// - Returns cursor-based pagination with next_cursor for fetching more results
// - For each order, computes the user's role and allowed actions
func (s *OrderQueryService) ListMyOrders(
	ctx context.Context,
	tx db.Tx,
	input ListMyOrdersInput,
) (*OrderListResponse, error) {
	// Validate role parameter
	if input.RoleParam != "buyer" && input.RoleParam != "seller" {
		return nil, fmt.Errorf("invalid role: %s, must be 'buyer' or 'seller'", input.RoleParam)
	}

	// Set default limit if needed
	if input.Limit <= 0 {
		input.Limit = 20
	}

	var summaries []*projection.OrderSummary
	var err error

	if !s.projectionEnabled {
		// Fast path: projection worker is disabled so order_summaries is empty.
		// Skip the 2 wasted projection queries and go straight to write model.
		if input.RoleParam == "buyer" {
			summaries, err = s.listByBuyerFromWriteModel(ctx, tx, input.CallerID, input.Status, input.Limit, input.Cursor)
		} else {
			summaries, err = s.listBySellerFromWriteModel(ctx, tx, input.CallerID, input.Status, input.Limit, input.Cursor)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to list orders (write model direct): %w", err)
		}
	} else {
		// Query based on role
		if input.RoleParam == "buyer" {
			summaries, err = s.projection.ListOrderSummariesByBuyer(
				ctx, tx, input.CallerID, input.Status, input.Limit, input.Cursor,
			)
		} else {
			summaries, err = s.projection.ListOrderSummariesBySeller(
				ctx, tx, input.CallerID, input.Status, input.Limit, input.Cursor,
			)
		}

		if err != nil {
			return nil, fmt.Errorf("failed to list orders: %w", err)
		}

		// Option B — count-comparison safety fallback.
		//
		// Projection is a read optimisation, not the authority. A lagging or
		// partially-rebuilt projection must never silently hide write-model rows.
		// Compare the cursor-independent total from the projection against the
		// write-model total; if the projection is behind, use the write model.
		//
		// Gate: projCount < writeModelCount → fallback.
		// Special case: if both are 0 the user genuinely has no orders; returning
		// an empty list from the projection is correct (no fallback needed).
		var projCount int64
		var writeModelCount int64

		if input.RoleParam == "buyer" {
			projCount, err = s.projection.CountOrderSummariesByBuyer(ctx, tx, input.CallerID, input.Status)
			if err != nil {
				return nil, fmt.Errorf("count projection orders by buyer: %w", err)
			}
			writeModelCount, err = s.countByBuyerFromWriteModel(ctx, tx, input.CallerID, input.Status)
			if err != nil {
				return nil, fmt.Errorf("count write-model orders by buyer: %w", err)
			}
		} else {
			projCount, err = s.projection.CountOrderSummariesBySeller(ctx, tx, input.CallerID, input.Status)
			if err != nil {
				return nil, fmt.Errorf("count projection orders by seller: %w", err)
			}
			writeModelCount, err = s.countBySellerFromWriteModel(ctx, tx, input.CallerID, input.Status)
			if err != nil {
				return nil, fmt.Errorf("count write-model orders by seller: %w", err)
			}
		}

		if projCount < writeModelCount {
			if input.RoleParam == "buyer" {
				summaries, err = s.listByBuyerFromWriteModel(ctx, tx, input.CallerID, input.Status, input.Limit, input.Cursor)
			} else {
				summaries, err = s.listBySellerFromWriteModel(ctx, tx, input.CallerID, input.Status, input.Limit, input.Cursor)
			}
			if err != nil {
				return nil, fmt.Errorf("failed to list orders (write model fallback): %w", err)
			}
		}
	}

	// Phase 5 Stage 1 — SELLER/FARM CONTRACT CONVERGENCE:
	// Batch-hydrate buyer & seller display info for the page in two
	// queries (one for buyer side via user_profiles, one for seller
	// side via user_profiles + seller_profiles). No N+1.
	buyerIDs := make([]uuid.UUID, 0, len(summaries))
	sellerIDs := make([]uuid.UUID, 0, len(summaries))
	orderIDs := make([]uuid.UUID, 0, len(summaries))
	for _, sm := range summaries {
		buyerIDs = append(buyerIDs, sm.BuyerID)
		sellerIDs = append(sellerIDs, sm.SellerID)
		orderIDs = append(orderIDs, sm.ID)
	}
	buyerInfoByID, buyerHydrErr := userdisplay.FetchMany(ctx, tx, buyerIDs)
	sellerInfoByID, sellerHydrErr := sellerdisplay.FetchMany(ctx, tx, sellerIDs)
	// Identity hydration is additive display: failure degrades to empty
	// identity fields, never to a failed list. Errors are wrapped with the
	// ID counts and carried on the response for handler-level Warn logging
	// (see HydrationError).
	var hydrationErr error
	if buyerHydrErr != nil {
		buyerHydrErr = fmt.Errorf("buyer display hydration (%d ids): %w", len(buyerIDs), buyerHydrErr)
		hydrationErr = buyerHydrErr
	}
	if sellerHydrErr != nil {
		sellerHydrErr = fmt.Errorf("seller display hydration (%d ids): %w", len(sellerIDs), sellerHydrErr)
		hydrationErr = errors.Join(hydrationErr, sellerHydrErr)
	}

	// Batch-hydrate decision inputs BEFORE building items (no N+1):
	//   - payment statuses from the payments table (raw gateway vocabulary —
	//     the same representation the detail path feeds the decision builder;
	//     the canonical wire mapping stays a presentation concern);
	//   - order decision facts (payment_expires_at, ready_to_ship_by,
	//     confirmation_extension_used) from the orders table — the fields the
	//     canonical decision/display rule tables read but the projection does
	//     not carry.
	var paymentStatuses map[uuid.UUID]paymentHydration
	var orderFacts map[uuid.UUID]orderDecisionFacts
	if len(summaries) > 0 {
		// Priority: settlement(1) > capture(2) > pending(3) > others(4).
		if ps, psErr := s.batchFetchPaymentStatuses(ctx, tx, orderIDs); psErr == nil {
			paymentStatuses = ps
		}
		// psErr non-nil: log-worthy but non-fatal; items render without payment_status
		if facts, fErr := s.batchFetchOrderDecisionFacts(ctx, tx, orderIDs); fErr == nil {
			orderFacts = facts
		}
		// fErr non-nil: non-fatal; missing facts fall back to zero-value
		// (closed pay window / no overdue deadline) — fail-closed for pay.
	}

	// Batch-hydrate the frozen store-name snapshot for the page (no N+1).
	// SellerFarmName on every list surface must come from
	// orders.seller_store_name_snapshot — the name frozen at order creation —
	// never from live seller_profiles.store_name.
	var storeSnapshots map[uuid.UUID]string
	if len(summaries) > 0 {
		if ss, ssErr := s.batchFetchStoreSnapshots(ctx, tx, orderIDs); ssErr == nil {
			storeSnapshots = ss
		}
		// ssErr non-nil: non-fatal; items render without a store name (empty
		// string) rather than silently substituting live data.
	}

	// Convert to response items
	items := make([]*OrderListItem, len(summaries))
	var nextCursor *int64

	for i, summary := range summaries {
		var rawPaymentStatus *string
		if pm, ok := paymentStatuses[summary.ID]; ok {
			rawPaymentStatus = &pm.Status
		}
		items[i] = s.convertToListItem(summary, input.CallerID, input.RoleParam, rawPaymentStatus, orderFacts[summary.ID])
		if pm, ok := paymentStatuses[summary.ID]; ok {
			items[i].PaymentStatus = paymentRepo.CanonicalWireStatusPtr(&pm.Status)
			items[i].PaymentID = &pm.ID
		}

		// Hydrate Phase 5 Stage 1 additive identity fields with strict
		// source separation. SellerFarmName comes from the frozen order
		// snapshot (orders.seller_store_name_snapshot), never from live
		// seller_profiles.store_name.
		bi := buyerInfoByID[summary.BuyerID]
		si := sellerInfoByID[summary.SellerID]
		items[i].BuyerUsername = bi.Username
		items[i].SellerUsername = si.Username
		items[i].SellerFarmName = storeSnapshots[summary.ID]
		items[i].SellerAvatarURL = si.AvatarURL

		// The next cursor is the created_at timestamp of the last item
		if i == len(summaries)-1 {
			ts := summary.CreatedAt.Unix()
			nextCursor = &ts
		}
	}

	return &OrderListResponse{
		Orders:       items,
		NextCursor:   nextCursor,
		Limit:        input.Limit,
		hydrationErr: hydrationErr,
	}, nil
}

// orderDecisionFacts holds the orders-table fields the canonical decision and
// display rule tables read but the list projection does not carry. (The
// auto-release deadline IS projected, so it flows via OrderSummary and is
// not re-fetched here.)
type orderDecisionFacts struct {
	PaymentExpiresAt          time.Time
	ReadyToShipBy             *time.Time
	ConfirmationExtensionUsed bool
}

// batchFetchOrderDecisionFacts returns the decision-relevant order fields for
// each order ID in a single query (no N+1). Orders absent from the map fall
// back to zero-value facts (fail-closed for the pay window).
func (s *OrderQueryService) batchFetchOrderDecisionFacts(
	ctx context.Context,
	tx db.Tx,
	orderIDs []uuid.UUID,
) (map[uuid.UUID]orderDecisionFacts, error) {
	if len(orderIDs) == 0 {
		return nil, nil
	}
	result := make(map[uuid.UUID]orderDecisionFacts, len(orderIDs))
	rows, err := tx.Query(ctx, `
		SELECT id, payment_expires_at, ready_to_ship_by, confirmation_extension_used
		FROM orders
		WHERE id = ANY($1::uuid[])
	`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("batch fetch order decision facts: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var orderID uuid.UUID
		var f orderDecisionFacts
		// payment_expires_at is nullable at the schema level (legacy rows);
		// NULL scans as a zero time.Time, which the canonical builder treats
		// as a closed pay window (fail-closed — same as the entity loader,
		// which leaves PaymentExpiresAt zero when the column is NULL).
		var paymentExpiresAt *time.Time
		if err := rows.Scan(&orderID, &paymentExpiresAt, &f.ReadyToShipBy, &f.ConfirmationExtensionUsed); err != nil {
			return nil, fmt.Errorf("scan order decision facts: %w", err)
		}
		if paymentExpiresAt != nil {
			f.PaymentExpiresAt = *paymentExpiresAt
		}
		result[orderID] = f
	}
	return result, rows.Err()
}

// convertToListItem converts a OrderSummary to a OrderListItem with computed fields.
//
// The decision is built through the CANONICAL authority (dto.BuildDecision) —
// the exact same rule tables the detail surface uses. rawPaymentStatus is the
// RAW payments.status (gateway vocabulary), matching the detail path; facts
// carry the orders-table fields the rule tables read. Escrow state is NOT
// carried on this surface (see OrderListItem), so escrowHolding is false and
// the escrow-gated secondary actions (extend/refund) are detail-only;
// the list never offers an action the escrow/refund gates would reject.
func (s *OrderQueryService) convertToListItem(
	summary *projection.OrderSummary,
	callerID uuid.UUID,
	roleParam string,
	rawPaymentStatus *string,
	facts orderDecisionFacts,
) *OrderListItem {
	decision := dto.BuildDecision(dto.DecisionInput{
		OrderID:                   summary.ID,
		SellerID:                  summary.SellerID,
		Status:                    entity.Status(summary.Status),
		UpdatedAt:                 summary.UpdatedAt,
		PaymentExpiresAt:          facts.PaymentExpiresAt,
		ReadyToShipBy:             facts.ReadyToShipBy,
		AutoReleaseAt:             summary.AutoReleaseAt,
		ConfirmationExtensionUsed: facts.ConfirmationExtensionUsed,
		Role:                      roleParam,
		PaymentStatus:             rawPaymentStatus,
		// HasActiveRefund/ActiveRefundStatus: the refund gates inside the
		// canonical builder are conjunctive on EscrowHolding, which this
		// surface honestly reports as false (escrow is not carried here) —
		// so these values change no emitted action or hint. Refund-state
		// parity on the list is a detail-surface concern until this
		// surface carries escrow.
		HasActiveRefund:    false,
		ActiveRefundStatus: nil,
		EscrowHolding:      false,
	})

	// Overdue display layer — SAME rule and SAME wire semantics as the
	// detail response (dto/decision.go): entity.ComputeOverdueInfo over the
	// canonical inputs (status + ready_to_ship_by from the batch facts);
	// the three fields are set ONLY when the order is actually overdue.
	overdueInfo := entity.ComputeOverdueInfo(entity.Status(summary.Status), facts.ReadyToShipBy)
	var overdueTier *string
	var overdueDays *int
	var isOverdue *bool
	if overdueInfo.IsOverdue {
		tierStr := string(overdueInfo.Tier)
		overdueTier = &tierStr
		overdueDays = &overdueInfo.DaysOverdue
		isOverdueVal := true
		isOverdue = &isOverdueVal
	}

	// Seller-side deduction — never emitted to the buyer list. roleParam is
	// the caller's perspective for this page, so a buyer page cannot carry a
	// seller commission by construction.
	commissionAmount := int64(0)
	if roleParam == "seller" {
		commissionAmount = summary.CommissionAmount
	}

	item := &OrderListItem{
		ID:                    summary.ID,
		BuyerID:               summary.BuyerID,
		SellerID:              summary.SellerID,
		BuyerName:             "",  // TODO: Add user name to projection
		BuyerAvatar:           nil, // TODO: Add user avatar to projection
		SellerAvatar:          nil, // TODO: Add user avatar to projection
		SourceType:            summary.SourceType,
		SourceID:              summary.SourceID,
		Status:                summary.Status,
		HasActiveRefund:       false, // not hydrated on this surface (escrow-gated actions are detail-only)
		MediaThumbnailURL:     ordermedia.Thumbnail(ordermedia.Decode(summary.MediaSnapshot)),
		OverdueTier:           overdueTier,
		OverdueDays:           overdueDays,
		IsOverdue:             isOverdue,
		Subtotal:              summary.Subtotal,
		ShippingTotal:         summary.ShippingTotal,
		CommissionAmount:      commissionAmount,
		ServiceFeeAmount:      summary.ServiceFeeAmount,
		TotalPayableAmount:    summary.TotalPayableAmount,
		ShippingSetupName:     summary.ShippingSetupName,
		ShippingTransportType: summary.ShippingTransportType,
		CreatedAt:             summary.CreatedAt.Unix(),
		UpdatedAt:             summary.UpdatedAt.Unix(),
		Role:                  roleParam,
		Decision:              decision,
	}

	// Convert optional timestamp pointers
	if summary.AutoReleaseAt != nil {
		ts := summary.AutoReleaseAt.Unix()
		item.AutoReleaseAt = &ts
	}

	return item
}

// ============================================================================
// ORDER STATS
// ============================================================================

// OrderStatsResponse represents order statistics grouped by status.
type OrderStatsResponse struct {
	TotalOrders int64 `json:"total_orders"`
	Pending     int64 `json:"pending"`
	Paid        int64 `json:"paid"`
	Shipped     int64 `json:"shipped"`
	Completed   int64 `json:"completed"`
	Cancelled   int64 `json:"cancelled"`
}

// GetOrderStats retrieves order statistics for a given user and role.
// TODO: Implement stats aggregation from order_summaries table
func (s *OrderQueryService) GetOrderStats(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
	isSeller bool,
) (*OrderStatsResponse, error) {
	// TODO: Query from order_summaries table aggregated by status
	// For now, return empty stats
	return &OrderStatsResponse{
		TotalOrders: 0,
		Pending:     0,
		Paid:        0,
		Shipped:     0,
		Completed:   0,
		Cancelled:   0,
	}, nil
}

// ============================================================================
// ADMIN QUERY METHODS
// ============================================================================

// AdminOrderListFilters contains filters for admin order listing.
type AdminOrderListFilters struct {
	Status     *string
	SourceType *string
	DateFrom   *time.Time
	DateTo     *time.Time
	Page       int
	PageSize   int
	// Search matches order_number (exact) or order UUID prefix (case-insensitive).
	Search *string
}

// AdminOrderListResponse contains the response for admin order listing.
type AdminOrderListResponse struct {
	Orders []*AdminOrderSummary `json:"orders"`
	Total  int64                `json:"total"`

	// hydrationErr carries a NON-FATAL identity-hydration failure to the
	// HTTP handler for operator-visible Warn logging. It is unexported so
	// it never crosses the wire; a nil value means hydration succeeded
	// (or there was nothing to hydrate). Presence of an error never fails
	// the response — identity fields degrade to empty values.
	hydrationErr error
}

// HydrationError reports the non-fatal identity-hydration failure for this
// page, if any. Handlers log it and still serve the response.
func (r *AdminOrderListResponse) HydrationError() error {
	if r == nil {
		return nil
	}
	return r.hydrationErr
}

// AdminOrderSummary represents an order summary for admin view.
//
// Phase 5 Stage 1 — SELLER/FARM CONTRACT CONVERGENCE:
//   - LEGACY buyer_name is NOT emitted on this surface.
//   - The pre-existing buyer_username / seller_username fields are
//     KEPT for compatibility but their semantics on this admin surface
//     historically resolved to COALESCE(store_name, username) — a
//     display-name shape, not a username. To uphold the strict rule
//     "seller_username NEVER contains farm name", we now ADDITIVELY
//     expose a properly-separated set of fields:
//     seller_farm_name  ← seller_profiles.store_name
//     seller_avatar_url ← user_profiles.avatar_url
//     The username sources for buyer_username / seller_username are
//     also corrected to user_profiles.username only (no COALESCE).
type AdminOrderSummary struct {
	ID                    uuid.UUID  `json:"id"`
	OrderNumber           string     `json:"order_number"`
	BuyerID               uuid.UUID  `json:"buyer_id"`
	SellerID              uuid.UUID  `json:"seller_id"`
	SourceType            string     `json:"source_type"`
	SourceID              uuid.UUID  `json:"source_id"`
	Status                string     `json:"status"`
	Subtotal              int64      `json:"subtotal"`
	ShippingTotal         int64      `json:"shipping_total"`
	CommissionAmount      int64      `json:"commission_amount"`
	ServiceFeeAmount      int64      `json:"service_fee_amount"`
	TotalPayableAmount    int64      `json:"total_payable_amount"`
	BuyerFundedBaseAmount int64      `json:"buyer_funded_base_amount"`
	RefundedAmount        int64      `json:"refunded_amount"`
	MediaThumbnailURL     *string    `json:"media_thumbnail_url,omitempty"`
	ShippingSetup         *string    `json:"shipping_option,omitempty"`
	AutoReleaseAt         *time.Time `json:"auto_release_at,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`

	// Computed fields for display.
	// buyer_username  = user_profiles.username
	// seller_username = user_profiles.username   (strict; NEVER store_name)
	// buyer_avatar / seller_avatar are browser-ready URLs resolved through
	// the mediaresolve authority (personal avatar only; NEVER store image).
	BuyerUsername  *string `json:"buyer_username,omitempty"`
	BuyerAvatar    *string `json:"buyer_avatar,omitempty"`
	SellerUsername *string `json:"seller_username,omitempty"`
	SellerAvatar   *string `json:"seller_avatar,omitempty"`

	// Phase 5 Stage 1 additive fields with strict source separation.
	SellerFarmName *string `json:"seller_farm_name,omitempty"` // seller_profiles.store_name
}

// resolveAvatarStrict projects a persisted avatar reference onto a
// browser-ready URL through the mediaresolve authority.
//
//   - empty input            -> nil (field omitted from the wire)
//   - resolution succeeds    -> resolved CDN/presigned/external URL
//   - resolution fails       -> nil (a raw storage key is NEVER leaked;
//     the global mediaresolve fail-open default is intentionally NOT used
//     here so admin avatar fields stay browser-ready by contract)
func resolveAvatarStrict(raw string) *string {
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

// ListAllOrdersForAdmin lists all orders with filters for admin.
// This is a read-only endpoint that returns ALL orders (not scoped to a user).
func (s *OrderQueryService) ListAllOrdersForAdmin(
	ctx context.Context,
	tx db.Tx,
	filters AdminOrderListFilters,
) (*AdminOrderListResponse, error) {
	// Call projection repository with converted filters
	projFilters := projection.OrderListFilters{
		Status:     filters.Status,
		SourceType: filters.SourceType,
		DateFrom:   filters.DateFrom,
		DateTo:     filters.DateTo,
		Page:       filters.Page,
		PageSize:   filters.PageSize,
	}

	var summaries []*projection.OrderSummary
	var total int64
	var err error

	if !s.projectionEnabled || filters.Search != nil {
		// Fast path: projection worker is disabled OR a search term is provided
		// (projection does not support text search; write model handles it directly).
		summaries, total, err = s.listAllFromWriteModel(ctx, tx, projFilters, filters.Search)
		if err != nil {
			return nil, fmt.Errorf("list orders for admin (write model direct): %w", err)
		}
	} else {
		summaries, total, err = s.projection.ListOrderSummariesForAdmin(ctx, tx, projFilters)
		if err != nil {
			return nil, fmt.Errorf("list orders for admin failed: %w", err)
		}

		// Option B — count-comparison safety fallback (admin path).
		// ListOrderSummariesForAdmin already returns the projection total count.
		// Compare against the write-model count; fall back if the projection is behind.
		writeModelTotal, wmErr := s.countOrdersFromWriteModel(ctx, tx, projFilters)
		if wmErr != nil {
			return nil, fmt.Errorf("count orders for admin (write model) failed: %w", wmErr)
		}

		if total < writeModelTotal {
			summaries, total, err = s.listAllFromWriteModel(ctx, tx, projFilters, nil)
			if err != nil {
				return nil, fmt.Errorf("list orders for admin (write model fallback) failed: %w", err)
			}
		}
	}

	// Identity hydration via the canonical display authorities, batched
	// over the page (no N+1): one query for the buyer side, one for the
	// seller side — the same sources, lifecycle, and source separation
	// the user order list uses. Admin follows the canonical rules; no
	// per-item query or fallback is kept.
	buyerIDs := make([]uuid.UUID, 0, len(summaries))
	sellerIDs := make([]uuid.UUID, 0, len(summaries))
	for _, sm := range summaries {
		buyerIDs = append(buyerIDs, sm.BuyerID)
		sellerIDs = append(sellerIDs, sm.SellerID)
	}
	buyerInfoByID, buyerHydrErr := userdisplay.FetchMany(ctx, tx, buyerIDs)
	sellerInfoByID, sellerHydrErr := sellerdisplay.FetchMany(ctx, tx, sellerIDs)
	// Identity hydration is additive display: failure degrades to empty
	// identity fields, never to a failed list. Errors are wrapped with the
	// ID counts and carried on the response for handler-level Warn logging
	// (see HydrationError).
	var adminHydrationErr error
	if buyerHydrErr != nil {
		buyerHydrErr = fmt.Errorf("buyer display hydration (%d ids): %w", len(buyerIDs), buyerHydrErr)
		adminHydrationErr = buyerHydrErr
	}
	if sellerHydrErr != nil {
		sellerHydrErr = fmt.Errorf("seller display hydration (%d ids): %w", len(sellerIDs), sellerHydrErr)
		adminHydrationErr = errors.Join(adminHydrationErr, sellerHydrErr)
	}

	// Batch-hydrate the frozen store-name snapshot for the admin page (no N+1).
	// Same source as the user list: orders.seller_store_name_snapshot.
	var storeSnapshots map[uuid.UUID]string
	if len(summaries) > 0 {
		orderIDs := make([]uuid.UUID, 0, len(summaries))
		for _, sm := range summaries {
			orderIDs = append(orderIDs, sm.ID)
		}
		if ss, ssErr := s.batchFetchStoreSnapshots(ctx, tx, orderIDs); ssErr == nil {
			storeSnapshots = ss
		}
		// ssErr non-nil: non-fatal; items render without a store name (empty
		// string) rather than silently substituting live data.
	}

	// Convert to admin response format
	orders := make([]*AdminOrderSummary, len(summaries))
	for i, s := range summaries {
		// Handle nullable SourceID
		var sourceID uuid.UUID
		if s.SourceID != nil {
			sourceID = *s.SourceID
		}

		// Handle nullable ShippingSetupName
		var shippingSetup *string
		if s.ShippingSetupName != "" {
			shippingSetup = &s.ShippingSetupName
		}

		orderNum := ""
		if s.OrderNumber != nil {
			orderNum = *s.OrderNumber
		}

		orders[i] = &AdminOrderSummary{
			ID:                    s.ID,
			OrderNumber:           orderNum,
			BuyerID:               s.BuyerID,
			SellerID:              s.SellerID,
			SourceType:            s.SourceType,
			SourceID:              sourceID,
			Status:                s.Status,
			Subtotal:              s.Subtotal,
			ShippingTotal:         s.ShippingTotal,
			CommissionAmount:      s.CommissionAmount,
			ServiceFeeAmount:      s.ServiceFeeAmount,
			TotalPayableAmount:    s.TotalPayableAmount,
			BuyerFundedBaseAmount: s.BuyerFundedBaseAmount,
			// Canonical refund total projected from the refunds domain
			// (gateway-succeeded refunds); orders.refunded_amount is purged.
			RefundedAmount:    s.RefundedAmount,
			MediaThumbnailURL: ordermedia.Thumbnail(ordermedia.Decode(s.MediaSnapshot)),
			ShippingSetup:     shippingSetup,
			AutoReleaseAt:     s.AutoReleaseAt,
			CreatedAt:         s.CreatedAt,
			UpdatedAt:         s.UpdatedAt,
		}

		bi := buyerInfoByID[s.BuyerID]
		si := sellerInfoByID[s.SellerID]
		buyerUsername := bi.Username
		// SellerFarmName comes from the frozen order snapshot, never from
		// live seller_profiles.store_name (si.FarmName).
		sellerUsername := si.Username
		// Avatar URLs are browser-ready by contract: storage keys are
		// resolved through mediaresolve, resolution failures omit the field
		// (never leak a raw key). Personal avatar only; store image is a
		// separate concept and never substitutes here.
		buyerAvatar := resolveAvatarStrict(bi.AvatarURL)
		sellerAvatar := resolveAvatarStrict(si.AvatarURL)
		storeName := storeSnapshots[s.ID]

		if buyerUsername != "" {
			orders[i].BuyerUsername = &buyerUsername
		}
		if buyerAvatar != nil {
			orders[i].BuyerAvatar = buyerAvatar
		}
		if sellerUsername != "" {
			orders[i].SellerUsername = &sellerUsername
		}
		if sellerAvatar != nil {
			orders[i].SellerAvatar = sellerAvatar
		}
		if storeName != "" {
			orders[i].SellerFarmName = &storeName
		}
	}

	return &AdminOrderListResponse{
		Orders:       orders,
		Total:        total,
		hydrationErr: adminHydrationErr,
	}, nil
}

// ============================================================================
// WRITE MODEL COUNT HELPERS (Option B safety comparisons)
// Used exclusively to detect projection lag: if projCount < writeModelCount
// the write model is used instead of the projection for the current request.
// Count queries are cursor-independent (no pagination) so they reflect the
// true total for the user/filter combination.
// ============================================================================

// countByBuyerFromWriteModel returns the total number of orders in the write
// model for the given buyer, optionally filtered by status.
func (s *OrderQueryService) countByBuyerFromWriteModel(
	ctx context.Context,
	tx db.Tx,
	buyerID uuid.UUID,
	status *string,
) (int64, error) {
	query := "SELECT COUNT(*) FROM orders WHERE buyer_id = $1"
	args := []interface{}{buyerID}
	if status != nil {
		query += " AND status::text = $2"
		args = append(args, *status)
	}
	var count int64
	if err := tx.QueryRow(ctx, query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("count orders by buyer (write model) failed: %w", err)
	}
	return count, nil
}

// countBySellerFromWriteModel returns the total number of orders in the write
// model for the given seller, optionally filtered by status.
func (s *OrderQueryService) countBySellerFromWriteModel(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	status *string,
) (int64, error) {
	query := "SELECT COUNT(*) FROM orders WHERE seller_id = $1"
	args := []interface{}{sellerID}
	if status != nil {
		query += " AND status::text = $2"
		args = append(args, *status)
	}
	var count int64
	if err := tx.QueryRow(ctx, query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("count orders by seller (write model) failed: %w", err)
	}
	return count, nil
}

// countOrdersFromWriteModel returns the total number of orders in the write
// model matching the given admin filters. Used for admin Option-B comparison.
func (s *OrderQueryService) countOrdersFromWriteModel(
	ctx context.Context,
	tx db.Tx,
	filters projection.OrderListFilters,
) (int64, error) {
	where := " WHERE 1=1"
	args := []interface{}{}
	argIdx := 1

	if filters.Status != nil {
		where += fmt.Sprintf(" AND status::text = $%d", argIdx)
		args = append(args, *filters.Status)
		argIdx++
	}
	if filters.SourceType != nil {
		where += fmt.Sprintf(" AND source_type::text = $%d", argIdx)
		args = append(args, *filters.SourceType)
		argIdx++
	}
	if filters.DateFrom != nil {
		where += fmt.Sprintf(" AND created_at >= $%d", argIdx)
		args = append(args, *filters.DateFrom)
		argIdx++
	}
	if filters.DateTo != nil {
		where += fmt.Sprintf(" AND created_at <= $%d", argIdx)
		args = append(args, *filters.DateTo)
		_ = argIdx // suppress unused increment warning
	}

	var count int64
	if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM orders"+where, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("count orders (write model admin) failed: %w", err)
	}
	return count, nil
}

// ============================================================================
// WRITE MODEL FALLBACK
// Used when projection worker is off (PROJECTION_WORKER=false) or the
// order_summaries table has not yet been populated for newly-created orders.
// All three methods return data shaped as []*projection.OrderSummary so they
// flow through the same convertToListItem / admin-conversion path.
// Problem-case state lives in resolution_cases, not in order list rows.
// exist in the orders write table and will be nil in returned structs.
// ============================================================================

// listByBuyerFromWriteModel lists orders for a buyer directly from the orders table.
func (s *OrderQueryService) listByBuyerFromWriteModel(
	ctx context.Context,
	tx db.Tx,
	buyerID uuid.UUID,
	status *string,
	limit int,
	cursor int64,
) ([]*projection.OrderSummary, error) {
	query := `
		SELECT id, buyer_id, seller_id, source_type::text, source_id,
		       status::text,
	       subtotal, shipping_total, commission_amount, service_fee_amount, total_payable_amount,
	       buyer_funded_base_amount,
	       COALESCE(shipping_option_name, ''), COALESCE(shipping_transport_type, ''),
	       auto_release_at, created_at, updated_at,
	       order_number,
	       media_snapshot,
	       -- refunded_amount = canonical refund-domain total (gateway-succeeded
	       -- refunds only). The orders write table persists no refunded_amount
	       -- column, so the write-model list paths resolve it from the refunds
	       -- table -- the same authority the admin detail endpoint uses --
	       -- instead of leaving the field silently at its zero value.
	       -- COALESCE(refunded_product_amount, final_refund_amount) is the product
	       -- portion; refunded_shipping_amount is the shipping portion.
	       (SELECT COALESCE(SUM(COALESCE(rf.refunded_product_amount, rf.final_refund_amount)
	                            + COALESCE(rf.refunded_shipping_amount, 0)), 0)
	          FROM refunds rf
	         WHERE rf.order_id = orders.id
	           AND rf.gateway_status = 'succeeded') AS refunded_amount
	FROM orders
	WHERE buyer_id = $1`
	args := []interface{}{buyerID}
	argIdx := 2

	if cursor > 0 {
		query += fmt.Sprintf(" AND created_at < $%d", argIdx)
		args = append(args, time.Unix(cursor, 0).UTC())
		argIdx++
	}
	if status != nil {
		query += fmt.Sprintf(" AND status::text = $%d", argIdx)
		args = append(args, *status)
		argIdx++
	}
	query += fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d", argIdx)
	args = append(args, limit)

	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list orders by buyer (write model) failed: %w", err)
	}
	defer rows.Close()

	return scanWriteModelOrders(rows)
}

// listBySellerFromWriteModel lists orders for a seller directly from the orders table.
func (s *OrderQueryService) listBySellerFromWriteModel(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	status *string,
	limit int,
	cursor int64,
) ([]*projection.OrderSummary, error) {
	query := `
		SELECT id, buyer_id, seller_id, source_type::text, source_id,
		       status::text,
	       subtotal, shipping_total, commission_amount, service_fee_amount, total_payable_amount,
	       buyer_funded_base_amount,
	       COALESCE(shipping_option_name, ''), COALESCE(shipping_transport_type, ''),
	       auto_release_at, created_at, updated_at,
	       order_number,
	       media_snapshot,
	       -- refunded_amount = canonical refund-domain total (gateway-succeeded
	       -- refunds only). The orders write table persists no refunded_amount
	       -- column, so the write-model list paths resolve it from the refunds
	       -- table -- the same authority the admin detail endpoint uses --
	       -- instead of leaving the field silently at its zero value.
	       -- COALESCE(refunded_product_amount, final_refund_amount) is the product
	       -- portion; refunded_shipping_amount is the shipping portion.
	       (SELECT COALESCE(SUM(COALESCE(rf.refunded_product_amount, rf.final_refund_amount)
	                            + COALESCE(rf.refunded_shipping_amount, 0)), 0)
	          FROM refunds rf
	         WHERE rf.order_id = orders.id
	           AND rf.gateway_status = 'succeeded') AS refunded_amount
	FROM orders
	WHERE seller_id = $1`
	args := []interface{}{sellerID}
	argIdx := 2

	if cursor > 0 {
		query += fmt.Sprintf(" AND created_at < $%d", argIdx)
		args = append(args, time.Unix(cursor, 0).UTC())
		argIdx++
	}
	if status != nil {
		query += fmt.Sprintf(" AND status::text = $%d", argIdx)
		args = append(args, *status)
		argIdx++
	}
	query += fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d", argIdx)
	args = append(args, limit)

	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list orders by seller (write model) failed: %w", err)
	}
	defer rows.Close()

	return scanWriteModelOrders(rows)
}

// paymentHydration holds the payment ID and status for a single order.
type paymentHydration struct {
	ID     uuid.UUID
	Status string
}

// batchFetchPaymentStatuses returns the active/latest payment ID and status for each
// order ID in a single query (no N+1).
// Priority: settlement(1) > capture(2) > pending(3) > others(4).
// Orders without a payment record are absent from the returned map.
func (s *OrderQueryService) batchFetchPaymentStatuses(
	ctx context.Context,
	tx db.Tx,
	orderIDs []uuid.UUID,
) (map[uuid.UUID]paymentHydration, error) {
	if len(orderIDs) == 0 {
		return nil, nil
	}
	result := make(map[uuid.UUID]paymentHydration, len(orderIDs))
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT ON (reference_id) reference_id, id, status::text
		FROM payments
		WHERE reference_type = 'order'
		  AND reference_id = ANY($1::uuid[])
		ORDER BY reference_id,
		  CASE status::text
		    WHEN 'settlement' THEN 1
		    WHEN 'capture'    THEN 2
		    WHEN 'pending'    THEN 3
		    ELSE 4
		  END ASC
	`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("batch fetch payment statuses: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var orderID uuid.UUID
		var ph paymentHydration
		if err := rows.Scan(&orderID, &ph.ID, &ph.Status); err != nil {
			return nil, fmt.Errorf("scan payment status: %w", err)
		}
		result[orderID] = ph
	}
	return result, rows.Err()
}

// batchFetchStoreSnapshots returns the frozen seller store name for each
// order ID in a single query (no N+1). The value comes from
// orders.seller_store_name_snapshot — the name frozen at order creation —
// never from live seller_profiles.store_name. Orders absent from the
// returned map have no snapshot (should not happen for post-000141 orders);
// consumers render empty rather than substituting live data.
func (s *OrderQueryService) batchFetchStoreSnapshots(
	ctx context.Context,
	tx db.Tx,
	orderIDs []uuid.UUID,
) (map[uuid.UUID]string, error) {
	if len(orderIDs) == 0 {
		return nil, nil
	}
	result := make(map[uuid.UUID]string, len(orderIDs))
	rows, err := tx.Query(ctx, `
		SELECT id, seller_store_name_snapshot
		FROM orders
		WHERE id = ANY($1::uuid[])
	`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("batch fetch store snapshots: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var orderID uuid.UUID
		var storeName string
		if err := rows.Scan(&orderID, &storeName); err != nil {
			return nil, fmt.Errorf("scan store snapshot: %w", err)
		}
		result[orderID] = storeName
	}
	return result, rows.Err()
}

// listAllFromWriteModel lists all orders (admin) directly from the orders table.
// search is optional: when provided, filters by order_number (exact) OR order UUID
// prefix (case-insensitive). Pass nil to skip search filtering.
func (s *OrderQueryService) listAllFromWriteModel(
	ctx context.Context,
	tx db.Tx,
	filters projection.OrderListFilters,
	search *string,
) ([]*projection.OrderSummary, int64, error) {
	if filters.Page < 1 {
		filters.Page = 1
	}
	if filters.PageSize < 1 || filters.PageSize > 100 {
		filters.PageSize = 20
	}

	where := " WHERE 1=1"
	args := []interface{}{}
	argIdx := 1

	if filters.Status != nil {
		where += fmt.Sprintf(" AND status::text = $%d", argIdx)
		args = append(args, *filters.Status)
		argIdx++
	}
	if filters.SourceType != nil {
		where += fmt.Sprintf(" AND source_type::text = $%d", argIdx)
		args = append(args, *filters.SourceType)
		argIdx++
	}
	if filters.DateFrom != nil {
		where += fmt.Sprintf(" AND created_at >= $%d", argIdx)
		args = append(args, *filters.DateFrom)
		argIdx++
	}
	if filters.DateTo != nil {
		where += fmt.Sprintf(" AND created_at <= $%d", argIdx)
		args = append(args, *filters.DateTo)
		argIdx++
	}
	if search != nil && *search != "" {
		// Match exact order_number OR UUID prefix (id::text ILIKE 'term%').
		where += fmt.Sprintf(" AND (order_number = $%d OR id::text ILIKE $%d)", argIdx, argIdx+1)
		args = append(args, *search, *search+"%")
		argIdx += 2
	}

	var total int64
	if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM orders"+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count orders (write model) failed: %w", err)
	}
	if total == 0 {
		return nil, 0, nil
	}

	offset := (filters.Page - 1) * filters.PageSize
	dataArgs := append(args, filters.PageSize, offset)
	dataQuery := `
		SELECT id, buyer_id, seller_id, source_type::text, source_id,
		       status::text,	       subtotal, shipping_total, commission_amount, service_fee_amount, total_payable_amount,
	       buyer_funded_base_amount,
	       COALESCE(shipping_option_name, ''), COALESCE(shipping_transport_type, ''),
	       auto_release_at, created_at, updated_at,
	       order_number,
	       media_snapshot,
	       -- refunded_amount = canonical refund-domain total (gateway-succeeded
	       -- refunds only). The orders write table persists no refunded_amount
	       -- column, so the write-model list paths resolve it from the refunds
	       -- table -- the same authority the admin detail endpoint uses --
	       -- instead of leaving the field silently at its zero value.
	       -- COALESCE(refunded_product_amount, final_refund_amount) is the product
	       -- portion; refunded_shipping_amount is the shipping portion.
	       (SELECT COALESCE(SUM(COALESCE(rf.refunded_product_amount, rf.final_refund_amount)
	                            + COALESCE(rf.refunded_shipping_amount, 0)), 0)
	          FROM refunds rf
	         WHERE rf.order_id = orders.id
	           AND rf.gateway_status = 'succeeded') AS refunded_amount
		FROM orders` + where +
		fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d OFFSET $%d", argIdx, argIdx+1)

	rows, err := tx.Query(ctx, dataQuery, dataArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list orders (write model) failed: %w", err)
	}
	defer rows.Close()

	summaries, err := scanWriteModelOrders(rows)
	if err != nil {
		return nil, 0, err
	}
	return summaries, total, nil
}

// scanWriteModelOrders scans rows from the orders table into []*projection.OrderSummary.
// The SELECT list must be exactly (20 columns):
func scanWriteModelOrders(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]*projection.OrderSummary, error) {
	var summaries []*projection.OrderSummary
	for rows.Next() {
		var s projection.OrderSummary
		var sourceID uuid.UUID
		if err := rows.Scan(
			&s.ID, &s.BuyerID, &s.SellerID, &s.SourceType, &sourceID,
			&s.Status,
			&s.Subtotal, &s.ShippingTotal, &s.CommissionAmount, &s.ServiceFeeAmount, &s.TotalPayableAmount,
			&s.BuyerFundedBaseAmount,
			&s.ShippingSetupName, &s.ShippingTransportType,
			&s.AutoReleaseAt, &s.CreatedAt, &s.UpdatedAt,
			&s.OrderNumber,
			&s.MediaSnapshot,
			&s.RefundedAmount,
		); err != nil {
			return nil, fmt.Errorf("scan order (write model) failed: %w", err)
		}
		s.SourceID = &sourceID
		summaries = append(summaries, &s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate orders (write model) failed: %w", err)
	}
	return summaries, nil
}
