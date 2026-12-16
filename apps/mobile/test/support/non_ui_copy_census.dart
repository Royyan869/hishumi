import 'dart:io';

import 'wrong_layer_copy_census.dart';

/// A string literal in a non-presentation layer (core/data/domain/service)
/// that still reads like user-facing English copy.
class NonUiCopyCandidate {
  const NonUiCopyCandidate({
    required this.file,
    required this.line,
    required this.literal,
  });

  final String file;
  final int line;
  final String literal;

  String get key => '$file|$literal';
}

/// Reviewed literals that are deliberately not user copy: wire vocabulary,
/// headers, developer diagnostics, and internal exception messages that never
/// reach a rendered surface. Each entry needs a reason in review.
const Set<String> nonUiNonCopy = <String>{};

/// Files that own infrastructure diagnostics only (dependency-injection
/// misconfiguration, developer setup notes, deprecation guidance, and logging).
/// None of their literals is a rendered surface, so the census skips them as a
/// reviewed class rather than reporting every log message as debt.
const Set<String> _diagnosticFiles = <String>{
  'lib/core/providers/core_providers.dart',
  'lib/core/config/feature_flags.dart',
  'lib/core/config/seller_upgrade_config_service.dart',
  'lib/core/messaging/fcm_service_impl.dart',
  'lib/core/src/auth/app_role.dart',
  'lib/core/src/router/app_router.dart',
  'lib/core/websocket/websocket_service.dart',
  'lib/firebase_options.dart',
  'lib/domains/system/notification/data/notification_providers.dart',
  'lib/domains/system/notification/services/fcm_token_manager.dart',
  'lib/domains/system/notification/data/datasources/'
      'notification_remote_datasource.dart',
  'lib/domains/system/analytics/data/services/firebase_analytics_service.dart',
  'lib/domains/system/analytics/data/repositories/'
      'firebase_analytics_repository_impl.dart',
  'lib/domains/user/profile/data/models/api/user_api_models.dart',
  'lib/shared/services/logger_service.dart',
};

