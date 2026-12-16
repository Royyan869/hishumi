import 'package:equatable/equatable.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart'
    show Auction;
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart'
    show ForSale;

/// Type of searchable content in the platform
enum SearchResultType { user, forSale, externalProduct, auction, post }

/// Per-domain failure identity for a Global Search execution.
///
/// A non-null [DomainSearchError] on a [UnifiedSearchResults] collection means
/// the domain request FAILED (transport, timeout, malformed payload, or a
/// backend 4xx/5xx such as 503 SEARCH_UNAVAILABLE) — it is NEVER an empty
/// success. An empty collection with a null error is a successful zero-result.
/// This distinction keeps a failed domain from rendering as "no results".
class DomainSearchError extends Equatable {
  /// Human-safe failure identity (backend code or failure name). Never raw
  /// exception text for display; safe to log, never shown verbatim.
  final String message;

  /// Machine-readable backend code when available (e.g. SEARCH_UNAVAILABLE,
  /// QUERY_TOO_BROAD). Null for transport-level failures.
  final String? code;

  /// HTTP status code when the failure came from an HTTP response.
  /// Null when the failure originated outside an HTTP response.
  final int? statusCode;

  const DomainSearchError({required this.message, this.code, this.statusCode});

  @override
  List<Object?> get props => [message, code, statusCode];
}

/// Polymorphic search result that can represent any searchable entity.
///
/// SECTION-BASED ALL (canonical): each search domain keeps its own
/// backend-ordered result list. There is deliberately NO cross-domain
/// relevance score — no producer ever filled one and no consumer may
/// rank domains against each other — so [SearchResult] carries no
/// relevance field.
class SearchResult extends Equatable {
  final String id;
  final SearchResultType type;
  final String title;
  final String? subtitle;
  final String? imageUrl;
  final String? description;
  final Map<String, dynamic> metadata;
  final DateTime createdAt;

  /// PROMOTION PHASE 4: Whether this result is promoted
  /// When true, this item appears in results due to active promotion
  final bool isPromoted;

  /// PROMOTION CANONICAL: contract ID of the promotion (if promoted).
  /// Carries promotion_contracts.id — the canonical identity. The legacy
  /// instance-id vocabulary is purged.
  final String? contractId;

  /// Canonical commerce domain entity for a For Sale / Auction row, built from
  /// the SAME wire payload via the Marketplace mapper. Null for Users/Posts,
  /// promoted sidecar rows, or legacy payloads that lack the canonical fields.
  ///
  /// When present, the commerce search tabs render the canonical Marketplace
  /// card (`ForSaleCard` / `AuctionCard`) from this entity.
  final ForSale? forSale;
  final Auction? auction;

  const SearchResult({
    required this.id,
    required this.type,
    required this.title,
    this.subtitle,
    this.imageUrl,
    this.description,
    this.metadata = const {},
    required this.createdAt,
    this.isPromoted = false,
    this.contractId,
    this.forSale,
    this.auction,
  });

  @override
  List<Object?> get props => [
    id,
    type,
    title,
    subtitle,
    imageUrl,
    description,
    metadata,
    createdAt,
    isPromoted,
    contractId,
    forSale,
    auction,
  ];

  SearchResult copyWith({
    String? id,
    SearchResultType? type,
    String? title,
    String? subtitle,
    String? imageUrl,
    String? description,
    Map<String, dynamic>? metadata,
    DateTime? createdAt,
    bool? isPromoted,
    String? contractId,
    ForSale? forSale,
    Auction? auction,
  }) {
    return SearchResult(
      id: id ?? this.id,
      type: type ?? this.type,
      title: title ?? this.title,
      subtitle: subtitle ?? this.subtitle,
      imageUrl: imageUrl ?? this.imageUrl,
      description: description ?? this.description,
      metadata: metadata ?? this.metadata,
      createdAt: createdAt ?? this.createdAt,
      isPromoted: isPromoted ?? this.isPromoted,
      contractId: contractId ?? this.contractId,
      forSale: forSale ?? this.forSale,
      auction: auction ?? this.auction,
    );
  }
}

/// Results of one canonical search execution, held as separate domain
/// collections.
///
/// The All tab is a SECTION-BASED multi-domain overview projected from
/// these collections — it never flattens them into one cross-domain list
/// and never applies a unified ranking:
///
/// ```text
/// SEARCH RESULTS
/// └── ALL
///     ├── Users    → max 3 preview (canonical User ordering)
///     ├── For Sale → max 5 preview (canonical For Sale ordering)
///     ├── Auctions → max 5 preview (canonical Auction ordering)
///     └── Post  → max 5 preview (canonical Post ordering)
/// ```
///
/// Each per-type tab reads the same domain collection; the All preview
/// caps are a rendering projection only and never truncate the collection
/// that backs a per-type tab.
class UnifiedSearchResults extends Equatable {
  final List<SearchResult> users;
  final List<SearchResult> forSales;
  final List<SearchResult> auctions;
  final List<SearchResult> posts;

  /// The canonical query that produced these collections.
  ///
  /// There is deliberately NO cross-domain `total` here. Each collection
  /// holds at most one canonical page, so a summed length would be a
  /// *displayed* count masquerading as an exact total. Exact totals belong
  /// to each domain's own page contract (Auction `total`, For Sale keyset
  /// continuation); this keeps "exact eligible total" and "rows currently
  /// displayed" from ever being conflated.
  final String query;

  /// For Sale keyset continuation. [forSalesNextCursor] is opaque and is
  /// passed back verbatim to fetch the next page; [forSalesHasMore] is the
  /// backend's own continuation flag. Both belong to the SAME page that
  /// produced [forSales] — dropping them makes results past page one
  /// unreachable.
  final String? forSalesNextCursor;
  final bool forSalesHasMore;

