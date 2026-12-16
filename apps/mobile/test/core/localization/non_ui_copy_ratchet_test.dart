import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

import '../../support/non_ui_copy_census.dart';

const _ledgerPath = 'test/core/localization/non_ui_copy_baseline.txt';

Set<String> _readLedger() {
  final lines = File(_ledgerPath).readAsLinesSync();
  final entries = <String>{};
  for (final raw in lines) {
    final line = raw.replaceAll('\r', '');
    final probe = line.trim();
    if (probe.isEmpty || probe.startsWith('#')) continue;
    entries.add(line);
  }
  return entries;
}

Set<String> _current() =>
    censusNonUiCopy(root: '.').map((candidate) => candidate.key).toSet();

void main() {
  group('non-presentation copy ratchet', () {
    test('no new English copy may enter a non-presentation layer', () {
      final added = _current().difference(_readLedger()).toList()..sort();
      expect(
        added,
        isEmpty,
        reason:
            'English copy in core/data/domain/service code must become a typed '
            'failure resolved through context.l10n. The review ledger may only '
            'shrink:\n${added.join('\n')}',
      );
    });

    test('resolved copy must be pruned from the ledger', () {
      final resolved = _readLedger().difference(_current()).toList()..sort();
      expect(
        resolved,
        isEmpty,
        reason:
            'These ledger entries no longer exist in source. Prune them from '
            '$_ledgerPath so the review list stays truthful:\n'
            '${resolved.join('\n')}',
      );
    });

    test('the detector is not vacuous (negative proof)', () {
      // User-facing English candidates are caught.
      expect(looksLikeNonUiCopy('Failed to load shipping options'), isTrue);
      expect(looksLikeNonUiCopy('Empty response from server'), isTrue);
      expect(looksLikeNonUiCopy('An unexpected error occurred'), isTrue);
      // Indonesian copy is not a candidate here (the wrong-layer census owns it).
      expect(looksLikeNonUiCopy('Gagal memuat opsi pengiriman'), isFalse);
      // Wire/technical vocabulary is never copy.
      expect(looksLikeNonUiCopy('Content-Type'), isFalse);
      expect(looksLikeNonUiCopy('application/json'), isFalse);
      expect(looksLikeNonUiCopy('invalid_otp_code'), isFalse);
      expect(looksLikeNonUiCopy('MEDIA_STAGING_EXPIRED'), isFalse);
      expect(looksLikeNonUiCopy('/api/v1/orders'), isFalse);
    });
  });
}
