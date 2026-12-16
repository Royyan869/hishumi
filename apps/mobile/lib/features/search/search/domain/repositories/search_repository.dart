import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart'
    show Auction;
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart'
    show ForSale;
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

/// Search Repository Interface
///
/// Defines operations for searching across the application:
/// - Post search (universal content rows)
/// - Auction search (authoritative auction search)
/// - User search
/// - Search history management
///
/// SEARCH CONTRACT:
/// - Supports: ForSale, Auction, User, Post
/// - No AI/semantic search
/// - No hashtag search
abstract class SearchRepository {
  // =====================
  // Post Search
  // =====================

  /// Search posts (offset pagination).
  ///
  /// GET /api/v1/search/posts. `total`/`has_more` are the backend's
  /// PRE-ENFORCEMENT (candidate) pagination semantics: an empty visible page
  /// is terminal even when `has_more` is still true (tombstones drop at the
  /// projection boundary). The returned [PostSearchPage] carries the offset
  /// continuation so a consumer can reach results past page one.
  Future<Result<PostSearchPage>> searchPosts({
    required String query,
    int page = 1,
    int pageSize = 20,
  });

  // =====================
  // Auction Search (PHASE 3.5 - AUCTION SEARCH TRUTH COMPLETION)
  // =====================

  /// Search auctions with full-text search
  ///
  /// Uses authoritative auction search endpoint:
  /// GET /api/v1/search/auctions
  ///
  /// Only returns auctions with status IN ('scheduled', 'active').
  /// Ended, cancelled and lapsed auctions are NOT discoverable via search.
  ///
  /// Offset pagination with an EXACT eligible `total` (backend authority).
  /// The returned [AuctionSearchPage] carries that total together with the
  /// page's own offset/limit so a consumer can reach results past page one;
  /// dropping them makes items 21+ unreachable.
  Future<Result<AuctionSearchPage>> searchAuctions({
    required String query,
    int page = 1,
    int pageSize = 20,
    String sortBy = 'relevance',
    String sortDir = 'desc',
    int? minPrice,
    int? maxPrice,
    String? variety,
    String? provinceId,
    String? cityId,
    SearchFilters? filters,
  });

  // =====================
  // For Sale Search (REAL FOR SALE TAB)
  // =====================

  /// Search for-sale items with full-text search
  ///
  /// Uses the canonical Search-domain endpoint:
  /// GET /api/v1/search/for-sale
  ///
  /// Cursor keyset pagination (opaque [cursor] from the previous page's
  /// next_cursor). No sort surface — ordering is backend-authoritative.
  ///
  /// Returns ONLY the fields actually emitted by /search/for-sale —
  /// no fabricated quantity / status / visibility / for_sale_type.
  ///
  /// The returned page carries its own [ForSaleSearchPage.nextCursor] and
  /// [ForSaleSearchPage.hasMore] so a consumer can reach results past the
  /// first page. Dropping them makes items 21+ permanently unreachable.
  Future<Result<ForSaleSearchPage>> searchForSale({
    required String query,
    String? cursor,
    int limit = 20,
    int? minPrice,
    int? maxPrice,
    String? variety,
    String? provinceId,
    String? cityId,
    SearchFilters? filters,
  });

  // =====================
  // User Search
  // =====================

  /// Search users by username (offset pagination).
  ///
  /// GET /api/v1/search/users. `total` is the EXACT eligible match count.
  /// The returned [UserSearchPage] carries the offset continuation so a
  /// consumer can reach results past page one.
  Future<Result<UserSearchPage>> searchUsers({
    required String query,
    int page = 1,
    int pageSize = 20,
  });

  // =====================
  // Unified Search (All Types)
  // =====================

  /// Unified search across all content types.
  ///
  /// SECTION-BASED ALL (canonical): this is the single execution authority
  /// for a search query. It runs each canonical domain search in parallel
  /// and returns the results as separate domain collections ([users],
  /// [forSales], [auctions], [posts]), each in its own canonical backend
  /// order. There is no cross-domain flattening and no unified relevance
  /// ranking.
  ///
  /// [limit] is the per-domain page size (default 20).
  ///
  /// A2-1 FAN-OUT ISOLATION: the four domain searches execute in parallel
  /// and resolve independently. A failed domain does NOT discard the
  /// successful domains — the returned [UnifiedSearchResults] carries the
  /// successful collections plus a per-domain [DomainSearchError] for each
  /// failed domain (its collection is empty *because of the failure*, never
  /// a successful zero-result). Only when ALL four domains fail does this
  /// return a [Result.error].
  Future<Result<UnifiedSearchResults>> searchAll({
    required String query,
    SearchFilters? filters,
    int limit = 20,
  });
}

