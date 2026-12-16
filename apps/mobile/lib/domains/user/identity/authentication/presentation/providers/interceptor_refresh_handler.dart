import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart' show visibleForTesting;
import 'package:hishumi/core/api/request_ownership_metadata.dart'
    show AuthRefreshHandler, HishumiAuthMode;
import 'package:hishumi/core/src/interfaces/services/i_local_storage_service.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'auth_controller.dart' show SessionBinding;
import 'credential_gate.dart';
import 'refresh_coordinator.dart';
import 'refresh_intent_marker.dart';
import 'request_ownership.dart' show readRequestAuthMode, readRequestOwner;

/// Currency check for one session refresh owner.
///
/// Must synchronously report whether [owner]'s binding is still the live
/// session binding (userId + generation). Implemented by AuthController as
/// `ref.read(sessionBindingProvider) == owner.binding`.
typedef SessionOwnerValidity = bool Function(SessionRefreshOwner owner);

/// Definitive-expiry signal for one session refresh owner.
///
/// Invoked (fire-and-forget) only when the refresh POST provably rejected
/// the session (401/403/404 or a success=false envelope) AND the owner is
/// still current. The receiver validates the binding again before acting, so
/// a stale signal can never sign out a newer session (H1).
typedef SessionExpirySignal = Future<void> Function(SessionRefreshOwner owner);

/// Owned 401 handling for the interceptor (R1.2-B).
///
/// One instance is constructed by AuthController and published as
/// [AuthInterceptor.ownedRefreshHandler]. It owns NO session authority:
/// comes exclusively from [isSessionOwnerCurrent], persistence discipline
/// from [gate], and consumption serialization from [coordinator].
///
/// Concurrency contract (why the ordering below is race-safe):
/// - The owner is captured at request-creation time (never live-read here)
///   and re-validated synchronously before queueing, after every async gap
///   that precedes a side effect, and again before replay.
/// - Every session transition bumps the generation BEFORE touching
///   credentials, so a credential read that observes a current owner
///   necessarily observed that owner's own token: a newer session's save
///   cannot land between the final synchronous re-check and POST dispatch
///   (no event-loop turn in between), and a newer session that commits
///   mid-flight only orphans the stale owner's own family — the gate still
///   refuses the save (stale ticket), so newer credentials are never
///   overwritten or cleared.
class InterceptorRefreshHandler implements AuthRefreshHandler {
  InterceptorRefreshHandler({
    required Dio dio,
    required ILocalStorageService storage,
    required RefreshCoordinator coordinator,
    required CredentialGate gate,
    required RefreshIntentMarker refreshMarker,
    required SessionOwnerValidity isSessionOwnerCurrent,
    required SessionExpirySignal onDefinitiveExpiry,
    ILoggerService? logger,
    this.acquireTimeout = const Duration(seconds: 30),
  }) : _dio = dio,
       _storage = storage,
       _coordinator = coordinator,
       _gate = gate,
       _refreshMarker = refreshMarker,
       _isSessionOwnerCurrent = isSessionOwnerCurrent,
       _onDefinitiveExpiry = onDefinitiveExpiry,
       _logger = logger;

  final Dio _dio;
  final ILocalStorageService _storage;
  final RefreshCoordinator _coordinator;
  final CredentialGate _gate;

  /// Permanent intent marker (R2-b). Written with the exact token about to
  /// be POSTed, before dispatch, so a process death can never leave an
  /// unknown-consumption token without recovery evidence. Never deleted by
  /// this handler: settlements only report outcomes.
  final RefreshIntentMarker _refreshMarker;
  final SessionOwnerValidity _isSessionOwnerCurrent;
  final SessionExpirySignal _onDefinitiveExpiry;
  final ILoggerService? _logger;

  /// How long a waiter parks behind an active lease before refusing with
  /// [RefreshDenial.waitTimeout]. A timeout never grants a lease and never
  /// issues a competing POST.
  final Duration acquireTimeout;

