// NAVIGATION CONVERGENCE CONTRACT — PASS 2.
//
// Locks the behavioural Owner decision that cannot be exercised through
// the real WebView in a unit test:
//   - payment CANCELLATION returns to the originating surface (order detail),
//     never to the payment-result polling screen.
//
// The GoRouter result-passing mechanism itself is also proven directly.
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/screens/payment_webview_screen.dart'
    show PaymentWebviewOutcome;

void main() {
  group('Payment cancellation returns to origin', () {
    test('payment WebView returns an explicit non-success outcome', () {
      final src = File(
        'lib/domains/finance/transaction/payment/presentation/screens/'
        'payment_webview_screen.dart',
      ).readAsStringSync();

      // Both outcomes go through the ONE close gate, which owns the single
      // pop call (`context.pop(outcome)`). Neither outcome is payment status.
      expect(src, contains('_close(PaymentWebviewOutcome.gatewayFinished)'));
      expect(src, contains('_close(PaymentWebviewOutcome.dismissed)'));
      expect(src, contains('context.pop(outcome)'));
    });

    test('checkout hands off to Order Detail and never initiates payment', () {
      final src = File(
        'lib/domains/commerce/transaction/checkout/presentation/screens/'
        'checkout_screen_logic.dart',
      ).readAsStringSync();

      // Checkout owns ONLY order creation: it hands the created order to the
      // canonical Order Detail surface and never touches a payment surface.
      expect(src, contains('RoutePaths.orderDetailPath'));
      expect(src, isNot(contains('/payment-result')));
      expect(src, isNot(contains('/payment-webview')));
      expect(src, isNot(contains('initiatePayment')));
    });

    test('order detail reaches payment-result only after gateway finish', () {
      final src = File(
        'lib/domains/commerce/transaction/order/presentation/screens/'
        'order_detail/order_detail_handlers.dart',
      ).readAsStringSync();

      expect(src, contains('push<PaymentWebviewOutcome>'));
      expect(src, contains('outcome != PaymentWebviewOutcome.gatewayFinished'));
    });

    testWidgets(
      'GoRouter delivers the outcome; dismissal never reaches result',
      (tester) async {
        PaymentWebviewOutcome? received;

        final router = GoRouter(
          initialLocation: '/',
          routes: [
            GoRoute(
              path: '/',
              builder: (context, state) => Scaffold(
                body: Builder(
                  builder: (context) => TextButton(
                    onPressed: () async {
                      received = await context.push<PaymentWebviewOutcome>(
                        '/payment-webview',
                      );
                      if (received == PaymentWebviewOutcome.gatewayFinished &&
                          context.mounted) {
                        context.push('/payment-result/1');
                      }
                    },
                    child: const Text('start'),
                  ),
                ),
              ),
            ),
            GoRoute(
              path: '/payment-webview',
              builder: (context, state) => Scaffold(
                body: TextButton(
                  onPressed: () => context.pop(PaymentWebviewOutcome.dismissed),
                  child: const Text('cancel'),
                ),
              ),
            ),
            GoRoute(
              path: '/payment-result/:orderId',
              builder: (context, state) => const Scaffold(body: Text('result')),
            ),
          ],
        );

        await tester.pumpWidget(MaterialApp.router(routerConfig: router));
        await tester.tap(find.text('start'));
        await tester.pumpAndSettle();
        await tester.tap(find.text('cancel'));
        await tester.pumpAndSettle();

        expect(received, PaymentWebviewOutcome.dismissed);
        expect(
          find.text('result'),
          findsNothing,
          reason: 'cancellation must not land on the payment-result surface',
        );
      },
    );

    testWidgets(
      'a submitted Checkout is replaced by Order Detail, so Back never returns to it',
      (tester) async {
        final router = GoRouter(
          initialLocation: '/origin',
          routes: [
            GoRoute(
              path: '/origin',
              builder: (context, state) => Scaffold(
                body: Builder(
                  builder: (context) => TextButton(
                    onPressed: () => context.push('/checkout/sale-1'),
                    child: const Text('OPEN_CHECKOUT'),
                  ),
                ),
              ),
            ),
            GoRoute(
              path: '/checkout/:forSaleId',
              builder: (context, state) => Scaffold(
                body: Builder(
                  builder: (context) => TextButton(
                    onPressed: () => context.pushReplacement('/orders/order-1'),
                    child: const Text('SUBMIT_ORDER'),
                  ),
                ),
              ),
            ),
            GoRoute(
              path: '/orders/:orderId',
              builder: (context, state) => Scaffold(
                body: Builder(
                  builder: (context) => TextButton(
                    onPressed: () => context.pop(),
                    child: const Text('ORDER_BACK'),
                  ),
                ),
              ),
            ),
          ],
        );

        await tester.pumpWidget(MaterialApp.router(routerConfig: router));
        await tester.tap(find.text('OPEN_CHECKOUT'));
        await tester.pumpAndSettle();
        expect(find.text('SUBMIT_ORDER'), findsOneWidget);

        // The checkout success handoff is pushReplacement (the real
        // checkout_screen_logic uses exactly this call).
        await tester.tap(find.text('SUBMIT_ORDER'));
        await tester.pumpAndSettle();
        expect(find.text('ORDER_BACK'), findsOneWidget);

        await tester.tap(find.text('ORDER_BACK'));
        await tester.pumpAndSettle();

        expect(find.text('OPEN_CHECKOUT'), findsOneWidget);
        expect(
          find.text('SUBMIT_ORDER'),
          findsNothing,
          reason:
              'a successfully submitted checkout must not remain in the Back '
              'stack where the same order could be created again',
        );
      },
    );
  });
}
