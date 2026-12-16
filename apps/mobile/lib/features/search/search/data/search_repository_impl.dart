import 'package:hishumi/core/api/api_failure.dart';
import 'package:hishumi/core/api/structured_api_exception.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/features/search/search/data/mappers/search_commerce_canonical_mapper.dart';
import 'package:hishumi/features/search/search/data/mappers/search_mapper.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart'
    show DomainSearchError, SearchResult, SearchResultType, UnifiedSearchResults;
import 'package:hishumi/features/search/search/domain/repositories/search_repository.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/models/seller_identity_data.dart';

/// Search Repository Implementation using API backend
///
/// FEDERATED SEARCH CONTRACT REALIGN PACK V1:
/// - Aligned with federated search backend endpoints
/// - Uses limit/offset pagination instead of page/pageSize
/// - Post search: /api/v1/search/posts
/// - Auction search: /api/v1/search/auctions (PHASE 3.5 - authoritative)
/// - User search: /api/v1/search/users
/// - For Sale search: /api/v1/search/for-sale (canonical Search domain)
/// - Search history: /api/v1/search/history
///
/// SEARCH CONTRACT:
/// - Supports: For Sale, Auction, User, Post
/// - No AI/semantic search
/// - No hashtag search
///
/// SECTION-BASED ALL (canonical):
/// [searchAll] executes the four canonical domain searches in parallel and
/// keeps the results as separate domain collections. Each collection keeps
/// its canonical backend ordering. There is NO flattening into a
/// cross-domain list, NO client-side relevance sort, and NO unified
/// ranking â€” the All tab renders these collections as independent sections.
class SearchRepositoryImpl implements SearchRepository {
  final SearchApiService _apiService;

  SearchRepositoryImpl(this._apiService);

  /// Convert a thrown failure into a `Result` failure.
  ///
  /// [StructuredApiException] is the bridge that carried the canonical API
  /// classification (`errorCode`, `details`) across the throw boundary, so a
  /// failed request answers with the backend's machine-readable identity
  /// instead of a bare message string.
  Result<T> _failure<T>(Object error) {
    if (error is StructuredApiException) {
      return Result.error(
        error.message,
        code: error.code,
        details: error.details,
      );
    }
    return Result.error(error.toString());
  }

  /// Forward the failure channels of an already-classified `Result`.
  Result<T> _propagate<T>(Result<Object?> source) => Result.error(
    source.error ?? ApiFailure.unknown.name,
    code: source.errorCode,
    statusCode: source.statusCode,
    details: source.errorDetails,
  );

  /// Record a failed domain's error identity for fan-out isolation.
  /// Success maps to null (no failure to record).
  DomainSearchError? _domainErrorOf(Result<Object?> result) {
    if (result.isSuccess) return null;
    return DomainSearchError(
      message: result.error ?? ApiFailure.unknown.name,
      code: result.errorCode,
      statusCode: result.statusCode,
    );
  }

  @override
  Future<Result<PostSearchPage>> searchPosts({
    required String query,
    int page = 1,
    int pageSize = 20,
  }) async {
    try {
      final offset = (page - 1) * pageSize;
      final response = await _apiService.searchPosts(
        query: query,
        limit: pageSize,
        offset: offset,
      );

      return Result.success(
        PostSearchPage(
          items: response.posts.map((dto) => dto.toDomain()).toList(),
          total: response.total,
          limit: response.limit,
          offset: response.offset,
        ),
      );
    } catch (e) {
      return _failure(e);
    }
  }

