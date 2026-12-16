import 'dart:io';

/// Census of UI copy literals that still live in render surfaces.
///
/// This is intentionally a *high-confidence* detector: it only inspects
/// screens/widgets (not providers/data/domain), skips log/assert/key lines,
/// and ignores interpolation-only fragments, paths, identifiers and numbers.
/// The point is not to catch every possible string, but to provide a stable
/// ratchet that cannot grow and that must be pruned as copy moves to ARB.
class UiCopyCandidate {
  const UiCopyCandidate({
    required this.file,
    required this.line,
    required this.literal,
  });

  final String file;
  final int line;
  final String literal;

  String get key => '$file|$literal';
}

/// Values that look like copy but are not UI copy: proper nouns, brand names,
/// koi varieties, canonical wire constants (address nickname, support
/// categories, platform names) and font/directory names. Reviewed manually.
const Set<String> uiCopyProperNouns = {
  'For Sale',
  'For sale',
  'Shiro Utsuri',
  'Kohaku',
  'Sanke',
  'Showa',
  'Showas',
  'Tancho',
  'Bank Central Asia (BCA)',
  'Bank Mandiri',
  'Bank Rakyat Indonesia (BRI)',
  'Bank Negara Indonesia (BNI)',
  'CIMB Niaga',
  'Bank Permata',
  'Bank Danamon',
  'Bank Tabungan Negara (BTN)',
  'Bank Mega',
  'Bank Panin',
  'OCBC NISP',
  'Bank Syariah Indonesia (BSI)',
  'Bank Muamalat',
  'Indonesia',
  'Indonesia, Indonesia',
  'Marketplace',
  'Public',
  'Followers',
  'Private',
  'Instagram',
  'Facebook',
  'TikTok',
  'Twitter',
  'GoPay',
  'OVO',
  'DANA',
  'ShopeePay',
  'QRIS',
  'Roboto',
  'HiShumi',
  'Files',
  'Downloads/HiShumi',
  'Rumah',
  'Kantor',
  'Kost',
  'Gudang',
  'Apartemen',
  'Lainnya',
  'Greeting',
  'Acknowledgment',
  'Resolved',
  'Follow Up',
  'Closing',
};

/// Assertion/log/dev strings that are never rendered to users. Kept explicit
/// so the ratchet stays honest instead of silently broadening the heuristic.
const Set<String> uiCopyNonRenderable = {
  'ChatDetailScreen requires either a chatId or an otherUserId',
  'AppBottomSheetBase.contentAllocationOf(context) must be read inside',
  'a sheet presented by AppBottomSheetBase.show(...)',
  'AppDialog.confirm needs a message or custom content',
  'AppDialog.info needs a message or custom content',
  'AppDialog.info needs both secondaryLabel and onSecondary, or neither',
  'stepLabels must match totalSteps',
  'order.extendConfirmation rejected:',
  'For Sale CTA observation',
  'ProfileFeedTab unexpected load failure',
  'SignOutFlow: unexpected error during signOut',
  'FCM cleanup completed on logout',
  'FCM initialized for user',
  'Failed to cleanup FCM on logout',
  'Failed to initialize FCM',
  r'Edit Profile upload failed ($asset)',
  'store image version conflict',
  'store image version fetch',
  'store image version refresh',
  'store photo',
  'seller profile update',
  'struct field',
  'cannot unmarshal',
  'null value in column',
  'violates not-null constraint',
  'does not exist',
  'create city override failed',
  'failed to create city rule',
  'already has an active dispute',
  'active refund',
  'insufficient stock',
  'forSale not available',
  'shipping tidak available',
  'pengiriman tidak tersedia',
  'Backend preview returned unexpected value.',
  'opsi pengiriman',
  'not found',
  'Seller cancelled',
  'Seller cancelled from inventory',
  'Connection timed out',
  'Cannot reach HiShumi server',
  'Network error',
  'Please try again',
  'Invalid shipping mode: "\$shippingMode". Expected "quote" or "standard".',
  'Alamat pengiriman tidak valid',
  'Token harga tidak valid',
  'Waktu harga telah habis',
};

const List<String> _skipLineFragments = [
  'debugPrint',
  'print(',
  'AppLogger',
  '.log(',
  'assert(',
  'throw ',
  'StateError(',
  'ArgumentError(',
  'UnsupportedError(',
  'Exception(',
  'FlutterError',
  'require(',
  'logger.',
  'import ',
  'export ',
  'part ',
];

const List<String> _skipLineStructure = [
  'ValueKey(',
  'PageStorageKey',
  "Key('",
  'semanticsId',
  'key: const Key',
];

