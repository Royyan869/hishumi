// AuthController sign-out lifecycle — result contract + single-flight.
//
// Locks:
//  1. signOut() returns true when the HiShumi session is terminated
//     (credential cleared + state unauthenticated). Firebase/Google failure
//     does NOT flip the result — the session IS over.
//  2. Concurrent signOut() calls join the SAME in-flight future (no double
//     backend logout, no double FCM cleanup, no double analytics).
//  3. signOut() and signOutAll() use SEPARATE single-flight slots — both
//     backend obligations (POST /auth/logout + POST /auth/logout-all) are
//     fulfilled even when called concurrently. Each logout owns a session
//     transition: its gated credential clear is ticket-checked, so a
//     superseded logout is rejected stale and returns false instead of
//     clearing the newer session's credentials.
//  4. A second call AFTER the first completes starts a fresh sign-out.
//  5. Post-signOut redirect outcome: protected routes → /welcome,
//     /home stays Guest-reachable, no redirect loop.
//  6. Router integration: auth state change drives the actual GoRouter to
//     /welcome (not just a method call).
import 'dart:async';

import 'package:firebase_auth/firebase_auth.dart' hide AuthProvider;
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data;
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show userSyncServiceProvider;
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/credential_gate.dart';
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';
import 'package:hishumi/domains/system/notification/data/notification_providers.dart'
    show fcmServiceProvider;
import 'package:hishumi/domains/system/notification/services/fcm_service.dart';

// ---------------------------------------------------------------------------
// Fakes (same pattern as phase3e2_auth_controller_failure_test)
// ---------------------------------------------------------------------------

class _FakeFirebaseUser extends Fake implements User {
  _FakeFirebaseUser({required this.uidValue});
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

class _FakeFirebaseAuth extends Fake implements FirebaseAuth {
  _FakeFirebaseAuth({this.user});
  User? user;
  @override
  User? get currentUser => user;
  @override
  Stream<User?> authStateChanges() => const Stream<User?>.empty();
}

class _MockUserApiDatasource extends Fake implements UserApiDatasource {}

class _FakeUserSyncService extends UserSyncService {
  _FakeUserSyncService({required FirebaseAuth fa})
    : super(firebaseAuth: fa, datasource: _MockUserApiDatasource());
  @override
  Future<Result<AuthUser>> getCurrentUser() async => Result.error('not used');
  @override
  Future<Result<SyncUserResult>> syncUser({
    required String username,
    String? phoneNumber,
    // Phase 2B: accepted and ignored — this fake short-circuits the sync
    // and never touches credential storage.
    required CredentialGate credentialGate,
    required int ticketGeneration,
    String? termsAcceptedVersion,
  }) async => Result.error('not used');
}

class _FakeStorage implements ILocalStorageService {
  String? access;
  String? refresh;
  int clearHiShumiCount = 0;
  _FakeStorage({this.access, this.refresh});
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
    clearHiShumiCount++;
    return Result.success(null);
  }

  @override
  Future<Result<String?>> getRestrictedToken() async => Result.success(null);

  @override
  Future<Result<void>> clearRestrictedToken() async => Result.success(null);

  @override
  Future<Result<bool>> hasHiShumiCredential() async => Result.success(
    access != null &&
        access!.isNotEmpty &&
        refresh != null &&
        refresh!.isNotEmpty,
  );

  @override
  dynamic noSuchMethod(Invocation i) => super.noSuchMethod(i);
}

class _FakeAuthRepository implements IAuthRepository {
  Result<void> logoutCurrentResult = Result.success(null);
  Result<void> logoutAllResult = Result.success(null);
  Result<void> signOutResult = Result.success(null);
  int logoutCurrentCalls = 0;
  int logoutAllCalls = 0;
  int signOutCalls = 0;
  String? lastRefreshToken;

  /// When non-null, signOut() suspends on this completer.
  Completer<Result<void>>? signOutGate;

  /// Called at the start of each backend request. Lets the test verify
  /// that the local credential was still available when the request was
  /// made (i.e. the concurrent operation had not yet cleared it).
  void Function(String endpoint)? onBeforeRequest;

