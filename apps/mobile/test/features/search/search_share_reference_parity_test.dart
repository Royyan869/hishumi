import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/mappers/search_mapper.dart';

Map<String, dynamic> _baseContentJson({
  String caption = 'Caption text',
  List<String> mediaUrls = const [],
  String? thumbnailUrl,
  Map<String, dynamic>? resourceProjection,
}) {
  final json = <String, dynamic>{
    'id': 'content-1',
    'author_id': 'author-1',
    'author_username': 'alice',
    'author_avatar_url': null,
    'type': 'post',
    'caption': caption,
    'media_urls': mediaUrls,
    'thumbnail_url': thumbnailUrl,
    'created_at': '2026-06-02T10:00:00.000Z',
  };
  if (resourceProjection != null) {
    json['resource_projection'] = resourceProjection;
  }
  return json;
}

Map<String, dynamic> _forSaleProjection({
  required String resourceId,
  required String title,
  required String thumbnail,
}) {
  return <String, dynamic>{
    'state': 'LIVE',
    'resource_type': 'for_sale',
    'resource_id': resourceId,
    'viewer_capabilities': <String, dynamic>{
      'can_view': true,
      'can_interact': true,
      'blocked_by_tombstone': false,
    },
    'for_sale': <String, dynamic>{
      'title': title,
      'media': <Map<String, dynamic>>[
        {'url': thumbnail, 'kind': 'image'},
      ],
      'thumbnail_url': thumbnail,
      'price': {'amount': 1500000, 'currency': 'IDR'},
      'status': 'active',
      'quantity_available': 3,
      'seller': <String, dynamic>{
        'user': <String, dynamic>{'id': 'seller-1', 'username': 'seller'},
      },
    },
  };
}

Map<String, dynamic> _auctionProjection({
  required String resourceId,
  required String title,
  required String thumbnail,
}) {
  return <String, dynamic>{
    'state': 'LIVE',
    'resource_type': 'auction',
    'resource_id': resourceId,
    'viewer_capabilities': <String, dynamic>{
      'can_view': true,
      'can_interact': true,
      'blocked_by_tombstone': false,
    },
    'auction': <String, dynamic>{
      'title': title,
      'media': <Map<String, dynamic>>[
        {'url': thumbnail, 'kind': 'image'},
      ],
      'thumbnail_url': thumbnail,
      'lifecycle': 'active',
      'current_bid': 1750000,
      'buy_now_price': 2500000,
      'end_at': '2026-08-10T10:00:00.000Z',
      'seller': <String, dynamic>{
        'user': <String, dynamic>{'id': 'seller-1', 'username': 'seller'},
      },
    },
  };
}

Map<String, dynamic> _profileProjection({
  required String resourceId,
  required String username,
  required String avatarUrl,
}) {
  return <String, dynamic>{
    'state': 'LIVE',
    'resource_type': 'profile',
    'resource_id': resourceId,
    'viewer_capabilities': <String, dynamic>{
      'can_view': true,
      'can_interact': false,
      'blocked_by_tombstone': false,
    },
    'profile': <String, dynamic>{
      'username': username,
      'avatar_url': avatarUrl,
      'lifecycle': 'active',
    },
  };
}

void main() {
  test(
    'for_sale resource_projection search keeps projection title and thumbnail',
    () {
      final dto = PostSearchResultDto.fromJson(
        _baseContentJson(
          caption: '',
          resourceProjection: _forSaleProjection(
            resourceId: 'fixed-price-sale-1',
            title: 'For Sale Title',
            thumbnail: 'https://img.example/fixed-price-sale.jpg',
          ),
        ),
      );
      expect(dto.resourceProjection, isNotNull);
      expect(dto.resourceProjection!.rawTitle, 'For Sale Title');
      expect(
        dto.resourceProjection!.primaryImageUrl,
        'https://img.example/fixed-price-sale.jpg',
      );

      final entity = dto.toDomain();
      expect(entity.title, 'For Sale Title');
      expect(entity.thumbnailUrl, 'https://img.example/fixed-price-sale.jpg');
    },
  );

  test(
    'auction resource_projection search now projects auction preview data',
    () {
      final dto = PostSearchResultDto.fromJson(
        _baseContentJson(
          caption: '',
          resourceProjection: _auctionProjection(
            resourceId: 'auction-1',
            title: 'Auction Title',
            thumbnail: 'https://img.example/auction.jpg',
          ),
        ),
      );

      expect(dto.resourceProjection, isNotNull);
      expect(dto.resourceProjection!.rawTitle, 'Auction Title');
      expect(
        dto.resourceProjection!.primaryImageUrl,
        'https://img.example/auction.jpg',
      );

      final entity = dto.toDomain();
      expect(entity.title, 'Auction Title');
      expect(entity.thumbnailUrl, 'https://img.example/auction.jpg');
    },
  );

  test(
    'profile resource_projection search now projects profile preview data',
    () {
      final dto = PostSearchResultDto.fromJson(
        _baseContentJson(
          caption: '',
          resourceProjection: _profileProjection(
            resourceId: 'profile-1',
            username: 'profile-title',
            avatarUrl: 'https://img.example/profile.jpg',
          ),
        ),
      );

      expect(dto.resourceProjection, isNotNull);
      expect(dto.resourceProjection!.rawTitle, '@profile-title');
      expect(
        dto.resourceProjection!.primaryImageUrl,
        'https://img.example/profile.jpg',
      );

      final entity = dto.toDomain();
      expect(entity.title, '@profile-title');
      expect(entity.thumbnailUrl, 'https://img.example/profile.jpg');
    },
  );

  test('normal content search stays caption-first and uses the backend '
      'thumbnail', () {
    final dto = PostSearchResultDto.fromJson(
      _baseContentJson(
        caption: 'Hello world\nSecond line',
        mediaUrls: ['https://img.example/content.jpg'],
        thumbnailUrl: 'https://img.example/medium/content.jpg',
      ),
    );

    final entity = dto.toDomain();
    expect(entity.title, 'Hello world');
    expect(
      entity.thumbnailUrl,
      'https://img.example/medium/content.jpg',
      reason:
          'the row uses the backend-resolved safe thumbnail, not the '
          'raw media_urls element',
    );
  });

  test('a raw video media_url is never used as the row thumbnail', () {
    final dto = PostSearchResultDto.fromJson(
      _baseContentJson(
        caption: 'A video post',
        mediaUrls: ['https://img.example/videos/clip.mp4'],
        thumbnailUrl: 'https://img.example/videos/clip_poster.jpg',
      ),
    );

    final entity = dto.toDomain();
    expect(entity.thumbnailUrl, 'https://img.example/videos/clip_poster.jpg');
    expect(
      entity.thumbnailUrl,
      isNot('https://img.example/videos/clip.mp4'),
      reason: 'an mp4 must never reach the image decoder',
    );
  });

  test(
    'missing resource_projection content stays on generic post fallback',
    () {
      final dto = PostSearchResultDto.fromJson(
        _baseContentJson(caption: '', mediaUrls: const []),
      );

      final entity = dto.toDomain();
      expect(entity.title, 'Post');
      expect(entity.thumbnailUrl, isNull);
    },
  );
}
