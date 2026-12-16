/// Comment Card Widget
///
/// CONTRACT ALIGNMENT V1:
/// - Displays a comment with optional For Sale attachment
/// - For Sale reference is seller response only, NOT a binding offer
/// - Uses canonical Comment entity from comment domain
/// - INTEGRATION PASS V1: Author username is tappable to navigate to profile
/// - Seller response: commerce reference comments get "Respons Penjual" badge
/// - LIKE SYSTEM V1: Uses canonical Like system for comment likes
/// - REPLY SYSTEM V1: Reply max depth = 1 (only top-level comments can be replied)
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/presentation/labels/relative_time_labels.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/features/home/presentation/widgets/feed_media_mosaic.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_resource_projection_card.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_like_override_provider.dart';
import 'package:hishumi/domains/social/comment/presentation/utils/comment_like_handlers.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/presentation/labels/content_lifecycle_labels.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/widgets/verified_badge.dart';
import 'package:hishumi/domains/system/report/domain/entities/entities.dart';

/// Comment Card Widget
///
/// Displays a comment with optional For Sale attachment.
/// Handles both normal comments and For Sale reference comments (seller responses).
/// Includes like functionality using canonical Like system.
class CommentCard extends ConsumerWidget {
  /// Discussion-context media budget. Comment media never spans the full
  /// surface width; wide screens stop at 260dp and narrow screens shrink.
  static const double _mediaMaxWidth = 260;

  /// The comment to display
  final Comment comment;

  /// User information (now embedded in Comment entity via backend enrichment)
  final String userName;
  final String? userAvatar;
  final String? userUsername;
  final String? userId;

  /// Current user info for like functionality
  final String? currentUserId;

  /// Callback when user taps on author name/username
  final Function(String userId)? onAuthorTap;

  /// Callback when user taps on reply button (only for top-level comments)
  final VoidCallback? onReply;

  /// Edit/delete callbacks for author
  final VoidCallback? onEdit;
  final VoidCallback? onDelete;

  /// Reply presentation variant: indented content and compact avatar. The
  /// three-dot menu is composed identically for every row (own → Edit + Hapus,
  /// other → Report); replies are edited/deleted by their own author.
  final bool isReply;

  /// True while this comment's delete request is in flight: the menu renders
  /// disabled (and the open item as a spinner) so the action cannot be
  /// dispatched twice. Owned by CommentState.deletingCommentIds.
  final bool isDeleting;

