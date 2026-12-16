import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// PRICE AUTHORITY NEGATIVE CONTRACT
///
/// The seller registration/renewal price has exactly ONE authority: the backend
/// row `seller_subscription_configs`, administered through
/// PUT /admin/seller-subscription-config and read via GET /seller/subscription/config.
///
/// The mobile client previously carried a SECOND price authority —
/// `SellerUpgradeConfig.defaultYearlyFeeRupiah = 70000` /
/// `subscriptionDurationDays = 365` — which `SellerUpgradeConfigEntity.fromJson`
/// substituted whenever the backend omitted a field. That is worse than a
/// duplicate constant: it made a backend contract violation indistinguishable
/// from success, by rendering a price the server never confirmed.
///
/// These tests fail if that design ever comes back.
void main() {
  group('Seller price — single authority', () {
    test('the client-side price defaults file does not exist', () {
      expect(
        File('lib/core/config/seller_upgrade_config.dart').existsSync(),
        isFalse,
        reason: 'a client-side price default is a competing price authority',
      );
    });

    test('no mobile source hardcodes the subscription price', () {
      final offenders = <String>[];
      final pattern = RegExp(r'70000|70_000|150000|153750');
      for (final entity in Directory('lib').listSync(recursive: true)) {
        if (entity is! File || !entity.path.endsWith('.dart')) continue;
        final src = entity.readAsStringSync();
        // Comments are stripped: this contract is about executable code, and
        // doc comments legitimately cite the Owner-approved number.
        final code = src
            .replaceAll(RegExp(r'/\*[\s\S]*?\*/'), '')
            .replaceAll(RegExp(r'//[^\n]*'), '');
        if (pattern.hasMatch(code)) offenders.add(entity.path);
      }
      expect(
        offenders,
        isEmpty,
        reason: 'the price must come from the backend, never from mobile: $offenders',
      );
    });

    test('fromJson fails loudly instead of defaulting a missing price', () {
      final src = File(
        'lib/core/config/seller_upgrade_config_entity.dart',
      ).readAsStringSync();
      final code = src
          .replaceAll(RegExp(r'/\*[\s\S]*?\*/'), '')
          .replaceAll(RegExp(r'//[^\n]*'), '');

      // A payload missing the authoritative fields must be rejected.
      expect(
        code,
        contains('throw FormatException'),
        reason: 'a missing price must be a contract violation, not a default',
      );
      // The old forgiving shapes must not reappear.
      expect(
        code,
        isNot(contains('defaultYearlyFeeRupiah')),
        reason: 'no client-side price constant may be substituted',
      );
      expect(
        code,
        isNot(contains('defaultConfig()')),
        reason: 'a default-config factory is a second price authority',
      );
    });
  });
}
