import 'dart:async';

import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/follow/domain/entities/follow_entity.dart';
import 'package:hishumi/domains/social/follow/domain/repositories/i_follow_repository.dart';
import 'package:hishumi/domains/social/follow/data/datasources/follow_api_datasource.dart';
import 'package:hishumi/domains/social/follow/data/mappers/follow_api_mapper.dart';

/// Pagination session for one active followers/following list stream.
///
/// The stream remains the single list authority: each (re)subscription
/// resets the session to page one. [loadMore] appends the next opaque-cursor
/// page onto the emitted list; a refresh re-subscription replaces only the
/// first page and keeps previously loaded extras, deduped by user id so an
/// item never appears twice.
class _FollowListSession {
  List<FollowableUser> pageOne = const [];
  List<FollowableUser> extras = const [];
  String? cursor;
  bool hasMore = false;
  bool loadingMore = false;

  /// Monotonic sequence for the session: a load-more result whose sequence
  /// no longer matches was superseded (refresh/resubscribe) and must be
  /// dropped, never merged into the fresh session state.
  int loadSeq = 0;

  /// Whether page one has been fetched at least once for this session.
  /// Only the initial fetch starts a fresh cursor chain; later refresh
  /// re-subscriptions replace page one while keeping the load-more chain
  /// intact.
  bool initialized = false;

  List<FollowableUser> get merged {
    final seen = <String>{for (final u in pageOne) u.id};
    final keptExtras = [
      for (final u in extras)
        if (seen.add(u.id)) u,
    ];
    return [...pageOne, ...keptExtras];
  }
}

/// API-based implementation of IFollowRepository
///
/// Handles Follow operations through the Go backend API.
/// Streams are ONE-SHOT snapshots: the app-root RealtimeCoordinator invalidates
/// them on `user.graph.changed`, which re-subscribes and performs one canonical
/// REST read. There is no polling timer.
class FollowRepositoryApi implements IFollowRepository {
  final FollowApiDatasource _datasource;
  final ILoggerService? _logger;

  final Map<String, StreamController> _activeStreamControllers = {};

  // Pagination sessions keyed by bare userId (followers / following).
  final Map<String, _FollowListSession> _followerSessions = {};
  final Map<String, _FollowListSession> _followingSessions = {};

  static const int _pageSize = 20;

  FollowRepositoryApi(this._datasource, {ILoggerService? logger})
    : _logger = logger;

  // ===========================================
  // FOLLOW OPERATIONS
  // ===========================================

  @override
  Future<Result<bool>> followUser({
    required String followerId,
    required String followingId,
  }) async {
    _logger?.info('Following user: $followingId');

    final result = await _datasource.followUser(followingId);

    return result.fold(
      (error) => Result.error(error),
      (response) => Result.success(true),
    );
  }

  @override
  Future<Result<bool>> unfollowUser({
    required String followerId,
    required String followingId,
  }) async {
    _logger?.info('Unfollowing user: $followingId');

    final result = await _datasource.unfollowUser(followingId);

    return result.fold(
      (error) => Result.error(error),
      (response) => Result.success(true),
    );
  }

  @override
  Future<Result<FollowListPage>> getFollowers({
    required String userId,
    int limit = _pageSize,
    String? cursor,
  }) async {
    _logger?.info('Getting followers for user: $userId');

    final result = await _datasource.getFollowers(
      userId,
      limit: limit,
      cursor: cursor,
    );

    return result.fold(
      (error) => Result.error(error),
      (response) => Result.success(
        FollowListPage(
          items: FollowApiMapper.fromFollowListCards(response.items),
          nextCursor: response.nextCursor,
        ),
      ),
    );
  }

  @override
  Future<Result<FollowListPage>> getFollowing({
    required String userId,
    int limit = _pageSize,
    String? cursor,
  }) async {
    _logger?.info('Getting following for user: $userId');

    final result = await _datasource.getFollowing(
      userId,
      limit: limit,
      cursor: cursor,
    );

    return result.fold(
      (error) => Result.error(error),
      (response) => Result.success(
        FollowListPage(
          items: FollowApiMapper.fromFollowListCards(response.items),
          nextCursor: response.nextCursor,
        ),
      ),
    );
  }

