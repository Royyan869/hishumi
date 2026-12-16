import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/features/search/search/presentation/providers/search_notifier.dart';
import 'package:hishumi/features/search/search/presentation/providers/search_history_notifier.dart';
import 'package:hishumi/features/search/search/presentation/providers/search_history_state.dart';
import 'package:hishumi/features/search/search/presentation/providers/search_state.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_card.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/widgets/for_sale_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/features/search/search/presentation/utils/search_result_type_helper.dart';
import 'package:hishumi/features/search/search/presentation/widgets/all_tab_results_view.dart';
import 'package:hishumi/features/search/search/presentation/widgets/global_search_bar.dart';
import 'package:hishumi/features/search/search/presentation/widgets/search_filter_sheet.dart';
import 'package:hishumi/features/search/search/presentation/widgets/search_history_list.dart';
import 'package:hishumi/features/search/search/presentation/widgets/search_suggestions_list.dart';
import 'package:hishumi/features/search/search/presentation/widgets/search_result_item.dart';
import 'package:hishumi/shared/widgets/empty_state.dart';
import 'package:hishumi/shared/widgets/external_link_interstitial.dart';
import 'package:hishumi/shared/widgets/loading_indicator.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';

/// Screen displaying search results with tabs for different types
class SearchResultsScreen extends ConsumerStatefulWidget {
  final String query;
  final SearchResultType? initialType;

  const SearchResultsScreen({super.key, this.query = '', this.initialType});

  @override
  ConsumerState<SearchResultsScreen> createState() =>
      _SearchResultsScreenState();
}

