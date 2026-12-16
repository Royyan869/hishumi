// AUTH-H1 — Google entry-point convergence (Login vs Sign-up) +
// Complete Profile outcome proof.
//
// Owner contract proven here, against the REAL AuthController and the pure
// router redirect seam:
//   G1/G2  Google from Login AND from Sign-up drive the SAME canonical flow
//          (`signUpWithGoogle` aliases `signInWithGoogle`): a new Google
//          account without a username lands on RequiresProfileCompletion →
//          the exclusive /auth/complete-profile surface.
//   G3/G4  An existing Google account with a complete profile goes straight
//          to the single Authenticated state → /home, from BOTH entries,
//          and never sees RequiresProfileCompletion.
//   G5     Complete Profile success → Authenticated → /home (one identity,
//          one session; the repository-level credential proof lives in
//          auth_session_hydration_fail_closed_test).
//   G6     Complete Profile failure → visible outcome + the session stays on
//          the completion surface (username rejection, transient backend
//          failure) or surfaces a terminal error (session mismatch) — never
//          a fake redirect to /home.
//   G7     Logout + late Firebase events never resurrect the Google session.
//   G8     Same email never yields a second profile or an auto-merge: one
//          exchange, zero linking calls, backend remains the binding
//          authority (unbound-row bind / IDENTITY_CONFLICT 409).

import 'dart:async';

import 'package:firebase_auth/firebase_auth.dart' hide AuthProvider;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data;
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/firebase_principal.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/user_profile_patch.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    as profile_data
    show userSyncServiceProvider;
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/credential_gate.dart';
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';
import 'package:hishumi/domains/system/notification/data/notification_providers.dart'
    show fcmServiceProvider;
import 'package:hishumi/domains/system/notification/services/fcm_service.dart';

// ---------------------------------------------------------------------------
// Fakes (same harness shape as auth_flow_convergence_test)
// ---------------------------------------------------------------------------

class _FakeUser extends Fake implements User {
  _FakeUser(this.uid);
  @override
  final String uid;
  @override
  String get email => '$uid@example.com';
  @override
  bool get emailVerified => true;
  @override
  String? get phoneNumber => null;
  @override
  List<UserInfo> get providerData => const <UserInfo>[];
  @override
  UserMetadata get metadata => _FakeMetadata();
  @override
  Future<void> reload() async {}
  @override
  Future<String?> getIdToken([bool forceRefresh = false]) async => 'id-token';
}

class _FakeMetadata extends Fake implements UserMetadata {
  @override
  DateTime? get creationTime => DateTime.utc(2026, 1, 1);
  @override
  DateTime? get lastSignInTime => DateTime.utc(2026, 1, 1);
}

class _FakeAuth extends Fake implements FirebaseAuth {
  _FakeAuth(this.user);
  final User? user;
  @override
  User? get currentUser => user;
  @override
  Stream<User?> authStateChanges() => const Stream<User?>.empty();
}

class _RecordingLocalStorage extends Fake implements ILocalStorageService {
  String? access;
  String? refresh;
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
  Future<Result<bool>> hasHiShumiCredential() async =>
      Result.success(access != null && access!.isNotEmpty);
  @override
  Future<Result<void>> clearHiShumiCredential() async {
    access = null;
    refresh = null;
    return Result.success(null);
  }

  @override
  Future<Result<void>> setRestrictedToken(String t) async =>
      Result.success(null);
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

class _ThrowingAnalytics extends Fake implements IAnalyticsRepository {
  @override
  Future<Result<void>> logEvent(
    String e, {
    Map<String, dynamic>? parameters,
    String? userId,
  }) async {
    throw StateError('analytics unavailable');
  }

  @override
  Future<Result<void>> logScreenView({
    required String screenName,
    String? screenClass,
  }) async => Result.success(null);
}

class _NoopFcm extends Fake implements FcmService {
  @override
  String? get fcmToken => null;
}

class _TestController extends AuthController {
  _TestController(this.user, {this.commitOverride});
  final User? user;

  /// Test seam for the commit-failure path. When absent, the real
  /// authority commit runs.
  final bool Function(SessionTransitionTicket ticket, String userId)?
  commitOverride;

  int abortCalls = 0;
  int commitCalls = 0;

  @override
  User? get activeFirebaseUser => user;
  @override
  bool get shouldInitializeAuthListener => false;
  @override
  Future<void> performFirebaseSignOut() async {}

  @override
  bool commitTransition(
    SessionTransitionTicket ticket, {
    required String userId,
  }) {
    commitCalls++;
    final override = commitOverride;
    if (override != null) return override(ticket, userId);
    return super.commitTransition(ticket, userId: userId);
  }

  @override
  bool abortTransition(SessionTransitionTicket ticket) {
    abortCalls++;
    return super.abortTransition(ticket);
  }
}

class _RecordingSyncService extends UserSyncService {
  _RecordingSyncService({required this.auth})
    : super(
        firebaseAuth: _FakeAuth(auth),
        datasource: UserApiDatasource(
          ApiClient(logger: null),
          logger: const _NoopLogger(),
        ),
        logger: const _NoopLogger(),
        localStorage: _RecordingLocalStorage(),
      );

  final User auth;
  int exchangeCalls = 0;
  final List<_PendingSync> pending = <_PendingSync>[];

  Result<LocaleBaseline>? localeBaselineResult;
  Result<String>? localeSyncResult;
  Result<LocalePatchResult>? localePatchResult;
  int baselineCalls = 0;
  int localeSyncCalls = 0;
  int patchCalls = 0;
  final List<String> localeSyncPosts = <String>[];
  Completer<void>? localeBaselineGate;

