// Non-presentation English-copy report. Run from apps/mobile:
//   dart tool/non_ui_copy_report.dart
import 'dart:io';

import '../test/support/non_ui_copy_census.dart';

void main() {
  final candidates = censusNonUiCopy(root: '.');
  for (final candidate in candidates) {
    final value = candidate.literal.replaceAll('\r', '').replaceAll('\n', r'\n');
    stdout.writeln('${candidate.file}:${candidate.line}|$value');
  }
  stderr.writeln('count=${candidates.length}');
}
