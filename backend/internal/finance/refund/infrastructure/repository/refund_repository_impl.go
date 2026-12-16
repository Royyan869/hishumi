// Package repository provides the PostgreSQL implementation of the refund repository.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/hishumi/backend/internal/finance/refund/entity"
	refundRepo "github.com/hishumi/backend/internal/finance/refund/repository"
	"github.com/hishumi/backend/pkg/db"
)

// RefundRepositoryImpl implements the refund repository using PostgreSQL.
type RefundRepositoryImpl struct{}

// NewRefundRepository creates a new RefundRepositoryImpl.
func NewRefundRepository() refundRepo.RefundRepository {
	return &RefundRepositoryImpl{}
}

// Create inserts a new refund within a transaction under the
// one-refund-per-order rule (ux_refunds_one_per_order).
//
// Includes the additive gateway-pipeline columns. For freshly created refunds
// those default to ('unsubmitted', 0, NULL, NULL, NULL, NULL).
//
// INSERT ... ON CONFLICT (order_id) DO NOTHING never raises 23505, so the
// caller's transaction stays healthy on a race. On conflict the winning row
// is re-selected in the same transaction: a same-decision replay returns
// (false, winner, nil); a different second decision returns
// (false, nil, *refundRepo.RefundDecisionConflictError).
//
// Decision identity is (reason, requested_amount, buyer_id, seller_id):
// money + parties + cause fully determine the decision. Gateway/status
// fields evolve after creation and are not part of the identity.
func (r *RefundRepositoryImpl) Create(
	ctx context.Context,
	tx db.Tx,
	refund *entity.Refund,
) (bool, *entity.Refund, error) {
	gatewayStatus := refund.GatewayStatus
	if gatewayStatus == "" {
		gatewayStatus = entity.GatewayRefundUnsubmitted
	}
	var insertedID uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO refunds (
			id, order_id, buyer_id, seller_id,
			reason, description, status,
			requested_amount,
			seller_approved_percent, seller_approved_amount, seller_notes, seller_reviewed_at,
			admin_approved_percent, admin_approved_amount, admin_notes, reviewed_by, admin_reviewed_at,
			final_refund_amount,
			refunded_product_amount, refunded_shipping_amount,
			opened_at, approved_at, rejected_at, refunded_at,
			created_at, updated_at,
			gateway_refund_id, gateway_status, gateway_attempts, last_gateway_error,
			gateway_idempotency_key, gateway_requested_at, gateway_acknowledged_at
		)
		VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20,
			$21, $22, $23, $24, $25, $26, $27, $28, $29, $30, $31, $32, $33
		)
		ON CONFLICT (order_id) DO NOTHING
		RETURNING id
	`,
		refund.ID,
		refund.OrderID,
		refund.BuyerID,
		refund.SellerID,
		string(refund.Reason),
		refund.Description,
		string(refund.Status),
		refund.RequestedAmount,
		refund.SellerApprovedPercent,
		refund.SellerApprovedAmount,
		refund.SellerNotes,
		refund.SellerReviewedAt,
		refund.AdminApprovedPercent,
		refund.AdminApprovedAmount,
		refund.AdminNotes,
		// Canonical attribution: uuid.Nil persists as SQL NULL. An automatic
		// system refund has no human reviewer and MUST store reviewed_by = NULL;
		// only a genuine human decision carries a real users.id.
		nullableUUID(refund.ReviewedBy),
		refund.AdminReviewedAt,
		refund.FinalRefundAmount,
		refund.RefundedProductAmount,
		refund.RefundedShippingAmount,
		refund.OpenedAt,
		refund.ApprovedAt,
		refund.RejectedAt,
		refund.RefundedAt,
		refund.CreatedAt,
		refund.UpdatedAt,
		refund.GatewayRefundID,
		string(gatewayStatus),
		refund.GatewayAttempts,
		refund.LastGatewayError,
		refund.GatewayIdempotencyKey,
		refund.GatewayRequestedAt,
		refund.GatewayAcknowledgedAt,
	).Scan(&insertedID)

	if err != nil {
		// ON CONFLICT DO NOTHING yields zero rows on a lost race: pgx
		// surfaces that as ErrNoRows and the transaction stays healthy.
		if !errors.Is(err, pgx.ErrNoRows) {
			return false, nil, fmt.Errorf("create refund failed: %w", err)
		}
		winner, werr := r.GetByOrderID(ctx, tx, refund.OrderID)
		if werr != nil {
			return false, nil, fmt.Errorf("create refund lost race, winner re-select failed: %w", werr)
		}
		if winner == nil {
			return false, nil, fmt.Errorf("create refund lost race but no winner row for order %s", refund.OrderID.String())
		}
		if !sameRefundDecision(winner, refund) {
			return false, nil, &refundRepo.RefundDecisionConflictError{
				OrderID:  refund.OrderID,
				WinnerID: winner.ID,
			}
		}
		return false, winner, nil
	}
	if insertedID != refund.ID {
		return false, nil, fmt.Errorf("create refund returned unexpected id: %s", insertedID.String())
	}

	return true, refund, nil
}

// sameRefundDecision reports whether attempt replays winner's decision.
// Identity is money + parties + cause; gateway lifecycle fields evolve after
// creation and description/evidence are attachments, not identity.
func sameRefundDecision(winner *entity.Refund, attempt *entity.Refund) bool {
	return winner.Reason == attempt.Reason &&
		winner.RequestedAmount == attempt.RequestedAmount &&
		winner.BuyerID == attempt.BuyerID &&
		winner.SellerID == attempt.SellerID
}

// refundFullColumns is the canonical SELECT column list including the
// gateway pipeline columns added in migration 000129. Used by single-row
// fetchers (GetByID, GetByOrderID, GetForUpdate, GetByGateway*).
const refundFullColumns = `
	id, order_id, buyer_id, seller_id, reason, description, status,
	requested_amount,
	seller_approved_percent, seller_approved_amount, seller_notes, seller_reviewed_at,
	admin_approved_percent, admin_approved_amount, admin_notes, reviewed_by, admin_reviewed_at,
	final_refund_amount,
	refunded_product_amount, refunded_shipping_amount,
	opened_at, approved_at, rejected_at, refunded_at,
	created_at, updated_at,
	gateway_refund_id, gateway_status, gateway_attempts, last_gateway_error,
	gateway_idempotency_key, gateway_requested_at, gateway_acknowledged_at
