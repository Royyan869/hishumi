/// Notification display domain service
///
/// Provides business logic for notification display properties.
/// This service is pure domain logic with no Flutter dependencies.
library;

import 'package:hishumi/core/interfaces/i_notification_trigger.dart';

/// Display color enum (pure domain, no Flutter dependency)
enum NotificationDisplayColor {
  green,
  red,
  orange,
  blue,
  pink,
  indigo,
  deepOrange,
  teal,
  cyan,
  grey,
  purple,
}

/// Icon data enum (pure domain, no Flutter dependency)
enum NotificationDisplayIcon {
  shoppingBag,
  cancel,
  assignmentReturn,
  checkCircle,
  error,
  hourglassEmpty,
  verifiedUser,
  chat,
  security,
  favorite,
  comment,
  alternateEmail,
  article,
  campaign,
  build,
  supportAgent,
  warning,
  block,
  delete,
  gavel,
}

/// Notification display metadata
class NotificationDisplayMetadata {
  final NotificationDisplayIcon icon;
  final NotificationDisplayColor color;

  const NotificationDisplayMetadata({required this.icon, required this.color});
}

/// Notification display service
class NotificationDisplayService {
  const NotificationDisplayService();

  /// Get display metadata for a notification type
  NotificationDisplayMetadata getDisplayMetadata(NotificationType type) {
    return NotificationDisplayMetadata(
      icon: _getIcon(type),
      color: _getColor(type),
    );
  }

