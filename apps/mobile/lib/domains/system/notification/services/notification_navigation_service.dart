/// Notification Navigation Service
///
/// Handles all navigation logic for notification taps.
/// Extracted from notification_list_screen to comply with file size limits.
///
/// Responsibilities:
/// - Route notifications to appropriate screens
/// - Handle deep linking
/// - Display modals for system notifications
///
/// Size: < 250 lines (per GUIDELINES)
library;

// Dart
import 'package:hishumi/core/core.dart' show AppRouter;
import 'package:hishumi/core/interfaces/i_notification_trigger.dart';
import 'package:hishumi/core/navigation/navigation_handler.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/router/route_paths.dart';
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';

// Flutter
import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';

class NotificationNavigationService {
  final NavigationHandler _navigationHandler;

  NotificationNavigationService(this._navigationHandler);

  /// Canonical instance for the push / local-notification surfaces. Those run
  /// from FCM callbacks (no Riverpod container and no widget ref), so they use
  /// the same thin [AppRouter] forwarding layer the providers use.
  NotificationNavigationService.canonical() : _navigationHandler = AppRouter();

  /// Handle an in-app notification tap and navigate to the destination.
  Future<void> handleNotificationTap(
    BuildContext context,
    NotificationEntity notification,
  ) => _dispatch(
    context,
    type: notification.type,
    data: notification.data,
    title: notification.title,
    body: notification.body,
  );

  /// Handle a push / local-notification tap.
  ///
  /// FCM payloads carry the SAME canonical wire `type` value that the backend
  /// stores in the notification row (`NotificationType.value`), so a push tap
  /// resolves through the SAME destination decision as the in-app list. This
  /// service is the app's only notificationâ†’destination decision table.
  Future<void> handleNotificationPayload(
    BuildContext context, {
    required String type,
    required Map<String, dynamic> data,
    String title = '',
    String body = '',
  }) async {
    final resolved = NotificationType.tryFromString(type);
    if (resolved == null) {
      _onUnknownType(type);
      return;
    }
    await _dispatch(
      context,
      type: resolved,
      data: data,
      title: title,
      body: body,
    );
  }