`

// scanRefund reads a single refund row using the refundFullColumns layout.
// It does not load evidence URLs — that requires a separate query.
func scanRefund(row interface {
	Scan(dest ...any) error
}) (*entity.Refund, error) {
	var (
		id, orderID, buyerID, sellerID uuid.UUID
		reason, status                 string
		description                    sql.NullString
		requestedAmount                int64
		sellerApprovedPercent          sql.NullInt64
		sellerApprovedAmount           sql.NullInt64
		sellerNotes                    sql.NullString
		sellerReviewedAt               sql.NullTime
		adminApprovedPercent           sql.NullInt64
		adminApprovedAmount            sql.NullInt64
		adminNotes                     sql.NullString
		reviewedBy                     sql.NullString
		adminReviewedAt                sql.NullTime
		finalRefundAmount              sql.NullInt64
		refundedProductAmount          sql.NullInt64
		refundedShippingAmount         sql.NullInt64
		openedAt, approvedAt           sql.NullTime
		rejectedAt, refundedAt         sql.NullTime
		createdAt, updatedAt           time.Time
		gatewayRefundID                sql.NullString
		gatewayStatus                  string
		gatewayAttempts                int
		lastGatewayError               sql.NullString
		gatewayIdempotencyKey          sql.NullString
		gatewayRequestedAt             sql.NullTime
		gatewayAcknowledgedAt          sql.NullTime
	)
	err := row.Scan(
		&id, &orderID, &buyerID, &sellerID, &reason, &description, &status,
		&requestedAmount,
		&sellerApprovedPercent, &sellerApprovedAmount, &sellerNotes, &sellerReviewedAt,
		&adminApprovedPercent, &adminApprovedAmount, &adminNotes, &reviewedBy, &adminReviewedAt,
		&finalRefundAmount,
		&refundedProductAmount, &refundedShippingAmount,
		&openedAt, &approvedAt, &rejectedAt, &refundedAt,
		&createdAt, &updatedAt,
		&gatewayRefundID, &gatewayStatus, &gatewayAttempts, &lastGatewayError,
		&gatewayIdempotencyKey, &gatewayRequestedAt, &gatewayAcknowledgedAt,
	)
	if err != nil {
		return nil, err
	}
	var reviewedByID uuid.UUID
	if reviewedByIDPtr := db.ToUUIDPtr(reviewedBy); reviewedByIDPtr != nil {
		reviewedByID = *reviewedByIDPtr
	}
	return &entity.Refund{
		ID:                     id,
		OrderID:                orderID,
		BuyerID:                buyerID,
		SellerID:               sellerID,
		Reason:                 entity.RefundReason(reason),
		Description:            db.ToStringPtr(description),
		Status:                 entity.RefundStatus(status),
		RequestedAmount:        requestedAmount,
		SellerApprovedPercent:  db.ToIntPtr(sellerApprovedPercent),
		SellerApprovedAmount:   db.ToInt64Ptr(sellerApprovedAmount),
		SellerNotes:            db.ToStringPtr(sellerNotes),
		SellerReviewedAt:       db.ToTimePtr(sellerReviewedAt),
		AdminApprovedPercent:   db.ToIntPtr(adminApprovedPercent),
		AdminApprovedAmount:    db.ToInt64Ptr(adminApprovedAmount),
		AdminNotes:             db.ToStringPtr(adminNotes),
		ReviewedBy:             reviewedByID,
		AdminReviewedAt:        db.ToTimePtr(adminReviewedAt),
		FinalRefundAmount:      db.ToInt64Ptr(finalRefundAmount),
		RefundedProductAmount:  db.ToInt64Ptr(refundedProductAmount),
		RefundedShippingAmount: db.ToInt64Ptr(refundedShippingAmount),
		OpenedAt:               *db.ToTimePtr(openedAt),
		ApprovedAt:             db.ToTimePtr(approvedAt),
		RejectedAt:             db.ToTimePtr(rejectedAt),
		RefundedAt:             db.ToTimePtr(refundedAt),
		CreatedAt:              createdAt,
		UpdatedAt:              updatedAt,
		GatewayRefundID:        db.ToStringPtr(gatewayRefundID),
		GatewayStatus:          entity.GatewayRefundStatus(gatewayStatus),
		GatewayAttempts:        gatewayAttempts,
		LastGatewayError:       db.ToStringPtr(lastGatewayError),
		GatewayIdempotencyKey:  db.ToStringPtr(gatewayIdempotencyKey),
		GatewayRequestedAt:     db.ToTimePtr(gatewayRequestedAt),
		GatewayAcknowledgedAt:  db.ToTimePtr(gatewayAcknowledgedAt),
	}, nil
}

// GetByID retrieves a refund by ID without locking.
func (r *RefundRepositoryImpl) GetByID(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
) (*entity.Refund, error) {
	row := tx.QueryRow(ctx, `SELECT `+refundFullColumns+` FROM refunds WHERE id = $1`, id)
	refund, err := scanRefund(row)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("get refund by id failed: %w", err)
	}
	evidenceURLs, err := r.ListEvidence(ctx, tx, id)
	if err != nil {
		return nil, fmt.Errorf("get refund evidence failed: %w", err)
	}
	refund.EvidenceURLs = evidenceURLs
	return refund, nil
}

// GetByOrderID retrieves a refund by order ID without locking.
func (r *RefundRepositoryImpl) GetByOrderID(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) (*entity.Refund, error) {
	row := tx.QueryRow(ctx, `SELECT `+refundFullColumns+` FROM refunds WHERE order_id = $1 ORDER BY created_at DESC LIMIT 1`, orderID)
	refund, err := scanRefund(row)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("get refund by order_id failed: %w", err)
	}
	evidenceURLs, err := r.ListEvidence(ctx, tx, refund.ID)
	if err != nil {
		return nil, fmt.Errorf("get refund evidence failed: %w", err)
	}
	refund.EvidenceURLs = evidenceURLs
	return refund, nil
}

// GetByGatewayIdempotencyKey looks up a refund by the idempotency key used
// when calling the gateway. Returns nil if not found.
func (r *RefundRepositoryImpl) GetByGatewayIdempotencyKey(
	ctx context.Context,
	tx db.Tx,
	key string,
) (*entity.Refund, error) {
	row := tx.QueryRow(ctx, `SELECT `+refundFullColumns+` FROM refunds WHERE gateway_idempotency_key = $1 LIMIT 1`, key)
	refund, err := scanRefund(row)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("get refund by gateway idempotency key failed: %w", err)
	}
	return refund, nil
}

// GetByGatewayRefundID looks up a refund by the gateway-issued refund id.
// Returns nil if not found.
func (r *RefundRepositoryImpl) GetByGatewayRefundID(
	ctx context.Context,
	tx db.Tx,
	gatewayRefundID string,
) (*entity.Refund, error) {
	row := tx.QueryRow(ctx, `SELECT `+refundFullColumns+` FROM refunds WHERE gateway_refund_id = $1 LIMIT 1`, gatewayRefundID)
	refund, err := scanRefund(row)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("get refund by gateway refund id failed: %w", err)
	}
	return refund, nil
}

// GetCumulativeProductRefundByOrder returns the cumulative product-portion
// refunded across all gateway-succeeded refunds for the order, excluding the
// given refund ID (typically the in-flight row being processed).
//
// S2C2: refunded_product_amount is the canonical product split once recorded;
// legacy rows (written before migration 000040) fall back to
// final_refund_amount.
func (r *RefundRepositoryImpl) GetCumulativeProductRefundByOrder(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	excludeRefundID *uuid.UUID,
) (int64, error) {
	var total int64
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(COALESCE(refunded_product_amount, final_refund_amount)), 0)
		FROM refunds
		WHERE order_id = $1
		  AND gateway_status = 'succeeded'
		  AND ($2::uuid IS NULL OR id != $2)
	`, orderID, excludeRefundID).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("get cumulative product refund by order failed: %w", err)
	}
	return total, nil
}