  @override
  Future<void> handleUnauthorized(
    DioException err,
    ErrorInterceptorHandler handler,
  ) async {
    final binding = readRequestOwner(err.requestOptions);
    if (binding == null) {
      // Ownership unknown: never substitute the current session's binding.
      // The interceptor only delegates here for stamped requests; reaching
      // this branch means the stamp was dropped — fail closed.
      return handler.next(err);
    }
    // R1.2-C1 mode enforcement: bootstrap work owns explicit request-specific
    // ownership and must never enter session refresh, even if a caller forced
    // an owner onto it (the stamper drops those; this is defense in depth).
    if (readRequestAuthMode(err.requestOptions) ==
        HishumiAuthMode.bootstrap) {
      return handler.next(err);
    }
    final owner = SessionRefreshOwner(binding);
    // Fast fail-closed pre-check (synchronous): a stale owner never queues,
    // never joins, and never observes another owner's settlement.
    if (!_isSessionOwnerCurrent(owner)) {
      _logger?.debug(
        'OwnedRefresh: stale owner $owner — failing closed, no refresh',
      );
      return handler.next(err);
    }

    RefreshRunOutcome outcome;
    try {
      outcome = await _coordinator.runOwned(
        owner: owner,
        isOwnerCurrent:
            (presented) =>
                presented is SessionRefreshOwner &&
                _isSessionOwnerCurrent(presented),
        waitTimeout: acquireTimeout,
        work: (_) => executeOwnedRefresh(owner),
        onError: (_, _) => RefreshSettlement.postOutcomeUnknown,
      );
    } catch (e, stackTrace) {
      // runOwned maps work errors via onError, so this is unreachable in
      // practice; fail closed rather than replay.
      _logger?.error(
        'OwnedRefresh: coordinator threw — $e',
        stackTrace: stackTrace,
      );
      return handler.next(err);
    }

    switch (outcome) {
      case RefreshCompleted(:final settlement):
        await _settleOwned(
          settlement,
          owner: owner,
          err: err,
          handler: handler,
        );
      case RefreshJoined(:final settlement):
        // Same-owner joiners share the settlement enum only — no credential
        // values cross the boundary (the coordinator type carries none).
        // failedBeforePost needs no re-attempt: it means no POST happened
        // (missing token or pre-POST staleness), and a same-value joiner
        // would observe the identical storage state.
        await _settleOwned(
          settlement,
          owner: owner,
          err: err,
          handler: handler,
        );
      case RefreshRefused(:final denial):
        _logger?.debug('OwnedRefresh: refused ($denial) for $owner');
        return handler.next(err);
    }
  }

  Future<void> _settleOwned(
    RefreshSettlement settlement, {
    required SessionRefreshOwner owner,
    required DioException err,
    required ErrorInterceptorHandler handler,
  }) async {
    switch (settlement) {
      case RefreshSettlement.completedAndVerified:
        // Only a verified replacement for a still-current owner may replay,
        // and only under its original binding.
        await _replayIfCurrent(owner: owner, err: err, handler: handler);
      case RefreshSettlement.failedBeforePost:
      case RefreshSettlement.postOutcomeUnknown:
      case RefreshSettlement.postConsumedButPersistenceFailed:
      case RefreshSettlement.ownerBecameStale:
        // Fail closed: propagate the original 401. No replay of a possibly
        // consumed token, no retry, no expiry signal from here (a definitive
        // rejection already signaled inside executeOwnedRefresh with its own
        // currency check).
        return handler.next(err);
    }
  }

