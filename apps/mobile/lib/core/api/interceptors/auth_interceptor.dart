// ignore_for_file: unused_element, unused_field, unnecessary_non_null_assertion

import 'dart:async';

import 'package:dio/dio.dart';
import 'package:hishumi/core/api/request_ownership_metadata.dart';
import 'package:hishumi/core/src/interfaces/services/i_local_storage_service.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';

typedef SessionExpiredCallback = FutureOr<void> Function();
typedef HiShumiTokenFetcher = Future<String?> Function();
typedef RequestRetrier =
    Future<Response<dynamic>> Function(RequestOptions options);

/// Validates a creation-time request owner against the live session binding
/// at dispatch time. Returning false must fail the request closed.
typedef RequestOwnerValidator = bool Function(Object owner);

/// HiShumi refresh executor for tests — returns true on success, false on failure.
/// Production uses _dio.post with skipAuth.
typedef HiShumiRefreshExecutor = Future<bool> Function(String refreshToken);

class AuthInterceptor extends Interceptor {
  final ILoggerService? _logger;
  final ILocalStorageService? _localStorage;
  final HiShumiTokenFetcher? _hishumiFetcher;
  final HiShumiTokenFetcher? _refreshFetcher;
  final HiShumiRefreshExecutor? _refreshExecutor;
  final RequestRetrier? _requestRetrier;
  Dio? _dio;

  static SessionExpiredCallback? onSessionExpired;
  static bool _sessionExpirySignaled = false;

  // Single-flight for concurrent 401s
  Future<bool>? _ongoingRefresh;

  /// Owned-refresh delegate (R1.2-B).
  ///
  /// Static (not instance) on purpose, mirroring
  /// [ApiClient.ownershipStamper]: wiring the session authority must not
  /// disturb the accepted `implements ApiClient` test fakes, and production
  /// hosts exactly one interceptor. Set once by the session authority owner
  /// (AuthController); cleared on controller dispose. Null keeps the legacy
  /// storage-based single-flight path.
  ///
  /// Consulted only when the failed request carries a creation-time owner
  /// ([RequestOwnershipKeys.owner]). Requests without a stamped owner keep
  /// the legacy path below — never infer an owner here.
  static AuthRefreshHandler? ownedRefreshHandler;

  /// Dispatch-time currency check for a stamped request owner.
  ///
  /// The owner is recorded when the request is created; the live credential
  /// is read later in [onRequest]. This callback closes the gap where a
  /// request created under one session would otherwise be dispatched with a
  /// newer session's token. Null preserves legacy/test behavior.
  static RequestOwnerValidator? ownerValidator;

  AuthInterceptor({
    ILoggerService? logger,
    ILocalStorageService? localStorage,
    HiShumiTokenFetcher? hishumiTokenFetcher,
    HiShumiTokenFetcher? refreshTokenFetcher,
    HiShumiRefreshExecutor? refreshExecutor,
    RequestRetrier? requestRetrier,
    Dio? dio,
  }) : _logger = logger,
       _localStorage = localStorage,
       _hishumiFetcher = hishumiTokenFetcher,
       _refreshFetcher = refreshTokenFetcher,
       _refreshExecutor = refreshExecutor,
       _requestRetrier = requestRetrier,
       _dio = dio;

  void attachDio(Dio dio) {
    _dio = dio;
  }

  static void resetSessionExpiryGuard() {
    _sessionExpirySignaled = false;
  }

  static void Function() setSessionExpiredCallbackForTest(
    SessionExpiredCallback? callback,
  ) {
    final previous = onSessionExpired;
    final previousGuard = _sessionExpirySignaled;
    onSessionExpired = callback;
    _sessionExpirySignaled = false;
    return () {
      onSessionExpired = previous;
      _sessionExpirySignaled = previousGuard;
    };
  }

  Future<String?> _getHiShumiToken() async {
    final fetcher = _hishumiFetcher;
    if (fetcher != null) return fetcher();
    final storage = _localStorage;
    if (storage != null) {
      try {
        final result = await storage.readHiShumiAccessToken();
        if (result.isSuccess) {
          final token = result.data;
          if (token != null && token.trim().isNotEmpty) return token.trim();
        }
        if (result.isError) {
          _logger?.warning(
            'AuthInterceptor: readHiShumiAccessToken error — ${result.error}',
          );
        }
      } catch (e, st) {
        _logger?.error(
          'AuthInterceptor: readHiShumiAccessToken threw — $e',
          stackTrace: st,
        );
      }
      return null;
    }
    return null;
  }