/// Reviewed non-copy literals inside otherwise mixed files. These are exact
/// decisions, not a blanket file exemption.
bool _isReviewedDiagnostic(String file, String literal) {
  if (file == 'lib/core/api/models/api_response.dart' &&
      (literal == 'Use ApiResponse<List<T>> with meta field instead' ||
          literal.startsWith('ApiError('))) {
    return true;
  }
  if (file == 'lib/core/common/result.dart' &&
      literal.startsWith('Transform error:')) {
    return true;
  }
  if (file == 'lib/core/services/s3_service.dart' &&
      literal.contains('must be watched before use')) {
    return true;
  }
  if (file == 'lib/core/api/exceptions/api_exception.dart' &&
      (literal.startsWith(r'$runtimeType(') ||
          literal.startsWith('ValidationException('))) {
    return true;
  }
  if (file == 'lib/shared/services/local_storage_service.dart' &&
      literal.startsWith('Error ')) {
    return true;
  }
  if (file == 'lib/shared/payment/payment_method_visuals.dart' &&
      literal == 'Transfer Bank') {
    // Indonesian payment-method name, not English copy.
    return true;
  }
  if ((file ==
              'lib/features/search/search/presentation/utils/'
                  'all_tab_sections.dart' ||
          file ==
              'lib/features/search/search/presentation/utils/'
                  'search_result_type_helper.dart') &&
      literal == 'For Sale') {
    // Canonical resource noun, locked by the share/report contract tests.
    return true;
  }
  if (file.endsWith('store_photo_upload_service.dart') &&
      literal == 'store photo') {
    // Internal media label, not rendered copy.
    return true;
  }
  if (file.endsWith('cover_photo_upload_service.dart') &&
      literal == 'cover photo') {
    // Internal media label, not rendered copy.
    return true;
  }
  if (file.endsWith('shipping_remote_datasource.dart') &&
      const <String>{
        'check delivery',
        'create shipping option',
        'create shipping quote',
        'get product shipping options',
        'get shipping option',
        'get shipping proof',
        'list shipping options',
        'update shipping option',
        'update shipping proof',
        'upload shipping proof',
      }.contains(literal)) {
    // Diagnostic context passed to the envelope decoder; the failure itself
    // is typed, so this label never reaches a rendered surface.
    return true;
  }
  if (file.endsWith('rating_api_models.dart') &&
      literal.startsWith('CreateRatingApiRequest(')) {
    // toString() diagnostics.
    return true;
  }
  if (file.endsWith('rating_entity.dart') && literal.startsWith('Rating(')) {
    // toString() diagnostics.
    return true;
  }
  if (file.endsWith('address_entity.dart') &&
      literal.startsWith('isPrimary:')) {
    // toString() diagnostics.
    return true;
  }
  if (file.endsWith('seller_tier_badge.dart') &&
      (literal == 'Elite Seller' || literal == 'Pro Seller')) {
    // Canonical seller-tier names, not translatable copy.
    return true;
  }
  if (file.endsWith('seller_subscription_payment_request.dart') &&
      (literal == 'Seller Subscription (1 Year)' ||
          literal == 'Seller Subscription - 1 Year Access')) {
    // Canonical subscription product names.
    return true;
  }
  if (file.endsWith('rating_api_datasource.dart') &&
      (literal == 'Helpful voting is not supported' ||
          literal.startsWith('Ratings are immutable'))) {
    // Deprecated legacy methods with no active consumers.
    return true;
  }
  if (file.endsWith('local_storage_service.dart') &&
      literal == 'Both access and refresh tokens are required') {
    // Storage precondition; never rendered.
    return true;
  }
  if (file.endsWith('search_history_notifier.dart') &&
      literal == 'Repository not initialized') {
    // Provider lifecycle guard; never rendered.
    return true;
  }
  if (file.endsWith('user_sync_service.dart') &&
      (literal == 'Backend session user mismatch' ||
          literal == 'Backend sync failed' ||
          literal == 'Firebase ID token is null - user not authenticated')) {
    // Auth-sync diagnostics; classification uses the machine code, not copy.
    return true;
  }
  if (file.endsWith('auth_controller.dart') &&
      literal == 'Session validation failed') {
    // Classification fallback; the visible auth surfaces use typed states.
    return true;
  }
  if ((file.endsWith('payment_repository_impl.dart') ||
          file.endsWith('payment.dart') ||
          file.endsWith('payment_request.dart') ||
          file.endsWith('seller_subscription_payment_request.dart')) &&
      const <String>{
        'Order ID is required',
        'Payment ID is required',
        'Pricing token is required',
        'Payment method is required',
        'Amount must be greater than 0',
        'Metadata must contain "type" field for callback routing',
        'Transaction ID is required',
        'User ID is required',
        'User display name is required',
        'User email is required',
        'Yearly fee cannot be negative',
      }.contains(literal)) {
    // Defensive repository/entity validation. The payment surface validates
    // with typed PaymentInitiationFailure before reaching these guards.
    return true;
  }
  if ((file.endsWith('comment_repository_impl.dart') ||
          file.endsWith('validate_comment_content_use_case.dart')) &&
      const <String>{
        'Post cannot be empty',
        'Post is too long (max 2000 characters)',
        'Comment must have content',
        'Post validation failed',
      }.contains(literal)) {
    // Legacy validation path with no active consumers; comment UI owns its
    // own validators.
    return true;
  }
  if (file.endsWith('like_notifier.dart') &&
      (literal == 'Target ID cannot be empty' ||
          literal == 'User ID cannot be empty')) {
    // Defensive guards; both IDs come from authenticated state.
    return true;
  }
  // REMOVED 4E-3A: get_profile_use_case.dart exemption removed with the file
  // (GetProfileUseCase purged as dead).
  return false;
}

/// Indonesian markers: a value containing any of these is not English copy.
final RegExp _indonesianMarker = RegExp(
  r'\b(yang|dan|atau|tidak|belum|sudah|anda|saya|kami|kita|dengan|untuk|dari|'
  r'pada|akan|harus|bisa|dapat|gagal|berhasil|silakan|mohon|tunggu|memuat|'
  r'kembali|tutup|kirim|ubah|tambah|pilih|hapus|simpan|batal|alamat|pesanan|'
  r'pembayaran|pengiriman|produk|penawaran|harga|stok|kategori|laporan|'
  r'bantuan|akun|profil|pengaturan|notifikasi|pesan|unggah|unduh|sedang|telah|'
  r'masih|jika|apabila|karena|agar|saat|ketika|wajib|diperlukan|kedaluwarsa|'
  r'tersedia|terdaftar|terverifikasi|ditolak|lokasi|izin|gunakan|fitur|coba|'
  r'terjadi|kesalahan|jaringan|diambil|dimuat|rekening|saldo|penarikan|'
  r'pengguna|pembeli|penjual|nomor|resi|kode)\b',
  caseSensitive: false,
);