// GetCumulativeShippingRefundByOrder returns the cumulative shipping-portion
// refunded across all gateway-succeeded refunds for the order, excluding the
// given refund ID (typically the in-flight row being processed).
//
// S2C2: refunded_shipping_amount is the canonical shipping split once
// recorded; legacy rows default to 0.
func (r *RefundRepositoryImpl) GetCumulativeShippingRefundByOrder(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	excludeRefundID *uuid.UUID,
) (int64, error) {
	var total int64
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(COALESCE(refunded_shipping_amount, 0)), 0)
		FROM refunds
		WHERE order_id = $1
		  AND gateway_status = 'succeeded'
		  AND ($2::uuid IS NULL OR id != $2)
	`, orderID, excludeRefundID).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("get cumulative shipping refund by order failed: %w", err)
	}
	return total, nil
}

// GetForUpdate retrieves a refund with FOR UPDATE lock.
func (r *RefundRepositoryImpl) GetForUpdate(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
) (*entity.Refund, error) {
	row := tx.QueryRow(ctx, `SELECT `+refundFullColumns+` FROM refunds WHERE id = $1 FOR UPDATE`, id)
	refund, err := scanRefund(row)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, fmt.Errorf("refund not found: %s", id)
		}
		return nil, fmt.Errorf("get refund for update failed: %w", err)
	}
	evidenceURLs, err := r.ListEvidence(ctx, tx, id)
	if err != nil {
		return nil, fmt.Errorf("get refund evidence failed: %w", err)
	}
	refund.EvidenceURLs = evidenceURLs
	return refund, nil
}

// Update updates an existing refund within a transaction.
//
// Writes both legacy buyer/seller-negotiation columns and the additive
// gateway-pipeline columns (000129) atomically.
func (r *RefundRepositoryImpl) Update(
	ctx context.Context,
	tx db.Tx,
	refund *entity.Refund,
) error {
	gatewayStatus := refund.GatewayStatus
	if gatewayStatus == "" {
		gatewayStatus = entity.GatewayRefundUnsubmitted
	}
	_, err := tx.Exec(ctx, `
		UPDATE refunds
		SET status = $2,
		    seller_approved_percent = $3,
		    seller_approved_amount = $4,
		    seller_notes = $5,
		    seller_reviewed_at = $6,
		    admin_approved_percent = $7,
		    admin_approved_amount = $8,
		    admin_notes = $9,
		    reviewed_by = $10,
		    admin_reviewed_at = $11,
		    final_refund_amount = $12,
		    approved_at = $13,
		    rejected_at = $14,
		    refunded_at = $15,
		    updated_at = $16,
		    gateway_refund_id = $17,
		    gateway_status = $18,
		    gateway_attempts = $19,
		    last_gateway_error = $20,
		    gateway_idempotency_key = $21,
		    gateway_requested_at = $22,
		    gateway_acknowledged_at = $23,
		    refunded_product_amount = $24,
		    refunded_shipping_amount = $25
		WHERE id = $1
	`,
		refund.ID,
		string(refund.Status),
		refund.SellerApprovedPercent,
		refund.SellerApprovedAmount,
		refund.SellerNotes,
		refund.SellerReviewedAt,
		refund.AdminApprovedPercent,
		refund.AdminApprovedAmount,
		refund.AdminNotes,
		nullableUUID(refund.ReviewedBy),
		refund.AdminReviewedAt,
		refund.FinalRefundAmount,
		refund.ApprovedAt,
		refund.RejectedAt,
		refund.RefundedAt,
		refund.UpdatedAt,
		refund.GatewayRefundID,
		string(gatewayStatus),
		refund.GatewayAttempts,
		refund.LastGatewayError,
		refund.GatewayIdempotencyKey,
		refund.GatewayRequestedAt,
		refund.GatewayAcknowledgedAt,
		refund.RefundedProductAmount,
		refund.RefundedShippingAmount,
	)

	if err != nil {
		return fmt.Errorf("update refund failed: %w", err)
	}

	return nil
}

// HasRefundBlockingRelease reports whether the order has a refund that must be
// respected before the order lifecycle may release money to the seller.
//
// This is the SQL mirror of entity.Refund.BlocksOrderRelease(refundWindowOpen)
// and the SINGLE query used by every consumer that asks that question (order
// completion guard, auto-complete worker, order read path).
//
// It blocks when either:
//   - a final decision owes the buyer money and the gateway has not settled it
//     yet (gateway_status <> 'succeeded' covers unsubmitted / pending / failed),
//     because releasing to the seller now would pay the same money twice; or
//   - the refund decision is still open AND the order's own refund window is
//     still open. The window is owned by the order domain
//     (Order.IsRefundWindowOpen) and is passed in by the caller.
//
// Once the order's refund window closes, an undecided refund no longer blocks
// the order: the normal lifecycle owns the outcome (locked business truth —
// seller reject + no escalation may end through normal completion).
func (r *RefundRepositoryImpl) HasRefundBlockingRelease(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	refundWindowOpen bool,
) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM refunds r
			WHERE r.order_id = $1
			  AND (
			        (
			          r.status IN `+entity.RefundOwesBuyerStatusList+`
			          AND r.gateway_status <> 'succeeded'
			        )
			     OR (
			          r.status IN `+entity.RefundDecisionOpenStatusList+`
			          AND $2::boolean
			        )
			      )
		)
	`, orderID, refundWindowOpen).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check refund blocking release by order_id failed: %w", err)
	}
	return exists, nil
}

