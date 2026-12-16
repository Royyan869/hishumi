// SECURITY post-sign-out navigation verification — MINIMUM GAP COVERAGE.
//
// Audit finding: no existing test invokes AuthController.deactivateAccount
// or AuthController.deleteAccount (all repo references are Fake stubs), so
// the controller→signOut link was unproven. The redirect mechanism itself
// (unauthenticated → /welcome) is proven in
// auth_logout_and_profile_completion_redirect_test.dart, but only for the
// exact '/settings' location — not the security subtree paths. The UI call
// + requires-recent-login → navigateToSignIn branch is proven in
// security_account_management_separation_test.dart with a scripted
// controller (no real signOut).
//
// This file proves ONLY the missing links, against the REAL AuthController:
//   1. deactivate success → internal signOut (terminal: unauthenticated).
//   2. delete success → internal signOut (terminal: unauthenticated).
//   3. delete 'requires-recent-login' → error surfaced AND session intact
//      (no signOut — the anti-false-success proof; the UI branch that
//      routes this to sign-in is covered by the separation test).
//   4. Pure redirect: unauthenticated at /settings/security,
//      /settings/security/account, /settings/security/sessions → /welcome;
//      authenticated at the new account route → no redirect.
//
// Together with the two suites above, all three Owner flows are covered
// end-to-end at the seams the codebase itself uses for such proofs
// (controller terminal state + pure redirect function, per PASS 2C).

import 'package:firebase_auth/firebase_auth.dart' hide AuthProvider;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/domains/system/notification/data/notification_providers.dart'
    show fcmServiceProvider;
import 'package:hishumi/domains/system/notification/services/fcm_service.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/auth_failure.dart';

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

AuthUser _authUser() => AuthUser(
  id: 'backend-1',
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
  email: 'user@example.com',
  username: 'user-one',
  isEmailVerified: true,
  accountStatus: AccountStatus.active,
  roles: const [UserRole.user],
  provider: AuthProvider.email,
);

/// Scripted repository: replays deactivate/delete outcomes, records the
/// internal signOut call the controller must make on success.
class _SignOutRepo extends Fake implements IAuthRepository {
  _SignOutRepo({this.deactivateError, this.deleteError});

  final String? deactivateError;
  final String? deleteError;
  int signOutCalls = 0;

  @override
  Future<Result<void>> deactivateAccount({
    required String userId,
    required String reason,
  }) async => deactivateError == null
      ? Result.success(null)
      : Result.error(deactivateError!);

  @override
  Future<Result<void>> deleteAccount() async =>
      deleteError == null ? Result.success(null) : Result.error(deleteError!);

  @override
  Future<Result<void>> signOut() async {
    signOutCalls++;
    return Result.success(null);
  }

  @override
  Future<Result<void>> logoutCurrentSession({
    required String refreshToken,
    String? fcmToken,
    String? deviceId,
  }) async => Result.success(null);
}

class _RealController extends AuthController {
  /// Subclass-scoped state seeding (protected member access).
  void seed(AuthState initial) => state = initial;
  @override
  bool get shouldInitializeAuthListener => false;
  @override
  User? get activeFirebaseUser => null;
  @override
  Future<void> performFirebaseSignOut() async {}
}

class _FakeFcm extends Fake implements FcmService {
  @override
  String? get fcmToken => null;
  @override
  Future<void> cleanup({required String userId}) async {}
}

class _FakeWs extends Fake implements WebSocketService {
  @override
  Future<void> disconnect() async {}
}

/// Storage with real signOut-path returns: no refresh token (backend logout
/// skipped, local logout continues), credential clear succeeds.
class _SignOutStorage extends Fake implements ILocalStorageService {
  @override
  Future<Result<String?>> readHiShumiAccessToken() async =>
      Result.success(null);
  @override
  Future<Result<String?>> readHiShumiRefreshToken() async =>
      Result.success(null);
  @override
  Future<Result<String?>> getString(String key) async => Result.success(null);
  @override
  Future<Result<void>> clearHiShumiCredential() async => Result.success(null);
  @override
  Future<Result<String?>> getRestrictedToken() async => Result.success(null);
  @override
  Future<Result<void>> clearRestrictedToken() async => Result.success(null);
}