/// English function words — the strongest evidence of a sentence.
final RegExp _englishFunction = RegExp(
  r'\b(the|a|an|please|your|you|not|and|or|for|with|this|that|these|those|is|'
  r'are|was|were|to|of|in|on|from|by|at|as|if|it|its|be|been|has|have|had|'
  r'will|would|can|could|should|must|may|might|do|does|did|than|then|there|'
  r'here|when|where|which|who|what|how|why|all|any|some|yes|no|up|down|out|'
  r'over|under|again|more|most|other|such|only|own|same|so|too|very|just|now|'
  r'cannot|unable|failed|invalid|missing|expired|denied|forbidden|unauthorized|'
  r'unsupported|unavailable|required)\b',
  caseSensitive: false,
);

/// English UI vocabulary that normally reaches a surface with a sentence.
const Set<String> _englishCore = <String>{
  'failed',
  'failure',
  'error',
  'success',
  'loading',
  'loaded',
  'invalid',
  'missing',
  'unable',
  'required',
  'available',
  'unavailable',
  'unsupported',
  'expired',
  'denied',
  'forbidden',
  'unauthorized',
  'conflict',
  'backend',
  'storage',
  'upload',
  'download',
  'presign',
  'network',
  'request',
  'response',
  'server',
  'client',
  'session',
  'token',
  'order',
  'payment',
  'product',
  'seller',
  'buyer',
  'shipping',
  'address',
  'profile',
  'account',
  'notification',
  'message',
  'comment',
  'report',
  'follow',
  'rating',
  'review',
  'auction',
  'bid',
  'promotion',
  'discount',
  'coupon',
  'refund',
  'dispute',
  'delivery',
  'courier',
  'wallet',
  'balance',
  'bank',
  'transaction',
  'verification',
  'document',
  'photo',
  'image',
  'video',
  'camera',
  'gallery',
  'search',
  'save',
  'cancel',
  'delete',
  'edit',
  'view',
  'create',
  'update',
  'remove',
  'change',
  'select',
  'enter',
  'choose',
  'continue',
  'submit',
  'retry',
  'refresh',
  'copy',
  'share',
  'block',
  'unblock',
  'like',
  'unlike',
};

/// Technical/wire vocabulary that must never be treated as copy by itself.
const Set<String> _technicalTokens = <String>{
  'Content-Type',
  'Content-Length',
  'Content-Disposition',
  'application/json',
  'multipart/form-data',
  'image/jpeg',
  'image/png',
  'image/webp',
  'video/mp4',
  'audio/',
  'text/plain',
  'Bearer ',
  'Authorization',
  'User-Agent',
  'Accept',
  'X-',
  'api/v1',
  'http://',
  'https://',
  'SELECT ',
  'INSERT ',
  'UPDATE ',
  'DELETE FROM',
  'CREATE TABLE',
  'ALTER TABLE',
  'BEGIN',
  'COMMIT',
  'ROLLBACK',
  'NOT NULL',
  'PRIMARY KEY',
  'FOREIGN KEY',
  'REFERENCES',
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
  'FormatException',
  'debugPrint',
  'print(',
  '_logger.',
  '_logger?.',
  '_logger!',
  'AppLogger',
  'logger.',
  'logger?.',
  'logger!',
  '_log(',
  '.log(',
  'throw ',
  'ValueKey(',
  'PageStorageKey',
  "Key('",
  'semanticsId',
  'key: const Key',
  '.contains(',
  '.startsWith(',
  '.endsWith(',
];

const List<String> _skipPreviousLineSuffixes = [
  '_logger.info(',
  '_logger.error(',
  '_logger.debug(',
  '_logger.warn(',
  '_logger.warning(',
  '_logger?.info(',
  '_logger?.error(',
  '_logger?.debug(',
  '_logger?.warn(',
  '_logger?.warning(',
  'logger.info(',
  'logger.error(',
  'logger.debug(',
  'logger.warn(',
  'logger.warning(',
  'logger?.info(',
  'logger?.error(',
  'logger?.debug(',
  'logger?.warn(',
  'logger?.warning(',
  'debugPrint(',
  'print(',
  'log(',
  '_log(',
];

final RegExp _literalPattern = RegExp(
  r'''(?<![\w])'(?:[^'\\]|\\.)*'|(?<![\w])"(?:[^"\\]|\\.)*"''',
);
final RegExp _wordPattern = RegExp(r"[A-Za-z][A-Za-z'’-]*");
final RegExp _sqlPattern = RegExp(
  r'\b(SELECT|INSERT|UPDATE|DELETE FROM|CREATE TABLE|ALTER TABLE|REFERENCES)\b',
);

