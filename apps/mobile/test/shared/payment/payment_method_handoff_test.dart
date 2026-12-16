import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/shared/shared.dart';

void main() {
  group('PaymentMethodHandoff — canonical method identity', () {
    test('wallet methods require the external app', () {
      for (final code in const ['gopay', 'ovo', 'dana', 'shopeepay']) {
        expect(
          PaymentMethodHandoff.requiresExternalApp(code),
          isTrue,
          reason: '$code opens an external wallet app',
        );
        expect(PaymentMethodHandoff.externalAppLabel(code), isNotEmpty);
      }
    });

    test('VA / QRIS / card / retail never show the wallet guidance', () {
      for (final code in const [
        'bank_transfer',
        'qris',
        'credit_card',
        'convenience_store',
        // A specific VA channel is not a canonical method row: fail closed.
        'bca_va',
      ]) {
        expect(
          PaymentMethodHandoff.requiresExternalApp(code),
          isFalse,
          reason: '$code must not claim an external wallet handoff',
        );
        expect(PaymentMethodHandoff.externalAppLabel(code), isNull);
      }
    });

    test('null/unknown method fails closed (no guidance)', () {
      expect(PaymentMethodHandoff.requiresExternalApp(null), isFalse);
      expect(PaymentMethodHandoff.requiresExternalApp(''), isFalse);
      expect(PaymentMethodHandoff.requiresExternalApp('made_up'), isFalse);
    });
  });
}
