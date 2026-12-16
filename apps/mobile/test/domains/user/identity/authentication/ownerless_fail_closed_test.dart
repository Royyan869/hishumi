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
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/interceptor_refresh_handler.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/refresh_coordinator.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/refresh_intent_marker.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/request_ownership.dart';

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

class _C1Storage implements ILocalStorageService {
  String? access;
  String? refresh;
  final Map<String, String> secure = {};
  int saveCount = 0;
  _C1Storage({this.access, this.refresh});
  @override
  Future<Result<void>> saveHiShumiCredential(String a, String r) async {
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
    secure[key] = value;
    return Result.success(null);
  }

  @override
  Future<Result<String?>> getSecureString(String key) async =>
      Result.success(secure[key]);

  @override
  Future<Result<bool>> hasHiShumiCredential() async => Result.success(
    access != null &&
        access!.isNotEmpty &&
        refresh != null &&
        refresh!.isNotEmpty,
  );
  @override
  dynamic noSuchMethod(Invocation inv) => super.noSuchMethod(inv);
}

/// Records refresh POSTs, retries, and the Authorization header seen on
/// every ordinary request.
class _C1Adapter implements HttpClientAdapter {
  int refreshCalls = 0;
  int retryCount = 0;
  final List<String> presentedRefreshTokens = [];
  final Map<String, List<String?>> authByPath = {};

  /// When true, anonymous GET /feed succeeds (proves anonymous usability).
  bool feedAnonymousOk = false;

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
      return _json({'success': false}, 401);
    }
    (authByPath[options.path] ??= []).add(
      options.headers['Authorization']?.toString(),
    );
    if (options.extra['hishumi_retry'] == true) {
      retryCount++;
      final auth = options.headers['Authorization']?.toString() ?? '';
      if (auth.contains('new-access-jwt')) {
        return _json({
          'success': true,
          'data': {'ok': true},
        }, 200);
      }
      return _json({'success': false}, 401);
    }
    if (feedAnonymousOk &&
        options.path.contains('/feed') &&
        (options.headers['Authorization'] == null)) {
      return _json({
        'success': true,
        'data': {'items': []},
      }, 200);
    }
    return _json({'success': false}, 401);
  }

  @override
  void close({bool force = false}) {}
}

SessionBinding _binding(String user, int generation) =>
    SessionBinding(userId: user, generation: generation);

/// Wired stack: real coordinator + gate + handler published as the static
/// delegate (production configuration). Tear down resets the static.
class _C1Stack {
  _C1Stack({
    required this.adapter,
    this.generation = 1,
    this.currentBinding,
  }) {
    storage = _C1Storage(access: 'old-access', refresh: 'old-refresh');
    coordinator = RefreshCoordinator();
    gate = CredentialGate(
      storage: storage,
      currentGeneration: () => generation,
    );
    dio =
        Dio(BaseOptions(baseUrl: 'https://example.com'))
          ..httpClientAdapter = adapter
          ..options.validateStatus =
              (s) => s != null && s < 500 && s != 401;
    interceptor = AuthInterceptor(localStorage: storage);
    interceptor.attachDio(dio);
    handler = InterceptorRefreshHandler(
      dio: dio,
      storage: storage,
      coordinator: coordinator,
      gate: gate,
      refreshMarker: RefreshIntentMarker(storage: storage),
      isSessionOwnerCurrent:
          (o) => currentBinding != null && o.binding == currentBinding,
      onDefinitiveExpiry: (o) async {
        expirySignals.add(o);
      },
    );
    AuthInterceptor.ownedRefreshHandler = handler;
    dio.interceptors.add(interceptor);
  }

  final _C1Adapter adapter;
  int generation;
  SessionBinding? currentBinding;
  late final _C1Storage storage;
  late final RefreshCoordinator coordinator;
  late final CredentialGate gate;
  late final Dio dio;
  late final AuthInterceptor interceptor;
  late final InterceptorRefreshHandler handler;
  final List<SessionRefreshOwner> expirySignals = [];
}

Future<DioException> _capture401(Future<Response<dynamic>> Function() call) async {
  try {
    await call();
  } on DioException catch (e) {
    expect(e.response?.statusCode, 401);
    return e;
  }
  fail('expected a 401 DioException');
}

