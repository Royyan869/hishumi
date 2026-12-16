import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/shared/widgets/playback_speed_menu.dart';

void main() {
  test('speed actions select controller value exactly once', () {
    final actions = PlaybackSpeedMenu.actionsFor(
      current: 1.5,
      onSelected: (_) async {},
    );

    expect(actions.where((action) => action.selected), hasLength(1));
    expect(actions.singleWhere((action) => action.selected).title, '1.5x');
  });

  test('speed selection applies through callback', () {
    double? selected;
    final actions = PlaybackSpeedMenu.actionsFor(
      current: 1.0,
      onSelected: (speed) async => selected = speed,
    );

    actions.singleWhere((action) => action.title == '1.5x').onPressed!();

    expect(selected, 1.5);
  });

  test('default speed selects 1.0x', () {
    final actions = PlaybackSpeedMenu.actionsFor(
      current: 1.0,
      onSelected: (_) async {},
    );

    expect(actions.singleWhere((action) => action.selected).title, '1.0x');
  });
}