  Future<String?> _getRefreshToken() async {
    final fetcher = _refreshFetcher;
    if (fetcher != null) return fetcher();
    final storage = _localStorage;
    if (storage != null) {
      try {
        final result = await storage.readHiShumiRefreshToken();
        if (result.isSuccess) {
          final token = result.data;
          if (token != null && token.trim().isNotEmpty) return token.trim();
        }
        if (result.isError) {
          _logger?.warning(
            'AuthInterceptor: readHiShumiRefreshToken error — ${result.error}',
          );
        }
      } catch (e, st) {
        _logger?.error(
          'AuthInterceptor: readHiShumiRefreshToken threw — $e',
          stackTrace: st,
        );
      }
      return null;
    }
    return null;
  }

  Future<void> _signalSessionExpiredOnce(String reason) async {
    if (_sessionExpirySignaled) {
      _logger?.debug(
        'AuthInterceptor: session-expired already signaled, skipping duplicate (reason=$reason)',
      );
      return;
    }
    _sessionExpirySignaled = true;
    _logger?.warning('AuthInterceptor: signaling session expired — $reason');
    final cb = onSessionExpired;
    if (cb == null) {
      _logger?.warning(
        'AuthInterceptor: no onSessionExpired listener — signal will not force logout',
      );
      return;
    }
    try {
      await cb();
    } catch (e, st) {
      _logger?.error(
        'AuthInterceptor: onSessionExpired threw — $e',
        stackTrace: st,
      );
    }
  }

  @override
  Future<void> onRequest(
    RequestOptions options,
    RequestInterceptorHandler handler,
  ) async {
    if (_shouldSkipAuth(options)) {
      _logger?.debug(
        'AuthInterceptor: skipping auth for ${options.method} ${options.path} (skipAuth)',
      );
      return handler.next(options);
    }
    // R1.2-C1 ownership enforcement at dispatch:
    // - bootstrap: attach live token (startup restore/logout need it; a
    //   bootstrap request never carries an owner, so no owner semantics).
    // - required/optional WITH a creation-time owner: attach live token only
    //   while the exact original owner remains current; currency is validated
    //   before and after the awaited token read, and again at 401 time by the
    //   owned path.
    // - required/optional WITHOUT an owner: never borrow the current
    //   session's token — send anonymous. A required request will 401 and
    //   fail closed downstream (no legacy refresh, no replay, no signal);
    //   an optional request executes anonymously as classified.
    // - unstamped (pre-pipeline/test doubles: no mode recorded): legacy live
    //   attach preserved.
    final stampedMode = options.extra[RequestOwnershipKeys.authMode];
    if (stampedMode is HishumiAuthMode &&
        stampedMode != HishumiAuthMode.bootstrap &&
        !options.extra.containsKey(RequestOwnershipKeys.owner)) {
      options.headers.remove('Authorization');
      _logger?.debug(
        'AuthInterceptor: no creation-time owner for $stampedMode request '
        '${options.method} ${options.path} — sending without Authorization '
        '(no cross-session attach)',
      );
      return handler.next(options);
    }

    // Creation-time owner must still be current at dispatch. Without this,
    // a request created under session A can attach session B's live token
    // because _getHiShumiToken reads storage at dispatch time.
    final owner = options.extra[RequestOwnershipKeys.owner];
    final validator = ownerValidator;
    bool isOwnerCurrent() {
      if (owner == null || validator == null) return true;
      try {
        return validator(owner);
      } catch (_) {
        return false;
      }
    }

    if (!isOwnerCurrent()) {
      options.headers.remove('Authorization');
      _logger?.warning(
        'AuthInterceptor: stale request owner for '
        '${options.method} ${options.path} — fail closed without Authorization',
      );
      return handler.next(options);
    }

    // CANONICAL VIEWER-IDENTITY RULE: the HiShumi access token is attached to
    // EVERY request that has one — including the public browse GETs. The
    // backend browse group is built on optional auth (StrictBrowse: no header
    // → anonymous, valid header → authenticated viewer with full context), and
    // viewer-scoped blocks (viewer_capabilities) are only correct when the
    // identity travels. A guest simply has no token, so it stays anonymous.
    String? token;
    try {
      token = await _getHiShumiToken();
    } catch (e, st) {
      _logger?.error(
        'AuthInterceptor: Error reading HiShumi token for ${options.path} - $e',
        stackTrace: st,
      );
    }

    // Revalidate the exact original owner after the asynchronous token read,
    // immediately before attaching the header. The session may switch while
    // the read is pending; a stale request must not dispatch with the newer
    // session's token or silently degrade into an owner-less request.
    if (!isOwnerCurrent()) {
      options.headers.remove('Authorization');
      _logger?.warning(
        'AuthInterceptor: request owner became stale during token read for '
        '${options.method} ${options.path} — rejecting without dispatch',
      );
      return handler.reject(
        DioException(
          requestOptions: options,
          type: DioExceptionType.unknown,
          message: 'Request owner is no longer current',
        ),
      );
    }

    if (token != null && token.isNotEmpty) {
      options.headers['Authorization'] = 'Bearer $token';
      _sessionExpirySignaled = false;
      _logger?.debug(
        'AuthInterceptor: HiShumi token attached for ${options.method} ${options.path} (len=${token.length})',
      );
    } else {
      _logger?.debug(
        'AuthInterceptor: No HiShumi access token for ${options.path} — sending without Authorization (no Firebase fallback)',
      );
    }
    handler.next(options);
  }

