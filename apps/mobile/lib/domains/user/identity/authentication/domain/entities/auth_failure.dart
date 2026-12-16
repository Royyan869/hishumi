/// Canonical, machine-readable auth failure taxonomy.
///
/// Data and domain code never produce display copy. A repository returns
/// [AuthFailure.name] as the [Result.error] code; presentation resolves it
/// through `authFailureMessage(l10n, failure)`.
enum AuthFailure {
  // Credentials / Firebase identity.
  invalidCredentials,
  userNotFound,
  wrongPassword,
  invalidEmailFormat,
  userDisabled,
  tooManyRequests,
  emailAlreadyInUse,
  weakPassword,
  operationNotAllowed,
  requiresRecentLogin,
  networkUnavailable,

  // Google provider.
  googleUnavailable,
  googleCancelled,
  googlePopupBlocked,
  googleSignInFailed,
  googlePlayServicesOutdated,
  googleConfigError,
  googleAlreadyLinked,
  googleLinkFailed,
  accountExistsDifferentCredential,

  // Session / backend.
  sessionNotFound,
  sessionExpired,
  sessionUserMismatch,
  // The account row for this email is bound to a different Firebase UID
  // (backend 409 IDENTITY_CONFLICT). Never re-bound automatically — the
  // sign-in method that owns the binding must be used (or support).
  identityConflict,
  accountNotActive,
  backendSyncFailed,
  backendUserMissing,

  // Registration.
  usernameAlreadyExists,
  usernameRequired,
  signUpFailed,
  signUpDataMissing,
  permissionDenied,
  // 3A: the backend (acceptance authority) refused the exchange because the
  // presented Terms acceptance is missing or stale while an active version
  // is configured. Explicit retry-after-accept state, never a sign-out.
  termsAcceptanceRequired,

  // Operation-specific.
  signInFailed,
  signOutFailed,
  signOutTimeout,
  resetPasswordFailed,
  updateProfileFailed,
  completeProfileFailed,
  changePasswordFailed,
  deleteAccountFailed,
  deactivateAccountFailed,
  sendEmailVerificationFailed,
  invalidAuthState,

  unknown,
}

/// Parses a machine code produced by [AuthFailure.name]. Unknown or absent
/// values collapse to [AuthFailure.unknown]; they never become display copy.
AuthFailure authFailureFromCode(String? code) {
  if (code == null || code.isEmpty) return AuthFailure.unknown;
  for (final failure in AuthFailure.values) {
    if (failure.name == code) return failure;
  }
  return AuthFailure.unknown;
}

/// Backend-owned username rejection taxonomy (Stage 1A contract).
enum RegistrationUsernameFailure {
  taken,
  reserved,
  invalidFormat,
  immutable,

  /// 409 race: the username passed pre-checks but lost the unique commit.
  raceLost,
}

/// Maps the backend's username rejection codes. Returns null when the code is
/// not a canonical username rejection (the caller keeps its normal flow).
RegistrationUsernameFailure? registrationUsernameFailureFromCode(String? code) {
  switch (code) {
    case 'USERNAME_TAKEN':
      return RegistrationUsernameFailure.taken;
    case 'USERNAME_RESERVED':
      return RegistrationUsernameFailure.reserved;
    case 'USERNAME_INVALID_FORMAT':
      return RegistrationUsernameFailure.invalidFormat;
    case 'USERNAME_IMMUTABLE':
      return RegistrationUsernameFailure.immutable;
  }
  return null;
}
