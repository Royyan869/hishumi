import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/auction_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/mappers/auction_mapper.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/repositories/auction_repository.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';

void main() {
  group('CreateAuctionDto variety source', () {
    test('master selection sends variety_id only, never variety_custom', () {
      final json = CreateAuctionDto(
        title: 'T',
        media: const [],
        varietyId: '10000000-0000-4000-8000-000000000001',
        shippingSetupIds: const ['s1'],
        startPrice: 10000,
        startMode: 'now',
        endAt: DateTime.utc(2026, 1, 2),
      ).toJson();
      expect(json['variety_id'], '10000000-0000-4000-8000-000000000001');
      expect(json.containsKey('variety_custom'), isFalse);
      expect(
        json.containsKey('variety'),
        isFalse,
        reason: 'legacy string removed',
      );
    });

    test('custom selection sends variety_custom only, never variety_id', () {
      final json = CreateAuctionDto(
        title: 'T',
        media: const [],
        varietyCustom: 'Red Arowana',
        shippingSetupIds: const ['s1'],
        startPrice: 10000,
        startMode: 'now',
        endAt: DateTime.utc(2026, 1, 2),
      ).toJson();
      expect(json['variety_custom'], 'Red Arowana');
      expect(json.containsKey('variety_id'), isFalse);
      expect(json.containsKey('variety'), isFalse);
    });

    test('neither source omits both keys', () {
      final json = CreateAuctionDto(
        title: 'T',
        media: const [],
        shippingSetupIds: const ['s1'],
        startPrice: 10000,
        startMode: 'now',
        endAt: DateTime.utc(2026, 1, 2),
      ).toJson();
      expect(json.containsKey('variety_id'), isFalse);
      expect(json.containsKey('variety_custom'), isFalse);
    });
  });

  group('AuctionMapper.toCreateDto variety source', () {
    test(
      'master (varietyId set) sends variety_id, not variety_custom',
      () async {
        final params = CreateAuctionParams(
          sellerId: 'seller-1',
          title: 'T',
          description: 'D',
          mediaUrls: const [],
          koiDetails: KoiDetails(
            varietyId: 'master-uuid',
            variety: 'Kohaku',
            sizeInCm: 30,
            ageInMonths: null,
            gender: 'male',
          ),
          openingBid: 10000,
          bidIncrement: 1000,
          startMode: 'now',
          endAt: DateTime.utc(2026, 1, 2),
          preparationTime: PreparationTime.days1_3,
          shippingSetupIds: const ['s1'],
        );

        final dto = await AuctionMapper.toCreateDto(params);
        final json = dto.toJson();

        expect(json['variety_id'], 'master-uuid');
        expect(
          json.containsKey('variety_custom'),
          isFalse,
          reason: 'master must not also send custom',
        );
        expect(json.containsKey('variety'), isFalse);
      },
    );

    test('custom (varietyId null) sends variety_custom only', () async {
      final params = CreateAuctionParams(
        sellerId: 'seller-1',
        title: 'T',
        description: 'D',
        mediaUrls: const [],
        koiDetails: KoiDetails(
          variety: 'Louhan Red',
          sizeInCm: 30,
          ageInMonths: null,
          gender: 'male',
        ),
        openingBid: 10000,
        bidIncrement: 1000,
        startMode: 'now',
        endAt: DateTime.utc(2026, 1, 2),
        preparationTime: PreparationTime.days1_3,
        shippingSetupIds: const ['s1'],
      );

      final dto = await AuctionMapper.toCreateDto(params);
      final json = dto.toJson();

      expect(json['variety_custom'], 'Louhan Red');
      expect(json.containsKey('variety_id'), isFalse);
      expect(json.containsKey('variety'), isFalse);
    });
  });

  group('KoiDetails variety source', () {
    test('master holds varietyId + display name', () {
      final koi = KoiDetails(
        varietyId: 'uuid-1',
        variety: 'Kohaku',
        sizeInCm: 30,
        ageInMonths: null,
        gender: 'male',
      );
      expect(koi.varietyId, 'uuid-1');
      expect(koi.variety, 'Kohaku');
    });

    test('custom holds null varietyId + free-text name', () {
      final koi = KoiDetails(
        variety: 'Arwana',
        sizeInCm: 40,
        ageInMonths: null,
        gender: 'male',
      );
      expect(koi.varietyId, isNull);
      expect(koi.variety, 'Arwana');
    });
  });
}
