import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'search_state.dart';
import 'package:hishumi/features/search/search/data/search_repository_impl.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/features/search/search/domain/usecases/search_usecase_providers.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart'
    show searchRepositoryProvider;

part 'search_notifier.g.dart';

/// Search Notifier - handles search state management using UseCase
///
/// SECTION-BASED ALL (canonical): a search query has a single execution
/// authority ([searchAll]). Switching between All and per-type tabs only
/// changes which projection of the canonical result state is displayed —
/// no additional search is fired by tab navigation.
@riverpod
class SearchNotifier extends _$SearchNotifier {
  // Concurrency guard to prevent race conditions
  String? _currentSearchId;

  @override
  SearchState build() {
    return const SearchState();
  }

  /// Perform the canonical search across all domains
  Future<void> searchAll(String query, {SearchFilters? filters}) async {
    // Generate unique search ID to ignore outdated responses
    final searchId = '${query}_${DateTime.now().millisecondsSinceEpoch}';
    _currentSearchId = searchId;

    state = state.copyWith(
      isSearching: true,
      query: query,
      filters: filters ?? state.filters,
      // Re-search is NEVER a navigation action (symmetric with "tab
      // navigation never re-searches"): the current tab projection is
      // preserved so applying a filter from the For Sale / Auctions tab
      // (the only surfaces owning the filter button) cannot eject the
      // user back to the All overview. null stays null (All tab).
      selectedType: state.selectedType,
      error: null,
      // A new canonical query supersedes every in-flight per-domain page;
      // clear the loading flags so a superseded fetch can never leave a
      // permanent spinner behind.
      isLoadingMoreForSales: false,
      isLoadingMoreAuctions: false,
      isLoadingMoreUsers: false,
      isLoadingMorePosts: false,
    );

    // Use usecase for search business logic
    final searchUseCase = ref.read(searchUseCaseProvider);
    final result = await searchUseCase.searchAll(
      query,
      filters: filters ?? state.filters,
    );

    // Only update state if this is still the current search
    if (_currentSearchId != searchId) return;

    if (result.isError) {
      state = state.copyWith(
        isSearching: false,
        error: result.error,
        errorCode: result.errorCode,
        selectedType: state.selectedType,
      );
    } else {
      state = state.copyWith(
        results: result.data,
        isSearching: false,
        error: null,
        selectedType: state.selectedType,
      );
    }
  }

  /// Set selected type filter (tab presentation only — never re-fetches)
  void setSelectedType(SearchResultType? type) {
    state = state.copyWith(selectedType: type);
  }

  /// Commit the commerce filter set (price bounds + variety + location)
  /// in ONE canonical re-search.
  ///
  /// This is the ONLY mutation path the search filter sheet uses: the
  /// sheet stages edits locally and commits them atomically on
  /// "Terapkan" — dismissal never reaches this method. nil clears that
  /// side of the respective bound. Backend is the filter authority
  /// (min_price/max_price + exact-match variety + province_id/city_id
  /// on For Sale and Auction; variety is a SINGLE value by backend
  /// contract; province_id/city_id are canonical BPS geography codes).
  ///
  /// The current tab projection is preserved — applying a filter is never
  /// a navigation action — and [_currentSearchId] drops stale in-flight
  /// responses so an old unfiltered payload cannot overwrite the newer
  /// filtered state.
  void applyCommerceFilters({
    required int? minPrice,
    required int? maxPrice,
    required String? variety,
    String? provinceId,
    String? cityId,
  }) {
    final trimmedVariety = variety?.trim();
    final filters = state.filters
        .withPriceBounds(minPrice: minPrice, maxPrice: maxPrice)
        .withVariety(
          (trimmedVariety == null || trimmedVariety.isEmpty)
              ? null
              : trimmedVariety,
        )
        .withLocation(
          provinceId: (provinceId?.trim().isNotEmpty ?? false)
              ? provinceId!.trim()
              : null,
          cityId: (cityId?.trim().isNotEmpty ?? false) ? cityId!.trim() : null,
        );
    state = state.copyWith(filters: filters, selectedType: state.selectedType);
    final query = state.query;
    if (query.trim().length >= 2) {
      searchAll(query, filters: filters);
    }
  }

