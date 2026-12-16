import 'dart:io';
import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/utils/for_sale_status_label.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/attachment/entities/share_reference.dart';
import 'package:hishumi/shared/presentation/labels/share_labels.dart';

final _id = lookupAppLocalizations(const Locale('id'));
final _en = lookupAppLocalizations(const Locale('en'));

String _codeOnly(String path) => File(path)
    .readAsStringSync()
    .replaceAll('\r\n', '\n')
    .replaceAll(RegExp(r'/\*[\s\S]*?\*/'), '')
    .replaceAll(RegExp(r'//[^\n]*'), '');

void main() {
  group('for sale labels', () {
    test('status and visibility follow the locale', () {
      expect(forSaleStatusLabel(_id, ForSaleStatus.active), 'Aktif');
      expect(forSaleStatusLabel(_en, ForSaleStatus.active), 'Active');
      expect(forSaleStatusLabel(_id, ForSaleStatus.withdrawn), 'Ditarik');
      expect(forSaleStatusLabel(_en, ForSaleStatus.sold), 'Sold');
      expect(forSaleVisibilityLabel(_id, ForSaleVisibility.public), 'Publik');
      expect(forSaleVisibilityLabel(_en, ForSaleVisibility.private), 'Private');
    });

    test('the all-statuses filter option is localized', () {
      expect(myForSaleFilterLabel(_id, null), 'Semua Status');
      expect(myForSaleFilterLabel(_en, null), 'All Statuses');
      expect(myForSaleFilterLabel(_id, ForSaleStatus.sold), 'Terjual');
    });

    test('the for-sale entity carries no display language', () {
      final source = _codeOnly(
        'lib/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart',
      );
      for (final literal in const [
        "'Active'",
        "'Withdrawn'",
        "'Sold'",
        "'Private'",
        "'Public'",
      ]) {
        expect(
          source.contains(literal),
          isFalse,
          reason: 'for_sale.dart still carries $literal',
        );
      }
    });
  });

  group('share type labels', () {
    test('share vocabulary uses the canonical resource nouns', () {
      expect(shareTargetTypeLabel(_id, ShareTargetType.forSale), 'For Sale');
      expect(shareTargetTypeLabel(_id, ShareTargetType.auction), 'Lelang');
      expect(shareTargetTypeLabel(_id, ShareTargetType.profile), 'Profil');
      expect(shareTargetTypeLabel(_en, ShareTargetType.auction), 'Auction');
      expect(shareTargetTypeLabel(_en, ShareTargetType.profile), 'Profile');
    });

    test('the share entity carries no display language', () {
      final source = _codeOnly(
        'lib/shared/attachment/entities/share_reference.dart',
      );
      for (final literal in const ["'Produk Dijual'", "'Lelang'", "'Profil'"]) {
        expect(
          source.contains(literal),
          isFalse,
          reason: 'share_reference.dart still carries $literal',
        );
      }
    });
  });
}
