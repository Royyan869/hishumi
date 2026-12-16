import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

import '../../support/ui_copy_census.dart';

const _ledgerPath = 'test/core/localization/ui_copy_baseline.txt';

/// Reads the debt ledger verbatim: literals may legitimately end with a space
/// (e.g. a money prefix), so content lines are not trimmed.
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

void main() {
  group('UI copy ratchet', () {
    test('no new hardcoded copy may appear in render surfaces', () {
      final baseline = _readLedger();
      final current = censusUiCopy(
        root: '.',
      ).map((candidate) => candidate.key).toSet();
      final added = current.difference(baseline).toList()..sort();
      expect(
        added,
        isEmpty,
        reason:
            'New literal copy in render code must move to the ARB catalog '
            '(context.l10n). The cleanup ledger may only shrink:\n'
            '${added.join('\n')}',
      );
    });

    test('resolved copy must be pruned from the ledger', () {
      final baseline = _readLedger();
      final current = censusUiCopy(
        root: '.',
      ).map((candidate) => candidate.key).toSet();
      final resolved = baseline.difference(current).toList()..sort();
      expect(
        resolved,
        isEmpty,
        reason:
            'These ledger entries no longer exist in source. Prune them from '
            '$_ledgerPath so the debt list stays truthful:\n'
            '${resolved.join('\n')}',
      );
    });

    test('the detector is not vacuous (negative proof)', () {
      expect(looksLikeUiCopy('Gagal memuat data'), isTrue);
      expect(looksLikeUiCopy('Pilih Metode Pembayaran'), isTrue);
      expect(looksLikeUiCopy('Belum terverifikasi'), isTrue);
      expect(looksLikeUiCopy('package:flutter/material.dart'), isFalse);
      expect(looksLikeUiCopy('lib/l10n/app_id.arb'), isFalse);
      expect(looksLikeUiCopy('Bank Mandiri'), isFalse);
      expect(looksLikeUiCopy('For Sale'), isFalse);
      expect(looksLikeUiCopy(r'Gagal upload $error'), isTrue);
    });
  });
}
