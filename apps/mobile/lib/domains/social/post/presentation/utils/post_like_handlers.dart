/// Post Like Handlers
///
/// THE canonical like mutation for a Post row, shared by every surface that
/// renders post engagement (home feed card, post detail, profile). The Post
/// projection owns the viewer's initial Like state; this handler owns only the
/// mutation and returns the server-confirmed state to the calling widget.
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/presentation/providers/like_notifier.dart';

/// Handlers for post like actions.
///
/// Returns the server-confirmed `liked` value on success, or `null` when the
/// mutation failed (the caller restores its projection-derived state).
class PostLikeHandlers {
  final WidgetRef ref;
  final BuildContext context;
  final String targetId;

  PostLikeHandlers({
    required this.ref,
    required this.context,
    required this.targetId,
  });

  /// Handle like post (post or request).
  ///
  /// D2 HARD GATE (design scope v2): no client-side email-verification
  /// preflight — every authenticated user is already verified. The backend
  /// stays authoritative; its EMAIL_VERIFICATION_REQUIRED rejection still
  /// surfaces the canonical gate below (defense-in-depth handler).
  Future<bool?> handleLike(String currentUserId) async {
    final notifier = ref.read(likeNotifierProvider.notifier);
    final result = await notifier.toggleLike(
      targetId: targetId,
      targetType: LikeTargetType.post,
      userId: currentUserId,
    );

    if (result.isSuccess) {
      return result.data;
    }

    if (!context.mounted) return null;
    if (result.errorCode == 'EMAIL_VERIFICATION_REQUIRED') {
      AppSnackBar.showError(context, context.l10n.postLikeEmailVerify);
      return null;
    }
    AppSnackBar.showError(context, context.l10n.postLikeFailed);
    return null;
  }
}
