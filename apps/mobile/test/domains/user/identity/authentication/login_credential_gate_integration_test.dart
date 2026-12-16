import 'dart:async';
import 'dart:collection';

import 'package:firebase_auth/firebase_auth.dart' hide AuthProvider;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/system/notification/data/notification_providers.dart'
    show fcmServiceProvider;
import 'package:hishumi/domains/system/notification/services/fcm_service.dart';
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data;
import 'package:hishumi/domains/user/identity/authentication/domain/entities/firebase_principal.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/credential_gate.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    as profile_data;
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

/// Recording fake storage: ledgers every credential mutation so tests can
/// prove saves went through the gate exactly once and nothing else touched
/// storage on the login path.
class _RecordingCredentialStore implements ILocalStorageService {
  final List<String> calls = [];
  String? accessToken;
  String? refreshToken;
  String? restrictedToken;
  int clearCalls = 0;
  Result<void>? saveResult;

  @override
  Future<Result<void>> saveHiShumiCredential(
    String access,
    String refresh,
  ) async {
    calls.add('save');
    accessToken = access;
    refreshToken = refresh;
    return saveResult ?? Result<void>.success(null);
  }

  @override
  Future<Result<String?>> readHiShumiAccessToken() async =>
      Result.success(accessToken);

  @override
  Future<Result<String?>> readHiShumiRefreshToken() async =>
      Result.success(refreshToken);

  @override
  Future<Result<void>> setRestrictedToken(String token) async {
    calls.add('setRestricted');
    restrictedToken = token;
    return Result<void>.success(null);
  }

