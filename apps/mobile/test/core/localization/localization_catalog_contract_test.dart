import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/src/localization/localization_provider.dart';
import 'package:hishumi/generated/app_localizations.dart';

import '../../support/catalog_census.dart';

const _idPath = 'lib/l10n/app_id.arb';
const _enPath = 'lib/l10n/app_en.arb';
const _l10nConfigPath = 'l10n.yaml';

final _topLevelKey = RegExp(r'^  "([^"]+)"\s*:', multiLine: true);
final _placeholder = RegExp(r'\{(\w+)\}');

String _read(String path) => File(path).readAsStringSync();

Map<String, dynamic> _decode(String path) =>
    jsonDecode(_read(path)) as Map<String, dynamic>;

Set<String> _messageKeys(Map<String, dynamic> arb) =>
    arb.keys.where((key) => !key.startsWith('@')).toSet();

int _duplicateKeyCount(String raw) {
  final keys = _topLevelKey
      .allMatches(raw)
      .map((match) => match.group(1)!)
      .toList();
  return keys.length - keys.toSet().length;
}

void main() {
  group('localization catalog contract', () {
    test('Indonesian owns the template and carries no BOM', () {
      final config = _read(_l10nConfigPath);
      expect(config, contains('template-arb-file: app_id.arb'));

      for (final path in [_idPath, _enPath]) {
        final bytes = File(path).readAsBytesSync();
        final hasBom =
            bytes.length >= 3 &&
            bytes[0] == 0xEF &&
            bytes[1] == 0xBB &&
            bytes[2] == 0xBF;
        expect(hasBom, isFalse, reason: '$path must not start with a BOM');
      }
    });

    test('both locales expose the same message keys', () {
      final idKeys = _messageKeys(_decode(_idPath));
      final enKeys = _messageKeys(_decode(_enPath));

      expect(idKeys.difference(enKeys), isEmpty);
      expect(enKeys.difference(idKeys), isEmpty);
    });

    test('no duplicate keys in either catalog', () {
      expect(_duplicateKeyCount(_read(_idPath)), 0);
      expect(_duplicateKeyCount(_read(_enPath)), 0);
    });

    test('only the template carries @ metadata', () {
      final idArb = _decode(_idPath);
      final enArb = _decode(_enPath);

      expect(
        idArb.keys.where((key) => key.startsWith('@') && key != '@@locale'),
        isNotEmpty,
        reason: 'the Indonesian template must own placeholder metadata',
      );
      expect(
        enArb.keys.where((key) => key.startsWith('@') && key != '@@locale'),
        isEmpty,
        reason: 'app_en.arb is a translation and must not carry metadata',
      );
    });

    test('placeholders match between locales', () {
      final idArb = _decode(_idPath);
      final enArb = _decode(_enPath);

      for (final key in _messageKeys(idArb)) {
        final idPlaceholders = _placeholder
            .allMatches(idArb[key] as String)
            .map((match) => match.group(1))
            .toSet();
        final enPlaceholders = _placeholder
            .allMatches(enArb[key] as String)
            .map((match) => match.group(1))
            .toSet();

        expect(
          enPlaceholders,
          idPlaceholders,
          reason: 'placeholder mismatch for "$key"',
        );
      }
    });

    test('catalog contains no mojibake artifacts', () {
      const artifacts = ['â€', 'â†', 'Â©'];
      for (final path in [_idPath, _enPath]) {
        final raw = _read(path);
        for (final artifact in artifacts) {
          expect(
            raw.contains(artifact),
            isFalse,
            reason: '$path still contains "$artifact"',
          );
        }
      }
    });

    test('the generated locale list is the single authority', () {
      final languageCodes = AppLocalizations.supportedLocales
          .map((locale) => locale.languageCode)
          .toSet();

      expect(languageCodes, {'en', 'id'});
      expect(defaultAppLocale().languageCode, 'id');
    });

    test('dead-feature scaffolding never returns to the catalog', () {
      final dead = RegExp(r'(ComingSoon|ManagementInProgress)$');
      for (final path in [_idPath, _enPath]) {
        for (final key in _messageKeys(_decode(path))) {
          expect(
            dead.hasMatch(key),
            isFalse,
            reason: '$path still declares dead scaffolding key "$key"',
          );
        }
      }
    });

    test('prices are never baked into translated copy', () {
      final money = RegExp(r'\bRp\s?\d');
      for (final path in [_idPath, _enPath]) {
        final arb = _decode(path);
        for (final key in _messageKeys(arb)) {
          expect(
            money.hasMatch(arb[key] as String),
            isFalse,
            reason:
                '$path bakes a price into "$key"; use plan data + formatter',
          );
        }
      }
    });

    test('orphan keys are locked to the cleanup ledger', () {
      const ledgerPath = 'test/core/localization/catalog_orphans_baseline.txt';
      final baseline = readLedger(ledgerPath);
      final current = orphanCatalogKeys(root: '.');

      final added = current.difference(baseline).toList()..sort();
      expect(
        added,
        isEmpty,
        reason:
            'New catalog keys have no consumer. Use them or delete them; the '
            'cleanup ledger may only shrink:\n${added.join('\n')}',
      );

      final resolved = baseline.difference(current).toList()..sort();
      expect(
        resolved,
        isEmpty,
        reason:
            'These orphan keys are gone. Prune them from $ledgerPath so the '
            'debt list stays truthful:\n${resolved.join('\n')}',
      );
    });

    test('the orphan detector is not vacuous (negative proof)', () {
      final identifiers = sourceIdentifiers(root: '.');
      expect(identifiers.contains('settings'), isTrue);
      expect(identifiers.contains('__unused_identifier_sentinel__'), isFalse);

      expect(catalogMessageKeys(root: '.').contains('settings'), isTrue);
      expect(orphanCatalogKeys(root: '.'), isEmpty);
    });
  });
}
