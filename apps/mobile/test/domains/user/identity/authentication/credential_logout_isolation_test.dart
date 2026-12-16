// CORE AUTH IMPLEMENTATION 1 — logout isolation + commit verification.
//
// Proves the single invariant at both levels:
//   * Gate level: every credential mutation is serialized through
//     CredentialGate and only the owning (current-generation) ticket may
//     mutate or verify. Stale tickets are rejected before touching storage;
//     in-flight generation changes mark results stale so no session may be
//     published from them.
//   * Controller level: logout A can never clear login B's credentials,
//     logout-all covers the restricted token, no logout is reported as
//     complete without readback proof, and login B cannot commit without
//     verified credential material.
import 'dart:async';

import 'package:firebase_auth/firebase_auth.dart' hide AuthProvider;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/system/notification/data/notification_providers.dart'
    show fcmServiceProvider;
import 'package:hishumi/domains/system/notification/services/fcm_service.dart';
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data;
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/firebase_principal.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/credential_gate.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show userSyncServiceProvider;
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';

// ---------------------------------------------------------------------------
// In-memory gate store with deterministic hold/failure controls.
// ---------------------------------------------------------------------------

class _IsoStore extends Fake implements ILocalStorageService {
  final List<String> ops = [];
  String? access;
  String? refresh;
  String? restricted;

  /// When non-null, the next pair-clear parks on this completer (held open
  /// to interleave a newer transition deterministically).
  Completer<void>? holdClearOpen;

  Result<void>? saveError;
  Result<void>? clearError;
  Result<void>? clearRestrictedError;
  Result<void>? readError;

  /// When true, the restricted clear reports success without removing the
  /// token (scripted partial deletion — the verify step must catch it).
  bool restrictedClearNoop = false;

  @override
  Future<Result<void>> saveHiShumiCredential(
    String accessToken,
    String refreshToken,
  ) async {
    ops.add('save-pair');
    if (saveError != null) return saveError!;
    access = accessToken;
    refresh = refreshToken;
    return Result<void>.success(null);
  }

  @override
  Future<Result<String?>> readHiShumiAccessToken() async {
    ops.add('read-access');
    if (readError != null) {
      return Result<String?>.error(readError!.error ?? 'read failed',
          code: readError!.errorCode);
    }
    return Result<String?>.success(access);
  }

  @override
  Future<Result<String?>> readHiShumiRefreshToken() async {
    ops.add('read-refresh');
    if (readError != null) {
      return Result<String?>.error(readError!.error ?? 'read failed',
          code: readError!.errorCode);
    }
    return Result<String?>.success(refresh);
  }

  @override
  Future<Result<void>> clearHiShumiCredential() async {
    ops.add('clear-pair');
    final hold = holdClearOpen;
    if (hold != null) {
      holdClearOpen = null;
      await hold.future;
    }
    if (clearError != null) return clearError!;
    access = null;
    refresh = null;
    return Result<void>.success(null);
  }

  @override
  Future<Result<String?>> getRestrictedToken() async {
    ops.add('read-restricted');
    if (readError != null) {
      return Result<String?>.error(readError!.error ?? 'read failed',
          code: readError!.errorCode);
    }
    return Result<String?>.success(restricted);
  }

  @override
  Future<Result<void>> setRestrictedToken(String token) async {
    ops.add('set-restricted');
    restricted = token;
    return Result<void>.success(null);
  }

  @override
  Future<Result<void>> clearRestrictedToken() async {
    ops.add('clear-restricted');
    if (clearRestrictedError != null) return clearRestrictedError!;
    if (!restrictedClearNoop) restricted = null;
    return Result<void>.success(null);
  }

  @override
  Future<Result<String?>> getString(String key) async =>
      Result<String?>.success(null);
}

Future<void> _pump() async {
  await Future<void>.delayed(Duration.zero);
  await Future<void>.delayed(Duration.zero);
  await Future<void>.delayed(Duration.zero);
}

// ---------------------------------------------------------------------------
// Controller harness (mirrors sign_out_lifecycle_test).
// ---------------------------------------------------------------------------

