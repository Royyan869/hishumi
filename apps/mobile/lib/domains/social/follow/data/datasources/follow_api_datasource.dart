import 'package:hishumi/core/api/base_api_repository.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/follow/data/dto/follow_api_models.dart';

/// API Datasource for Follow operations
///
/// Provides HTTP operations for:
/// - Follow/Unfollow users
/// - Query followers and following
/// - Get follow statistics and status
class FollowApiDatasource extends BaseApiRepository {
  static const String _basePath = '';

  FollowApiDatasource(super.apiClient, {super.logger});

  // ===========================================
  // FOLLOW OPERATIONS
  // ===========================================

  /// Follow a user
  ///
  /// Endpoint: POST /api/v1/users/{userId}/follow
  Future<Result<void>> followUser(String userId) async {
    logger?.info('Following user: $userId');

    return executeVoidRequest(
      () => apiClient.post('$_basePath/users/$userId/follow'),
    );
  }

  /// Unfollow a user
  ///
  /// Endpoint: DELETE /api/v1/users/{userId}/follow
  Future<Result<void>> unfollowUser(String userId) async {
    logger?.info('Unfollowing user: $userId');

    return executeVoidRequest(
      () => apiClient.delete('$_basePath/users/$userId/follow'),
    );
  }

  /// Get user's followers
  ///
  /// Endpoint: GET /api/v1/users/{userId}/followers
  /// Returns lifecycle-aware UserCard list plus an opaque next_cursor.
  /// [cursor] must be the verbatim next_cursor from a previous page —
  /// never constructed or parsed by the client.
  Future<Result<FollowListResponseDto>> getFollowers(
    String userId, {
    int limit = 20,
    String? cursor,
  }) async {
    logger?.info('Getting followers for user: $userId');

    return executeRequest(
      () => apiClient.get(
        '$_basePath/users/$userId/followers',
        queryParameters: {
          'limit': limit,
          ...?(cursor == null ? null : {'cursor': cursor}),
        },
      ),
      parser: (data) =>
          FollowListResponseDto.fromFollowersJson(data as Map<String, dynamic>),
    );
  }

  /// Get users that a user is following
  ///
  /// Endpoint: GET /api/v1/users/{userId}/following
  /// Returns lifecycle-aware UserCard list plus an opaque next_cursor.
  /// Same opaque-cursor contract as [getFollowers].
  Future<Result<FollowListResponseDto>> getFollowing(
    String userId, {
    int limit = 20,
    String? cursor,
  }) async {
    logger?.info('Getting following for user: $userId');

    return executeRequest(
      () => apiClient.get(
        '$_basePath/users/$userId/following',
        queryParameters: {
          'limit': limit,
          ...?(cursor == null ? null : {'cursor': cursor}),
        },
      ),
      parser: (data) =>
          FollowListResponseDto.fromFollowingJson(data as Map<String, dynamic>),
    );
  }

  /// Get follow statistics for a user.
  ///
  /// Canonical source: the public profile endpoint returns live counts
  /// derived from user_follows, so this method simply projects the count
  /// fields out of that response.
  Future<Result<FollowStatsApiResponse>> getFollowStats(String userId) async {
    logger?.info('Getting follow stats for user: $userId');

    return executeRequest(
      () => apiClient.get('$_basePath/users/$userId'),
      parser: (data) {
        final json = data as Map<String, dynamic>;
        return FollowStatsApiResponse(
          userId: json['id'] as String? ?? userId,
          followersCount: (json['followers_count'] as num?)?.toInt() ?? 0,
          followingCount: (json['following_count'] as num?)?.toInt() ?? 0,
        );
      },
    );
  }

  /// Check follow status between current user and target user
  ///
  /// Endpoint: GET /api/v1/follows/status/{userId}
  Future<Result<FollowStatusApiResponse>> getFollowStatus(String userId) async {
    logger?.info('Checking follow status with user: $userId');

    return executeRequest(
      () => apiClient.get('$_basePath/follows/status/$userId'),
      parser: (data) =>
          FollowStatusApiResponse.fromJson(data as Map<String, dynamic>),
    );
  }

  // ===========================================
  // USER SEARCH
  // ===========================================

  /// Search users by username.
  ///
  /// Endpoint: GET /api/v1/search/users?q=&limit=&offset=
  /// Auth: required (v1 group has AuthMiddleware).
  /// Backend filters: account_status='active', deleted_at IS NULL,
  /// and blocked users are excluded using caller's viewerID.
  Future<Result<UserSearchResponseDto>> searchUsers(
    String query, {
    int limit = 20,
    int offset = 0,
  }) async {
    logger?.info('Searching users: $query');

    return executeRequest(
      () => apiClient.get(
        '$_basePath/search/users',
        queryParameters: {'q': query, 'limit': limit, 'offset': offset},
      ),
      parser: (data) =>
          UserSearchResponseDto.fromJson(data as Map<String, dynamic>),
    );
  }
}
