package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	notificationrepo "github.com/hishumi/backend/internal/interaction/notification"
	"github.com/hishumi/backend/internal/interaction/notification/entity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// notificationColumns is the canonical projection order for every read. The
// actor columns are appended after created_at so the positional binding stays
// stable: id, recipient_id, actor_id, type, entity_id, data, is_read,
// created_at, actor_kind, actor_display, audience.
const notificationColumns = "id, recipient_id, actor_id, type, entity_id, data, is_read, created_at, actor_kind, actor_display, audience"

// rowScanner is satisfied by both pgx.Row and pgx.CollectableRow.
type rowScanner interface {
	Scan(dest ...any) error
}

// scanNotification reconstructs a Notification from the canonical projection.
func scanNotification(row rowScanner) (*entity.Notification, error) {
	var n entity.Notification
	var actorID *uuid.UUID
	var actorKind string
	var actorDisplay string
	var audience string

	err := row.Scan(
		&n.ID, &n.RecipientID, &actorID, &n.Type, &n.EntityID, &n.Data, &n.IsRead, &n.CreatedAt,
		&actorKind, &actorDisplay, &audience,
	)
	if err != nil {
		return nil, err
	}

	actor, err := entity.NewActor(entity.ActorKind(actorKind), actorID, actorDisplay)
	if err != nil {
		return nil, fmt.Errorf("scan notification actor: %w", err)
	}
	n.Actor = actor

	// Audience is a canonical authority: a stored value outside the three
	// valid values fails closed instead of silently degrading to personal.
	aud := entity.Audience(audience)
	if err := aud.Validate(); err != nil {
		return nil, fmt.Errorf("scan notification audience: %w", err)
	}
	n.Audience = aud

	if n.Data == nil {
		n.Data = make(map[string]interface{})
	}

	return &n, nil
}

// NotificationRepository implements the notification repository.
type NotificationRepository struct{}

// NewNotificationRepository creates a new NotificationRepository.
func NewNotificationRepository() notificationrepo.Repository {
	return &NotificationRepository{}
}

// Insert creates a new notification within a transaction and reports whether a
// row was actually written.
//
// Idempotent: a replay of the same (recipient_id, actor_key, type, entity_id)
// returns (uuid.Nil, false, nil). actor_key is the generated
// COALESCE(actor_id, zero) column, so dedup keeps its exact old meaning for
// visible humans and becomes deterministic for system/anonymized actors.
func (r *NotificationRepository) Insert(ctx context.Context, tx interface{}, notification *entity.Notification) (uuid.UUID, bool, error) {
	if err := notification.Actor.Validate(); err != nil {
		return uuid.Nil, false, fmt.Errorf("insert notification: %w", err)
	}

	// The canonical write default is personal: a notification built without
	// an explicit audience (zero value) persists as personal, mirroring the
	// schema DEFAULT. Any other invalid value is rejected — audiences are
	// never invented per type at the write path.
	audience := notification.Audience
	if audience == "" {
		audience = entity.AudiencePersonal
	}
	if err := audience.Validate(); err != nil {
		return uuid.Nil, false, fmt.Errorf("insert notification: %w", err)
	}

	query := `
		INSERT INTO notifications (id, recipient_id, actor_id, type, entity_id, data, is_read, created_at, actor_kind, actor_display, audience)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (recipient_id, actor_key, type, entity_id) DO NOTHING
		RETURNING id
	`

	id := notification.ID
	err := tx.(interface {
		QueryRow(ctx context.Context, query string, args ...any) pgx.Row
	}).QueryRow(
		ctx, query,
		notification.ID, notification.RecipientID, notification.Actor.StorageUserID(),
		notification.Type, notification.EntityID, notification.Data,
		notification.IsRead, notification.CreatedAt,
		string(notification.Actor.Kind()), notification.Actor.Display(),
		string(audience),
	).Scan(&id)

	if err != nil {
		// ON CONFLICT DO NOTHING returns no rows for a duplicate — the
		// canonical idempotent no-op, not a failure.
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, false, nil
		}
		return uuid.Nil, false, fmt.Errorf("insert notification failed: %w", err)
	}

	return id, true, nil
}

// GetByID retrieves a notification by ID.
func (r *NotificationRepository) GetByID(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Notification, error) {
	query := `
		SELECT ` + notificationColumns + `
		FROM notifications
		WHERE id = $1
	`

	n, err := scanNotification(tx.(interface {
		QueryRow(ctx context.Context, query string, args ...any) pgx.Row
	}).QueryRow(ctx, query, id))

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &entity.ErrNotificationNotFound{NotificationID: id}
		}
		return nil, fmt.Errorf("get notification failed: %w", err)
	}

	return n, nil
}

