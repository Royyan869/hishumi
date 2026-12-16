package entity

import (
	"time"

	"github.com/google/uuid"
)

// GreetingTone is the voice of an agent's first reply.
type GreetingTone string

const (
	GreetingToneFriendly     GreetingTone = "friendly"
	GreetingToneProfessional GreetingTone = "professional"
	GreetingToneCasual       GreetingTone = "casual"
)

// IsValidGreetingTone reports whether the tone is canonical.
func IsValidGreetingTone(tone GreetingTone) bool {
	switch tone {
	case GreetingToneFriendly, GreetingToneProfessional, GreetingToneCasual:
		return true
	default:
		return false
	}
}

// QuickReplyCategory is the operational grouping of a canned agent response.
// These are template buckets, not ticket categories.
type QuickReplyCategory string

const (
	QuickReplyCategoryAcknowledgment  QuickReplyCategory = "acknowledgment"
	QuickReplyCategoryCheckingOrder   QuickReplyCategory = "checking_order"
	QuickReplyCategoryCheckingPayment QuickReplyCategory = "checking_payment"
	QuickReplyCategoryResolved        QuickReplyCategory = "resolved"
	QuickReplyCategoryFollowUp        QuickReplyCategory = "follow_up"
	QuickReplyCategoryClosing         QuickReplyCategory = "closing"
	QuickReplyCategoryEscalation      QuickReplyCategory = "escalation"
)

// IsValidQuickReplyCategory reports whether the category is canonical.
func IsValidQuickReplyCategory(category QuickReplyCategory) bool {
	switch category {
	case QuickReplyCategoryAcknowledgment,
		QuickReplyCategoryCheckingOrder,
		QuickReplyCategoryCheckingPayment,
		QuickReplyCategoryResolved,
		QuickReplyCategoryFollowUp,
		QuickReplyCategoryClosing,
		QuickReplyCategoryEscalation:
		return true
	default:
		return false
	}
}

// GreetingTemplate is an agent's selectable first-reply voice.
type GreetingTemplate struct {
	ID        uuid.UUID
	Tone      GreetingTone
	Locale    string
	Body      string
	SortOrder int
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// QuickReplyTemplate is a selectable canned agent response.
type QuickReplyTemplate struct {
	ID        uuid.UUID
	Category  QuickReplyCategory
	Locale    string
	Body      string
	SortOrder int
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SupportTemplates is the canonical response-template snapshot.
type SupportTemplates struct {
	Greetings    []*GreetingTemplate
	QuickReplies []*QuickReplyTemplate
}