  @override
  Future<Result<void>> clearHiShumiCredential() async {
    calls.add('clear');
    clearCalls++;
    accessToken = null;
    refreshToken = null;
    return Result<void>.success(null);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeFirebaseUser extends Fake implements User {
  _FakeFirebaseUser({required this.uid});

  @override
  final String uid;

  @override
  bool get emailVerified => true;

  @override
  String? get email => '$uid@example.com';

  @override
  String? get phoneNumber => null;

  @override
  List<UserInfo> get providerData => const [];

  @override
  Future<String?> getIdToken([bool forceRefresh = false]) async =>
      'firebase-token';
}

class _PairDatasource extends UserApiDatasource {
  _PairDatasource() : super(_FakeApiClient());

  int ordinarySelfReads = 0;
  int bootstrapSelfReads = 0;

  @override
  Future<Result<FirebaseExchangeResponse>> exchangeFirebaseSession({
    required String firebaseIdToken,
    String? username,
    String? termsAcceptedVersion,
  }) async {
    return Result.success(
      const FirebaseExchangeResponse(
        userId: 'user-1',
        accessToken: 'access-1',
        refreshToken: 'refresh-1',
        expiresAt: '2026-07-19T00:00:00Z',
        refreshExpiresAt: '2026-07-20T00:00:00Z',
        requiresProfileCompletion: false,
        created: false,
      ),
    );
  }

  @override
  Future<Result<UserApiResponse>> getCurrentUser() async {
    ordinarySelfReads++;
    return _selfUser();
  }

  @override
  Future<Result<UserApiResponse>> getCurrentUserForBoot() async {
    bootstrapSelfReads++;
    return _selfUser();
  }

  Result<UserApiResponse> _selfUser() {
    return Result.success(
      UserApiResponse(
        id: 'user-1',
        email: 'a@example.com',
        username: 'alice',
        accountStatus: 'active',
        roles: const ['user'],
        createdAt: DateTime(2026, 6, 1),
        updatedAt: DateTime(2026, 6, 2),
        profile: UserProfileApiResponse(
          id: 'user-1',
          username: 'alice',
          preferredLang: 'id',
        ),
      ),
    );
  }
}

class _FakeApiClient implements ApiClient {
  @override
  dynamic noSuchMethod(Invocation invocation) =>
      throw UnimplementedError('not used');
}

AuthUser _backendUser({required String id}) => AuthUser(
  id: id,
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
  email: '$id@example.com',
  username: id,
  isEmailVerified: true,
  roles: const [UserRole.user],
  provider: AuthProvider.email,
  lifecycle: ContentLifecycle.active,
);

void main() {
  group('Phase 2B login credential gate integration (service level)', () {
    test('A1+A6. success saves the pair exactly once via the gate', () async {
      final storage = _RecordingCredentialStore();
      final gate = CredentialGate(storage: storage, currentGeneration: () => 1);
      final datasource = _PairDatasource();
      final service = UserSyncService(
        firebaseAuth: _FakeFirebaseAuth(_FakeFirebaseUser(uid: 'fb-uid-1')),
        datasource: datasource,
        localStorage: storage,
      );

      final result = await service.syncUser(
        username: '',
        credentialGate: gate,
        ticketGeneration: 1,
      );

      expect(result.isSuccess, isTrue);
      expect(result.data?.profileComplete, isTrue);
      // Exactly one pair save with the exchanged tokens; nothing else
      // touched storage on this path (no direct writes, no restricted
      // token, no clear).
      expect(storage.calls, ['save']);
      expect(storage.accessToken, 'access-1');
      expect(storage.refreshToken, 'refresh-1');
      // REGRESSION (login transition): the post-exchange `/users/me` read runs
      // while the new session is not yet committed, so it MUST use the
      // no-binding bootstrap path that attaches the just-persisted token.
      // An ordinary AUTH_REQUIRED read would be sent anonymously and 401.
      expect(datasource.bootstrapSelfReads, 1);
      expect(datasource.ordinarySelfReads, 0);
    });

    test('A2. gate save failure surfaces as sync error', () async {
      final storage = _RecordingCredentialStore()
        ..saveResult = Result<void>.error('disk full', code: 'IO_ERROR');
      final gate = CredentialGate(storage: storage, currentGeneration: () => 1);
      final service = UserSyncService(
        firebaseAuth: _FakeFirebaseAuth(_FakeFirebaseUser(uid: 'fb-uid-1')),
        datasource: _PairDatasource(),
        localStorage: storage,
      );

      final result = await service.syncUser(
        username: '',
        credentialGate: gate,
        ticketGeneration: 1,
      );

      expect(result.isError, isTrue);
      expect(result.errorCode, 'IO_ERROR');
      expect(result.data, isNull);
    });

    test(
      'A3. stale ticket refuses the save without touching storage',
      () async {
        final storage = _RecordingCredentialStore();
        final gate = CredentialGate(
          storage: storage,
          currentGeneration: () => 2,
        );
        final service = UserSyncService(
          firebaseAuth: _FakeFirebaseAuth(_FakeFirebaseUser(uid: 'fb-uid-1')),
          datasource: _PairDatasource(),
          localStorage: storage,
        );

        final result = await service.syncUser(
          username: '',
          credentialGate: gate,
          ticketGeneration: 1,
        );

        expect(result.isError, isTrue);
        expect(result.errorCode, CredentialGate.staleTicketCode);
        expect(storage.calls, isEmpty);
      },
    );
  });

  group('Phase 2B login credential gate integration (controller level)', () {
    ProviderContainer buildContainer({
      required _LoginTestController controller,
      required _ScriptedAuthRepo repo,
      required _GatedRecordingSync sync,
      required _RecordingCredentialStore storage,
    }) {
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(() => controller),
          auth_data.authRepositoryProvider.overrideWithValue(repo),
          profile_data.userSyncServiceProvider.overrideWithValue(sync),
          loggerServiceProvider.overrideWithValue(_NullLogger()),
          coreAnalyticsRepositoryProvider.overrideWithValue(_NullAnalytics()),
          localStorageServiceProvider.overrideWithValue(storage),
          fcmServiceProvider.overrideWithValue(_NullFcm() as dynamic),
        ],
      );
      addTearDown(container.dispose);
      // Initialize the notifier state (build) before driving methods on it.
      container.read(authControllerProvider);
      return container;
    }

    AuthUser backendUser(String id) => _backendUser(id: id);

    test(
      'B1. login success saves once via gate and activates binding',
      () async {
        final storage = _RecordingCredentialStore();
        final controller = _LoginTestController(
          _FakeFirebaseUser(uid: 'fb-uid-1'),
        );
        final repo = _ScriptedAuthRepo()
          ..signIns.add(
            Completer<Result<FirebasePrincipal>>()..complete(
              Result.success(
                const FirebasePrincipal(uid: 'fb-uid-1', emailVerified: true),
              ),
            ),
          );
        final sync = _GatedRecordingSync(storage: storage);
        final container = buildContainer(
          controller: controller,
          repo: repo,
          sync: sync,
          storage: storage,
        );
        sync.nextResult = Result.success(
          SyncUserResult(
            user: backendUser('user-1'),
            userId: 'user-1',
            email: 'a@example.com',
            created: false,
            profileComplete: true,
            username: 'alice',
          ),
        );

        await controller.signInWithEmail(
          email: 'a@example.com',
          password: 'secret',
        );
        await Future<void>.delayed(Duration.zero);

        // Exactly one pair save through the received gate; nothing else
        // touched storage.
        expect(storage.calls, ['save']);
        expect(storage.accessToken, isNotNull);
        // The gate used is the controller's single instance.
        expect(sync.receivedGates, hasLength(1));
        expect(
          identical(sync.receivedGates.single, controller.credentialGate),
          isTrue,
        );
        // Binding active for the committed user and generation.
        expect(
          container.read(sessionBindingProvider),
          SessionBinding(
            userId: 'user-1',
            generation: sync.receivedTickets.single,
          ),
        );
        expect(controller.state, isA<AuthStateAuthenticated>());
      },
    );

    test('B2. gate save failure keeps binding null', () async {
      final storage = _RecordingCredentialStore()
        ..saveResult = Result<void>.error('disk full', code: 'IO_ERROR');
      final controller = _LoginTestController(
        _FakeFirebaseUser(uid: 'fb-uid-1'),
      );
      final repo = _ScriptedAuthRepo()
        ..signIns.add(
          Completer<Result<FirebasePrincipal>>()..complete(
            Result.success(
              const FirebasePrincipal(uid: 'fb-uid-1', emailVerified: true),
            ),
          ),
        );
      final sync = _GatedRecordingSync(storage: storage);
      final container = buildContainer(
        controller: controller,
        repo: repo,
        sync: sync,
        storage: storage,
      );
      sync.nextResult = null; // gate save fails first; no sync result

      await controller.signInWithEmail(
        email: 'a@example.com',
        password: 'secret',
      );
      await Future<void>.delayed(Duration.zero);

      expect(container.read(sessionBindingProvider), isNull);
      expect(storage.calls, ['save']);
    });

    test('B3. exchange failure keeps binding null without saving', () async {
      final storage = _RecordingCredentialStore();
      final controller = _LoginTestController(
        _FakeFirebaseUser(uid: 'fb-uid-1'),
      );
      final repo = _ScriptedAuthRepo()
        ..signIns.add(
          Completer<Result<FirebasePrincipal>>()
            ..complete(Result.error('INVALID_TOKEN', code: 'INVALID_TOKEN')),
        );
      final sync = _GatedRecordingSync(storage: storage);
      final container = buildContainer(
        controller: controller,
        repo: repo,
        sync: sync,
        storage: storage,
      );

      await controller.signInWithEmail(
        email: 'a@example.com',
        password: 'secret',
      );
      await Future<void>.delayed(Duration.zero);

      expect(sync.receivedTickets, isEmpty);
      expect(storage.calls, isEmpty);
      expect(container.read(sessionBindingProvider), isNull);
    });

    test('B4. superseded login cannot save or publish', () async {
      final storage = _RecordingCredentialStore();
      final controller = _LoginTestController(
        _FakeFirebaseUser(uid: 'fb-uid-1'),
      );
      final repo = _ScriptedAuthRepo()
        ..signIns.add(
          Completer<Result<FirebasePrincipal>>()..complete(
            Result.success(
              const FirebasePrincipal(uid: 'fb-uid-1', emailVerified: true),
            ),
          ),
        );
      final sync = _GatedRecordingSync(storage: storage);
      final container = buildContainer(
        controller: controller,
        repo: repo,
        sync: sync,
        storage: storage,
      );
      sync.holdBeforeSave = true;

      final login = controller.signInWithEmail(
        email: 'a@example.com',
        password: 'secret',
      );
      await Future<void>.delayed(Duration.zero);
      await Future<void>.delayed(Duration.zero);
      expect(sync.holdReached, isTrue);

      // A newer transition begins while login A is parked before its save.
      final newer = controller.beginTransition();
      expect(newer.generation, sync.receivedTickets.single + 1);

      sync.releaseSave();
      await login;
      await Future<void>.delayed(Duration.zero);

      // A's save was refused and A published nothing.
      expect(storage.calls, isEmpty);
      expect(sync.saveResults.single.isError, isTrue);
      expect(sync.saveResults.single.errorCode, CredentialGate.staleTicketCode);
      expect(container.read(sessionBindingProvider), isNull);
      expect(controller.abortTransition(newer), isTrue);
    });
  });
}

