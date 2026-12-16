// PROFILE BATCH 3A (SETTINGS SECTIONS) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String, List<String>>{
  'lib/domains/user/profile/presentation/widgets/settings_app_preferences_section.dart':
      ["'Notification Settings'", "'Manage notification preferences'"],
  'lib/domains/user/profile/presentation/widgets/settings_marketing_section.dart':
      [
        "'Marketing & Promotion'",
        "'Diskon'",
        "'Buat dan kelola diskon produk'",
        "'Promosi'",
        "'Buat dan kelola promosi & iklan toko'",
      ],
  'lib/domains/user/profile/presentation/widgets/settings_profile_identity_section.dart':
      [
        "'Profile & Identity'",
        "'Display name, username, bio, and photo'",
        "'Personal Information'",
        "'Date of birth, phone, and KTP verification'",
        "'Addresses'",
        "'Manage your addresses'",
      ],
  'lib/domains/user/profile/presentation/widgets/settings_security_privacy_section.dart':
      [
        "'Security & Privacy'",
        "'Password, sessions, and account management'",
        "'Blocked Users'",
        "'Manage blocked accounts'",
        "'My Reports'",
        "'View your submitted reports and status'",
        "'Sampah'",
        "'Post yang Anda hapus (disimpan 30 hari)'",
      ],
  'lib/domains/user/profile/presentation/widgets/settings_support_section.dart':
      ["'Tiket Saya'", "'Lihat tiket bantuan Anda'"],
};

const _keys = <String>[
  'settingsNotificationTitle',
  'settingsNotificationSubtitle',
  'settingsMarketingTitle',
  'settingsDiscountTitle',
  'settingsDiscountSubtitle',
  'settingsPromotionTitle',
  'settingsPromotionSubtitle',
  'settingsProfileIdentityTitle',
  'settingsEditProfileSubtitle',
  'settingsPersonalInfoTitle',
  'settingsPersonalInfoSubtitle',
  'settingsAddressesSubtitle',
  'settingsSecurityPrivacyTitle',
  'settingsSecuritySubtitle',
  'settingsBlockedUsersTitle',
  'settingsBlockedUsersSubtitle',
  'settingsMyReportsTitle',
  'settingsMyReportsSubtitle',
  'settingsPostTrashSubtitle',
  'settingsMyTicketsTitle',
  'settingsMyTicketsSubtitle',
];

void main() {
  test('settings sections own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final entry in _files.entries) {
      final source = File(entry.key).readAsStringSync();
      for (final literal in entry.value) {
        if (source.contains(literal)) {
          offenders.add('${entry.key}: $literal');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason: 'move this copy into the l10n catalog: $offenders',
    );
  });

  test('every settings key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
