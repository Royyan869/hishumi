import 'package:dio/dio.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';

/// Effective locale + version stored by the server after a PATCH
/// (B5.1-B T4 explicit change). Both values come from the response profile
/// and are authoritative.
typedef LocalePatchResult = ({
  String userId,
  String lang,
  int version,
});

/// Data source for User API operations against Go backend
///
/// Handles HTTP calls to:
/// - POST /api/v1/users - Create/sync user
/// - GET /api/v1/users/:id - Get user by ID
/// - GET /api/v1/users/me - Get current user
/// - PATCH /api/v1/users/:id - Update user
/// - PATCH /api/v1/users/:id/profile - Update profile
/// - GET /api/v1/users/:id - Public profile counts for stats surfaces
/// - GET /api/v1/users/:id/addresses - Get user addresses
/// - And more...
/// Canonical Terms document version accepted in-app (Batch 3A/3C).
///
/// This version string identifies the displayed Terms document (see the
/// "Versi ..." label in `termsLastUpdated`, mirrored on the public
/// `/terms` page). The backend is the acceptance authority: it validates
/// the sent version against the active version (platform_configs
/// `terms_active_version`) and records acceptance server-side. Never
/// invent a different value here; when the Terms are revised, this
/// constant moves together with the displayed text on every surface, and
/// the Owner activates the matching version server-side.
const kTermsDocumentVersion = '2026-12-16';

/// Document type recorded alongside the version (backend `terms_acceptances.doc_type`).
const kTermsDocumentType = 'terms';

class UserApiDatasource extends BaseApiRepository {
  UserApiDatasource(super.apiClient, {super.logger});

  // ========================================
  // Core User Operations
  // ========================================

