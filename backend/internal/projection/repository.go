// Package projection provides read model maintenance via CQRS-style projections.
// This layer consumes outbox events and updates denormalized read tables.
//
// DESIGN PRINCIPLES:
// - No business validation (handled by domain)
// - No state transitions (handled by domain)
// - No financial recalculation (handled by domain)
// - Pure projection: copies data from write model to read model
//
// IDEMPOTENCY:
// - Single source of truth: projection_tracker table
// - Replaying same event yields same result (overwrite-based)
// - 1 row per entity: projection is last-known-state only
package projection

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

//go:generate go run github.com/matryer/moq -out repository_mock.go . Repository

// Repository handles read model updates via upsert operations.
// All upserts are overwrite-based: last write wins.
type Repository struct {
	db *db.DB
}

// NewRepository creates a new projection repository.
func NewRepository(database *db.DB) *Repository {
	return &Repository{
		db: database,
	}
}

// ============================================================================
// ORDER SUMMARY PROJECTION
// ============================================================================

// OrderSummary represents an order in the read model.
// This is a denormalized view optimized for queries.
// 1 row per order_id. Overwritten on each order event.
type OrderSummary struct {
	// Identification (PRIMARY KEY)
	ID uuid.UUID

	// OrderNumber is the human-readable order identifier (e.g., ORD-20260528-AB12CD34).
	// Populated from the orders write model; not stored in order_summaries.
	OrderNumber *string

	// Participants
	BuyerID  uuid.UUID
	SellerID uuid.UUID
	SourceID *uuid.UUID // Can be for_sale_id or auction_id

	// Type and status
	SourceType string // for_sale, auction
	Status     string

	// Pricing snapshot (in smallest currency unit)
	// Note: Financial truth is in Ledger service, these are for display only
	Subtotal           int64
	ShippingTotal      int64
	CommissionAmount   int64
	ServiceFeeAmount   int64
	TotalPayableAmount int64

	// Canonical order financial base — stored for display and projection queries.
	// Value = buyer_funded_base_amount = PD+S from orders table; NOT escrow_amount.
	BuyerFundedBaseAmount int64
	// RefundedAmount = canonical refund-domain total for the order (sum of
	// gateway-succeeded refund product + shipping portions). The projection worker
	// derives it from `refunds`; orders.refunded_amount was never written and is
	// purged, so this value MUST NOT be sourced from the orders write table.
	RefundedAmount int64
	// MediaSnapshot is the order's immutable product-media snapshot copied
	// verbatim from orders.media_snapshot. Stable storage references only;
	// read surfaces resolve URLs through the canonical media authority.
	MediaSnapshot []byte

	// Shipping snapshot
	ShippingSetupName     string
	ShippingTransportType string

	// Timestamps
	AutoReleaseAt *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// mediaSnapshotArg keeps the jsonb argument shape stable: an absent snapshot is
// written as an empty array, never SQL NULL.
func mediaSnapshotArg(raw []byte) []byte {
	if len(raw) == 0 {
		return []byte("[]")
	}
	return raw
}

// UpsertOrderSummary creates or updates an order summary.
// Overwrite-based: ON CONFLICT (id) updates ALL columns.
// This ensures projection is always the last-known-state.
func (r *Repository) UpsertOrderSummary(
	ctx context.Context,
	tx db.Tx,
	summary *OrderSummary,
) error {
	query := `
		INSERT INTO order_summaries (
			id, buyer_id, seller_id, source_type, source_id,
			status,
			subtotal, shipping_total, commission_amount,
			service_fee_amount, total_payable_amount,
			buyer_funded_base_amount, refunded_amount, media_snapshot,
			shipping_option_name, shipping_transport_type,
			auto_release_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5,
		          $6,
		          $7, $8, $9, $10, $11,
		          $12, $13, $14,
		          $15, $16,
		          $17, $18, $19)
		ON CONFLICT (id)
		DO UPDATE SET
			buyer_id = EXCLUDED.buyer_id,
			seller_id = EXCLUDED.seller_id,
			source_type = EXCLUDED.source_type,
			source_id = EXCLUDED.source_id,
			status = EXCLUDED.status,
			subtotal = EXCLUDED.subtotal,
			shipping_total = EXCLUDED.shipping_total,
			commission_amount = EXCLUDED.commission_amount,
			service_fee_amount = EXCLUDED.service_fee_amount,
			total_payable_amount = EXCLUDED.total_payable_amount,
			buyer_funded_base_amount = EXCLUDED.buyer_funded_base_amount,
			refunded_amount = EXCLUDED.refunded_amount,
			media_snapshot = EXCLUDED.media_snapshot,
			shipping_option_name = EXCLUDED.shipping_option_name,
			shipping_transport_type = EXCLUDED.shipping_transport_type,
			auto_release_at = EXCLUDED.auto_release_at,
			updated_at = EXCLUDED.updated_at
	`

	_, err := tx.Exec(ctx, query,
		summary.ID, summary.BuyerID, summary.SellerID, summary.SourceType, summary.SourceID,
		summary.Status,
		summary.Subtotal, summary.ShippingTotal, summary.CommissionAmount,
		summary.ServiceFeeAmount, summary.TotalPayableAmount,
		summary.BuyerFundedBaseAmount, summary.RefundedAmount, mediaSnapshotArg(summary.MediaSnapshot),
		summary.ShippingSetupName, summary.ShippingTransportType,
		summary.AutoReleaseAt, summary.CreatedAt, summary.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("upsert order summary failed: %w", err)
	}

	return nil
}

// GetOrderSummary retrieves an order summary by ID.
func (r *Repository) GetOrderSummary(
	ctx context.Context,
	orderID uuid.UUID,
) (*OrderSummary, error) {
	var summary OrderSummary

	query := `
		SELECT id, buyer_id, seller_id, source_type, source_id,
		       status,
		       subtotal, shipping_total, commission_amount, service_fee_amount, total_payable_amount,
		       buyer_funded_base_amount, refunded_amount, media_snapshot,
		       shipping_option_name, shipping_transport_type,
		       auto_release_at, created_at, updated_at
		FROM order_summaries
		WHERE id = $1
	`

	err := r.db.Pool().QueryRow(ctx, query, orderID).Scan(
		&summary.ID, &summary.BuyerID, &summary.SellerID, &summary.SourceType, &summary.SourceID,
		&summary.Status,
		&summary.Subtotal, &summary.ShippingTotal, &summary.CommissionAmount, &summary.ServiceFeeAmount, &summary.TotalPayableAmount,
		&summary.BuyerFundedBaseAmount, &summary.RefundedAmount, &summary.MediaSnapshot,
		&summary.ShippingSetupName, &summary.ShippingTransportType,
		&summary.AutoReleaseAt, &summary.CreatedAt, &summary.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("order summary not found: %s", orderID)
		}
		return nil, fmt.Errorf("get order summary failed: %w", err)
	}

	return &summary, nil
}

