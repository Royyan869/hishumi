import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// Regression contract for the Payment WebView FINISH AUTO-CLOSE, the
/// EXTERNAL-APP HANDOFF (wallet channels), the banner/safe-area layout, and the
/// non-success close outcome.
///
/// Every Snap transaction is created server-side with
/// `callbacks.finish = {FRONTEND_URL}/payment/finish`. Before the auto-close
/// existed, that redirect rendered a dead frontend route as an error page
/// inside the WebView (user report: paying by card "succeeds" into an error
/// screen). And before the handoff existed, the Snap wallet pages'
/// custom-scheme deep links (gojek://, ovo://, dana://, shopee://, intent://)
/// dead-ended with ERR_UNKNOWN_URL_SCHEME inside the WebView.
///
/// These tests lock both behaviors. They never lock a settlement path: the
/// screen must remain backend-authoritative-only.
///
/// Source-contract style (repo convention): the WebView plugin cannot run
/// under `flutter test`, so the behavior is pinned against the screen source.
/// Layout is separately exercised through the testable `PaymentWebviewBody`.
void main() {
  const screenPath =
      'lib/domains/finance/transaction/payment/presentation/screens/payment_webview_screen.dart';
  // Windows checkouts are CRLF (core.autocrlf=true); normalize so the
  // multi-line source shapes below match on LF only.
  final source = File(screenPath).readAsStringSync().replaceAll('\r\n', '\n');

  group('PaymentWebviewScreen — finish auto-close contract', () {
    test('detects the canonical backend finish path /payment/finish', () {
      expect(
        source.contains("_finishPath = '/payment/finish'"),
        isTrue,
        reason:
            'the finish path is a fixed backend contract '
            '(midtrans_snap_builder.go / seller initiate handler); the webview '
            'must keep matching it to auto-close for ALL payment machines',
      );
    });

    test(
      'finish redirect pops the webview and prevents further navigation',
      () {
        final navStart = source.indexOf('onNavigationRequest:');
        expect(
          navStart,
          greaterThan(-1),
          reason: 'navigation delegate required',
        );
        final navEnd = source.indexOf('..loadRequest', navStart);
        expect(navEnd, greaterThan(navStart));
        final navBlock = source.substring(navStart, navEnd);

        expect(
          navBlock.contains('_isPaymentFinishRedirect(request.url)'),
          isTrue,
          reason: 'the finish check must run inside onNavigationRequest',
        );
        final closeIndex = navBlock.indexOf(
          '_close(PaymentWebviewOutcome.gatewayFinished)',
        );
        final preventIndex = navBlock.indexOf('NavigationDecision.prevent');
        expect(
          closeIndex,
          greaterThan(-1),
          reason: 'auto-close must go through the single close gate',
        );
        expect(
          preventIndex,
          greaterThan(closeIndex),
          reason: 'the finish page itself must never render inside the webview',
        );
        expect(
          navBlock.contains('context.pop('),
          isFalse,
          reason:
              'the finish branch must not pop directly — the close gate is the '
              'single pop authority',
        );
      },
    );

    test(
      'one close gate prevents a second pop (double tap / repeated finish / system-back race)',
      () {
        expect(
          source.contains('bool _didClose = false;'),
          isTrue,
          reason: 'the route must remember that it already closed',
        );
        expect(
          source.contains('if (_didClose) return;'),
          isTrue,
          reason:
              'a second close invocation must be a no-op instead of popping '
              'the Order Detail route underneath',
        );
        expect(
          source.contains('!route.isCurrent'),
          isTrue,
          reason:
              'a late WebView callback must not pop once the route is no '
              'longer current (e.g. system back already started)',
        );
        expect(
          source.contains('context.pop(outcome)'),
          isTrue,
          reason: 'the gate owns the ONE pop call',
        );
        expect(
          source.contains(
            'onPressed: () => _close(PaymentWebviewOutcome.dismissed)',
          ),
          isTrue,
          reason: 'the UI close button must also use the gate',
        );
        expect(
          source.contains('context.pop(false)'),
          isFalse,
          reason: 'the close button must not pop directly',
        );
        expect(
          source.contains('PopScope('),
          isTrue,
          reason:
              'system back must mark the route closed so a racing finish '
              'callback cannot pop again',
        );
        expect(
          source.contains('if (didPop) _didClose = true;'),
          isTrue,
          reason: 'the PopScope callback must set the close flag',
        );
      },
    );

    test(
      'finish redirect only matches OUR frontend host, not the gateway host',
      () {
        expect(
          source.contains('target.host != startHost'),
          isTrue,
          reason:
              'path-only matching without the host guard would auto-close on any '
              'gateway-hosted page that happens to end in /payment/finish',
        );
      },
    );
  });

  group('PaymentWebviewOutcome — close is not success', () {
    test('the outcome vocabulary is explicit and non-settlement', () {
      expect(source.contains('enum PaymentWebviewOutcome'), isTrue);
      expect(source.contains('gatewayFinished'), isTrue);
      expect(source.contains('dismissed'), isTrue);
      expect(
        source.contains('UX SIGNAL ONLY') &&
            source.contains('NEVER payment status'),
        isTrue,
        reason: 'the route result must never be treated as payment status',
      );
    });

    test('the finish outcome explicitly requires backend verification', () {
      expect(source.contains('caller MUST still verify the payment'), isTrue);
      expect(
        source.contains('This does') && source.contains('NOT prove payment'),
        isTrue,
        reason: 'gatewayFinished must not be documented as paid',
      );
    });

    test('system back produces null, which callers treat as not finished', () {
      expect(
        source.contains('`null` → the buyer left via system back'),
        isTrue,
      );
      expect(source.contains("Callers MUST treat anything other than"), isTrue);
    });
  });

  group('PaymentWebviewScreen — external-app handoff contract (P1)', () {
    test(
      'custom schemes (wallets) are handed to the OS, never webview-loaded',
      () {
        final navStart = source.indexOf('onNavigationRequest:');
        final navEnd = source.indexOf('..loadRequest', navStart);
        final navBlock = source.substring(navStart, navEnd);

        expect(
          navBlock.contains('_isExternalAppNavigation(request.url)'),
          isTrue,
          reason:
              'gojek://, ovo://, dana://, shopee:// and intent:// navigations '
              'must be intercepted in onNavigationRequest — loading them in the '
              'webview dead-ends with ERR_UNKNOWN_URL_SCHEME',
        );
        expect(
          navBlock.contains('_launchExternalApp(request.url)'),
          isTrue,
          reason: 'the intercepted scheme must be launched outside the webview',
        );
      },
    );

    test('launch uses external-application mode with error swallowing', () {
      expect(
        source.contains('launchUrl(uri, mode: LaunchMode.externalApplication)'),
        isTrue,
        reason:
            'wallet apps only respond to external launches; in-app launches '
            'would fail or open a browser on top of the payment flow',
      );
      expect(
        source.contains('catch (_) {'),
        isTrue,
        reason:
            'a missing wallet app must never surface as an error — the Snap '
            'page stays usable inside the webview',
      );
    });

    test('intent:// URLs resolve the browser fallback before launching', () {
      expect(source.contains('S.browser_fallback_url'), isTrue);
    });

    test('internal webview schemes never trigger the handoff', () {
      for (final scheme in ["'http'", "'https'", "'javascript'", "'data'"]) {
        expect(
          source.contains(scheme),
          isTrue,
          reason:
              '$scheme must stay webview-internal: only custom schemes may '
              'leave the webview',
        );
      }
    });
  });

  group('External-app guidance — relevance and placement', () {
    test('relevance is decided by the canonical method handoff authority', () {
      expect(
        source.contains('PaymentMethodHandoff.requiresExternalApp'),
        isTrue,
        reason:
            'the banner must be driven by the canonical method identity, not a '
            'display-name/string match',
      );
      expect(
        source.contains('paymentMethodCode'),
        isTrue,
        reason: 'the caller passes the authoritative method_code to the route',
      );
    });

    test('the banner is content in the layout, never an overlay', () {
      expect(
        source.contains('Column(') &&
            source.contains('_ExternalAppGuidanceBanner(methodCode:'),
        isTrue,
      );
      expect(
        source.contains('Positioned('),
        isFalse,
        reason:
            'an overlay banner covered the WebView title/payment information',
      );
      expect(
        source.contains('Untuk GoPay/OVO/DANA/ShopeePay'),
        isFalse,
        reason:
            'the old hardcoded wallet list showed irrelevant names on VA/QRIS',
      );
    });

    test('only wallet methods receive the handoff copy', () {
      // Copy lives in the canonical catalog now; the screen wires the key.
      expect(source.contains('paymentWebviewGuidance(label)'), isTrue);
      expect(source.contains('Aplikasi \$label akan dibuka'), isFalse);
      expect(
        source.contains(
          'PaymentMethodHandoff.externalAppLabel(widget.methodCode)',
        ),
        isTrue,
      );
    });
  });

  group('Safe area contract', () {
    test('the body owns exactly one bottom safe area', () {
      expect(
        source.contains('SafeArea(\n      top: false,'),
        isTrue,
        reason:
            'the WebView viewport (and any in-page CTA) must end above the '
            'system navigation bar; the AppBar owns the top inset',
      );
      expect(source.contains('SafeArea('), isTrue);
      // One SafeArea in the screen/body file: no second, double-inset wrapper.
      expect(
        'return SafeArea('.allMatches(source).length,
        1,
        reason: 'a second SafeArea would double the bottom inset',
      );
    });

    test('no fixed bottom margin pretends to be a safe area', () {
      final bodyStart = source.indexOf('class PaymentWebviewBody');
      final bodyBlock = source.substring(bodyStart);
      expect(
        bodyBlock.contains('SizedBox(height: 48)') ||
            bodyBlock.contains('SizedBox(height: 56)') ||
            bodyBlock.contains('padding: const EdgeInsets.only(bottom:'),
        isFalse,
        reason:
            'the inset must come from the live MediaQuery via SafeArea, not a '
            'hardcoded margin that happens to fit one device',
      );
    });
  });

  group('PaymentWebviewScreen — HARD RULE: backend-authoritative only', () {
    test('the webview never settles, confirms, or marks payments', () {
      const forbiddenSettlementIdentifiers = [
        'markAsPaid',
        'PaymentStatus.settled',
        'PaymentStatus.paid',
        'settlePayment',
        'confirmPayment',
      ];
      for (final identifier in forbiddenSettlementIdentifiers) {
        expect(
          source.contains(identifier),
          isFalse,
          reason:
              'closing and the handoff are UX only — settlement is exclusively '
              'backend-authoritative (webhook/workers); "$identifier" must '
              'never appear in the payment webview',
        );
      }
    });
  });
}
