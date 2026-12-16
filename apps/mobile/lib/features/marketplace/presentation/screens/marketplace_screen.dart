import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/features/home/home.dart';
import 'package:hishumi/features/marketplace/marketplace.dart';
import 'package:hishumi/features/search/search/presentation/widgets/global_search_bar.dart';
import 'package:hishumi/features/search/search/presentation/widgets/search_filter_sheet.dart';
import 'package:hishumi/features/search/search/presentation/widgets/search_suggestion_capsule.dart';
import 'package:hishumi/shared/creation/creation_tasks_card.dart';

/// Marketplace Screen - Central hub untuk Product dan Auction
///
/// PRODUCT CONTRACT:
/// - Marketplace is a COMMERCE-first browse surface
/// - Displays: ForSales, Auctions
/// - NO social content (universal content and reposts) - those belong in Home Feed
/// - Promoted/sponsored items appear as injected cards within ForSale/Auction tabs
///   (server-side injection via FeedPromotionInjector / SearchPromotionInjector).
///   There is NO standalone Promo tab — promotion is always interleaved, not siloed.
///
/// Struktur:
/// - Tab 1: For Sale (Product Catalog)
/// - Tab 2: Auction (Auction List)
class MarketplaceScreen extends ConsumerStatefulWidget {
  /// Initial tab index to show (0=ForSale/For Sale, 1=Auction)
  final int initialTab;

  const MarketplaceScreen({super.key, this.initialTab = 0});

  @override
  ConsumerState<MarketplaceScreen> createState() => _MarketplaceScreenState();
}

