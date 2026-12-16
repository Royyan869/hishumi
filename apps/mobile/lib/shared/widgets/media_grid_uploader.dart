import 'dart:io';

import 'package:flutter/material.dart';
import 'package:hishumi/core/media/media_upload_config.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/shared/widgets/media_video_item.dart';
import 'package:hishumi/shared/widgets/selected_media_add_tile.dart';

/// Canonical commerce selected-media tile — ONE pair, ratio 4:5.
///
/// Owner law: selected-media attachment UI is a horizontal strip of 4:5
/// portrait tiles; image fills with `BoxFit.cover`; video keeps the same
/// outer frame and play badge. Height is the strip's contract; width follows
/// so the ratio cannot drift on one axis alone.
///
/// Geometry census: this file is locked to zero raw frozen extents — never
/// re-inline a width/height literal beside these names.
const double _tileHeight = 120;
const double _tileWidth = _tileHeight * 4 / 5; // 96 — w:h = 4:5

/// Horizontal gap between selected-media tiles. [ReorderableListView] has no
/// separator hook, so the strip's own item layout owns the gap — one value,
/// the same [AppMetrics.p8] the preview-only strips already use.
const double _tileGap = AppMetrics.p8;

/// Shared commerce media strip — foto+video, dipakai create for_sale & create
/// auction.
///
/// DEFERRED UPLOAD (creation lifecycle): picking NEVER touches S3. The strip
/// holds local [File]s in selection order; the shared CreationLifecycleManager
/// uploads them only after the user commits via Create/Publish.
class MediaGridUploader extends StatelessWidget {
  /// Canonical ordered local selection. List order == publish order.
  final List<File> localFiles;

  /// True when the file is a video (caller supplies detection so the strip
  /// stays free of upload policy).
  final bool Function(File file) isVideo;

  final void Function(File file) onMediaAdded;
  final void Function(int index) onMediaRemoved;
  final void Function(int oldIndex, int newIndex)? onMediaReordered;

  /// Cap policy for how many more items may be added.
  final MediaUploadConfig config;

  /// Optional override; when null the catalog hint is used.
  final String? emptyHint;

  const MediaGridUploader({
    super.key,
    required this.localFiles,
    required this.isVideo,
    required this.onMediaAdded,
    required this.onMediaRemoved,
    this.onMediaReordered,
    this.config = MediaUploadConfig.forCommerce,
    this.emptyHint,
  });

  Future<void> _openPicker(BuildContext context) async {
    final counts = MediaUploadOrchestrator.countsOfFiles(localFiles);
    final files = await MediaUploadOrchestrator.forCommerce().pickLocalFiles(
      context: context,
      current: counts,
    );
    if (files.isEmpty) return;
    for (final f in files) {
      onMediaAdded(f);
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final counts = MediaUploadOrchestrator.countsOfFiles(localFiles);
    final canAdd = config.remainingTotalFor(counts) > 0;
    if (localFiles.isEmpty) {
      return GestureDetector(
        onTap: () => _openPicker(context),
        child: Container(
          padding: const EdgeInsets.symmetric(vertical: AppMetrics.p32),
          decoration: BoxDecoration(
            color: scheme.surfaceContainerHighest,
            borderRadius: BorderRadius.circular(AppShape.r12),
            border: Border.all(color: scheme.outlineVariant),
          ),
          child: Center(
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Icon(
                  Icons.add_photo_alternate,
                  size: AppIconSize.display,
                  color: scheme.onSurfaceVariant,
                ),
                const SizedBox(height: 8),
                Text(
                  emptyHint ?? context.l10n.mediaPickHint,
                  style: TextStyle(color: scheme.onSurface),
                ),
                Text(
                  context.l10n.mediaMinimumOne,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ),
      );
    }
    return SizedBox(
      height: _tileHeight,
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Expanded(
            child: ReorderableListView.builder(
              scrollDirection: Axis.horizontal,
              buildDefaultDragHandles: true,
              itemCount: localFiles.length,
              onReorder: (oldIndex, newIndex) {
                if (onMediaReordered == null) return;
                var target = newIndex;
                if (oldIndex < target) target--;
                onMediaReordered!(oldIndex, target);
              },
              itemBuilder: (context, index) {
                final file = localFiles[index];
                final video = isVideo(file);
                // Key without index: reorder must not re-identify tiles by slot.
                final key = ValueKey('media-${file.path}');
                if (video) {
                  // ONE video renderer shared with Create Post: it owns the
                  // controller lifecycle, frame preview, duration badge,
                  // remove control, and its own p8 trailing margin.
                  return MediaVideoItem(
                    key: key,
                    video: file,
                    onRemove: () => onMediaRemoved(index),
                    height: _tileHeight,
                    width: _tileWidth,
                  );
                }
                return Padding(
                  key: key,
                  padding: const EdgeInsets.only(right: _tileGap),
                  child: SizedBox(
                    width: _tileWidth,
                    height: _tileHeight,
                    child: Stack(
                      fit: StackFit.expand,
                      children: [
                        ClipRRect(
                          borderRadius: BorderRadius.circular(AppShape.r8),
                          child: Image.file(
                            file,
                            fit: BoxFit.cover,
                            errorBuilder: (_, _, _) =>
                                const Icon(Icons.broken_image),
                          ),
                        ),
                        Positioned(
                          top: 4,
                          right: 4,
                          child: GestureDetector(
                            onTap: () => onMediaRemoved(index),
                            child: Container(
                              padding: const EdgeInsets.all(AppMetrics.p4),
                              decoration: BoxDecoration(
                                color: scheme.scrim.withValues(alpha: 0.54),
                                shape: BoxShape.circle,
                              ),
                              child: Icon(
                                Icons.close,
                                size: AppIconSize.inlineGlyph,
                                color: scheme.onPrimary,
                                semanticLabel: context.l10n.mediaRemoveSemantic,
                              ),
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                );
              },
            ),
          ),
          // Trailing add only while the commerce budget still has room.
          if (canAdd)
            SelectedMediaAddTile(
              width: _tileWidth,
              height: _tileHeight,
              onTap: () => _openPicker(context),
            ),
        ],
      ),
    );
  }
}