  @override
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
  }) async {
    try {
      final bundleResult = await _fetchForSaleSearchBundle(
        query: query,
        cursor: cursor,
        limit: limit,
        minPrice: minPrice,
        maxPrice: maxPrice,
        variety: variety,
        provinceId: provinceId,
        cityId: cityId,
        filters: filters,
      );
      if (bundleResult.isError) {
        return _propagate(bundleResult);
      }
      final bundle = bundleResult.data!;
      return Result.success(
        ForSaleSearchPage(
          items: bundle.items,
          nextCursor: bundle.nextCursor,
          hasMore: bundle.hasMore,
        ),
      );
    } catch (e) {
      return _failure(e);
    }
  }

  @override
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
  }) async {
    try {
      final offset = (page - 1) * pageSize;
      final response = await _apiService.searchAuctions(
        query: query,
        limit: pageSize,
        offset: offset,
        sortBy: sortBy,
        sortDir: sortDir,
        minPrice: minPrice,
        maxPrice: maxPrice,
        variety: variety,
        provinceId: provinceId,
        cityId: cityId,
        filters: filters,
      );
      return Result.success(
        AuctionSearchPage(
          items: response.auctions.map(_mapAuctionDtoToDomain).toList(),
          total: response.total,
          limit: response.limit,
          offset: response.offset,
        ),
      );
    } catch (e) {
      return _failure(e);
    }
  }

  @override
  Future<Result<UserSearchPage>> searchUsers({
    required String query,
    int page = 1,
    int pageSize = 20,
  }) async {
    try {
      final offset = (page - 1) * pageSize;
      final response = await _apiService.searchUsers(
        query: query,
        limit: pageSize,
        offset: offset,
      );

      return Result.success(
        UserSearchPage(
          items: response.users.map((dto) => dto.toDomain()).toList(),
          total: response.total,
          limit: response.limit,
          offset: response.offset,
        ),
      );
    } catch (e) {
      return _failure(e);
    }
  }

  @override
  Future<Result<UnifiedSearchResults>> searchAll({
    required String query,
    SearchFilters? filters,
    int limit = 20,
  }) async {
    try {
      // Execute the canonical domain searches in parallel â€” the single
      // execution authority for a query. [limit] is the per-domain page
      // size; each domain response keeps its canonical backend ordering.
      // Promoted sidecar stays tied to the same response bundle that
      // produced the organic items.
      final results = await Future.wait<Object?>([
        searchUsers(query: query, pageSize: limit),
        _fetchForSaleSearchBundle(
          query: query,
          limit: limit,
          minPrice: filters?.minPrice,
          maxPrice: filters?.maxPrice,
          variety: filters?.variety,
          provinceId: filters?.provinceId,
          cityId: filters?.cityId,
          filters: filters,
        ),
        _fetchAuctionSearchBundle(
          query: query,
          pageSize: limit,
          minPrice: filters?.minPrice,
          maxPrice: filters?.maxPrice,
          variety: filters?.variety,
          provinceId: filters?.provinceId,
          cityId: filters?.cityId,
          filters: filters,
        ),
        searchPosts(query: query, pageSize: limit),
      ]);

      final usersResult = results[0] as Result<UserSearchPage>;
      final forSalesBundleResult =
          results[1] as Result<_SearchResultBundle<ForSaleSearchResult>>;
      final auctionsBundleResult =
          results[2] as Result<_SearchResultBundle<AuctionSearchResult>>;
      final postsResult = results[3] as Result<PostSearchPage>;

      // A2-1 FAN-OUT ISOLATION: each domain resolves independently. A failed
      // domain records its error identity on the result instead of discarding
      // the successful domains. Only when ALL four domains fail does the
      // whole query fail (preserving the previous all-fail error identity in
      // users > forSale > auctions > posts priority order).
      final allFailed =
          usersResult.isError &&
          forSalesBundleResult.isError &&
          auctionsBundleResult.isError &&
          postsResult.isError;
      if (allFailed) {
        if (usersResult.isError) return _propagate(usersResult);
        if (forSalesBundleResult.isError) {
          return _propagate(forSalesBundleResult);
        }
        if (auctionsBundleResult.isError) {
          return _propagate(auctionsBundleResult);
        }
        return _propagate(postsResult);
      }

      // Convert domain results to generic SearchResults, merge promoted
      // sidecar. Each collection keeps its canonical domain order. Failed
      // domains contribute an empty collection (their error is recorded
      // below, so empty is never confused with a successful zero-result).
      final users = usersResult.isSuccess
          ? _mapUserResultsToGeneric(usersResult.data!.items)
          : const <SearchResult>[];
      final forSales = forSalesBundleResult.isSuccess
          ? _mergePromotedSidecar(
              _mapForSaleResultsToGeneric(forSalesBundleResult.data!.items),
              forSalesBundleResult.data!.promotedItems,
            )
          : const <SearchResult>[];
      final auctions = auctionsBundleResult.isSuccess
          ? _mergePromotedSidecar(
              _mapAuctionResultsToGeneric(auctionsBundleResult.data!.items),
              auctionsBundleResult.data!.promotedItems,
            )
          : const <SearchResult>[];
      final posts = postsResult.isSuccess
          ? _mapPostResultsToGeneric(postsResult.data!.items)
          : const <SearchResult>[];

      return Result.success(
        UnifiedSearchResults(
          users: users,
          forSales: forSales,
          auctions: auctions,
          posts: posts,
          query: query,
          // The For Sale page always carries its keyset continuation so the
          // For Sale tab can reach results past this page. A failed domain
          // carries no continuation (hasMore false, cursor/page null), so
          // no load-more affordance is offered for it.
          forSalesNextCursor: forSalesBundleResult.isSuccess
              ? forSalesBundleResult.data!.nextCursor
              : null,
          forSalesHasMore: forSalesBundleResult.isSuccess &&
              forSalesBundleResult.data!.hasMore,
          auctionsHasMore: auctionsBundleResult.isSuccess &&
              auctionsBundleResult.data!.hasMore,
          auctionsNextPage: auctionsBundleResult.isSuccess
              ? auctionsBundleResult.data!.nextPage
              : null,
          usersHasMore:
              usersResult.isSuccess && usersResult.data!.hasMore,
          usersNextPage:
              usersResult.isSuccess ? usersResult.data!.nextPage : null,
          postsHasMore:
              postsResult.isSuccess && postsResult.data!.hasMore,
          postsNextPage:
              postsResult.isSuccess ? postsResult.data!.nextPage : null,
          usersError: _domainErrorOf(usersResult),
          forSalesError: _domainErrorOf(forSalesBundleResult),
          auctionsError: _domainErrorOf(auctionsBundleResult),
          postsError: _domainErrorOf(postsResult),
        ),
      );
    } catch (e) {
      return _failure(e);
    }
  }

  // Helper methods

  Future<Result<_SearchResultBundle<ForSaleSearchResult>>>
  _fetchForSaleSearchBundle({
    required String query,
    String? cursor,
    int limit = 20,
    int? minPrice,
    int? maxPrice,
    String? variety,
    String? provinceId,
    String? cityId,
    SearchFilters? filters,
  }) async {
    try {
      final response = await _apiService.searchForSale(
        query: query,
        cursor: cursor,
        limit: limit,
        minPrice: minPrice,
        maxPrice: maxPrice,
        variety: variety,
        provinceId: provinceId,
        cityId: cityId,
        filters: filters,
      );
      return Result.success(
        _SearchResultBundle(
          items: response.forSales.map((dto) => dto.toDomain()).toList(),
          promotedItems: response.promotedItems,
          nextCursor: response.nextCursor,
          hasMore: response.hasMore,
        ),
      );
    } catch (e) {
      return _failure(e);
    }
  }

  Future<Result<_SearchResultBundle<AuctionSearchResult>>>
  _fetchAuctionSearchBundle({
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
  }) async {
    try {
      final offset = (page - 1) * pageSize;
      final response = await _apiService.searchAuctions(
        query: query,
        limit: pageSize,
        offset: offset,
        sortBy: sortBy,
        sortDir: sortDir,
        minPrice: minPrice,
        maxPrice: maxPrice,
        variety: variety,
        provinceId: provinceId,
        cityId: cityId,
        filters: filters,
      );
      final items = response.auctions.map(_mapAuctionDtoToDomain).toList();
      return Result.success(
        _SearchResultBundle(
          items: items,
          promotedItems: response.promotedItems,
          // Exact-total continuation: the backend's `total` is the eligible
          // match count, so has_more never treats a short page as terminal.
          hasMore: response.offset + items.length < response.total,
          nextPage: response.page + 1,
        ),
      );
    } catch (e) {
      return _failure(e);
    }
  }

  List<SearchResult> _mapUserResultsToGeneric(List<UserSearchResult> data) {
    return SearchRepositoryImpl.mapUserRowsToGeneric(data);
  }

  /// Public static form of the canonical User row projection, shared by the
  /// first page and the paging path (one projection authority).
  static List<SearchResult> mapUserRowsToGeneric(List<UserSearchResult> data) {
    return data
        .map(
          (r) => SearchResult(
            id: r.id,
            type: SearchResultType.user,
            title: '@${r.username}',
            subtitle: '@${r.username}',
            imageUrl: r.avatarUrl,
            metadata: {
              'username': r.username,
              'bio': r.bio,
              'isKycVerified': r.isKycVerified,
            },
            createdAt: DateTime.now(),
          ),
        )
        .toList();
  }

  /// REAL FOR SALE TAB: map ForSaleSearchResult to generic SearchResult.
  ///
  /// Owner Truth: subtitle prefers farmName, falling back to @username.
  /// When neither is present, subtitle is null (hide rather than fabricate).
  ///
  /// Mapping rules (no fabrication):
  /// - title    â† forSale title
  /// - subtitle â† sellerFarmName ?? '@sellerUsername' ?? null
  /// - imageUrl â† card thumbnail (Lambda image variant or video poster), or
  ///   null. A raw `media_urls` element is NEVER used: it can be a video file,
  ///   and handing a video to the image decoder is a guaranteed failure.
  /// - metadata â† {'price': ...} ONLY when price is non-null;
  ///              {'sellerId': ...} for downstream consumers.
  ///   No quantity / status / visibility / for_sale_type / engagement
  ///   are emitted by /search/for-sale, so none are added here.
  List<SearchResult> _mapForSaleResultsToGeneric(
    List<ForSaleSearchResult> data,
  ) {
    return SearchRepositoryImpl.mapForSaleRowsToGeneric(data);
  }

  /// Public static form of the canonical For Sale row projection.
  ///
  /// Exposed so the paging path (which appends a second page onto an
  /// already-mapped list) builds rows through the SAME projection as the
  /// first page. Two mappers for one surface would be two authorities.
  static List<SearchResult> mapForSaleRowsToGeneric(
    List<ForSaleSearchResult> data,
  ) {
    return data
        .map(
          (r) => SearchResult(
            id: r.id,
            type: SearchResultType.forSale,
            forSale: r.canonical,
            title: r.title,
            subtitle: SellerIdentityData(
              userId: r.sellerId,
              username: r.sellerUsername,
              storeName: r.sellerFarmName,
            ).multilineLabel,
            imageUrl: r.thumbnailUrl,
            description: r.description.isEmpty ? null : r.description,
            metadata: {
              if (r.price != null) 'price': r.price,
              'sellerId': r.sellerId,
              if (r.variety.isNotEmpty) 'variety': r.variety,
              // E8.4 â€” Seller user-axis lifecycle as wire string for the
              // renderer. Carries the user-identity axis ONLY.
              'sellerLifecycle': r.sellerUserLifecycle.name,
              // Seller-trust axis (subscription expired/lapsed).
              'sellerTrustLifecycle': r.sellerTrustLifecycle.name,
            },
            createdAt: r.createdAt,
          ),
        )
        .toList();
  }

  /// STAGE 4 â€” UI MIGRATION (Phase 5)
  /// Owner-truth subtitle composition for forSale/auction search rows.
  /// - prefer farmName
  /// - else @username
  /// - else null (hide rather than fabricate; no Unknown / Seller / etc.)
  List<SearchResult> _mapPostResultsToGeneric(List<PostSearchResult> data) {
    return SearchRepositoryImpl.mapPostRowsToGeneric(data);
  }

  /// Public static form of the canonical Post row projection, shared by the
  /// first page and the paging path (one projection authority).
  ///
  /// Governance discovery rule: TOMBSTONE (lifecycle == removed) drops from
  /// the list at the projection boundary. unavailable items continue through
  /// and are greyed by the renderer using metadata['lifecycle'].
  static List<SearchResult> mapPostRowsToGeneric(List<PostSearchResult> data) {
    return data
        .where((r) => !r.lifecycle.shouldDropFromList)
        .map(
          (r) => SearchResult(
            id: r.id,
            type: SearchResultType.post,
            title: r.title,
            subtitle: r.authorUsername.isEmpty ? 'Post' : r.authorUsername,
            imageUrl: r.thumbnailUrl ?? r.authorAvatarUrl,
            description: r.description,
            metadata: {
              'price': r.price,
              'authorId': r.authorId,
              'authorUsername': r.authorUsername,
              'lifecycle': r.lifecycle.name,
              'authorLifecycle': r.authorLifecycle.name,
            },
            createdAt: r.createdAt,
          ),
        )
        .toList();
  }

  /// Map auction results to generic SearchResult format.
  ///
  /// Owner Truth: subtitle prefers farmName, falling back to @username,
  /// then null (hide rather than fabricate).
  List<SearchResult> _mapAuctionResultsToGeneric(
    List<AuctionSearchResult> data,
  ) {
    return SearchRepositoryImpl.mapAuctionRowsToGeneric(data);
  }

  /// Public static form of the canonical Auction row projection.
  ///
  /// Exposed so the paging path (which appends a second page onto an
  /// already-mapped list) builds rows through the SAME projection as the
  /// first page. Two mappers for one surface would be two authorities.
  static List<SearchResult> mapAuctionRowsToGeneric(
    List<AuctionSearchResult> data,
  ) {
    return data
        .map(
          (r) => SearchResult(
            id: r.id,
            type: SearchResultType.auction,
            auction: r.canonical,
            title: r.title,
            subtitle: SellerIdentityData(
              userId: r.sellerId,
              username: r.sellerUsername,
              storeName: r.sellerFarmName,
            ).multilineLabel,
            imageUrl: r.thumbnailUrl,
            description: r.description,
            metadata: {
              'price': r.displayPrice,
              'startPrice': r.startPrice,
              'currentBid': r.currentBid,
              'buyNowPrice': r.buyNowPrice,
              'displayPrice': r.displayPrice,
              'sellerId': r.sellerId,
              'bidCount': r.bidCount,
              'startAt': r.startAt.toIso8601String(),
              'endAt': r.endAt.toIso8601String(),
              'status': r.status,
              'isActive': r.isActive,
              'isScheduled': r.isScheduled,
              'isEnded': r.isEnded,
              // E8.4 â€” Seller user-axis lifecycle as wire string.
              'sellerLifecycle': r.sellerUserLifecycle.name,
              // Seller-trust axis (subscription expired/lapsed).
              'sellerTrustLifecycle': r.sellerTrustLifecycle.name,
            },
            createdAt: r.createdAt,
          ),
        )
        .toList();
  }

  /// Map AuctionSearchResultDto to AuctionSearchResult domain.
  ///
  /// Owner Truth: backend identity scalars (`seller_username`,
  /// `seller_farm_name`, `seller_avatar_url`) pass straight through.
  /// No fullName fallback.
  AuctionSearchResult _mapAuctionDtoToDomain(AuctionSearchResultDto dto) {
    return AuctionSearchResult(
      id: dto.id,
      sellerId: dto.sellerId,
      productId: dto.productId,
      title: dto.title,
      description: dto.description,
      startPrice: dto.startPrice,
      currentBid: dto.currentBid,
      buyNowPrice: dto.buyNowPrice,
      startAt: dto.startAt,
      endAt: dto.endAt,
      status: dto.status,
      thumbnailUrl: dto.thumbnailUrl,
      sellerUsername: dto.sellerUsername,
      sellerFarmName: dto.sellerFarmName,
      sellerAvatarUrl: dto.sellerAvatarUrl,
      bidCount: dto.bidCount,
      createdAt: dto.createdAt,
      // E8.4 â€” null / missing / empty / unknown â†’ active (forward-compat).
      sellerUserLifecycle: ContentLifecycleParse.fromWire(
        dto.sellerUserLifecycle,
      ),
      // Trust-axis â€” null / missing / unknown â†’ active (forward-compat).
      sellerTrustLifecycle: ContentLifecycleParse.fromWire(
        dto.sellerTrustLifecycle,
      ),
      canonical: canonicalAuctionFromSearchRow(dto.raw),
    );
  }

  // =====================
  // P3B â€” Server-side promoted sidecar merge
  // =====================

  /// Convert a promoted sidecar DTO to a generic SearchResult.
  SearchResult? _promotedSearchItemToSearchResult(PromotedSearchItemDto dto) {
    final SearchResultType type;
    final String id;
    switch (dto.targetType) {
      case 'for_sale':
        type = SearchResultType.forSale;
        id = dto.forSaleId ?? dto.contractId;
      case 'auction':
        type = SearchResultType.auction;
        id = dto.auctionId ?? dto.contractId;
      case 'external_creative':
        type = SearchResultType.externalProduct;
        id = dto.contractId;
      default:
        return null;
    }

    final sellerLabel = _formatSellerLabel(
      dto.sellerUsername,
      dto.sellerFarmName,
    );
    return SearchResult(
      id: id,
      type: type,
      title: dto.title ?? '',
      subtitle: sellerLabel,
      imageUrl: dto.imageUrl ?? dto.externalMediaUrl,
      metadata: {
        if (dto.pricePerUnit != null) 'price': dto.pricePerUnit,
        if (dto.sellerUsername != null) 'sellerUsername': dto.sellerUsername,
        if (dto.sellerFarmName != null) 'sellerFarmName': dto.sellerFarmName,
        if (dto.sellerLifecycle != null) 'sellerLifecycle': dto.sellerLifecycle,
        if (dto.startPrice != null) 'startPrice': dto.startPrice,
        if (dto.currentBid != null) 'currentBid': dto.currentBid,
        if (dto.buyNowPrice != null) 'buyNowPrice': dto.buyNowPrice,
        if (dto.bidCount != null) 'bidCount': dto.bidCount,
        if (dto.endAt != null) 'endAt': dto.endAt,
        if (dto.status != null) 'status': dto.status,
        if (dto.externalUrl != null) 'externalUrl': dto.externalUrl,
        if (dto.targetType == 'external_creative') 'isExternal': true,
      },
      createdAt: DateTime.now(),
      isPromoted: true,
      contractId: dto.contractId,
    );
  }

  String _formatSellerLabel(String? sellerUsername, String? sellerFarmName) {
    final username = (sellerUsername ?? '').trim();
    final farmName = (sellerFarmName ?? '').trim();
    if (username.isNotEmpty && farmName.isNotEmpty) {
      return '@$username â€¢ $farmName';
    }
    if (username.isNotEmpty) {
      return '@$username';
    }
    return '';
  }

  /// Insert promoted sidecar items at their inject_at positions.
  List<SearchResult> _mergePromotedSidecar(
    List<SearchResult> organic,
    List<PromotedSearchItemDto> promoted,
  ) {
    if (promoted.isEmpty) return organic;
    final result = List<SearchResult>.from(organic);
    for (final item in promoted) {
      final sr = _promotedSearchItemToSearchResult(item);
      if (sr == null) continue;
      final insertIdx = item.injectAt.clamp(0, result.length);
      result.insert(insertIdx, sr);
    }
    return result;
  }
}

class _SearchResultBundle<T> {
  final List<T> items;
  final List<PromotedSearchItemDto> promotedItems;

  /// Continuation identity of the page that produced [items]. Null on a
  /// terminal page (or for domains that do not use cursor pagination).
  final String? nextCursor;
  final bool hasMore;

  /// Offset-pagination continuation (Auction domain). Null for domains that
  /// do not use offset pagination.
  final int? nextPage;

  const _SearchResultBundle({
    required this.items,
    required this.promotedItems,
    this.nextCursor,
    this.hasMore = false,
    this.nextPage,
  });
}