  /// Executes the single owned refresh POST plus gated persistence (R1.2-D).
  ///
  /// The coordinator lease is held by the caller ([handleUnauthorized] via
  /// runOwned) across this whole method: the lease is NOT released between
  /// the server-side consumption and the local persistence/readback, so a
  /// waiter can never observe incomplete refresh persistence.
  ///
  /// Settlement mapping:
  /// - [RefreshSettlement.completedAndVerified]: POST rotated the pair and
  ///   the replacement was persisted + read back under a current ticket.
  /// - [RefreshSettlement.failedBeforePost]: no POST was issued by this
  ///   attempt (missing token, read failure, marker block, or pre-POST
  ///   staleness). For this attempt nothing was consumed — but that implies
  ///   nothing about retry safety: a marker-blocked token must not be
  ///   retried either, and every later attempt re-inspects before deciding.
  /// - [RefreshSettlement.postOutcomeUnknown]: a POST may have consumed the
  ///   single-use token (transport failure, malformed payload, or definitive
  ///   server rejection). The same token must never be retried.
  /// - [RefreshSettlement.postConsumedButPersistenceFailed]: the POST
  ///   succeeded but no verified replacement was persisted. Fail closed.
  /// - [RefreshSettlement.ownerBecameStale]: ownership was lost before a
  ///   side effect. Nothing was saved, cleared, or signaled for the newer era.
  @visibleForTesting
  Future<RefreshSettlement> executeOwnedRefresh(
    SessionRefreshOwner owner,
  ) async {
    if (!_isSessionOwnerCurrent(owner)) {
      return RefreshSettlement.ownerBecameStale;
    }
    String? refreshToken;
    try {
      final res = await _storage.readHiShumiRefreshToken();
      if (res.isError) return RefreshSettlement.failedBeforePost;
      refreshToken = res.data;
    } catch (_) {
      return RefreshSettlement.failedBeforePost;
    }
    if (!_isSessionOwnerCurrent(owner)) {
      return RefreshSettlement.ownerBecameStale;
    }
    // R2-b token identity: the token is opaque and exact. Leading/trailing
    // whitespace is rejected as invalid input instead of being silently
    // normalized, so the marker below always snapshots the exact bytes that
    // would be POSTed. No POST is issued for a rejected token.
    if (refreshToken == null ||
        refreshToken.isEmpty ||
        refreshToken != refreshToken.trim()) {
      return RefreshSettlement.failedBeforePost;
    }

    // R2-c explicit-token inspection: a token whose previous POST outcome
    // is unresolved must never be submitted again in this process. The
    // marker is compared against T itself — the exact bytes about to be
    // recorded and dispatched — not against a storage re-read, so the
    // decision cannot observe a different value than the POST input.
    // T inspected == T recorded == T POSTed: the credential is never
    // re-read between inspection and dispatch.
    final intent = await _refreshMarker.inspectToken(
      refreshToken: refreshToken,
    );
    if (!_isSessionOwnerCurrent(owner)) {
      // Became stale across the inspection gap: no POST, no save, no
      // replay, no signal for the newer era.
      return RefreshSettlement.ownerBecameStale;
    }
    switch (intent) {
      case RefreshIntentInspection.match:
      case RefreshIntentInspection.corrupt:
      case RefreshIntentInspection.storageReadFailure:
        // match: this exact token may already have been consumed by an
        // earlier POST whose outcome was unknowable — never submit it
        // again. corrupt/unreadable: absence of evidence is not evidence
        // of safety — fail closed without a POST. This attempt issued no
        // POST (failedBeforePost); the token is NOT thereby safe to retry:
        // every later attempt re-inspects and blocks again while the
        // marker still matches. No save, no clear, no replay, no signal.
        return RefreshSettlement.failedBeforePost;
      case RefreshIntentInspection.mismatch:
      case RefreshIntentInspection.markerAbsent:
        break;
    }

    // R2-b intent recording: the marker captures the exact POST input
    // before dispatch. A marker write failure (or uncertain result) forbids
    // the POST — without a recorded intent, a crash would leave consumption
    // status unknowable with no recovery evidence.
    final markerRes = await _refreshMarker.recordIntent(
      refreshToken: refreshToken,
    );
    if (markerRes.isError) {
      _logger?.warning(
        'OwnedRefresh: marker write failed — refusing POST',
      );
      return RefreshSettlement.failedBeforePost;
    }
    if (!_isSessionOwnerCurrent(owner)) {
      // Re-validated after the marker-write gap: the marker now holds this
      // owner's exact token, so a future boot can quarantine it if needed.
      // No POST is issued for the stale owner; no save, no replay, no signal.
      return RefreshSettlement.ownerBecameStale;
    }

    // No await sits between the final synchronous currency check above and
    // the POST dispatch of the token just read: a newer session's save
    // cannot land in between (generation bumps precede credential writes, so
    // any post-save read would already have failed the checks above).
    Map<String, dynamic>? payload;
    try {
      final resp = await _dio.post(
        '/auth/refresh',
        data: {'refresh_token': refreshToken},
        options: Options(extra: {'skipAuth': true}),
      );
      payload = _refreshPayloadOrNull(resp.data);
      if (payload == null) {
        // success=false envelope: the server refused the rotation without
        // issuing a pair. The token is dead but nothing was consumed into a
        // replacement — never retry it; the session is provably over.
        if (_isSessionOwnerCurrent(owner)) {
          _signalExpiry(owner, 'refresh-rejected-envelope');
        }
        return RefreshSettlement.postOutcomeUnknown;
      }
    } on DioException catch (e, stackTrace) {
      final status = e.response?.statusCode;
      if (status == 401 || status == 403 || status == 404) {
        // Definitive server rejection (invalid/reused/not-found, inactive,
        // gone): the session is dead server-side. Signal only while current.
        _logger?.warning(
          'OwnedRefresh: refresh POST rejected (status=$status) for $owner',
        );
        if (_isSessionOwnerCurrent(owner)) {
          _signalExpiry(owner, 'refresh-rejected');
        }
        return RefreshSettlement.postOutcomeUnknown;
      }
      _logger?.warning(
        'OwnedRefresh: refresh transport failure — keeping credentials, '
        'no retry of the same token',
      );
      _logger?.debug('OwnedRefresh: transport error — $e');
      _logger?.error(
        'OwnedRefresh: transport failure detail',
        stackTrace: stackTrace,
      );
      return RefreshSettlement.postOutcomeUnknown;
    } catch (e, stackTrace) {
      _logger?.error(
        'OwnedRefresh: refresh POST threw — $e',
        stackTrace: stackTrace,
      );
      return RefreshSettlement.postOutcomeUnknown;
    }

    final access = payload['access_token']?.toString().trim();
    final rotated = payload['refresh_token']?.toString().trim();
    if (access == null ||
        access.isEmpty ||
        rotated == null ||
        rotated.isEmpty) {
      // 200 without usable tokens: consumption is unknowable (the server may
      // or may not have rotated). Never retry the same token, and never
      // treat an unproven death as a logout — fail closed without a signal.
      _logger?.warning('OwnedRefresh: refresh payload missing tokens');
      return RefreshSettlement.postOutcomeUnknown;
    }

    if (!_isSessionOwnerCurrent(owner)) {
      // Became stale mid-flight: the POST consumed this owner's own token
      // (read while current), but the replacement must never overwrite the
      // newer era's credentials.
      return RefreshSettlement.ownerBecameStale;
    }

    final saveRes = await _gate.saveCredentials(
      ticketGeneration: owner.binding.generation,
      accessToken: access,
      refreshToken: rotated,
    );
    if (saveRes.isError) {
      if (saveRes.errorCode == CredentialGate.staleTicketCode) {
        return RefreshSettlement.ownerBecameStale;
      }
      _logger?.warning(
        'OwnedRefresh: gated save failed — ${saveRes.error}',
      );
      return RefreshSettlement.postConsumedButPersistenceFailed;
    }
    // Readback verification stays inside the lease: only a verified pair
    // settles completedAndVerified.
    final verifyRes = await _gate.verifyMaterialPresent(
      ticketGeneration: owner.binding.generation,
    );
    if (verifyRes.isError) {
      if (verifyRes.errorCode == CredentialGate.staleTicketCode) {
        return RefreshSettlement.ownerBecameStale;
      }
      _logger?.warning(
        'OwnedRefresh: readback verification failed — ${verifyRes.error}',
      );
      return RefreshSettlement.postConsumedButPersistenceFailed;
    }
    _logger?.info('OwnedRefresh: credential rotated + verified for $owner');
    return RefreshSettlement.completedAndVerified;
  }

