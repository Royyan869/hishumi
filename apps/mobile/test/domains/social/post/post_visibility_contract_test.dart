import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/post/data/dto/post_dto.dart';
import 'package:hishumi/domains/social/post/data/mappers/post_mapper.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

Map<String, dynamic> _contentJson({
  required String visibility,
  String id = 'content-1',
  Map<String, dynamic>? resourceProjection,
}) {
  return <String, dynamic>{
    'id': id,
    'caption': 'hello visibility',
    'author_id': 'author-1',
    'author_username': 'author',
    'author_city': null,
    'author_province': null,
    'status': 'active',
    'lifecycle': 'active',
    'visibility': visibility,
    'media': <Map<String, dynamic>>[],
    'tags': <String>[],
    'location': null,
    'engagement': <String, dynamic>{'likeCount': 0, 'commentCount': 0},
    'moderation_info': <String, dynamic>{
      'isApproved': true,
      'hasBeenModerated': false,
      'flagCount': 0,
      'moderatorId': null,
      'moderatedAt': null,
      'moderationNote': null,
      'lastAction': null,
    },
    'published_at': null,
    'created_at': '2026-07-23T00:00:00.000Z',
    'updated_at': '2026-07-23T00:00:00.000Z',
    'is_liked': null,
    'original_author_id': null,
    if (resourceProjection != null) 'resource_projection': resourceProjection,
    'card': <String, dynamic>{
      'id': id,
      'author': <String, dynamic>{
        'id': 'author-1',
        'username': 'author',
        'avatar_url': null,
        'lifecycle': 'active',
      },
    },
  };
}

Post _buildEntity(PostVisibility visibility) {
  return Post(
    id: 'content-1',
    post: 'hello visibility',
    authorId: 'author-1',
    authorUsername: 'author',
    status: PostStatus.active,
    media: const [],
    tags: const [],
    settings: PostSettings(visibility: visibility),
    engagement: const PostEngagement(),
    createdAt: DateTime.utc(2026, 7, 23),
    updatedAt: DateTime.utc(2026, 7, 23),
  );
}

Map<String, dynamic> _forSaleProjection({
  required String resourceId,
  required String title,
  required String thumbnailUrl,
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
        {'url': thumbnailUrl, 'kind': 'image'},
      ],
      'thumbnail_url': thumbnailUrl,
      'price': {'amount': 1500000, 'currency': 'IDR'},
      'status': 'active',
      'quantity_available': 3,
      'seller': <String, dynamic>{
        'user': <String, dynamic>{'id': 'seller-1', 'username': 'seller'},
      },
    },
  };
}

void main() {
  test('PostVisibility serializes canonical values', () {
    final cases = <({PostVisibility visibility, String wire})>[
      (visibility: PostVisibility.public, wire: 'public'),
      (visibility: PostVisibility.followersOnly, wire: 'followers_only'),
      (visibility: PostVisibility.private, wire: 'private'),
    ];

    for (final tc in cases) {
      final createJson = CreatePostDto(
        post: 'hello',
        visibility: _visibilityToWire(tc.visibility),
      ).toJson();
      expect(createJson['visibility'], tc.wire);
      expect(createJson.containsKey('share_reference'), isFalse);
      expect(createJson.containsKey('shareReference'), isFalse);
      expect(createJson.containsKey('status'), isFalse);

      final updateJson = UpdatePostDto(
        post: 'hello',
        visibility: _visibilityToWire(tc.visibility),
      ).toJson();
      expect(updateJson['visibility'], tc.wire);
      expect(updateJson.containsKey('share_reference'), isFalse);
      expect(updateJson.containsKey('shareReference'), isFalse);
      expect(updateJson.containsKey('status'), isFalse);

      final dto = PostDto.fromJson(_contentJson(visibility: tc.wire));
      expect(dto.visibility, tc.wire);
      expect(dto.toJson()['visibility'], tc.wire);
    }
  });

  test('unknown visibility values fail closed instead of becoming public', () {
    expect(
      () => CreatePostDto.fromJson(_contentJson(visibility: 'unknown')),
      throwsFormatException,
    );
    expect(
      () => PostDto.fromJson(_contentJson(visibility: 'unknown')),
      throwsFormatException,
    );
  });

  test('PostDto parses resource_projection and mapper preserves it', () {
    final dto = PostDto.fromJson(
      _contentJson(
        visibility: 'public',
        resourceProjection: _forSaleProjection(
          resourceId: 'sale-1',
          title: 'Produk Dijual',
          thumbnailUrl: 'https://example.com/sale.jpg',
        ),
      ),
    );

    expect(dto.resourceProjection, isNotNull);
    expect(
      dto.resourceProjection!.resourceType,
      ResourceProjectionType.forSale,
    );
    expect(dto.resourceProjection!.resourceId, 'sale-1');
    expect(dto.resourceProjection!.rawTitle, 'Produk Dijual');
    expect(
      dto.resourceProjection!.primaryImageUrl,
      'https://example.com/sale.jpg',
    );

    final entity = PostMapper.toEntity(dto);
    expect(entity.resourceProjection, isNotNull);
    expect(
      entity.resourceProjection!.resourceType,
      ResourceProjectionType.forSale,
    );
    expect(entity.resourceProjection!.resourceId, 'sale-1');
  });

  test('malformed resource_projection is dropped, content still parses', () {
    // Every surface treats a malformed envelope the same way: the decoration
    // is dropped at the edge. The canonical wire shape is guarded loudly by
    // the projection ratchet (content_resource_projection_contract_test).
    final dto = PostDto.fromJson(
      _contentJson(
        visibility: 'public',
        resourceProjection: <String, dynamic>{
          'state': 'LIVE',
          'resource_type': 'for_sale',
          'resource_id': 'sale-1',
          'for_sale': <String, dynamic>{
            'title': 'Produk Dijual',
            // Missing required canonical payload fields.
          },
        },
      ),
    );

    expect(dto.resourceProjection, isNull);
    expect(dto.visibility, 'public');
  });

  test('PostMapper preserves typed visibility for create and update', () {
    final cases = [
      PostVisibility.public,
      PostVisibility.followersOnly,
      PostVisibility.private,
    ];

    for (final visibility in cases) {
      final entity = _buildEntity(visibility);

      final createRequest = PostMapper.toCreateDto(entity);
      expect(createRequest.visibility, _visibilityToWire(visibility));

      final updateRequest = PostMapper.toUpdateDto(entity);
      expect(updateRequest.visibility, _visibilityToWire(visibility));
    }
  });
}

String _visibilityToWire(PostVisibility visibility) {
  switch (visibility) {
    case PostVisibility.public:
      return 'public';
    case PostVisibility.followersOnly:
      return 'followers_only';
    case PostVisibility.private:
      return 'private';
  }
}
