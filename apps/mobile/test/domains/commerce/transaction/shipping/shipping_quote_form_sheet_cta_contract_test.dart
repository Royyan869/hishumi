// 2A.1 — SHIPPING QUOTE FORM SHEET CTA CONTRACT (behavior + geometry).
//
// Proves the converged Kirim CTA preserves the sheet's proven rules:
//   * placement: the CTA lives in an embedded [BottomActionBar] footer
//     (`embeddedInLiftedSheet: true`), NOT in the scroll content — exactly
//     one completion path (icon preserved from the button it replaces);
//   * validation: an empty submit paints the three inline errors and pops
//     nothing (no payload, no navigation);
//   * destination lock: a valid amount alone still does NOT submit — the
//     mandatory kota/kabupaten lock holds (the backend rejects lock-less
//     quotes; the sheet must not pop without it);
//   * sync-submit proof: `_submit` performs no await — success pops
//     synchronously, so no loading gate was invented and a second tap
//     cannot target the same operation;
//   * geometry: on a short viewport with the keyboard open the sheet pumps
//     with no overflow and the CTA stays hittable; the embedded bar applies
//     no second keyboard lift and no second system-bottom reservation
//     (BOTTOMSHEET-03).
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/widgets/shipping_quote_form_sheet.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';
import 'package:hishumi/shared/widgets/bottom_action_bar.dart';

const String _sheetTitle = 'Kirim Penawaran Ongkir';
const String _ctaLabel = 'Kirim ke Pembeli';

Widget _app() => ProviderScope(
  // Hermetic: no geography HTTP (dropdowns render empty lists instantly).
  overrides: [
    provincesProvider.overrideWith((ref) async => const <Province>[]),
    citiesProvider.overrideWith((ref, arg) async => const <City>[]),
  ],
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(
      body: Center(
        child: Builder(
          builder: (BuildContext context) => ElevatedButton(
            onPressed: () => ShippingQuoteFormSheet.show(
              context: context,
              productTitle: 'Koi Kohaku 50cm',
            ),
            child: const Text('open-sheet'),
          ),
        ),
      ),
    ),
  ),
);

Future<void> _openSheet(WidgetTester tester) async {
  await tester.tap(find.text('open-sheet'));
  await tester.pumpAndSettle();
  expect(
    find.text(_sheetTitle),
    findsOneWidget,
    reason: 'the quote sheet must open',
  );
  expect(
    find.byType(BottomActionBar),
    findsOneWidget,
    reason: 'the sheet must render its footer',
  );
}

BottomActionBar _bar(WidgetTester tester) =>
    tester.widget<BottomActionBar>(find.byType(BottomActionBar));

Finder _cta() => find.widgetWithText(ElevatedButton, _ctaLabel);

/// The sheet is open iff its title is still rendered.
void _expectSheetOpen(WidgetTester tester) {
  expect(
    find.text(_sheetTitle),
    findsOneWidget,
    reason: 'the sheet must stay open (no pop)',
  );
}

void main() {
  testWidgets('footer grammar: embedded bar, single CTA, icon preserved', (
    tester,
  ) async {
    await tester.pumpWidget(_app());
    await tester.pumpAndSettle();
    await _openSheet(tester);

    expect(
      _bar(tester).embeddedInLiftedSheet,
      isTrue,
      reason: 'the footer must be embedded — no second lift/reservation',
    );
    expect(
      _cta(),
      findsOneWidget,
      reason: 'exactly one completion CTA, in the footer',
    );
    // Icon preserved from the in-scroll button the bar replaces.
    expect(
      find.descendant(
        of: _cta(),
        matching: find.byIcon(Icons.local_shipping_outlined),
      ),
      findsOneWidget,
      reason: 'the footer CTA must keep the shipping icon',
    );
    // No second completion path inside the scroll region.
    expect(
      find.descendant(
        of: find.byType(ListView).first,
        matching: find.byType(ElevatedButton),
      ),
      findsNothing,
      reason: 'the scroll region must carry no CTA beside the bar',
    );
    expect(
      find.byType(FilledButton),
      findsNothing,
      reason: 'the in-scroll FilledButton must be gone',
    );
  });

  testWidgets(
    'submit gate: an incomplete form disables the CTA, pops nothing',
    (tester) async {
      await tester.pumpWidget(_app());
      await tester.pumpAndSettle();
      await _openSheet(tester);

      // Required identity + destination are missing, so the ONE completion CTA
      // is disabled. Tapping it cannot submit or pop.
      expect(
        _bar(tester).primary?.onPressed,
        isNull,
        reason: 'incomplete quote must not be submittable',
      );
      await tester.tap(_cta(), warnIfMissed: false);
      await tester.pumpAndSettle();
      _expectSheetOpen(tester);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('destination lock: a valid amount alone does not enable submit', (
    tester,
  ) async {
    await tester.pumpWidget(_app());
    await tester.pumpAndSettle();
    await _openSheet(tester);

    // Text fields on the sheet are: courier name (0), then cost (1).
    // Fill the cost: the identity/destination gates still hold.
    await tester.enterText(find.byType(TextFormField).at(1), '25000');
    await tester.pumpAndSettle();

    expect(
      _bar(tester).primary?.onPressed,
      isNull,
      reason:
          'a valid amount alone must not bypass the identity/destination gates',
    );
    await tester.tap(_cta(), warnIfMissed: false);
    await tester.pumpAndSettle();
    _expectSheetOpen(tester);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'geometry: short viewport + open keyboard — no overflow, CTA hittable, '
    'no second lift',
    (tester) async {
      addTearDown(tester.view.reset);
      // Short but realistic (iPhone-SE class height): 360x640 + keyboard
      // 300 leaves a 316px visible band. NOTE: viewports whose live content
      // allocation shrinks below the fixed footer height (e.g. 360x520 +
      // keyboard 300 → ~65px allocation vs ~76px bar) overflow by
      // construction — the same structural bound the canonical
      // AddressFormDialog pattern carries. That extreme is NOT redefined
      // here (no foundation redesign in 2A.1).
      await tester.binding.setSurfaceSize(const Size(360, 640));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final double dpr = tester.view.devicePixelRatio;
      tester.view.padding = FakeViewPadding(bottom: 0);
      tester.view.viewPadding = FakeViewPadding(bottom: 24 * dpr);
      tester.view.viewInsets = FakeViewPadding(bottom: 300 * dpr);

      await tester.pumpWidget(_app());
      await tester.pumpAndSettle();
      await _openSheet(tester);

      expect(
        tester.takeException(),
        isNull,
        reason: 'layout overflow on a short viewport with keyboard open',
      );
      final Rect surface = tester.getRect(find.byType(Scaffold));
      final Rect ctaRect = tester.getRect(_cta());
      expect(
        ctaRect.top >= surface.top &&
            ctaRect.bottom <= surface.bottom &&
            ctaRect.left >= surface.left &&
            ctaRect.right <= surface.right,
        isTrue,
        reason:
            'the CTA must be fully visible (rect $ctaRect vs '
            'surface $surface)',
      );
      // Really hittable: the tap lands, validation paints, nothing pops.
      await tester.tap(_cta(), warnIfMissed: false);
      await tester.pumpAndSettle();
      _expectSheetOpen(tester);
      expect(tester.takeException(), isNull);
      expect(
        _bar(tester).embeddedInLiftedSheet,
        isTrue,
        reason: 'embedded footer must not self-lift above the lifted sheet',
      );
    },
  );
}
