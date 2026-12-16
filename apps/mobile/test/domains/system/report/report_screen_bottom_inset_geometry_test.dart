// SAFE-AREA-26 — REPORT SCREEN (route): BOTTOM-INSET GEOMETRY CONTRACT
// (BAR REGIME, 2A.1).
//
// `ReportScreen` is the ONE `/report` route destination and owns two branches:
//
//   * VALID branch — parses the target and renders the canonical
//     [ReportSubmissionScreen]. Since 2A.1 that screen's Submit CTA lives in
//     [BottomActionBar] (Scaffold.bottomNavigationBar), which is the ONE
//     inset authority THROUGH this route: the route adds no `SafeArea`/
//     clearance of its own (it returns the screen directly), and the body
//     scroll carries neither CTA nor SafeArea. Geometry: through the route
//     the Submit CTA is visible without scrolling, still follows the LIVE
//     system inset 0 → 24 → 34 → 48, and never enters the system region.
//
//   * INVALID branch — unparsable target: a single centered, non-scrollable
//     message with no bottom-anchored content. Contract: that message never
//     enters the system navigation region at any inset (0/24/34/48) in the
//     phone-portrait or short-landscape regime, and lays out without
//     exceptions. There is deliberately NO `SafeArea` here: measured, the
//     centered content clears the system region by design geometry alone, so
//     an inset authority would be a workaround without a defect (SAFE-AREA-26
//     root cause G). This test locks that invariant — it fails if the message
//     is ever anchored into the system region.
//
// RENDER-BASED on purpose: every number comes from the actual rendered route
// under injected window metrics — never a source string, never a bare
// `find.byType(SafeArea)` presence check on its own.
//
// VIEWPORT REGIMES: the valid branch runs on the default test view (800×600)
// and short landscape (640×360). It is NOT run at 393 px portrait here:
// `ReportDescriptionField`'s label `Row` overflows under the test box font
// below ~522 px width — a HORIZONTAL, non-safe-area finding reported and left
// out of scope by SAFE-AREA-26 (see the audit report). The invalid branch has
// no such content and runs at 393×852 portrait.
//
// KEYBOARD: the valid branch's keyboard contract (bar self-lift exactly
// once, restore to system-inset geometry) is owned and locked by the
// bar-regime keyboard test in
// `report_submission_bottom_inset_geometry_test.dart` on the identical bar
// tree. The invalid branch has no text input — keyboard regime N/A.
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/system/report/presentation/screens/report_screen.dart';
import 'package:hishumi/shared/widgets/bottom_action_bar.dart';
import 'package:hishumi/generated/app_localizations.dart';

const String _invalidMsg = 'Tidak dapat memuat informasi laporan';
const String _ctaLabel = 'Kirim Laporan';

Widget _app(Widget home) => ProviderScope(
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: home,
  ),
);

Widget _validRoute() => _app(
  const ReportScreen(
    targetType: 'post',
    targetId: 'target-1',
    targetTitle: 'Target title',
  ),
);

Widget _invalidRoute() => _app(const ReportScreen());

/// Window metrics for the TEST VIEW (physical pixels, like a device).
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

double _surfaceBottom(WidgetTester tester) =>
    tester.getRect(find.byType(Scaffold)).bottom;

double _ctaBottom(WidgetTester tester) =>
    tester.getBottomRight(find.widgetWithText(ElevatedButton, _ctaLabel)).dy;

/// Bottom edge of the invalid-branch message INCLUDING its design `p24`
/// padding — the content box that must stay out of the system region.
double _msgBoxBottom(WidgetTester tester) {
  final Finder padding = find.ancestor(
    of: find.textContaining(_invalidMsg),
    matching: find.byType(Padding),
  );
  return tester.getRect(padding.first).bottom;
}