  /// Auction offset-pagination continuation. [auctionsHasMore] is the
  /// backend's exact-total continuation flag for the page that produced
  /// [auctions]; [auctionsNextPage] is the offset-derived page number to
  /// request next. Both belong to the SAME page as [auctions] — dropping
  /// them makes items past page one unreachable.
  final bool auctionsHasMore;
  final int? auctionsNextPage;

  /// User offset-pagination continuation (exact `total` authority).
  final bool usersHasMore;
  final int? usersNextPage;

  /// Post offset-pagination continuation (pre-enforcement `has_more`).
  final bool postsHasMore;
  final int? postsNextPage;

  /// Per-domain failure identities (A2-1 fan-out isolation).
  ///
  /// A non-null entry means that domain's request FAILED for this execution;
  /// its collection is empty *because of the failure*, not because nothing
  /// matched. A null entry with an empty collection is a successful
  /// zero-result. Failed domains carry `hasMore=false` and no continuation,
  /// so no load-more affordance is offered for them; retry is the full
  /// canonical re-search.
  final DomainSearchError? usersError;
  final DomainSearchError? forSalesError;
  final DomainSearchError? auctionsError;
  final DomainSearchError? postsError;

  const UnifiedSearchResults({
    this.users = const [],
    this.forSales = const [],
    this.auctions = const [],
    this.posts = const [],
    required this.query,
    this.forSalesNextCursor,
    this.forSalesHasMore = false,
    this.auctionsHasMore = false,
    this.auctionsNextPage,
    this.usersHasMore = false,
    this.usersNextPage,
    this.postsHasMore = false,
    this.postsNextPage,
    this.usersError,
    this.forSalesError,
    this.auctionsError,
    this.postsError,
  });

  @override
  List<Object?> get props => [
    users,
    forSales,
    auctions,
    posts,
    query,
    forSalesNextCursor,
    forSalesHasMore,
    auctionsHasMore,
    auctionsNextPage,
    usersHasMore,
    usersNextPage,
    postsHasMore,
    postsNextPage,
    usersError,
    forSalesError,
    auctionsError,
    postsError,
  ];

  /// True when the For Sale collection has another page behind the current one.
  bool get canLoadMoreForSales => forSalesHasMore && forSalesNextCursor != null;

  /// True when the Auction collection has another page behind the current one.
  bool get canLoadMoreAuctions => auctionsHasMore && auctionsNextPage != null;

  /// True when the User collection has another page behind the current one.
  bool get canLoadMoreUsers => usersHasMore && usersNextPage != null;

  /// True when the Post collection has another page behind the current one.
  bool get canLoadMorePosts => postsHasMore && postsNextPage != null;

  /// Copy with one or more domain collections / continuations replaced, every
  /// other field preserved.
  ///
  /// Used by the paging path so appending one domain's next page never resets
  /// another domain's pagination authority. `nextPage` uses `?? this.x`
  /// semantics; a terminal page is expressed by setting the matching
  /// `hasMore` to false, which is what the `canLoadMore*` gates require, so a
  /// stale `nextPage` can never re-enable paging once `hasMore` is false.
  UnifiedSearchResults copyWith({
    List<SearchResult>? users,
    List<SearchResult>? forSales,
    List<SearchResult>? auctions,
    List<SearchResult>? posts,
    String? query,
    String? forSalesNextCursor,
    bool? forSalesHasMore,
    bool? auctionsHasMore,
    int? auctionsNextPage,
    bool? usersHasMore,
    int? usersNextPage,
    bool? postsHasMore,
    int? postsNextPage,
    DomainSearchError? usersError,
    DomainSearchError? forSalesError,
    DomainSearchError? auctionsError,
    DomainSearchError? postsError,
  }) {
    return UnifiedSearchResults(
      users: users ?? this.users,
      forSales: forSales ?? this.forSales,
      auctions: auctions ?? this.auctions,
      posts: posts ?? this.posts,
      query: query ?? this.query,
      forSalesNextCursor: forSalesNextCursor ?? this.forSalesNextCursor,
      forSalesHasMore: forSalesHasMore ?? this.forSalesHasMore,
      auctionsHasMore: auctionsHasMore ?? this.auctionsHasMore,
      auctionsNextPage: auctionsNextPage ?? this.auctionsNextPage,
      usersHasMore: usersHasMore ?? this.usersHasMore,
      usersNextPage: usersNextPage ?? this.usersNextPage,
      postsHasMore: postsHasMore ?? this.postsHasMore,
      postsNextPage: postsNextPage ?? this.postsNextPage,
      usersError: usersError ?? this.usersError,
      forSalesError: forSalesError ?? this.forSalesError,
      auctionsError: auctionsError ?? this.auctionsError,
      postsError: postsError ?? this.postsError,
    );
  }

  /// Failure identity for a per-type tab page, or null when that domain
  /// did not fail. `externalProduct` rows share the For Sale surface.
  /// Null [type] (All overview) is never a domain failure.
  DomainSearchError? domainError(SearchResultType? type) {
    switch (type) {
      case SearchResultType.user:
        return usersError;
      case SearchResultType.forSale:
      case SearchResultType.externalProduct:
        return forSalesError;
      case SearchResultType.auction:
        return auctionsError;
      case SearchResultType.post:
        return postsError;
      case null:
        return null;
    }
  }

  /// True when at least one domain failed in this execution.
  bool get hasDomainErrors =>
      usersError != null ||
      forSalesError != null ||
      auctionsError != null ||
      postsError != null;

  /// Check if there are no results in any domain
  bool get isEmpty =>
      users.isEmpty && forSales.isEmpty && auctions.isEmpty && posts.isEmpty;

  /// Check if any domain has results
  bool get isNotEmpty => !isEmpty;
}
