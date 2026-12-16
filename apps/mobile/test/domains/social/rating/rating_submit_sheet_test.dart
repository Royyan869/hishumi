import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/social/rating/presentation/widgets/rating_submit_sheet.dart';

// CANONICAL RATING SUBMIT FORM TEST
//
// Locks the buyer→seller rating form contract:
// - stars 1-5 required before submit is enabled
// - comment optional; trimmed; empty → null (backend normalizes to nil)
// - no invented length cap (backend contract has none)
// - loading + double-submit prevention while the canonical submit is in flight
// - success closes the form; failure keeps it open with loading cleared

Widget _app(Widget home) => MaterialApp(
  localizationsDelegates: AppLocalizations.localizationsDelegates,
  supportedLocales: AppLocalizations.supportedLocales,
  locale: const Locale('id'),
  theme: AppTheme.lightTheme,
  home: Scaffold(body: home),
);

Future<void> _pumpHost(
  WidgetTester tester,
  Future<bool> Function(int, String?) onSubmit,
) async {
  await tester.pumpWidget(
    _app(
      Builder(
        builder: (context) => ElevatedButton(
          onPressed: () async {
            final ok = await RatingSubmitSheet.show(
              context: context,
              onSubmit: onSubmit,
            );
            if (context.mounted) {
              ScaffoldMessenger.of(
                context,
              ).showSnackBar(SnackBar(content: Text('RESULT:$ok')));
            }
          },
          child: const Text('OPEN'),
        ),
      ),
    ),
  );
}

Future<void> _openSheet(WidgetTester tester) async {
  await tester.tap(find.text('OPEN'));
  await tester.pumpAndSettle();
  expect(find.text('Beri Penilaian'), findsOneWidget);
}

ElevatedButton _submitButton(WidgetTester tester) =>
    tester.widget<ElevatedButton>(
      find.widgetWithText(ElevatedButton, 'Kirim Penilaian'),
    );

void main() {
  testWidgets('submit stays disabled until a star value is picked', (
    tester,
  ) async {
    await _pumpHost(tester, (rating, comment) async => true);
    await _openSheet(tester);

    expect(_submitButton(tester).onPressed, isNull);

    await tester.tap(find.byTooltip('3 bintang'));
    await tester.pump();

    expect(_submitButton(tester).onPressed, isNotNull);
  });

  testWidgets('five stars fit a 360dp screen without horizontal overflow', (
    tester,
  ) async {
    // Repro width from the field report: 360dp screen, p24 sheet gutters →
    // 312dp available for the star row. 48dp stars overflowed by 8dp.
    await tester.binding.setSurfaceSize(const Size(360, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await _pumpHost(tester, (rating, comment) async => true);
    await _openSheet(tester);

    for (var value = 1; value <= 5; value++) {
      expect(find.byTooltip('$value bintang'), findsOneWidget);
    }
    expect(find.byIcon(Icons.star_border), findsNWidgets(5));
    expect(
      tester.takeException(),
      isNull,
      reason: 'the five-star row must not overflow a 360dp screen',
    );

    // Selection still fills every star up to the tapped value.
    await tester.tap(find.byTooltip('4 bintang'));
    await tester.pump();
    expect(find.byIcon(Icons.star), findsNWidgets(4));
    expect(find.byIcon(Icons.star_border), findsOneWidget);
  });

  testWidgets('success submits exact values and closes the form', (
    tester,
  ) async {
    final calls = <String>[];
    await _pumpHost(tester, (rating, comment) async {
      calls.add('$rating|$comment');
      return true;
    });
    await _openSheet(tester);

    await tester.tap(find.byTooltip('4 bintang'));
    await tester.pump();
    await tester.enterText(find.byType(TextField), '  barang bagus  ');
    await tester.tap(find.widgetWithText(ElevatedButton, 'Kirim Penilaian'));
    await tester.pumpAndSettle();

    expect(calls, ['4|barang bagus']);
    expect(find.text('Beri Penilaian'), findsNothing);
    expect(find.text('RESULT:true'), findsOneWidget);
  });

  testWidgets('empty comment is normalized to null, not an empty string', (
    tester,
  ) async {
    final calls = <String>[];
    await _pumpHost(tester, (rating, comment) async {
      calls.add('$rating|${comment ?? '<null>'}');
      return true;
    });
    await _openSheet(tester);

    await tester.tap(find.byTooltip('5 bintang'));
    await tester.pump();
    await tester.enterText(find.byType(TextField), '   ');
    await tester.tap(find.widgetWithText(ElevatedButton, 'Kirim Penilaian'));
    await tester.pumpAndSettle();

    expect(calls, ['5|<null>']);
  });

  testWidgets('failure keeps the form open and clears loading', (tester) async {
    var callCount = 0;
    await _pumpHost(tester, (rating, comment) async {
      callCount++;
      return false;
    });
    await _openSheet(tester);

    await tester.tap(find.byTooltip('2 bintang'));
    await tester.pump();
    await tester.tap(find.widgetWithText(ElevatedButton, 'Kirim Penilaian'));
    await tester.pumpAndSettle();

    expect(callCount, 1);
    expect(find.text('Beri Penilaian'), findsOneWidget);
    expect(_submitButton(tester).onPressed, isNotNull);
    expect(find.text('RESULT:false'), findsNothing);
  });

  testWidgets('double-submit is prevented while the request is in flight', (
    tester,
  ) async {
    var callCount = 0;
    final release = Completer<void>();
    await _pumpHost(tester, (rating, comment) async {
      callCount++;
      await release.future;
      return true;
    });
    await _openSheet(tester);

    await tester.tap(find.byTooltip('5 bintang'));
    await tester.pump();

    // First tap starts the submit; the button swaps to a spinner.
    await tester.tap(find.widgetWithText(ElevatedButton, 'Kirim Penilaian'));
    await tester.pump();
    expect(callCount, 1);
    expect(find.byType(CircularProgressIndicator), findsOneWidget);

    // A second tap while in flight must not produce a second request.
    final button = find.widgetWithText(ElevatedButton, 'Kirim Penilaian');
    if (tester.any(button)) {
      await tester.tap(button, warnIfMissed: false);
      await tester.pump();
    }
    expect(callCount, 1);

    release.complete();
    await tester.pumpAndSettle();
    expect(callCount, 1);
    // Single success → sheet closed exactly once.
    expect(find.text('Beri Penilaian'), findsNothing);
    expect(find.text('RESULT:true'), findsOneWidget);
  });
}
