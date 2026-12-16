import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/repositories/search_repository.dart'
    show
        AuctionSearchResult,
        ForSaleSearchResult,
        SearchRepository;
import 'package:hishumi/features/search/search/presentation/providers/providers.dart'
    show searchRepositoryProvider;

/// The two commerce discovery domains owned by the Marketplace surface.
enum CommerceSearchDomain { forSale, auction }

/// Owner-approved Auction Search sort options.
///
/// Each option pins BOTH backend parameters. `end_at` MUST be `asc` (soonest
/// ending first); the backend default direction is `desc`, so the direction is
/// never left to the backend. For Sale has no sort surface and never uses this.
enum CommerceAuctionSort {
  relevance('relevance', 'desc'),
  newest('created_at', 'desc'),
  endingSoon('end_at', 'asc');

  const CommerceAuctionSort(this.sortBy, this.sortDir);

  /// Backend `sort` value.
  final String sortBy;

  /// Backend `sort_dir` value.
  final String sortDir;
}

const Object _unset = Object();

/// Inline Commerce Search state for ONE domain.
///
/// Marketplace owns its own search state — it is NOT a projection of the
/// Global Search state (`SearchNotifier`). For Sale and Auction each get their
/// own [CommerceSearchController] through the family key, so a query or filter
/// committed on one domain can never touch the other.
class CommerceSearchState {
  final CommerceSearchDomain domain;
  final String query;
  final SearchFilters filters;

  /// Auction-only sort. For Sale has no sort surface, so this stays at its
  /// default and is never sent. Independent per domain (family key).
  final CommerceAuctionSort auctionSort;

  /// Canonical commerce entities. Rows whose payload does not carry the
  /// canonical commerce fields are dropped rather than rendered as a
  /// fabricated card.
  final List<ForSale> forSales;
  final List<Auction> auctions;

  final bool isSearching;
  final bool isLoadingMore;
  final bool hasError;
  final String? errorCode;

  /// For Sale keyset continuation (backend authority).
  final String? forSaleNextCursor;
  final bool forSaleHasMore;

  /// Auction offset continuation (next page number, 1-based).
  final int auctionNextPage;
  final bool auctionHasMore;

  const CommerceSearchState({
    required this.domain,
    this.query = '',
    this.filters = SearchFilters.empty,
    this.auctionSort = CommerceAuctionSort.relevance,
    this.forSales = const [],
    this.auctions = const [],
    this.isSearching = false,
    this.isLoadingMore = false,
    this.hasError = false,
    this.errorCode,
    this.forSaleNextCursor,
    this.forSaleHasMore = false,
    this.auctionNextPage = 1,
    this.auctionHasMore = false,
  });

  /// Minimum query length is the existing Search contract (2 chars).
  bool get isActive => query.trim().length >= 2;

  bool get hasResults =>
      domain == CommerceSearchDomain.forSale
      ? forSales.isNotEmpty
      : auctions.isNotEmpty;

  bool get canLoadMore {
    if (!isActive || isSearching || isLoadingMore) return false;
    return domain == CommerceSearchDomain.forSale
        ? forSaleHasMore && forSaleNextCursor != null
        : auctionHasMore;
  }

  CommerceSearchState copyWith({
    String? query,
    SearchFilters? filters,
    CommerceAuctionSort? auctionSort,
    List<ForSale>? forSales,
    List<Auction>? auctions,
    bool? isSearching,
    bool? isLoadingMore,
    bool? hasError,
    Object? errorCode = _unset,
    Object? forSaleNextCursor = _unset,
    bool? forSaleHasMore,
    int? auctionNextPage,
    bool? auctionHasMore,
    bool clearResults = false,
    bool clearContinuation = false,
  }) {
    return CommerceSearchState(
      domain: domain,
      query: query ?? this.query,
      filters: filters ?? this.filters,
      auctionSort: auctionSort ?? this.auctionSort,
      forSales: clearResults ? const [] : (forSales ?? this.forSales),
      auctions: clearResults ? const [] : (auctions ?? this.auctions),
      isSearching: isSearching ?? this.isSearching,
      isLoadingMore: isLoadingMore ?? this.isLoadingMore,
      hasError: hasError ?? this.hasError,
      errorCode: errorCode == _unset ? this.errorCode : errorCode as String?,
      forSaleNextCursor: clearContinuation
          ? null
          : forSaleNextCursor == _unset
          ? this.forSaleNextCursor
          : forSaleNextCursor as String?,
      forSaleHasMore: clearContinuation
          ? false
          : (forSaleHasMore ?? this.forSaleHasMore),
      auctionNextPage: clearContinuation
          ? 1
          : (auctionNextPage ?? this.auctionNextPage),
      auctionHasMore: clearContinuation
          ? false
          : (auctionHasMore ?? this.auctionHasMore),
    );
  }
}

