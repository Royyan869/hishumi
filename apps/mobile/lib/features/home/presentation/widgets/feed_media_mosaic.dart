import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/widgets/media_tile.dart';

/// Canonical feed media mosaic — the single authority for rendering a feed
/// card's media list.
///
/// Layout by count (Facebook-style frame, koi-adapted) — arrangement and
/// order are fixed; every TILE is 4:5 under one shared frame:
/// - 1 → full 4:5 frame
/// - 2 → two 4:5 tiles side by side
/// - 3 → one big left + two stacked right
/// - 4+ → 2x2 grid, last tile overlays "+N"
///
/// Koi rules (locked, media law 2026-10-14):
/// - `cover` — every tile is fully filled, no letterbox mat; the fullscreen
///   viewer keeps `contain` so media stays fully visible.
/// - [MediaEntity.type] is the render authority: video tiles show a play
///   badge and never reach the image decoder. [MediaEntity.thumbnailUrl] is
///   image-renderable only, so a video without a thumbnail renders the play
///   mat instead of failing to decode its own media file.
/// - Backend CloudFront thumbnail is rendered as-is via [AppImage].
/// - Taps bubble to the enclosing card (navigation owns routing) unless
///   [onTileTap] is provided — surfaces that open a per-index viewer (e.g.
///   Comment) wire it; geometry is identical either way.
class FeedMediaMosaic extends StatelessWidget {
  final List<MediaEntity> media;

  /// Per-tile tap with the tapped media index. Null keeps the legacy
  /// bubble-up behaviour (feed cards).
  final ValueChanged<int>? onTileTap;

  const FeedMediaMosaic({super.key, required this.media, this.onTileTap});

  @override
  Widget build(BuildContext context) {
    if (media.isEmpty) return const SizedBox.shrink();
    final scheme = Theme.of(context).colorScheme;

    Widget frame = switch (media.length) {
      1 => _frame(_tile(context, 0)),
      2 => Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(child: _frame(_tile(context, 0))),
          const SizedBox(width: 2),
          Expanded(child: _frame(_tile(context, 1))),
        ],
      ),
      3 => Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(flex: 2, child: _frame(_tile(context, 0))),
          const SizedBox(width: 2),
          Expanded(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                _frame(_tile(context, 1)),
                const SizedBox(height: 2),
                _frame(_tile(context, 2)),
              ],
            ),
          ),
        ],
      ),
      _ => Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(child: _frame(_tile(context, 0))),
              const SizedBox(width: 2),
              Expanded(child: _frame(_tile(context, 1))),
            ],
          ),
          const SizedBox(height: 2),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(child: _frame(_tile(context, 2))),
              const SizedBox(width: 2),
              Expanded(
                child: _frame(_tile(context, 3, overflow: media.length - 4)),
              ),
            ],
          ),
        ],
      ),
    };

    if (media.length <= 1) return frame;

    return Stack(
      children: [
        frame,
        Positioned(
          right: 8,
          top: 8,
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
              '${media.length} media',
              style: context.typeRoles.labelMicro.copyWith(
                color: scheme.onPrimary,
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
        ),
      ],
    );
  }

  /// ONE tile frame for the whole mosaic: 4:5, the app's canonical media
  /// preview ratio. This is the file's ONLY ratio authority — a
  /// count-specific aspect rule must never come back.
  Widget _frame(Widget child) => AspectRatio(aspectRatio: 4 / 5, child: child);

  Widget _tile(BuildContext context, int index, {int overflow = 0}) {
    final scheme = Theme.of(context).colorScheme;
    final item = media[index];
    // [MediaEntity.thumbnailUrl] is image-renderable ONLY: a video without a
    // thumbnail variant resolves to null, never to the video file. Video tiles
    // therefore render the poster frame when one exists and the static play
    // mat when it does not — the mp4 never reaches the image decoder.
    final content = MediaTile(
      url: item.originalUrl,
      kind: item.type == MediaType.video ? MediaKind.video : MediaKind.image,
      thumbnailUrl: item.thumbnailUrl,
      status: item.status,
      blurhash: item.blurhash,
      fit: BoxFit.cover,
    );

    final Widget tile = overflow <= 0
        ? content
        : Stack(
            fit: StackFit.expand,
            children: [
              content,
              Container(
                color: scheme.scrim.withValues(alpha: 0.55),
                alignment: Alignment.center,
                child: Text(
                  '+$overflow',
                  style: context.typeRoles.titleProminent.copyWith(
                    color: scheme.onPrimary,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
            ],
          );

    final tap = onTileTap;
    if (tap == null) return tile;
    return GestureDetector(onTap: () => tap(index), child: tile);
  }
}
