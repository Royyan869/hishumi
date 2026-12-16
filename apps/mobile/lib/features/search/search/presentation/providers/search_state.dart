import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';

/// Search State
///
/// SECTION-BASED ALL (canonical): [results] holds separate canonical domain
/// collections. When [selectedType] is null the UI renders the All overview
/// (independent sections, each capped at its own preview limit); otherwise
/// the selected domain collection is shown as-is — never truncated by the
/// All preview limits.
class SearchState {
  final UnifiedSearchResults? results;
  final String query;
  final SearchResultType? selectedType;
  final SearchFilters filters;
  final bool isSearching;
  final String? error;

  /// Machine-readable error code from the structured API error.
  /// "QUERY_TOO_BROAD" = query matches too many results (HTTP 400).
  final String? errorCode;

  /// True while a For Sale next-page fetch is in flight. Reuses the canonical
  /// loading vocabulary rather than introducing a second state machine.
  final bool isLoadingMoreForSales;

  /// True while an Auction next-page fetch is in flight.
  final bool isLoadingMoreAuctions;

  /// True while a User next-page fetch is in flight.
  final bool isLoadingMoreUsers;

  /// True while a Post next-page fetch is in flight.
  final bool isLoadingMorePosts;

  const SearchState({
    this.results,
    this.query = '',
    this.selectedType,
    this.filters = const SearchFilters(),
    this.isSearching = false,
    this.error,
    this.errorCode,
    this.isLoadingMoreForSales = false,
    this.isLoadingMoreAuctions = false,
    this.isLoadingMoreUsers = false,
    this.isLoadingMorePosts = false,
  });

  /// True when the For Sale tab has another page behind the current one.
  bool get canLoadMoreForSales => results?.canLoadMoreForSales ?? false;

  /// True when the Auction tab has another page behind the current one.
  bool get canLoadMoreAuctions => results?.canLoadMoreAuctions ?? false;

  /// True when the User tab has another page behind the current one.
  bool get canLoadMoreUsers => results?.canLoadMoreUsers ?? false;

  /// True when the Post tab has another page behind the current one.
  bool get canLoadMorePosts => results?.canLoadMorePosts ?? false;

  SearchState copyWith({
    UnifiedSearchResults? results,
    String? query,
    SearchResultType? selectedType,
    SearchFilters? filters,
    bool? isSearching,
    String? error,
    String? errorCode,
    bool? isLoadingMoreForSales,
    bool? isLoadingMoreAuctions,
    bool? isLoadingMoreUsers,
    bool? isLoadingMorePosts,
  }) {
    return SearchState(
      results: results ?? this.results,
      query: query ?? this.query,
      // selectedType and error are nullable on purpose: passing null CLEARS
      // them (selectedType null = All tab; error null = no error). The
      // `?? this.x` pattern would silently keep the previous value and make
      // "back to All" impossible.
      selectedType: selectedType,
      filters: filters ?? this.filters,
      isSearching: isSearching ?? this.isSearching,
      error: error,
      errorCode: errorCode,
      isLoadingMoreForSales:
          isLoadingMoreForSales ?? this.isLoadingMoreForSales,
      isLoadingMoreAuctions:
          isLoadingMoreAuctions ?? this.isLoadingMoreAuctions,
      isLoadingMoreUsers: isLoadingMoreUsers ?? this.isLoadingMoreUsers,
      isLoadingMorePosts: isLoadingMorePosts ?? this.isLoadingMorePosts,
    );
  }

  /// Domain collection backing a per-type tab page projection.
  ///
  /// [type] is the PAGE's canonical type — never the provider's
  /// selectedType mid-swipe: a TabBarView page always renders its OWN
  /// collection so the visible content never disagrees with the page.
  /// null (All) is not a domain collection — returns empty and the All
  /// page renders the section overview from [results] instead.
  /// `externalProduct` rows live on the For Sale (forSale) surface and
  /// share its collection.
  List<SearchResult> domainResultsFor(SearchResultType? type) {
    if (results == null || type == null) return const [];
    switch (type) {
      case SearchResultType.user:
        return results!.users;
      case SearchResultType.forSale:
      case SearchResultType.externalProduct:
        return results!.forSales;
      case SearchResultType.auction:
        return results!.auctions;
      case SearchResultType.post:
        return results!.posts;
    }
  }
}
