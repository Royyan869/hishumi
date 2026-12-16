import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/presentation/utils/post_like_handlers.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';

/// THE canonical post-engagement action producer — like / comment / share.
///
/// ONE business concept ("engage with a piece of post") produced once for
/// every surface that shows it: the home feed card and the post detail
/// surface. The mutation and its email-verification gate are owned by
/// [PostLikeHandlers]; optimistic feedback, server reconcile and rollback are
/// owned by this widget, which binds the target identity, the canonical Post
/// projection state and the two navigation callbacks. It owns no surface,
/// colour or shape: the icons read the theme (`colorScheme`, `AppIconSize`)
/// and the tap area is the standard [InkWell]/[Semantics] button contract.
///
/// The initial Like state is ALWAYS the per-viewer `is_liked` value carried by
/// the Post projection. There is no stats request, no second authority and no
/// fallback to "unliked" when the projection is missing.
class PostEngagementActions extends ConsumerStatefulWidget {
  /// Post identity the like toggle targets.
  final String targetId;

  /// Server fallback like count, shown until a mutation reconciles locally.
  final int likeCount;

  /// Canonical per-viewer Like state from the Post projection.
  final bool isLiked;

  /// Comment count (hidden when zero).
  final int commentCount;

  final VoidCallback onComment;
  final VoidCallback onShare;
  final bool canShare;

  const PostEngagementActions({
    super.key,
    required this.targetId,
    required this.onComment,
    required this.onShare,
    this.canShare = true,
    required this.isLiked,
    this.likeCount = 0,
    this.commentCount = 0,
  });

  @override
  ConsumerState<PostEngagementActions> createState() =>
      _PostEngagementActionsState();
}

class _PostEngagementActionsState extends ConsumerState<PostEngagementActions> {
  // Mutation-derived overrides. The authoritative baseline is always the Post
  // projection passed by the parent; overrides only carry the latest mutation
  // result until a newer projection arrives.
  bool? _isLikedOverride;
  int? _likeCountOverride;

  bool get _isLiked => _isLikedOverride ?? widget.isLiked;
  int get _likeCount => _likeCountOverride ?? widget.likeCount;

  @override
  void didUpdateWidget(PostEngagementActions oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.isLiked != widget.isLiked) {
      _isLikedOverride = null;
    }
    if (oldWidget.likeCount != widget.likeCount) {
      _likeCountOverride = null;
    }
  }

  int _countAfter(int previous, bool liked) {
    final next = liked ? previous + 1 : previous - 1;
    return next < 0 ? 0 : next;
  }

  Future<void> _handleLike(String currentUserId) async {
    final previousLiked = _isLiked;
    final previousCount = _likeCount;
    final optimisticLiked = !previousLiked;

    setState(() {
      _isLikedOverride = optimisticLiked;
      _likeCountOverride = _countAfter(previousCount, optimisticLiked);
    });

    final result = await PostLikeHandlers(
      ref: ref,
      context: context,
      targetId: widget.targetId,
    ).handleLike(currentUserId);

    if (!mounted) return;

    if (result == null) {
      // Request failed: restore the last projection-derived state.
      setState(() {
        _isLikedOverride = previousLiked;
        _likeCountOverride = previousCount;
      });
      return;
    }

    setState(() {
      _isLikedOverride = result;
      _likeCountOverride = result == optimisticLiked
          ? _countAfter(previousCount, optimisticLiked)
          : _countAfter(previousCount, result);
    });
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final authState = ref.watch(authControllerProvider);
    final currentUserId = authState is AuthStateAuthenticated
        ? authState.user.id
        : null;
    final isAuthenticated = currentUserId != null && currentUserId.isNotEmpty;

    final engagementColor = scheme.onSurfaceVariant;

    void onLikeTap() {
      if (!isAuthenticated) return;
      _handleLike(currentUserId);
    }

    void onShareTap() {
      if (widget.canShare) {
        widget.onShare();
      } else {
        AppSnackBar.showInfo(
          context,
          'Konten ini hanya dapat dibagikan jika visibilitasnya Public.',
        );
      }
    }

    return Row(
      children: [
        _EngagementAction(
          icon: _isLiked ? Icons.favorite : Icons.favorite_border,
          label: _isLiked ? context.l10n.postUnlike : context.l10n.postLike,
          count: _likeCount,
          color: engagementColor,
          // Active-Like red, mirroring the comment Like button
          // (`_LikeButton` uses `scheme.error` when liked): only the icon
          // turns red, the count keeps the neutral engagement color.
          iconColor: _isLiked ? scheme.error : null,
          onTap: isAuthenticated ? onLikeTap : null,
        ),
        const SizedBox(width: 16),
        _EngagementAction(
          icon: Icons.chat_bubble_outline,
          label: context.l10n.postCommentAction,
          count: widget.commentCount,
          color: engagementColor,
          onTap: widget.onComment,
        ),
        const SizedBox(width: 16),
        _EngagementAction(
          icon: Icons.share_outlined,
          label: context.l10n.share,
          count: null,
          color: widget.canShare
              ? scheme.onSurfaceVariant
              : scheme.onSurfaceVariant.withValues(alpha: 0.45),
          onTap: onShareTap,
        ),
      ],
    );
  }
}

/// One icon-only engagement action. The accessible name lives on the button
/// node itself (the glyph is excluded so the name is announced exactly once).
class _EngagementAction extends StatelessWidget {
  final IconData icon;
  final String label;

  /// Null means the action has no count concept (Share): no fake zero is
  /// rendered, and no count is fabricated.
  final int? count;
  final Color color;

  /// Optional icon-only override. The Like action passes the error red here
  /// when liked (comment-button parity); the count text always keeps [color].
  final Color? iconColor;
  final VoidCallback? onTap;

  const _EngagementAction({
    required this.icon,
    required this.label,
    required this.count,
    required this.color,
    this.iconColor,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final hasCount = count != null && count! > 0;
    return Semantics(
      button: true,
      label: hasCount ? '$label, $count' : label,
      onTap: onTap,
      child: ExcludeSemantics(
        child: InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(AppShape.r8),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: AppMetrics.p4,
              vertical: AppMetrics.p8,
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(icon, size: AppIconSize.action, color: iconColor ?? color),
                if (hasCount) ...[
                  const SizedBox(width: 4),
                  Text(
                    '$count',
                    style: context.typeRoles.labelMicro.copyWith(
                      color: color,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}