void main() {
  group(
    'VALID route branch — the route may not change the inset authority',
    () {
      testWidgets(
        'no SafeArea wraps the body scroll through the route — the bar '
        'owns the inset',
        (tester) async {
          addTearDown(tester.view.reset);
          _setWindowInsets(tester, systemBottom: 34);
          await tester.pumpWidget(_validRoute());
          await tester.pumpAndSettle();

          // Structure check SUPPLEMENTARY to the geometry below: since 2A.1
          // the bar is the ONE bottom-inset authority — a SafeArea around
          // the scroll would be a duplicate reservation. The AppBar's
          // framework `SafeArea(bottom: false)` wraps only the app bar,
          // never the scroll view, so it is not counted.
          expect(
            find.ancestor(
              of: find.byType(SingleChildScrollView),
              matching: find.byType(SafeArea),
            ),
            findsNothing,
            reason:
                'no SafeArea may wrap the body scroll view of the route — '
                'the bar alone owns the bottom inset',
          );
          expect(
            find.byType(BottomActionBar),
            findsOneWidget,
            reason:
                'the Submit CTA must reach the route inside BottomActionBar',
          );
          expect(
            find.widgetWithText(ElevatedButton, _ctaLabel),
            findsOneWidget,
            reason: 'the Submit CTA must be visible without scrolling',
          );
        },
      );

      testWidgets(
        'inset 0 → 24/34/48: the Submit CTA follows the LIVE inset 1:1 '
        'and never enters the system region (default 800×600 view)',
        (tester) async {
          addTearDown(tester.view.reset);
          _setWindowInsets(tester, systemBottom: 0);
          await tester.pumpWidget(_validRoute());
          await tester.pumpAndSettle();

          final double surface = _surfaceBottom(tester);
          final double cta0 = _ctaBottom(tester);

          for (final double inset in const <double>[24, 34, 48]) {
            _setWindowInsets(tester, systemBottom: inset);
            await tester.pumpAndSettle();
            final double cta = _ctaBottom(tester);

            expect(
              cta,
              closeTo(cta0 - inset, 0.01),
              reason:
                  'the Submit CTA did not follow the live inset $inset '
                  'through the route (got $cta, expected ${cta0 - inset})',
            );
            expect(
              cta,
              lessThanOrEqualTo(surface - inset + 0.01),
              reason:
                  'the Submit CTA entered the system region at inset '
                  '$inset',
            );
          }
        },
      );

      testWidgets('short landscape 640×360: same contract', (tester) async {
        addTearDown(tester.view.reset);
        tester.view.physicalSize = const Size(640, 360);
        tester.view.devicePixelRatio = 1.0;
        _setWindowInsets(tester, systemBottom: 0);
        await tester.pumpWidget(_validRoute());
        await tester.pumpAndSettle();

        final double surface = _surfaceBottom(tester);
        final double cta0 = _ctaBottom(tester);

        for (final double inset in const <double>[24, 34, 48]) {
          _setWindowInsets(tester, systemBottom: inset);
          await tester.pumpAndSettle();
          final double cta = _ctaBottom(tester);
          expect(
            cta,
            closeTo(cta0 - inset, 0.01),
            reason:
                'the Submit CTA did not follow the live inset $inset '
                'in the short regime (got $cta, expected ${cta0 - inset})',
          );
          expect(
            cta,
            lessThanOrEqualTo(surface - inset + 0.01),
            reason:
                'the Submit CTA entered the system region at inset '
                '$inset in the short regime',
          );
        }
      });
    },
  );

  group(
    'INVALID route branch — the centered message stays out of the system region',
    () {
      testWidgets('phone portrait 393×852, insets 0/24/34/48', (tester) async {
        addTearDown(tester.view.reset);
        tester.view.physicalSize = const Size(393, 852);
        tester.view.devicePixelRatio = 1.0;
        _setWindowInsets(tester, systemBottom: 0);
        await tester.pumpWidget(_invalidRoute());
        await tester.pumpAndSettle();

        expect(find.textContaining(_invalidMsg), findsOneWidget);

        for (final double inset in const <double>[0, 24, 34, 48]) {
          _setWindowInsets(tester, systemBottom: inset);
          await tester.pumpAndSettle();

          expect(tester.takeException(), isNull);
          expect(
            _msgBoxBottom(tester),
            lessThanOrEqualTo(_surfaceBottom(tester) - inset + 0.01),
            reason:
                'the invalid-parameter message entered the system region '
                'at inset $inset — content would sit behind the system bar',
          );
        }
      });

      testWidgets('short landscape 640×360, insets 0/24/34/48', (tester) async {
        addTearDown(tester.view.reset);
        tester.view.physicalSize = const Size(640, 360);
        tester.view.devicePixelRatio = 1.0;
        _setWindowInsets(tester, systemBottom: 0);
        await tester.pumpWidget(_invalidRoute());
        await tester.pumpAndSettle();

        for (final double inset in const <double>[0, 24, 34, 48]) {
          _setWindowInsets(tester, systemBottom: inset);
          await tester.pumpAndSettle();

          expect(tester.takeException(), isNull);
          expect(
            _msgBoxBottom(tester),
            lessThanOrEqualTo(_surfaceBottom(tester) - inset + 0.01),
            reason:
                'the invalid-parameter message entered the system region '
                'at inset $inset in the short regime',
          );
        }
      });
    },
  );
}