Future<void> _flush() async {
  await Future<void>.delayed(const Duration(milliseconds: 20));
}

/// Stamps [options] exactly as [ApiClient] would at creation time, with the
/// given live binding (null models a transition window / binding-less
/// restore: mode recorded, no owner).
void _stampAtCreation(
  String path,
  String method,
  Options options,
  SessionBinding? liveBinding,
) {
  buildRequestOwnershipStamper(() => liveBinding)(path, method, options);
}

void main() {
  tearDown(() {
    AuthInterceptor.ownedRefreshHandler = null;
    ApiClient.ownershipStamper = null;
  });

  _c1FailClosedGroups();
  _c1ControllerTests();
}

void _c1FailClosedGroups() {
  group('C1-A/B owner-less requests fail closed (no legacy refresh)', () {
    test('owner-less AUTH_REQUIRED 401 produces zero refresh POSTs', () async {
      final adapter = _C1Adapter();
      final stack = _C1Stack(adapter: adapter);
      addTearDown(stack.dio.close);
      final options = Options();
      _stampAtCreation('/users/me', 'GET', options, null);
      expect(options.extra?[RequestOwnershipKeys.authMode],
          HishumiAuthMode.required);
      expect(options.extra?.containsKey(RequestOwnershipKeys.owner), isFalse);

      await _capture401(() => stack.dio.get('/users/me', options: options));
      await _flush();

      expect(adapter.refreshCalls, 0);
      expect(adapter.retryCount, 0);
      expect(adapter.presentedRefreshTokens, isEmpty);
      expect(stack.expirySignals, isEmpty);
      expect(stack.storage.access, 'old-access');
      expect(stack.storage.refresh, 'old-refresh');
    });

    test('owner-less request cannot replay with B\'s token after B logs in',
        () async {
      final adapter = _C1Adapter();
      final stack = _C1Stack(
        adapter: adapter,
        generation: 2,
        currentBinding: _binding('user-b', 2),
      );
      addTearDown(stack.dio.close);
      // B's committed pair is live in storage; the failed request was
      // created without an owner (transition window / binding-less).
      stack.storage.access = 'b-access';
      stack.storage.refresh = 'b-refresh';
      final options = Options();
      _stampAtCreation('/users/me', 'GET', options, null);

      await _capture401(() => stack.dio.get('/users/me', options: options));
      await _flush();

      // The original request carried no Authorization (never attached B's
      // token at dispatch) and nothing was retried or consumed.
      expect(stack.dio, isNotNull);
      final seen = adapter.authByPath['/users/me'] ?? [];
      expect(seen, hasLength(1));
      expect(seen.single, isNull);
      expect(adapter.refreshCalls, 0);
      expect(adapter.retryCount, 0);
      expect(stack.expirySignals, isEmpty);
      expect(stack.storage.access, 'b-access');
      expect(stack.storage.refresh, 'b-refresh');
    });

    test('transition-window request cannot enter autonomous legacy refresh',
        () async {
      final adapter = _C1Adapter();
      final stack = _C1Stack(
        adapter: adapter,
        generation: 2,
        currentBinding: _binding('user-b', 2),
      );
      addTearDown(stack.dio.close);
      // Created while no binding existed; B commits before the 401 lands.
      final options = Options();
      _stampAtCreation('/orders', 'GET', options, null);
      stack.storage.access = 'b-access';
      stack.storage.refresh = 'b-refresh';

      await _capture401(() => stack.dio.get('/orders', options: options));
      await _flush();

      expect(adapter.refreshCalls, 0);
      expect(adapter.presentedRefreshTokens, isEmpty);
      expect(adapter.retryCount, 0);
      expect(stack.expirySignals, isEmpty);
      expect(stack.storage.access, 'b-access');
    });

    test('stale owner fails closed before any coordinator or network use',
        () async {
      final adapter = _C1Adapter();
      final stack = _C1Stack(
        adapter: adapter,
        generation: 2,
        currentBinding: _binding('user-b', 2),
      );
      addTearDown(stack.dio.close);
      final options = Options(
        extra: {
          RequestOwnershipKeys.owner: _binding('user-a', 1),
          RequestOwnershipKeys.authMode: HishumiAuthMode.required,
        },
      );

      await _capture401(() => stack.dio.get('/users/me', options: options));
      await _flush();

      expect(adapter.refreshCalls, 0);
      expect(adapter.retryCount, 0);
      expect(stack.expirySignals, isEmpty);
    });

    test('bootstrap work with a forced owner is refused without refresh',
        () async {
      final adapter = _C1Adapter();
      final stack = _C1Stack(
        adapter: adapter,
        currentBinding: _binding('user-a', 1),
      );
      addTearDown(stack.dio.close);
      // A caller-forced owner on a bootstrap path (logout family): the
      // handler must not refresh bootstrap work even with an owner present.
      final options = Options(
        extra: {
          RequestOwnershipKeys.owner: _binding('user-a', 1),
          RequestOwnershipKeys.authMode: HishumiAuthMode.bootstrap,
        },
      );

      await _capture401(() => stack.dio.post('/auth/logout', options: options));
      await _flush();

      expect(adapter.refreshCalls, 0);
      expect(stack.expirySignals, isEmpty);
    });
  });

  group('C1-B dispatch: no cross-session token attach', () {    test('OPTIONAL_AUTH without owner stays anonymous without borrowing',
        () async {
      final adapter = _C1Adapter()..feedAnonymousOk = true;
      final stack = _C1Stack(adapter: adapter);
      addTearDown(stack.dio.close);
      // A current session exists in storage, but the request has no owner.
      stack.storage.access = 'b-access';
      stack.storage.refresh = 'b-refresh';
      final options = Options();
      _stampAtCreation('/feed', 'GET', options, null);

      final resp = await stack.dio.get('/feed', options: options);

      expect(resp.statusCode, 200);
      final seen = adapter.authByPath['/feed'] ?? [];
      expect(seen, hasLength(1));
      expect(seen.single, isNull);
      expect(adapter.refreshCalls, 0);
    });

    test('bootstrap restore request keeps its live token, gains no owner',
        () async {
      final adapter = _C1Adapter();
      final stack = _C1Stack(adapter: adapter);
      addTearDown(stack.dio.close);
      stack.storage.access = 'boot-access';
      stack.storage.refresh = 'boot-refresh';
      final options = Options(
        extra: {RequestOwnershipKeys.bootstrap: true},
      );
      _stampAtCreation('/users/me', 'GET', options, null);
      expect(options.extra?[RequestOwnershipKeys.authMode],
          HishumiAuthMode.bootstrap);
      expect(options.extra?.containsKey(RequestOwnershipKeys.owner), isFalse);

      await _capture401(() => stack.dio.get('/users/me', options: options));

      // The live token travels (restore validation needs it); no owner means
      // no refresh, no replay, no signal on the 401.
      final seen = adapter.authByPath['/users/me'] ?? [];
      expect(seen.single, contains('boot-access'));
      expect(adapter.refreshCalls, 0);
      expect(adapter.retryCount, 0);
      expect(stack.expirySignals, isEmpty);
    });

    test('required request with a live binding still attaches its token',
        () async {
      final adapter = _C1Adapter();
      final stack = _C1Stack(
        adapter: adapter,
        currentBinding: _binding('user-b', 2),
      );
      addTearDown(stack.dio.close);
      stack.storage.access = 'b-access';
      stack.storage.refresh = 'b-refresh';
      final options = Options();
      _stampAtCreation('/users/me', 'GET', options, _binding('user-b', 2));

      await _capture401(() => stack.dio.get('/users/me', options: options));

      final seen = adapter.authByPath['/users/me'] ?? [];
      expect(seen.single, contains('b-access'));
    });
  });
}

