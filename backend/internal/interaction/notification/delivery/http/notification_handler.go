package http

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	notificationrepo "github.com/hishumi/backend/internal/interaction/notification"
	notificationEntity "github.com/hishumi/backend/internal/interaction/notification/entity"
	notificationrepoImpl "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// NotificationHandler handles HTTP requests for notification operations.
type NotificationHandler struct {
	repo notificationrepo.Repository
	db   *db.DB
	log  *zap.Logger
	// workStore performs batched canonical domain lookups for Admin Work
	// Inbox status projection (Phase 2D.1B). Optional: nil degrades every
	// projection to unavailable without failing the list.
	workStore workStatusBatchStore
	// mutationEmitter emits the canonical notification.updated realtime
	// signal inside the mutation transaction when state actually changed
	// (TASK_4.2). Optional: nil keeps REST-only behavior (test harnesses).
	mutationEmitter *notificationrepo.MutationRealtimeEmitter
}

// NewNotificationHandler creates a new NotificationHandler.
func NewNotificationHandler(
	repo notificationrepo.Repository,
	db *db.DB,
	log *zap.Logger,
) *NotificationHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &NotificationHandler{
		repo:      repo,
		db:        db,
		log:       log,
		workStore: notificationrepoImpl.NewWorkStatusStore(),
	}
}

// NewNotificationHandlerWithDefaults creates a new NotificationHandler with default repository.
func NewNotificationHandlerWithDefaults(db *db.DB, log *zap.Logger) *NotificationHandler {
	if log == nil {
		log = zap.NewNop()
	}
	repo := notificationrepoImpl.NewNotificationRepository()
	return &NotificationHandler{
		repo:      repo,
		db:        db,
		log:       log,
		workStore: notificationrepoImpl.NewWorkStatusStore(),
	}
}

// SetWorkStatusStore overrides the batch-lookup seam (test harnesses).
func (h *NotificationHandler) SetWorkStatusStore(s workStatusBatchStore) {
	h.workStore = s
}

// SetMutationRealtimeEmitter wires the canonical notification.updated
// emission point (TASK_4.2). Must be called during boot wiring (production);
// nil keeps REST-only behavior for test harnesses.
func (h *NotificationHandler) SetMutationRealtimeEmitter(e *notificationrepo.MutationRealtimeEmitter) {
	h.mutationEmitter = e
}

// NotificationResponse represents the notification response.
//
// PUBLIC BOUNDARY (Phase 2A):
//   - `actor` is the canonical NotificationActorCard. It is emitted when
//     the notification row carries a non-nil ActorID. The legacy `data.actor_id`
//     is preserved for backward compatibility with current mobile consumers
//     that read the actor UUID out of the opaque data map.
//   - `data` remains an opaque map for now — Phase 2A does NOT redesign all
//     notification payloads. Producers may still place additional context
//     in `data`; the canonical actor identity now lives in `actor`.
type NotificationResponse struct {
	ID     uuid.UUID                           `json:"id"`
	UserID uuid.UUID                           `json:"user_id"`
	Type   notificationEntity.NotificationType `json:"type"`
	Title  string                              `json:"title"`
	Body   string                              `json:"body"`
	// Audience is the canonical classification of who the row is FOR
	// (personal, admin_work, admin_alert). Clients must not re-derive it
	// from type, actor, role, or capability.
	Audience string `json:"audience"`
	// Actor is the hydrated card for a visible human actor. It is absent for
	// system and anonymized causes.
	Actor *publiccard.UserCard `json:"actor,omitempty"`
	// ActorKind is always present: "user", "system", or "anonymized".
	ActorKind string `json:"actor_kind"`
	// ActorDisplay carries the role label for anonymized actors ("Penjual",
	// "Admin", ...) and is empty for user/system actors.
	ActorDisplay string                 `json:"actor_display,omitempty"`
	Data         map[string]interface{} `json:"data,omitempty"`
	IsRead       bool                   `json:"is_read"`
	// WorkStatus is the read-only Admin Work Inbox projection (Phase 2D.1B).
	// Set for admin_work rows only; absent (omitted) on user notifications.
	// Never null when present: state is always one of available, restricted,
	// missing, or unavailable.
	WorkStatus *WorkStatusProjection `json:"work_status,omitempty"`
	CreatedAt  string                `json:"created_at"`
}

