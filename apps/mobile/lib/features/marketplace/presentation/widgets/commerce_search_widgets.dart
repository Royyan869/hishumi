import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/features/marketplace/presentation/providers/commerce_search_notifier.dart';

/// Existing koi variety names presented as one-tap inline Commerce Search
/// shortcuts for the ACTIVE marketplace domain. Tapping a suggestion submits
/// it to that domain's [CommerceSearchController] — it never navigates to
/// Global Search.
const List<String> kCommerceSearchSuggestions = <String>[
  'Kohaku',
  'Sanke',
  'Showa',
  'Tancho',
  'Shiro Utsuri',
];

/// Opaque marker passed to `CommerceMarketplaceGrid.error` when a commerce
/// domain search failed with no visible rows. The canonical grid renders the
/// caller's [PageErrorState] through its errorBuilder; this type carries no
/// user-facing message.
class CommerceSearchFailure implements Exception {
  const CommerceSearchFailure();
}

/// Auction Search sort control — a single-select chip row of the owner-approved
/// options. Direction is never shown (each option pins its own `sort_dir`).
class CommerceSortControl extends StatelessWidget {
  final CommerceAuctionSort selected;
  final ValueChanged<CommerceAuctionSort> onSelected;

  const CommerceSortControl({
    super.key,
    required this.selected,
    required this.onSelected,
  });

  String _label(BuildContext context, CommerceAuctionSort sort) {
    switch (sort) {
      case CommerceAuctionSort.relevance:
        return context.l10n.commerceSortRelevance;
      case CommerceAuctionSort.newest:
        return context.l10n.commerceSortNewest;
      case CommerceAuctionSort.endingSoon:
        return context.l10n.commerceSortEndingSoon;
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        AppMetrics.p16,
        AppMetrics.p8,
        AppMetrics.p16,
        0,
      ),
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: Row(
          children: [
            Text(
              context.l10n.commerceSortLabel,
              style: context.typeRoles.titleSection.copyWith(
                fontWeight: FontWeight.w600,
                color: scheme.onSurface,
              ),
            ),
            const SizedBox(width: AppMetrics.p8),
            for (final sort in CommerceAuctionSort.values) ...[
              ChoiceChip(
                key: ValueKey('commerceAuctionSort-${sort.name}'),
                label: Text(_label(context, sort)),
                selected: sort == selected,
                onSelected: (_) => onSelected(sort),
                backgroundColor: scheme.surfaceContainerHigh,
                selectedColor: scheme.primary.withValues(alpha: 0.2),
                labelStyle: Theme.of(context).textTheme.labelLarge?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(AppShape.r20),
                  side: BorderSide(color: scheme.outlineVariant),
                ),
              ),
              const SizedBox(width: AppMetrics.p8),
            ],
          ],
        ),
      ),
    );
  }
}

/// Canonical load-more footer for inline commerce search pages.
class CommerceSearchLoadMoreFooter extends StatelessWidget {
  final String buttonKey;
  final bool isLoading;
  final VoidCallback onPressed;

  const CommerceSearchLoadMoreFooter({
    super.key,
    required this.buttonKey,
    required this.isLoading,
    required this.onPressed,
  });

  @override
  Widget build(BuildContext context) {
    if (isLoading) {
      return const Padding(
        padding: EdgeInsets.symmetric(vertical: AppMetrics.p16),
        child: Center(child: CircularProgressIndicator()),
      );
    }
    return Padding(
      padding: const EdgeInsets.all(AppMetrics.p16),
      child: Center(
        child: TextButton(
          key: ValueKey(buttonKey),
          onPressed: onPressed,
          child: Text(context.l10n.searchLoadMore),
        ),
      ),
    );
  }
}
