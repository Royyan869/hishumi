import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/follow/domain/entities/follow_entity.dart';

abstract interface class IFollowRepository {
  Future<Result<bool>> followUser({
    required String followerId,
    required String followingId,
  });

  Future<Result<bool>> unfollowUser({
    required String followerId,
    required String followingId,
  });

  /// Fetch one page of followers. [cursor] must be the opaque next_cursor
  /// from a previous page (null for the first page) — never constructed
  /// or parsed by the client.
  Future<Result<FollowListPage>> getFollowers({
    required String userId,
    int limit = 20,
    String? cursor,
  });

  /// Fetch one page of following. Same opaque-cursor contract as
  /// [getFollowers].
  Future<Result<FollowListPage>> getFollowing({
    required String userId,
    int limit = 20,
    String? cursor,
  });

  /// Append the next page of the active followers list session for [userId]
  /// to the list emitted by [watchFollowers]. No-op when no session is
  /// active, a load is already in flight, or the last page was reached.
  Future<Result<void>> loadMoreFollowers(String userId);

  /// Append the next page of the active following list session for [userId]
  /// to the list emitted by [watchFollowing]. Same guards as
  /// [loadMoreFollowers].
  Future<Result<void>> loadMoreFollowing(String userId);

  /// Whether a further followers page exists for the active session.
  bool hasMoreFollowers(String userId);

  /// Whether a further following page exists for the active session.
  bool hasMoreFollowing(String userId);

  Future<Result<FollowStats>> getFollowStats({
    required String userId,
    String? currentUserId,
  });

  Future<Result<List<FollowableUser>>> searchUsers({
    required String query,
    String? currentUserId,
    UserType? filterByType,
    int limit = 20,
  });

  Future<Result<bool>> checkFollowStatus({
    required String followerId,
    required String followingId,
  });

  Stream<List<FollowableUser>> watchFollowers(String userId);

  Stream<List<FollowableUser>> watchFollowing(String userId);

  Stream<FollowStats> watchFollowStats(String userId);
}