// ListNotificationsRequest holds the query parameters for listing notifications.
type ListNotificationsRequest struct {
	Limit  int `form:"limit" binding:"omitempty,min=1,max=100"`
	Offset int `form:"offset" binding:"omitempty,min=0"`
}

// ListNotificationsResponse represents the paginated list of notifications.
type ListNotificationsResponse struct {
	Notifications []NotificationResponse `json:"notifications"`
	TotalCount    int                    `json:"total_count"`
	UnreadCount   int                    `json:"unread_count"`
	Limit         int                    `json:"limit"`
	Offset        int                    `json:"offset"`
}

// isNotFound reports whether err is the canonical missing-row signal. Every
// other error is an infrastructure failure and must surface as 500 — never
// masquerade a database outage as a missing notification.
func isNotFound(err error) bool {
	var notFound *notificationEntity.ErrNotificationNotFound
	return errors.As(err, &notFound)
}

// GetNotifications handles GET /api/v1/notifications
//
// Returns paginated list of notifications for the authenticated user.
// Query parameters:
// - limit (optional): Number of results per page (default: 20, max: 100)
// - offset (optional): Number of results to skip (default: 0)
//
// total_count is the TRUE recipient total (same predicates, no page window),
// not the page size. Ordering is deterministic newest-first
// (created_at DESC, id DESC tiebreaker).
func (h *NotificationHandler) GetNotifications(c *gin.Context) {
	ctx := c.Request.Context()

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

	// Parse query parameters
	var req ListNotificationsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	// Set default limit if not provided
	if req.Limit <= 0 {
		req.Limit = 20
	}

	// Fetch the page, the TRUE total, and the unread count within one
	// transaction, so the three values describe the same snapshot.
	var notifications []*notificationEntity.Notification
	var totalCount int
	var unreadCount int
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		notifications, err = h.repo.ListByRecipient(ctx, tx, userID, req.Limit, req.Offset)
		if err != nil {
			return err
		}
		totalCount, err = h.repo.CountByRecipient(ctx, tx, userID)
		if err != nil {
			return err
		}
		unreadCount, err = h.repo.CountUnread(ctx, tx, userID)
		return err
	})

	if err != nil {
		h.log.Error("Failed to list notifications",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve notifications")
		return
	}

	// Batch-hydrate NotificationActorCards for every distinct actor in the
	// page. Single SQL via publiccard.BuildMany; no N+1. Failure is
	// non-fatal — degrades to omitting the `actor` field; `data.actor_id`
	// remains for backward compatibility.
	actorCards := h.hydrateNotificationActors(ctx, notifications)

	// Map to response DTOs
	respNotifications := make([]NotificationResponse, len(notifications))
	for i, n := range notifications {
		respNotifications[i] = h.mapToResponse(n, actorCards)
	}

	// Build response
	resp := ListNotificationsResponse{
		Notifications: respNotifications,
		TotalCount:    totalCount,
		UnreadCount:   unreadCount,
		Limit:         req.Limit,
		Offset:        req.Offset,
	}

	response.Success(c, resp)
}

