import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/screens/payment_webview_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';

const _webviewKey = Key('test-webview');
const _ctaKey = Key('test-webview-cta');

/// A placeholder "WebView" with a CTA pinned to the bottom of its viewport.
/// The real WebView is a platform view that cannot run under `flutter test`;
/// this exercises the SAME layout contract (`PaymentWebviewBody`) around it.
Widget _webviewPlaceholder(VoidCallback onCta) {
  return Stack(
    children: [
      const Positioned.fill(
        child: ColoredBox(key: _webviewKey, color: Colors.transparent),
      ),
      Align(
        alignment: Alignment.bottomCenter,
        child: ElevatedButton(
          key: _ctaKey,
          onPressed: onCta,
          child: const Text('Check status'),
        ),
      ),
    ],
  );
}

Future<void> _pumpBody(
  WidgetTester tester, {
  required double bottomInset,
  String? methodCode,
  VoidCallback? onCta,
}) async {
  tester.view.physicalSize = const Size(400, 800);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(() {
    tester.view.resetPhysicalSize();
    tester.view.resetDevicePixelRatio();
  });

  await tester.pumpWidget(
    MediaQuery(
      data: MediaQueryData(
        size: const Size(400, 800),
        padding: EdgeInsets.only(bottom: bottomInset),
      ),
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          appBar: AppBar(title: const Text('Pembayaran')),
          body: PaymentWebviewBody(
            paymentMethodCode: methodCode,
            webview: _webviewPlaceholder(onCta ?? () {}),
          ),
        ),
      ),
    ),
  );
}

void main() {
  group('PaymentWebviewBody — bottom safe area', () {
    testWidgets('non-zero inset lifts the viewport and its CTA above the nav', (
      tester,
    ) async {
      await _pumpBody(tester, bottomInset: 48, onCta: () {});

      final viewport = tester.getRect(find.byKey(_webviewKey));
      final cta = tester.getRect(find.byKey(_ctaKey));

      expect(
        viewport.bottom,
        lessThanOrEqualTo(800 - 48 + 0.01),
        reason: 'the WebView viewport must end above the system navigation bar',
      );
      expect(
        cta.bottom,
        lessThanOrEqualTo(800 - 48 + 0.01),
        reason: 'the in-page CTA must not be covered by system navigation',
      );
    });

    testWidgets('zero inset spends no extra fixed margin', (tester) async {
      await _pumpBody(tester, bottomInset: 0, onCta: () {});

      final viewport = tester.getRect(find.byKey(_webviewKey));
      expect(
        viewport.bottom,
        closeTo(800, 0.01),
        reason: 'no hardcoded margin when the live inset is zero',
      );
    });

    testWidgets('content and CTA remain tappable after the layout change', (
      tester,
    ) async {
      var taps = 0;
      await _pumpBody(tester, bottomInset: 48, onCta: () => taps++);

      await tester.tap(find.byKey(_ctaKey));
      await tester.pump();

      expect(taps, 1);
    });
  });

  group('PaymentWebviewBody — external-app guidance', () {
    testWidgets('wallet method shows the guidance above the WebView', (
      tester,
    ) async {
      await _pumpBody(tester, bottomInset: 24, methodCode: 'gopay');

      final banner = find.textContaining('Aplikasi GoPay akan dibuka');
      expect(banner, findsOneWidget);

      final bannerRect = tester.getRect(banner);
      final viewport = tester.getRect(find.byKey(_webviewKey));
      expect(
        bannerRect.bottom,
        lessThanOrEqualTo(viewport.top + 0.01),
        reason: 'the banner is content above the WebView, never an overlay',
      );
    });

    testWidgets('VA (bank_transfer/BCA) shows no wallet guidance', (
      tester,
    ) async {
      await _pumpBody(tester, bottomInset: 24, methodCode: 'bank_transfer');
      expect(find.textContaining('akan dibuka'), findsNothing);
    });

    testWidgets('unknown/null method shows no guidance', (tester) async {
      await _pumpBody(tester, bottomInset: 24);
      expect(find.textContaining('akan dibuka'), findsNothing);
    });

    testWidgets('dismissing the banner leaves the WebView usable', (
      tester,
    ) async {
      var taps = 0;
      await _pumpBody(
        tester,
        bottomInset: 24,
        methodCode: 'ovo',
        onCta: () => taps++,
      );

      expect(find.textContaining('Aplikasi OVO akan dibuka'), findsOneWidget);
      await tester.tap(find.byKey(const Key('dismiss-external-app-guidance')));
      await tester.pump();
      expect(find.textContaining('Aplikasi OVO akan dibuka'), findsNothing);

      await tester.tap(find.byKey(_ctaKey));
      expect(taps, 1);
    });
  });
}
