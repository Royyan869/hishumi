package http

// Owner-scoped Post Trash HTTP surface.
//
//   GET    /api/v1/me/posts/trash       -> list own owner-deleted Posts
//   POST   /api/v1/posts/:id/restore    -> restore within the 30-day window
//   DELETE /api/v1/posts/:id/permanent  -> delete permanently from Trash
//
// Ownership is always the authenticated token identity from context. No
// author/user id is accepted from the client.

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// TrashPostResponse is one Post in the owner's Trash.
//
// PostResponse carries the same wire shape used by the profile/feed card
// (caption, media, lifecycle). DeletedAt/ExpiresAt are retention facts derived
// from posts.deleted_at — there is no stored deadline column.
type TrashPostResponse struct {
	PostResponse
	DeletedAt string `json:"deleted_at"`
	ExpiresAt string `json:"expires_at"`
}

// TrashPostListResponse is the paginated Trash envelope.
type TrashPostListResponse struct {
	Data       []TrashPostResponse `json:"data"`
	NextCursor *string             `json:"next_cursor"`
	HasMore    bool                `json:"has_more"`
}

// ListTrashPosts handles GET /api/v1/me/posts/trash.
func (h *PostHandler) ListTrashPosts(c *gin.Context) {
	ctx := c.Request.Context()

	userID, ok := trashCallerID(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	limit := 20
	if s := c.Query("limit"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 50 {
		limit = 50
	}
	cursor := c.Query("cursor")

	if cursor != "" {
		parts := strings.SplitN(cursor, "|", 2)
		if len(parts) != 2 {
			response.BadRequest(c, "Invalid cursor format")
			return
		}
		if _, err := time.Parse(time.RFC3339Nano, parts[0]); err != nil {
			response.BadRequest(c, "Invalid cursor: invalid timestamp")
			return
		}
		if _, err := uuid.Parse(parts[1]); err != nil {
			response.BadRequest(c, "Invalid cursor: invalid ID")
			return
		}
	}

	var (
		posts      []*entity.Post
		nextCursor string
		items      []TrashPostResponse
	)
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var listErr error
		posts, nextCursor, listErr = h.postService.ListTrash(ctx, tx, userID, limit, cursor)
		if listErr != nil {
			return listErr
		}

		items = make([]TrashPostResponse, 0, len(posts))
		for _, post := range posts {
			media, mediaErr := h.postService.GetPostMedia(ctx, tx, post.ID)
			if mediaErr != nil {
				// Media is display enrichment; one bad row must not hide the
				// rest of the Trash.
				h.log.Warn("trash media fetch failed",
					zap.String("post_id", post.ID.String()),
					zap.Error(mediaErr),
				)
				media = []*entity.PostMedia{}
			}

			item := TrashPostResponse{PostResponse: ToPostResponse(post, media)}
			if post.DeletedAt != nil {
				item.DeletedAt = post.DeletedAt.Format(time.RFC3339)
				item.ExpiresAt = post.DeletedAt.Add(entity.TrashRetention).Format(time.RFC3339)
			}
			items = append(items, item)
		}
		return nil
	})
	if err != nil {
		h.log.Error("Failed to list trash",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to fetch trash")
		return
	}

	var nextCursorPtr *string
	if nextCursor != "" {
		nextCursorPtr = &nextCursor
	}

	response.Success(c, TrashPostListResponse{
		Data:       items,
		NextCursor: nextCursorPtr,
		HasMore:    nextCursor != "",
	})
}

// RestorePost handles POST /api/v1/posts/:id/restore.
func (h *PostHandler) RestorePost(c *gin.Context) {
	ctx := c.Request.Context()

	postID, ok := trashPostID(c)
	if !ok {
		return
	}
	userID, ok := trashCallerID(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.postService.RestorePost(ctx, tx, userID, postID)
	})
	if err != nil {
		h.respondTrashMutationError(c, "restore", postID, userID, err)
		return
	}

	response.SuccessWithMessage(c, "Post restored successfully", gin.H{
		"post_id": postID,
	})
}

// PermanentlyDeletePost handles DELETE /api/v1/posts/:id/permanent.
func (h *PostHandler) PermanentlyDeletePost(c *gin.Context) {
	ctx := c.Request.Context()

	postID, ok := trashPostID(c)
	if !ok {
		return
	}
	userID, ok := trashCallerID(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.postService.PermanentlyDeletePost(ctx, tx, userID, postID)
	})
	if err != nil {
		h.respondTrashMutationError(c, "permanent delete", postID, userID, err)
		return
	}

	response.SuccessWithMessage(c, "Post permanently deleted", gin.H{
		"post_id": postID,
	})
}

func trashCallerID(c *gin.Context) (uuid.UUID, bool) {
	value, exists := c.Get("user_id")
	if !exists {
		return uuid.Nil, false
	}
	id, ok := value.(uuid.UUID)
	if !ok || id == uuid.Nil {
		return uuid.Nil, false
	}
	return id, true
}

func trashPostID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid content ID")
		return uuid.Nil, false
	}
	return id, true
}

func (h *PostHandler) respondTrashMutationError(
	c *gin.Context,
	action string,
	postID uuid.UUID,
	userID uuid.UUID,
	err error,
) {
	switch {
	case errors.Is(err, auth.ErrOwnerRequired):
		response.Forbidden(c, "You can only modify your own post")
	case errors.Is(err, entity.ErrPostNotFound):
		response.NotFound(c, "Post not found")
	case errors.Is(err, entity.ErrPostDeletedByModeration):
		response.Forbidden(c, "Post was removed by moderation and cannot be restored")
	case errors.Is(err, entity.ErrTrashRetentionExpired):
		response.Error(c, http.StatusGone, "TRASH_RETENTION_EXPIRED", "Trash retention period has expired")
	case errors.Is(err, entity.ErrPostNotDeleted):
		response.Error(c, http.StatusConflict, "CONTENT_NOT_IN_TRASH", "Post is not in trash")
	default:
		h.log.Error("Failed to "+action+" post",
			zap.String("post_id", postID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to "+action+" post")
	}
}
