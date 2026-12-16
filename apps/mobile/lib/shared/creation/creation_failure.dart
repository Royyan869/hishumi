/// Canonical, machine-readable creation lifecycle failure taxonomy.
///
/// The lifecycle manager never produces display copy. It records a typed
/// failure on the intent; presentation resolves it through
/// `creationFailureMessage(l10n, failure)`.
enum CreationFailure {
  emptyContent,
  uploadPhotoFailed,
  uploadVideoFailed,
  createPostFailed,
  createForSaleFailed,
  createAuctionFailed,
  mediaStagingExpired,
  unexpected,
}

/// Parses a persisted machine code. Absent or unrecognised values return null
/// so the surface can fall back to its generic copy.
CreationFailure? creationFailureFromCode(String? code) {
  if (code == null || code.isEmpty) return null;
  for (final failure in CreationFailure.values) {
    if (failure.name == code) return failure;
  }
  return null;
}