class _MarketplaceScreenState extends ConsumerState<MarketplaceScreen>
    with SingleTickerProviderStateMixin {
  late TabController _tabController;

  @override
  void initState() {
    super.initState();
    _tabController = TabController(
      length: 2,
      vsync: this,
      initialIndex: widget.initialTab > 1
          ? 0
          : widget.initialTab, // Clamp to valid range
    );

    // Cover a switch that was set before the first build.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _handlePendingSwitch();
    });
  }

  /// Consumes a pending switch to this screen and its sub-tab.
  ///
  /// This screen lives in an `IndexedStack`, so `initState` runs exactly ONCE —
  /// reading the pending switch there meant the second and later requests (the
  /// Create FAB, deep links) were silently dropped. The listener below is the
  /// authority; this post-frame read only covers a switch set before mount.
  void _handlePendingSwitch() {
    final pending = ref.read(pendingTabSwitchProvider);
    if (pending.hasSwitch && pending.target == 'marketplace' && mounted) {
      _tabController.animateTo(pending.marketplaceSubTab ?? 0);
      ref.read(pendingTabSwitchProvider.notifier).clear();
    }
  }

  @override
  void dispose() {
    _tabController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    // Both commerce domains keep their query/filter/results alive for as long
    // as the Marketplace screen is mounted. TabBarView disposes the off-screen
    // page (and its autoDispose controller), so without these subscriptions a
    // tab switch would silently drop the other domain's search context.
    ref.listen(commerceSearchProvider(CommerceSearchDomain.forSale), (_, _) {});
    ref.listen(commerceSearchProvider(CommerceSearchDomain.auction), (_, _) {});

    // Every change, not just the first: main screen only moves the OUTER tab,
    // and this is the one side that owns the sub-tab (and the clearing).
    ref.listen(pendingTabSwitchProvider, (previous, next) {
      if (!next.hasSwitch || next.target != 'marketplace' || !mounted) return;
      _tabController.animateTo(next.marketplaceSubTab ?? 0);
      ref.read(pendingTabSwitchProvider.notifier).clear();
    });

    return Material(
      color: Theme.of(context).scaffoldBackgroundColor,
      child: Column(
        children: [
          // Clean Tab Bar Header (no redundant buttons)
          Container(
            decoration: BoxDecoration(
              color: scheme.surface,
              border: Border(
                bottom: BorderSide(color: scheme.outlineVariant, width: 1),
              ),
            ),
            child: TabBar(
              controller: _tabController,
              // Role, not size: the tab label is `labelLarge` (14 — the
              // same metrics the TabBar default titleSmall carries), and the
              // selected/unselected weights stay the call site's own decision.
              labelStyle: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w600),
              unselectedLabelStyle: Theme.of(
                context,
              ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.w400),
              tabs: [
                Tab(
                  text: context.l10n.resourceTypeForSale,
                  height: AppMetrics.shellMarketplaceTabHeight,
                ),
                Tab(
                  text: context.l10n.marketplaceTabAuction,
                  height: AppMetrics.shellMarketplaceTabHeight,
                ),
              ],
            ),
          ),
          Padding(
            padding: AppMetrics.shellSearchHeaderPadding,
            // Search and Filter follow the active Commerce tab.
            child: ListenableBuilder(
              listenable: _tabController,
              builder: (context, _) {
                final domain = _tabController.index == 1
                    ? CommerceSearchDomain.auction
                    : CommerceSearchDomain.forSale;
                return _CommerceSearchHeader(domain: domain);
              },
            ),
          ),
          // Creation status for ForSale/Auction intents submitted from the
          // create forms — same card the home feed uses for Post. Canonical
          // placement: below search/filter, in the Marketplace content context
          // (never between AppBar and primary tabs).
          const CreationTasksCard(),
          // NO create entry here — by owner decision the marketplace surface
          // carries zero create buttons. The single create entry is the bottom
          // bar (main screen), which pushes the form and, on success, lands the
          // user back on the matching marketplace tab via pendingTabSwitch.
          // Tab Post
          Expanded(
            child: TabBarView(
              controller: _tabController,
              children: const [
                // Tab 1: For Sale Catalog Post
                MarketplaceForSaleTab(),

                // Tab 2: Auction List Post
                MarketplaceAuctionTab(),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// Inline Commerce Search controls for the ACTIVE marketplace sub-tab.
///
/// Search input and Filter sit side by side. Both operate on the active
/// domain's own [CommerceSearchController] — For Sale and Auction have
/// completely separate query/filter/results state, and neither one is the
/// Global Search state.
class _CommerceSearchHeader extends ConsumerStatefulWidget {
  final CommerceSearchDomain domain;

  const _CommerceSearchHeader({required this.domain});

  @override
  ConsumerState<_CommerceSearchHeader> createState() =>
      _CommerceSearchHeaderState();
}

class _CommerceSearchHeaderState extends ConsumerState<_CommerceSearchHeader> {
  bool _searchFocused = false;

  @override
  void didUpdateWidget(covariant _CommerceSearchHeader oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.domain != widget.domain) {
      _searchFocused = false;
      FocusManager.instance.primaryFocus?.unfocus();
    }
  }

  @override
  Widget build(BuildContext context) {
    final provider = commerceSearchProvider(widget.domain);
    final state = ref.watch(provider);
    final notifier = ref.read(provider.notifier);

    void openFilterSheet() {
      FocusManager.instance.primaryFocus?.unfocus();
      final filters = state.filters;
      SearchFilterSheet.showCommerce(
        context: context,
        domain: widget.domain == CommerceSearchDomain.auction
            ? SearchFilterDomain.auction
            : SearchFilterDomain.forSale,
        initialFilters: filters,
        onApply: (next) => notifier.applyFilters(next),
      );
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(
              child: GlobalSearchBar(
                key: ValueKey('marketplaceSearchField-${widget.domain.name}'),
                initialQuery: state.query,
                hintText: context.l10n.marketplaceSearchHint,
                onSearch: notifier.submitQuery,
                onFocusChanged: (focused) {
                  if (_searchFocused != focused) {
                    setState(() => _searchFocused = focused);
                  }
                },
                onTapOutside: () =>
                    FocusManager.instance.primaryFocus?.unfocus(),
                onQueryChanged: (value) {
                  if (value.trim().isEmpty) notifier.clearQuery();
                },
              ),
            ),
            const SizedBox(width: AppMetrics.p8),
            IconButton(
              key: const ValueKey('marketplaceFilterButton'),
              onPressed: openFilterSheet,
              icon: Badge(
                isLabelVisible: state.filters.hasFilters,
                label: Text('${state.filters.activeFilterCount}'),
                child: Icon(
                  Icons.tune,
                  semanticLabel: context.l10n.searchFilterTitle,
                ),
              ),
            ),
          ],
        ),
        if (_searchFocused)
          Padding(
            padding: const EdgeInsets.only(top: AppMetrics.p8),
            child: Wrap(
              spacing: AppMetrics.p8,
              runSpacing: AppMetrics.p8,
              children: [
                for (final suggestion in kCommerceSearchSuggestions)
                  SearchSuggestionCapsule(
                    key: ValueKey('commerceSearchSuggestion-$suggestion'),
                    label: suggestion,
                    onPressed: () {
                      FocusManager.instance.primaryFocus?.unfocus();
                      // A3-1: a Marketplace suggestion is an inline Commerce
                      // Search submit on the ACTIVE domain — never a navigation
                      // to Global Search. Query, filters, and auction sort are
                      // preserved by the domain controller (submitQuery only
                      // replaces the query and restarts that domain from
                      // page one).
                      notifier.submitQuery(suggestion);
                    },
                  ),
              ],
            ),
          ),
      ],
    );
  }
}