// CreateEvidence creates an evidence attachment for a refund.
func (r *RefundRepositoryImpl) CreateEvidence(
	ctx context.Context,
	tx db.Tx,
	refundID uuid.UUID,
	mediaURL string,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO refund_evidence (id, refund_id, media_url, created_at)
		VALUES ($1, $2, $3, NOW())
	`, uuid.New(), refundID, mediaURL)

	if err != nil {
		return fmt.Errorf("create refund evidence failed: %w", err)
	}

	return nil
}

// ListEvidence retrieves all evidence URLs for a refund.
func (r *RefundRepositoryImpl) ListEvidence(
	ctx context.Context,
	tx db.Tx,
	refundID uuid.UUID,
) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT media_url
		FROM refund_evidence
		WHERE refund_id = $1
		ORDER BY created_at ASC
	`, refundID)

	if err != nil {
		return nil, fmt.Errorf("list refund evidence failed: %w", err)
	}
	defer rows.Close()

	var evidenceURLs []string
	for rows.Next() {
		var mediaURL string
		if err := rows.Scan(&mediaURL); err != nil {
			return nil, fmt.Errorf("scan refund evidence failed: %w", err)
		}
		evidenceURLs = append(evidenceURLs, mediaURL)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate refund evidence failed: %w", err)
	}

	return evidenceURLs, nil
}

