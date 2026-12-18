import 'package:firebase_auth/firebase_auth.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/credential_gate.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/auth_user.dart'
    as domain;
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/mappers/user_api_mapper.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/shared/services/local_storage_service.dart';
import '../datasources/auth_api_datasource.dart';
import '../../domain/entities/auth_failure.dart';
import '../../domain/entities/user_profile_patch.dart';

/// Profile Management Repository - Handles user profile operations
///
/// Migration Strategy (COMPLIANT with MIGRASI_2_GUIDE.md):
/// - User data operations (getUserById, updateProfile data, deactivateAccount, updateUserRole)
///   use Go backend API via AuthApiDatasource
/// - Firebase Auth operations (resetPassword, verifyEmail, changePassword, deleteAccount)
///   remain with Firebase Auth as these are platform/auth services
class AuthProfileRepository {
  final FirebaseAuth _firebaseAuth;
  final AuthApiDatasource _apiDatasource;
  // CANONICAL /users/me AUTHORITY: UserApiDatasource owns the single
  // endpoint implementation + envelope parser. The former duplicate on
  // AuthApiDatasource was purged (one endpoint, one parser, one authority).
  final UserApiDatasource _userDatasource;
  final ILocalStorageService _localStorage;

  AuthProfileRepository({
    FirebaseAuth? firebaseAuth,
    required AuthApiDatasource apiDatasource,
    required UserApiDatasource userDatasource,
    ILocalStorageService? localStorage,
  }) : _firebaseAuth = firebaseAuth ?? FirebaseAuth.instance,
       _apiDatasource = apiDatasource,
       _userDatasource = userDatasource,
       _localStorage = localStorage ?? LocalStorageService();

  Future<Result<void>> resetPassword({required String email}) async {
    try {
      await _firebaseAuth.sendPasswordResetEmail(email: email);
      return Result.success(null);
    } on FirebaseAuthException catch (e) {
      return Result.error(_mapFirebaseError(e).name);
    } catch (e) {
      return Result.error(AuthFailure.resetPasswordFailed.name);
    }
  }

