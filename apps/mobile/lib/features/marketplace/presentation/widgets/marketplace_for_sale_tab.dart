import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/widgets/for_sale_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/features/marketplace/presentation/providers/commerce_search_notifier.dart';
import 'package:hishumi/features/marketplace/presentation/widgets/commerce_search_widgets.dart';
import 'package:hishumi/features/marketplace/presentation/widgets/promoted_commerce_card.dart';
import 'package:hishumi/shared/widgets/empty_state.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';

/// For Sale tab content for Marketplace screen.
///
/// CANONICAL LAYOUT (owner-locked): public marketplace surfaces render through
/// the shared `CommerceMarketplaceGrid` (2 columns) with the shared empty /
/// error vocabulary. A surface may not own its own list or state widgets.
///
/// INLINE COMMERCE SEARCH: when an active query exists, this tab renders the
/// For Sale domain search results ONLY (never Auction/User/Post) using the
/// same canonical `ForSaleCard`. The browse catalog is untouched and returns
/// as soon as the query is cleared.
class MarketplaceForSaleTab extends ConsumerWidget {
  const MarketplaceForSaleTab({super.key});

  static const ForSalesParams _params = ForSalesParams(limit: 50);

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final search = ref.watch(
      commerceSearchProvider(CommerceSearchDomain.forSale),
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
      commerceSearchProvider(CommerceSearchDomain.forSale).notifier,
    );
    final items = search.forSales;

    return CustomScrollView(
      physics: const AlwaysScrollableScrollPhysics(),
      slivers: [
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
            final forSale = items[index];
            return ForSaleCard(
              forSale: forSale,
              onTap: () => context.push('/for-sale/${forSale.forSaleId}'),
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
              buttonKey: 'commerceForSaleLoadMore',
              isLoading: search.isLoadingMore,
              onPressed: notifier.loadMore,
            ),
          ),
      ],
    );
  }

  Widget _buildBrowse(BuildContext context, WidgetRef ref) {
    final pageAsync = ref.watch(marketplaceForSalePageProvider(_params));
    final page = pageAsync.asData?.value;
    final entries = page == null
        ? const <CommerceMarketplaceEntry<ForSale>>[]
        : mergeCommercePromotionEntries<ForSale>(
            organic: page.items,
            promoted: page.promotedItems,
            placement: CommercePromotionPlacement.forSale,
          );
    return RefreshIndicator(
      onRefresh: () =>
          ref.refresh(marketplaceForSalePageProvider(_params).future),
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
                case CommerceOrganicEntry<ForSale>(:final item):
                  return ForSaleCard(
                    forSale: item,
                    onTap: () => context.push('/for-sale/${item.forSaleId}'),
                  );
                case CommercePromotedEntry<ForSale>(:final item):
                  return PromotedCommerceCard(item: item);
              }
            },
            emptyBuilder: (context) => EmptyState(
              icon: Icons.storefront_outlined,
              title: context.l10n.emptyForSaleTitle,
              subtitle: context.l10n.emptyCheckBackMessage,
            ),
            // CANONICAL page-level error (PageErrorState): safe localized
            // copy only, the raw [error] never reaches the screen.
            errorBuilder: (context, error, stackTrace) => PageErrorState(
              onRetry: () =>
                  ref.invalidate(marketplaceForSalePageProvider(_params)),
            ),
          ),
        ],
      ),
    );
  }
}