  @override
  Future<Result<LocaleBaseline>> getLocaleBaseline() async {
    baselineCalls++;
    await localeBaselineGate?.future;
    return localeBaselineResult ??
        Result.error('locale baseline not stubbed');
  }

  @override
  Future<Result<String>> syncLocalePreference({
    required String languageCode,
  }) async {
    localeSyncCalls++;
    localeSyncPosts.add(languageCode);
    return localeSyncResult ??
        Result.error('locale sync not stubbed');
  }

  @override
  Future<Result<LocalePatchResult>> updatePreferredLocale({
    required String languageCode,
    required int expectedVersion,
  }) async {
    patchCalls++;
    return localePatchResult ??
        Result.success((
          userId: 'backend-1',
          lang: languageCode,
          version: expectedVersion + 1,
        ));
  }

  @override
  Future<Result<SyncUserResult>> syncUser({
    required String username,
    String? phoneNumber,
    // Phase 2C: records the gate ticket; material is saved through the
    // gate when the scripted result is delivered (success only), so the
    // login verify step observes actual material and stale completions
    // fail closed without touching storage.
    required CredentialGate credentialGate,
    required int ticketGeneration,
    String? termsAcceptedVersion,
  }) {
    exchangeCalls++;
    final completer = Completer<Result<SyncUserResult>>();
    pending.add(
      _PendingSync(
        gate: credentialGate,
        ticket: ticketGeneration,
        completer: completer,
      ),
    );
    return completer.future;
  }

  Future<void> completeNext(Result<SyncUserResult> result) async {
    final p = pending.removeAt(0);
    if (result.isSuccess) {
      final save = await p.gate.saveCredentials(
        ticketGeneration: p.ticket,
        accessToken: 'access-${p.ticket}',
        refreshToken: 'refresh-${p.ticket}',
      );
      if (save.isError) {
        p.completer.complete(
          Result.error(
            save.error ?? 'Credential save failed',
            code: save.errorCode,
          ),
        );
        return;
      }
    }
    p.completer.complete(result);
  }
}

/// Scripted sync result awaiting delivery with the gate ticket that owns it.
class _PendingSync {
  _PendingSync({
    required this.gate,
    required this.ticket,
    required this.completer,
  });

  final CredentialGate gate;
  final int ticket;
  final Completer<Result<SyncUserResult>> completer;
}

/// Google-aware scripted repository: records every Google call (count +
/// whether a pending/link credential was supplied — the auto-merge probe).
class _GoogleScriptedRepo extends Fake implements IAuthRepository {
  _GoogleScriptedRepo({
    Future<Result<AuthUser>> Function(String username)? completeProfile,
  }) : _completeProfile = completeProfile;

  final Future<Result<AuthUser>> Function(String username)? _completeProfile;

  int googleCallCount = 0;
  final List<AuthCredential?> googlePendingCredentials = [];
  int completeProfileCalls = 0;

  @override
  Future<Result<void>> signInWithGoogle({
    AuthCredential? pendingGoogleCredential,
  }) async {
    googleCallCount++;
    googlePendingCredentials.add(pendingGoogleCredential);
    return Result.success(null);
  }

  @override
  Future<Result<AuthUser>> completeProfile({
    required String username,
    required CredentialGate credentialGate,
    required int ticketGeneration,
  }) async {
    completeProfileCalls++;
    return _completeProfile!(username);
  }

