// SAFE-AREA-18 — REPORT SUBMISSION SCREEN: BOTTOM-INSET GEOMETRY
// (BAR REGIME, 2A.1).
//
// Locks the invariant on the `/report` submission surface after the 2A.1
// convergence (Submit CTA moved from the body SingleChildScrollView into
// Scaffold.bottomNavigationBar):
//   * the Submit CTA lives in [BottomActionBar] and is visible WITHOUT
//     scrolling — it is the ONE persistent completion CTA;
//   * the body scroll carries NO CTA and NO SafeArea of its own — the bar
//     owns the bottom inset exactly once;
//   * the CTA consumes the REAL, LIVE inset: 0 → 24 → 34 → 48 moves it 1:1;
//   * at every non-zero inset the CTA stays OUTSIDE the system navigation
//     region (`cta bottom <= surface bottom - inset`);
//   * the keyboard stays the bar's business (self-lift): open → CTA clears
//     the keyboard exactly once, closed → restores system-inset geometry;
//   * on a short viewport the form still pumps with no overflow and the CTA
//     stays hittable.
//
// RENDER-BASED on purpose: every number comes from the actual rendered
// screen under injected window metrics — never a source string, never a bare
// `find.byType(SafeArea)` presence check.
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/system/report/domain/entities/entities.dart';
import 'package:hishumi/domains/system/report/presentation/screens/report_submission_screen.dart';
import 'package:hishumi/shared/widgets/bottom_action_bar.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Submit CTA label (kept exact so the finder binds to the real button).
const String _ctaLabel = 'Kirim Laporan';

Widget _app() => ProviderScope(
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: const ReportSubmissionScreen(
      targetId: 'target-1',
      targetType: ReportTargetType.post,
      targetTitle: 'Target title',
    ),
  ),
);

/// Window metrics for the TEST VIEW (physical pixels, like a device).
///
/// Platform semantics: `padding` is whatever `viewInsets` (the keyboard) has
/// NOT consumed of `viewPadding` — an open keyboard zeroes the bottom padding
/// exactly like Android does, so the SafeArea yields to it.
void _setWindowInsets(
  WidgetTester tester, {
  double systemBottom = 0,
  double keyboard = 0,
}) {
  final double dpr = tester.view.devicePixelRatio;
  tester.view.padding = FakeViewPadding(
    bottom: math.max(0.0, systemBottom - keyboard) * dpr,
  );
  tester.view.viewPadding = FakeViewPadding(bottom: systemBottom * dpr);
  tester.view.viewInsets = FakeViewPadding(bottom: keyboard * dpr);
}

/// Bottom of the Scaffold surface (600 in the default test view).
double _surfaceBottom(WidgetTester tester) =>
    tester.getRect(find.byType(Scaffold)).bottom;

/// Bottom edge of the bar-rendered Submit CTA.
double _ctaBottom(WidgetTester tester) =>
    tester.getBottomRight(find.widgetWithText(ElevatedButton, _ctaLabel)).dy;

