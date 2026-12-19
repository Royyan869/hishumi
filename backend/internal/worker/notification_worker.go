package worker

import (
	"context"
	"fmt"
	"runtime/debug"
	"strings"

	"github.com/google/uuid"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	notificationrepository "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	"github.com/hishumi/backend/internal/interaction/notification/policy"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/platform/events"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// BlockChecker defines the interface for checking block relationships.
// Implementations manage their own DB connection; no tx is passed from call sites.
type BlockChecker interface {
	ExistsBlock(ctx context.Context, userA, userB uuid.UUID) (bool, error)
}

// PushSender defines the interface for sending push notifications.
type PushSender interface {
	SendNotification(ctx context.Context, tx interface{}, notification interface{}, title, body string) error
}

// TokenPushSender is implemented by the canonical PushService. It performs one
// provider attempt for one token and returns the durable outcome.
type TokenPushSender interface {
	SendTokenNotification(ctx context.Context, notification interface{}, title, body, token string) notificationentity.TokenPushResult
}

// TokenDeactivator is the canonical idempotent token deactivation seam used to
// retry a failed invalid-token deactivation from the same PushRetryWorker.
type TokenDeactivator interface {
	DeactivateToken(ctx context.Context, token string) error
}

// PushDispatchQueue is the durable per-token push obligation authority. Rows
// live in push_retry_queue, one row per (notification_id, fcm_token). Enqueue
// selects the recipient's active tokens INSIDE the notification transaction.
type PushDispatchQueue interface {
	EnqueueTokenObligationsTx(
		ctx context.Context,
		tx dbpkg.Tx,
		notificationID, recipientID uuid.UUID,
		title, body string,
		data map[string]interface{},
	) error
}

// PushAccelerator is the immediate dispatcher. It processes the same durable
// per-token rows the worker owns; it never creates a second authority.
type PushAccelerator interface {
	ProcessNotification(ctx context.Context, notificationID uuid.UUID) error
}

// AccountStatusChecker defines the interface for checking user account status.
type AccountStatusChecker interface {
	GetStatus(ctx context.Context, userID uuid.UUID) (string, error)
}

// DeliveryLogger defines the interface for logging notification delivery events.
type DeliveryLogger interface {
	LogDelivery(
		ctx context.Context,
		notificationID, userID uuid.UUID,
		channel string,
		status string,
		reason string,
		metadata map[string]interface{},
	)
}

// NotificationEventHandler handles outbox events for notifications.
//
// HARDENED POLICY LAYER (SESSION 2):
// 1. Category-based filtering (commerce_critical, moderation, social, marketing)
// 2. Account status filtering (suspended/banned users only receive critical/moderation)
// 3. Block interaction policy (commerce bypasses block but anonymizes actor)
// 4. Fail-safe push (no push on status check failure)
// 5. Safe default (unknown types = Social = filtered)
//
// AUDIT TRAIL (SESSION 3):
// - DeliveryLogger for observability (non-blocking, async)
//
// Processes:
// - events.EventUserFollowed - User A follows User B
// - events.EventPostLiked - User A likes User B's content
// - events.EventCommentCreated - User A comments on User B's content
// - "comment.reply" - User A replies to User B's comment
// - "seller.response" - Seller responds to a request with For Sale reference
// - "chat.message.notification" - User A sends a message to User B
type NotificationEventHandler struct {
	db                   Transactor
	blockChecker         BlockChecker
	notificationInserter NotificationInserter
	pushSender           PushSender // Optional: If nil, push is skipped
	accountStatusChecker AccountStatusChecker
	policyFilter         *policy.AccountStatusFilter
	policyBlock          *policy.BlockPolicy
	policyMute           *policy.MutePolicy        // Optional: mute enforcement gate for chat notifications
	deliveryLogger       DeliveryLogger            // Optional: for audit trail
	capabilityLister     CapabilityLister          // REQUIRED in production for admin fanout (see ValidateCapabilityFanout)
	realtimeOutbox       RealtimeOutboxInserter    // Optional: notification.created outbox emitter (TASK_5)
	unreadCounter        NotificationUnreadCounter // Optional: canonical unread count for the created-event payload
	pushDispatch         PushDispatchQueue         // Optional: durable per-token obligation authority
	pushAccelerator      PushAccelerator           // Optional: immediate dispatch over the same durable rows
	log                  *zap.Logger
}

// CapabilityLister resolves user IDs holding a given capability.
// Used for admin fanout notifications (e.g., unassigned support tickets).
type CapabilityLister interface {
	ListUsersByCapability(ctx context.Context, capability string) ([]uuid.UUID, error)
}

// listIntersectionAdmins resolves the admin recipients holding ALL of the
// given capabilities (Phase 2B recipient correction).
//
// Error semantics mirror single-capability fanout so callers keep one shape:
//   - missing lister → error (retry/DLQ, never silent success)
//   - any lookup error → error (retry; never conflated with zero recipients)
//   - empty intersection → Warn + (nil, nil): legitimate zero-recipient ACK.
//     The work item remains visible in its admin work queue; only the nudge
//     is skipped.
//
// The result is deduplicated (one notification per admin) and deterministic
// (first capability's lister order is preserved).
func (h *NotificationEventHandler) listIntersectionAdmins(ctx context.Context, eventName string, capabilities ...string) ([]uuid.UUID, error) {
	if h.capabilityLister == nil {
		h.log.Error(eventName+": no capability lister — cannot resolve admin recipients",
			zap.String("capabilities", strings.Join(capabilities, ",")),
		)
		return nil, fmt.Errorf("%s: capability lister is not configured", eventName)
	}

	var result []uuid.UUID
	for i, cap := range capabilities {
		ids, err := h.capabilityLister.ListUsersByCapability(ctx, cap)
		if err != nil {
			h.log.Error(eventName+": failed to list admins by capability",
				zap.String("capability", cap),
				zap.Error(err),
			)
			return nil, fmt.Errorf("%s: list admins by capability %s: %w", eventName, cap, err)
		}
		if i == 0 {
			result = append([]uuid.UUID(nil), ids...)
			continue
		}
		keep := make(map[uuid.UUID]struct{}, len(ids))
		for _, id := range ids {
			keep[id] = struct{}{}
		}
		filtered := result[:0]
		for _, id := range result {
			if _, ok := keep[id]; ok {
				filtered = append(filtered, id)
			}
		}
		result = filtered
		if len(result) == 0 {
			break
		}
	}

	if len(result) == 0 {
		h.log.Warn(eventName+": no admins hold all required capabilities",
			zap.String("capabilities", strings.Join(capabilities, ",")),
		)
		return nil, nil
	}
	return result, nil
}

// NotificationInserter defines the canonical write authority for notifications.
//
// It is satisfied by the notification repository — there is exactly one insert
// implementation, one actor binding, and one dedup key in the system. The
// actor is a typed value; an unpersistable sentinel cannot be passed.
//
// Insert reports (id, inserted, error); inserted=false with a nil error is the
// canonical idempotent no-op for a replayed (recipient, actor_key, type,
// entity) tuple.
type NotificationInserter interface {
	Insert(ctx context.Context, tx interface{}, notification *notificationentity.Notification) (uuid.UUID, bool, error)
}

// RealtimeOutboxInserter inserts a durable outbox event inside the caller's
// transaction. Satisfied by the platform outbox repository. Used to emit the
// notification.created event that the realtime effect will deliver, atomically
// with the notification INSERT (TASK_5) — never outside a transaction, never
// after commit.
type RealtimeOutboxInserter interface {
	Append(ctx context.Context, tx dbpkg.Tx, env outboxpkg.Envelope) error
}

// NotificationUnreadCounter computes the canonical unread count for a
// recipient inside the caller's transaction. Satisfied by the notification
// repository's CountUnread — the SAME authority as GET /notifications/unread-count.
type NotificationUnreadCounter interface {
	CountUnread(ctx context.Context, tx interface{}, recipientID uuid.UUID) (int, error)
}

// NewNotificationEventHandler creates a new NotificationEventHandler.
//
// PARAMETERS:
// - db: Transactor for database operations
// - blockChecker: Optional; if nil, no block filtering will be performed
// - notificationInserter: Interface for inserting notifications
// - pushSender: Optional; if nil, push is skipped
// - accountStatusChecker: Optional; if nil, all notifications are allowed (unsafe)
// - log: Logger; if nil, nop logger is used
func NewNotificationEventHandler(
	db Transactor,
	blockChecker BlockChecker,
	notificationInserter NotificationInserter,
	pushSender PushSender,
	accountStatusChecker AccountStatusChecker,
	log *zap.Logger,
) *NotificationEventHandler {
	if log == nil {
		log = zap.NewNop()
	}

	var policyFilter *policy.AccountStatusFilter
	if accountStatusChecker != nil {
		policyFilter = policy.NewAccountStatusFilter(accountStatusChecker)
	}

	var policyBlock *policy.BlockPolicy
	if blockChecker != nil {
		policyBlock = policy.NewBlockPolicy(blockChecker)
	}

	return &NotificationEventHandler{
		db:                   db,
		blockChecker:         blockChecker,
		notificationInserter: notificationInserter,
		pushSender:           pushSender,
		accountStatusChecker: accountStatusChecker,
		policyFilter:         policyFilter,
		policyBlock:          policyBlock,
		log:                  log,
	}
}

// SetDeliveryLogger sets the delivery logger for audit trail.
// This is optional and can be called after handler creation.
func (h *NotificationEventHandler) SetDeliveryLogger(logger DeliveryLogger) {
	h.deliveryLogger = logger
}

// SetCapabilityLister sets the capability lister for admin fanout notifications.
// When set, unassigned support tickets notify admins holding BOTH
// support.ticket.read and support.ticket.claim, and refund/resolution/finance
// events fan out to their review capabilities. REQUIRED in production:
// ValidateCapabilityFanout rejects a handler without it, and admin-fanout
// handlers return an error (outbox retry/DLQ) instead of silently
// acknowledging with zero recipients.
func (h *NotificationEventHandler) SetCapabilityLister(lister CapabilityLister) {
	h.capabilityLister = lister
}

// ValidateCapabilityFanout reports whether admin fanout is wired. Every
// capability-based fanout path requires the lister: admin-only events have
// no other recipient, and seller-primary events must still reach their
// review admins. Callers must fail startup when this returns an error
// instead of registering handlers that silently drop admin notifications.
func (h *NotificationEventHandler) ValidateCapabilityFanout() error {
	if h.capabilityLister == nil {
		return fmt.Errorf("notification: capability lister is required for admin fanout")
	}
	return nil
}

// ValidatePolicyFilters reports whether recipient-policy enforcement is
// wired. The block checker, account status checker, and mute policy are all
// REQUIRED in production: a nil dependency silently disables its filter and
// delivers notifications that policy must suppress. This checks the derived
// policy objects actually consulted by the worker (not just constructor
// arguments), performs no database queries, and never panics. Callers must
// fail startup when this returns an error instead of letting the worker
// process events without enforcement.
func (h *NotificationEventHandler) ValidatePolicyFilters() error {
	if h.policyBlock == nil {
		return fmt.Errorf("notification: blockChecker is required for recipient-policy enforcement")
	}
	if h.policyFilter == nil {
		return fmt.Errorf("notification: accountStatusChecker is required for recipient-policy enforcement")
	}
	if h.policyMute == nil {
		return fmt.Errorf("notification: mutePolicy is required for recipient-policy enforcement")
	}
	return nil
}

// SetMutePolicy sets the mute policy for chat notification governance.
// Mute is enforced: a recipient who muted the sender receives neither in-app
// nor push notifications for chat messages.
// Scope: chat_message notification type only. REST and WebSocket are unaffected.
func (h *NotificationEventHandler) SetMutePolicy(p *policy.MutePolicy) {
	h.policyMute = p
}

// SetRealtimeOutboxInserter wires the durable outbox emitter used to produce
// the user-targeted notification.created realtime event in the SAME
// transaction as the notification INSERT (TASK_5). Optional: when nil, no
// realtime event is emitted (chat-only test harnesses).
func (h *NotificationEventHandler) SetRealtimeOutboxInserter(o RealtimeOutboxInserter) {
	h.realtimeOutbox = o
}

// SetUnreadCounter wires the canonical unread-count authority used to fill
// the notification.created payload. Optional: when nil the event is still
// emitted but without an unread_count field.
func (h *NotificationEventHandler) SetUnreadCounter(c NotificationUnreadCounter) {
	h.unreadCounter = c
}

// SetPushDispatchQueue wires the durable per-token obligation authority.
// When set, every push-eligible inserted notification gets one row per active
// FCM token in push_retry_queue, in the SAME transaction as the notification
// INSERT. PushRetryWorker recovers any unprocessed row after a crash.
func (h *NotificationEventHandler) SetPushDispatchQueue(q PushDispatchQueue) {
	h.pushDispatch = q
}

// SetPushAccelerator wires the immediate dispatcher. It processes the same
// durable per-token rows as PushRetryWorker; correctness never depends on this
// in-memory call. Tests without a worker may leave it nil (legacy path).
func (h *NotificationEventHandler) SetPushAccelerator(a PushAccelerator) {
	h.pushAccelerator = a
}

func (h *NotificationEventHandler) Handle(ctx context.Context, event platformevent.OutboxEvent) (retErr error) {
	// O3: Recover from handler panics so outbox retries immediately instead of
	// waiting for stuck-event recovery. Panic is logged with stack trace.
	defer func() {
		if r := recover(); r != nil {
			h.log.Error("NOTIFICATION_HANDLER_PANIC: recovered",
				zap.String("event_type", event.EventType),
				zap.String("event_id", event.ID.String()),
				zap.Any("panic_value", r),
				zap.String("stack", string(debug.Stack())),
			)
			retErr = fmt.Errorf("notification handler panic: %v", r)
		}
	}()

	h.log.Debug("Handling notification event",
		zap.String("event_type", event.EventType),
		zap.String("event_id", event.ID.String()),
	)

	// Parse payload based on event type
	var info notificationInfo
	var err error

	switch event.EventType {
	case events.EventUserFollowed:
		info, err = h.handleUserFollowed(ctx, event.Payload)

	// =============================================================================
	// SOCIAL GRAPH CLEANUP EVENTS - Notification history alignment
	// =============================================================================
	case events.EventUserBlocked:
		return h.handleUserBlocked(ctx, event.Payload)

	case events.EventUserUnfollowed:
		return h.handleUserUnfollowed(ctx, event.Payload)

	case events.EventPostLiked:
		info, err = h.handlePostLiked(ctx, event.Payload)

	case events.EventCommentCreated:
		info, err = h.handleCommentCreated(ctx, event.Payload)

	case events.EventCommentReply:
		info, err = h.handleCommentReply(ctx, event.Payload)

	case events.EventCommentMentioned:
		info, err = h.handleCommentMentioned(ctx, event.Payload)

	case events.EventSellerResponse, events.EventAuctionResponse:
		info, err = h.handleSellerResponse(ctx, event.Payload)

	case events.EventPostMentioned:
		info, err = h.handlePostMentioned(ctx, event.Payload)

	case events.EventPostTagged:
		info, err = h.handlePostTagged(ctx, event.Payload)

	case events.EventChatMessageNotification:
		info, err = h.handleChatMessage(ctx, event.Payload)

	// =============================================================================
	// ORDER EVENTS - Seller receives notifications for buyer actions
	// =============================================================================
	case events.EventOrderCreated:
		info, err = h.handleOrderCreated(ctx, event.Payload)

	case events.EventOrderPaid:
		info, err = h.handleOrderPaid(ctx, event.Payload)

	case "order.shipped":
		info, err = h.handleOrderShipped(ctx, event.Payload)

	case events.EventOrderCompleted:
		info, err = h.handleOrderCompleted(ctx, event.Payload)

	case "order.cancelled":
		info, err = h.handleOrderCancelled(ctx, event.Payload)

	case "order.expired":
		info, err = h.handleOrderExpired(ctx, event.Payload)

	case "order.refunded":
		info, err = h.handleOrderRefunded(ctx, event.Payload)

	case "order.partially_refunded":
		info, err = h.handleOrderPartiallyRefunded(ctx, event.Payload)

	case "order.confirmation_extended":
		info, err = h.handleOrderConfirmationExtended(ctx, event.Payload)

	case "order.cancelled_timeout":
		info, err = h.handleOrderCancelledTimeout(ctx, event.Payload)

	// =============================================================================
	// RESOLUTION CASE LIFECYCLE NOTIFICATIONS — T5A
	// =============================================================================
	case "resolution.opened":
		info, err = h.handleResolutionOpened(ctx, event.Payload)

	case "resolution.seller_responded":
		info, err = h.handleResolutionSellerResponded(ctx, event.Payload)

	case "resolution.admin_review":
		info, err = h.handleResolutionAdminReview(ctx, event.Payload)

	case "resolution.admin_decided":
		info, err = h.handleResolutionAdminDecided(ctx, event.Payload)

	case "resolution.settled":
		info, err = h.handleResolutionSettled(ctx, event.Payload)

	case "resolution.settlement_pending":
		info, err = h.handleResolutionSettlementPending(ctx, event.Payload)

	case "resolution.settlement_failed":
		info, err = h.handleResolutionSettlementFailed(ctx, event.Payload)

	// =============================================================================
	// REFUND LIFECYCLE NOTIFICATIONS
	// =============================================================================
	case "refund.opened":
		info, err = h.handleRefundOpened(ctx, event.Payload)

	case "refund.approved":
		info, err = h.handleRefundApproved(ctx, event.Payload)

	case "refund.rejected":
		info, err = h.handleRefundRejected(ctx, event.Payload)

	// =============================================================================
	// MONEY FAILURE ADMIN NOTIFICATIONS
	// =============================================================================
	case "money.refund_failed":
		info, err = h.handleMoneyRefundFailed(ctx, event.Payload)

	// =============================================================================
	// ORDER OVERDUE REMINDER EVENTS - OVERDUE ENFORCEMENT CLOSURE
	// =============================================================================
	case "order.overdue_reminder.seller":
		info, err = h.handleOrderOverdueReminderSeller(ctx, event.Payload)

	case "order.overdue_reminder.buyer":
		info, err = h.handleOrderOverdueReminderBuyer(ctx, event.Payload)

	// =============================================================================
	// MODERATION NOTIFICATION EVENTS - User notifications for moderation actions
	// =============================================================================
	case "moderation.post.removed":
		info, err = h.handleModerationPostRemoved(ctx, event.Payload)

	case "moderation.comment.removed":
		info, err = h.handleModerationCommentRemoved(ctx, event.Payload)

	case "moderation.post.restored":
		info, err = h.handleModerationPostRestored(ctx, event.Payload)

	case "moderation.comment.restored":
		info, err = h.handleModerationCommentRestored(ctx, event.Payload)

	case "moderation.user.suspended":
		info, err = h.handleModerationUserSuspended(ctx, event.Payload)

	case "moderation.user.restored":
		info, err = h.handleModerationUserRestored(ctx, event.Payload)

	case "moderation.for_sale.removed":
		info, err = h.handleModerationForSaleRemoved(ctx, event.Payload)

	case "moderation.for_sale.restored":
		info, err = h.handleModerationForSaleRestored(ctx, event.Payload)

	case "moderation.warning.issued":
		info, err = h.handleModerationWarningIssued(ctx, event.Payload)

	// =============================================================================
	// MODERATION ADMIN-WORK NOTIFICATION EVENTS - Phase 2B recipient fanout
	// =============================================================================
	// New reports/appeals fan out to admins holding BOTH the read and the
	// action capability. Payloads carry metadata minimum only (no content).
	case "moderation.report.submitted":
		info, err = h.handleModerationReportSubmitted(ctx, event.Payload)

	case "moderation.appeal.submitted":
		info, err = h.handleModerationAppealSubmitted(ctx, event.Payload)

	// =============================================================================
	// SUPPORT NOTIFICATION EVENTS - User notifications for support ticket updates
	// =============================================================================
	case "support.ticket.resolved":
		info, err = h.handleSupportTicketResolved(ctx, event.Payload)

	case "support.ticket.closed":
		info, err = h.handleSupportTicketClosed(ctx, event.Payload)

	case "support.ticket_waiting_user":
		info, err = h.handleSupportTicketWaitingUser(ctx, event.Payload)

	case "support.ticket.user_responded":
		info, err = h.handleSupportTicketUserResponded(ctx, event.Payload)

	case "support.ticket.created":
		info, err = h.handleSupportTicketCreated(ctx, event.Payload)

	// =============================================================================
	// NEGOTIATION NOTIFICATION EVENTS - User notifications for negotiation updates
	// =============================================================================
	case "negotiation.started":
		info, err = h.handleNegotiationStarted(ctx, event.Payload)

	case "negotiation.message_sent":
		info, err = h.handleNegotiationMessageSent(ctx, event.Payload)

	case "negotiation.accepted":
		info, err = h.handleNegotiationAccepted(ctx, event.Payload)

	case "negotiation.expired":
		info, err = h.handleNegotiationExpired(ctx, event.Payload)

	case "negotiation.cancelled":
		info, err = h.handleNegotiationCancelled(ctx, event.Payload)

	// =============================================================================
	// SELLER TIER CHANGE NOTIFICATION EVENTS — B1
	// =============================================================================
	case "seller.tier.upgraded":
		info, err = h.handleSellerTierUpgraded(ctx, event.Payload)

	case "seller.tier.downgraded":
		info, err = h.handleSellerTierDowngraded(ctx, event.Payload)

	// =============================================================================
	// WITHDRAWAL NOTIFICATION EVENTS - Seller notifications for withdrawal updates
	// =============================================================================
	case "withdrawal.requested":
		info, err = h.handleWithdrawalRequested(ctx, event.Payload)

	case "withdrawal.approved":
		info, err = h.handleWithdrawalApproved(ctx, event.Payload)

	case "withdrawal.rejected":
		info, err = h.handleWithdrawalRejected(ctx, event.Payload)

	case "withdrawal.completed":
		info, err = h.handleWithdrawalCompleted(ctx, event.Payload)

	case "withdrawal.failed":
		info, err = h.handleWithdrawalFailed(ctx, event.Payload)

	// =============================================================================
	// VERIFICATION NOTIFICATION EVENTS - User notifications for verification decisions
	// =============================================================================
	// Seller lifecycle (seller_verifications) events. These notify the
	// seller of their canonical trust state transitions; per doctrine
	// (verification-review-governance.md) every state change must produce a
	// notification, and negative outcomes must carry the reason as the
	// recourse path.
	case "seller.verification.submitted":
		info, err = h.handleSellerVerificationSubmitted(ctx, event.Payload)

	case "seller.verification.approved":
		info, err = h.handleSellerVerificationLifecycle(ctx, event.Payload, "seller.verification.approved")

	case "seller.verification.rejected":
		info, err = h.handleSellerVerificationLifecycle(ctx, event.Payload, "seller.verification.rejected")

	case "seller.verification.needs_resubmission":
		info, err = h.handleSellerVerificationLifecycle(ctx, event.Payload, "seller.verification.needs_resubmission")

	case "seller.verification.suspended":
		info, err = h.handleSellerVerificationLifecycle(ctx, event.Payload, "seller.verification.suspended")

	case "seller.verification.revoked":
		info, err = h.handleSellerVerificationLifecycle(ctx, event.Payload, "seller.verification.revoked")

	case "seller.verification.under_investigation":
		info, err = h.handleSellerVerificationLifecycle(ctx, event.Payload, "seller.verification.under_investigation")

	case "seller.verification.restored":
		info, err = h.handleSellerVerificationLifecycle(ctx, event.Payload, "seller.verification.restored")

	// =============================================================================
	// AUCTION NOTIFICATION EVENTS - Seller notifications for auction activity
	// =============================================================================
	case "auction.bid.placed":
		info, err = h.handleAuctionBidPlaced(ctx, event.Payload)
	case "auction.waiting_settlement":
		info, err = h.handleAuctionWaitingSettlement(ctx, event.Payload)
	case "auction.ended":
		info, err = h.handleAuctionEndedNoWinner(ctx, event.Payload)
	case "auction.settlement_failed":
		info, err = h.handleAuctionSettlementFailed(ctx, event.Payload)

	// =============================================================================
	// PROMOTION CAMPAIGN REVIEW EVENTS — seller-facing review lifecycle
	// =============================================================================
	case "promotion.campaign.submitted":
		info, err = h.handlePromotionCampaignLifecycle(ctx, event.Payload, "promotion.campaign.submitted")
	case "promotion.campaign.approved":
		info, err = h.handlePromotionCampaignLifecycle(ctx, event.Payload, "promotion.campaign.approved")
	case "promotion.campaign.rejected":
		info, err = h.handlePromotionCampaignLifecycle(ctx, event.Payload, "promotion.campaign.rejected")
	case "promotion.campaign.activated":
		info, err = h.handlePromotionCampaignLifecycle(ctx, event.Payload, "promotion.campaign.activated")
	case "promotion.campaign.funding_expired":
		info, err = h.handlePromotionCampaignLifecycle(ctx, event.Payload, "promotion.campaign.funding_expired")
	case "promotion.campaign.admin_stopped":
		info, err = h.handlePromotionCampaignLifecycle(ctx, event.Payload, "promotion.campaign.admin_stopped")
	case "promotion.campaign.completed":
		info, err = h.handlePromotionCampaignLifecycle(ctx, event.Payload, "promotion.campaign.completed")
	case "promotion.campaign.auto_paused":
		info, err = h.handlePromotionCampaignLifecycle(ctx, event.Payload, "promotion.campaign.auto_paused")

	// =============================================================================
	// SELLER SUBSCRIPTION EVENTS - Seller notifications for subscription lifecycle
	// =============================================================================
	case "seller.subscription.expiring":
		info, err = h.handleSellerSubscriptionExpiring(ctx, event.Payload)
	case "seller.subscription.expired":
		info, err = h.handleSellerSubscriptionExpired(ctx, event.Payload)

	default:
		h.log.Warn("Unknown notification event type",
			zap.String("event_type", event.EventType),
		)
		return nil // Don't fail for unknown types - allows future extension
	}

	if err != nil {
		return err
	}

	// Send push notification asynchronously if PushSender is available
	if h.pushSender != nil && info.inserted && info.recipientID != (uuid.UUID{}) {
		go h.sendPushAsync(context.Background(), info)
	}

	return nil
}

// buildPushNotificationMap is the single payload shape shared by the durable
// dispatch obligation and the immediate/immediate-retry push call.
func buildPushNotificationMap(info notificationInfo, notificationID, recipientID uuid.UUID) map[string]interface{} {
	notif := map[string]interface{}{
		"id":            notificationID.String(),
		"recipient_id":  recipientID.String(),
		"actor_kind":    string(info.actor.Kind()),
		"actor_display": info.actor.Display(),
		"type":          string(info.notifyType),
	}
	if info.actor.IsUser() {
		notif["actor_id"] = info.actor.UserID().String()
	}
	// Outbid push needs only the auction destination for tap navigation. Keep
	// the canonical notification payload minimal; no bidder identity or amount
	// is ever added.
	//
	// N2-B: every auction.* push carries the canonical auctionId so a push tap
	// resolves to the same /auction/:id destination as an inbox tap. Only the
	// trimmed non-empty canonical key is copied; entity_id is never a fallback.
	if strings.HasPrefix(string(info.notifyType), "auction.") {
		if auctionID, ok := info.data["auctionId"].(string); ok {
			if canonicalAuctionID := strings.TrimSpace(auctionID); canonicalAuctionID != "" {
				notif["auctionId"] = canonicalAuctionID
			}
		}
	}
	// N2-B: order.* and refund.* pushes need the canonical Order Detail
	// destination. The persisted navigation data already carries camelCase
	// orderId; copy ONLY that key so a push tap can open /orders/:orderId.
	// Never fall back to entity_id.
	if strings.HasPrefix(string(info.notifyType), "order.") || strings.HasPrefix(string(info.notifyType), "refund.") {
		if orderID, ok := info.data["orderId"].(string); ok {
			if canonicalOrderID := strings.TrimSpace(orderID); canonicalOrderID != "" {
				notif["orderId"] = canonicalOrderID
			}
		}
	}
	// N2-B: chat_message push carries the canonical chatId so a push tap
	// resolves to the same /chat/:id destination as an inbox tap.
	if info.notifyType == notificationentity.TypeChatMessage {
		if chatID, ok := info.data["chatId"].(string); ok {
			if canonicalChatID := strings.TrimSpace(chatID); canonicalChatID != "" {
				notif["chatId"] = canonicalChatID
			}
		}
	}
	// N2-B: negotiation.* pushes carry the canonical chatRoomId so a push tap
	// resolves to the same /chat/:id destination as an inbox tap. The worker
	// may persist an empty chatRoomId when the room cannot be enriched; empty
	// values are never sent.
	if strings.HasPrefix(string(info.notifyType), "negotiation.") {
		if chatRoomID, ok := info.data["chatRoomId"].(string); ok {
			if canonicalChatRoomID := strings.TrimSpace(chatRoomID); canonicalChatRoomID != "" {
				notif["chatRoomId"] = canonicalChatRoomID
			}
		}
	}
	// Resolution pushes need the canonical Order Detail destination. The
	// persisted navigation data already carries camelCase orderId; copy ONLY
	// that key so a push tap can open /orders/:orderId. Case ids, refund
	// amounts, settlement state, and participant identity stay off the push
	// payload. Never fall back to entity_id: settlement notifications may use an
	// attempt id as their entity, which is not an order.
	if strings.HasPrefix(string(info.notifyType), "resolution.") {
		if orderID, ok := info.data["orderId"].(string); ok {
			if canonicalOrderID := strings.TrimSpace(orderID); canonicalOrderID != "" {
				notif["orderId"] = canonicalOrderID
			}
		}
	}
	return notif
}

// sendPushAsync is the immediate push accelerator. When a durable
// PushDispatchQueue is wired, it first claims the durable sentinel row; if the
// claim is lost the worker owns the obligation. If the process crashes before
// or during the send, the row's lease expires and PushRetryWorker resumes.
func (h *NotificationEventHandler) sendPushAsync(ctx context.Context, info notificationInfo) {
	// O3: Recover from push panics so worker goroutine doesn't crash.
	defer func() {
		if r := recover(); r != nil {
			h.log.Error("PUSH_ASYNC_PANIC: recovered",
				zap.String("recipient_id", info.recipientID.String()),
				zap.String("type", string(info.notifyType)),
				zap.Any("panic_value", r),
				zap.String("stack", string(debug.Stack())),
			)
		}
	}()

	// FAIL-SAFE: Check if push is allowed by policy
	if !info.allowPush {
		h.log.Debug("Push blocked by policy",
			zap.String("recipient_id", info.recipientID.String()),
			zap.String("type", string(info.notifyType)),
			zap.String("reason", info.filterReason),
		)

		// AUDIT: Log blocked push
		h.logDelivery(ctx, info.notificationID, info.recipientID, "push", "skipped", info.filterReason, map[string]interface{}{
			"type":     string(info.notifyType),
			"category": string(info.category),
		})

		return
	}
	if h.pushSender == nil {
		return
	}

	// Durable path: the accelerator processes the same per-token rows the
	// worker owns. It is only a latency optimization; it never creates or owns
	// a separate obligation.
	if h.pushAccelerator != nil {
		if err := h.pushAccelerator.ProcessNotification(ctx, info.notificationID); err != nil {
			h.log.Warn("Immediate durable push dispatch failed; worker will recover",
				zap.String("notification_id", info.notificationID.String()),
				zap.Error(err),
			)
		}
		return
	}

	// Legacy path for harnesses/installs without a durable delivery queue.
	notif := buildPushNotificationMap(info, info.notificationID, info.recipientID)
	err := h.pushSender.SendNotification(ctx, nil, notif, info.title, info.body)
	if err != nil {
		h.log.Warn("Failed to send push notification (async)",
			zap.String("recipient_id", info.recipientID.String()),
			zap.Error(err),
		)

		// AUDIT: Log failed push
		h.logDelivery(ctx, info.notificationID, info.recipientID, "push", "failed", err.Error(), map[string]interface{}{
			"type":     string(info.notifyType),
			"category": string(info.category),
		})
	} else {
		// AUDIT: Log successful push send attempt (actual delivery confirmed by FCM)
		h.logDelivery(ctx, info.notificationID, info.recipientID, "push", "sent", "", map[string]interface{}{
			"type":     string(info.notifyType),
			"category": string(info.category),
		})
	}
}

// =============================================================================
// WORKER SETUP HELPER
// =============================================================================

// SetupNotificationHandlers registers notification event handlers with the dispatcher.
//
// PARAMETERS:
// - db: Transactor for database operations
// - blockChecker: Optional; if nil, no block filtering will be performed
// - pushSender: Optional; if nil, push is skipped
// - accountStatusChecker: Optional; if nil, all notifications are allowed (unsafe)
// - mutePolicy: Optional; if nil, STEP 3C mute evaluation is disabled (no mute enforcement)
//
// Usage:
//
//	worker.SetupNotificationHandlers(db, blockChecker, pushSender, accountStatusChecker, mutePolicy)
//
// SetupNotificationHandlers registers the notification handler for all event
// types that only need push/in-app notifications.
//
// Returns the NotificationEventHandler so callers can pass it to
// SetupNegotiationHandlers (or other fanout sites) that need both a domain
// handler AND a notification handler for the same event type.
func (w *OutboxWorker) SetupNotificationHandlers(
	db Transactor,
	blockChecker BlockChecker,
	pushSender PushSender,
	accountStatusChecker AccountStatusChecker,
	mutePolicy *policy.MutePolicy,
) (*OutboxWorker, *NotificationEventHandler) {
	// One canonical write authority: the notification repository owns the
	// insert statement, the actor binding, and the dedup key.
	inserter := notificationrepository.NewNotificationRepository()
	handler := NewNotificationEventHandler(db, blockChecker, inserter, pushSender, accountStatusChecker, w.log)
	handler.SetMutePolicy(mutePolicy)

	w.dispatcher.RegisterMultiple([]string{
		events.EventUserFollowed,
		events.EventPostLiked,
		events.EventCommentCreated,
		events.EventCommentReply,
		events.EventCommentMentioned,
		events.EventSellerResponse,
		events.EventAuctionResponse,
		events.EventPostMentioned,
		events.EventPostTagged,
		// Chat notification effect. The WebSocket realtime effect of the same
		// message is a separate outbox event handled by the realtime effect on
		// the SAME canonical outbox consumer; each row has exactly one handler
		// lifecycle.
		events.EventChatMessageNotification,
	}, handler)

	// =============================================================================
	// ORDER NOTIFICATION HANDLERS
	// =============================================================================
	w.dispatcher.RegisterMultiple([]string{
		events.EventOrderCreated,
		events.EventOrderPaid,
		"order.shipped",
		events.EventOrderCompleted,
		"order.cancelled",
		"order.cancelled_timeout",
		"order.expired",
		"order.refunded",
		"order.partially_refunded",
		"order.confirmation_extended", // Z7: was NoHandlerHandlerUnregistered, now registered
	}, handler)

	// =============================================================================
	// RESOLUTION CASE LIFECYCLE NOTIFICATION HANDLERS — T5A
	// =============================================================================
	// Every Resolution event produced by the canonical service has an active
	// consumer here. The dispatcher guard fails an unacknowledged handlerless
	// event, so an omission cannot be silently acknowledged.
	w.dispatcher.RegisterMultiple([]string{
		"resolution.opened",
		"resolution.seller_responded",
		"resolution.admin_review",
		"resolution.admin_decided",
		"resolution.settled",
		"resolution.settlement_pending",
		"resolution.settlement_failed",
	}, handler)

	// =============================================================================
	// REFUND LIFECYCLE NOTIFICATION HANDLERS
	// =============================================================================
	w.dispatcher.RegisterMultiple([]string{
		"refund.opened",
		"refund.approved",
		"refund.rejected",
	}, handler)

	// =============================================================================
	// MONEY FAILURE ADMIN NOTIFICATION HANDLERS
	// =============================================================================
	// NOTE: money.refund_failed is also handled by RefundFailedAlertHandler
	// (creates system_alert row). SetupRefundFailedAlertHandler uses the
	// fanout-ready pattern to compose alert + notification handlers.
	// Alert handler runs FIRST, then notification fanout.
	w.dispatcher.Register("money.refund_failed", handler)

	// =============================================================================
	// ORDER OVERDUE REMINDER HANDLERS - OVERDUE ENFORCEMENT CLOSURE
	// =============================================================================
	// These events trigger notifications for orders that have exceeded their
	// ready_to_ship_by deadline without being shipped.
	//
	// Events:
	// - order.overdue_reminder.seller: Notifies seller their order is overdue
	// - order.overdue_reminder.buyer: Notifies buyer their order is delayed
	w.dispatcher.RegisterMultiple([]string{
		"order.overdue_reminder.seller",
		"order.overdue_reminder.buyer",
	}, handler)

	// =============================================================================
	// MODERATION NOTIFICATION HANDLERS
	// =============================================================================
	// moderation.warning.issued: notification-only (no enforcement handler).
	// Enforcement events (moderation.*.removed / .restored) are fanned out via
	// SetupModerationHandlers — enforcement runs FIRST, then notification SECOND.
	// moderation.report.submitted / moderation.appeal.submitted: Phase 2B
	// admin-work fanout (read+action capability intersection).
	w.dispatcher.RegisterMultiple([]string{
		"moderation.warning.issued",
		"moderation.report.submitted",
		"moderation.appeal.submitted",
	}, handler)

	// =============================================================================
	// SUPPORT NOTIFICATION HANDLERS
	// =============================================================================
	w.dispatcher.RegisterMultiple([]string{
		"support.ticket.created",
		"support.ticket.resolved",
		"support.ticket.closed",
		"support.ticket_waiting_user",
		"support.ticket.user_responded",
	}, handler)

	// =============================================================================
	// NEGOTIATION NOTIFICATION HANDLERS
	// =============================================================================
	// NOTE: negotiation.started and negotiation.message_sent are wired via
	// RegisterFanout in dependencies.go because they need BOTH the chat-domain
	// handler (NegotiationStartedHandler / NegotiationMessageSentHandler) AND
	// the notification handler. Register() would panic on duplicate.
	w.dispatcher.RegisterMultiple([]string{
		"negotiation.accepted",
		"negotiation.expired",
		"negotiation.cancelled", // B1: buyer+seller notified on cancellation
	}, handler)

	// =============================================================================
	// WITHDRAWAL NOTIFICATION HANDLERS
	// =============================================================================
	w.dispatcher.RegisterMultiple([]string{
		"withdrawal.requested",
		"withdrawal.approved",
		"withdrawal.rejected",
		"withdrawal.completed",
		"withdrawal.failed",
	}, handler)

	// =============================================================================
	// VERIFICATION NOTIFICATION HANDLERS
	// =============================================================================
	w.dispatcher.RegisterMultiple([]string{
		// Seller-lifecycle events.
		"seller.verification.submitted",
		"seller.verification.approved",
		"seller.verification.rejected",
		"seller.verification.needs_resubmission",
		"seller.verification.suspended",
		"seller.verification.revoked",
		"seller.verification.under_investigation",
		"seller.verification.restored",
	}, handler)

	// =============================================================================
	// AUCTION NOTIFICATION HANDLERS
	// =============================================================================
	w.dispatcher.RegisterMultiple([]string{
		"auction.bid.placed",
		"auction.waiting_settlement",
		// auction.ended — no-winner path (P14): seller notified auction closed without bids.
		// SetupPromotionHandlers composes a fanout so promotion auto-stop also fires.
		// ORDERING: SetupPromotionHandlers must run AFTER this registration.
		"auction.ended",
	}, handler)

	// =============================================================================
	// SELLER TIER CHANGE NOTIFICATION HANDLERS — B1
	// =============================================================================
	w.dispatcher.RegisterMultiple([]string{
		"seller.tier.upgraded",
		"seller.tier.downgraded",
	}, handler)

	// =============================================================================
	// SELLER SUBSCRIPTION NOTIFICATION HANDLERS
	// =============================================================================
	// seller.subscription.expiring and seller.subscription.expired are registered
	// here (notification delivery). SetupSellerSubscriptionExpiredHandler, called
	// later in serverboot, composes auction-cancellation side-effect via fanout
	// (auction runs first, then this).
	w.dispatcher.RegisterMultiple([]string{
		"seller.subscription.expiring",
		"seller.subscription.expired",
	}, handler)

	// =============================================================================
	// PROMOTION CAMPAIGN REVIEW NOTIFICATION HANDLERS
	// =============================================================================
	w.dispatcher.RegisterMultiple([]string{
		"promotion.campaign.submitted",
		"promotion.campaign.approved",
		"promotion.campaign.rejected",
		"promotion.campaign.activated",
		"promotion.campaign.funding_expired",
		"promotion.campaign.admin_stopped",
		"promotion.campaign.completed",
		"promotion.campaign.auto_paused",
	}, handler)

	// =============================================================================
	// SOCIAL GRAPH CLEANUP HANDLERS - Block/unfollow notification history alignment
	// =============================================================================
	// On block: delete all SOCIAL-category notifications between both users.
	// On unfollow: delete the specific "user.followed" notification only.
	// Commerce/moderation/support notifications are PRESERVED (obligation history).
	w.dispatcher.RegisterMultiple([]string{
		events.EventUserBlocked,
		events.EventUserUnfollowed,
	}, handler)

	w.log.Info("Notification event handlers registered")
	return w, handler
}