const String _indonesianWords =
    'Simpan|Batal|Hapus|Gagal|Berhasil|Silakan|Memuat|Kembali|Tutup|Kirim|Ubah|Tambah|Pilih|Anda|Belum|Sudah|Tidak|Coba|Alamat|Pesanan|Pembayaran|Pengiriman|Produk|Penawaran|Harga|Stok|Kategori|Laporan|Bantuan|Akun|Profil|Pengaturan|Notifikasi|Pesan|Unggah|Unduh';

final RegExp _literalPattern = RegExp(
  r'''(?<![\w])'(?:[^'\\]|\\.)*'|(?<![\w])"(?:[^"\\]|\\.)*"''',
);
final RegExp _indonesianWord = RegExp('\\b($_indonesianWords)\\b');
final RegExp _identifierLike = RegExp(r'^[a-z0-9_./:-]+$');
final RegExp _capitalized = RegExp(r'^[A-Z][a-z]');
final RegExp _onlyUppercase = RegExp(r'^[A-Z_]+$');
final RegExp _onlyNumbers = RegExp(r'^[0-9.,%:+\-\s]+$');
final RegExp _hasWord = RegExp(r'[A-Za-z]{2,}');
final RegExp _uiLayer = RegExp(r'/(screens|widgets)/');
final RegExp _nonUiLayer = RegExp(
  r'/(data|domain|repositories|use_cases|services|dto|providers)/',
);

bool looksLikeUiCopy(String raw) {
  final text = raw.trim();
  if (text.isEmpty) return false;
  if (uiCopyProperNouns.contains(text)) return false;
  if (uiCopyNonRenderable.contains(text)) return false;
  if (text == 'Rp') return false;
  // Brace interpolation fragments are formatting/keys, not static copy.
  if (text.contains(r'${')) return false;
  // Version strings are runtime data, not translatable copy.
  if (RegExp(r'^Version \d+(\.\d+)+$').hasMatch(text)) return false;
  if (text.startsWith('package:') ||
      text.startsWith('http') ||
      text.startsWith('/') ||
      text.startsWith('data:')) {
    return false;
  }
  final withoutInterpolation = text
      .replaceAll(RegExp(r'\$\{[^}]*\}'), '')
      .replaceAll(RegExp(r'\$[A-Za-z_][A-Za-z0-9_]*'), '');
  if (!_hasWord.hasMatch(withoutInterpolation)) return false;
  if (_onlyUppercase.hasMatch(withoutInterpolation)) return false;
  if (_onlyNumbers.hasMatch(withoutInterpolation)) return false;
  final hasSpace = withoutInterpolation.contains(' ');
  if (!hasSpace &&
      !_capitalized.hasMatch(withoutInterpolation) &&
      !_indonesianWord.hasMatch(withoutInterpolation)) {
    return false;
  }
  if (!hasSpace &&
      _identifierLike.hasMatch(withoutInterpolation) &&
      !_indonesianWord.hasMatch(withoutInterpolation)) {
    return false;
  }
  return true;
}

bool isUiCopyFile(String path) {
  final normalized = path.replaceAll('\\', '/');
  if (!normalized.endsWith('.dart')) return false;
  if (normalized.contains('/generated/') || normalized.contains('/l10n/')) {
    return false;
  }
  if (!_uiLayer.hasMatch(normalized) &&
      !normalized.contains('/shared/widgets/')) {
    return false;
  }
  if (_nonUiLayer.hasMatch(normalized)) return false;
  return true;
}

List<UiCopyCandidate> censusUiCopy({String root = '.'}) {
  final candidates = <UiCopyCandidate>[];
  final libDir = Directory('$root/lib');
  if (!libDir.existsSync()) {
    throw StateError('expected a lib/ directory under $root');
  }
  final files =
      libDir
          .listSync(recursive: true)
          .whereType<File>()
          .where((file) => isUiCopyFile(file.path))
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
      // A string literal on the line after a multi-line log call is not copy.
      if (previous.endsWith('logger.info(') ||
          previous.endsWith('logger.error(') ||
          previous.endsWith('logger.debug(') ||
          previous.endsWith('logger.warn(') ||
          previous.endsWith('debugPrint(') ||
          previous.endsWith('print(') ||
          previous.endsWith('log(') ||
          previous.endsWith('_log(')) {
        continue;
      }
      for (final match in _literalPattern.allMatches(line)) {
        final raw = match.group(0)!;
        final literal = raw.substring(1, raw.length - 1);
        if (!looksLikeUiCopy(literal)) continue;
        candidates.add(
          UiCopyCandidate(
            file: file.path.replaceAll('\\', '/'),
            line: index + 1,
            literal: literal,
          ),
        );
      }
    }
  }
  return candidates;
}
