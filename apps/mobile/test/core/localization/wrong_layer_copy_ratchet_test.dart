import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

import '../../support/ui_copy_census.dart';
import '../../support/wrong_layer_copy_census.dart';

const _ledgerPath = 'test/core/localization/wrong_layer_copy_baseline.txt';

final RegExp _generated = RegExp(r'\.(g|freezed|gr|mocks|config)\.dart$');

/// Reads the debt ledger verbatim: a literal may legitimately end with a space
/// (string concatenation across lines), so content lines are not trimmed.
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
    censusWrongLayerCopy(root: '.').map((candidate) => candidate.key).toSet();

void main() {
  group('wrong-layer copy ratchet', () {
    test('no new hardcoded copy may appear outside presentation surfaces', () {
      final added = _current().difference(_readLedger()).toList()..sort();
      expect(
        added,
        isEmpty,
        reason:
            'Indonesian copy in core/data/domain/provider/service code must '
            'become a typed failure resolved through context.l10n. The '
            'cleanup ledger may only shrink:\n${added.join('\n')}',
      );
    });

    test('resolved copy must be pruned from the ledger', () {
      final resolved = _readLedger().difference(_current()).toList()..sort();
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
      expect(looksLikeWrongLayerCopy('Gagal membuat post'), isTrue);
      expect(looksLikeWrongLayerCopy(r'Upload gagal: $code'), isTrue);
      expect(looksLikeWrongLayerCopy('Perangkat tidak dikenal'), isTrue);
      expect(looksLikeWrongLayerCopy('Nomor Resi'), isTrue);
      // English is a separate classification pass and is not locked here.
      expect(looksLikeWrongLayerCopy('Presign failed'), isFalse);
      // Code vocabulary is never copy.
      expect(looksLikeWrongLayerCopy('invalid_otp_code'), isFalse);
      expect(looksLikeWrongLayerCopy('Content-Type'), isFalse);
      expect(looksLikeWrongLayerCopy('image/jpeg'), isFalse);
      expect(looksLikeWrongLayerCopy('MEDIA_STAGING_EXPIRED'), isFalse);
      // Reviewed non-copy decisions.
      expect(
        looksLikeWrongLayerCopy('Jakarta, Indonesia (Mock Location)'),
        isFalse,
      );
      // A single token is a label fragment, not a sentence.
      expect(looksLikeWrongLayerCopy('Gagal'), isFalse);
    });

    test('the two censuses partition lib without a gap', () {
      final files = Directory('lib')
          .listSync(recursive: true)
          .whereType<File>()
          .map((file) => normalizedSourcePath(file.path))
          .where((path) => path.endsWith('.dart'))
          .where((path) => !path.contains('/generated/'))
          .where((path) => !path.contains('/l10n/'))
          .where((path) => !_generated.hasMatch(path));
      final escapes = <String>[];
      for (final path in files) {
        if (isUiCopyFile(path) == isWrongLayerCopyFile(path)) {
          escapes.add(
            '$path ui=${isUiCopyFile(path)} '
            'wrongLayer=${isWrongLayerCopyFile(path)}',
          );
        }
      }
      expect(
        escapes,
        isEmpty,
        reason:
            'Every production Dart file must be owned by exactly one copy '
            'census, so a new file cannot escape both:\n${escapes.join('\n')}',
      );
    });
  });
}
