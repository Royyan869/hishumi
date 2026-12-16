import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

import '../../support/id_catalog_language_census.dart';

const _ledgerPath = 'test/core/localization/id_catalog_language_baseline.txt';

/// The compact ledger format is `<key>|<value>` so a reviewer can see the
/// English text without opening the catalog. Keys are the stable identity.
Set<String> _readLedger() {
  final lines = File(_ledgerPath).readAsLinesSync();
  final entries = <String>{};
  for (final raw in lines) {
    final line = raw.replaceAll('\r', '');
    final probe = line.trim();
    if (probe.isEmpty || probe.startsWith('#')) continue;
    entries.add(line.split('|').first);
  }
  return entries;
}

Set<String> _current() => censusIdCatalogLanguage(
  root: '.',
).map((candidate) => candidate.key).toSet();

void main() {
  group('Indonesian catalog language ratchet', () {
    test('no new English value may enter app_id.arb unclassified', () {
      final added = _current().difference(_readLedger()).toList()..sort();
      expect(
        added,
        isEmpty,
        reason:
            'app_id.arb is the Indonesian copy authority. These keys still '
            'read as English and are not classified. Translate them or add an '
            'explicit exemption with a reason:\n${added.join('\n')}',
      );
    });

    test('translated values must be pruned from the ledger', () {
      final resolved = _readLedger().difference(_current()).toList()..sort();
      expect(
        resolved,
        isEmpty,
        reason:
            'These keys no longer read as English. Prune them from '
            '$_ledgerPath so the debt list stays truthful:\n'
            '${resolved.join('\n')}',
      );
    });

    test('every exemption is real, reasoned, and still identical', () {
      final raw = File('lib/l10n/app_id.arb').readAsStringSync();
      final id = jsonDecode(raw) as Map<String, dynamic>;
      final en =
          jsonDecode(File('lib/l10n/app_en.arb').readAsStringSync())
              as Map<String, dynamic>;
      final offenders = <String>[];
      for (final entry in idCatalogLanguageExemptions.entries) {
        if (!id.containsKey(entry.key)) {
          offenders.add('${entry.key}: key does not exist');
        }
        if (entry.value.trim().isEmpty) {
          offenders.add('${entry.key}: exemption needs a reason');
        }
        if (id[entry.key] != en[entry.key]) {
          offenders.add(
            '${entry.key}: exemption is stale (ID and EN now differ)',
          );
        }
      }
      expect(offenders, isEmpty, reason: offenders.join('\n'));
    });

    test('the detector is not vacuous (negative proof)', () {
      // English sentences and labels are caught.
      expect(looksLikeEnglishValue('Please log in first'), isTrue);
      expect(looksLikeEnglishValue('Order Details'), isTrue);
      expect(looksLikeEnglishValue('Total Payment'), isTrue);
      expect(looksLikeEnglishValue('{count} item'), isTrue);
      expect(looksLikeEnglishValue('Settings'), isTrue);
      // Indonesian copy is accepted.
      expect(looksLikeEnglishValue('Silakan masuk terlebih dahulu'), isFalse);
      expect(looksLikeEnglishValue('Rincian Pesanan'), isFalse);
      expect(looksLikeEnglishValue('Beri Rating'), isFalse);
      // Shared loanwords and acronyms are not English debt.
      expect(looksLikeEnglishValue('Status'), isFalse);
      expect(looksLikeEnglishValue('Email'), isFalse);
      expect(looksLikeEnglishValue('KTP'), isFalse);
      expect(looksLikeEnglishValue('GoPay'), isFalse);
      // Pure placeholders carry no language.
      expect(looksLikeEnglishValue('{reason}'), isFalse);
    });
  });
}
