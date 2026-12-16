// Applies reviewed Indonesian translations from tool/id_translations/*.tsv to
// lib/l10n/app_id.arb. Run from apps/mobile:
//   dart tool/apply_id_translations.dart
//
// Each TSV line is `<key>\t<value>`. Values may use `\n` for line breaks.
// The script refuses to apply a translation that changes the placeholder set.
import 'dart:convert';
import 'dart:io';

void main() {
  final dir = Directory('tool/id_translations');
  if (!dir.existsSync()) {
    stderr.writeln('missing directory: ${dir.path}');
    exit(1);
  }
  final files =
      dir
          .listSync()
          .whereType<File>()
          .where((file) => file.path.endsWith('.tsv'))
          .toList()
        ..sort((a, b) => a.path.compareTo(b.path));

  final translations = <String, String>{};
  for (final file in files) {
    for (final raw in file.readAsLinesSync()) {
      final line = raw.replaceAll('\r', '');
      if (line.trim().isEmpty || line.trimLeft().startsWith('#')) continue;
      final tab = line.indexOf('\t');
      if (tab <= 0) {
        stderr.writeln('bad line in ${file.path}: $line');
        exit(1);
      }
      final key = line.substring(0, tab).trim();
      final value = line.substring(tab + 1).replaceAll(r'\n', '\n');
      if (translations.containsKey(key)) {
        stderr.writeln('duplicate key: $key');
        exit(1);
      }
      translations[key] = value;
    }
  }
  if (translations.isEmpty) {
    stderr.writeln('no translations found');
    exit(1);
  }

  final arbFile = File('lib/l10n/app_id.arb');
  final lines = arbFile.readAsLinesSync();
  final linePattern = RegExp(r'^(\s*"([^"]+)":\s*)"(.*)"(,?)$');
  final applied = <String>{};
  final out = <String>[];

  for (final line in lines) {
    final match = linePattern.firstMatch(line);
    if (match == null) {
      out.add(line);
      continue;
    }
    final key = match.group(2)!;
    final translation = translations[key];
    if (translation == null) {
      out.add(line);
      continue;
    }
    final oldValue = jsonDecode('"${match.group(3)!}"') as String;
    final before = RegExp(
      r'\{[^}]*\}',
    ).allMatches(oldValue).map((m) => m.group(0)).toSet();
    final after = RegExp(
      r'\{[^}]*\}',
    ).allMatches(translation).map((m) => m.group(0)).toSet();
    if (before.length != after.length || !after.containsAll(before)) {
      stderr.writeln(
        'placeholder mismatch for $key: $oldValue -> $translation',
      );
      exit(1);
    }
    out.add('${match.group(1)}${jsonEncode(translation)}${match.group(4)}');
    applied.add(key);
  }

  final missing =
      translations.keys.where((key) => !applied.contains(key)).toList()..sort();
  if (missing.isNotEmpty) {
    stderr.writeln('keys not found in app_id.arb:\n${missing.join('\n')}');
    exit(1);
  }

  arbFile.writeAsStringSync('${out.join('\n')}\n');
  stdout.writeln('applied=${applied.length}');
}
