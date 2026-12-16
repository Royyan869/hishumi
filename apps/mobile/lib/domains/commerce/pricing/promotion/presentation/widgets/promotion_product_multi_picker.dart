/// Multi-select Promotion product picker for an INTERNAL promotion.
///
/// One bottom sheet accumulates the complete product selection. The seller can
/// toggle any eligible product, sees the live count, and confirms once. The
/// picker never mutates the promotion queue directly: it returns the complete
/// selection (or null when dismissed), so the caller applies it atomically.
///
/// An EXTERNAL promotion never uses this sheet: it has exactly one target, no
/// queue, no counter and no replace (owner decision D11). The external surface
/// owns its own single-select picker.
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/seller_auctions_pager.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/seller_for_sale_pager.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/models/promotion_product_selection.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';

/// Canonical multi-select product sheet for an INTERNAL Promotion create.
class PromotionProductMultiPickerSheet extends ConsumerStatefulWidget {
  const PromotionProductMultiPickerSheet({
    super.key,
    required this.initialSelection,
  });

  final List<PromotionProductSelection> initialSelection;

  /// Opens the picker. Returns the complete selection on confirm, or null when
  /// the seller dismisses the sheet without confirming.
  static Future<List<PromotionProductSelection>?> show(
    BuildContext context, {
    required List<PromotionProductSelection> initialSelection,
  }) {
    final key = GlobalKey<_PromotionProductMultiPickerSheetState>();
    return AppBottomSheetBase.show<List<PromotionProductSelection>>(
      context: context,
      title: context.l10n.promotionPickProduct,
      showSaveButton: true,
      saveButtonText: context.l10n.save,
      onSave: () => key.currentState?.save(),
      content: PromotionProductMultiPickerSheet(
        key: key,
        initialSelection: initialSelection,
      ),
    );
  }

  @override
  ConsumerState<PromotionProductMultiPickerSheet> createState() =>
      _PromotionProductMultiPickerSheetState();
}

class _PromotionProductMultiPickerSheetState
    extends ConsumerState<PromotionProductMultiPickerSheet> {
  /// Keyed by target id, matching the backend queue uniqueness rule. Map
  /// insertion order preserves the existing queue order and appends new
  /// selections in the order the seller chose them.
  final Map<String, PromotionProductSelection> _selected =
      <String, PromotionProductSelection>{};

  @override
  void initState() {
    super.initState();
    for (final item in widget.initialSelection) {
      _selected[item.targetId] = item;
    }
    // The auction pager is lazy; For Sale auto-loads through its provider.
    Future.microtask(
      () => ref.read(sellerAuctionsPagerProvider.notifier).loadInitial(),
    );
  }

  void _toggle(PromotionProductSelection product) {
    if (_selected.containsKey(product.targetId)) {
      setState(() => _selected.remove(product.targetId));
      return;
    }
    if (_selected.length >= promotionMaxProducts) {
      AppSnackBar.showWarning(
        context,
        context.l10n.promotionMaxProductsWarning(promotionMaxProducts),
      );
      return;
    }
    setState(() => _selected[product.targetId] = product);
  }

  void save() {
    if (_selected.isEmpty) {
      AppSnackBar.showWarning(context, context.l10n.promotionSelectAtLeastOne);
      return;
    }
    Navigator.of(
      context,
    ).pop<List<PromotionProductSelection>>(_selected.values.toList());
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          context.l10n.promotionSelectedCount(
            _selected.length,
            promotionMaxProducts,
          ),
          style: context.typeRoles.labelMicro.copyWith(
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: AppMetrics.p8),
        _buildForSale(context),
        const SizedBox(height: AppMetrics.p16),
        _buildAuctions(context),
      ],
    );
  }

  Widget _buildForSale(BuildContext context) {
    final pagerState = ref.watch(sellerForSalePagerProvider);
    final active = pagerState.items
        .where(
          (l) => l.status == ForSaleStatus.active && l.forSaleId.isNotEmpty,
        )
        .toList();
    return _Section(
      title: context.l10n.resourceTypeForSale,
      loading: pagerState.isInitialLoading,
      hasError: pagerState.hasInitialError,
      onRetry: () =>
          ref.read(sellerForSalePagerProvider.notifier).retryInitial(),
      emptyMessage: context.l10n.promotionForSaleEmpty,
      children: [
        for (final l in active)
          _ProductCheckTile(
            title: l.title,
            subtitle: l.formattedPrice,
            imageUrl: l.media.previewImageUrl,
            selected: _selected.containsKey(l.forSaleId),
            onChanged: () => _toggle(
              PromotionProductSelection(
                targetType: 'for_sale',
                targetId: l.forSaleId,
                title: l.title,
              ),
            ),
          ),
      ],
    );
  }

  Widget _buildAuctions(BuildContext context) {
    final pagerState = ref.watch(sellerAuctionsPagerProvider);
    final promotable = pagerState.visibleAuctions
        .where(
          (a) =>
              a.status == AuctionStatus.scheduled ||
              a.status == AuctionStatus.active,
        )
        .toList();
    return _Section(
      title: context.l10n.resourceTypeAuction,
      loading: pagerState.isInitialLoading,
      hasError: pagerState.hasInitialError,
      onRetry: () =>
          ref.read(sellerAuctionsPagerProvider.notifier).retryInitial(),
      emptyMessage: context.l10n.promotionAuctionEmpty,
      children: [
        for (final a in promotable)
          _ProductCheckTile(
            title: a.title,
            subtitle: a.currentBid > 0
                ? CurrencyUtils.formatInt(a.currentBid.round())
                : CurrencyUtils.formatInt(a.openingBid.round()),
            imageUrl: a.media.previewImageUrl,
            selected: _selected.containsKey(a.id),
            onChanged: () => _toggle(
              PromotionProductSelection(
                targetType: 'auction',
                targetId: a.id,
                title: a.title,
              ),
            ),
          ),
      ],
    );
  }
}