  /// THE single destination decision for every notification surface.
  Future<void> _dispatch(
    BuildContext context, {
    required NotificationType type,
    Map<String, dynamic>? data,
    String title = '',
    String body = '',
  }) async {
    switch (type) {
      // Chat notifications
      case NotificationType.chatMessage:
        _navigateToChat(context, data);
        break;

      // Follow notifications
      case NotificationType.userFollowed:
        _navigateToProfile(context, data);
        break;

      // Mention notifications
      case NotificationType.postMentioned:
        _navigateToMention(context, data);
        break;

      // Tagged notifications — same object shape as mentions
      // ({targetId, targetType: post}); the backend distinguishes the
      // activity but the destination contract is identical.
      case NotificationType.postTagged:
        _navigateToMention(context, data);
        break;

      // Comment notifications
      case NotificationType.comment:
      case NotificationType.commentReply:
      case NotificationType.commentMentioned:
        _navigateToComment(context, data);
        break;

      // Like notifications
      case NotificationType.postLiked:
        _navigateToLikedPost(context, data);
        break;

      // Seller response notifications
      case NotificationType.sellerResponse:
        _navigateToSellerResponse(context, data);
        break;

      // Order notifications
      case NotificationType.orderCreated:
      case NotificationType.orderCreatedBuyer:
      case NotificationType.orderPaidBuyer:
      case NotificationType.orderPaid:
      case NotificationType.orderExpired:
      case NotificationType.orderShipped:
      case NotificationType.orderCancelled:
      case NotificationType.orderCancelledTimeout:
      case NotificationType.orderCompleted:
      case NotificationType.orderRefunded:
      case NotificationType.orderPartiallyRefunded:
      case NotificationType.orderConfirmationExtended:
      case NotificationType.orderOverdueReminderSeller:
      case NotificationType.orderOverdueReminderBuyer:
        _navigateToOrder(context, data);
        break;

      // Resolution Case notifications â€” the canonical order-problem authority.
      // The notification-row payload carries camelCase orderId/caseId. The
      // entity_id is NOT a safe substitute: settlement notifications use the
      // attempt ID as their entity for dedup.
      case NotificationType.resolutionOpened:
      case NotificationType.resolutionSellerAccepted:
      case NotificationType.resolutionSellerRejected:
      case NotificationType.resolutionAdminReview:
      case NotificationType.resolutionAdminDecidedRefund:
      case NotificationType.resolutionSettled:
      case NotificationType.resolutionSettlementPending:
      case NotificationType.resolutionSettlementFailed:
        _navigateToResolutionOrder(context, data);
        break;

      // Refund notifications
      case NotificationType.refundOpened:
      case NotificationType.refundApproved:
      case NotificationType.refundRejected:
        _navigateToRefund(context, data);
        break;

      // Negotiation notifications â€” pre-order: navigate to chat room
      case NotificationType.negotiationStarted:
      case NotificationType.negotiationMessageSent:
        _navigateToNegotiationChat(context, data);
        break;

      // Negotiation outcome â€” route to chat so buyer can initiate checkout or review.
      // Order does not exist at acceptance/expiry time; navigating to order would fail.
      case NotificationType.negotiationAccepted:
      case NotificationType.negotiationExpired:
        _navigateToNegotiationChat(context, data);
        break;

      // Negotiation cancellation â€” B1: navigate to chat room if available
      case NotificationType.negotiationCancelled:
        _navigateToNegotiationChat(context, data);
        break;

      // Auction notifications
      case NotificationType.auctionBidPlaced:
      case NotificationType.auctionBidOutbid:
      case NotificationType.auctionWaitingSettlement:
      case NotificationType.auctionSellerHasWinner:
      case NotificationType.auctionEndedNoWinner:
      case NotificationType.auctionSettlementFailedSellerDefault:
      case NotificationType.auctionSettlementFailedBuyer:
      case NotificationType.auctionSettlementFailedRelistable:
        _navigateToAuction(context, data);
        break;

      // Withdrawal / payout notifications
      case NotificationType.withdrawalRequested:
      case NotificationType.withdrawalApproved:
      case NotificationType.withdrawalRejected:
      case NotificationType.withdrawalCompleted:
      case NotificationType.withdrawalFailed:
        _navigateToSellerEarnings(context);
        break;

      // Identity verification / seller subscription notifications.
    // NOTE (B2): document-level `verification.document.*` wires have no
    // backend producer and are not in the catalog; only seller.verification.*
    // routes here.
      case NotificationType.userVerificationSubmitted:
      case NotificationType.userVerificationApproved:
      case NotificationType.userVerificationRejected:
      case NotificationType.userVerificationNeedsResubmission:
      case NotificationType.userVerificationSuspended:
      case NotificationType.userVerificationRevoked:
      case NotificationType.userVerificationUnderInvestigation:
      case NotificationType.userVerificationRestored:
        _navigateToUserVerification(context);
        break;
      case NotificationType.sellerSubscriptionExpiring:
      case NotificationType.sellerSubscriptionExpired:
        _navigateToSettings(context);
        break;

      // Seller tier change notifications â€” B1
      case NotificationType.sellerTierUpgraded:
      case NotificationType.sellerTierDowngraded:
        _navigateToSellerDashboard(context);
        break;

      // Moderation notifications
      case NotificationType.moderationPostRemoved:
      case NotificationType.moderationCommentRemoved:
      case NotificationType.moderationPostRestored:
      case NotificationType.moderationCommentRestored:
        _navigateToModerationTarget(context, data);
        break;
      case NotificationType.moderationForSaleRemoved:
      case NotificationType.moderationForSaleRestored:
      case NotificationType.moderationAuctionRemoved:
      case NotificationType.moderationAuctionRestored:
      case NotificationType.moderationUserSuspended:
      case NotificationType.moderationUserRestored:
      case NotificationType.moderationWarningIssued:
        // No specific deep-link: the removed/cancelled resource cannot be
        // restored from a detail screen. Navigate to settings as a safe
        // fallback where users can see account status and contact support.
        _navigateToSettings(context);
        break;

      // Support notifications
      case NotificationType.supportTicketCreated:
      case NotificationType.supportTicketResolved:
      case NotificationType.supportTicketClosed:
      case NotificationType.supportTicketWaitingUser:
      case NotificationType.supportTicketUserResponded:
        _navigateToSupportTicket(context, data);
        break;

      // Promotion campaign review notifications: the canonical destination
      // is the seller contract list (never analytics). See
      // _navigateToPromotionList.
      case NotificationType.promotionCampaignSubmitted:
        _navigateToPromotionList(context, data, mayNeedPayment: false);
        break;
      case NotificationType.promotionCampaignApproved:
        _navigateToPromotionList(context, data, mayNeedPayment: true);
        break;
      case NotificationType.promotionCampaignRejected:
        _navigateToPromotionList(context, data, mayNeedPayment: false);
        break;

      // Promotion campaign lifecycle — Batch 6C informational events. The
      // canonical destination is the seller contract list (never analytics).
      // These carry no funding obligation, so no payFor hint is attached:
      // the list opens without auto-opening a payment sheet.
      case NotificationType.promotionCampaignActivated:
      case NotificationType.promotionCampaignFundingExpired:
      case NotificationType.promotionCampaignAdminStopped:
      case NotificationType.promotionCampaignCompleted:
      case NotificationType.promotionCampaignAutoPaused:
        _navigateToPromotionList(context, data, mayNeedPayment: false);
        break;

      // Marketing / system notifications
      case NotificationType.promotion:
        _navigateToPromotionList(context, data, mayNeedPayment: false);
        break;

      case NotificationType.announcement:
        if (_isUnknownPromotionPayload(data)) {
          context.push(RoutePaths.sellerCanonicalPromotions);
          break;
        }
        _showAnnouncementModal(context, title: title, body: body);
        break;

      case NotificationType.systemMaintenance:
        _showMaintenanceModal(context, title: title, body: body, data: data);
        break;
    }
  }