// ---------------------------------------------------------------------------
// Controller-level legacy-expiry proof (C1-C)
// ---------------------------------------------------------------------------

class _C1FirebaseUser extends Fake implements User {
  _C1FirebaseUser(this.uidValue);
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

class _C1FirebaseAuth extends Fake implements FirebaseAuth {
  @override
  Stream<User?> authStateChanges() => const Stream<User?>.empty();
}

class _C1MockDs extends Fake implements UserApiDatasource {}

class _C1Sync extends UserSyncService {
  _C1Sync()
    : super(firebaseAuth: _C1FirebaseAuth(), datasource: _C1MockDs());
  @override
  Future<Result<AuthUser>> getCurrentUser() async => Result.error('not used');
}

class _C1Repo implements IAuthRepository {
  int signOutCalls = 0;
  @override
  Future<Result<void>> signOut() async {
    signOutCalls++;
    return Result.success(null);
  }

  @override
  dynamic noSuchMethod(Invocation i) => super.noSuchMethod(i);
}

class _C1Logger extends Fake implements ILoggerService {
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

class _C1Analytics extends Fake implements IAnalyticsRepository {
  @override
  Future<Result<void>> logEvent(
    String e, {
    Map<String, dynamic>? parameters,
    String? userId,
  }) async => Result.success(null);
}

class _C1Controller extends AuthController {
  _C1Controller({required this.fakeUser});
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

AuthUser _c1User(String id) => AuthUser(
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

void _c1ControllerTests() {  group('C1-C no owner-blind expiry path in production', () {
    test('no unconditional legacy signal is wired by controller build',
        () async {
      final storage = _C1Storage(access: 'a', refresh: 'r');
      final controller = _C1Controller(
        fakeUser: _C1FirebaseUser('uid-b'),
      );
      final container = ProviderContainer(
        overrides: [
          localStorageServiceProvider.overrideWithValue(storage),
          auth_data.authRepositoryProvider.overrideWithValue(_C1Repo()),
          loggerServiceProvider.overrideWithValue(_C1Logger()),
          coreAnalyticsRepositoryProvider.overrideWithValue(_C1Analytics()),
          userSyncServiceProvider.overrideWithValue(_C1Sync()),
          authControllerProvider.overrideWith(() => controller),
        ],
      );
      addTearDown(container.dispose);
      container.read(authControllerProvider.notifier);

      // C1 removed the unconditional legacy wiring: a stale owner-blind
      // signal has no production path to sign out anyone.
      expect(AuthInterceptor.onSessionExpired, isNull);
    });

    test('owner-less 401 under a live B session cannot sign B out', () async {
      final adapter = _C1Adapter();
      final storage = _C1Storage(access: 'a-b', refresh: 'r-b');
      final repo = _C1Repo();
      final apiClient = ApiClient(localStorage: storage);
      apiClient.dio.httpClientAdapter = adapter;
      addTearDown(apiClient.dio.close);
      final controller = _C1Controller(
        fakeUser: _C1FirebaseUser('uid-b'),
      );
      final container = ProviderContainer(
        overrides: [
          localStorageServiceProvider.overrideWithValue(storage),
          auth_data.authRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(_C1Logger()),
          coreAnalyticsRepositoryProvider.overrideWithValue(_C1Analytics()),
          userSyncServiceProvider.overrideWithValue(_C1Sync()),
          apiClientProvider.overrideWithValue(apiClient),
          authControllerProvider.overrideWith(() => controller),
        ],
      );
      addTearDown(container.dispose);
      container.read(authControllerProvider.notifier);
      controller.state = AuthState.authenticated(
        _c1User('user-b'),
        emailVerified: true,
      );
      final ticket = controller.beginTransition();
      expect(controller.commitTransition(ticket, userId: 'user-b'), isTrue);
      expect(
        container.read(sessionBindingProvider)?.userId,
        'user-b',
      );

      // A request that bypasses creation-time stamping (transition window /
      // pre-wiring): no owner, legacy attach of the live token, then 401
      // under the wired delegate.
      try {
        await apiClient.dio.get('/users/me');
        fail('expected a 401 DioException');
      } on DioException catch (e) {
        expect(e.response?.statusCode, 401);
      }
      await _flush();

      // Failed closed: no refresh POST, no replay, no signal — and B's
      // session is fully intact (no sign-out, no credential mutation).
      expect(adapter.refreshCalls, 0);
      expect(adapter.retryCount, 0);
      expect(repo.signOutCalls, 0);
      expect(controller.state, isA<AuthStateAuthenticated>());
      expect(storage.access, 'a-b');
      expect(storage.refresh, 'r-b');
      expect(
        container.read(sessionBindingProvider)?.userId,
        'user-b',
      );
    });
  });
}
