import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// VIDEO PREVIEW CROP CONTRACT (owner media law).
///
/// The preview frame is 4:5 and a PLAYING video fills it: portrait crops
/// top/bottom, landscape crops left/right — never letterboxed, never
/// stretched. The crop belongs to the video layer ONLY, so the playback
/// controls are laid out at the frame's own size and can never be scaled,
/// enlarged or clipped by it. Fullscreen keeps the source ratio and must not
/// inherit the preview crop.
///
/// Why a source contract: `VideoPlayerController.initialize()` needs a
/// platform implementation, so in the test harness every player falls into the
/// error mat before the crop layer builds (see `video_visibility_authority_test`
/// — "activating a player does not crash"). This test pins the exact
/// composition instead of pretending to render a texture.
void main() {
  final preview = File(
    'lib/shared/widgets/carousel_video_player.dart',
  ).readAsStringSync();
  final viewer = File(
    'lib/shared/widgets/media_viewer_video_player.dart',
  ).readAsStringSync();

  /// The crop method body only — everything between `_buildVideoLayer` and the
  /// next method declaration.
  String videoLayerSource() {
    final start = preview.indexOf('Widget _buildVideoLayer(');
    final end = preview.indexOf('Widget _buildLoadingMat(');
    expect(start, greaterThanOrEqualTo(0), reason: 'crop method is missing');
    expect(end, greaterThan(start));
    return preview.substring(start, end);
  }

  group('preview video layer', () {
    test('fills the frame with a cover crop of the source-ratio texture', () {
      final layer = videoLayerSource();
      expect(layer, contains('ClipRect('));
      expect(layer, contains('FittedBox('));
      expect(layer, contains('fit: BoxFit.cover'));
      // Uniform scaling of the real texture: no stretch, no second player.
      expect(layer, contains('VideoPlayer(controller)'));
    });

    test('the crop never contains the playback controls', () {
      expect(videoLayerSource(), isNot(contains('_CustomMaterialControls')));
      // Controls take the controller directly, so they can live outside the
      // cropped box without a player-package context.
      expect(preview, contains('required this.controller'));
      expect(preview, isNot(contains('ChewieController.of(')));
    });

    test('preview no longer delegates video + controls to one coupled box', () {
      expect(preview, isNot(contains('package:chewie/chewie.dart')));
      expect(preview, isNot(contains('Chewie(')));
      expect(preview, isNot(contains('ChewieController(')));
    });

    test('poster and playing state share the same fill law', () {
      expect(preview, contains('fit: BoxFit.cover'));
      expect(preview, isNot(contains('BoxFit.contain')));
    });
  });

  group('fullscreen', () {
    test('keeps the source ratio and never inherits the preview crop', () {
      expect(viewer, contains('Chewie('));
      expect(
        viewer,
        contains('aspectRatio: _videoPlayerController!.value.aspectRatio'),
      );
      expect(viewer, isNot(contains('FittedBox(')));
    });
  });
}