  /// Replays the original request exactly once under its original binding.
  ///
  /// Re-validates the owner synchronously after the final credential read
  /// and before dispatch. A stale owner never replays — in particular never
  /// as the current (newer) account.
  Future<void> _replayIfCurrent({
    required SessionRefreshOwner owner,
    required DioException err,
    required ErrorInterceptorHandler handler,
  }) async {
    if (!_isSessionOwnerCurrent(owner)) {
      _logger?.debug('OwnedRefresh: owner stale before replay — no replay');
      return handler.next(err);
    }
    String? accessToken;
    try {
      final res = await _storage.readHiShumiAccessToken();
      if (res.isError) return handler.next(err);
      accessToken = res.data?.trim();
    } catch (_) {
      return handler.next(err);
    }
    if (accessToken == null || accessToken.isEmpty) {
      return handler.next(err);
    }
    if (!_isSessionOwnerCurrent(owner)) {
      return handler.next(err);
    }
    final opts = err.requestOptions;
    opts.headers['Authorization'] = 'Bearer $accessToken';
    opts.extra['hishumi_retry'] = true;
    try {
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
      final resp = await _dio.fetch(retryOpts);
      return handler.resolve(resp);
    } catch (e, stackTrace) {
      _logger?.error(
        'OwnedRefresh: retry after refresh threw — $e',
        stackTrace: stackTrace,
      );
      return handler.next(err);
    }
  }