// GetNotificationByID handles GET /api/v1/notifications/:id
//
// Returns the single notification owned by the authenticated user. The query
// is ownership-scoped: a missing row and a row owned by another recipient
// produce the identical 404, so existence of another user's notification is
// never disclosed. Actor hydration and field projection match the list path
// (mapToResponse); audience restrictions stay intact because the row's stored
// audience is rendered, never re-derived.
func (h *NotificationHandler) GetNotificationByID(c *gin.Context) {
	ctx := c.Request.Context()

	notificationIDStr := c.Param("id")
	notificationID, err := uuid.Parse(notificationIDStr)
	if err != nil {
		response.BadRequest(c, "Invalid notification ID")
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

	var notif *notificationEntity.Notification
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		notif, err = h.repo.GetByID(ctx, tx, notificationID)
		return err
	})
	if err != nil {
		if isNotFound(err) {
			response.NotFound(c, "Notification not found")
			return
		}
		h.log.Error("Failed to retrieve notification",
			zap.String("user_id", userID.String()),
			zap.String("notification_id", notificationID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve notification")
		return
	}
	if notif.RecipientID != userID {
		response.NotFound(c, "Notification not found")
		return
	}

	actorCards := h.hydrateNotificationActors(ctx, []*notificationEntity.Notification{notif})

	response.Success(c, h.mapToResponse(notif, actorCards))
}

// mapToResponse converts a Notification entity to a response DTO.
// Generates title and body based on notification type.
// Uses the Data field from the entity for navigation payload.
//
// actorCards is the batch-hydrated NotificationActorCard map keyed by
// actor user_id. When present and matching, the canonical `actor` field is
// emitted; the legacy `data.actor_id` remains for backward compatibility.
func (h *NotificationHandler) mapToResponse(
	n *notificationEntity.Notification,
	actorCards map[uuid.UUID]publiccard.UserCard,
) NotificationResponse {
	title, body := h.getNotificationContent(n.Type, n.Data, n.Audience)

	// Use the Data field from the entity if available, otherwise build minimal data
	data := n.Data
	if data == nil {
		data = make(map[string]interface{})
	}

	// Legacy data.actor_id remains for visible human actors only — system and
	// anonymized causes are described by actor_kind/actor_display, never by a
	// nil identity smuggled into the data map.
	if n.Actor.IsUser() {
		if _, ok := data["actor_id"]; !ok {
			data["actor_id"] = n.Actor.UserID().String()
		}
	}
	if _, ok := data["entity_id"]; !ok {
		data["entity_id"] = n.EntityID.String()
	}

	resp := NotificationResponse{
		ID:           n.ID,
		UserID:       n.RecipientID,
		Type:         n.Type,
		Title:        title,
		Body:         body,
		Audience:     audienceOrDefault(n.Audience),
		ActorKind:    string(n.Actor.Kind()),
		ActorDisplay: n.Actor.Display(),
		Data:         data,
		IsRead:       n.IsRead,
		CreatedAt:    n.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}

	// Canonical NotificationActorCard. Only emit when a visible human actor was
	// hydrated; system/anonymized notifications leave `actor` absent.
	if actorCards != nil && n.Actor.IsUser() {
		if card, ok := actorCards[n.Actor.UserID()]; ok {
			resp.Actor = &card
		}
	}

	return resp
}

// audienceOrDefault renders the DTO audience. Persisted rows always carry a
// valid audience (schema NOT NULL + enum); in-memory entities built without
// one predate the classification and read as the canonical default.
func audienceOrDefault(a notificationEntity.Audience) string {
	if a == "" {
		return notificationEntity.AudiencePersonal.String()
	}
	return a.String()
}

// hydrateNotificationActors batch-loads NotificationActorCards for every
// distinct ActorID across the notification page. Single SQL via
// publiccard.BuildMany; no N+1. Returns an empty (non-nil) map on failure
// so the caller can degrade to the legacy `data.actor_id`-only shape.
func (h *NotificationHandler) hydrateNotificationActors(
	ctx context.Context,
	notifications []*notificationEntity.Notification,
) map[uuid.UUID]publiccard.UserCard {
	if len(notifications) == 0 {
		return map[uuid.UUID]publiccard.UserCard{}
	}
	ids := make([]uuid.UUID, 0, len(notifications))
	seen := make(map[uuid.UUID]struct{}, len(notifications))
	for _, n := range notifications {
		if !n.Actor.IsUser() {
			continue
		}
		actorID := n.Actor.UserID()
		if _, ok := seen[actorID]; ok {
			continue
		}
		seen[actorID] = struct{}{}
		ids = append(ids, actorID)
	}
	if len(ids) == 0 {
		return map[uuid.UUID]publiccard.UserCard{}
	}
	var cards map[uuid.UUID]publiccard.UserCard
	if err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		cards, err = publiccard.BuildMany(ctx, tx, ids)
		return err
	}); err != nil {
		h.log.Warn("notification: actor hydration failed; degrading to data.actor_id only",
			zap.Int("actor_count", len(ids)),
			zap.Error(err))
		return map[uuid.UUID]publiccard.UserCard{}
	}
	return cards
}

// getNotificationContent returns title and body for a given notification type.
// These match the mobile expectations for notification rendering.
//
// audience selects the admin-work copy for shared types whose admin fanout
// carries a different wording than the personal copy (withdrawal.requested,
// seller.verification.submitted). It never classifies: the caller passes the
// row's stored audience.
func (h *NotificationHandler) getNotificationContent(notificationType notificationEntity.NotificationType, data map[string]interface{}, audience notificationEntity.Audience) (title, body string) {
	// B1: single canonical content authority in the entity package. The
	// worker (push title/body) and this read path (inbox list) render
	// identical copy from the same (type, data, audience) input.
	return notificationEntity.NotificationContent(notificationType, data, audience)
}

