import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';

/// Canonical commerce DETAIL MEDIA BLOCK — ONE AUTHORITY for both sale
/// channels (owner decision 2026-10-14).
///
/// ForSale and Auction detail surfaces render their media gallery through
/// this widget, so frame, fit, navigation, indicators and the fullscreen
/// hand-off cannot drift between channels. Channel screens pass their
/// entity's media list and title and nothing else.
///
/// Owner truth:
///   - preview frame is 4:5 rendered with `BoxFit.cover` — the frame is
///     fully filled, no letterbox bars (same law as the marketplace card
///     preview; the card ≡ detail);
///   - the shared [MediaCarouselWidget] owns gallery paging, the dot
///     indicators and the video badge;
///   - tapping a media item opens the shared fullscreen [MediaViewerWidget]
///     (scrim dialog, initial index preserved); the viewer keeps `contain`
///     so the media stays fully visible;
///   - when the payload carries no usable URL the same neutral 4:5
///     placeholder renders instead.
class CommerceDetailMedia extends StatelessWidget {
  /// Canonical media entities in owner order.
  final List<MediaEntity> media;

  /// Listing title shown in the fullscreen viewer app bar.
  final String? title;

  const CommerceDetailMedia({super.key, required this.media, this.title});

  void _openViewer(BuildContext context, int index) {
    if (media.isEmpty) return;
    showDialog(
      context: context,
      barrierColor: Theme.of(context).colorScheme.scrim.withValues(alpha: 0.87),
      builder: (_) => MediaViewerWidget(
        media: media,
        initialIndex: index.clamp(0, media.length - 1),
        title: title,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    if (media.isNotEmptyUrls) {
      return MediaCarouselWidget(
        media: media,
        aspectRatio: 4 / 5,
        borderRadius: BorderRadius.zero,
        onImageTapWithIndex: (index) => _openViewer(context, index),
      );
    }

    return AspectRatio(
      aspectRatio: 4 / 5,
      child: Container(
        color: colorScheme.surfaceContainerHighest,
        child: Center(
          child: Icon(
            Icons.image_outlined,
            size: AppIconSize.display,
            color: colorScheme.onSurfaceVariant,
          ),
        ),
      ),
    );
  }
}
