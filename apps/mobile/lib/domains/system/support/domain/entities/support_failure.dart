/// Language-neutral identity for support-ticket failures.
enum SupportFailure {
  unknown,
  createFailed,
  emptyMessage,
  ticketNotFound,
  requestFailed,
}

SupportFailure? supportFailureFromName(String? value) {
  if (value == null) return null;
  for (final failure in SupportFailure.values) {
    if (failure.name == value) return failure;
  }
  return null;
}