// ListByRecipient retrieves notifications for a recipient in deterministic
// newest-first order (created_at DESC, id DESC tiebreaker) so offset pages
// stay stable when rows share a timestamp.
func (r *NotificationRepository) ListByRecipient(ctx context.Context, tx interface{}, recipientID uuid.UUID, limit int, offset int) ([]*entity.Notification, error) {
	query := `
		SELECT ` + notificationColumns + `
		FROM notifications
		WHERE recipient_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := tx.(interface {
		Query(ctx context.Context, query string, args ...any) (pgx.Rows, error)
	}).
		Query(ctx, query, recipientID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list notifications failed: %w", err)
	}
	defer rows.Close()

	notifications, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*entity.Notification, error) {
		return scanNotification(row)
	})

	if err != nil {
		return nil, fmt.Errorf("scan notifications failed: %w", err)
	}

	return notifications, nil
}

// CountByRecipient counts every notification row for a recipient. It is the
// list total authority behind ListNotificationsResponse.total_count — never
// the page size.
func (r *NotificationRepository) CountByRecipient(ctx context.Context, tx interface{}, recipientID uuid.UUID) (int, error) {
	query := `
		SELECT COUNT(*)
		FROM notifications
		WHERE recipient_id = $1
	`

	var count int
	err := tx.(interface {
		QueryRow(ctx context.Context, query string, args ...any) pgx.Row
	}).
		QueryRow(ctx, query, recipientID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count notifications failed: %w", err)
	}

	return count, nil
}

// adminWorkFilter resolves the inbox category filter to its admin-fanout
// types. Empty category means all categories. Unknown categories are a caller
// defect and fail the query — the category vocabulary is closed.
func adminWorkFilter(category entity.AdminWorkCategory) ([]entity.NotificationType, error) {
	if category == "" {
		return nil, nil
	}
	types, ok := entity.AdminWorkCategoryTypes(category)
	if !ok {
		return nil, fmt.Errorf("list admin work notifications: unknown category %q", string(category))
	}
	return types, nil
}

// adminWorkWhere builds the shared WHERE predicate for the scoped inbox
// queries: the audience predicate is always present (it is the
// classification authority), the category type predicate narrows after it,
// and readPred ("" for none) narrows the read state. It appends the type
// argument to args and returns the predicate with positional placeholders.
func adminWorkWhere(category entity.AdminWorkCategory, readPred string, args []any) (string, []any, error) {
	types, err := adminWorkFilter(category)
	if err != nil {
		return "", nil, err
	}
	where := "recipient_id = $1 AND audience = 'admin_work'" + readPred
	if len(types) > 0 {
		strTypes := make([]string, len(types))
		for i, t := range types {
			strTypes[i] = string(t)
		}
		args = append(args, strTypes)
		where += fmt.Sprintf(" AND type = ANY($%d)", len(args))
	}
	return where, args, nil
}

// ListAdminWork retrieves the recipient-scoped Admin Work Inbox page.
//
// Only audience = admin_work rows for the recipient match — never personal,
// never admin_alert. category narrows the page to one inbox category (empty
// = all categories); readFilter is "read", "unread", or ""/"all". Ordering is
// stable newest-first (created_at DESC, id DESC tiebreaker). total counts
// every row matching the same predicates — never the page size.
func (r *NotificationRepository) ListAdminWork(ctx context.Context, tx interface{}, recipientID uuid.UUID, category entity.AdminWorkCategory, readFilter string, limit int, offset int) ([]*entity.Notification, int, error) {
	var readPred string
	switch readFilter {
	case "", "all":
		// No read predicate.
	case "read":
		readPred = " AND is_read = true"
	case "unread":
		readPred = " AND is_read = false"
	default:
		return nil, 0, fmt.Errorf("list admin work notifications: unknown status filter %q", readFilter)
	}

	where, args, err := adminWorkWhere(category, readPred, []any{recipientID})
	if err != nil {
		return nil, 0, err
	}
	countArgs := append([]any(nil), args...)
	args = append(args, limit, offset)

	listQuery := fmt.Sprintf(`
		SELECT `+notificationColumns+`
		FROM notifications
		WHERE %s
		ORDER BY created_at DESC, id DESC
		LIMIT $%d OFFSET $%d
	`, where, len(args)-1, len(args))

	rows, err := tx.(interface {
		Query(ctx context.Context, query string, args ...any) (pgx.Rows, error)
	}).
		Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list admin work notifications failed: %w", err)
	}
	defer rows.Close()

	notifications, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*entity.Notification, error) {
		return scanNotification(row)
	})
	if err != nil {
		return nil, 0, fmt.Errorf("scan admin work notifications failed: %w", err)
	}

	var total int
	err = tx.(interface {
		QueryRow(ctx context.Context, query string, args ...any) pgx.Row
	}).
		QueryRow(ctx, `SELECT COUNT(*) FROM notifications WHERE `+where, countArgs...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count admin work notifications failed: %w", err)
	}

	return notifications, total, nil
}

// CountUnreadAdminWork counts unread Admin Work Inbox rows for the recipient,
// optionally narrowed to one inbox category. It is the scoped authority for
// the inbox badge — never the global unread count.
func (r *NotificationRepository) CountUnreadAdminWork(ctx context.Context, tx interface{}, recipientID uuid.UUID, category entity.AdminWorkCategory) (int, error) {
	where, args, err := adminWorkWhere(category, " AND is_read = false", []any{recipientID})
	if err != nil {
		return 0, err
	}

	var count int
	err = tx.(interface {
		QueryRow(ctx context.Context, query string, args ...any) pgx.Row
	}).
		QueryRow(ctx, `SELECT COUNT(*) FROM notifications WHERE `+where, args...).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count unread admin work notifications failed: %w", err)
	}

	return count, nil
}

// MarkAllAdminWorkAsRead marks unread Admin Work Inbox rows as read for the
// recipient. The audience predicate scopes the update: personal and
// admin_alert rows are never touched.
func (r *NotificationRepository) MarkAllAdminWorkAsRead(ctx context.Context, tx interface{}, recipientID uuid.UUID) error {
	query := `
		UPDATE notifications
		SET is_read = true
		WHERE recipient_id = $1 AND audience = 'admin_work' AND is_read = false
	`

	_, err := tx.(interface {
		Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error)
	}).Exec(ctx, query, recipientID)
	if err != nil {
		return fmt.Errorf("mark all admin work notifications as read failed: %w", err)
	}

	return nil
}

// MarkAsRead marks a notification as read.
func (r *NotificationRepository) MarkAsRead(ctx context.Context, tx interface{}, id uuid.UUID) error {
	query := `
		UPDATE notifications
		SET is_read = true
		WHERE id = $1
	`

	result, err := tx.(interface {
		Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error)
	}).Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("mark notification as read failed: %w", err)
	}

	if result.RowsAffected() == 0 {
		return &entity.ErrNotificationNotFound{NotificationID: id}
	}

	return nil
}

// MarkAsReadByEntity marks notifications as read for a recipient by entity type and entity ID.
// This is used for cross-domain sync (e.g., chat read → chat notifications read).
// Only affects notifications matching: recipient_id, type (entityType), and entity_id.
// Idempotent: only unread matching rows flip. Returns the number of rows that
// actually flipped unread → read.
func (r *NotificationRepository) MarkAsReadByEntity(ctx context.Context, tx interface{}, recipientID uuid.UUID, entityType string, entityID uuid.UUID) (int64, error) {
	query := `
		UPDATE notifications
		SET is_read = true
		WHERE recipient_id = $1 AND type = $2 AND entity_id = $3 AND is_read = false
	`

	result, err := tx.(interface {
		Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error)
	}).Exec(ctx, query, recipientID, entityType, entityID)
	if err != nil {
		return 0, fmt.Errorf("mark notifications as read by entity failed: %w", err)
	}

	return result.RowsAffected(), nil
}

// MarkChatNotificationsReadThrough completes ONLY the chat_message
// notifications for (recipient, room) whose referenced message is at or before
// the canonical chat read boundary.
//
// The boundary is `(readAt, readMessageID)` — the same tuple the chat domain
// uses. When readMessageID is NULL the boundary is the conservative
// server-instant form (`message.created_at < readAt`), matching the unread
// predicate's strict `>` so a message at the same microsecond stays unread in
// both authorities.
//
// Using the message row instead of a previously counted snapshot is what makes
// this safe against a concurrent insert: a notification for a message after
// the boundary can never match, no matter when its row was written.
func (r *NotificationRepository) MarkChatNotificationsReadThrough(
	ctx context.Context,
	tx interface{},
	recipientID, roomID uuid.UUID,
	readAt time.Time,
	readMessageID *uuid.UUID,
) error {
	query := `
		UPDATE notifications n
		SET is_read = true
		WHERE n.recipient_id = $1
		  AND n.type = $2
		  AND n.entity_id = $3
		  AND n.is_read = false
		  AND EXISTS (
			SELECT 1
			FROM chat_messages m
			WHERE m.room_id = n.entity_id
			  AND m.id::text = n.data->>'messageId'
			  AND (
				($5::uuid IS NOT NULL
					AND (m.created_at, m.id) <= ($4::timestamptz, $5::uuid))
				OR
				($5::uuid IS NULL
					AND m.created_at < $4::timestamptz)
			  )
		  )
	`

	_, err := tx.(interface {
		Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error)
	}).Exec(ctx, query, recipientID, string(entity.TypeChatMessage), roomID, readAt, readMessageID)
	if err != nil {
		return fmt.Errorf("mark chat notifications read through boundary failed: %w", err)
	}

	return nil
}

// MarkAllAsRead marks all unread notifications for a recipient as read.
func (r *NotificationRepository) MarkAllAsRead(ctx context.Context, tx interface{}, recipientID uuid.UUID) error {
	query := `
		UPDATE notifications
		SET is_read = true
		WHERE recipient_id = $1 AND is_read = false
	`

	_, err := tx.(interface {
		Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error)
	}).Exec(ctx, query, recipientID)
	if err != nil {
		return fmt.Errorf("mark all notifications as read failed: %w", err)
	}

	return nil
}

// CountUnread counts unread notifications for a recipient.
func (r *NotificationRepository) CountUnread(ctx context.Context, tx interface{}, recipientID uuid.UUID) (int, error) {
	query := `
		SELECT COUNT(*)
		FROM notifications
		WHERE recipient_id = $1 AND is_read = false
	`

	var count int
	err := tx.(interface {
		QueryRow(ctx context.Context, query string, args ...any) pgx.Row
	}).
		QueryRow(ctx, query, recipientID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count unread notifications failed: %w", err)
	}

	return count, nil
}

// Delete deletes a notification by ID.
func (r *NotificationRepository) Delete(ctx context.Context, tx interface{}, id uuid.UUID) error {
	query := `DELETE FROM notifications WHERE id = $1`

	result, err := tx.(interface {
		Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error)
	}).Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("delete notification failed: %w", err)
	}

	if result.RowsAffected() == 0 {
		return &entity.ErrNotificationNotFound{NotificationID: id}
	}

	return nil
}

// DeletePostLikedNotification removes the post.liked notification a
// liker produced on a content. Called on UNLIKE (inside the unlike transaction)
// so a later LIKE is a new occurrence and can notify again.
// Idempotent: no error if no matching notification exists.
func (r *NotificationRepository) DeletePostLikedNotification(ctx context.Context, tx interface{}, likerID, postID uuid.UUID) error {
	query := `
		DELETE FROM notifications
		WHERE actor_id = $1 AND type = 'post.liked' AND entity_id = $2
	`

	_, err := tx.(interface {
		Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error)
	}).
		Exec(ctx, query, likerID, postID)
	if err != nil {
		return fmt.Errorf("delete post.liked notification failed: %w", err)
	}

	return nil
}

// DeleteByActorAndRecipient deletes notifications by actor ID and recipient ID for a specific type.
// This is used for social graph cleanup (unfollow, block).
// Idempotent: no error if no matching notifications exist.
func (r *NotificationRepository) DeleteByActorAndRecipient(ctx context.Context, tx interface{}, actorID, recipientID uuid.UUID, notificationType string) error {
	query := `
		DELETE FROM notifications
		WHERE actor_id = $1 AND recipient_id = $2 AND type = $3
	`

	_, err := tx.(interface {
		Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error)
	}).
		Exec(ctx, query, actorID, recipientID, notificationType)
	if err != nil {
		return fmt.Errorf("delete notifications by actor and recipient failed: %w", err)
	}

	return nil
}

// DeleteAllByActorAndRecipient deletes ALL notifications between two users (both directions).
// This is used for block operations to clean up all social notifications.
// Idempotent: no error if no matching notifications exist.
func (r *NotificationRepository) DeleteAllByActorAndRecipient(ctx context.Context, tx interface{}, userA, userB uuid.UUID) error {
	query := `
		DELETE FROM notifications
		WHERE (actor_id = $1 AND recipient_id = $2)
		   OR (actor_id = $2 AND recipient_id = $1)
	`

	_, err := tx.(interface {
		Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error)
	}).
		Exec(ctx, query, userA, userB)
	if err != nil {
		return fmt.Errorf("delete all notifications between users failed: %w", err)
	}

	return nil
}
