import 'dart:io';
import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/presentation/labels/resource_projection_labels.dart';

final _id = lookupAppLocalizations(const Locale('id'));
final _en = lookupAppLocalizations(const Locale('en'));

Map<String, dynamic> _forSaleJson({String status = 'active'}) => {
  'state': 'LIVE',
  'resource_type': 'for_sale',
  'resource_id': 'sale-1',
  'viewer_capabilities': {
    'can_view': true,
    'can_interact': true,
    'blocked_by_tombstone': false,
  },
  'for_sale': {
    'title': 'Kohaku 30cm',
    'media': <Map<String, dynamic>>[],
    'price': {'amount': 125000, 'currency': 'IDR'},
    'status': status,
    'quantity_available': 1,
    'seller': {
      'user': {'id': 's1', 'username': 'seller', 'lifecycle': 'active'},
      'lifecycle': 'active',
    },
  },
};

ResourceProjection _liveSale({String status = 'active'}) =>
    ResourceProjection.fromJson(_forSaleJson(status: status));

ResourceProjection _tombstoneSale() => ResourceProjection.fromJson({
  'state': 'TOMBSTONE',
  'resource_type': 'for_sale',
  'resource_id': 'sale-1',
  'viewer_capabilities': {
    'can_view': false,
    'can_interact': false,
    'blocked_by_tombstone': true,
  },
});

String _codeOnly(String path) => File(path)
    .readAsStringSync()
    .replaceAll('\r\n', '\n')
    .replaceAll(RegExp(r'/\*[\s\S]*?\*/'), '')
    .replaceAll(RegExp(r'//[^\n]*'), '');

void main() {
  group('resource projection labels', () {
    test('resource type labels follow the locale', () {
      expect(resourceTypeLabel(_id, ResourceProjectionType.auction), 'Lelang');
      expect(resourceTypeLabel(_en, ResourceProjectionType.auction), 'Auction');
      expect(resourceTypeLabel(_id, ResourceProjectionType.order), 'Pesanan');
      expect(resourceTypeLabel(_en, ResourceProjectionType.order), 'Order');
    });

    test('a live projection renders its payload title', () {
      final projection = _liveSale();
      expect(resourceProjectionTitle(_id, projection), 'Kohaku 30cm');
      expect(resourceProjectionTitle(_en, projection), 'Kohaku 30cm');
      expect(resourceProjectionDisplayLabel(_id, projection), 'For Sale');
    });

    test('a tombstone never invents a title', () {
      final projection = _tombstoneSale();
      expect(projection.rawTitle, isEmpty);
      expect(
        resourceProjectionTitle(_id, projection),
        'For Sale tidak tersedia',
      );
      expect(
        resourceProjectionTitle(_en, projection),
        'For Sale is not available',
      );
    });

    test('commerce lifecycle follows the locale and keeps wire semantics', () {
      final live = _liveSale();
      expect(commerceLifecycleLabelOf(_id, live.payload), 'Tersedia');
      expect(commerceLifecycleLabelOf(_en, live.payload), 'Available');
      expect(commerceLifecycleLabelOf(_id, null), isNull);

      final sold = _liveSale(status: 'sold');
      expect(commerceLifecycleLabelOf(_id, sold.payload), 'Terjual');
      expect(commerceLifecycleLabelOf(_en, sold.payload), 'Sold');
    });

    test('unknown wire status is neutral, never reinterpreted', () {
      final unknown = _liveSale(status: 'something-new');
      expect(
        commerceLifecycleLabelOf(_id, unknown.payload),
        'Status tidak tersedia',
      );
      expect(
        commerceLifecycleLabelOf(_en, unknown.payload),
        'Status unavailable',
      );
    });

    test('the envelope carries no display-language literals', () {
      final source = _codeOnly(
        'lib/shared/domain/entities/resource_projection.dart',
      );
      for (final literal in const [
        "'Tersedia'",
        "'Terjual'",
        "'tidak tersedia'",
        "'Profil'",
        "'Lelang'",
        "'Pesanan'",
        "'Terjadwal'",
        "'Berlangsung'",
        "'Dibatalkan'",
        "'Berakhir tanpa pemenang'",
      ]) {
        expect(
          source.contains(literal),
          isFalse,
          reason: 'resource_projection.dart still carries $literal',
        );
      }
    });
  });
}
