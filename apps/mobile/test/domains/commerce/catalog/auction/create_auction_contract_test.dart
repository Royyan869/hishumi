import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/common/types/preparation_time.dart';

import 'package:hishumi/domains/commerce/catalog/auction/data/dto/auction_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/mappers/auction_mapper.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/repositories/auction_repository.dart';

/// Locks CreateAuctionDto's wire shape to the backend's
/// `CreateAuctionRequest` contract (internal/commerce/auction/delivery/http)
/// — this is a regression guard against the exact silent mismatch PASS_18D
/// found (missing keys; wrong images/category keys), and
/// against the rejected "auction created from forSale" design (PASS_21B):
/// the backend creates the Product inline from item fields, so there must
/// never be a product_id/for_sale_id key on this request.
///
/// Shipping is OPTIONAL (owner canonical): an empty selection omits
/// `shipping_setup_ids` and the backend publishes without options.
void main() {
  group('Create auction contract', () {
    test(
      'CreateAuctionDto serializes the full backend-required/optional field set',
      () {
        final dto = CreateAuctionDto(
          title: 'Showa Auction',
          description: 'Auction request payload',
          media: const [
            {
              'url': 'https://cdn.example.com/a.jpg',
              'blurhash': 'LKO2?U%2Tw=w]~RBVZRi};RPxuwH',
            },
          ],
          varietyCustom: 'showa',
          sizeCm: 28,
          ageMonths: 18,
          gender: 'female',
          breeder: 'Farm A',
          bloodline: 'Sakai',
          certificates: const ['cert-1'],
          preparationTime: '1_3_days',
          shippingSetupIds: const ['option-1', 'option-2'],
          startPrice: 1000000,
          bidIncrement: 50000,
          buyNowPrice: 2500000,
          startMode: 'now',
          endAt: DateTime.utc(2026, 1, 4),
        );

        final json = dto.toJson();

        expect(json['title'], 'Showa Auction');
        expect(json['media'], const [
          {
            'url': 'https://cdn.example.com/a.jpg',
            'blurhash': 'LKO2?U%2Tw=w]~RBVZRi};RPxuwH',
          },
        ]);
        expect(json.containsKey('media_urls'), isFalse);
        expect(json['variety_custom'], 'showa');
        expect(json['size_cm'], 28);
        expect(json['age_months'], 18);
        expect(json['gender'], 'female');
        expect(json['breeder'], 'Farm A');
        expect(json['bloodline'], 'Sakai');
        expect(json['certificates'], const ['cert-1']);
        expect(json.containsKey('farm_address_id'), isFalse);
        expect(json['preparation_time'], '1_3_days');
        expect(json['shipping_setup_ids'], const ['option-1', 'option-2']);
        // Owner decision: the canonical shipping wire key is
        // shipping_setup_ids on EVERY create endpoint. The old per-endpoint
        // shipping_option_ids key must never reappear.
        expect(json.containsKey('shipping_option_ids'), isFalse);
        expect(json['start_price'], 1000000);
        expect(json['bid_increment'], 50000);
        expect(json['buy_now_price'], 2500000);
        expect(json['start_mode'], 'now');
        expect(json['end_at'], '2026-01-04T00:00:00.000Z');
        expect(json.containsKey('scheduled_start_at'), isFalse);
        // The removed duration authority must never reappear on the wire.
        expect(json.containsKey('duration_hours'), isFalse);
        expect(json.containsKey('durationHours'), isFalse);

        // Regression guard: the exact stale keys PASS_18D found must never
        // reappear — backend has no 'images'/'category'/'condition' fields.
        expect(json.containsKey('images'), isFalse);
        expect(json.containsKey('category'), isFalse);
        expect(json.containsKey('condition'), isFalse);

        // Regression guard (PASS_21B): auction must never be sourced from a
        // ForSale — the backend creates the Product inline, so there is no
        // product_id/for_sale_id key on this request at all.
        expect(json.containsKey('product_id'), isFalse);
        expect(json.containsKey('productId'), isFalse);
        expect(json.containsKey('for_sale_id'), isFalse);
        expect(json.containsKey('forSaleId'), isFalse);
      },
    );

    test(
      'CreateAuctionDto omits shipping_setup_ids when empty (optional shipping)',
      () {
        final dto = CreateAuctionDto(
          title: 'Showa Auction',
          media: const [],
          shippingSetupIds: const [],
          startPrice: 1000000,
          startMode: 'now',
          endAt: DateTime.utc(2026, 1, 2),
        );

        // Shipping is OPTIONAL: an empty selection omits the wire key so the
        // backend creates/publishes without options (quote covers delivery).
        expect(dto.toJson().containsKey('shipping_setup_ids'), isFalse);
      },
    );

    test(
      'CreateAuctionDto defaults to omitted shipping_setup_ids without the argument',
      () {
        final dto = CreateAuctionDto(
          title: 'Showa Auction',
          media: const [],
          startPrice: 1000000,
          startMode: 'now',
          endAt: DateTime.utc(2026, 1, 2),
        );

        expect(dto.shippingSetupIds, isEmpty);
        expect(dto.toJson().containsKey('shipping_setup_ids'), isFalse);
      },
    );

    test(
      'CreateAuctionDto serializes scheduled_start_at when start_mode is scheduled',
      () {
        final dto = CreateAuctionDto(
          title: 'Showa Auction',
          description: 'Auction request payload',
          media: const [
            {'url': 'https://cdn.example.com/a.jpg'},
          ],
          shippingSetupIds: const ['option-1'],
          startPrice: 1000000,
          startMode: 'scheduled',
          scheduledStartAt: DateTime.utc(2026, 1, 1, 0, 0),
          endAt: DateTime.utc(2026, 1, 2),
        );

        final json = dto.toJson();

        expect(json['start_mode'], 'scheduled');
        expect(json['scheduled_start_at'], '2026-01-01T00:00:00.000Z');
        expect(json['end_at'], '2026-01-02T00:00:00.000Z');
        expect(json.containsKey('duration_hours'), isFalse);
      },
    );

    test(
      'CreateAuctionDto emits a UTC instant even for a local wall-clock endAt',
      () {
        // A local DateTime previously serialized without an offset and the Go
        // RFC3339 parser rejected it. The DTO must always emit an instant.
        final localEnd = DateTime(2026, 1, 1, 7, 30);
        final dto = CreateAuctionDto(
          title: 'Showa Auction',
          media: const [],
          startPrice: 1000000,
          startMode: 'now',
          endAt: localEnd,
        );

        final raw = dto.toJson()['end_at'] as String;
        expect(raw.endsWith('Z'), isTrue);
        expect(DateTime.parse(raw).isUtc, isTrue);
        expect(DateTime.parse(raw).isAtSameMomentAs(localEnd), isTrue);
      },
    );

    test(
      'AuctionMapper.toCreateDto threads koiDetails and shippingSetupIds through to the DTO, with no product/forSale ID',
      () async {
        final params = CreateAuctionParams(
          sellerId: 'seller-1',
          title: 'Showa Auction',
          description: 'Auction request payload',
          mediaUrls: const ['https://cdn.example.com/a.jpg'],
          koiDetails: const KoiDetails(
            variety: 'showa',
            sizeInCm: 28,
            ageInMonths: 18,
            gender: 'female',
            breeder: 'Farm A',
            bloodline: 'Sakai',
            certificates: ['cert-1'],
          ),
          openingBid: 1000000,
          bidIncrement: 50000,
          buyNowPrice: 2500000,
          startMode: 'now',
          endAt: DateTime.utc(2026, 1, 4),
          preparationTime: PreparationTime.days1_3,
          shippingSetupIds: const ['option-1', 'option-2'],
        );

        final dto = await AuctionMapper.toCreateDto(params);
        final json = dto.toJson();

        // KoiDetails without varietyId maps to the custom source.
        expect(json['variety_custom'], 'showa');
        expect(json['size_cm'], 28);
        expect(json['age_months'], 18);
        expect(json['gender'], 'female');
        expect(json['breeder'], 'Farm A');
        expect(json['bloodline'], 'Sakai');
        expect(json['certificates'], const ['cert-1']);
        expect(json.containsKey('farm_address_id'), isFalse);
        expect(json['preparation_time'], '1_3_days');
        expect(json['shipping_setup_ids'], const ['option-1', 'option-2']);
        expect(json['media'], const [
          {'type': 'image', 'url': 'https://cdn.example.com/a.jpg'},
        ]);
        expect(json.containsKey('media_urls'), isFalse);
        expect(json.containsKey('product_id'), isFalse);
        expect(json.containsKey('for_sale_id'), isFalse);
      },
    );

    test(
      'AuctionMapper.toCreateDto omits empty certificates rather than sending []',
      () async {
        final params = CreateAuctionParams(
          sellerId: 'seller-1',
          title: 'Showa Auction',
          description: 'Auction request payload',
          mediaUrls: const [],
          koiDetails: const KoiDetails(
            variety: 'showa',
            sizeInCm: 28,
            ageInMonths: 18,
            gender: 'female',
          ),
          openingBid: 1000000,
          bidIncrement: 50000,
          startMode: 'now',
          endAt: DateTime.utc(2026, 1, 2),
          preparationTime: PreparationTime.days1_3,
          shippingSetupIds: const ['option-1'],
        );

        final dto = await AuctionMapper.toCreateDto(params);

        expect(dto.certificates, isNull);
        expect(dto.toJson().containsKey('certificates'), isFalse);
      },
    );
  });
}
