import 'package:flutter/material.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'app_image.dart';
import 'carousel_video_player.dart';
import 'carousel_indicators.dart';

/// Decode budget for a full-width 4:5 preview — the same budget the other
/// full-width preview surfaces use (feed card, post source card). A 10 MB
/// source is never decoded at full resolution for a phone-width frame.
const int _previewCacheWidth = 600;

/// Shared Media Carousel Widget untuk menampilkan multiple images/videos.
///
/// Koi rules (locked): the preview frame is 4:5 and ALWAYS `cover` — the frame
/// is fully filled, never letterboxed. There is deliberately no per-call fit
/// knob: `contain` is the fullscreen viewer's law ([MediaViewerWidget]), not
/// the preview's, so a caller cannot reintroduce letterboxing here.
/// [MediaEntity.type] is the render authority — type is never inferred from a
/// URL. Single source: [media] entities.
///
/// Preview images render `MediaEntity.thumbnailUrl` (the proven display
/// derivative when one exists — persisted thumbnail, else the original for
/// images) with their blurhash and a decode budget — the same render policy
/// as the marketplace card and the feed mosaic. The fullscreen viewer keeps
/// the original URL; preview and fullscreen render the same object when no
/// cheaper derivative exists.
///
/// Refactored into modular components:
/// - CarouselVideoPlayer: For video playback
/// - CarouselIndicators: For page indicators and counter
class MediaCarouselWidget extends StatefulWidget {
  /// Canonical media entities in owner order.
  final List<MediaEntity> media;

  final VoidCallback? onImageTap;
  final Function(int)? onImageTapWithIndex;
  final bool showIndicators;
  final BorderRadius? borderRadius;

  /// Frame aspect ratio (default: 4/5 portrait seperti kartu marketplace).
  final double aspectRatio;

  const MediaCarouselWidget({
    super.key,
    required this.media,
    this.onImageTap,
    this.onImageTapWithIndex,
    this.showIndicators = true,
    this.borderRadius,
    this.aspectRatio = 4 / 5,
  }) : assert(media.length > 0, 'Media must not be empty');

  @override
  State<MediaCarouselWidget> createState() => _MediaCarouselWidgetState();
}

class _MediaCarouselWidgetState extends State<MediaCarouselWidget> {
  late PageController _pageController;
  int _currentIndex = 0;

  @override
  void initState() {
    super.initState();
    _pageController = PageController();
  }

  @override
  void dispose() {
    _pageController.dispose();
    super.dispose();
  }

  /// [MediaEntity.type] is the ONLY authority for the video badge.
  bool get _hasVideo => widget.media.any((m) => m.type == MediaType.video);

  @override
  Widget build(BuildContext context) {
    if (widget.media.isEmpty) return const SizedBox.shrink();

    // Single image case
    if (widget.media.length == 1) {
      return _buildSingleImage();
    }

    // Multiple images case
    return _buildCarousel();
  }

