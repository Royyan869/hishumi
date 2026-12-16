import 'package:dio/dio.dart';

/// Wire-format contract for request ownership (R1.2-A).
///
/// This file lives in core because BOTH sides of the HTTP boundary need it
/// without creating a core -> feature import:
/// - [ApiClient] stamps ordinary requests at creation time via the static
///   [ApiClient.ownershipStamper] (the stamper implementation itself lives
///   in the auth feature and owns the [SessionBinding] semantics).
/// - [AuthInterceptor] reads the stamped owner back from
///   `RequestOptions.extra` and delegates owned 401s to the static
///   [AuthInterceptor.ownedRefreshHandler].
///
/// All values are same-isolate object references (never serialized). The
/// owner slot carries an opaque object: the interceptor never interprets it,
/// it only tests presence (`!= null`) before delegating. Interpretation
/// (binding equality, currency) belongs to the auth feature.
abstract final class RequestOwnershipKeys {
  /// Extra slot holding the opaque creation-time request owner.
  ///
  /// Written at request-creation time by the auth feature's stamper; read at
  /// 401 time by [AuthInterceptor] to decide between the owned refresh path
  /// and the legacy path. Absent means ownership is unknown (anonymous or a
  /// binding-less session owned by the R2 restore-commit redesign).
  static const String owner = 'hishumi.session_owner';

  /// Extra slot holding the [HishumiAuthMode] assigned at creation time.
  static const String authMode = 'hishumi.auth_mode';

  /// Extra slot a call site sets to `true` to force bootstrap treatment.
  ///
  /// Used by startup restore for requests (e.g. GET /users/me) whose path
  /// alone cannot distinguish the boot-hydration use from the normal
  /// authenticated use. The stamper honors this flag and never stamps an
  /// owner on such requests.
  static const String bootstrap = 'hishumi.bootstrap';
}

/// Authenticated-request classification used at creation time (R1.2-A).
///
/// - [required]: a valid SessionBinding is expected; an unbound or stale
///   request must never silently adopt another account (full dispatch
///   rejection belongs to R1.3; this slice only records the classification).
/// - [optional]: may execute anonymously (public browse/projections); a stale
///   binding must never cause another account's token to be attached.
/// - [bootstrap]: explicit request-specific ownership (exchange,
///   complete-profile, refresh, logout, logout-all, startup restore).
///   Never receives a stamped SessionBinding.
enum HishumiAuthMode {
  required,
  optional,
  bootstrap,
}

/// Stamps creation-time ownership metadata onto an outgoing request.
///
/// Invoked synchronously by [ApiClient] HTTP methods (request creation),
/// before the request reaches Dio interceptors (dispatch). Implementations
/// must be synchronous, non-throwing, and must never overwrite an explicitly
/// assigned owner or stamp a bootstrap request.
typedef RequestOwnershipStamper =
    void Function(String path, String method, Options options);

/// Owned-401 handling contract (R1.2-B).
///
/// Implemented in the auth feature ([InterceptorRefreshHandler]), which owns
/// the [RefreshCoordinator], the [CredentialGate] ticket discipline, and the
/// binding-currency rules. [AuthInterceptor] delegates to this hook only when
/// the failed request carries a creation-time owner; otherwise it keeps the
/// legacy storage-based single-flight path (binding-less restored sessions
/// until the R2 restore-commit redesign).
abstract interface class AuthRefreshHandler {
  /// Handles a 401 for a request that carries a creation-time owner.
  ///
  /// Either resolves the retried response via [handler], or forwards the
  /// original error via `handler.next(err)` (fail closed: no refresh, no
  /// replay, no expiry signal for another era).
  Future<void> handleUnauthorized(
    DioException err,
    ErrorInterceptorHandler handler,
  );
}
