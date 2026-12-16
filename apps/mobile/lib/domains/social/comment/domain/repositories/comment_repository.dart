import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';

/// Comment Repository Interface
///
/// Pure domain interface - no implementation details exposed.
/// Comment is social interaction, NOT commerce.
abstract class CommentRepository {
  /// Get comments for a specific target with cursor-based pagination.
  ///
  /// C-CURSOR: consumes GET /posts/:id/comments (created_at ASC). Pass the
  /// [cursor] returned by the previous page; null starts at the first page.
  /// The backend list has no `total` — exhaustion is signalled by a null
  /// nextCursor on the returned [CommentPage].
  Future<Result<CommentPage>> getComments({
    required String targetId,
    required CommentTargetType targetType,
    String? cursor,
    int limit = 20,
  });

  /// Create a new comment.
  ///
  /// C-IPC: [idempotencyKey] identifies one logical creation attempt and is
  /// reused verbatim by the pending-row retry path; it is never regenerated
  /// for a retry of the same attempt.
  Future<Result<Comment>> createComment({
    required String targetId,
    required CommentTargetType targetType,
    required String content,
    required String idempotencyKey,
    String? parentId,
    List<String> mediaUrls = const [],
    List<MentionOccurrence> mentions = const [],
  });

  /// Create a commerce reference comment.
  ///
  /// CONTRACT: This creates a seller response attached to exactly one
  /// commerce resource identity. The backend enforces ownership and
  /// market authority.
  ///
  /// One tap = one row: [mediaUrls] ride on the same commerce-reference
  /// row (persisted atomically), never as a second comment.
  Future<Result<Comment>> createCommerceReferenceComment({
    required String postId,
    required String resourceType,
    required String resourceId,
    required String idempotencyKey,
    String? body,
    List<String> mediaUrls = const [],
    List<MentionOccurrence> mentions = const [],
  });

  /// Delete a comment (soft delete)
  Future<Result<bool>> deleteComment(String commentId);

  /// Update a comment body (author only).
  ///
  /// [mentions] is the full occurrence set for the edited body and is always
  /// sent (including an empty list when all mentions were removed).
  Future<Result<Comment>> updateComment({
    required String commentId,
    required String body,
    List<MentionOccurrence> mentions = const [],
  });

  /// Validate comment content (anti-circumvention, length check)
  Future<Result<bool>> validatePost(String content);
}