  const CommentCard({
    super.key,
    required this.comment,
    required this.userName,
    this.userAvatar,
    this.userUsername,
    this.userId,
    this.currentUserId,
    this.onAuthorTap,
    this.onReply,
    this.onEdit,
    this.onDelete,
    this.isReply = false,
    this.isDeleting = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    final isSellerResponse = comment.isCommerceReference;
    final hasBody = (comment.body?.trim().isNotEmpty ?? false);
    final hasMedia = comment.media.isNotEmpty;
    final hasProjection =
        comment.isCommerceReference && comment.resourceProjection != null;

    // Embedded engagement is the display authority. An optimistic override
    // (staged by CommentLikeHandlers) wins while present; server data wins
    // again after every list refetch (syncWithServer drops stale overrides).
    final isAuthenticated =
        currentUserId != null && currentUserId!.isNotEmpty;
    final override = ref.watch(
      commentLikeOverrideProvider.select((m) => m[comment.id]),
    );
    final effectiveLiked =
        override?.liked ?? comment.engagement?.isLiked ?? false;
    final effectiveLikeCount = override?.count ?? comment.engagement?.likeCount;
    final replyCount = comment.isTopLevel
        ? comment.engagement?.replyCount
        : null;
    // Anonymous readers see read-only counts (no tap affordance). The row
    // renders when there is anything to show: an interactive like, a reply
    // affordance, or an available like count.
    final showAnonLike = !isAuthenticated && effectiveLikeCount != null;

    return Container(
      padding: EdgeInsets.symmetric(
        horizontal: isReply ? AppMetrics.p16 + AppMetrics.p24 : AppMetrics.p16,
        vertical: AppMetrics.p12,
      ),
      decoration: isSellerResponse
          ? BoxDecoration(
              color: scheme.primary.withValues(alpha: 0.06),
              border: Border(
                left: BorderSide(
                  color: scheme.primary.withValues(alpha: 0.3),
                  width: 3,
                ),
              ),
            )
          : null,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Header: User info + timestamp + seller response badge
          _buildHeader(context, ref),
          // Body text — no header gap when there is no body; the first
          // attachment (media/projection) follows the header directly.
          if (hasBody) ...[const SizedBox(height: 8), _buildBody(context)],
          // "Diedit" — canonical edit marker, directly under the body text.
          // One rule for top-level comments and replies: the same CommentCard
          // renders both, so the indicator is consistent by construction.
          // Independent of the (unchanged) creation timestamp.
          if (comment.isEdited) ...[
            const SizedBox(height: 2),
            _buildEditedIndicator(context),
          ],
          // Commerce attachment — canonical viewer-aware envelope. Identity
          // comes from `reference`, display/state from `resource_projection`
          // (LIVE payload or TOMBSTONE); there is no snapshot fallback.
          if (hasMedia) ...[const SizedBox(height: 8), _buildMedia(context)],
          if (hasProjection) ...[
            // Gap only when something (body or media) precedes the card —
            // without text AND without media the card sits on the header.
            if (hasBody || hasMedia) const SizedBox(height: 8),
            // Navigation authority is the projection envelope itself:
            // `ResourceProjection.canonicalPath` derives the route from
            // (resource_type, resource_id). The Comment domain never builds a
            // Commerce route of its own.
            PostResourceProjectionCard(
              resourceProjection: comment.resourceProjection!,
              compact: true,
            ),
          ],
          if (isAuthenticated ||
              (comment.isTopLevel && onReply != null) ||
              showAnonLike)
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (isAuthenticated)
                  _buildLikeSection(
                    context,
                    likeCount: effectiveLikeCount,
                    isLiked: effectiveLiked,
                    onTap: () {
                      final handlers = CommentLikeHandlers(
                        ref: ref,
                        context: context,
                        comment: comment,
                      );
                      handlers.handleLike(currentUserId!);
                    },
                  )
                else if (showAnonLike)
                  _LikeButton(
                    likeCount: effectiveLikeCount,
                    isLiked: false,
                    onTap: null,
                  ),
                if (isAuthenticated &&
                    comment.isTopLevel &&
                    onReply != null)
                  const SizedBox(width: AppMetrics.p8),
                if (comment.isTopLevel && onReply != null)
                  _buildReplyButton(context, replyCount: replyCount),
              ],
            ),
        ],
      ),
    );
  }

  /// Comment media renders through the canonical [FeedMediaMosaic] — the same
  /// frame family as content. Tapping a tile opens the canonical fullscreen
  /// [MediaViewerWidget] at the tapped index (media law 2026-10-14); the
  /// commerce attachment card below keeps its own independent tap.
  Widget _buildMedia(BuildContext context) {
    final ordered = [...comment.media]
      ..sort((a, b) => a.position.compareTo(b.position));
    final media = [
      for (final item in ordered)
        MediaEntity(
          id: item.id,
          originalUrl: item.mediaUrl,
          type: item.isVideo ? MediaType.video : MediaType.image,
          position: item.position,
          createdAt: comment.createdAt,
          blurhash: item.blurhash,
          status: item.status,
          variants: {
            if (item.thumbnailUrl != null && item.thumbnailUrl!.isNotEmpty)
              'thumbnail': item.thumbnailUrl!,
          },
        ),
    ];
    return ConstrainedBox(
      constraints: const BoxConstraints(maxWidth: _mediaMaxWidth),
      child: FeedMediaMosaic(
        media: media,
        onTileTap: (index) => _openMediaViewer(context, media, index),
      ),
    );
  }

  /// Canonical fullscreen viewer for the comment's media — same dialog,
  /// scrim and [MediaViewerWidget] the content detail and chat surfaces use.
  /// The whole ordered list is handed over so swipe reaches every item.
  void _openMediaViewer(
    BuildContext context,
    List<MediaEntity> media,
    int initialIndex,
  ) {
    if (media.isEmpty) return;
    showDialog(
      context: context,
      barrierColor: Theme.of(context).colorScheme.scrim.withValues(alpha: 0.87),
      builder: (_) => MediaViewerWidget(
        media: media,
        initialIndex: initialIndex.clamp(0, media.length - 1),
        title: userName.isNotEmpty ? userName : null,
      ),
    );
  }

  /// Like display driven by embedded engagement (+ optimistic override).
  ///
  /// Read-only for anonymous readers (`onTap` null): icon always renders,
  /// the number only when non-null and positive — same rule as the
  /// authenticated button, minus the affordance.
  Widget _buildLikeSection(
    BuildContext context, {
    required int? likeCount,
    required bool isLiked,
    required VoidCallback? onTap,
  }) {
    return _LikeButton(likeCount: likeCount, isLiked: isLiked, onTap: onTap);
  }

  Widget _buildReplyButton(
    BuildContext context, {
    required int? replyCount,
  }) {
    final scheme = Theme.of(context).colorScheme;
    return InkWell(
      onTap: onReply,
      borderRadius: BorderRadius.circular(AppShape.r4),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: AppMetrics.p8),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              Icons.reply,
              size: AppIconSize.inlineGlyph,
              color: scheme.onSurfaceVariant,
            ),
            // Direct reply count: number only when positive; icon and
            // label persist at zero (existing affordance unchanged).
            if (replyCount != null && replyCount > 0) ...[
              const SizedBox(width: 4),
              Text(
                '$replyCount',
                style: context.typeRoles.labelMicro.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
            const SizedBox(width: 4),
            Text(
              context.l10n.commentReply,
              style: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(color: scheme.onSurfaceVariant),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildHeader(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    final isSellerResponse = comment.isCommerceReference;

    // E3.1 — Comment-author lifecycle redaction. Independent from the
    // comment body (which always remains visible per E3.1 doctrine): when
    // the author is unavailable/removed the header switches to a
    // placeholder label, the avatar drops the NetworkImage, the "Respons
    // Penjual" badge is suppressed (a redacted seller must not retain
    // seller-authority signal), and tap-to-profile is disabled. Active /
    // null / unknown lifecycle falls through to current behavior.
    final authorRedacted = comment.authorLifecycle.isDegraded;
    final authorPlaceholder = _authorRedactionLabel(
      context,
      comment.authorLifecycle,
    );

    final displayName = authorRedacted ? authorPlaceholder : userName;

    // Create tappable area for author info if userId is provided
    final authorSection = Row(
      children: [
        // Avatar — canonical: user photo or user icon. Degraded authors
        // render the same icon (no NetworkImage of a redacted account,
        // no initials anywhere).
        ProfileAvatar(
          userId: userId ?? '',
          size: isReply ? 28 : 32,
          imageUrl: (!authorRedacted && userAvatar != null) ? userAvatar : null,
        ),
        const SizedBox(width: 12),
        // Username + badges + timestamp
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Flexible(
                    child: Text(
                      displayName,
                      style: context.typeRoles.bodyDense.copyWith(
                        fontWeight: FontWeight.w600,
                        fontStyle: authorRedacted
                            ? FontStyle.italic
                            : FontStyle.normal,
                        color: authorRedacted
                            ? scheme.onSurfaceVariant
                            : scheme.onSurface,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  // Seller Response Badge — suppressed when the author
                  // identity is degraded; the badge is a seller-authority
                  // signal and must not affirm a redacted account.
                  if (!authorRedacted && comment.authorIsKycVerified) ...[
                    const SizedBox(width: 4),
                    const VerifiedBadge(),
                  ],
                  if (isSellerResponse && !authorRedacted) ...[
                    const SizedBox(width: 8),
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: AppMetrics.p8,
                        vertical: AppMetrics.p4,
                      ),
                      decoration: BoxDecoration(
                        color: scheme.primary.withValues(alpha: 0.1),
                        borderRadius: BorderRadius.circular(AppShape.r4),
                      ),
                      child: Text(
                        context.l10n.commentSellerBadge,
                        style: context.typeRoles.labelMicro.copyWith(
                          fontWeight: FontWeight.w600,
                          color: scheme.primary,
                        ),
                      ),
                    ),
                  ],
                ],
              ),
              // Secondary @-handle row: suppressed for degraded authors
              // so we never surface the canonical handle alongside the
              // redaction placeholder.
              if (!authorRedacted &&
                  userUsername != null &&
                  userUsername!.isNotEmpty &&
                  userUsername != userName)
                Text(
                  '@${userUsername!}',
                  style: context.typeRoles.labelMicro.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              Text(
                context.formatRelativeTime(comment.createdAt),
                style: context.typeRoles.labelMicro.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
        // Author actions (edit/delete) vs Report for others. One canonical
        // vertical menu for every row; composition is owned HERE:
        //   * own (top-level or reply) → Edit + Hapus
        //   * anyone else              → Report
        if (userId != null && currentUserId != null)
          PopupMoreOptionsButton(
            contentType: PopupMoreOptionsPostType.content,
            isCreator: userId == currentUserId,
            isDeleting: isDeleting,
            iconSize: AppIconSize.inlineGlyph,
            deleteLabel: context.l10n.delete,
            onEdit: userId == currentUserId ? onEdit : null,
            onDelete: userId == currentUserId ? onDelete : null,
            onReport: userId == currentUserId
                ? null
                : () => _handleReportComment(context, ref),
          ),
      ],
    );

    // Wrap in InkWell if userId and onAuthorTap are provided AND the
    // author is not redacted — never navigate to a tombstoned profile.
    if (!authorRedacted && userId != null && onAuthorTap != null) {
      return InkWell(
        onTap: () => onAuthorTap!(userId!),
        borderRadius: BorderRadius.circular(AppShape.r8),
        child: authorSection,
      );
    }

    return authorSection;
  }

  /// Comment author redaction label.
  /// Delegates to the canonical [contentLifecycleRedactionLabel] resolver.
  String _authorRedactionLabel(
    BuildContext context,
    ContentLifecycle authorLifecycle,
  ) => contentLifecycleRedactionLabel(context.l10n, authorLifecycle);

  Future<void> _handleReportComment(BuildContext context, WidgetRef ref) async {
    if (currentUserId == null || currentUserId!.isEmpty) {
      if (context.mounted) {
        ref.read(navigationHandlerProvider).navigateToSignIn();
      }
      return;
    }

    // Check if user is trying to report their own comment
    if (userId == currentUserId) {
      if (context.mounted) {
        AppSnackBar.showError(context, context.l10n.commentReportSelf);
      }
      return;
    }

    // Open the canonical report destination (comment reporting is ENABLED)
    await context.push<bool>(
      RoutePaths.reportLocation(
        targetType: ReportTargetType.comment.name,
        targetId: comment.id,
        // Clamp-safe: the canonical report-title pattern used by the post
        // report callers. Null/empty body falls back to a stable label; short
        // bodies never over-run `substring` (RangeError).
        targetTitle: (comment.body == null || comment.body!.isEmpty)
            ? context.l10n.commentFallbackTitle
            : comment.body!.substring(
                0,
                comment.body!.length > 100 ? 100 : comment.body!.length,
              ),
      ),
    );
  }

  Widget _buildBody(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    // One canonical renderer with Post Mention: stored occurrence offsets are
    // the only source of Mention segments, active spans navigate with the
    // stored user_id, and non-active users stay muted and non-clickable.
    return MentionOccurrenceText(
      text: comment.body ?? '',
      mentions: comment.mentions,
      style: context.typeRoles.bodyDense.copyWith(
        color: scheme.onSurface,
        height: 1.4,
      ),
    );
  }

  /// "Diedit" indicator: smaller than the body text and using the design
  /// system's secondary text role/color ([labelMicro] + onSurfaceVariant, the
  /// same pair the timestamp row uses). Rendered only when [Comment.isEdited]
  /// is true.
  Widget _buildEditedIndicator(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Text(
      context.l10n.commentEdited,
      style: context.typeRoles.labelMicro.copyWith(
        color: scheme.onSurfaceVariant,
      ),
    );
  }
}

/// Like button widget for comments
class _LikeButton extends StatelessWidget {
  final int? likeCount;
  final bool isLiked;
  final VoidCallback? onTap;

  const _LikeButton({
    required this.likeCount,
    required this.isLiked,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(AppShape.r4),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: AppMetrics.p8),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              isLiked ? Icons.favorite : Icons.favorite_border,
              size: AppIconSize.inlineGlyph,
              color: isLiked ? scheme.error : scheme.onSurfaceVariant,
            ),
            if (likeCount != null) ...[
              const SizedBox(width: 4),
              Text(
                likeCount! > 0 ? '$likeCount' : '',
                style: context.typeRoles.labelMicro.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}
