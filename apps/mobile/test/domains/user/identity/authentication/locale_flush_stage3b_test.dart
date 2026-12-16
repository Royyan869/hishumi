// ignore_for_file: unnecessary_no_such_method
import 'dart:async';

import 'package:firebase_auth/firebase_auth.dart' hide AuthProvider;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data;
import 'package:hishumi/domains/user/identity/authentication/data/datasources/auth_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show userSyncServiceProvider;
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';
import 'package:hishumi/domains/system/notification/data/notification_providers.dart'
    show fcmServiceProvider;
import 'package:hishumi/domains/system/notification/services/fcm_service.dart';

// B5.1-B T4 Stage 3B — explicit locale CAS PATCH flush.
//
// Drives the real `AuthController.flushPendingLocale` with fakes below the
// service layer. No real network, no Firebase, no boot dispatch, no retry.

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

class _FakeFirebaseAuth extends Fake implements FirebaseAuth {
  _FakeFirebaseAuth(this.currentUserValue);
  final User? currentUserValue;
  @override
  User? get currentUser => currentUserValue;
  @override
  Stream<User?> authStateChanges() => const Stream<User?>.empty();
}

class _ThrowingDs extends Fake implements UserApiDatasource {}

class _SpyDatasource extends Fake implements UserApiDatasource {
  final List<({String lang, int version})> patchCalls = [];

  @override
  Future<Result<LocalePatchResult>> updatePreferredLocale({
    required String languageCode,
    required int expectedVersion,
  }) async {
    patchCalls.add((lang: languageCode, version: expectedVersion));
    return Result.success((
      userId: 'u-A',
      lang: languageCode,
      version: expectedVersion + 1,
    ));
  }
}

class _FakeLocaleSync extends UserSyncService {
  _FakeLocaleSync()
    : super(
        firebaseAuth: _FakeFirebaseAuth(null),
        datasource: _ThrowingDs(),
      );

  LocaleBaseline baseline = (
    userId: 'u-A',
    serverLang: null,
    serverVersion: 0,
  );
  Result<LocaleBaseline>? baselineResult;
  int baselineCalls = 0;
  Completer<void>? baselineGate;

  final List<({String lang, int version})> patchCalls = [];
  final Map<String, Completer<void>> patchGates = {};
  final Map<String, Result<LocalePatchResult>> patchResults = {};
  Object? patchThrow;

  @override
  Future<Result<LocaleBaseline>> getLocaleBaseline() async {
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

  @override
  Future<Result<BootHydratedUser>> getCurrentUserForBoot() =>
      throw UnimplementedError('not used');

  @override
  Future<Result<String>> syncLocalePreference({required String languageCode}) =>
      throw UnimplementedError('not used');
}

class _NoopLogger extends Fake implements ILoggerService {
  @override
  Future<Result<void>> info(
    String message, {
    Map<String, dynamic>? extra,
  }) async => Result.success(null);
  @override
  Future<Result<void>> warning(
    String message, {
    Map<String, dynamic>? extra,
  }) async => Result.success(null);
  @override
  Future<Result<void>> error(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => Result.success(null);
  @override
  Future<Result<void>> debug(
    String message, {
    Map<String, dynamic>? extra,
  }) async => Result.success(null);
  @override
  Future<void> log(String message, {LogLevel level = LogLevel.debug}) async {}
}

class _NoopAnalytics extends Fake implements IAnalyticsRepository {
  @override
  Future<Result<void>> logEvent(
    String eventName, {
    Map<String, dynamic>? parameters,
    String? userId,
  }) async => Result.success(null);
}

class _FakeStorage implements ILocalStorageService {
  String? access = 'a';
  String? refresh = 'r';
  final Map<String, String> secure = {};

  @override
  Future<Result<void>> saveHiShumiCredential(String a, String r) async {
    access = a;
    refresh = r;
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
    secure[key] = value;
    return Result.success(null);
  }

  @override
  Future<Result<String?>> getSecureString(String key) async =>
      Result.success(secure[key]);

