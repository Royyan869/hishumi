/// Comment Like Handlers
///
/// Optimistic UX with embedded-engagement base: 0ms local update, then the
/// backend toggle response (`{liked, count}`) reconciles the override.
/// No per-row stats subscription — display reads embedded engagement first,
/// this store second.
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_like_override_provider.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/presentation/providers/like_notifier.dart';

/// Handlers for comment like actions
class CommentLikeHandlers {
  final WidgetRef ref;
  final BuildContext context;
  final Comment comment;

  CommentLikeHandlers({
    required this.ref,
    required this.context,
    required this.comment,
  });

  /// Handle like comment.
  ///
  /// 1. Read the embedded base (override ?? engagement ?? {false, 0}).
  /// 2. Stage the optimistic flip (ignored when one is already in flight
  ///    for this id — no duplicate dispatches, no double count).
  /// 3. Run the toggle; reconcile from the authoritative `{liked, count}`.
  /// 4. On failure clear the override (rollback to embedded) + snackbar.
  Future<void> handleLike(String currentUserId) async {
    if (currentUserId.isEmpty) return;

    final overrides = ref.read(commentLikeOverrideProvider.notifier);
    final stored = ref.read(commentLikeOverrideProvider)[comment.id];
    final baseLiked = stored?.liked ?? comment.engagement?.isLiked ?? false;
    final baseCount = stored?.count ?? comment.engagement?.likeCount ?? 0;

    final accepted = overrides.setOptimistic(
      commentId: comment.id,
      baseLiked: baseLiked,
      baseCount: baseCount,
    );
    if (!accepted) return;

    final repository = ref.read(likeRepositoryProvider);
    final result = await repository.toggleCommentLike(
      targetId: comment.id,
      targetType: LikeTargetType.comment,
      userId: currentUserId,
    );

    if (result.isSuccess) {
      final outcome = result.data!;
      overrides.setAuthoritative(
        commentId: comment.id,
        liked: outcome.liked,
        count: outcome.count,
      );
      return;
    }

    // Rollback: drop the optimistic override so embedded server data shows.
    overrides.clear(comment.id);
    if (context.mounted) {
      AppSnackBar.showError(context, context.l10n.commentLikeFailed);
    }
  }
}
