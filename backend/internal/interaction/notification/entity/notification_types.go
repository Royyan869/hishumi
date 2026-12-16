package entity

// Canonical notification type registry.
//
// This file is the ONE catalog of active notification wire types: the exact
// `type` strings stored on notification rows, carried on FCM payloads, read
// by the mobile consumer, and rendered by NotificationContent.
//
// Namespace rule: these are NOTIFICATION types (row `type` column). Outbox
// EVENT names live in platform/events and are a different namespace — they
// coincide textually for some families ("order.created") and differ for
// others (event "chat.message.notification" vs notify type "chat_message";
// event "resolution.seller_responded" vs notify types
// "resolution.seller_accepted"/"resolution.seller_rejected"). Never mix them.
//
// Rules:
//   - One wire string has exactly one constant. No aliases, no compat names.
//   - Every active notify type has exactly one constant here.
//   - Types that intentionally have no consumer (outbox allowlist entries)
//     are NOT registered here: they never become notification rows.
//   - Dead wires are deleted, not kept for history (zero-to-one).
//   - Producers/consumers reference these constants; new literals must fail
//     the registry conformance test (TestNotificationRegistry_NoDuplicates /
//     producer conformance in the worker package).
//
// Family status is documented per group. Audience is orthogonal: the same
// wire may be inserted with personal or admin_work audience per recipient
// role (e.g. resolution.seller_rejected, withdrawal.requested,
// seller.verification.submitted); the audience column — not this registry —
// decides Work Inbox visibility.

