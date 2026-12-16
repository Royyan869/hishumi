package repository

import (
	"context"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	ratingEntity "github.com/hishumi/backend/internal/commerce/order/rating/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5/pgconn"
)

// ListCursor is the composite pagination position for the rating lists:
// the (created_at, id) pair of the last item of the previous page. It
// matches the canonical ORDER BY created_at DESC, id DESC, so the next
// page continues lexicographically WITHOUT skipping rows that share the
// boundary timestamp (R-07 tie-breaker fix).
type ListCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// FormatListCursor renders a cursor as an OPAQUE string — base64url
// (unpadded) of "<unix-ns>|<rating-id>". The Unix-ns encoding preserves
// the exact microsecond precision Postgres stores for created_at.
//
// This is the single canonical cursor encoding. The mobile client derives
// the same string from its last loaded item (rating id + createdAt);
// ParseListCursor is its exact inverse.
func FormatListCursor(createdAt time.Time, id uuid.UUID) string {
	raw := fmt.Sprintf("%d|%s", createdAt.UnixNano(), id)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// ParseListCursor decodes the opaque request cursor. An empty string means
// "first page" (nil, nil). Any malformed value — bad base64, missing
// separator, non-numeric or non-positive nanoseconds, invalid uuid — is an
// error; the delivery layer maps it to HTTP 400 (never silently ignored).
func ParseListCursor(raw string) (*ListCursor, error) {
	if raw == "" {
		return nil, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(raw, "="))
	if err != nil {
		return nil, fmt.Errorf("cursor is not valid base64url: %w", err)
	}
	parts := strings.Split(string(decoded), "|")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Errorf("cursor payload must be \"<unix-ns>|<rating-id>\"")
	}
	ns, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || ns <= 0 {
		return nil, fmt.Errorf("cursor nanoseconds must be a positive int64")
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return nil, fmt.Errorf("cursor rating id must be a UUID: %w", err)
	}
	return &ListCursor{CreatedAt: time.Unix(0, ns).UTC(), ID: id}, nil
}

// OrderRatingRepository handles order rating persistence using pgx-based DB layer.
// Enforces uniqueness constraint via UNIQUE(order_id).
type OrderRatingRepository struct{}

// NewOrderRatingRepository creates a new OrderRatingRepository.
func NewOrderRatingRepository() *OrderRatingRepository {
	return &OrderRatingRepository{}
}

