import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:firebase_auth/firebase_auth.dart' hide AuthProvider;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data;
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show userSyncServiceProvider;
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/credential_gate.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/refresh_intent_marker.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/request_ownership.dart';

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

String _jwtWithExp(DateTime exp) {
  final header = base64Url
      .encode(utf8.encode(jsonEncode({'alg': 'HS256', 'typ': 'JWT'})))
      .replaceAll('=', '');
  final payload = base64Url
      .encode(
        utf8.encode(
          jsonEncode({'exp': exp.millisecondsSinceEpoch ~/ 1000}),
        ),
      )
      .replaceAll('=', '');
  return '$header.$payload.sig';
}

class _QStorage implements ILocalStorageService {
  String? access;
  String? refresh;
  final Map<String, String> secure = {};
  final List<String> removedKeys = [];
  int saveCount = 0;
  bool failSecureWrite = false;
  bool failSecureRead = false;
  bool failRemoveSecure = false;

  /// Test hook invoked at the start of every pair save (before mutation).
  Future<void> Function()? onSaveHiShumiCredential;

  _QStorage({this.access, this.refresh});

  @override
  Future<Result<void>> saveHiShumiCredential(String a, String r) async {
    await onSaveHiShumiCredential?.call();
    if (a.isEmpty || r.isEmpty) return Result.error('empty');
    access = a;
    refresh = r;
    saveCount++;
    return Result.success(null);
  }

  @override
  Future<Result<String?>> readHiShumiAccessToken() async =>
      Result.success(access);

  @override
  Future<Result<String?>> readHiShumiRefreshToken() async =>
      Result.success(refresh);

  @override
  Future<Result<void>> clearHiShumiCredential() async {
    access = null;
    refresh = null;
    return Result.success(null);
  }

  @override
  Future<Result<void>> setSecureString(String key, String value) async {
    if (failSecureWrite) return Result.error('secure write failed');
    secure[key] = value;
    return Result.success(null);
  }

  @override
  Future<Result<String?>> getSecureString(String key) async {
    if (failSecureRead) return Result.error('secure read failed');
    return Result.success(secure[key]);
  }

  @override
  Future<Result<void>> removeSecure(String key) async {
    removedKeys.add(key);
    if (failRemoveSecure) return Result.error('remove failed');
    if (key == StorageKeys.refreshToken) {
      refresh = null;
    } else {
      secure.remove(key);
    }
    return Result.success(null);
  }

  @override
  Future<Result<bool>> hasHiShumiCredential() async => Result.success(
    access != null &&
        access!.isNotEmpty &&
        refresh != null &&
        refresh!.isNotEmpty,
  );

  @override
  Future<Result<String?>> getRestrictedToken() async =>
      Result.success(null);

  @override
  dynamic noSuchMethod(Invocation inv) => super.noSuchMethod(inv);
}

/// Mock backend: only /auth/refresh is served; everything else 401s.
class _QAdapter implements HttpClientAdapter {
  int refreshCalls = 0;
  final List<String> presentedRefreshTokens = [];
  bool rejectRefresh = false;
  String newAccess = 'new-access-jwt';
  String newRefresh = 'new-refresh-token';

  static ResponseBody _json(Map<String, dynamic> body, int status) =>
      ResponseBody.fromBytes(
        utf8.encode(jsonEncode(body)),
        status,
        headers: {Headers.contentTypeHeader: ['application/json']},
      );

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? rs,
    Future<void>? cf,
  ) async {
    if (options.path.contains('/auth/refresh')) {
      refreshCalls++;
      presentedRefreshTokens.add(
        (options.data as Map?)?['refresh_token']?.toString() ?? '',
      );
      if (rejectRefresh) return _json({'success': false}, 401);
      return _json({
        'success': true,
        'data': {
          'access_token': newAccess,
          'refresh_token': newRefresh,
          'expires_at': '2026-07-20T00:00:00Z',
          'refresh_expires_at': '2026-08-20T00:00:00Z',
        },
      }, 200);
    }
    return _json({'success': false}, 401);
  }

  @override
  void close({bool force = false}) {}
}