/// Inline Commerce Search controller — ONE instance per [domain].
///
/// EXECUTION PATH: the domain endpoint only. For Sale calls
/// [SearchRepository.searchForSale]; Auction calls
/// [SearchRepository.searchAuctions]. `searchAll()` is never used here, so a
/// For Sale search never issues Auction/User/Post requests (and vice versa).
class CommerceSearchController extends Notifier<CommerceSearchState> {
  CommerceSearchController(this.domain);

  final CommerceSearchDomain domain;

  static const int _pageSize = 20;

  int _token = 0;

  SearchRepository get _repository => ref.read(searchRepositoryProvider);

  @override
  CommerceSearchState build() => CommerceSearchState(domain: domain);

  /// Commit a query. A query shorter than the contract minimum returns the
  /// surface to browse without issuing a request.
  Future<void> submitQuery(String raw) {
    final query = raw.trim();
    if (query.length < 2) {
      _cancelAndClear(query: query);
      return Future.value();
    }
    state = state.copyWith(query: query);
    return _search(reset: true);
  }

  /// Clear the query and return to the browse catalog. Filters are kept, so a
  /// subsequent query still carries the user's staged filter set.
  void clearQuery() {
    _cancelAndClear(query: '');
  }

  /// Commit a fully-built filter set for this domain. Applying is never a
  /// navigation action and always restarts the domain search from page one
  /// when a query is active. With no active query the filters are staged for
  /// the next query and the browse catalog stays visible.
  Future<void> applyFilters(SearchFilters filters) {
    state = state.copyWith(filters: filters);
    if (!state.isActive) return Future.value();
    return _search(reset: true);
  }

  /// Clear every filter. When a query is active the domain search restarts.
  Future<void> clearFilters() {
    state = state.copyWith(filters: SearchFilters.empty);
    if (!state.isActive) {
      _token++;
      state = state.copyWith(
        isSearching: false,
        isLoadingMore: false,
        hasError: false,
        errorCode: null,
        clearResults: true,
        clearContinuation: true,
      );
      return Future.value();
    }
    return _search(reset: true);
  }

  /// Apply an exact variety filter from a discovery chip and run the domain
  /// search. Chips toggle membership in the multi-select exact variety list
  /// (OR within the field). The chip never triggers a cross-domain text search.
  /// The backend requires a query, so tapping a chip with no query seeds the
  /// query with the variety display name; the exact-match variety filter is
  /// always applied. Tapping an active chip removes it.
  Future<void> applyVarietyChip(String displayName) {
    final current = state.filters.effectiveVarieties;
    final isSelected = current.contains(displayName);
    final nextVarieties = isSelected
        ? (current.where((v) => v != displayName).toList(growable: false))
        : [...current, displayName];

    var nextQuery = state.query;
    if (!isSelected && nextQuery.trim().length < 2) {
      nextQuery = displayName;
    } else if (isSelected &&
        nextVarieties.isEmpty &&
        nextQuery.trim() == displayName) {
      nextQuery = '';
    }

    final nextFilters = state.filters.withVarieties(nextVarieties);
    if (nextQuery.trim().length < 2) {
      _token++;
      state = state.copyWith(
        query: nextQuery,
        filters: nextFilters,
        isSearching: false,
        isLoadingMore: false,
        hasError: false,
        errorCode: null,
        clearResults: true,
        clearContinuation: true,
      );
      return Future.value();
    }
    state = state.copyWith(query: nextQuery, filters: nextFilters);
    return _search(reset: true);
  }

  /// Change the Auction sort. A no-op for For Sale (no sort surface). With an
  /// active query the results restart from page one under the new sort; the
  /// previous results and continuation are discarded so pages from two
  /// different orderings can never mix.
  Future<void> changeSort(CommerceAuctionSort sort) {
    if (domain != CommerceSearchDomain.auction) return Future.value();
    if (state.auctionSort == sort) return Future.value();
    state = state.copyWith(auctionSort: sort);
    if (!state.isActive) return Future.value();
    return _search(reset: true);
  }

  /// Append the next domain page for the current query + filters.
  Future<void> loadMore() {
    if (!state.isActive || state.isSearching || state.isLoadingMore) {
      return Future.value();
    }
    if (!state.canLoadMore) return Future.value();
    return _search(reset: false);
  }

  void _cancelAndClear({required String query}) {
    _token++;
    state = state.copyWith(
      query: query,
      isSearching: false,
      isLoadingMore: false,
      hasError: false,
      errorCode: null,
      clearResults: true,
      clearContinuation: true,
    );
  }