// Create persists a new order rating within a transaction.
// Returns ratingEntity.ErrAlreadyRated if a rating already exists for the order.
func (r *OrderRatingRepository) Create(
	ctx context.Context,
	tx db.Tx,
	rating *ratingEntity.OrderRating,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO order_ratings (
			id, order_id, buyer_id, seller_id, rating_value, comment, created_at, invalidated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`,
		rating.ID,
		rating.OrderID,
		rating.BuyerID,
		rating.SellerID,
		rating.RatingValue,
		rating.Comment,
		rating.CreatedAt,
		rating.InvalidatedAt,
	)

	if err != nil {
		// Check for UNIQUE violation on order_id
		if isUniqueViolationError(err) {
			return &ratingEntity.ErrAlreadyRated{OrderID: rating.OrderID}
		}
		return fmt.Errorf("create order rating failed: %w", err)
	}

	return nil
}

// GetByOrderID retrieves a rating by order ID without locking.
// Returns nil if no rating exists for the order.
//
// RATING SAFETY: This method does NOT filter by invalidated_at IS NULL.
// It returns the rating regardless of validation state.
//
// Use cases:
// - Internal validation: Check if ANY rating exists (even invalidated)
// - NOT for public queries: Use ListByBuyer/ListBySeller instead
//
// IMPORTANT: This method is intentionally permissive for validation purposes.
// The UNIQUE constraint on order_id prevents multiple ratings, so we need
// to know if a rating exists at all, even if it was invalidated.
func (r *OrderRatingRepository) GetByOrderID(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) (*ratingEntity.OrderRating, error) {
	var id, buyerID, sellerID uuid.UUID
	var ratingValue int
	var comment *string
	var createdAt time.Time
	var invalidatedAt *time.Time

	err := tx.QueryRow(ctx, `
		SELECT id, buyer_id, seller_id, rating_value, comment, created_at, invalidated_at
		FROM order_ratings
		WHERE order_id = $1
	`, orderID).Scan(
		&id, &buyerID, &sellerID, &ratingValue, &comment, &createdAt, &invalidatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil // No rating exists for this order
		}
		return nil, fmt.Errorf("get order rating failed: %w", err)
	}

	return &ratingEntity.OrderRating{
		ID:            id,
		OrderID:       orderID,
		BuyerID:       buyerID,
		SellerID:      sellerID,
		RatingValue:   ratingValue,
		Comment:       comment,
		CreatedAt:     createdAt,
		InvalidatedAt: invalidatedAt,
	}, nil
}

// PublicRatingRow is the PUBLIC projection of a rating for the list
// endpoints (GET /users/:id/ratings, GET /users/me/ratings/given).
//
// PRIVACY: it deliberately carries NO raw internal identity — no buyer_id,
// no order_id. Reviewer identity is exposed only as display data (username,
// avatar) hydrated live from user_profiles, which is what the review UI
// needs. The full OrderRating resource (with buyer_id/seller_id) is served
// ONLY by the participant-or-admin order-scoped endpoint.
type PublicRatingRow struct {
	ID               uuid.UUID `json:"id"`
	RatingValue      int       `json:"rating_value"`
	Comment          *string   `json:"comment,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	ReviewerUsername string    `json:"reviewer_username"`
	ReviewerAvatar   *string   `json:"reviewer_avatar,omitempty"`
}

// ListByBuyer retrieves ratings given by a buyer with cursor-based pagination.
// Cursor is the composite (created_at, id) position of the last item of the
// previous page; the next-page window is the lexicographic continuation
//   (created_at < c.created_at) OR (created_at = c.created_at AND id < c.id)
// which is exactly the inverse of ORDER BY created_at DESC, id DESC — rows
// sharing the boundary timestamp are never skipped or duplicated.
// Returns ratings ordered by created_at DESC, id DESC.
//
// ratingValue, when non-nil, filters to a single 1-5 star value. The filter
// is part of the WHERE clause — it applies BEFORE the cursor window and the
// LIMIT, so pagination walks the filtered stream consistently.
//
// RATING INVALIDATION: Only returns valid ratings (invalidated_at IS NULL).
// Invalidated ratings from refunded orders are excluded from the list.
//
// PRIVACY: returns the PUBLIC projection (PublicRatingRow) — no raw buyer_id
// or order_id; reviewer display data hydrated from user_profiles.
func (r *OrderRatingRepository) ListByBuyer(
	ctx context.Context,
	tx db.Tx,
	buyerID uuid.UUID,
	limit int,
	cursor *ListCursor,
	ratingValue *int,
) ([]*PublicRatingRow, error) {
	query := `
		SELECT r.id, r.rating_value, r.comment, r.created_at,
		       COALESCE(up.username, ''), up.avatar_url
		FROM order_ratings r
		LEFT JOIN user_profiles up ON up.user_id = r.buyer_id
		WHERE r.buyer_id = $1
		AND r.invalidated_at IS NULL
	`
	args := []any{buyerID}
	argPos := 2

	if ratingValue != nil {
		query += fmt.Sprintf(" AND r.rating_value = $%d", argPos)
		args = append(args, *ratingValue)
		argPos++
	}

	// Composite keyset window (see ListByBuyer doc).
	if cursor != nil {
		query += fmt.Sprintf(
			" AND (r.created_at < $%d OR (r.created_at = $%d AND r.id < $%d))",
			argPos, argPos, argPos+1,
		)
		args = append(args, cursor.CreatedAt, cursor.ID)
		argPos += 2
	}

	query += fmt.Sprintf(" ORDER BY r.created_at DESC, r.id DESC LIMIT $%d", argPos)
	args = append(args, limit)

	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list ratings by buyer failed: %w", err)
	}
	defer rows.Close()

	var ratings []*PublicRatingRow
	for rows.Next() {
		var row PublicRatingRow
		if err := rows.Scan(
			&row.ID, &row.RatingValue, &row.Comment, &row.CreatedAt,
			&row.ReviewerUsername, &row.ReviewerAvatar,
		); err != nil {
			return nil, fmt.Errorf("scan order rating failed: %w", err)
		}
		ratings = append(ratings, &row)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("iterate ratings failed: %w", rows.Err())
	}

	return ratings, nil
}

