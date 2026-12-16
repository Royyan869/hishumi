import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/types/payment_types.dart';

void main() {
  group('PaymentFeeDisclosure.fromJson', () {
    test('parses the canonical backend disclosure verbatim', () {
      final d = PaymentFeeDisclosure.fromJson({
        'fee_type': 'percent',
        'percent_bps': 150,
        'flat_amount_rupiah': 0,
        'min_fee_rupiah': 500,
        'max_fee_rupiah': null,
        'fee_base_amount': 110000,
        'rate_source': 'public_baseline',
        'label': '1,5% dari Rp110.000 (min Rp500)',
      });

      expect(d, isNotNull);
      expect(d!.feeType, 'percent');
      expect(d.percentBps, 150);
      expect(d.minFeeRupiah, 500);
      expect(d.maxFeeRupiah, isNull);
      expect(d.feeBaseAmount, 110000);
      expect(d.rateSource, 'public_baseline');
      expect(d.label, '1,5% dari Rp110.000 (min Rp500)');
    });

    test('flat disclosure stays nominal-only', () {
      final d = PaymentFeeDisclosure.fromJson({
        'fee_type': 'flat',
        'percent_bps': 0,
        'flat_amount_rupiah': 4000,
        'min_fee_rupiah': null,
        'max_fee_rupiah': null,
        'fee_base_amount': 110000,
        'rate_source': 'public_baseline',
        'label': '',
      });

      expect(d, isNotNull);
      expect(d!.label, isNull);
    });

    test('a flat fee with a percentage label is rejected, not rendered', () {
      expect(
        PaymentFeeDisclosure.fromJson({
          'fee_type': 'flat',
          'percent_bps': 0,
          'flat_amount_rupiah': 4000,
          'fee_base_amount': 110000,
          'label': '1,5% dari Rp110.000',
        }),
        isNull,
      );
    });

    test('missing required fields never produces a disclosure', () {
      expect(
        PaymentFeeDisclosure.fromJson({
          'fee_type': 'percent',
          'percent_bps': 150,
          // no flat_amount_rupiah / fee_base_amount
        }),
        isNull,
      );
    });

    test('unknown fee type and invalid clamp range are rejected', () {
      expect(
        PaymentFeeDisclosure.fromJson({
          'fee_type': 'mystery',
          'percent_bps': 150,
          'flat_amount_rupiah': 0,
          'fee_base_amount': 110000,
        }),
        isNull,
      );
      expect(
        PaymentFeeDisclosure.fromJson({
          'fee_type': 'percent',
          'percent_bps': 150,
          'flat_amount_rupiah': 0,
          'min_fee_rupiah': 2000,
          'max_fee_rupiah': 1000,
          'fee_base_amount': 110000,
        }),
        isNull,
      );
    });
  });
}