  @override
  Future<Result<void>> loadMoreFollowers(String userId) {
    return _loadMore(
      userId: userId,
      sessions: _followerSessions,
      controllerKey: 'followers_$userId',
      fetch: (cursor) => getFollowers(userId: userId, cursor: cursor),
    );
  }

  @override
  Future<Result<void>> loadMoreFollowing(String userId) {
    return _loadMore(
      userId: userId,
      sessions: _followingSessions,
      controllerKey: 'following_$userId',
      fetch: (cursor) => getFollowing(userId: userId, cursor: cursor),
    );
  }

  @override
  bool hasMoreFollowers(String userId) =>
      _followerSessions[userId]?.hasMore ?? false;

  @override
  bool hasMoreFollowing(String userId) =>
      _followingSessions[userId]?.hasMore ?? false;

  /// Shared load-more engine for both relationship directions.
  ///
  /// Guards: no active session, already loading, or no further page →
  /// success no-op. A stale result (session replaced or superseded by a
  /// newer load) is dropped without touching state or emitting.
  Future<Result<void>> _loadMore({
    required String userId,
    required Map<String, _FollowListSession> sessions,
    required String controllerKey,
    required Future<Result<FollowListPage>> Function(String? cursor) fetch,
  }) async {
    final session = sessions[userId];
    if (session == null || !session.hasMore || session.loadingMore) {
      return Result.success(null);
    }

    session.loadingMore = true;
    final seq = ++session.loadSeq;
    final cursor = session.cursor;

    final result = await fetch(cursor);

    // Session was reset (refresh/resubscribe) or superseded while the
    // request was in flight — this response belongs to a dead chain.
    if (!identical(sessions[userId], session) || session.loadSeq != seq) {
      return Result.success(null);
    }
    session.loadingMore = false;

    return result.fold((error) => Result.error(error), (page) {
      session.extras = [...session.extras, ...page.items];
      session.cursor = page.nextCursor;
      session.hasMore = page.nextCursor != null;
      _emitIfOpen(controllerKey, session.merged);
      return Result.success(null);
    });
  }

  @override
  Future<Result<FollowStats>> getFollowStats({
    required String userId,
    String? currentUserId,
  }) async {
    _logger?.info('Getting follow stats for user: $userId');

    final result = await _datasource.getFollowStats(userId);

    return result.fold(
      (error) => Result.error(error),
      (response) => Result.success(
        FollowStats(
          userId: response.userId,
          followersCount: response.followersCount,
          followingCount: response.followingCount,
          mutualFollowsCount: 0,
          topFollowers: const [],
          suggestedUsers: const [],
          lastUpdated: DateTime.now(),
        ),
      ),
    );
  }

  @override
  Future<Result<bool>> checkFollowStatus({
    required String followerId,
    required String followingId,
  }) async {
    _logger?.info('Checking follow status: $followerId -> $followingId');

    final result = await _datasource.getFollowStatus(followingId);

    return result.fold(
      (error) => Result.error(error),
      (response) => Result.success(response.isFollowing),
    );
  }

  @override
  Future<Result<List<FollowableUser>>> searchUsers({
    required String query,
    String? currentUserId,
    UserType? filterByType,
    int limit = 20,
  }) async {
    _logger?.info('Searching users: $query');

    // filterByType is not supported by the backend search/users endpoint.
    // Backend matches by username only and returns all active, non-deleted users.
    final result = await _datasource.searchUsers(query, limit: limit);

    return result.fold(
      (error) => Result.error(error),
      (response) => Result.success(
        FollowApiMapper.fromUserSearchPreviews(response.users),
      ),
    );
  }

  // ===========================================
  // REAL-TIME STREAMS (INVALIDATION-DRIVEN)
  // ===========================================