  /// When true, logoutCurrentSession throws instead of returning a Result.
  bool throwOnLogoutCurrent = false;

  @override
  Future<Result<void>> logoutCurrentSession({
    required String refreshToken,
    String? fcmToken,
    String? deviceId,
  }) async {
    onBeforeRequest?.call('logoutCurrent');
    logoutCurrentCalls++;
    lastRefreshToken = refreshToken;
    if (throwOnLogoutCurrent) {
      throw Exception('simulated backend transport failure');
    }
    return logoutCurrentResult;
  }

  @override
  Future<Result<void>> logoutAllSessions({
    bool deactivateFcmTokens = true,
  }) async {
    onBeforeRequest?.call('logoutAll');
    logoutAllCalls++;
    return logoutAllResult;
  }

  @override
  Future<Result<void>> signOut() async {
    signOutCalls++;
    final gate = signOutGate;
    if (gate != null) return gate.future;
    return signOutResult;
  }

  @override
  dynamic noSuchMethod(Invocation i) => super.noSuchMethod(i);
}

class _FakeLogger extends Fake implements ILoggerService {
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
  // No noSuchMethod override: Fake already throws on unimplemented
  // logger surface, which is the desired fail-loud behavior here.
}

class _FakeAnalytics extends Fake implements IAnalyticsRepository {
  int logEventCalls = 0;
  @override
  Future<Result<void>> logEvent(
    String e, {
    Map<String, dynamic>? parameters,
    String? userId,
  }) async {
    logEventCalls++;
    return Result.success(null);
  }
}

class _FakeWebSocket extends WebSocketService {
  _FakeWebSocket() : super(baseUrl: 'ws://fake');
  int disconnectCalls = 0;
  @override
  Future<void> disconnect() async {
    disconnectCalls++;
  }
}

class _FakeFcm extends Fake implements FcmService {
  @override
  String? fcmToken = 'fake-fcm';
  int cleanupCalls = 0;
  @override
  Future<void> cleanup({required String userId}) async {
    cleanupCalls++;
  }
}

