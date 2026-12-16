import 'package:hishumi/generated/app_localizations.dart';

import '../../domain/entities/auth_failure.dart';
import '../../domain/entities/auth_session.dart';

/// The single place an auth failure becomes language.
String authFailureMessage(AppLocalizations l10n, AuthFailure failure) {
  return switch (failure) {
    AuthFailure.invalidCredentials => l10n.authInvalidCredentials,
    AuthFailure.userNotFound => l10n.authUserNotFound,
    AuthFailure.wrongPassword => l10n.authWrongPassword,
    AuthFailure.invalidEmailFormat => l10n.authInvalidEmailFormat,
    AuthFailure.userDisabled => l10n.authUserDisabled,
    AuthFailure.tooManyRequests => l10n.authTooManyRequests,
    AuthFailure.emailAlreadyInUse => l10n.authEmailAlreadyInUse,
    AuthFailure.weakPassword => l10n.authWeakPassword,
    AuthFailure.operationNotAllowed => l10n.authOperationNotAllowed,
    AuthFailure.requiresRecentLogin => l10n.authRequiresRecentLogin,
    AuthFailure.networkUnavailable => l10n.authNetworkUnavailable,
    AuthFailure.googleUnavailable => l10n.authGoogleUnavailable,
    AuthFailure.googleCancelled => l10n.authGoogleCancelled,
    AuthFailure.googlePopupBlocked => l10n.authGooglePopupBlocked,
    AuthFailure.googleSignInFailed => l10n.authGoogleSignInFailed,
    AuthFailure.googlePlayServicesOutdated =>
      l10n.authGooglePlayServicesOutdated,
    AuthFailure.googleConfigError => l10n.authGoogleConfigError,
    AuthFailure.googleAlreadyLinked => l10n.authGoogleAlreadyLinked,
    AuthFailure.googleLinkFailed => l10n.authGoogleLinkFailed,
    AuthFailure.accountExistsDifferentCredential =>
      l10n.authAccountExistsDifferentCredential,
    AuthFailure.sessionNotFound => l10n.authSessionNotFound,
    AuthFailure.sessionExpired => l10n.authSessionExpired,
    AuthFailure.sessionUserMismatch => l10n.authSessionUserMismatch,
    AuthFailure.identityConflict => l10n.authIdentityConflict,
    AuthFailure.accountNotActive => l10n.authAccountNotActive,
    AuthFailure.backendSyncFailed => l10n.authBackendSyncFailed,
    AuthFailure.backendUserMissing => l10n.authBackendUserMissing,
    AuthFailure.usernameAlreadyExists => l10n.authUsernameAlreadyExists,
    AuthFailure.usernameRequired => l10n.authUsernameRequired,
    AuthFailure.termsAcceptanceRequired => l10n.mustAgreeTerms,
    AuthFailure.signUpFailed => l10n.authSignUpFailed,
    AuthFailure.signUpDataMissing => l10n.authSignUpDataMissing,
    AuthFailure.permissionDenied => l10n.authPermissionDenied,
    AuthFailure.signInFailed => l10n.authSignInFailed,
    AuthFailure.signOutFailed ||
    AuthFailure.signOutTimeout => l10n.authSignOutFailed,
    AuthFailure.resetPasswordFailed => l10n.passwordResetEmailFailed,
    AuthFailure.updateProfileFailed => l10n.authUpdateProfileFailed,
    AuthFailure.completeProfileFailed => l10n.authCompleteProfileFailed,
    AuthFailure.changePasswordFailed => l10n.authChangePasswordFailed,
    AuthFailure.deleteAccountFailed => l10n.accountDeleteFailed,
    AuthFailure.deactivateAccountFailed => l10n.failedToDeactivateAccount,
    AuthFailure.sendEmailVerificationFailed =>
      l10n.authSendEmailVerificationFailed,
    AuthFailure.invalidAuthState => l10n.authInvalidState,
    AuthFailure.unknown => l10n.authUnknownError,
  };
}

String registrationUsernameFailureMessage(
  AppLocalizations l10n,
  RegistrationUsernameFailure failure,
) {
  return switch (failure) {
    RegistrationUsernameFailure.taken => l10n.authUsernameTaken,
    RegistrationUsernameFailure.reserved => l10n.authUsernameReserved,
    RegistrationUsernameFailure.invalidFormat => l10n.authUsernameInvalidFormat,
    RegistrationUsernameFailure.immutable => l10n.authUsernameImmutable,
    RegistrationUsernameFailure.raceLost => l10n.authUsernameRaceLost,
  };
}

/// Device label for a session: server-provided name, then platform, then the
/// localized unknown-device fallback. Display copy lives here, never in the
/// domain entity.
String authSessionDeviceLabel(AppLocalizations l10n, AuthSession session) {
  final name = session.deviceName?.trim();
  if (name != null && name.isNotEmpty) return name;
  final platform = session.platform?.trim();
  if (platform != null && platform.isNotEmpty) {
    return _capitalizePlatform(platform);
  }
  return l10n.authUnknownDevice;
}

String _capitalizePlatform(String value) {
  switch (value.toLowerCase()) {
    case 'android':
      return 'Android';
    case 'ios':
      return 'iOS';
    case 'web':
      return 'Web';
    default:
      return value.length > 1
          ? '${value[0].toUpperCase()}${value.substring(1)}'
          : value.toUpperCase();
  }
}
