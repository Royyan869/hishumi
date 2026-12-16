import 'package:firebase_auth/firebase_auth.dart';
import 'package:hishumi/core/core.dart';
import '../../domain/entities/auth_failure.dart';
import '../../domain/entities/firebase_principal.dart';

/// Sign Up Repository - Handles user registration operations
///
/// 🔒 DETERMINISTIC FLOW: Only creates Firebase identity.
/// Does NOT create domain AuthUser - that comes from backend via /users/me.
///
/// MIGRATION NOTES:
/// - Firestore writes removed (auth_users, profiles, reserved_usernames)
/// - User data now synced to Go backend via UserSyncService
/// - Firebase Auth retained for authentication only
class AuthSignUpRepository {
  final FirebaseAuth _firebaseAuth;

  AuthSignUpRepository({FirebaseAuth? firebaseAuth})
    : _firebaseAuth = firebaseAuth ?? FirebaseAuth.instance;

  Future<Result<FirebasePrincipal>> signUpWithEmail({
    required String email,
    required String password,
  }) async {
    try {
      final credential = await _firebaseAuth.createUserWithEmailAndPassword(
        email: email,
        password: password,
      );

      if (credential.user != null) {
        await credential.user!.reload();

        final updatedUser = _firebaseAuth.currentUser!;

        // Send email verification
        await updatedUser.sendEmailVerification();

        // EMAIL REGISTER DIAGNOSTIC: User setup complete

        // 🔒 DETERMINISTIC: Return void - AuthUser comes from backend via /users/me
        return Result.success(FirebasePrincipal.fromFirebaseUser(updatedUser));
      } else {
        return Result.error(AuthFailure.signUpFailed.name);
      }
    } on FirebaseAuthException catch (e) {
      return Result.error(_mapFirebaseError(e).name);
    } catch (e) {
      // Handle username conflict errors (from Go backend)
      if (e.toString().contains('username') ||
          e.toString().contains('already exists')) {
        return Result.error(AuthFailure.usernameAlreadyExists.name);
      }

      // Handle permission errors
      if (e.toString().contains('permission-denied')) {
        return Result.error(AuthFailure.permissionDenied.name);
      }

      return Result.error(AuthFailure.signUpFailed.name);
    }
  }

  /// Maps Firebase Auth errors to the canonical taxonomy.
  /// `email-already-in-use` is the canonical duplicate-email signal that
  /// Firebase already enforces — no pre-flight `fetchSignInMethodsForEmail`
  /// is introduced.
  AuthFailure _mapFirebaseError(FirebaseAuthException e) {
    switch (e.code) {
      case 'email-already-in-use':
        return AuthFailure.emailAlreadyInUse;
      case 'weak-password':
        return AuthFailure.weakPassword;
      case 'invalid-email':
        return AuthFailure.invalidEmailFormat;
      case 'operation-not-allowed':
        return AuthFailure.operationNotAllowed;
      default:
        return AuthFailure.unknown;
    }
  }
}