// ============================================================================
// PROJECTION TRACKER (SINGLE IDEMPOTENCY LAYER)
// ============================================================================

// MarkEventProcessed records that an outbox event has been processed.
// This is the ONLY idempotency guard for projections.
func (r *Repository) MarkEventProcessed(
	ctx context.Context,
	tx db.Tx,
	outboxEventID uuid.UUID,
	eventType string,
) error {
	query := `
		INSERT INTO projection_tracker (outbox_event_id, event_type, processed_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (outbox_event_id) DO NOTHING
	`

	_, err := tx.Exec(ctx, query, outboxEventID, eventType)
	if err != nil {
		return fmt.Errorf("mark event processed failed: %w", err)
	}

	return nil
}

// IsEventProcessed checks if an event has already been processed.
func (r *Repository) IsEventProcessed(
	ctx context.Context,
	tx db.Tx,
	outboxEventID uuid.UUID,
) (bool, error) {
	var exists bool

	query := `
		SELECT EXISTS (
			SELECT 1 FROM projection_tracker
			WHERE outbox_event_id = $1
		)
	`

	err := tx.QueryRow(ctx, query, outboxEventID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check event processed failed: %w", err)
	}

	return exists, nil
}

// ============================================================================
// QUERY HELPERS (for read-side)
// ============================================================================

