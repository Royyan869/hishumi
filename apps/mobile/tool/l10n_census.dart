// Cleanup-ledger generator. Run from apps/mobile:
//   dart tool/l10n_census.dart
// It rewrites the two ledgers in test/core/localization/ from the current
// source. The ledgers may only shrink; the ratchet tests enforce that.
import 'dart:io';

import '../test/support/catalog_census.dart' as catalog;
import '../test/support/id_catalog_language_census.dart' as id_language;
import '../test/support/non_ui_copy_census.dart' as non_ui;
import '../test/support/ui_copy_census.dart' as ui;
import '../test/support/wrong_layer_copy_census.dart' as wrong_layer;

void main() {
  final copy = ui.censusUiCopy(root: '.');
  final copyKeys = copy.map((candidate) => candidate.key).toSet().toList()
    ..sort();
  final copyFile = File('test/core/localization/ui_copy_baseline.txt');
  copyFile.writeAsStringSync(
    [
      '# UI copy cleanup ledger — regenerate with: dart tool/l10n_census.dart',
      '# Each line is "<file>|<literal>". The ratchet may only shrink this set.',
      ...copyKeys,
      '',
    ].join('\n'),
  );

  final orphans = catalog.orphanCatalogKeys(root: '.').toList()..sort();
  final orphanFile = File(
    'test/core/localization/catalog_orphans_baseline.txt',
  );
  orphanFile.writeAsStringSync(
    [
      '# Catalog key cleanup ledger — regenerate with: dart tool/l10n_census.dart',
      '# Keys with zero source reference. The ratchet may only shrink this set.',
      ...orphans,
      '',
    ].join('\n'),
  );

  final wrongLayerCopy = wrong_layer.censusWrongLayerCopy(root: '.');
  final wrongLayerKeys =
      wrongLayerCopy.map((candidate) => candidate.key).toSet().toList()..sort();
  final wrongLayerFile = File(
    'test/core/localization/wrong_layer_copy_baseline.txt',
  );
  wrongLayerFile.writeAsStringSync(
    [
      '# Wrong-layer copy cleanup ledger — regenerate with: dart tool/l10n_census.dart',
      '# Each line is "<file>|<literal>". The ratchet may only shrink this set.',
      ...wrongLayerKeys,
      '',
    ].join('\n'),
  );

  final idLanguage = id_language.censusIdCatalogLanguage(root: '.');
  final idLanguageFile = File(
    'test/core/localization/id_catalog_language_baseline.txt',
  );
  idLanguageFile.writeAsStringSync(
    [
      '# Indonesian-catalog language ledger — regenerate with: dart tool/l10n_census.dart',
      '# Each line is "<key>|<value>" for a value that still reads as English.',
      ...idLanguage.map(
        (candidate) =>
            '${candidate.key}|${candidate.value.replaceAll('\r', '').replaceAll('\n', r'\n')}',
      ),
      '',
    ].join('\n'),
  );

  final nonUiKeys =
      non_ui
          .censusNonUiCopy(root: '.')
          .map((candidate) => candidate.key)
          .toSet()
          .toList()
        ..sort();
  final nonUiFile = File('test/core/localization/non_ui_copy_baseline.txt');
  nonUiFile.writeAsStringSync(
    [
      '# Non-presentation copy ledger — regenerate with: dart tool/l10n_census.dart',
      '# Each line is "<file>|<literal>" for an English literal that may reach a surface.',
      ...nonUiKeys,
      '',
    ].join('\n'),
  );

  stdout.writeln(
    'ui_copy=${copyKeys.length} orphans=${orphans.length} '
    'wrong_layer_copy=${wrongLayerKeys.length} '
    'id_language=${idLanguage.length} non_ui_copy=${nonUiKeys.length} '
    'render_files=${Directory('lib').listSync(recursive: true).whereType<File>().where((f) => ui.isUiCopyFile(f.path)).length}',
  );
}
