/// Language-neutral identity for share failures.
///
/// Data layer stores [name]; presentation resolves it through the catalog.
enum ShareFailure {
  unknown,
  shareFailed,
  copyFailed,
  emailFailed,
  telegramFailed,
  whatsappFailed,
  whatsappNotInstalled,
  instagramUnavailable,
  imageRequired,
  captionEmpty,
  captionTooLong,
  postIdMissing,
  invalidTarget,
  internalDestination,

  /// Backend rejected a Share to Post with 403 REPOST_ORIGINAL_NOT_PUBLIC.
  /// The original Post is not public, so a repost cannot be created.
  repostOriginalNotPublic,

  /// A share channel (chat, external, copy link) was asked to distribute a
  /// non-public Post. Same canonical rule as [repostOriginalNotPublic].
  shareOriginalNotPublic,
}

ShareFailure? shareFailureFromName(String? value) {
  if (value == null) return null;
  for (final failure in ShareFailure.values) {
    if (failure.name == value) return failure;
  }
  return null;
}
