// BOTTOM NAVIGATION LABEL CONTRACT.
//
// The bar is a DESTINATION INDEX, not a page title. Visible labels must stay
// short enough to never ellipsize; the full destination name lives in the
// tooltip/semantic label and on the destination's AppBar.
//
// The old `Marketplace` label was 11 characters in a 5-item fixed bar and
// ellipsized to `Marketpl...`. This contract pins:
//   1. the visible label set (Indonesian and English);
//   2. every visible label ≤ 8 characters;
//   3. a non-empty full tooltip on every item, with `Marketplace` kept intact;
//   4. the bar renders at 320/360/400 dp without a layout exception.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/home/presentation/models/main_tab.dart';
import 'package:hishumi/features/home/presentation/widgets/main_bottom_navigation.dart';
import 'package:hishumi/generated/app_localizations.dart';

const _shortLabelLimit = 8;

Widget _app({required Locale locale, required Widget child}) {
  return MaterialApp(
    locale: locale,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    home: Scaffold(body: child),
  );
}

List<MainTab> _tabs() => const [
  MainTab(
    label: 'Home',
    icon: Icons.home_outlined,
    selectedIcon: Icons.home,
    page: SizedBox.shrink(),
  ),
  MainTab(
    label: 'Marketplace',
    icon: Icons.storefront_outlined,
    selectedIcon: Icons.storefront,
    page: SizedBox.shrink(),
  ),
];

MainBottomNavigation _nav() => MainBottomNavigation(
  currentIndex: 0,
  showMultiFAB: false,
  tabs: _tabs(),
  onTap: (_) {},
);

BottomNavigationBar _bar(WidgetTester tester) =>
    tester.widget<BottomNavigationBar>(find.byType(BottomNavigationBar));

void main() {
  testWidgets('Indonesian labels are short and keep the full semantics', (
    tester,
  ) async {
    await tester.pumpWidget(_app(locale: const Locale('id'), child: _nav()));
    await tester.pump();

    final bar = _bar(tester);
    expect(bar.items.map((item) => item.label).toList(), [
      'Beranda',
      'Pasar',
      'Buat',
      'Pesanan',
      'Setelan',
    ]);
    for (final item in bar.items) {
      expect(
        (item.label ?? '').length,
        lessThanOrEqualTo(_shortLabelLimit),
        reason: '"${item.label}" must never ellipsize in the bar',
      );
      expect(item.tooltip, isNotNull);
      expect(item.tooltip, isNotEmpty);
    }
    expect(
      bar.items[1].tooltip,
      'Marketplace',
      reason: 'the full destination name stays intact in the tooltip',
    );
    expect(
      find.text('Marketplace'),
      findsNothing,
      reason: 'the long label must not be the visible bottom-bar text',
    );
  });

  testWidgets('English labels are short too', (tester) async {
    await tester.pumpWidget(_app(locale: const Locale('en'), child: _nav()));
    await tester.pump();

    final bar = _bar(tester);
    expect(bar.items.map((item) => item.label).toList(), [
      'Home',
      'Market',
      'Create',
      'Orders',
      'Settings',
    ]);
    for (final item in bar.items) {
      expect((item.label ?? '').length, lessThanOrEqualTo(_shortLabelLimit));
    }
    expect(bar.items[1].tooltip, 'Marketplace');
  });

  for (final width in [320.0, 360.0, 400.0]) {
    testWidgets('renders at ${width.toInt()}dp without a layout exception', (
      tester,
    ) async {
      tester.view.physicalSize = Size(width, 720);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);

      await tester.pumpWidget(_app(locale: const Locale('id'), child: _nav()));
      await tester.pump();

      expect(tester.takeException(), isNull);
      expect(find.text('Pasar'), findsOneWidget);
      expect(find.text('Marketpl...'), findsNothing);
    });
  }
}
