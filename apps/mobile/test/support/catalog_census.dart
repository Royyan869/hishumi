import 'dart:convert';
import 'dart:io';

/// Every message key declared by the Indonesian template catalog.
Set<String> catalogMessageKeys({String root = '.'}) {
  final raw = File('$root/lib/l10n/app_id.arb').readAsStringSync();
  final arb = jsonDecode(raw) as Map<String, dynamic>;
  return arb.keys.where((key) => !key.startsWith('@')).toSet();
}

/// Strips comments and string literals so a key mentioned only in prose or in
/// a wire constant (`'gopay'`, a route path) is not mistaken for a rendered
/// catalog key. Interpolated expressions (`${...}` / `$name`) are preserved
/// because they are code.
String codeOnlySource(String source) {
  final out = StringBuffer();
  var i = 0;
  final n = source.length;

  never() => i >= n;

  while (!never()) {
    final c = source[i];
    final next = i + 1 < n ? source[i + 1] : '';

    if (c == '/' && next == '/') {
      while (i < n && source[i] != '\n') {
        i++;
      }
      continue;
    }

    if (c == '/' && next == '*') {
      i += 2;
      while (i < n &&
          !(source[i] == '*' && i + 1 < n && source[i + 1] == '/')) {
        i++;
      }
      i = i + 2 <= n ? i + 2 : n;
      continue;
    }

    final isRaw = (c == 'r' || c == 'R') && (next == "'" || next == '"');
    if (isRaw) {
      i++;
      continue;
    }

    if (c == "'" || c == '"') {
      final quote = c;
      final triple =
          i + 2 < n && source[i + 1] == quote && source[i + 2] == quote;
      if (triple) {
        i += 3;
        while (i < n) {
          if (source[i] == quote &&
              i + 2 < n &&
              source[i + 1] == quote &&
              source[i + 2] == quote) {
            i += 3;
            break;
          }
          i++;
        }
      } else {
        i++;
        while (i < n) {
          final ch = source[i];
          if (ch == r'\') {
            i += 2;
            continue;
          }
          if (ch == quote) {
            i++;
            break;
          }
          if (ch == r'$' && i + 1 < n && source[i + 1] == '{') {
            final start = i + 2;
            i += 2;
            var depth = 1;
            while (i < n && depth > 0) {
              if (source[i] == '{') depth++;
              if (source[i] == '}') depth--;
              i++;
            }
            out
              ..write(' ')
              ..write(source.substring(start, i > start ? i - 1 : i))
              ..write(' ');
            continue;
          }
          if (ch == r'$') {
            final start = i + 1;
            i = start;
            while (i < n && RegExp(r'[A-Za-z0-9_]').hasMatch(source[i])) {
              i++;
            }
            out
              ..write(' ')
              ..write(source.substring(start, i))
              ..write(' ');
            continue;
          }
          i++;
        }
      }
      out.write(' ');
      continue;
    }

    out.write(c);
    i++;
  }
  return out.toString();
}

/// Identifiers referenced by production source (`lib/`), excluding generated
/// localizations (which reference every key by definition) and excluding
/// comments / string literals. A key that only appears in prose or a wire
/// constant has no production consumer and is still an orphan.
///
/// Tests deliberately do not count either.
Set<String> sourceIdentifiers({String root = '.'}) {
  final identifiers = <String>{};
  final token = RegExp(r'[A-Za-z_][A-Za-z0-9_]*');
  final directory = Directory('$root/lib');
  if (!directory.existsSync()) return identifiers;
  for (final file in directory.listSync(recursive: true).whereType<File>()) {
    final path = file.path.replaceAll('\\', '/');
    if (!path.endsWith('.dart')) continue;
    if (path.contains('/generated/')) continue;
    for (final match in token.allMatches(
      codeOnlySource(file.readAsStringSync()),
    )) {
      identifiers.add(match.group(0)!);
    }
  }
  return identifiers;
}

/// Catalog keys with zero reference in source. While the cleanup is in flight
/// these are locked in `catalog_orphans_baseline.txt`; the ledger may only
/// shrink.
Set<String> orphanCatalogKeys({String root = '.'}) {
  final identifiers = sourceIdentifiers(root: root);
  return catalogMessageKeys(
    root: root,
  ).where((key) => !identifiers.contains(key)).toSet();
}

Set<String> readLedger(String path) {
  final file = File(path);
  if (!file.existsSync()) {
    throw StateError('missing cleanup ledger: $path');
  }
  return file
      .readAsLinesSync()
      .map((line) => line.trim())
      .where((line) => line.isNotEmpty && !line.startsWith('#'))
      .toSet();
}
