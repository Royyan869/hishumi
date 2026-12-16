import 'package:dio/dio.dart';
import 'package:hishumi/core/api/request_ownership_metadata.dart';
import 'auth_controller.dart' show SessionBinding;

/// Centralized request-ownership capture (R1.2-A).
///
/// One mechanism stamps every ordinary request at creation time (inside
/// [ApiClient] HTTP methods, before Dio interceptors run) with the
/// originating [SessionBinding]. The interceptor later reads the stamp back
/// for safe refresh ownership — it never infers the owner at dispatch time.
///
/// Rules:
/// - The binding is read synchronously from the canonical session authority
///   ([sessionBindingProvider]) at creation time. No second authority exists.
/// - AUTH_BOOTSTRAP requests never receive a binding (explicit
///   [RequestOwnershipKeys.bootstrap] flag or a bootstrap path).
/// - An explicitly assigned owner is never overwritten.
/// - A missing binding leaves the request unstamped (anonymous, or a
///   binding-less restored session owned by the R2 restore-commit redesign).
class HishumiRequestClassifier {
  HishumiRequestClassifier._();

  /// Paths with explicit request-specific ownership (never stamped).
  ///
  /// Compared against the path normalized by [normalizePath] (the `/api/v1`
  /// prefix is stripped because call sites use both prefixed and bare
  /// paths). Logout/logout-all carry the live Authorization header but own
  /// their refresh-token identity in the body — they are bootstrap, not
  /// session-bound.
  static const Set<String> bootstrapPaths = {
    '/auth/firebase/exchange',
    '/auth/complete-profile',
    '/auth/refresh',
    '/auth/logout',
    '/auth/logout-all',
  };

  /// GET prefixes that may execute anonymously (OPTIONAL_AUTH).
  ///
  /// Everything else defaults to AUTH_REQUIRED. Classification is intentionally
  /// method-aware: only GETs on these prefixes are optional (e.g. POST
  /// /search/history is an authenticated write). GET /users/me is explicitly
  /// required — the self projection is never public.
  static const List<String> optionalAuthGetPrefixes = [
    '/feed',
    '/for-sale',
    '/search',
    '/posts',
    '/auctions',
    '/varieties',
    '/geographies',
  ];

  /// Strips the `/api/v1` prefix so prefixed and bare paths classify alike.
  static String normalizePath(String path) {
    if (path == '/api/v1') return '/';
    if (path.startsWith('/api/v1/')) return path.substring('/api/v1'.length);
    return path;
  }

  /// Classifies one request. Pure function of (path, method, flags) — no
  /// session reads, so it is unit-testable in isolation.
  static HishumiAuthMode classify(
    String path, {
    required String method,
    bool skipAuth = false,
    bool bootstrap = false,
  }) {
    if (bootstrap) return HishumiAuthMode.bootstrap;
    final normalized = normalizePath(path);
    if (bootstrapPaths.contains(normalized)) {
      return HishumiAuthMode.bootstrap;
    }
    // NOTE: a bare skipAuth flag does NOT imply bootstrap. Only the paths
    // above (or the explicit bootstrap flag) are bootstrap; any other
    // skipAuth caller keeps its own classification.
    if (method.toUpperCase() == 'GET') {
      if (normalized == '/users/me') return HishumiAuthMode.required;
      // Public single-user projections: /users/<id> (but never /users/me,
      // and never deeper authenticated sub-paths such as
      // /users/<id>/deactivate, which are non-GET anyway).
      if (normalized.startsWith('/users/') &&
          !normalized.substring('/users/'.length).contains('/')) {
        return HishumiAuthMode.optional;
      }
      for (final prefix in optionalAuthGetPrefixes) {
        if (normalized == prefix || normalized.startsWith('$prefix/')) {
          return HishumiAuthMode.optional;
        }
      }
    }
    return HishumiAuthMode.required;
  }
}

/// Reads the creation-time owner stamp back from a failed request.
///
/// Returns null when the request was created without an owner (bootstrap,
/// anonymous, or a binding-less restored session).
SessionBinding? readRequestOwner(RequestOptions options) {
  final owner = options.extra[RequestOwnershipKeys.owner];
  return owner is SessionBinding ? owner : null;
}

/// Reads the creation-time auth-mode classification back, if stamped.
HishumiAuthMode? readRequestAuthMode(RequestOptions options) {
  final mode = options.extra[RequestOwnershipKeys.authMode];
  return mode is HishumiAuthMode ? mode : null;
}

/// Builds the [ApiClient] stamper closing over the canonical binding.
///
/// [currentBinding] must synchronously return the live session binding at
/// call time (which IS request-creation time, since [ApiClient] invokes the
/// stamper before dispatching to Dio). Production passes the controller's
/// canonical binding projection; no second authority exists.
RequestOwnershipStamper buildRequestOwnershipStamper(
  SessionBinding? Function() currentBinding,
) {
  return (String path, String method, Options options) {
    final extra = options.extra ??= <String, dynamic>{};
    final callerBootstrap = extra[RequestOwnershipKeys.bootstrap] == true;
    final mode = HishumiRequestClassifier.classify(
      path,
      method: method,
      skipAuth: extra['skipAuth'] == true,
      bootstrap: callerBootstrap,
    );
    extra[RequestOwnershipKeys.authMode] = mode;
    if (mode == HishumiAuthMode.bootstrap) {
      // Never fabricate a binding for bootstrap work (startup restore,
      // exchange, refresh, logout family). An explicitly forced owner on a
      // bootstrap path is a programming error — drop it rather than honor it.
      extra.remove(RequestOwnershipKeys.owner);
      return;
    }
    // Never overwrite an explicitly assigned owner.
    if (extra.containsKey(RequestOwnershipKeys.owner)) return;
    final binding = currentBinding();
    if (binding != null) {
      extra[RequestOwnershipKeys.owner] = binding;
    }
  };
}
