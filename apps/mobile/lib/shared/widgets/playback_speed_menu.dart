import 'package:flutter/material.dart';
import 'package:video_player/video_player.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'app_bottom_sheet_actions.dart';

class PlaybackSpeedMenu {
  static const speeds = <double>[0.5, 0.75, 1.0, 1.25, 1.5, 2.0];

  static Future<void> show({
    required BuildContext context,
    required VideoPlayerController controller,
  }) {
    return AppBottomSheetActions.showActions<double>(
      context: context,
      title: context.l10n.mediaPlaybackSpeedTitle,
      showCancel: false,
      actions: actionsFor(
        current: controller.value.playbackSpeed,
        onSelected: (speed) async {
          try {
            await controller.setPlaybackSpeed(speed);
            if (context.mounted && controller.value.playbackSpeed == speed) {
              Navigator.of(context).pop();
            }
          } on Exception {
            return;
          }
        },
      ),
    );
  }

  static List<BottomSheetAction<double>> actionsFor({
    required double current,
    required Future<void> Function(double speed) onSelected,
  }) {
    return speeds
        .map(
          (speed) => BottomSheetAction<double>(
            title: '${speed}x',
            selected: (current - speed).abs() < 0.001,
            onPressed: () => onSelected(speed),
          ),
        )
        .toList();
  }
}
