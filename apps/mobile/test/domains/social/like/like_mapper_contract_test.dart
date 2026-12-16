import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/like/data/mappers/like_mapper.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';

void main() {
  group('LikeMapper request contract', () {
    test('post target is sent as post', () {
      final request = LikeMapper.buildToggleRequest(
        targetId: 'post-1',
        targetType: LikeTargetType.post,
      );

      expect(request.toJson()['target_type'], 'post');
      expect(request.toJson()['target_id'], 'post-1');
    });

    test('comment target is sent as comment', () {
      final request = LikeMapper.buildToggleRequest(
        targetId: 'comment-1',
        targetType: LikeTargetType.comment,
      );

      expect(request.toJson()['target_type'], 'comment');
    });
  });
}
