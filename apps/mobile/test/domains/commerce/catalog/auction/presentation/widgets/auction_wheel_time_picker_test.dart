// Alarm-style auction time picker — behavioral widget proof.
//
// Drives the REAL scroll wheels (not a source-text assertion): selects dates by
// construction, scrolls hour/minute wheels, and verifies the dynamic bounds —
// the last day narrows the hour range, the last hour narrows the minute range
// exactly, the maximum minute is selectable, one minute past it is not, an
// out-of-range initial value is normalized, and the returned instant is the
// WIB -> UTC conversion.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_wheel_time_picker.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/utils/wib_time.dart';

Future<void> _pumpPicker(
  WidgetTester tester, {
  required int year,
  required int month,
  required int day,
  required int initialHour,
  required int initialMinute,
  required DateTime minUtc,
  required DateTime maxUtc,
  DateTime? basis,
  required List<DateTime?> values,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: Builder(
          builder: (context) => Center(
            child: ElevatedButton(
              onPressed: () async {
                values.add(
                  await showAuctionWheelTimePicker(
                    context,
                    year: year,
                    month: month,
                    day: day,
                    initialHour: initialHour,
                    initialMinute: initialMinute,
                    minUtc: minUtc,
                    maxUtc: maxUtc,
                    durationBasisUtc: basis,
                  ),
                );
              },
              child: const Text('open'),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.tap(find.text('open'));
  await tester.pumpAndSettle();
}

ListWheelScrollView _wheel(WidgetTester tester, int index) => tester
    .widget<ListWheelScrollView>(find.byType(ListWheelScrollView).at(index));

int _wheelCount(WidgetTester tester, int index) =>
    (_wheel(tester, index).childDelegate as ListWheelChildBuilderDelegate)
        .childCount!;

Future<void> _scrollTo(WidgetTester tester, int index, int item) async {
  final controller = _wheel(tester, index).controller;
  expect(controller, isA<FixedExtentScrollController>());
  (controller as FixedExtentScrollController).jumpToItem(item);
  await tester.pumpAndSettle();
}

Future<void> _confirm(WidgetTester tester) async {
  await tester.tap(find.text('Simpan'));
  await tester.pumpAndSettle();
}

/// Finder for the number [value] rendered inside wheel [wheelIndex] (the wheel
/// is built from `first .. first + count - 1`, so values are unique within it).
Finder _numberFinder(int wheelIndex, String value) => find
    .descendant(
      of: find.byType(ListWheelScrollView).at(wheelIndex),
      matching: find.text(value),
    )
    .first;

/// The [value] number's Text inside wheel [wheelIndex].
Text _numberText(WidgetTester tester, int wheelIndex, String value) =>
    tester.widget<Text>(_numberFinder(wheelIndex, value));

/// The STATIC selection-highlight overlay for wheel [wheelIndex]
/// (tree order: hour, then minute).
Finder _highlight(int wheelIndex) =>
    find.byKey(auctionWheelHighlightKey).at(wheelIndex);

Rect _wheelRect(WidgetTester tester, int wheelIndex) =>
    tester.getRect(find.byType(ListWheelScrollView).at(wheelIndex));

Rect _highlightRect(WidgetTester tester, int wheelIndex) =>
    tester.getRect(_highlight(wheelIndex));

void main() {
  // Fixed WIB calendar day under test.
  const y = 2026, m = 6, d = 15;

  testWidgets('last day narrows hours; last hour narrows minutes exactly', (
    tester,
  ) async {
    final values = <DateTime?>[];
    await _pumpPicker(
      tester,
      year: y,
      month: m,
      day: d,
      initialHour: 0,
      initialMinute: 0,
      minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
      maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
      values: values,
    );

    // Hours stop at the boundary hour (0..10 => 11 items)...
    expect(_wheelCount(tester, 0), 11);
    // ...but a non-boundary hour still offers every minute (0..59).
    expect(_wheelCount(tester, 1), 60);

    // Move to the boundary hour: the minute wheel narrows to 0..15 exactly.
    await _scrollTo(tester, 0, 10);
    expect(_wheelCount(tester, 1), 16);

    // Dial the maximum minute (15) and confirm.
    await _scrollTo(tester, 1, 15);
    await _confirm(tester);

    expect(
      values.single,
      WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
    );
  });

  testWidgets('one minute past the maximum cannot be selected', (tester) async {
    final values = <DateTime?>[];
    await _pumpPicker(
      tester,
      year: y,
      month: m,
      day: d,
      initialHour: 0,
      initialMinute: 0,
      minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
      maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
      values: values,
    );

    await _scrollTo(tester, 0, 10);
    // Only 0..15 exist; index 16 does not (would be minute 16).
    expect(_wheelCount(tester, 1), 16);
    // Try to overshoot: jumpToItem clamps at the last valid item.
    await _scrollTo(tester, 1, 99);
    await _confirm(tester);

    final result = values.single!;
    expect(
      result,
      WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
    );
    expect(
      result.isBefore(
        WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 16),
      ),
      isTrue,
      reason: 'a value past the maximum must never be offered',
    );
  });

  testWidgets('a non-boundary day offers the full 24h/60m range', (
    tester,
  ) async {
    final values = <DateTime?>[];
    await _pumpPicker(
      tester,
      year: y,
      month: m,
      day: d,
      initialHour: 0,
      initialMinute: 0,
      // Bounds on other days => this day is unconstrained.
      minUtc: WibTime.toUtc(year: y, month: m, day: d - 1, hour: 0, minute: 0),
      maxUtc: WibTime.toUtc(
        year: y,
        month: m,
        day: d + 1,
        hour: 23,
        minute: 59,
      ),
      values: values,
    );

    expect(_wheelCount(tester, 0), 24);
    expect(_wheelCount(tester, 1), 60);
    await _confirm(tester);
    expect(
      values.single,
      WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
    );
  });

  testWidgets('an out-of-range initial value is normalized to the bound', (
    tester,
  ) async {
    final values = <DateTime?>[];
    await _pumpPicker(
      tester,
      year: y,
      month: m,
      day: d,
      initialHour: 23,
      initialMinute: 59,
      minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
      maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
      values: values,
    );

    await _confirm(tester);
    expect(
      values.single,
      WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
      reason: 'the wheel must never open on an invalid time',
    );
  });

  testWidgets('changing the hour clamps a now-invalid minute', (tester) async {
    final values = <DateTime?>[];
    await _pumpPicker(
      tester,
      year: y,
      month: m,
      day: d,
      initialHour: 6,
      initialMinute: 45,
      minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
      maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
      values: values,
    );

    // Hour 6 allows every minute — pick a late one.
    expect(_wheelCount(tester, 1), 60);
    await _scrollTo(tester, 1, 45);
    // Move to the boundary hour: minute 45 is illegal and must be clamped.
    await _scrollTo(tester, 0, 10);
    expect(_wheelCount(tester, 1), 16);
    await _confirm(tester);
    expect(
      values.single,
      WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
    );
  });

  testWidgets('the 1-minute minimum is selectable', (tester) async {
    final values = <DateTime?>[];
    final basis = WibTime.toUtc(year: y, month: m, day: d, hour: 9, minute: 0);
    await _pumpPicker(
      tester,
      year: y,
      month: m,
      day: d,
      initialHour: 9,
      initialMinute: 0,
      minUtc: basis,
      maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 9, minute: 1),
      basis: basis,
      values: values,
    );

    // Same-day, same-hour window: hours {9}, minutes {0,1}.
    expect(_wheelCount(tester, 0), 1);
    expect(_wheelCount(tester, 1), 2);
    await _scrollTo(tester, 1, 1);
    expect(find.text('Durasi: 1 menit'), findsOneWidget);
    await _confirm(tester);
    expect(
      values.single,
      WibTime.toUtc(year: y, month: m, day: d, hour: 9, minute: 1),
    );
  });

  testWidgets('the duration preview updates as the wheels scroll', (
    tester,
  ) async {
    final values = <DateTime?>[];
    final basis = WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0);
    await _pumpPicker(
      tester,
      year: y,
      month: m,
      day: d,
      initialHour: 0,
      initialMinute: 0,
      minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
      maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 23, minute: 59),
      basis: basis,
      values: values,
    );

    expect(find.text('Durasi: 0 menit'), findsOneWidget);
    await _scrollTo(tester, 0, 2);
    await _scrollTo(tester, 1, 30);
    expect(find.text('Durasi: 2 jam 30 menit'), findsOneWidget);
    await _confirm(tester);
    expect(
      values.single,
      WibTime.toUtc(year: y, month: m, day: d, hour: 2, minute: 30),
    );
  });

  testWidgets('the returned instant is the WIB -> UTC conversion', (
    tester,
  ) async {
    final values = <DateTime?>[];
    await _pumpPicker(
      tester,
      year: y,
      month: m,
      day: d,
      initialHour: 10,
      initialMinute: 15,
      minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
      maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 23, minute: 59),
      values: values,
    );

    await _confirm(tester);
    // WIB 10:15 == UTC 03:15 (Asia/Jakarta is UTC+7, no DST) — computed
    // independently from the picker to catch any double conversion.
    expect(values.single, DateTime.utc(y, m, d, 3, 15));
  });

  group('selected-value highlight', () {
    testWidgets('the highlight is pinned at both wheel centres', (
      tester,
    ) async {
      final values = <DateTime?>[];
      await _pumpPicker(
        tester,
        year: y,
        month: m,
        day: d,
        initialHour: 10,
        initialMinute: 15,
        minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
        maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
        values: values,
      );

      // Exactly one STATIC highlight per wheel — no per-item field, no dupes.
      expect(find.byKey(auctionWheelHighlightKey), findsNWidgets(2));
      for (final wheelIndex in [0, 1]) {
        final wheel = _wheelRect(tester, wheelIndex);
        final highlight = _highlightRect(tester, wheelIndex);
        expect(highlight.center.dx, closeTo(wheel.center.dx, 0.5));
        expect(highlight.center.dy, closeTo(wheel.center.dy, 0.5));
        expect(highlight.height, 40);
      }
    });

    testWidgets('scrolling moves the numbers, never the highlight', (
      tester,
    ) async {
      final values = <DateTime?>[];
      await _pumpPicker(
        tester,
        year: y,
        month: m,
        day: d,
        initialHour: 0,
        initialMinute: 0,
        minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
        maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
        values: values,
      );

      final highlightBefore = _highlightRect(tester, 0);
      final minuteBefore = _highlightRect(tester, 1);
      final numberBefore = tester.getCenter(_numberFinder(0, '00')).dy;

      // One item of scroll: the number travelled through the wheel...
      await _scrollTo(tester, 0, 1);
      expect(
        tester.getCenter(_numberFinder(0, '00')).dy,
        lessThan(numberBefore),
      );
      // ...while both highlights stayed exactly where they were.
      expect(
        _highlightRect(tester, 0).top,
        closeTo(highlightBefore.top, 0.001),
      );
      expect(
        _highlightRect(tester, 0).center.dy,
        closeTo(highlightBefore.center.dy, 0.001),
      );
      expect(_highlightRect(tester, 1).top, closeTo(minuteBefore.top, 0.001));

      // A larger scroll still leaves the highlight pinned to the viewport centre.
      await _scrollTo(tester, 0, 5);
      expect(
        _highlightRect(tester, 0).top,
        closeTo(highlightBefore.top, 0.001),
      );
      expect(
        _highlightRect(tester, 0).center.dy,
        closeTo(_wheelRect(tester, 0).center.dy, 0.5),
      );
    });

    testWidgets('the separator is plain, outside the wheels and not dominant', (
      tester,
    ) async {
      final values = <DateTime?>[];
      await _pumpPicker(
        tester,
        year: y,
        month: m,
        day: d,
        initialHour: 10,
        initialMinute: 15,
        minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
        maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
        values: values,
      );

      final separator = find.text(':');
      expect(separator, findsOneWidget);
      // Never wrapped inside a wheel (so it can carry no highlight field).
      expect(
        find.ancestor(
          of: separator,
          matching: find.byType(ListWheelScrollView),
        ),
        findsNothing,
      );
      final style = tester.widget<Text>(separator).style!;
      // Dimmer than the active number (which is full-strength onSurface).
      expect(style.color!.a, lessThan(1.0));
      expect(style.fontWeight, FontWeight.w400);
    });

    testWidgets('the centred number is selected-styled; no per-item field', (
      tester,
    ) async {
      final values = <DateTime?>[];
      await _pumpPicker(
        tester,
        year: y,
        month: m,
        day: d,
        initialHour: 0,
        initialMinute: 0,
        minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
        maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
        values: values,
      );

      // The centred number is bright/bold; its neighbour is dimmer.
      expect(_numberText(tester, 0, '00').style!.fontWeight, FontWeight.w700);
      expect(_numberText(tester, 0, '01').style!.color!.a, lessThan(1.0));

      await _scrollTo(tester, 0, 1);

      // After snapping, the number now at the centre is the selected one...
      expect(_numberText(tester, 0, '01').style!.fontWeight, FontWeight.w700);
      expect(_numberText(tester, 0, '00').style!.color!.a, lessThan(1.0));
      // ...and the highlight is untouched at the centre.
      expect(
        _highlightRect(tester, 0).center.dy,
        closeTo(_wheelRect(tester, 0).center.dy, 0.5),
      );
      // No item carries its own highlight field (single overlay per wheel).
      expect(
        find.descendant(
          of: find.byType(ListWheelScrollView).at(0),
          matching: find.byType(Container),
        ),
        findsNothing,
      );
    });

    testWidgets('the centred number after snapping is what Simpan returns', (
      tester,
    ) async {
      final values = <DateTime?>[];
      await _pumpPicker(
        tester,
        year: y,
        month: m,
        day: d,
        initialHour: 0,
        initialMinute: 0,
        minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
        maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 23, minute: 59),
        values: values,
      );

      await _scrollTo(tester, 0, 2);
      await _scrollTo(tester, 1, 30);
      // The centre of BOTH wheels is the selected value...
      expect(_numberText(tester, 0, '02').style!.fontWeight, FontWeight.w700);
      expect(_numberText(tester, 1, '30').style!.fontWeight, FontWeight.w700);
      expect(
        _highlightRect(tester, 1).center.dy,
        closeTo(_wheelRect(tester, 1).center.dy, 0.5),
      );
      // ...and that is exactly the value the picker returns.
      await _confirm(tester);
      expect(
        values.single,
        WibTime.toUtc(year: y, month: m, day: d, hour: 2, minute: 30),
      );
    });

    testWidgets('the maximum bound still holds with the static highlight', (
      tester,
    ) async {
      final values = <DateTime?>[];
      await _pumpPicker(
        tester,
        year: y,
        month: m,
        day: d,
        initialHour: 0,
        initialMinute: 0,
        minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
        maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
        values: values,
      );

      await _scrollTo(tester, 0, 10);
      await _scrollTo(tester, 1, 99); // clamps at the last valid minute
      expect(_numberText(tester, 1, '15').style!.fontWeight, FontWeight.w700);
      expect(
        _highlightRect(tester, 1).center.dy,
        closeTo(_wheelRect(tester, 1).center.dy, 0.5),
      );
      await _confirm(tester);
      expect(
        values.single,
        WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
      );
    });

    testWidgets('WIB and duration previews are unchanged after styling', (
      tester,
    ) async {
      final values = <DateTime?>[];
      final basis = WibTime.toUtc(
        year: y,
        month: m,
        day: d,
        hour: 0,
        minute: 0,
      );
      await _pumpPicker(
        tester,
        year: y,
        month: m,
        day: d,
        initialHour: 2,
        initialMinute: 30,
        minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
        maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 23, minute: 59),
        basis: basis,
        values: values,
      );

      expect(
        find.text(
          WibTime.formatDateTime(
            WibTime.toUtc(year: y, month: m, day: d, hour: 2, minute: 30),
          ),
        ),
        findsOneWidget,
      );
      expect(find.text('Durasi: 2 jam 30 menit'), findsOneWidget);
    });

    testWidgets('the dialog lays out cleanly on a small mobile screen', (
      tester,
    ) async {
      await tester.binding.setSurfaceSize(const Size(320, 568));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final values = <DateTime?>[];
      await _pumpPicker(
        tester,
        year: y,
        month: m,
        day: d,
        initialHour: 10,
        initialMinute: 15,
        minUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 0, minute: 0),
        maxUtc: WibTime.toUtc(year: y, month: m, day: d, hour: 10, minute: 15),
        values: values,
      );

      expect(tester.takeException(), isNull);
      expect(find.byType(ListWheelScrollView), findsNWidgets(2));
      expect(find.text('Simpan'), findsOneWidget);
      expect(find.text('Batal'), findsOneWidget);
      expect(find.text('Pilih Waktu (WIB)'), findsOneWidget);
    });
  });
}
