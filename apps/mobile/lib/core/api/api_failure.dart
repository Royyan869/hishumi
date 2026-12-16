import 'api_error_codes.dart' as codes;

/// Typed, language-neutral failure identity for the mobile API layer.
///
/// `Result.error` carries [name]; presentation resolves it through the active
/// catalog. Backend-provided human messages are preserved when no typed code
/// applies.
enum ApiFailure {
  unknown,
  noResponse,
  emptyResponse,
  invalidResponse,
  unexpected,
  timeout,
  cancelled,
  network,
  backendUnreachable,
  ssl,
  validation,
  unauthorized,
  forbidden,
  notFound,
  conflict,
  serverError,
  rateLimited,
}

ApiFailure? apiFailureFromName(String? value) {
  if (value == null) return null;
  for (final failure in ApiFailure.values) {
    if (failure.name == value) return failure;
  }
  return null;
}

/// Maps the transport/generic HTTP codes produced by [ApiException] to a typed
/// failure. Backend-specific business codes return `null` so their human
/// message is preserved.
ApiFailure? apiFailureFromExceptionCode(String? code) {
  switch (code) {
    case codes.backendUnreachable:
      return ApiFailure.backendUnreachable;
    case codes.requestTimeout:
      return ApiFailure.timeout;
    case codes.networkError:
      return ApiFailure.network;
    case codes.sslError:
      return ApiFailure.ssl;
    case codes.requestCancelled:
      return ApiFailure.cancelled;
    case codes.unknownError:
      return ApiFailure.unknown;
    case codes.noResponse:
      return ApiFailure.noResponse;
    case 'EMPTY_DATA':
      return ApiFailure.emptyResponse;
    case codes.unauthorized:
      return ApiFailure.unauthorized;
    case codes.forbidden:
      return ApiFailure.forbidden;
    case codes.notFound:
      return ApiFailure.notFound;
    case 'BAD_REQUEST':
    case 'VALIDATION_ERROR':
      return ApiFailure.validation;
    case 'CONFLICT':
      return ApiFailure.conflict;
    case 'RATE_LIMITED':
      return ApiFailure.rateLimited;
    case 'SERVER_ERROR':
      return ApiFailure.serverError;
  }
  return null;
}