  Future<void> _search({required bool reset}) async {
    final query = state.query.trim();
    if (query.length < 2) return;

    final token = ++_token;
    final filters = state.filters;
    final auctionSort = state.auctionSort;

    if (reset) {
      state = state.copyWith(
        isSearching: true,
        isLoadingMore: false,
        hasError: false,
        errorCode: null,
        clearResults: true,
        clearContinuation: true,
      );
    } else {
      state = state.copyWith(
        isLoadingMore: true,
        hasError: false,
        errorCode: null,
      );
    }

    try {
      if (domain == CommerceSearchDomain.forSale) {
        await _searchForSale(
          token: token,
          query: query,
          filters: filters,
          reset: reset,
        );
      } else {
        await _searchAuctions(
          token: token,
          query: query,
          filters: filters,
          sort: auctionSort,
          reset: reset,
        );
      }
    } catch (_) {
      if (!ref.mounted || token != _token) return;
      state = state.copyWith(
        isSearching: false,
        isLoadingMore: false,
        hasError: true,
        errorCode: 'SEARCH_FAILED',
      );
    }
  }

  Future<void> _searchForSale({
    required int token,
    required String query,
    required SearchFilters filters,
    required bool reset,
  }) async {
    final result = await _repository.searchForSale(
      query: query,
      cursor: reset ? null : state.forSaleNextCursor,
      limit: _pageSize,
      filters: filters,
    );

    if (!ref.mounted || token != _token) return;

    if (result.isError) {
      state = state.copyWith(
        isSearching: false,
        isLoadingMore: false,
        hasError: true,
        errorCode: result.errorCode,
      );
      return;
    }

    final page = result.data!;
    final incoming = _canonicalForSales(page.items);
    final before = state.forSales.length;
    final merged = reset ? incoming : _mergeForSales(state.forSales, incoming);
    final continues = page.hasMore && merged.length > before;

    state = state.copyWith(
      forSales: merged,
      isSearching: false,
      isLoadingMore: false,
      hasError: false,
      errorCode: null,
      forSaleNextCursor: page.nextCursor,
      forSaleHasMore: continues,
      auctionNextPage: 1,
      auctionHasMore: false,
    );
  }

  Future<void> _searchAuctions({
    required int token,
    required String query,
    required SearchFilters filters,
    required CommerceAuctionSort sort,
    required bool reset,
  }) async {
    final result = await _repository.searchAuctions(
      query: query,
      page: reset ? 1 : state.auctionNextPage,
      pageSize: _pageSize,
      sortBy: sort.sortBy,
      sortDir: sort.sortDir,
      filters: filters,
    );

    if (!ref.mounted || token != _token) return;

    if (result.isError) {
      state = state.copyWith(
        isSearching: false,
        isLoadingMore: false,
        hasError: true,
        errorCode: result.errorCode,
      );
      return;
    }

    final page = result.data!;
    final incoming = _canonicalAuctions(page.items);
    final before = state.auctions.length;
    final merged = reset
        ? incoming
        : _mergeAuctions(state.auctions, incoming);
    final continues = page.hasMore && merged.length > before;

    state = state.copyWith(
      auctions: merged,
      isSearching: false,
      isLoadingMore: false,
      hasError: false,
      errorCode: null,
      auctionNextPage: continues ? page.nextPage : 1,
      auctionHasMore: continues,
      forSaleNextCursor: null,
      forSaleHasMore: false,
    );
  }

  List<ForSale> _canonicalForSales(List<ForSaleSearchResult> rows) {
    final seen = <String>{};
    final result = <ForSale>[];
    for (final row in rows) {
      final entity = row.canonical;
      if (entity != null && seen.add(entity.forSaleId)) result.add(entity);
    }
    return result;
  }

  List<Auction> _canonicalAuctions(List<AuctionSearchResult> rows) {
    final seen = <String>{};
    final result = <Auction>[];
    for (final row in rows) {
      final entity = row.canonical;
      if (entity != null && seen.add(entity.id)) result.add(entity);
    }
    return result;
  }

  List<ForSale> _mergeForSales(List<ForSale> existing, List<ForSale> incoming) {
    final seen = existing.map((item) => item.forSaleId).toSet();
    final merged = List<ForSale>.of(existing);
    for (final item in incoming) {
      if (seen.add(item.forSaleId)) merged.add(item);
    }
    return merged;
  }

  List<Auction> _mergeAuctions(List<Auction> existing, List<Auction> incoming) {
    final seen = existing.map((item) => item.id).toSet();
    final merged = List<Auction>.of(existing);
    for (final item in incoming) {
      if (seen.add(item.id)) merged.add(item);
    }
    return merged;
  }
}

/// Inline Commerce Search provider — one autoDispose entry per domain.
final commerceSearchProvider = NotifierProvider.autoDispose
    .family<CommerceSearchController, CommerceSearchState, CommerceSearchDomain>(
      CommerceSearchController.new,
    );
