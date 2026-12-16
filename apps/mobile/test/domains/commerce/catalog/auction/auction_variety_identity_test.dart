import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/auction_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/mappers/auction_mapper.dart';

void main() {
  group('AuctionDto variety identity parse', () {
    Map<String, dynamic> baseJson({
      String? variety,
      String? varietyId,
      String? varietyCustom,
      int? sizeCm,
    }) {
      return {
        'id': 'auc-1',
        'seller_id': 'seller-1',
        'title': 'Test Auction',
        'start_price': 10000,
        'bid_increment': 1000,
        'start_at': '2026-12-01T10:00:00Z',
        'end_at': '2026-12-05T10:00:00Z',
        'status': 'scheduled',
        'created_at': '2026-11-01T10:00:00Z',
        'updated_at': '2026-11-01T10:00:00Z',
        'variety': variety,
        'variety_id': varietyId,
        'variety_custom': varietyCustom,
        'size_cm': sizeCm,
      };
    }

    test('parses master variety_id from response', () {
      final dto = AuctionDto.fromJson(
        baseJson(
          variety: 'Kohaku',
          varietyId: '10000000-0000-4000-8000-000000000001',
        ),
      );
      expect(dto.varietyId, '10000000-0000-4000-8000-000000000001');
      expect(dto.variety, 'Kohaku');
      expect(dto.varietyCustom, isNull);
    });

    test('parses custom variety_custom from response', () {
      final dto = AuctionDto.fromJson(
        baseJson(variety: 'Red Arowana', varietyCustom: 'Red Arowana'),
      );
      expect(dto.varietyId, isNull);
      expect(dto.varietyCustom, 'Red Arowana');
    });

    test('legacy payload without variety_id/variety_custom tolerates null', () {
      final dto = AuctionDto.fromJson(baseJson(variety: 'Showa'));
      expect(dto.varietyId, isNull);
      expect(dto.varietyCustom, isNull);
      expect(dto.variety, 'Showa');
    });
  });

  group('Auction Product identity projection', () {
    Map<String, dynamic> payload({
      String? variety,
      String? varietyId,
      String? varietyCustom,
      int? sizeCm,
    }) => {
      'id': 'auc-1',
      'seller_id': 'seller-1',
      'title': 'Test Auction',
      'start_price': 10000,
      'bid_increment': 1000,
      'start_at': '2026-12-01T10:00:00Z',
      'end_at': '2026-12-05T10:00:00Z',
      'status': 'scheduled',
      'created_at': '2026-11-01T10:00:00Z',
      'updated_at': '2026-11-01T10:00:00Z',
      'variety': variety,
      'variety_id': varietyId,
      'variety_custom': varietyCustom,
      'size_cm': sizeCm,
    };

    test('master display name and size reach the domain read model', () {
      final entity = AuctionMapper.toEntity(
        AuctionDto.fromJson(
          payload(variety: 'Kohaku', varietyId: 'master-1', sizeCm: 41),
        ),
      );

      expect(entity.koiDetails.varietyId, 'master-1');
      expect(entity.koiDetails.variety, 'Kohaku');
      expect(entity.koiDetails.sizeInCm, 41.0);
      expect(entity.koiDetails.sizeDisplay, '41 cm');
    });

    test('custom variety and size reach the domain read model', () {
      final entity = AuctionMapper.toEntity(
        AuctionDto.fromJson(
          payload(
            variety: 'Louhan Red',
            varietyCustom: 'Louhan Red',
            sizeCm: 22,
          ),
        ),
      );

      expect(entity.koiDetails.variety, 'Louhan Red');
      expect(entity.koiDetails.sizeInCm, 22.0);
    });

    test('empty variety stays empty and absent size stays null', () {
      final entity = AuctionMapper.toEntity(
        AuctionDto.fromJson(payload(variety: '', sizeCm: null)),
      );

      expect(entity.koiDetails.variety, '');
      expect(entity.koiDetails.sizeInCm, isNull);
      expect(entity.koiDetails.sizeDisplay, isNull);
      expect(entity.koiDetails.variety, isNot('Unknown'));
    });
  });
}
