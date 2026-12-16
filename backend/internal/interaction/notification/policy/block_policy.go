package policy

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
)

// BlockChecker defines the interface for checking block relationships.
// Implementations are responsible for managing their own DB connection;
// the notification policy layer has no transaction context to pass.
type BlockChecker interface {
	ExistsBlock(ctx context.Context, userA, userB uuid.UUID) (bool, error)
}

// BlockPolicy defines how blocks affect notification delivery.
type BlockPolicy struct {
	blockChecker BlockChecker
}

// NewBlockPolicy creates a new BlockPolicy.
func NewBlockPolicy(checker BlockChecker) *BlockPolicy {
	return &BlockPolicy{
		blockChecker: checker,
	}
}

// BlockAction represents the action to take for a blocked notification.
type BlockAction struct {
	Deliver      bool   // Should notification be delivered?
	Anonymize    bool   // Should actor identity be removed?
	ActorDisplay string // Display text when anonymized (e.g., "Seller", "Buyer")
	Reason       string // Reason for the decision (for logging)
}

// ShouldApplyBlock determines how to handle a notification when a block exists.
//
// Returns an error when the block lookup itself fails (infrastructure
// failure). Callers must propagate the error for outbox retry instead of
// treating it as a delivery decision: an error is neither a valid denial
// nor permission to deliver.
//
// POLICY (successful lookup only):
// - Commerce/Moderation: bypass block BUT anonymize actor (use role-based display)
// - Social: respect block (don't deliver)
//
// SAFE ANONYMIZATION:
// - Instead of just setting actor_id = nil, we also set actor_display
// - This preserves context: "Seller shipped your order" vs "Someone shipped your order"
func (p *BlockPolicy) ShouldApplyBlock(
	ctx context.Context,
	actorID, recipientID uuid.UUID,
	category NotificationCategory,
) (BlockAction, error) {
	// No block checker - no filtering
	if p.blockChecker == nil {
		return BlockAction{
			Deliver:      true,
			Anonymize:    false,
			ActorDisplay: "",
			Reason:       "no_block_checker",
		}, nil
	}

	// Check if block exists. A lookup failure is an infrastructure error,
	// not a policy decision — propagate for retry.
	blocked, err := p.blockChecker.ExistsBlock(ctx, actorID, recipientID)
	if err != nil {
		return BlockAction{}, fmt.Errorf("block check failed: %w", err)
	}

	// No block exists - deliver normally
	if !blocked {
		return BlockAction{
			Deliver:      true,
			Anonymize:    false,
			ActorDisplay: "",
			Reason:       "no_block",
		}, nil
	}

	// Block exists - apply category-specific policy
	switch category {
	case CommerceCritical:
		// Commerce bypasses block but actor identity is hidden
		// Use role-based display to preserve context
		return BlockAction{
			Deliver:      true,
			Anonymize:    true,
			ActorDisplay: inferActorDisplay(category),
			Reason:       "commerce_bypass_block_anonymized",
		}, nil

	case Moderation:
		// Moderation bypasses block with anonymization
		return BlockAction{
			Deliver:      true,
			Anonymize:    true,
			ActorDisplay: "Admin",
			Reason:       "moderation_bypass_block_anonymized",
		}, nil

	case Social, Marketing:
		// Social and marketing respect blocks
		return BlockAction{
			Deliver:      false,
			Anonymize:    false,
			ActorDisplay: "",
			Reason:       fmt.Sprintf("block_%s", category),
		}, nil

	default:
		// Unknown category - fail safe: deliver but anonymize
		return BlockAction{
			Deliver:      true,
			Anonymize:    true,
			ActorDisplay: "System",
			Reason:       "unknown_category_anonymized",
		}, nil
	}
}

// inferActorDisplay attempts to infer the actor's display role from the notification type.
// This provides context without revealing identity.
func inferActorDisplay(category NotificationCategory) string {
	// For commerce notifications, we could infer role from notification type
	// but this requires more context. For now, use generic terms.
	switch category {
	case CommerceCritical:
		return "Penjual" // "Seller" - generic, doesn't identify specific person
	case Moderation:
		return "Admin"
	default:
		return "System"
	}
}

// InferActorDisplayFromNotificationType provides more specific role inference
// based on the actual notification type and data payload.
func InferActorDisplayFromNotificationType(notifyType notificationentity.NotificationType, actorID, recipientID uuid.UUID, data map[string]interface{}) string {
	switch notifyType {
	case notificationentity.TypeOrderShipped:
		// Recipient is buyer, actor is seller
		return "Penjual"
	case notificationentity.TypeOrderCancelled:
		// Actor is the one who cancelled
		return "Pihak lain"
	case notificationentity.TypeOrderRefunded, notificationentity.TypeOrderPartiallyRefunded:
		// System-initiated
		return "System"
	// D1A: Refund lifecycle
	case notificationentity.TypeRefundOpened:
		return "Pembeli"
	case notificationentity.TypeModerationPostRemoved, notificationentity.TypeModerationCommentRemoved, notificationentity.TypeModerationForSaleRemoved:
		return "Admin"
	case notificationentity.TypeModerationPostRestored, notificationentity.TypeModerationCommentRestored, notificationentity.TypeModerationForSaleRestored:
		return "Admin"
	default:
		return "System"
	}
}