  /// A wire type outside the canonical catalog is not a HiShumi notification
  /// type: stay on the current screen (no invented destination) and log it so
  /// the contract gap stays visible.
  void _onUnknownType(String type) {
    debugPrint('[NotificationNavigation] unknown notification type: $type');
  }

  // ========== Private Navigation Methods ==========

  void _navigateToChat(BuildContext context, Map<String, dynamic>? data) {
    final rawId =
        data?['chatRoomId'] as String? ?? data?['chatId'] as String?;
    final chatId = rawId is String ? rawId.trim() : null;
    if (chatId != null && chatId.isNotEmpty) {
      _navigationHandler.navigateToChatConversation(chatId);
      return;
    }
    // N2-B: missing or invalid identifier must surface feedback, never a
    // silent dead tap.
    _showFallback(context, context.l10n.apiFailureNotFound);
  }

  void _navigateToProfile(BuildContext context, Map<String, dynamic>? data) {
    final userId = data?['userId'] as String?;
    if (userId != null) {
      _navigationHandler.navigateToUserProfile(userId);
    }
  }

  void _navigateToMention(BuildContext context, Map<String, dynamic>? data) {
    final targetId = data?['targetId'] as String?;
    final targetType = data?['targetType'] as String?;

    if (targetType == 'post' && targetId != null) {
      _navigationHandler.navigateToPostDetail(targetId);
    } else {
      _navigateToNotifications(context);
    }
  }

  void _navigateToComment(BuildContext context, Map<String, dynamic>? data) {
    final targetType = _firstString(data, ['targetType', 'target_type']);
    final targetId = _firstString(data, ['targetId', 'target_id']);

    if (targetType == null) {
      _navigateToNotifications(context);
      return;
    }

    switch (targetType) {
      case 'post':
        if (targetId != null && targetId.isNotEmpty) {
          _navigationHandler.navigateToPostDetail(targetId);
        } else {
          _navigateToNotifications(context);
        }
        return;
      case 'forSale':
        if (targetId != null && targetId.isNotEmpty) {
          _navigationHandler.navigateToForSaleDetail(targetId);
        } else {
          _navigateToNotifications(context);
        }
        return;
      case 'comment':
        final postId = _firstString(data, ['targetId', 'target_id']);
        if (postId != null && postId.isNotEmpty) {
          _navigationHandler.navigateToPostDetail(postId);
        } else {
          _navigateToNotifications(context);
        }
        return;
      default:
        _navigateToNotifications(context);
    }
  }

  void _navigateToLikedPost(BuildContext context, Map<String, dynamic>? data) {
    final targetType = _firstString(data, ['targetType', 'target_type']);
    final targetId = _firstString(data, ['targetId', 'target_id']);

    if (targetType == null) {
      _navigateToNotifications(context);
      return;
    }

    switch (targetType) {
      case 'post':
        if (targetId != null && targetId.isNotEmpty) {
          _navigationHandler.navigateToPostDetail(targetId);
        } else {
          _navigateToNotifications(context);
        }
        return;
      case 'forSale':
        if (targetId != null && targetId.isNotEmpty) {
          _navigationHandler.navigateToForSaleDetail(targetId);
        } else {
          _navigateToNotifications(context);
        }
        return;
      case 'comment':
        final postId = _firstString(data, ['targetId', 'target_id']);
        if (postId != null && postId.isNotEmpty) {
          _navigationHandler.navigateToPostDetail(postId);
        } else {
          _navigateToNotifications(context);
        }
        return;
      default:
        _navigateToNotifications(context);
    }
  }

