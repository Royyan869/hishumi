package http

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/response"
	social "github.com/hishumi/backend/internal/social/graph"
	socialApp "github.com/hishumi/backend/internal/social/graph/application"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// FollowHandler handles HTTP requests for follow operations.
type FollowHandler struct {
	socialService *socialApp.SocialService
	db            *db.DB
	log           *zap.Logger
}

// NewFollowHandler creates a new FollowHandler.
func NewFollowHandler(
	socialService *socialApp.SocialService,
	db *db.DB,
	log *zap.Logger,
) *FollowHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &FollowHandler{
		socialService: socialService,
		db:            db,
		log:           log,
	}
}

// FollowUser handles POST /api/v1/users/{id}/follow
//
// Authorization:
// - Any active user can follow another user
// - Cannot follow self
//
// Idempotent behavior:
// - No error if already following
func (h *FollowHandler) FollowUser(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse target user ID
	idStr := c.Param("id")
	targetUserID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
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

	// Validate: cannot follow self
	if userID == targetUserID {
		response.BadRequest(c, "Cannot follow yourself")
		return
	}

	// Execute follow (service handles idempotency within its own transaction)
	err = h.socialService.Follow(ctx, userID, targetUserID)
	if err != nil {
		h.log.Error("Failed to follow user",
			zap.String("follower_id", userID.String()),
			zap.String("following_id", targetUserID.String()),
			zap.Error(err),
		)

		// Classify typed service errors (wrap-safe via errors.Is).
		if errors.Is(err, socialApp.ErrFollowBlocked) {
			response.Forbidden(c, "Cannot follow this user")
			return
		}
		if errors.Is(err, socialApp.ErrFollowTargetNotFound) {
			response.Error(c, http.StatusNotFound, response.ErrCodeUserNotFound, "User not found")
			return
		}

		response.InternalServerError(c, "Failed to follow user")
		return
	}

	// Idempotent: Already following returns success
	response.SuccessWithMessage(c, "User followed successfully", gin.H{
		"user_id": targetUserID,
	})
}

// UnfollowUser handles DELETE /api/v1/users/{id}/follow
//
// Authorization:
// - Any active user can unfollow another user
//
// Idempotent behavior:
// - No error if not already following
func (h *FollowHandler) UnfollowUser(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse target user ID
	idStr := c.Param("id")
	targetUserID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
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

	// Execute unfollow (service handles idempotency within its own transaction)
	err = h.socialService.Unfollow(ctx, userID, targetUserID)
	if err != nil {
		h.log.Error("Failed to unfollow user",
			zap.String("follower_id", userID.String()),
			zap.String("following_id", targetUserID.String()),
			zap.Error(err),
		)

		response.InternalServerError(c, "Failed to unfollow user")
		return
	}

	// Idempotent: Not following returns success
	response.SuccessWithMessage(c, "User unfollowed successfully", gin.H{
		"user_id": targetUserID,
	})
}

// Follow list pagination cursor wire format.
//
// The cursor is opaque to clients: it is a base64url(JSON) encoding of
// {created_at, user_id} — the exact (created_at DESC, peer_id DESC) position
// of the last edge delivered on the previous page. Clients must echo the
// next_cursor value verbatim and must never construct or parse it.

type followCursorPayload struct {
	CreatedAt time.Time `json:"created_at"`
	UserID    uuid.UUID `json:"user_id"`
}

