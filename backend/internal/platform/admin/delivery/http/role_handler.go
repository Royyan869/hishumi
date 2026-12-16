package http

import (
	"context"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/logger"
	"github.com/hishumi/backend/internal/platform/response"
	"go.uber.org/zap"
)

// RoleSetter is the narrow consumer-side contract for the canonical role
// mutation authority. *auth.RoleCheckerDB implements it; the general
// auth.RoleChecker read interface is deliberately not extended.
type RoleSetter interface {
	SetRole(ctx context.Context, callerID, userID uuid.UUID, role string) error
}

// Compile-time proof that the canonical role mutation authority satisfies the
// narrow delivery contract.
var _ RoleSetter = (*auth.RoleCheckerDB)(nil)

// RoleHandler handles admin role assignment requests.
type RoleHandler struct {
	roleSetter RoleSetter
	log        *logger.Logger
}

// NewRoleHandler creates a RoleHandler backed by the canonical role setter.
func NewRoleHandler(roleSetter RoleSetter, log *logger.Logger) *RoleHandler {
	return &RoleHandler{
		roleSetter: roleSetter,
		log:        log,
	}
}

// SetRoleRequest holds the request payload for PUT /api/v1/admin/users/:id/role.
type SetRoleRequest struct {
	Role string `json:"role" binding:"required"`
}

// SetRole handles PUT /api/v1/admin/users/:id/role.
//
// Route middleware enforces RequireActiveAccount + RequireAdminMiddleware +
// RequireCapability("governance.role.assign"); the handler repeats the
// capability check as defense-in-depth even if middleware is bypassed.
// Role vocabulary and self-escalation policy are enforced by the canonical
// auth.RoleCheckerDB.SetRole authority; this handler maps those refusals to
// the existing HTTP error contract.
func (h *RoleHandler) SetRole(c *gin.Context) {
	ctx := c.Request.Context()

	actor := middleware.GetActorFromContext(c)
	if actor == nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	if !actor.HasCapability("governance.role.assign") {
		response.Forbidden(c, "Insufficient permissions: governance.role.assign required")
		return
	}

	callerIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	callerID, ok := callerIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	targetUserID, err := middleware.GetUUIDParam(c, "id")
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	var req SetRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, fmt.Sprintf("Invalid request: %v", err))
		return
	}

	if h == nil || h.roleSetter == nil {
		response.InternalServerError(c, "Role checker not available")
		return
	}

	if err := h.roleSetter.SetRole(ctx, callerID, targetUserID, req.Role); err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidRole):
			response.BadRequest(c, "Invalid role: "+req.Role)
		case errors.Is(err, auth.ErrSelfEscalation):
			h.logError(c, "Self-escalation attempt blocked", nil)
			response.Forbidden(c, "Cannot assign elevated role to yourself")
		default:
			h.logError(c, "Failed to set user role", err)
			response.InternalServerError(c, "Failed to update user role")
		}
		return
	}

	response.Success(c, gin.H{
		"user_id": targetUserID,
		"role":    req.Role,
		"message": fmt.Sprintf("User role updated to %s", req.Role),
	})
}

func (h *RoleHandler) logError(c *gin.Context, msg string, err error) {
	if h.log != nil {
		h.log.Error(msg, zap.Error(err))
	} else {
		fmt.Printf("[ERROR] %s: %v\n", msg, err)
	}
}