// ListByOrderID retrieves refunds for a specific order using keyset pagination.
func (r *RefundRepositoryImpl) ListByOrderID(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	limit int,
	cursor *refundRepo.OrderRefundCursor,
) ([]*entity.Refund, error) {
	var rows interface {
		Close()
		Next() bool
		Scan(...any) error
	}
	var err error
	if cursor == nil {
		rows, err = tx.Query(ctx, `SELECT `+refundFullColumns+` FROM refunds WHERE order_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`, orderID, limit)
	} else {
		rows, err = tx.Query(ctx, `SELECT `+refundFullColumns+` FROM refunds WHERE order_id = $1 AND (created_at, id) < ($2, $3) ORDER BY created_at DESC, id DESC LIMIT $4`, orderID, cursor.CreatedAt, cursor.ID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("list refunds by order: %w", err)
	}
	defer rows.Close()
	return scanRefunds(rows)
}

func scanRefunds(rows interface {
	Next() bool
	Scan(...any) error
}) ([]*entity.Refund, error) {
	var refunds []*entity.Refund
	for rows.Next() {
		r, err := scanRefund(rows)
		if err != nil {
			return nil, err
		}
		refunds = append(refunds, r)
	}
	return refunds, nil
}

// nullableUUID converts a UUID to *uuid.UUID for nullable database fields.
func nullableUUID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}
