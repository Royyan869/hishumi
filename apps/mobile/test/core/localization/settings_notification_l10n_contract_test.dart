// SETTINGS + NOTIFICATIONS L10N — BATCH NEGATIVE CONTRACT.
//
// Scope 4 pilot. These surfaces own UI copy through the localization catalog
// only. This gate fails if a migrated English/Indonesian literal returns, or
// if a catalog key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/user/profile/presentation/screens/settings_screen.dart',
  'lib/domains/user/preference/seller/presentation/widgets/settings_upgrade_card.dart',
  'lib/domains/system/notification/presentation/screens/notification_settings_screen.dart',
  'lib/domains/system/notification/presentation/screens/notification_list_screen.dart',
  'lib/domains/system/notification/presentation/widgets/notification_item_widget.dart',
  'lib/domains/system/notification/presentation/widgets/notification_dismissible_item.dart',
];

const _forbiddenLiterals = <String>[
  "'Seller Dashboard'",
  "'Manage your store and sales'",
  "'Shipping'",
  "'Manage shipping options & rates for your products'",
  "'Become a Seller'",
  "'Start selling your koi products'",
  "'Notification Settings'",
  "'Current scope'",
  "'Device notifications'",
  "'Backend preferences'",
  "'In-app delivery'",
  "'What changed'",
  "'Mark All as Read'",
  "'Notifications",
  "'Perlu tindakan'",
  "'BARU'",
  "'Gagal menghapus. Coba lagi.'",
  "'Belum ada notifikasi",
];

const _keys = <String>[
  'sellerDashboard',
  'manageStoreAndSales',
  'shipping',
  'manageShippingOptionsRates',
  'becomeSeller',
  'startSellingKoiProducts',
  'notificationScope',
  'deviceNotifications',
  'deviceNotificationsSubtitle',
  'backendPreferences',
  'backendPreferencesSubtitle',
  'inAppDelivery',
  'inAppDeliverySubtitle',
  'whatChanged',
  'notificationReadOnlyBody',
  'notificationUnderDevelopmentTitle',
  'notificationUnderDevelopmentBody',
  'emptyNotificationsAllTitle',
  'emptyNotificationsAllSubtitle',
  'emptyNotificationsOrderTitle',
  'emptyNotificationsOrderSubtitle',
  'emptyNotificationsDisputeTitle',
  'emptyNotificationsDisputeSubtitle',
  'emptyNotificationsPayoutTitle',
  'emptyNotificationsPayoutSubtitle',
  'emptyNotificationsSupportTitle',
  'emptyNotificationsSupportSubtitle',
  'markAllAsRead',
  'needsAction',
  'newBadge',
  'failedToDeleteTryAgain',
];

void main() {
  test('settings and notification surfaces own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final path in _files) {
      final source = File(path).readAsStringSync();
      for (final literal in _forbiddenLiterals) {
        if (source.contains(literal)) {
          offenders.add('$path: $literal');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason: 'move this copy into the l10n catalog: $offenders',
    );
  });

  test('every migrated key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