const (
	// ==========================================================================
	// SOCIAL
	// ==========================================================================
	// TypeUserFollowed is emitted when a user follows another user.
	TypeUserFollowed NotificationType = "user.followed"
	// TypePostLiked is emitted when a user likes content.
	TypePostLiked NotificationType = "post.liked"
	// TypeComment is emitted when a user comments on content.
	TypeComment NotificationType = "comment"
	// TypeCommentReply is emitted when a user replies to a comment.
	TypeCommentReply NotificationType = "comment_reply"
	// TypeCommentMentioned is emitted when a user is mentioned in a comment.
	TypeCommentMentioned NotificationType = "comment.mentioned"
	// TypeSellerResponse is emitted when a seller responds to a request with a for_sale reference.
	TypeSellerResponse NotificationType = "seller.response"
	// TypeAuctionResponse is the auction-resource variant of a seller
	// response: same handler, same copy family, distinct notify type.
	TypeAuctionResponse NotificationType = "auction.response"
	// TypePostMentioned is emitted when a user is mentioned in a post.
	TypePostMentioned NotificationType = "post.mentioned"
	// TypePostTagged is emitted when a user is tagged in a post. Tagging is
	// independent from mentioning and uses its own notification type.
	TypePostTagged NotificationType = "post.tagged"
	// TypeChatMessage is emitted when a user sends a chat message.
	TypeChatMessage NotificationType = "chat_message"

	// ==========================================================================
	// ORDER NOTIFICATION TYPES
	// ==========================================================================
	// TypeOrderCreated is emitted when an order is created (buyer places order).
	TypeOrderCreated NotificationType = "order.created"
	// TypeOrderCreatedBuyer is emitted when buyer creates an order (buyer confirmation).
	TypeOrderCreatedBuyer NotificationType = "order.created.buyer"
	// TypeOrderPaid is emitted when an order payment is confirmed.
	TypeOrderPaid NotificationType = "order.paid"
	// TypeOrderPaidBuyer is emitted when buyer's payment is confirmed (buyer confirmation).
	TypeOrderPaidBuyer NotificationType = "order.paid.buyer"
	// TypeOrderShipped is emitted when a seller marks an order as shipped.
	TypeOrderShipped NotificationType = "order.shipped"
	// TypeOrderCompleted is emitted when an order is completed and escrow is released.
	TypeOrderCompleted NotificationType = "order.completed"
	// TypeOrderCancelled is emitted when an order is cancelled.
	TypeOrderCancelled NotificationType = "order.cancelled"
	// TypeOrderCancelledTimeout is emitted when an order auto-cancels on shipment timeout.
	TypeOrderCancelledTimeout NotificationType = "order.cancelled_timeout"
	// TypeOrderExpired is emitted when an order payment expires.
	TypeOrderExpired NotificationType = "order.expired"
	// TypeOrderRefunded is emitted when an order is refunded.
	TypeOrderRefunded NotificationType = "order.refunded"
	// TypeOrderPartiallyRefunded is emitted when an order is partially refunded.
	TypeOrderPartiallyRefunded NotificationType = "order.partially_refunded"
	// TypeOrderConfirmationExtended is emitted when the buyer extends order confirmation.
	TypeOrderConfirmationExtended NotificationType = "order.confirmation_extended"
	// TypeOrderOverdueReminderSeller reminds the seller of a shipment SLA breach.
	TypeOrderOverdueReminderSeller NotificationType = "order.overdue_reminder.seller"
	// TypeOrderOverdueReminderBuyer informs the buyer of a shipment delay.
	TypeOrderOverdueReminderBuyer NotificationType = "order.overdue_reminder.buyer"

	// ==========================================================================
	// REFUND NOTIFICATION TYPES
	// ==========================================================================
	// TypeRefundOpened is emitted when a buyer requests a refund.
	TypeRefundOpened NotificationType = "refund.opened"
	// TypeRefundApproved is emitted when a refund is approved.
	TypeRefundApproved NotificationType = "refund.approved"
	// TypeRefundRejected is emitted when a refund is rejected.
	TypeRefundRejected NotificationType = "refund.rejected"

	// ==========================================================================
	// RESOLUTION CASE NOTIFICATION TYPES
	// ==========================================================================
	// Resolution is the single authority for order problems. These types are the
	// backend contract for the T5A notification pipeline; they are not aliases of
	// the legacy refund.* / dispute.* families.
	TypeResolutionOpened            NotificationType = "resolution.opened"
	TypeResolutionSellerAccepted    NotificationType = "resolution.seller_accepted"
	TypeResolutionSellerRejected    NotificationType = "resolution.seller_rejected"
	TypeResolutionAdminReview       NotificationType = "resolution.admin_review"
	TypeResolutionAdminDecided      NotificationType = "resolution.admin_decided.refund"
	TypeResolutionSettled           NotificationType = "resolution.settled"
	TypeResolutionSettlementPending NotificationType = "resolution.settlement_pending"
	TypeResolutionSettlementFailed  NotificationType = "resolution.settlement_failed"

	// ==========================================================================
	// MONEY FAILURE (ADMIN-ONLY OPERATIONAL)
	// ==========================================================================
	// TypeMoneyRefundFailed fans out to governance.alert.read holders with the
	// admin_alert audience. It never appears in the Work Inbox.
	TypeMoneyRefundFailed NotificationType = "money.refund_failed"

	// ==========================================================================
	// SUPPORT TICKET NOTIFICATION TYPES
	// ==========================================================================
	TypeSupportTicketCreated       NotificationType = "support.ticket.created"
	TypeSupportTicketResolved      NotificationType = "support.ticket.resolved"
	TypeSupportTicketClosed        NotificationType = "support.ticket.closed"
	TypeSupportTicketWaitingUser   NotificationType = "support.ticket_waiting_user"
	TypeSupportTicketUserResponded NotificationType = "support.ticket.user_responded"

	// ==========================================================================
	// NEGOTIATION NOTIFICATION TYPES (pre-order chat)
	// ==========================================================================
	TypeNegotiationStarted     NotificationType = "negotiation.started"
	TypeNegotiationMessageSent NotificationType = "negotiation.message_sent"
	TypeNegotiationAccepted    NotificationType = "negotiation.accepted"
	TypeNegotiationExpired     NotificationType = "negotiation.expired"
	TypeNegotiationCancelled   NotificationType = "negotiation.cancelled"

	// ==========================================================================
	// SELLER TIER CHANGE (reputation)
	// ==========================================================================
	TypeSellerTierUpgraded   NotificationType = "seller.tier.upgraded"
	TypeSellerTierDowngraded NotificationType = "seller.tier.downgraded"

	// ==========================================================================
	// WITHDRAWAL NOTIFICATION TYPES
	// ==========================================================================
	TypeWithdrawalRequested NotificationType = "withdrawal.requested"
	TypeWithdrawalApproved  NotificationType = "withdrawal.approved"
	TypeWithdrawalRejected  NotificationType = "withdrawal.rejected"
	TypeWithdrawalCompleted NotificationType = "withdrawal.completed"
	TypeWithdrawalFailed    NotificationType = "withdrawal.failed"

	// ==========================================================================
	// SELLER VERIFICATION LIFECYCLE
	// ==========================================================================
	TypeSellerVerificationSubmitted          NotificationType = "seller.verification.submitted"
	TypeSellerVerificationApproved           NotificationType = "seller.verification.approved"
	TypeSellerVerificationRejected           NotificationType = "seller.verification.rejected"
	TypeSellerVerificationNeedsResubmission  NotificationType = "seller.verification.needs_resubmission"
	TypeSellerVerificationSuspended          NotificationType = "seller.verification.suspended"
	TypeSellerVerificationRevoked            NotificationType = "seller.verification.revoked"
	TypeSellerVerificationUnderInvestigation NotificationType = "seller.verification.under_investigation"
	TypeSellerVerificationRestored           NotificationType = "seller.verification.restored"

	// ==========================================================================
	// SELLER SUBSCRIPTION LIFECYCLE
	// ==========================================================================
	TypeSellerSubscriptionExpiring NotificationType = "seller.subscription.expiring"
	TypeSellerSubscriptionExpired  NotificationType = "seller.subscription.expired"

	// ==========================================================================
	// AUCTION NOTIFICATION TYPES
	// ==========================================================================
	// TypeAuctionBidPlaced notifies the seller of a new bid.
	TypeAuctionBidPlaced NotificationType = "auction.bid.placed"
	// TypeAuctionBidOutbid is emitted only when a bidder loses the leading
	// position to a valid new bid. The actor is anonymized ("Penawar lain");
	// entity_id is the bid that caused the transition so two legitimate
	// outbids of the same bidder on the same auction remain distinct.
	TypeAuctionBidOutbid NotificationType = "auction.bid.outbid"
	// TypeAuctionWaitingSettlement notifies the winner to check out.
	TypeAuctionWaitingSettlement NotificationType = "auction.waiting_settlement"
	// TypeAuctionSellerHasWinner notifies the seller a winner is pending.
	TypeAuctionSellerHasWinner NotificationType = "auction.seller_has_winner"
	// TypeAuctionEndedNoWinner notifies the seller the auction closed bidless.
	TypeAuctionEndedNoWinner NotificationType = "auction.ended_no_winner"

	// ==========================================================================
	// AUCTION SETTLEMENT FAILURE / COMMERCE RESTRICTION
	// ==========================================================================
	// These types are produced from the existing auction.settlement_failed
	// outbox event. They describe the consequence for the affected party; the
	// restriction itself remains the commerce governance authority.
	TypeAuctionSettlementFailedSellerDefault NotificationType = "auction.settlement_failed.seller_default"
	TypeAuctionSettlementFailedBuyer         NotificationType = "auction.settlement_failed.buyer"
	TypeAuctionSettlementFailedRelistable    NotificationType = "auction.settlement_failed.relistable"

	// ==========================================================================
	// MODERATION USER-FACING LIFECYCLE
	// ==========================================================================
	TypeModerationPostRemoved     NotificationType = "moderation.post.removed"
	TypeModerationCommentRemoved  NotificationType = "moderation.comment.removed"
	TypeModerationForSaleRemoved  NotificationType = "moderation.for_sale.removed"
	TypeModerationAuctionRemoved  NotificationType = "moderation.auction.removed"
	TypeModerationPostRestored    NotificationType = "moderation.post.restored"
	TypeModerationCommentRestored NotificationType = "moderation.comment.restored"
	TypeModerationForSaleRestored NotificationType = "moderation.for_sale.restored"
	TypeModerationAuctionRestored NotificationType = "moderation.auction.restored"
	TypeModerationUserSuspended   NotificationType = "moderation.user.suspended"
	TypeModerationUserRestored    NotificationType = "moderation.user.restored"
	TypeModerationWarningIssued   NotificationType = "moderation.warning.issued"
	// Moderation admin-work (Phase 2B metadata minimum, admin_work audience).
	TypeModerationReportSubmitted NotificationType = "moderation.report.submitted"
	TypeModerationAppealSubmitted NotificationType = "moderation.appeal.submitted"

	// ==========================================================================
	// PROMOTION CAMPAIGN LIFECYCLE
	// ==========================================================================
	TypePromotionCampaignSubmitted      NotificationType = "promotion.campaign.submitted"
	TypePromotionCampaignApproved       NotificationType = "promotion.campaign.approved"
	TypePromotionCampaignRejected       NotificationType = "promotion.campaign.rejected"
	TypePromotionCampaignActivated      NotificationType = "promotion.campaign.activated"
	TypePromotionCampaignFundingExpired NotificationType = "promotion.campaign.funding_expired"
	TypePromotionCampaignAdminStopped   NotificationType = "promotion.campaign.admin_stopped"
	TypePromotionCampaignCompleted      NotificationType = "promotion.campaign.completed"
	TypePromotionCampaignAutoPaused     NotificationType = "promotion.campaign.auto_paused"
)

