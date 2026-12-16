package http

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/platform/response"
	postApp "github.com/hishumi/backend/internal/social/post/application"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// GetResourceProjection handles
//
//	GET /api/v1/resource-projections/:type/:id
//
// It is the ONE read-only lookup of a canonical ResourceProjection by DIRECT
// resource identity (type ∈ {profile, content, for_sale, auction}), used by
// surfaces that hold an identity but not a domain response carrying the
// projection — today the Share composer, which must preview exactly what the
// Feed will render after publication.
//
// CONTRACT:
//   - The viewer is the AUTHENTICATED identity from the auth middleware; a
//     viewer id is never accepted from the client.
//   - Malformed identity (unknown type / unparseable id) → 400.
//   - A missing, invisible, unpublished or otherwise unavailable target → 200
//     with the canonical TOMBSTONE envelope. Availability is NOT an error: a
//     dead target must not turn a preview into a failure, and it must not leak
//     whether a private resource exists.
//   - Genuine infrastructure failure → 500 (never a fabricated tombstone).
//
// The response body is the envelope itself, so the client parses `data` with
// the same ResourceProjection parser it uses for feed / chat / comment.
func (h *PostHandler) GetResourceProjection(c *gin.Context) {
	ctx := c.Request.Context()

	resourceType := commerceshared.ProjectionResourceType(c.Param("type"))
	if !resourceType.IsValid() {
		response.BadRequest(c, "Invalid resource type")
		return
	}
	resourceID, err := uuid.Parse(c.Param("id"))
	if err != nil || resourceID == uuid.Nil {
		response.BadRequest(c, "Invalid resource ID")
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

	identity := postApp.ResourceIdentity{Type: resourceType, ID: resourceID}

	var projection *commerceshared.ResourceProjection
	if txErr := h.db.WithTx(ctx, func(tx db.Tx) error {
		resolved, rerr := postApp.NewPostResourceProjectionResolver().ResolveIdentities(
			ctx, tx, userID, []postApp.ResourceIdentity{identity},
		)
		if rerr != nil {
			return rerr
		}
		projection = resolved[identity]
		return nil
	}); txErr != nil {
		h.log.Error("Failed to resolve resource projection",
			zap.String("viewer_id", userID.String()),
			zap.String("resource_type", string(resourceType)),
			zap.String("resource_id", resourceID.String()),
			zap.Error(txErr),
		)
		response.InternalServerError(c, "Failed to resolve resource projection")
		return
	}
	if projection == nil {
		response.InternalServerError(c, "Failed to resolve resource projection")
		return
	}

	response.Success(c, projection)
}