void main() {
  testWidgets('the Submit CTA lives in the bottom bar: visible without scroll, '
      'single, no body CTA, no body SafeArea', (tester) async {
    addTearDown(tester.view.reset);
    _setWindowInsets(tester, systemBottom: 0);
    await tester.pumpWidget(_app());
    await tester.pumpAndSettle();

    // ONE persistent CTA, rendered by the bar — no scrolling required.
    expect(
      find.byType(BottomActionBar),
      findsOneWidget,
      reason: 'the Submit CTA must live in BottomActionBar',
    );
    expect(
      tester.widget<Scaffold>(find.byType(Scaffold)).bottomNavigationBar,
      isA<BottomActionBar>(),
      reason: 'the bar must mount via Scaffold.bottomNavigationBar',
    );
    expect(
      find.widgetWithText(ElevatedButton, _ctaLabel),
      findsOneWidget,
      reason:
          'the Submit CTA must be visible without scrolling to the form end',
    );

    // No second completion path: the body scroll carries no CTA.
    final Finder scroll = find.byType(SingleChildScrollView);
    expect(scroll, findsOneWidget, reason: 'body scroll view not found');
    expect(
      find.descendant(of: scroll, matching: find.byType(ElevatedButton)),
      findsNothing,
      reason: 'the body scroll must carry no CTA beside the bar',
    );
    expect(
      find.descendant(of: scroll, matching: find.byType(FilledButton)),
      findsNothing,
      reason: 'the body scroll must carry no CTA beside the bar',
    );

    // Exactly-once inset ownership: no SafeArea wraps the body scroll —
    // the bar is the ONE bottom-inset authority.
    expect(
      find.ancestor(of: scroll, matching: find.byType(SafeArea)),
      findsNothing,
      reason:
          'no SafeArea may wrap the body scroll view — the bar alone '
          'owns the bottom inset',
    );
  });

  testWidgets(
    'system inset 0 → 24/34/48: the bar reaches the surface bottom and the '
    'Submit CTA follows the LIVE inset 1:1',
    (tester) async {
      addTearDown(tester.view.reset);
      _setWindowInsets(tester, systemBottom: 0);
      await tester.pumpWidget(_app());
      await tester.pumpAndSettle();

      final double surface = _surfaceBottom(tester);
      final double cta0 = _ctaBottom(tester);

      for (final double inset in const <double>[24, 34, 48]) {
        _setWindowInsets(tester, systemBottom: inset);
        await tester.pumpAndSettle();

        // The bar IS the bottom surface at every inset.
        expect(
          tester.getRect(find.byType(BottomActionBar)).bottom,
          closeTo(surface, 0.01),
          reason: 'the bar must reach the surface bottom at inset $inset',
        );

        final double cta = _ctaBottom(tester);
        expect(
          cta,
          closeTo(cta0 - inset, 0.01),
          reason:
              'the Submit CTA did not follow the live system inset $inset: '
              'bottom $cta, expected ${cta0 - inset}',
        );
        expect(
          cta,
          lessThanOrEqualTo(surface - inset + 0.01),
          reason:
              'the Submit CTA entered the system navigation region at '
              'inset $inset (bottom $cta, region starts ${surface - inset})',
        );
      }
    },
  );

  testWidgets('keyboard 300: the bar self-lifts the CTA exactly once, closing '
      'restores the system-inset geometry', (tester) async {
    addTearDown(tester.view.reset);
    _setWindowInsets(tester, systemBottom: 0);
    await tester.pumpWidget(_app());
    await tester.pumpAndSettle();

    final double surface = _surfaceBottom(tester);
    final double cta0 = _ctaBottom(tester);

    // Keyboard opens on top of system inset 34: the bar rises by its own
    // inset padding (the framework never lifts bottomNavigationBar), the
    // body carries no second reservation. SafeArea yields to the keyboard
    // (bottom padding zeroes exactly like Android).
    _setWindowInsets(tester, systemBottom: 34, keyboard: 300);
    await tester.pumpAndSettle();

    final double kbCta = _ctaBottom(tester);
    expect(
      kbCta,
      lessThanOrEqualTo(surface - 300 + 0.01),
      reason: 'the Submit CTA was pushed under the keyboard',
    );
    expect(
      kbCta,
      closeTo(cta0 - 300, 0.01),
      reason:
          'the bar must self-lift exactly once with the keyboard open '
          '(got $kbCta, expected ${cta0 - 300}) — a duplicate reservation '
          'would park it higher',
    );

    // Keyboard closes → back to the live system-inset geometry (inset 34);
    // a keyboard-sized gap must not survive.
    _setWindowInsets(tester, systemBottom: 34, keyboard: 0);
    await tester.pumpAndSettle();
    expect(
      _ctaBottom(tester),
      closeTo(cta0 - 34, 0.01),
      reason:
          'after the keyboard closed the CTA must rest at the inset-0 '
          'position minus the live inset 34 — a stale gap survives here',
    );
  });

  // Short HEIGHT (width stays canonical): forces the scroll regime and
  // proves the CTA never depends on reaching the scroll end. NOTE: 360-wide
  // viewports trip a PRE-EXISTING field-composition overflow in
  // ReportDescriptionField's label/counter Row
  // (report_description_field.dart:48, verified 2026-10-12, untouched by
  // 2A.1) — that defect belongs to Tahap 2B (field/textarea scope), so this
  // test does not widen its scope to cover it.
  testWidgets('short viewport: no overflow and the CTA stays hittable', (
    tester,
  ) async {
    addTearDown(tester.view.reset);
    await tester.binding.setSurfaceSize(const Size(800, 500));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    _setWindowInsets(tester, systemBottom: 24);
    await tester.pumpWidget(_app());
    await tester.pumpAndSettle();

    expect(
      tester.takeException(),
      isNull,
      reason: 'layout overflow on a short viewport',
    );
    // Fully inside the surface (never clipped under the system region or
    // the keyboard-less viewport edge)...
    final Rect surface = tester.getRect(find.byType(Scaffold));
    final Rect ctaRect = tester.getRect(
      find.widgetWithText(ElevatedButton, _ctaLabel),
    );
    expect(
      ctaRect.top >= surface.top &&
          ctaRect.bottom <= surface.bottom &&
          ctaRect.left >= surface.left &&
          ctaRect.right <= surface.right,
      isTrue,
      reason:
          'the Submit CTA must be fully visible (rect $ctaRect vs '
          'surface $surface)',
    );
    // ...and really hittable: the ungated tap lands (disabled with no
    // reason chosen, so nothing submits) with no exception.
    await tester.tap(find.widgetWithText(ElevatedButton, _ctaLabel));
    await tester.pumpAndSettle();
    expect(
      find.byType(ReportSubmissionScreen),
      findsOneWidget,
      reason: 'a disabled tap must not submit or leave the screen',
    );
    expect(tester.takeException(), isNull);
  });
}