  /// Get icon for notification type
  NotificationDisplayIcon _getIcon(NotificationType type) {
    switch (type) {
      // Order
      case NotificationType.orderCreated:
      case NotificationType.orderCreatedBuyer:
      case NotificationType.orderPaidBuyer:
      case NotificationType.orderPaid:
      case NotificationType.orderShipped:
        return NotificationDisplayIcon.shoppingBag;
      case NotificationType.orderExpired:
      case NotificationType.orderCancelled:
      case NotificationType.orderCancelledTimeout:
        return NotificationDisplayIcon.cancel;
      case NotificationType.orderCompleted:
        return NotificationDisplayIcon.checkCircle;
      case NotificationType.orderRefunded:
      case NotificationType.orderPartiallyRefunded:
        return NotificationDisplayIcon.assignmentReturn;
      case NotificationType.orderConfirmationExtended:
      case NotificationType.orderOverdueReminderSeller:
      case NotificationType.orderOverdueReminderBuyer:
        return NotificationDisplayIcon.hourglassEmpty;
      // Refund
      case NotificationType.refundOpened:
        return NotificationDisplayIcon.assignmentReturn;
      case NotificationType.refundApproved:
        return NotificationDisplayIcon.checkCircle;
      case NotificationType.refundRejected:
        return NotificationDisplayIcon.cancel;
      // Resolution Case — canonical order-problem authority
      case NotificationType.resolutionOpened:
        return NotificationDisplayIcon.warning;
      case NotificationType.resolutionSellerAccepted:
        return NotificationDisplayIcon.checkCircle;
      case NotificationType.resolutionSellerRejected:
        return NotificationDisplayIcon.cancel;
      case NotificationType.resolutionAdminReview:
        return NotificationDisplayIcon.gavel;
      case NotificationType.resolutionAdminDecidedRefund:
        return NotificationDisplayIcon.assignmentReturn;
      case NotificationType.resolutionSettled:
        return NotificationDisplayIcon.checkCircle;
      case NotificationType.resolutionSettlementPending:
        return NotificationDisplayIcon.hourglassEmpty;
      case NotificationType.resolutionSettlementFailed:
        return NotificationDisplayIcon.error;
      // Withdrawal
      case NotificationType.withdrawalRequested:
      case NotificationType.withdrawalApproved:
      case NotificationType.withdrawalCompleted:
      case NotificationType.withdrawalRejected:
        return NotificationDisplayIcon.checkCircle;
      case NotificationType.withdrawalFailed:
        return NotificationDisplayIcon.error;
      // Negotiation
      case NotificationType.negotiationStarted:
      case NotificationType.negotiationMessageSent:
      case NotificationType.negotiationAccepted:
      case NotificationType.negotiationExpired:
        return NotificationDisplayIcon.article;
      case NotificationType.negotiationCancelled:
        return NotificationDisplayIcon.cancel;
      // Verification (seller lifecycle; document-level wires have no
      // backend producer and are not in the catalog)
      case NotificationType.userVerificationApproved:
        return NotificationDisplayIcon.verifiedUser;
      case NotificationType.userVerificationRejected:
        return NotificationDisplayIcon.cancel;
      case NotificationType.userVerificationSubmitted:
      case NotificationType.userVerificationNeedsResubmission:
        return NotificationDisplayIcon.article;
      case NotificationType.userVerificationSuspended:
        return NotificationDisplayIcon.block;
      case NotificationType.userVerificationRevoked:
        return NotificationDisplayIcon.cancel;
      case NotificationType.userVerificationUnderInvestigation:
        return NotificationDisplayIcon.warning;
      case NotificationType.userVerificationRestored:
        return NotificationDisplayIcon.verifiedUser;
      // Seller subscription
      case NotificationType.sellerSubscriptionExpiring:
      case NotificationType.sellerSubscriptionExpired:
        return NotificationDisplayIcon.warning;
      // Seller tier — B1
      case NotificationType.sellerTierUpgraded:
        return NotificationDisplayIcon.checkCircle;
      case NotificationType.sellerTierDowngraded:
        return NotificationDisplayIcon.warning;
      // Auction
      case NotificationType.auctionBidPlaced:
        return NotificationDisplayIcon.shoppingBag;
      case NotificationType.auctionBidOutbid:
        return NotificationDisplayIcon.warning;
      case NotificationType.auctionWaitingSettlement:
        return NotificationDisplayIcon.gavel;
      case NotificationType.auctionSellerHasWinner:
        return NotificationDisplayIcon.gavel;
      case NotificationType.auctionEndedNoWinner:
        return NotificationDisplayIcon.warning;
      case NotificationType.auctionSettlementFailedSellerDefault:
      case NotificationType.auctionSettlementFailedBuyer:
        return NotificationDisplayIcon.warning;
      case NotificationType.auctionSettlementFailedRelistable:
        return NotificationDisplayIcon.gavel;
      // Moderation
      case NotificationType.moderationPostRemoved:
      case NotificationType.moderationCommentRemoved:
      case NotificationType.moderationForSaleRemoved:
      case NotificationType.moderationAuctionRemoved:
        return NotificationDisplayIcon.delete;
      case NotificationType.moderationUserSuspended:
      case NotificationType.moderationWarningIssued:
        return NotificationDisplayIcon.warning;
      case NotificationType.moderationPostRestored:
      case NotificationType.moderationCommentRestored:
      case NotificationType.moderationForSaleRestored:
      case NotificationType.moderationAuctionRestored:
      case NotificationType.moderationUserRestored:
        return NotificationDisplayIcon.checkCircle;
      // Support
      case NotificationType.supportTicketCreated:
      case NotificationType.supportTicketResolved:
      case NotificationType.supportTicketClosed:
      case NotificationType.supportTicketWaitingUser:
      case NotificationType.supportTicketUserResponded:
        return NotificationDisplayIcon.supportAgent;
      // Social
      case NotificationType.chatMessage:
        return NotificationDisplayIcon.chat;
      case NotificationType.postLiked:
        return NotificationDisplayIcon.favorite;
      case NotificationType.comment:
      case NotificationType.commentReply:
        return NotificationDisplayIcon.comment;
      case NotificationType.postMentioned:
      case NotificationType.commentMentioned:
      case NotificationType.postTagged:
        return NotificationDisplayIcon.alternateEmail;
      case NotificationType.userFollowed:
      case NotificationType.sellerResponse:
        return NotificationDisplayIcon.article;
      // Promotion campaign review
      case NotificationType.promotionCampaignSubmitted:
        return NotificationDisplayIcon.article;
      case NotificationType.promotionCampaignApproved:
        return NotificationDisplayIcon.checkCircle;
      case NotificationType.promotionCampaignRejected:
        return NotificationDisplayIcon.cancel;
      // Promotion campaign lifecycle — Batch 6C informational events
      case NotificationType.promotionCampaignActivated:
        return NotificationDisplayIcon.checkCircle;
      case NotificationType.promotionCampaignFundingExpired:
        return NotificationDisplayIcon.hourglassEmpty;
      case NotificationType.promotionCampaignAdminStopped:
        return NotificationDisplayIcon.cancel;
      case NotificationType.promotionCampaignCompleted:
        return NotificationDisplayIcon.checkCircle;
      case NotificationType.promotionCampaignAutoPaused:
        return NotificationDisplayIcon.warning;
      // Marketing / system
      case NotificationType.promotion:
      case NotificationType.announcement:
        return NotificationDisplayIcon.campaign;
      case NotificationType.systemMaintenance:
        return NotificationDisplayIcon.build;
    }
  }

