// Stage 1B — UserSyncService forwards the registration username to the
// authenticated exchange call.
//
// Proves the threading seam between the AuthController (which carries the
// signup username in _pendingSignupUsername) and the API datasource call:
//
//   syncUser(username: 'alice_reg')
//     → datasource.exchangeFirebaseSession(firebaseIdToken, username: 'alice_reg')
//     → POST /auth/firebase/exchange {firebase_id_token, username}
//
// This is the exact seam that previously dropped the username (the datasource
// was called without it), causing the backend to return requires_profile_completion
// so the user had to re-enter the username in Complete Profile.

import 'package:firebase_auth/firebase_auth.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/core.dart' show ILocalStorageService;
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/credential_gate.dart';
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';

class _FakeApiClient implements ApiClient {
  @override
  dynamic noSuchMethod(Invocation invocation) =>
      throw UnimplementedError('not used');
}

/// Fake datasource that records the `username` forwarded to the exchange call
/// and stubs the exchange + getCurrentUser responses for the complete path.
class _RecordingUserApiDatasource extends UserApiDatasource {
  final List<String?> exchangeUsernames = <String?>[];
  final List<String> exchangeTokens = <String>[];

  _RecordingUserApiDatasource() : super(_FakeApiClient());

  @override
  Future<Result<FirebaseExchangeResponse>> exchangeFirebaseSession({
    required String firebaseIdToken,
    String? username,
    String? termsAcceptedVersion,
  }) async {
    exchangeTokens.add(firebaseIdToken);
    exchangeUsernames.add(username);
    return Result.success(
      const FirebaseExchangeResponse(
        userId: 'user-1',
        accessToken: 'access-token',
        refreshToken: 'refresh-token',
        expiresAt: '2026-07-19T00:00:00Z',
        refreshExpiresAt: '2026-07-20T00:00:00Z',
        requiresProfileCompletion: false,
        created: false,
      ),
    );
  }

  @override
  Future<Result<UserApiResponse>> getCurrentUser() async => _currentUser();

  // The post-exchange self read runs before the login transition commits, so
  // production uses the bootstrap variant (no SessionBinding). Keep the same
  // scripted response for both paths.
  @override
  Future<Result<UserApiResponse>> getCurrentUserForBoot() async =>
      _currentUser();

  Result<UserApiResponse> _currentUser() {
    return Result.success(
      UserApiResponse(
        id: 'user-1',
        email: 'alice@test.com',
        username: 'alice_reg',
        accountStatus: 'active',
        roles: const ['user'],
        createdAt: DateTime(2026, 6, 1),
        updatedAt: DateTime(2026, 6, 2),
        profile: UserProfileApiResponse(
          id: 'user-1',
          username: 'alice_reg',
          preferredLang: 'id',
        ),
      ),
    );
  }
}

class _FakeFirebaseUser extends Fake implements User {
  @override
  String get uid => 'fb-uid-1';

  @override
  Future<String?> getIdToken([bool forceRefresh = false]) async =>
      'firebase-token';
}

class _FakeFirebaseAuth extends Fake implements FirebaseAuth {
  final _FakeFirebaseUser user;
  _FakeFirebaseAuth(this.user);

  @override
  User? get currentUser => user;
}

/// Minimal in-memory stand-in for the canonical credential store.
///
/// `UserSyncService.syncUser` persists the HiShumi token pair through the
/// canonical credential boundary (`saveHiShumiCredential`) immediately after a
/// successful Firebase exchange, BEFORE the /users/me fetch — so this call is
/// part of the execution path under test and must be satisfied here. Without
/// it the fake throws `UnimplementedError` and the username-threading
/// assertions below are never reached.
///
/// Only the canonical credential operations reachable from that path are
/// implemented; any other member still fails loudly via [Fake].
class _RecordingLocalStorage extends Fake implements ILocalStorageService {
  String? accessToken;
  String? refreshToken;

  @override
  Future<Result<void>> saveHiShumiCredential(
    String accessToken,
    String refreshToken,
  ) async {
    this.accessToken = accessToken;
    this.refreshToken = refreshToken;
    return Result.success(null);
  }

  @override
  Future<Result<String?>> readHiShumiAccessToken() async =>
      Result.success(accessToken);

  @override
  Future<Result<String?>> readHiShumiRefreshToken() async =>
      Result.success(refreshToken);

  @override
  Future<Result<bool>> hasHiShumiCredential() async => Result.success(
    accessToken?.isNotEmpty == true && refreshToken?.isNotEmpty == true,
  );
}

void main() {
  test(
    'syncUser forwards the registration username to the exchange datasource',
    () async {
      final datasource = _RecordingUserApiDatasource();
      final storage = _RecordingLocalStorage();
      final gate = CredentialGate(storage: storage, currentGeneration: () => 1);

      final service = UserSyncService(
        firebaseAuth: _FakeFirebaseAuth(_FakeFirebaseUser()),
        datasource: datasource,
        localStorage: storage,
      );

      final result = await service.syncUser(
        username: 'alice_reg',
        credentialGate: gate,
        ticketGeneration: 1,
      );

      expect(result.isSuccess, isTrue);
      // The username must reach the exchange call (before this fix it was dropped).
      expect(datasource.exchangeUsernames, hasLength(1));
      expect(datasource.exchangeUsernames.single, equals('alice_reg'));
      expect(datasource.exchangeTokens.single, equals('firebase-token'));

      // Complete path: profileComplete true and username preserved in result.
      expect(result.data?.profileComplete, isTrue);
      expect(result.data?.username, equals('alice_reg'));
    },
  );

  test(
    'syncUser still threads an empty username for login/Google first-sync',
    () async {
      final datasource = _RecordingUserApiDatasource();
      final storage = _RecordingLocalStorage();
      final gate = CredentialGate(storage: storage, currentGeneration: () => 1);

      final service = UserSyncService(
        firebaseAuth: _FakeFirebaseAuth(_FakeFirebaseUser()),
        datasource: datasource,
        localStorage: storage,
      );

      final result = await service.syncUser(
        username: '',
        credentialGate: gate,
        ticketGeneration: 1,
      );

      expect(result.isSuccess, isTrue);
      expect(datasource.exchangeUsernames.single, isEmpty);
    },
  );
}
