import 'package:hishumi/domains/system/notification/domain/entities/notification_filter.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for [NotificationFilter].
String notificationFilterLabel(
  AppLocalizations l10n,
  NotificationFilter filter,
) {
  switch (filter) {
    case NotificationFilter.all:
      return l10n.commonAll;
    case NotificationFilter.order:
      return l10n.notificationFilterOrder;
    case NotificationFilter.dispute:
      return l10n.notificationFilterDispute;
    case NotificationFilter.payout:
      return l10n.notificationFilterPayout;
    case NotificationFilter.support:
      return l10n.notificationFilterSupport;
  }
}