  Future<Result<void>> sendEmailVerification() async {
    try {
      final user = _firebaseAuth.currentUser;
      if (user != null) {
        await user.sendEmailVerification();
        return Result.success(null);
      } else {
        return Result.error(AuthFailure.sessionNotFound.name);
      }
    } on FirebaseAuthException catch (e) {
      return Result.error(_mapFirebaseError(e).name);
    } catch (e) {
      return Result.error(AuthFailure.sendEmailVerificationFailed.name);
    }
  }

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
  }) async {
    try {
      final user = _firebaseAuth.currentUser;
      if (user == null) {
        return Result.error(AuthFailure.sessionNotFound.name);
      }

      // 1. Update user profile data via backend API
      // Uses /users/me/profile - backend extracts identity from auth token
      // and handles ALL profile updates including username.
      final result = await _apiDatasource.updateProfile(
        username: username,
        bio: bio,
        photoUrl: photoUrl,
        phoneNumber: phoneNumber,
        coverPhotoUrl: coverPhotoUrl,
        instagramHandle: instagramHandle,
        facebookHandle: facebookHandle,
        tiktokHandle: tiktokHandle,
        twitterHandle: twitterHandle,
        phoneVerifiedAt: phoneVerifiedAt,
      );

      if (result.isError) {
        return Result.error(
          AuthFailure.updateProfileFailed.name,
          code: result.errorCode,
          statusCode: result.statusCode,
        );
      }

      // 2. Reload Firebase Auth user to get latest profile
      await user.reload();
      final updatedUser = _firebaseAuth.currentUser!;

      // 3. Map API response to a profile patch, not a full account snapshot
      final apiData = result.data!;
      return Result.success(
        _mapApiDataToProfilePatch(
          apiData,
          firebaseUser: updatedUser,
          photoUrl: photoUrl,
          phoneNumber: phoneNumber,
          phoneVerifiedAt: phoneVerifiedAt,
          username: username,
          bio: bio,
        ),
      );
    } on FirebaseAuthException catch (e) {
      return Result.error(_mapFirebaseError(e).name);
    } catch (e) {
      return Result.error(AuthFailure.updateProfileFailed.name);
    }
  }

  Future<Result<domain.AuthUser>> completeProfile({
    required String username,
    required CredentialGate credentialGate,
    required int ticketGeneration,
  }) async {
    try {
      final tokenResult = await _localStorage.getRestrictedToken();
      final restrictedToken = tokenResult.data?.trim();
      if (restrictedToken == null || restrictedToken.isEmpty) {
        return Result.error(AuthFailure.sessionExpired.name);
      }

      final result = await _apiDatasource.completeProfile(
        username: username,
        restrictedToken: restrictedToken,
      );
      if (result.isError) {
        // TRANSPARENT CARRIER (Slice 22): the datasource owns the backend's
        // structured error metadata. Re-wrapping the error without it stripped
        // `errorCode`/`statusCode`/`details`, which forced
        // AuthController.completeProfile onto free-text message matching for
        // PROFILE_ALREADY_COMPLETED / INVALID_SCOPE and made the documented
        // 5xx → backendUnavailable path unreachable from a real response.
        return Result.error(
          AuthFailure.completeProfileFailed.name,
          code: result.errorCode,
          statusCode: result.statusCode,
          details: result.errorDetails,
        );
      }

      final completeResponse = result.data!;
      final storeResult = await credentialGate.saveCredentials(
        ticketGeneration: ticketGeneration,
        accessToken: completeResponse.accessToken,
        refreshToken: completeResponse.refreshToken,
      );
      if (storeResult.isError) {
        return Result.error(
          AuthFailure.completeProfileFailed.name,
          code: storeResult.errorCode,
        );
      }

      // Restricted completion token has been consumed — clear its isolated key
      // through the gate so a superseded completion cannot clear a newer
      // session's credentials.
      final clearRestrictedResult =
          await credentialGate.clearRestrictedCredential(
            ticketGeneration: ticketGeneration,
          );
      if (clearRestrictedResult.isError) {
        return Result.error(
          AuthFailure.completeProfileFailed.name,
          code: clearRestrictedResult.errorCode,
        );
      }

      // Post-exchange self snapshot during the active complete-profile session
      // transition: the session binding is still withheld until the controller
      // commits. Read the access credential as a ticket-scoped snapshot and
      // send it explicitly (skipAuth) so a newer transition's token can never
      // be substituted while this HTTP request is in flight.
      final accessTokenResult = await credentialGate.readAccessToken(
        ticketGeneration: ticketGeneration,
      );
      if (accessTokenResult.isError || accessTokenResult.data == null) {
        return Result.error(
          AuthFailure.completeProfileFailed.name,
          code: accessTokenResult.errorCode,
        );
      }
      final currentUserResult = await _userDatasource
          .getCurrentUserWithAccessToken(accessTokenResult.data!);

      // The self-read is only usable while this exact transition ticket is
      // still current; stale responses are discarded before any mapping,
      // mismatch cleanup, or credential mutation.
      final ticketValidation = await credentialGate.verifyMaterialPresent(
        ticketGeneration: ticketGeneration,
      );
      if (ticketValidation.isError) {
        return Result.error(
          AuthFailure.completeProfileFailed.name,
          code: ticketValidation.errorCode,
        );
      }
      if (currentUserResult.isError || currentUserResult.data == null) {
        return Result.error(
          AuthFailure.completeProfileFailed.name,
          code: currentUserResult.errorCode,
          statusCode: currentUserResult.statusCode,
        );
      }

      // Self snapshot: the only path allowed to project self-only fields such
      // as the commerce restriction status.
      final currentUser = UserApiMapper.toAuthUser(
        currentUserResult.data!,
        includeCommerceRestriction: true,
      );
      if (currentUser.id != completeResponse.userId) {
        await _clearStoredSessionTokens(
          credentialGate: credentialGate,
          ticketGeneration: ticketGeneration,
        );
        return Result.error(
          AuthFailure.sessionUserMismatch.name,
          code: 'SESSION_USER_MISMATCH',
          statusCode: 409,
          details: {
            'complete_profile_user_id': completeResponse.userId,
            'current_user_id': currentUser.id,
          },
        );
      }

      return Result.success(currentUser);
    } catch (e) {
      return Result.error(AuthFailure.completeProfileFailed.name);
    }
  }

  Future<Result<void>> changePassword({
    required String currentPassword,
    required String newPassword,
  }) async {
    try {
      final user = _firebaseAuth.currentUser;
      if (user == null) {
        return Result.error(AuthFailure.sessionNotFound.name);
      }

      // Reauthenticate first for security
      final credential = EmailAuthProvider.credential(
        email: user.email!,
        password: currentPassword,
      );
      await user.reauthenticateWithCredential(credential);

      // Update password
      await user.updatePassword(newPassword);

      return Result.success(null);
    } on FirebaseAuthException catch (e) {
      return Result.error(_mapFirebaseError(e).name);
    } catch (e) {
      return Result.error(AuthFailure.changePasswordFailed.name);
    }
  }

  /// Delete account — backend-first ordering.
  ///
  /// 1. Soft-delete on backend (sets deleted_at, emits user.deleted event).
  /// 2. Delete Firebase credential so the UID can never be re-linked.
  ///
  /// If step 2 fails the user is already locked out at the backend because
  /// UserLookupMiddleware filters deleted_at IS NULL and
  /// hasSoftDeletedUserByFirebaseUID returns ACCOUNT_DELETED. Caller must
  /// still sign out locally.
  Future<Result<void>> deleteAccount() async {
    // Step 1: backend soft-delete
    final backendResult = await _apiDatasource.selfDeleteAccount();
    if (backendResult.isError) {
      return Result.error(
        AuthFailure.deleteAccountFailed.name,
        code: backendResult.errorCode,
        statusCode: backendResult.statusCode,
      );
    }

    // Step 2: Firebase credential delete (best-effort)
    try {
      final user = _firebaseAuth.currentUser;
      if (user != null) {
        await user.delete();
      }
    } on FirebaseAuthException catch (e) {
      // requires-recent-login: user is already locked out on backend; surface
      // a specific message so the caller can prompt re-auth if desired.
      if (e.code == 'requires-recent-login') {
        return Result.error(AuthFailure.requiresRecentLogin.name);
      }
      // All other Firebase errors: backend is authoritative, treat as success.
    } catch (_) {
      // Non-Firebase errors: backend is authoritative, proceed.
    }

    return Result.success(null);
  }

  /// Revoke the current backend refresh session family.
  Future<Result<void>> logoutCurrentSession({
    required String refreshToken,
    String? fcmToken,
    String? deviceId,
  }) {
    return _apiDatasource.logoutCurrentSession(
      refreshToken: refreshToken,
      fcmToken: fcmToken,
      deviceId: deviceId,
    );
  }

  /// Revoke all backend refresh sessions for the active user.
  Future<Result<void>> logoutAllSessions({bool deactivateFcmTokens = true}) {
    return _apiDatasource.logoutAllSessions(
      deactivateFcmTokens: deactivateFcmTokens,
    );
  }

  /// List active session device summaries for the authenticated user.
  Future<Result<List<AuthSessionDto>>> getActiveSessions() {
    return _apiDatasource.getActiveSessions();
  }

  /// Revoke a single session family by its family_id.
  Future<Result<void>> revokeSession(String familyId) {
    return _apiDatasource.revokeSession(familyId);
  }

  /// Maps Firebase Auth errors to the canonical taxonomy.
  AuthFailure _mapFirebaseError(FirebaseAuthException e) {
    switch (e.code) {
      case 'requires-recent-login':
        return AuthFailure.requiresRecentLogin;
      case 'user-disabled':
        return AuthFailure.userDisabled;
      case 'too-many-requests':
        return AuthFailure.tooManyRequests;
      case 'weak-password':
        return AuthFailure.weakPassword;
      case 'email-already-in-use':
        return AuthFailure.emailAlreadyInUse;
      default:
        return AuthFailure.unknown;
    }
  }

  // ============================================
  // Account Deactivation (backend API)
  // ============================================

  /// Deactivate user account with reason using backend API
  Future<Result<void>> deactivateAccount({
    required String userId,
    required String reason,
  }) async {
    final result = await _apiDatasource.deactivateAccount(
      userId: userId,
      reason: reason,
    );
    if (result.isError) {
      return Result.error(
        AuthFailure.deactivateAccountFailed.name,
        code: result.errorCode,
        statusCode: result.statusCode,
      );
    }
    return Result.success(null);
  }

  UserProfilePatch _mapApiDataToProfilePatch(
    Map<String, dynamic> data, {
    required User firebaseUser,
    String? photoUrl,
    String? phoneNumber,
    DateTime? phoneVerifiedAt,
    String? username,
    String? bio,
  }) {
    final profile = data['profile'];
    final profileMap = profile is Map ? profile.cast<String, dynamic>() : null;

    final resolvedPhotoUrl = photoUrl ?? profileMap?['avatar_url'] as String?;
    final resolvedPhoneNumber =
        firebaseUser.phoneNumber ??
        phoneNumber ??
        profileMap?['phone_number'] as String? ??
        profileMap?['phoneNumber'] as String?;
    final resolvedUsername =
        username ??
        data['username'] as String? ??
        profileMap?['username'] as String?;
    final resolvedBio =
        bio ?? data['bio'] as String? ?? profileMap?['bio'] as String?;

    return UserProfilePatch(
      photoUrl: resolvedPhotoUrl,
      phoneNumber: resolvedPhoneNumber,
      phoneVerifiedAt: phoneVerifiedAt,
      username: resolvedUsername,
      bio: resolvedBio,
    );
  }

  Future<void> _clearStoredSessionTokens({
    required CredentialGate credentialGate,
    required int ticketGeneration,
  }) async {
    // Gated so a superseded complete-profile cannot clear a newer
    // session's credentials. Best-effort cleanup: the caller is already
    // failing, and a stale ticket means a newer transition owns the state.
    await credentialGate.clearCredentials(ticketGeneration: ticketGeneration);
  }
}
