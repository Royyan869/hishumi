import 'dart:async';
import 'dart:convert';
import 'dart:ui' show Locale;

import 'package:firebase_auth/firebase_auth.dart' hide AuthProvider;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data;
import 'package:hishumi/domains/user/identity/authentication/data/datasources/auth_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show userSyncServiceProvider;
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';

// B5.1-B T3.1 — boot initial locale synchronization ownership.
//
// Drives the real startup restore path (`debugRunStartupRestore` → fetch →
// adopt → locale sync) with fakes below the HTTP layer: a forged access JWT
// for the access-token branch, a stubbed refresh pair for the refresh
// branch. No real network, no Firebase.
//
// Contract under test:
// - server non-NULL (canonical or malformed) is established: apply server
//   (or id for malformed), discard anon, never POST, never touch pending;
// - server NULL uses pending[userId] → anonLocale → id, never app_locale;
// - anon is consumed only after a successful, processed response;
// - pending is read-only and per-account.

// ---------------------------------------------------------------------------
// Fakes (mirroring boot_quarantine_test patterns)
// ---------------------------------------------------------------------------

String _jwtWithExp(DateTime exp) {
  String enc(Object o) =>
      base64Url.encode(utf8.encode(jsonEncode(o))).replaceAll('=', '');
  return '${enc({'alg': 'HS256'})}.${enc({'exp': exp.millisecondsSinceEpoch ~/ 1000})}.sig';
}

class _FakeFirebaseUser extends Fake implements User {
  _FakeFirebaseUser(this.uidValue);
  final String uidValue;
  @override
  String get uid => uidValue;
  @override
  bool get emailVerified => true;
  @override
  Future<String?> getIdToken([bool forceRefresh = false]) async =>
      'firebase-token';
}

class _FakeFirebaseAuth extends Fake implements FirebaseAuth {
  _FakeFirebaseAuth(this.currentUserValue);
  final User? currentUserValue;
  @override
  User? get currentUser => currentUserValue;
  @override
  Stream<User?> authStateChanges() => const Stream<User?>.empty();
}

class _FakeStorage implements ILocalStorageService {
  String? access;
  String? refresh;
  final Map<String, String> secure = {};

  _FakeStorage({this.access, this.refresh});

  @override
  Future<Result<String?>> readHiShumiAccessToken() async =>
      Result.success(access);

  @override
  Future<Result<String?>> readHiShumiRefreshToken() async =>
      Result.success(refresh);

  @override
  Future<Result<void>> saveHiShumiCredential(String a, String r) async {
    access = a;
    refresh = r;
    return Result.success(null);
  }

  @override
  Future<Result<void>> clearHiShumiCredential() async {
    access = null;
    refresh = null;
    return Result.success(null);
  }

  @override
  Future<Result<void>> setSecureString(String key, String value) async {
    secure[key] = value;
    return Result.success(null);
  }

  @override
  Future<Result<String?>> getSecureString(String key) async =>
      Result.success(secure[key]);

