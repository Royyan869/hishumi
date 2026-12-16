package entity

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// NotificationType represents the type of notification.
type NotificationType string

// Notification represents a user notification.
type Notification struct {
	ID          uuid.UUID
	RecipientID uuid.UUID // User who receives the notification
	Actor       Actor     // Canonical cause: user, system, or anonymized human
	Audience    Audience  // Canonical classification: who the row is FOR
	Type        NotificationType
	EntityID    uuid.UUID              // ID of the related entity (user or content)
	Data        map[string]interface{} // Additional navigation payload for mobile
	IsRead      bool
	CreatedAt   time.Time
}

// ErrNotificationNotFound is returned when a notification is not found.
type ErrNotificationNotFound struct {
	NotificationID uuid.UUID
}

func (e *ErrNotificationNotFound) Error() string {
	return fmt.Sprintf("notification not found: %s", e.NotificationID)
}

// NewNotification creates a new notification with optional data payload.
// The audience defaults to personal: the only writers that deviate are the
// explicit admin-work / admin-alert fanout paths, which set Audience on the
// returned value (or use NewNotificationWithAudience) per insert — never by
// re-deriving it from the type.
func NewNotification(recipientID uuid.UUID, actor Actor, notificationType NotificationType, entityID uuid.UUID, data map[string]interface{}) *Notification {
	return &Notification{
		ID:          uuid.New(),
		RecipientID: recipientID,
		Actor:       actor,
		Audience:    AudiencePersonal,
		Type:        notificationType,
		EntityID:    entityID,
		Data:        data,
		IsRead:      false,
		CreatedAt:   time.Now(),
	}
}

// NewNotificationWithAudience creates a new notification with an explicit
// audience. It returns an error for any audience outside the three canonical
// values; callers must not invent audiences per type.
func NewNotificationWithAudience(recipientID uuid.UUID, actor Actor, notificationType NotificationType, entityID uuid.UUID, data map[string]interface{}, audience Audience) (*Notification, error) {
	if err := audience.Validate(); err != nil {
		return nil, err
	}
	n := NewNotification(recipientID, actor, notificationType, entityID, data)
	n.Audience = audience
	return n, nil
}

// MarkAsRead marks the notification as read.
func (n *Notification) MarkAsRead() {
	n.IsRead = true
}