// MarkNotificationAsRead handles POST /api/v1/notifications/{id}/read
//
// Marks a specific notification as read for the authenticated user.
func (h *NotificationHandler) MarkNotificationAsRead(c *gin.Context) {
	ctx := c.Request.Context()

	// Get notification ID from URL
	notificationIDStr := c.Param("id")
	notificationID, err := uuid.Parse(notificationIDStr)
	if err != nil {
		response.BadRequest(c, "Invalid notification ID")
		return
	}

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

	// Mark as read, recount unread, and emit the canonical realtime
	// state-change signal — all within the SAME transaction, so the returned
	// count is the canonical post-mutation state and the event exists iff
	// the mutation commits. CountUnread is the one and only unread-count
	// authority. The notification.updated event is emitted ONLY when the
	// row actually flipped unread→read (state-change rule, TASK_4.2).
	var unreadCount int
	var stateChanged bool
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// Verify notification belongs to user
		notif, err := h.repo.GetByID(ctx, tx, notificationID)
		if err != nil {
			return err
		}
		if notif.RecipientID != userID {
			return &notificationEntity.ErrNotificationNotFound{NotificationID: notificationID}
		}
		stateChanged = !notif.IsRead
		if err := h.repo.MarkAsRead(ctx, tx, notificationID); err != nil {
			return err
		}
		unreadCount, err = h.repo.CountUnread(ctx, tx, userID)
		if err != nil {
			return err
		}
		if stateChanged {
			if err := h.mutationEmitter.EmitStateUpdated(ctx, tx, userID); err != nil {
				return err
			}
		}
		return nil
	})

	if err != nil {
		if isNotFound(err) {
			response.NotFound(c, "Notification not found")
			return
		}
		h.log.Error("Failed to mark notification as read",
			zap.String("user_id", userID.String()),
			zap.String("notification_id", notificationID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to mark notification as read")
		return
	}

	response.Success(c, gin.H{"success": true, "unread_count": unreadCount})
}

// MarkAllAsRead handles POST /api/v1/notifications/read-all
//
// Marks all notifications as read for the authenticated user.
func (h *NotificationHandler) MarkAllAsRead(c *gin.Context) {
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

	// Mark all as read, recount unread, and emit ONE canonical realtime
	// state-change signal — all within the SAME transaction. The event is
	// emitted only if there was at least one unread notification (state
	// actually changed); mark-all over an already-cleared inbox emits
	// nothing. Never one event per affected row (TASK_4.2).
	var unreadCount int
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		unreadBefore, err := h.repo.CountUnread(ctx, tx, userID)
		if err != nil {
			return err
		}
		if unreadBefore == 0 {
			// No-op: nothing to mark, no state change, no event.
			unreadCount = 0
			return nil
		}
		if err := h.repo.MarkAllAsRead(ctx, tx, userID); err != nil {
			return err
		}
		unreadCount, err = h.repo.CountUnread(ctx, tx, userID)
		if err != nil {
			return err
		}
		return h.mutationEmitter.EmitStateUpdated(ctx, tx, userID)
	})

	if err != nil {
		h.log.Error("Failed to mark all notifications as read",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to mark all as read")
		return
	}

	response.Success(c, gin.H{"success": true, "unread_count": unreadCount})
}

// MarkAsReadByEntityRequest holds the request body for marking notifications as read by entity.
type MarkAsReadByEntityRequest struct {
	EntityType string `json:"entity_type" binding:"required"` // e.g., "chat_message"
	EntityID   string `json:"entity_id" binding:"required"`   // UUID of the entity
}

