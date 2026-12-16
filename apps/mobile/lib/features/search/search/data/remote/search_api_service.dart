import 'package:dio/dio.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/structured_api_exception.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';

/// Search API Service
///
/// FEDERATED SEARCH CONTRACT:
/// - Post search: GET /api/v1/search/posts
/// - For Sale search: GET /api/v1/search/for-sale
/// - User search: GET /api/v1/search/users
/// - Auction search: GET /api/v1/search/auctions
/// - Search history: GET/POST/DELETE /api/v1/search/history
///
/// SEARCH CONTRACT:
/// - Supports: For Sale, Auction, User, Post
/// - No AI/semantic search
/// - No hashtag search
///
/// Handles all search-related API calls to Go backend.
class SearchApiService {
  final ApiClient _apiClient;
  final ILoggerService? _logger;

  SearchApiService(this._apiClient, {ILoggerService? logger})
    : _logger = logger;

  /// Run [request] and preserve the canonical API failure identity across the
  /// throw boundary.
  ///
  /// A failed request is classified exactly once — by
  /// [ApiClient.extractException], which delegates transport failures to
  /// `ApiExceptionFactory.fromTransport` — and rethrown as a
  /// [StructuredApiException] carrying that code, so the repository can answer
  /// `Result.error(..., code:)` instead of collapsing the failure into
  /// `error.toString()` and forcing callers onto message-text matching.
  Future<T> _guard<T>(Future<T> Function() request) async {
    try {
      return await request();
    } on DioException catch (e) {
      final exception = _apiClient.extractException(e);
      throw StructuredApiException(
        message: exception.message,
        code: exception.code,
        details: exception.details is Map<String, dynamic>
            ? exception.details as Map<String, dynamic>
            : null,
      );
    }
  }

  // =====================
  // Post Search
  // =====================

