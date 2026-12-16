import 'package:hishumi/generated/app_localizations.dart';

import '../../domain/entities/support_failure.dart';

/// Resolves a typed support failure name through the active catalog.
///
/// Returns `null` for an unknown value so callers can preserve a backend
/// message before falling back to their own copy.
String? supportFailureMessage(AppLocalizations l10n, String? raw) {
  final failure = supportFailureFromName(raw);
  if (failure == null) return null;
  switch (failure) {
    case SupportFailure.unknown:
      return l10n.supportFailureUnknown;
    case SupportFailure.createFailed:
      return l10n.supportFailureCreateFailed;
    case SupportFailure.emptyMessage:
      return l10n.supportFailureEmptyMessage;
    case SupportFailure.ticketNotFound:
      return l10n.supportFailureTicketNotFound;
    case SupportFailure.requestFailed:
      return l10n.supportFailureRequestFailed;
  }
}
