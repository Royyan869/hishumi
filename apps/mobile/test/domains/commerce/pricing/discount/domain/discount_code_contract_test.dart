import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/discount_code_contract.dart';

void main() {
  group('normalizeDiscountCode', () {
    test('uppercases ASCII lowercase only', () {
      expect(normalizeDiscountCode('save10'), 'SAVE10');
      expect(normalizeDiscountCode('Save10'), 'SAVE10');
      expect(normalizeDiscountCode('SAVE10'), 'SAVE10');
    });

    test('trims exactly the six ASCII whitespace characters at both edges', () {
      for (final ws in [' ', '\t', '\n', '\v', '\f', '\r']) {
        expect(
          normalizeDiscountCode('$ws${ws}save10$ws$ws'),
          'SAVE10',
          reason: 'whitespace U+${ws.codeUnitAt(0).toRadixString(16)}',
        );
      }
      expect(normalizeDiscountCode(' \t\n\v\f\rsave10 \t\n\v\f\r'), 'SAVE10');
    });

    test('does not trim or case-map non-ASCII characters', () {
      expect(normalizeDiscountCode('\u00A0save10'), '\u00A0SAVE10');
      expect(normalizeDiscountCode('save10\u3000'), 'SAVE10\u3000');
      expect(normalizeDiscountCode('ß'), 'ß');
      expect(normalizeDiscountCode('ẞ'), 'ẞ');
      expect(normalizeDiscountCode('ı'), 'ı');
      expect(normalizeDiscountCode('İ'), 'İ');
    });
  });

  group('discountCodeError', () {
    test('accepts 3 and 20 characters', () {
      expect(discountCodeError('ABC'), isNull);
      expect(discountCodeError('A1B'), isNull);
      expect(discountCodeError('ABCDEFGHIJKLMNOPQRST'), isNull);
      expect(discountCodeError('  abc  '), isNull, reason: 'lowercase + trim');
    });

    test('rejects empty and lengths outside 3-20', () {
      expect(discountCodeError(''), isNotNull);
      expect(discountCodeError('A'), isNotNull);
      expect(discountCodeError('AB'), isNotNull);
      expect(discountCodeError('ABCDEFGHIJKLMNOPQRSTU'), isNotNull);
    });

    test('rejects every character outside A-Z and 0-9', () {
      for (final code in [
        'SAV E10',
        'SAVE\t10',
        'SAVE\n10',
        'SAVE-10',
        'SAVE_10',
        'SAVE10!',
        'SAVE#10',
        'SAVE.10',
        'SAVE/10',
        'SAVE%10',
        '\u00A0SAVE10',
        'SAVE10\u3000',
        'SAVE\u300010',
        'SAVE\u200B10',
        'ßßß',
        'ẞẞẞ',
        'ÄBC',
        'ＡＢＣ',
        '😀😀😀',
        'ABC😀',
      ]) {
        expect(discountCodeError(code), isNotNull, reason: 'code $code');
      }
    });

    test('isValidDiscountCode mirrors the error helper', () {
      expect(isValidDiscountCode('SAVE10'), isTrue);
      expect(isValidDiscountCode('SAVE-10'), isFalse);
      expect(isValidDiscountCode(null), isFalse);
    });
  });
}
