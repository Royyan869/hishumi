import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_notifier.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_notifier.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_state.dart';

/// Canonical realtime convergence for `post.engagement.changed`.
///
/// Only the OPEN post detail and the OPEN comment thread are re-read. Feed rows
/// are not targeted (the event is delivered to the post owner/actor only) and
/// refresh on open/pull; there is no viewer enumeration and no polling.
///
/// The detail re-read is non-destructive: `fetchPost` keeps the loaded post
/// visible while refreshing, so an engagement echo (including the viewer's
/// own Like) reconciles in place instead of blanking the page.
void reconcilePostEngagement(Ref ref, String postId) {
  if (postId.isEmpty) return;

  if (ref.exists(postDetailProvider)) {
    final state = ref.read(postDetailProvider);
    if (state is PostDetailLoaded && state.post.id == postId) {
      unawaited(ref.read(postDetailProvider.notifier).fetchPost(postId));
    }
  }

  if (ref.exists(commentProvider)) {
    final state = ref.read(commentProvider);
    final targetType = state.currentTargetType;
    if (state.currentTargetId == postId && targetType != null) {
      unawaited(
        ref
            .read(commentProvider.notifier)
            .loadComments(targetId: postId, targetType: targetType),
      );
    }
  }
}
