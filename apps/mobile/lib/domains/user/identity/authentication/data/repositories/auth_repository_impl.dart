import 'dart:async';

import 'package:firebase_auth/firebase_auth.dart';
import 'package:google_sign_in/google_sign_in.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/credential_gate.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import '../../domain/entities/auth_failure.dart';
import '../../domain/entities/user_profile_patch.dart';
import '../../domain/entities/firebase_principal.dart';
import '../repositories/auth_core_repository.dart';
import '../repositories/auth_google_repository.dart';
import '../repositories/auth_signup_repository.dart';
import '../repositories/auth_profile_repository.dart';
import '../datasources/auth_api_datasource.dart';

/// Authentication Repository Implementation - Delegating to specialized repositories
///
/// R4.1B DI MIGRATION: Removed ApiDI fallback from constructor
/// Previous implementation had fallback to ApiDI.apiClient and ApiDI.logger
/// which violated canonical DI path. Now requires explicit dependencies.
class AuthRepositoryImpl implements IAuthRepository {
  final AuthCoreRepository _coreRepository;
  final AuthGoogleRepository _googleRepository;
  final AuthSignUpRepository _signUpRepository;
  final AuthProfileRepository _profileRepository;

  AuthRepositoryImpl({
    FirebaseAuth? firebaseAuth,
    GoogleSignIn? googleSignIn,
    ILocalStorageService? localStorage,
    required AuthApiDatasource apiDatasource,
    UserApiDatasource? userDatasource,
  }) : _coreRepository = AuthCoreRepository(firebaseAuth: firebaseAuth),
       _googleRepository = AuthGoogleRepository(
         firebaseAuth: firebaseAuth,
         googleSignIn: googleSignIn,
       ),
       _signUpRepository = AuthSignUpRepository(firebaseAuth: firebaseAuth),
       _profileRepository = AuthProfileRepository(
         firebaseAuth: firebaseAuth,
         apiDatasource: apiDatasource,
         // CANONICAL /users/me: the shared UserApiDatasource implementation.
         // Default derives from the SAME ApiClient so direct constructions
         // (tests/host) keep one endpoint authority without extra wiring.
         userDatasource:
             userDatasource ?? UserApiDatasource(apiDatasource.apiClient),
         localStorage: localStorage,
       );

  // Core authentication operations
  @override
  Future<Result<FirebasePrincipal>> signInWithEmail({
    required String email,
    required String password,
  }) => _coreRepository.signInWithEmail(email: email, password: password);

  @override
  Future<Result<void>> signInWithGoogle({
    AuthCredential? pendingGoogleCredential,
  }) => _googleRepository.signInWithGoogle(
    pendingCredential: pendingGoogleCredential,
  );

  @override
  Future<Result<FirebasePrincipal>> signUpWithEmail({
    required String email,
    required String password,
  }) => _signUpRepository.signUpWithEmail(email: email, password: password);

  @override
  Future<Result<void>> signOut() async {
    try {
      // Bounded: neither the Firebase nor the Google SDK exposes a
      // cancellation API, so a hung platform-channel call would otherwise
      // stall the entire sign-out chain. Individual timeouts keep the two
      // providers independent; the outer timeout is a safety net.
      await Future.wait([
        _coreRepository.signOut().timeout(const Duration(seconds: 10)),
        _googleRepository.signOutGoogle().timeout(const Duration(seconds: 10)),
      ]).timeout(const Duration(seconds: 15));
      return Result.success(null);
    } on TimeoutException {
      return Result.error(AuthFailure.signOutTimeout.name);
    } catch (e) {
      return Result.error(AuthFailure.signOutFailed.name);
    }
  }

  @override
  Future<Result<void>> logoutCurrentSession({
    required String refreshToken,
    String? fcmToken,
    String? deviceId,
  }) {
    return _profileRepository.logoutCurrentSession(
      refreshToken: refreshToken,
      fcmToken: fcmToken,
      deviceId: deviceId,
    );
  }

  @override
  Future<Result<void>> logoutAllSessions({bool deactivateFcmTokens = true}) {
    return _profileRepository.logoutAllSessions(
      deactivateFcmTokens: deactivateFcmTokens,
    );
  }

  @override
  Future<Result<List<AuthSessionDto>>> getActiveSessions() {
    return _profileRepository.getActiveSessions();
  }

  @override
  Future<Result<void>> revokeSession(String familyId) {
    return _profileRepository.revokeSession(familyId);
  }

  // Profile operations
  @override
  Future<Result<void>> resetPassword({required String email}) =>
      _profileRepository.resetPassword(email: email);

  @override
  Future<Result<void>> sendEmailVerification() =>
      _profileRepository.sendEmailVerification();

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
  }) => _profileRepository.updateProfile(
    photoUrl: photoUrl,
    phoneNumber: phoneNumber,
    phoneVerifiedAt: phoneVerifiedAt,
    username: username,
    bio: bio,
    coverPhotoUrl: coverPhotoUrl,
    instagramHandle: instagramHandle,
    facebookHandle: facebookHandle,
    tiktokHandle: tiktokHandle,
    twitterHandle: twitterHandle,
  );

  @override
  Future<Result<AuthUser>> completeProfile({
    required String username,
    required CredentialGate credentialGate,
    required int ticketGeneration,
  }) =>
      _profileRepository.completeProfile(
        username: username,
        credentialGate: credentialGate,
        ticketGeneration: ticketGeneration,
      );

  @override
  Future<Result<void>> changePassword({
    required String currentPassword,
    required String newPassword,
  }) => _profileRepository.changePassword(
    currentPassword: currentPassword,
    newPassword: newPassword,
  );

  @override
  Future<Result<void>> deleteAccount() => _profileRepository.deleteAccount();

  @override
  Future<Result<void>> deactivateAccount({
    required String userId,
    required String reason,
  }) => _profileRepository.deactivateAccount(userId: userId, reason: reason);
}
