/// Machine-readable follow/unfollow validation failures.
///
/// The use cases never produce display copy; presentation resolves these
/// through `followFailureMessage(l10n, failure)`.
enum FollowFailure { cannotFollowSelf, cannotUnfollowSelf }

/// Parses a failure code. Returns null for unrelated repository errors so the
/// caller keeps its generic fallback.
FollowFailure? followFailureFromCode(String? code) {
  if (code == null || code.isEmpty) return null;
  for (final failure in FollowFailure.values) {
    if (failure.name == code) return failure;
  }
  return null;
}