class _NoopLogger implements ILoggerService {
  const _NoopLogger();
  Result<void> _ok() => Result.success(null);
  @override
  Future<Result<void>> info(String m, {Map<String, dynamic>? extra}) async =>
      _ok();
  @override
  Future<Result<void>> warning(String m, {Map<String, dynamic>? extra}) async =>
      _ok();
  @override
  Future<Result<void>> error(
    String m, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => _ok();
  @override
  Future<Result<void>> debug(String m, {Map<String, dynamic>? extra}) async =>
      _ok();
  @override
  Future<void> log(String m, {LogLevel level = LogLevel.debug}) async {}
  @override
  Future<Result<void>> fatal(
    String m, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => _ok();
  @override
  Future<Result<List<LogEntry>>> getLogs({
    LogLevel? minLevel,
    DateTime? startDate,
    DateTime? endDate,
    int? limit,
  }) async => Result.success(const <LogEntry>[]);
  @override
  Future<Result<void>> clearLogs() async => _ok();
  @override
  Future<Result<void>> setLogLevel(LogLevel level) async => _ok();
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
    String userId,
    bool isEmailVerified,
  ) async {}
  @override
  Future<void> debugGetCurrentUserFailed(
    String userId,
    String? errorMessage,
  ) async {}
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

class _NoopAnalytics extends Fake implements IAnalyticsRepository {
  @override
  Future<Result<void>> logEvent(
    String e, {
    Map<String, dynamic>? parameters,
    String? userId,
  }) async => Result.success(null);
  @override
  Future<Result<void>> logScreenView({
    required String screenName,
    String? screenClass,
  }) async => Result.success(null);
}

// ---------------------------------------------------------------------------
// Harness — REAL AuthController, scripted seams only.
// ---------------------------------------------------------------------------

({_RealController controller, _SignOutRepo repo}) _buildReal(
  _SignOutRepo repo,
) {
  final controller = _RealController();
  final container = ProviderContainer(
    overrides: [
      authControllerProvider.overrideWith(() => controller),
      authRepositoryProvider.overrideWithValue(repo),
      loggerServiceProvider.overrideWithValue(const _NoopLogger()),
      coreAnalyticsRepositoryProvider.overrideWithValue(_NoopAnalytics()),
      localStorageServiceProvider.overrideWithValue(_SignOutStorage()),
      fcmServiceProvider.overrideWithValue(_FakeFcm()),
      webSocketServiceProvider.overrideWithValue(_FakeWs()),
    ],
  );
  addTearDown(container.dispose);
  container.read(authControllerProvider.notifier);
  controller.seed(AuthState.authenticated(_authUser(), emailVerified: true));
  return (controller: controller, repo: repo);
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('Deactivate success → internal signOut (flow 1)', () {
    test('returns true and lands unauthenticated', () async {
      final env = _buildReal(_SignOutRepo());

      final result = await env.controller.deactivateAccount(
        userId: 'backend-1',
        reason: 'privacy_concern',
      );

      expect(result, isTrue);
      expect(
        env.repo.signOutCalls,
        1,
        reason: 'deactivate success must drive the internal signOut',
      );
      expect(
        env.controller.state,
        isA<AuthStateUnauthenticated>(),
        reason: 'terminal state feeds the router redirect to /welcome',
      );
    });
  });

  group('Deactivate failure → no signOut, no false success', () {
    test('returns false and never signs out', () async {
      final env = _buildReal(_SignOutRepo(deactivateError: 'boom'));

      final result = await env.controller.deactivateAccount(
        userId: 'backend-1',
        reason: 'privacy_concern',
      );

      expect(result, isFalse);
      expect(
        env.repo.signOutCalls,
        0,
        reason: 'a failed deactivate must never sign out',
      );
    });
  });

  group('Delete success → internal signOut (flow 2)', () {
    test('returns null and lands unauthenticated', () async {
      final env = _buildReal(_SignOutRepo());

      final error = await env.controller.deleteAccount();

      expect(error, isNull);
      expect(
        env.repo.signOutCalls,
        1,
        reason: 'delete success must drive the internal signOut',
      );
      expect(
        env.controller.state,
        isA<AuthStateUnauthenticated>(),
        reason: 'terminal state feeds the router redirect to /welcome',
      );
    });
  });

  group('Delete requires-recent-login → no signOut (flow 3)', () {
    test('surfaces the code and keeps the session authenticated', () async {
      final env = _buildReal(
        _SignOutRepo(deleteError: AuthFailure.requiresRecentLogin.name),
      );

      final error = await env.controller.deleteAccount();

      expect(error, equals(AuthFailure.requiresRecentLogin));
      expect(
        env.repo.signOutCalls,
        0,
        reason: 'a failed delete must never sign out (no false /welcome)',
      );
      expect(
        env.controller.state,
        isA<AuthStateAuthenticated>(),
        reason: 'session intact so the UI can route to sign-in for re-auth',
      );
    });
  });

  group('Redirect — security subtree after sign-out', () {
    const unauthenticated = AuthStateUnauthenticated();

    for (final location in [
      RoutePaths.security,
      RoutePaths.accountManagement,
      RoutePaths.loginSessions,
    ]) {
      test('unauthenticated at $location → /welcome', () {
        expect(
          handleAuthRedirectForTest(
            unauthenticated,
            AppAuthStatus.unauthenticated,
            location,
          ),
          equals('/welcome'),
        );
      });
    }

    test('authenticated at the account route → no redirect', () {
      expect(
        handleAuthRedirectForTest(
          unauthenticated,
          AppAuthStatus.authenticated,
          RoutePaths.accountManagement,
        ),
        isNull,
      );
    });
  });
}
