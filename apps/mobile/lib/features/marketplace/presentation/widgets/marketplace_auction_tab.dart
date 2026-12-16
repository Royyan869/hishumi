import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/features/marketplace/presentation/providers/commerce_search_notifier.dart';
import 'package:hishumi/features/marketplace/presentation/widgets/commerce_search_widgets.dart';
import 'package:hishumi/features/marketplace/presentation/widgets/promoted_commerce_card.dart';
import 'package:hishumi/shared/widgets/empty_state.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';

/// Auction tab content for Marketplace screen.
///
/// CANONICAL LAYOUT (owner-locked): public marketplace surfaces render through
/// the shared `CommerceMarketplaceGrid` (2 columns) with the shared empty /
/// error vocabulary. A surface may not own its own list or state widgets.
///
/// INLINE COMMERCE SEARCH: when an active query exists, this tab renders the
/// Auction domain search results ONLY (never For Sale/User/Post) using the
/// same canonical `AuctionCard`.
class MarketplaceAuctionTab extends ConsumerWidget {
  const MarketplaceAuctionTab({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final search = ref.watch(
      commerceSearchProvider(CommerceSearchDomain.auction),
    );

    if (search.isActive) {
      return _buildSearchResults(context, ref, search);
    }
    return _buildBrowse(context, ref);
  }

  Widget _buildSearchResults(
    BuildContext context,
    WidgetRef ref,
    CommerceSearchState search,
  ) {
    final notifier = ref.read(
      commerceSearchProvider(CommerceSearchDomain.auction).notifier,
    );
    final items = search.auctions;

    return CustomScrollView(
      physics: const AlwaysScrollableScrollPhysics(),
      slivers: [
        SliverToBoxAdapter(
          child: CommerceSortControl(
            selected: search.auctionSort,
            onSelected: notifier.changeSort,
          ),
        ),
        if (search.isSearching && items.isNotEmpty)
          const SliverToBoxAdapter(
            child: LinearProgressIndicator(minHeight: 2),
          ),
        CommerceMarketplaceGrid(
          itemCount: items.length,
          isLoading: search.isSearching,
          error: search.hasError && items.isEmpty
              ? const CommerceSearchFailure()
              : null,
          itemBuilder: (context, index) {
            final auction = items[index];
            return AuctionCard(
              auction: auction,
              onTap: () => context.push('/auction/${auction.id}'),
            );
          },
          emptyBuilder: (context) => EmptyState(
            icon: Icons.search_off,
            title: context.l10n.emptySearchTitle,
            subtitle: context.l10n.emptySearchMessage,
          ),
          errorBuilder: (context, error, stackTrace) =>
              PageErrorState(onRetry: () => notifier.submitQuery(search.query)),
        ),
        if (search.canLoadMore)
          SliverToBoxAdapter(
            child: CommerceSearchLoadMoreFooter(
              buttonKey: 'commerceAuctionLoadMore',
              isLoading: search.isLoadingMore,
              onPressed: notifier.loadMore,
            ),
          ),
      ],
    );
  }

  Widget _buildBrowse(BuildContext context, WidgetRef ref) {
    // One engine with For Sale: page provider + RefreshIndicator + invalidate
    // after create. The promoted sidecar belongs to this exact page.
    final pageAsync = ref.watch(marketplaceAuctionPageProvider);
    final page = pageAsync.asData?.value;
    final entries = page == null
        ? const <CommerceMarketplaceEntry<Auction>>[]
        : mergeCommercePromotionEntries<Auction>(
            organic: page.items,
            promoted: page.promotedItems,
            placement: CommercePromotionPlacement.auction,
          );
    return RefreshIndicator(
      onRefresh: () => ref.refresh(marketplaceAuctionPageProvider.future),
      child: CustomScrollView(
        physics: const AlwaysScrollableScrollPhysics(),
        slivers: [
          CommerceMarketplaceGrid(
            itemCount: entries.length,
            isLoading: pageAsync.isLoading,
            error: pageAsync.hasError ? pageAsync.error : null,
            itemBuilder: (context, index) {
              final entry = entries[index];
              switch (entry) {
                case CommerceOrganicEntry<Auction>(:final item):
                  return AuctionCard(
                    auction: item,
                    onTap: () => context.push('/auction/${item.id}'),
                  );
                case CommercePromotedEntry<Auction>(:final item):
                  return PromotedCommerceCard(item: item);
              }
            },
            emptyBuilder: (context) => EmptyState(
              icon: Icons.gavel_outlined,
              title: context.l10n.emptyAuctionTitle,
              subtitle: context.l10n.emptyCheckBackMessage,
            ),
            // CANONICAL page-level error (PageErrorState): safe localized
            // copy only, the raw [error] never reaches the screen.
            errorBuilder: (context, error, stackTrace) => PageErrorState(
              onRetry: () => ref.invalidate(marketplaceAuctionPageProvider),
            ),
          ),
        ],
      ),
    );
  }
}