class _IsoFirebaseUser extends Fake implements User {
  _IsoFirebaseUser({required this.uidValue});
  String uidValue;
  @override
  String get uid => uidValue;
  @override
  bool get emailVerified => true;
  @override
  String? get email => '$uidValue@example.com';
  @override
  List<UserInfo> get providerData => const [];
  @override
  String? get phoneNumber => null;
  @override
  Future<void> reload() async {}
  @override
  Future<String?> getIdToken([bool forceRefresh = false]) async =>
      'firebase-token';
}

class _IsoController extends AuthController {
  _IsoController({required this.fakeUser});
  User? fakeUser;
  @override
  User? get activeFirebaseUser => fakeUser;
  @override
  bool get shouldInitializeAuthListener => false;
  @override
  Future<void> performFirebaseSignOut() async {
    fakeUser = null;
  }
}

class _IsoRepo extends Fake implements IAuthRepository {
  Result<void> logoutCurrentResult = Result.success(null);
  Result<void> logoutAllResult = Result.success(null);
  int logoutAllCalls = 0;
  int signOutCalls = 0;
  Result<FirebasePrincipal>? nextSignIn;

  @override
  Future<Result<void>> logoutCurrentSession({
    required String refreshToken,
    String? fcmToken,
    String? deviceId,
  }) async =>
      logoutCurrentResult;

  @override
  Future<Result<void>> logoutAllSessions({
    bool deactivateFcmTokens = true,
  }) async {
    logoutAllCalls++;
    return logoutAllResult;
  }

  @override
  Future<Result<FirebasePrincipal>> signInWithEmail({
    required String email,
    required String password,
  }) async =>
      nextSignIn ?? Result.error('not configured');

  @override
  Future<Result<void>> signOut() async {
    signOutCalls++;
    return Result.success(null);
  }
}

class _NeverDatasource extends UserApiDatasource {
  _NeverDatasource() : super(_NeverApiClient());
}

class _NeverApiClient implements ApiClient {
  @override
  dynamic noSuchMethod(Invocation invocation) =>
      throw UnimplementedError('not used');
}

/// Sync fake that performs the real gated pair save, then delivers the
/// scripted result — the same shape as production.
class _IsoSync extends UserSyncService {
  _IsoSync({required FirebaseAuth fa})
      : super(firebaseAuth: fa, datasource: _NeverDatasource());

  Result<SyncUserResult>? nextResult;

  @override
  Future<Result<SyncUserResult>> syncUser({
    required String username,
    String? phoneNumber,
    required CredentialGate credentialGate,
    required int ticketGeneration,
    String? termsAcceptedVersion,
  }) async {
    final save = await credentialGate.saveCredentials(
      ticketGeneration: ticketGeneration,
      accessToken: 'access-$ticketGeneration',
      refreshToken: 'refresh-$ticketGeneration',
    );
    if (save.isError) {
      return Result.error(
        save.error ?? 'Credential save failed',
        code: save.errorCode,
      );
    }
    return nextResult ?? Result.error('not configured');
  }
}

class _IsoLogger extends Fake implements ILoggerService {
  static void Function(String message)? onLog;
  void _emit(String level, String m, Map<String, dynamic>? extra) {
    final fn = onLog;
    if (fn != null) fn('[$level] $m ${extra ?? ''}');
  }