  void _navigateToSellerResponse(
    BuildContext context,
    Map<String, dynamic>? data,
  ) {
    final targetId = data?['targetId'] as String?;
    if (targetId != null) {
      _navigationHandler.navigateToPostDetail(targetId);
    }
  }

  void _navigateToOrder(BuildContext context, Map<String, dynamic>? data) {
    // N2-B canonical contract: single camelCase orderId key. No snake_case
    // alias — no active producer or stored payload sends order_id, and adding
    // speculative bridges would hide producer bugs.
    final rawId = data?['orderId'];
    final orderId = rawId is String ? rawId.trim() : null;
    if (orderId != null && orderId.isNotEmpty) {
      _navigationHandler.navigateToOrderDetail(orderId);
      return;
    }
    // N2-B: missing or invalid identifier must surface feedback, never a
    // silent dead tap.
    _showFallback(context, context.l10n.apiFailureNotFound);
  }

  /// Resolution notifications use the canonical Order Detail destination.
  ///
  /// In-app rows always carry `data.orderId`. The `entity_id` is NOT a safe
  /// substitute: settlement notifications use the attempt ID as their entity
  /// for dedup.
  ///
  /// N2-B (O-1): a missing orderId surfaces user feedback instead of silently
  /// falling back to the notifications list. No destination is invented from
  /// `entity_id`.
  void _navigateToResolutionOrder(
    BuildContext context,
    Map<String, dynamic>? data,
  ) {
    final rawId = data?['orderId'];
    final orderId = rawId is String ? rawId.trim() : null;
    if (orderId != null && orderId.isNotEmpty) {
      _navigationHandler.navigateToOrderDetail(orderId);
      return;
    }
    _showFallback(context, context.l10n.apiFailureNotFound);
  }

  void _navigateToRefund(BuildContext context, Map<String, dynamic>? data) {
    // N2-B canonical contract: single camelCase orderId key (see
    // _navigateToOrder). No snake_case alias without producer evidence.
    final rawId = data?['orderId'];
    final orderId = rawId is String ? rawId.trim() : null;
    if (orderId != null && orderId.isNotEmpty) {
      _navigationHandler.navigateToOrderDetail(orderId);
      return;
    }
    // N2-B: missing or invalid identifier must surface feedback, never a
    // silent dead tap.
    _showFallback(context, context.l10n.apiFailureNotFound);
  }

  void _navigateToAuction(BuildContext context, Map<String, dynamic>? data) {
    // N2-B canonical contract: single camelCase auctionId key. No snake_case
    // alias without producer evidence.
    final rawId = data?['auctionId'];
    final auctionId = rawId is String ? rawId.trim() : null;
    if (auctionId != null && auctionId.isNotEmpty) {
      _navigationHandler.navigateToAuction(auctionId);
      return;
    }
    // N2-B: missing or invalid identifier must surface feedback, never a
    // silent dead tap.
    _showFallback(context, context.l10n.apiFailureNotFound);
  }

  void _navigateToModerationTarget(
    BuildContext context,
    Map<String, dynamic>? data,
  ) {
    final targetId = data?['targetId'] as String?;
    final targetType = data?['targetType'] as String?;
    if (targetId != null && targetType == 'post') {
      _navigationHandler.navigateToPostDetail(targetId);
    } else {
      _navigateToSettings(context);
    }
  }


  /// Canonical promotion destination: the seller contract list.
  ///
  /// The list re-reads backend truth (status, can_pay) on open, so the
  /// notification snapshot is never the payment authority. An approved
  /// campaign with a contract id carries a funding-check hint (?payFor=);
  /// the list opens the existing payment sheet only when the CURRENT
  /// contract reports can_pay == true, and otherwise stays on the list.
  /// Arbitrary ctaRoute payloads are never honored for promotion, and a
  /// missing contract id lands on the list — analytics is never a
  /// fallback here.
  void _navigateToPromotionList(
    BuildContext context,
    Map<String, dynamic>? data, {
    required bool mayNeedPayment,
  }) {
    final contractId = _firstString(data, [
      'promotionContractId',
      'promotion_contract_id',
      'contractId',
      'contract_id',
    ]);
    if (mayNeedPayment && contractId != null && contractId.isNotEmpty) {
      final location = Uri(
        path: RoutePaths.sellerCanonicalPromotions,
        queryParameters: {'payFor': contractId},
      ).toString();
      context.push(location);
      return;
    }

    context.push(RoutePaths.sellerCanonicalPromotions);
  }