class _QFirebaseUser extends Fake implements User {
  _QFirebaseUser(this.uidValue);
  String uidValue;
  @override
  String get uid => uidValue;
  @override
  bool get emailVerified => true;
  @override
  String? get email => '$uidValue@example.com';
  @override
  Future<void> reload() async {}
  @override
  Future<String?> getIdToken([bool forceRefresh = false]) async =>
      'firebase-token';
}

class _QFirebaseAuth extends Fake implements FirebaseAuth {
  @override
  Stream<User?> authStateChanges() => const Stream<User?>.empty();
}

class _QMockDs extends Fake implements UserApiDatasource {}

class _QUserSync extends UserSyncService {
  _QUserSync() : super(firebaseAuth: _QFirebaseAuth(), datasource: _QMockDs());
  Result<AuthUser>? currentUserResult;
  String? currentServerPreferredLang;

  /// Test hook invoked at the start of every boot user fetch.
  Future<void> Function()? onGetCurrentUserForBoot;

  @override
  Future<Result<BootHydratedUser>> getCurrentUserForBoot() async {
    await onGetCurrentUserForBoot?.call();
    final r = currentUserResult ?? Result.error('not stubbed');
    return r.map(
      (user) => (
        user: user,
        serverPreferredLang: currentServerPreferredLang,
      ),
    );
  }
}

class _QRepo implements IAuthRepository {
  @override
  dynamic noSuchMethod(Invocation inv) => super.noSuchMethod(inv);
}

class _QLogger extends Fake implements ILoggerService {
  @override
  Future<Result<void>> info(String m, {Map<String, dynamic>? extra}) async =>
      Result.success(null);
  @override
  Future<Result<void>> warning(String m, {Map<String, dynamic>? extra}) async =>
      Result.success(null);
  @override
  Future<Result<void>> error(
    String m, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => Result.success(null);
  @override
  Future<Result<void>> debug(String m, {Map<String, dynamic>? extra}) async =>
      Result.success(null);
  @override
  Future<Result<void>> log(String m, {LogLevel level = LogLevel.debug}) async =>
      Result.success(null);
}

class _QAnalytics extends Fake implements IAnalyticsRepository {
  @override
  Future<Result<void>> logEvent(
    String e, {
    Map<String, dynamic>? parameters,
    String? userId,
  }) async => Result.success(null);
}

class _QController extends AuthController {
  _QController({required this.fakeUser});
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

AuthUser _bootUser(String id) => AuthUser(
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

/// Builds a controller harness whose restore path runs on demand through
/// the test-only entry point (no Firebase involved).
({
  _QController controller,
  _QStorage storage,
  _QAdapter adapter,
  _QUserSync userSync,
  ProviderContainer container,
})
_buildBootHarness({String? access, String? refresh}) {
  final storage = _QStorage(access: access, refresh: refresh);
  final adapter = _QAdapter();
  final apiClient = ApiClient(localStorage: storage);
  apiClient.dio.httpClientAdapter = adapter;
  addTearDown(apiClient.dio.close);
  final userSync = _QUserSync();
  final controller = _QController(
    fakeUser: _QFirebaseUser('uid-boot'),
  );
  final container = ProviderContainer(
    overrides: [
      localStorageServiceProvider.overrideWithValue(storage),
      auth_data.authRepositoryProvider.overrideWithValue(_QRepo()),
      loggerServiceProvider.overrideWithValue(_QLogger()),
      coreAnalyticsRepositoryProvider.overrideWithValue(_QAnalytics()),
      userSyncServiceProvider.overrideWithValue(userSync),
      apiClientProvider.overrideWithValue(apiClient),
      authControllerProvider.overrideWith(() => controller),
    ],
  );
  addTearDown(() {
    container.dispose();
    ApiClient.ownershipStamper = null;
    AuthInterceptor.ownedRefreshHandler = null;
  });
  container.read(authControllerProvider.notifier);
  return (
    controller: controller,
    storage: storage,
    adapter: adapter,
    userSync: userSync,
    container: container,
  );
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('R2-b boot quarantine (controller integration)', () {
    test('match quarantines only the refresh token; access stays usable',
        () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'old-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));
      await RefreshIntentMarker(
        storage: env.storage,
      ).recordIntent(refreshToken: 'old-refresh-token');

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      // The suspect refresh token was removed through the gate …
      expect(env.storage.refresh, isNull);
      // … while the access token was preserved and hydrated the session.
      expect(env.storage.access, isNotNull);
      expect(env.adapter.refreshCalls, 0);
      expect(env.controller.state, isA<AuthStateAuthenticated>());
    });

    test('quarantine preserves the access token byte-for-byte', () async {
      const access = 'boot-access-token';
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'old-refresh-token',
      );
      env.storage.access = access;
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));
      await RefreshIntentMarker(
        storage: env.storage,
      ).recordIntent(refreshToken: 'old-refresh-token');

      await env.controller.debugRunStartupRestore();

      expect(env.storage.access, access);
      expect(env.storage.refresh, isNull);
    });

