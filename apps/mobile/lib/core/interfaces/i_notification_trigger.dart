/// Notification Trigger Interface
///
/// Interface untuk trigger notifications dari modul lain.
/// Modul lain (chat, order, auth) inject interface ini tanpa
/// dependency langsung ke notification module.
///
/// NOTE (B2): creation methods were removed — notification creation moved to
/// the backend. The interface remains as the injection seam consumed by
/// existing providers (e.g. comment providers).
///
/// Size: < 100 lines (per GUIDELINES)
abstract class INotificationTrigger {}

/// Notification Types
///
/// Wire strings MUST match the notification `type` column value that the
/// backend inserts via InsertNotification / insertNotificationWithPolicy.
/// The outbox event type (e.g. "chat.room.updated") is separate from the
/// notification type stored in the DB (e.g. "chat_message").
///
/// REMOVED IN N3 (ghost types — no backend handler ever emitted these):
///   orderConfirmed, supportTicketClaimed, warningIssued, accountSuspended,
///   accountBanned, contentRemoved (old underscore wire), penaltyApplied,
///   appealSubmitted, appealApproved, appealRejected
enum NotificationType {
  // =============================================================================
  // ORDER NOTIFICATIONS
  // =============================================================================
  orderCreated('order.created'), // seller: new order to fulfill
  orderCreatedBuyer(
    'order.created.buyer',
  ), // buyer: order placement confirmation
  orderPaid('order.paid'), // seller: payment received
  orderPaidBuyer('order.paid.buyer'), // buyer: payment accepted
  orderShipped('order.shipped'),
  orderCompleted('order.completed'),
  orderCancelled('order.cancelled'),
  orderCancelledTimeout('order.cancelled_timeout'),
  orderExpired('order.expired'),
  orderRefunded('order.refunded'),
  orderPartiallyRefunded('order.partially_refunded'),
  orderConfirmationExtended('order.confirmation_extended'),
  orderOverdueReminderSeller('order.overdue_reminder.seller'),
  orderOverdueReminderBuyer('order.overdue_reminder.buyer'),

  // =============================================================================
  // REFUND LIFECYCLE — D1A + H2-C
  // =============================================================================
  refundOpened('refund.opened'),
  refundApproved('refund.approved'),
  refundRejected('refund.rejected'),

  // RESOLUTION CASE — canonical order-problem authority
  // =============================================================================
  resolutionOpened('resolution.opened'), // seller: buyer opened the case
  resolutionSellerAccepted(
    'resolution.seller_accepted',
  ), // buyer: refund selected
  resolutionSellerRejected(
    'resolution.seller_rejected',
  ), // buyer: escalated to admin
  resolutionAdminReview(
    'resolution.admin_review',
  ), // buyer/admin: needs decision
  resolutionAdminDecidedRefund(
    'resolution.admin_decided.refund',
  ), // buyer/seller: final refund decision (not release)
  resolutionSettled('resolution.settled'), // buyer: refund verified successful
  resolutionSettlementPending(
    'resolution.settlement_pending',
  ), // admin: gateway outcome pending/unknown
  resolutionSettlementFailed(
    'resolution.settlement_failed',
  ), // admin: refund or release execution failed

  // =============================================================================
  // WITHDRAWAL / PAYOUT
  // =============================================================================
  withdrawalRequested('withdrawal.requested'),
  withdrawalApproved('withdrawal.approved'),
  withdrawalRejected('withdrawal.rejected'),
  withdrawalCompleted('withdrawal.completed'),
  withdrawalFailed('withdrawal.failed'),

  // =============================================================================
  // NEGOTIATION
  // =============================================================================
  negotiationStarted('negotiation.started'),
  negotiationMessageSent('negotiation.message_sent'),
  negotiationAccepted('negotiation.accepted'),
  negotiationExpired('negotiation.expired'),
  negotiationCancelled(
    'negotiation.cancelled',
  ), // B1: both parties notified on cancellation

  // =============================================================================
  // SELLER TIER (reputation) — B1
  // =============================================================================
  sellerTierUpgraded('seller.tier.upgraded'),
  sellerTierDowngraded('seller.tier.downgraded'),

  // =============================================================================
  // VERIFICATION — user-scoped global KYC lifecycle (distinct from document-level)
  //
  // Wire values remain `seller.verification.*` because the notification worker
  // owns that contract (see KYC-CANONICAL-CLEANUP-REPORT §7). The mobile enum
  // identifier is user-scoped; the wire string is not renamed here.
  //
  // NOTE (B2): document-level `verification.document.*` wires have no backend
  // producer or handler and are intentionally absent from this catalog.
  // =============================================================================
  userVerificationSubmitted('seller.verification.submitted'),
  userVerificationApproved('seller.verification.approved'),
  userVerificationRejected('seller.verification.rejected'),
  userVerificationNeedsResubmission('seller.verification.needs_resubmission'),
  userVerificationSuspended('seller.verification.suspended'),
  userVerificationRevoked('seller.verification.revoked'),
  userVerificationUnderInvestigation('seller.verification.under_investigation'),
  userVerificationRestored('seller.verification.restored'),