/// No-op logger/analytics/fcm fakes for controller wiring.
class _NullLogger implements ILoggerService {
  @override
  Future<Result<void>> debug(String m, {Map<String, dynamic>? extra}) async =>
      Result.success(null);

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
  Future<Result<void>> fatal(
    String m, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => Result.success(null);

  @override
  Future<Result<void>> setLogLevel(LogLevel level) async =>
      Result.success(null);

  @override
  Future<Result<void>> clearLogs() async => Result.success(null);

  @override
  Future<Result<List<LogEntry>>> getLogs({
    LogLevel? minLevel,
    DateTime? startDate,
    DateTime? endDate,
    int? limit,
  }) async => Result<List<LogEntry>>.success(const []);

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

  @override
  Future<void> log(String message, {LogLevel level = LogLevel.debug}) async {}
}

class _NullAnalytics implements IAnalyticsRepository {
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

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _NullFcm extends Fake implements FcmService {
  @override
  String? get fcmToken => null;
}

/// Controller with injectable Firebase user and no async listener, so the
/// login flow is fully deterministic in tests.
class _LoginTestController extends AuthController {
  _LoginTestController(this.firebaseUser);

  User? firebaseUser;

  @override
  User? get activeFirebaseUser => firebaseUser;

  @override
  bool get shouldInitializeAuthListener => false;

