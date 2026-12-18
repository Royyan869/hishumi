import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:firebase_auth/firebase_auth.dart' hide AuthProvider;
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/data/datasources/auth_api_datasource.dart';
import 'package:hishumi/domains/user/identity/authentication/data/repositories/auth_profile_repository.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/credential_gate.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/request_ownership.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';

class _TransitionStorage implements ILocalStorageService {
  String? access;
  String? refresh;
  String? restricted;

  @override
  Future<Result<void>> saveHiShumiCredential(
    String accessToken,
    String refreshToken,
  ) async {
    if (accessToken.isEmpty || refreshToken.isEmpty) {
      return Result.error('empty credential');
    }
    access = accessToken;
    refresh = refreshToken;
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
  Future<Result<void>> setRestrictedToken(String token) async {
    restricted = token;
    return Result.success(null);
  }

  @override
  Future<Result<String?>> getRestrictedToken() async =>
      Result.success(restricted);

  @override
  Future<Result<void>> clearRestrictedToken() async {
    restricted = null;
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
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _CapturedRequest {
  const _CapturedRequest({
    required this.method,
    required this.path,
    required this.headers,
    required this.extra,
  });

  final String method;
  final String path;
  final Map<String, dynamic> headers;
  final Map<String, dynamic> extra;

  String? get authorization => headers['Authorization']?.toString();
}

class _ScriptedTransitionAdapter implements HttpClientAdapter {
  _ScriptedTransitionAdapter(this.handler);

  final Future<ResponseBody> Function(RequestOptions options) handler;
  final List<_CapturedRequest> requests = [];

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) {
    requests.add(
      _CapturedRequest(
        method: options.method,
        path: options.path,
        headers: Map<String, dynamic>.from(options.headers),
        extra: Map<String, dynamic>.from(options.extra),
      ),
    );
    return handler(options);
  }

  @override
  void close({bool force = false}) {}
}

class _NoopRefreshHandler implements AuthRefreshHandler {
  int calls = 0;

  @override
  Future<void> handleUnauthorized(
    DioException err,
    ErrorInterceptorHandler handler,
  ) async {
    calls++;
    handler.next(err);
  }
}

class _NoopFirebaseAuth extends Fake implements FirebaseAuth {}

class _FirebaseUser extends Fake implements User {
  @override
  String get uid => 'firebase-uid-1';

  @override
  String? get email => 'alice@example.com';

  @override
  bool get emailVerified => true;

  @override
  Future<String?> getIdToken([bool forceRefresh = false]) async =>
      'firebase-id-token';
}

class _FirebaseAuthWithUser extends Fake implements FirebaseAuth {
  @override
  User? get currentUser => _FirebaseUser();
}

ResponseBody _json(Map<String, dynamic> body, int status) =>
    ResponseBody.fromBytes(
      utf8.encode(jsonEncode(body)),
      status,
      headers: {
        Headers.contentTypeHeader: ['application/json'],
      },
    );

Map<String, dynamic> _successEnvelope(Map<String, dynamic> data) => {
  'success': true,
  'data': data,
};

ResponseBody _unauthorized() => _json({
  'success': false,
  'error': {'code': 'UNAUTHORIZED', 'message': 'Invalid access token'},
}, 401);

Map<String, dynamic> _selfUserEnvelope(String id) => {
  'success': true,
  'data': {
    'user': {
      'id': id,
      'email': 'alice@example.com',
      'username': 'alice',
      'account_status': 'active',
      'roles': ['user'],
      'has_seller_profile': false,
      'seller_subscription_status': 'none',
      'has_market_authority': false,
      'is_email_verified': true,
      'created_at': '2026-06-01T00:00:00Z',
      'updated_at': '2026-06-02T00:00:00Z',
    },
    'profile': {
      'id': id,
      'username': 'alice',
      'bio': 'bio',
      'avatar_url': 'https://example.com/avatar.png',
      'followers_count': 1,
      'following_count': 2,
      'preferred_lang': 'en',
    },
  },
};

Map<String, dynamic> _completeProfileResponse({
  String accessToken = 'new-access',
  String refreshToken = 'new-refresh',
}) => {
  'user_id': 'user-1',
  'access_token': accessToken,
  'refresh_token': refreshToken,
  'expires_at': '2026-12-18T00:00:00Z',
  'refresh_expires_at': '2027-01-16T00:00:00Z',
  'requires_profile_completion': false,
  'created': false,
};

Map<String, dynamic> _exchangeResponse() => {
  'user_id': 'user-1',
  'email': 'alice@example.com',
  'access_token': 'sync-access',
  'refresh_token': 'sync-refresh',
  'expires_at': '2026-12-18T00:00:00Z',
  'refresh_expires_at': '2027-01-16T00:00:00Z',
  'requires_profile_completion': false,
  'created': false,
};

ApiClient _transitionApiClient(_TransitionStorage storage) {
  final apiClient = ApiClient(localStorage: storage);
  addTearDown(apiClient.dio.close);
  ApiClient.ownershipStamper = buildRequestOwnershipStamper(() => null);
  AuthInterceptor.ownerValidator = (_) => false;
  AuthInterceptor.ownedRefreshHandler = _NoopRefreshHandler();
  return apiClient;
}

void main() {
  setUp(() {
    ApiClient.ownershipStamper = null;
    AuthInterceptor.ownerValidator = null;
    AuthInterceptor.ownedRefreshHandler = null;
    AuthInterceptor.resetSessionExpiryGuard();
  });

  tearDown(() {
    ApiClient.ownershipStamper = null;
    AuthInterceptor.ownerValidator = null;
    AuthInterceptor.ownedRefreshHandler = null;
  });

  test('complete-profile transition self-read uses ticket-scoped explicit '
      'token and preserves persist-clear-read order', () async {
    final storage = _TransitionStorage()
      ..restricted = 'restricted-token'
      ..access = 'previous-session-access'
      ..refresh = 'previous-session-refresh';
    String? accessAtSelfRead;
    String? restrictedAtSelfRead;
    final adapter = _ScriptedTransitionAdapter((options) async {
      if (options.path.contains('/auth/complete-profile')) {
        return _json(_successEnvelope(_completeProfileResponse()), 200);
      }
      if (options.path.endsWith('/users/me')) {
        accessAtSelfRead = storage.access;
        restrictedAtSelfRead = storage.restricted;
        if (options.extra['skipAuth'] == true &&
            options.headers['Authorization'] == 'Bearer new-access') {
          return _json(_selfUserEnvelope('user-1'), 200);
        }
        return _unauthorized();
      }
      fail('unexpected request ${options.method} ${options.path}');
    });
    final apiClient = _transitionApiClient(storage);
    apiClient.dio.httpClientAdapter = adapter;
    final gate = CredentialGate(storage: storage, currentGeneration: () => 1);
    final repository = AuthProfileRepository(
      firebaseAuth: _NoopFirebaseAuth(),
      apiDatasource: AuthApiDatasource(apiClient),
      userDatasource: UserApiDatasource(apiClient),
      localStorage: storage,
    );

    final result = await repository.completeProfile(
      username: 'alice',
      credentialGate: gate,
      ticketGeneration: 1,
    );

    expect(result.isSuccess, isTrue);
    expect(result.data?.id, 'user-1');
    expect(storage.access, 'new-access');
    expect(storage.refresh, 'new-refresh');
    expect(storage.restricted, isNull);
    expect(accessAtSelfRead, 'new-access');
    expect(
      restrictedAtSelfRead,
      isNull,
      reason: 'restricted token must be cleared before the self-read',
    );

    final completeProfileRequest = adapter.requests.singleWhere(
      (request) => request.path.contains('/auth/complete-profile'),
    );
    expect(completeProfileRequest.extra['skipAuth'], isTrue);
    expect(completeProfileRequest.authorization, 'Bearer restricted-token');

    final selfRead = adapter.requests.singleWhere(
      (request) =>
          request.method == 'GET' && request.path.endsWith('/users/me'),
    );
    expect(
      selfRead.extra[RequestOwnershipKeys.authMode],
      HishumiAuthMode.required,
      reason: 'skipAuth alone must not reclassify the request as bootstrap',
    );
    expect(selfRead.extra['skipAuth'], isTrue);
    expect(
      selfRead.extra.containsKey(RequestOwnershipKeys.bootstrap),
      isFalse,
      reason: 'complete-profile self-read must not use bootstrap token lookup',
    );
    expect(
      selfRead.extra.containsKey(RequestOwnershipKeys.owner),
      isFalse,
      reason: 'must not fabricate a SessionBinding during transition',
    );
    expect(selfRead.authorization, 'Bearer new-access');
  });

  test('transition A keeps its snapshot token while newer transition B '
      'persists credentials; stale A response is discarded and B survives', () async {
    final storage = _TransitionStorage()..restricted = 'restricted-A';
    var generation = 1;
    final gate = CredentialGate(
      storage: storage,
      currentGeneration: () => generation,
    );
    final requestArrived = Completer<void>();
    final releaseResponse = Completer<void>();
    final adapter = _ScriptedTransitionAdapter((options) async {
      if (options.path.contains('/auth/complete-profile')) {
        return _json(
          _successEnvelope(
            _completeProfileResponse(
              accessToken: 'A-access',
              refreshToken: 'A-refresh',
            ),
          ),
          200,
        );
      }
      if (options.path.endsWith('/users/me')) {
        if (!requestArrived.isCompleted) requestArrived.complete();
        await releaseResponse.future;
        return _json(_selfUserEnvelope('user-1'), 200);
      }
      fail('unexpected request ${options.method} ${options.path}');
    });
    final apiClient = _transitionApiClient(storage);
    apiClient.dio.httpClientAdapter = adapter;
    final repository = AuthProfileRepository(
      firebaseAuth: _NoopFirebaseAuth(),
      apiDatasource: AuthApiDatasource(apiClient),
      userDatasource: UserApiDatasource(apiClient),
      localStorage: storage,
    );

    final future = repository.completeProfile(
      username: 'alice',
      credentialGate: gate,
      ticketGeneration: 1,
    );
    await requestArrived.future.timeout(const Duration(seconds: 5));

    final selfReads = adapter.requests
        .where(
          (request) =>
              request.method == 'GET' && request.path.endsWith('/users/me'),
        )
        .toList();
    expect(selfReads, hasLength(1));
    expect(selfReads.single.authorization, 'Bearer A-access');
    expect(selfReads.single.extra['skipAuth'], isTrue);

    // Newer transition B writes credentials before A's HTTP response finishes.
    generation = 2;
    final saveB = await gate.saveCredentials(
      ticketGeneration: 2,
      accessToken: 'B-access',
      refreshToken: 'B-refresh',
    );
    expect(saveB.isSuccess, isTrue);
    expect(storage.access, 'B-access');
    expect(storage.refresh, 'B-refresh');

    releaseResponse.complete();
    final result = await future;

    expect(result.isError, isTrue);
    expect(result.errorCode, CredentialGate.staleTicketCode);
    expect(result.data, isNull);
    expect(selfReads.single.authorization, 'Bearer A-access');
    expect(selfReads.single.authorization, isNot(contains('B-access')));
    expect(storage.access, 'B-access');
    expect(storage.refresh, 'B-refresh');

    final staleCleanup = await gate.clearCredentials(ticketGeneration: 1);
    expect(staleCleanup.isError, isTrue);
    expect(staleCleanup.errorCode, CredentialGate.staleTicketCode);
    expect(storage.access, 'B-access');
    expect(storage.refresh, 'B-refresh');
  });

  test('ordinary ownerless self-read remains anonymous and fail-closed during '
      'transition', () async {
    final storage = _TransitionStorage()
      ..access = 'session-B-token'
      ..refresh = 'session-B-refresh';
    final adapter = _ScriptedTransitionAdapter((options) async {
      if (options.path.endsWith('/users/me')) {
        if (options.headers['Authorization'] == 'Bearer session-B-token') {
          return _json(_selfUserEnvelope('user-1'), 200);
        }
        return _unauthorized();
      }
      fail('unexpected request ${options.method} ${options.path}');
    });
    final apiClient = _transitionApiClient(storage);
    apiClient.dio.httpClientAdapter = adapter;

    final result = await UserApiDatasource(apiClient).getCurrentUser();

    expect(result.isError, isTrue);
    expect(adapter.requests, hasLength(1));
    final request = adapter.requests.single;
    expect(
      request.extra[RequestOwnershipKeys.authMode],
      HishumiAuthMode.required,
    );
    expect(request.extra.containsKey(RequestOwnershipKeys.bootstrap), isFalse);
    expect(request.extra.containsKey(RequestOwnershipKeys.owner), isFalse);
    expect(
      request.authorization,
      isNull,
      reason: 'ownerless required request must not borrow session-B token',
    );
  });

  test('UserSyncService transition self-read uses bootstrap classification and '
      'the persisted token', () async {
    final storage = _TransitionStorage();
    final adapter = _ScriptedTransitionAdapter((options) async {
      if (options.path.contains('/auth/firebase/exchange')) {
        return _json(_successEnvelope(_exchangeResponse()), 200);
      }
      if (options.path.endsWith('/users/me')) {
        if (options.extra[RequestOwnershipKeys.bootstrap] == true &&
            options.headers['Authorization'] == 'Bearer sync-access') {
          return _json(_selfUserEnvelope('user-1'), 200);
        }
        return _unauthorized();
      }
      fail('unexpected request ${options.method} ${options.path}');
    });
    final apiClient = _transitionApiClient(storage);
    apiClient.dio.httpClientAdapter = adapter;
    final gate = CredentialGate(storage: storage, currentGeneration: () => 1);
    final service = UserSyncService(
      firebaseAuth: _FirebaseAuthWithUser(),
      datasource: UserApiDatasource(apiClient),
      localStorage: storage,
    );

    final result = await service.syncUser(
      username: '',
      credentialGate: gate,
      ticketGeneration: 1,
    );

    expect(result.isSuccess, isTrue);
    expect(result.data?.profileComplete, isTrue);
    expect(storage.access, 'sync-access');
    expect(storage.refresh, 'sync-refresh');

    final exchangeRequest = adapter.requests.singleWhere(
      (request) => request.path.contains('/auth/firebase/exchange'),
    );
    expect(exchangeRequest.extra['skipAuth'], isTrue);

    final selfRead = adapter.requests.singleWhere(
      (request) =>
          request.method == 'GET' && request.path.endsWith('/users/me'),
    );
    expect(
      selfRead.extra[RequestOwnershipKeys.authMode],
      HishumiAuthMode.bootstrap,
    );
    expect(selfRead.extra[RequestOwnershipKeys.bootstrap], isTrue);
    expect(selfRead.extra.containsKey(RequestOwnershipKeys.owner), isFalse);
    expect(selfRead.authorization, 'Bearer sync-access');
  });
}
