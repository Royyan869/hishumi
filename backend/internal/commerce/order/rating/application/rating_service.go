package application

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	ratingEntity "github.com/hishumi/backend/internal/commerce/order/rating/entity"
	"github.com/hishumi/backend/internal/commerce/order/rating/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
)

// ⚠️ RATING DOMAIN BOUNDARY WARNING ⚠️
//
// This package contains the RATING DOMAIN implementation.
//
// SECURITY RULES:
// 1. External domains MUST NOT import this package directly
// 2. External domains MUST use RatingDomainFactory to get interfaces
// 3. External domains MUST work through RatingReader/RatingMutator interfaces
// 4. NEVER access OrderRatingRepository directly from external domains
//
// VIOLATION EXAMPLES (DO NOT DO THIS):
// ❌ import "github.com/hishumi/backend/internal/commerce/order/rating/application"
// ❌ service := application.NewRatingService()
// ❌ repo := repository.NewOrderRatingRepository()
//
// CORRECT USAGE:
// ✅ factory := ratingApp.NewRatingDomainFactory()
// ✅ reader := factory.GetReader()
// ✅ mutator := factory.GetMutator()
//
// ARCHITECTURAL ENFORCEMENT:
// - This file implements RatingReader and RatingMutator interfaces
// - External code only sees interfaces, not concrete implementation
// - Direct SQL access to order_ratings is BLOCKED by design
//
// If you need rating functionality:
// -> Use RatingDomainFactory in your domain
// -> Request appropriate interface (Reader/Mutator)
// -> Document why you need access in your PR

const (
	// Default limit for pagination
	defaultLimit = 20
	// Maximum limit for pagination
	maxLimit = 50
)

// RatingService handles rating operations for completed orders.
//
// INVARIANTS:
// - Buyer-only: Only buyer can rate seller
// - Order must be completed
// - One rating per order
// - Immutable: No update or delete operations
// - No financial mutations
// - No side effects on other domains
type RatingService struct {
	ratingRepo *repository.OrderRatingRepository
	orderRepo  *repository.OrderQueryRepository
}

// NewRatingService creates a new RatingService.
func NewRatingService() *RatingService {
	return &RatingService{
		ratingRepo: repository.NewOrderRatingRepository(),
		orderRepo:  repository.NewOrderQueryRepository(),
	}
}

// CreateRatingInput contains the parameters for creating a rating.
type CreateRatingInput struct {
	OrderID     uuid.UUID
	CallerID    uuid.UUID // User making the request (must be the buyer)
	RatingValue int       // 1-5
	Comment     *string   // Optional comment
}

// CreateRating creates a new rating for a completed order.
//
// VALIDATION FLOW:
// 1. BEGIN transaction (caller-provided)
// 2. Lock order FOR UPDATE
// 3. Validate order exists
// 4. Validate order.status == "completed"
// 5. Validate callerID == order.buyer_id
// 6. Check no existing rating for this order
// 7. Create rating
// 8. COMMIT transaction (caller-managed)
//
// IMPORTANT:
// - Does NOT modify order state
// - Does NOT emit outbox events (no downstream side effects)
// - Does NOT modify ledger
// - Returns domain errors for validation failures
//
// This method is idempotent - if rating already exists, returns ErrAlreadyRated.
func (s *RatingService) CreateRating(
	ctx context.Context,
	tx db.Tx,
	input CreateRatingInput,
) (*ratingEntity.OrderRating, error) {
	// Step 1: Lock order FOR UPDATE to prevent concurrent rating
	order, err := s.orderRepo.GetForUpdate(ctx, tx, input.OrderID)
	if err != nil {
		return nil, fmt.Errorf("failed to lock order: %w", err)
	}

	// Step 2: Validate order exists
	if order == nil {
		return nil, &ratingEntity.ErrOrderNotFound{OrderID: input.OrderID}
	}

	// Step 3: Validate order status is completed
	// RATING SAFETY: This single check prevents multiple threats:
	// - ❌ Rating pending/paid/shipped orders
	// - ❌ Rating cancelled orders
	// - ❌ Rating refunded orders (StatusRefunded/StatusPartiallyRefunded)
	// - ❌ Rating expired orders
	// Only "completed" orders can be rated
	if order.Status != "completed" {
		return nil, &ratingEntity.ErrOrderNotCompleted{
			OrderID:    order.ID,
			Status:     order.Status,
			SourceType: order.SourceType,
		}
	}

	// Step 4: Validate caller is the buyer
	if order.BuyerID != input.CallerID {
		return nil, &ratingEntity.ErrNotBuyer{
			OrderID:  order.ID,
			CallerID: input.CallerID,
			BuyerID:  order.BuyerID,
		}
	}

	// Step 5: Check for existing rating (double-guard, also enforced by UNIQUE constraint)
	// RATING SAFETY: This check prevents re-rating even if previous rating was invalidated.
	// Use case: If order was rated → refunded (rating invalidated) → user tries to rate again
	// Result: ErrAlreadyRated (prevents rating farming via refund/re-rate cycle)
	existingRating, err := s.ratingRepo.GetByOrderID(ctx, tx, input.OrderID)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing rating: %w", err)
	}
	if existingRating != nil {
		return nil, &ratingEntity.ErrAlreadyRated{OrderID: input.OrderID}
	}

	// Step 6: Create rating entity with validation
	rating, err := ratingEntity.NewOrderRating(
		input.OrderID,
		order.BuyerID,
		order.SellerID,
		input.RatingValue,
		input.Comment,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create rating entity: %w", err)
	}

	// Step 7: Persist rating
	if err := s.ratingRepo.Create(ctx, tx, rating); err != nil {
		return nil, fmt.Errorf("failed to persist rating: %w", err)
	}

	// No outbox event - rating is a standalone operation with no side effects
	// No order state modification - rating is optional and does not affect order

	return rating, nil
}

