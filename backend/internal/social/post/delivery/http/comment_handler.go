package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/governance/verification/publickyc"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/response"
	likeentity "github.com/hishumi/backend/internal/social/like/entity"
	likerepo "github.com/hishumi/backend/internal/social/like/infrastructure/repository"
	postApp "github.com/hishumi/backend/internal/social/post/application"
	"github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// CommentHandler handles HTTP requests for comment operations.
type CommentHandler struct {
	commentService *postApp.CommentService
	postService    *postApp.PostService
	roleChecker    auth.RoleChecker
	db             *db.DB
	log            *zap.Logger
}

// NewCommentHandler creates a new CommentHandler.
func NewCommentHandler(
	commentService *postApp.CommentService,
	postService *postApp.PostService,
	extra ...any,
) *CommentHandler {
	handler := &CommentHandler{
		commentService: commentService,
		postService:    postService,
	}

	switch len(extra) {
	case 2:
		if v, ok := extra[0].(*db.DB); ok {
			handler.db = v
		}
		if v, ok := extra[1].(*zap.Logger); ok {
			handler.log = v
		}
	default:
		// Partial wiring in unit tests: assign by type, any arity.
		for _, arg := range extra {
			switch v := arg.(type) {
			case auth.RoleChecker:
				handler.roleChecker = v
			case *db.DB:
				handler.db = v
			case *zap.Logger:
				handler.log = v
			}
		}
	}

	if handler.log == nil {
		handler.log = zap.NewNop()
	}
	return handler
}

// CreateCommentRequest holds the request body for creating a comment.
// Body is required unless media (foto+video) is provided — foto+video max 5 (4 image +1 video).
type CreateCommentRequest struct {
	Body     string                `json:"body"`
	ParentID *string               `json:"parent_id,omitempty"`
	Media    []CommentMediaRequest `json:"media,omitempty"`
	// Mentions carries explicit autocomplete selections only. Offsets are
	// Unicode code points into Body with half-open ranges. Username is never
	// identity authority.
	Mentions []MentionOccurrenceInput `json:"mentions,omitempty"`
}

// toMentionOccurrenceInputs converts the wire occurrence shape into the
// application input. A nil slice stays nil (field absent), while an explicit
// empty array stays a non-nil empty slice (clear operation on update).
func toMentionOccurrenceInputs(mentions []MentionOccurrenceInput) []postApp.MentionOccurrenceInput {
	if mentions == nil {
		return nil
	}
	out := make([]postApp.MentionOccurrenceInput, 0, len(mentions))
	for _, mention := range mentions {
		out = append(out, postApp.MentionOccurrenceInput{
			UserID:      mention.UserID,
			StartOffset: mention.StartOffset,
			EndOffset:   mention.EndOffset,
		})
	}
	return out
}

// CommentMediaRequest carries a presigned S3 media attachment for a comment.
type CommentMediaRequest struct {
	StorageKey string  `json:"storage_key" binding:"required"`
	MediaURL   string  `json:"media_url" binding:"required"`
	MediaType  string  `json:"media_type" binding:"required,oneof=image video"`
	Position   int     `json:"position"`
	ByteSize   *int64  `json:"byte_size,omitempty"`
	Blurhash   *string `json:"blurhash,omitempty"`
	DurationMs *int    `json:"duration_ms,omitempty"`
	Width      *int    `json:"width,omitempty"`
	Height     *int    `json:"height,omitempty"`
}

