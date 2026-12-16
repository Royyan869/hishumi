import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/home/data/dto/feed_dto.dart';
import 'package:hishumi/features/home/data/mappers/feed_mapper.dart';

Map<String, dynamic> _organicItem(String id) => <String, dynamic>{
  'type': 'post',
  'id': id,
  'author_id': 'author-1',
  'status': 'active',
  'body': 'organic',
  'is_liked': false,
  'created_at': '2026-08-05T10:00:00Z',
  'updated_at': '2026-08-05T10:00:00Z',
  'media': <Map<String, dynamic>>[],
};

void main() {
  test('promoted external media contract keeps kind and poster', () {
    final dto = PromotedFeedItemDto.fromJson(<String, dynamic>{
      'type': 'promoted_external',
      'contract_id': 'contract-1',
      // Canonical wire vocabulary for External campaigns.
      'target_type': 'external_creative',
      'title': 'Video product',
      'external_url': 'https://shop.example.com/product',
      'external_media_url': 'https://cdn.example.com/product.mp4',
      'media_type': 'video',
      'thumbnail_url': 'https://cdn.example.com/product-poster.jpg',
      'seller_lifecycle': 'active',
    });

    expect(dto.mediaType, 'video');
    expect(dto.thumbnailUrl, 'https://cdn.example.com/product-poster.jpg');

    final item = dto.toFeedItem();
    expect(item.additionalData['mediaType'], 'video');
    expect(
      item.additionalData['thumbnailUrl'],
      'https://cdn.example.com/product-poster.jpg',
    );
    expect(item.additionalData['sellerLifecycle'], 'active');
  });

  test('unsupported promoted wire type is dropped, interleaving survives', () {
    final response = FeedResponseDto.fromJson(<String, dynamic>{
      'data': <dynamic>[
        _organicItem('organic-a'),
        <String, dynamic>{
          'type': 'promoted_unknown_kind',
          'contract_id': 'contract-unknown',
          'target_type': 'mystery',
        },
        _organicItem('organic-b'),
        <String, dynamic>{
          'type': 'promoted_for_sale',
          'contract_id': 'contract-known',
          'target_type': 'for_sale',
          'title': 'Known promo',
          'for_sale_id': 'sale-1',
          'price_per_unit': 100000,
        },
        _organicItem('organic-c'),
      ],
      'has_more': false,
    });

    expect(response.data.map((e) => e.id), <String>[
      'organic-a',
      'organic-b',
      'organic-c',
    ]);
    expect(response.promotedItems.map((e) => e.contractId), <String>[
      'contract-known',
    ]);
    // The known promotion still lands before organic-c after the unknown
    // promoted row was dropped.
    expect(response.promotedSlotIndices, <int>[2]);

    final merged = mergeFeedItems(
      response.data.toFeedItems(),
      response.promotedItems,
      response.promotedSlotIndices,
    );
    expect(merged.map((e) => e.id), <String>[
      'organic-a',
      'organic-b',
      'contract-known',
      'organic-c',
    ]);
  });

  test('mapper refuses an unknown promoted kind instead of guessing', () {
    const dto = PromotedFeedItemDto(
      type: 'promoted_unknown_kind',
      contractId: 'contract-unknown',
      targetType: 'mystery',
    );

    expect(dto.toFeedItem, throwsStateError);
  });
}