  @override
  Future<Result<FirebasePrincipal>> signInWithEmail({
    required String email,
    required String password,
  }) async => Result.error('n/a');
  @override
  Future<Result<FirebasePrincipal>> signUpWithEmail({
    required String email,
    required String password,
  }) async => Result.error('n/a');
  @override
  Future<Result<void>> signOut() async => Result.success(null);
  @override
  Future<Result<void>> logoutCurrentSession({
    required String refreshToken,
    String? fcmToken,
    String? deviceId,
  }) async => Result.success(null);
  @override
  Future<Result<void>> logoutAllSessions({
    bool deactivateFcmTokens = true,
  }) async => Result.success(null);
  @override
  Future<Result<List<AuthSessionDto>>> getActiveSessions() async =>
      Result.success(const <AuthSessionDto>[]);
  @override
  Future<Result<void>> revokeSession(String familyId) async =>
      Result.success(null);
  @override
  Future<Result<void>> resetPassword({required String email}) async =>
      Result.success(null);
  @override
  Future<Result<void>> sendEmailVerification() async => Result.success(null);
  @override
  Future<Result<UserProfilePatch>> updateProfile({
    String? photoUrl,
    String? phoneNumber,
    DateTime? phoneVerifiedAt,
    String? username,
    String? bio,
    String? coverPhotoUrl,
    String? instagramHandle,
    String? facebookHandle,
    String? twitterHandle,
    String? tiktokHandle,
  }) async => Result.error('n/a');
  @override
  Future<Result<void>> changePassword({
    required String currentPassword,
    required String newPassword,
  }) async => Result.success(null);
  @override
  Future<Result<void>> deleteAccount() async => Result.success(null);
  @override
  Future<Result<void>> deactivateAccount({
    required String userId,
    required String reason,
  }) async => Result.success(null);
}

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

AuthUser _account({
  String id = 'backend-1',
  String username = 'google-user',
}) => AuthUser(
  id: id,
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
  email: '$id@example.com',
  username: username,
  isEmailVerified: true,
  accountStatus: AccountStatus.active,
  hasSellerProfile: false,
  hasMarketAuthority: false,
  sellerSubscriptionStatus: 'none',
  roles: const [UserRole.user],
  provider: AuthProvider.google,
);

SyncUserResult _syncComplete({
  String id = 'backend-1',
  String username = 'google-user',
}) => SyncUserResult(
  user: _account(id: id, username: username),
  userId: id,
  email: '$id@example.com',
  created: false,
  profileComplete: true,
  username: username,
);

SyncUserResult _syncIncomplete() => const SyncUserResult(
  user: null,
  userId: 'backend-1',
  email: 'g@example.com',
  created: true,
  profileComplete: false,
  username: '',
);

typedef _Env = ({
  _TestController controller,
  _RecordingSyncService sync,
  _GoogleScriptedRepo repo,
  ProviderContainer container,
});

_Env _build({
  required _FakeUser user,
  _GoogleScriptedRepo? repo,
  _TestController? controller,
  IAnalyticsRepository? analytics,
}) {
  final resolvedController = controller ?? _TestController(user);
  final sync = _RecordingSyncService(auth: user);
  final scripted = repo ?? _GoogleScriptedRepo();
  final container = ProviderContainer(
    overrides: [
      localStorageServiceProvider.overrideWithValue(_RecordingLocalStorage()),
      auth_data.authRepositoryProvider.overrideWithValue(scripted),
      profile_data.userSyncServiceProvider.overrideWithValue(sync),
      loggerServiceProvider.overrideWithValue(const _NoopLogger()),
      coreAnalyticsRepositoryProvider.overrideWithValue(
        analytics ?? _NoopAnalytics(),
      ),
      fcmServiceProvider.overrideWithValue(_NoopFcm() as dynamic),
      authControllerProvider.overrideWith(() => resolvedController),
    ],
  );
  container.read(authControllerProvider);
  return (
    controller: resolvedController,
    sync: sync,
    repo: scripted,
    container: container,
  );
}

Future<void> _flush([int n = 8]) async {
  for (var i = 0; i < n; i++) {
    await Future<void>.delayed(Duration.zero);
  }
}

Future<void> _waitFor(bool Function() condition, String what) async {
  for (var i = 0; i < 1000 && !condition(); i++) {
    await Future<void>.delayed(Duration.zero);
  }
  assert(condition(), 'timed out waiting for $what');
}

Future<void> _awaitPostAuthLocale(ProviderContainer container) async {
  for (var i = 0; i < 1000; i++) {
    final binding = container.read(sessionBindingProvider);
    if (binding != null) {
      final future = container
          .read(authControllerProvider.notifier)
          .debugPostAuthLocaleFuture(binding);
      if (future != null) {
        await future;
        return;
      }
    }
    await Future<void>.delayed(Duration.zero);
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('G1+G2 — new Google account without username → Complete Profile, '
      'from BOTH entry points with identical outcomes', () {
    test('Login entry (signInWithGoogle) and Sign-up entry (signUpWithGoogle) '
        'converge on the same RequiresProfileCompletion surface', () async {
      // Login entry.
      final login = _build(user: _FakeUser('fb-g1'));
      addTearDown(login.container.dispose);
      final loginFlow = login.controller.signInWithGoogle();
      await _flush();
      login.sync.completeNext(Result.success(_syncIncomplete()));
      await loginFlow;
      expect(login.controller.state, isA<AuthStateRequiresProfileCompletion>());
      expect(
        handleAuthRedirectForTest(
          login.controller.state,
          login.controller.appAuthStatus,
          '/home',
        ),
        '/auth/complete-profile',
        reason:
            'rule 2: incomplete profile is exclusively routed to the '
            'completion surface, never Home',
      );
      expect(login.sync.exchangeCalls, 1);

      // Sign-up entry — the SAME account must produce the SAME outcome.
      final signup = _build(user: _FakeUser('fb-g1'));
      addTearDown(signup.container.dispose);
      final signupFlow = signup.controller.signUpWithGoogle();
      await _flush();
      signup.sync.completeNext(Result.success(_syncIncomplete()));
      await signupFlow;
      expect(
        signup.controller.state,
        isA<AuthStateRequiresProfileCompletion>(),
      );
      expect(
        handleAuthRedirectForTest(
          signup.controller.state,
          signup.controller.appAuthStatus,
          '/home',
        ),
        '/auth/complete-profile',
      );
      expect(signup.sync.exchangeCalls, 1);

      // Parity: same terminal state type, same exchange count, and NEITHER
      // entry passed any link credential into the Google call (no auto-merge
      // input).
      expect(
        signup.controller.state.runtimeType,
        login.controller.state.runtimeType,
      );
      expect(login.repo.googlePendingCredentials, [null]);
      expect(signup.repo.googlePendingCredentials, [null]);
    });
  });

  group('G3+G4 — existing Google account with a complete profile → Home, '
      'from BOTH entry points', () {
    test('Login entry reaches Authenticated directly', () async {
      final env = _build(user: _FakeUser('fb-g2'));
      addTearDown(env.container.dispose);
      final flow = env.controller.signInWithGoogle();
      await _flush();
      env.sync.completeNext(Result.success(_syncComplete()));
      await flow;

      expect(env.controller.state, isA<AuthStateAuthenticated>());
      expect(
        handleAuthRedirectForTest(
          env.controller.state,
          env.controller.appAuthStatus,
          '/auth/complete-profile',
        ),
        '/home',
        reason: 'rule 3: a complete profile goes Home from any auth surface',
      );
    });

    test('Sign-up entry reaches the SAME Authenticated state and never sees '
        'RequiresProfileCompletion', () async {
      final env = _build(user: _FakeUser('fb-g2'));
      addTearDown(env.container.dispose);
      final transitions = <String>[];
      env.container.listen(authControllerProvider, (_, next) {
        transitions.add(next.runtimeType.toString());
      });

      final flow = env.controller.signUpWithGoogle();
      await _flush();
      env.sync.completeNext(Result.success(_syncComplete()));
      await flow;

      expect(env.controller.state, isA<AuthStateAuthenticated>());
      expect(
        transitions.where((t) => t.contains('RequiresProfileCompletion')),
        isEmpty,
        reason:
            'rule 3/5: the stored username is backend truth — the '
            'sign-up page must never re-prompt it',
      );
      expect(env.sync.exchangeCalls, 1);
    });
  });

  group('G5 — Complete Profile success from the Google-seeded state', () {
    test('success → the single Authenticated state → /home', () async {
      final env = _build(
        user: _FakeUser('fb-g1'),
        repo: _GoogleScriptedRepo(
          completeProfile: (username) async =>
              Result.success(_account(username: username)),
        ),
      );
      addTearDown(env.container.dispose);

      final flow = env.controller.signInWithGoogle();
      await _flush();
      env.sync.completeNext(Result.success(_syncIncomplete()));
      await flow;
      expect(env.controller.state, isA<AuthStateRequiresProfileCompletion>());

      final generationBefore =
          env.container.read(sessionAuthorityProvider).generation;
      final abortBefore = env.controller.abortCalls;
      final outcome = await env.controller.completeProfile(username: 'newguy');
      await _flush();

      expect(outcome.success, isTrue);
      expect(env.repo.completeProfileCalls, 1);
      expect(env.controller.state, isA<AuthStateAuthenticated>());

      final authority = env.container.read(sessionAuthorityProvider);
      expect(authority.phase, SessionTransitionPhase.idle);
      expect(authority.committedUserId, 'backend-1');
      expect(authority.generation, generationBefore + 1);
      expect(env.controller.commitCalls, 1);
      expect(env.controller.abortCalls, abortBefore,
          reason: 'finally must not abort a committed transition');

      final binding = env.container.read(sessionBindingProvider);
      expect(binding, isNotNull);
      expect(binding!.userId, 'backend-1');
      expect(binding.generation, authority.generation);
      expect(
        handleAuthRedirectForTest(
          env.controller.state,
          env.controller.appAuthStatus,
          '/auth/complete-profile',
        ),
        '/home',
      );
    });
  });

  group(
    'G6 — Complete Profile failure: visible outcome, never a fake Home',
    () {
      test('username rejection → inline outcome, state preserved, still on '
          '/auth/complete-profile', () async {
        final env = _build(
          user: _FakeUser('fb-g1'),
          repo: _GoogleScriptedRepo(
            completeProfile: (username) async =>
                Result.error('taken', code: 'USERNAME_TAKEN', statusCode: 409),
          ),
        );
        addTearDown(env.container.dispose);

        final flow = env.controller.signInWithGoogle();
        await _flush();
        env.sync.completeNext(Result.success(_syncIncomplete()));
        await flow;

        final outcome = await env.controller.completeProfile(username: 'taken');
        await _flush();

        expect(outcome.success, isFalse);
        expect(outcome.usernameError, isNotNull);
        expect(env.controller.state, isA<AuthStateRequiresProfileCompletion>());
        expect(
          handleAuthRedirectForTest(
            env.controller.state,
            env.controller.appAuthStatus,
            '/auth/complete-profile',
          ),
          isNull,
          reason:
              'the user stays on the completion surface to correct the '
              'username — no fake redirect',
        );
      });

      test(
        'transient backend failure → failure outcome, state preserved',
        () async {
          final env = _build(
            user: _FakeUser('fb-g1'),
            repo: _GoogleScriptedRepo(
              completeProfile: (username) async =>
                  Result.error('down', statusCode: 503),
            ),
          );
          addTearDown(env.container.dispose);

          final flow = env.controller.signInWithGoogle();
          await _flush();
          env.sync.completeNext(Result.success(_syncIncomplete()));
          await flow;

          final outcome = await env.controller.completeProfile(username: 'guy');
          await _flush();

          expect(outcome.success, isFalse);
          expect(outcome.failureError, isNotNull);
          expect(
            env.controller.state,
            isA<AuthStateRequiresProfileCompletion>(),
          );
          expect(
            handleAuthRedirectForTest(
              env.controller.state,
              env.controller.appAuthStatus,
              '/home',
            ),
            '/auth/complete-profile',
          );
        },
      );

      test('session mismatch → terminal error state, never /home', () async {
        final env = _build(
          user: _FakeUser('fb-g1'),
          repo: _GoogleScriptedRepo(
            completeProfile: (username) async => Result.error(
              'Backend session user mismatch',
              code: 'SESSION_USER_MISMATCH',
              statusCode: 409,
            ),
          ),
        );
        addTearDown(env.container.dispose);

        final flow = env.controller.signInWithGoogle();
        await _flush();
        env.sync.completeNext(Result.success(_syncIncomplete()));
        await flow;

        final outcome = await env.controller.completeProfile(username: 'guy');
        await _flush();

        expect(outcome.success, isFalse);
        expect(env.controller.state, isA<AuthStateError>());
        expect(
          handleAuthRedirectForTest(
            env.controller.state,
            env.controller.appAuthStatus,
            '/home',
          ),
          isNot('/home'),
          reason:
              'a mismatched session surfaces a terminal error — it must '
              'never land on Home',
        );
      });
    },
  );

  group('G5b — complete-profile session authority', () {
    AuthState requiresProfile() => const AuthState.requiresProfileCompletion(
      userId: 'backend-1',
      email: 'g@example.com',
    );

    test('success commits exactly the completing ticket and survives finally',
        () async {
      final user = _FakeUser('fb-g1');
      final env = _build(
        user: user,
        repo: _GoogleScriptedRepo(
          completeProfile: (username) async =>
              Result.success(_account(username: username)),
        ),
      );
      addTearDown(env.container.dispose);
      env.controller.state = requiresProfile();
      final generationBefore =
          env.container.read(sessionAuthorityProvider).generation;

      final outcome = await env.controller.completeProfile(username: 'newguy');

      expect(outcome.success, isTrue);
      expect(env.controller.commitCalls, 1);
      expect(env.controller.abortCalls, 0,
          reason: 'finally must not abort a committed transition');
      final authority = env.container.read(sessionAuthorityProvider);
      expect(authority.phase, SessionTransitionPhase.idle);
      expect(authority.committedUserId, 'backend-1');
      expect(authority.generation, generationBefore + 1);
      final binding = env.container.read(sessionBindingProvider);
      expect(binding, isNotNull);
      expect(binding!.userId, 'backend-1');
      expect(binding.generation, authority.generation);
    });

    test('failure before commit leaves no committed authority', () async {
      final user = _FakeUser('fb-g1');
      final env = _build(
        user: user,
        repo: _GoogleScriptedRepo(
          completeProfile: (username) async =>
              Result.error('down', statusCode: 503),
        ),
      );
      addTearDown(env.container.dispose);
      env.controller.state = requiresProfile();

      final outcome = await env.controller.completeProfile(username: 'guy');

      expect(outcome.success, isFalse);
      expect(env.controller.commitCalls, 0);
      expect(env.controller.abortCalls, 1);
      final authority = env.container.read(sessionAuthorityProvider);
      expect(authority.phase, SessionTransitionPhase.idle);
      expect(authority.committedUserId, isNull);
      expect(env.container.read(sessionBindingProvider), isNull);
      expect(env.controller.state, isA<AuthStateRequiresProfileCompletion>());
    });

    test('a newer transition is never aborted by the completing ticket',
        () async {
      final user = _FakeUser('fb-g1');
      late _TestController controller;
      final repo = _GoogleScriptedRepo(
        completeProfile: (username) async {
          // A newer transition begins before the completion result resumes.
          controller.beginTransition();
          return Result.success(_account(username: username));
        },
      );
      controller = _TestController(user);
      final env = _build(user: user, repo: repo, controller: controller);
      addTearDown(env.container.dispose);
      controller.state = requiresProfile();
      final generationBefore =
          env.container.read(sessionAuthorityProvider).generation;

      final outcome = await controller.completeProfile(username: 'newguy');

      expect(outcome.success, isFalse);
      expect(controller.commitCalls, 1);
      expect(controller.abortCalls, 1,
          reason: 'only its own stale ticket may be passed to abort');
      final authority = env.container.read(sessionAuthorityProvider);
      expect(authority.committedUserId, isNull);
      expect(authority.generation, generationBefore + 2);
      expect(authority.phase, SessionTransitionPhase.transitioning,
          reason: 'the newer transition remains owned by its caller');
      expect(env.container.read(sessionBindingProvider), isNull);
    });

    test('commit failure never claims a committed session', () async {
      final user = _FakeUser('fb-g1');
      final controller = _TestController(
        user,
        commitOverride: (_, _) => false,
      );
      final env = _build(
        user: user,
        controller: controller,
        repo: _GoogleScriptedRepo(
          completeProfile: (username) async =>
              Result.success(_account(username: username)),
        ),
      );
      addTearDown(env.container.dispose);
      controller.state = requiresProfile();

      final outcome = await controller.completeProfile(username: 'guy');

      expect(outcome.success, isFalse);
      expect(controller.commitCalls, 1);
      expect(controller.abortCalls, 1);
      final authority = env.container.read(sessionAuthorityProvider);
      expect(authority.committedUserId, isNull);
      expect(env.container.read(sessionBindingProvider), isNull);
    });

    test('restricted account never receives committed authority', () async {
      final user = _FakeUser('fb-g1');
      final restricted = AuthUser(
        id: 'backend-1',
        createdAt: DateTime.utc(2026, 1, 1),
        updatedAt: DateTime.utc(2026, 1, 1),
        email: 'g@example.com',
        username: 'guy',
        isEmailVerified: true,
        accountStatus: AccountStatus.suspended,
        roles: const [UserRole.user],
        provider: AuthProvider.google,
      );
      final env = _build(
        user: user,
        repo: _GoogleScriptedRepo(
          completeProfile: (username) async => Result.success(restricted),
        ),
      );
      addTearDown(env.container.dispose);
      env.controller.state = requiresProfile();

      final outcome = await env.controller.completeProfile(username: 'guy');

      expect(outcome.success, isTrue);
      expect(env.controller.commitCalls, 0);
      expect(env.controller.abortCalls, 1);
      final authority = env.container.read(sessionAuthorityProvider);
      expect(authority.committedUserId, isNull);
      expect(env.container.read(sessionBindingProvider), isNull);
      expect(env.controller.state, isA<AuthStateAccountRestricted>());
    });

    test('PROFILE_ALREADY_COMPLETED delegates to refresh without double commit',
        () async {
      final user = _FakeUser('fb-g1');
      final env = _build(
        user: user,
        repo: _GoogleScriptedRepo(
          completeProfile: (username) async => Result.error(
            'already complete',
            code: 'PROFILE_ALREADY_COMPLETED',
            statusCode: 409,
          ),
        ),
      );
      addTearDown(env.container.dispose);
      env.controller.state = requiresProfile();

      final outcomeFuture = env.controller.completeProfile(username: 'guy');
      await _flush();
      env.sync.completeNext(Result.success(_syncComplete()));
      final outcome = await outcomeFuture;

      expect(outcome.success, isTrue);
      // The completing ticket was stale once refresh opened its own transition;
      // only the refresh path may commit, and it does so exactly once.
      expect(env.controller.commitCalls, 1);
      expect(env.controller.abortCalls, 1);
      final authority = env.container.read(sessionAuthorityProvider);
      expect(authority.phase, SessionTransitionPhase.idle);
      expect(authority.committedUserId, 'backend-1');
      expect(env.container.read(sessionBindingProvider), isNotNull);
    });

    test('PROFILE_ALREADY_COMPLETED refresh failure is not success', () async {
      final user = _FakeUser('fb-g1');
      final env = _build(
        user: user,
        repo: _GoogleScriptedRepo(
          completeProfile: (username) async => Result.error(
            'already complete',
            code: 'PROFILE_ALREADY_COMPLETED',
            statusCode: 409,
          ),
        ),
      );
      addTearDown(env.container.dispose);
      env.controller.state = requiresProfile();

      final outcomeFuture = env.controller.completeProfile(username: 'guy');
      await _flush();
      env.sync.completeNext(Result.error('down', statusCode: 503));
      final outcome = await outcomeFuture;

      expect(outcome.success, isFalse);
      expect(env.controller.commitCalls, 0);
      expect(env.controller.abortCalls, 2,
          reason: 'the completing ticket and the failed refresh ticket each '
              'abort their own generation');
      final authority = env.container.read(sessionAuthorityProvider);
      expect(authority.committedUserId, isNull);
      expect(env.container.read(sessionBindingProvider), isNull);
    });

    test('post-commit analytics throw keeps complete-profile success committed',
        () async {
      final user = _FakeUser('fb-g1');
      final env = _build(
        user: user,
        analytics: _ThrowingAnalytics(),
        repo: _GoogleScriptedRepo(
          completeProfile: (username) async =>
              Result.success(_account(username: username)),
        ),
      );
      addTearDown(env.container.dispose);
      env.controller.state = requiresProfile();

      final outcome = await env.controller.completeProfile(username: 'guy');

      expect(outcome.success, isTrue);
      final authority = env.container.read(sessionAuthorityProvider);
      expect(authority.committedUserId, 'backend-1');
      expect(env.container.read(sessionBindingProvider), isNotNull);
    });

    test('post-commit analytics throw keeps login success committed', () async {
      final user = _FakeUser('fb-g2');
      final env = _build(
        user: user,
        analytics: _ThrowingAnalytics(),
      );
      addTearDown(env.container.dispose);

      final flow = env.controller.signInWithGoogle();
      await _flush();
      env.sync.completeNext(Result.success(_syncComplete()));
      await flow;

      expect(env.controller.state, isA<AuthStateAuthenticated>());
      expect(env.controller.appAuthStatus, AppAuthStatus.authenticated);
      expect(env.container.read(sessionBindingProvider), isNotNull);
    });
  });

  group('G9 — post-auth locale coordination', () {
    Future<_Env> loginGoogle(_Env env, {SyncUserResult? result}) async {
      final flow = env.controller.signInWithGoogle();
      await _flush();
      env.sync.completeNext(Result.success(result ?? _syncComplete()));
      await flow;
      await _awaitPostAuthLocale(env.container);
      return env;
    }

    String active(ProviderContainer c) =>
        c.read(localizationControllerProvider).languageCode;

    Future<String?> pending(ProviderContainer c) =>
        c.read(localePendingStoreProvider).readPending('backend-1');

    Future<String?> anon(ProviderContainer c) =>
        c.read(localePendingStoreProvider).readAnonymous();

    test('guest anon is adopted on first login with server NULL', () async {
      SharedPreferences.setMockInitialValues({});
      final env = _build(user: _FakeUser('fb-g2'));
      addTearDown(env.container.dispose);
      await env.container
          .read(localePendingStoreProvider)
          .saveAnonymous('en');
      env.sync.localeBaselineResult = Result.success((
        userId: 'backend-1',
        serverLang: null,
        serverVersion: 0,
      ));
      env.sync.localeSyncResult = Result.success('en');

      await loginGoogle(env);

      expect(env.sync.localeSyncPosts, ['en']);
      expect(await anon(env.container), isNull);
      expect(active(env.container), 'en');
    });

    test('established server beats anonymous intent', () async {
      SharedPreferences.setMockInitialValues({});
      final env = _build(user: _FakeUser('fb-g2'));
      addTearDown(env.container.dispose);
      await env.container.read(localePendingStoreProvider).saveAnonymous('id');
      env.sync.localeBaselineResult = Result.success((
        userId: 'backend-1',
        serverLang: 'en',
        serverVersion: 1,
      ));

      await loginGoogle(env);

      expect(env.sync.localeSyncPosts, isEmpty);
      expect(await anon(env.container), isNull);
      expect(active(env.container), 'en');
    });

    test('pending overrides anon on NULL and is flushed after initial sync',
        () async {
      SharedPreferences.setMockInitialValues({});
      final env = _build(user: _FakeUser('fb-g2'));
      addTearDown(env.container.dispose);
      await env.container
          .read(localePendingStoreProvider)
          .savePending('backend-1', 'en');
      await env.container.read(localePendingStoreProvider).saveAnonymous('id');
      env.sync.localeBaselineResult = Result.success((
        userId: 'backend-1',
        serverLang: null,
        serverVersion: 0,
      ));
      env.sync.localeSyncResult = Result.success('en');

      await loginGoogle(env);

      expect(env.sync.localeSyncPosts, ['en']);
      expect(env.sync.patchCalls, 1);
      expect(env.sync.patchCalls, isNot(0));
      expect(await pending(env.container), isNull);
      expect(await anon(env.container), isNull);
      expect(active(env.container), 'en');
    });

    test('initial sync failure keeps login success and pending intent',
        () async {
      SharedPreferences.setMockInitialValues({});
      final env = _build(user: _FakeUser('fb-g2'));
      addTearDown(env.container.dispose);
      await env.container
          .read(localePendingStoreProvider)
          .savePending('backend-1', 'en');
      env.sync.localeBaselineResult = Result.success((
        userId: 'backend-1',
        serverLang: null,
        serverVersion: 0,
      ));
      env.sync.localeSyncResult = Result.error('offline', code: 'NETWORK');

      await loginGoogle(env);

      expect(env.controller.state, isA<AuthStateAuthenticated>());
      expect(env.sync.patchCalls, 0);
      expect(await pending(env.container), 'en');
    });

    test('flush CAS failure keeps login success and pending intent', () async {
      SharedPreferences.setMockInitialValues({});
      final env = _build(user: _FakeUser('fb-g2'));
      addTearDown(env.container.dispose);
      await env.container
          .read(localePendingStoreProvider)
          .savePending('backend-1', 'en');
      env.sync.localeBaselineResult = Result.success((
        userId: 'backend-1',
        serverLang: 'id',
        serverVersion: 0,
      ));
      env.sync.localePatchResult = Result.error(
        'conflict',
        code: 'LOCALE_CONFLICT',
        statusCode: 409,
      );

      await loginGoogle(env);

      expect(env.controller.state, isA<AuthStateAuthenticated>());
      expect(env.sync.patchCalls, 1);
      expect(await pending(env.container), 'en');
      expect(active(env.container), 'id');
    });

    test('session change aborts in-flight coordinator', () async {
      SharedPreferences.setMockInitialValues({});
      final env = _build(user: _FakeUser('fb-g2'));
      addTearDown(env.container.dispose);
      await env.container
          .read(localePendingStoreProvider)
          .savePending('backend-1', 'en');
      env.sync.localeBaselineGate = Completer<void>();
      env.sync.localeBaselineResult = Result.success((
        userId: 'backend-1',
        serverLang: 'id',
        serverVersion: 0,
      ));

      final flow = env.controller.signInWithGoogle();
      await _flush();
      env.sync.completeNext(Result.success(_syncComplete()));
      await flow;
      await _waitFor(
        () => env.sync.baselineCalls == 1,
        'coordinator baseline',
      );

      final oldBinding = env.container.read(sessionBindingProvider)!;
      final oldFuture = env.controller.debugPostAuthLocaleFuture(oldBinding);
      await env.controller.signOut();
      env.sync.localeBaselineGate!.complete();
      if (oldFuture != null) await oldFuture;

      expect(env.sync.localeSyncCalls, 0);
      expect(env.sync.patchCalls, 0);
      expect(await pending(env.container), 'en');
    });

    test('same-user re-login generation aborts the older coordinator',
        () async {
      SharedPreferences.setMockInitialValues({});
      final env = _build(user: _FakeUser('fb-g2'));
      addTearDown(env.container.dispose);
      await env.container
          .read(localePendingStoreProvider)
          .savePending('backend-1', 'en');
      env.sync.localeBaselineGate = Completer<void>();
      env.sync.localeBaselineResult = Result.success((
        userId: 'backend-1',
        serverLang: 'id',
        serverVersion: 0,
      ));

      final flow = env.controller.signInWithGoogle();
      await _flush();
      env.sync.completeNext(Result.success(_syncComplete()));
      await flow;
      await _waitFor(
        () => env.sync.baselineCalls == 1,
        'old coordinator baseline',
      );

      final oldBinding = env.container.read(sessionBindingProvider)!;
      final oldFuture = env.controller.debugPostAuthLocaleFuture(oldBinding);
      final ticket = env.controller.beginTransition();
      expect(env.controller.commitTransition(ticket, userId: 'backend-1'),
          isTrue);
      env.sync.localeBaselineGate!.complete();
      if (oldFuture != null) await oldFuture;

      expect(env.sync.localeSyncCalls, 0);
      expect(env.sync.patchCalls, 0);
      expect(await pending(env.container), 'en');
    });

    test('account B login never processes account A pending', () async {
      SharedPreferences.setMockInitialValues({});
      final envA = _build(user: _FakeUser('fb-g2'));
      addTearDown(envA.container.dispose);
      await envA.container
          .read(localePendingStoreProvider)
          .savePending('backend-1', 'en');
      envA.sync.localeBaselineResult = Result.success((
        userId: 'backend-1',
        serverLang: 'id',
        serverVersion: 0,
      ));
      envA.sync.localePatchResult = Result.error(
        'conflict',
        code: 'LOCALE_CONFLICT',
        statusCode: 409,
      );
      await loginGoogle(envA);
      expect(await pending(envA.container), 'en');
      await envA.controller.signOut();

      final envB = _build(user: _FakeUser('fb-g2'));
      addTearDown(envB.container.dispose);
      envB.sync.localeBaselineResult = Result.success((
        userId: 'backend-2',
        serverLang: 'id',
        serverVersion: 0,
      ));
      await loginGoogle(
        envB,
        result: _syncComplete(id: 'backend-2', username: 'buser'),
      );

      expect(envB.sync.patchCalls, 0);
      expect(
        await envB.container
            .read(localePendingStoreProvider)
            .readPending('backend-2'),
        isNull,
      );
      expect(await pending(envA.container), 'en');
    });

    test('complete-profile path also runs the coordinator', () async {
      SharedPreferences.setMockInitialValues({});
      final user = _FakeUser('fb-g1');
      final env = _build(
        user: user,
        repo: _GoogleScriptedRepo(
          completeProfile: (username) async =>
              Result.success(_account(username: username)),
        ),
      );
      addTearDown(env.container.dispose);
      env.controller.state = const AuthState.requiresProfileCompletion(
        userId: 'backend-1',
        email: 'backend-1@example.com',
      );
      await env.container
          .read(localePendingStoreProvider)
          .savePending('backend-1', 'en');
      env.sync.localeBaselineResult = Result.success((
        userId: 'backend-1',
        serverLang: 'id',
        serverVersion: 0,
      ));

      final outcome = await env.controller.completeProfile(username: 'guy');
      await _awaitPostAuthLocale(env.container);

      expect(outcome.success, isTrue);
      expect(env.sync.patchCalls, 1);
      expect(await pending(env.container), isNull);
      expect(active(env.container), 'en');
    });

    test('PROFILE_ALREADY_COMPLETED refresh also runs the coordinator',
        () async {
      SharedPreferences.setMockInitialValues({});
      final user = _FakeUser('fb-g1');
      final env = _build(
        user: user,
        repo: _GoogleScriptedRepo(
          completeProfile: (username) async => Result.error(
            'already complete',
            code: 'PROFILE_ALREADY_COMPLETED',
            statusCode: 409,
          ),
        ),
      );
      addTearDown(env.container.dispose);
      env.controller.state = const AuthState.requiresProfileCompletion(
        userId: 'backend-1',
        email: 'backend-1@example.com',
      );
      await env.container
          .read(localePendingStoreProvider)
          .savePending('backend-1', 'en');
      env.sync.localeBaselineResult = Result.success((
        userId: 'backend-1',
        serverLang: 'id',
        serverVersion: 0,
      ));

      final outcomeFuture = env.controller.completeProfile(username: 'guy');
      await _flush();
      env.sync.completeNext(Result.success(_syncComplete()));
      final outcome = await outcomeFuture;
      await _awaitPostAuthLocale(env.container);

      expect(outcome.success, isTrue);
      expect(env.sync.patchCalls, 1);
      expect(await pending(env.container), isNull);
      expect(active(env.container), 'en');
    });
  });

  group('G7 — Google session + logout + late Firebase event', () {
    test(
      'a late auth event after signOut never resurrects the session',
      () async {
        final user = _FakeUser('fb-g2');
        final env = _build(user: user);
        addTearDown(env.container.dispose);

        final flow = env.controller.signInWithGoogle();
        await _flush();
        env.sync.completeNext(Result.success(_syncComplete()));
        await flow;
        expect(env.controller.state, isA<AuthStateAuthenticated>());

        await env.controller.signOut();
        expect(env.controller.state, isA<AuthStateUnauthenticated>());

        final exchangesBefore = env.sync.exchangeCalls;
        final googleCallsBefore = env.repo.googleCallCount;
        await env.controller.debugHandleFirebaseAuthEvent(user);
        await _flush();

        expect(env.controller.state, isA<AuthStateUnauthenticated>());
        expect(
          env.sync.exchangeCalls,
          exchangesBefore,
          reason: 'no session may be resurrected from a stale auth event',
        );
        expect(env.repo.googleCallCount, googleCallsBefore);
      },
    );
  });

  group('G8 — same email: one identity, one profile, no auto-merge', () {
    test('Google login of an existing account runs exactly one exchange and '
        'zero linking calls', () async {
      final env = _build(user: _FakeUser('fb-g2'));
      addTearDown(env.container.dispose);

      final flow = env.controller.signInWithGoogle();
      await _flush();
      env.sync.completeNext(Result.success(_syncComplete()));
      await flow;

      expect(env.controller.state, isA<AuthStateAuthenticated>());
      expect(
        env.sync.exchangeCalls,
        1,
        reason: 'one exchange mints one backend session for one identity',
      );
      expect(env.repo.googleCallCount, 1);
      expect(
        env.repo.googlePendingCredentials,
        [null],
        reason:
            'no pending/link credential is ever synthesized from an '
            'email match — merging is UID-scoped, explicit, and backend-'
            'gated (unbound bind / IDENTITY_CONFLICT 409)',
      );
      expect(
        env.repo.completeProfileCalls,
        0,
        reason: 'a complete profile must never re-enter completion',
      );
    });
  });
}
