// Stage 2 — Product identity projection for For Sale.
//
// The backend resolves Product identity once (varieties.display_name via
// products.variety_id, otherwise products.variety_custom) and emits it as
// `variety`; `size_cm` comes from products.size_cm. Mobile must preserve those
// wire values into the ForSale read model without inventing labels or sizes.
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/mappers/for_sale_dto_mapper.dart';

Map<String, dynamic> _payload({String? variety, int? sizeCm}) => {
  'id': 'fs-1',
  'product_id': 'product-1',
  'seller_id': 'seller-1',
  'title': 'Showa Koi',
  'description': 'Premium showa',
  'media_urls': <String>[],
  'variety': variety,
  'size_cm': sizeCm,
  'price': 150000,
  'quantity': 1,
  'inventory_model': 'unique',
  'visibility': 'public',
  'status': 'active',
  'created_at': '2026-11-01T10:00:00Z',
  'updated_at': '2026-11-01T10:00:00Z',
};

void main() {
  group('ForSale Product identity projection', () {
    test('master variety and size are preserved verbatim', () {
      final entity = ForSaleDtoMapper.toEntity(
        ForSaleResponseDto.fromJson(_payload(variety: 'Kohaku', sizeCm: 41)),
      );

      expect(entity.variety, 'Kohaku');
      expect(entity.sizeCm, 41.0);
    });

    test('custom variety is preserved verbatim', () {
      final entity = ForSaleDtoMapper.toEntity(
        ForSaleResponseDto.fromJson(
          _payload(variety: 'Louhan Red', sizeCm: 22),
        ),
      );

      expect(entity.variety, 'Louhan Red');
      expect(entity.sizeCm, 22.0);
    });

    test('empty variety stays empty and absent size stays null', () {
      final entity = ForSaleDtoMapper.toEntity(
        ForSaleResponseDto.fromJson(_payload(variety: '', sizeCm: null)),
      );

      expect(entity.variety, '');
      expect(entity.sizeCm, isNull);
    });

    test('absent variety is never replaced by a synthetic label', () {
      final entity = ForSaleDtoMapper.toEntity(
        ForSaleResponseDto.fromJson(_payload(sizeCm: null)),
      );

      expect(entity.variety, isNull);
      expect(entity.sizeCm, isNull);
    });
  });
}