  @override
  Future<Result<void>> removeSecure(String key) async {
    secure.remove(key);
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
  Future<Result<void>> clearRestrictedToken() async => Result.success(null);

  // Fail-loud fallback for ILocalStorageService members this harness never
  // exercises (keeper methods above are the only ones the flush path and
  // signOut touch).
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeAuthRepository extends Fake implements IAuthRepository {
  @override
  Future<Result<void>> logoutCurrentSession({
    required String refreshToken,
    String? fcmToken,
    String? deviceId,
  }) async => Result.success(null);

  @override
  Future<Result<void>> signOut() async => Result.success(null);

  @override
  dynamic noSuchMethod(Invocation i) => super.noSuchMethod(i);
}

class _FakeAuthApiDs extends Fake implements AuthApiDatasource {}

class _FakeFcm extends Fake implements FcmService {
  @override
  String? fcmToken = 'fake-fcm';
  int cleanupCalls = 0;
  @override
  Future<void> cleanup({required String userId}) async {
    cleanupCalls++;
  }
}

class _TestAuthController extends AuthController {
  @override
  bool get shouldInitializeAuthListener => false;

  @override
  Future<void> performFirebaseSignOut() async {}
}

AuthUser _user(String id) => AuthUser(
  id: id,
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
  email: '$id@example.com',
  username: 'user-$id',
  isEmailVerified: true,
  roles: const [UserRole.user],
  provider: AuthProvider.email,
);

typedef _Env = ({
  _TestAuthController controller,
  _FakeLocaleSync sync,
  ProviderContainer container,
  SessionBinding binding,
});

_Env _harness() {
  SharedPreferences.setMockInitialValues({});
  final sync = _FakeLocaleSync();
  final storage = _FakeStorage();
  final repo = _FakeAuthRepository();
  final fcm = _FakeFcm();
  final controller = _TestAuthController();
  final container = ProviderContainer(
    overrides: [
      localStorageServiceProvider.overrideWithValue(storage),
      auth_data.authRepositoryProvider.overrideWithValue(repo),
      auth_data.authApiDatasourceProvider.overrideWithValue(_FakeAuthApiDs()),
      loggerServiceProvider.overrideWithValue(_NoopLogger()),
      coreAnalyticsRepositoryProvider.overrideWithValue(_NoopAnalytics()),
      userSyncServiceProvider.overrideWithValue(sync),
      fcmServiceProvider.overrideWithValue(fcm as dynamic),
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

Future<void> _savePending(ProviderContainer c, String userId, String code) =>
    c.read(localePendingStoreProvider).savePending(userId, code);

Future<String?> _pending(ProviderContainer c, String userId) =>
    c.read(localePendingStoreProvider).readPending(userId);

/// Waits until [condition] holds, pumping real microtasks. Fails loudly
/// instead of hanging forever so a broken flush surfaces as a test failure.
Future<void> _waitFor(bool Function() condition, String what) async {
  for (var i = 0; i < 1000 && !condition(); i++) {
    await Future<void>.delayed(Duration.zero);
  }
  assert(condition(), 'timed out waiting for $what');
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('Stage 3B explicit locale CAS flush', () {
    test('PATCH carries the version read from GET baseline', () async {
      final env = _harness();
      env.sync.baseline = (
        userId: 'u-A',
        serverLang: null,
        serverVersion: 3,
      );
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.flushPendingLocale(binding: env.binding);

      expect(env.sync.baselineCalls, 1);
      expect(env.sync.patchCalls, [(lang: 'en', version: 3)]);
      expect(await _pending(env.container, 'u-A'), isNull,
          reason: 'matching success clears the pending entry');
      expect(
        env.container.read(localizationControllerProvider).languageCode,
        'en',
        reason: 'active locale applies only after a confirmed PATCH',
      );
    });

    test('success clears only the matching pending value', () async {
      final env = _harness();
      await _savePending(env.container, 'u-A', 'id');

      await env.controller.flushPendingLocale(binding: env.binding);

      expect(env.sync.patchCalls.single.lang, 'id');
      expect(await _pending(env.container, 'u-A'), isNull);
    });

    test('newer pending survives an older in-flight response', () async {
      final env = _harness();
      env.sync.patchGates['en'] = Completer<void>();
      await _savePending(env.container, 'u-A', 'en');

      final flush = env.controller.flushPendingLocale(binding: env.binding);
      // Wait until the first PATCH is actually dispatched, so the newer
      // change below is guaranteed to land mid-flight.
      await _waitFor(
        () => env.sync.patchCalls.isNotEmpty,
        'first PATCH dispatch',
      );
      // Newer explicit change lands while the first PATCH is in flight.
      await _savePending(env.container, 'u-A', 'id');
      env.sync.patchGates['en']!.complete();
      await flush;

      expect(env.sync.patchCalls, hasLength(1));
      expect(env.sync.patchCalls.single.lang, 'en');
      expect(await _pending(env.container, 'u-A'), 'id',
          reason: 'stale success must not delete the newer intent');
    });

    test('same-code re-pend during PATCH survives by identity', () async {
      final env = _harness();
      env.sync.patchGates['en'] = Completer<void>();
      await _savePending(env.container, 'u-A', 'en');

      final flush = env.controller.flushPendingLocale(binding: env.binding);
      await _waitFor(
        () => env.sync.patchCalls.isNotEmpty,
        'PATCH dispatch',
      );

      // Same language code, new intent identity.
      await _savePending(env.container, 'u-A', 'en');
      env.sync.patchGates['en']!.complete();
      await flush;

      expect(env.sync.patchCalls, hasLength(1));
      expect(await _pending(env.container, 'u-A'), 'en',
          reason: 'same code with a new identity must survive');
      expect(
        env.container.read(localizationControllerProvider).languageCode,
        'id',
        reason: 'old response must not apply after the intent changed',
      );

      // The new intent is processed by the next flush.
      env.sync.patchGates.remove('en');
      await env.controller.flushPendingLocale(binding: env.binding);
      expect(await _pending(env.container, 'u-A'), isNull);
      expect(
        env.container.read(localizationControllerProvider).languageCode,
        'en',
      );
    });

    test('second same-binding invocation joins the in-flight flush', () async {
      final env = _harness();
      env.sync.baselineGate = Completer<void>();
      await _savePending(env.container, 'u-A', 'en');

      final first = env.controller.flushPendingLocale(binding: env.binding);
      await _waitFor(
        () => env.sync.baselineCalls == 1,
        'baseline dispatch',
      );
      final second = env.controller.flushPendingLocale(binding: env.binding);
      env.sync.baselineGate!.complete();
      await Future.wait([first, second]);

      expect(env.sync.baselineCalls, 1);
      expect(env.sync.patchCalls, hasLength(1));
      expect(await _pending(env.container, 'u-A'), isNull);
    });

    test('timeout keeps the pending entry and sends once', () async {
      final env = _harness();
      env.sync.patchThrow = TimeoutException(message: 't/o');
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.flushPendingLocale(binding: env.binding);

      expect(env.sync.patchCalls, hasLength(1));
      expect(await _pending(env.container, 'u-A'), 'en',
          reason: 'ambiguous outcome must never claim success');
      expect(env.controller.state, isA<AuthStateAuthenticated>(),
          reason: 'locale failure must not affect authentication');
    });

    test('GET failure keeps the pending entry without PATCH', () async {
      final env = _harness();
      env.sync.baselineResult = Result.error('down', code: 'NETWORK_ERROR');
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.flushPendingLocale(binding: env.binding);

      expect(env.sync.patchCalls, isEmpty);
      expect(await _pending(env.container, 'u-A'), 'en');
    });

    test('409 keeps the pending entry and never retries stale', () async {
      final env = _harness();
      env.sync.patchResults['en'] = Result.error(
        'conflict',
        code: 'LOCALE_CONFLICT',
        statusCode: 409,
        details: {'preferred_lang': 'id', 'locale_version': 4},
      );
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.flushPendingLocale(binding: env.binding);

      expect(env.sync.patchCalls, hasLength(1),
          reason: 'exactly one attempt: no retry on stale version');
      expect(await _pending(env.container, 'u-A'), 'en');
    });

    test('PATCH response for another account never clears or applies',
        () async {
      final env = _harness();
      env.sync.patchResults['en'] = Result.success((
        userId: 'u-X',
        lang: 'en',
        version: 4,
      ));
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.flushPendingLocale(binding: env.binding);

      expect(await _pending(env.container, 'u-A'), 'en');
      expect(
        env.container.read(localizationControllerProvider).languageCode,
        'id',
      );
    });

    test('PATCH response with wrong language never clears or applies',
        () async {
      final env = _harness();
      env.sync.patchResults['en'] = Result.success((
        userId: 'u-A',
        lang: 'id',
        version: 4,
      ));
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.flushPendingLocale(binding: env.binding);

      expect(await _pending(env.container, 'u-A'), 'en');
      expect(
        env.container.read(localizationControllerProvider).languageCode,
        'id',
      );
    });

    test('PATCH response with an impossible version never clears', () async {
      final env = _harness();
      env.sync.baseline = (
        userId: 'u-A',
        serverLang: 'id',
        serverVersion: 6,
      );
      env.sync.patchResults['en'] = Result.success((
        userId: 'u-A',
        lang: 'en',
        version: 2,
      ));
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.flushPendingLocale(binding: env.binding);

      expect(await _pending(env.container, 'u-A'), 'en');
      expect(
        env.container.read(localizationControllerProvider).languageCode,
        'id',
      );
    });

    test('logout keeps the pending entry and sends nothing', () async {
      final env = _harness();
      await _savePending(env.container, 'u-A', 'en');

      final signedOut = await env.controller.signOut();
      expect(signedOut, isTrue);

      await env.controller.flushPendingLocale(binding: env.binding);

      expect(env.sync.baselineCalls, 0);
      expect(env.sync.patchCalls, isEmpty);
      expect(await _pending(env.container, 'u-A'), 'en',
          reason: 'logout must never delete an unconfirmed intent');
    });

    test('in-flight PATCH racing logout keeps the pending entry', () async {
      final env = _harness();
      env.sync.patchGates['en'] = Completer<void>();
      await _savePending(env.container, 'u-A', 'en');

      final flush = env.controller.flushPendingLocale(binding: env.binding);
      await env.controller.signOut();
      env.sync.patchGates['en']!.complete();
      await flush;

      expect(await _pending(env.container, 'u-A'), 'en',
          reason: 'response landing after logout must be dropped');
    });

    test('user B can neither send nor clear user A pending', () async {
      final env = _harness();
      env.controller.state = AuthState.authenticated(
        _user('u-B'),
        emailVerified: true,
      );
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.flushPendingLocale(binding: env.binding);

      expect(env.sync.baselineCalls, 0);
      expect(env.sync.patchCalls, isEmpty);
      expect(await _pending(env.container, 'u-A'), 'en');
      expect(await _pending(env.container, 'u-B'), isNull);
    });

    test('account switch mid-flight drops the response', () async {
      final env = _harness();
      env.sync.baselineGate = Completer<void>();
      await _savePending(env.container, 'u-A', 'en');

      final flush = env.controller.flushPendingLocale(binding: env.binding);
      await _waitFor(() => env.sync.baselineCalls == 1, 'A baseline');
      env.controller.state = AuthState.authenticated(
        _user('u-B'),
        emailVerified: true,
      );
      final bTicket = env.controller.beginTransition();
      expect(
        env.controller.commitTransition(bTicket, userId: 'u-B'),
        isTrue,
      );
      env.sync.baselineGate!.complete();
      await flush;

      expect(env.sync.patchCalls, isEmpty,
          reason: 'no PATCH may be sent for a superseded account');
      expect(await _pending(env.container, 'u-A'), 'en');
    });

    test('same-user re-login generation cannot finish an older flush', () async {
      final env = _harness();
      env.sync.baselineGate = Completer<void>();
      await _savePending(env.container, 'u-A', 'en');

      final oldFlush = env.controller.flushPendingLocale(binding: env.binding);
      await _waitFor(() => env.sync.baselineCalls == 1, 'old baseline');

      // Same user, new session generation.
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
      await oldFlush;

      expect(env.sync.patchCalls, isEmpty,
          reason: 'old generation must not PATCH for the new session');
      expect(await _pending(env.container, 'u-A'), 'en');

      // The new generation can complete the same pending intent.
      await env.controller.flushPendingLocale(binding: newBinding);
      expect(env.sync.patchCalls, hasLength(1));
      expect(await _pending(env.container, 'u-A'), isNull);
    });

    test('invalid locale is never sent', () async {
      final spy = _SpyDatasource();
      final real = UserSyncService(
        firebaseAuth: _FakeFirebaseAuth(null),
        datasource: spy,
      );
      final result = await real.updatePreferredLocale(
        languageCode: 'xx',
        expectedVersion: 0,
      );
      expect(result.isError, isTrue);
      expect(result.errorCode, 'INVALID_LOCALE');
      expect(spy.patchCalls, isEmpty);
    });

    test('version 1 baseline is accepted and sent', () async {
      final env = _harness();
      env.sync.baseline = (
        userId: 'u-A',
        serverLang: 'en',
        serverVersion: 1,
      );
      await _savePending(env.container, 'u-A', 'id');

      await env.controller.flushPendingLocale(binding: env.binding);

      expect(env.sync.patchCalls, [
        (lang: 'id', version: 1),
      ]);
      expect(await _pending(env.container, 'u-A'), isNull);
    });

    test('null baseline version aborts: no PATCH, pending kept', () async {
      final env = _harness();
      env.sync.baseline = (
        userId: 'u-A',
        serverLang: 'en',
        serverVersion: null,
      );
      await _savePending(env.container, 'u-A', 'id');

      await env.controller.flushPendingLocale(binding: env.binding);

      expect(env.sync.patchCalls, isEmpty,
          reason: 'untrusted baseline must never reach PATCH');
      expect(await _pending(env.container, 'u-A'), 'id',
          reason: 'pending survives an aborted flush');
      expect(
        env.container.read(localizationControllerProvider).languageCode,
        'id',
        reason: 'active locale is left untouched',
      );
    });

    test('empty userId is a no-op that touches nothing', () async {
      final env = _harness();
      await _savePending(env.container, 'u-A', 'en');

      await env.controller.flushPendingLocale(
        binding: const SessionBinding(userId: '', generation: 0),
      );

      expect(env.sync.baselineCalls, 0);
      expect(env.sync.patchCalls, isEmpty);
      expect(await _pending(env.container, 'u-A'), 'en');
    });
  });
}
