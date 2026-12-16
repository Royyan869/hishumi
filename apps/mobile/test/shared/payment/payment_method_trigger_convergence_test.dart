import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// Every mobile flow that chooses a payment method through the one canonical
/// picker. (Order Detail is the fifth surface: an unbound auction-claim order
/// picks its first method there.)
const _pickerConsumers = <String>[
  'lib/domains/commerce/transaction/checkout/presentation/screens/checkout_screen_impl.dart',
  'lib/domains/commerce/transaction/order/presentation/screens/order_detail/order_detail_handlers.dart',
  'lib/domains/user/preference/seller/presentation/screens/seller_upgrade_wizard_screen.dart',
  'lib/domains/user/preference/seller/presentation/screens/seller_renewal_screen.dart',
  'lib/domains/commerce/pricing/promotion/presentation/widgets/promotion_funding_payment_sheet.dart',
];

/// The payment-method surfaces that render the canonical trigger/field.
const _triggerConsumers = <String>[
  'lib/domains/user/preference/seller/presentation/screens/seller_upgrade_wizard_screen.dart',
  'lib/domains/user/preference/seller/presentation/screens/seller_renewal_screen.dart',
  'lib/domains/commerce/pricing/promotion/presentation/widgets/promotion_funding_payment_sheet.dart',
  'lib/domains/commerce/transaction/checkout/presentation/screens/checkout_screen_impl.dart',
];

/// The local trigger renderers purged by this convergence.
const _obsoleteRenderers = <String>[
  '_buildSubscriptionMethodSelector(',
  '_buildMethodSelector(',
  '_methodSelector(',
];

String _read(String path) => File(path).readAsStringSync();

void main() {
  group('payment-method picker — every payment surface', () {
    test('every surface opens the one canonical picker', () {
      for (final path in _pickerConsumers) {
        final src = _read(path);
        expect(
          src.contains('PaymentMethodPickerSheet.show'),
          isTrue,
          reason: '$path must use the canonical payment-method picker',
        );
      }
    });

    test('surfaces with an existing selection forward it to the picker', () {
      for (final path in <String>[
        'lib/domains/commerce/transaction/checkout/presentation/screens/checkout_screen_impl.dart',
        'lib/domains/user/preference/seller/presentation/screens/seller_upgrade_wizard_screen.dart',
        'lib/domains/user/preference/seller/presentation/screens/seller_renewal_screen.dart',
        'lib/domains/commerce/pricing/promotion/presentation/widgets/promotion_funding_payment_sheet.dart',
      ]) {
        final src = _read(path);
        expect(
          src.contains('selectedMethodCode:'),
          isTrue,
          reason: '$path must forward the current selection to the picker',
        );
      }
    });

    test('no surface owns a payment-method visual/asset mapping', () {
      for (final path in _pickerConsumers) {
        final src = _read(path);
        for (final banned in <String>[
          'assets/icons/payment/',
          'PaymentMethodLogo',
          'PaymentMethodBrandVisual',
        ]) {
          expect(
            src.contains(banned),
            isFalse,
            reason: '$path must not own "$banned"',
          );
        }
      }
    });

    test('no surface computes its own fee formula', () {
      for (final path in _pickerConsumers) {
        final src = _read(path);
        for (final banned in <String>[
          'buyerPaymentFeeAmount *',
          'buyerPaymentFeeAmount /',
          'serviceFeeAmount *',
          'serviceFeeAmount /',
          'grossAmount *',
          'grossAmount /',
        ]) {
          expect(
            src.contains(banned),
            isFalse,
            reason: '$path must render the backend fee, never compute one',
          );
        }
      }
    });

    test('only the canonical picker forwards the backend disclosure label', () {
      const canonicalPicker =
          'lib/domains/finance/transaction/payment/presentation/widgets/'
          'payment_method_picker_sheet.dart';
      final offenders = <String>[];
      final dir = Directory('lib');
      for (final entity in dir.listSync(recursive: true)) {
        if (entity is! File || !entity.path.endsWith('.dart')) continue;
        if (entity.readAsStringSync().contains('percentageLabel:')) {
          offenders.add(entity.path.replaceAll('\\', '/'));
        }
      }
      expect(
        offenders,
        [canonicalPicker],
        reason:
            'only the canonical picker may forward the backend-authored '
            'fee_disclosure.label; no payment surface may fabricate a rate',
      );

      final picker = _read(canonicalPicker);
      expect(picker, contains('percentageLabel: m.feeDisclosure?.label'));
      expect(
        picker.contains('percentBps') ||
            picker.contains('flatAmountRupiah') ||
            picker.contains('feeBaseAmount'),
        isFalse,
        reason:
            'the picker renders the backend label, never reverse-calculates',
      );
    });
  });

  group('payment-method trigger convergence (residue proof)', () {
    test('every trigger consumer uses the one canonical trigger', () {
      for (final path in _triggerConsumers) {
        final src = _read(path);
        expect(
          src.contains('PaymentMethodTrigger'),
          isTrue,
          reason: '$path must render through the canonical trigger',
        );
        expect(
          src.contains('PaymentMethodPickerSheet.show'),
          isTrue,
          reason:
              '$path must keep the canonical picker as its selection surface',
        );
        expect(
          src.contains('selectedMethodCode:'),
          isTrue,
          reason: '$path must forward the selected method code to the picker',
        );
      }
    });

    test('the obsolete local trigger renderers are purged', () {
      for (final path in _triggerConsumers) {
        final src = _read(path);
        for (final banned in _obsoleteRenderers) {
          expect(
            src.contains(banned),
            isFalse,
            reason: '$path must not keep the local renderer "$banned"',
          );
        }
      }
    });
  });

  group('one shared presentation authority', () {
    test('the canonical authorities survive', () {
      for (final path in <String>[
        'lib/shared/payment/payment_method_trigger.dart',
        'lib/shared/payment/payment_method_visuals.dart',
        'lib/shared/payment/payment_method_icon.dart',
        'lib/shared/payment/payment_method_fee_text.dart',
        'lib/domains/finance/transaction/payment/presentation/widgets/payment_method_picker_sheet.dart',
      ]) {
        expect(
          File(path).existsSync(),
          isTrue,
          reason: '$path must remain the canonical component',
        );
      }
    });

    test('the picker renders the fee, never the per-row transaction total', () {
      final src = _read(
        'lib/domains/finance/transaction/payment/presentation/widgets/'
        'payment_method_picker_sheet.dart',
      );
      expect(src, contains('PaymentMethodFeeText'));
      expect(src, contains('PaymentMethodIcon'));
      expect(
        src.contains('trailingText'),
        isFalse,
        reason:
            'the transaction total belongs to the summary, not every method row',
      );
      expect(
        src.contains('totalPayableAmount'),
        isFalse,
        reason: 'the picker must not render the backend total per option',
      );
    });

    test('the order payment info card uses the category icon authority', () {
      final src = _read(
        'lib/domains/commerce/transaction/order/presentation/widgets/'
        'order_payment_info_card.dart',
      );
      expect(src, contains('PaymentMethodIcon'));
      expect(src, contains('PaymentMethodVisuals'));
    });
  });
}
