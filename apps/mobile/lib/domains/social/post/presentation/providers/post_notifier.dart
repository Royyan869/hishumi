// Post Notifier
// Application layer - Riverpod Notifier menggantikan UseCase classes

import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'post_state.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/post/data/post_providers.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/domain/repositories/post_repository.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';

// Re-export providers from data layer to avoid duplication
// These are now defined in post_providers.dart without sl<>
export 'post_providers.dart';

part 'post_notifier.g.dart';

// ============================================================================
// Post Detail Notifier
// ============================================================================

/// Notifier untuk single post operations
@riverpod
class PostDetail extends _$PostDetail {
  /// Monotonic fetch generation: only the latest fetchPost response may
  /// touch state, so a stale (slower) refresh can never overwrite newer
  /// content. No timers, no retry loops — one counter, pure ordering.
  int _fetchSeq = 0;

  @override
  PostDetailState build() {
    return const PostDetailState.initial();
  }

  /// Get post by ID — the SINGLE Post Detail read authority.
  ///
  /// Non-destructive refresh: an initial or cross-post load emits `loading()`
  /// (full-page spinner is correct when there is no content to keep), but a
  /// refresh for the already-loaded post keeps that post visible and
  /// reconciles the new projection in place. Realtime engagement echoes,
  /// pull-to-refresh and the comment-delete count convergence all funnel
  /// through here, so none of them can blank the detail page anymore.
  ///
  /// Failure keeps the last loaded post when one exists and returns the
  /// error so the CALLER surfaces it (snackbar); only a content-less load
  /// falls back to `error`. This never fails silently: every failure is
  /// either visible as the error state or returned to the caller.
  Future<Result<Post>> fetchPost(String postId) async {
    final seq = ++_fetchSeq;
    final previous = state;
    final keep =
        previous is PostDetailLoaded && previous.post.id == postId
            ? previous.post
            : null;
    if (keep == null) {
      state = const PostDetailState.loading();
    }
    final repo = ref.read(postRepositoryProvider);

    final result = await repo.getPostById(postId);

    // A newer fetchPost started while this one was in flight: this response
    // is stale and must not overwrite newer state.
    if (seq != _fetchSeq) return result;

    return result.fold((error) {
      if (keep != null) return Result<Post>.error(error);
      state = PostDetailState.error(error);
      return Result<Post>.error(error);
    }, (post) {
      state = PostDetailState.loaded(post);
      return Result<Post>.success(post);
    });
  }

  /// Reset state
  void reset() {
    state = const PostDetailState.initial();
  }
}

// ============================================================================
// Post List Notifier
// ============================================================================

/// Notifier untuk post list operations
@riverpod
class PostList extends _$PostList {
  @override
  PostListState build() {
    return const PostListState.initial();
  }

  /// Get posts with filters
  Future<void> fetchPosts({
    int? limit,
    int? offset,
    String? location,
    PostStatus? status,
  }) async {
    state = const PostListState.loading();
    final repo = ref.read(postRepositoryProvider);

    final result = await repo.getPosts(
      limit: limit,
      offset: offset,
      location: location,
      status: status,
    );

    result.fold((error) => state = PostListState.error(error), (posts) {
      state = PostListState.loaded(
        posts,
        total: posts.length,
        hasMore: limit != null && posts.length >= limit,
      );
    });
  }

  /// Get posts by author — first page only.
  /// Canonical pagination path is [PostRepository.getPostsByAuthorPaged]
  /// (cursor-based, C3B); this method no longer takes an offset.
  Future<void> fetchByAuthor(String authorId, {int? limit}) async {
    state = const PostListState.loading();
    final repo = ref.read(postRepositoryProvider);

    final result = await repo.getPostsByAuthor(authorId, limit: limit);

    result.fold((error) => state = PostListState.error(error), (posts) {
      state = PostListState.loaded(
        posts,
        total: posts.length,
        hasMore: limit != null && posts.length >= limit,
      );
    });
  }

  /// Get trending posts
  Future<void> fetchTrending({int limit = 20, String? cursor}) async {
    state = const PostListState.loading();
    final repo = ref.read(postRepositoryProvider);
    final result = await repo.getTrendingPosts(limit: limit, cursor: cursor);
    result.fold((error) => state = PostListState.error(error), (page) {
      state = PostListState.loaded(
        page.items,
        total: page.items.length,
        hasMore: page.hasMore,
      );
    });
  }

  /// Get posts by location
  Future<void> fetchByLocation(String location, {int? limit}) async {
    state = const PostListState.loading();
    final repo = ref.read(postRepositoryProvider);

    final result = await repo.getPostsByLocation(
      location: location,
      limit: limit,
    );

    result.fold((error) => state = PostListState.error(error), (posts) {
      state = PostListState.loaded(posts, total: posts.length, hasMore: false);
    });
  }

  /// Reset state
  void reset() {
    state = const PostListState.initial();
  }
}

// ============================================================================
// Post Actions Notifier
// ============================================================================

/// Notifier untuk post actions (create, update, delete)
@riverpod
class PostActions extends _$PostActions {
  @override
  PostFormState build() {
    return const PostFormState.initial();
  }

  /// Create new post
  Future<Result<Post>> createPost({
    required String authorId,
    String? authorUsername,
    String? authorAvatarUrl,
    required String post,
    List<MediaEntity> media = const [],
    List<String> tags = const [],
    List<MentionOccurrence> mentions = const [],
    List<String> taggedUserIds = const [],
    PostSettings settings = const PostSettings(),
    PostLocationInfo? location,
  }) async {
    state = const PostFormState.creating();
    final repo = ref.read(postRepositoryProvider);

    final result = await repo.createPost(
      authorId: authorId,
      authorUsername: authorUsername,
      authorAvatarUrl: authorAvatarUrl,
      post: post,
      media: media,
      tags: tags,
      mentions: mentions,
      taggedUserIds: taggedUserIds,
      settings: settings,
      location: location,
    );

    result.fold(
      (error) => state = PostFormState.error(error),
      (data) => state = PostFormState.success(data),
    );

    return result;
  }

  /// Update post
  Future<Result<Post>> updatePost(String postId, Post post) async {
    state = const PostFormState.updating();
    final repo = ref.read(postRepositoryProvider);

    final result = await repo.updatePost(postId, post);

    result.fold(
      (error) => state = PostFormState.error(error),
      (data) => state = PostFormState.success(data),
    );

    return result;
  }

  /// Delete post
  Future<Result<void>> deletePost(String postId) async {
    final repo = ref.read(postRepositoryProvider);
    return await repo.deletePost(postId);
  }

  // Note: View tracking is handled by backend automatically via GET /post/posts/:id
  // No explicit incrementViewCount needed

  /// Reset state
  void reset() {
    state = const PostFormState.initial();
  }
}

// ============================================================================
// Feed Notifier REMOVED (BATCH C2)
// ============================================================================
// Post domain no longer provides Feed notifier.
// For social timeline feed, use Home/Feed domain's feedProvider from:
// apps/mobile/lib/features/home/presentation/providers/feed/feed_notifier.dart

// SearchNotifier removed: post-domain search is served by the unified
// Search feature (features/search) through SearchRepositoryImpl.searchAll.
// The orphan pipeline (Search notifier, SearchState Freezed union,
// PostSearchResult, searchPosts) had no screen consumers.