/// True for a literal that plausibly reaches a user as an English sentence.
///
/// Conservative on purpose: technical literals, codes, paths and single tokens
/// are excluded; the ledger only holds real review candidates.
bool looksLikeNonUiCopy(String raw) {
  final text = raw.trim();
  if (text.isEmpty) return false;
  if (nonUiNonCopy.contains(text)) return false;
  if (!text.contains(' ')) return false;
  if (text.contains('_')) return false;
  if (text.contains('/') || text.contains('\\')) return false;
  if (text.contains('://')) return false;
  if (text.contains('@')) return false;
  if (text.contains('=')) return false;
  if (text.length > 220) return false;
  if (_sqlPattern.hasMatch(text)) return false;
  if (text.startsWith('{') || text.startsWith('[')) return false;
  if (_technicalTokens.any(text.contains)) return false;
  if (_indonesianMarker.hasMatch(text)) return false;
  if (text == text.toUpperCase()) return false;

  final words = _wordPattern
      .allMatches(text)
      .map((match) => match.group(0)!)
      .toList();
  if (words.length < 2) return false;
  if (words.every((word) => word == word.toUpperCase())) return false;

  final lower = text.toLowerCase();
  if (_englishFunction.hasMatch(lower)) return true;
  return words.any((word) => _englishCore.contains(word.toLowerCase()));
}

bool _startsDiagnosticCall(String leading) {
  return leading.startsWith('throw ') ||
      leading.startsWith('_logger.') ||
      leading.startsWith('_logger?.') ||
      leading.startsWith('await _logger.') ||
      leading.startsWith('await _logger?.') ||
      leading.startsWith('logger.') ||
      leading.startsWith('logger?.') ||
      leading.startsWith('await logger.') ||
      leading.startsWith('await logger?.') ||
      leading.startsWith('debugPrint(') ||
      leading.startsWith('print(') ||
      leading.startsWith('assert(') ||
      leading.startsWith('StateError(') ||
      leading.startsWith('ArgumentError(') ||
      leading.startsWith('FormatException(') ||
      leading.startsWith('UnsupportedError(') ||
      leading.startsWith('FlutterError');
}

/// Counts parentheses on [line], ignoring characters inside string literals.
int _parenDelta(String line) {
  var delta = 0;
  String? quote;
  var escaped = false;
  for (var index = 0; index < line.length; index++) {
    final char = line[index];
    if (quote != null) {
      if (escaped) {
        escaped = false;
        continue;
      }
      if (char == r'\') {
        escaped = true;
        continue;
      }
      if (char == quote) quote = null;
      continue;
    }
    if (char == "'" || char == '"') {
      quote = char;
      continue;
    }
    if (char == '(') delta++;
    if (char == ')') delta--;
  }
  return delta;
}

List<NonUiCopyCandidate> censusNonUiCopy({String root = '.'}) {
  final candidates = <NonUiCopyCandidate>[];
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
    final filePath = normalizedSourcePath(file.path);
    if (_diagnosticFiles.contains(filePath)) continue;
    final lines = file.readAsLinesSync();
    String? previousLine;
    var diagnosticDepth = 0;
    for (var index = 0; index < lines.length; index++) {
      final line = lines[index];
      final previous = previousLine?.trimRight() ?? '';
      previousLine = line;
      final leading = line.trimLeft();
      if (leading.startsWith('//') || leading.startsWith('*')) continue;
      if (diagnosticDepth > 0) {
        diagnosticDepth += _parenDelta(line);
        if (diagnosticDepth < 0) diagnosticDepth = 0;
        continue;
      }
      if (_startsDiagnosticCall(leading)) {
        diagnosticDepth = _parenDelta(line);
        if (diagnosticDepth > 0) continue;
      }
      if (_skipLineFragments.any(line.contains)) continue;
      if (_skipPreviousLineSuffixes.any(previous.endsWith)) continue;
      for (final match in _literalPattern.allMatches(line)) {
        final raw = match.group(0)!;
        final literal = raw.substring(1, raw.length - 1);
        if (!looksLikeNonUiCopy(literal)) continue;
        if (_isReviewedDiagnostic(filePath, literal)) continue;
        candidates.add(
          NonUiCopyCandidate(file: filePath, line: index + 1, literal: literal),
        );
      }
    }
  }
  return candidates;
}
