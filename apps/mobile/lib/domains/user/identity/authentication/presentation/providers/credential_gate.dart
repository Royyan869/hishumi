import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_local_storage_service.dart';

/// Single credential gate for all HiShumi credential mutations (Phase 2A).
///
/// The gate owns NO session authority and NO generation: the current
/// generation is observed through [currentGeneration], which [AuthController]
/// supplies. Its only job is serialization — every save/clear runs inside
/// one shared serial queue, so concurrent mutations can neither interleave
/// mid-pair nor slip past a ticket that went stale while queued.
///
/// Rules enforced here (Phase 2A foundation only):
/// - Ticket validation happens exactly when the operation's turn arrives,
///   before any storage call. A stale ticket is rejected without touching
///   storage.
/// - The serial section is never left mid-pair: once a write starts, the
///   whole pair completes. If the generation changed during the write, the
///   result is still marked stale so no session may be published from it.
/// - Storage [Result]s are propagated unchanged (failures, including
///   partial writes reported by the store, are never converted to success).
///
/// Explicitly NOT claimed here: pair atomicity (two-key storage can still
/// expose a transient mixed pair), restart recovery, durable epoch.
class CredentialGate {
  /// Creates a gate over [storage], observing [currentGeneration].
  ///
  /// [currentGeneration] must return the live session generation owned by
  /// [AuthController]; it is read synchronously at validation points.
  CredentialGate({
    required ILocalStorageService storage,
    required int Function() currentGeneration,
  }) : _storage = storage,
       _currentGeneration = currentGeneration;

  /// Machine-readable code for gate rejections of stale tickets.
  static const String staleTicketCode = 'STALE_TICKET';

  final ILocalStorageService _storage;
  final int Function() _currentGeneration;

  /// Serial queue tail. Each operation chains onto the previous one; errors
  /// are swallowed only for the chain link so one failure cannot wedge
  /// later operations (each caller still observes its own outcome).
  Future<void> _tail = Future<void>.value();

  Future<T> _runSerial<T>(Future<T> Function() task) {
    final pending = _tail.then((_) => task());
    _tail = pending.then<void>((_) {}, onError: (_) {});
    return pending;
  }

  Result<void> _stale(String detail) =>
      Result<void>.error(detail, code: staleTicketCode);

  /// Saves the access + refresh pair as one serial operation.
  ///
  /// The ticket is validated when this operation's turn arrives. A stale
  /// ticket is rejected before any storage call. If the generation changes
  /// while the pair write is in flight, the write still runs to completion
  /// (async writes cannot be cancelled retroactively) but the result is
  /// marked stale so no session may be published from it.
  Future<Result<void>> saveCredentials({
    required int ticketGeneration,
    required String accessToken,
    required String refreshToken,
  }) {
    return _runSerial(() async {
      if (ticketGeneration != _currentGeneration()) {
        return _stale('Stale credential ticket: save refused');
      }
      final result = await _storage.saveHiShumiCredential(
        accessToken,
        refreshToken,
      );
      // Storage failures (including partial writes reported by the store)
      // propagate unchanged — never converted to success.
      if (result.isError) return result;
      if (ticketGeneration != _currentGeneration()) {
        return _stale(
          'Credential write completed after generation change',
        );
      }
      return Result<void>.success(null);
    });
  }

  /// Clears the credential pair as one serial operation.
  ///
  /// Same ticket discipline as [saveCredentials]: stale tickets are
  /// rejected before any storage call, and a generation change during the
  /// clear marks the result stale.
  Future<Result<void>> clearCredentials({required int ticketGeneration}) {
    return _runSerial(() async {
      if (ticketGeneration != _currentGeneration()) {
        return _stale('Stale credential ticket: clear refused');
      }
      final result = await _storage.clearHiShumiCredential();
      if (result.isError) return result;
      if (ticketGeneration != _currentGeneration()) {
        return _stale(
          'Credential clear completed after generation change',
        );
      }
      return Result<void>.success(null);
    });
  }

  /// Removes only the refresh token as one serial operation.
  ///
  /// Added for the R2-b quarantine path: a suspect refresh token (marker
  /// match at boot) is discarded without touching the access token, so an
  /// access-valid session can continue without ever replaying a token whose
  /// consumption status is unknown.
  ///
  /// Same ticket discipline as [clearCredentials]: a stale ticket is
  /// rejected before any storage call, and a generation change during the
  /// operation marks the result stale. Success is reported only after a
  /// readback proves the refresh token is absent.
  Future<Result<void>> clearRefreshTokenOnly({
    required int ticketGeneration,
  }) {
    return _runSerial(() async {
      if (ticketGeneration != _currentGeneration()) {
        return _stale(
          'Stale credential ticket: refresh-only clear refused',
        );
      }
      final result = await _storage.removeSecure(StorageKeys.refreshToken);
      if (result.isError) return result;
      if (ticketGeneration != _currentGeneration()) {
        return _stale(
          'Refresh-only clear completed after generation change',
        );
      }
      final readback = await _storage.readHiShumiRefreshToken();
      if (readback.isError) {
        return Result<void>.error(
          readback.error ?? 'Credential read failed',
          code: readback.errorCode,
        );
      }
      if ((readback.data ?? '').isNotEmpty) {
        return Result<void>.error(
          'Refresh credential still present',
          code: 'MATERIAL_PRESENT',
        );
      }
      return Result<void>.success(null);
    });
  }

