import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/follow/data/dto/follow_api_models.dart';

/// Wire contract test for GET /api/v1/follows/status/:userId.
///
/// Backend authority: FollowHandler.GetFollowStatus
/// (backend/internal/social/graph/delivery/http/follow_handler.go) emits
/// response.Success(gin.H{ following, followed_by, mutual, muted, blocked }).
/// BaseApiRepository.executeRequest unwraps the `data` envelope before the
/// DTO parser runs, so FollowStatusApiResponse.fromJson must read those
/// canonical keys.
void main() {
  group('follow status wire contract', () {
    Map<String, dynamic> statusPayload({
      required bool following,
      required bool followedBy,
      required bool mutual,
    }) {
      return {
        'following': following,
        'followed_by': followedBy,
        'mutual': mutual,
        'muted': false,
        'blocked': false,
      };
    }

    test('full backend envelope: following=true is not parsed as false', () {
      final envelope = {
        'success': true,
        'data': statusPayload(
          following: true,
          followedBy: false,
          mutual: false,
        ),
        'timestamp': '2026-10-17T00:00:00Z',
      };

      final data = envelope['data'] as Map<String, dynamic>;
      final dto = FollowStatusApiResponse.fromJson(data);

      expect(dto.isFollowing, isTrue);
      expect(dto.isFollowedBy, isFalse);
      expect(dto.isMutual, isFalse);
    });

    test('following:false parses as isFollowing false', () {
      final dto = FollowStatusApiResponse.fromJson(
        statusPayload(following: false, followedBy: false, mutual: false),
      );

      expect(dto.isFollowing, isFalse);
    });

    test('followed_by true/false maps to isFollowedBy', () {
      final followedByTrue = FollowStatusApiResponse.fromJson(
        statusPayload(following: false, followedBy: true, mutual: false),
      );
      final followedByFalse = FollowStatusApiResponse.fromJson(
        statusPayload(following: false, followedBy: false, mutual: false),
      );

      expect(followedByTrue.isFollowedBy, isTrue);
      expect(followedByFalse.isFollowedBy, isFalse);
    });

    test('mutual true/false maps to isMutual', () {
      final mutualTrue = FollowStatusApiResponse.fromJson(
        statusPayload(following: true, followedBy: true, mutual: true),
      );
      final mutualFalse = FollowStatusApiResponse.fromJson(
        statusPayload(following: true, followedBy: false, mutual: false),
      );

      expect(mutualTrue.isMutual, isTrue);
      expect(mutualFalse.isMutual, isFalse);
    });

    test('three fields are not swapped with each other', () {
      final dto = FollowStatusApiResponse.fromJson(
        statusPayload(following: true, followedBy: false, mutual: false),
      );

      expect(dto.isFollowing, isTrue);
      expect(dto.isFollowedBy, isFalse);
      expect(dto.isMutual, isFalse);

      final inverse = FollowStatusApiResponse.fromJson(
        statusPayload(following: false, followedBy: true, mutual: false),
      );

      expect(inverse.isFollowing, isFalse);
      expect(inverse.isFollowedBy, isTrue);
      expect(inverse.isMutual, isFalse);
    });

    test(
      'repository consumption path returns backend true, not default false',
      () {
        // FollowRepositoryApi.checkFollowStatus folds the DTO by returning
        // response.isFollowing — the same field a fixed DTO populates from
        // the backend `following` key.
        final resultIsFollowing = FollowStatusApiResponse.fromJson(
          statusPayload(following: true, followedBy: true, mutual: true),
        ).isFollowing;

        expect(resultIsFollowing, isTrue);
      },
    );

    test('legacy is_following keys are ignored (no alias fallback)', () {
      final legacyOnly = FollowStatusApiResponse.fromJson({
        'is_following': true,
        'is_followed_by': true,
        'is_mutual': true,
      });

      expect(legacyOnly.isFollowing, isFalse);
      expect(legacyOnly.isFollowedBy, isFalse);
      expect(legacyOnly.isMutual, isFalse);
    });
  });
}
