import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/interceptors/auth_interceptor.dart';
import 'package:hishumi/core/api/request_ownership_metadata.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_local_storage_service.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart'
    show SessionBinding;
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/credential_gate.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/interceptor_refresh_handler.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/refresh_coordinator.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/refresh_intent_marker.dart';

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

class FakeStorage implements ILocalStorageService {
  String? access;
  String? refresh;
  final Map<String, String> secure = {};
  int saveCount = 0;
  int clearCount = 0;
  int markerWrites = 0;
  bool failSave = false;
  bool failMarkerWrite = false;
  bool failMarkerRead = false;

  /// Test hook invoked at the start of every pair save (before mutation),
  /// so tests can interleave generation changes or gate-queue competitors.
  Future<void> Function(String access, String refresh)?
  onSaveHiShumiCredential;

  FakeStorage({this.access, this.refresh});

  @override
  Future<Result<void>> saveHiShumiCredential(String a, String r) async {
    await onSaveHiShumiCredential?.call(a, r);
    if (failSave) return Result.error('save failed');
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
    clearCount++;
    return Result.success(null);
  }

  @override
  Future<Result<void>> setSecureString(String key, String value) async {
    if (failMarkerWrite) return Result.error('secure write failed');
    if (key == RefreshIntentMarker.markerKey) markerWrites++;
    secure[key] = value;
    return Result.success(null);
  }

  @override
  Future<Result<String?>> getSecureString(String key) async {
    if (failMarkerRead && key == RefreshIntentMarker.markerKey) {
      return Result.error('marker read failed');
    }
    return Result.success(secure[key]);
  }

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

/// Mock backend: protected endpoints 401 unless retried with the new access
/// token; /auth/refresh behavior is scripted per test.
class MockAuthAdapter implements HttpClientAdapter {
  int refreshCalls = 0;
  int retryCount = 0;
  int original401Count = 0;
  final List<String> presentedRefreshTokens = [];
  final Completer<void> refreshEntered = Completer<void>();

  String newAccess = 'new-access-jwt';
  String newRefresh = 'new-refresh-token';

  /// When set, blocks every refresh POST until completed.
  Completer<void>? refreshGate;

  /// Overrides the refresh response. Defaults to a successful rotation.
  Future<ResponseBody> Function(RequestOptions options)? refreshBehavior;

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
      if (!refreshEntered.isCompleted) refreshEntered.complete();
      presentedRefreshTokens.add(
        (options.data as Map?)?['refresh_token']?.toString() ?? '',
      );
      final behavior = refreshBehavior;
      if (behavior != null) return behavior(options);
      final gate = refreshGate;
      if (gate != null) await gate.future;
      return _json({
        'success': true,
        'data': {
          'access_token': newAccess,
          'refresh_token': newRefresh,
        },
      }, 200);
    }
    if (options.extra['hishumi_retry'] == true) {
      retryCount++;
      final auth = options.headers['Authorization']?.toString() ?? '';
      if (auth.contains(newAccess)) {
        return _json({
          'success': true,
          'data': {'ok': true},
        }, 200);
      }
      return _json({'success': false}, 401);
    }
    original401Count++;
    return _json({'success': false}, 401);
  }

  @override
  void close({bool force = false}) {}
}

SessionBinding _binding(String user, int generation) =>
    SessionBinding(userId: user, generation: generation);

/// Generation used by standalone boot tests: no transition ever occurs, so
/// the entry-captured ticket always matches the live generation.
const int _bootGeneration = 0;

/// Production gate wiring for standalone boot tests: a real CredentialGate
/// over the fake storage, observing a fixed generation.
CredentialGate _bootGate(FakeStorage storage) => CredentialGate(
  storage: storage,
  currentGeneration: () => _bootGeneration,
);

/// One wired stack: interceptor + owned-refresh handler + real coordinator +
/// real gate, with controllable session currency.
class Stack {
  Stack({
    required this.adapter,
    this.generation = 1,
    this.currentBinding,
    this.acquireTimeout = const Duration(seconds: 30),
    bool Function(SessionRefreshOwner)? validity,
  }) {
    storage = FakeStorage(access: 'old-access', refresh: 'old-refresh');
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
    final isCurrent =
        validity ??
        ((SessionRefreshOwner o) =>
            currentBinding != null && o.binding == currentBinding);
    handler = InterceptorRefreshHandler(
      dio: dio,
      storage: storage,
      coordinator: coordinator,
      gate: gate,
      refreshMarker: RefreshIntentMarker(storage: storage),
      isSessionOwnerCurrent: isCurrent,
      onDefinitiveExpiry: (o) async {
        expirySignals.add(o);
      },
      acquireTimeout: acquireTimeout,
    );
    AuthInterceptor.ownedRefreshHandler = handler;
    dio.interceptors.add(interceptor);
  }

  final MockAuthAdapter adapter;
  int generation;
  SessionBinding? currentBinding;
  final Duration acquireTimeout;
  late final FakeStorage storage;
  late final RefreshCoordinator coordinator;
  late final CredentialGate gate;
  late final Dio dio;
  late final AuthInterceptor interceptor;
  late final InterceptorRefreshHandler handler;
  final List<SessionRefreshOwner> expirySignals = [];