func encodeFollowCursor(edge social.FollowEdge) string {
	raw, _ := json.Marshal(followCursorPayload{CreatedAt: edge.CreatedAt.UTC(), UserID: edge.UserID})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeFollowCursor(s string) (*social.FollowCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	var payload followCursorPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	if payload.UserID == uuid.Nil || payload.CreatedAt.IsZero() {
		return nil, errors.New("cursor missing required fields")
	}
	return &social.FollowCursor{CreatedAt: payload.CreatedAt, UserID: payload.UserID}, nil
}

// splitFollowEdges trims a limit+1 fetch down to the delivered page and
// reports the cursor for the next page (nil when no further page exists).
func splitFollowEdges(edges []social.FollowEdge, limit int) ([]social.FollowEdge, *string) {
	if len(edges) <= limit {
		return edges, nil
	}
	page := edges[:limit]
	next := encodeFollowCursor(page[len(page)-1])
	return page, &next
}

// ListFollowersRequest holds the query parameters for listing followers.
type ListFollowersRequest struct {
	Limit  int     `form:"limit" binding:"omitempty,min=1,max=50"`
	Cursor *string `form:"cursor" binding:"omitempty"`
}

// ListFollowers handles GET /api/v1/users/{id}/followers
//
// Query parameters:
// - limit (optional): Number of results per page (default: 20, max: 50)
// - cursor (optional): opaque next_cursor from a previous page response
//
// Returns lifecycle-aware UserCard list for each follower plus an opaque
// next_cursor when a further page exists (null on the last page). Deleted/
// suspended followers surface with lifecycle="removed"/"unavailable" rather
// than being dropped, preserving an accurate count signal for the caller.
func (h *FollowHandler) ListFollowers(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse user ID
	idStr := c.Param("id")
	userID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Parse query parameters
	var req ListFollowersRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Set default limit if not provided
	if req.Limit <= 0 {
		req.Limit = 20
	}

	// Decode opaque cursor
	var cursor *social.FollowCursor
	if req.Cursor != nil && *req.Cursor != "" {
		decoded, err := decodeFollowCursor(*req.Cursor)
		if err != nil {
			response.BadRequest(c, "Invalid cursor")
			return
		}
		cursor = decoded
	}

	edges, err := h.socialService.ListFollowers(ctx, userID, req.Limit, cursor)
	if err != nil {
		h.log.Error("Failed to list followers",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve followers")
		return
	}

	page, nextCursor := splitFollowEdges(edges, req.Limit)

	followerIDs := make([]uuid.UUID, len(page))
	for i, edge := range page {
		followerIDs[i] = edge.UserID
	}

	followers, err := h.hydrateFollowUserCards(ctx, followerIDs)
	if err != nil {
		h.log.Error("Failed to hydrate followers",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve followers")
		return
	}

	response.Success(c, gin.H{
		"followers":   followers,
		"limit":       req.Limit,
		"next_cursor": nextCursor,
	})
}

// ListFollowingRequest holds the query parameters for listing following.
type ListFollowingRequest struct {
	Limit  int     `form:"limit" binding:"omitempty,min=1,max=50"`
	Cursor *string `form:"cursor" binding:"omitempty"`
}

// ListFollowing handles GET /api/v1/users/{id}/following
//
// Query parameters:
// - limit (optional): Number of results per page (default: 20, max: 50)
// - cursor (optional): opaque next_cursor from a previous page response
//
// Returns lifecycle-aware UserCard list for each followed user plus an
// opaque next_cursor when a further page exists (null on the last page).
func (h *FollowHandler) ListFollowing(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse user ID
	idStr := c.Param("id")
	userID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Parse query parameters
	var req ListFollowingRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Set default limit if not provided
	if req.Limit <= 0 {
		req.Limit = 20
	}

	// Decode opaque cursor
	var cursor *social.FollowCursor
	if req.Cursor != nil && *req.Cursor != "" {
		decoded, err := decodeFollowCursor(*req.Cursor)
		if err != nil {
			response.BadRequest(c, "Invalid cursor")
			return
		}
		cursor = decoded
	}

	edges, err := h.socialService.ListFollowing(ctx, userID, req.Limit, cursor)
	if err != nil {
		h.log.Error("Failed to list following",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve following")
		return
	}

	page, nextCursor := splitFollowEdges(edges, req.Limit)

	followingIDs := make([]uuid.UUID, len(page))
	for i, edge := range page {
		followingIDs[i] = edge.UserID
	}

	following, err := h.hydrateFollowUserCards(ctx, followingIDs)
	if err != nil {
		h.log.Error("Failed to hydrate following",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve following")
		return
	}

	response.Success(c, gin.H{
		"following":   following,
		"limit":       req.Limit,
		"next_cursor": nextCursor,
	})
}

// GetFollowStatus handles GET /api/v1/follows/status/:userId
//
// Returns the follow status between the authenticated user and the target user.
// Includes following, followed_by, muted, and blocked status.
func (h *FollowHandler) GetFollowStatus(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse target user ID
	idStr := c.Param("userId")
	targetUserID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Get authenticated user ID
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

	// Check following status (am I following them?)
	following, err := h.socialService.IsFollowing(ctx, userID, targetUserID)
	if err != nil {
		h.log.Error("Failed to check following status",
			zap.String("user_id", userID.String()),
			zap.String("target_id", targetUserID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to check follow status")
		return
	}

	// Check followed by status (are they following me?)
	followedBy, err := h.socialService.IsFollowing(ctx, targetUserID, userID)
	if err != nil {
		h.log.Error("Failed to check followed_by status",
			zap.String("user_id", userID.String()),
			zap.String("target_id", targetUserID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to check follow status")
		return
	}

	// Check blocked status (either direction)
	blocked, err := h.socialService.IsBlocked(ctx, userID, targetUserID)
	if err != nil {
		h.log.Error("Failed to check block status",
			zap.String("user_id", userID.String()),
			zap.String("target_id", targetUserID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to check block status")
		return
	}

	// Get mute status
	muted, err := h.socialService.IsMuted(ctx, userID, targetUserID)
	if err != nil {
		h.log.Error("Failed to check mute status",
			zap.String("user_id", userID.String()),
			zap.String("target_id", targetUserID.String()),
			zap.Error(err),
		)
		// Continue without mute status on error
		muted = false
	}

	response.Success(c, gin.H{
		"following":   following,
		"followed_by": followedBy,
		"mutual":      following && followedBy,
		"muted":       muted,
		"blocked":     blocked,
	})
}

// BlockUser handles POST /api/v1/users/:id/block
//
// Authorization:
// - Any active user can block another user
// - Cannot block self
//
// Idempotent behavior:
// - No error if already blocked
// - Removes follow relationships in both directions
func (h *FollowHandler) BlockUser(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse target user ID
	idStr := c.Param("id")
	targetUserID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Get authenticated user ID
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

	// Validate: cannot block self
	if userID == targetUserID {
		response.BadRequest(c, "Cannot block yourself")
		return
	}

	// Execute block (service handles follow cleanup)
	err = h.socialService.Block(ctx, userID, targetUserID)
	if err != nil {
		h.log.Error("Failed to block user",
			zap.String("blocker_id", userID.String()),
			zap.String("blocked_id", targetUserID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to block user")
		return
	}

	response.SuccessWithMessage(c, "User blocked successfully", gin.H{
		"user_id": targetUserID,
	})
}

// UnblockUser handles DELETE /api/v1/users/:id/block
//
// Authorization:
// - Any active user can unblock another user
//
// Idempotent behavior:
// - No error if not blocking
func (h *FollowHandler) UnblockUser(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse target user ID
	idStr := c.Param("id")
	targetUserID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Get authenticated user ID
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

	// Execute unblock
	err = h.socialService.Unblock(ctx, userID, targetUserID)
	if err != nil {
		h.log.Error("Failed to unblock user",
			zap.String("blocker_id", userID.String()),
			zap.String("blocked_id", targetUserID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to unblock user")
		return
	}

	response.SuccessWithMessage(c, "User unblocked successfully", gin.H{
		"user_id": targetUserID,
	})
}

// GetBlockedUsersRequest holds the query parameters for listing blocked users.
type GetBlockedUsersRequest struct {
	Limit  int     `form:"limit" binding:"omitempty,min=1,max=50"`
	Cursor *string `form:"cursor" binding:"omitempty"`
}

// GetBlockedUsers handles GET /api/v1/blocks
//
// Returns list of user IDs that the authenticated user has blocked.
func (h *FollowHandler) GetBlockedUsers(c *gin.Context) {
	ctx := c.Request.Context()

	// Get authenticated user ID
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
	var req GetBlockedUsersRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Set default limit if not provided
	if req.Limit <= 0 {
		req.Limit = 20
	}

	// Parse cursor timestamp
	var cursorTime *time.Time
	if req.Cursor != nil && *req.Cursor != "" {
		parsedTime, err := time.Parse(time.RFC3339, *req.Cursor)
		if err == nil {
			cursorTime = &parsedTime
		}
	}

	// Get blocked users
	blocked, err := h.socialService.ListBlocked(ctx, userID, req.Limit, cursorTime)
	if err != nil {
		h.log.Error("Failed to list blocked users",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve blocked users")
		return
	}

	response.Success(c, gin.H{
		"blocked": blocked,
		"limit":   req.Limit,
	})
}

// GetAdminUserBlockedUsers handles GET /api/v1/admin/users/:id/blocks
//
// Admin visibility into a target user's blocked list for abuse investigation.
// Route middleware enforces RequireActiveAccount, RequireAdminMiddleware, and
// RequireCapability("governance.user.read").
//
// Actor/target separation:
// - Actor (calling admin) comes from the authenticated context and is used
//   only for authorization (middleware) and logging below.
// - Target comes from the :id path parameter and is the ListBlocked argument.
// - The self endpoint (GET /api/v1/blocks → GetBlockedUsers) is untouched and
//   keeps using the authenticated user as its target.
func (h *FollowHandler) GetAdminUserBlockedUsers(c *gin.Context) {
	ctx := c.Request.Context()

	// Actor: calling admin, for logging only (authorization is middleware's job).
	actorID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	// Target: requested user from the path parameter.
	targetUserID, err := middleware.GetUUIDParam(c, "id")
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Parse query parameters (same contract as the self endpoint).
	var req GetBlockedUsersRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Set default limit if not provided
	if req.Limit <= 0 {
		req.Limit = 20
	}

	// Parse cursor timestamp
	var cursorTime *time.Time
	if req.Cursor != nil && *req.Cursor != "" {
		parsedTime, err := time.Parse(time.RFC3339, *req.Cursor)
		if err == nil {
			cursorTime = &parsedTime
		}
	}

	// Read the TARGET's blocked list, never the actor's.
	blocked, err := h.socialService.ListBlocked(ctx, targetUserID, req.Limit, cursorTime)
	if err != nil {
		h.log.Error("Failed to list blocked users for admin view",
			zap.String("actor_id", actorID.String()),
			zap.String("target_user_id", targetUserID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve blocked users")
		return
	}

	response.Success(c, gin.H{
		"blocked": blocked,
		"limit":   req.Limit,
	})
}

// MuteUser handles POST /api/v1/users/:id/mute
//
// Authorization:
// - Any active user can mute another user
// - Cannot mute self
//
// Business rules:
// - Mute hides content but does NOT prevent interactions
// - Duplicate mute is safe (no error)
func (h *FollowHandler) MuteUser(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse target user ID
	idStr := c.Param("id")
	targetUserID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Get authenticated user ID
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

	// Validate: cannot mute self
	if userID == targetUserID {
		response.BadRequest(c, "Cannot mute yourself")
		return
	}

	// Execute mute
	err = h.socialService.Mute(ctx, userID, targetUserID)
	if err != nil {
		h.log.Error("Failed to mute user",
			zap.String("muter_id", userID.String()),
			zap.String("muted_id", targetUserID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to mute user")
		return
	}

	response.SuccessWithMessage(c, "User muted successfully", gin.H{
		"user_id": targetUserID,
	})
}

// UnmuteUser handles DELETE /api/v1/users/:id/mute
//
// Authorization:
// - Any active user can unmute another user
//
// Idempotent behavior:
// - No error if not muting
func (h *FollowHandler) UnmuteUser(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse target user ID
	idStr := c.Param("id")
	targetUserID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Get authenticated user ID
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

	// Execute unmute
	err = h.socialService.Unmute(ctx, userID, targetUserID)
	if err != nil {
		h.log.Error("Failed to unmute user",
			zap.String("muter_id", userID.String()),
			zap.String("muted_id", targetUserID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to unmute user")
		return
	}

	response.SuccessWithMessage(c, "User unmuted successfully", gin.H{
		"user_id": targetUserID,
	})
}

// GetMutedUsers handles GET /api/v1/mutes
//
// Returns list of user IDs that the authenticated user has muted.
func (h *FollowHandler) GetMutedUsers(c *gin.Context) {
	ctx := c.Request.Context()

	// Get authenticated user ID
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
	var req GetBlockedUsersRequest // Reuse the same struct
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Set default limit if not provided
	if req.Limit <= 0 {
		req.Limit = 20
	}

	// Parse cursor timestamp
	var cursorTime *time.Time
	if req.Cursor != nil && *req.Cursor != "" {
		parsedTime, err := time.Parse(time.RFC3339, *req.Cursor)
		if err == nil {
			cursorTime = &parsedTime
		}
	}

	// Get muted users
	muted, err := h.socialService.ListMuted(ctx, userID, req.Limit, cursorTime)
	if err != nil {
		h.log.Error("Failed to list muted users",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve muted users")
		return
	}

	response.Success(c, gin.H{
		"muted": muted,
		"limit": req.Limit,
	})
}
