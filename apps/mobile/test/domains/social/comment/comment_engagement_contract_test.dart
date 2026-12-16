import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/comment/data/dto/comment_dto.dart';
import 'package:hishumi/domains/social/comment/data/mappers/comment_mapper.dart';
import 'package:hishumi/domains/social/like/data/dto/like_api_models.dart';

Map<String, dynamic> _commentJson({Map<String, dynamic>? engagement}) {
  final json = <String, dynamic>{
    'id': 'comment-1',
    'target_id': 'post-1',
    'author_id': 'author-1',
    'author_username': 'alice',
    'type': 'normal',
    'created_at': '2026-01-01T00:00:00.000Z',
  };
  if (engagement != null) json['engagement'] = engagement;
  return json;
}

void main() {
  group('CommentEngagementDto parsing', () {
    test('full engagement parses all fields', () {
      final dto = CommentDto.fromJson(
        _commentJson(
          engagement: {'likeCount': 12, 'replyCount': 3, 'isLiked': true},
        ),
      );

      expect(dto.engagement, isNotNull);
      expect(dto.engagement!.likeCount, 12);
      expect(dto.engagement!.replyCount, 3);
      expect(dto.engagement!.isLiked, isTrue);
    });

    test('missing engagement key parses to null', () {
      final dto = CommentDto.fromJson(_commentJson());
      expect(dto.engagement, isNull);
    });

    test('null engagement parses to null', () {
      final dto = CommentDto.fromJson(_commentJson(engagement: const {}));
      // Empty map is a present-but-empty envelope: fields stay null.
      expect(dto.engagement, isNotNull);
      expect(dto.engagement!.likeCount, isNull);
      expect(dto.engagement!.replyCount, isNull);
      expect(dto.engagement!.isLiked, isNull);
    });

    test('partial fields parse independently', () {
      final dto = CommentDto.fromJson(
        _commentJson(
          engagement: {'likeCount': 7},
        ),
      );
      expect(dto.engagement!.likeCount, 7);
      expect(dto.engagement!.replyCount, isNull);
      expect(dto.engagement!.isLiked, isNull);
    });

    test('zero stays zero (never coerced to null)', () {
      final dto = CommentDto.fromJson(
        _commentJson(
          engagement: {'likeCount': 0, 'replyCount': 0, 'isLiked': false},
        ),
      );
      expect(dto.engagement!.likeCount, 0);
      expect(dto.engagement!.replyCount, 0);
      expect(dto.engagement!.isLiked, isFalse);
    });

    test('string numbers and wrong types degrade to null, not throw', () {
      final dto = CommentDto.fromJson(
        _commentJson(
          engagement: {
            'likeCount': 'many',
            'replyCount': 2.9,
            'isLiked': 'yes',
          },
        ),
      );
      expect(dto.engagement!.likeCount, isNull);
      // num (double) converts via toInt.
      expect(dto.engagement!.replyCount, 2);
      expect(dto.engagement!.isLiked, isNull);
    });

    test('non-map engagement degrades to null', () {
      // Simulate malformed envelope by direct DTO construction path:
      final raw = Map<String, dynamic>.from(_commentJson())
        ..['engagement'] = 'oops';
      final malformed = CommentDto.fromJson(raw);
      expect(malformed.engagement, isNull);
    });
  });

  group('CommentMapper engagement', () {
    test('mapper preserves null engagement', () {
      final entity = CommentMapper.toEntity(CommentDto.fromJson(_commentJson()));
      expect(entity.engagement, isNull);
    });

    test('mapper preserves values and zero distinctly', () {
      final full = CommentMapper.toEntity(
        CommentDto.fromJson(
          _commentJson(
            engagement: {'likeCount': 4, 'replyCount': 0, 'isLiked': true},
          ),
        ),
      );
      expect(full.engagement!.likeCount, 4);
      expect(full.engagement!.replyCount, 0);
      expect(full.engagement!.isLiked, isTrue);

      final partial = CommentMapper.toEntity(
        CommentDto.fromJson(
          _commentJson(
            engagement: {'replyCount': 2},
          ),
        ),
      );
      expect(partial.engagement!.likeCount, isNull);
      expect(partial.engagement!.replyCount, 2);
      expect(partial.engagement!.isLiked, isNull);
    });

    test('toDto round-trips engagement without coercion', () {
      final entity = CommentMapper.toEntity(
        CommentDto.fromJson(
          _commentJson(
            engagement: {'likeCount': 0, 'replyCount': 5},
          ),
        ),
      );
      final dto = CommentMapper.toDto(entity);
      expect(dto.engagement!.likeCount, 0);
      expect(dto.engagement!.replyCount, 5);
      expect(dto.engagement!.isLiked, isNull);

      final nullEntity = CommentMapper.toEntity(
        CommentDto.fromJson(_commentJson()),
      );
      expect(CommentMapper.toDto(nullEntity).engagement, isNull);
    });
  });

  group('LikeToggleResult parsing (toggle reconcile authority)', () {
    test('liked + count parse from toggle response', () {
      final ok = LikeToggleResult.fromJson({'liked': true, 'count': 9});
      expect(ok.liked, isTrue);
      expect(ok.count, 9);
    });

    test('malformed toggle payload degrades safely', () {
      final bad = LikeToggleResult.fromJson({'liked': 'yes'});
      expect(bad.liked, isFalse);
      expect(bad.count, 0);
    });
  });
}
