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

// B5.1-B Stage 3C — boot-time pending locale reconciliation.
//
// Order under test:
//   Restore Session → Commit Authority → T3 Initial Sync → Stage 3C
//
// Stage 3C is pending-first: the account's explicit intent becomes the active
// locale immediately after T3 (no network wait), then a FRESH GET baseline is
// used for equality/CAS. Equality clears without PATCH; a mismatch uses one
// CAS PATCH with strict response/identity confirmation. Every failure keeps
// the pending intent and never affects authentication.

// ---------------------------------------------------------------------------
// Fakes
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

  final List<String> events = <String>[];

  Result<AuthUser>? bootResult;
  String? bootServerPreferredLang;

  final List<String> syncPosts = <String>[];
  Result<String>? syncResult;
  Object? syncThrow;
  Completer<void>? syncGate;

  LocaleBaseline baseline = (userId: 'u-A', serverLang: null, serverVersion: 0);
  Result<LocaleBaseline>? baselineResult;
  int baselineCalls = 0;
  Completer<void>? baselineGate;

  final List<({String lang, int version})> patchCalls = [];
  final Map<String, Result<LocalePatchResult>> patchResults = {};
  final Map<String, Completer<void>> patchGates = {};
  Object? patchThrow;

  @override
  Future<Result<BootHydratedUser>> getCurrentUserForBoot() async {
    events.add('boot');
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
    events.add('sync');
    syncPosts.add(languageCode);
    final gate = syncGate;
    if (gate != null) await gate.future;
    final thrown = syncThrow;
    if (thrown != null) throw thrown;
    return syncResult ?? Result.success(languageCode);
  }

  @override
  Future<Result<LocaleBaseline>> getLocaleBaseline() async {
    events.add('baseline');
    baselineCalls++;
    final gate = baselineGate;
    if (gate != null) await gate.future;
    final override = baselineResult;
    if (override != null) return override;
    return Result.success(baseline);
  }

  @override
  Future<Result<LocalePatchResult>> updatePreferredLocale({
    required String languageCode,
    required int expectedVersion,
  }) async {
    events.add('patch');
    patchCalls.add((lang: languageCode, version: expectedVersion));
    final gate = patchGates[languageCode];
    if (gate != null) await gate.future;
    final thrown = patchThrow;
    if (thrown != null) throw thrown;
    final override = patchResults[languageCode];
    if (override != null) return override;
    return Result.success((
      userId: baseline.userId,
      lang: languageCode,
      version: expectedVersion + 1,
    ));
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
  Future<void> log(String m, {LogLevel? level}) async {}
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

AuthUser _user(String id) => AuthUser(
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
// Boot harness (access-token and refresh-token restoration)
// ---------------------------------------------------------------------------

typedef _BootEnv = ({
  _TestAuthController controller,
  _FakeUserSync userSync,
  ProviderContainer container,
});

Future<_BootEnv> _bootHarness({
  String? access,
  String? refresh,
  BackendRefreshResponse? refreshPair,
  String localLocale = 'id',
}) async {
  SharedPreferences.setMockInitialValues({});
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
  await container
      .read(localizationControllerProvider.notifier)
      .setLocale(Locale(localLocale));
  return (controller: controller, userSync: userSync, container: container);
}

String _validJwt() => _jwtWithExp(DateTime.now().add(const Duration(hours: 1)));

// ---------------------------------------------------------------------------
// Direct-reconciliation harness (committed binding, no boot)
// ---------------------------------------------------------------------------

typedef _Env = ({
  _TestAuthController controller,
  _FakeUserSync sync,
  ProviderContainer container,
  SessionBinding binding,
});

_Env _directHarness() {
  SharedPreferences.setMockInitialValues({});
  final sync = _FakeUserSync();
  final storage = _FakeStorage(access: 'a', refresh: 'r');
  final controller = _TestAuthController(firebaseUser: null);
  final container = ProviderContainer(
    overrides: [
      localStorageServiceProvider.overrideWithValue(storage),
      auth_data.authRepositoryProvider.overrideWithValue(_NoopAuthRepo()),
      auth_data.authApiDatasourceProvider.overrideWithValue(_FakeAuthApiDs()),
      loggerServiceProvider.overrideWithValue(_NoopLogger()),
      coreAnalyticsRepositoryProvider.overrideWithValue(_NoopAnalytics()),
      userSyncServiceProvider.overrideWithValue(sync),
      authControllerProvider.overrideWith(() => controller),
    ],
  );
  addTearDown(container.dispose);
  container.read(authControllerProvider.notifier);
  controller.state = AuthState.authenticated(_user('u-A'), emailVerified: true);
  final ticket = controller.beginTransition();
  final committed = controller.commitTransition(ticket, userId: 'u-A');
  assert(committed, 'test harness must commit the initial binding');
  return (
    controller: controller,
    sync: sync,
    container: container,
    binding: SessionBinding(userId: 'u-A', generation: ticket.generation),
  );
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

Future<void> _savePending(ProviderContainer c, String userId, String code) =>
    c.read(localePendingStoreProvider).savePending(userId, code);

Future<String?> _pending(ProviderContainer c, String userId) =>
    c.read(localePendingStoreProvider).readPending(userId);

String _localeOf(ProviderContainer c) =>
    c.read(localizationControllerProvider).languageCode;

Future<void> _waitFor(bool Function() condition, String what) async {
  for (var i = 0; i < 1000 && !condition(); i++) {
    await Future<void>.delayed(Duration.zero);
  }
  assert(condition(), 'timed out waiting for $what');
}

/// Awaits the boot-scheduled Stage 3C operation without changing production
/// behaviour (the operation itself is deliberately not awaited by boot).
Future<void> _awaitBootReconcile(_BootEnv env) async {
  final binding = env.container.read(sessionBindingProvider);
  if (binding == null) return;
  for (var i = 0; i < 200; i++) {
    final future = env.controller.debugLocaleFlushFuture(binding);
    if (future != null) {
      await future;
      return;
    }
    await Future<void>.delayed(Duration.zero);
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('Stage 3C boot integration', () {
    test('access-token restoration runs Stage 3C after T3', () async {
      final env = await _bootHarness(access: _validJwt(), localLocale: 'id');
      await _savePending(env.container, 'u-1', 'en');
      env.userSync.bootResult = Result.success(_user('u-1'));
      env.userSync.bootServerPreferredLang = 'id';
      env.userSync.baseline = (
        userId: 'u-1',
        serverLang: 'id',
        serverVersion: 3,
      );

      expect(await env.controller.debugRunStartupRestore(), isTrue);
      await _awaitBootReconcile(env);

      expect(
        env.userSync.events,
        ['boot', 'baseline', 'patch'],
        reason:
            'T3 (boot snapshot) must complete before the fresh Stage 3C GET',
      );
      expect(env.userSync.patchCalls, [(lang: 'en', version: 3)]);
      expect(await _pending(env.container, 'u-1'), isNull);
      expect(_localeOf(env.container), 'en');
      expect(env.controller.state, isA<AuthStateAuthenticated>());
    });

    test('refresh-token restoration runs Stage 3C after T3', () async {
      final env = await _bootHarness(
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
      await _savePending(env.container, 'u-9', 'en');
      env.userSync.bootResult = Result.success(_user('u-9'));
      env.userSync.bootServerPreferredLang = 'id';
      env.userSync.baseline = (
        userId: 'u-9',
        serverLang: 'id',
        serverVersion: 1,
      );

      expect(await env.controller.debugRunStartupRestore(), isTrue);
      await _awaitBootReconcile(env);

      expect(
        env.userSync.events,
        ['boot', 'baseline', 'patch'],
        reason: 'refresh restore must reconcile only after T3',
      );
      expect(env.userSync.patchCalls, [(lang: 'en', version: 1)]);
      expect(await _pending(env.container, 'u-9'), isNull);
      expect(_localeOf(env.container), 'en');
    });

    test('pending equals fresh server locale: clear without PATCH', () async {
      final env = await _bootHarness(access: _validJwt(), localLocale: 'id');
      await _savePending(env.container, 'u-1', 'en');
      env.userSync.bootResult = Result.success(_user('u-1'));
      env.userSync.bootServerPreferredLang = 'en';
      env.userSync.baseline = (
        userId: 'u-1',
        serverLang: 'en',
        serverVersion: 2,
      );

      expect(await env.controller.debugRunStartupRestore(), isTrue);
      await _awaitBootReconcile(env);

      expect(env.userSync.events, ['boot', 'baseline']);
      expect(
        env.userSync.patchCalls,
        isEmpty,
        reason: 'equality must never issue a CAS PATCH',
      );
      expect(await _pending(env.container, 'u-1'), isNull);
      expect(_localeOf(env.container), 'en');
    });

    test('pending-first apply happens before the Stage 3C GET', () async {
      final env = await _bootHarness(access: _validJwt(), localLocale: 'id');
      await _savePending(env.container, 'u-1', 'en');
      env.userSync.bootResult = Result.success(_user('u-1'));
      env.userSync.bootServerPreferredLang = 'id';
      env.userSync.baselineGate = Completer<void>();
      env.userSync.baseline = (
        userId: 'u-1',
        serverLang: 'id',
        serverVersion: 0,
      );

      expect(await env.controller.debugRunStartupRestore(), isTrue);
      await _waitFor(
        () => env.userSync.baselineCalls == 1,
        'Stage 3C baseline dispatch',
      );

      // GET is deliberately unresolved here: the explicit intent is already
      // active and must not wait for the network.
      expect(_localeOf(env.container), 'en');
      expect(await _pending(env.container, 'u-1'), 'en');

      env.userSync.baselineGate!.complete();
      await _awaitBootReconcile(env);
      expect(await _pending(env.container, 'u-1'), isNull);
    });

    test('no pending: no extra GET/PATCH at boot', () async {
      final env = await _bootHarness(access: _validJwt(), localLocale: 'id');
      env.userSync.bootResult = Result.success(_user('u-1'));
      env.userSync.bootServerPreferredLang = 'en';

      expect(await env.controller.debugRunStartupRestore(), isTrue);
      await _awaitBootReconcile(env);

      expect(env.userSync.baselineCalls, 0);
      expect(env.userSync.patchCalls, isEmpty);
      expect(_localeOf(env.container), 'en');
    });

    test('GET failure keeps pending and authentication succeeds', () async {
      final env = await _bootHarness(access: _validJwt(), localLocale: 'id');
      await _savePending(env.container, 'u-1', 'en');
      env.userSync.bootResult = Result.success(_user('u-1'));
      env.userSync.bootServerPreferredLang = 'id';
      env.userSync.baselineResult = Result.error('down', code: 'NETWORK_ERROR');

      expect(await env.controller.debugRunStartupRestore(), isTrue);
      await _awaitBootReconcile(env);

      expect(env.userSync.baselineCalls, 1);
      expect(env.userSync.patchCalls, isEmpty);
      expect(await _pending(env.container, 'u-1'), 'en');
      expect(env.controller.state, isA<AuthStateAuthenticated>());
      expect(
        _localeOf(env.container),
        'en',
        reason: 'pending-first keeps the explicit choice without network',
      );
    });

    test('account B never reads or clears account A pending', () async {
      final env = await _bootHarness(access: _validJwt(), localLocale: 'id');
      await _savePending(env.container, 'user-A', 'en');
      env.userSync.bootResult = Result.success(_user('user-B'));
      env.userSync.bootServerPreferredLang = 'id';

      expect(await env.controller.debugRunStartupRestore(), isTrue);
      await _awaitBootReconcile(env);

      expect(
        env.userSync.baselineCalls,
        0,
        reason: 'B has no pending, so B issues no reconciliation GET',
      );
      expect(env.userSync.patchCalls, isEmpty);
      expect(await _pending(env.container, 'user-A'), 'en');
      expect(await _pending(env.container, 'user-B'), isNull);
      expect(_localeOf(env.container), 'id');
    });
  });

  group('Stage 3C canonical reconciliation', () {
    test('different server locale: CAS succeeds and clears pending', () async {
      final env = _directHarness();
      env.sync.baseline = (userId: 'u-A', serverLang: 'id', serverVersion: 3);
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.reconcilePendingLocaleAfterRestore(
        binding: env.binding,
      );

      expect(env.sync.events, ['baseline', 'patch']);
      expect(env.sync.patchCalls, [(lang: 'en', version: 3)]);
      expect(await _pending(env.container, 'u-A'), isNull);
      expect(_localeOf(env.container), 'en');
    });

    test('equal server locale: clears by identity without PATCH', () async {
      final env = _directHarness();
      env.sync.baseline = (userId: 'u-A', serverLang: 'en', serverVersion: 4);
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.reconcilePendingLocaleAfterRestore(
        binding: env.binding,
      );

      expect(env.sync.events, ['baseline']);
      expect(env.sync.patchCalls, isEmpty);
      expect(await _pending(env.container, 'u-A'), isNull);
      expect(_localeOf(env.container), 'en');
    });

    test('invalid baselines keep pending and never PATCH', () async {
      final cases = <String, LocaleBaseline>{
        'user mismatch': (userId: 'u-X', serverLang: 'id', serverVersion: 2),
        'malformed locale': (userId: 'u-A', serverLang: 'fr', serverVersion: 2),
        'null version': (userId: 'u-A', serverLang: 'id', serverVersion: null),
        'negative version': (
          userId: 'u-A',
          serverLang: 'id',
          serverVersion: -1,
        ),
      };

      for (final entry in cases.entries) {
        final env = _directHarness();
        env.sync.baseline = entry.value;
        await _savePending(env.container, 'u-A', 'en');

        await env.controller.reconcilePendingLocaleAfterRestore(
          binding: env.binding,
        );

        expect(env.sync.patchCalls, isEmpty, reason: entry.key);
        expect(await _pending(env.container, 'u-A'), 'en', reason: entry.key);
      }
    });

    test('PATCH 409 keeps pending and never retries', () async {
      final env = _directHarness();
      env.sync.baseline = (userId: 'u-A', serverLang: 'id', serverVersion: 5);
      env.sync.patchResults['en'] = Result.error(
        'conflict',
        code: 'LOCALE_CONFLICT',
        statusCode: 409,
        details: {'preferred_lang': 'id', 'locale_version': 6},
      );
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.reconcilePendingLocaleAfterRestore(
        binding: env.binding,
      );

      expect(env.sync.patchCalls, hasLength(1));
      expect(await _pending(env.container, 'u-A'), 'en');
      expect(env.controller.state, isA<AuthStateAuthenticated>());
    });

    test('PATCH timeout keeps pending and never retries', () async {
      final env = _directHarness();
      env.sync.baseline = (userId: 'u-A', serverLang: 'id', serverVersion: 0);
      env.sync.patchThrow = TimeoutException(message: 't/o');
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.reconcilePendingLocaleAfterRestore(
        binding: env.binding,
      );

      expect(env.sync.patchCalls, hasLength(1));
      expect(await _pending(env.container, 'u-A'), 'en');
    });

    test('malformed/mismatched PATCH responses never clear', () async {
      final cases = <String, LocalePatchResult>{
        'other user': (userId: 'u-X', lang: 'en', version: 1),
        'other locale': (userId: 'u-A', lang: 'id', version: 1),
        'impossible version': (userId: 'u-A', lang: 'en', version: 9),
      };

      for (final entry in cases.entries) {
        final env = _directHarness();
        env.sync.baseline = (userId: 'u-A', serverLang: 'id', serverVersion: 0);
        env.sync.patchResults['en'] = Result.success(entry.value);
        await _savePending(env.container, 'u-A', 'en');

        await env.controller.reconcilePendingLocaleAfterRestore(
          binding: env.binding,
        );

        expect(await _pending(env.container, 'u-A'), 'en', reason: entry.key);
      }
    });

    test('newer pending during GET survives and is not PATCHed', () async {
      final env = _directHarness();
      env.sync.baseline = (userId: 'u-A', serverLang: 'id', serverVersion: 2);
      env.sync.baselineGate = Completer<void>();
      await _savePending(env.container, 'u-A', 'en');

      final reconcile = env.controller.reconcilePendingLocaleAfterRestore(
        binding: env.binding,
      );
      await _waitFor(() => env.sync.baselineCalls == 1, 'baseline dispatch');

      await _savePending(env.container, 'u-A', 'id');
      env.sync.baselineGate!.complete();
      await reconcile;

      expect(env.sync.patchCalls, isEmpty);
      expect(
        await _pending(env.container, 'u-A'),
        'id',
        reason: 'the newer intent identity owns the next attempt',
      );
    });

    test('same-code new identity during PATCH is retained', () async {
      final env = _directHarness();
      env.sync.baseline = (userId: 'u-A', serverLang: 'id', serverVersion: 2);
      env.sync.patchGates['en'] = Completer<void>();
      await _savePending(env.container, 'u-A', 'en');

      final reconcile = env.controller.reconcilePendingLocaleAfterRestore(
        binding: env.binding,
      );
      await _waitFor(() => env.sync.patchCalls.isNotEmpty, 'PATCH dispatch');

      await _savePending(env.container, 'u-A', 'en');
      env.sync.patchGates['en']!.complete();
      await reconcile;

      expect(
        await _pending(env.container, 'u-A'),
        'en',
        reason: 'same code, different intent identity must survive',
      );
    });

    test(
      'account switch mid-flight mutates nothing for the new account',
      () async {
        final env = _directHarness();
        env.sync.baseline = (userId: 'u-A', serverLang: 'id', serverVersion: 2);
        env.sync.baselineGate = Completer<void>();
        await _savePending(env.container, 'u-A', 'en');

        final reconcile = env.controller.reconcilePendingLocaleAfterRestore(
          binding: env.binding,
        );
        await _waitFor(() => env.sync.baselineCalls == 1, 'A baseline');

        env.controller.state = AuthState.authenticated(
          _user('u-B'),
          emailVerified: true,
        );
        final bTicket = env.controller.beginTransition();
        expect(env.controller.commitTransition(bTicket, userId: 'u-B'), isTrue);
        env.sync.baselineGate!.complete();
        await reconcile;

        expect(
          env.sync.patchCalls,
          isEmpty,
          reason: 'no PATCH may be sent for a superseded account',
        );
        expect(await _pending(env.container, 'u-A'), 'en');
        expect(await _pending(env.container, 'u-B'), isNull);
      },
    );

    test(
      'same-user new generation cannot apply or clear old reconcile',
      () async {
        final env = _directHarness();
        env.sync.baseline = (userId: 'u-A', serverLang: 'id', serverVersion: 2);
        env.sync.baselineGate = Completer<void>();
        await _savePending(env.container, 'u-A', 'en');

        final oldReconcile = env.controller.reconcilePendingLocaleAfterRestore(
          binding: env.binding,
        );
        await _waitFor(() => env.sync.baselineCalls == 1, 'old baseline');

        final newTicket = env.controller.beginTransition();
        expect(
          env.controller.commitTransition(newTicket, userId: 'u-A'),
          isTrue,
        );
        final newBinding = SessionBinding(
          userId: 'u-A',
          generation: newTicket.generation,
        );
        env.sync.baselineGate!.complete();
        await oldReconcile;

        expect(
          env.sync.patchCalls,
          isEmpty,
          reason: 'old generation must not PATCH for the new session',
        );
        expect(await _pending(env.container, 'u-A'), 'en');

        env.sync.baseline = (userId: 'u-A', serverLang: 'id', serverVersion: 2);
        await env.controller.reconcilePendingLocaleAfterRestore(
          binding: newBinding,
        );
        expect(env.sync.patchCalls, hasLength(1));
        expect(await _pending(env.container, 'u-A'), isNull);
      },
    );

    test(
      'boot reconciliation and selector flush share one single-flight',
      () async {
        final env = _directHarness();
        env.sync.baseline = (userId: 'u-A', serverLang: 'id', serverVersion: 2);
        env.sync.baselineGate = Completer<void>();
        await _savePending(env.container, 'u-A', 'en');

        final reconcile = env.controller.reconcilePendingLocaleAfterRestore(
          binding: env.binding,
        );
        await _waitFor(() => env.sync.baselineCalls == 1, 'reconcile baseline');

        // Selector trigger for the SAME binding must join, not duplicate.
        final selector = env.controller.flushPendingLocale(
          binding: env.binding,
        );
        expect(
          env.sync.baselineCalls,
          1,
          reason: 'the selector joined the in-flight reconcile',
        );

        env.sync.baselineGate!.complete();
        await Future.wait([reconcile, selector]);

        expect(env.sync.baselineCalls, 1);
        expect(env.sync.patchCalls, hasLength(1));
        expect(await _pending(env.container, 'u-A'), isNull);
      },
    );
  });
}