// ListBySeller retrieves ratings received by a seller with cursor-based pagination.
// Cursor is the composite (created_at, id) position of the last item of the
// previous page; the next-page window is the lexicographic continuation
//   (created_at < c.created_at) OR (created_at = c.created_at AND id < c.id)
// which is exactly the inverse of ORDER BY created_at DESC, id DESC — rows
// sharing the boundary timestamp are never skipped or duplicated.
// Returns ratings ordered by created_at DESC, id DESC.
//
// ratingValue, when non-nil, filters to a single 1-5 star value. The filter
// is part of the WHERE clause — it applies BEFORE the cursor window and the
// LIMIT, so pagination walks the filtered stream consistently.
//
// RATING INVALIDATION: Only returns valid ratings (invalidated_at IS NULL).
// Invalidated ratings from refunded orders are excluded from the list.
//
// PRIVACY: returns the PUBLIC projection (PublicRatingRow) — no raw buyer_id
// or order_id; reviewer display data hydrated from user_profiles.
func (r *OrderRatingRepository) ListBySeller(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	limit int,
	cursor *ListCursor,
	ratingValue *int,
) ([]*PublicRatingRow, error) {
	query := `
		SELECT r.id, r.rating_value, r.comment, r.created_at,
		       COALESCE(up.username, ''), up.avatar_url
		FROM order_ratings r
		LEFT JOIN user_profiles up ON up.user_id = r.buyer_id
		WHERE r.seller_id = $1
		AND r.invalidated_at IS NULL
	`
	args := []any{sellerID}
	argPos := 2

	if ratingValue != nil {
		query += fmt.Sprintf(" AND r.rating_value = $%d", argPos)
		args = append(args, *ratingValue)
		argPos++
	}

	// Composite keyset window (see ListBySeller doc).
	if cursor != nil {
		query += fmt.Sprintf(
			" AND (r.created_at < $%d OR (r.created_at = $%d AND r.id < $%d))",
			argPos, argPos, argPos+1,
		)
		args = append(args, cursor.CreatedAt, cursor.ID)
		argPos += 2
	}

	query += fmt.Sprintf(" ORDER BY r.created_at DESC, r.id DESC LIMIT $%d", argPos)
	args = append(args, limit)

	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list ratings by seller failed: %w", err)
	}
	defer rows.Close()

	var ratings []*PublicRatingRow
	for rows.Next() {
		var row PublicRatingRow
		if err := rows.Scan(
			&row.ID, &row.RatingValue, &row.Comment, &row.CreatedAt,
			&row.ReviewerUsername, &row.ReviewerAvatar,
		); err != nil {
			return nil, fmt.Errorf("scan order rating failed: %w", err)
		}
		ratings = append(ratings, &row)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("iterate ratings failed: %w", rows.Err())
	}

	return ratings, nil
}

// isUniqueViolationError checks if the error is a PostgreSQL UNIQUE constraint violation.
func isUniqueViolationError(err error) bool {
	if err == nil {
		return false
	}
	pgErr, ok := err.(*pgconn.PgError)
	return ok && pgErr.Code == "23505" // UNIQUE_VIOLATION
}

// RatingSummary represents the aggregated rating summary for a seller.
// The json tags lock the wire keys to snake_case (the Rating HTTP contract).
type RatingSummary struct {
	TotalRatings   int     `json:"total_ratings"`
	AverageRating  float64 `json:"average_rating"`
	OneStarCount   int     `json:"one_star_count"`
	TwoStarCount   int     `json:"two_star_count"`
	ThreeStarCount int     `json:"three_star_count"`
	FourStarCount  int     `json:"four_star_count"`
	FiveStarCount  int     `json:"five_star_count"`
}

// SummarySide selects which side of a rating a summary aggregates: the ratings
// an owner RECEIVED (they are the seller) or the ratings an owner GIVEN (they
// are the buyer).
//
// This is the ONE switch between the two scopes — the aggregation itself
// (total, average, 1-5 FILTER counts, invalidated_at IS NULL) is identical for
// both, so there is a SINGLE canonical summary query. Do not add a second one.
type SummarySide int

const (
	// SummarySideReceived aggregates ratings RECEIVED by the owner
	// (order_ratings.seller_id = owner) — the seller's reputation surface.
	SummarySideReceived SummarySide = iota
	// SummarySideGiven aggregates ratings GIVEN by the owner
	// (order_ratings.buyer_id = owner) — the "Diberikan" profile surface.
	SummarySideGiven
)