// ListOrderSummariesByBuyer retrieves order summaries for a buyer with cursor-based pagination.
// cursor: Unix timestamp (int64) of created_at - returns orders created before this time
// limit: Maximum number of results (capped at 50)
func (r *Repository) ListOrderSummariesByBuyer(
	ctx context.Context,
	tx db.Tx,
	buyerID uuid.UUID,
	status *string,
	limit int,
	cursor int64,
) ([]*OrderSummary, error) {
	// Cap limit at 50
	if limit > 50 {
		limit = 50
	}
	if limit <= 0 {
		limit = 20
	}

	query := `
		SELECT id, buyer_id, seller_id, source_type, source_id,
		       status,
		       subtotal, shipping_total, commission_amount,
		       buyer_funded_base_amount, refunded_amount, media_snapshot,
		       shipping_option_name, shipping_transport_type,
		       auto_release_at, created_at, updated_at
		FROM order_summaries
		WHERE buyer_id = $1
	`

	args := []interface{}{buyerID}
	argIdx := 2

	// Add cursor filter if provided
	if cursor > 0 {
		cursorTime := time.Unix(cursor, 0).UTC()
		query += fmt.Sprintf(" AND created_at < $%d", argIdx)
		args = append(args, cursorTime)
		argIdx++
	}

	// Add optional status filter
	if status != nil {
		query += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, *status)
		argIdx++
	}

	query += fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d", argIdx)
	args = append(args, limit)

	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list order summaries by buyer failed: %w", err)
	}
	defer rows.Close()

	summaries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*OrderSummary, error) {
		var s OrderSummary
		err := row.Scan(
			&s.ID, &s.BuyerID, &s.SellerID, &s.SourceType, &s.SourceID,
			&s.Status,
			&s.Subtotal, &s.ShippingTotal, &s.CommissionAmount,
			&s.BuyerFundedBaseAmount, &s.RefundedAmount, &s.MediaSnapshot,
			&s.ShippingSetupName, &s.ShippingTransportType,
			&s.AutoReleaseAt, &s.CreatedAt, &s.UpdatedAt,
		)
		return &s, err
	})

	if err != nil {
		return nil, fmt.Errorf("scan order summaries failed: %w", err)
	}

	return summaries, nil
}

// ListOrderSummariesBySeller retrieves order summaries for a seller with cursor-based pagination.
// cursor: Unix timestamp (int64) of created_at - returns orders created before this time
// limit: Maximum number of results (capped at 50)
func (r *Repository) ListOrderSummariesBySeller(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	status *string,
	limit int,
	cursor int64,
) ([]*OrderSummary, error) {
	// Cap limit at 50
	if limit > 50 {
		limit = 50
	}
	if limit <= 0 {
		limit = 20
	}

	query := `
		SELECT id, buyer_id, seller_id, source_type, source_id,
		       status,
		       subtotal, shipping_total, commission_amount,
		       buyer_funded_base_amount, refunded_amount, media_snapshot,
		       shipping_option_name, shipping_transport_type,
		       auto_release_at, created_at, updated_at
		FROM order_summaries
		WHERE seller_id = $1
	`

	args := []interface{}{sellerID}
	argIdx := 2

	// Add cursor filter if provided
	if cursor > 0 {
		cursorTime := time.Unix(cursor, 0).UTC()
		query += fmt.Sprintf(" AND created_at < $%d", argIdx)
		args = append(args, cursorTime)
		argIdx++
	}

	// Add optional status filter
	if status != nil {
		query += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, *status)
		argIdx++
	}

	query += fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d", argIdx)
	args = append(args, limit)

	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list order summaries by seller failed: %w", err)
	}
	defer rows.Close()

	summaries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*OrderSummary, error) {
		var s OrderSummary
		err := row.Scan(
			&s.ID, &s.BuyerID, &s.SellerID, &s.SourceType, &s.SourceID,
			&s.Status,
			&s.Subtotal, &s.ShippingTotal, &s.CommissionAmount,
			&s.BuyerFundedBaseAmount, &s.RefundedAmount, &s.MediaSnapshot,
			&s.ShippingSetupName, &s.ShippingTransportType,
			&s.AutoReleaseAt, &s.CreatedAt, &s.UpdatedAt,
		)
		return &s, err
	})

	if err != nil {
		return nil, fmt.Errorf("scan order summaries failed: %w", err)
	}

	return summaries, nil
}

// CountOrderSummariesByBuyer returns the total number of order summaries for a
// buyer, optionally filtered by status. Used by OrderQueryService for
// Option-B count-comparison fallback: if this count < write-model count the
// projection is considered incomplete and the write model is used instead.
func (r *Repository) CountOrderSummariesByBuyer(
	ctx context.Context,
	tx db.Tx,
	buyerID uuid.UUID,
	status *string,
) (int64, error) {
	query := "SELECT COUNT(*) FROM order_summaries WHERE buyer_id = $1"
	args := []interface{}{buyerID}
	if status != nil {
		query += " AND status = $2"
		args = append(args, *status)
	}
	var count int64
	if err := tx.QueryRow(ctx, query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("count order summaries by buyer failed: %w", err)
	}
	return count, nil
}