class _SearchResultsScreenState extends ConsumerState<SearchResultsScreen>
    with SingleTickerProviderStateMixin {
  late TabController _tabController;
  late String _currentQuery;

  /// Last query that was actually submitted (trimmed, length >= 2), or
  /// null when the screen is on the pre-search surface. Tabs and the
  /// results body are scoped to the SUBMITTED query, never to whatever is
  /// being typed or to a short (1-char) submission: typing alone never
  /// fetches and never reveals a permanent loading state.
  String? _submittedQuery;

  static const int _tabCount = 5;

  List<Tab> _buildTabs(AppLocalizations l10n) => [
    Tab(text: l10n.searchTabAll),
    Tab(text: l10n.searchTabForSale),
    Tab(text: l10n.searchTabAuctions),
    Tab(text: l10n.searchTabUser),
    Tab(text: l10n.searchTabPost),
  ];

  @override
  void initState() {
    super.initState();
    // Initial tab comes from the route context (`type` query-param on scoped
    // Global Search entries). Seeding it at construction avoids mutating the
    // TabController inside initState (which would fire the listener and
    // touch providers during the build lifecycle).
    _tabController = TabController(
      length: _tabCount,
      vsync: this,
      initialIndex: widget.initialType == null
          ? 0
          : SearchResultTypeHelper.getTabIndex(widget.initialType!),
    );
    // Canonical tab/swipe synchronization (My For Sales pattern): a tap
    // (the TabBar animates the controller) and a horizontal swipe (the
    // TabBarView page change) both land here, so the provider's
    // selectedType can never disagree with the visible page.
    _tabController.addListener(_handleTabChange);
    _currentQuery = widget.query.trim();
    _submittedQuery = _currentQuery.length >= 2 ? _currentQuery : null;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final userId = ref.read(currentUserIdProvider);
      if (userId.isNotEmpty) {
        ref.read(searchHistoryProvider.notifier).loadHistory(userId);
      }
    });

    // Seed the canonical projection for the route-supplied tab AFTER the
    // first frame — providers must never be modified during initState/build.
    if (widget.initialType != null) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted) return;
        if (ref.read(searchProvider).selectedType != widget.initialType) {
          ref.read(searchProvider.notifier).setSelectedType(widget.initialType);
        }
      });
    }

    // Execute initial search
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _executeSearch();
    });
  }

  @override
  void dispose() {
    _tabController.removeListener(_handleTabChange);
    _tabController.dispose();
    super.dispose();
  }

  /// Single synchronization authority for the tab bar and the canonical
  /// search projection (the My For Sales / My Auctions pattern). Idempotent
  /// across the many notification ticks one selection emits, and tab
  /// navigation is NEVER a search: [setSelectedType] only switches which
  /// projection of the canonical result state is shown — no fetch, no
  /// filter reset.
  void _handleTabChange() {
    final type = SearchResultTypeHelper.getTypeFromIndex(_tabController.index);
    if (ref.read(searchProvider).selectedType != type) {
      ref.read(searchProvider.notifier).setSelectedType(type);
    }
  }

  /// "Lihat Semua" — switches to the domain tab via the SAME controller
  /// every tap/swipe uses ([_handleTabChange] syncs the projection).
  /// Same query, same canonical result state; no new search is fired.
  void _onSeeAll(SearchResultType type) {
    _tabController.animateTo(SearchResultTypeHelper.getTabIndex(type));
  }

  void _executeSearch() {
    final query = _submittedQuery;
    if (query == null) return;
    ref.read(searchProvider.notifier).searchAll(query);
  }

  void _onSearch(String query) {
    final trimmed = query.trim();
    final submitted = trimmed.length >= 2 ? trimmed : null;
    setState(() {
      _currentQuery = trimmed;
      _submittedQuery = submitted;
    });
    if (submitted == null) return;
    final userId = ref.read(currentUserIdProvider);
    if (userId.isNotEmpty) {
      ref.read(searchHistoryProvider.notifier).saveSearch(userId, submitted);
    }
    _executeSearch();
  }

  void _onQueryChanged(String query) {
    final trimmed = query.trim();
    setState(() {
      _currentQuery = query;
      // Editing away from the submitted query returns to the pre-search
      // surface; the next search only runs on an explicit submit.
      if (trimmed != _submittedQuery) _submittedQuery = null;
    });
  }

  void _onHistoryTap(String query) {
    _onSearch(query);
  }

  void _onSuggestionTap(String suggestion) {
    _onSearch(
      suggestion.startsWith('@') ? suggestion.substring(1) : suggestion,
    );
  }

  void _onClearAllHistory() {
    final userId = ref.read(currentUserIdProvider);
    if (userId.isNotEmpty) {
      ref.read(searchHistoryProvider.notifier).clearHistory(userId);
    }
  }

  void _onDeleteHistory(String historyId) {
    final userId = ref.read(currentUserIdProvider);
    if (userId.isNotEmpty) {
      ref.read(searchHistoryProvider.notifier).deleteItem(userId, historyId);
    }
  }

  List<String> _getPopularKoiVarieties() => const [
    'Kohaku',
    'Sanke',
    'Showa',
    'Tancho',
    'Shiro Utsuri',
  ];

  /// Owner contract: domain tabs are SEARCH-SCOPED navigation. They appear
  /// only once a search is active — keyword submitted, results second, tabs
  /// to narrow scope.
  ///
  /// "Active" is the submitted-query predicate ([_submittedQuery] non-null,
  /// enforced at the same >= 2 minimum as [_onSearch] and the search use
  /// case). A short query is not an active search: it shows the pre-search
  /// surface instead of stale results or an endless loading state.
  bool get _hasActiveSearch => _submittedQuery != null;

  /// Owner contract: the filter button lives ONLY beside the search capsule
  /// on the commerce tabs (For Sale / Auctions). Tabs remain the sole
  /// category navigation; the sheet only edits commerce request filters.
  static bool _filterButtonVisible(SearchState state) {
    final type = state.selectedType;
    return type == SearchResultType.forSale || type == SearchResultType.auction;
  }

  void _openFilterSheet() {
    final notifier = ref.read(searchProvider.notifier);
    final filters = ref.read(searchProvider).filters;
    final type = ref.read(searchProvider).selectedType;
    // B1: Global commerce tabs reuse the canonical commerce sheet for the
    // ACTIVE domain. The sheet commits a full SearchFilters object; domain
    // exclusivity is scoped atomically on apply (Owner decision D1).
    if (type == SearchResultType.forSale) {
      SearchFilterSheet.showCommerce(
        context: context,
        domain: SearchFilterDomain.forSale,
        initialFilters: filters,
        onApply: (next) => notifier.applySearchFilters(
          next,
          domain: SearchResultType.forSale,
        ),
      );
      return;
    }
    if (type == SearchResultType.auction) {
      SearchFilterSheet.showCommerce(
        context: context,
        domain: SearchFilterDomain.auction,
        initialFilters: filters,
        onApply: (next) => notifier.applySearchFilters(
          next,
          domain: SearchResultType.auction,
        ),
      );
      return;
    }
    SearchFilterSheet.show(
      context: context,
      minPrice: filters.minPrice,
      maxPrice: filters.maxPrice,
      variety: filters.variety,
      provinceId: filters.provinceId,
      cityId: filters.cityId,
      onApply:
          ({
            required int? minPrice,
            required int? maxPrice,
            required String? variety,
            String? provinceId,
            String? cityId,
          }) => notifier.applyCommerceFilters(
            minPrice: minPrice,
            maxPrice: maxPrice,
            variety: variety,
            provinceId: provinceId,
            cityId: cityId,
          ),
    );
  }

  void _onResultTap(SearchResult result) {
    handleSearchResultTap(context, ref, result);
  }

  @override
  Widget build(BuildContext context) {
    final searchState = ref.watch(searchProvider);
    // Tabs are result-scoped navigation: they belong to an active search,
    // never to the initial (history / suggestions) surface.
    final hasActiveSearch = _hasActiveSearch;

    return Scaffold(
      appBar: AppBar(
        title: Text(context.l10n.searchResultsTitle),
        bottom: hasActiveSearch
            ? TabBar(
                controller: _tabController,
                isScrollable: true,
                tabs: _buildTabs(context.l10n),
              )
            : null,
      ),
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(
              AppMetrics.p16,
              AppMetrics.p16,
              AppMetrics.p16,
              AppMetrics.p8,
            ),
            child: Row(
              children: [
                Expanded(
                  child: GlobalSearchBar(
                    initialQuery: _currentQuery,
                    onSearch: _onSearch,
                    onQueryChanged: _onQueryChanged,
                    autofocus: true,
                  ),
                ),
                if (hasActiveSearch && _filterButtonVisible(searchState)) ...[
                  const SizedBox(width: AppMetrics.p8),
                  IconButton(
                    key: const ValueKey('searchFilterButton'),
                    onPressed: _openFilterSheet,
                    icon: Icon(
                      Icons.tune,
                      semanticLabel: context.l10n.searchFilterTitle,
                    ),
                  ),
                ],
              ],
            ),
          ),
          Expanded(
            child: hasActiveSearch
                ? _buildBody(searchState)
                : _buildInitialPost(ref.watch(searchHistoryProvider)),
          ),
        ],
      ),
    );
  }

  Widget _buildInitialPost(SearchHistoryState historyState) {
    return SingleChildScrollView(
      child: Column(
        children: [
          SearchHistoryList(
            history: historyState.history,
            onHistoryTap: _onHistoryTap,
            onDeleteTap: _onDeleteHistory,
            onClearAll: _onClearAllHistory,
          ),
          SearchSuggestionsList(
            suggestions: const [],
            trendingSearches: _getPopularKoiVarieties(),
            popularItemsTitle: context.l10n.searchPopularVarieties,
            onSuggestionTap: _onSuggestionTap,
          ),
        ],
      ),
    );
  }

  /// LOADING FOUNDATION (owner-locked):
  /// - No results yet (first request pending/in-flight) → [LoadingIndicator].
  ///   A null result set with no error is "not yet loaded", NEVER EmptyState
  ///   (no empty flash before the first request settles).
  /// - First-load failure (no results) → [PageErrorState].
  /// - Successful zero-result → [EmptyState].
  /// - Re-search with cached results → cached results stay visible with an
  ///   update indicator; failure renders an inline banner, never a full-page
  ///   loading/error swap.
  Widget _buildBody(SearchState state) {
    final results = state.results;
    final hasResults = results != null && results.isNotEmpty;

    if (!hasResults) {
      if (state.isSearching) {
        return const Center(child: LoadingIndicator());
      }
      if (state.error != null) {
        return _buildError();
      }
      // No error and no longer searching, yet no result set: the request
      // has not settled (e.g. first frame before the post-frame search
      // dispatch). Still "not yet loaded" — loading, never EmptyState.
      if (results == null) {
        return const Center(child: LoadingIndicator());
      }
      return _buildEmptyState();
    }

    return Column(
      children: [
        if (state.isSearching) const LinearProgressIndicator(minHeight: 2),
        if (state.error != null) _buildRefreshErrorBanner(),
        Expanded(child: _buildPager(state)),
      ],
    );
  }

  /// The canonical tab pager (My Orders / My For Sales / My Auctions
  /// pattern): [TabBarView] bound to the SAME [_tabController] as the
  /// [TabBar] above, so tap and horizontal swipe always select the same
  /// page. One page per canonical tab; every page is a pure projection of
  /// the SAME canonical result state — switching pages (either gesture)
  /// never fetches and never touches filters. The horizontal gesture arena
  /// is owned by [TabBarView], so vertical list scroll and the filter
  /// bottom sheet are unaffected.
  Widget _buildPager(SearchState state) {
    return TabBarView(
      controller: _tabController,
      children: [
        // All: section-based multi-domain overview over the canonical
        // domain collections (empty domains are omitted). Preview caps
        // live in AllTabPreviewLimits and never truncate the per-type
        // tab collections.
        AllTabResultsView(
          results: state.results!,
          onSeeAll: _onSeeAll,
          onItemTap: _onResultTap,
        ),
        // Per-type pages: canonical domain collection (via the page's OWN
        // type — never the provider's selectedType, which lags a swipe
        // until it settles), no All preview truncation.
        _buildTypePage(state, SearchResultType.forSale),
        _buildTypePage(state, SearchResultType.auction),
        _buildTypePage(state, SearchResultType.user),
        _buildTypePage(state, SearchResultType.post),
      ],
    );
  }

  Widget _buildTypePage(SearchState state, SearchResultType type) {
    // Commerce results render the SAME canonical Marketplace cards. Organic
    // rows carry the domain entity built from the identical wire payload;
    // promoted/legacy rows without it keep the canonical Search row.
    if (type == SearchResultType.forSale || type == SearchResultType.auction) {
      return _buildCommercePage(state, type);
    }

    final results = state.domainResultsFor(type);
    final scheme = Theme.of(context).colorScheme;
    final notifier = ref.read(searchProvider.notifier);
    // A2-1: a failed domain is NEVER rendered as empty. An empty collection
    // with a recorded domain error means the request failed — show the
    // canonical error surface with a retry that re-runs the search.
    if (results.isEmpty && state.results!.domainError(type) != null) {
      return PageErrorState(
        onRetry: () async {
          _executeSearch();
        },
      );
    }
    final showsUsersMore =
        type == SearchResultType.user && state.canLoadMoreUsers;
    final showsPostsMore =
        type == SearchResultType.post && state.canLoadMorePosts;
    final showsLoadMore = showsUsersMore || showsPostsMore;
    final itemCount = results.length + (showsLoadMore ? 1 : 0);

    return ListView.separated(
      padding: const EdgeInsets.symmetric(vertical: AppMetrics.p8),
      itemCount: itemCount,
      separatorBuilder: (_, _) =>
          Divider(height: 1, color: scheme.outlineVariant),
      itemBuilder: (context, index) {
        if (index >= results.length) {
          final loading = showsUsersMore
              ? state.isLoadingMoreUsers
              : state.isLoadingMorePosts;
          if (loading) {
            return const Padding(
              padding: EdgeInsets.symmetric(vertical: AppMetrics.p16),
              child: Center(child: LoadingIndicator()),
            );
          }
          return _loadMoreFooter(
            key: showsUsersMore ? 'searchUsersLoadMore' : 'searchPostsLoadMore',
            onPressed: showsUsersMore
                ? () => notifier.loadMoreUsers()
                : () => notifier.loadMorePosts(),
          );
        }
        final result = results[index];
        return SearchResultItem(
          result: result,
          onTap: () => _onResultTap(result),
        );
      },
    );
  }

  /// Commerce (For Sale / Auction) result page — the canonical Marketplace
  /// grid + cards. Pagination/continuation behavior is unchanged; the same
  /// domain `ForSale`/`Auction` entity drives the identical Marketplace card.
  /// A row without a canonical entity (promoted sidecar / legacy payload)
  /// falls back to the canonical Search row rather than a fabricated entity.
  Widget _buildCommercePage(SearchState state, SearchResultType type) {
    final results = state.domainResultsFor(type);
    final notifier = ref.read(searchProvider.notifier);
    final isForSale = type == SearchResultType.forSale;
    final showsMore =
        isForSale ? state.canLoadMoreForSales : state.canLoadMoreAuctions;
    final loadingMore =
        isForSale ? state.isLoadingMoreForSales : state.isLoadingMoreAuctions;

    return CustomScrollView(
      slivers: [
        CommerceMarketplaceGrid(
          itemCount: results.length,
          // A2-1: a failed domain is NEVER rendered as empty. An empty grid
          // with a recorded domain error shows the canonical error surface
          // with a retry instead of the no-match EmptyState.
          emptyBuilder: (context) => state.results!.domainError(type) != null
              ? PageErrorState(
                  onRetry: () async {
                    _executeSearch();
                  },
                )
              : EmptyState(
                  icon: Icons.search_off,
                  title: context.l10n.emptySearchTitle,
                  subtitle: context.l10n.emptySearchMessage,
                ),
          itemBuilder: (context, index) {
            final result = results[index];
            final forSale = result.forSale;
            if (isForSale && forSale != null) {
              return ForSaleCard(
                forSale: forSale,
                onTap: () => _onResultTap(result),
              );
            }
            final auction = result.auction;
            if (!isForSale && auction != null) {
              return AuctionCard(
                auction: auction,
                onTap: () => _onResultTap(result),
              );
            }
            return SearchResultItem(
              result: result,
              onTap: () => _onResultTap(result),
            );
          },
        ),
        if (showsMore)
          SliverToBoxAdapter(
            child: loadingMore
                ? const Padding(
                    padding: EdgeInsets.symmetric(vertical: AppMetrics.p16),
                    child: Center(child: LoadingIndicator()),
                  )
                : _loadMoreFooter(
                    key: isForSale
                        ? 'searchForSaleLoadMore'
                        : 'searchAuctionLoadMore',
                    onPressed: isForSale
                        ? () => notifier.loadMoreForSales()
                        : () => notifier.loadMoreAuctions(),
                  ),
          ),
      ],
    );
  }

  Widget _loadMoreFooter({
    required String key,
    required VoidCallback onPressed,
  }) {
    return Padding(
      padding: const EdgeInsets.all(AppMetrics.p16),
      child: Center(
        child: TextButton(
          key: ValueKey(key),
          onPressed: onPressed,
          child: Text(context.l10n.searchLoadMore),
        ),
      ),
    );
  }

  /// Minimum bounded refresh-failure indication: persistent inline banner
  /// with safe localized copy and a retry action. Not a new foundation.
  Widget _buildRefreshErrorBanner() {
    final scheme = Theme.of(context).colorScheme;
    final l10n = context.l10n;
    return Semantics(
      container: true,
      liveRegion: true,
      child: Container(
        width: double.infinity,
        margin: const EdgeInsets.fromLTRB(
          AppMetrics.p16,
          AppMetrics.p12,
          AppMetrics.p16,
          AppMetrics.p4,
        ),
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p12,
          vertical: AppMetrics.p8,
        ),
        decoration: BoxDecoration(
          color: scheme.errorContainer,
          borderRadius: BorderRadius.circular(AppShape.r12),
          border: Border.all(color: scheme.error),
        ),
        child: Row(
          children: [
            Icon(
              Icons.refresh_outlined,
              size: AppIconSize.action,
              color: scheme.onErrorContainer,
            ),
            const SizedBox(width: AppMetrics.p8),
            Expanded(
              child: Text(
                l10n.pageErrorMessage,
                style: context.typeRoles.bodyDense.copyWith(
                  color: scheme.onErrorContainer,
                ),
              ),
            ),
            TextButton(
              onPressed: () => _executeSearch(),
              child: Text(l10n.retryAction),
            ),
          ],
        ),
      ),
    );
  }

  /// CANONICAL page-level load error. QUERY_TOO_BROAD renders a specific
  /// hint to narrow the query; all other errors use the canonical
  /// [PageErrorState]. Neither surfaces raw backend text.
  Widget _buildError() {
    final state = ref.read(searchProvider);
    if (state.errorCode == 'QUERY_TOO_SHORT') {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(AppMetrics.p24),
          child: Text(
            context.l10n.searchQueryTooShort,
            style: context.typeRoles.bodyDense.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
            textAlign: TextAlign.center,
          ),
        ),
      );
    }
    if (state.errorCode == 'QUERY_TOO_BROAD') {
      final scheme = Theme.of(context).colorScheme;
      return Center(
        child: Semantics(
          container: true,
          liveRegion: true,
          child: Padding(
            padding: const EdgeInsets.all(AppMetrics.p24),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(
                  Icons.search_off,
                  size: AppIconSize.display,
                  color: scheme.error,
                ),
                const SizedBox(height: 16),
                Text(
                  context.l10n.searchTooBroadTitle,
                  style: context.typeRoles.titleProminent.copyWith(
                    fontWeight: FontWeight.w600,
                    color: scheme.onSurface,
                  ),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 8),
                Text(
                  context.l10n.searchTooBroadBody,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 24),
                ElevatedButton.icon(
                  onPressed: _executeSearch,
                  icon: const Icon(Icons.refresh, size: AppIconSize.action),
                  label: Text(context.l10n.retryAction),
                ),
              ],
            ),
          ),
        ),
      );
    }
    return PageErrorState(
      onRetry: () async {
        _executeSearch();
      },
    );
  }

  /// Search/filter empty: a query was executed and nothing matched. The
  /// persistent search bar above is the affordance that edits or clears the
  /// query, so no separate reset action is offered here.
  Widget _buildEmptyState() {
    return EmptyState(
      icon: Icons.search_off,
      title: context.l10n.emptySearchTitle,
      subtitle: context.l10n.emptySearchMessage,
    );
  }
}

Future<void> handleSearchResultTap(
  BuildContext context,
  WidgetRef ref,
  SearchResult result,
) async {
  // Promotion click tracking removed: the legacy /promotions/events endpoint
  // is purged and search sidecar cards carry no canonical exposure identity,
  // so there is no legitimate measurement to acknowledge. Navigation only.
  final navHandler = ref.read(navigationHandlerProvider);

  switch (result.type) {
    case SearchResultType.user:
      navHandler.navigateToUserProfile(result.id);
      return;
    case SearchResultType.forSale:
      navHandler.navigateToForSaleDetail(result.id);
      return;
    case SearchResultType.externalProduct:
      final url = result.metadata['externalUrl'] as String?;
      if (url != null && context.mounted) {
        await showExternalLinkInterstitial(context, url: url);
      }
      return;
    case SearchResultType.auction:
      navHandler.navigateToAuction(result.id);
      return;
    case SearchResultType.post:
      navHandler.navigateToPostDetail(result.id);
      return;
  }
}