  @override
  Future<void> performFirebaseSignOut() async {}
}

class _ScriptedAuthRepo extends Fake implements IAuthRepository {
  final Queue<Completer<Result<FirebasePrincipal>>> signIns = Queue();

  @override
  Future<Result<FirebasePrincipal>> signInWithEmail({
    required String email,
    required String password,
  }) => signIns.removeFirst().future;
}

/// Sync fake that performs the real gate save with the received ticket and
/// then resolves scripted results. Parking before the save lets tests
/// interleave a newer transition deterministically.
class _GatedRecordingSync extends UserSyncService {
  _GatedRecordingSync({required this.storage})
    : super(
        firebaseAuth: _FakeFirebaseAuth(null),
        datasource: _NeverDatasource(),
        localStorage: storage,
      );

  final _RecordingCredentialStore storage;
  final List<CredentialGate> receivedGates = [];
  final List<int> receivedTickets = [];
  final List<Result<void>> saveResults = [];
  Result<SyncUserResult>? nextResult;
  bool holdBeforeSave = false;
  bool holdReached = false;
  Completer<void>? _release;

  void releaseSave() => _release?.complete();

  @override
  Future<Result<SyncUserResult>> syncUser({
    required String username,
    String? phoneNumber,
    required CredentialGate credentialGate,
    required int ticketGeneration,
    String? termsAcceptedVersion,
  }) async {
    receivedGates.add(credentialGate);
    receivedTickets.add(ticketGeneration);
    if (holdBeforeSave) {
      holdReached = true;
      _release = Completer<void>();
      await _release!.future;
    }
    final save = await credentialGate.saveCredentials(
      ticketGeneration: ticketGeneration,
      accessToken: 'access-$ticketGeneration',
      refreshToken: 'refresh-$ticketGeneration',
    );
    saveResults.add(save);
    if (save.isError) {
      return Result.error(
        save.error ?? 'Credential save failed',
        code: save.errorCode,
      );
    }
    final result = nextResult;
    if (result == null) {
      return Result.error('not configured');
    }
    return result;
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

class _FakeFirebaseAuth extends Fake implements FirebaseAuth {
  _FakeFirebaseAuth(this.user);

  final User? user;

  @override
  User? get currentUser => user;
}
