package http

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	ratingApp "github.com/hishumi/backend/internal/commerce/order/rating/application"
	ratingEntity "github.com/hishumi/backend/internal/commerce/order/rating/entity"
	ratingRepo "github.com/hishumi/backend/internal/commerce/order/rating/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// RatingHandler handles HTTP requests for rating operations.
type RatingHandler struct {
	ratingService *ratingApp.RatingService
	// roleChecker resolves the canonical admin bypass for the order-scoped
	// rating read (same authority GetOrder uses for its participant-or-admin
	// rule). Nil-safe: a nil checker disables the admin bypass.
	roleChecker auth.RoleChecker
	db          *db.DB
	log         *zap.Logger
}

// NewRatingHandler creates a new RatingHandler.
func NewRatingHandler(
	ratingService *ratingApp.RatingService,
	roleChecker auth.RoleChecker,
	db *db.DB,
	log *zap.Logger,
) *RatingHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &RatingHandler{
		ratingService: ratingService,
		roleChecker:   roleChecker,
		db:            db,
		log:           log,
	}
}

// CreateRatingRequest holds the request body for creating a rating.
type CreateRatingRequest struct {
	RatingValue int     `json:"rating_value" binding:"required,min=1,max=5"`
	Comment     *string `json:"comment,omitempty"`
}

// CreateRating handles POST /api/v1/orders/{id}/ratings
//
// Authorization:
// - Only buyer can rate seller
// - Order must be completed
// - No update/delete endpoint (ratings are immutable)
//
// Idempotency: The UNIQUE constraint on order_id ensures that an order
// can only be rated once. Attempting to rate again returns ErrAlreadyRated.
func (h *RatingHandler) CreateRating(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse order ID
	idStr := c.Param("id")
	orderID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}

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

	// Parse request body
	var req CreateRatingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	// Execute create within transaction
	var newRating *ratingEntity.OrderRating
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		input := ratingApp.CreateRatingInput{
			OrderID:     orderID,
			CallerID:    userID,
			RatingValue: req.RatingValue,
			Comment:     req.Comment,
		}
		var err error
		newRating, err = h.ratingService.CreateRating(ctx, tx, input)
		return err
	})

	if err != nil {
		h.log.Error("Failed to create rating",
			zap.String("order_id", orderID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)

		// Check for specific errors
		if _, ok := err.(*ratingEntity.ErrOrderNotCompleted); ok {
			response.Error(c, 409, "INVALID_STATE", "Can only rate completed orders")
			return
		}
		if _, ok := err.(*ratingEntity.ErrNotBuyer); ok {
			response.Forbidden(c, "Only the buyer can rate the seller")
			return
		}
		if _, ok := err.(*ratingEntity.ErrAlreadyRated); ok {
			response.Error(c, 409, "ALREADY_RATED", "Order has already been rated")
			return
		}
		if _, ok := err.(*ratingEntity.ErrOrderNotFound); ok {
			response.NotFound(c, "Order not found")
			return
		}
		if _, ok := err.(*ratingEntity.ErrInvalidRatingValue); ok {
			response.BadRequest(c, "Invalid request")
			return
		}

		response.InternalServerError(c, "Failed to create rating")
		return
	}

	// Idempotent response: if newRating is nil (but no error), request was already processed
	if newRating == nil {
		response.Success(c, gin.H{"message": "Rating already created"})
		return
	}

	response.Created(c, newRating)
}