  /// Search posts
  ///
  /// GET /api/v1/search/posts?q={query}&limit={limit}&offset={offset}
  Future<PostSearchResponseDto> searchPosts({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    _logger?.info('Searching posts: query=$query');

    final queryParams = {
      'q': query,
      'limit': limit.toString(),
      'offset': offset.toString(),
    };

    return _guard(() async {
      final response = await _apiClient.get(
        '/search/posts',
        queryParameters: queryParams,
      );

      return PostSearchResponseDto.fromJson(
        response.data['data'] as Map<String, dynamic>,
      );
    });
  }

  // =====================
  // Auction Search (PHASE 3.5 - AUCTION SEARCH TRUTH COMPLETION)
  // =====================

  /// Search auctions with full-text search.
  ///
  /// GET /api/v1/search/auctions?q={query}&limit={limit}&offset={offset}&sort={sort}
  ///   &min_price={min}&max_price={max}&variety={v}&province_id={p}&city_id={c}
  ///
  /// AUCTION SEARCH ELIGIBILITY:
  /// Only auctions with status IN ('scheduled', 'active') are returned.
  /// Draft, cancelled and ended auctions are NOT discoverable via search.
  ///
  /// PRICE FILTER: optional inclusive bounds on auctions.current_bid
  /// (Bid Saat Ini). nil = no bound; the key is omitted.
  ///
  /// LOCATION FILTER: province_id / city_id are canonical BPS geography
  /// codes from the seller's primary address. nil = no filter.
  Future<AuctionSearchResponseDto> searchAuctions({
    required String query,
    int limit = 20,
    int offset = 0,
    String sortBy = 'relevance',
    String sortDir = 'desc',
    int? minPrice,
    int? maxPrice,
    String? variety,
    String? provinceId,
    String? cityId,
    SearchFilters? filters,
  }) async {
    _logger?.info('Searching auctions: query=$query');

    final f = filters;
    final varieties = f != null
        ? f.effectiveVarieties
        : (variety != null && variety.trim().isNotEmpty
              ? [variety.trim()]
              : const <String>[]);
    final effectiveMin = f?.minPrice ?? minPrice;
    final effectiveMax = f?.maxPrice ?? maxPrice;
    final effectiveProvince = f?.provinceId ?? provinceId;
    final effectiveCity = f?.cityId ?? cityId;

    final queryParams = <String, dynamic>{
      'q': query,
      'limit': limit.toString(),
      'offset': offset.toString(),
      // Both sort parameters are always sent explicitly. The backend default
      // direction is `desc`, so a client-controlled `end_at` sort must never
      // rely on the default — it pins `asc`. The values here match the backend
      // defaults when the caller passes nothing, so Global Search results are
      // unchanged.
      'sort': sortBy,
      'sort_dir': sortDir,
      if (effectiveMin != null) 'min_price': effectiveMin.toString(),
      if (effectiveMax != null) 'max_price': effectiveMax.toString(),
      if (varieties.isNotEmpty) 'variety': varieties,
      if (effectiveProvince != null && effectiveProvince.trim().isNotEmpty)
        'province_id': effectiveProvince.trim(),
      if (effectiveCity != null && effectiveCity.trim().isNotEmpty)
        'city_id': effectiveCity.trim(),
      if (f != null) ..._attributeFilterParams(f, includeAuctionOnly: true),
    };

    return _guard(() async {
      final response = await _apiClient.get(
        '/search/auctions',
        queryParameters: queryParams,
      );

      return AuctionSearchResponseDto.fromJson(
        response.data['data'] as Map<String, dynamic>,
      );
    });
  }

  // =====================
  // For Sale Search (REAL FOR SALE TAB)
  // =====================

  /// Search for-sale items with full-text search.
  ///
  /// GET /api/v1/search/for-sale?q={query}&limit={limit}&cursor={cursor}
  ///   &min_price={min}&max_price={max}&variety={v}&province_id={p}&city_id={c}
  ///
  /// Canonical Search-domain authority (cursor keyset pagination; no sort
  /// surface — ordering is backend-authoritative).
  ///
  /// PRICE FILTER: optional inclusive bounds on for_sales.price_per_unit.
  /// nil = no bound; the key is omitted.
  ///
  /// LOCATION FILTER: province_id / city_id are canonical BPS geography
  /// codes from the seller's primary address. nil = no filter.
  ///
  /// IMPORTANT: This is the discovery endpoint — it does NOT reuse the
  /// For Sale detail datasource (full item DTO), which fabricates fields
  /// the search surface never emits.
  Future<ForSaleSearchResponseDto> searchForSale({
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
    _logger?.info('Searching for-sale: query=$query');

    final f = filters;
    final varieties = f != null
        ? f.effectiveVarieties
        : (variety != null && variety.trim().isNotEmpty
              ? [variety.trim()]
              : const <String>[]);
    final effectiveMin = f?.minPrice ?? minPrice;
    final effectiveMax = f?.maxPrice ?? maxPrice;
    final effectiveProvince = f?.provinceId ?? provinceId;
    final effectiveCity = f?.cityId ?? cityId;

    final queryParams = <String, dynamic>{
      'q': query,
      'limit': limit.toString(),
      'cursor': ?cursor,
      if (effectiveMin != null) 'min_price': effectiveMin.toString(),
      if (effectiveMax != null) 'max_price': effectiveMax.toString(),
      if (varieties.isNotEmpty) 'variety': varieties,
      if (effectiveProvince != null && effectiveProvince.trim().isNotEmpty)
        'province_id': effectiveProvince.trim(),
      if (effectiveCity != null && effectiveCity.trim().isNotEmpty)
        'city_id': effectiveCity.trim(),
      if (f != null) ..._attributeFilterParams(f, includeForSaleOnly: true),
    };

    return _guard(() async {
      final response = await _apiClient.get(
        '/search/for-sale',
        queryParameters: queryParams,
      );

      return ForSaleSearchResponseDto.fromJson(
        response.data['data'] as Map<String, dynamic>,
      );
    });
  }

  /// Stage 2 attribute/domain filter query params. Shared by both commerce
  /// endpoints; the domain-specific flags select which keys are emitted.
  Map<String, dynamic> _attributeFilterParams(
    SearchFilters filters, {
    bool includeForSaleOnly = false,
    bool includeAuctionOnly = false,
  }) => buildCommerceFilterQueryParams(
    filters,
    includeForSaleOnly: includeForSaleOnly,
    includeAuctionOnly: includeAuctionOnly,
  );

  // =====================
  // User Search
  // =====================

  /// Search users
  ///
  /// GET /api/v1/search/users?q={query}&limit={limit}&offset={offset}
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    _logger?.info('Searching users: query=$query');

    return _guard(() async {
      final response = await _apiClient.get(
        '/search/users',
        queryParameters: {
          'q': query,
          'limit': limit.toString(),
          'offset': offset.toString(),
        },
      );

      return UserSearchResponseDto.fromJson(
        response.data['data'] as Map<String, dynamic>,
      );
    });
  }

  // =====================
  // Search History
  // =====================

  /// Get search history for current user
  ///
  /// GET /api/v1/search/history?limit={limit}
  Future<List<SearchHistoryDto>> getSearchHistory({int limit = 20}) async {
    _logger?.info('Getting search history');

    return _guard(() async {
      final response = await _apiClient.get(
        '/search/history',
        queryParameters: {'limit': limit.toString()},
      );

      final payload = response.data['data'] as Map<String, dynamic>? ?? {};
      final history =
          (payload['history'] as List?)
              ?.map(
                (json) =>
                    SearchHistoryDto.fromJson(json as Map<String, dynamic>),
              )
              .toList() ??
          [];

      return history;
    });
  }

  /// Clear search history for current user
  ///
  /// DELETE /api/v1/search/history
  Future<void> clearSearchHistory() async {
    _logger?.info('Clearing search history');

    await _guard(() => _apiClient.delete('/search/history'));
  }

  /// Save search to history.
  ///
  /// POST /api/v1/search/history
  Future<void> saveSearchHistory({required String query}) async {
    _logger?.info('Saving search to history: $query');
    await _guard(
      () => _apiClient.post('/search/history', data: {'query': query}),
    );
  }

  /// Delete specific search history item
  ///
  /// DELETE /api/v1/search/history/{id}
  Future<void> deleteSearchHistoryItem(String historyId) async {
    _logger?.info('Deleting search history item: $historyId');

    await _guard(() => _apiClient.delete('/search/history/$historyId'));
  }
}

/// Pure serialization of Stage 2 commerce attribute filters — the ONE
/// authority shared by both commerce endpoints. Multi-value fields are sent
/// as repeated query params (Dio ListFormat.multi); different fields are
/// independent query keys (AND on the backend).
Map<String, dynamic> buildCommerceFilterQueryParams(
  SearchFilters filters, {
  bool includeForSaleOnly = false,
  bool includeAuctionOnly = false,
}) {
  return {
    if (filters.minSizeCm != null)
      'min_size_cm': filters.minSizeCm.toString(),
    if (filters.maxSizeCm != null)
      'max_size_cm': filters.maxSizeCm.toString(),
    if (filters.minAgeMonths != null)
      'min_age_months': filters.minAgeMonths.toString(),
    if (filters.maxAgeMonths != null)
      'max_age_months': filters.maxAgeMonths.toString(),
    if (filters.genders.isNotEmpty) 'gender': filters.genders,
    if (filters.breeders.isNotEmpty) 'breeder': filters.breeders,
    if (filters.bloodlines.isNotEmpty) 'bloodline': filters.bloodlines,
    if (filters.hasCertificates != null)
      'has_certificates': filters.hasCertificates.toString(),
    if (includeForSaleOnly && filters.negotiationEnabled != null)
      'negotiation_enabled': filters.negotiationEnabled.toString(),
    if (includeAuctionOnly && filters.hasBuyNow != null)
      'has_buy_now': filters.hasBuyNow.toString(),
    if (includeAuctionOnly && filters.endingWithinHours != null)
      'ending_within_hours': filters.endingWithinHours.toString(),
  };
}
