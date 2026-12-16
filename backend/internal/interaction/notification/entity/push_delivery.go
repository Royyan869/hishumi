package entity

import (
	"time"

	"github.com/google/uuid"
)

// TokenPushOutcome is the per-token delivery disposition returned by the
// canonical PushService after one FCM token attempt.
type TokenPushOutcome string

const (
	TokenPushAccepted  TokenPushOutcome = "provider_accepted"
	TokenPushRetryable TokenPushOutcome = "retry_pending"
	TokenPushPermanent TokenPushOutcome = "permanently_failed"
)

// TokenPushResult describes one provider attempt for one token. MessageID is
// the FCM message identity when the provider accepted the token.
type TokenPushResult struct {
	Outcome   TokenPushOutcome
	MessageID string
	Error     string

	// InvalidToken is true when the provider identified the token itself as
	// permanently invalid/unregistered.
	InvalidToken bool
	// DeactivationFailed is true when the token was invalid but the local
	// deactivation write failed. The terminal queue row carries a durable
	// deactivation obligation until the same worker retries it successfully.
	DeactivationFailed bool
}

// PushFailureRecord is the operator-facing view of a terminal per-token push
// failure. The raw FCM token is intentionally NOT included.
type PushFailureRecord struct {
	ID             uuid.UUID
	NotificationID uuid.UUID
	RecipientID    uuid.UUID
	Notification   string
	EntityID       uuid.UUID
	Attempts       int
	LastError      string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
