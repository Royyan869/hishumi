// Indonesian-catalog language report. Run from apps/mobile:
//   dart tool/id_catalog_report.dart
// Prints `<key>|<value>` for every value that still reads as English.
import 'dart:io';

import '../test/support/id_catalog_language_census.dart';

void main() {
  final candidates = censusIdCatalogLanguage(root: '.');
  for (final candidate in candidates) {
    final value = candidate.value.replaceAll('\r', '').replaceAll('\n', r'\n');
    stdout.writeln('${candidate.key}|$value');
  }
  stderr.writeln('count=${candidates.length}');
}