// MarkAsReadByEntity handles POST /api/v1/notifications/read-by-entity
//
// Marks notifications as read for a specific entity type and entity ID.
// This is used for cross-domain sync (e.g., chat read → chat notifications read).
// Only affects notifications matching: recipient_id, type (entityType), and entity_id.
// Idempotent: repeated calls flip nothing further. Returns the canonical
// post-mutation unread_count, and emits exactly one notification.updated
// realtime event in the same transaction when rows actually changed.
func (h *NotificationHandler) MarkAsReadByEntity(c *gin.Context) {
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

	// Parse request body
	var req MarkAsReadByEntityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	// Parse entity ID as UUID
	entityID, err := uuid.Parse(req.EntityID)
	if err != nil {
		response.BadRequest(c, "Invalid entity ID")
		return
	}

	// Map frontend entity type to notification type
	// Frontend sends "chat" → backend expects "chat_message"
	notificationType := req.EntityType
	if req.EntityType == "chat" {
		notificationType = string(notificationEntity.TypeChatMessage)
	}

	// Mark as read within transaction, recount the canonical unread count, and
	// emit the canonical realtime state-change signal — all in the SAME
	// transaction. The event is emitted only when rows actually flipped
	// unread → read (state-change rule, TASK_4.2); a no-op (zero affected
	// rows) emits nothing and still reports the authoritative count.
	var unreadCount int
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		affected, err := h.repo.MarkAsReadByEntity(ctx, tx, userID, notificationType, entityID)
		if err != nil {
			return err
		}
		unreadCount, err = h.repo.CountUnread(ctx, tx, userID)
		if err != nil {
			return err
		}
		if affected > 0 {
			if err := h.mutationEmitter.EmitStateUpdated(ctx, tx, userID); err != nil {
				return err
			}
		}
		return nil
	})

	if err != nil {
		h.log.Error("Failed to mark notifications as read by entity",
			zap.String("user_id", userID.String()),
			zap.String("entity_type", req.EntityType),
			zap.String("entity_id", req.EntityID),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to mark notifications as read")
		return
	}

	response.Success(c, gin.H{"success": true, "unread_count": unreadCount})
}

// GetUnreadCount handles GET /api/v1/notifications/unread-count
//
// Returns the count of unread notifications for the authenticated user.
func (h *NotificationHandler) GetUnreadCount(c *gin.Context) {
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

	// Get unread count within transaction
	var count int
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		count, err = h.repo.CountUnread(ctx, tx, userID)
		return err
	})

	if err != nil {
		h.log.Error("Failed to get unread count",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to get unread count")
		return
	}

	response.Success(c, gin.H{"count": count})
}

// DeleteNotification handles DELETE /api/v1/notifications/{id}
//
// Deletes a specific notification for the authenticated user.
func (h *NotificationHandler) DeleteNotification(c *gin.Context) {
	ctx := c.Request.Context()

	// Get notification ID from URL
	notificationIDStr := c.Param("id")
	notificationID, err := uuid.Parse(notificationIDStr)
	if err != nil {
		response.BadRequest(c, "Invalid notification ID")
		return
	}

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

	// Delete, recount unread, and emit the canonical realtime state-change
	// signal — all within the SAME TRANSACTION. Deleting an existing
	// notification always changes the recipient's notification state (the
	// list changes; the count changes when the row was unread), so a
	// successful delete always emits exactly one event; a delete of a
	// missing notification fails before any event (TASK_4.2).
	var unreadCount int
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		// Verify notification belongs to user before deleting
		notif, err := h.repo.GetByID(ctx, tx, notificationID)
		if err != nil {
			return err
		}
		if notif.RecipientID != userID {
			return &notificationEntity.ErrNotificationNotFound{NotificationID: notificationID}
		}
		if err := h.repo.Delete(ctx, tx, notificationID); err != nil {
			return err
		}
		unreadCount, err = h.repo.CountUnread(ctx, tx, userID)
		if err != nil {
			return err
		}
		return h.mutationEmitter.EmitStateUpdated(ctx, tx, userID)
	})

	if err != nil {
		if isNotFound(err) {
			response.NotFound(c, "Notification not found")
			return
		}
		h.log.Error("Failed to delete notification",
			zap.String("user_id", userID.String()),
			zap.String("notification_id", notificationID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to delete notification")
		return
	}

	response.Success(c, gin.H{"success": true, "unread_count": unreadCount})
}

// ============================================================================
// FLUTTER-COMPATIBLE ENDPOINTS
// ============================================================================
// Note: there are no notification settings/preferences endpoints. The Flutter
// app exposes a read-only settings placeholder and never calls a preferences
// API; preference DTOs and stubs were removed in B2.
