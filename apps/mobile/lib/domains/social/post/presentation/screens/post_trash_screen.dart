import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/post.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';

/// ONE owner Trash surface, shared by Settings and the Drawer.
///
/// The backend scopes every read/mutation to the authenticated token
/// identity; this screen never sends or derives a user id.
class PostTrashScreen extends ConsumerStatefulWidget {
  const PostTrashScreen({super.key});

  @override
  ConsumerState<PostTrashScreen> createState() => _PostTrashScreenState();
}

class _PostTrashScreenState extends ConsumerState<PostTrashScreen> {
  final ScrollController _scrollController = ScrollController();
  final Set<String> _busyPostIds = <String>{};

  List<TrashPost> _items = const [];
  bool _isLoading = true;
  bool _isLoadingMore = false;
  String? _errorMessage;
  String? _nextCursor;
  bool _hasMore = false;

  @override
  void initState() {
    super.initState();
    _scrollController.addListener(_onScroll);
    _load();
  }

  @override
  void dispose() {
    _scrollController
      ..removeListener(_onScroll)
      ..dispose();
    super.dispose();
  }

  void _onScroll() {
    if (!_scrollController.hasClients) return;
    final threshold = _scrollController.position.maxScrollExtent - 200;
    if (_scrollController.offset >= threshold &&
        _hasMore &&
        !_isLoading &&
        !_isLoadingMore) {
      _loadMore();
    }
  }

  Future<void> _load({bool refresh = false}) async {
    setState(() {
      _isLoading = true;
      _errorMessage = null;
      if (refresh) {
        _nextCursor = null;
        _hasMore = false;
      }
    });

    final result = await ref.read(postRepositoryProvider).getTrashPosts();

    if (!mounted) return;

    result.fold(
      (error) => setState(() {
        _errorMessage = error;
        _isLoading = false;
      }),
      (page) => setState(() {
        _items = page.items;
        _nextCursor = page.nextCursor;
        _hasMore = page.hasMore;
        _isLoading = false;
      }),
    );
  }

  Future<void> _loadMore() async {
    if (_isLoadingMore || !_hasMore || _nextCursor == null) return;
    setState(() => _isLoadingMore = true);

    final result = await ref
        .read(postRepositoryProvider)
        .getTrashPosts(cursor: _nextCursor);

    if (!mounted) return;

    result.fold(
      (error) {
        setState(() => _isLoadingMore = false);
        AppSnackBar.showError(context, context.l10n.postTrashLoadMoreFailed);
      },
      (page) => setState(() {
        _items = [..._items, ...page.items];
        _nextCursor = page.nextCursor;
        _hasMore = page.hasMore;
        _isLoadingMore = false;
      }),
    );
  }

  Future<void> _restore(TrashPost item) async {
    final postId = item.post.id;
    if (_busyPostIds.contains(postId)) return;
    setState(() => _busyPostIds.add(postId));

    final result = await ref.read(postRepositoryProvider).restorePost(postId);

    if (!mounted) return;
    setState(() => _busyPostIds.remove(postId));

    result.fold((error) => AppSnackBar.showError(context, error), (_) {
      setState(() {
        _items = _items.where((e) => e.post.id != postId).toList();
      });
      AppSnackBar.showSuccess(context, context.l10n.postTrashRestored);
    });
  }

