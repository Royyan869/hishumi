// ForSale negotiation defaults — owner decision 2026-10-02: For Sale dibuat
// TANPA NEGO secara default; negotiation selalu berasal dari kebenaran server,
// bukan diturunkan dari harga.
//
// CANONICAL SOURCE: the standalone edit_for_sale_screen no longer exists in
// the canonical filesystem (there is no edit route; create = publish). The
// surviving server-truth projection lives in ForSaleDtoMapper, which maps the
// wire `negotiation_enabled` straight into the entity.
//
// KILL ONCE / LOCK FOREVER — designs that must never come back:
//   - create default `_isNegotiable = true` (desain lama);
//   - hydrate `_isNegotiable = forSale.price > 0` (desain lama, mengabaikan
//     `forSale.isNegotiable`).
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const String _createScreenPath =
    'lib/domains/commerce/catalog/for_sale/presentation/screens/create_for_sale_screen.dart';
const String _forSaleMapperPath =
    'lib/domains/commerce/catalog/for_sale/data/mappers/for_sale_dto_mapper.dart';

void main() {
  group('ForSale negotiation default (source contract)', () {
    test('create screen defaults to NO negotiation', () {
      final source = File(_createScreenPath).readAsStringSync();

      expect(source, contains('bool _isNegotiable = false;'));
      expect(source, isNot(contains('bool _isNegotiable = true;')));
    });

    test('negotiation comes from server truth, not price', () {
      final source = File(_forSaleMapperPath).readAsStringSync();

      expect(source, contains('isNegotiable: dto.negotiationEnabled,'));
      expect(source, isNot(contains('price > 0')));
    });
  });
}