  /// Exchange a Firebase ID token for a backend session.
  ///
  /// [username] is the canonical registration username chosen during
  /// email/password signup. It is optional: it is only included in the request
  /// body when non-empty, and the backend assigns it exactly once when the
  /// user profile has no username yet. Login / Google-first-sync omit it so the
  /// backend decides profile completion on its own.
  ///
  /// [termsAcceptedVersion] is the Terms document version the user accepted
  /// in-session (see [kTermsDocumentVersion]). It is sent ONLY by flows that
  /// provably obtained in-session agreement (email signup, gated Google
  /// signup). Login / session-restore flows omit it: an existing account
  /// must never be treated as having accepted a new version.
  Future<Result<FirebaseExchangeResponse>> exchangeFirebaseSession({
    required String firebaseIdToken,
    String? username,
    String? termsAcceptedVersion,
  }) async {
    final body = <String, dynamic>{'firebase_id_token': firebaseIdToken};
    if (username != null && username.trim().isNotEmpty) {
      body['username'] = username;
    }
    if (termsAcceptedVersion != null && termsAcceptedVersion.trim().isNotEmpty) {
      body['terms_accepted_version'] = termsAcceptedVersion.trim();
    }
    return executeRequest(
      () => apiClient.post(
        '/auth/firebase/exchange',
        data: body,
        options: Options(extra: {'skipAuth': true}),
      ),
      parser: (data) =>
          FirebaseExchangeResponse.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Get current authenticated user
  Future<Result<UserApiResponse>> getCurrentUser() async {
    return _fetchCurrentUser();
  }

  /// Bootstrap self-read for authenticated verification during startup restore
  /// and login/signup exchange transitions.
  ///
  /// Identical parsing; the request carries the bootstrap marker so the R1.2
  /// ownership stamper treats it as AUTH_BOOTSTRAP and never stamps a
  /// SessionBinding onto it (no fabricated binding while the transition
  /// binding is withheld).
  Future<Result<UserApiResponse>> getCurrentUserForBoot() async {
    return _fetchCurrentUser(bootstrap: true);
  }

  /// Transition-verification self-read using an explicit access-token snapshot.
  ///
  /// [accessToken] is captured by the caller under its transition ticket via
  /// [CredentialGate.readAccessToken]. `skipAuth` preserves this explicit
  /// Authorization header and prevents AuthInterceptor from re-reading the
  /// latest stored token, so a newer transition cannot replace the snapshot.
  Future<Result<UserApiResponse>> getCurrentUserWithAccessToken(
    String accessToken,
  ) async {
    final token = accessToken.trim();
    if (token.isEmpty) {
      return Result.error(
        'Access credential missing',
        code: 'MATERIAL_MISSING',
      );
    }
    return _fetchCurrentUser(explicitAccessToken: token);
  }

  Future<Result<UserApiResponse>> _fetchCurrentUser({
    bool bootstrap = false,
    String? explicitAccessToken,
  }) async {
    final options =
        explicitAccessToken != null
            ? Options(
              extra: {'skipAuth': true},
              headers: {'Authorization': 'Bearer $explicitAccessToken'},
            )
            : bootstrap
            ? Options(
              extra: {RequestOwnershipKeys.bootstrap: true},
            )
            : null;
    final result = await executeRequest(
      () => apiClient.get('/users/me', options: options),
      parser: (data) {
        final json = data as Map<String, dynamic>;
        // /users/me returns {user: UserDTO, profile: ProfileDTO} envelope
        final userMap = Map<String, dynamic>.from(
          json['user'] as Map<String, dynamic>,
        );
        final profileData = json['profile'] as Map<String, dynamic>?;
        if (profileData != null) {
          userMap['profile'] = profileData;
        }
        return UserApiResponse.fromJson(userMap);
      },
    );

    return result;
  }

  /// Offer the device locale for initial server adoption (B5.1-B T2).
  ///
  /// POST /users/me/profile/locale/sync. The server stores the offered
  /// locale only when no account preference has been established yet and
  /// always responds with the effective stored preference — which the caller
  /// must treat as authoritative. Callers must validate the locale (`id` /
  /// `en`) before invoking; this transport sends exactly what it is given.
  Future<Result<String>> syncPreferredLocale({
    required String languageCode,
  }) async {
    return executeRequest(
      () => apiClient.post(
        '/users/me/profile/locale/sync',
        data: {'preferred_lang': languageCode},
      ),
      parser: (data) =>
          (data as Map<String, dynamic>)['preferred_lang'] as String,
    );
  }

  /// Explicit account-locale change with Compare-And-Swap (B5.1-B T4).
  ///
  /// PATCH /users/me/profile with both the new locale and the
  /// `expected_locale_version` the caller read from GET /users/me. The
  /// server applies the change only when versions match and bumps the
  /// version by one; a stale token yields HTTP 409 LOCALE_CONFLICT and
  /// changes nothing. Callers must validate the locale (`id` / `en`)
  /// before invoking; this transport sends exactly what it is given.
  /// Returns the effective stored locale and version from the response
  /// profile, which the caller must treat as authoritative.
  Future<Result<LocalePatchResult>> updatePreferredLocale({
    required String languageCode,
    required int expectedVersion,
  }) async {
    return executeRequest(
      () => apiClient.patch(
        '/users/me/profile',
        data: {
          'preferred_lang': languageCode,
          'expected_locale_version': expectedVersion,
        },
      ),
      parser: (data) {
        final envelope = data as Map<String, dynamic>;
        final profile = envelope['profile'];
        if (profile is! Map) {
          throw const FormatException('Locale PATCH response missing profile');
        }
        final user = envelope['user'];
        final rawUserId = user is Map
            ? user['id']
            : profile['user_id'];
        final rawLang = profile['preferred_lang'];
        final rawVersion = profile['locale_version'];
        if (rawUserId is! String ||
            rawUserId.isEmpty ||
            rawLang is! String ||
            !isCanonicalLocaleCode(rawLang) ||
            rawVersion is! int ||
            rawVersion < 0) {
          throw const FormatException('Invalid locale PATCH response');
        }
        return (userId: rawUserId, lang: rawLang, version: rawVersion);
      },
    );
  }

  /// Get user by ID
  Future<Result<UserApiResponse>> getUserById(String userId) async {
    return executeRequest(
      () => apiClient.get('/users/$userId'),
      parser: (data) => UserApiResponse.fromJson(data as Map<String, dynamic>),
    );
  }

  // ========================================
  // Batch Operations (REMOVED 4E-5C1: getUsersByRole / getTrendingUsers /
  // getVerifiedSellers — DEAD; sole caller was ProfileRepositoryApi, purged
  // with IProfileRepository after 4E-5B)
  // ========================================



  /// Get multiple users by IDs â€” canonical batch uses sequential GET /users/{id}
  /// (no dedicated POST /users/batch backend route; the single public
  /// projection is the sole truth). Sequential preserves lifecycle/redaction
  /// parity with the single path.
  Future<Result<List<UserApiResponse>>> getMultipleUsers(
    List<String> userIds,
  ) async {
    if (userIds.isEmpty) return Result.success(<UserApiResponse>[]);
    final results = <UserApiResponse>[];
    for (final id in userIds) {
      final r = await getUserById(id);
      r.fold((_) {}, (resp) => results.add(resp));
    }
    return Result.success(results);
  }


  // Profile Stats Operations — REMOVED 4E-3B (getProfileStats had zero
  // callers; stats surfaces read the canonical snapshot instead).

  // Username availability has NO advisory endpoint: the backend is the
  // SINGLE username authority and decides availability at the transactional
  // moment (/auth/firebase/exchange or /auth/complete-profile), whose
  // rejections map to inline, screen-local messages. Local validation is
  // format-only â€” see CanonicalUsernameValidator.

  /// Deactivate user account
  Future<Result<void>> deactivateAccount({
    required String userId,
    required String reason,
  }) async {
    return executeVoidRequest(
      () =>
          apiClient.post('/users/$userId/deactivate', data: {'reason': reason}),
    );
  }
}
