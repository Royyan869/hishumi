import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

String _source(String path) => File(path).readAsStringSync();

void main() {
  test('carousel uses canonical speed menu', () {
    final source = _source('lib/shared/widgets/carousel_video_player.dart');

    expect(
      source,
      contains(
        'PlaybackSpeedMenu.show(context: context, controller: controller)',
      ),
    );
  });

  test(
    'fullscreen viewer uses canonical menu and guards captured controller',
    () {
      final source = _source(
        'lib/shared/widgets/media_viewer_video_player.dart',
      );

      expect(source, contains('PlaybackSpeedMenu.show('));
      expect(
        source,
        contains(
          'PlaybackSpeedMenu.show(context: context, controller: controller)',
        ),
      );
    },
  );

  test('carousel keeps controller on inactive transition', () {
    final source = _source('lib/shared/widgets/carousel_video_player.dart');

    expect(source, contains('if (!widget.isActive && oldWidget.isActive)'));
    expect(source, contains('_videoPlayerController?.pause();'));
    expect(
      source,
      isNot(
        contains('_disposeControllers();\n      }\n    }\n    // Page left'),
      ),
    );
  });

  test('preview player has no competing speed UI to disable', () {
    // The preview player composes its own controls over the cropped video
    // layer (no Chewie), so there is no second speed menu in play. Only the
    // fullscreen player still owns a Chewie speed setting.
    final preview = _source('lib/shared/widgets/carousel_video_player.dart');
    expect(preview, isNot(contains('allowPlaybackSpeedChanging')));
    expect(preview, isNot(contains('Chewie')));

    final viewer = _source('lib/shared/widgets/media_viewer_video_player.dart');
    expect(viewer, contains('allowPlaybackSpeedChanging: false'));
  });
}