  void _signalExpiry(SessionRefreshOwner owner, String reason) {
    _logger?.warning('OwnedRefresh: signaling session expired — $reason');
    // Fire-and-forget: the lease must not be held across the sign-out path.
    unawaited(_onDefinitiveExpiry(owner));
  }

  /// Extracts the rotated pair payload from a refresh response, or null when
  /// the envelope reports failure. Mirrors the legacy envelope handling
  /// (success/data or a direct map).
  static Map<String, dynamic>? _refreshPayloadOrNull(dynamic data) {
    if (data is Map<String, dynamic>) {
      if (data.containsKey('success')) {
        if (data['success'] != true) return null;
        final inner = data['data'];
        if (inner is Map<String, dynamic>) return inner;
        return null;
      }
      return data;
    }
    return null;
  }
}

/// New pair returned by a boot refresh POST.
typedef BootRefreshTokens = ({String accessToken, String refreshToken});

/// Refresh POST function for startup restore.
///
/// Returns the rotated pair, or null when no verified replacement exists
/// (rejection, transport failure, timeout, malformed payload). Returning
/// null never retries the same single-use token.
typedef BootRefreshPost =
    Future<BootRefreshTokens?> Function(String refreshToken);

/// Startup-restore refresh through the shared coordinator (R1.2-C).
///
/// Runs the boot-hydration POST under [BootRefreshOwner] so it serializes
/// against interceptor refreshes: no two parties can concurrently consume a
/// refresh token (double-spend revokes the whole family server-side).
///
/// - Never a [SessionBinding] and never generation 0 masquerading as one.
/// - The boot pair save goes through [credentialGate] under
///   [bootTicketGeneration] (R2-d): the same serial queue as every
///   login/logout mutation. A newer era makes the ticket stale, so a
///   superseded boot can neither overwrite nor claim to verify the newer
///   session's credentials. The save is verified through the gate as well;
///   only a verified save settles [RefreshSettlement.completedAndVerified].
/// - No expiry signal: boot owns no session; failures return a non-verified
///   settlement and the caller keeps its existing hydration behavior.
/// - [isBootCurrent] decides boot currency (no committed session and no
///   transition in flight); a refused boot returns
///   [RefreshSettlement.failedBeforePost] so the caller fails exactly as a
///   no-credential restore would.
/// - [refreshMarker] records the exact token before the POST (R2-b). The
///   marker is never cleared here: a matching marker left behind means the
///   stored token may have been consumed, and boot inspection quarantines
///   it instead of replaying it.
Future<RefreshSettlement> runBootRefresh({
  required RefreshCoordinator coordinator,
  required bool Function(RefreshOwner owner) isBootCurrent,
  required ILocalStorageService storage,
  required CredentialGate credentialGate,
  required int bootTicketGeneration,
  required BootRefreshPost postRefresh,
  required RefreshIntentMarker refreshMarker,
  Duration waitTimeout = const Duration(seconds: 10),
  ILoggerService? logger,
}) async {
  const boot = BootRefreshOwner();
  final outcome = await coordinator.runOwned(
    owner: boot,
    isOwnerCurrent: isBootCurrent,
    waitTimeout: waitTimeout,
    work: (_) async {
      if (!isBootCurrent(boot)) {
        return RefreshSettlement.ownerBecameStale;
      }
      String? refreshToken;
      try {
        final res = await storage.readHiShumiRefreshToken();
        if (res.isError) return RefreshSettlement.failedBeforePost;
        refreshToken = res.data;
      } catch (_) {
        return RefreshSettlement.failedBeforePost;
      }
      if (!isBootCurrent(boot)) {
        return RefreshSettlement.ownerBecameStale;
      }
      // R2-b token identity: exact opaque string, no silent normalization.
      if (refreshToken == null ||
          refreshToken.isEmpty ||
          refreshToken != refreshToken.trim()) {
        return RefreshSettlement.failedBeforePost;
      }
      // R2-b intent recording: the marker captures the exact POST input
      // before dispatch. A write failure forbids the POST.
      final markerRes = await refreshMarker.recordIntent(
        refreshToken: refreshToken,
      );
      if (markerRes.isError) {
        logger?.warning('[BOOT] marker write failed — refusing refresh POST');
        return RefreshSettlement.failedBeforePost;
      }
      if (!isBootCurrent(boot)) {
        // Re-validated after the marker-write gap. The marker now holds
        // this boot's exact token, so a crash still leaves evidence for a
        // future quarantine instead of silent reuse.
        return RefreshSettlement.ownerBecameStale;
      }
      BootRefreshTokens? pair;
      try {
        pair = await postRefresh(refreshToken);
      } catch (_) {
        return RefreshSettlement.postOutcomeUnknown;
      }
      if (pair == null) return RefreshSettlement.postOutcomeUnknown;
      if (pair.accessToken.trim().isEmpty ||
          pair.refreshToken.trim().isEmpty) {
        return RefreshSettlement.postOutcomeUnknown;
      }
      if (!isBootCurrent(boot)) {
        return RefreshSettlement.ownerBecameStale;
      }
      // R2-d: the boot pair save goes through the shared credential gate
      // under the generation captured at restore entry — the same serial
      // queue as every login/logout mutation. A newer era (generation
      // bumped by a concurrent transition) makes the ticket stale, so a
      // superseded boot can neither overwrite nor claim to verify the
      // newer session's credentials. Only a gated save plus gated
      // verification settles completedAndVerified.
      final saveRes = await credentialGate.saveCredentials(
        ticketGeneration: bootTicketGeneration,
        accessToken: pair.accessToken.trim(),
        refreshToken: pair.refreshToken.trim(),
      );
      if (saveRes.isError) {
        if (saveRes.errorCode == CredentialGate.staleTicketCode) {
          return RefreshSettlement.ownerBecameStale;
        }
        logger?.warning(
          '[BOOT] gated credential save failed after startup refresh',
        );
        return RefreshSettlement.postConsumedButPersistenceFailed;
      }
      final verifyRes = await credentialGate.verifyMaterialPresent(
        ticketGeneration: bootTicketGeneration,
      );
      if (verifyRes.isError) {
        if (verifyRes.errorCode == CredentialGate.staleTicketCode) {
          return RefreshSettlement.ownerBecameStale;
        }
        logger?.warning('[BOOT] readback verification failed');
        return RefreshSettlement.postConsumedButPersistenceFailed;
      }
      return RefreshSettlement.completedAndVerified;
    },
    onError: (_, _) => RefreshSettlement.postOutcomeUnknown,
  );
  return switch (outcome) {
    RefreshCompleted(:final settlement) => settlement,
    // The boot owner is a singleton per isolate; a join would be an
    // identical boot observing its own verified settlement — propagate it.
    RefreshJoined(:final settlement) => settlement,
    RefreshRefused() => RefreshSettlement.failedBeforePost,
  };
}