/// One page of For Sale search results.
///
/// [nextCursor] is opaque and must be passed back verbatim to fetch the next
/// page; it is null on the terminal page. [hasMore] is the backend's own
/// continuation flag — the UI uses it to decide whether a load-more
/// affordance exists at all.
class ForSaleSearchPage {
  final List<ForSaleSearchResult> items;
  final String? nextCursor;
  final bool hasMore;

  const ForSaleSearchPage({
    this.items = const [],
    this.nextCursor,
    this.hasMore = false,
  });

  bool get isEmpty => items.isEmpty;
}

/// One page of Auction search results.
///
/// Mirrors the backend contract for GET /api/v1/search/auctions:
/// `{ auctions, total, limit, offset }`, where [total] is the EXACT number
/// of eligible matches (not this page's length). [hasMore] is derived from
/// that authority so the consumer can walk past the first page; a page's
/// own length is never treated as the total.
class AuctionSearchPage {
  final List<AuctionSearchResult> items;
  final int total;
  final int limit;
  final int offset;

  const AuctionSearchPage({
    this.items = const [],
    this.total = 0,
    this.limit = 20,
    this.offset = 0,
  });

  bool get isEmpty => items.isEmpty;

  /// True when the backend reports eligible rows beyond this page.
  bool get hasMore => offset + items.length < total;

  /// The page number that produced this page (1-based).
  int get page => limit <= 0 ? 1 : offset ~/ limit + 1;

  /// The next offset-based page number to request.
  int get nextPage => page + 1;
}

/// One page of User search results.
///
/// Mirrors GET /api/v1/search/users: `{ users, total, limit, offset }` where
/// [total] is the EXACT eligible match count.
class UserSearchPage {
  final List<UserSearchResult> items;
  final int total;
  final int limit;
  final int offset;

  const UserSearchPage({
    this.items = const [],
    this.total = 0,
    this.limit = 20,
    this.offset = 0,
  });

  bool get isEmpty => items.isEmpty;

  /// True when the backend reports eligible rows beyond this page.
  bool get hasMore => offset + items.length < total;

  /// The page number that produced this page (1-based).
  int get page => limit <= 0 ? 1 : offset ~/ limit + 1;

  /// The next offset-based page number to request.
  int get nextPage => page + 1;
}

/// One page of Post search results.
///
/// Mirrors GET /api/v1/search/posts: `{ posts, total, limit, offset }`.
/// [total] and [hasMore] are PRE-ENFORCEMENT candidate semantics — a page can
/// be visibly empty (tombstones dropped) while [hasMore] is still true; the
/// consumer treats an empty visible page as terminal.
class PostSearchPage {
  final List<PostSearchResult> items;
  final int total;
  final int limit;
  final int offset;

  const PostSearchPage({
    this.items = const [],
    this.total = 0,
    this.limit = 20,
    this.offset = 0,
  });

  bool get isEmpty => items.isEmpty;

  /// Pre-enforcement continuation flag (candidate rows, not visible rows).
  bool get hasMore => offset + items.length < total;

  /// The page number that produced this page (1-based).
  int get page => limit <= 0 ? 1 : offset ~/ limit + 1;

  /// The next offset-based page number to request.
  int get nextPage => page + 1;
}

/// Post search result (from API)
///
/// Engagement counts (likesCount, commentsCount) are nullable because
/// /search/posts does NOT emit them. They are kept on the entity only
/// to leave room for a future backend contract; mappers must pass null
/// rather than fabricate a 0.
///
/// `lifecycle` carries the canonical governance lifecycle ({active,
/// unavailable, removed}) and is SEPARATE from raw `status`. Discovery
/// surfaces branch UX on this field; tombstones drop from the list,
/// unavailable items grey out. Default is active for backward compat.
class PostSearchResult {
  final String id;
  final String title;
  final String? description;
  final String status;
  final ContentLifecycle lifecycle;
  final String? thumbnailUrl;
  final double? price;
  final String authorId;
  final String authorUsername;
  final String? authorAvatarUrl;
  final int? likesCount;
  final int? commentsCount;
  final DateTime createdAt;

  /// E9.1 — Author user-identity lifecycle (banned/deleted user).
  /// Default active when wire omits the nested slot (pre-E9.1 / unknown).
  /// AXIS BOUNDARY: `lifecycle` above is the item-axis; this field is the
  /// author-identity axis. They are independent and must never be conflated.
  final ContentLifecycle authorLifecycle;

  const PostSearchResult({
    required this.id,
    required this.title,
    this.description,
    required this.status,
    this.lifecycle = ContentLifecycle.active,
    this.thumbnailUrl,
    this.price,
    required this.authorId,
    required this.authorUsername,
    this.authorAvatarUrl,
    this.likesCount,
    this.commentsCount,
    required this.createdAt,
    this.authorLifecycle = ContentLifecycle.active,
  });
}

/// User search result (from API)
class UserSearchResult {
  final String id;
  final String username;
  final String? avatarUrl;
  final String? bio;
  final bool? isFollowing;
  final bool isKycVerified;

