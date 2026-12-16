import 'dart:io';

import 'ui_copy_census.dart';

/// Census of Indonesian, render-visible copy that still lives OUTSIDE
/// presentation surfaces (core / data / domain / providers / services / shared).
///
/// Together with [censusUiCopy] this partitions `lib/`: every non-generated
/// Dart file is owned by exactly one census, so a new file cannot escape both.
/// The classifier here is stricter than the UI one because non-UI code is full
/// of identifiers, wire constants, MIME types, headers, machine codes and log
/// messages. Precision matters more than recall: a ledger entry must be a real
/// cleanup candidate, otherwise the ratchet becomes noise nobody prunes.
///
/// Scope is deliberately Indonesian copy. English/technical strings in these
/// layers are a separate classification pass (parser/log/internal vs copy) and
/// are not locked here yet.
class WrongLayerCopyCandidate {
  const WrongLayerCopyCandidate({
    required this.file,
    required this.line,
    required this.literal,
  });

  final String file;
  final int line;
  final String literal;

  String get key => '$file|$literal';
}

/// Reviewed non-copy literals found in non-presentation code: seed/mock data,
/// external contract vocabulary and developer-only diagnostics. Each entry is
/// an explicit decision, never a heuristic escape hatch.
const Set<String> wrongLayerNonCopy = {
  // Mock/dev location seeds in LocationService.
  'Jakarta, Indonesia (Mock Location)',
  'Jakarta Selatan, Jakarta, Indonesia',
  'Bandung, Jawa Barat, Indonesia',
  'Surabaya, Jawa Timur, Indonesia',
  'Yogyakarta, DIY, Indonesia',
  'Bali, Indonesia',
  // Developer setup diagnostics in GoogleConfig.configurationError.
  r'Google Maps API key belum dikonfigurasi.\n',
  'Isi lib/core/src/config/google_config.dart dengan client key yang',
  'sudah dibatasi di Google Cloud.',
};

const List<String> _skipLineFragments = [
  'import ',
  'export ',
  'part ',
  'assert(',
  'StateError(',
  'ArgumentError(',
  'UnsupportedError(',
  'FlutterError',
  'debugPrint',
  'print(',
  '_logger.',
  'AppLogger',
  'logger.',
  '.log(',
];

const List<String> _skipLineStructure = [
  'ValueKey(',
  'PageStorageKey',
  "Key('",
  'semanticsId',
  'key: const Key',
];

const List<String> _skipPreviousLineSuffixes = [
  '_logger.info(',
  '_logger.error(',
  '_logger.debug(',
  '_logger.warn(',
  'logger.info(',
  'logger.error(',
  'logger.debug(',
  'logger.warn(',
  'debugPrint(',
  'print(',
  'log(',
  '_log(',
];

final RegExp _literalPattern = RegExp(
  r'''(?<![\w])'(?:[^'\\]|\\.)*'|(?<![\w])"(?:[^"\\]|\\.)*"''',
);
final RegExp _wordPattern = RegExp(r'[A-Za-z]{2,}');

/// Closed Indonesian vocabulary. A literal without one of these markers is
/// treated as English/technical vocabulary and left for the later pass.
final RegExp _indonesianMarker = RegExp(
  r'\b(yang|dan|atau|tidak|belum|sudah|anda|saya|kami|kita|dengan|untuk|dari|'
  r'pada|akan|harus|bisa|dapat|gagal|berhasil|silakan|mohon|tunggu|memuat|'
  r'kembali|tutup|kirim|ubah|tambah|pilih|hapus|simpan|batal|alamat|pesanan|'
  r'pembayaran|pengiriman|produk|penawaran|harga|stok|kategori|laporan|'
  r'bantuan|akun|profil|pengaturan|notifikasi|pesan|unggah|unduh|sedang|telah|'
  r'masih|jika|apabila|karena|agar|saat|ketika|wajib|diperlukan|kedaluwarsa|'
  r'kadaluarsa|tersedia|terdaftar|terverifikasi|ditolak|lokasi|izin|aktifkan|'
  r'gunakan|fitur|coba|terjadi|kesalahan|jaringan|terduga|dimuat|ambil|'
  r'dapatkan|mendapatkan|melebihi|minimal|maksimal|jumlah|saldo|rekening|'
  r'penarikan|verifikasi|penerima|pengguna|pembatalan|pengembalian|belanja|'
  r'toko|penjual|pembeli|nomor|resi)\b',
  caseSensitive: false,
);
final RegExp _generatedSuffix = RegExp(r'\.(g|freezed|gr|mocks|config)\.dart$');

