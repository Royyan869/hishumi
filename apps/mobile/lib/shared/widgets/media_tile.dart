import 'dart:io';

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/domain/media_status.dart';

import 'app_image.dart';

/// THE media tile renderer — one visual language for post/feed, For Sale,
/// Auction, comment and chat.
///
/// One rule:
/// - image: render `thumbnailUrl` when present, else the original `url` (always
///   a valid display); `failed` renders the error mat.
/// - video: render the verified poster `thumbnailUrl` with the play affordance
///   when present; otherwise the play mat. The video file never reaches the
///   image decoder.
///
/// The parent owns the FRAME (aspect ratio/crop); this widget owns the CONTENT.
class MediaTile extends StatelessWidget {
  const MediaTile({
    super.key,
    required this.url,
    required this.kind,
    this.thumbnailUrl,
    this.status = MediaProcessingStatus.ready,
    this.localPath,
    this.blurhash,
    this.fit = BoxFit.cover,
    this.borderRadius,
    this.playIconSize = AppIconSize.display,
    this.errorWidget,
  });

  /// Original media URL. Always exists for an uploaded object.
  final String url;

  /// Persisted display derivative (medium for images, poster for videos).
  final String? thumbnailUrl;

  /// Local device file of a not-yet-uploaded preview (an optimistic composer
  /// row). For an image it replaces the network source; a local video has no
  /// poster, so it renders the play mat until the verified poster exists.
  final String? localPath;

  final MediaKind kind;
  final MediaProcessingStatus status;
  final String? blurhash;
  final BoxFit fit;
  final BorderRadius? borderRadius;
  final double playIconSize;
  final Widget? errorWidget;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final trimmedThumb = thumbnailUrl?.trim();
    final trimmedLocal = localPath?.trim();
    final local = (trimmedLocal != null && trimmedLocal.isNotEmpty)
        ? trimmedLocal
        : null;
    // THE canonical rule (mirror of the backend `DisplayThumbnailURL` and of
    // `MediaEntity.thumbnailUrl`): a proven persisted thumbnail wins; else an
    // image renders its original read URL; else video renders its poster — a
    // video reference never reaches the image decoder.
    final display = (trimmedThumb != null && trimmedThumb.isNotEmpty)
        ? trimmedThumb
        : (kind == MediaKind.image ? url : null);

    if (status == MediaProcessingStatus.failed) {
      return errorWidget ?? _errorMat(scheme);
    }

    if (kind == MediaKind.video) {
      return Stack(
        fit: StackFit.expand,
        children: [
          if (display != null)
            AppImage(
              imageUrl: display,
              fit: fit,
              borderRadius: borderRadius,
              backgroundColor: scheme.surfaceContainerHighest,
              errorWidget: const SizedBox.shrink(),
            )
          else
            ColoredBox(color: scheme.surfaceContainerHighest),
          Center(
            child: Icon(
              Icons.play_circle_outline,
              size: playIconSize,
              color: display != null
                  ? scheme.onPrimary
                  : scheme.onSurfaceVariant,
            ),
          ),
        ],
      );
    }

    if (local != null) {
      return Image.file(
        File(local),
        fit: fit,
        errorBuilder: (_, _, _) => errorWidget ?? _errorMat(scheme),
      );
    }

    if (display == null) return errorWidget ?? _errorMat(scheme);
    return AppImage(
      imageUrl: display,
      blurhash: blurhash,
      fit: fit,
      borderRadius: borderRadius,
      backgroundColor: scheme.surfaceContainerHighest,
      errorWidget: errorWidget ?? _errorMat(scheme),
    );
  }

  Widget _errorMat(ColorScheme scheme) {
    return ColoredBox(
      color: scheme.surfaceContainerHighest,
      child: Icon(Icons.broken_image_outlined, color: scheme.onSurfaceVariant),
    );
  }
}