  // =============================================================================
  // SELLER SUBSCRIPTION
  // =============================================================================
  sellerSubscriptionExpiring('seller.subscription.expiring'),
  sellerSubscriptionExpired('seller.subscription.expired'),

  // =============================================================================
  // AUCTION
  // =============================================================================
  auctionBidPlaced('auction.bid.placed'),
  auctionBidOutbid('auction.bid.outbid'),
  auctionWaitingSettlement('auction.waiting_settlement'),
  auctionSellerHasWinner(
    'auction.seller_has_winner',
  ), // P14: seller — winner pending claim
  auctionEndedNoWinner(
    'auction.ended_no_winner',
  ), // P14: seller — auction closed without bids
  // NOTE (B2): `auction.bnr_*` wires have no backend producer and are
  // intentionally absent from this catalog.

  // =============================================================================
  // AUCTION SETTLEMENT FAILURE / COMMERCE RESTRICTION
  // =============================================================================
  auctionSettlementFailedSellerDefault(
    'auction.settlement_failed.seller_default',
  ),
  auctionSettlementFailedBuyer('auction.settlement_failed.buyer'),
  auctionSettlementFailedRelistable('auction.settlement_failed.relistable'),

  // =============================================================================
  // MODERATION
  // =============================================================================
  moderationPostRemoved('moderation.post.removed'),
  moderationCommentRemoved('moderation.comment.removed'),
  moderationForSaleRemoved('moderation.for_sale.removed'),
  moderationAuctionRemoved('moderation.auction.removed'),
  moderationPostRestored('moderation.post.restored'),
  moderationCommentRestored('moderation.comment.restored'),
  moderationForSaleRestored('moderation.for_sale.restored'),
  moderationAuctionRestored('moderation.auction.restored'),
  moderationUserSuspended('moderation.user.suspended'),
  moderationUserRestored('moderation.user.restored'),
  moderationWarningIssued('moderation.warning.issued'),

  // =============================================================================
  // SUPPORT
  // =============================================================================
  supportTicketCreated('support.ticket.created'),
  supportTicketResolved('support.ticket.resolved'),
  supportTicketClosed('support.ticket.closed'),
  supportTicketWaitingUser(
    'support.ticket_waiting_user',
  ), // underscore before 'user', not dot
  supportTicketUserResponded('support.ticket.user_responded'),

  // =============================================================================
  // SOCIAL
  // =============================================================================
  chatMessage('chat_message'),
  userFollowed('user.followed'),
  postLiked('post.liked'),
  comment('comment'),
  commentReply('comment_reply'),
  commentMentioned('comment.mentioned'),
  sellerResponse('seller.response'),
  postMentioned('post.mentioned'),
  postTagged('post.tagged'),

  // =============================================================================
  // PROMOTION CAMPAIGN REVIEW — seller-facing unified review lifecycle
  // =============================================================================
  promotionCampaignSubmitted('promotion.campaign.submitted'),
  promotionCampaignApproved('promotion.campaign.approved'),
  promotionCampaignRejected('promotion.campaign.rejected'),

  // =============================================================================
  // PROMOTION CAMPAIGN LIFECYCLE — Batch 6C seller-facing business events.
  // Wire strings match the backend outbox/notification `type` values.
  // All five route to the seller contract list (never analytics, never a
  // payment sheet auto-open); the list re-reads backend truth on open.
  // =============================================================================
  promotionCampaignActivated('promotion.campaign.activated'),
  promotionCampaignFundingExpired('promotion.campaign.funding_expired'),
  promotionCampaignAdminStopped('promotion.campaign.admin_stopped'),
  promotionCampaignCompleted('promotion.campaign.completed'),
  promotionCampaignAutoPaused('promotion.campaign.auto_paused'),

  // =============================================================================
  // MARKETING / SYSTEM
  // =============================================================================
  promotion('promotion'),
  announcement(
    'announcement',
  ), // also the fallback for unrecognised types (see fromString)
  systemMaintenance('system_maintenance');

  const NotificationType(this.value);
  final String value;

  /// Get enum from string value.
  /// Falls back to [announcement] for unrecognised backend types so new
  /// backend types never crash the app.
  static NotificationType fromString(String value) {
    return NotificationType.values.firstWhere(
      (type) => type.value == value,
      orElse: () => NotificationType.announcement,
    );
  }

  /// Nullable variant of [fromString]: returns `null` when the value is not
  /// part of the canonical catalog instead of falling back to an unrelated
  /// type. Used by callers that must distinguish "no HiShumi type" (e.g. a
  /// push payload) rather than silently routing it as an announcement.
  static NotificationType? tryFromString(String value) {
    for (final type in NotificationType.values) {
      if (type.value == value) return type;
    }
    return null;
  }
}
