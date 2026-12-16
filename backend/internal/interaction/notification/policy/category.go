package policy

import (
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	"strings"
)

// NotificationCategory defines the delivery policy for notification types.
type NotificationCategory string

const (
	// CommerceCritical: MUST deliver - affects user's money, goods, or account status.
	// Bypasses blocks and account filters.
	CommerceCritical NotificationCategory = "commerce_critical"

	// Moderation: MUST deliver - affects user's content standing.
	// Bypasses blocks and account filters.
	Moderation NotificationCategory = "moderation"

	// Social: OPTIONAL - filtered by blocks and account status.
	// Respects user blocks and account status.
	Social NotificationCategory = "social"

	// Marketing: OPTIONAL - filtered by account status and preferences.
	// Reserved for future promotional content.
	Marketing NotificationCategory = "marketing"

	// Blocked: Explicitly blocked - should never be delivered.
	Blocked NotificationCategory = "blocked"
)

// GetCategory returns the policy category for a notification type.
//
// SAFE DEFAULT: Returns Social for unknown types to prevent over-delivery.
// Explicitly listed types are categorized; everything else defaults to Social
// (which means it will be filtered by blocks and account status).
func GetCategory(notifyType notificationentity.NotificationType) NotificationCategory {
	switch {
	// ============================================================================
	// COMMERCE CRITICAL - affects money, goods, or account status
	// ============================================================================
	case strings.HasPrefix(string(notifyType), "order."),
		strings.HasPrefix(string(notifyType), "withdrawal."),
		strings.HasPrefix(string(notifyType), "verification."),
		strings.HasPrefix(string(notifyType), "seller.verification."), // seller lifecycle (distinct from document-level verification.*)
		strings.HasPrefix(string(notifyType), "seller.subscription."), // subscription lifecycle — system-initiated (uuid.Nil actor)
		strings.HasPrefix(string(notifyType), "seller.tier."),         // B1: reputation tier change — affects seller trust and market authority
		strings.HasPrefix(string(notifyType), "refund."),              // D1A
		strings.HasPrefix(string(notifyType), "resolution."),          // canonical order problem authority
		strings.HasPrefix(string(notifyType), "negotiation."),
		strings.HasPrefix(string(notifyType), "promotion.campaign."),              // campaign review/funding lifecycle
		notifyType == notificationentity.TypeAuctionBidPlaced,                     // seller must always receive bid notifications
		notifyType == notificationentity.TypeAuctionBidOutbid,                     // displaced leader must always receive outbid notification
		notifyType == notificationentity.TypeAuctionWaitingSettlement,             // winner must always receive the settlement notification
		notifyType == notificationentity.TypeAuctionSellerHasWinner,               // seller must know their auction has a winner pending checkout
		notifyType == notificationentity.TypeAuctionEndedNoWinner,                 // seller must know their auction closed without a winner
		notifyType == notificationentity.TypeAuctionSettlementFailedBuyer,         // buyer must know their settlement failed (violation/restriction)
		notifyType == notificationentity.TypeAuctionSettlementFailedSellerDefault, // seller must know their quote default caused a reschedule
		notifyType == notificationentity.TypeAuctionSettlementFailedRelistable,    // seller must know the auction auto-rescheduled (new run live)
		notifyType == notificationentity.TypeSupportTicketCreated,                 // admin must see all tickets regardless of submitter status
		notifyType == notificationentity.TypeSupportTicketResolved,
		notifyType == notificationentity.TypeSupportTicketClosed,
		notifyType == notificationentity.TypeSupportTicketWaitingUser,
		notifyType == notificationentity.TypeSupportTicketUserResponded, // admin must see user replies regardless of status
		notifyType == notificationentity.TypeMoneyRefundFailed:          // admin-only: gateway refund failure requires immediate attention
		return CommerceCritical

	// ============================================================================
	// MODERATION - affects content standing
	// ============================================================================
	case strings.HasPrefix(string(notifyType), "moderation."):
		return Moderation

	// ============================================================================
	// SOCIAL - filtered by blocks and account status
	// ============================================================================
	case notifyType == notificationentity.TypeUserFollowed,
		notifyType == notificationentity.TypePostLiked,
		notifyType == notificationentity.TypeComment,
		notifyType == notificationentity.TypeCommentReply,
		notifyType == notificationentity.TypeCommentMentioned,
		notifyType == notificationentity.TypeChatMessage,
		notifyType == notificationentity.TypeSellerResponse,
		notifyType == notificationentity.TypeAuctionResponse,
		notifyType == notificationentity.TypePostMentioned,
		notifyType == notificationentity.TypePostTagged:
		return Social

	// ============================================================================
	// SAFE DEFAULT - prevent over-delivery
	// ============================================================================
	// Unknown notification types default to Social (filtered), NOT CommerceCritical.
	// This ensures new notification types must be explicitly categorized,
	// preventing accidental over-delivery to blocked/suspended users.
	default:
		return Social
	}
}

// IsAllowedForBlockedUser returns true if the notification type should be
// delivered even when the recipient has blocked the actor.
func IsAllowedForBlockedUser(category NotificationCategory) bool {
	switch category {
	case CommerceCritical, Moderation:
		return true
	case Social, Marketing:
		return false
	default:
		return false
	}
}

