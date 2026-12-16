// Post Repository Interface
// Domain layer - pure Dart, bebas dari implementation details

import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';

/// Interface repository untuk post management.
///
/// Mengikuti Clean Architecture - interface di domain,
/// implementation di data layer.
abstract class PostRepository {
  // ==========================================================================
  // CRUD Operations
  // ==========================================================================

  /// Create new post
  ///
  /// Returns [Post] jika berhasil, atau error message jika gagal
  /// CLEANUP V1: Removed shippingCity/shippingProvince - use location.city/province instead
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

    /// Stable idempotency key for this creation intent — reused verbatim on
    /// every retry. Required by the backend create contract.
    String? idempotencyKey,
  });

  /// Get post by ID
  Future<Result<Post>> getPostById(String postId);

  /// Get the full independent Tag People list for one Post.
  Future<Result<List<TaggedUser>>> getPostTaggedUsers(String postId);

  /// Get posts by author — first page only (no offset, use getPostsByAuthorPaged for pagination)
  Future<Result<List<Post>>> getPostsByAuthor(String authorId, {int? limit});

  /// Get posts by author with cursor pagination (C3B — profile feed tab).
  ///
  /// Returns a [PostAuthorPage] envelope carrying the item list,
  /// an opaque [PostAuthorPage.nextCursor] for the next page, and
  /// [PostAuthorPage.hasMore]. Pass [nextCursor] verbatim as [cursor]
  /// on subsequent calls; omit [cursor] on the initial fetch.
  Future<Result<PostAuthorPage>> getPostsByAuthorPaged(
    String authorId, {
    int limit = 20,
    String? cursor,
  });

  /// Get all published posts with filters
  Future<Result<List<Post>>> getPosts({
    int? limit,
    int? offset,
    String? location,
    PostStatus? status,
  });

  /// Update post
  Future<Result<Post>> updatePost(String postId, Post post);

  /// Delete post (moves it to the owner's Trash)
  Future<Result<void>> deletePost(String postId);

  // ==========================================================================
  // Owner Trash (Post deleted by the authenticated user)
  // ==========================================================================

  /// Get the authenticated user's Trash with cursor pagination.
  ///
  /// The backend scopes the list to the token identity; no user id is sent.
  Future<Result<PostTrashPage>> getTrashPosts({int limit = 20, String? cursor});

  /// Restore one owner-deleted Post within the 30-day retention window.
  Future<Result<void>> restorePost(String postId);

  /// Permanently delete one Post from the authenticated user's Trash.
  Future<Result<void>> deletePostPermanently(String postId);

  // ==========================================================================
  // Discovery & Search
  // ==========================================================================

  // FEED OWNERSHIP LOCK (BATCH C2):
  // PostRepository does NOT provide a "feed" method for social timeline.
  // For social timeline (followed users), use Home/Feed domain instead.
  // This repository handles post-centric operations only.

  /// Get trending posts (most engagement)
  Future<Result<PostPage>> getTrendingPosts({int limit = 20, String? cursor});

  /// Get posts by location
  Future<Result<List<Post>>> getPostsByLocation({
    required String location,
    int? limit,
  });

  // ==========================================================================
  // Engagement
  // ==========================================================================

  // Note: View tracking is handled by backend automatically via GET /post/posts/:id
  // No explicit incrementViewCount needed
}

// ============================================================================
// DTOs untuk request/response kompleks
// ============================================================================

// PostSearchResult removed: post-domain search is served by the
// unified Search feature (features/search).

/// Cursor-paginated result for profile post forSale.
///
/// Returned by [PostRepository.getPostsByAuthorPaged].
/// [nextCursor] is opaque; pass verbatim as [cursor] on the next call.
/// [nextCursor] is null on the terminal page.
class PostPage {
  final List<Post> items;
  final String? nextCursor;
  final bool hasMore;
  const PostPage({required this.items, this.nextCursor, required this.hasMore});
}

class PostAuthorPage {
  final List<Post> items;
  final String? nextCursor;
  final bool hasMore;

  const PostAuthorPage({
    required this.items,
    this.nextCursor,
    required this.hasMore,
  });
}

/// One entry in the authenticated user's Trash.
///
/// [deletedAt] and [expiresAt] are retention facts from the backend; the
/// expiry is derived from `deleted_at + 30 days`, never a separate deadline.
class TrashPost {
  final Post post;
  final DateTime? deletedAt;
  final DateTime? expiresAt;

  const TrashPost({required this.post, this.deletedAt, this.expiresAt});
}

/// Cursor-paginated Trash result.
class PostTrashPage {
  final List<TrashPost> items;
  final String? nextCursor;
  final bool hasMore;

  const PostTrashPage({
    required this.items,
    this.nextCursor,
    required this.hasMore,
  });
}

// FeedResult removed (BATCH C2):
// Post domain does not provide "feed" functionality.
// For social timeline, use Home/Feed domain (/api/v1/feed).
// For post forSale, use specific methods: getPosts(), getPostsByAuthor(), etc.