/// True for a literal that reads like a sentence a user could be shown.
///
/// Deliberately conservative:
/// - single-token strings (no space) are keys, paths, MIME types, headers,
///   wire codes or identifiers, never sentences;
/// - fewer than two words is a label fragment, not copy;
/// - all-uppercase words are constants;
/// - reviewed non-copy literals are excluded.
bool looksLikeWrongLayerCopy(String raw) {
  final text = raw.trim();
  if (text.isEmpty) return false;
  if (uiCopyProperNouns.contains(text)) return false;
  if (uiCopyNonRenderable.contains(text)) return false;
  if (wrongLayerNonCopy.contains(text)) return false;
  // A sentence needs whitespace; tokens with none are code vocabulary.
  if (!text.contains(' ')) return false;
  final stripped = text
      .replaceAll(RegExp(r'\$\{[^}]*\}'), ' ')
      .replaceAll(RegExp(r'\$[A-Za-z_][A-Za-z0-9_]*'), ' ');
  final words = _wordPattern
      .allMatches(stripped)
      .map((match) => match.group(0)!)
      .toList();
  if (words.length < 2) return false;
  if (words.every((word) => word == word.toUpperCase())) return false;
  if (!_indonesianMarker.hasMatch(stripped)) return false;
  return true;
}

/// Normalizes a path to a `lib/...` form that does not depend on how the
/// caller spelled the root (`./lib` on Windows vs `lib` elsewhere).
String normalizedSourcePath(String path) {
  var normalized = path.replaceAll('\\', '/');
  while (normalized.startsWith('./')) {
    normalized = normalized.substring(2);
  }
  return normalized;
}

/// Files owned by the wrong-layer census: everything in `lib/` that the UI
/// census does not own, minus generated sources and the catalog itself.
bool isWrongLayerCopyFile(String path) {
  final normalized = normalizedSourcePath(path);
  if (!normalized.endsWith('.dart')) return false;
  if (normalized.contains('/generated/') || normalized.contains('/l10n/')) {
    return false;
  }
  if (_generatedSuffix.hasMatch(normalized)) return false;
  return !isUiCopyFile(normalized);
}

List<WrongLayerCopyCandidate> censusWrongLayerCopy({String root = '.'}) {
  final candidates = <WrongLayerCopyCandidate>[];
  final libDir = Directory('$root/lib');
  if (!libDir.existsSync()) {
    throw StateError('expected a lib/ directory under $root');
  }
  final files =
      libDir
          .listSync(recursive: true)
          .whereType<File>()
          .where((file) => isWrongLayerCopyFile(file.path))
          .toList()
        ..sort((a, b) => a.path.compareTo(b.path));

  for (final file in files) {
    final lines = file.readAsLinesSync();
    String? previousLine;
    for (var index = 0; index < lines.length; index++) {
      final line = lines[index];
      final previous = previousLine?.trimRight() ?? '';
      previousLine = line;
      final leading = line.trimLeft();
      if (leading.startsWith('//') || leading.startsWith('*')) continue;
      if (_skipLineFragments.any(line.contains)) continue;
      if (_skipLineStructure.any(line.contains)) continue;
      // A literal on the line after a multi-line log call is a log message,
      // not copy that reaches a screen.
      if (_skipPreviousLineSuffixes.any(previous.endsWith)) continue;
      for (final match in _literalPattern.allMatches(line)) {
        final raw = match.group(0)!;
        final literal = raw.substring(1, raw.length - 1);
        if (!looksLikeWrongLayerCopy(literal)) continue;
        candidates.add(
          WrongLayerCopyCandidate(
            file: normalizedSourcePath(file.path),
            line: index + 1,
            literal: literal,
          ),
        );
      }
    }
  }
  return candidates;
}
