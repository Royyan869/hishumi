import 'package:firebase_auth/firebase_auth.dart';
import 'package:hishumi/core/core.dart';

import '../../domain/entities/auth_failure.dart';
import '../../domain/entities/firebase_principal.dart';

/// Core Authentication Repository - Handles basic auth operations.
///
/// Firebase Auth remains identity-only. Backend account hydration is handled
/// separately by the controller.
class AuthCoreRepository {
  final FirebaseAuth _firebaseAuth;

  AuthCoreRepository({FirebaseAuth? firebaseAuth})
    : _firebaseAuth = firebaseAuth ?? FirebaseAuth.instance;

  Future<Result<FirebasePrincipal>> signInWithEmail({
    required String email,
    required String password,
  }) async {
    try {
      final credential = await _firebaseAuth.signInWithEmailAndPassword(
        email: email,
        password: password,
      );

      if (credential.user != null) {
        return Result.success(
          FirebasePrincipal.fromFirebaseUser(credential.user!),
        );
      }
      return Result.error(AuthFailure.userNotFound.name);
    } on FirebaseAuthException catch (e) {
      return Result.error(_mapFirebaseError(e).name);
    } catch (e) {
      return Result.error(AuthFailure.signInFailed.name);
    }
  }

  /// Firebase-only sign-out. Local HiShumi credential termination is owned
  /// exclusively by [AuthController.signOut]/[signOutAll] via
  /// `clearHiShumiCredential()`. This method must NOT call `clear()` or
  /// `clearSecure()` (broad storage wipe).
  Future<Result<void>> signOut() async {
    try {
      await _firebaseAuth.signOut();
      return Result.success(null);
    } catch (e) {
      return Result.error(AuthFailure.signOutFailed.name);
    }
  }

  /// Maps Firebase Auth errors to the canonical taxonomy.
  AuthFailure _mapFirebaseError(FirebaseAuthException e) {
    switch (e.code) {
      case 'user-not-found':
        return AuthFailure.userNotFound;
      case 'wrong-password':
        return AuthFailure.wrongPassword;
      case 'email-already-in-use':
        return AuthFailure.emailAlreadyInUse;
      case 'weak-password':
        return AuthFailure.weakPassword;
      case 'invalid-email':
        return AuthFailure.invalidEmailFormat;
      case 'requires-recent-login':
        return AuthFailure.requiresRecentLogin;
      case 'user-disabled':
        return AuthFailure.userDisabled;
      case 'too-many-requests':
        return AuthFailure.tooManyRequests;
      case 'invalid-credential':
      case 'invalid-login-credentials':
      case 'INVALID_LOGIN_CREDENTIALS':
        // Modern Firebase SDKs collapse wrong-password/user-not-found into
        // this single code. It is still a credential rejection, not an
        // unknown error — the user must see the canonical credential copy.
        return AuthFailure.invalidCredentials;
      case 'operation-not-allowed':
        return AuthFailure.operationNotAllowed;
      default:
        return AuthFailure.unknown;
    }
  }
}