  /// Commit a full [SearchFilters] object (Global Search commerce sheet, B1).
  ///
  /// The commerce sheet commits the whole staged object. Because Global
  /// Search holds ONE shared filter object across tabs, the opposite
  /// domain's exclusive fields are cleared atomically on apply (Owner
  /// decision D1): a For Sale apply drops `hasBuyNow`/`endingWithinHours`;
  /// an Auction apply drops `negotiationEnabled`. Common fields are never
  /// touched by the domain switch. Tab projection is preserved and a
  /// re-search fires under the same query/stale guards as
  /// [applyCommerceFilters].
  Future<void> applySearchFilters(
    SearchFilters filters, {
    required SearchResultType domain,
  }) {
    final scoped = domain == SearchResultType.auction
        ? filters.withNegotiation(null)
        : filters.withBuyNow(null).withEndingWithin(null);
    state = state.copyWith(filters: scoped, selectedType: state.selectedType);
    final query = state.query;
    if (query.trim().length >= 2) {
      return searchAll(query, filters: scoped);
    }
    return Future.value();
  }

  /// Clear error (non-navigation: tab projection preserved).
  void clearError() {
    state = state.copyWith(error: null, selectedType: state.selectedType);
  }

  /// Append [incoming] onto [existing], skipping ids already present.
  ///
  /// A continuation can never introduce a duplicate row: offset/keyset paging
  /// across a mutating index may hand the same row twice, and the visible list
  /// must stay a set of unique results. Existing order is preserved; new rows
  /// are appended in incoming order. Returns [existing] unchanged when nothing
  /// new was added (used by callers to detect a terminal page).
  static List<SearchResult> _appendUnique(
    List<SearchResult> existing,
    List<SearchResult> incoming,
  ) {
    if (incoming.isEmpty) return existing;
    final seen = existing.map((r) => r.id).toSet();
    final result = List<SearchResult>.of(existing);
    for (final row in incoming) {
      if (seen.add(row.id)) result.add(row);
    }
    return result;
  }

  /// Append the next For Sale page for the CURRENT query + filters.
  ///
  /// This is the only consumer of the For Sale keyset cursor: without it the
  /// backend's `next_cursor`/`has_more` would be parsed and thrown away, which
  /// is exactly what made results past page one unreachable.
  ///
  /// Guards: no-op when a page is already in flight, when the previous page
  /// reported no continuation, or when there is no active result set. The
  /// merge reads the LATEST result set, so a concurrently-completed other-domain
  /// page is never lost, and only this domain's continuation is replaced.
  Future<void> loadMoreForSales() async {
    final current = state.results;
    if (state.isSearching || state.isLoadingMoreForSales) return;
    if (current == null) return;
    final cursor = current.forSalesNextCursor;
    if (!current.forSalesHasMore || cursor == null) return;

    // Bind to the current query so a stale response cannot append into a
    // different result set after the user retypes.
    final searchId = _currentSearchId;
    state = state.copyWith(isLoadingMoreForSales: true);

    final page = await ref
        .read(searchRepositoryProvider)
        .searchForSale(
          query: state.query,
          cursor: cursor,
          limit: 20,
          minPrice: state.filters.minPrice,
          maxPrice: state.filters.maxPrice,
          variety: state.filters.variety,
          provinceId: state.filters.provinceId,
          cityId: state.filters.cityId,
          // B1: forward the full object so page 2+ uses the identical
          // predicate as page 1 (advanced filters + multi-variety). When
          // filters is non-null the effective values below are sourced from
          // it, so legacy scalar state behaves exactly as before.
          filters: state.filters,
        );

    // A newer search superseded this page — drop it wholly.
    if (_currentSearchId != searchId) return;

    if (page.isError) {
      // Keep the already-visible rows; only the load-more affordance settles.
      state = state.copyWith(isLoadingMoreForSales: false);
      return;
    }

    final latest = state.results;
    if (latest == null) {
      state = state.copyWith(isLoadingMoreForSales: false);
      return;
    }
    final next = page.data!;
    final appended = _appendUnique(
      latest.forSales,
      SearchRepositoryImpl.mapForSaleRowsToGeneric(next.items),
    );
    final continues = next.hasMore && appended.length > latest.forSales.length;

    state = state.copyWith(
      isLoadingMoreForSales: false,
      results: latest.copyWith(
        forSales: appended,
        forSalesNextCursor: next.nextCursor,
        forSalesHasMore: continues,
      ),
    );
  }

