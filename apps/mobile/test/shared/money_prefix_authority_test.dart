import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// Money display authority: IDR is not locale-aware and the `Rp` prefix must
/// come from [CurrencyUtils]. This ratchet forbids new raw `Rp` literals in
/// production code outside the money core (CurrencyUtils, the projection
/// envelope, and the formatter shim).
const _allowed = {
  'lib/shared/utils/currency_utils.dart',
  'lib/shared/domain/entities/resource_projection.dart',
  'lib/shared/utils/app_formatters.dart',
};

final _rawPrefix = RegExp(r"""(['"])Rp""");
final _embeddedRupiah = RegExp(r'Rp\s*\$\{');

List<String> scanMoneyPrefixes(String source) {
  final offenders = <String>[];
  final lines = source.split('\n');
  for (var i = 0; i < lines.length; i++) {
    final line = lines[i];
    final leading = line.trimLeft();
    if (leading.startsWith('//') || leading.startsWith('*')) continue;
    if (_rawPrefix.hasMatch(line) || _embeddedRupiah.hasMatch(line)) {
      offenders.add('${i + 1}: $line');
    }
  }
  return offenders;
}

void main() {
  test('production code never spells the Rupiah prefix itself', () {
    final files = Directory('lib')
        .listSync(recursive: true)
        .whereType<File>()
        .where((file) {
          final path = file.path.replaceAll('\\', '/');
          if (!path.endsWith('.dart')) return false;
          if (path.contains('/generated/') || path.contains('/l10n/')) {
            return false;
          }
          return !_allowed.contains(path);
        });

    final offenders = <String>[];
    for (final file in files) {
      final path = file.path.replaceAll('\\', '/');
      for (final hit in scanMoneyPrefixes(file.readAsStringSync())) {
        offenders.add('$path:$hit');
      }
    }
    expect(
      offenders,
      isEmpty,
      reason:
          'Money display must go through CurrencyUtils (formatInt/prefix/'
          'symbol). Raw Rp literals found:\n${offenders.join('\n')}',
    );
  });

  test('CurrencyUtils owns the prefix and symbol constants', () {
    final source = File(
      'lib/shared/utils/currency_utils.dart',
    ).readAsStringSync();
    expect(source, contains("static const String prefix = 'Rp ';"));
    expect(source, contains("static const String symbol = 'Rp';"));
  });

  test('the detector is not vacuous (negative proof)', () {
    expect(scanMoneyPrefixes("final amount = 'Rp 10.000';"), isNotEmpty);
    expect(
      scanMoneyPrefixes("final amount = 'Bid minimum: Rp \${x}';"),
      isNotEmpty,
    );
    expect(
      scanMoneyPrefixes('final amount = CurrencyUtils.formatInt(1000);'),
      isEmpty,
    );
    expect(scanMoneyPrefixes('// Rp in a comment is fine'), isEmpty);
  });
}
