/// Post Detail Screen - Shows universal post detail with full post
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/presentation/labels/relative_time_labels.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';
import 'package:hishumi/shared/widgets/verified_badge.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/presentation/labels/content_lifecycle_labels.dart';
import 'package:hishumi/domains/social/post/post.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_state.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_resource_projection_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_media.dart';
import 'package:hishumi/domains/social/share/share.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_engagement_actions.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/tagged_people_summary.dart';
import 'package:hishumi/domains/system/report/domain/entities/entities.dart';

/// Post Detail Screen
class PostDetailScreen extends ConsumerStatefulWidget {
  final String postId;

  const PostDetailScreen({super.key, required this.postId});

  @override
  ConsumerState<PostDetailScreen> createState() => _PostDetailScreenState();
}

class _PostDetailScreenState extends ConsumerState<PostDetailScreen> {
  bool _isDeleting = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      ref.read(postDetailProvider.notifier).fetchPost(widget.postId);
    });
  }

  @override
  Widget build(BuildContext context) {
    final detailState = ref.watch(postDetailProvider);

    final authState = ref.watch(authControllerProvider);

    return Scaffold(
      appBar: _buildAppBar(context, detailState, authState),
      // This screen has NO bottom action bar, so the BODY is the layer that
      // owns the system bottom inset: `SafeArea` consumes the real, live inset
      // exactly once (Scaffold has already removed the top inset because an
      // AppBar is present), replacing the fixed 100px spacer that used to stand
      // in for the inset and stayed behind when the system bar disappeared.
      body: SafeArea(
        child: detailState.map(
          initial: (_) => const SizedBox.shrink(),
          loading: (_) => const Center(child: CircularProgressIndicator()),
          loaded: (state) => _buildPost(context, state.post),
          error: (state) => _buildError(context, state.message),
        ),
      ),
    );
  }

  PreferredSizeWidget _buildAppBar(
    BuildContext context,
    PostDetailState detailState,
    AuthState authState,
  ) {
    return AppBar(
      leading: IconButton(
        icon: Icon(Icons.arrow_back, semanticLabel: context.l10n.back),
        onPressed: () => context.pop(),
      ),
      title: Text(context.l10n.postDetailTitle),
      actions: const [],
    );
  }

  Future<void> _confirmDeletePost(Post post) async {
    final confirmed = await AppDialog.confirm(
      context: context,
      title: context.l10n.postDeleteTitle,
      message: context.l10n.postDeleteMessage,
      confirmLabel: context.l10n.postDeleteConfirm,
      intent: AppDialogIntent.destructive,
    );
    if (!confirmed || !mounted) return;

    setState(() => _isDeleting = true);
    final result = await ref
        .read(postActionsProvider.notifier)
        .deletePost(post.id);
    if (!mounted) return;
    setState(() => _isDeleting = false);
    if (result.isSuccess) {
      AppSnackBar.showSuccess(context, context.l10n.postDeleted);
      context.pop();
    } else {
      AppSnackBar.showError(
        context,
        result.error ?? context.l10n.postDeleteFailed,
      );
    }
  }

  Future<void> _handleReportPost(BuildContext context, Post post) async {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      if (mounted) {
        ref.read(navigationHandlerProvider).navigateToSignIn();
      }
      return;
    }

    // Check if user is trying to report their own post
    if (post.authorId == authState.user.id) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.postReportOwn);
      }
      return;
    }

    // Open the canonical report destination (post reporting is ENABLED)
    await context.push<bool>(
      RoutePaths.reportLocation(
        targetType: ReportTargetType.post.name,
        targetId: post.id,
        targetTitle: post.post.substring(
          0,
          post.post.length > 100 ? 100 : post.post.length,
        ),
      ),
    );
  }

  Widget _buildPost(BuildContext context, Post post) {
    // D1 — governance lifecycle gate. Detail surface preserves architectural
    // truth (HTTP 404 for removed) but defends in depth against any future
    // path where lifecycle=removed reaches the screen.
    if (post.lifecycle.isRemoved) {
      return _buildRemovedTombstone(context);
    }
    final isUnavailable = post.lifecycle.isUnavailable;
    return RefreshIndicator(
      onRefresh: () async {
        // Non-destructive: fetchPost keeps the loaded post visible; a
        // failed refresh must still be visible, so surface it here.
        final result = await ref
            .read(postDetailProvider.notifier)
            .fetchPost(widget.postId);
        if (!result.isSuccess && context.mounted) {
          AppSnackBar.showError(
            context,
            result.error ?? context.l10n.postLoadFailed,
          );
        }
      },
      child: CustomScrollView(
        slivers: [
          if (isUnavailable)
            SliverToBoxAdapter(child: _buildUnavailableBanner(context)),
          // Post section — avatar/username/time + text first (canonical)
          SliverPadding(
            padding: const EdgeInsets.all(AppMetrics.p16),
            sliver: SliverToBoxAdapter(child: _buildPostSection(context, post)),
          ),
          // Media — below identity+text (canonical). ONE shared renderer:
          // CommerceDetailMedia (4:5 cover carousel + shared fullscreen
          // viewer) — the same authority ForSale and Auction detail use.
          if (post.media.isNotEmpty)
            SliverToBoxAdapter(
              child: CommerceDetailMedia(
                media: post.media,
                title: post.authorUsername != null
                    ? '@${post.authorUsername}'
                    : null,
              ),
            ),
          // Linked items (canonical resource projection only)
          if (post.resourceProjection != null)
            SliverPadding(
              padding: const EdgeInsets.all(AppMetrics.p16),
              sliver: SliverToBoxAdapter(
                child: _buildResourceProjection(context, post),
              ),
            ),
          // Engagement — the canonical icon+count producer (like/comment/share)
          SliverPadding(
            padding: const EdgeInsets.symmetric(
              horizontal: AppMetrics.p16,
              vertical: AppMetrics.p12,
            ),
            sliver: SliverToBoxAdapter(
              child: PostEngagementActions(
                targetId: post.id,
                isLiked: post.isLiked,
                likeCount: post.engagement.likeCount,
                commentCount: post.engagement.commentCount,
                onComment: () => _navigateToComments(context),
                canShare: post.settings.visibility == PostVisibility.public,
                onShare: () => _handleSharePost(context, post),
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildPostSection(BuildContext context, Post post) {
    final hasText = post.post.trim().isNotEmpty;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        // Author info
        _buildAuthorInfo(context, post),
        // Post text — omitted entirely (no gap) when empty/whitespace so
        // media/projection follow the author row directly.
        if (hasText) ...[
          const SizedBox(height: 16),

          MentionOccurrenceText(
            text: post.post,
            mentions: post.mentions,
            style: Theme.of(context).textTheme.bodyLarge?.copyWith(height: 1.5),
          ),
        ],

        // Tags
        if (post.tags.isNotEmpty) ...[
          const SizedBox(height: 16),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: post.tags.map((tag) {
              return Chip(
                label: Text('#$tag'),
                labelStyle: Theme.of(context).textTheme.labelLarge,
                padding: EdgeInsets.zero,
                materialTapTargetSize: MaterialTapTargetSize.shrinkWrap,
              );
            }).toList(),
          ),
        ],

        // Tag People — independent from Mention, after Content/hashtags.
        if (post.taggedUsers.isNotEmpty)
          TaggedPeopleSummary(
            postId: post.id,
            users: post.taggedUsers,
            totalCount: post.taggedUserCount > 0
                ? post.taggedUserCount
                : post.taggedUsers.length,
          ),

        // Location
        if (post.location != null) ...[
          const SizedBox(height: 16),
          _buildLocation(post.location!),
        ],
      ],
    );
  }

  Widget _buildAuthorInfo(BuildContext context, Post post) {
    final scheme = Theme.of(context).colorScheme;
    final authorDegraded = post.authorLifecycle.isDegraded;
    final authorPlaceholder = _authorRedactionLabel(
      context,
      post.authorLifecycle,
    );
    final showAvatar = !authorDegraded && post.authorAvatarUrl != null;
    final authState = ref.watch(authControllerProvider);
    final isOwner =
        authState is AuthStateAuthenticated &&
        authState.user.id == post.authorId;
    final visibilityIcon = _visibilityIcon(post.settings.visibility);

    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Expanded(
          child: InkWell(
            onTap: authorDegraded
                ? null
                : () => _navigateToAuthorProfile(context, post),
            borderRadius: BorderRadius.circular(AppShape.r8),
            child: Row(
              children: [
                ProfileAvatar(
                  userId: post.authorId,
                  size: 40,
                  imageUrl: showAvatar ? post.authorAvatarUrl : null,
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          if (authorDegraded)
                            Flexible(
                              child: Text(
                                authorPlaceholder,
                                style: context.typeRoles.bodyDense.copyWith(
                                  fontWeight: FontWeight.w600,
                                  fontStyle: FontStyle.italic,
                                  color: scheme.onSurfaceVariant,
                                ),
                              ),
                            )
                          else if (post.authorUsername != null)
                            Flexible(
                              child: Text(
                                '@${post.authorUsername}',
                                style: context.typeRoles.bodyDense.copyWith(
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                            ),
                          if (!authorDegraded && post.authorIsKycVerified) ...[
                            const SizedBox(width: 4),
                            const VerifiedBadge(),
                          ],
                          if (visibilityIcon != null) ...[
                            const SizedBox(width: 6),
                            Icon(
                              visibilityIcon,
                              size: AppIconSize.inlineGlyph,
                              color: scheme.onSurfaceVariant,
                            ),
                          ],
                        ],
                      ),
                      const SizedBox(height: 2),
                      Row(
                        children: [
                          Flexible(
                            child: Text(
                              context.formatRelativeTime(post.createdAt),
                              style: context.typeRoles.labelMicro.copyWith(
                                color: scheme.onSurfaceVariant,
                              ),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                        ],
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
        PopupMoreOptionsButton(
          isCreator: isOwner,
          isDeleting: _isDeleting,
          reportLabel: context.l10n.postReportLabel,
          deleteLabel: context.l10n.postDeleteConfirm,
          onReport: isOwner ? null : () => _handleReportPost(context, post),
          onDelete: isOwner ? () => _confirmDeletePost(post) : null,
        ),
      ],
    );
  }

  IconData? _visibilityIcon(PostVisibility visibility) {
    switch (visibility) {
      case PostVisibility.public:
        return Icons.public;
      case PostVisibility.followersOnly:
        return Icons.people_outline;
      case PostVisibility.private:
        return Icons.lock_outline;
    }
  }

  /// Post-detail author redaction label.
  /// Delegates to the canonical [contentLifecycleRedactionLabel] resolver.
  String _authorRedactionLabel(
    BuildContext context,
    ContentLifecycle authorLifecycle,
  ) => contentLifecycleRedactionLabel(context.l10n, authorLifecycle);

  /// Navigate to author's profile when author info is tapped
  void _navigateToAuthorProfile(BuildContext context, Post post) {
    if (post.authorId.isNotEmpty) {
      context.push('/user/${post.authorId}');
    }
  }

  Widget _buildLocation(PostLocationInfo location) {
    return Builder(
      builder: (context) {
        final scheme = Theme.of(context).colorScheme;
        final text =
            location.displayLocation ?? context.l10n.postLocationUnknown;
        // The LABEL is always the display text (the author's own place name).
        // Only an explicitly attached pin makes it clickable; a named place
        // without a pin stays plain text.
        return LocationMapLink(
          location: location.validMapLocation,
          text: text,
          mode: AddressLocationMode.compact,
          style: context.typeRoles.bodyDense.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        );
      },
    );
  }

  Widget _buildResourceProjection(BuildContext context, Post post) {
    if (post.resourceProjection == null) {
      return const SizedBox.shrink();
    }

    return PostResourceProjectionCard(
      resourceProjection: post.resourceProjection!,
      onTap: () => _navigateToResourceProjection(context, post),
    );
  }

  /// Handle share action - opens ShareBottomSheet for post
  /// Share flow uses the canonical post share target.
  void _handleSharePost(BuildContext context, Post post) {
    final shareTarget = ShareTarget(
      id: post.id,
      type: ExternalShareType.post,
      title: post.authorUsername != null ? '@${post.authorUsername}' : '',
      description: post.post,
      imageUrl: post.media.previewImageUrl,
      publicShareUrl: null, // Will use default public share URL generation
      // Canonical original Post visibility from the Post projection. Carried
      // as-is so Share to Post is decided by one rule in the share UI.
      originalVisibility: post.settings.visibility.wireValue,
    );

    ShareBottomSheet.show(context: context, target: shareTarget);
  }

  /// Navigate to DiscussionScreen for this post
  void _navigateToComments(BuildContext context) {
    context.push('/comment/post/${widget.postId}?title=post');
  }

  /// D1 — UNAVAILABLE banner. Mirror of the feed banner pattern at
  /// feed_renderers.dart _buildUnavailableBanner. Rendered when
  /// post.lifecycle == unavailable so the user sees the governance
  /// state at the top of the detail surface.
  Widget _buildUnavailableBanner(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p16,
        vertical: AppMetrics.p12,
      ),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHigh,
        border: Border(bottom: BorderSide(color: scheme.outlineVariant)),
      ),
      child: Row(
        children: [
          Container(
            padding: const EdgeInsets.all(AppMetrics.p8),
            decoration: BoxDecoration(
              color: scheme.onSurfaceVariant.withValues(alpha: 0.2),
              shape: BoxShape.circle,
            ),
            child: Icon(
              Icons.visibility_off_outlined,
              size: AppIconSize.inlineGlyph,
              color: scheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(width: 8),
          Text(
            context.l10n.commerceStatusUnavailable,
            style: context.typeRoles.bodyDense.copyWith(
              fontWeight: FontWeight.w600,
              color: scheme.onSurface,
            ),
          ),
        ],
      ),
    );
  }

  /// D1 — REMOVED tombstone. Defense-in-depth visual for the rare case
  /// where lifecycle=removed reaches the screen (existing backend
  /// architectural truth returns 404 for deleted/hidden, so this is a
  /// belt-and-suspenders state — never observed today, never crashes
  /// tomorrow).
  Widget _buildRemovedTombstone(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p24),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.remove_circle_outline,
              size: AppIconSize.display,
              color: scheme.outline,
            ),
            const SizedBox(height: 16),
            Text(
              context.l10n.postRemovedTitle,
              style: context.typeRoles.titleProminent.copyWith(
                fontWeight: FontWeight.w500,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              context.l10n.postRemovedBody,
              style: context.typeRoles.bodyDense.copyWith(
                color: scheme.onSurfaceVariant,
              ),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 16),
            ElevatedButton(
              onPressed: () => Navigator.of(context).maybePop(),
              child: Text(context.l10n.back),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildError(BuildContext context, String message) {
    final scheme = Theme.of(context).colorScheme;
    return Center(
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Icon(
            Icons.error_outline,
            size: AppIconSize.display,
            color: scheme.error,
          ),
          const SizedBox(height: 16),
          Text(
            context.l10n.postLoadFailed,
            style: context.typeRoles.titleProminent.copyWith(
              fontWeight: FontWeight.w500,
            ),
          ),
          const SizedBox(height: 8),
          Text(
            message,
            style: context.typeRoles.bodyDense.copyWith(
              color: scheme.onSurfaceVariant,
            ),
            textAlign: TextAlign.center,
          ),
          const SizedBox(height: 16),
          ElevatedButton(
            onPressed: () {
              ref.read(postDetailProvider.notifier).fetchPost(widget.postId);
            },
            child: Text(context.l10n.postRetry),
          ),
        ],
      ),
    );
  }

  void _navigateToResourceProjection(BuildContext context, Post post) {
    final resourceProjection = post.resourceProjection;
    if (resourceProjection != null && resourceProjection.isLive) {
      context.push(resourceProjection.canonicalPath);
    }
  }
}