  const UserSearchResult({
    required this.id,
    required this.username,
    this.avatarUrl,
    this.bio,
    this.isFollowing,
    this.isKycVerified = false,
  });
}

/// For Sale search result (from /api/v1/search/for-sale)
///
/// SKINNY TRUTHFUL ENTITY — only fields the discovery endpoint emits.
/// DO NOT ADD: quantity, status, visibility, or any fabricated type field,
/// updated_at, engagement counts — none of these are emitted by
/// /search/for-sale.
///
/// Owner-truth identity (`sellerUsername`, `sellerFarmName`,
/// `sellerAvatarUrl`) is the public seller identity surface.
///
/// `sellerUserLifecycle` is the user-identity axis (E8.4). It is
/// SEPARATE from any seller-trust axis (`seller.lifecycle` is reserved
/// and never consumed). Default = active for pre-E8.1 payloads.
class ForSaleSearchResult {
  final String id;
  final String title;
  final String description;
  final String variety;
  final num? price;
  final List<String> mediaUrls;
  final String? thumbnailUrl;
  final String sellerId;
  final DateTime createdAt;

  // Owner Truth identity fields (username/farmName/avatar).
  final String? sellerUsername;
  final String? sellerFarmName;
  final String? sellerAvatarUrl;

  // E8.4 — Seller user-axis lifecycle (banned/deleted user). Default
  // active when wire omits the nested slot (pre-E8.1 / unknown values).
  final ContentLifecycle sellerUserLifecycle;

  // Seller-trust axis lifecycle (subscription expired/lapsed). Default
  // active when wire omits the field (pre-convergence / unknown values).
  final ContentLifecycle sellerTrustLifecycle;

  /// Canonical domain entity built from the SAME wire row via the browse
  /// mapper. Non-null when the backend emitted the canonical commerce fields;
  /// null on legacy/synthetic payloads (the UI then renders the Search row).
  final ForSale? canonical;

  const ForSaleSearchResult({
    required this.id,
    required this.title,
    required this.description,
    required this.variety,
    this.price,
    required this.mediaUrls,
    this.thumbnailUrl,
    required this.sellerId,
    required this.createdAt,
    this.sellerUsername,
    this.sellerFarmName,
    this.sellerAvatarUrl,
    this.sellerUserLifecycle = ContentLifecycle.active,
    this.sellerTrustLifecycle = ContentLifecycle.active,
    this.canonical,
  });
}

/// Auction search result (from API)
///
/// Authoritative auction search result from GET /api/v1/search/auctions.
///
/// Owner-truth identity (`sellerUsername`, `sellerFarmName`,
/// `sellerAvatarUrl`) is the public seller identity surface.
class AuctionSearchResult {
  final String id;
  final String sellerId;
  final String productId;
  final String title;
  final String description;
  final int startPrice;
  final int? currentBid;
  final int? buyNowPrice;
  final DateTime startAt;
  final DateTime endAt;
  final String status; // public phase: "scheduled" or "active" only
  final String? thumbnailUrl;
  final int bidCount;
  final DateTime createdAt;

  // Owner Truth identity fields (username/farmName/avatar).
  final String? sellerUsername;
  final String? sellerFarmName;
  final String? sellerAvatarUrl;

  // E8.4 — Seller user-axis lifecycle (banned/deleted user). Default
  // active when wire omits the nested slot (pre-E8.1 / unknown values).
  final ContentLifecycle sellerUserLifecycle;

  // Seller-trust axis lifecycle (subscription expired/lapsed). Default
  // active when wire omits the field (pre-convergence / unknown values).
  final ContentLifecycle sellerTrustLifecycle;

  /// Canonical domain entity built from the SAME wire row via the browse
  /// mapper. Non-null when the backend emitted the canonical commerce fields;
  /// null on legacy/synthetic payloads (the UI then renders the Search row).
  final Auction? canonical;

  const AuctionSearchResult({
    required this.id,
    required this.sellerId,
    required this.productId,
    required this.title,
    required this.description,
    required this.startPrice,
    this.currentBid,
    this.buyNowPrice,
    required this.startAt,
    required this.endAt,
    required this.status,
    this.thumbnailUrl,
    required this.bidCount,
    required this.createdAt,
    this.sellerUsername,
    this.sellerFarmName,
    this.sellerAvatarUrl,
    this.sellerUserLifecycle = ContentLifecycle.active,
    this.sellerTrustLifecycle = ContentLifecycle.active,
    this.canonical,
  });

  /// Returns the display price (current bid if exists, otherwise start price)
  int get displayPrice => currentBid ?? startPrice;

  /// Check if auction is currently active
  bool get isActive => status == 'active';

  /// Check if auction is scheduled (upcoming)
  bool get isScheduled => status == 'scheduled';

  /// Check if auction has ended
  bool get isEnded => status == 'ended';
}
