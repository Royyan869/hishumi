import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';

/// Repository interface for Like operations
abstract class LikeRepository {
  /// Toggle like for a target (like/unlike)
  Future<Result<bool>> toggleLike({
    required String targetId,
    required LikeTargetType targetType,
    required String userId,
  });

  /// Toggle a comment like, returning the authoritative post-mutation state.
  ///
  /// Used by the comment optimistic flow so the override settles to exactly
  /// what the server persisted (`liked` + `count`) without a follow-up
  /// stats fetch. The legacy [toggleLike] path is untouched.
  ///
  /// Default implementation rejects — concrete repositories override this.
  /// (Keeps the interface backward compatible for existing fakes that only
  /// exercise the legacy path.)
  Future<Result<LikeToggleOutcome>> toggleCommentLike({
    required String targetId,
    required LikeTargetType targetType,
    required String userId,
  }) {
    return Future.value(Result.error('toggleCommentLike not implemented'));
  }
}