    test('mismatch does not delete anything and refresh proceeds', () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));
      await RefreshIntentMarker(
        storage: env.storage,
      ).recordIntent(refreshToken: 'different-refresh-token');

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(env.adapter.refreshCalls, 1);
      expect(env.adapter.presentedRefreshTokens, ['current-refresh-token']);
      // Boot rotation persisted the new pair; the stale marker was left
      // alone (never deleted) and no longer matches.
      expect(env.storage.refresh, 'new-refresh-token');
      expect(
        env.storage.secure.containsKey(RefreshIntentMarker.markerKey),
        isTrue,
      );
    });

    test('absent marker keeps the baseline refresh behavior', () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(env.adapter.refreshCalls, 1);
      expect(env.adapter.presentedRefreshTokens, ['current-refresh-token']);
    });

    test('corrupt marker prevents refresh and fails closed', () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));
      env.storage.secure[RefreshIntentMarker.markerKey] = 'not-json{{{';

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isFalse);
      expect(env.adapter.refreshCalls, 0);
      expect(env.controller.state, isNot(isA<AuthStateAuthenticated>()));
      expect(env.storage.refresh, 'current-refresh-token');
      expect(env.storage.access, isNotNull);
    });

    test('storage read failure prevents refresh and fails closed', () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));
      await RefreshIntentMarker(
        storage: env.storage,
      ).recordIntent(refreshToken: 'current-refresh-token');
      env.storage.failSecureRead = true;

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isFalse);
      expect(env.adapter.refreshCalls, 0);
      expect(env.controller.state, isNot(isA<AuthStateAuthenticated>()));
    });

    test('quarantine delete failure prevents refresh and fails closed',
        () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));
      await RefreshIntentMarker(
        storage: env.storage,
      ).recordIntent(refreshToken: 'current-refresh-token');
      env.storage.failRemoveSecure = true;

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isFalse);
      expect(env.adapter.refreshCalls, 0);
      expect(env.controller.state, isNot(isA<AuthStateAuthenticated>()));
      // The access token was never touched.
      expect(env.storage.access, isNotNull);
    });

    test('marker is never deleted across the restore lifecycle', () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));

      await env.controller.debugRunStartupRestore();

      expect(env.adapter.refreshCalls, 1);
      expect(
        env.storage.removedKeys,
        isNot(contains(RefreshIntentMarker.markerKey)),
      );
    });
  });

  group('R2-d gated boot save (controller integration)', () {
    test('boot save uses the entry-captured generation through the gate',
        () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));

      final restored = await env.controller.debugRunStartupRestore();

      // Happy path still restores; the pair now flows through the shared
      // gate under the entry-captured ticket (fresh-container generation).
      expect(restored, isTrue);
      expect(env.adapter.refreshCalls, 1);
      expect(env.storage.access, 'new-access-jwt');
      expect(env.storage.refresh, 'new-refresh-token');
      expect(env.controller.state, isA<AuthStateAuthenticated>());
    });

    test('transition before restore entry makes boot stale: no POST',
        () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));

      // A transition is already in flight when restore starts: boot
      // ownership is stale from entry, so nothing is POSTed or written.
      final ticket = env.controller.beginTransition();
      try {
        final restored = await env.controller.debugRunStartupRestore();

        expect(restored, isFalse);
        expect(env.adapter.refreshCalls, 0);
        expect(env.storage.access, isNotNull);
        expect(env.storage.refresh, 'current-refresh-token');
        expect(env.controller.state, isNot(isA<AuthStateAuthenticated>()));
      } finally {
        env.controller.abortTransition(ticket);
      }
    });

    test('generation bump during the gated save: no verified success, '
        'no authenticated publication', () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));
      // A concurrent transition lands inside the physical storage write.
      // The write itself cannot be cancelled (accepted residual), but the
      // gate marks the result stale: restore must fail without publishing.
      env.storage.onSaveHiShumiCredential = () async {
        env.controller.beginTransition();
      };

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isFalse);
      expect(env.controller.state, isNot(isA<AuthStateAuthenticated>()));
      expect(env.adapter.refreshCalls, 1);
      expect(
        env.container.read(sessionBindingProvider),
        isNull,
      );
    });
  });

  group('R2-e post-restore binding adoption (controller integration)', () {
    test('access fast path adopts the verified user at entry generation',
        () async {
      // Valid access token + successful /users/me: no refresh involved.
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().add(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(env.controller.state, isA<AuthStateAuthenticated>());
      expect(
        env.container.read(sessionBindingProvider),
        SessionBinding(userId: 'user-b', generation: 0),
      );
    });

    test('boot refresh path adopts the verified user at entry generation',
        () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(env.adapter.refreshCalls, 1);
      expect(env.controller.state, isA<AuthStateAuthenticated>());
      expect(
        env.container.read(sessionBindingProvider),
        SessionBinding(userId: 'user-b', generation: 0),
      );
    });

    test('restored binding stamps owned runtime requests', () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));

      expect(await env.controller.debugRunStartupRestore(), isTrue);

      // The adopted binding flows through the production stamper, so the
      // restored session can issue owned AUTH_REQUIRED requests and enter
      // the owned refresh path on a later 401.
      final stamper = buildRequestOwnershipStamper(
        () => env.container.read(sessionBindingProvider),
      );
      final options = Options(extra: <String, dynamic>{});
      stamper('/api/v1/users/me', 'GET', options);
      expect(
        options.extra?[RequestOwnershipKeys.authMode],
        HishumiAuthMode.required,
      );
      expect(
        options.extra?[RequestOwnershipKeys.owner],
        SessionBinding(userId: 'user-b', generation: 0),
      );
    });

    test('transition before restore wins: no adoption, no publication',
        () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));

      final ticket = env.controller.beginTransition();
      try {
        expect(await env.controller.debugRunStartupRestore(), isFalse);
        expect(
          env.container.read(sessionBindingProvider),
          isNull,
        );
        expect(env.controller.state, isNot(isA<AuthStateAuthenticated>()));
      } finally {
        env.controller.abortTransition(ticket);
      }
    });

    test('concurrent login during verification wins: no adoption', () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));
      // A login transition lands while restore awaits /users/me: the
      // entry generation is stale by adoption time.
      env.userSync.onGetCurrentUserForBoot = () async {
        env.controller.beginTransition();
      };

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isFalse);
      expect(
        env.container.read(sessionBindingProvider),
        isNull,
      );
      expect(env.controller.state, isNot(isA<AuthStateAuthenticated>()));
    });

    test('repeat restore does not re-adopt or clobber the binding', () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));

      expect(await env.controller.debugRunStartupRestore(), isTrue);
      expect(
        env.container.read(sessionBindingProvider),
        SessionBinding(userId: 'user-b', generation: 0),
      );

      // A second restore attempt finds an already committed session and
      // fails closed, leaving the adopted binding and state untouched.
      expect(await env.controller.debugRunStartupRestore(), isFalse);
      expect(
        env.container.read(sessionBindingProvider),
        SessionBinding(userId: 'user-b', generation: 0),
      );
      expect(env.controller.state, isA<AuthStateAuthenticated>());
    });

    test('no authorizing intermediate is observable during adoption',
        () async {
      final env = _buildBootHarness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 2))),
        refresh: 'current-refresh-token',
      );
      env.userSync.currentUserResult = Result.success(_bootUser('user-b'));

      final seenBindings = <SessionBinding?>[];
      final bindingSub = env.container.listen<SessionBinding?>(
        sessionBindingProvider,
        (_, next) => seenBindings.add(next),
        fireImmediately: true,
      );
      final seenStates = <AuthState>[];
      final stateSub = env.container.listen<AuthState>(
        authControllerProvider,
        (_, next) => seenStates.add(next),
        fireImmediately: true,
      );
      addTearDown(bindingSub.close);
      addTearDown(stateSub.close);

      expect(await env.controller.debugRunStartupRestore(), isTrue);

      // Force provider evaluation so the subscription observes the final
      // value even if recomputation was deferred.
      expect(
        env.container.read(sessionBindingProvider),
        SessionBinding(userId: 'user-b', generation: 0),
      );

      // Every observed binding is either absent or the final adopted one:
      // adoption and publication never expose a foreign or half-formed
      // owner to request stamping or refresh ownership.
      for (final binding in seenBindings) {
        expect(
          binding,
          anyOf(
            isNull,
            SessionBinding(userId: 'user-b', generation: 0),
          ),
        );
      }
      expect(
        seenBindings,
        contains(SessionBinding(userId: 'user-b', generation: 0)),
      );
      expect(seenStates.last, isA<AuthStateAuthenticated>());
    });
  });

  group('R2-b quarantine gate discipline', () {
    test('stale ticket cannot clear a newer session', () async {
      var generation = 1;
      final storage = _QStorage(access: 'a-new', refresh: 'r-new');
      final gate = CredentialGate(
        storage: storage,
        currentGeneration: () => generation,
      );

      // Newer session commits its pair at generation 2.
      generation = 2;
      final committed = await gate.saveCredentials(
        ticketGeneration: 2,
        accessToken: 'a-new',
        refreshToken: 'r-new',
      );
      expect(committed.isError, isFalse);

      // A stale quarantine ticket (generation 1) is refused outright.
      final stale = await gate.clearRefreshTokenOnly(ticketGeneration: 1);
      expect(stale.isError, isTrue);
      expect(stale.errorCode, CredentialGate.staleTicketCode);

      // The newer session's credentials are fully intact.
      expect(storage.access, 'a-new');
      expect(storage.refresh, 'r-new');
      expect(
        (await storage.readHiShumiRefreshToken()).data,
        'r-new',
      );
    });

    test('current ticket clears only the refresh token and verifies absence',
        () async {
      var generation = 7;
      final storage = _QStorage(access: 'a-old', refresh: 'r-old');
      final gate = CredentialGate(
        storage: storage,
        currentGeneration: () => generation,
      );

      final cleared = await gate.clearRefreshTokenOnly(ticketGeneration: 7);
      expect(cleared.isError, isFalse);
      // Only the refresh token is gone; the access token is untouched and
      // the readback proves absence (not assumed from the write ack).
      expect(storage.access, 'a-old');
      expect(storage.refresh, isNull);
      expect((await storage.readHiShumiRefreshToken()).data, isNull);
      // A full absence check still reports the remaining access token —
      // the gate never conflates refresh-only removal with full clearance.
      final absent = await gate.verifyMaterialAbsent(ticketGeneration: 7);
      expect(absent.isError, isTrue);
      expect(absent.errorCode, 'MATERIAL_PRESENT');
    });
  });
}