// GetRatingByOrder retrieves a rating by order ID.
// Returns nil if no rating exists for the order.
func (s *RatingService) GetRatingByOrder(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) (*ratingEntity.OrderRating, error) {
	rating, err := s.ratingRepo.GetByOrderID(ctx, tx, orderID)
	if err != nil {
		return nil, fmt.Errorf("failed to get rating: %w", err)
	}
	return rating, nil
}

// GetRatingByOrderForParticipant retrieves the rating carried by an order
// after enforcing PARTICIPANT-ONLY access: the caller must be the order's
// buyer or seller. Anyone else gets ErrNotOrderParticipant; a missing order
// gets ErrOrderNotFound.
//
// This is the authorization-enforcing read behind GET /orders/:id/ratings.
// The order participant rule mirrors the order-detail authorization
// (GetOrder: buyer, seller, or admin — the admin bypass is resolved by the
// delivery layer via the canonical role authority and is not modeled here).
//
// Returns (nil, nil) when the order exists, the caller is a participant,
// and no rating has been created yet ("not rated" state).
func (s *RatingService) GetRatingByOrderForParticipant(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	callerID uuid.UUID,
) (*ratingEntity.OrderRating, error) {
	order, err := s.orderRepo.Get(ctx, tx, orderID)
	if err != nil {
		return nil, fmt.Errorf("failed to get order for rating access: %w", err)
	}
	if order == nil {
		return nil, &ratingEntity.ErrOrderNotFound{OrderID: orderID}
	}
	if order.BuyerID != callerID && order.SellerID != callerID {
		return nil, &ratingEntity.ErrNotOrderParticipant{
			OrderID:  orderID,
			CallerID: callerID,
		}
	}
	return s.GetRatingByOrder(ctx, tx, orderID)
}

// ListRatingsGivenByBuyerInput contains parameters for listing ratings given by a buyer.
type ListRatingsGivenByBuyerInput struct {
	BuyerID uuid.UUID
	Limit   int // Optional, defaults to 20, max 50
	// Cursor is the composite (created_at, id) position of the previous
	// page's last item (nil = first page).
	Cursor *repository.ListCursor
	// RatingValue, when non-nil, filters to a single 1-5 star value
	// (server-side filter applied by the repository before cursor/limit).
	RatingValue *int
}

// ListRatingsGivenByBuyer retrieves ratings given by a buyer with cursor-based pagination.
// Returns the PUBLIC projection ordered by created_at DESC, id DESC.
func (s *RatingService) ListRatingsGivenByBuyer(
	ctx context.Context,
	tx db.Tx,
	input ListRatingsGivenByBuyerInput,
) ([]*repository.PublicRatingRow, error) {
	limit := normalizeLimit(input.Limit)
	ratings, err := s.ratingRepo.ListByBuyer(ctx, tx, input.BuyerID, limit, input.Cursor, input.RatingValue)
	if err != nil {
		return nil, fmt.Errorf("failed to list ratings given by buyer: %w", err)
	}
	return ratings, nil
}