  /// Append the next Auction page for the CURRENT query + filters.
  ///
  /// Offset pagination (backend authority): the exact eligible `total` and
  /// this page's offset decide continuation. Without consuming them the
  /// parsed total/offset would be thrown away and auctions past page one
  /// would be unreachable.
  Future<void> loadMoreAuctions() async {
    final current = state.results;
    if (state.isSearching || state.isLoadingMoreAuctions) return;
    if (current == null) return;
    final nextPage = current.auctionsNextPage;
    if (!current.auctionsHasMore || nextPage == null) return;

    final searchId = _currentSearchId;
    state = state.copyWith(isLoadingMoreAuctions: true);

    final page = await ref
        .read(searchRepositoryProvider)
        .searchAuctions(
          query: state.query,
          page: nextPage,
          pageSize: 20,
          // B1: pin the canonical Global Search auction ordering explicitly
          // so the continuation emits the identical wire predicate as page 1
          // (the repository/API defaults coincide, but the predicate must not
          // depend on that coincidence once filters can vary).
          sortBy: 'relevance',
          sortDir: 'desc',
          minPrice: state.filters.minPrice,
          maxPrice: state.filters.maxPrice,
          variety: state.filters.variety,
          provinceId: state.filters.provinceId,
          cityId: state.filters.cityId,
          // B1: forward the full object — same predicate as page 1.
          filters: state.filters,
        );

    if (_currentSearchId != searchId) return;

    if (page.isError) {
      state = state.copyWith(isLoadingMoreAuctions: false);
      return;
    }

    final latest = state.results;
    if (latest == null) {
      state = state.copyWith(isLoadingMoreAuctions: false);
      return;
    }
    final next = page.data!;
    final appended = _appendUnique(
      latest.auctions,
      SearchRepositoryImpl.mapAuctionRowsToGeneric(next.items),
    );
    final continues = next.hasMore && appended.length > latest.auctions.length;

    state = state.copyWith(
      isLoadingMoreAuctions: false,
      results: latest.copyWith(
        auctions: appended,
        auctionsHasMore: continues,
        auctionsNextPage: continues ? next.nextPage : null,
      ),
    );
  }

  /// Append the next User page for the CURRENT query.
  ///
  /// Offset pagination with the backend's EXACT eligible `total`.
  Future<void> loadMoreUsers() async {
    final current = state.results;
    if (state.isSearching || state.isLoadingMoreUsers) return;
    if (current == null) return;
    final nextPage = current.usersNextPage;
    if (!current.usersHasMore || nextPage == null) return;

    final searchId = _currentSearchId;
    state = state.copyWith(isLoadingMoreUsers: true);

    final page = await ref
        .read(searchRepositoryProvider)
        .searchUsers(query: state.query, page: nextPage, pageSize: 20);

    if (_currentSearchId != searchId) return;

    if (page.isError) {
      state = state.copyWith(isLoadingMoreUsers: false);
      return;
    }

    final latest = state.results;
    if (latest == null) {
      state = state.copyWith(isLoadingMoreUsers: false);
      return;
    }
    final next = page.data!;
    final appended = _appendUnique(
      latest.users,
      SearchRepositoryImpl.mapUserRowsToGeneric(next.items),
    );
    final continues = next.hasMore && appended.length > latest.users.length;

    state = state.copyWith(
      isLoadingMoreUsers: false,
      results: latest.copyWith(
        users: appended,
        usersHasMore: continues,
        usersNextPage: continues ? next.nextPage : null,
      ),
    );
  }

  /// Append the next Post page for the CURRENT query.
  ///
  /// Posts use the backend's PRE-ENFORCEMENT `has_more`. Per the contract, a
  /// page that adds no visible rows (empty, all-tombstoned, or all-duplicate)
  /// is TERMINAL even when the backend still reports `has_more` — otherwise a
  /// tombstone-only tail would loop forever.
  Future<void> loadMorePosts() async {
    final current = state.results;
    if (state.isSearching || state.isLoadingMorePosts) return;
    if (current == null) return;
    final nextPage = current.postsNextPage;
    if (!current.postsHasMore || nextPage == null) return;

    final searchId = _currentSearchId;
    state = state.copyWith(isLoadingMorePosts: true);

    final page = await ref
        .read(searchRepositoryProvider)
        .searchPosts(query: state.query, page: nextPage, pageSize: 20);

    if (_currentSearchId != searchId) return;

    if (page.isError) {
      state = state.copyWith(isLoadingMorePosts: false);
      return;
    }

    final latest = state.results;
    if (latest == null) {
      state = state.copyWith(isLoadingMorePosts: false);
      return;
    }
    final next = page.data!;
    final appended = _appendUnique(
      latest.posts,
      SearchRepositoryImpl.mapPostRowsToGeneric(next.items),
    );
    final added = appended.length - latest.posts.length;
    final continues = next.hasMore && added > 0;

    state = state.copyWith(
      isLoadingMorePosts: false,
      results: latest.copyWith(
        posts: appended,
        postsHasMore: continues,
        postsNextPage: continues ? next.nextPage : null,
      ),
    );
  }
}
