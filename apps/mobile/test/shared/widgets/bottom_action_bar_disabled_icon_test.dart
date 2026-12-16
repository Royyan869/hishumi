// SHARED BOTTOM ACTION FOUNDATION — leading icon affordance state contract.
//
// The bar must be able to express BOTH states of a leading icon action without
// the caller hiding the affordance:
//   * enabled  → tappable, Semantics.enabled = true;
//   * disabled → no tap callback, Semantics.enabled = false, same layout.
//
// This is the foundation the For Sale / Auction detail bars consume; no domain
// may grow a second bottom-action component to express a disabled CTA.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/shared/widgets/bottom_action_bar.dart';

Semantics _iconSemantics(WidgetTester tester, String label) {
  final Finder ancestors = find.ancestor(
    of: find.text(label),
    matching: find.byType(Semantics),
  );
  for (final Element element in ancestors.evaluate()) {
    final Semantics widget = element.widget as Semantics;
    if (widget.properties.button == true) return widget;
  }
  fail('No button Semantics ancestor found for "$label"');
}

Future<void> _pump(
  WidgetTester tester, {
  required VoidCallback? chatOnPressed,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      theme: AppTheme.lightTheme,
      home: Scaffold(
        body: const SizedBox.expand(),
        bottomNavigationBar: BottomActionBar(
          leading: [
            BottomBarIconAction(
              icon: Icons.chat_bubble_outline,
              label: 'Chat',
              onPressed: chatOnPressed,
            ),
          ],
          primary: BottomBarAction(label: 'Beli Sekarang', onPressed: () {}),
        ),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  testWidgets('enabled icon action is tappable and exposes enabled Semantics', (
    tester,
  ) async {
    var taps = 0;
    await _pump(tester, chatOnPressed: () => taps++);

    expect(_iconSemantics(tester, 'Chat').properties.enabled, isTrue);
    await tester.tap(find.text('Chat'));
    expect(taps, 1);
  });

  testWidgets(
    'disabled icon action has no tap and exposes disabled Semantics',
    (tester) async {
      await _pump(tester, chatOnPressed: null);

      expect(_iconSemantics(tester, 'Chat').properties.enabled, isFalse);
      await tester.tap(find.text('Chat'));
      expect(tester.takeException(), isNull);
      // No callback exists to observe; the proof is the absence of an exception
      // and the disabled semantic state above. The widget remains visible.
      expect(find.text('Chat'), findsOneWidget);
    },
  );

  testWidgets('primary CTA behavior is unchanged beside a disabled icon', (
    tester,
  ) async {
    var primaryTaps = 0;
    await tester.pumpWidget(
      MaterialApp(
        theme: AppTheme.lightTheme,
        home: Scaffold(
          body: const SizedBox.expand(),
          bottomNavigationBar: BottomActionBar(
            leading: [
              BottomBarIconAction(
                icon: Icons.chat_bubble_outline,
                label: 'Chat',
                onPressed: null,
              ),
            ],
            primary: BottomBarAction(
              label: 'Beli Sekarang',
              onPressed: () => primaryTaps++,
            ),
          ),
        ),
      ),
    );
    await tester.pump();

    final ElevatedButton primary = tester.widget<ElevatedButton>(
      find.widgetWithText(ElevatedButton, 'Beli Sekarang'),
    );
    expect(primary.onPressed, isNotNull);
    await tester.tap(find.text('Beli Sekarang'));
    expect(primaryTaps, 1);
  });
}