// summaryOwnerColumn maps a side to its owner column. Both values are fixed
// identifiers owned by this file — never request-derived — so the canonical
// query below stays parameterized safely.
func summaryOwnerColumn(side SummarySide) string {
	if side == SummarySideGiven {
		return "buyer_id"
	}
	return "seller_id"
}

// GetRatingSummary retrieves the aggregated rating summary for an owner on one
// side: the ratings they RECEIVED ([SummarySideReceived]) or the ratings they
// GIVEN ([SummarySideGiven]). Returns 0.0 for average_rating and 0 for counts
// if the owner has no ratings on that side.
//
// The aggregate is computed over the WHOLE eligible set (a single GROUP-free
// COUNT/AVG pass) — it never depends on the paging cursor or page size of the
// list endpoints.
//
// RATING INVALIDATION: Only includes valid ratings (invalidated_at IS NULL).
// Invalidated ratings from refunded orders are excluded from the summary.
func (r *OrderRatingRepository) GetRatingSummary(
	ctx context.Context,
	tx db.Tx,
	ownerID uuid.UUID,
	side SummarySide,
) (*RatingSummary, error) {
	var summary RatingSummary

	query := fmt.Sprintf(`
		SELECT
			COUNT(*) as total_ratings,
			COALESCE(AVG(rating_value), 0.0) as average_rating,
			COUNT(*) FILTER (WHERE rating_value = 1) as one_star_count,
			COUNT(*) FILTER (WHERE rating_value = 2) as two_star_count,
			COUNT(*) FILTER (WHERE rating_value = 3) as three_star_count,
			COUNT(*) FILTER (WHERE rating_value = 4) as four_star_count,
			COUNT(*) FILTER (WHERE rating_value = 5) as five_star_count
		FROM order_ratings
		WHERE %s = $1
		  AND invalidated_at IS NULL
	`, summaryOwnerColumn(side))

	err := tx.QueryRow(ctx, query, ownerID).Scan(
		&summary.TotalRatings,
		&summary.AverageRating,
		&summary.OneStarCount,
		&summary.TwoStarCount,
		&summary.ThreeStarCount,
		&summary.FourStarCount,
		&summary.FiveStarCount,
	)

	if err != nil {
		return nil, fmt.Errorf("get rating summary failed: %w", err)
	}

	return &summary, nil
}

// InvalidateForOrder marks the rating for an order as invalid.
// This is called when an order is refunded to prevent rating abuse.
//
// RATING INVALIDATION:
// - Sets invalidated_at = NOW() on the order's rating
// - Prevents the rating from being counted in aggregations
// - Idempotent: Safe to call multiple times
//
// Use cases:
// - Full refund (gateway-acknowledged, via SyncRefundSettlementFromGatewayAck)
// - Refund via resolution settlement
// - Partial refund (gateway-acknowledged, via SyncRefundSettlementFromGatewayAck)
func (r *OrderRatingRepository) InvalidateForOrder(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) error {
	_, err := tx.Exec(ctx, `
		UPDATE order_ratings
		SET invalidated_at = NOW()
		WHERE order_id = $1 AND invalidated_at IS NULL
	`, orderID)

	if err != nil {
		return fmt.Errorf("invalidate rating for order failed: %w", err)
	}

	return nil
}

// GetAverageRatingForPeriod calculates the average rating for a seller within a time period.
// Returns 0.0 if no ratings exist for the period.
//
// RATING INVALIDATION: Only counts valid ratings (invalidated_at IS NULL).
// Invalidated ratings from refunded orders are excluded from aggregation.
//
// This method enforces the rating domain boundary by providing a repository method
// for time-based rating aggregation instead of allowing direct SQL access.
func (r *OrderRatingRepository) GetAverageRatingForPeriod(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	periodStart time.Time,
	periodEnd time.Time,
) (float64, error) {
	var averageRating float64

	query := `
		SELECT COALESCE(AVG(rating_value), 0.0)
		FROM order_ratings
		WHERE seller_id = $1
		  AND created_at >= $2
		  AND created_at < $3
		  AND invalidated_at IS NULL
	`

	err := tx.QueryRow(ctx, query, sellerID, periodStart, periodEnd).Scan(&averageRating)
	if err != nil {
		return 0.0, fmt.Errorf("get average rating for period failed: %w", err)
	}

	return averageRating, nil
}
