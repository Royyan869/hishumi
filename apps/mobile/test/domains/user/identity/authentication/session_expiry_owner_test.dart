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
import 'package:hishumi/domains/system/notification/data/notification_providers.dart'
    show fcmServiceProvider;
import 'package:hishumi/domains/system/notification/services/fcm_service.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';

// ---------------------------------------------------------------------------
// Fakes (same shape as sign_out_lifecycle_test)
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
}

class _FakeStorage implements ILocalStorageService {
  String? access;
  String? refresh;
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
  int signOutCalls = 0;
  int logoutCurrentCalls = 0;
  @override
  Future<Result<void>> logoutCurrentSession({
    required String refreshToken,
    String? fcmToken,
    String? deviceId,
  }) async {
    logoutCurrentCalls++;
    return Result.success(null);
  }

  @override
  Future<Result<void>> signOut() async {
    signOutCalls++;
    return Result.success(null);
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
}

class _FakeAnalytics extends Fake implements IAnalyticsRepository {
  @override
  Future<Result<void>> logEvent(
    String e, {
    Map<String, dynamic>? parameters,
    String? userId,
  }) async => Result.success(null);
}

class _FakeFcm extends Fake implements FcmService {
  @override
  String? fcmToken = 'fake-fcm';
  @override
  Future<void> cleanup({required String userId}) async {}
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

/// Builds an authenticated session WITH a committed binding:
/// state authenticated for [userId] + authority committed for the same user.
({
  _HarnessController controller,
  _FakeAuthRepository repo,
  _FakeStorage storage,
  ProviderContainer container,
  SessionBinding binding,
})
_buildAuthenticated(String userId) {
  final storage = _FakeStorage(access: 'a-$userId', refresh: 'r-$userId');
  final repo = _FakeAuthRepository();
  final controller = _HarnessController(
    fakeUser: _FakeFirebaseUser(uidValue: userId),
  );
  final container = ProviderContainer(
    overrides: [
      localStorageServiceProvider.overrideWithValue(storage),
      auth_data.authRepositoryProvider.overrideWithValue(repo),
      loggerServiceProvider.overrideWithValue(_FakeLogger()),
      coreAnalyticsRepositoryProvider.overrideWithValue(_FakeAnalytics()),
      fcmServiceProvider.overrideWithValue(_FakeFcm()),
      userSyncServiceProvider.overrideWithValue(
        _FakeUserSyncService(fa: _FakeFirebaseAuth()),
      ),
      authControllerProvider.overrideWith(() => controller),
    ],
  );
  // build() assigns the static legacy signal; restore it afterwards so this
  // file never leaks global interceptor state into other suites.
  final previousStatic = AuthInterceptor.onSessionExpired;
  addTearDown(() {
    AuthInterceptor.onSessionExpired = previousStatic;
    container.dispose();
  });
  container.read(authControllerProvider.notifier);
  controller.state = AuthState.authenticated(
    _testUser(userId),
    emailVerified: true,
  );
  final ticket = controller.beginTransition();
  expect(
    controller.commitTransition(ticket, userId: userId),
    isTrue,
    reason: 'harness must establish a committed binding',
  );
  final binding = container.read(sessionBindingProvider);
  expect(binding, isNotNull);
  expect(binding!.userId, userId);
  return (
    controller: controller,
    repo: repo,
    storage: storage,
    container: container,
    binding: binding,
  );
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('handleSessionExpiredForOwner (R1.2 H1)', () {
    test('stale signal cannot sign out the newer session', () async {
      final env = _buildAuthenticated('user-b');
      final staleOwner = SessionBinding(userId: 'user-a', generation: 1);

      await env.controller.handleSessionExpiredForOwner(staleOwner);

      // No sign-out ran: newer session untouched.
      expect(env.repo.signOutCalls, 0);
      expect(env.repo.logoutCurrentCalls, 0);
      expect(env.controller.state, isA<AuthStateAuthenticated>());
      expect(env.storage.access, 'a-user-b');
      expect(env.storage.refresh, 'r-user-b');
      expect(
        env.container.read(sessionBindingProvider),
        env.binding,
      );
    });

    test('stale signal for the same user but an older generation is dropped',
        () async {
      final env = _buildAuthenticated('user-a');
      final olderSameUser = SessionBinding(
        userId: 'user-a',
        generation: env.binding.generation - 1,
      );

      await env.controller.handleSessionExpiredForOwner(olderSameUser);

      expect(env.repo.signOutCalls, 0);
      expect(env.controller.state, isA<AuthStateAuthenticated>());
      expect(env.storage.access, isNotNull);
    });

    test('current-owner signal still forces sign-out', () async {
      final env = _buildAuthenticated('user-a');

      await env.controller.handleSessionExpiredForOwner(env.binding);

      expect(env.controller.state, isA<AuthStateUnauthenticated>());
      expect(env.storage.access, isNull);
      expect(env.storage.refresh, isNull);
    });

    test('signal while already unauthenticated is a no-op', () async {
      final env = _buildAuthenticated('user-a');
      await env.controller.signOut();
      final signOutCalls = env.repo.signOutCalls;

      await env.controller.handleSessionExpiredForOwner(env.binding);

      expect(env.repo.signOutCalls, signOutCalls);
      expect(env.controller.state, isA<AuthStateUnauthenticated>());
    });
  });
}