  Widget _buildSingleImage() {
    final item = widget.media.first;
    final isVideo = item.type == MediaType.video;
    final showVideoBadge = _hasVideo;

    // Wrap dengan AspectRatio untuk portrait frame 4:5
    return AspectRatio(
      aspectRatio: widget.aspectRatio,
      child: ClipRRect(
        borderRadius:
            widget.borderRadius ?? BorderRadius.circular(AppShape.r12),
        child: Stack(
          children: [
            isVideo ? _buildMediaItem(item, 0) : _buildImageItem(item, 0),

            // Video badge at top-right corner
            if (showVideoBadge)
              Positioned(
                top: 8,
                right: 8,
                child: Container(
                  padding: const EdgeInsets.all(AppMetrics.p8),
                  decoration: BoxDecoration(
                    color: Theme.of(
                      context,
                    ).colorScheme.scrim.withValues(alpha: 0.7),
                    borderRadius: BorderRadius.circular(AppShape.r8),
                  ),
                  child: Icon(
                    Icons.play_circle_filled,
                    color: Theme.of(context).colorScheme.onPrimary,
                    size: AppIconSize.action,
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }

  /// Build image item — the backend's resolved display derivative when one is
  /// proven to exist (persisted thumbnail wins), else the original (owner
  /// media law), with its blurhash and a decode budget — the same render
  /// policy as the marketplace card and the feed mosaic. The fullscreen
  /// viewer keeps the original URL; an image never fails to render because a
  /// display derivative is absent.
  Widget _buildImageItem(MediaEntity item, int index) {
    return GestureDetector(
      onTap: () => _handleImageTap(index),
      child: AppImage(
        imageUrl: item.thumbnailUrl,
        blurhash: item.blurhash,
        fit: BoxFit.cover,
        width: double.infinity,
        height: double.infinity,
        cacheWidth: _previewCacheWidth,
      ),
    );
  }

  Widget _buildCarousel() {
    final showVideoBadge = _hasVideo;

    return AspectRatio(
      aspectRatio: widget.aspectRatio,
      child: ClipRRect(
        borderRadius:
            widget.borderRadius ?? BorderRadius.circular(AppShape.r12),
        child: Stack(
          children: [
            // PageView carousel
            PageView.builder(
              controller: _pageController,
              itemCount: widget.media.length,
              onPageChanged: (index) {
                setState(() {
                  _currentIndex = index;
                });
              },
              itemBuilder: (context, index) {
                final item = widget.media[index];
                final isVideo = item.type == MediaType.video;

                // Only build video widget for current and adjacent pages
                // This prevents creating too many video players at once which causes buffer overflow
                if (isVideo && (index - _currentIndex).abs() > 1) {
                  return const SizedBox.shrink();
                }

                // Video render biasa
                if (isVideo) {
                  return _buildMediaItem(item, index);
                }

                // Image render (no limit needed for images)
                return _buildImageItem(item, index);
              },
            ),

            // Video badge at top-right corner
            if (showVideoBadge)
              Positioned(
                top: 8,
                right: 8,
                child: Container(
                  padding: const EdgeInsets.all(AppMetrics.p8),
                  decoration: BoxDecoration(
                    color: Theme.of(
                      context,
                    ).colorScheme.scrim.withValues(alpha: 0.7),
                    borderRadius: BorderRadius.circular(AppShape.r8),
                  ),
                  child: Icon(
                    Icons.play_circle_filled,
                    color: Theme.of(context).colorScheme.onPrimary,
                    size: AppIconSize.action,
                  ),
                ),
              ),

            // Indicators and counter
            CarouselIndicators(
              currentIndex: _currentIndex,
              totalItems: widget.media.length,
              showIndicators: widget.showIndicators,
              showCounter: true,
            ),
          ],
        ),
      ),
    );
  }

  void _handleImageTap(int index) {
    if (widget.onImageTapWithIndex != null) {
      widget.onImageTapWithIndex!(index);
    } else if (widget.onImageTap != null) {
      widget.onImageTap!();
    }
  }

  /// Build media item (video only)
  Widget _buildMediaItem(MediaEntity item, int index) {
    final mediaUrl = item.originalUrl;
    // This method is only used for videos
    // Use LayoutBuilder to get available height from AspectRatio
    return LayoutBuilder(
      builder: (context, constraints) {
        return CarouselVideoPlayer(
          videoUrl: mediaUrl,
          width: constraints.maxWidth,
          height: constraints.maxHeight,
          // Visibility-aware: only the current page initializes a
          // controller; adjacent pages stay on the poster mat.
          isActive: index == _currentIndex,
          // Image-renderable only: null when the video has no poster variant.
          posterUrl: item.thumbnailUrl,
          onFullscreenTap: () => _handleImageTap(
            index,
          ), // Custom fullscreen button opens MediaViewerWidget
        );
      },
    );
  }
}