// ListRatingsReceivedBySellerInput contains parameters for listing ratings received by a seller.
type ListRatingsReceivedBySellerInput struct {
	SellerID uuid.UUID
	Limit    int // Optional, defaults to 20, max 50
	// Cursor is the composite (created_at, id) position of the previous
	// page's last item (nil = first page).
	Cursor *repository.ListCursor
	// RatingValue, when non-nil, filters to a single 1-5 star value
	// (server-side filter applied by the repository before cursor/limit).
	RatingValue *int
}

// ListRatingsReceivedBySeller retrieves ratings received by a seller with cursor-based pagination.
// Returns the PUBLIC projection ordered by created_at DESC, id DESC.
func (s *RatingService) ListRatingsReceivedBySeller(
	ctx context.Context,
	tx db.Tx,
	input ListRatingsReceivedBySellerInput,
) ([]*repository.PublicRatingRow, error) {
	limit := normalizeLimit(input.Limit)
	ratings, err := s.ratingRepo.ListBySeller(ctx, tx, input.SellerID, limit, input.Cursor, input.RatingValue)
	if err != nil {
		return nil, fmt.Errorf("failed to list ratings received by seller: %w", err)
	}
	return ratings, nil
}

// normalizeLimit ensures limit is within acceptable bounds.
func normalizeLimit(limit int) int {
	if limit <= 0 {
		return defaultLimit
	}
	if limit > maxLimit {
		return maxLimit
	}
	return limit
}

// GetRatingSummary retrieves the aggregated rating summary for a seller — the
// ratings they RECEIVED (order_ratings.seller_id). It is the received-scoped
// entry consumed by the seller dashboard through the RatingReader boundary.
//
// It delegates to the ONE canonical summary query (the repository method with
// [repository.SummarySideReceived]); the given side is served by
// GetGivenRatingSummary below — do NOT add a second aggregation.
//
// RATING INVALIDATION: Only includes valid ratings (invalidated_at IS NULL).
// Invalidated ratings from refunded orders are excluded from the summary.
func (s *RatingService) GetRatingSummary(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
) (*repository.RatingSummary, error) {
	summary, err := s.ratingRepo.GetRatingSummary(
		ctx, tx, sellerID, repository.SummarySideReceived,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get rating summary: %w", err)
	}
	return summary, nil
}

// GetGivenRatingSummary retrieves the aggregated rating summary for a profile
// owner — the ratings they GIVEN (order_ratings.buyer_id). The identity is the
// PROFILE OWNER, never the viewer.
//
// It reuses the SAME canonical summary query as the received side; only the
// owner column differs, so both subtabs share one aggregation implementation.
//
// RATING INVALIDATION: Only includes valid ratings (invalidated_at IS NULL).
// Invalidated ratings from refunded orders are excluded from the summary.
func (s *RatingService) GetGivenRatingSummary(
	ctx context.Context,
	tx db.Tx,
	buyerID uuid.UUID,
) (*repository.RatingSummary, error) {
	summary, err := s.ratingRepo.GetRatingSummary(
		ctx, tx, buyerID, repository.SummarySideGiven,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get given rating summary: %w", err)
	}
	return summary, nil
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
// - Partial refund (gateway-acknowledged, via SyncRefundSettlementFromGatewayAck)
//
// This method enforces the rating domain boundary by ensuring that all
// rating invalidation operations go through the rating domain, not direct SQL.
func (s *RatingService) InvalidateForOrder(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) error {
	return s.ratingRepo.InvalidateForOrder(ctx, tx, orderID)
}

// GetAverageRatingForPeriod calculates the average rating for a seller within a time period.
// Returns 0.0 if no ratings exist for the period.
//
// RATING INVALIDATION: Only counts valid ratings (invalidated_at IS NULL).
// Invalidated ratings from refunded orders are excluded from aggregation.
//
// This method enforces the rating domain boundary by providing a service method
// for time-based rating aggregation instead of allowing direct SQL access.
func (s *RatingService) GetAverageRatingForPeriod(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	periodStart time.Time,
	periodEnd time.Time,
) (float64, error) {
	return s.ratingRepo.GetAverageRatingForPeriod(ctx, tx, sellerID, periodStart, periodEnd)
}
