/// Canonical public deep-link ingress for the four shareable HiShumi URLs.
///
/// The single authority for mapping an inbound public URL to an internal route
/// location, plus strict validation. Pure module (no Flutter binding, no
/// router) so it is exhaustively unit-testable.
///
/// Canonical public URLs (Owner decision H.4.6; produced by
/// `domains/social/share/.../share_target.dart`):
///
///   https://hishumi.com/post/:id   -> /post/:postId
///   https://hishumi.com/for-sale/:id  -> /for-sale/:forSaleId
///   https://hishumi.com/auction/:id   -> /auction/:auctionId
///   https://hishumi.com/profile/:id   -> /user/:userId
///
/// The app's internal route for viewing another user is `/user/:userId`
/// (`RoutePaths.userProfile`); the public URL is `/profile/:id`. The mapping
/// below is the ONE place that translation lives.
library;

/// The canonical public host every shareable HTTPS URL uses.
const String kCanonicalPublicHost = 'hishumi.com';

/// Reserved `/profile/*` sub-segments that are app-internal routes — never a
/// public user id. Kept here as the single authority shared with
/// `_normalizeProfileIngress`.
const Set<String> kReservedProfileSegments = {
  'edit',
  'personal-info',
  'addresses',
};

const int _maxIdLength = 128;

Uri? _tryParse(String raw) {
  try {
    return Uri.parse(raw);
  } catch (_) {
    return null;
  }
}

/// Normalizes and validates an id path segment. Returns null when the segment
/// is not a usable id (empty, contains a separator/control character, or is
/// unreasonably long). No format (e.g. UUID) is assumed — the internal routes
/// carry the id as an opaque path segment.
String? _normalizedId(String raw) {
  final id = raw.trim();
  if (id.isEmpty || id.length > _maxIdLength) return null;
  if (id.contains('/') || id.contains(r'\')) return null;
  for (final codeUnit in id.codeUnits) {
    if (codeUnit <= 0x1F || codeUnit == 0x7F) return null;
  }
  return id;
}

/// Strictly resolves a canonical **public** HTTPS URL to its internal route
/// location. Returns null for anything that is not exactly one of the four
/// canonical shapes (wrong scheme, wrong host, unknown/partial/extra path
/// segments, empty/invalid id, reserved profile sub-route).
String? resolveCanonicalPublicLocation(Uri uri) {
  if (uri.scheme != 'https') return null;
  if (uri.host.toLowerCase() != kCanonicalPublicHost) return null;

  final segments = uri.pathSegments;
  if (segments.length != 2) return null;

  final id = _normalizedId(segments[1]);
  if (id == null) return null;

  switch (segments[0]) {
    case 'post':
      return '/post/$id';
    case 'for-sale':
      return '/for-sale/$id';
    case 'auction':
      return '/auction/$id';
    case 'profile':
      if (kReservedProfileSegments.contains(segments[1])) return null;
      return '/user/$id';
    default:
      return null;
  }
}

/// Resolves an inbound URI for the router's redirect.
///
/// - For an `http`/`https` URL (i.e. a platform-delivered web link), the result
///   is STRICT: a canonical URL maps to its internal location; any other web
///   URL (wrong host/scheme, unknown/partial/extra path, bad id) returns null,
///   meaning "do not navigate to it".
/// - Otherwise (internal navigation with no scheme, or a non-web scheme such as
///   `hishumi://`), the existing path-based behavior is preserved: the URI path
///   is returned unchanged.
String? resolveInboundLocation(Uri uri) {
  final scheme = uri.scheme;
  if (scheme == 'http' || scheme == 'https') {
    return resolveCanonicalPublicLocation(uri);
  }
  return uri.path;
}

/// Holds a cold-start public deep link until the app is ready, then hands it to
/// the router EXACTLY once.
///
/// A cold-start URL arrives as the platform default route
/// (`PlatformDispatcher.defaultRouteName`). The router cannot apply it directly
/// at construction because the auth/sync guard parks the app on `/splash` until
/// session bootstrap completes; applying it too early would be dropped. This
/// holder defers it until the guard stops bouncing.
class ColdStartDeepLink {
  ColdStartDeepLink(String? defaultRouteName)
    : _pending = defaultRouteName == null
          ? null
          : resolveCanonicalPublicLocation(
              _tryParse(defaultRouteName) ?? Uri(),
            );

  String? _pending;

  bool get hasPending => _pending != null;

  /// Returns the pending internal location and clears it, but ONLY once the app
  /// is ready (not syncing the session, not still initializing). Returns null
  /// otherwise, leaving the pending link armed for a later evaluation. Cleared
  /// on first successful consume, so the link is applied at most once.
  String? consume({
    required bool isSyncingWithBackend,
    required bool initializing,
  }) {
    if (_pending == null || isSyncingWithBackend || initializing) return null;
    final target = _pending;
    _pending = null;
    return target;
  }
}
