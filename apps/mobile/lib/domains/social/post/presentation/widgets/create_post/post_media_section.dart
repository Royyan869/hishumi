import 'package:flutter/material.dart';
import 'package:hishumi/domains/social/post/presentation/models/selected_post_media.dart';
import 'package:hishumi/shared/widgets/media_preview.dart';

/// Widget that shows the live create-flow media preview
///
/// Displays the ordered selection (images/videos) with mixed reorder/delete.
/// Adding media stays with the composer toolbar (Gallery/Camera).
class PostMediaSection extends StatelessWidget {
  final List<SelectedPostMedia> selectedMedia;
  final Function(int, int) onMediaReorder;
  final Function(int) onMediaRemove;

  const PostMediaSection({
    super.key,
    required this.selectedMedia,
    required this.onMediaReorder,
    required this.onMediaRemove,
  });

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (selectedMedia.isNotEmpty) ...[
          MediaPreview(
            items: selectedMedia,
            onReorder: onMediaReorder,
            onRemove: onMediaRemove,
            imageHeight: selectedMediaTileHeight,
            imageWidth: selectedMediaTileWidth,
          ),
          const SizedBox(height: 16),
        ],
      ],
    );
  }
}