  @override
  Stream<List<FollowableUser>> watchFollowers(String userId) {
    final key = 'followers_$userId';
    _cleanupExistingStream(key);
    final session = _FollowListSession();
    _followerSessions[userId] = session;

    final controller = StreamController<List<FollowableUser>>.broadcast(
      onCancel: () => _cleanupStream(key),
    );
    _activeStreamControllers[key] = controller;

    // Initial fetch (page one; resets any prior load-more chain).
    _fetchAndEmitFollowers(userId, session, controller);

    return controller.stream;
  }

  @override
  Stream<List<FollowableUser>> watchFollowing(String userId) {
    final key = 'following_$userId';
    _cleanupExistingStream(key);
    final session = _FollowListSession();
    _followingSessions[userId] = session;

    final controller = StreamController<List<FollowableUser>>.broadcast(
      onCancel: () => _cleanupStream(key),
    );
    _activeStreamControllers[key] = controller;

    // Initial fetch (page one; resets any prior load-more chain).
    _fetchAndEmitFollowing(userId, session, controller);

    return controller.stream;
  }

  @override
  Stream<FollowStats> watchFollowStats(String userId) {
    final key = 'followStats_$userId';
    _cleanupExistingStream(key);

    final controller = StreamController<FollowStats>.broadcast(
      onCancel: () => _cleanupStream(key),
    );
    _activeStreamControllers[key] = controller;

    // Initial fetch
    _fetchAndEmitFollowStats(userId, controller);

    return controller.stream;
  }

  // ===========================================
  // STREAM HELPERS
  // ===========================================

  /// Fetch page one for the followers session and emit the merged list.
  ///
  /// Initial fetch (session not yet initialized) starts the cursor chain.
  /// A refresh re-subscription replaces only the head page — previously
  /// loaded extras and the load-more cursor stay intact so a deep scroll is
  /// not collapsed on refresh. Stale responses (session replaced mid-flight)
  /// are dropped.
  void _fetchAndEmitFollowers(
    String userId,
    _FollowListSession session,
    StreamController<List<FollowableUser>> controller,
  ) async {
    if (controller.isClosed) return;

    final result = await getFollowers(userId: userId);
    if (!identical(_followerSessions[userId], session)) return;
    result.fold(
      (error) => _logger?.warning('Failed to fetch followers: $error'),
      (page) {
        session.pageOne = page.items;
        if (!session.initialized) {
          session.initialized = true;
          session.cursor = page.nextCursor;
          session.hasMore = page.nextCursor != null;
        }
        if (!controller.isClosed) {
          controller.add(session.merged);
        }
      },
    );
  }

  void _fetchAndEmitFollowing(
    String userId,
    _FollowListSession session,
    StreamController<List<FollowableUser>> controller,
  ) async {
    if (controller.isClosed) return;

    final result = await getFollowing(userId: userId);
    if (!identical(_followingSessions[userId], session)) return;
    result.fold(
      (error) => _logger?.warning('Failed to fetch following: $error'),
      (page) {
        session.pageOne = page.items;
        if (!session.initialized) {
          session.initialized = true;
          session.cursor = page.nextCursor;
          session.hasMore = page.nextCursor != null;
        }
        if (!controller.isClosed) {
          controller.add(session.merged);
        }
      },
    );
  }

  void _fetchAndEmitFollowStats(
    String userId,
    StreamController<FollowStats> controller,
  ) async {
    if (controller.isClosed) return;

    final result = await getFollowStats(userId: userId);
    result.fold(
      (error) => _logger?.warning('Failed to fetch follow stats: $error'),
      (stats) {
        if (!controller.isClosed) {
          controller.add(stats);
        }
      },
    );
  }

  void _emitIfOpen(String controllerKey, List<FollowableUser> items) {
    final controller = _activeStreamControllers[controllerKey];
    if (controller != null && !controller.isClosed) {
      controller.add(items);
    }
  }

  void _cleanupStream(String key) {
    _activeStreamControllers.remove(key);
  }

  void _cleanupExistingStream(String key) {
    _activeStreamControllers[key]?.close();
    _activeStreamControllers.remove(key);
  }

  /// Cleanup all active streams.
  void dispose() {
    for (final controller in _activeStreamControllers.values) {
      controller.close();
    }
    _activeStreamControllers.clear();

    _followerSessions.clear();
    _followingSessions.clear();
  }
}