  Future<Response<dynamic>> ownedGet(SessionBinding owner) => dio.get(
    '/api/v1/users/me',
    options: Options(
      extra: {RequestOwnershipKeys.owner: owner},
    ),
  );

  Future<Response<dynamic>> plainGet() => dio.get('/api/v1/users/me');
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

Future<void> _flushSignals() async {
  await Future<void>.delayed(const Duration(milliseconds: 20));
}

void main() {
  setUp(() {
    AuthInterceptor.resetSessionExpiryGuard();
  });
  tearDown(() {
    AuthInterceptor.ownedRefreshHandler = null;
  });

  group('owned 401: original-request ownership (R1.2-B)', () {
    test('stale binding fails closed: no refresh, no replay, no signal',
        () async {
      final adapter = MockAuthAdapter();
      final stack = Stack(
        adapter: adapter,
        generation: 2,
        currentBinding: _binding('user-a', 2),
      );
      addTearDown(stack.dio.close);

      await _capture401(() => stack.ownedGet(_binding('user-a', 1)));
      await _flushSignals();

      expect(adapter.refreshCalls, 0);
      expect(adapter.retryCount, 0);
      expect(stack.expirySignals, isEmpty);
      expect(stack.storage.access, 'old-access');
      expect(stack.storage.refresh, 'old-refresh');
    });

    test('stale owner upfront never reaches the coordinator even when the '
        'server would reject', () async {
      final adapter = MockAuthAdapter()
        ..refreshBehavior = (options) =>
            Future.value(MockAuthAdapter._json({'success': false}, 401));
      final stack = Stack(
        adapter: adapter,
        generation: 2,
        currentBinding: _binding('user-a', 2),
      );
      addTearDown(stack.dio.close);

      await _capture401(() => stack.ownedGet(_binding('user-a', 1)));
      await _flushSignals();

      expect(adapter.refreshCalls, 0);
      expect(stack.expirySignals, isEmpty);
    });

    test('missing owner fails closed when wired: zero POSTs, no legacy '
        'refresh, no replay, no signal', () async {
      final adapter = MockAuthAdapter();
      final stack = Stack(adapter: adapter);
      addTearDown(stack.dio.close);

      await _capture401(() => stack.plainGet());
      await _flushSignals();

      expect(adapter.refreshCalls, 0);
      expect(adapter.retryCount, 0);
      expect(stack.expirySignals, isEmpty);
      expect(stack.storage.access, 'old-access');
      expect(stack.storage.refresh, 'old-refresh');
    });

    test('same-owner concurrent 401s consume once and both replay', () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);

      final results = await Future.wait([
        stack.ownedGet(owner),
        stack.ownedGet(owner),
      ]);

      expect(adapter.refreshCalls, 1);
      expect(adapter.retryCount, 2);
      expect(results[0].statusCode, 200);
      expect(results[1].statusCode, 200);
      expect(stack.expirySignals, isEmpty);
    });

    test('different owners serialize: newcomer refreshes only its own turn',
        () async {
      final adapter = MockAuthAdapter()..refreshGate = Completer<void>();
      final ownerA = _binding('user-a', 1);
      final ownerB = _binding('user-b', 2);
      final stack = Stack(
        adapter: adapter,
        generation: 1,
        currentBinding: ownerA,
      );
      addTearDown(stack.dio.close);

      final futureA = stack.ownedGet(ownerA);
      await adapter.refreshEntered.future.timeout(const Duration(seconds: 5));
      // Account B logs in while A's refresh is in flight: B parks behind
      // A's lease and must not join A's credentials or result.
      stack.generation = 2;
      stack.currentBinding = ownerB;
      stack.storage.access = 'b-access';
      stack.storage.refresh = 'b-refresh';
      final futureB = stack.ownedGet(ownerB);
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(adapter.refreshCalls, 1);

      adapter.refreshGate!.complete();
      // A consumed only its own token (read while current); its replacement
      // cannot overwrite the newer era, so A propagates without replay.
      await _capture401(() => futureA);
      await _flushSignals();
      // B proceeds on its own turn with its own credentials.
      final respB = await futureB;

      expect(adapter.refreshCalls, 2);
      expect(adapter.presentedRefreshTokens, ['old-refresh', 'b-refresh']);
      expect(respB.statusCode, 200);
      expect(adapter.retryCount, 1);
      expect(stack.storage.access, 'new-access-jwt');
      expect(stack.storage.refresh, 'new-refresh-token');
      expect(stack.expirySignals, isEmpty);
    });

    test('waiter timeout cannot bypass the active lease', () async {
      final adapter = MockAuthAdapter()..refreshGate = Completer<void>();
      final ownerA = _binding('user-a', 1);
      final ownerB = _binding('user-b', 2);
      final stack = Stack(
        adapter: adapter,
        validity: (_) => true,
        currentBinding: ownerB,
        acquireTimeout: const Duration(milliseconds: 5),
      );
      addTearDown(stack.dio.close);

      final futureA = stack.ownedGet(ownerA);
      await adapter.refreshEntered.future.timeout(const Duration(seconds: 5));
      await _capture401(() => stack.ownedGet(ownerB));

      expect(adapter.refreshCalls, 1);
      adapter.refreshGate!.complete();
      final respA = await futureA;
      expect(respA.statusCode, 200);
      // The timed-out waiter never initiated a competing POST.
      expect(adapter.refreshCalls, 1);
    });
  });

  group('settlement mapping: fail closed, never retry a consumed token',
      () {
    test('persistence failure: no replay, consumed token not retried',
        () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);
      stack.storage.failSave = true;

      await _capture401(() => stack.ownedGet(owner));
      await _flushSignals();

      expect(adapter.refreshCalls, 1);
      expect(adapter.retryCount, 0);
      expect(stack.expirySignals, isEmpty);
      expect(stack.storage.access, 'old-access');

      // R2-c: the same token on this stack is now blocked from a second
      // POST by its own recorded intent. The single-attempt mapping is
      // asserted on a fresh stack (marker absent) instead.
      final blocked = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      expect(blocked, RefreshSettlement.failedBeforePost);

      final fresh = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(fresh.dio.close);
      fresh.storage.failSave = true;
      final settlement = await fresh.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      expect(
        settlement,
        RefreshSettlement.postConsumedButPersistenceFailed,
      );
    });

    test('transport failure (500): keep credentials, no retry, no signal',
        () async {
      final adapter = MockAuthAdapter()
        ..refreshBehavior = (options) =>
            Future.value(MockAuthAdapter._json({'error': 'down'}, 500));
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);

      await _capture401(() => stack.ownedGet(owner));
      await _flushSignals();

      expect(adapter.refreshCalls, 1);
      expect(adapter.retryCount, 0);
      expect(stack.expirySignals, isEmpty);
      expect(stack.storage.access, 'old-access');
      expect(stack.storage.refresh, 'old-refresh');

      // R2-c: the same token on this stack is now blocked from a second
      // POST by its own recorded intent. The single-attempt mapping is
      // asserted on a fresh stack (marker absent) instead.
      final blocked = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      expect(blocked, RefreshSettlement.failedBeforePost);

      final fresh = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(fresh.dio.close);
      final settlement = await fresh.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      expect(settlement, RefreshSettlement.postOutcomeUnknown);
    });

    test('definitive rejection (401): expiry signal carries the owner, '
        'no replay', () async {
      final adapter = MockAuthAdapter()
        ..refreshBehavior = (options) =>
            Future.value(MockAuthAdapter._json({'success': false}, 401));
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);

      await _capture401(() => stack.ownedGet(owner));
      await _flushSignals();

      expect(adapter.refreshCalls, 1);
      expect(adapter.retryCount, 0);
      expect(stack.expirySignals, hasLength(1));
      expect(stack.expirySignals.single.binding, owner);

      // R2-c: the same token on this stack is now blocked from a second
      // POST by its own recorded intent. The single-attempt mapping is
      // asserted on a fresh stack (marker absent) instead.
      final blocked = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      expect(blocked, RefreshSettlement.failedBeforePost);

      final fresh = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(fresh.dio.close);
      final settlement = await fresh.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      expect(settlement, RefreshSettlement.postOutcomeUnknown);
    });

    test('malformed payload: no signal, token never retried', () async {
      final adapter = MockAuthAdapter()
        ..refreshBehavior = (options) => Future.value(
          MockAuthAdapter._json({
            'success': true,
            'data': {'unexpected': 'shape'},
          }, 200),
        );
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);

      await _capture401(() => stack.ownedGet(owner));
      await _flushSignals();

      expect(adapter.refreshCalls, 1);
      expect(adapter.retryCount, 0);
      expect(stack.expirySignals, isEmpty);

      // R2-c: the same token on this stack is now blocked from a second
      // POST by its own recorded intent. The single-attempt mapping is
      // asserted on a fresh stack (marker absent) instead.
      final blocked = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      expect(blocked, RefreshSettlement.failedBeforePost);

      final fresh = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(fresh.dio.close);
      final settlement = await fresh.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      expect(settlement, RefreshSettlement.postOutcomeUnknown);
    });

    test('success=false envelope: rejection signal, no retry', () async {
      final adapter = MockAuthAdapter()
        ..refreshBehavior = (options) => Future.value(
          MockAuthAdapter._json({
            'success': false,
            'error': {'message': 'invalid_grant'},
          }, 200),
        );
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      await _flushSignals();

      expect(settlement, RefreshSettlement.postOutcomeUnknown);
      expect(stack.expirySignals, hasLength(1));
    });

    test('missing refresh token: failedBeforePost, no POST issued', () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);
      stack.storage.refresh = null;

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );

      expect(settlement, RefreshSettlement.failedBeforePost);
      expect(adapter.refreshCalls, 0);
      expect(stack.expirySignals, isEmpty);
    });

    test('owner stale before POST: nothing issued, nothing signaled',
        () async {
      final adapter = MockAuthAdapter();
      final stack = Stack(
        adapter: adapter,
        generation: 2,
        currentBinding: _binding('user-a', 2),
      );
      addTearDown(stack.dio.close);

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(_binding('user-a', 1)),
      );

      expect(settlement, RefreshSettlement.ownerBecameStale);
      expect(adapter.refreshCalls, 0);
      expect(stack.expirySignals, isEmpty);
    });

    test('generation bump mid-flight: no save over newer credentials, '
        'no clear, no signal', () async {
      final adapter = MockAuthAdapter()..refreshGate = Completer<void>();
      final ownerA = _binding('user-a', 1);
      final stack = Stack(
        adapter: adapter,
        generation: 1,
        currentBinding: ownerA,
      );
      addTearDown(stack.dio.close);

      final future = stack.ownedGet(ownerA);
      await adapter.refreshEntered.future.timeout(const Duration(seconds: 5));
      // Account B logs in while A's refresh is in flight: newer era owns
      // the storage now.
      stack.generation = 2;
      stack.currentBinding = _binding('user-b', 2);
      stack.storage.access = 'b-access';
      stack.storage.refresh = 'b-refresh';
      adapter.refreshGate!.complete();

      await _capture401(() => future);
      await _flushSignals();

      expect(adapter.retryCount, 0);
      expect(stack.storage.access, 'b-access');
      expect(stack.storage.refresh, 'b-refresh');
      expect(stack.expirySignals, isEmpty);
    });

    test('expiry signal skipped when the owner goes stale before the '
        'rejection lands', () async {
      final gate = Completer<void>();
      var current = true;
      final adapter = MockAuthAdapter()
        ..refreshBehavior = (options) async {
          await gate.future;
          return MockAuthAdapter._json({'success': false}, 401);
        };
      final owner = _binding('user-a', 1);
      final stack = Stack(
        adapter: adapter,
        validity: (_) => current,
        currentBinding: owner,
      );
      addTearDown(stack.dio.close);

      final future = stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      await adapter.refreshEntered.future.timeout(const Duration(seconds: 5));
      current = false;
      gate.complete();

      expect(await future, RefreshSettlement.postOutcomeUnknown);
      await _flushSignals();
      expect(stack.expirySignals, isEmpty);
    });
  });

  group('boot refresh through the shared coordinator (R1.2-C)', () {
    test('success persists + verifies inside the boot lease', () async {
      final storage = FakeStorage(access: 'old', refresh: 'boot-refresh');
      var postCalls = 0;
      final coordinator = RefreshCoordinator();

      final settlement = await runBootRefresh(
        coordinator: coordinator,
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: _bootGate(storage),
        bootTicketGeneration: _bootGeneration,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (token) async {
          postCalls++;
          expect(token, 'boot-refresh');
          return (accessToken: 'boot-access', refreshToken: 'boot-refresh-2');
        },
      );

      expect(settlement, RefreshSettlement.completedAndVerified);
      expect(postCalls, 1);
      expect(storage.access, 'boot-access');
      expect(storage.refresh, 'boot-refresh-2');
      // The lease released: the coordinator is usable afterwards.
      final next = await coordinator.acquire(
        owner: SessionRefreshOwner(_binding('u', 1)),
        isOwnerCurrent: (_) => true,
      );
      expect(next, isA<OwnLease>());
      (next as OwnLease).lease.settle(RefreshSettlement.completedAndVerified);
    });

    test('missing refresh token: failedBeforePost, no POST', () async {
      final storage = FakeStorage(access: 'old', refresh: null);
      var postCalls = 0;

      final settlement = await runBootRefresh(
        coordinator: RefreshCoordinator(),
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: _bootGate(storage),
        bootTicketGeneration: _bootGeneration,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (_) async {
          postCalls++;
          return (accessToken: 'x', refreshToken: 'y');
        },
      );

      expect(settlement, RefreshSettlement.failedBeforePost);
      expect(postCalls, 0);
    });

    test('rejected POST: postOutcomeUnknown, storage untouched', () async {
      final storage = FakeStorage(access: 'old', refresh: 'boot-refresh');

      final settlement = await runBootRefresh(
        coordinator: RefreshCoordinator(),
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: _bootGate(storage),
        bootTicketGeneration: _bootGeneration,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (_) async => null,
      );

      expect(settlement, RefreshSettlement.postOutcomeUnknown);
      expect(storage.access, 'old');
      expect(storage.refresh, 'boot-refresh');
    });

    test('save failure after consumption: fail closed', () async {
      final storage = FakeStorage(access: 'old', refresh: 'boot-refresh')
        ..failSave = true;

      final settlement = await runBootRefresh(
        coordinator: RefreshCoordinator(),
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: _bootGate(storage),
        bootTicketGeneration: _bootGeneration,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (_) async =>
            (accessToken: 'boot-access', refreshToken: 'boot-refresh-2'),
      );

      expect(settlement, RefreshSettlement.postConsumedButPersistenceFailed);
    });

    test('stale boot owner: no POST, fails exactly like no credentials',
        () async {
      final storage = FakeStorage(access: 'old', refresh: 'boot-refresh');
      var postCalls = 0;

      final settlement = await runBootRefresh(
        coordinator: RefreshCoordinator(),
        isBootCurrent: (_) => false,
        storage: storage,
        credentialGate: _bootGate(storage),
        bootTicketGeneration: _bootGeneration,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (_) async {
          postCalls++;
          return (accessToken: 'x', refreshToken: 'y');
        },
      );

      expect(settlement, RefreshSettlement.failedBeforePost);
      expect(postCalls, 0);
      expect(storage.refresh, 'boot-refresh');
    });

    test('session lease blocks boot: no concurrent consumption', () async {
      final storage = FakeStorage(access: 'old', refresh: 'boot-refresh');
      final coordinator = RefreshCoordinator();
      var postCalls = 0;

      final sessionClaim = await coordinator.acquire(
        owner: SessionRefreshOwner(_binding('user-a', 1)),
        isOwnerCurrent: (_) => true,
      );
      expect(sessionClaim, isA<OwnLease>());

      final settlement = await runBootRefresh(
        coordinator: coordinator,
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: _bootGate(storage),
        bootTicketGeneration: _bootGeneration,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (_) async {
          postCalls++;
          return (accessToken: 'x', refreshToken: 'y');
        },
        waitTimeout: const Duration(milliseconds: 5),
      );

      expect(settlement, RefreshSettlement.failedBeforePost);
      expect(postCalls, 0);

      (sessionClaim as OwnLease).lease.settle(
        RefreshSettlement.completedAndVerified,
      );
      final retry = await runBootRefresh(
        coordinator: coordinator,
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: _bootGate(storage),
        bootTicketGeneration: _bootGeneration,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (_) async {
          postCalls++;
          return (accessToken: 'x', refreshToken: 'y');
        },
      );
      expect(retry, RefreshSettlement.completedAndVerified);
      expect(postCalls, 1);
    });

    test('boot lease is held through persistence: waiter observes only the '
        'settlement, never partial state', () async {
      final storage = FakeStorage(access: 'old', refresh: 'boot-refresh');
      final coordinator = RefreshCoordinator();
      final postGate = Completer<void>();
      var sessionGranted = false;

      final bootFuture = runBootRefresh(
        coordinator: coordinator,
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: _bootGate(storage),
        bootTicketGeneration: _bootGeneration,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (token) async {
          await postGate.future;
          return (
            accessToken: 'boot-access-$token',
            refreshToken: 'boot-refresh-2'
          );
        },
      );
      // A session refresh arriving mid-boot parks behind the boot lease.
      final waiter = coordinator
          .acquire(
            owner: SessionRefreshOwner(_binding('user-a', 1)),
            isOwnerCurrent: (_) => true,
          )
          .then((claim) {
            sessionGranted = true;
            return claim;
          });
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(sessionGranted, isFalse);

      postGate.complete();
      expect(await bootFuture, RefreshSettlement.completedAndVerified);
      final waiterClaim = await waiter;
      expect(sessionGranted, isTrue);
      expect(waiterClaim, isA<OwnLease>());
      (waiterClaim as OwnLease).lease.settle(
        RefreshSettlement.completedAndVerified,
      );
    });

    test('boot and interceptor cannot double-consume the same token',
        () async {
      final adapter = MockAuthAdapter();
      final ownerA = _binding('user-a', 1);
      final stack = Stack(
        adapter: adapter,
        validity: (_) => true,
        currentBinding: ownerA,
      );
      addTearDown(stack.dio.close);

      // Boot owns the coordinator lease with a blocked POST.
      final bootGate = Completer<void>();
      final bootFuture = runBootRefresh(
        coordinator: stack.coordinator,
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: stack.storage,
        credentialGate: stack.gate,
        bootTicketGeneration: stack.generation,
        refreshMarker: RefreshIntentMarker(storage: stack.storage),
        postRefresh: (token) async {
          await bootGate.future;
          return (accessToken: 'boot-access', refreshToken: 'boot-next');
        },
      );
      await Future<void>.delayed(const Duration(milliseconds: 20));

      // An interceptor 401 for the same stored token parks: no second POST.
      final intercepted = stack.ownedGet(ownerA);
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(adapter.refreshCalls, 0);

      bootGate.complete();
      expect(await bootFuture, RefreshSettlement.completedAndVerified);

      // The interceptor proceeds after the boot lease releases and consumes
      // the rotated token exactly once.
      final resp = await intercepted;
      expect(resp.statusCode, 200);
      expect(adapter.refreshCalls, 1);
      expect(adapter.presentedRefreshTokens.single, 'boot-next');
    });
  });

  group('R2-b marker write ordering (owned refresh)', () {
    String? markerTokenOf(FakeStorage storage) {
      final raw = storage.secure[RefreshIntentMarker.markerKey];
      if (raw == null) return null;
      final decoded = jsonDecode(raw) as Map<String, dynamic>;
      return decoded['token'] as String?;
    }

    test('marker is written before POST with the exact POSTed token',
        () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);

      await stack.ownedGet(owner);

      expect(adapter.refreshCalls, 1);
      expect(adapter.presentedRefreshTokens, ['old-refresh']);
      expect(stack.storage.markerWrites, 1);
      expect(markerTokenOf(stack.storage), 'old-refresh');
    });

    test('marker write failure prevents the refresh POST', () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);
      stack.storage.failMarkerWrite = true;

      await _capture401(() => stack.ownedGet(owner));
      await _flushSignals();

      expect(adapter.refreshCalls, 0);
      expect(adapter.retryCount, 0);
      expect(stack.expirySignals, isEmpty);
      expect(stack.storage.access, 'old-access');
      expect(stack.storage.refresh, 'old-refresh');

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      expect(settlement, RefreshSettlement.failedBeforePost);
    });

    test('stale owner writes no marker and issues no POST', () async {
      final adapter = MockAuthAdapter();
      final stack = Stack(
        adapter: adapter,
        generation: 2,
        currentBinding: _binding('user-a', 2),
      );
      addTearDown(stack.dio.close);

      await _capture401(() => stack.ownedGet(_binding('user-a', 1)));
      await _flushSignals();

      expect(adapter.refreshCalls, 0);
      expect(stack.storage.markerWrites, 0);
      expect(
        stack.storage.secure.containsKey(RefreshIntentMarker.markerKey),
        isFalse,
      );
      expect(stack.expirySignals, isEmpty);
    });

    test('padded stored token is rejected without marker write or POST',
        () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);
      stack.storage.refresh = '  old-refresh  ';

      await _capture401(() => stack.ownedGet(owner));
      await _flushSignals();

      expect(adapter.refreshCalls, 0);
      expect(stack.storage.markerWrites, 0);
      expect(
        stack.storage.secure.containsKey(RefreshIntentMarker.markerKey),
        isFalse,
      );

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      expect(settlement, RefreshSettlement.failedBeforePost);
    });

    test('new owner overwrites the marker with its own exact token', () async {
      final adapter = MockAuthAdapter()..refreshGate = Completer<void>();
      final ownerA = _binding('user-a', 1);
      final ownerB = _binding('user-b', 2);
      final stack = Stack(
        adapter: adapter,
        generation: 1,
        currentBinding: ownerA,
      );
      addTearDown(stack.dio.close);

      final futureA = stack.ownedGet(ownerA);
      await adapter.refreshEntered.future.timeout(const Duration(seconds: 5));
      // B logs in while A's refresh is blocked: B parks, then proceeds
      // on its own turn with its own token.
      stack.generation = 2;
      stack.currentBinding = ownerB;
      stack.storage.access = 'b-access';
      stack.storage.refresh = 'b-refresh';
      final futureB = stack.ownedGet(ownerB);
      adapter.refreshGate!.complete();

      await _capture401(() => futureA);
      final respB = await futureB;
      expect(respB.statusCode, 200);
      expect(adapter.presentedRefreshTokens, ['old-refresh', 'b-refresh']);
      // One marker write per refresh POST, holding the exact token each
      // POST consumed: A never adopts B's token or result and vice versa.
      expect(stack.storage.markerWrites, 2);
      expect(markerTokenOf(stack.storage), 'b-refresh');
    });

    test('marker persists the consumed-suspect token when POST outcome is '
        'unknown', () async {
      final adapter = MockAuthAdapter()
        ..refreshBehavior = (options) =>
            Future.value(MockAuthAdapter._json({'error': 'down'}, 500));
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);

      await _capture401(() => stack.ownedGet(owner));
      await _flushSignals();

      expect(adapter.refreshCalls, 1);
      expect(adapter.retryCount, 0);
      expect(markerTokenOf(stack.storage), 'old-refresh');
    });
  });

  group('R2-c runtime outcome protection (explicit-token inspection)', () {
    String? markerTokenOf(FakeStorage storage) {
      final raw = storage.secure[RefreshIntentMarker.markerKey];
      if (raw == null) return null;
      final decoded = jsonDecode(raw) as Map<String, dynamic>;
      return decoded['token'] as String?;
    }

    Future<void> recordMarker(FakeStorage storage, String token) async {
      final recorded = await RefreshIntentMarker(
        storage: storage,
      ).recordIntent(refreshToken: token);
      expect(recorded.isError, isFalse);
    }

    test('marker match blocks the POST with failedBeforePost', () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);
      await recordMarker(stack.storage, 'old-refresh');

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );

      expect(settlement, RefreshSettlement.failedBeforePost);
      expect(adapter.refreshCalls, 0);
    });

    test('match blocks end-to-end: 401 propagates, no POST, no retry',
        () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);
      await recordMarker(stack.storage, 'old-refresh');

      await _capture401(() => stack.ownedGet(owner));
      await _flushSignals();

      expect(adapter.refreshCalls, 0);
      expect(adapter.retryCount, 0);
    });

    test('sequential unknown outcome is not retried: second attempt blocked',
        () async {
      final adapter = MockAuthAdapter()
        ..refreshBehavior = (options) =>
            Future.value(MockAuthAdapter._json({'error': 'down'}, 500));
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);

      // First attempt: transport failure, consumption unknowable.
      final first = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      expect(first, RefreshSettlement.postOutcomeUnknown);
      expect(adapter.refreshCalls, 1);
      expect(stack.storage.refresh, 'old-refresh');

      // Second attempt for the same token: marker matches, no second POST.
      final second = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      expect(second, RefreshSettlement.failedBeforePost);
      expect(adapter.refreshCalls, 1);
      expect(adapter.presentedRefreshTokens, ['old-refresh']);
    });

    test('corrupt marker blocks the POST', () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);
      stack.storage.secure[RefreshIntentMarker.markerKey] = 'not-json{{{';

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );

      expect(settlement, RefreshSettlement.failedBeforePost);
      expect(adapter.refreshCalls, 0);
    });

    test('marker storage read failure blocks the POST', () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);
      await recordMarker(stack.storage, 'old-refresh');
      stack.storage.failMarkerRead = true;

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );

      expect(settlement, RefreshSettlement.failedBeforePost);
      expect(adapter.refreshCalls, 0);
    });

    test('mismatch allows the existing refresh flow', () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);
      await recordMarker(stack.storage, 'unrelated-token');

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );

      expect(settlement, RefreshSettlement.completedAndVerified);
      expect(adapter.refreshCalls, 1);
      expect(adapter.presentedRefreshTokens, ['old-refresh']);
      expect(stack.storage.refresh, 'new-refresh-token');
    });

    test('absent marker allows the existing refresh flow', () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);

      expect(
        stack.storage.secure.containsKey(RefreshIntentMarker.markerKey),
        isFalse,
      );
      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );

      expect(settlement, RefreshSettlement.completedAndVerified);
      expect(adapter.refreshCalls, 1);
    });

    test('inspected, recorded, and POSTed token are identical', () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);
      await recordMarker(stack.storage, 'unrelated-token');

      await stack.handler.executeOwnedRefresh(SessionRefreshOwner(owner));

      // The POST carried the stored token, and the marker now snapshots
      // that same token: one value flowed through inspect, record, POST.
      expect(adapter.presentedRefreshTokens, ['old-refresh']);
      expect(markerTokenOf(stack.storage), 'old-refresh');
    });

    test('owner stale across inspection prevents the POST', () async {
      final adapter = MockAuthAdapter();
      var calls = 0;
      final owner = _binding('user-a', 1);
      final stack = Stack(
        adapter: adapter,
        validity: (_) {
          calls++;
          return calls <= 2;
        },
        currentBinding: owner,
      );
      addTearDown(stack.dio.close);

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );

      expect(settlement, RefreshSettlement.ownerBecameStale);
      expect(adapter.refreshCalls, 0);
      expect(stack.storage.markerWrites, 0);
    });

    test('blocked inspection mutates no credentials', () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);
      await recordMarker(stack.storage, 'old-refresh');

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );

      expect(settlement, RefreshSettlement.failedBeforePost);
      expect(stack.storage.access, 'old-access');
      expect(stack.storage.refresh, 'old-refresh');
      expect(stack.storage.saveCount, 0);
      expect(stack.storage.clearCount, 0);
    });

    test('blocked inspection emits no expiry signal', () async {
      final adapter = MockAuthAdapter()
        ..refreshBehavior = (options) =>
            Future.value(MockAuthAdapter._json({'success': false}, 401));
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);
      await recordMarker(stack.storage, 'old-refresh');

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );
      await _flushSignals();

      expect(settlement, RefreshSettlement.failedBeforePost);
      expect(adapter.refreshCalls, 0);
      expect(stack.expirySignals, isEmpty);
    });

    test('successful refresh and verification behavior is intact', () async {
      final adapter = MockAuthAdapter();
      final owner = _binding('user-a', 1);
      final stack = Stack(adapter: adapter, currentBinding: owner);
      addTearDown(stack.dio.close);

      final settlement = await stack.handler.executeOwnedRefresh(
        SessionRefreshOwner(owner),
      );

      expect(settlement, RefreshSettlement.completedAndVerified);
      expect(stack.storage.access, 'new-access-jwt');
      expect(stack.storage.refresh, 'new-refresh-token');
      expect(stack.storage.saveCount, 1);
      expect(markerTokenOf(stack.storage), 'old-refresh');
    });
  });

  group('R2-d gated boot credential mutation', () {
    test('boot save with the entry-captured generation succeeds', () async {
      final storage = FakeStorage(access: 'old', refresh: 'boot-refresh');
      var generation = 0;
      final gate = CredentialGate(
        storage: storage,
        currentGeneration: () => generation,
      );

      final settlement = await runBootRefresh(
        coordinator: RefreshCoordinator(),
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: gate,
        bootTicketGeneration: 0,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (_) async =>
            (accessToken: 'boot-access', refreshToken: 'boot-refresh-2'),
      );

      expect(settlement, RefreshSettlement.completedAndVerified);
      expect(storage.access, 'boot-access');
      expect(storage.refresh, 'boot-refresh-2');
    });

    test('entry-captured ticket is used: a fresher generation refuses the '
        'save even though boot was current at POST time', () async {
      final storage = FakeStorage(access: 'old', refresh: 'boot-refresh');
      var generation = 0;
      final gate = CredentialGate(
        storage: storage,
        currentGeneration: () => generation,
      );

      // A concurrent login commits between the boot POST and the gated
      // save. Boot ownership stays artificially current so the test proves
      // the *ticket* refuses the write — a freshly re-read generation
      // would have adopted the newer era and overwritten it.
      final settlement = await runBootRefresh(
        coordinator: RefreshCoordinator(),
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: gate,
        bootTicketGeneration: 0,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (token) async {
          generation = 1;
          return (accessToken: 'boot-access', refreshToken: 'boot-refresh-2');
        },
      );

      expect(settlement, RefreshSettlement.ownerBecameStale);
      expect(storage.access, 'old');
      expect(storage.refresh, 'boot-refresh');
    });

    test('generation change during the gated write cannot verify success',
        () async {
      final storage = FakeStorage(access: 'old', refresh: 'boot-refresh');
      var generation = 0;
      final gate = CredentialGate(
        storage: storage,
        currentGeneration: () => generation,
      );
      // A transition lands inside the physical storage write: the write
      // finishes (accepted in-flight residual) but the gate marks the
      // result stale, so boot must not claim a verified success.
      storage.onSaveHiShumiCredential = (a, r) async {
        generation = 1;
      };

      final settlement = await runBootRefresh(
        coordinator: RefreshCoordinator(),
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: gate,
        bootTicketGeneration: 0,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (_) async =>
            (accessToken: 'boot-access', refreshToken: 'boot-refresh-2'),
      );

      expect(settlement, RefreshSettlement.ownerBecameStale);
      expect(settlement, isNot(RefreshSettlement.completedAndVerified));
    });

    test('stale ticket from a superseded restore never mutates storage',
        () async {
      final storage = FakeStorage(access: 'old', refresh: 'boot-refresh');
      var postCalls = 0;
      final gate = CredentialGate(
        storage: storage,
        currentGeneration: () => 7,
      );

      final settlement = await runBootRefresh(
        coordinator: RefreshCoordinator(),
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: gate,
        bootTicketGeneration: 3,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (_) async {
          postCalls++;
          return (accessToken: 'boot-access', refreshToken: 'boot-refresh-2');
        },
      );

      expect(settlement, RefreshSettlement.ownerBecameStale);
      expect(postCalls, 1);
      expect(storage.access, 'old');
      expect(storage.refresh, 'boot-refresh');
    });

    test('boot save serializes with login-ticket saves on one gate queue',
        () async {
      final storage = FakeStorage(access: 'old', refresh: 'boot-refresh');
      final gate = CredentialGate(
        storage: storage,
        currentGeneration: () => 0,
      );
      final order = <String>[];
      final releaseLogin = Completer<void>();
      storage.onSaveHiShumiCredential = (a, r) async {
        order.add(a);
        if (a == 'login-access') await releaseLogin.future;
      };

      // A login-ticket mutation occupies the shared gate queue first; the
      // boot save must wait behind it instead of interleaving at storage.
      final loginFuture = gate.saveCredentials(
        ticketGeneration: 0,
        accessToken: 'login-access',
        refreshToken: 'login-refresh',
      );
      final bootFuture = runBootRefresh(
        coordinator: RefreshCoordinator(),
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: gate,
        bootTicketGeneration: 0,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (_) async =>
            (accessToken: 'boot-access', refreshToken: 'boot-refresh-2'),
      );
      await Future<void>.delayed(const Duration(milliseconds: 50));
      expect(order, ['login-access']);
      releaseLogin.complete();

      final loginRes = await loginFuture;
      final bootSettlement = await bootFuture;
      expect(loginRes.isError, isFalse);
      expect(bootSettlement, RefreshSettlement.completedAndVerified);
      expect(order, ['login-access', 'boot-access']);
      expect(storage.access, 'boot-access');
      expect(storage.refresh, 'boot-refresh-2');
    });

    test('gated save failure cannot produce completedAndVerified', () async {
      final storage = FakeStorage(access: 'old', refresh: 'boot-refresh')
        ..failSave = true;
      final gate = CredentialGate(
        storage: storage,
        currentGeneration: () => 0,
      );

      final settlement = await runBootRefresh(
        coordinator: RefreshCoordinator(),
        isBootCurrent: (owner) => owner is BootRefreshOwner,
        storage: storage,
        credentialGate: gate,
        bootTicketGeneration: 0,
        refreshMarker: RefreshIntentMarker(storage: storage),
        postRefresh: (_) async =>
            (accessToken: 'boot-access', refreshToken: 'boot-refresh-2'),
      );

      expect(settlement, RefreshSettlement.postConsumedButPersistenceFailed);
      expect(storage.access, 'old');
      expect(storage.refresh, 'boot-refresh');
    });
  });
}