  /// Commits a restricted (profile-incomplete) token through the credential
  /// gate with the same ticket discipline as the full pair.
  ///
  /// Added for the Phase 2B login integration: the restricted write lives
  /// on the same login path as the pair and must be serialized and
  /// ticket-checked identically. No session binding is ever published from
  /// a restricted credential.
  Future<Result<void>> saveRestrictedCredential({
    required int ticketGeneration,
    required String token,
  }) {
    return _runSerial(() async {
      if (ticketGeneration != _currentGeneration()) {
        return _stale('Stale credential ticket: restricted save refused');
      }
      final result = await _storage.setRestrictedToken(token);
      if (result.isError) return result;
      if (ticketGeneration != _currentGeneration()) {
        return _stale(
          'Restricted credential write completed after generation change',
        );
      }
      return Result<void>.success(null);
    });
  }

  /// Clears the restricted credential as one serial operation.
  ///
  /// Same ticket discipline as [saveCredentials]: a stale ticket is
  /// rejected before any storage call, and a generation change during
  /// the clear marks the result stale.
  Future<Result<void>> clearRestrictedCredential({
    required int ticketGeneration,
  }) {
    return _runSerial(() async {
      if (ticketGeneration != _currentGeneration()) {
        return _stale('Stale credential ticket: restricted clear refused');
      }
      final result = await _storage.clearRestrictedToken();
      if (result.isError) return result;
      if (ticketGeneration != _currentGeneration()) {
        return _stale(
          'Restricted credential clear completed after generation change',
        );
      }
      return Result<void>.success(null);
    });
  }

  /// Reads a ticket-scoped access credential snapshot without mutating.
  ///
  /// Runs on the same serial queue as every mutation, validates the ticket
  /// before touching storage and again after the storage read, and returns a
  /// non-empty access token only when the same generation still owns it. A
  /// stale transition can therefore never obtain a newer session's token.
  Future<Result<String>> readAccessToken({required int ticketGeneration}) {
    return _runSerial(() async {
      if (ticketGeneration != _currentGeneration()) {
        return Result<String>.error(
          'Stale credential ticket: access token read refused',
          code: staleTicketCode,
        );
      }
      final access = await _storage.readHiShumiAccessToken();
      if (access.isError) {
        return Result<String>.error(
          access.error ?? 'Credential read failed',
          code: access.errorCode,
        );
      }
      if (ticketGeneration != _currentGeneration()) {
        return Result<String>.error(
          'Access token read completed after generation change',
          code: staleTicketCode,
        );
      }
      final token = access.data?.trim();
      if (token == null || token.isEmpty) {
        return Result<String>.error(
          'Access credential missing',
          code: 'MATERIAL_MISSING',
        );
      }
      return Result<String>.success(token);
    });
  }

  /// Verifies credential material for [ticketGeneration] without mutating.
  ///
  /// Succeeds only if the ticket is still active and both the access and
  /// refresh tokens are present. Used to prove material before a session
  /// is allowed to commit; never converts a missing credential into success.
  Future<Result<void>> verifyMaterialPresent({
    required int ticketGeneration,
  }) {
    return _runSerial(() async {
      if (ticketGeneration != _currentGeneration()) {
        return _stale('Stale ticket: verify material refused');
      }
      final access = await _storage.readHiShumiAccessToken();
      final refresh = await _storage.readHiShumiRefreshToken();
      if (ticketGeneration != _currentGeneration()) {
        return _stale('Stale ticket: verify material completed after generation change');
      }
      if (access.isError || refresh.isError) {
        return Result<void>.error(
          access.error ?? refresh.error ?? 'Credential read failed',
          code: access.errorCode ?? refresh.errorCode,
        );
      }
      final hasAccess = (access.data ?? '').isNotEmpty;
      final hasRefresh = (refresh.data ?? '').isNotEmpty;
      if (!hasAccess || !hasRefresh) {
        return Result<void>.error(
          'Credential material missing',
          code: 'MATERIAL_MISSING',
        );
      }
      return Result<void>.success(null);
    });
  }

  /// Verifies no credential material remains for [ticketGeneration].
  ///
  /// Succeeds only if the ticket is still active and access, refresh, and
  /// restricted tokens are all absent. Used to prove a logout actually
  /// cleared everything before it may be reported as verified.
  Future<Result<void>> verifyMaterialAbsent({
    required int ticketGeneration,
  }) {
    return _runSerial(() async {
      if (ticketGeneration != _currentGeneration()) {
        return _stale('Stale ticket: verify absence refused');
      }
      final access = await _storage.readHiShumiAccessToken();
      final refresh = await _storage.readHiShumiRefreshToken();
      final restricted = await _storage.getRestrictedToken();
      if (access.isError || refresh.isError || restricted.isError) {
        return Result<void>.error(
          access.error ??
              refresh.error ??
              restricted.error ??
              'Credential read failed',
          code: access.errorCode ?? refresh.errorCode ?? restricted.errorCode,
        );
      }
      final hasAny =
          (access.data ?? '').isNotEmpty ||
          (refresh.data ?? '').isNotEmpty ||
          (restricted.data ?? '').isNotEmpty;
      if (hasAny) {
        return Result<void>.error(
          'Credential material still present',
          code: 'MATERIAL_PRESENT',
        );
      }
      return Result<void>.success(null);
    });
  }
}