  @override
  Future<Result<void>> info(String m, {Map<String, dynamic>? extra}) async {
    _emit('INFO', m, extra);
    return Result.success(null);
  }
  @override
  Future<Result<void>> warning(String m, {Map<String, dynamic>? extra}) async {
    _emit('WARN', m, extra);
    return Result.success(null);
  }
  @override
  Future<Result<void>> error(
    String m, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async {
    _emit('ERROR', m, extra);
    return Result.success(null);
  }
  @override
  Future<Result<void>> debug(String m, {Map<String, dynamic>? extra}) async =>
      Result.success(null);
  @override
  Future<void> log(String m, {LogLevel level = LogLevel.debug}) async {}
  @override
  Future<void> debugSync(String userId) async {}
  @override
  Future<void> debugSyncSuccess(String userId) async {}
  @override
  Future<void> debugSyncFailed(String userId, String? errorMessage) async {}
  @override
  Future<void> debugCallingGetCurrentUser() async {}
  @override
  Future<void> debugGetCurrentUserSuccess(
      String userId, bool isEmailVerified) async {}
  @override
  Future<void> debugGetCurrentUserFailed(
      String userId, String? errorMessage) async {}
  @override
  Future<void> debugSyncException(
    String userId,
    String errorMessage,
    String stackTrace,
  ) async {}
  @override
  Future<void> debugRouterCheck(
    String userId,
    bool isEmailVerified,
    String location,
    bool isVerificationRoute,
  ) async {}
}

class _IsoAnalytics extends Fake implements IAnalyticsRepository {
  @override
  Future<Result<void>> logEvent(
    String eventName, {
    Map<String, dynamic>? parameters,
    String? userId,
  }) async =>
      Result.success(null);
}

class _IsoWebSocket extends WebSocketService {
  _IsoWebSocket() : super(baseUrl: 'ws://fake');
  @override
  Future<void> disconnect() async {}
}

class _IsoFcm extends Fake implements FcmService {
  @override
  String? fcmToken;
  int cleanupCalls = 0;
  @override
  Future<void> cleanup({required String userId}) async {
    cleanupCalls++;
  }
}

AuthUser _isoUser(String id) => AuthUser(
      id: id,
      createdAt: DateTime(2026, 1, 1),
      updatedAt: DateTime(2026, 1, 1),
      email: '$id@example.com',
      username: 'user-$id',
      isEmailVerified: true,
      accountStatus: AccountStatus.active,
      hasSellerProfile: false,
      hasMarketAuthority: false,
      sellerSubscriptionStatus: 'none',
      roles: const [UserRole.user],
      provider: AuthProvider.email,
    );

Result<SyncUserResult> _isoSyncSuccess(AuthUser user) => Result.success(
      SyncUserResult(
        user: user,
        userId: user.id,
        email: user.email,
        created: false,
        profileComplete: true,
        username: user.username,
      ),
    );

({
  _IsoController controller,
  _IsoRepo repo,
  _IsoSync sync,
  _IsoStore storage,
  _IsoFcm fcm,
  ProviderContainer container,
}) _buildIso() {
  final storage = _IsoStore();
  final repo = _IsoRepo();
  final controller =
      _IsoController(fakeUser: _IsoFirebaseUser(uidValue: 'uid-a'));
  final fcm = _IsoFcm();
  final sync = _IsoSync(
    fa: _FakeIsoFirebaseAuth(user: controller.fakeUser),
  );
  final container = ProviderContainer(
    overrides: [
      localStorageServiceProvider.overrideWithValue(storage),
      auth_data.authRepositoryProvider.overrideWithValue(repo),
      loggerServiceProvider.overrideWithValue(_IsoLogger()),
      coreAnalyticsRepositoryProvider.overrideWithValue(_IsoAnalytics()),
      webSocketServiceProvider.overrideWithValue(_IsoWebSocket() as dynamic),
      fcmServiceProvider.overrideWithValue(fcm as dynamic),
      userSyncServiceProvider.overrideWithValue(sync),
      authControllerProvider.overrideWith(() => controller),
    ],
  );
  container.read(authControllerProvider.notifier);
  return (
    controller: controller,
    repo: repo,
    sync: sync,
    storage: storage,
    fcm: fcm,
    container: container,
  );
}

class _FakeIsoFirebaseAuth extends Fake implements FirebaseAuth {
  _FakeIsoFirebaseAuth({required this.user});
  User? user;
  @override
  User? get currentUser => user;
  @override
  Stream<User?> authStateChanges() => const Stream<User?>.empty();
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('CredentialGate logout isolation (gate level)', () {
    test('stale clear is rejected before touching storage; pair intact',
        () async {
      final store = _IsoStore();
      var generation = 1;
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => generation,
      );

      final save = await gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'access-A',
        refreshToken: 'refresh-A',
      );
      expect(save.isSuccess, isTrue);

      // A newer transition takes ownership (login B began).
      generation = 2;
      final clear = await gate.clearCredentials(ticketGeneration: 1);

      expect(clear.isError, isTrue);
      expect(clear.errorCode, CredentialGate.staleTicketCode);
      // The stale clear never ran: no clear op, A's pair untouched.
      expect(store.ops.where((o) => o.startsWith('clear')), isEmpty);
      expect(store.access, 'access-A');
      expect(store.refresh, 'refresh-A');
    });