// CountOrderSummariesBySeller returns the total number of order summaries for a
// seller, optionally filtered by status. Used for the same Option-B safety
// fallback as CountOrderSummariesByBuyer.
func (r *Repository) CountOrderSummariesBySeller(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	status *string,
) (int64, error) {
	query := "SELECT COUNT(*) FROM order_summaries WHERE seller_id = $1"
	args := []interface{}{sellerID}
	if status != nil {
		query += " AND status = $2"
		args = append(args, *status)
	}
	var count int64
	if err := tx.QueryRow(ctx, query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("count order summaries by seller failed: %w", err)
	}
	return count, nil
}

// ============================================================================
// ADMIN ORDER QUERIES
// ============================================================================

// OrderListFilters contains filters for admin order listing.
type OrderListFilters struct {
	Status     *string
	SourceType *string
	DateFrom   *time.Time
	DateTo     *time.Time
	Page       int
	PageSize   int
}

// ListOrderSummariesForAdmin retrieves all order summaries for admin with filtering and pagination.
// This is a read-only admin endpoint that returns ALL orders (not scoped to a user).
func (r *Repository) ListOrderSummariesForAdmin(
	ctx context.Context,
	tx db.Tx,
	filters OrderListFilters,
) ([]*OrderSummary, int64, error) {
	// Validate pagination
	if filters.Page < 1 {
		filters.Page = 1
	}
	if filters.PageSize < 1 || filters.PageSize > 100 {
		filters.PageSize = 20
	}

	// Build base query
	baseQuery := `
		FROM order_summaries
		WHERE 1=1
	`

	args := []interface{}{}
	argIdx := 1

	// Add status filter
	if filters.Status != nil {
		baseQuery += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, *filters.Status)
		argIdx++
	}

	// Add source_type filter
	if filters.SourceType != nil {
		baseQuery += fmt.Sprintf(" AND source_type = $%d", argIdx)
		args = append(args, *filters.SourceType)
		argIdx++
	}

	// Add date range filters
	if filters.DateFrom != nil {
		baseQuery += fmt.Sprintf(" AND created_at >= $%d", argIdx)
		args = append(args, *filters.DateFrom)
		argIdx++
	}

	if filters.DateTo != nil {
		baseQuery += fmt.Sprintf(" AND created_at <= $%d", argIdx)
		args = append(args, *filters.DateTo)
		argIdx++
	}

	// Get total count
	countQuery := "SELECT COUNT(*) " + baseQuery
	var total int64
	err := tx.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count orders failed: %w", err)
	}

	// Get paginated results
	offset := (filters.Page - 1) * filters.PageSize
	dataQuery := `
		SELECT id, buyer_id, seller_id, source_type, source_id,
		       status,
		       subtotal, shipping_total, commission_amount,
		       buyer_funded_base_amount, refunded_amount, media_snapshot,
		       shipping_option_name, shipping_transport_type,
		       auto_release_at, created_at, updated_at
		` + baseQuery + `
		ORDER BY created_at DESC
		LIMIT $` + fmt.Sprintf("%d", argIdx) + ` OFFSET $` + fmt.Sprintf("%d", argIdx+1)

	args = append(args, filters.PageSize, offset)

	rows, err := tx.Query(ctx, dataQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list orders failed: %w", err)
	}
	defer rows.Close()

	summaries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*OrderSummary, error) {
		var s OrderSummary
		err := row.Scan(
			&s.ID, &s.BuyerID, &s.SellerID, &s.SourceType, &s.SourceID,
			&s.Status,
			&s.Subtotal, &s.ShippingTotal, &s.CommissionAmount,
			&s.BuyerFundedBaseAmount, &s.RefundedAmount, &s.MediaSnapshot,
			&s.ShippingSetupName, &s.ShippingTransportType,
			&s.AutoReleaseAt, &s.CreatedAt, &s.UpdatedAt,
		)
		return &s, err
	})

	if err != nil {
		return nil, 0, fmt.Errorf("scan orders failed: %w", err)
	}

	return summaries, total, nil
}
