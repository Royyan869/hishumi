import '../../../core/api/api_failure.dart';
import '../../../generated/app_localizations.dart';

/// Resolves a typed API failure name through the active catalog.
///
/// Returns `null` for an unknown value so callers can preserve a backend
/// message before falling back to their own copy.
String? apiFailureMessage(AppLocalizations l10n, String? raw) {
  final failure = apiFailureFromName(raw) ?? apiFailureFromExceptionCode(raw);
  if (failure == null) return null;
  switch (failure) {
    case ApiFailure.unknown:
      return l10n.apiFailureUnknown;
    case ApiFailure.noResponse:
      return l10n.apiFailureNoResponse;
    case ApiFailure.emptyResponse:
      return l10n.apiFailureEmptyResponse;
    case ApiFailure.invalidResponse:
      return l10n.apiFailureInvalidResponse;
    case ApiFailure.unexpected:
      return l10n.apiFailureUnexpected;
    case ApiFailure.timeout:
      return l10n.apiFailureTimeout;
    case ApiFailure.cancelled:
      return l10n.apiFailureCancelled;
    case ApiFailure.network:
      return l10n.apiFailureNetwork;
    case ApiFailure.backendUnreachable:
      return l10n.apiFailureBackendUnreachable;
    case ApiFailure.ssl:
      return l10n.apiFailureSsl;
    case ApiFailure.validation:
      return l10n.apiFailureValidation;
    case ApiFailure.unauthorized:
      return l10n.apiFailureUnauthorized;
    case ApiFailure.forbidden:
      return l10n.apiFailureForbidden;
    case ApiFailure.notFound:
      return l10n.apiFailureNotFound;
    case ApiFailure.conflict:
      return l10n.apiFailureConflict;
    case ApiFailure.serverError:
      return l10n.apiFailureServer;
    case ApiFailure.rateLimited:
      return l10n.apiFailureRateLimited;
  }
}
