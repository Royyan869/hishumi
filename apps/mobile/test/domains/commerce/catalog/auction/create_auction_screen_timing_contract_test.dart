import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// Canonical auction timing contract for the create screen:
/// start mode (now/scheduled in WIB) + an absolute WIB end time. Duration is
/// derived server-side; the rejected duration presets must never return.
void main() {
  test(
    'CreateAuctionScreen uses WIB start + absolute end, never duration presets',
    () {
      final source = File(
        'lib/domains/commerce/catalog/auction/presentation/screens/create_auction_screen.dart',
      ).readAsStringSync();

      // Start-mode selector present, defaulting to immediate start.
      expect(source, contains('_AuctionStartMode.now'));
      expect(source, contains('_AuctionStartMode.scheduled'));
      expect(source, contains('SegmentedButton<String>'));

      // Canonical free end-time picker; WIB -> UTC conversion is delegated to
      // the alarm-style wheel component (WibTime is its only zone authority).
      expect(source, contains('_pickEndTime'));
      expect(source, contains('_endAt'));
      expect(source, contains('showAuctionWheelTimePicker('));
      expect(source, contains('WibTime.formatDateTime('));
      expect(source, contains('AuctionTimingRules.validateEnd('));

      // Forbidden design: the duration-preset contract must stay dead.
      expect(source, isNot(contains('_DurationPreset')));
      expect(source, isNot(contains('_durationPresets')));
      expect(source, isNot(contains('_durationHours')));
      expect(source, isNot(contains('duration_hours')));
    },
  );

  test('create and relist use the alarm-style wheel, never the analog clock', () {
    final create = File(
      'lib/domains/commerce/catalog/auction/presentation/screens/create_auction_screen.dart',
    ).readAsStringSync();
    final relist = File(
      'lib/domains/commerce/catalog/auction/presentation/screens/seller_auction_relist_screen.dart',
    ).readAsStringSync();
    final wheel = File(
      'lib/domains/commerce/catalog/auction/presentation/widgets/auction_wheel_time_picker.dart',
    ).readAsStringSync();

    for (final source in [create, relist]) {
      // The analog Material clock is gone from both auction timing screens.
      expect(source, isNot(contains('showTimePicker')));
      expect(source, contains('showAuctionWheelTimePicker('));
      // Date still comes from the calendar.
      expect(source, contains('showDatePicker('));
    }

    // The wheel component is a real scroll wheel — never an analog dialog
    // hidden behind an adapter — and it owns the WIB -> UTC conversion.
    expect(wheel, contains('ListWheelScrollView'));
    expect(wheel, contains('WibTime.toUtc('));
    expect(wheel, contains('WibTime.formatDateTime('));
    expect(wheel, isNot(contains('showTimePicker')));
    expect(wheel, isNot(contains('CupertinoDatePicker')));
  });
}
