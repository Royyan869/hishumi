// Canonical Post Mention read contract (Detail / User Post List / Feed).
//
// Proves DTO → entity mapping preserves every occurrence (including repeated
// users), the stored user_id/offsets, display identity, and lifecycle, and
// never falls back to legacy mentioned_user_ids.

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/post/data/dto/post_dto.dart';
import 'package:hishumi/domains/social/post/data/mappers/post_mapper.dart';
import 'package:hishumi/features/home/data/dto/feed_dto.dart';
import 'package:hishumi/features/home/data/mappers/feed_mapper.dart';

Map<String, dynamic> _postJson({
  List<Map<String, dynamic>> mentions = const [],
}) {
  return {
    'id': 'post-1',
    'caption': '@alice and @alice',
    'author_id': 'author-1',
    'status': 'active',
    'visibility': 'public',
    'media': <Map<String, dynamic>>[],
    'tags': <String>[],
    'mentions': mentions,
    'tagged_users': <Map<String, dynamic>>[],
    'tagged_user_count': 0,
    'created_at': '2026-07-28T00:00:00.000Z',
    'updated_at': '2026-07-28T00:00:00.000Z',
  };
}

Map<String, dynamic> _feedJson({
  List<Map<String, dynamic>> mentions = const [],
}) {
  return {
    'id': 'post-1',
    'author_id': 'author-1',
    'type': 'post',
    'status': 'active',
    'body': '@alice and @alice',
    'created_at': '2026-07-28T00:00:00.000Z',
    'updated_at': '2026-07-28T00:00:00.000Z',
    'media': <Map<String, dynamic>>[],
    'mentions': mentions,
    'tagged_users_preview': <Map<String, dynamic>>[],
    'tagged_users_count': 0,
  };
}

const _occurrences = [
  {
    'user_id': 'user-a',
    'username': 'alice',
    'avatar_url': 'https://cdn.example.test/alice.jpg',
    'lifecycle': 'active',
    'start_offset': 0,
    'end_offset': 6,
  },
  {
    'user_id': 'user-a',
    'username': 'alice',
    'avatar_url': null,
    'lifecycle': 'unavailable',
    'start_offset': 11,
    'end_offset': 17,
  },
  {
    'user_id': 'user-b',
    'username': 'bob',
    'avatar_url': null,
    'lifecycle': 'removed',
    'start_offset': 22,
    'end_offset': 26,
  },
];

void main() {
  test('PostDto/Post mapper preserve repeated occurrences and lifecycle', () {
    final dto = PostDto.fromJson(_postJson(mentions: _occurrences));
    final post = PostMapper.toEntity(dto);

    expect(dto.mentions, hasLength(3));
    expect(post.mentions, hasLength(3));
    expect(post.mentions.map((m) => (m.userId, m.startOffset, m.endOffset)), [
      ('user-a', 0, 6),
      ('user-a', 11, 17),
      ('user-b', 22, 26),
    ]);
    expect(post.mentions[0].username, 'alice');
    expect(post.mentions[0].avatarUrl, 'https://cdn.example.test/alice.jpg');
    expect(post.mentions[0].lifecycle, 'active');
    expect(post.mentions[1].userId, 'user-a');
    expect(post.mentions[1].lifecycle, 'unavailable');
    expect(post.mentions[1].avatarUrl, isNull);
    expect(post.mentions[2].userId, 'user-b');
    expect(post.mentions[2].lifecycle, 'removed');
  });

  test('Feed DTO/mapper preserve every canonical occurrence', () {
    final dto = FeedItemDto.fromJson(_feedJson(mentions: _occurrences));
    final item = dto.toFeedItem();

    expect(dto.mentions, hasLength(3));
    expect(item.mentions, hasLength(3));
    expect(item.mentions[0].userId, 'user-a');
    expect(item.mentions[0].startOffset, 0);
    expect(item.mentions[0].endOffset, 6);
    expect(item.mentions[1].userId, 'user-a');
    expect(item.mentions[1].startOffset, 11);
    expect(item.mentions[1].lifecycle, 'unavailable');
    expect(item.mentions[2].userId, 'user-b');
    expect(item.mentions[2].lifecycle, 'removed');
  });

  test('Post read model has no fallback to mentioned_user_ids', () {
    final json = _postJson()..['mentioned_user_ids'] = ['legacy-user'];

    final post = PostMapper.toEntity(PostDto.fromJson(json));

    expect(
      post.mentions,
      isEmpty,
      reason:
          'canonical mentions absent must not be synthesized from legacy IDs',
    );
  });

  test('Feed read model has no fallback to mentioned_user_ids', () {
    final json = _feedJson()..['mentioned_user_ids'] = ['legacy-user'];

    final item = FeedItemDto.fromJson(json).toFeedItem();

    expect(
      item.mentions,
      isEmpty,
      reason:
          'canonical mentions absent must not be synthesized from legacy IDs',
    );
  });

  group('Public KYC - FeedItemDto author', () {
    test('reads author.is_kyc_verified with card.author fallback', () {
      final direct = _feedJson()..['author'] = {'is_kyc_verified': true};
      expect(FeedItemDto.fromJson(direct).authorIsKycVerified, isTrue);

      final nested = _feedJson()
        ..['card'] = {
          'author': {'is_kyc_verified': true},
        };
      expect(FeedItemDto.fromJson(nested).authorIsKycVerified, isTrue);

      final missing = _feedJson();
      expect(FeedItemDto.fromJson(missing).authorIsKycVerified, isFalse);
    });
  });
}