  /// Get color for notification type
  NotificationDisplayColor _getColor(NotificationType type) {
    switch (type) {
      // Order
      case NotificationType.orderCreated:
      case NotificationType.orderCreatedBuyer:
      case NotificationType.orderPaidBuyer:
      case NotificationType.orderPaid:
      case NotificationType.orderShipped:
        return NotificationDisplayColor.green;
      case NotificationType.orderExpired:
      case NotificationType.orderCancelled:
      case NotificationType.orderCancelledTimeout:
        return NotificationDisplayColor.red;
      case NotificationType.orderCompleted:
        return NotificationDisplayColor.green;
      case NotificationType.orderRefunded:
      case NotificationType.orderPartiallyRefunded:
        return NotificationDisplayColor.orange;
      case NotificationType.orderConfirmationExtended:
      case NotificationType.orderOverdueReminderSeller:
      case NotificationType.orderOverdueReminderBuyer:
        return NotificationDisplayColor.orange;
      // Refund
      case NotificationType.refundOpened:
        return NotificationDisplayColor.orange;
      case NotificationType.refundApproved:
        return NotificationDisplayColor.green;
      case NotificationType.refundRejected:
        return NotificationDisplayColor.red;
      // Resolution Case — canonical order-problem authority
      case NotificationType.resolutionOpened:
        return NotificationDisplayColor.deepOrange;
      case NotificationType.resolutionSellerAccepted:
        return NotificationDisplayColor.green;
      case NotificationType.resolutionSellerRejected:
        return NotificationDisplayColor.red;
      case NotificationType.resolutionAdminReview:
        return NotificationDisplayColor.orange;
      case NotificationType.resolutionAdminDecidedRefund:
        return NotificationDisplayColor.blue;
      case NotificationType.resolutionSettled:
        return NotificationDisplayColor.green;
      case NotificationType.resolutionSettlementPending:
        return NotificationDisplayColor.orange;
      case NotificationType.resolutionSettlementFailed:
        return NotificationDisplayColor.red;
      // Withdrawal
      case NotificationType.withdrawalRequested:
        return NotificationDisplayColor.orange;
      case NotificationType.withdrawalApproved:
      case NotificationType.withdrawalCompleted:
        return NotificationDisplayColor.green;
      case NotificationType.withdrawalRejected:
      case NotificationType.withdrawalFailed:
        return NotificationDisplayColor.red;
      // Negotiation
      case NotificationType.negotiationStarted:
      case NotificationType.negotiationMessageSent:
        return NotificationDisplayColor.blue;
      case NotificationType.negotiationAccepted:
        return NotificationDisplayColor.green;
      case NotificationType.negotiationExpired:
        return NotificationDisplayColor.red;
      case NotificationType.negotiationCancelled:
        return NotificationDisplayColor.red;
      // Verification (seller lifecycle; document-level wires have no
      // backend producer and are not in the catalog)
      case NotificationType.userVerificationApproved:
        return NotificationDisplayColor.green;
      case NotificationType.userVerificationRejected:
        return NotificationDisplayColor.red;
      case NotificationType.userVerificationSubmitted:
      case NotificationType.userVerificationNeedsResubmission:
      case NotificationType.userVerificationSuspended:
      case NotificationType.userVerificationUnderInvestigation:
        return NotificationDisplayColor.orange;
      case NotificationType.userVerificationRevoked:
        return NotificationDisplayColor.red;
      case NotificationType.userVerificationRestored:
        return NotificationDisplayColor.green;
      // Seller subscription
      case NotificationType.sellerSubscriptionExpiring:
        return NotificationDisplayColor.orange;
      case NotificationType.sellerSubscriptionExpired:
        return NotificationDisplayColor.red;
      // Seller tier — B1
      case NotificationType.sellerTierUpgraded:
        return NotificationDisplayColor.green;
      case NotificationType.sellerTierDowngraded:
        return NotificationDisplayColor.orange;
      // Auction
      case NotificationType.auctionBidPlaced:
        return NotificationDisplayColor.green;
      case NotificationType.auctionBidOutbid:
        return NotificationDisplayColor.orange;
      case NotificationType.auctionWaitingSettlement:
        return NotificationDisplayColor.green;
      case NotificationType.auctionSellerHasWinner:
        return NotificationDisplayColor.green;
      case NotificationType.auctionEndedNoWinner:
        return NotificationDisplayColor.orange;
      case NotificationType.auctionSettlementFailedSellerDefault:
      case NotificationType.auctionSettlementFailedBuyer:
        return NotificationDisplayColor.orange;
      case NotificationType.auctionSettlementFailedRelistable:
        return NotificationDisplayColor.blue;
      // Moderation
      case NotificationType.moderationPostRemoved:
      case NotificationType.moderationCommentRemoved:
      case NotificationType.moderationForSaleRemoved:
      case NotificationType.moderationAuctionRemoved:
      case NotificationType.moderationUserSuspended:
      case NotificationType.moderationWarningIssued:
        return NotificationDisplayColor.red;
      case NotificationType.moderationPostRestored:
      case NotificationType.moderationCommentRestored:
      case NotificationType.moderationForSaleRestored:
      case NotificationType.moderationAuctionRestored:
      case NotificationType.moderationUserRestored:
        return NotificationDisplayColor.green;
      // Support
      case NotificationType.supportTicketCreated:
      case NotificationType.supportTicketResolved:
      case NotificationType.supportTicketClosed:
      case NotificationType.supportTicketWaitingUser:
      case NotificationType.supportTicketUserResponded:
        return NotificationDisplayColor.blue;
      // Social
      case NotificationType.chatMessage:
        return NotificationDisplayColor.blue;
      case NotificationType.postLiked:
        return NotificationDisplayColor.pink;
      case NotificationType.comment:
      case NotificationType.commentReply:
        return NotificationDisplayColor.indigo;
      case NotificationType.postMentioned:
      case NotificationType.commentMentioned:
      case NotificationType.postTagged:
        return NotificationDisplayColor.deepOrange;
      case NotificationType.userFollowed:
      case NotificationType.sellerResponse:
        return NotificationDisplayColor.teal;
      // Promotion campaign review
      case NotificationType.promotionCampaignSubmitted:
        return NotificationDisplayColor.cyan;
      case NotificationType.promotionCampaignApproved:
        return NotificationDisplayColor.green;
      case NotificationType.promotionCampaignRejected:
        return NotificationDisplayColor.red;
      // Promotion campaign lifecycle — Batch 6C informational events
      case NotificationType.promotionCampaignActivated:
        return NotificationDisplayColor.green;
      case NotificationType.promotionCampaignFundingExpired:
        return NotificationDisplayColor.orange;
      case NotificationType.promotionCampaignAdminStopped:
        return NotificationDisplayColor.red;
      case NotificationType.promotionCampaignCompleted:
        return NotificationDisplayColor.green;
      case NotificationType.promotionCampaignAutoPaused:
        return NotificationDisplayColor.orange;
      // Marketing / system
      case NotificationType.promotion:
      case NotificationType.announcement:
        return NotificationDisplayColor.cyan;
      case NotificationType.systemMaintenance:
        return NotificationDisplayColor.grey;
    }
  }
}
