import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/screens/order_detail/payment_intent_destination.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment_intent.dart';

PaymentIntent _intent({String? paymentUrl, required String status}) {
  return PaymentIntent(
    paymentId: 'pay-1',
    paymentNumber: 'PAY-1',
    status: status,
    paymentUrl: paymentUrl,
    buyerPaymentFeeAmount: 4000,
    grossAmount: 104000,
    referenceType: 'order',
    referenceId: 'order-1',
  );
}

void main() {
  group('resolvePaymentIntentDestination', () {
    test('a usable URL is always presented in the WebView', () {
      expect(
        resolvePaymentIntentDestination(
          _intent(paymentUrl: 'https://gateway.example/pay', status: 'pending'),
        ),
        PaymentIntentDestination.webview,
      );
    });

    test('a paid intent without a URL goes to the status result surface', () {
      expect(
        resolvePaymentIntentDestination(_intent(status: 'paid')),
        PaymentIntentDestination.statusResult,
      );
      expect(
        resolvePaymentIntentDestination(
          _intent(paymentUrl: '', status: 'paid'),
        ),
        PaymentIntentDestination.statusResult,
      );
    });

    test('a pending intent without a URL is unavailable, never polling', () {
      expect(
        resolvePaymentIntentDestination(_intent(status: 'pending')),
        PaymentIntentDestination.unavailable,
      );
    });

    test(
      'terminal failures and no-verdict statuses without a URL are unavailable',
      () {
        for (final status in ['failed', 'expired', '']) {
          expect(
            resolvePaymentIntentDestination(_intent(status: status)),
            PaymentIntentDestination.unavailable,
            reason:
                'status=$status must not silently enter the polling surface',
          );
        }
      },
    );

    test('a whitespace URL is treated as absent', () {
      expect(
        resolvePaymentIntentDestination(
          _intent(paymentUrl: '   ', status: 'pending'),
        ),
        PaymentIntentDestination.unavailable,
      );
    });
  });
}
