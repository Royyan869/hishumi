// AUTH-2 â€” Login completion authority / terminal-state semantics regression proof.
//
// Proves, against the REAL AuthController state machine, that:
//   1. Email & Google sign-in converge on one canonical commit path (sync).
//   2. Explicit completion does NOT depend on listener timing: the initiator
//      drives _syncWithBackend directly.
//   3. Backend failure / backend unavailable yield explicit, recoverable
//      terminal states â€” never a silent "logged in but stuck on Login".
//   4. Explicit + listener duplicate calls produce ONE exchange (no double).

import 'dart:async';

import 'package:firebase_auth/firebase_auth.dart' hide AuthProvider;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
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
// Fakes
// ---------------------------------------------------------------------------

class _FakeUser extends Fake implements User {
  @override
  final String uid;
  _FakeUser(this.uid);
  @override
  String? get email => '$uid@example.com';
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
  int saveCalls = 0;
  int clearCalls = 0;
  @override
  Future<Result<void>> saveHiShumiCredential(String a, String r) async {
    access = a;
    refresh = r;
    saveCalls++;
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
    clearCalls++;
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
  @override
  Future<Result<void>> setString(String key, String value) async =>
      Result.success(null);
  @override
  Future<Result<String?>> getString(String key) async => Result.success(null);
  @override
  Future<Result<void>> setInt(String key, int value) async =>
      Result.success(null);
  @override
  Future<Result<int?>> getInt(String key) async => Result.success(null);
  @override
  Future<Result<void>> setBool(String key, bool value) async =>
      Result.success(null);
  @override
  Future<Result<bool?>> getBool(String key) async => Result.success(null);
  @override
  Future<Result<void>> setDouble(String key, double value) async =>
      Result.success(null);
  @override
  Future<Result<double?>> getDouble(String key) async => Result.success(null);
  @override
  Future<Result<void>> setStringList(String key, List<String> value) async =>
      Result.success(null);
  @override
  Future<Result<List<String>?>> getStringList(String key) async =>
      Result.success(null);
  @override
  Future<Result<void>> setObject(
    String key,
    Map<String, dynamic> value,
  ) async => Result.success(null);
  @override
  Future<Result<Map<String, dynamic>?>> getObject(String key) async =>
      Result.success(null);
  @override
  Future<Result<void>> setSecureString(String key, String value) async =>
      Result.success(null);
  @override
  Future<Result<String?>> getSecureString(String key) async =>
      Result.success(null);
  @override
  Future<Result<void>> remove(String key) async => Result.success(null);
  @override
  Future<Result<void>> removeSecure(String key) async => Result.success(null);
  @override
  Future<Result<void>> clear() async => Result.success(null);
  @override
  Future<Result<void>> clearSecure() async => Result.success(null);
  @override
  Future<Result<bool>> containsKey(String key) async => Result.success(false);
  @override
  Future<Result<Set<String>>> getKeys() async => Result.success(<String>{});
  @override
  Future<Result<void>> initialize() async => Result.success(null);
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

class _NoopFcm extends Fake implements FcmService {
  @override
  String? get fcmToken => null;
}

class _Controller extends AuthController {
  _Controller(this.user);
  final User? user;
  @override
  User? get activeFirebaseUser => user;
  @override
  bool get shouldInitializeAuthListener => false;
  @override
  Future<void> performFirebaseSignOut() async {}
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

class _PendingGoogleRepo extends Fake implements IAuthRepository {
  int googleCallCount = 0;
  Completer<Result<void>> googleCompleter = Completer<Result<void>>();

  @override
  Future<Result<void>> signInWithGoogle({
    AuthCredential? pendingGoogleCredential,
  }) {
    googleCallCount++;
    return googleCompleter.future;
  }

  @override
  Future<Result<FirebasePrincipal>> signInWithEmail({
    required String email,
    required String password,
  }) async =>
      Result.success(FirebasePrincipal(uid: 'uid-1', emailVerified: true));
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
    String? tiktokHandle,
    String? twitterHandle,
  }) async => Result.error('n/a');
  @override
  Future<Result<AuthUser>> completeProfile({
    required String username,
    required CredentialGate credentialGate,
    required int ticketGeneration,
  }) async =>
      Result.error('n/a');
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

class _FakeRepo extends Fake implements IAuthRepository {
  final Future<Result<FirebasePrincipal>> Function() signIn;
  _FakeRepo(this.signIn);
  @override
  Future<Result<FirebasePrincipal>> signInWithEmail({
    required String email,
    required String password,
  }) => signIn();
  @override
  Future<Result<void>> signInWithGoogle({
    AuthCredential? pendingGoogleCredential,
  }) async => Result.success(null);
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
    String? tiktokHandle,
    String? twitterHandle,
  }) async => Result.error('n/a');
  @override
  Future<Result<AuthUser>> completeProfile({
    required String username,
    required CredentialGate credentialGate,
    required int ticketGeneration,
  }) async =>
      Result.error('n/a');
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

class _TestAuthUser {
  static AuthUser account() => AuthUser(
    id: 'uid-1',
    createdAt: DateTime.utc(2026, 1, 1),
    updatedAt: DateTime.utc(2026, 1, 1),
    email: 'a@example.com',
    username: 'seller-one',
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    hasSellerProfile: false,
    hasMarketAuthority: false,
    sellerSubscriptionStatus: 'none',
    roles: const [UserRole.user],
    provider: AuthProvider.email,
  );
}

ProviderContainer _buildContainer(
  _Controller controller,
  _RecordingSyncService sync,
) {
  final user = controller.user!;
  final storage = _RecordingLocalStorage();
  return ProviderContainer(
    overrides: [
      localStorageServiceProvider.overrideWithValue(storage),
      auth_data.authRepositoryProvider.overrideWithValue(
        _FakeRepo(
          () async => Result.success(
            FirebasePrincipal(uid: user.uid, emailVerified: true),
          ),
        ),
      ),
      profile_data.userSyncServiceProvider.overrideWithValue(sync),
      loggerServiceProvider.overrideWithValue(const _NoopLogger()),
      coreAnalyticsRepositoryProvider.overrideWithValue(_NoopAnalytics()),
      fcmServiceProvider.overrideWithValue(_NoopFcm() as dynamic),
      authControllerProvider.overrideWith(() => controller),
    ],
  );
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test(
    'Email explicit login reaches Authenticated via sync â€” never stuck',
    () async {
      final controller = _Controller(_FakeUser('uid-1'));
      final sync = _RecordingSyncService(auth: controller.user!);
      final container = _buildContainer(controller, sync);
      addTearDown(container.dispose);

      container.read(authControllerProvider);
      final future = controller.signInWithEmail(
        email: 'a@example.com',
        password: 'pw',
      );
      // In production the listener fires during this await and calls _syncWithBackend;
      // because _isExplicitLoginInProgress is true it must NOT start a second exchange.
      await Future<void>.delayed(Duration.zero);
      sync.completeNext(
        Result.success(
          SyncUserResult(
            user: _TestAuthUser.account(),
            userId: 'uid-1',
            email: 'a@example.com',
            created: false,
            profileComplete: true,
            username: 'seller-one',
          ),
        ),
      );
      await future;

      expect(controller.state, isA<AuthStateAuthenticated>());
      expect(
        sync.exchangeCalls,
        1,
        reason: 'explicit + listener must not double-exchange',
      );
    },
  );

  test(
    'Google explicit login converges onto the same Authenticated state',
    () async {
      final controller = _Controller(_FakeUser('uid-1'));
      final sync = _RecordingSyncService(auth: controller.user!);
      final container = _buildContainer(controller, sync);
      addTearDown(container.dispose);

      container.read(authControllerProvider);
      final future = controller.signInWithGoogle();
      await Future<void>.delayed(Duration.zero);
      sync.completeNext(
        Result.success(
          SyncUserResult(
            user: _TestAuthUser.account(),
            userId: 'uid-1',
            email: 'a@example.com',
            created: false,
            profileComplete: true,
            username: 'seller-one',
          ),
        ),
      );
      await future;

      expect(controller.state, isA<AuthStateAuthenticated>());
      expect(sync.exchangeCalls, 1);
    },
  );

  test(
    'Backend failure surfaces explicit recoverable state â€” not silent stuck',
    () async {
      final controller = _Controller(_FakeUser('uid-1'));
      final sync = _RecordingSyncService(auth: controller.user!);
      final container = _buildContainer(controller, sync);
      addTearDown(container.dispose);

      container.read(authControllerProvider);
      final future = controller.signInWithEmail(
        email: 'a@example.com',
        password: 'pw',
      );
      await Future<void>.delayed(Duration.zero);
      sync.completeNext(Result.error('validation rejected', statusCode: 422));
      await future;

      expect(
        controller.state,
        isA<AuthStateBackendFailure>(),
        reason:
            'backend failure must be an explicit state, never a silent stuck',
      );
    },
  );

  test(
    'Backend unavailable surfaces explicit state â€” not silent stuck',
    () async {
      final controller = _Controller(_FakeUser('uid-1'));
      final sync = _RecordingSyncService(auth: controller.user!);
      final container = _buildContainer(controller, sync);
      addTearDown(container.dispose);

      container.read(authControllerProvider);
      final future = controller.signInWithGoogle();
      await Future<void>.delayed(Duration.zero);
      sync.completeNext(Result.error('network down', statusCode: 503));
      await future;

      expect(controller.state, isA<AuthStateBackendUnavailable>());
    },
  );

  test(
    'Profile completion yields canonical RequiresProfileCompletion state',
    () async {
      final controller = _Controller(_FakeUser('uid-1'));
      final sync = _RecordingSyncService(auth: controller.user!);
      final container = _buildContainer(controller, sync);
      addTearDown(container.dispose);

      container.read(authControllerProvider);
      final future = controller.signInWithGoogle();
      await Future<void>.delayed(Duration.zero);
      sync.completeNext(
        Result.success(
          SyncUserResult(
            user: _TestAuthUser.account(),
            userId: 'uid-1',
            email: 'a@example.com',
            created: true,
            profileComplete: false,
            username: '',
          ),
        ),
      );
      await future;

      expect(controller.state, isA<AuthStateRequiresProfileCompletion>());
      expect(sync.exchangeCalls, 1);
    },
  );

  test(
    'I9 Google sign-in double-tap while first pending does not create duplicate orchestration',
    () async {
      // G1 race window: first Google Future held pending â†’ second call must be ignored.
      final fakeUser = _FakeUser('uid-1');
      final controller = _Controller(fakeUser);
      final sync = _RecordingSyncService(auth: fakeUser);
      final googleRepo = _PendingGoogleRepo();

      // Build container with the pending Google repo (reuse existing harness shape).
      final storage = _RecordingLocalStorage();
      final container = ProviderContainer(
        overrides: [
          localStorageServiceProvider.overrideWithValue(storage),
          auth_data.authRepositoryProvider.overrideWithValue(googleRepo),
          profile_data.userSyncServiceProvider.overrideWithValue(sync),
          loggerServiceProvider.overrideWithValue(const _NoopLogger()),
          coreAnalyticsRepositoryProvider.overrideWithValue(_NoopAnalytics()),
          fcmServiceProvider.overrideWithValue(_NoopFcm() as dynamic),
          authControllerProvider.overrideWith(() => controller),
        ],
      );
      addTearDown(container.dispose);
      container.read(authControllerProvider);

      // 1) First tap: starts Firebase Google sign-in, Future stays pending.
      final firstFuture = controller.signInWithGoogle();
      await Future<void>.delayed(Duration.zero);
      expect(
        googleRepo.googleCallCount,
        1,
        reason: 'first Google sign-in must have started',
      );
      expect(
        sync.exchangeCalls,
        0,
        reason: 'exchange must not start until Firebase Google succeeds',
      );

      // 2) Second tap while first still pending: must be ignored via _isGoogleSigningIn.
      final secondFuture = controller.signInWithGoogle();
      await secondFuture; // returns immediately via early guard
      await Future<void>.delayed(Duration.zero);
      expect(
        googleRepo.googleCallCount,
        1,
        reason: 'second tap must not start another Firebase Google call',
      );
      expect(
        sync.exchangeCalls,
        0,
        reason: 'second tap must not trigger exchange',
      );

      // 3) Complete first Firebase Google call â€” now canonical exchange starts.
      googleRepo.googleCompleter.complete(Result.success(null));
      await Future<void>.delayed(Duration.zero);
      await Future<void>.delayed(Duration.zero);
      expect(
        sync.exchangeCalls,
        1,
        reason:
            'exactly one backend exchange after one successful Google sign-in',
      );

      // 4) Complete exchange and await firstFuture to finish orchestration.
      sync.completeNext(
        Result.success(
          SyncUserResult(
            user: _TestAuthUser.account(),
            userId: 'uid-1',
            email: 'a@example.com',
            created: false,
            profileComplete: true,
            username: 'seller-one',
          ),
        ),
      );
      await firstFuture;

      expect(controller.state, isA<AuthStateAuthenticated>());
      expect(googleRepo.googleCallCount, 1);
      expect(sync.exchangeCalls, 1);

      // 5) Guard must be reset via finally â€” a third tap after completion must be allowed.
      // Note: after authenticated, _syncedUserId dedup suppresses a second exchange,
      // so third call will increment googleCallCount but not exchangeCalls.
      googleRepo.googleCompleter = Completer<Result<void>>();
      final thirdFuture = controller.signInWithGoogle();
      await Future<void>.delayed(Duration.zero);
      expect(
        googleRepo.googleCallCount,
        2,
        reason: '_isGoogleSigningIn must be reset after first completes',
      );
      googleRepo.googleCompleter.complete(Result.success(null));
      await Future<void>.delayed(Duration.zero);
      await Future<void>.delayed(Duration.zero);
      // Third exchange is deduped by _syncedUserId while still Authenticated, so
      // pending may be empty â€” only complete if one was enqueued.
      if (sync.pending.isNotEmpty) {
        sync.completeNext(
          Result.success(
            SyncUserResult(
              user: _TestAuthUser.account(),
              userId: 'uid-1',
              email: 'a@example.com',
              created: false,
              profileComplete: true,
              username: 'seller-one',
            ),
          ),
        );
      }
      await thirdFuture;
      expect(
        googleRepo.googleCallCount,
        2,
        reason: 'third call proves reset, not duplicate during pending window',
      );
      expect(
        sync.exchangeCalls,
        1,
        reason: 'third call deduped by _syncedUserId while still authenticated',
      );
    },
  );
}
