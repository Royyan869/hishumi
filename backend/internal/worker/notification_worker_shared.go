package worker

import (
	"context"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"

	"github.com/google/uuid"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	"github.com/hishumi/backend/internal/interaction/notification/policy"
	"github.com/hishumi/backend/internal/realtime"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// NotificationPayload represents the expected payload structure for notification events.
type NotificationPayload struct {
	ActorID     string `json:"actor_id"`
	RecipientID string `json:"recipient_id"`
}

// PostLikedPayload represents the payload for post.liked events.
type PostLikedPayload struct {
	ActorID     string `json:"actor_id"`
	RecipientID string `json:"recipient_id"`
	PostID      string `json:"post_id"`
	// OccurrenceAt identifies the specific LIKE occurrence (the post_likes
	// row's created_at, RFC3339Nano). The delivery guard uses it to reject
	// stale events for an occurrence that was unliked, so a LIKE after an
	// UNLIKE (a new occurrence) can never be confused with the old event.
	OccurrenceAt string `json:"occurrence_at,omitempty"`
}

// CommentCreatedPayload represents the payload for comment.created events.
type CommentCreatedPayload struct {
	CommentID string `json:"comment_id"`
	PostID    string `json:"post_id"`
	AuthorID  string `json:"author_id"`
	CreatedAt string `json:"created_at"`
}

// CommentReplyPayload represents the payload for comment.reply events.
type CommentReplyPayload struct {
	CommentID      string `json:"comment_id"`
	PostID         string `json:"post_id"`
	AuthorID       string `json:"author_id"`
	ParentAuthorID string `json:"parent_author_id"`
	ParentID       string `json:"parent_id"`
	CreatedAt      string `json:"created_at"`
}

// CommentMentionedPayload represents the payload for comment.mentioned events.
// Each event is per-mentioned-user; recipient = mentioned_user_id, actor =
// comment author.
type CommentMentionedPayload struct {
	CommentID       string `json:"comment_id"`
	PostID          string `json:"post_id"`
	AuthorID        string `json:"author_id"`
	MentionedUserID string `json:"mentioned_user_id"`
	CreatedAt       string `json:"created_at,omitempty"`
}

// SellerResponsePayload represents the payload for seller.response / auction.response events.
// Canonical shape (Closure): request_creator_id is recipient (content author), seller_id is actor,
// resource_id + resource_type discriminate for_sale vs auction. No legacy aliases.
type SellerResponsePayload struct {
	CommentID        string `json:"comment_id"`
	PostID           string `json:"post_id"`
	ResourceID       string `json:"resource_id"`
	ResourceType     string `json:"resource_type"`
	SellerID         string `json:"seller_id"`
	RequestCreatorID string `json:"request_creator_id"`
	CreatedAt        string `json:"created_at"`
}

// PostMentionedPayload represents the payload for post.mentioned events.
type PostMentionedPayload struct {
	PostID          string `json:"post_id"`
	AuthorID        string `json:"author_id"`
	MentionedUserID string `json:"mentioned_user_id"`
	CreatedAt       string `json:"created_at,omitempty"`
}

// PostTaggedPayload represents the payload for post.tagged events.
type PostTaggedPayload struct {
	PostID       string `json:"post_id"`
	AuthorID     string `json:"author_id"`
	TaggedUserID string `json:"tagged_user_id"`
	CreatedAt    string `json:"created_at,omitempty"`
}

// ChatMessagePayload represents the payload for chat.message events.
type ChatMessagePayload struct {
	RoomID      string `json:"room_id"`
	MessageID   string `json:"message_id"`
	SenderID    string `json:"sender_id"`
	RecipientID string `json:"recipient_id"`
	MessageType string `json:"message_type"`
	CreatedAt   string `json:"created_at"`
}

// OrderPayload represents the payload for order events.
// Financial amount buyer_funded_base_amount is not included â€” projection re-queries write model.
// Escrow state is not included â€” it lives only in the escrows table (sole authority).
type OrderPayload struct {
	OrderID          string `json:"order_id"`
	BuyerID          string `json:"buyer_id"`
	SellerID         string `json:"seller_id"`
	SourceType       string `json:"source_type"`
	SourceID         string `json:"source_id"`
	Status           string `json:"status"`
	Subtotal         int64  `json:"subtotal"`
	ShippingTotal    int64  `json:"shipping_total"`
	CommissionAmount int64  `json:"commission_amount"`
	CreatedAt        int64  `json:"created_at"`
}

// ModerationRemovedPayload represents the payload for moderation removal events.
type ModerationRemovedPayload struct {
	CaseID       string `json:"case_id"`
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
	DecisionNote string `json:"decision_note,omitempty"`
}

// ModerationRestoredPayload represents the payload for moderation restoration events.
type ModerationRestoredPayload struct {
	CaseID       string `json:"case_id"`
	AppealID     string `json:"appeal_id"`
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
}

// SupportTicketPayload represents the payload for support ticket events.
type SupportTicketPayload struct {
	TicketID      string `json:"ticket_id"`
	UserID        string `json:"user_id"`
	AdminID       string `json:"admin_id,omitempty"`
	ChatRoomID    string `json:"chat_room_id,omitempty"`
	Status        string `json:"status"`
	Category      string `json:"category,omitempty"`
	Priority      string `json:"priority,omitempty"`
	LinkedOrderID string `json:"linked_order_id,omitempty"`
}

// AuctionBidPayload represents the payload for auction.bid.placed events.
type AuctionBidPayload struct {
	BidID            string `json:"bid_id"`
	AuctionID        string `json:"auction_id"`
	BidderID         string `json:"bidder_id"`
	Amount           int64  `json:"amount"`
	PreviousWinnerID string `json:"previous_winner_id,omitempty"`
}

// AuctionLifecyclePayload represents the payload for auction lifecycle events
// (auction.waiting_settlement, auction.ended, etc.) produced by buildAuctionPayload.
//
// CancelReason is stamped ONLY on auction.cancelled events (see
// auctionentity.CancelReason â€” internal outbox vocabulary, never a public
// wire field). Empty for all other lifecycle events.
type AuctionLifecyclePayload struct {
	AuctionID     string  `json:"auction_id"`
	SellerID      string  `json:"seller_id"`
	Status        string  `json:"status"`
	CurrentBid    *int64  `json:"current_bid,omitempty"`
	CurrentWinner *string `json:"current_winner,omitempty"`
	CancelReason  string  `json:"cancel_reason,omitempty"`
}

// SellerSubscriptionExpiringPayload represents the payload for seller.subscription.expiring events.
type SellerSubscriptionExpiringPayload struct {
	SubscriptionID  string `json:"subscription_id"`
	UserID          string `json:"user_id"`
	ExpiresAt       string `json:"expires_at"`
	DaysUntilExpiry int    `json:"days_until_expiry"`
}

// SellerSubscriptionExpiredPayload represents the payload for seller.subscription.expired events.
type SellerSubscriptionExpiredPayload struct {
	SubscriptionID string `json:"subscription_id"`
	UserID         string `json:"user_id"`
}

// SellerTierChangedPayload represents the payload for seller tier change events.
// Produced by SellerReputationRecomputeWorker on each tier transition.
type SellerTierChangedPayload struct {
	SellerID     string `json:"seller_id"`
	PreviousTier string `json:"previous_tier"`
	NewTier      string `json:"new_tier"`
	EvaluatedAt  string `json:"evaluated_at"`
	WindowDays   int    `json:"window_days"`
}

// NegotiationPayload represents the payload for negotiation events.
type NegotiationPayload struct {
	SessionID    string `json:"session_id"`
	ChatRoomID   string `json:"chat_room_id"`
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
	BuyerID      string `json:"buyer_id"`
	SellerID     string `json:"seller_id"`
	SenderID     string `json:"sender_id"`
	// ActorID is the real participant who acted (buyer for started, sender for
	// message_sent, accepter for accepted, canceller for cancelled). Legacy
	// events without it are system-caused: delivered as the system actor,
	// never as a nil identity.
	ActorID string `json:"actor_id,omitempty"`
	Price   int64  `json:"price,omitempty"`
	Status  string `json:"status,omitempty"`
}

// WithdrawalPayload represents the payload for withdrawal events.
type WithdrawalPayload struct {
	WithdrawalID string `json:"withdrawal_id"`
	SellerID     string `json:"seller_id"`
	Amount       int64  `json:"amount"`
	ApprovedBy   string `json:"approved_by,omitempty"`
	RejectedBy   string `json:"rejected_by,omitempty"`
}

// SellerVerificationPayload represents the payload for seller-lifecycle
// verification events (seller.verification.*). The seller_id is the
// authoritative target.
type SellerVerificationPayload struct {
	SellerID    string `json:"seller_id"`
	Status      string `json:"status,omitempty"`
	Reason      string `json:"reason,omitempty"`
	ApprovedBy  string `json:"approved_by,omitempty"`
	RejectedBy  string `json:"rejected_by,omitempty"`
	RequestedBy string `json:"requested_by,omitempty"`
	// The remaining admin decisions each carry their own actor key (see
	// VerificationService.emitEventTx). Dropping them would surface an
	// anonymous "admin" while the identity is right there in the payload.
	SuspendedBy    string `json:"suspended_by,omitempty"`
	RevokedBy      string `json:"revoked_by,omitempty"`
	InvestigatedBy string `json:"investigated_by,omitempty"`
	RestoredBy     string `json:"restored_by,omitempty"`
}

// ReportSubmittedPayload is the outbox payload for moderation.report.submitted.
// Metadata minimum per owner rule: routing keys + deep-link target only.
// No reason_note (free text), no evidence snapshot, no reporter identity.
type ReportSubmittedPayload struct {
	ReportID    string `json:"report_id"`
	CaseID      string `json:"case_id"`
	SubjectType string `json:"subject_type"`
	ReasonCode  string `json:"reason_code"`
	CreatedAt   string `json:"created_at"`
}

// AppealSubmittedPayload is the outbox payload for moderation.appeal.submitted.
// Metadata minimum per owner rule: no appeal message content.
type AppealSubmittedPayload struct {
	AppealID   string `json:"appeal_id"`
	DecisionID string `json:"decision_id"`
	CreatedAt  string `json:"created_at"`
}

// reviewerID resolves the human who caused a seller-verification lifecycle
// transition, in the canonical order every admin decision is emitted with.
//
// It returns "" when the payload names no reviewer: such an event has no known
// human cause and must degrade to the system actor â€” never to the seller, who
// is the SUBJECT of the decision, not its cause.
func (p SellerVerificationPayload) reviewerID() string {
	for _, raw := range []string{
		p.ApprovedBy, p.RejectedBy, p.RequestedBy,
		p.SuspendedBy, p.RevokedBy, p.InvestigatedBy, p.RestoredBy,
	} {
		if _, err := uuid.Parse(raw); err == nil {
			return raw
		}
	}
	return ""
}

// ExternalProductReviewPayload represents the payload for external_product.review.* events.

// PromotionCampaignPayload is the canonical promotion.campaign.* payload.
// It carries only seller-safe review facts; no Admin-only notes.
type PromotionCampaignPayload struct {
	ContractID       string `json:"contract_id"`
	SellerID         string `json:"seller_id"`
	Kind             string `json:"kind"`
	Status           string `json:"status"`
	RequiresPayment  bool   `json:"requires_payment,omitempty"`
	AmountDueRupiah  int64  `json:"amount_due_rupiah,omitempty"`
	FundingExpiresAt string `json:"funding_expires_at,omitempty"`
	Activated        bool   `json:"activated,omitempty"`
	RejectionReason  string `json:"rejection_reason,omitempty"`
}

// notificationInfo holds info needed for push notification after DB insert.
type notificationInfo struct {
	notificationID uuid.UUID // Set after DB insert
	inserted       bool      // True when a new DB row was inserted (not dedup no-op)
	recipientID    uuid.UUID
	actor          notificationentity.Actor
	notifyType     notificationentity.NotificationType
	category       policy.NotificationCategory
	title          string
	body           string
	data           map[string]interface{} // Navigation data
	allowDB        bool                   // Whether to store in DB
	allowPush      bool                   // Whether to send push
	filterReason   string                 // Reason for filtering (for logging)
}

// Handle processes an outbox event and creates a notification.
//
// 1 event = 1 transaction pattern:
// - Extract payload
// - Insert notification with navigation data
// - Send push notification (non-blocking, failures don't affect notification record)
// - Mark outbox as succeeded (done by worker)
// ============================================================================
// POLICY LAYER HELPERS (SESSION 2)
// ============================================================================

// applyPolicyLayer applies all policy checks and returns the processed notification info.
// This is the MAIN ENTRY POINT for policy enforcement.
func (h *NotificationEventHandler) applyPolicyLayer(
	ctx context.Context,
	recipientID uuid.UUID,
	actor notificationentity.Actor,
	notifyType notificationentity.NotificationType,
	data map[string]interface{},
	audience notificationentity.Audience,
) (notificationInfo, error) {
	// STEP 1: Determine category
	category := policy.GetCategory(notifyType)

	// Policy gates are keyed by user id. System and anonymized actors have
	// none, and no gate may observe a sentinel identity.
	actorID := actor.UserID()

	// STEP 2: Account status filtering
	var allowDB, allowPush bool
	var filterReason string

	if h.policyFilter != nil {
		decision, err := h.policyFilter.ShouldDeliver(ctx, recipientID, category, notifyType)
		if err != nil {
			return notificationInfo{}, fmt.Errorf("recipient policy check failed: %w", err)
		}
		allowDB = decision.AllowDB
		allowPush = decision.AllowPush
		filterReason = decision.Reason
	} else {
		// No filter configured - allow everything (unsafe)
		allowDB = true
		allowPush = true
		filterReason = "no_filter_configured"
	}

	// STEP 3: Block policy check (for social notifications)
	finalActor := actor
	if category == policy.Social || category == policy.Marketing {
		if h.policyBlock != nil {
			action, err := h.policyBlock.ShouldApplyBlock(ctx, actorID, recipientID, category)
			if err != nil {
				return notificationInfo{}, fmt.Errorf("block policy check failed: %w", err)
			}
			if !action.Deliver {
				// Block this notification
				return notificationInfo{
					notificationID: uuid.Nil,
					recipientID:    recipientID,
					actor:          actor,
					notifyType:     notifyType,
					category:       category,
					title:          "",
					body:           "",
					data:           data,
					allowDB:        false,
					allowPush:      false,
					filterReason:   action.Reason,
				}, nil
			}
			if action.Anonymize {
				// For social, anonymization means don't deliver
				return notificationInfo{
					notificationID: uuid.Nil,
					recipientID:    recipientID,
					actor:          actor,
					notifyType:     notifyType,
					category:       category,
					title:          "",
					body:           "",
					data:           data,
					allowDB:        false,
					allowPush:      false,
					filterReason:   "social_anonymized_to_blocked",
				}, nil
			}
		}

		// STEP 3B: Actor lifecycle check â€” delivery-time sender governance.
		// Banned/deleted actors must not have their identity surface even for
		// historical outbox events; suspended actors may deliver in-app only.
		if h.policyFilter != nil {
			actorDecision, err := h.policyFilter.ShouldDeliverFromActor(ctx, actorID, category)
			if err != nil {
				return notificationInfo{}, fmt.Errorf("actor policy check failed: %w", err)
			}
			if !actorDecision.AllowDB {
				return notificationInfo{
					notificationID: uuid.Nil,
					recipientID:    recipientID,
					actor:          actor,
					notifyType:     notifyType,
					category:       category,
					title:          "",
					body:           "",
					data:           data,
					allowDB:        false,
					allowPush:      false,
					filterReason:   actorDecision.Reason,
				}, nil
			}
			// Suspended actor: restrict push even if recipient status allows it.
			if !actorDecision.AllowPush {
				allowPush = false
			}
		}

		// STEP 3C: Mute policy â€” chat notification surface only.
		// Recipient-muted-sender suppresses delivery on every channel.
		// Sender-muted-recipient has no delivery effect (direction-specific).
		// Block (STEP 3) always wins before mute is evaluated.
		if h.policyMute != nil && notifyType == notificationentity.TypeChatMessage {
			muteAction, err := h.policyMute.ShouldApplyMute(ctx, actorID, recipientID)
			if err != nil {
				return notificationInfo{}, fmt.Errorf("mute policy check failed: %w", err)
			}
			if muteAction.Suppressed {
				h.log.Info("mute.notification.suppressed",
					zap.String("notify_type", string(notifyType)),
					zap.String("reason", muteAction.Reason),
				)
				// Mute enforced: suppress both in-app and push.
				return notificationInfo{
					notificationID: uuid.Nil,
					recipientID:    recipientID,
					actor:          actor,
					notifyType:     notifyType,
					category:       category,
					title:          "",
					body:           "",
					data:           data,
					allowDB:        false,
					allowPush:      false,
					filterReason:   muteAction.Reason,
				}, nil
			}
			// Not muted: continue delivery unchanged.
		}
	} else if category == policy.CommerceCritical || category == policy.Moderation {
		// STEP 4: Block bypass with anonymization for commerce/moderation
		if h.policyBlock != nil {
			action, err := h.policyBlock.ShouldApplyBlock(ctx, actorID, recipientID, category)
			if err != nil {
				return notificationInfo{}, fmt.Errorf("block policy check failed: %w", err)
			}
			if action.Anonymize {
				// Identity is hidden from the recipient. The anonymized actor
				// carries the role label instead of the user id â€” the schema
				// stores it as a first-class state, not a smuggled data key.
				actorDisplay := policy.InferActorDisplayFromNotificationType(notifyType, actorID, recipientID, data)
				finalActor = notificationentity.AnonymizedActor(actorDisplay)
			}
		}
	}

	// Get title and body from the ONE canonical content authority.
	// Audience is an input: admin_work rows render the operator triage copy.
	title, body := notificationentity.NotificationContent(notifyType, data, audience)

	return notificationInfo{
		notificationID: uuid.Nil, // Set after DB insert
		recipientID:    recipientID,
		actor:          finalActor,
		notifyType:     notifyType,
		category:       category,
		title:          title,
		body:           body,
		data:           data,
		allowDB:        allowDB,
		allowPush:      allowPush,
		filterReason:   filterReason,
	}, nil
}

// insertNotificationWithPolicy inserts a notification after applying policy checks.
// Returns notificationInfo with policy decisions applied.
//
// The audience defaults to personal: this is the canonical default for every
// personal producer (the ~70 non-admin call sites). Admin-work and admin-alert
// fanout use insertNotificationWithAudience with an explicit audience —
// never by re-deriving it from the type here.
//
// AUDIT TRAIL (SESSION 3): Logs delivery events to notification_delivery_log.
//
// Optional preconditions run INSIDE the same transaction as the notification
// insert. When a precondition returns false the insert is skipped (treated as
// a dedup no-op: no notification, no push). Used by post.liked to confirm
// the like row still exists at delivery time so an UNLIKE that raced an
// in-flight event never leaves a stale notification.
func (h *NotificationEventHandler) insertNotificationWithPolicy(
	ctx context.Context,
	recipientID uuid.UUID,
	actor notificationentity.Actor,
	notifyType notificationentity.NotificationType,
	entityID uuid.UUID,
	data map[string]interface{},
	preconditions ...func(tx dbpkg.Tx) (bool, error),
) (notificationInfo, error) {
	return h.insertNotificationWithAudience(
		ctx,
		recipientID,
		actor,
		notifyType,
		entityID,
		data,
		notificationentity.AudiencePersonal,
		preconditions...,
	)
}

// insertNotificationWithAudience inserts a notification with an explicit
// audience after applying policy checks. It is the single write authority
// for the audience column: every admin-work and admin-alert row is produced
// through this function with its audience set per insert — by the caller's
// recipient role (admin fanout vs. user copy), never by the notification
// type. Shared types therefore carry different audiences per insert.
func (h *NotificationEventHandler) insertNotificationWithAudience(
	ctx context.Context,
	recipientID uuid.UUID,
	actor notificationentity.Actor,
	notifyType notificationentity.NotificationType,
	entityID uuid.UUID,
	data map[string]interface{},
	audience notificationentity.Audience,
	preconditions ...func(tx dbpkg.Tx) (bool, error),
) (notificationInfo, error) {
	// Apply policy layer. A policy lookup failure returns an error here,
	// before any notification state is committed, so the outbox retries.
	// The audience is passed through so title/body render the correct copy
	// for admin_work rows (operator triage) vs personal rows.
	info, err := h.applyPolicyLayer(ctx, recipientID, actor, notifyType, data, audience)
	if err != nil {
		return notificationInfo{}, err
	}

	// Generate a notification ID for logging (will be replaced by actual ID after insert)
	notificationID := uuid.New()

	// Check if DB insertion is allowed
	if !info.allowDB {
		h.log.Debug("Notification blocked by policy (DB)",
			zap.String("recipient_id", recipientID.String()),
			zap.String("type", string(notifyType)),
			zap.String("reason", info.filterReason),
		)

		// AUDIT: Log skipped notification
		h.logDelivery(ctx, notificationID, recipientID, "in_app", "skipped", info.filterReason, map[string]interface{}{
			"category": string(info.category),
			"type":     string(notifyType),
		})

		info.notificationID = notificationID
		info.inserted = false
		return info, nil // Return empty info, no error
	}

	// Insert notification through the canonical write authority.
	var insertedNotificationID uuid.UUID
	var inserted bool
	err = h.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		for _, pre := range preconditions {
			if pre == nil {
				continue
			}
			ok, preErr := pre(tx)
			if preErr != nil {
				return preErr
			}
			if !ok {
				// Precondition not met (e.g. like row already removed): treat
				// as handled no-op, no notification, no push.
				return nil
			}
		}
		n := notificationentity.NewNotification(
			recipientID,
			info.actor,
			notifyType,
			entityID,
			info.data,
		)
		n.Audience = audience
		insertedID, wasInserted, err := h.notificationInserter.Insert(ctx, tx, n)
		if err != nil {
			return err
		}
		insertedNotificationID = insertedID
		inserted = wasInserted

		// NOTIFICATION CREATED â†’ REALTIME EVENT (TASK_5).
		//
		// Emitted ONLY when a row was actually written (wasInserted=true): the
		// dedup no-op must never produce a notification.created event. The
		// outbox insert runs in the SAME transaction as the notification
		// INSERT, so the event exists if and only if the notification commits â€”
		// a rollback removes both, and a retry re-runs both. Delivery is
		// asynchronous via the realtime effect on the canonical outbox consumer
		// (never inside this transaction).
		if wasInserted && h.realtimeOutbox != nil {
			unreadCount := 0
			if h.unreadCounter != nil {
				count, countErr := h.unreadCounter.CountUnread(ctx, tx, recipientID)
				if countErr != nil {
					return fmt.Errorf("count unread for notification.created failed: %w", countErr)
				}
				unreadCount = count
			}
			payload := map[string]interface{}{
				"recipient_id":    recipientID.String(),
				"notification_id": insertedID.String(),
				"type":            string(notifyType),
				"unread_count":    unreadCount,
			}
			// Deterministic per-notification key: a replayed insert that
			// dedups never reaches this branch, and the outbox unique
			// (idempotency_key) makes the emit itself idempotent.
			idempotencyKey := "notification.created." + insertedID.String()
			if outboxErr := h.realtimeOutbox.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(realtime.EventTypeNotificationCreated, uuid.Nil, payload, idempotencyKey)); outboxErr != nil {
				return fmt.Errorf("insert notification.created outbox event failed: %w", outboxErr)
			}
		}

		// DURABLE PUSH DISPATCH (Step 7D-1). The obligation row is written in
		// the SAME transaction as the notification INSERT: no committed
		// notification can exist without its push-dispatch obligation, and a
		// rollback removes both. Dedup no-ops (wasInserted=false) and
		// push-ineligible notifications produce no row.
		if wasInserted && info.allowPush && h.pushSender != nil && h.pushDispatch != nil {
			pushData := buildPushNotificationMap(info, insertedID, recipientID)
			if dispatchErr := h.pushDispatch.EnqueueTokenObligationsTx(
				ctx, tx, insertedID, recipientID, info.title, info.body, pushData,
			); dispatchErr != nil {
				return fmt.Errorf("enqueue durable push dispatch failed: %w", dispatchErr)
			}
		}
		return nil
	})

	if err != nil {
		// AUDIT: Log failed insertion
		h.logDelivery(ctx, notificationID, recipientID, "in_app", "failed", err.Error(), map[string]interface{}{
			"category": string(info.category),
			"type":     notifyType,
		})

		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	// Dedup no-op: the (recipient, actor_key, type, entity) tuple already
	// exists. Treated as handled (idempotent) but push must NOT be sent.
	if !inserted {
		info.notificationID = uuid.Nil
		info.inserted = false
		h.logDelivery(ctx, notificationID, recipientID, "in_app", "skipped", "dedup_no_insert", map[string]interface{}{
			"category": string(info.category),
			"type":     string(notifyType),
		})
		return info, nil
	}

	// Set the actual notification ID for push logging
	info.notificationID = insertedNotificationID
	info.inserted = true

	// AUDIT: Log successful in-app delivery
	metadata := map[string]interface{}{
		"category":   string(info.category),
		"type":       string(notifyType),
		"allowPush":  info.allowPush,
		"actor_kind": string(info.actor.Kind()),
	}
	if !info.actor.IsUser() {
		metadata["anonymized"] = info.actor.Kind() == notificationentity.ActorKindAnonymized
	}

	h.logDelivery(ctx, insertedNotificationID, recipientID, "in_app", "sent", "", metadata)

	return info, nil
}

// logDelivery is a helper that logs delivery events without affecting the main flow.
// Logging failures are silently ignored to ensure delivery is not impacted.
func (h *NotificationEventHandler) logDelivery(
	ctx context.Context,
	notificationID, recipientID uuid.UUID,
	channel, status, reason string,
	metadata map[string]interface{},
) {
	if h.deliveryLogger == nil {
		return
	}

	// Non-blocking async logging
	go func() {
		// Use background context to ensure logging completes even if caller cancels
		bgCtx := context.Background()
		h.deliveryLogger.LogDelivery(bgCtx, notificationID, recipientID, channel, status, reason, metadata)
	}()
}

// handleUserFollowed processes user.followed events.
// UPDATED: Uses policy layer for filtering (SESSION 2).
