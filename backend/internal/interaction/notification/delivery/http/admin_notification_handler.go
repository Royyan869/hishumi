package http

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	notificationEntity "github.com/hishumi/backend/internal/interaction/notification/entity"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// Admin inbox query vocabulary. The category filter narrows admin_work rows
// server-side; it is not the classification authority (the audience column
// is). status is read|unread|all.
type adminInboxQuery struct {
	Category string `form:"category"`
	Status   string `form:"status"`
	Limit    int    `form:"limit" binding:"omitempty,min=1,max=100"`
	Offset   int    `form:"offset" binding:"omitempty,min=0"`
}

// AdminInboxResponse is the scoped Admin Work Inbox page.
//
//   - notifications: admin_work rows for the authenticated admin only.
//   - total_count: the TRUE count of rows matching the same predicates, not
//     the page size (unlike the legacy user list contract).
//   - unread_count: scoped unread count (recipient + audience = admin_work,
//     narrowed to the same category filter) — never the global unread count.
type AdminInboxResponse struct {
	Notifications []NotificationResponse `json:"notifications"`
	TotalCount    int                    `json:"total_count"`
	UnreadCount   int                    `json:"unread_count"`
	Limit         int                    `json:"limit"`
	Offset        int                    `json:"offset"`
	Category      string                 `json:"category"`
	Status        string                 `json:"status"`
}

// adminUserID extracts the authenticated admin's user ID from context.
// Admin routes run under RequireAdminMiddleware, which requires the same
// user_id context the user notification endpoints read.
func (h *NotificationHandler) adminUserID(c *gin.Context) (uuid.UUID, bool) {
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return uuid.Nil, false
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return uuid.Nil, false
	}
	return userID, true
}

// GetAdminNotifications handles GET /api/v1/admin/notifications
//
// The canonical Admin Work Inbox: rows scoped to the authenticated admin
// (recipient_id = self) with audience = admin_work. Personal and admin_alert
// rows never match. Supports server-side category filter, read/unread/all
// status filter, and limit/offset pagination with a true total count.
func (h *NotificationHandler) GetAdminNotifications(c *gin.Context) {
	ctx := c.Request.Context()

	userID, ok := h.adminUserID(c)
	if !ok {
		return
	}

	var req adminInboxQuery
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if req.Limit <= 0 {
		req.Limit = 20
	}
	if req.Status == "" {
		req.Status = "all"
	}

	category := notificationEntity.AdminWorkCategory(req.Category)
	if req.Category != "" && !notificationEntity.ValidAdminWorkCategory(category) {
		response.BadRequest(c, "Invalid category")
		return
	}
	if req.Status != "all" && req.Status != "read" && req.Status != "unread" {
		response.BadRequest(c, "Invalid status: must be read, unread, or all")
		return
	}

	var notifications []*notificationEntity.Notification
	var total, unreadCount int
	// caps resolves once per request from the current actor's read
	// capabilities — before any domain lookup runs.
	caps := resolveWorkDomainCapabilities(c)
	var projections map[uuid.UUID]WorkStatusProjection
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		notifications, total, err = h.repo.ListAdminWork(ctx, tx, userID, category, req.Status, req.Limit, req.Offset)
		if err != nil {
			return err
		}
		unreadCount, err = h.repo.CountUnreadAdminWork(ctx, tx, userID, category)
		if err != nil {
			return err
		}
		// Read-only snapshot enrichment inside the same transaction:
		// pagination, ordering, total, and unread counts are untouched.
		projections = h.projectWorkStatuses(ctx, tx, userID, caps, notifications)
		return nil
	})
	if err != nil {
		h.log.Error("Failed to list admin work notifications",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve admin notifications")
		return
	}

	actorCards := h.hydrateNotificationActors(ctx, notifications)

	respNotifications := make([]NotificationResponse, len(notifications))
	for i, n := range notifications {
		respNotifications[i] = h.mapToResponse(n, actorCards)
		// Additive enrichment only: every admin_work row carries an explicit
		// projection state. mapToResponse (shared with user notifications)
		// is unchanged.
		if p, ok := projections[n.ID]; ok {
			projection := p
			respNotifications[i].WorkStatus = &projection
		}
	}

	response.Success(c, AdminInboxResponse{
		Notifications: respNotifications,
		TotalCount:    total,
		UnreadCount:   unreadCount,
		Limit:         req.Limit,
		Offset:        req.Offset,
		Category:      req.Category,
		Status:        req.Status,
	})
}

// GetAdminUnreadCount handles GET /api/v1/admin/notifications/unread-count
//
// Counts ONLY recipient_id = self AND audience = admin_work AND
// is_read = false. This is the scoped authority for the inbox badge.
func (h *NotificationHandler) GetAdminUnreadCount(c *gin.Context) {
	ctx := c.Request.Context()

	userID, ok := h.adminUserID(c)
	if !ok {
		return
	}

	var count int
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		count, err = h.repo.CountUnreadAdminWork(ctx, tx, userID, "")
		return err
	})
	if err != nil {
		h.log.Error("Failed to get admin unread count",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to get unread count")
		return
	}

	response.Success(c, gin.H{"count": count})
}

// MarkAllAdminAsRead handles POST /api/v1/admin/notifications/read-all
//
// Updates ONLY recipient_id = self AND audience = admin_work AND
// is_read = false. Personal and admin_alert rows are never touched. Emits
// the canonical notification.updated realtime signal only when state
// actually changed — the same state-change rule as the user endpoint.
func (h *NotificationHandler) MarkAllAdminAsRead(c *gin.Context) {
	ctx := c.Request.Context()

	userID, ok := h.adminUserID(c)
	if !ok {
		return
	}

	var unreadCount int
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		unreadBefore, err := h.repo.CountUnreadAdminWork(ctx, tx, userID, "")
		if err != nil {
			return err
		}
		if unreadBefore == 0 {
			unreadCount = 0
			return nil
		}
		if err := h.repo.MarkAllAdminWorkAsRead(ctx, tx, userID); err != nil {
			return err
		}
		unreadCount, err = h.repo.CountUnreadAdminWork(ctx, tx, userID, "")
		if err != nil {
			return err
		}
		return h.mutationEmitter.EmitStateUpdated(ctx, tx, userID)
	})
	if err != nil {
		h.log.Error("Failed to mark all admin work notifications as read",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to mark all as read")
		return
	}

	response.Success(c, gin.H{"success": true, "unread_count": unreadCount})
}
