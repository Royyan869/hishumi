import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/create_discount_form/validity_section.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:intl/date_symbol_data_local.dart';

class _Harness {
  DateTime? picked;

  Future<void> open(WidgetTester tester, DateTime validUntil) async {
    await tester.pumpWidget(
      MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('en'),
        home: Scaffold(
          body: ValiditySection(
            validUntil: validUntil,
            onValidUntilChanged: (value) => picked = value,
          ),
        ),
      ),
    );

    await tester.tap(find.byIcon(Icons.event));
    await tester.pumpAndSettle();
    expect(find.byType(DatePickerDialog), findsOneWidget);
  }
}

void main() {
  setUpAll(() => initializeDateFormatting('id'));

  testWidgets('past calendar days are disabled in the shared picker', (
    tester,
  ) async {
    final today = DateUtils.dateOnly(DateTime.now());
    final harness = _Harness();
    await harness.open(tester, today);

    final picker = tester.widget<CalendarDatePicker>(
      find.byType(CalendarDatePicker),
    );
    expect(
      picker.firstDate,
      today,
      reason: 'the minimum date must be the local calendar day, not an instant',
    );
    expect(picker.firstDate.hour, 0);
    expect(picker.firstDate.minute, 0);

    if (today.day > 1) {
      final yesterday = today.subtract(const Duration(days: 1));
      final yesterdayCell = find.text('${yesterday.day}');
      expect(yesterdayCell, findsOneWidget);

      // The cell is disabled by firstDate. Tapping it must not move the
      // selection away from today.
      await tester.tap(yesterdayCell, warnIfMissed: false);
      await tester.pumpAndSettle();
    } else {
      // Today is the first day of the month, so the previous month is outside
      // the allowed range and its navigation control is disabled.
      final previousMonth = tester.widget<IconButton>(
        find.widgetWithIcon(IconButton, Icons.chevron_left),
      );
      expect(previousMonth.onPressed, isNull);
    }

    await tester.tap(find.text('OK').last);
    await tester.pumpAndSettle();

    expect(
      harness.picked,
      today,
      reason: 'a past date tap must not become the selected expiry date',
    );
  });

  testWidgets('today remains selectable', (tester) async {
    final today = DateUtils.dateOnly(DateTime.now());
    final tomorrow = today.add(const Duration(days: 1));
    final harness = _Harness();
    await harness.open(tester, tomorrow);

    if (tomorrow.month != today.month) {
      await tester.tap(find.byIcon(Icons.chevron_left));
      await tester.pumpAndSettle();
    }

    await tester.tap(find.text('${today.day}'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('OK').last);
    await tester.pumpAndSettle();

    expect(harness.picked, today);
  });

  testWidgets('a future calendar day remains selectable', (tester) async {
    final today = DateUtils.dateOnly(DateTime.now());
    final tomorrow = today.add(const Duration(days: 1));
    final harness = _Harness();
    await harness.open(tester, today);

    if (tomorrow.month != today.month) {
      await tester.tap(find.byIcon(Icons.chevron_right));
      await tester.pumpAndSettle();
    }

    await tester.tap(find.text('${tomorrow.day}'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('OK').last);
    await tester.pumpAndSettle();

    expect(harness.picked, tomorrow);
  });

  testWidgets('an expired stored date opens the picker at today', (
    tester,
  ) async {
    final today = DateUtils.dateOnly(DateTime.now());
    final expired = today.subtract(const Duration(days: 10));
    final harness = _Harness();
    await harness.open(tester, expired);

    final picker = tester.widget<CalendarDatePicker>(
      find.byType(CalendarDatePicker),
    );
    expect(picker.firstDate, today);
    expect(
      picker.initialDate,
      today,
      reason: 'edit mode must not present an already-expired date as selected',
    );

    await tester.tap(find.text('OK').last);
    await tester.pumpAndSettle();

    expect(harness.picked, today);
  });

  testWidgets('an existing far-future date remains the initial selection', (
    tester,
  ) async {
    final today = DateUtils.dateOnly(DateTime.now());
    final farFuture = today.add(const Duration(days: 400));
    final harness = _Harness();
    await harness.open(tester, farFuture);

    final picker = tester.widget<CalendarDatePicker>(
      find.byType(CalendarDatePicker),
    );
    expect(picker.firstDate, today);
    expect(picker.initialDate, farFuture);
    expect(
      picker.lastDate,
      farFuture,
      reason: 'edit mode must not shorten an existing far-future expiry',
    );

    await tester.tap(find.text('OK').last);
    await tester.pumpAndSettle();

    expect(harness.picked, farFuture);
  });
}