  Future<void> _deletePermanently(TrashPost item) async {
    final postId = item.post.id;
    if (_busyPostIds.contains(postId)) return;

    final confirmed = await AppDialog.confirm(
      context: context,
      title: context.l10n.postTrashDeleteTitle,
      message: context.l10n.postTrashDeleteMessage,
      confirmLabel: context.l10n.postTrashDeletePermanent,
      intent: AppDialogIntent.destructive,
    );
    if (!confirmed || !mounted) return;

    setState(() => _busyPostIds.add(postId));

    final result = await ref
        .read(postRepositoryProvider)
        .deletePostPermanently(postId);

    if (!mounted) return;
    setState(() => _busyPostIds.remove(postId));

    result.fold((error) => AppSnackBar.showError(context, error), (_) {
      setState(() {
        _items = _items.where((e) => e.post.id != postId).toList();
      });
      AppSnackBar.showSuccess(context, context.l10n.postTrashDeletedPermanent);
    });
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBarCustom(title: context.l10n.postTrashTitle),
      body: SafeArea(
        child: RefreshIndicator(
          onRefresh: () => _load(refresh: true),
          child: CustomScrollView(
            controller: _scrollController,
            physics: const AlwaysScrollableScrollPhysics(),
            slivers: [
              if (_isLoading)
                const SliverFillRemaining(
                  hasScrollBody: false,
                  child: Center(child: LoadingIndicator()),
                )
              else if (_errorMessage != null)
                SliverFillRemaining(
                  hasScrollBody: false,
                  child: PageErrorState(onRetry: () => _load()),
                )
              else if (_items.isEmpty)
                SliverFillRemaining(
                  hasScrollBody: false,
                  child: EmptyState(
                    icon: Icons.delete_outline,
                    title: context.l10n.postTrashEmptyTitle,
                    subtitle: context.l10n.postTrashEmptyBody,
                  ),
                )
              else
                SliverPadding(
                  padding: const EdgeInsets.fromLTRB(
                    AppMetrics.p16,
                    AppMetrics.p12,
                    AppMetrics.p16,
                    AppMetrics.p24,
                  ),
                  sliver: SliverList.separated(
                    itemCount: _items.length,
                    separatorBuilder: (_, _) =>
                        const SizedBox(height: AppMetrics.p12),
                    itemBuilder: (context, index) {
                      final item = _items[index];
                      return _TrashCard(
                        item: item,
                        isBusy: _busyPostIds.contains(item.post.id),
                        onRestore: () => _restore(item),
                        onDeletePermanently: () => _deletePermanently(item),
                      );
                    },
                  ),
                ),
              if (_isLoadingMore)
                const SliverToBoxAdapter(
                  child: Padding(
                    padding: EdgeInsets.symmetric(vertical: AppMetrics.p16),
                    child: Center(child: LoadingIndicator()),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

class _TrashCard extends StatelessWidget {
  final TrashPost item;
  final bool isBusy;
  final VoidCallback onRestore;
  final VoidCallback onDeletePermanently;

  const _TrashCard({
    required this.item,
    required this.isBusy,
    required this.onRestore,
    required this.onDeletePermanently,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final post = item.post;
    final caption = post.post.trim();
    // THE canonical preview authority — one rule everywhere, including the
    // trash surface.
    final media = post.media.previewMedia;
    final hasMedia = media != null;

    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: scheme.surface,
        borderRadius: AppShape.containerRadius,
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              if (media != null) ...[
                _TrashThumbnail(
                  postId: post.id,
                  media: media,
                  mediaCount: post.media.length,
                ),
                const SizedBox(width: AppMetrics.p12),
              ],
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    if (caption.isNotEmpty)
                      Text(
                        caption,
                        maxLines: 3,
                        overflow: TextOverflow.ellipsis,
                        style: context.typeRoles.bodyDense.copyWith(
                          color: scheme.onSurface,
                          height: 1.4,
                        ),
                      )
                    else if (!hasMedia)
                      Text(
                        context.l10n.postTrashNoText,
                        style: context.typeRoles.bodyDense.copyWith(
                          color: scheme.onSurfaceVariant,
                          fontStyle: FontStyle.italic,
                        ),
                      ),
                    if (caption.isNotEmpty || !hasMedia)
                      const SizedBox(height: AppMetrics.p8),
                    Text(
                      _retentionLine(item, context),
                      style: context.typeRoles.labelMicro.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
          const SizedBox(height: AppMetrics.p12),
          Wrap(
            alignment: WrapAlignment.end,
            crossAxisAlignment: WrapCrossAlignment.center,
            spacing: AppMetrics.p8,
            runSpacing: AppMetrics.p4,
            children: [
              if (isBusy)
                const SizedBox(
                  width: 18,
                  height: 18,
                  child: CircularProgressIndicator(strokeWidth: 2),
                ),
              OutlinedButton(
                onPressed: isBusy ? null : onRestore,
                child: Text(context.l10n.postTrashRestore),
              ),
              TextButton(
                onPressed: isBusy ? null : onDeletePermanently,
                style: TextButton.styleFrom(foregroundColor: scheme.error),
                child: Text(context.l10n.postTrashDeletePermanent),
              ),
            ],
          ),
        ],
      ),
    );
  }

  static String _retentionLine(TrashPost item, BuildContext context) {
    final deletedAt = item.deletedAt;
    final expiresAt = item.expiresAt;

    final l10n = context.l10n;
    final buffer = StringBuffer();
    if (deletedAt != null) {
      buffer.write(
        l10n.postTrashDeletedOn(context.formatters.formatShortDate(deletedAt)),
      );
    }
    if (expiresAt != null) {
      final remaining = expiresAt.difference(DateTime.now());
      final days = remaining.inDays;
      if (buffer.isNotEmpty) buffer.write(' · ');
      if (remaining.isNegative) {
        buffer.write(l10n.postTrashExpired);
      } else if (days <= 0) {
        buffer.write(l10n.postTrashExpiresToday);
      } else {
        buffer.write(l10n.postTrashExpiresInDays(days));
      }
    }
    return buffer.isEmpty ? l10n.postTrashAwaitingCleanup : buffer.toString();
  }
}

/// The post's real media preview, at the canonical 4:5 thumbnail frame.
///
/// Only rendered when [Post.media] is non-empty — a text-only post has no
/// media slot at all. Video posts show their poster/thumbnail with a play
/// badge; the original video URL never reaches the image decoder.
class _TrashThumbnail extends StatelessWidget {
  final String postId;
  final MediaEntity media;
  final int mediaCount;

  const _TrashThumbnail({
    required this.postId,
    required this.media,
    required this.mediaCount,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final isVideo = media.type == MediaType.video;
    final previewUrl = isVideo
        ? (media.variants['poster'] ?? media.variants['thumbnail'])
        : media.thumbnailUrl;
    final hasPreview = previewUrl != null && previewUrl.isNotEmpty;

    return ClipRRect(
      borderRadius: BorderRadius.circular(AppShape.r8),
      child: SizedBox(
        width: AppPostSize.thumbnail,
        child: AspectRatio(
          key: ValueKey('trash-media-$postId'),
          aspectRatio: 4 / 5,
          child: Stack(
            fit: StackFit.expand,
            children: [
              if (hasPreview)
                AppImage(
                  imageUrl: previewUrl,
                  blurhash: media.blurhash,
                  fit: BoxFit.cover,
                  backgroundColor: scheme.surfaceContainerHighest,
                  errorWidget: _fallback(scheme, Icons.broken_image_outlined),
                )
              else
                _fallback(
                  scheme,
                  isVideo
                      ? Icons.play_circle_fill
                      : Icons.broken_image_outlined,
                ),
              if (isVideo && hasPreview)
                Center(
                  child: Icon(
                    Icons.play_circle_fill,
                    size: AppIconSize.emphasis,
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              if (mediaCount > 1)
                Positioned(
                  right: AppMetrics.p8,
                  top: AppMetrics.p8,
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: AppMetrics.p8,
                      vertical: AppMetrics.p4,
                    ),
                    decoration: BoxDecoration(
                      color: scheme.scrim.withValues(alpha: 0.6),
                      borderRadius: BorderRadius.circular(AppShape.pill),
                    ),
                    child: Text(
                      context.l10n.postTrashMediaCount(mediaCount),
                      style: context.typeRoles.labelMicro.copyWith(
                        color: scheme.onPrimary,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _fallback(ColorScheme scheme, IconData icon) {
    return ColoredBox(
      color: scheme.surfaceContainerHighest,
      child: Center(
        child: Icon(
          icon,
          size: AppIconSize.action,
          color: scheme.onSurfaceVariant,
        ),
      ),
    );
  }
}