// AllNotificationTypes returns every active canonical notification wire
// type in registration order. Conformance tests pin this list: adding a
// wire without registering it here (or registering a wire no producer
// emits) must fail.
func AllNotificationTypes() []NotificationType {
	return []NotificationType{
		TypeUserFollowed,
		TypePostLiked,
		TypeComment,
		TypeCommentReply,
		TypeCommentMentioned,
		TypeSellerResponse,
		TypeAuctionResponse,
		TypePostMentioned,
		TypePostTagged,
		TypeChatMessage,
		TypeOrderCreated,
		TypeOrderCreatedBuyer,
		TypeOrderPaid,
		TypeOrderPaidBuyer,
		TypeOrderShipped,
		TypeOrderCompleted,
		TypeOrderCancelled,
		TypeOrderCancelledTimeout,
		TypeOrderExpired,
		TypeOrderRefunded,
		TypeOrderPartiallyRefunded,
		TypeOrderConfirmationExtended,
		TypeOrderOverdueReminderSeller,
		TypeOrderOverdueReminderBuyer,
		TypeRefundOpened,
		TypeRefundApproved,
		TypeRefundRejected,
		TypeResolutionOpened,
		TypeResolutionSellerAccepted,
		TypeResolutionSellerRejected,
		TypeResolutionAdminReview,
		TypeResolutionAdminDecided,
		TypeResolutionSettled,
		TypeResolutionSettlementPending,
		TypeResolutionSettlementFailed,
		TypeMoneyRefundFailed,
		TypeSupportTicketCreated,
		TypeSupportTicketResolved,
		TypeSupportTicketClosed,
		TypeSupportTicketWaitingUser,
		TypeSupportTicketUserResponded,
		TypeNegotiationStarted,
		TypeNegotiationMessageSent,
		TypeNegotiationAccepted,
		TypeNegotiationExpired,
		TypeNegotiationCancelled,
		TypeSellerTierUpgraded,
		TypeSellerTierDowngraded,
		TypeWithdrawalRequested,
		TypeWithdrawalApproved,
		TypeWithdrawalRejected,
		TypeWithdrawalCompleted,
		TypeWithdrawalFailed,
		TypeSellerVerificationSubmitted,
		TypeSellerVerificationApproved,
		TypeSellerVerificationRejected,
		TypeSellerVerificationNeedsResubmission,
		TypeSellerVerificationSuspended,
		TypeSellerVerificationRevoked,
		TypeSellerVerificationUnderInvestigation,
		TypeSellerVerificationRestored,
		TypeSellerSubscriptionExpiring,
		TypeSellerSubscriptionExpired,
		TypeAuctionBidPlaced,
		TypeAuctionBidOutbid,
		TypeAuctionWaitingSettlement,
		TypeAuctionSellerHasWinner,
		TypeAuctionEndedNoWinner,
		TypeAuctionSettlementFailedSellerDefault,
		TypeAuctionSettlementFailedBuyer,
		TypeAuctionSettlementFailedRelistable,
		TypeModerationPostRemoved,
		TypeModerationCommentRemoved,
		TypeModerationForSaleRemoved,
		TypeModerationAuctionRemoved,
		TypeModerationPostRestored,
		TypeModerationCommentRestored,
		TypeModerationForSaleRestored,
		TypeModerationAuctionRestored,
		TypeModerationUserSuspended,
		TypeModerationUserRestored,
		TypeModerationWarningIssued,
		TypeModerationReportSubmitted,
		TypeModerationAppealSubmitted,
		TypePromotionCampaignSubmitted,
		TypePromotionCampaignApproved,
		TypePromotionCampaignRejected,
		TypePromotionCampaignActivated,
		TypePromotionCampaignFundingExpired,
		TypePromotionCampaignAdminStopped,
		TypePromotionCampaignCompleted,
		TypePromotionCampaignAutoPaused,
	}
}
