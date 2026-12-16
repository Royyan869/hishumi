import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/system/notification/presentation/models/notification_banner_action.dart';
import 'in_app_banner_service.dart';
import 'notification_navigation_service.dart';

/// FCM Action Mapper
///
/// Maps notification types to action buttons for in-app banners.
/// Extracted from fcm_service.dart for better modularity.
///
/// Responsibilities:
/// - Define action buttons per notification type
/// - Handle action button taps
/// - Navigate to appropriate screens
///
/// Size: < 200 lines (per GUIDELINES)
class FCMActionMapper {
  FCMActionMapper();

  /// Get action buttons for notification type
  ///
  /// Returns appropriate action buttons based on notification type.
  /// Returns null for notifications that should use default onTap.
  List<BannerAction>? getActionsForType(
    String? type,
    Map<String, dynamic> data,
  ) {
    if (type == null) return null;

    switch (type) {
      // Follow - View profile (canonical wire type)
      case 'user.followed':
        return [
          BannerAction(
            action: NotificationBannerAction.view,
            icon: Icons.person,
            onTap: () => _navigate(type, data),
          ),
        ];

      // Like - View post (canonical wire type)
      case 'post.liked':
        return [
          BannerAction(
            action: NotificationBannerAction.viewPost,
            icon: Icons.visibility,
            onTap: () => _navigate(type, data),
          ),
        ];

      // Comment - View & Reply (canonical wire types)
      case 'comment':
      case 'comment_reply':
        return [
          BannerAction(
            action: NotificationBannerAction.view,
            icon: Icons.visibility,
            onTap: () => _navigate(type, data),
          ),
        ];

      // Mention / tag - View (same object shape: target post)
      case 'post.mentioned':
      case 'comment.mentioned':
      case 'post.tagged':
        return [
          BannerAction(
            action: NotificationBannerAction.view,
            icon: Icons.visibility,
            onTap: () => _navigate(type, data),
          ),
        ];

      // Chat message - Reply (canonical wire type)
      case 'chat_message':
        return [
          BannerAction(
            action: NotificationBannerAction.reply,
            icon: Icons.reply,
            onTap: () => _navigate(type, data),
          ),
        ];

      // Auction notifications (canonical wire types; bnr_* wires have no
      // backend producer and are intentionally absent)
      case 'auction.bid.placed':
      case 'auction.bid.outbid':
      case 'auction.waiting_settlement':
      case 'auction.seller_has_winner':
      case 'auction.ended_no_winner':
        return [
          BannerAction(
            action: NotificationBannerAction.viewAuction,
            icon: Icons.gavel,
            tone: BannerTone.warning,
            onTap: () => _navigate(type, data),
          ),
        ];

      // Order notifications (canonical wire types)
      case 'order.created':
      case 'order.created.buyer':
      case 'order.paid':
      case 'order.paid.buyer':
        return [
          BannerAction(
            action: NotificationBannerAction.viewOrder,
            icon: Icons.receipt_long,
            onTap: () => _navigate(type, data),
          ),
        ];

      // Order shipped
      case 'order.shipped':
        return [
          BannerAction(
            action: NotificationBannerAction.trackPackage,
            icon: Icons.local_shipping,
            onTap: () => _navigate(type, data),
          ),
        ];

      // Order delivered / completed
      case 'order.completed':
        return [
          BannerAction(
            action: NotificationBannerAction.confirmReceipt,
            icon: Icons.check_circle,
            tone: BannerTone.success,
            onTap: () => _navigate(type, data),
          ),
        ];

      // Resolution Case notifications — open the canonical order detail.
      case 'resolution.opened':
      case 'resolution.seller_rejected':
      case 'resolution.admin_review':
      case 'resolution.settlement_pending':
      case 'resolution.settlement_failed':
        return [
          BannerAction(
            action: NotificationBannerAction.viewOrder,
            icon: Icons.receipt_long,
            tone: BannerTone.warning,
            onTap: () => _navigate(type, data),
          ),
        ];

      case 'resolution.seller_accepted':
      case 'resolution.admin_decided.refund':
      case 'resolution.settled':
        return [
          BannerAction(
            action: NotificationBannerAction.viewOrder,
            icon: Icons.receipt_long,
            tone: BannerTone.success,
            onTap: () => _navigate(type, data),
          ),
        ];

      // Refund notifications (canonical wire types)
      case 'refund.opened':
      case 'refund.approved':
      case 'refund.rejected':
      case 'order.refunded':
      case 'order.partially_refunded':
        return [
          BannerAction(
            action: NotificationBannerAction.viewDetail,
            icon: Icons.info_outline,
            onTap: () => _navigate(type, data),
          ),
        ];

      // Default - no actions (use default onTap)
      default:
        return null;
    }
  }

  /// Navigate through the ONE notification destination decision.
  /// Fetch a fresh context from the global navigatorKey at tap time.
  void _navigate(String type, Map<String, dynamic> data) {
    // Use global navigatorKey from app_router.dart
    final freshContext = navigatorKey.currentContext;

    if (freshContext != null && freshContext.mounted) {
      NotificationNavigationService.canonical().handleNotificationPayload(
        freshContext,
        type: type,
        data: data,
      );
    }
  }
}
