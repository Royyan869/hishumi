import 'package:hishumi/generated/app_localizations.dart';

import '../models/notification_banner_action.dart';

/// Presentation resolver for notification banner action labels.
String notificationBannerActionLabel(
  AppLocalizations l10n,
  NotificationBannerAction action,
) {
  switch (action) {
    case NotificationBannerAction.view:
      return l10n.notificationActionView;
    case NotificationBannerAction.viewPost:
      return l10n.notificationActionViewPost;
    case NotificationBannerAction.reply:
      return l10n.notificationActionReply;
    case NotificationBannerAction.viewAuction:
      return l10n.notificationActionViewAuction;
    case NotificationBannerAction.payNow:
      return l10n.notificationActionPayNow;
    case NotificationBannerAction.viewOrder:
      return l10n.notificationActionViewOrder;
    case NotificationBannerAction.trackPackage:
      return l10n.notificationActionTrackPackage;
    case NotificationBannerAction.confirmReceipt:
      return l10n.notificationActionConfirmReceipt;
    case NotificationBannerAction.viewDetail:
      return l10n.notificationActionViewDetail;
  }
}
