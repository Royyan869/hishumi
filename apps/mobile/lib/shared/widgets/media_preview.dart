import 'package:flutter/material.dart';
import 'package:hishumi/domains/social/post/presentation/models/selected_post_media.dart';
import 'package:hishumi/shared/widgets/media_image_item.dart';
import 'package:hishumi/shared/widgets/media_video_item.dart';

/// Canonical selected-media tile for the Create Post form — ONE pair, ratio 4:5.
///
/// Owner law: every selected-media preview is a 4:5 portrait frame. Image
/// tiles fill the frame with `BoxFit.cover`; video tiles keep the same outer
/// frame and their existing duration/play preview. Height is the strip's
/// contract (the horizontal viewport cannot clip a taller thumbnail); width
/// follows from that height so the ratio cannot drift on one axis alone.
const double selectedMediaTileHeight = 120;
const double selectedMediaTileWidth = selectedMediaTileHeight * 4 / 5; // 96

/// Widget untuk preview media yang dipilih user
///
/// ONE ordered list ([items]) drives render, remove, and reorder — image and
/// video mix freely. List order is the published order (Task 14).
///
/// The preview is display-only: adding another file belongs to the Post
/// composer's toolbar (Gallery/Camera), which stays visible beside it. A
/// trailing add tile here would be a second entry point into the same picker.
class MediaPreview extends StatelessWidget {
  const MediaPreview({
    super.key,
    this.items = const [],
    this.onReorder,
    this.onRemove,
    this.showCoverBadge = true,
    this.imageHeight = selectedMediaTileHeight,
    this.imageWidth = selectedMediaTileWidth,
  });

  /// Canonical ordered selection — same list the submit handler uploads.
  final List<SelectedPostMedia> items;

  final void Function(int oldIndex, int newIndex)? onReorder;
  final void Function(int index)? onRemove;
  final bool showCoverBadge;
  final double imageHeight;
  final double imageWidth;

  @override
  Widget build(BuildContext context) {
    if (items.isEmpty) {
      return const SizedBox.shrink();
    }

    return SizedBox(height: imageHeight, child: _buildStrip());
  }

  Widget _buildStrip() {
    return ReorderableListView.builder(
      scrollDirection: Axis.horizontal,
      clipBehavior: Clip.none,
      buildDefaultDragHandles: true,
      itemCount: items.length,
      onReorder: onReorder ?? (_, _) {},
      itemBuilder: (context, index) {
        final item = items[index];
        final remove = onRemove != null ? () => onRemove!(index) : null;
        if (item.isVideo) {
          return MediaVideoItem(
            key: ValueKey(item.id),
            video: item.file,
            onRemove: remove,
            height: imageHeight,
            width: imageWidth,
          );
        }
        return MediaImageItem(
          key: ValueKey(item.id),
          image: item.file,
          index: index,
          onRemove: remove,
          showCoverBadge: showCoverBadge,
          height: imageHeight,
          width: imageWidth,
        );
      },
    );
  }
}
