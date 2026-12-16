package policy

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
)

// AccountStatusChecker defines the interface for checking user account status.
type AccountStatusChecker interface {
	GetStatus(ctx context.Context, userID uuid.UUID) (string, error)
}

// AccountStatusFilter defines filtering rules by account status.
type AccountStatusFilter struct {
	statusChecker AccountStatusChecker
}

// NewAccountStatusFilter creates a new AccountStatusFilter.
func NewAccountStatusFilter(checker AccountStatusChecker) *AccountStatusFilter {
	return &AccountStatusFilter{
		statusChecker: checker,
	}
}

// DeliveryDecision represents the filtering decision for a notification.
type DeliveryDecision struct {
	AllowDB   bool   // Allow storing in database (in-app notification)
	AllowPush bool   // Allow sending push notification
	Reason    string // Reason for the decision (for logging)
}

// ShouldDeliver determines if a notification should be delivered based on:
// 1. Recipient's account status
// 2. Notification category
// 3. Notification type (for push priority filtering)
//
// Returns an error when the status lookup itself fails (infrastructure
// failure). Callers must propagate the error for outbox retry instead of
// substituting a delivery decision: an error is not a policy denial.
//
// A successfully returned status — including unknown strings — always yields
// a policy decision with a nil error.
func (f *AccountStatusFilter) ShouldDeliver(
	ctx context.Context,
	recipientID uuid.UUID,
	category NotificationCategory,
	notifyType notificationentity.NotificationType,
) (DeliveryDecision, error) {
	// Get account status
	status, err := f.statusChecker.GetStatus(ctx, recipientID)
	if err != nil {
		return DeliveryDecision{}, fmt.Errorf("account status check failed: %w", err)
	}

	switch status {
	case "active":
		// Active users receive all notifications
		// Push is sent only for priority types (resolution, withdrawal, support)
		return DeliveryDecision{
			AllowDB:   true,
			AllowPush: RequiresPushByType(notifyType),
			Reason:    "active_user",
		}, nil

	case "suspended", "banned":
		switch category {
		case CommerceCritical, Moderation:
			// Suspended/banned users still receive critical and moderation notifications
			// Push is sent only for priority types (resolution, refund, withdrawal, support)
			return DeliveryDecision{
				AllowDB:   true,
				AllowPush: RequiresPushByType(notifyType),
				Reason:    fmt.Sprintf("critical_to_%s", status),
			}, nil
		case Social, Marketing:
			// Suspended/banned users do NOT receive social or marketing notifications
			return DeliveryDecision{
				AllowDB:   false,
				AllowPush: false,
				Reason:    fmt.Sprintf("block_%s_for_%s", category, status),
			}, nil
		default:
			// Unknown category - block for suspended/banned users
			return DeliveryDecision{
				AllowDB:   false,
				AllowPush: false,
				Reason:    fmt.Sprintf("block_unknown_for_%s", status),
			}, nil
		}

	case "removed":
		// Soft-deleted users receive no notifications.
		// GetStatus() returns "removed" when deleted_at != nil.
		// Writing in-app notifications for deleted accounts is wasteful and
		// leaks activity into rows that will never be read.
		return DeliveryDecision{
			AllowDB:   false,
			AllowPush: false,
			Reason:    "deleted_user",
		}, nil

	default:
		// Unknown account status - fail safe
		return DeliveryDecision{
			AllowDB:   true,
			AllowPush: false,
			Reason:    fmt.Sprintf("fail_safe_db_only: unknown_status_%s", status),
		}, nil
	}
}

// ShouldDeliverFromActor checks if a social notification should be delivered
// based on the actor's (sender's) current account status at delivery time.
//
// Called for Social/Marketing categories after the block check passes.
// Prevents banned or deleted actors from having their identity present in
// delivered notifications, even for historical outbox events.
//
// Returns an error when the status lookup itself fails (infrastructure
// failure). Callers must propagate the error for outbox retry instead of
// substituting a drop decision.
func (f *AccountStatusFilter) ShouldDeliverFromActor(
	ctx context.Context,
	actorID uuid.UUID,
	category NotificationCategory,
) (DeliveryDecision, error) {
	status, err := f.statusChecker.GetStatus(ctx, actorID)
	if err != nil {
		return DeliveryDecision{}, fmt.Errorf("actor account status check failed: %w", err)
	}

	switch status {
	case "active":
		return DeliveryDecision{AllowDB: true, AllowPush: true, Reason: "active_actor"}, nil
	case "suspended":
		// Message was committed before suspension; CHAT-1 prevents new sends.
		// Deliver in-app only — push for suspended actor is suppressed.
		return DeliveryDecision{AllowDB: true, AllowPush: false, Reason: "suspended_actor_committed"}, nil
	default:
		// banned, deleted, or unknown: drop to prevent identity leak.
		return DeliveryDecision{
			AllowDB:   false,
			AllowPush: false,
			Reason:    fmt.Sprintf("drop_actor_%s", status),
		}, nil
	}
}