  @override
  Future<Result<void>> removeSecure(String key) async {
    secure.remove(key);
    if (key == StorageKeys.refreshToken) refresh = null;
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
  Future<Result<String?>> getRestrictedToken() async => Result.success(null);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _ThrowingDs extends Fake implements UserApiDatasource {}

class _FakeUserSync extends UserSyncService {
  _FakeUserSync()
    : super(firebaseAuth: _FakeFirebaseAuth(null), datasource: _ThrowingDs());

  Result<AuthUser>? bootResult;
  String? bootServerPreferredLang;
  final List<String> syncPosts = <String>[];
  Result<String>? syncResult;
  Object? syncThrow;
  Completer<void>? syncGate;

  @override
  Future<Result<BootHydratedUser>> getCurrentUserForBoot() async {
    final r = bootResult;
    if (r == null || r.isError || r.data == null) {
      return Result.error(r?.error ?? 'not stubbed', code: r?.errorCode);
    }
    return Result.success((
      user: r.data!,
      serverPreferredLang: bootServerPreferredLang,
    ));
  }

  @override
  Future<Result<String>> syncLocalePreference({
    required String languageCode,
  }) async {
    syncPosts.add(languageCode);
    final gate = syncGate;
    if (gate != null) await gate.future;
    final thrown = syncThrow;
    if (thrown != null) throw thrown;
    return syncResult ?? Result.success(languageCode);
  }
}

class _FakeAuthApiDs extends Fake implements AuthApiDatasource {
  BackendRefreshResponse? refreshResult;
  int refreshCalls = 0;

  @override
  Future<Result<BackendRefreshResponse>> refreshPlatformToken(
    String refreshToken,
  ) async {
    refreshCalls++;
    final r = refreshResult;
    if (r == null) return Result.error('not stubbed');
    return Result.success(r);
  }
}

class _NoopLogger extends Fake implements ILoggerService {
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
  Future<Result<void>> log(String m, {LogLevel? level}) async =>
      Result.success(null);
}

class _NoopAnalytics extends Fake implements IAnalyticsRepository {}

class _NoopAuthRepo extends Fake implements IAuthRepository {}

class _TestAuthController extends AuthController {
  _TestAuthController({required this.firebaseUser});

  final User? firebaseUser;

  @override
  User? get activeFirebaseUser => firebaseUser;

  @override
  bool get shouldInitializeAuthListener => false;
}

AuthUser _bootUser(String id) => AuthUser(
  id: id,
  createdAt: DateTime.parse('2026-06-01T00:00:00Z'),
  updatedAt: DateTime.parse('2026-06-02T00:00:00Z'),
  email: '$id@example.com',
  username: 'user-$id',
  isEmailVerified: true,
  roles: const [UserRole.user],
  provider: AuthProvider.email,
);

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

typedef _Env = ({
  _TestAuthController controller,
  _FakeUserSync userSync,
  ProviderContainer container,
});

Future<_Env> _harness({
  String? access,
  String? refresh,
  String localLocale = 'id',
  BackendRefreshResponse? refreshPair,
  bool resetPreferences = true,
}) async {
  // Empty backing store by default: the device value is established
  // explicitly below so no test depends on the shared mock cache or
  // provider-restore timing. Consecutive-account tests opt out to keep the
  // same durable store.
  if (resetPreferences) {
    SharedPreferences.setMockInitialValues({});
  }
  final storage = _FakeStorage(access: access, refresh: refresh);
  final userSync = _FakeUserSync();
  final apiDs = _FakeAuthApiDs()..refreshResult = refreshPair;
  final controller = _TestAuthController(
    firebaseUser: _FakeFirebaseUser('uid-boot'),
  );
  final container = ProviderContainer(
    overrides: [
      localStorageServiceProvider.overrideWithValue(storage),
      userSyncServiceProvider.overrideWithValue(userSync),
      auth_data.authApiDatasourceProvider.overrideWithValue(apiDs),
      auth_data.authRepositoryProvider.overrideWithValue(_NoopAuthRepo()),
      loggerServiceProvider.overrideWithValue(_NoopLogger()),
      coreAnalyticsRepositoryProvider.overrideWithValue(_NoopAnalytics()),
      authControllerProvider.overrideWith(() => controller),
    ],
  );
  addTearDown(container.dispose);
  container.read(authControllerProvider.notifier);
  // Establish the device-local value explicitly through the controller so
  // tests never depend on the shared mock cache or provider-restore timing.
  await container
      .read(localizationControllerProvider.notifier)
      .setLocale(Locale(localLocale));
  return (controller: controller, userSync: userSync, container: container);
}

String _localeOf(ProviderContainer c) =>
    c.read(localizationControllerProvider).languageCode;

String _validJwt() => _jwtWithExp(DateTime.now().add(const Duration(hours: 1)));

Future<void> _seedPending(_Env env, String userId, String code) =>
    env.container.read(localePendingStoreProvider).savePending(userId, code);

Future<void> _seedAnon(_Env env, String code) =>
    env.container.read(localePendingStoreProvider).saveAnonymous(code);

Future<String?> _pending(_Env env, String userId) =>
    env.container.read(localePendingStoreProvider).readPending(userId);

Future<String?> _anon(_Env env) =>
    env.container.read(localePendingStoreProvider).readAnonymous();

Future<AnonymousLocaleIntent?> _anonIntent(_Env env) =>
    env.container.read(localePendingStoreProvider).readAnonymousIntent();

/// Waits until [condition] holds, pumping real microtasks (no sleeps/delays).
Future<void> _waitFor(bool Function() condition, String what) async {
  for (var i = 0; i < 1000 && !condition(); i++) {
    await Future<void>.delayed(Duration.zero);
  }
  assert(condition(), 'timed out waiting for $what');
}

Future<void> _seedAppLocale(String code) async {
  final prefs = await SharedPreferences.getInstance();
  await prefs.setString(kLocalePreferenceKey, code);
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('boot initial locale sync (B5.1-B T3.1)', () {
    test('server id wins and discards anon', () async {
      final env = await _harness(access: _validJwt(), localLocale: 'en');
      await _seedAnon(env, 'en');
      env.userSync.bootResult = Result.success(_bootUser('u-1'));
      env.userSync.bootServerPreferredLang = 'id';

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(_localeOf(env.container), 'id');
      expect(env.userSync.syncPosts, isEmpty);
      expect(
        await _anon(env),
        isNull,
        reason: 'established server must discard the guest anon slot',
      );
    });

    test('server en wins and discards anon', () async {
      final env = await _harness(access: _validJwt(), localLocale: 'id');
      await _seedAnon(env, 'id');
      env.userSync.bootResult = Result.success(_bootUser('u-1'));
      env.userSync.bootServerPreferredLang = 'en';

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(_localeOf(env.container), 'en');
      expect(env.userSync.syncPosts, isEmpty);
      expect(await _anon(env), isNull);
    });

    test(
      'invalid server value fails closed to id, discards anon, no POST',
      () async {
        final env = await _harness(access: _validJwt(), localLocale: 'en');
        await _seedAnon(env, 'en');
        await _seedPending(env, 'u-1', 'en');
        env.userSync.bootResult = Result.success(_bootUser('u-1'));
        env.userSync.bootServerPreferredLang = 'fr';

        final restored = await env.controller.debugRunStartupRestore();

        expect(restored, isTrue);
        expect(env.userSync.syncPosts, isEmpty);
        expect(_localeOf(env.container), 'id');
        expect(
          await _anon(env),
          isNull,
          reason: 'non-NULL server is established even when malformed',
        );
        expect(await _pending(env, 'u-1'), 'en');
      },
    );

    test('server NULL uses pending over anon and app_locale', () async {
      final env = await _harness(access: _validJwt(), localLocale: 'id');
      await _seedPending(env, 'u-1', 'en');
      await _seedAnon(env, 'id');
      env.userSync.bootResult = Result.success(_bootUser('u-1'));
      env.userSync.bootServerPreferredLang = null;
      env.userSync.syncResult = Result.success('en');

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(env.userSync.syncPosts, ['en']);
      expect(_localeOf(env.container), 'en');
      expect(
        await _pending(env, 'u-1'),
        'en',
        reason: 'T3 must not clear pending',
      );
      expect(
        await _anon(env),
        isNull,
        reason: 'anon is discarded after a successful account decision',
      );
    });

    test(
      'server NULL uses pending id and discards anon after success',
      () async {
        final env = await _harness(access: _validJwt(), localLocale: 'en');
        await _seedPending(env, 'u-1', 'id');
        await _seedAnon(env, 'en');
        env.userSync.bootResult = Result.success(_bootUser('u-1'));
        env.userSync.bootServerPreferredLang = null;
        env.userSync.syncResult = Result.success('id');

        final restored = await env.controller.debugRunStartupRestore();

        expect(restored, isTrue);
        expect(
          env.userSync.syncPosts,
          ['id'],
          reason: 'account pending wins over anon and app_locale',
        );
        expect(_localeOf(env.container), 'id');
        expect(await _pending(env, 'u-1'), 'id');
        expect(await _anon(env), isNull);
      },
    );

    test('server NULL uses anon over app_locale', () async {
      final env = await _harness(access: _validJwt(), localLocale: 'id');
      await _seedAppLocale('id');
      await _seedAnon(env, 'en');
      env.userSync.bootResult = Result.success(_bootUser('u-1'));
      env.userSync.bootServerPreferredLang = null;
      env.userSync.syncResult = Result.success('en');

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(env.userSync.syncPosts, ['en']);
      expect(_localeOf(env.container), 'en');
      expect(await _anon(env), isNull);
    });

    test('same-code guest write during POST is not consumed', () async {
      final env = await _harness(access: _validJwt(), localLocale: 'id');
      await _seedAnon(env, 'en');
      env.userSync.syncGate = Completer<void>();
      env.userSync.bootResult = Result.success(_bootUser('u-1'));
      env.userSync.bootServerPreferredLang = null;
      env.userSync.syncResult = Result.success('en');

      final restore = env.controller.debugRunStartupRestore();
      await _waitFor(
        () => env.userSync.syncPosts.isNotEmpty,
        'initial-sync dispatch',
      );

      // New guest intent with the SAME code while the old POST is in flight.
      await _seedAnon(env, 'en');
      final fresh = await _anonIntent(env);
      env.userSync.syncGate!.complete();

      expect(await restore, isTrue);
      expect(fresh, isNotNull);
      expect(
        await _anonIntent(env),
        fresh,
        reason: 'same code, different identity must survive',
      );
      expect(await _anon(env), 'en');
    });

    test('different-code guest write during POST is not consumed', () async {
      final env = await _harness(access: _validJwt(), localLocale: 'id');
      await _seedAnon(env, 'en');
      env.userSync.syncGate = Completer<void>();
      env.userSync.bootResult = Result.success(_bootUser('u-1'));
      env.userSync.bootServerPreferredLang = null;
      env.userSync.syncResult = Result.success('en');

      final restore = env.controller.debugRunStartupRestore();
      await _waitFor(
        () => env.userSync.syncPosts.isNotEmpty,
        'initial-sync dispatch',
      );

      await _seedAnon(env, 'id');
      final fresh = await _anonIntent(env);
      env.userSync.syncGate!.complete();

      expect(await restore, isTrue);
      expect(fresh, isNotNull);
      expect(
        await _anonIntent(env),
        fresh,
        reason: 'newer intent identity must survive the old response',
      );
      expect(await _anon(env), 'id');
    });

    test(
      'server NULL ignores app_locale when no pending/anon exists',
      () async {
        final env = await _harness(access: _validJwt(), localLocale: 'en');
        await _seedAppLocale('en');
        env.userSync.bootResult = Result.success(_bootUser('u-1'));
        env.userSync.bootServerPreferredLang = null;
        env.userSync.syncResult = Result.success('id');

        final restored = await env.controller.debugRunStartupRestore();

        expect(restored, isTrue);
        expect(
          env.userSync.syncPosts,
          ['id'],
          reason: 'app_locale is not an account-locale authority',
        );
        expect(await _anon(env), isNull);
      },
    );

    test('POST timeout keeps anon', () async {
      final env = await _harness(access: _validJwt(), localLocale: 'id');
      await _seedAnon(env, 'en');
      final before = await _anonIntent(env);
      env.userSync.bootResult = Result.success(_bootUser('u-1'));
      env.userSync.bootServerPreferredLang = null;
      env.userSync.syncThrow = Exception('t/o');

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(env.userSync.syncPosts, ['en']);
      expect(
        await _anon(env),
        'en',
        reason: 'ambiguous outcome must never consume the guest intent',
      );
      expect(await _anonIntent(env), before);
    });

    test('POST failure keeps anon', () async {
      final env = await _harness(access: _validJwt(), localLocale: 'id');
      await _seedAnon(env, 'en');
      final before = await _anonIntent(env);
      env.userSync.bootResult = Result.success(_bootUser('u-1'));
      env.userSync.bootServerPreferredLang = null;
      env.userSync.syncResult = Result.error('offline', code: 'NETWORK');

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(env.userSync.syncPosts, ['en']);
      expect(
        await _anon(env),
        'en',
        reason: 'failed sync must retain the guest intent',
      );
      expect(await _anonIntent(env), before);
    });

    test('established server keeps account pending untouched', () async {
      final env = await _harness(access: _validJwt(), localLocale: 'id');
      await _seedPending(env, 'u-1', 'id');
      await _seedAnon(env, 'en');
      env.userSync.bootResult = Result.success(_bootUser('u-1'));
      env.userSync.bootServerPreferredLang = 'en';

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(env.userSync.syncPosts, isEmpty);
      expect(_localeOf(env.container), 'en');
      expect(
        await _pending(env, 'u-1'),
        'id',
        reason: 'T3 never clears account pending',
      );
      expect(await _anon(env), isNull);
    });

    test('account B never reads or clears account A pending', () async {
      final env = await _harness(access: _validJwt(), localLocale: 'en');
      await _seedPending(env, 'user-A', 'en');
      env.userSync.bootResult = Result.success(_bootUser('user-B'));
      env.userSync.bootServerPreferredLang = null;
      env.userSync.syncResult = Result.success('id');

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(env.userSync.syncPosts, [
        'id',
      ], reason: 'B must not use A pending or app_locale');
      expect(await _pending(env, 'user-A'), 'en');
      expect(await _pending(env, 'user-B'), isNull);
    });

    test(
      'anon is usable exactly once across consecutive NULL accounts',
      () async {
        final envA = await _harness(access: _validJwt(), localLocale: 'id');
        await _seedAnon(envA, 'en');
        envA.userSync.bootResult = Result.success(_bootUser('user-a'));
        envA.userSync.bootServerPreferredLang = null;
        envA.userSync.syncResult = Result.success('en');

        expect(await envA.controller.debugRunStartupRestore(), isTrue);
        expect(envA.userSync.syncPosts, ['en']);
        expect(await _anon(envA), isNull);

        // Same durable preferences, new account B with server NULL. The anon
        // slot is gone, so B must fall back to id even though app_locale is en.
        final envB = await _harness(
          access: _validJwt(),
          localLocale: 'id',
          resetPreferences: false,
        );
        envB.userSync.bootResult = Result.success(_bootUser('user-b'));
        envB.userSync.bootServerPreferredLang = null;
        envB.userSync.syncResult = Result.success('id');

        expect(await envB.controller.debugRunStartupRestore(), isTrue);
        expect(envB.userSync.syncPosts, ['id']);
        expect(await _anon(envB), isNull);
      },
    );

    test(
      'corrupt anon payload does not crash or touch another pending entry',
      () async {
        final env = await _harness(access: _validJwt(), localLocale: 'id');
        final prefs = await SharedPreferences.getInstance();
        await prefs.setString(kAnonLocalePreferenceKey, 'zz');
        await _seedPending(env, 'user-A', 'en');
        env.userSync.bootResult = Result.success(_bootUser('user-A'));
        env.userSync.bootServerPreferredLang = null;
        env.userSync.syncResult = Result.success('en');

        final restored = await env.controller.debugRunStartupRestore();

        expect(restored, isTrue);
        expect(env.userSync.syncPosts, ['en']);
        expect(await _pending(env, 'user-A'), 'en');
        expect(await _anon(env), isNull);
      },
    );

    test('effective server value wins over the offered one', () async {
      final env = await _harness(access: _validJwt(), localLocale: 'en');
      await _seedPending(env, 'u-1', 'en');
      await _seedAnon(env, 'id');
      env.userSync.bootResult = Result.success(_bootUser('u-1'));
      env.userSync.bootServerPreferredLang = null;
      env.userSync.syncResult = Result.success('id');

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(env.userSync.syncPosts, ['en']);
      expect(_localeOf(env.container), 'id');
      expect(await _pending(env, 'u-1'), 'en');
      expect(await _anon(env), isNull);
    });

    test('accounts apply their own established server preference', () async {
      final envA = await _harness(access: _validJwt(), localLocale: 'id');
      envA.userSync.bootResult = Result.success(_bootUser('user-a'));
      envA.userSync.bootServerPreferredLang = 'en';
      expect(await envA.controller.debugRunStartupRestore(), isTrue);
      expect(_localeOf(envA.container), 'en');
      expect(envA.userSync.syncPosts, isEmpty);

      // Fresh session for account B; the leftover local value ('en') must
      // not overwrite B's established server preference.
      final envB = await _harness(access: _validJwt(), localLocale: 'en');
      envB.userSync.bootResult = Result.success(_bootUser('user-b'));
      envB.userSync.bootServerPreferredLang = 'id';
      expect(await envB.controller.debugRunStartupRestore(), isTrue);
      expect(_localeOf(envB.container), 'id');
      expect(envB.userSync.syncPosts, isEmpty);
    });

    test('second restore performs no additional sync', () async {
      final env = await _harness(access: _validJwt(), localLocale: 'id');
      await _seedPending(env, 'u-1', 'en');
      env.userSync.bootResult = Result.success(_bootUser('u-1'));
      env.userSync.bootServerPreferredLang = null;
      env.userSync.syncResult = Result.success('en');

      expect(await env.controller.debugRunStartupRestore(), isTrue);
      expect(env.userSync.syncPosts, hasLength(1));

      // Already adopted: the second restore cannot re-adopt, so it syncs
      // nothing.
      expect(await env.controller.debugRunStartupRestore(), isFalse);
      expect(env.userSync.syncPosts, hasLength(1));
    });

    test('failed restore performs no locale sync', () async {
      final env = await _harness(localLocale: 'en');
      env.userSync.bootResult = Result.error('unreachable');

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isFalse);
      expect(env.userSync.syncPosts, isEmpty);
      expect(_localeOf(env.container), 'en');
    });

    test('refresh path syncs exactly once', () async {
      final env = await _harness(
        access: _jwtWithExp(DateTime.now().subtract(const Duration(hours: 1))),
        refresh: 'rt-1',
        localLocale: 'id',
        refreshPair: BackendRefreshResponse(
          accessToken: _validJwt(),
          refreshToken: 'rt-2',
          expiresAt: '2026-07-20T00:00:00Z',
          refreshExpiresAt: '2026-08-20T00:00:00Z',
        ),
      );
      await _seedAnon(env, 'en');
      env.userSync.bootResult = Result.success(_bootUser('u-9'));
      env.userSync.bootServerPreferredLang = null;
      env.userSync.syncResult = Result.success('en');

      final restored = await env.controller.debugRunStartupRestore();

      expect(restored, isTrue);
      expect(env.userSync.syncPosts, ['en']);
      expect(_localeOf(env.container), 'en');
      expect(await _anon(env), isNull);
    });
  });
}
