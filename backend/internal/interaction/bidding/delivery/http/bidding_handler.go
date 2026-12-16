package http

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/interaction/bidding/application"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// BiddingHandler handles HTTP requests for user bidding data.
type BiddingHandler struct {
	biddingService *application.BiddingService
	db             *db.DB
	log            *zap.Logger
}

// NewBiddingHandler creates a new BiddingHandler.
func NewBiddingHandler(
	biddingService *application.BiddingService,
	database *db.DB,
	log *zap.Logger,
) *BiddingHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &BiddingHandler{
		biddingService: biddingService,
		db:             database,
		log:            log,
	}
}

// GetMyBidding handles GET /api/v1/bidding
//
// Returns the authenticated user's My Bids: auctions with an open bidding
// process (active + waiting_settlement), aggregated with the user's latest
// bid and derived status.
//
// Response format: {"items": [...], "active_count": X} where items are
// BiddingItem structs serialized with snake_case JSON keys.
func (h *BiddingHandler) GetMyBidding(c *gin.Context) {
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

	// Execute within transaction
	var result *application.BiddingResult
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		result, err = h.biddingService.GetUserBidding(ctx, tx, userID)
		return err
	})

	if err != nil {
		h.log.Error("Failed to get user bidding",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve bidding data")
		return
	}

	// Map to response format (snake_case for JSON)
	response.Success(c, gin.H{
		"items":        result.Items,
		"active_count": result.ActiveCount,
	})
}