/// One labelled group of candidates with its loading/error/empty state.
class _Section extends StatelessWidget {
  const _Section({
    required this.title,
    required this.children,
    this.loading = false,
    this.hasError = false,
    this.onRetry,
    this.emptyMessage,
  });

  final String title;
  final List<Widget> children;
  final bool loading;
  final bool hasError;
  final VoidCallback? onRetry;
  final String? emptyMessage;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          title,
          style: context.typeRoles.titleCompact.copyWith(
            fontWeight: FontWeight.w700,
          ),
        ),
        const SizedBox(height: AppMetrics.p4),
        if (loading)
          const Padding(
            padding: EdgeInsets.symmetric(vertical: AppMetrics.p16),
            child: Center(child: CircularProgressIndicator()),
          )
        else if (hasError && children.isEmpty) ...[
          Text(
            context.l10n.promotionProductLoadFailed,
            style: context.typeRoles.bodyDense.copyWith(color: scheme.error),
          ),
          if (onRetry != null)
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton(
                onPressed: onRetry,
                child: Text(context.l10n.retryAction),
              ),
            ),
        ] else if (children.isEmpty)
          Text(
            emptyMessage ?? context.l10n.promotionNoProducts,
            style: context.typeRoles.bodyDense.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          )
        else
          ...children,
      ],
    );
  }
}

class _ProductCheckTile extends StatelessWidget {
  const _ProductCheckTile({
    required this.title,
    required this.selected,
    required this.onChanged,
    this.subtitle,
    this.imageUrl,
  });

  final String title;
  final String? subtitle;
  final String? imageUrl;
  final bool selected;
  final VoidCallback onChanged;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return CheckboxListTile(
      contentPadding: EdgeInsets.zero,
      controlAffinity: ListTileControlAffinity.trailing,
      value: selected,
      onChanged: (_) => onChanged(),
      secondary: imageUrl == null
          ? null
          : ClipRRect(
              borderRadius: BorderRadius.circular(AppShape.r8),
              child: AppImage(
                imageUrl: imageUrl!,
                width: 48,
                height: 48,
                fit: BoxFit.cover,
                errorWidget: Container(
                  width: 48,
                  height: 48,
                  color: scheme.surfaceContainerHighest,
                  child: Icon(Icons.image, color: scheme.onSurfaceVariant),
                ),
              ),
            ),
      title: Text(title, maxLines: 2, overflow: TextOverflow.ellipsis),
      subtitle: subtitle == null
          ? null
          : Text(
              subtitle!,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: scheme.onSurfaceVariant),
            ),
    );
  }
}