    test('stale restricted-clear is rejected; restricted token intact',
        () async {
      final store = _IsoStore()..restricted = 'restricted-A';
      var generation = 1;
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => generation,
      );

      generation = 2;
      final clear = await gate.clearRestrictedCredential(ticketGeneration: 1);

      expect(clear.isError, isTrue);
      expect(clear.errorCode, CredentialGate.staleTicketCode);
      expect(store.ops.where((o) => o.startsWith('clear')), isEmpty);
      expect(store.restricted, 'restricted-A');
    });

    test('in-flight clear gone stale cannot claim success', () async {
      final store = _IsoStore();
      var generation = 1;
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => generation,
      );
      await gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a',
        refreshToken: 'r',
      );

      final holdRelease = Completer<void>();
      store.holdClearOpen = holdRelease;
      final clear = gate.clearCredentials(ticketGeneration: 1);
      await _pump();
      expect(store.ops, contains('clear-pair'));

      // Ownership moves while the storage clear is in flight.
      generation = 2;
      holdRelease.complete();
      final result = await clear;

      expect(result.isError, isTrue);
      expect(result.errorCode, CredentialGate.staleTicketCode);
    });

    test('queued stale op is rejected before mutating', () async {
      final store = _IsoStore();
      var generation = 1;
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => generation,
      );
      await gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a',
        refreshToken: 'r',
      );

      final holdRelease = Completer<void>();
      store.holdClearOpen = holdRelease;
      final first = gate.clearCredentials(ticketGeneration: 1);
      final queued = gate.clearRestrictedCredential(ticketGeneration: 1);
      await _pump();
      expect(store.ops, contains('clear-pair'));

      // Ownership moves while the first clear is parked and the second
      // is still queued.
      generation = 2;
      holdRelease.complete();

      final r1 = await first;
      final r2 = await queued;
      expect(r1.errorCode, CredentialGate.staleTicketCode);
      expect(r2.errorCode, CredentialGate.staleTicketCode);
      // The queued restricted clear never touched storage.
      expect(store.ops.where((o) => o == 'clear-restricted'), isEmpty);
    });

    test('verify present: ok when material saved, missing after removal',
        () async {
      final store = _IsoStore();
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => 1,
      );

      // No material yet — must fail closed, never success.
      final empty = await gate.verifyMaterialPresent(ticketGeneration: 1);
      expect(empty.isError, isTrue);
      expect(empty.errorCode, 'MATERIAL_MISSING');

      await gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a',
        refreshToken: 'r',
      );
      final present = await gate.verifyMaterialPresent(ticketGeneration: 1);
      expect(present.isSuccess, isTrue);

      // Out-of-gate removal (the residual writer class) is caught.
      store.access = null;
      final missing = await gate.verifyMaterialPresent(ticketGeneration: 1);
      expect(missing.isError, isTrue);
      expect(missing.errorCode, 'MATERIAL_MISSING');
    });

    test('verify present fails closed on stale ticket and read error',
        () async {
      final store = _IsoStore();
      var generation = 1;
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => generation,
      );
      await gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a',
        refreshToken: 'r',
      );

      generation = 2;
      final stale = await gate.verifyMaterialPresent(ticketGeneration: 1);
      expect(stale.isError, isTrue);
      expect(stale.errorCode, CredentialGate.staleTicketCode);

      generation = 1;
      store.readError = Result<void>.error('disk gone', code: 'IO_ERROR');
      final unreadable =
          await gate.verifyMaterialPresent(ticketGeneration: 1);
      expect(unreadable.isError, isTrue);
      expect(unreadable.isSuccess, isFalse);
    });

    test('verify absent: ok after full clear, present on partial clear',
        () async {
      final store = _IsoStore();
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => 1,
      );
      await gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a',
        refreshToken: 'r',
      );
      await gate.saveRestrictedCredential(
        ticketGeneration: 1,
        token: 'restricted-A',
      );

      // Pair gone but restricted remains → not absent.
      await gate.clearCredentials(ticketGeneration: 1);
      final partial = await gate.verifyMaterialAbsent(ticketGeneration: 1);
      expect(partial.isError, isTrue);
      expect(partial.errorCode, 'MATERIAL_PRESENT');

      await gate.clearRestrictedCredential(ticketGeneration: 1);
      final absent = await gate.verifyMaterialAbsent(ticketGeneration: 1);
      expect(absent.isSuccess, isTrue);
    });

    test('verify absent fails closed on stale ticket and read error',
        () async {
      final store = _IsoStore();
      var generation = 1;
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => generation,
      );

      generation = 2;
      final stale = await gate.verifyMaterialAbsent(ticketGeneration: 1);
      expect(stale.isError, isTrue);
      expect(stale.errorCode, CredentialGate.staleTicketCode);

      generation = 1;
      store.readError = Result<void>.error('disk gone', code: 'IO_ERROR');
      final unreadable = await gate.verifyMaterialAbsent(ticketGeneration: 1);
      expect(unreadable.isError, isTrue);
      expect(unreadable.isSuccess, isFalse);
    });

    test('verify is serialized with mutations — no check-then-act race',
        () async {
      final store = _IsoStore();
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => 1,
      );
      await gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a',
        refreshToken: 'r',
      );

      // Hold the clear open: the queued verify must not run until the
      // clear's serial turn completes.
      final holdClear = Completer<void>();
      store.holdClearOpen = holdClear;
      final clear = gate.clearCredentials(ticketGeneration: 1);
      final verify = gate.verifyMaterialAbsent(ticketGeneration: 1);
      await _pump();

      // Clear is parked inside storage; verify has not run yet (its
      // reads come strictly after the clear in the serial queue).
      expect(store.ops, ['save-pair', 'clear-pair']);
      holdClear.complete();
      final clearResult = await clear;
      final verifyResult = await verify;
      expect(clearResult.isSuccess, isTrue);
      // The verify observed the cleared state — one serial order, no race.
      expect(verifyResult.isSuccess, isTrue);
      final clearIdx = store.ops.indexOf('clear-pair');
      final readIdx = store.ops.indexWhere((o) => o.startsWith('read-'));
      expect(readIdx, greaterThan(clearIdx));
    });

    test('storage clear errors propagate unchanged (fail closed)', () async {
      final store = _IsoStore()
        ..clearError = Result<void>.error('disk full', code: 'IO_ERROR')
        ..clearRestrictedError =
            Result<void>.error('keychain locked', code: 'IO_ERROR');
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => 1,
      );

      final clear = await gate.clearCredentials(ticketGeneration: 1);
      expect(clear.isError, isTrue);
      expect(clear.errorCode, 'IO_ERROR');

      final clearRestricted =
          await gate.clearRestrictedCredential(ticketGeneration: 1);
      expect(clearRestricted.isError, isTrue);
      expect(clearRestricted.errorCode, 'IO_ERROR');
    });
  });

  group('Logout isolation (controller level)', () {
    test('logout A in-flight cannot clear login B credentials', () async {
      final env = _buildIso();
      addTearDown(env.container.dispose);

      // Seed A's session: pair + restricted under A's generation.
      final seedTicket = env.controller.beginTransition();
      final seedSave = await env.controller.credentialGate.saveCredentials(
        ticketGeneration: seedTicket.generation,
        accessToken: 'access-A',
        refreshToken: 'refresh-A',
      );
      expect(seedSave.isSuccess, isTrue);
      final seedRestricted = await env.controller.credentialGate
          .saveRestrictedCredential(
        ticketGeneration: seedTicket.generation,
        token: 'restricted-A',
      );
      expect(seedRestricted.isSuccess, isTrue);
      env.controller.state = AuthState.authenticated(
        _isoUser('uid-a'),
        emailVerified: true,
      );

      // A starts logout; its storage clear parks open.
      final holdClear = Completer<void>();
      env.storage.holdClearOpen = holdClear;
      final logoutA = env.controller.signOut();
      await _pump();
      expect(env.storage.ops, contains('clear-pair'));

      // B begins a new transition and saves (what login does) — queued
      // behind A's parked clear.
      final ticketB = env.controller.beginTransition();
      final savesBefore =
          env.storage.ops.where((o) => o == 'save-pair').length;
      final saveB = env.controller.credentialGate.saveCredentials(
        ticketGeneration: ticketB.generation,
        accessToken: 'access-B',
        refreshToken: 'refresh-B',
      );
      await _pump();
      // B's save has not touched storage while A's clear is parked.
      expect(
        env.storage.ops.where((o) => o == 'save-pair').length,
        savesBefore,
      );

      // A's clear finishes after losing ownership → stale, no success.
      holdClear.complete();
      final resultA = await logoutA;
      final resultB = await saveB;

      expect(resultA, isFalse);
      expect(resultB.isSuccess, isTrue);
      // Serialization proof: A's clear ran BEFORE B's save, so B's
      // credentials survive the interleaving.
      final clearIdx = env.storage.ops.indexOf('clear-pair');
      final saveIdx = env.storage.ops.lastIndexOf('save-pair');
      expect(clearIdx, greaterThanOrEqualTo(0));
      expect(saveIdx, greaterThan(clearIdx));
      expect(env.storage.access, 'access-B');
      expect(env.storage.refresh, 'refresh-B');
      // B's material verifies under B's ticket; A's ticket is stale.
      final verifyB = await env.controller.credentialGate
          .verifyMaterialPresent(ticketGeneration: ticketB.generation);
      expect(verifyB.isSuccess, isTrue);
      final verifyA = await env.controller.credentialGate
          .verifyMaterialPresent(
              ticketGeneration: seedTicket.generation);
      expect(verifyA.errorCode, CredentialGate.staleTicketCode);
      // The superseded logout performed no side effects.
      expect(env.fcm.cleanupCalls, 0);
      expect(env.repo.signOutCalls, 0);
    });

    test('signOut clears pair + restricted, verifies, reports true',
        () async {
      final env = _buildIso();
      addTearDown(env.container.dispose);

      final ticket = env.controller.beginTransition();
      await env.controller.credentialGate.saveCredentials(
        ticketGeneration: ticket.generation,
        accessToken: 'access-A',
        refreshToken: 'refresh-A',
      );
      await env.controller.credentialGate.saveRestrictedCredential(
        ticketGeneration: ticket.generation,
        token: 'restricted-A',
      );
      env.controller.state = AuthState.authenticated(
        _isoUser('uid-a'),
        emailVerified: true,
      );

      final result = await env.controller.signOut();

      expect(result, isTrue);
      expect(env.controller.state, isA<AuthStateUnauthenticated>());
      expect(env.storage.access, isNull);
      expect(env.storage.refresh, isNull);
      expect(env.storage.restricted, isNull);
      expect(env.fcm.cleanupCalls, 1);
    });

    test('signOut with storage clear error fails closed', () async {
      final env = _buildIso();
      addTearDown(env.container.dispose);
      env.storage.clearError =
          Result<void>.error('disk full', code: 'IO_ERROR');

      final ticket = env.controller.beginTransition();
      await env.controller.credentialGate.saveCredentials(
        ticketGeneration: ticket.generation,
        accessToken: 'access-A',
        refreshToken: 'refresh-A',
      );
      env.controller.state = AuthState.authenticated(
        _isoUser('uid-a'),
        emailVerified: true,
      );

      final result = await env.controller.signOut();

      expect(result, isFalse);
      expect(env.controller.state, isA<AuthStateAuthenticated>());
    });

    test('signOut with partial deletion fails closed (verify catches it)',
        () async {
      final env = _buildIso();
      addTearDown(env.container.dispose);
      // Restricted clear reports success without removing the token.
      env.storage.restrictedClearNoop = true;

      final ticket = env.controller.beginTransition();
      await env.controller.credentialGate.saveCredentials(
        ticketGeneration: ticket.generation,
        accessToken: 'access-A',
        refreshToken: 'refresh-A',
      );
      await env.controller.credentialGate.saveRestrictedCredential(
        ticketGeneration: ticket.generation,
        token: 'restricted-A',
      );
      env.controller.state = AuthState.authenticated(
        _isoUser('uid-a'),
        emailVerified: true,
      );

      final result = await env.controller.signOut();

      expect(result, isFalse);
      expect(env.storage.restricted, 'restricted-A');
      expect(env.controller.state, isA<AuthStateAuthenticated>());
    });

    test('signOutAll clears pair + restricted and reports true', () async {
      final env = _buildIso();
      addTearDown(env.container.dispose);

      final ticket = env.controller.beginTransition();
      await env.controller.credentialGate.saveCredentials(
        ticketGeneration: ticket.generation,
        accessToken: 'access-A',
        refreshToken: 'refresh-A',
      );
      await env.controller.credentialGate.saveRestrictedCredential(
        ticketGeneration: ticket.generation,
        token: 'restricted-A',
      );
      env.controller.state = AuthState.authenticated(
        _isoUser('uid-a'),
        emailVerified: true,
      );

      final result = await env.controller.signOutAll();

      expect(result, isTrue);
      expect(env.controller.state, isA<AuthStateUnauthenticated>());
      expect(env.storage.access, isNull);
      expect(env.storage.refresh, isNull);
      expect(env.storage.restricted, isNull);
      expect(env.repo.logoutAllCalls, 1);
    });
  });

  group('Commit material verification (controller level)', () {
    ProviderContainer buildLogin({
      required _IsoController controller,
      required _IsoRepo repo,
      required _IsoSync sync,
      required ILocalStorageService storage,
    }) {
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(() => controller),
          auth_data.authRepositoryProvider.overrideWithValue(repo),
          userSyncServiceProvider.overrideWithValue(sync),
          loggerServiceProvider.overrideWithValue(_IsoLogger()),
          coreAnalyticsRepositoryProvider.overrideWithValue(
              _IsoAnalytics()),
          localStorageServiceProvider.overrideWithValue(storage),
          webSocketServiceProvider.overrideWithValue(
              _IsoWebSocket() as dynamic),
          fcmServiceProvider.overrideWithValue(_IsoFcm() as dynamic),
        ],
      );
      addTearDown(container.dispose);
      container.read(authControllerProvider);
      return container;
    }

    test('login cannot commit when save reports success but material is '
        'absent on readback', () async {
      // Lying store: writes report success but persist nothing.
      final controller =
          _IsoController(fakeUser: _IsoFirebaseUser(uidValue: 'fb-uid-1'));
      final repo = _IsoRepo()
        ..nextSignIn = Result.success(
          const FirebasePrincipal(uid: 'fb-uid-1', emailVerified: true),
        );
      final sync = _IsoSync(
        fa: _FakeIsoFirebaseAuth(user: controller.fakeUser),
      );
      sync.nextResult = _isoSyncSuccess(_isoUser('user-1'));
      final container = buildLogin(
        controller: controller,
        repo: repo,
        sync: sync,
        storage: _LyingStore(),
      );

      await controller.signInWithEmail(
        email: 'a@example.com',
        password: 'secret',
      );
      await _pump();

      // No authenticated publish and no binding without material.
      expect(controller.state, isNot(isA<AuthStateAuthenticated>()));
      expect(container.read(sessionBindingProvider), isNull);
    });

    test('login commits when material verifies (harness sanity)', () async {
      final debugLines = <String>[];
      _IsoLogger.onLog = debugLines.add;
      addTearDown(() => _IsoLogger.onLog = null);
      final store = _IsoStore();
      final controller =
          _IsoController(fakeUser: _IsoFirebaseUser(uidValue: 'fb-uid-1'));
      final repo = _IsoRepo()
        ..nextSignIn = Result.success(
          const FirebasePrincipal(uid: 'fb-uid-1', emailVerified: true),
        );
      final sync = _IsoSync(
        fa: _FakeIsoFirebaseAuth(user: controller.fakeUser),
      );
      sync.nextResult = _isoSyncSuccess(_isoUser('user-1'));
      final container = buildLogin(
        controller: controller,
        repo: repo,
        sync: sync,
        storage: store,
      );

      await controller.signInWithEmail(
        email: 'a@example.com',
        password: 'secret',
      );
      await _pump();

      expect(controller.state, isA<AuthStateAuthenticated>(),
          reason: debugLines.join('\n'));
      expect(container.read(sessionBindingProvider), isNotNull);
      expect(store.access, isNotNull);
      expect(store.refresh, isNotNull);
    });
  });
}

/// Store whose writes report success but persist nothing: proves the login
/// verify step catches missing material instead of trusting the save Result.
class _LyingStore extends _IsoStore {
  @override
  Future<Result<void>> saveHiShumiCredential(
    String accessToken,
    String refreshToken,
  ) async {
    ops.add('save-pair');
    return Result<void>.success(null);
  }
}