// CreateComment handles POST /api/v1/posts/{id}/comments
//
// Authorization:
// - Any active user can comment
// - Cannot comment on deleted content
//
// Requires Idempotency-Key header for safe retries.
func (h *CommentHandler) CreateComment(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse content ID
	idStr := c.Param("id")
	postID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid content ID")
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

	// Extract Idempotency-Key header
	idempotencyKey := c.GetHeader("Idempotency-Key")
	if idempotencyKey == "" {
		response.BadRequest(c, "Idempotency-Key header required")
		return
	}

	// Parse request body strictly: unknown fields (including the obsolete
	// target_id/target_type/mentioned_user_ids) are not an alternate contract.
	var req CreateCommentRequest
	if err := bindStrictPostJSON(c, &req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	// Parse parent_id if provided
	var parentID *uuid.UUID
	if req.ParentID != nil && *req.ParentID != "" {
		parsedID, err := uuid.Parse(*req.ParentID)
		if err != nil {
			response.BadRequest(c, "Invalid parent ID")
			return
		}
		parentID = &parsedID
	}

	// Canonical authorization for comment creation — visibility and the
	// bidirectional block rule (fail-closed) — lives in
	// CommentService.AddComment. Do not duplicate it here.

	// Validate body/media: at least one required (foto+video support)
	if req.Body == "" && len(req.Media) == 0 {
		response.BadRequest(c, "body or media is required")
		return
	}
	if len(req.Media) > 5 {
		response.BadRequest(c, "max 5 media per comment")
		return
	}
	mediaInputs := make([]postApp.CommentMediaInput, 0, len(req.Media))
	for i, m := range req.Media {
		mt := entity.MediaType(m.MediaType)
		if mt != entity.MediaTypeImage && mt != entity.MediaTypeVideo {
			response.BadRequest(c, "invalid media_type")
			return
		}
		if m.StorageKey == "" || m.MediaURL == "" {
			response.BadRequest(c, "storage_key and media_url required")
			return
		}
		if m.Width != nil && *m.Width <= 0 {
			response.BadRequest(c, "width must be positive when provided")
			return
		}
		if m.Height != nil && *m.Height <= 0 {
			response.BadRequest(c, "height must be positive when provided")
			return
		}
		if m.DurationMs != nil && *m.DurationMs < 0 {
			response.BadRequest(c, "duration_ms must be non-negative when provided")
			return
		}
		if mt == entity.MediaTypeVideo && m.DurationMs != nil && *m.DurationMs == 0 {
			response.BadRequest(c, "video duration_ms must be positive when provided")
			return
		}
		mediaInputs = append(mediaInputs, postApp.CommentMediaInput{
			StorageKey: m.StorageKey,
			MediaURL:   m.MediaURL,
			MediaType:  mt,
			Position:   i,
			ByteSize:   m.ByteSize,
			Blurhash:   m.Blurhash,
			DurationMs: m.DurationMs,
			Width:      m.Width,
			Height:     m.Height,
		})
	}

	// Execute create within transaction
	var newComment *entity.Comment
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		mentions := toMentionOccurrenceInputs(req.Mentions)
		if len(mediaInputs) > 0 {
			newComment, err = h.commentService.AddCommentWithMedia(ctx, tx, userID, postID, req.Body, parentID, idempotencyKey, mentions, mediaInputs)
		} else {
			newComment, err = h.commentService.AddComment(ctx, tx, userID, postID, req.Body, parentID, idempotencyKey, mentions)
		}
		return err
	})

	if err != nil {
		h.log.Error("Failed to create comment",
			zap.String("post_id", postID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)

		// Check for specific errors
		if invalidErr, ok := err.(*entity.ErrInvalidComment); ok {
			response.BadRequest(c, invalidErr.Error())
			return
		}
		if errors.Is(err, entity.ErrInvalidMentionOccurrence) {
			response.Error(c, http.StatusBadRequest, "INVALID_MENTION_OCCURRENCE", err.Error())
			return
		}
		if errors.Is(err, entity.ErrIdempotencyConflict) {
			response.Error(c, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "Idempotency key already used for a different operation")
			return
		}

		response.InternalServerError(c, "Failed to create comment")
		return
	}

	// C-RESP — POST returns the canonical snake_case CommentResponse (same
	// wire shape as the list endpoint), never the raw entity.
	createdResponse, responseErr := h.buildCreateCommentResponse(ctx, userID, newComment)
	if responseErr != nil {
		h.log.Error("Failed to hydrate created comment mentions",
			zap.String("comment_id", newComment.ID.String()),
			zap.Error(responseErr),
		)
		response.InternalServerError(c, "Failed to create comment")
		return
	}
	response.Created(c, createdResponse)
}

// buildCreateCommentResponse hydrates the canonical CommentResponse for a
// freshly created or idempotently replayed comment. C-RESP: create endpoints
// return the same snake_case wire shape as the list endpoint, with the
// embedded author card and — for commerce references — the viewer-aware
// resource projection resolved by the canonical projection authority.
func (h *CommentHandler) buildCreateCommentResponse(ctx context.Context, viewerID uuid.UUID, comment *entity.Comment) (*postApp.CommentResponse, error) {
	projection := h.resolveCommentReferenceProjection(ctx, viewerID, comment)

	var username, lifecycle string
	var avatarURL *string
	var isKYCVerified bool
	info := h.fetchCommentAuthorsInfo(ctx, map[uuid.UUID]bool{comment.AuthorID: true})
	if info != nil {
		if author := info[comment.AuthorID]; author != nil {
			username = author.Username
			avatarURL = author.AvatarURL
			lifecycle = author.Lifecycle
			isKYCVerified = author.IsKYCVerified
		}
	}

	// Foto+video and mentions: hydrate both in one transaction for the single
	// comment. Mention projection reads only mention_occurrences. Media stays
	// best-effort, but a Mention projection failure fails the response: a
	// successful Comment payload must never silently omit canonical Mention.
	var media []*entity.CommentMedia
	var mentionViews map[uuid.UUID][]postApp.MentionOccurrenceView
	if err := h.db.WithTx(ctx, func(tx db.Tx) error {
		if m, err := h.commentService.GetCommentMediaBatch(ctx, tx, []uuid.UUID{comment.ID}); err == nil {
			media = m[comment.ID]
		}
		mv, err := h.commentService.GetCommentMentionBatch(ctx, tx, []uuid.UUID{comment.ID})
		if err != nil {
			return err
		}
		mentionViews = mv
		return nil
	}); err != nil {
		return nil, err
	}

	resp := postApp.NewCommentResponseWithMedia(comment, projection, media, username, avatarURL, lifecycle)
	if resp.Author != nil {
		resp.Author.IsKYCVerified = isKYCVerified
	}
	if len(mentionViews[comment.ID]) > 0 {
		resp.Mentions = postApp.MentionOccurrenceResponses(mentionViews[comment.ID])
	}
	return resp, nil
}

