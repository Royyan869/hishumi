import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/shared/data/dto/promoted_commerce_item_dto.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';

Map<String, dynamic> _promotedJson({
  String type = 'promoted_for_sale',
  String contractId = 'contract-1',
  String placement = 'marketplace_for_sale',
  int injectAt = 2,
  String? forSaleId = 'sale-1',
  String? auctionId,
  String? externalUrl,
}) {
  return <String, dynamic>{
    'type': type,
    'contract_id': contractId,
    'target_type': type,
    'placement': placement,
    'inject_at': injectAt,
    'title': 'Promoted koi',
    'image_url': 'https://cdn.example.com/koi.jpg',
    'seller_username': 'seller',
    'seller_farm_name': 'Farm',
    'seller_lifecycle': 'active',
    'canonical_ticket_id': 'ticket-1',
    'canonical_exposure_id': 'exposure-1',
    'for_sale_id': ?forSaleId,
    'auction_id': ?auctionId,
    'external_url': ?externalUrl,
  };
}

PromotedCommerceItem _item({
  required String contractId,
  required PromotedCommerceKind kind,
  required int injectAt,
  CommercePromotionPlacement placement = CommercePromotionPlacement.forSale,
}) {
  return PromotedCommerceItem(
    contractId: contractId,
    kind: kind,
    placement: placement,
    injectAt: injectAt,
    title: contractId,
    forSaleId: kind == PromotedCommerceKind.forSale ? 'sale-$contractId' : null,
    auctionId: kind == PromotedCommerceKind.auction
        ? 'auction-$contractId'
        : null,
    externalUrl: kind == PromotedCommerceKind.externalProduct
        ? 'https://example.com/$contractId'
        : null,
  );
}

void main() {
  test('promoted external media contract keeps kind and poster', () {
    final dto = PromotedCommerceItemDto.fromJson(<String, dynamic>{
      ..._promotedJson(
        type: 'promoted_external',
        placement: 'marketplace_auction',
        forSaleId: null,
        externalUrl: 'https://shop.example.com/product',
      ),
      'external_media_url': 'https://cdn.example.com/product.mp4',
      'media_type': 'video',
      'thumbnail_url': 'https://cdn.example.com/poster.jpg',
    });

    final entity = dto.toEntity()!;
    expect(entity.kind, PromotedCommerceKind.externalProduct);
    expect(entity.placement, CommercePromotionPlacement.auction);
    expect(entity.mediaType, 'video');
    expect(entity.thumbnailUrl, 'https://cdn.example.com/poster.jpg');
    expect(entity.mediaUrl, 'https://cdn.example.com/product.mp4');
    expect(entity.canonicalTicketId, 'ticket-1');
    expect(entity.canonicalExposureId, 'exposure-1');
  });

  test('unknown kind, missing placement, and missing target are dropped', () {
    expect(
      PromotedCommerceItemDto.fromJson(
        _promotedJson(type: 'promoted_mystery'),
      ).toEntity(),
      isNull,
    );
    expect(
      PromotedCommerceItemDto.fromJson(<String, dynamic>{
        ..._promotedJson(),
        'placement': null,
      }).toEntity(),
      isNull,
    );
    expect(
      PromotedCommerceItemDto.fromJson(<String, dynamic>{
        ..._promotedJson(),
        'for_sale_id': null,
      }).toEntity(),
      isNull,
    );
  });

  group('inject_at merge', () {
    test('index 0, 1, 2 insert at organic boundaries', () {
      final organic = ['a', 'b', 'c'];
      for (var index = 0; index <= organic.length; index++) {
        final entries = mergeCommercePromotionEntries<String>(
          organic: organic,
          promoted: [
            _item(
              contractId: 'p$index',
              kind: PromotedCommerceKind.forSale,
              injectAt: index,
            ),
          ],
          placement: CommercePromotionPlacement.forSale,
        );
        expect(
          entries.whereType<CommerceOrganicEntry<String>>().map((e) => e.item),
          organic,
        );
        final promotedPosition = entries.indexWhere(
          (e) => e is CommercePromotedEntry<String>,
        );
        expect(promotedPosition, index);
      }
    });

    test('out-of-range index clamps to the page end', () {
      final entries = mergeCommercePromotionEntries<String>(
        organic: ['a', 'b'],
        promoted: [
          _item(
            contractId: 'p',
            kind: PromotedCommerceKind.forSale,
            injectAt: 99,
          ),
        ],
        placement: CommercePromotionPlacement.forSale,
      );
      expect(entries.last, isA<CommercePromotedEntry<String>>());
    });

    test('cross-tab target is dropped without disturbing organic order', () {
      final entries = mergeCommercePromotionEntries<String>(
        organic: ['a', 'b', 'c'],
        promoted: [
          _item(
            contractId: 'auction-in-for-sale',
            kind: PromotedCommerceKind.auction,
            injectAt: 1,
          ),
        ],
        placement: CommercePromotionPlacement.forSale,
      );
      expect(
        entries.whereType<CommerceOrganicEntry<String>>().map((e) => e.item),
        ['a', 'b', 'c'],
      );
      expect(entries.whereType<CommercePromotedEntry<String>>(), isEmpty);
    });

    test('external is accepted by both placements when backend says so', () {
      for (final placement in CommercePromotionPlacement.values) {
        final entries = mergeCommercePromotionEntries<String>(
          organic: ['a', 'b', 'c'],
          promoted: [
            _item(
              contractId: 'external',
              kind: PromotedCommerceKind.externalProduct,
              injectAt: 1,
              placement: placement,
            ),
          ],
          placement: placement,
        );
        expect(
          entries.whereType<CommercePromotedEntry<String>>(),
          hasLength(1),
        );
      }
    });

    test('invalid promoted target never disturbs organic rendering', () {
      final entries = mergeCommercePromotionEntries<String>(
        organic: ['a', 'b'],
        promoted: [
          const PromotedCommerceItem(
            contractId: 'broken',
            kind: PromotedCommerceKind.forSale,
            placement: CommercePromotionPlacement.forSale,
            injectAt: 1,
            title: 'Broken',
          ),
        ],
        placement: CommercePromotionPlacement.forSale,
      );
      expect(
        entries.whereType<CommerceOrganicEntry<String>>().map((e) => e.item),
        ['a', 'b'],
      );
      expect(entries.whereType<CommercePromotedEntry<String>>(), isEmpty);
    });

    test('duplicate contract inside one page renders once', () {
      final entries = mergeCommercePromotionEntries<String>(
        organic: ['a', 'b', 'c'],
        promoted: [
          _item(
            contractId: 'same',
            kind: PromotedCommerceKind.forSale,
            injectAt: 0,
          ),
          _item(
            contractId: 'same',
            kind: PromotedCommerceKind.forSale,
            injectAt: 2,
          ),
        ],
        placement: CommercePromotionPlacement.forSale,
      );
      expect(entries.whereType<CommercePromotedEntry<String>>(), hasLength(1));
    });
  });
}