  /// True when the payload carries a promotion-contract reference but the
  /// wire type collapsed to the announcement fallback (i.e. an unknown
  /// promotion-family type). Only promotion-specific keys count — the
  /// generic contractId keys belong to other domains and must not trigger
  /// this guard.
  bool _isUnknownPromotionPayload(Map<String, dynamic>? data) {
    return _firstString(data, [
          'promotionContractId',
          'promotion_contract_id',
        ]) !=
        null;
  }

  void _navigateToSupportTicket(
    BuildContext context,
    Map<String, dynamic>? data,
  ) {
    final ticketId =
        data?['ticketId'] as String? ?? data?['ticket_id'] as String?;
    if (ticketId != null && ticketId.isNotEmpty) {
      context.pushNamed(
        RouteNames.supportTicketThread,
        pathParameters: {'ticketId': ticketId},
      );
      return;
    }

    final chatRoomId =
        data?['chatRoomId'] as String? ?? data?['chatId'] as String?;
    if (chatRoomId != null && chatRoomId.isNotEmpty) {
      _navigationHandler.navigateToChatConversation(chatRoomId);
      return;
    }

    _showFallback(context, context.l10n.notificationSupportTicketNotFound);
  }

  void _navigateToSettings(BuildContext context) {
    _navigationHandler.navigateToSettings();
  }

  void _navigateToUserVerification(BuildContext context) {
    _navigationHandler.navigateToUserVerification();
  }

  void _navigateToSellerDashboard(BuildContext context) {
    _navigationHandler.navigateToSellerDashboard();
  }

  void _navigateToNotifications(BuildContext context) {
    _navigationHandler.navigateToNotifications();
  }

  void _navigateToNegotiationChat(
    BuildContext context,
    Map<String, dynamic>? data,
  ) {
    // N2-B canonical contract: single camelCase chatRoomId key. An empty
    // value (persisted when the room cannot be enriched) counts as missing.
    final rawId = data?['chatRoomId'];
    final chatRoomId = rawId is String ? rawId.trim() : null;
    if (chatRoomId != null && chatRoomId.isNotEmpty) {
      _navigationHandler.navigateToChatConversation(chatRoomId);
      return;
    }
    // N2-B: missing or invalid identifier must surface feedback, never a
    // silent dead tap.
    _showFallback(context, context.l10n.apiFailureNotFound);
  }

  void _navigateToSellerEarnings(BuildContext context) {
    _navigationHandler.navigateToSellerEarnings();
  }

  void _showFallback(BuildContext context, String message) {
    if (!context.mounted) return;

    AppSnackBar.showInfo(context, message);
  }

  // ========== Modal Methods ==========

  void _showAnnouncementModal(
    BuildContext context, {
    required String title,
    required String body,
  }) {
    showDialog(
      context: context,
      builder: (context) => AlertDialog(
        title: Row(
          children: [
            Icon(Icons.campaign, color: Theme.of(context).colorScheme.primary),
            const SizedBox(width: 8),
            Expanded(child: Text(title, style: context.typeRoles.titleSection)),
          ],
        ),
        content: Text(body),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: Text(context.l10n.close),
          ),
        ],
      ),
    );
  }

  void _showMaintenanceModal(
    BuildContext context, {
    required String title,
    required String body,
    required Map<String, dynamic>? data,
  }) {
    showDialog(
      context: context,
      builder: (context) => AlertDialog(
        title: Row(
          children: [
            Icon(Icons.build, color: context.statusColors.warning),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                context.l10n.notificationMaintenanceTitle,
                style: context.typeRoles.titleSection,
              ),
            ),
          ],
        ),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(body),
            if (data?['startTime'] != null || data?['endTime'] != null) ...[
              const SizedBox(height: 16),
              const Divider(),
              const SizedBox(height: 8),
              if (data?['startTime'] != null)
                Text(
                  context.l10n.notificationMaintenanceStart(
                    '${data?['startTime']}',
                  ),
                  style: context.typeRoles.labelMicro,
                ),
              if (data?['endTime'] != null)
                Text(
                  context.l10n.notificationMaintenanceEnd(
                    '${data?['endTime']}',
                  ),
                  style: context.typeRoles.labelMicro,
                ),
            ],
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: Text(context.l10n.notificationUnderstood),
          ),
        ],
      ),
    );
  }

  String? _firstString(Map<String, dynamic>? data, List<String> keys) {
    if (data == null) return null;
    for (final key in keys) {
      final value = data[key];
      if (value is String && value.isNotEmpty) {
        return value;
      }
    }
    return null;
  }
}