// DeleteComment handles DELETE /api/v1/comments/{id}
//
// Authorization:
// - Public HTTP delete is author-only
// - Moderator removal is handled separately by the moderation worker
// - Soft delete only
func (h *CommentHandler) DeleteComment(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse comment ID
	idStr := c.Param("id")
	commentID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid comment ID")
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

	// Execute delete within transaction
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.commentService.DeleteComment(ctx, tx, commentID, userID)
	})

	if err != nil {
		// Classification from the error TYPE (sentinels), never a string
		// match: the service signals the ownership rule with
		// auth.ErrOwnerRequired (→ 403) and a missing row with
		// entity.ErrCommentNotFound (→ 404). Genuine repository/transaction
		// failures carry neither sentinel and stay 5xx.
		if errors.Is(err, auth.ErrOwnerRequired) {
			response.Forbidden(c, "Only the comment author can delete this comment")
			return
		}
		if errors.Is(err, entity.ErrCommentNotFound) {
			response.NotFound(c, "Comment not found")
			return
		}

		h.log.Error("Failed to delete comment",
			zap.String("comment_id", commentID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to delete comment")
		return
	}

	response.SuccessWithMessage(c, "Comment deleted successfully", nil)
}

// UpdateCommentRequest holds body for edit.
// Mentions is optional: omitted means "leave mentions unchanged", an empty
// array means "clear every occurrence", and a populated array atomically
// replaces the stored occurrence set.
type UpdateCommentRequest struct {
	Body     string                   `json:"body" binding:"required"`
	Mentions []MentionOccurrenceInput `json:"mentions"`
}

// UpdateComment handles PUT /api/v1/comments/{id}
func (h *CommentHandler) UpdateComment(c *gin.Context) {
	ctx := c.Request.Context()
	idStr := c.Param("id")
	commentID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid comment ID")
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
	var req UpdateCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	var updated *entity.Comment
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var svcErr error
		mentions := toMentionOccurrenceInputs(req.Mentions)
		updated, svcErr = h.commentService.UpdateComment(ctx, tx, commentID, userID, req.Body, mentions)
		return svcErr
	})
	if err != nil {
		status, message := classifyCommentUpdateError(err)
		switch status {
		case http.StatusBadRequest:
			response.BadRequest(c, message)
		case http.StatusUnauthorized:
			response.Unauthorized(c, message)
		case http.StatusForbidden:
			response.Forbidden(c, message)
		case http.StatusNotFound:
			response.NotFound(c, message)
		default:
			h.log.Error("Failed to update comment",
				zap.String("comment_id", commentID.String()),
				zap.String("user_id", userID.String()),
				zap.Error(err),
			)
			response.InternalServerError(c, message)
		}
		return
	}
	updatedResponse, responseErr := h.buildCreateCommentResponse(ctx, userID, updated)
	if responseErr != nil {
		h.log.Error("Failed to hydrate updated comment mentions",
			zap.String("comment_id", updated.ID.String()),
			zap.Error(responseErr),
		)
		response.InternalServerError(c, "Failed to update comment")
		return
	}
	response.Success(c, updatedResponse)
}

// classifyCommentUpdateError maps a CommentService.UpdateComment error to its
// canonical HTTP status and a client-safe message using error IDENTITY, never
// error text. Typed errors are matched with errors.As and sentinels with
// errors.Is, so classification survives %w wrapping at any depth.
//
// Contract:
//   - invalid input                          → 400
//   - unauthenticated / invalid caller UUID  → 401
//   - not the comment author                 → 403
//   - missing or already-deleted comment     → 404
//   - anything unclassified (infrastructure) → 500
func classifyCommentUpdateError(err error) (int, string) {
	switch {
	case errors.Is(err, auth.ErrInvalidCaller), errors.Is(err, auth.ErrUnauthorized):
		return http.StatusUnauthorized, "User not authenticated"
	case errors.Is(err, auth.ErrOwnerRequired):
		return http.StatusForbidden, "Access denied"
	case errors.Is(err, entity.ErrCommentNotFound):
		return http.StatusNotFound, "Comment not found"
	case errors.Is(err, entity.ErrInvalidMentionOccurrence):
		return http.StatusBadRequest, "Invalid mention occurrence"
	}
	var invalidErr *entity.ErrInvalidComment
	if errors.As(err, &invalidErr) {
		return http.StatusBadRequest, invalidErr.Error()
	}
	return http.StatusInternalServerError, "Failed to update comment"
}

// buildCommentEngagement merges batched engagement aggregates into one
// engagement object for a comment. Nil maps mean that aggregate failed and
// leave their field nil (unavailable, hidden — never zero); a missing key in
// a successful map is a genuine zero. Returns nil when nothing is available,
// so the engagement key is omitted from the response.
func buildCommentEngagement(
	commentID uuid.UUID,
	likeCounts map[uuid.UUID]int,
	replyCounts map[uuid.UUID]int,
	likedIDs map[uuid.UUID]bool,
	authenticated bool,
) *postApp.CommentEngagement {
	var engagement *postApp.CommentEngagement
	ensure := func() *postApp.CommentEngagement {
		if engagement == nil {
			engagement = &postApp.CommentEngagement{}
		}
		return engagement
	}
	if likeCounts != nil {
		n := likeCounts[commentID]
		ensure().LikeCount = &n
	}
	if replyCounts != nil {
		n := replyCounts[commentID]
		ensure().ReplyCount = &n
	}
	if authenticated && likedIDs != nil {
		b := likedIDs[commentID]
		ensure().IsLiked = &b
	}
	return engagement
}

// ListCommentsRequest holds the query parameters for forSale comments.
type ListCommentsRequest struct {
	Limit  int    `form:"limit" binding:"omitempty,min=1,max=50"`
	Cursor string `form:"cursor"`
}

