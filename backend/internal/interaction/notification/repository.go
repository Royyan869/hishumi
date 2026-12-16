package notification

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/interaction/notification/entity"
)

// Repository defines the interface for notification persistence.
type Repository interface {
	// Insert creates a new notification within a transaction and reports
	// whether a row was actually written.
	//
	// Idempotent: a replay of the same (recipient_id, actor_key, type,
	// entity_id) returns (uuid.Nil, false, nil).
	Insert(ctx context.Context, tx interface{}, notification *entity.Notification) (uuid.UUID, bool, error)

	// GetByID retrieves a notification by ID.
	GetByID(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Notification, error)

	// ListByRecipient retrieves notifications for a recipient.
	// Ordering is deterministic newest-first (created_at DESC, id DESC
	// tiebreaker) so offset pagination is stable when rows share a timestamp.
	ListByRecipient(ctx context.Context, tx interface{}, recipientID uuid.UUID, limit int, offset int) ([]*entity.Notification, error)

	// CountByRecipient counts every notification row for a recipient. It is
	// the list total authority behind ListNotificationsResponse.total_count —
	// never the page size.
	CountByRecipient(ctx context.Context, tx interface{}, recipientID uuid.UUID) (int, error)

	// ListAdminWork retrieves the recipient-scoped Admin Work Inbox page.
	// It matches ONLY rows with audience = admin_work for the authenticated
	// recipient — never personal, never admin_alert. category narrows the
	// page to one inbox category (empty = all categories); readFilter narrows
	// by read state ("read", "unread", or ""/"all"). Ordering is stable
	// newest-first (created_at DESC, id DESC tiebreaker). total is the true
	// count of rows matching the same predicates, not the page size.
	ListAdminWork(ctx context.Context, tx interface{}, recipientID uuid.UUID, category entity.AdminWorkCategory, readFilter string, limit int, offset int) (notifications []*entity.Notification, total int, err error)

	// CountUnreadAdminWork counts unread Admin Work Inbox rows for the
	// recipient (audience = admin_work). category narrows the count to one
	// inbox category (empty = all categories). It is the scoped authority for
	// the inbox badge — never the global unread count.
	CountUnreadAdminWork(ctx context.Context, tx interface{}, recipientID uuid.UUID, category entity.AdminWorkCategory) (int, error)

	// MarkAllAdminWorkAsRead marks unread Admin Work Inbox rows as read for
	// the recipient (audience = admin_work only). Personal and admin_alert
	// rows are never touched.
	MarkAllAdminWorkAsRead(ctx context.Context, tx interface{}, recipientID uuid.UUID) error

	// MarkAsRead marks a notification as read.
	MarkAsRead(ctx context.Context, tx interface{}, id uuid.UUID) error

	// MarkAsReadByEntity marks notifications as read for a recipient by entity type and entity ID.
	// This is used for cross-domain sync (e.g., chat read → chat notifications read).
	// Only affects notifications matching: recipient_id, entity_type, and entity_id.
	// Idempotent: only unread matching rows flip. Returns the number of rows
	// that actually flipped unread → read, so the caller can recount, emit
	// realtime, and report consistently with the other mutations.
	MarkAsReadByEntity(ctx context.Context, tx interface{}, recipientID uuid.UUID, entityType string, entityID uuid.UUID) (int64, error)

	// MarkChatNotificationsReadThrough completes ONLY the chat_message
	// notifications for (recipient, room) whose referenced message lies at or
	// before the canonical read boundary `(readAt, readMessageID)`.
	//
	// The match is done against the message identity stored in the
	// notification's data (`messageId`) AND the live chat_messages row, so a
	// notification produced for a message after the boundary — including one
	// inserted concurrently — stays unread. A notification that cannot prove
	// coverage is left unread (fail closed).
	MarkChatNotificationsReadThrough(
		ctx context.Context,
		tx interface{},
		recipientID, roomID uuid.UUID,
		readAt time.Time,
		readMessageID *uuid.UUID,
	) error

	// MarkAllAsRead marks all unread notifications for a recipient as read.
	MarkAllAsRead(ctx context.Context, tx interface{}, recipientID uuid.UUID) error

	// CountUnread counts unread notifications for a recipient.
	CountUnread(ctx context.Context, tx interface{}, recipientID uuid.UUID) (int, error)

	// Delete deletes a notification by ID.
	Delete(ctx context.Context, tx interface{}, id uuid.UUID) error

	// DeleteByActorAndRecipient deletes notifications by actor ID and recipient ID for a specific type.
	// This is used for social graph cleanup (unfollow, block).
	// Idempotent: no error if no matching notifications exist.
	DeleteByActorAndRecipient(ctx context.Context, tx interface{}, actorID, recipientID uuid.UUID, notificationType string) error

	// DeleteAllByActorAndRecipient deletes ALL notifications between two users (both directions).
	// This is used for block operations to clean up all social notifications.
	// Idempotent: no error if no matching notifications exist.
	DeleteAllByActorAndRecipient(ctx context.Context, tx interface{}, userA, userB uuid.UUID) error
}
