import 'dart:io';
import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/domains/social/share/domain/entities/share_target.dart';
import 'package:hishumi/domains/social/share/presentation/utils/share_text.dart';
import 'package:hishumi/generated/app_localizations.dart';

final _id = lookupAppLocalizations(const Locale('id'));
final _en = lookupAppLocalizations(const Locale('en'));

ShareTarget _target() => const ShareTarget(
  id: 'sale-1',
  type: ExternalShareType.forSale,
  title: 'Kohaku 30cm',
  description: 'Indah dan sehat',
  publicShareUrl: 'https://hishumi.com/for-sale/sale-1',
);

void main() {
  group('external share text', () {
    test('the call-to-action follows the active locale', () {
      expect(
        shareTextFor(_id, _target()),
        contains('Lihat selengkapnya di HiShumi App:'),
      );
      expect(
        shareTextFor(_en, _target()),
        contains('See more on the HiShumi App:'),
      );
    });

    test('title, description and public URL are preserved', () {
      final text = shareTextFor(_id, _target());
      expect(text, contains('Kohaku 30cm'));
      expect(text, contains('Indah dan sehat'));
      expect(text, contains('https://hishumi.com/for-sale/sale-1'));
    });

    test('the share entity carries no localized copy', () {
      final source = File(
        'lib/domains/social/share/domain/entities/share_target.dart',
      ).readAsStringSync();
      expect(source.contains('Lihat selengkapnya'), isFalse);
      expect(source.contains('See more on'), isFalse);
    });
  });
}