// ListComments handles GET /api/v1/posts/{id}/comments
//
// Query parameters:
// - limit (optional): Number of results per page (default: 20, max: 50)
// - cursor (optional): ISO timestamp for cursor-based pagination
//
// Returns paginated list of non-deleted comments for the content.
// Cursor-based pagination: next_cursor returned in response if more results exist.
// For commerce-reference comments, includes lightweight resource preview (id, title, price, media_urls).
// For all comments, includes embedded author info (name, username, avatar) for proper UI rendering.
// Block filtering: authenticated viewers will not see comments from users they blocked or who blocked them.
// Anonymous viewers see all comments unfiltered.
func (h *CommentHandler) ListComments(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse content ID
	idStr := c.Param("id")
	postID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid content ID")
		return
	}

	// Extract optional viewer ID for block filtering. List is public so auth is
	// not required; we extract it opportunistically when the token is present.
	var viewerID *uuid.UUID
	if userIDVal, exists := c.Get("user_id"); exists {
		if uid, ok := userIDVal.(uuid.UUID); ok {
			viewerID = &uid
		}
	}

	// Parse query parameters
	var req ListCommentsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Set default limit if not provided
	if req.Limit <= 0 {
		req.Limit = 20
	}

	// Execute list within transaction.
	// Canonical: NO ACCESS TO PARENT = NO ACCESS TO ITS COMMENTS.
	// Enforce viewer-aware visibility (public/followers_only/private) + hidden/deleted + block + author lifecycle.
	// Admin moderation bypass only for hidden/deleted moderation gate, not for visibility/block.
	var parentNotVisible bool
	var comments []*entity.Comment
	var nextCursor string
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		viewerUUID := uuid.Nil
		if viewerID != nil {
			viewerUUID = *viewerID
		}
		// Viewer-aware access check — same authority as GET /posts/:id.
		// 1) hidden/deleted/author-lifecycle gate via GetPostPublic (fail-closed)
		// 2) visibility gate via GetPostVisibleToViewer (owner/public/followers_only/private)
		// 3) block gate via handler parity (feed/profile/detail)
		if _, visErr := h.postService.GetPostVisibleToViewer(ctx, tx, viewerUUID, postID); visErr != nil {
			// Allow admin to view hidden/deleted parent's comments (moderation surface) but NOT to bypass visibility.
			// Check if failure is moderation-only (hidden/deleted) and caller is admin.
			if parentPost, pErr := h.postService.GetPost(ctx, tx, postID); pErr == nil && (parentPost.Status == entity.StatusDeleted || parentPost.IsHidden) {
				isAdmin := false
				if viewerID != nil {
					isAdmin, _ = h.roleChecker.IsAdmin(ctx, *viewerID)
				}
				if isAdmin {
					// Admin sees hidden/deleted parent's comments — proceed
				} else {
					parentNotVisible = true
					return nil
				}
			} else {
				// Visibility or block or author lifecycle failure — fail closed for everyone (including admin)
				parentNotVisible = true
				return nil
			}
		}
		// Block parity: if viewer blocked author or vice versa, deny comments list.
		if viewerID != nil {
			var authorID uuid.UUID
			if aErr := tx.QueryRow(ctx, `SELECT author_id FROM posts WHERE id=$1`, postID).Scan(&authorID); aErr == nil && authorID != viewerUUID {
				var blocked bool
				if bErr := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_blocks WHERE (blocker_id=$1 AND blocked_id=$2) OR (blocker_id=$2 AND blocked_id=$1))`, viewerUUID, authorID).Scan(&blocked); bErr == nil && blocked {
					parentNotVisible = true
					return nil
				}
			}
		}

		var err error
		comments, nextCursor, err = h.commentService.ListComments(ctx, tx, postID, req.Limit, req.Cursor)
		return err
	})

	if parentNotVisible {
		response.NotFound(c, "Post not found")
		return
	}

	// Apply bidirectional block filter for authenticated viewers. Anonymous
	// viewers always see the full unfiltered list. Fail-open: if the block
	// query itself errors, we log and return the unfiltered list rather than
	// surfacing an error. Pagination note: filtered results may be fewer than
	// limit; next_cursor from the repository is still forwarded so the client
	// can continue paginating.
	if err == nil && viewerID != nil {
		comments = h.filterBlockedComments(ctx, *viewerID, comments)
	}

	if err != nil {
		h.log.Error("Failed to list comments",
			zap.String("post_id", postID.String()),
			zap.Int("limit", req.Limit),
			zap.String("cursor", req.Cursor),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve comments")
		return
	}

	// Build enriched response with canonical resource projections and author info
	commentResponses := make([]*postApp.CommentResponse, 0, len(comments))

	// Collect commerce reference targets (identity only) and author IDs.
	authorIDsMap := make(map[uuid.UUID]bool)
	targetByComment := make(map[uuid.UUID]postApp.ResourceIdentity, len(comments))
	targets := make([]postApp.ResourceIdentity, 0, len(comments))
	for _, comment := range comments {
		if target, ok := commentReferenceTarget(comment); ok {
			targetByComment[comment.ID] = target
			targets = append(targets, target)
		}
		authorIDsMap[comment.AuthorID] = true
	}

	// Resolve the viewer-aware envelope (LIVE payload or TOMBSTONE) for every
	// referenced commerce target in one batch through the canonical projection
	// authority — the same answer chat, content detail, feed and search give.
	viewer := uuid.Nil
	if viewerID != nil {
		viewer = *viewerID
	}
	projections := make(map[postApp.ResourceIdentity]*commerceshared.ResourceProjection, len(targets))
	if len(targets) > 0 {
		if perr := h.db.WithTx(ctx, func(tx db.Tx) error {
			resolved, rerr := postApp.NewPostResourceProjectionResolver().ResolveIdentities(ctx, tx, viewer, targets)
			if rerr != nil {
				return rerr
			}
			projections = resolved
			return nil
		}); perr != nil {
			// Fail closed: without an envelope the comment renders as plain text
			// instead of falling back to a stale snapshot preview.
			h.log.Warn("Failed to resolve comment reference projections", zap.Error(perr))
		}
	}

	// Fetch author info for all comment authors
	authorInfoMap := h.fetchCommentAuthorsInfo(ctx, authorIDsMap)

	// Foto+video and mentions: one batch transaction / one projection query
	// each for the whole page (never per-comment).
	commentIDs := make([]uuid.UUID, 0, len(comments))
	for _, c := range comments {
		commentIDs = append(commentIDs, c.ID)
	}
	mediaMap := map[uuid.UUID][]*entity.CommentMedia{}
	mentionViewsMap := map[uuid.UUID][]postApp.MentionOccurrenceView{}
	if len(commentIDs) > 0 {
		if hydrateErr := h.db.WithTx(ctx, func(tx db.Tx) error {
			if m, err := h.commentService.GetCommentMediaBatch(ctx, tx, commentIDs); err == nil {
				mediaMap = m
			}
			mv, err := h.commentService.GetCommentMentionBatch(ctx, tx, commentIDs)
			if err != nil {
				return err
			}
			mentionViewsMap = mv
			return nil
		}); hydrateErr != nil {
			// A successful Comment page must never silently omit canonical
			// Mention data. Projection failure is an infrastructure failure.
			h.log.Error("Failed to hydrate comment mentions",
				zap.Int("comment_count", len(commentIDs)),
				zap.Error(hydrateErr),
			)
			response.InternalServerError(c, "Failed to retrieve comments")
			return
		}
	}

	// Comment engagement (batch, fail-open): like counts, direct reply counts,
	// and viewer liked IDs for the whole page in a single transaction (at most
	// 3 queries, never per-row). Each aggregate fails independently and is
	// logged; a failed aggregate leaves its field nil (never zero) while
	// successful aggregates are kept. No snapshot parity with the list query
	// is claimed — READ COMMITTED gives per-statement snapshots only.
	var likeCounts map[uuid.UUID]int
	var replyCounts map[uuid.UUID]int
	var likedIDs map[uuid.UUID]bool
	if len(commentIDs) > 0 {
		// Reply counts are computed for top-level comments only: replies
		// always report zero ("no further reply hierarchy", max depth = 1).
		topLevelIDs := make([]uuid.UUID, 0, len(commentIDs))
		for _, comment := range comments {
			if comment.ParentID == nil {
				topLevelIDs = append(topLevelIDs, comment.ID)
			}
		}
		if engErr := h.db.WithTx(ctx, func(tx db.Tx) error {
			commentRepo := postrepo.NewCommentRepository()
			likeRepo := likerepo.NewTargetLikeRepository()
			if m, err := likeRepo.CountLikesBatch(ctx, tx, likeentity.TargetTypeComment, commentIDs); err != nil {
				h.log.Warn("Failed to batch count comment likes, omitting likeCount",
					zap.Int("comment_count", len(commentIDs)),
					zap.Error(err),
				)
			} else {
				likeCounts = m
			}
			if m, err := commentRepo.CountDirectRepliesBatch(ctx, tx, topLevelIDs); err != nil {
				h.log.Warn("Failed to batch count direct replies, omitting replyCount",
					zap.Int("comment_count", len(commentIDs)),
					zap.Error(err),
				)
			} else {
				replyCounts = m
			}
			if viewerID != nil {
				if m, err := likeRepo.GetLikedIDsBatch(ctx, tx, *viewerID, likeentity.TargetTypeComment, commentIDs); err != nil {
					h.log.Warn("Failed to batch resolve viewer liked comments, omitting isLiked",
						zap.Error(err),
					)
				} else {
					likedIDs = m
				}
			}
			return nil
		}); engErr != nil {
			// Fail-open: the transaction itself failed — all fields stay nil
			// and the list still renders without engagement.
			h.log.Warn("Failed to hydrate comment engagement, omitting engagement",
				zap.Int("comment_count", len(commentIDs)),
				zap.Error(engErr),
			)
		}
	}

	// Build comment responses
	for _, comment := range comments {
		var projection *commerceshared.ResourceProjection
		if target, ok := targetByComment[comment.ID]; ok {
			projection = projections[target]
		}

		// Get author info
		authorInfo := authorInfoMap[comment.AuthorID]
		var authorUsername, authorLifecycle string
		var authorAvatarURL *string
		var authorIsKYCVerified bool
		if authorInfo != nil {
			authorUsername = authorInfo.Username
			authorAvatarURL = authorInfo.AvatarURL
			authorLifecycle = authorInfo.Lifecycle
			authorIsKYCVerified = authorInfo.IsKYCVerified
		}

		resp := postApp.NewCommentResponseWithMedia(
			comment,
			projection,
			mediaMap[comment.ID],
			authorUsername,
			authorAvatarURL,
			authorLifecycle,
		)
		if resp.Author != nil {
			resp.Author.IsKYCVerified = authorIsKYCVerified
		}
		if len(mentionViewsMap[comment.ID]) > 0 {
			resp.Mentions = postApp.MentionOccurrenceResponses(mentionViewsMap[comment.ID])
		}
		resp.Engagement = buildCommentEngagement(comment.ID, likeCounts, replyCounts, likedIDs, viewerID != nil)
		commentResponses = append(commentResponses, resp)
	}

	// Build response with next_cursor
	result := gin.H{
		"comments": commentResponses,
		"limit":    req.Limit,
	}
	if nextCursor != "" {
		result["next_cursor"] = nextCursor
	}

	response.Success(c, result)
}

// isParentPostPubliclyListable reports whether a content entity is visible
// enough for its comments to be publicly served. Mirrors the legacy gate in
// GET /posts/:id (post_handler.go): deleted or hidden (admin-moderated)
// content is not publicly accessible. This is a pure function — admin bypass
// is enforced by the caller (ListComments handler) before invoking.
//
// SC-3 regression lock: any change to this predicate must be reflected in
// TestIsParentPostPubliclyListable in comment_list_s4_test.go.
func isParentPostPubliclyListable(post *entity.Post) bool {
	return post.Status != entity.StatusDeleted && !post.IsHidden
}

// CommentAuthorInfo holds author information for comments.
//
// E3.2 — Lifecycle field carries the coarsened public lifecycle state for
// the comment author, sourced from users.account_status + users.deleted_at
// and materialised via viewercontext.CoarsenLifecycle in Go (NEVER in SQL).
// Empty string when not hydrated. Non-empty values are constrained to the
// canonical public lifecycle vocabulary: "active", "unavailable",
// "removed".
type CommentAuthorInfo struct {
	Username      string
	AvatarURL     *string
	Lifecycle     string
	IsKYCVerified bool
}

// fetchCommentAuthorsInfo fetches author info for all comment authors
// Uses a single query with ANY clause for efficiency
func (h *CommentHandler) fetchCommentAuthorsInfo(ctx context.Context, authorIDs map[uuid.UUID]bool) map[uuid.UUID]*CommentAuthorInfo {
	if len(authorIDs) == 0 {
		return nil
	}

	// Build slice of IDs for ANY clause
	ids := make([]uuid.UUID, 0, len(authorIDs))
	for id := range authorIDs {
		ids = append(ids, id)
	}

	// Query all author info in a single query.
	// PRIVACY: public comment identity is username only. p.full_name is KYC/private
	// data and MUST NOT be emitted on this surface.
	//
	// S4 — deleted_at IS NULL filter removed so soft-deleted authors are
	// returned with is_deleted=true. CoarsenLifecycle maps them to "removed".
	// This does NOT change comment visibility; only the author card lifecycle
	// field changes from empty-string (missing map entry) to "removed".
	query := `
		SELECT
			u.id,
			COALESCE(p.username, '') as username,
			p.avatar_url,
			u.account_status,
			(u.deleted_at IS NOT NULL) AS is_deleted
		FROM users u
		LEFT JOIN user_profiles p ON u.id = p.user_id
		WHERE u.id = ANY($1)
	`

	rows, err := h.db.Pool().Query(ctx, query, ids)
	if err != nil {
		h.log.Warn("Failed to fetch comment authors info", zap.Error(err))
		return nil
	}
	defer rows.Close()

	result := make(map[uuid.UUID]*CommentAuthorInfo)
	for rows.Next() {
		var userID uuid.UUID
		var username string
		var avatarURL *string
		var accountStatus string
		var isDeleted bool

		if err := rows.Scan(&userID, &username, &avatarURL, &accountStatus, &isDeleted); err != nil {
			h.log.Warn("Failed to scan author info", zap.Error(err))
			continue
		}

		// Coarsen raw lifecycle truth via the canonical site. The raw
		// account_status enum never leaves this layer. With deleted_at IS NULL
		// removed (S4), isDeleted can now be true for soft-deleted authors,
		// yielding lifecycle="removed". Suspended/banned authors yield
		// "unavailable"; all others yield "active".
		lifecycle := string(viewercontext.CoarsenLifecycle(accountStatus, isDeleted))

		result[userID] = &CommentAuthorInfo{
			Username:  username,
			AvatarURL: avatarURL,
			Lifecycle: lifecycle,
		}
	}

	// Canonical public KYC projection: one batch read for the whole page.
	// A projection failure leaves the safe default (false) and is logged; the
	// comment identity itself is already hydrated from its own query.
	if verified, err := publickyc.LoadVerified(ctx, h.db.Pool(), ids); err == nil {
		for userID, info := range result {
			info.IsKYCVerified = verified[userID]
		}
	} else {
		h.log.Warn("Failed to load comment author KYC projection", zap.Error(err))
	}

	return result
}

// commentReferenceTarget maps a comment's stored reference identity onto the
// canonical direct-resource identity. The reference carries identity only —
// display data is never read from it; it comes from the projection authority.
func commentReferenceTarget(comment *entity.Comment) (postApp.ResourceIdentity, bool) {
	if !comment.IsCommerceReference() || comment.Reference == nil {
		return postApp.ResourceIdentity{}, false
	}

	var resourceType commerceshared.ProjectionResourceType
	switch comment.Reference.TargetType {
	case entity.ShareTargetTypeForSale:
		resourceType = commerceshared.ProjectionResourceTypeForSale
	case entity.ShareTargetTypeAuction:
		resourceType = commerceshared.ProjectionResourceTypeAuction
	default:
		return postApp.ResourceIdentity{}, false
	}

	id, err := uuid.Parse(comment.Reference.TargetID)
	if err != nil {
		return postApp.ResourceIdentity{}, false
	}
	return postApp.ResourceIdentity{Type: resourceType, ID: id}, true
}

// resolveCommentReferenceProjection resolves the envelope for a single
// comment's reference (create/update responses), through the same authority
// the list surface uses. A resolution failure fails closed to no envelope,
// never to a snapshot.
func (h *CommentHandler) resolveCommentReferenceProjection(
	ctx context.Context,
	viewerID uuid.UUID,
	comment *entity.Comment,
) *commerceshared.ResourceProjection {
	target, ok := commentReferenceTarget(comment)
	if !ok {
		return nil
	}

	var projection *commerceshared.ResourceProjection
	if err := h.db.WithTx(ctx, func(tx db.Tx) error {
		resolved, err := postApp.NewPostResourceProjectionResolver().ResolveIdentities(
			ctx, tx, viewerID, []postApp.ResourceIdentity{target},
		)
		if err != nil {
			return err
		}
		projection = resolved[target]
		return nil
	}); err != nil {
		h.log.Warn("Failed to resolve comment reference projection",
			zap.String("comment_id", comment.ID.String()),
			zap.Error(err),
		)
		return nil
	}
	return projection
}

// filterBlockedComments resolves the bidirectional block set for viewerID
// against comment authors, then delegates to applyCommentBlockFilter.
// Fail-open: block query errors are logged and the unfiltered slice is returned.
//
// Pagination note: the returned slice may be shorter than the original; the
// caller forwards next_cursor from the repository so the client can keep
// paginating through remaining unblocked results.
func (h *CommentHandler) filterBlockedComments(
	ctx context.Context,
	viewerID uuid.UUID,
	comments []*entity.Comment,
) []*entity.Comment {
	if len(comments) == 0 {
		return comments
	}

	// Collect unique author IDs.
	seen := make(map[uuid.UUID]bool, len(comments))
	authorIDs := make([]uuid.UUID, 0, len(comments))
	for _, c := range comments {
		if !seen[c.AuthorID] {
			seen[c.AuthorID] = true
			authorIDs = append(authorIDs, c.AuthorID)
		}
	}

	// Single bulk query: find which candidate author IDs are in a bidirectional
	// block relationship with the viewer.
	rows, err := h.db.Pool().Query(ctx, `
		SELECT DISTINCT
			CASE
				WHEN blocker_id = $1 THEN blocked_id
				ELSE blocker_id
			END AS blocked_author
		FROM user_blocks
		WHERE (blocker_id = $1 AND blocked_id = ANY($2))
		   OR (blocker_id = ANY($2) AND blocked_id = $1)
	`, viewerID, authorIDs)
	if err != nil {
		h.log.Warn("block filter query failed, returning unfiltered comments", zap.Error(err))
		return comments
	}
	defer rows.Close()

	blockedSet := make(map[uuid.UUID]bool)
	for rows.Next() {
		var blockedAuthorID uuid.UUID
		if err := rows.Scan(&blockedAuthorID); err != nil {
			h.log.Warn("failed to scan blocked author ID in comment filter", zap.Error(err))
			continue
		}
		blockedSet[blockedAuthorID] = true
	}
	if rows.Err() != nil {
		h.log.Warn("block filter row iteration error, returning unfiltered comments", zap.Error(rows.Err()))
		return comments
	}

	return applyCommentBlockFilter(comments, blockedSet)
}

// applyCommentBlockFilter removes comments whose author is in blockedSet.
// Package-level for unit-testability. Returns the original slice unchanged
// when blockedSet is empty.
func applyCommentBlockFilter(comments []*entity.Comment, blockedSet map[uuid.UUID]bool) []*entity.Comment {
	if len(blockedSet) == 0 {
		return comments
	}
	filtered := make([]*entity.Comment, 0, len(comments))
	for _, c := range comments {
		if !blockedSet[c.AuthorID] {
			filtered = append(filtered, c)
		}
	}
	return filtered
}

// CreateCommerceReferenceCommentRequest holds the request body for creating a
// commerce reference comment. Media is optional: a product share may carry
// foto+video on the same row (one tap = one comment).
type CreateCommerceReferenceCommentRequest struct {
	ResourceReference *CreateCommerceReferenceRequest `json:"resource_reference" binding:"required"`
	Body              string                          `json:"body,omitempty"`
	Media             []CommentMediaRequest           `json:"media,omitempty"`
	// Mentions carries explicit autocomplete selections only, with the same
	// occurrence contract as the normal Comment create path.
	Mentions []MentionOccurrenceInput `json:"mentions,omitempty"`
}

// CreateCommerceReferenceRequest carries the typed commerce identity only.
// Display data is resolved from the backend projection authority, never copied
// from the client.
type CreateCommerceReferenceRequest struct {
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
}

// CreateCommerceReferenceComment handles POST /api/v1/posts/{id}/comments/reference
//
// Authorization:
// - The caller must have active seller capability (auth.RoleChecker)
// - The referenced For Sale / Auction must belong to the caller
// - Backend validates commerce resource existence and displayability
//
// Requires Idempotency-Key header for safe retries.
func (h *CommentHandler) CreateCommerceReferenceComment(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse content ID
	idStr := c.Param("id")
	postID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid content ID")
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

	// Seller capability is the canonical market-authority gate. It is read
	// from the backend RoleChecker (active subscription + seller profile +
	// operational account), never from client payload.
	if h.roleChecker == nil {
		response.InternalServerError(c, "Seller capability checker not configured")
		return
	}
	hasSellerCapability, capErr := h.roleChecker.HasActiveSellerCapability(ctx, userID)
	if capErr != nil {
		h.log.Error("Failed to verify seller capability",
			zap.String("user_id", userID.String()),
			zap.Error(capErr),
		)
		response.InternalServerError(c, "Failed to verify seller capability")
		return
	}
	if !hasSellerCapability {
		response.MarketAuthorityRequired(c, "Active seller subscription required to attach a commerce reference")
		return
	}

	// Extract Idempotency-Key header
	idempotencyKey := c.GetHeader("Idempotency-Key")
	if idempotencyKey == "" {
		response.BadRequest(c, "Idempotency-Key header required")
		return
	}

	// Parse request body strictly: the reference contract is identity-only and
	// unknown fields (preview, legacy ids, aliases) are rejected.
	var req CreateCommerceReferenceCommentRequest
	if err := bindStrictPostJSON(c, &req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	// Validate resource_reference
	if req.ResourceReference == nil {
		response.BadRequest(c, "resource_reference is required")
		return
	}

	resourceType := entity.ResourceType(req.ResourceReference.ResourceType)
	if !resourceType.IsValid() {
		response.BadRequest(c, "Invalid resource_type")
		return
	}

	if !resourceType.CanDirectCommerceInsert() {
		response.BadRequest(c, "Only For Sale or auction resource types are supported for commerce reference comments")
		return
	}

	// Validate resource ID format
	resourceID, err := uuid.Parse(req.ResourceReference.ResourceID)
	if err != nil {
		response.BadRequest(c, "Invalid resource_id format")
		return
	}

	// Validate media: same foto+video 5 max (4 image +1 video) as normal comments.
	if len(req.Media) > 5 {
		response.BadRequest(c, "max 5 media per comment")
		return
	}
	mediaInputs := make([]postApp.CommentMediaInput, 0, len(req.Media))
	for i, m := range req.Media {
		mt := entity.MediaType(m.MediaType)
		if mt != entity.MediaTypeImage && mt != entity.MediaTypeVideo {
			response.BadRequest(c, "invalid media_type")
			return
		}
		if m.StorageKey == "" || m.MediaURL == "" {
			response.BadRequest(c, "storage_key and media_url required")
			return
		}
		if m.Width != nil && *m.Width <= 0 {
			response.BadRequest(c, "width must be positive when provided")
			return
		}
		if m.Height != nil && *m.Height <= 0 {
			response.BadRequest(c, "height must be positive when provided")
			return
		}
		if m.DurationMs != nil && *m.DurationMs < 0 {
			response.BadRequest(c, "duration_ms must be non-negative when provided")
			return
		}
		if mt == entity.MediaTypeVideo && m.DurationMs != nil && *m.DurationMs == 0 {
			response.BadRequest(c, "video duration_ms must be positive when provided")
			return
		}
		mediaInputs = append(mediaInputs, postApp.CommentMediaInput{
			StorageKey: m.StorageKey,
			MediaURL:   m.MediaURL,
			MediaType:  mt,
			Position:   i,
			ByteSize:   m.ByteSize,
			Blurhash:   m.Blurhash,
			DurationMs: m.DurationMs,
			Width:      m.Width,
			Height:     m.Height,
		})
	}

	// Prepare input with canonical commerce identity.
	input := postApp.CommerceReferenceInput{
		TargetID:     postID,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Media:        mediaInputs,
		Mentions:     toMentionOccurrenceInputs(req.Mentions),
	}

	// Add optional body
	if req.Body != "" {
		body := req.Body
		input.Body = &body
	}

	// Execute create within transaction
	var newComment *entity.Comment
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		newComment, err = h.commentService.AddCommerceReferenceComment(ctx, tx, userID, input, idempotencyKey)
		return err
	})

	if err != nil {
		h.log.Error("Failed to create commerce reference comment",
			zap.String("post_id", postID.String()),
			zap.String("resource_id", req.ResourceReference.ResourceID),
			zap.String("resource_type", req.ResourceReference.ResourceType),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)

		// Check for specific errors
		if errors.Is(err, entity.ErrResourceNotOwned) {
			response.Forbidden(c, "Only the owner of the commerce resource can attach it to a comment")
			return
		}
		if _, ok := err.(*entity.ErrInvalidComment); ok {
			response.BadRequest(c, "Invalid request")
			return
		}
		if errors.Is(err, entity.ErrInvalidMentionOccurrence) {
			response.Error(c, http.StatusBadRequest, "INVALID_MENTION_OCCURRENCE", err.Error())
			return
		}
		if errors.Is(err, entity.ErrIdempotencyConflict) {
			response.Error(c, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "Idempotency key already used for a different operation")
			return
		}

		response.InternalServerError(c, "Failed to create commerce reference comment")
		return
	}

	// C-RESP — POST .../comments/reference returns the canonical snake_case
	// CommentResponse, consistent with the normal-comment create and list.
	createdResponse, responseErr := h.buildCreateCommentResponse(ctx, userID, newComment)
	if responseErr != nil {
		h.log.Error("Failed to hydrate commerce-reference comment mentions",
			zap.String("comment_id", newComment.ID.String()),
			zap.Error(responseErr),
		)
		response.InternalServerError(c, "Failed to create commerce reference comment")
		return
	}
	response.Created(c, createdResponse)
}
