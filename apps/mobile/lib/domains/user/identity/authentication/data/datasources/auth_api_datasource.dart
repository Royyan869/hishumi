import 'package:dio/dio.dart';
import 'package:hishumi/core/api/api.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';

/// API Data Source for Authentication operations against Go backend
///
/// This datasource handles operations that have been migrated from Firebase
/// to the Go backend API:
/// - PATCH /api/v1/users/me/profile - Update profile (username is immutable
///   once established; the backend enforces establishment-only assignment)
/// - PATCH /api/v1/users/:id/role - Update user role
/// - POST /api/v1/users/:id/deactivate - Deactivate account
/// - GET /api/v1/users/:id/subscription - Get seller subscription
///
/// Note: Core auth operations (sign in, sign out, password reset) remain
/// with Firebase Auth as defined in the migration guide.
class AuthApiDatasource extends BaseApiRepository {
  AuthApiDatasource(super.apiClient, {super.logger});

  // D2 — single canonical exchange: UserApiDatasource.exchangeFirebaseSession is
  // the sole implementation. This datasource does not duplicate request
  // construction/parser/skipAuth. See UserApiDatasource for canonical path.
  // /users/me likewise has ONE authority: UserApiDatasource.getCurrentUser
  // (the former duplicate here was purged — one endpoint, one parser).

  /// Complete the profile using the restricted backend token.
  Future<Result<FirebaseExchangeCompleteResponse>> completeProfile({
    required String username,
    required String restrictedToken,
  }) async {
    return executeRequest(
      () => apiClient.post(
        '/auth/complete-profile',
        data: {'username': username},
        options: Options(
          extra: {'skipAuth': true},
          headers: {'Authorization': 'Bearer $restrictedToken'},
        ),
      ),
      parser: (data) => FirebaseExchangeCompleteResponse.fromJson(
        data as Map<String, dynamic>,
      ),
    );
  }

  /// Update current user's profile
  /// Uses /users/me/profile - backend extracts identity from auth token
  Future<Result<Map<String, dynamic>>> updateProfile({
    String? username,
    String? bio,
    String? photoUrl,
    String? phoneNumber,
    String? coverPhotoUrl,
    String? instagramHandle,
    String? facebookHandle,
    String? tiktokHandle,
    String? twitterHandle,
    DateTime? phoneVerifiedAt,
  }) async {
    // Build request body with only non-null fields.
    //
    // Non-null empty strings are intentional: for nullable profile fields an
    // explicit "" is the canonical "clear this field" signal (the backend maps
    // it to NULL). Social handles: "" clears; presence = visible.
    final body = <String, dynamic>{};
    if (username != null) body['username'] = username;
    if (bio != null) body['bio'] = bio;
    if (photoUrl != null) body['avatar_url'] = photoUrl;
    if (phoneNumber != null) body['phone_number'] = phoneNumber;
    if (coverPhotoUrl != null) body['cover_photo_url'] = coverPhotoUrl;
    if (instagramHandle != null) body['instagram_handle'] = instagramHandle;
    if (facebookHandle != null) body['facebook_handle'] = facebookHandle;
    if (tiktokHandle != null) body['tiktok_handle'] = tiktokHandle;
    if (twitterHandle != null) body['twitter_handle'] = twitterHandle;

    return executeRequest(
      () => apiClient.patch('/users/me/profile', data: body),
      parser: (data) => data,
    );
  }

  /// Deactivate user account
  Future<Result<Map<String, dynamic>>> deactivateAccount({
    required String userId,
    required String reason,
  }) async {
    return executeRequest(
      () =>
          apiClient.post('/users/$userId/deactivate', data: {'reason': reason}),
      parser: (data) => data,
    );
  }

  /// Self-delete the authenticated user's account (soft delete on backend).
  /// Returns Success(null) on HTTP 204, Failure on any error.
  Future<Result<void>> selfDeleteAccount() async {
    return executeRequest(() => apiClient.delete('/users/me'), parser: (_) {});
  }

  /// Rotate a platform refresh token via POST /auth/refresh.
  ///
  /// The old [refreshToken] is consumed atomically. Both returned tokens
  /// are new single-use values that must be persisted and used on subsequent
  /// calls. Callers must discard [refreshToken] immediately after this call.
  ///
  /// Returns [BackendRefreshResponse] with new access_token + refresh_token.
  Future<Result<BackendRefreshResponse>> refreshPlatformToken(
    String refreshToken,
  ) async {
    return executeRequest(
      () => apiClient.post(
        '/auth/refresh',
        data: {'refresh_token': refreshToken},
        options: Options(extra: {'skipAuth': true}),
      ),
      parser: (data) =>
          BackendRefreshResponse.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Revoke the current refresh session family via POST /auth/logout.
  ///
  /// The caller must pass the current refresh token so the backend can
  /// revoke only the current session family and optionally deactivate the
  /// current FCM token / device pairing.
  Future<Result<void>> logoutCurrentSession({
    required String refreshToken,
    String? fcmToken,
    String? deviceId,
  }) async {
    final body = <String, dynamic>{'refresh_token': refreshToken};
    if (fcmToken != null && fcmToken.isNotEmpty) {
      body['fcm_token'] = fcmToken;
    }
    if (deviceId != null && deviceId.isNotEmpty) {
      body['device_id'] = deviceId;
    }

    return executeRequest(
      () => apiClient.post('/auth/logout', data: body),
      parser: (_) {},
    );
  }

  /// Revoke all refresh sessions via POST /auth/logout-all.
  ///
  /// The caller does not need to provide a refresh token. FCM deactivation is
  /// optional and defaults to true on the backend.
  Future<Result<void>> logoutAllSessions({
    bool deactivateFcmTokens = true,
  }) async {
    return executeRequest(
      () => apiClient.post(
        '/auth/logout-all',
        data: {'deactivate_fcm_tokens': deactivateFcmTokens},
      ),
      parser: (_) {},
    );
  }

  /// List active sessions via GET /auth/sessions.
  ///
  /// Returns safe device/session snapshot fields only.
  /// Sensitive fields (token_hash, jti, ip_hash) are never included.
  Future<Result<List<AuthSessionDto>>> getActiveSessions() async {
    return executeRequest(
      () => apiClient.get('/auth/sessions'),
      parser: (data) {
        final raw = data as Map<String, dynamic>;
        final list = raw['sessions'] as List<dynamic>? ?? [];
        return list
            .whereType<Map<String, dynamic>>()
            .map(AuthSessionDto.fromJson)
            .toList();
      },
    );
  }

  /// Revoke a single session family via DELETE /auth/sessions/:family_id.
  ///
  /// The family_id is scoped to the authenticated user on the backend.
  Future<Result<void>> revokeSession(String familyId) async {
    return executeRequest(
      () => apiClient.delete('/auth/sessions/$familyId'),
      parser: (_) {},
    );
  }
}