// IsAllowedForSuspendedUser returns true if the notification type should be
// delivered to a suspended or banned user.
func IsAllowedForSuspendedUser(category NotificationCategory) bool {
	switch category {
	case CommerceCritical, Moderation:
		return true
	case Social, Marketing:
		return false
	default:
		return false
	}
}

// RequiresPush returns true if the notification type should trigger
// a push notification attempt.
//
// PRIORITY FILTER (FCM IMPLEMENTATION):
// Only sends push for high-priority notifications to reduce noise:
// - refund.* (refund lifecycle updates)
// - resolution.* (canonical order-problem updates)
// - withdrawal.* (payout/withdrawal updates)
// - support.* (support ticket updates)
//
// Other notification types are in-app only.
func RequiresPush(category NotificationCategory) bool {
	// All categories except Marketing require push attempts
	// Marketing can be added later with user preferences
	return category != Marketing
}

// RequiresPushByType returns true if the specific notification type should
// trigger a push notification attempt.
//
// PRIORITY FILTER (FCM IMPLEMENTATION):
// Only sends push for high-priority notifications to reduce noise.
// This is more granular than RequiresPush which works at category level.
func RequiresPushByType(notifyType notificationentity.NotificationType) bool {
	// Priority: Refund lifecycle notifications (D1A)
	if strings.HasPrefix(string(notifyType), "refund.") {
		return true
	}

	// Priority: Resolution Case lifecycle — money-affecting order problems.
	if strings.HasPrefix(string(notifyType), "resolution.") {
		return true
	}

	// Priority: Withdrawal/Payout notifications
	if strings.HasPrefix(string(notifyType), "withdrawal.") {
		return true
	}

	// Priority: Support ticket notifications
	if strings.HasPrefix(string(notifyType), "support.") {
		return true
	}

	// Priority: Chat messages — direct user communication requires push.
	// Device/user push preferences may suppress actual FCM delivery; governance
	// allows push and device settings gate the final send.
	if notifyType == notificationentity.TypeChatMessage {
		return true
	}

	// Priority: All order events — money-affecting, users must not miss.
	if strings.HasPrefix(string(notifyType), "order.") {
		return true
	}

	// Priority: Verification lifecycle events — seller account status.
	if strings.HasPrefix(string(notifyType), "verification.") {
		return true
	}

	// Priority: Seller verification lifecycle (separate prefix from document-level verification.*).
	if strings.HasPrefix(string(notifyType), "seller.verification.") {
		return true
	}

	// Priority: Seller subscription — seller must not miss expiry notifications.
	if strings.HasPrefix(string(notifyType), "seller.subscription.") {
		return true
	}

	// Priority: Seller tier changes — seller must know when their tier rises or falls.
	// Downgrade materially affects seller visibility and trust authority.
	if strings.HasPrefix(string(notifyType), "seller.tier.") {
		return true
	}

	// Priority: Auction bids — seller must not miss new bids on their auctions.
	if notifyType == notificationentity.TypeAuctionBidPlaced {
		return true
	}

	// Priority: Outbid — the displaced leader must know immediately so they can
	// decide whether to bid again before the auction closes.
	if notifyType == notificationentity.TypeAuctionBidOutbid {
		return true
	}

	// Priority: Auction won — winner must not miss their 24h settlement (checkout) window.
	if notifyType == notificationentity.TypeAuctionWaitingSettlement {
		return true
	}

	// Priority: Auction seller has winner — seller must know their auction has a
	// pending winner checkout so they can prepare for the incoming order.
	if notifyType == notificationentity.TypeAuctionSellerHasWinner {
		return true
	}

	// Priority: Auction ended without winner — seller must know so they can re-list.
	if notifyType == notificationentity.TypeAuctionEndedNoWinner {
		return true
	}

	// Priority: Auction settlement failure — buyer/seller must know the outcome
	// (violation/restriction applied, auction auto-rescheduled for a new run).
	if strings.HasPrefix(string(notifyType), "auction.settlement_failed") {
		return true
	}

	// Priority: Negotiation events — active commerce communication.
	if strings.HasPrefix(string(notifyType), "negotiation.") {
		return true
	}

	// Priority: Gateway refund failure — admin must not miss critical money failures.
	if notifyType == notificationentity.TypeMoneyRefundFailed {
		return true
	}

	// Priority: Promotion campaign review/funding decisions - seller must not
	// miss approval, rejection, or a payment deadline.
	if strings.HasPrefix(string(notifyType), "promotion.campaign.") {
		return true
	}

	// Priority: Moderation user-awareness events — suspension/warning/restoration
	// require the user to be notified even when the app is closed.
	// Removal events (content/For Sale/comment.removed) are in-app only —
	// they inform but do not require immediate disruption.
	if notifyType == notificationentity.TypeModerationUserSuspended ||
		notifyType == notificationentity.TypeModerationWarningIssued ||
		notifyType == notificationentity.TypeModerationPostRestored ||
		notifyType == notificationentity.TypeModerationForSaleRestored ||
		notifyType == notificationentity.TypeModerationAuctionRestored {
		return true
	}

	// All other types: in-app only, no push
	return false
}