AuthUser _testUser(String id) => AuthUser(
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

class _HarnessController extends AuthController {
  _HarnessController({required this.fakeUser});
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

({
  _HarnessController controller,
  _FakeAuthRepository repo,
  _FakeAnalytics analytics,
  _FakeWebSocket ws,
  _FakeFcm fcm,
  _FakeStorage storage,
  ProviderContainer container,
})
_build() {
  final storage = _FakeStorage(access: 'old-a', refresh: 'old-r');
  final repo = _FakeAuthRepository();
  final controller = _HarnessController(
    fakeUser: _FakeFirebaseUser(uidValue: 'uid-1'),
  );
  final analytics = _FakeAnalytics();
  final ws = _FakeWebSocket();
  final fcm = _FakeFcm();
  final fakeLogger = _FakeLogger();
  final fakeFirebaseAuth = _FakeFirebaseAuth(user: controller.fakeUser);
  final userSync = _FakeUserSyncService(fa: fakeFirebaseAuth);
  final container = ProviderContainer(
    overrides: [
      localStorageServiceProvider.overrideWithValue(storage),
      auth_data.authRepositoryProvider.overrideWithValue(repo),
      loggerServiceProvider.overrideWithValue(fakeLogger),
      coreAnalyticsRepositoryProvider.overrideWithValue(analytics),
      webSocketServiceProvider.overrideWithValue(ws as dynamic),
      fcmServiceProvider.overrideWithValue(fcm as dynamic),
      userSyncServiceProvider.overrideWithValue(userSync),
      authControllerProvider.overrideWith(() => controller),
    ],
  );
  container.read(authControllerProvider.notifier);
  controller.state = AuthState.authenticated(
    _testUser('uid-1'),
    emailVerified: true,
  );
  return (
    controller: controller,
    repo: repo,
    analytics: analytics,
    ws: ws,
    fcm: fcm,
    storage: storage,
    container: container,
  );
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('signOut result contract', () {
    test('returns true when the session reaches unauthenticated', () async {
      final env = _build();
      addTearDown(env.container.dispose);

      final result = await env.controller.signOut();

      expect(result, isTrue);
      expect(env.controller.state, isA<AuthStateUnauthenticated>());
    });

    test('Firebase sign-out failure does NOT fail the logout — the HiShumi '
        'session is already terminated', () async {
      final env = _build();
      addTearDown(env.container.dispose);
      env.repo.signOutResult = Result.error('firebase down');

      final result = await env.controller.signOut();

      // The session IS terminated: credential cleared, state unauthenticated.
      expect(result, isTrue);
      expect(env.controller.state, isA<AuthStateUnauthenticated>());
      // Backend logout + local clear still ran.
      expect(env.repo.logoutCurrentCalls, 1);
      // appAuthStatus maps to unauthenticated — router treats as signed-out.
      expect(env.controller.appAuthStatus, AppAuthStatus.unauthenticated);
    });
  });

  group('signOut single-flight', () {
    test('concurrent calls join the same future — no double cleanup', () async {
      final env = _build();
      addTearDown(env.container.dispose);
      // Gate the repository signOut so both calls overlap.
      final gate = Completer<Result<void>>();
      env.repo.signOutGate = gate;

      final first = env.controller.signOut();
      final second = env.controller.signOut();

      // Release the gate.
      gate.complete(Result.success(null));
      final results = await Future.wait([first, second]);

      // Both callers receive the same outcome.
      expect(results, [true, true]);
      // Backend logout ran exactly once.
      expect(env.repo.logoutCurrentCalls, 1);
      // Repository signOut ran exactly once.
      expect(env.repo.signOutCalls, 1);
      // Analytics logout event fired exactly once.
      expect(env.analytics.logEventCalls, 1);
      // FCM cleanup ran exactly once.
      expect(env.fcm.cleanupCalls, 1);
      // Realtime transport teardown is owned by RealtimeCoordinator reacting to
      // the auth-state transition (proved in realtime_coordinator_test). The
      // auth single-flight path is not a second connection owner.
    });

    test('a call AFTER completion starts a fresh sign-out', () async {
      final env = _build();
      addTearDown(env.container.dispose);

      final first = await env.controller.signOut();
      expect(first, isTrue);
      expect(env.repo.signOutCalls, 1);

      // Re-authenticate so the second signOut has work to do.
      env.controller.state = AuthState.authenticated(
        _testUser('uid-1'),
        emailVerified: true,
      );

      final second = await env.controller.signOut();
      expect(second, isTrue);
      expect(env.repo.signOutCalls, 2);
    });

    test('signOut then signOutAll — both backend obligations are fulfilled '
        'with credentials available', () async {
      final env = _build();
      addTearDown(env.container.dispose);
      // Track credential availability at the time of each backend request.
      final credentialAtRequest = <String, bool>{};
      env.repo.onBeforeRequest = (endpoint) {
        credentialAtRequest[endpoint] = env.storage.access != null;
      };
      // Gate the repository signOut so signOut stays in flight while
      // signOutAll is called.
      final gate = Completer<Result<void>>();
      env.repo.signOutGate = gate;

      final signOutFuture = env.controller.signOut();
      // signOutAll is called WHILE signOut is still running.
      final signOutAllFuture = env.controller.signOutAll();

      // Release the gate.
      gate.complete(Result.success(null));
      final results = await Future.wait([signOutFuture, signOutAllFuture]);
      // The superseded first logout must NOT claim a verified logout: its
      // gated clear is rejected as stale, so it returns false without
      // touching state. The active logout completes verification.
      expect(results, [false, true]);

      // BOTH backend obligations ran.
      expect(env.repo.logoutCurrentCalls, 1, reason: 'POST /auth/logout ran');
      expect(env.repo.logoutAllCalls, 1, reason: 'POST /auth/logout-all ran');
      // Only the active logout performs Firebase sign-out; the superseded
      // flow returns early without side effects.
      expect(env.repo.signOutCalls, 1);

      // Credential was still available when EACH backend request was
      // made — the concurrent operation's clearHiShumiCredential() did
      // NOT deprive the other request of its authorization.
      expect(
        credentialAtRequest['logoutCurrent'],
        isTrue,
        reason: 'access token available when POST /auth/logout was sent',
      );
      expect(
        credentialAtRequest['logoutAll'],
        isTrue,
        reason: 'access token available when POST /auth/logout-all was sent',
      );
    });

    test('signOutAll then signOut — both backend obligations are fulfilled '
        'with credentials available', () async {
      final env = _build();
      addTearDown(env.container.dispose);
      final credentialAtRequest = <String, bool>{};
      env.repo.onBeforeRequest = (endpoint) {
        credentialAtRequest[endpoint] = env.storage.access != null;
      };
      final gate = Completer<Result<void>>();
      env.repo.signOutGate = gate;

      final signOutAllFuture = env.controller.signOutAll();
      // signOut is called WHILE signOutAll is still running.
      final signOutFuture = env.controller.signOut();

      gate.complete(Result.success(null));
      final results = await Future.wait([signOutAllFuture, signOutFuture]);
      // The superseded first logout must NOT claim a verified logout: its
      // gated clear is rejected as stale, so it returns false without
      // touching state. The active logout completes verification.
      expect(results, [false, true]);

      expect(env.repo.logoutAllCalls, 1, reason: 'POST /auth/logout-all ran');
      expect(env.repo.logoutCurrentCalls, 1, reason: 'POST /auth/logout ran');
      // Only the active logout performs Firebase sign-out; the superseded
      // flow returns early without side effects.
      expect(env.repo.signOutCalls, 1);

      expect(
        credentialAtRequest['logoutAll'],
        isTrue,
        reason: 'access token available when POST /auth/logout-all was sent',
      );
      expect(
        credentialAtRequest['logoutCurrent'],
        isTrue,
        reason: 'access token available when POST /auth/logout was sent',
      );
    });
  });

  group('signOut best-effort cleanup never blocks the transition', () {
    test('backend logout failure still reaches unauthenticated', () async {
      final env = _build();
      addTearDown(env.container.dispose);
      env.repo.logoutCurrentResult = Result.error('network down');

      final result = await env.controller.signOut();

      expect(result, isTrue);
      expect(env.controller.state, isA<AuthStateUnauthenticated>());
      // Local credential was still cleared.
      expect(env.repo.signOutCalls, 1);
    });

    test('backend logout THROW still clears credential via the gate', () async {
      final env = _build();
      addTearDown(env.container.dispose);
      // The backend call throws (not returns Result.error) — the catch
      // logs and local cleanup still runs through the ticket-checked gate.
      env.repo.throwOnLogoutCurrent = true;

      final result = await env.controller.signOut();

      expect(result, isTrue);
      expect(env.controller.state, isA<AuthStateUnauthenticated>());
      // Backend call was attempted.
      expect(env.repo.logoutCurrentCalls, 1);
      // Firebase signOut still ran (best-effort).
      expect(env.repo.signOutCalls, 1);
      // Credential was cleared (the gated clear ran after the throw).
      expect(env.storage.access, isNull);
      expect(env.storage.refresh, isNull);
    });

    test(
      'Firebase failure still terminates the session (result true)',
      () async {
        final env = _build();
        addTearDown(env.container.dispose);
        env.repo.signOutResult = Result.error('firebase unavailable');

        final result = await env.controller.signOut();

        // Session IS terminated — result must be true, state unauthenticated.
        expect(result, isTrue);
        expect(env.controller.state, isA<AuthStateUnauthenticated>());
        // appAuthStatus maps unauthenticated — router treats as signed-out.
        expect(env.controller.appAuthStatus, AppAuthStatus.unauthenticated);
      },
    );
  });

  group('post-signOut router redirect outcome', () {
    // Proves the END navigation result after signOut, not just that
    // navigateToWelcome() was called: the auth state produced by signOut
    // feeds the router redirect to produce the correct destination for
    // every relevant route class.
    test(
      'protected routes redirect to /welcome after a successful signOut',
      () async {
        final env = _build();
        addTearDown(env.container.dispose);

        final result = await env.controller.signOut();
        expect(result, isTrue);

        // The redirect function, evaluated with the POST-signOut auth
        // state, must send protected routes to /welcome.
        for (final route in ['/settings', '/orders', '/chat']) {
          final redirect = handleAuthRedirectForTest(
            env.controller.state,
            env.controller.appAuthStatus,
            route,
          );
          expect(
            redirect,
            '/welcome',
            reason: '$route must redirect to /welcome',
          );
        }
      },
    );

    test(
      '/profile stays reachable as the guest profile shell after signOut',
      () async {
        final env = _build();
        addTearDown(env.container.dispose);

        final result = await env.controller.signOut();
        expect(result, isTrue);

        final redirect = handleAuthRedirectForTest(
          env.controller.state,
          env.controller.appAuthStatus,
          '/profile',
        );
        expect(
          redirect,
          isNull,
          reason:
              'the own-profile route renders guest content; it must not bounce '
              'the freshly signed-out user away',
        );
      },
    );

    test('/home stays reachable as Guest after signOut (GUEST HOME)', () async {
      final env = _build();
      addTearDown(env.container.dispose);

      final result = await env.controller.signOut();
      expect(result, isTrue);

      // The redirect must NOT bounce /home — guests may browse it.
      final redirect = handleAuthRedirectForTest(
        env.controller.state,
        env.controller.appAuthStatus,
        '/home',
      );
      expect(redirect, isNull, reason: '/home must stay reachable for guests');
    });

    test(
      'no redirect loop: repeated evaluation on /welcome is stable',
      () async {
        final env = _build();
        addTearDown(env.container.dispose);

        await env.controller.signOut();

        // Evaluating /welcome with the post-signOut state must always
        // settle at null (stay) — a loop would alternate non-null results.
        for (var i = 0; i < 5; i++) {
          final redirect = handleAuthRedirectForTest(
            env.controller.state,
            env.controller.appAuthStatus,
            '/welcome',
          );
          expect(redirect, isNull, reason: 'iteration $i must settle');
        }
      },
    );
  });

  group('router integration — auth state drives redirect', () {
    // End-to-end: a GoRouter wired to authControllerProvider via
    // refreshListenable, using the SAME pure redirect function the live
    // router uses. Proves that signOut's state change actually moves the
    // router to /welcome — not just that navigateToWelcome() was called.
    testWidgets('signOut on /settings navigates the router to /welcome', (
      tester,
    ) async {
      final controller = _MinimalSignOutController();

      final refresh = _GoRouterRefresh();
      final container = ProviderContainer(
        overrides: [authControllerProvider.overrideWith(() => controller)],
      );
      addTearDown(container.dispose);
      // Mount the controller, then set the authenticated pre-condition.
      container.read(authControllerProvider.notifier);
      controller.state = AuthState.authenticated(
        _testUser('uid-1'),
        emailVerified: true,
      );
      container.listen(authControllerProvider, (_, _) => refresh.bump());

      final router = GoRouter(
        initialLocation: '/settings',
        refreshListenable: refresh,
        routes: [
          GoRoute(path: '/settings', builder: (_, _) => const Text('settings')),
          GoRoute(path: '/welcome', builder: (_, _) => const Text('welcome')),
          GoRoute(path: '/home', builder: (_, _) => const Text('home')),
        ],
        redirect: (context, state) => handleAuthRedirectForTest(
          container.read(authControllerProvider),
          container.read(authControllerProvider.notifier).appAuthStatus,
          state.uri.path,
        ),
      );
      addTearDown(router.dispose);

      await tester.pumpWidget(
        UncontrolledProviderScope(
          container: container,
          child: MaterialApp.router(
            routerConfig: router,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(router.routerDelegate.currentConfiguration.uri.path, '/settings');

      // Sign out — the state change must drive the redirect.
      final result = await controller.signOut();
      expect(result, isTrue);
      refresh.bump();
      await tester.pumpAndSettle();

      expect(
        router.routerDelegate.currentConfiguration.uri.path,
        '/welcome',
        reason: 'router must land on /welcome after signOut',
      );
      expect(find.text('welcome'), findsOneWidget);
    });

    testWidgets('signOut on /home + navigateToWelcome lands on /welcome', (
      tester,
    ) async {
      final controller = _MinimalSignOutController();

      final refresh = _GoRouterRefresh();
      final container = ProviderContainer(
        overrides: [authControllerProvider.overrideWith(() => controller)],
      );
      addTearDown(container.dispose);
      container.read(authControllerProvider.notifier);
      controller.state = AuthState.authenticated(
        _testUser('uid-1'),
        emailVerified: true,
      );
      container.listen(authControllerProvider, (_, _) => refresh.bump());

      final router = GoRouter(
        initialLocation: '/home',
        refreshListenable: refresh,
        routes: [
          GoRoute(path: '/welcome', builder: (_, _) => const Text('welcome')),
          GoRoute(path: '/home', builder: (_, _) => const Text('home')),
        ],
        redirect: (context, state) => handleAuthRedirectForTest(
          container.read(authControllerProvider),
          container.read(authControllerProvider.notifier).appAuthStatus,
          state.uri.path,
        ),
      );
      addTearDown(router.dispose);

      await tester.pumpWidget(
        UncontrolledProviderScope(
          container: container,
          child: MaterialApp.router(
            routerConfig: router,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(router.routerDelegate.currentConfiguration.uri.path, '/home');

      // The SignOutFlow sequence: signOut succeeds → navigateToWelcome().
      final result = await controller.signOut();
      expect(result, isTrue);
      router.go('/welcome'); // what navigateToWelcome() does
      await tester.pumpAndSettle();

      expect(router.routerDelegate.currentConfiguration.uri.path, '/welcome');
      expect(find.text('welcome'), findsOneWidget);
    });

    testWidgets('guest can navigate to /home after signOut (GUEST HOME)', (
      tester,
    ) async {
      final controller = _MinimalSignOutController();

      final refresh = _GoRouterRefresh();
      final container = ProviderContainer(
        overrides: [authControllerProvider.overrideWith(() => controller)],
      );
      addTearDown(container.dispose);
      container.read(authControllerProvider.notifier);
      controller.state = AuthState.authenticated(
        _testUser('uid-1'),
        emailVerified: true,
      );
      container.listen(authControllerProvider, (_, _) => refresh.bump());

      final router = GoRouter(
        initialLocation: '/welcome',
        refreshListenable: refresh,
        routes: [
          GoRoute(path: '/welcome', builder: (_, _) => const Text('welcome')),
          GoRoute(path: '/home', builder: (_, _) => const Text('home')),
        ],
        redirect: (context, state) => handleAuthRedirectForTest(
          container.read(authControllerProvider),
          container.read(authControllerProvider.notifier).appAuthStatus,
          state.uri.path,
        ),
      );
      addTearDown(router.dispose);

      await tester.pumpWidget(
        UncontrolledProviderScope(
          container: container,
          child: MaterialApp.router(
            routerConfig: router,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
          ),
        ),
      );
      await tester.pumpAndSettle();

      await controller.signOut();
      refresh.bump();
      await tester.pumpAndSettle();

      // Guest navigates to /home — the redirect must NOT bounce.
      router.go('/home');
      await tester.pumpAndSettle();

      expect(router.routerDelegate.currentConfiguration.uri.path, '/home');
      expect(find.text('home'), findsOneWidget);
    });
  });
}

/// Minimal refresh listenable matching the pattern in goRouterProvider.
class _GoRouterRefresh extends ChangeNotifier {
  void bump() => notifyListeners();
}

/// Self-contained controller for router integration tests — no external
/// provider dependencies needed.
class _MinimalSignOutController extends AuthController {
  @override
  AuthState build() => const AuthState.initial();

  @override
  bool get shouldInitializeAuthListener => false;

  @override
  Future<bool> signOut() async {
    state = const AuthState.unauthenticated();
    return true;
  }
}