  @override
  Future<void> onError(
    DioException err,
    ErrorInterceptorHandler handler,
  ) async {
    if (_shouldSkipAuth(err.requestOptions)) return handler.next(err);
    if (err.response?.statusCode != 401) return handler.next(err);

    final reqPath = err.requestOptions.path;

    _logger?.warning('AuthInterceptor: Received 401 for $reqPath');

    // Browse GETs carry the token too, so a 401 there means a stale
    // credential — same single-flight refresh path as any other request.
    // (An anonymous request never receives a 401 from the browse group.)

    // Do not refresh the refresh endpoint itself
    if (_normalizeApiPath(reqPath) == '/auth/refresh') {
      _logger?.warning(
        'AuthInterceptor: 401 on /auth/refresh — not retrying, propagating',
      );
      return handler.next(err);
    }

    // Single-shot per-request marker
    if (err.requestOptions.extra['hishumi_retry'] == true) {
      _logger?.warning(
        'AuthInterceptor: Request already retried once — propagating 401',
      );
      return handler.next(err);
    }

    // Owned/coordinated path (R1.2-B/C1).
    //
    // When the session authority has wired its delegate, EVERY production
    // refresh decision goes through the shared coordinator with an explicit
    // owner, and owner-less 401s fail closed: no live-storage refresh, no
    // replay-as-current, no expiry signal. The autonomous legacy path below
    // is reachable only while unwired (unit-test doubles, pre-wiring
    // window) — it is not a production refresh consumer.
    final ownedHandler = AuthInterceptor.ownedRefreshHandler;
    if (ownedHandler != null) {
      if (err.requestOptions.extra[RequestOwnershipKeys.owner] != null) {
        await ownedHandler.handleUnauthorized(err, handler);
        return;
      }
      _logger?.warning(
        'AuthInterceptor: owner-less 401 for $reqPath — failing closed '
        '(no legacy refresh, no replay, no signal)',
      );
      return handler.next(err);
    }

    // UNWIRED-ONLY legacy path (test doubles / pre-wiring window).
    // Not a production consumer: production is always wired (AuthController
    // wires the delegate synchronously in build() before any request flows),
    // so this block is unreachable with the owned delegate installed.
    // Perform single-flight refresh
    final refreshed = await _sharedRefresh();
    if (!refreshed) {
      _logger?.warning(
        'AuthInterceptor: Refresh failed — propagating original 401 (no Firebase fallback)',
      );
      return handler.next(err);
    }

    // Refresh succeeded — retry original request once with new token
    try {
      final newToken = await _getHiShumiToken();
      if (newToken == null || newToken.isEmpty) {
        _logger?.warning(
          'AuthInterceptor: No HiShumi token after refresh — propagating 401',
        );
        return handler.next(err);
      }
      final opts = err.requestOptions;
      opts.headers['Authorization'] = 'Bearer $newToken';
      opts.extra['hishumi_retry'] = true;

      // Use requestRetrier seam if provided, else dio.fetch via attached Dio
      Response<dynamic> resp;
      final dio2 = _dio;
      if (_requestRetrier != null) {
        resp = await _requestRetrier!(opts);
      } else if (dio2 != null) {
        // Build new RequestOptions to preserve all metadata but with new headers/extra
        final retryOpts = RequestOptions(
          path: opts.path,
          baseUrl: opts.baseUrl,
          method: opts.method,
          headers: Map<String, dynamic>.from(opts.headers),
          data: opts.data,
          queryParameters: Map<String, dynamic>.from(opts.queryParameters),
          extra: Map<String, dynamic>.from(opts.extra),
          connectTimeout: opts.connectTimeout,
          sendTimeout: opts.sendTimeout,
          receiveTimeout: opts.receiveTimeout,
          responseType: opts.responseType,
          validateStatus: opts.validateStatus,
          followRedirects: opts.followRedirects,
          maxRedirects: opts.maxRedirects,
          requestEncoder: opts.requestEncoder,
          responseDecoder: opts.responseDecoder,
          listFormat: opts.listFormat,
          contentType: opts.contentType,
          onReceiveProgress: opts.onReceiveProgress,
          onSendProgress: opts.onSendProgress,
        );
        resp = await dio2.fetch(retryOpts);
      } else {
        // No dio available — cannot retry, propagate
        return handler.next(err);
      }
      return handler.resolve(resp);
    } catch (e, st) {
      _logger?.error(
        'AuthInterceptor: Retry after refresh threw — $e',
        stackTrace: st,
      );
      return handler.next(err);
    }
  }

