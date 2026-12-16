/// Canonical discount-code contract.
///
/// This is the ONE client-side authority, mirroring the Go entity helper and
/// the PostgreSQL CHECK constraint exactly:
///
///   code = ASCII_TRIM_6(code) then ASCII_UPPERCASE
///   and must match ^[A-Z0-9]{3,20}$
///
/// ASCII_TRIM_6 trims only space, tab, LF, VT, FF, CR at the edges. No Unicode
/// case mapping or Unicode whitespace handling is applied: those can differ
/// between Dart, Go and PostgreSQL, and are not part of the contract.
library;

const int discountCodeMinLength = 3;
const int discountCodeMaxLength = 20;

const int _asciiSpace = 0x20;
const int _asciiTab = 0x09;
const int _asciiLf = 0x0A;
const int _asciiVt = 0x0B;
const int _asciiFf = 0x0C;
const int _asciiCr = 0x0D;

const int _asciiUpperA = 0x41;
const int _asciiUpperZ = 0x5A;
const int _asciiLowerA = 0x61;
const int _asciiLowerZ = 0x7A;
const int _asciiZero = 0x30;
const int _asciiNine = 0x39;

bool _isAsciiWhitespace(int codeUnit) =>
    codeUnit == _asciiSpace ||
    codeUnit == _asciiTab ||
    codeUnit == _asciiLf ||
    codeUnit == _asciiVt ||
    codeUnit == _asciiFf ||
    codeUnit == _asciiCr;

/// ASCII TRIM (six whitespace characters at the edges) then ASCII UPPERCASE.
String normalizeDiscountCode(String input) {
  var start = 0;
  var end = input.length;
  while (start < end && _isAsciiWhitespace(input.codeUnitAt(start))) {
    start++;
  }
  while (end > start && _isAsciiWhitespace(input.codeUnitAt(end - 1))) {
    end--;
  }

  final buffer = StringBuffer();
  for (var i = start; i < end; i++) {
    final unit = input.codeUnitAt(i);
    if (unit >= _asciiLowerA && unit <= _asciiLowerZ) {
      buffer.writeCharCode(unit - (_asciiLowerA - _asciiUpperA));
    } else {
      buffer.writeCharCode(unit);
    }
  }
  return buffer.toString();
}

/// Typed discount-code contract error. Display copy is resolved by the
/// presentation layer (`discount_code_labels.dart`).
enum DiscountCodeError { required, invalidCharacters, tooShort, tooLong }

/// Returns the typed contract error for [input], or null when valid.
DiscountCodeError? discountCodeError(String? input) {
  final code = normalizeDiscountCode(input ?? '');
  if (code.isEmpty) {
    return DiscountCodeError.required;
  }

  for (final unit in code.codeUnits) {
    final allowed =
        (unit >= _asciiUpperA && unit <= _asciiUpperZ) ||
        (unit >= _asciiZero && unit <= _asciiNine);
    if (!allowed) {
      return DiscountCodeError.invalidCharacters;
    }
  }

  if (code.length < discountCodeMinLength) {
    return DiscountCodeError.tooShort;
  }
  if (code.length > discountCodeMaxLength) {
    return DiscountCodeError.tooLong;
  }
  return null;
}

/// True when [input] satisfies the canonical discount-code contract.
bool isValidDiscountCode(String? input) => discountCodeError(input) == null;
