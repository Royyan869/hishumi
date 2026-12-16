import 'package:flutter/material.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/shared/domain/media_status.dart';

import 'media_tile.dart';

/// Canonical attachment-tile geometry for deferred composers — ONE pair, ratio 4:5.
///
/// Owner law: every selected-media preview is a 4:5 portrait frame. The strip's
/// height IS the tile's height (the horizontal viewport cannot clip a taller
/// thumbnail), and the width follows from that height so the ratio cannot drift
/// on one axis alone. Image tiles fill the frame with `BoxFit.cover`; video
/// tiles keep the same frame and their play indicator.
///
/// This was previously a single square `_tileExtent = 72` spelled beside every
/// width/height. Re-inlining either number here lets the geometry census count
/// the disease again. When the foundation grows a media-size role beside
/// `AppIconSize`, migrate this pair there in one move.
const double _tileHeight = 80;
const double _tileWidth = _tileHeight * 4 / 5; // 64 — w:h = 4:5

/// Pending media preview for deferred-upload composers — ONE widget for comment
/// and chat.
///
/// Every file carries its own lifecycle, so the batch tells the truth file by
/// file: which one is uploading (and how far), which already made it to S3, and
/// which failed. A failure on file 3 of 5 is visible as file 3's problem, and
/// the retry re-runs only the files that have no URL/asset yet.
///
/// The files are local until they upload, so removing one before it starts
/// costs nothing and abandoning the draft leaves no orphan object behind.
///
/// The strip is preview-only: adding another file belongs to the composer's `+`
/// action, which stays visible beside it. A trailing add tile here would be a
/// second entry point into the exact same attach sheet.
class PendingMediaStrip extends StatelessWidget {
  final List<MediaPendingItem> items;

  /// Removing a file is only offered while it has not started uploading: an
  /// in-flight PUT must not have the ground removed from under it.
  final void Function(int index) onRemove;

  /// Retries the failed files. Nothing is uploaded twice — the loop skips items
  /// that already hold a URL or asset id.
  final VoidCallback? onRetry;

  const PendingMediaStrip({
    super.key,
    required this.items,
    required this.onRemove,
    this.onRetry,
  });

  @override
  Widget build(BuildContext context) {
    if (items.isEmpty) return const SizedBox.shrink();
    final scheme = Theme.of(context).colorScheme;
    return SizedBox(
      height: _tileHeight,
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Expanded(
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              itemCount: items.length,
              separatorBuilder: (_, _) => const SizedBox(width: AppMetrics.p8),
              itemBuilder: (context, i) {
                final item = items[i];
                final file = item.file;
                final isVideo = item.isVideo;
                final uploading = item.phase == MediaUploadPhase.uploading;
                final failed = item.phase == MediaUploadPhase.failed;
                final done = item.phase == MediaUploadPhase.uploaded;
                return SizedBox(
                  key: ValueKey('pending-media-tile-$i'),
                  width: _tileWidth,
                  height: _tileHeight,
                  child: Stack(
                    fit: StackFit.expand,
                    children: [
                      ClipRRect(
                        borderRadius: BorderRadius.circular(AppShape.r8),
                        // ONE media renderer for local files too: the same
                        // tile the optimistic bubble uses. This strip owns the
                        // pre-send lifecycle overlays, not the media visual.
                        child: MediaTile(
                          url: '',
                          localPath: file.path,
                          kind: isVideo ? MediaKind.video : MediaKind.image,
                          status: failed
                              ? MediaProcessingStatus.failed
                              : MediaProcessingStatus.ready,
                          playIconSize: AppIconSize.header,
                        ),
                      ),
                      if (!uploading)
                        Positioned(
                          top: 2,
                          right: 2,
                          child: GestureDetector(
                            onTap: () => onRemove(i),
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
                      // Per-file state — the batch never hides which file is in flight.
                      if (uploading) ...[
                        Positioned(
                          left: 0,
                          right: 0,
                          bottom: 0,
                          child: ClipRRect(
                            borderRadius: BorderRadius.only(
                              bottomLeft: Radius.circular(AppShape.r8),
                              bottomRight: Radius.circular(AppShape.r8),
                            ),
                            child: LinearProgressIndicator(
                              // Indeterminate until the PUT reports its first byte count.
                              value: item.progress <= 0 ? null : item.progress,
                              minHeight: 4,
                            ),
                          ),
                        ),
                        if (item.progress > 0)
                          Positioned(
                            right: 4,
                            bottom: 6,
                            child: Text(
                              '${(item.progress * 100).round()}%',
                              style: context.typeRoles.labelMicro.copyWith(
                                color: scheme.onPrimary,
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                          ),
                      ] else if (failed)
                        GestureDetector(
                          onTap: onRetry,
                          child: Container(
                            width: _tileWidth,
                            height: _tileHeight,
                            decoration: BoxDecoration(
                              color: scheme.error.withValues(alpha: 0.72),
                              borderRadius: BorderRadius.circular(AppShape.r8),
                            ),
                            child: Column(
                              mainAxisSize: MainAxisSize.min,
                              mainAxisAlignment: MainAxisAlignment.center,
                              children: [
                                Icon(
                                  Icons.error_outline,
                                  size: AppIconSize.action,
                                  color: scheme.onError,
                                ),
                                Text(
                                  context.l10n.chatRetryLower,
                                  style: context.typeRoles.labelMicro.copyWith(
                                    color: scheme.onError,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        )
                      else if (done)
                        Positioned(
                          right: 4,
                          bottom: 4,
                          child: Icon(
                            Icons.check_circle,
                            size: AppIconSize.inlineGlyph,
                            color: scheme.primary,
                          ),
                        ),
                    ],
                  ),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}