// GetByOrder handles GET /api/v1/orders/{id}/ratings
//
// AUTHORIZATION (participant-or-admin — mirrors GetOrder):
//   - the order's buyer, the order's seller, or an admin may read;
//   - any other caller gets 403 FORBIDDEN, so an unrelated user cannot pull
//     a specific order's rating by knowing or guessing its ID;
//   - a missing order gets 404 (ErrOrderNotFound).
//
// Response: the order's rating resource (snake_case OrderRating wire), or
// 404 when the order has no rating yet ("not rated" is an explicit state).
// INVALIDATED ratings are still returned (with invalidated_at set): any
// rating row means the order is already rated, because CreateRating rejects
// re-rating even after invalidation (anti refund/re-rate farming).
//
// Note on response shape: the create-flow only needs the rated/unrated
// status, but the rating resource is already public per-seller via
// GET /users/:id/ratings (comments and buyer identity included) — scoping
// this order-keyed read to participants closes the access hole without a
// privacy delta, and keeps the wire on the canonical OrderRating contract.
//
// The participant rule is enforced by the rating domain service
// (GetRatingByOrderForParticipant); the admin bypass is resolved here via
// the canonical role authority.
func (h *RatingHandler) GetByOrder(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse order ID
	idStr := c.Param("id")
	orderID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}

	// Get user ID from context (set by the v1 auth middleware)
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

	// Admin bypass — same canonical authority GetOrder uses.
	isAdmin := false
	if h.roleChecker != nil {
		admin, adminErr := h.roleChecker.IsAdmin(ctx, userID)
		if adminErr != nil {
			response.InternalServerError(c, "Failed to verify permissions")
			return
		}
		isAdmin = admin
	}

	var rating *ratingEntity.OrderRating
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		if isAdmin {
			// Admins may read any order's rating (parity with GetOrder).
			var err error
			rating, err = h.ratingService.GetRatingByOrder(ctx, tx, orderID)
			return err
		}
		var err error
		rating, err = h.ratingService.GetRatingByOrderForParticipant(ctx, tx, orderID, userID)
		return err
	})

	if err != nil {
		if _, ok := err.(*ratingEntity.ErrOrderNotFound); ok {
			response.NotFound(c, "Order not found")
			return
		}
		if _, ok := err.(*ratingEntity.ErrNotOrderParticipant); ok {
			response.Forbidden(c, "You are not a participant in this order")
			return
		}
		h.log.Error("Failed to get rating by order",
			zap.String("order_id", orderID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve rating")
		return
	}

	if rating == nil {
		// Order exists, caller is authorized, no rating row yet.
		response.NotFound(c, "Rating not found")
		return
	}

	response.Success(c, rating)
}

// ListRatingsReceivedRequest holds the query parameters for listing ratings received.
type ListRatingsReceivedRequest struct {
	Limit int `form:"limit" binding:"omitempty,min=1,max=50"`
	// Cursor is the OPAQUE composite (created_at, id) continuation token of
	// the previous page (base64url "<unix-ns>|<rating-id>"); empty = first
	// page. Malformed values are rejected with 400 (never silently ignored).
	Cursor string `form:"cursor"`
	// RatingValue is an optional 1-5 star filter applied server-side
	// BEFORE the cursor window and the LIMIT (canonical repository).
	RatingValue *int `form:"rating_value" binding:"omitempty,min=1,max=5"`
}

// ListRatingsReceived handles GET /api/v1/users/{id}/ratings
//
// Query parameters:
// - limit (optional): Number of results per page (default: 20, max: 50)
// - cursor (optional): Unix timestamp in nanoseconds for pagination
//
// Returns ratings received by the user (as seller).
func (h *RatingHandler) ListRatingsReceived(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse user ID
	idStr := c.Param("id")
	sellerID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Parse query parameters
	var req ListRatingsReceivedRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Set default limit if not provided
	if req.Limit <= 0 {
		req.Limit = 20
	}

	// Decode the opaque composite cursor (400 on anything malformed).
	cursor, err := ratingRepo.ParseListCursor(req.Cursor)
	if err != nil {
		response.BadRequest(c, "Invalid cursor")
		return
	}

	// Execute list within transaction
	var ratings []*ratingRepo.PublicRatingRow
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		input := ratingApp.ListRatingsReceivedBySellerInput{
			SellerID:    sellerID,
			Limit:       req.Limit,
			Cursor:      cursor,
			RatingValue: req.RatingValue,
		}
		var err error
		ratings, err = h.ratingService.ListRatingsReceivedBySeller(ctx, tx, input)
		return err
	})

	if err != nil {
		h.log.Error("Failed to list ratings",
			zap.String("seller_id", sellerID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve ratings")
		return
	}

	// EMPTY-LIST WIRE CONTRACT: a successful empty result serializes as
	// data: [] — never data: null. response.Success with a nil slice emits
	// "data":null, which the canonical mobile envelope parser rejects as
	// EMPTY_DATA. An empty page is a legitimate success, not a violation.
	if ratings == nil {
		ratings = []*ratingRepo.PublicRatingRow{}
	}

	response.Success(c, ratings)
}

// ListRatingsGivenRequest holds the query parameters for listing ratings
// given by the AUTHENTICATED buyer (self-scoped GET /users/me/ratings/given).
type ListRatingsGivenRequest struct {
	Limit int `form:"limit" binding:"omitempty,min=1,max=50"`
	// Cursor is the OPAQUE composite (created_at, id) continuation token of
	// the previous page (base64url "<unix-ns>|<rating-id>"); empty = first
	// page. Malformed values are rejected with 400 (never silently ignored).
	Cursor string `form:"cursor"`
	// RatingValue is an optional 1-5 star filter applied server-side
	// BEFORE the cursor window and the LIMIT (canonical repository).
	RatingValue *int `form:"rating_value" binding:"omitempty,min=1,max=5"`
}

// ListRatingsGivenByUserRequest holds the query parameters for listing
// ratings given by the PROFILE OWNER (owner-scoped
// GET /users/:id/ratings/given). Same shape as ListRatingsGivenRequest;
// the identity comes from the validated path, never from the viewer JWT.
type ListRatingsGivenByUserRequest struct {
	Limit int `form:"limit" binding:"omitempty,min=1,max=50"`
	// Cursor is the OPAQUE composite (created_at, id) continuation token of
	// the previous page (base64url "<unix-ns>|<rating-id>"); empty = first
	// page. Malformed values are rejected with 400 (never silently ignored).
	Cursor string `form:"cursor"`
	// RatingValue is an optional 1-5 star filter applied server-side
	// BEFORE the cursor window and the LIMIT (canonical repository).
	RatingValue *int `form:"rating_value" binding:"omitempty,min=1,max=5"`
}

// ListRatingsGiven handles GET /api/v1/users/me/ratings/given
//
// Query parameters:
// - limit (optional): Number of results per page (default: 20, max: 50)
// - cursor (optional): Unix timestamp in nanoseconds for pagination
//
// Returns ratings given by the authenticated user (as buyer).
func (h *RatingHandler) ListRatingsGiven(c *gin.Context) {
	ctx := c.Request.Context()

	// Get user ID from context (set by auth middleware)
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	buyerID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	// Parse query parameters
	var req ListRatingsGivenRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Set default limit if not provided
	if req.Limit <= 0 {
		req.Limit = 20
	}

	// Decode the opaque composite cursor (400 on anything malformed).
	cursor, err := ratingRepo.ParseListCursor(req.Cursor)
	if err != nil {
		response.BadRequest(c, "Invalid cursor")
		return
	}

	// Execute list within transaction
	var ratings []*ratingRepo.PublicRatingRow
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		input := ratingApp.ListRatingsGivenByBuyerInput{
			BuyerID:     buyerID,
			Limit:       req.Limit,
			Cursor:      cursor,
			RatingValue: req.RatingValue,
		}
		var err error
		ratings, err = h.ratingService.ListRatingsGivenByBuyer(ctx, tx, input)
		return err
	})

	if err != nil {
		h.log.Error("Failed to list ratings given",
			zap.String("buyer_id", buyerID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve ratings")
		return
	}

	// EMPTY-LIST WIRE CONTRACT: a successful empty result serializes as
	// data: [] — never data: null. response.Success with a nil slice emits
	// "data":null, which the canonical mobile envelope parser rejects as
	// EMPTY_DATA. An empty page is a legitimate success, not a violation.
	if ratings == nil {
		ratings = []*ratingRepo.PublicRatingRow{}
	}

	response.Success(c, ratings)
}

// ListRatingsGivenByUser handles GET /api/v1/users/{id}/ratings/given
//
// OWNER-SCOPED profile surface for the "Diberikan" tab: returns ratings
// given by the profile owner (buyer_id = validated path id). The viewer JWT
// is never used as the filter — viewing another user's profile shows THEIR
// given ratings, not the viewer's.
//
// Query parameters (same contract as the other list endpoints):
// - limit (optional): Number of results per page (default: 20, max: 50)
// - cursor (optional): OPAQUE composite (created_at, id) continuation token
// - rating_value (optional): 1-5 server-side star filter
//
// Returns the PUBLIC projection (display username/avatar only — no raw
// buyer_id or order_id), valid ratings only (invalidated_at IS NULL),
// ordered by created_at DESC, id DESC.
func (h *RatingHandler) ListRatingsGivenByUser(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse user ID from the path — the profile owner, not the viewer.
	idStr := c.Param("id")
	buyerID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Parse query parameters
	var req ListRatingsGivenByUserRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Set default limit if not provided
	if req.Limit <= 0 {
		req.Limit = 20
	}

	// Decode the opaque composite cursor (400 on anything malformed).
	cursor, err := ratingRepo.ParseListCursor(req.Cursor)
	if err != nil {
		response.BadRequest(c, "Invalid cursor")
		return
	}

	// Execute list within transaction — same service/repository call as the
	// self-scoped endpoint; only the identity source differs (path vs JWT).
	var ratings []*ratingRepo.PublicRatingRow
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		input := ratingApp.ListRatingsGivenByBuyerInput{
			BuyerID:     buyerID,
			Limit:       req.Limit,
			Cursor:      cursor,
			RatingValue: req.RatingValue,
		}
		var err error
		ratings, err = h.ratingService.ListRatingsGivenByBuyer(ctx, tx, input)
		return err
	})

	if err != nil {
		h.log.Error("Failed to list ratings given by user",
			zap.String("buyer_id", buyerID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve ratings")
		return
	}

	// EMPTY-LIST WIRE CONTRACT: a successful empty result serializes as
	// data: [] — never data: null.
	if ratings == nil {
		ratings = []*ratingRepo.PublicRatingRow{}
	}

	response.Success(c, ratings)
}

// GetRatingSummary handles GET /api/v1/users/{id}/ratings/summary
//
// Returns the aggregated rating summary for a seller — the ratings they
// RECEIVED (order_ratings.seller_id = path id):
// - total_ratings: Total number of valid ratings
// - average_rating: Average rating value (1-5)
// - Distribution by star rating (1-5 stars)
//
// The count covers the WHOLE eligible set, never just a page of the list.
// Only includes valid ratings (invalidated_at IS NULL).
// Invalidated ratings from refunded orders are excluded from the summary.
func (h *RatingHandler) GetRatingSummary(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse user ID
	idStr := c.Param("id")
	sellerID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Execute get summary within transaction
	var summary *ratingRepo.RatingSummary
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		summary, err = h.ratingService.GetRatingSummary(ctx, tx, sellerID)
		return err
	})

	if err != nil {
		h.log.Error("Failed to get rating summary",
			zap.String("seller_id", sellerID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve rating summary")
		return
	}

	response.Success(c, summary)
}

// GetGivenRatingSummary handles GET /api/v1/users/{id}/ratings/given/summary
//
// OWNER-SCOPED counterpart of GET /users/{id}/ratings/summary for the
// "Diberikan" profile tab: it aggregates the ratings GIVEN by the profile
// owner (order_ratings.buyer_id = validated path id). The viewer JWT is never
// used as the filter — viewing another user's profile summarizes THEIR given
// ratings, not the viewer's.
//
// Response shape is the SAME RatingSummary contract as the received side; the
// count covers the whole eligible set (never a page of the list), and only
// valid ratings (invalidated_at IS NULL) are included.
func (h *RatingHandler) GetGivenRatingSummary(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse user ID from the path — the profile owner, not the viewer.
	idStr := c.Param("id")
	buyerID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Execute get summary within transaction — the canonical summary query
	// scoped to the given side (buyer_id).
	var summary *ratingRepo.RatingSummary
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		summary, err = h.ratingService.GetGivenRatingSummary(ctx, tx, buyerID)
		return err
	})

	if err != nil {
		h.log.Error("Failed to get given rating summary",
			zap.String("buyer_id", buyerID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve rating summary")
		return
	}

	response.Success(c, summary)
}
