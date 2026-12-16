/// Canonical, machine-readable media upload failure taxonomy.
///
/// S3Service and the thin upload services never produce display copy. They
/// return [MediaUploadFailure.name] as the [Result.error] code; presentation
/// resolves it through `mediaUploadFailureMessage(l10n, failure)`.
enum MediaUploadFailure {
  fileNotFound,
  presignFailed,
  invalidPresignResponse,
  invalidReadUrl,
  mediaRegisterFailed,
  invalidMediaRegistration,
  unsupportedMediaType,
  webUploadDisabled,
  uploadFailed,
  uploadConflict,
  networkUnavailable,
  kycPresignFailed,
  invalidKycResponse,
  kycUploadFailed,
  unknown,
}

/// Parses a machine code produced by [MediaUploadFailure.name]. Absent or
/// unrecognised values collapse to [MediaUploadFailure.unknown].
MediaUploadFailure mediaUploadFailureFromCode(String? code) {
  if (code == null || code.isEmpty) return MediaUploadFailure.unknown;
  for (final failure in MediaUploadFailure.values) {
    if (failure.name == code) return failure;
  }
  return MediaUploadFailure.unknown;
}
