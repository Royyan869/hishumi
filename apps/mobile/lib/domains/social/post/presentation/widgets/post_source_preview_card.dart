/// CANONICAL post source preview — the ONE visual authority for showing
/// a LIVE [PostLivePayload] inside distribution wrappers (chat bubble,
/// feed share attachment, comment share).
///
/// HIERARCHY mirrors the original post card (`PostDetailScreen`):
/// ```
/// [ author: avatar + @username ]
/// [ caption / body text ]
/// [ media 4:5 cover ]          ← optional; omitted when post has none
/// ```
/// Feed and chat are distribution wrappers only — they never re-badge
/// post with `Konten` / `LIVE`, never invent lifecycle captions, and
/// never mix the wrapper identity (post author / message sender) with the
/// post owner (Owner 2026-10-17).
///
/// Compact sizing adapts to stream width; structure and information order
/// stay identical to the source card. The card always fills the parent's
/// finite max width (chat bubble post, feed card column) via
/// `SizedBox(width: double.infinity)`.
library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_metrics.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/presentation/labels/resource_projection_labels.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/carousel_video_player.dart';
import 'package:hishumi/shared/widgets/profile_avatar.dart';

/// True when this projection should render through [PostSourcePreviewCard]
/// (LIVE post only). TOMBSTONE post stays on the fail-closed shell
/// treatment owned by the per-surface projection cards.
bool isPostSourcePreviewProjection(ResourceProjection projection) {
  return projection.isLive && projection.payload is PostLivePayload;
}

class PostSourcePreviewCard extends StatelessWidget {
  const PostSourcePreviewCard({
    super.key,
    required this.projection,
    this.onTap,
    this.compact = false,
  });

  /// Must be a LIVE post projection (see [isPostSourcePreviewProjection]).
  final ResourceProjection projection;

  final VoidCallback? onTap;

  /// Tighter density for chat bubbles; same hierarchy and fields.
  final bool compact;

  static const Key cardKey = Key('post_source_preview_card');
  static const Key authorKey = Key('post_source_preview_author');
  static const Key captionKey = Key('post_source_preview_caption');
  static const Key mediaKey = Key('post_source_preview_media');

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final theme = Theme.of(context);
    final payload = projection.payload;
    if (payload is! PostLivePayload) {
      return const SizedBox.shrink();
    }
    final author = payload.author;
    final caption = payload.caption?.trim() ?? '';
    final media = payload.media.isNotEmpty ? payload.media.first : null;
    final nestedLabel = resourceProjectionNestedLabel(context.l10n, projection);

    // Chat bubble Column uses crossAxisAlignment.start (loose children).
    // Infinity resolves to the parent's finite max width (bubble post
    // width, feed card width, etc.) so the card always fills available
    // space instead of sizing to intrinsic post / media.
    return SizedBox(
      width: double.infinity,
      child: Semantics(
        container: true,
        button: onTap != null,
        label: resourceProjectionTitle(context.l10n, projection),
        child: Material(
          color: scheme.surface,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(
              CommerceMarketplaceMetrics.cardRadius,
            ),
            side: BorderSide(color: scheme.outlineVariant),
          ),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            key: cardKey,
            onTap: onTap,
            child: Padding(
              padding: EdgeInsets.all(compact ? AppMetrics.p8 : AppMetrics.p12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  // AUTHOR — same identity as the original post card.
                  Row(
                    key: authorKey,
                    children: [
                      ProfileAvatar(
                        userId: author.id,
                        size: compact ? 28 : 32,
                        imageUrl: author.avatarUrl,
                        showShadow: false,
                      ),
                      const SizedBox(width: AppMetrics.p8),
                      Expanded(
                        child: Text(
                          '@${author.username}',
                          style: theme.textTheme.bodyMedium?.copyWith(
                            fontWeight: FontWeight.w600,
                            color: scheme.onSurface,
                            height: 1.2,
                          ),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                    ],
                  ),
                  if (caption.isNotEmpty) ...[
                    SizedBox(height: compact ? AppMetrics.p4 : AppMetrics.p8),
                    Text(
                      caption,
                      key: captionKey,
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: scheme.onSurface,
                        height: 1.4,
                      ),
                      maxLines: compact ? 3 : 5,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ],
                  // Nested linked resource (e.g. product on a post post):
                  // informational only — never a type/LIVE re-badge.
                  if (nestedLabel != null) ...[
                    SizedBox(height: compact ? AppMetrics.p4 : AppMetrics.p8),
                    CommerceMarketplaceCardBadge(
                      label: nestedLabel,
                      compact: true,
                    ),
                  ],
                  if (media != null) ...[
                    SizedBox(height: compact ? AppMetrics.p8 : AppMetrics.p12),
                    KeyedSubtree(
                      key: mediaKey,
                      // Media always spans the full card width (and therefore
                      // the bubble post width). 4:5 is owned by AspectRatio.
                      child: SizedBox(
                        width: double.infinity,
                        child: _SourceMedia(media: media),
                      ),
                    ),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// First media tile at 4:5 cover — same frame as post detail media law.
/// Width always follows the card (already infinity-bounded by the parent).
class _SourceMedia extends StatelessWidget {
  const _SourceMedia({required this.media});

  final ResourceMediaRef media;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final url = media.url.trim();

    return AspectRatio(
      aspectRatio: 4 / 5,
      child: media.mediaKind == ResourceMediaKind.video
          ? (url.isEmpty
                ? _placeholder(context)
                : ClipRRect(
                    borderRadius: BorderRadius.circular(AppShape.r8),
                    child: LayoutBuilder(
                      builder: (context, constraints) {
                        // Feed the player the EXACT box AspectRatio assigned
                        // so the video never requests a wider size than the
                        // card (prevents horizontal overflow).
                        final w = constraints.maxWidth.isFinite
                            ? constraints.maxWidth
                            : 0.0;
                        final h = constraints.maxHeight.isFinite
                            ? constraints.maxHeight
                            : 0.0;
                        return CarouselVideoPlayer(
                          videoUrl: url,
                          width: w,
                          height: h,
                        );
                      },
                    ),
                  ))
          : (url.isEmpty
                ? _placeholder(context)
                : ClipRRect(
                    borderRadius: BorderRadius.circular(AppShape.r8),
                    child: AppImage(
                      key: ValueKey('post-source-media:$url'),
                      imageUrl: url,
                      fit: BoxFit.cover,
                      cacheWidth: 600,
                      backgroundColor: scheme.surfaceContainerHighest,
                      errorWidget: _failed(context),
                    ),
                  )),
    );
  }

  Widget _placeholder(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return ColoredBox(
      color: scheme.surfaceContainerHighest,
      child: Center(
        child: Icon(
          Icons.article_outlined,
          color: scheme.onSurfaceVariant,
          size: AppIconSize.emphasis,
        ),
      ),
    );
  }

  Widget _failed(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final theme = Theme.of(context);
    return ColoredBox(
      color: scheme.surfaceContainerHighest,
      child: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              Icons.broken_image_outlined,
              color: scheme.onSurfaceVariant,
              size: AppIconSize.emphasis,
            ),
            const SizedBox(height: 4),
            Text(
              context.l10n.postImageLoadFailed,
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
              textAlign: TextAlign.center,
            ),
          ],
        ),
      ),
    );
  }
}