  Future<bool> _sharedRefresh() async {
    // If a refresh is already in-flight, join it
    if (_ongoingRefresh != null) {
      _logger?.debug('AuthInterceptor: Joining ongoing refresh');
      return _ongoingRefresh!;
    }
    final completer = Completer<bool>();
    _ongoingRefresh = completer.future;
    bool result = false;
    try {
      result = await _doRefresh();
      completer.complete(result);
    } catch (e, st) {
      _logger?.error('AuthInterceptor: _doRefresh threw — $e', stackTrace: st);
      if (!completer.isCompleted) completer.complete(false);
      result = false;
    } finally {
      // Clear single-flight after completion — next 401 will start new refresh
      _ongoingRefresh = null;
    }
    return result;
  }

  Future<bool> _doRefresh() async {
    // If a test-provided refreshExecutor is present, delegate to it (counts refresh calls in tests)
    // Canonical race invariant applies to both paths: current stored refresh must still equal
    // the token we started with before committing any credential result.
    if (_refreshExecutor != null) {
      final token = await _getRefreshToken();
      if (token == null || token.isEmpty) {
        _logger?.warning(
          'AuthInterceptor: No refresh token available — cannot refresh',
        );
        return false;
      }
      bool executorResult = false;
      try {
        executorResult = await _refreshExecutor!(token);
      } catch (e, st) {
        _logger?.error(
          'AuthInterceptor: refreshExecutor threw — $e',
          stackTrace: st,
        );
        unawaited(_signalSessionExpiredOnce('refresh-executor-threw'));
        return false;
      }
      if (!executorResult) {
        unawaited(_signalSessionExpiredOnce('refresh-executor-failed'));
        return false;
      }
      // Race guard even for executor path: if logout/rotation cleared the token while
      // the executor was in flight, the result must be treated as stale.
      // This covers both executor-owns-save and interceptor-owns-save contracts:
      // if mismatch, we revoke any credential the executor may have persisted.
      try {
        final curRes = await _getRefreshToken();
        if (curRes != token) {
          _logger?.warning(
            'AuthInterceptor: Refresh token mismatch after executor (logout/rotation), treating as stale',
          );
          // If executor already persisted new credential after logout, remove it.
          // Best-effort: clear via storage if available; fetcher-only path will
          // naturally see stale on next read, but we still ensure local storage cleared.
          final storage = _localStorage;
          if (storage != null) {
            try {
              final curStorage = await storage.readHiShumiRefreshToken();
              if (curStorage.data != token) {
                await storage.clearHiShumiCredential();
              }
            } catch (_) {}
          }
          // Deliberate logout/rotation — the sign-out flow already owns the
          // auth state; no session-expired signal.
          return false;
        }
      } catch (_) {}
      return true;
    }

    final refreshToken = await _getRefreshToken();
    if (refreshToken == null || refreshToken.isEmpty) {
      _logger?.warning(
        'AuthInterceptor: No HiShumi refresh token — cannot refresh (no Firebase fallback)',
      );
      // No stored session → anonymous request; nothing to expire.
      return false;
    }

    final dio = _dio;
    if (dio == null) {
      _logger?.warning(
        'AuthInterceptor: No Dio attached — cannot execute refresh',
      );
      unawaited(_signalSessionExpiredOnce('refresh-unwired'));
      return false;
    }

    try {
      _logger?.info('AuthInterceptor: Executing HiShumi refresh');
      final resp = await dio.post(
        '/auth/refresh',
        data: {'refresh_token': refreshToken},
        options: Options(extra: {'skipAuth': true}),
      );
      final data = resp.data;
      // Backend wraps in {success, data: {access_token, refresh_token, ...}} or direct
      Map<String, dynamic>? payload;
      if (data is Map<String, dynamic>) {
        if (data.containsKey('success')) {
          if (data['success'] != true) {
            _logger?.warning(
              'AuthInterceptor: Refresh envelope success=false — ${data['error']}',
            );
            unawaited(_signalSessionExpiredOnce('refresh-rejected'));
            return false;
          }
          final d = data['data'];
          if (d is Map<String, dynamic>) payload = d;
        } else {
          payload = data;
        }
      }
      if (payload == null) {
        _logger?.warning('AuthInterceptor: Refresh response payload null');
        unawaited(_signalSessionExpiredOnce('refresh-malformed'));
        return false;
      }
      final access = payload['access_token']?.toString().trim();
      final refresh = payload['refresh_token']?.toString().trim();
      if (access == null ||
          access.isEmpty ||
          refresh == null ||
          refresh.isEmpty) {
        _logger?.warning(
          'AuthInterceptor: Refresh payload missing tokens — access=${access?.length} refresh=${refresh?.length}',
        );
        unawaited(_signalSessionExpiredOnce('refresh-missing-tokens'));
        return false;
      }
      final storage = _localStorage;
      if (storage == null) {
        _logger?.warning(
          'AuthInterceptor: No storage to persist rotated credential',
        );
        unawaited(_signalSessionExpiredOnce('refresh-unpersistable'));
        return false;
      }
      // Race guard: logout may have cleared/rotated the refresh token while this refresh was in flight
      try {
        final curRes = await storage.readHiShumiRefreshToken();
        final cur = curRes.data?.trim();
        if (cur != refreshToken) {
          _logger?.warning(
            'AuthInterceptor: Refresh token mismatch (logout/rotation), aborting credential save',
          );
          // Deliberate logout/rotation — sign-out flow owns the auth state.
          return false;
        }
      } catch (_) {}
      final saveRes = await storage.saveHiShumiCredential(access, refresh);
      if (saveRes.isError) {
        _logger?.warning(
          'AuthInterceptor: saveHiShumiCredential failed — ${saveRes.error}',
        );
        unawaited(_signalSessionExpiredOnce('refresh-save-failed'));
        return false;
      }
      _logger?.info(
        'AuthInterceptor: HiShumi credential rotated (new access len=${access.length})',
      );
      return true;
    } catch (e, st) {
      _logger?.error(
        'AuthInterceptor: Refresh request threw — $e',
        stackTrace: st,
      );
      // Only an /auth/refresh response that rejects the session per the auth
      // contract proves the session is dead (401 invalid/reused/not-found,
      // 403 account not active, 404 user gone). Timeout, connection drop,
      // unreachable server, and 5xx leave the session possibly valid
      // server-side: keep credentials, skip the session-expired signal, and
      // let the next request retry the refresh once connectivity returns.
      final status = e is DioException ? e.response?.statusCode : null;
      if (status == 401 || status == 403 || status == 404) {
        unawaited(_signalSessionExpiredOnce('refresh-rejected'));
        return false;
      }
      _logger?.warning(
        'AuthInterceptor: Refresh transport failure — keeping credentials, will retry on next request',
      );
      return false;
    }
  }

  bool _shouldSkipAuth(RequestOptions options) =>
      options.extra['skipAuth'] == true;

  static String _normalizeStatic(String path) {
    if (path == '/api/v1') return '/';
    if (path.startsWith('/api/v1/')) return path.substring('/api/v1'.length);
    return path;
  }

  String _normalizeApiPath(String path) => _normalizeStatic(path);
}
