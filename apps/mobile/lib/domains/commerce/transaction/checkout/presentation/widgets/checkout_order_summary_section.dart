part of '../screens/checkout_screen_impl.dart';

/// Display facts the order summary renders for the purchased product.
///
/// Sourced from the sale surface authority of the checkout context: ForSale
/// for for_sale/negotiation, Auction for auction buy-now/bid-win. Checkout
/// never derives product identity itself — it only forwards what the
/// authoritative detail provider returns.
class _SummaryProductDisplay {
  final String title;
  final String? imageUrl;
  final String varietySizeDisplay;

  /// The ForSale inventory model that governs quantity presentation.
  /// Null for Auction, which is always an individual (unique) transaction.
  final ForSaleInventoryModel? inventoryModel;

  /// Sale-surface UNIT price (ForSale.price / Auction buy-now or winning bid).
  /// This is the product-price authority for DISPLAY before a backend preview
  /// exists; it is never used to compute the order total.
  final double? unitPrice;

  const _SummaryProductDisplay({
    required this.title,
    this.imageUrl,
    this.varietySizeDisplay = '',
    this.inventoryModel,
    this.unitPrice,
  });
}

/// Compose Product identity exactly as the canonical Product projection
/// provides it: variety and size only when each value is actually present.
/// No synthetic label is ever substituted for an absent variety/size.
String _formatVarietySize({String? variety, double? sizeCm}) {
  final resolvedVariety = (variety ?? '').trim();
  final resolvedSize = (sizeCm != null && sizeCm > 0)
      ? '${sizeCm.toStringAsFixed(sizeCm % 1 == 0 ? 0 : 1)} cm'
      : null;

  if (resolvedVariety.isEmpty) return resolvedSize ?? '';
  if (resolvedSize == null) return resolvedVariety;
  return '$resolvedVariety · $resolvedSize';
}

_SummaryProductDisplay _summaryDisplayFromForSale(ForSale forSale) {
  return _SummaryProductDisplay(
    title: forSale.title,
    // THE canonical preview rule (proven derivative, else original; else
    // first video poster, else null) — never a raw video file to the decoder.
    imageUrl: forSale.media.previewImageUrl,
    varietySizeDisplay: _formatVarietySize(
      variety: forSale.variety,
      sizeCm: forSale.sizeCm,
    ),
    inventoryModel: forSale.inventoryModel,
    unitPrice: forSale.price,
  );
}

_SummaryProductDisplay _summaryDisplayFromAuction(Auction auction) {
  final koi = auction.koiDetails;
  // Price authority mirrors the backend preview: buy-now uses the buy-now
  // price, a bid-win uses the winning bid (the current bid at settlement).
  final unitPrice =
      (auction.settlementMethod != AuctionSettlementMethod.bidWin &&
          auction.buyNowPrice != null)
      ? auction.buyNowPrice!.toDouble()
      : auction.currentBid.toDouble();
  return _SummaryProductDisplay(
    title: auction.title,
    // THE canonical preview rule (first image's original URL, else the first
    // video poster, else null) — never a raw video file to the decoder.
    imageUrl: auction.media.previewImageUrl,
    varietySizeDisplay: _formatVarietySize(
      variety: koi.variety,
      sizeCm: koi.sizeInCm,
    ),
    unitPrice: unitPrice,
  );
}

/// F5-local fit measure: whether a single-line title + chip pair fits the
/// incoming width. Local copy (no new shared authority).
bool _fitsTitleBadgeSingleLine({
  required BuildContext context,
  required double maxWidth,
  required String title,
  required String badge,
  required TextStyle? titleStyle,
  required TextStyle? badgeStyle,
  required double fixedExtrasWidth,
}) {
  if (!maxWidth.isFinite) {
    return false;
  }
  final TextDirection direction = Directionality.of(context);
  final TextScaler scaler = MediaQuery.textScalerOf(context);

  double singleLineWidth(String text, TextStyle? style) {
    final TextPainter painter = TextPainter(
      text: TextSpan(text: text, style: style),
      textDirection: direction,
      textScaler: scaler,
      maxLines: 1,
    )..layout();
    return painter.width;
  }

  const double safetyMargin = 2;
  return singleLineWidth(title, titleStyle) +
          fixedExtrasWidth +
          singleLineWidth(badge, badgeStyle) +
          safetyMargin <=
      maxWidth;
}

/// Product Summary Section — establishes WHAT is being bought and the base
/// price facts. The full calculation lives in the bottom payment summary.
class _ProductSummarySection extends ConsumerWidget {
  /// Sale-surface id of this checkout context: the for-sale id for for_sale /
  /// negotiation, the AUCTION id for auction buy-now/bid-win.
  final String forSaleId;
  final bool isAuctionCheckout;

  /// The quantity the buyer is checking out. The inventory model decides
  /// whether this value is used: unique listings and Auction are clamped to 1
  /// by the summary, while an inventory listing follows the selector.
  final int quantity;

  /// The CURRENT backend preview, if any. Its `subtotal` is the product value
  /// BEFORE discount (P) and is the authoritative subtotal once available.
  final PreviewOrderResult? previewResult;

  /// Negotiation checkout: the sale-surface list price is NOT the transaction
  /// price (the agreed deal price is backend-owned), so no price is shown
  /// before a preview.
  final bool isNegotiationCheckout;

  const _ProductSummarySection({
    required this.forSaleId,
    this.isAuctionCheckout = false,
    this.quantity = 1,
    this.previewResult,
    this.isNegotiationCheckout = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final Widget child;
    if (isAuctionCheckout) {
      final auctionAsync = ref.watch(auctionDetailProvider(forSaleId));
      child = auctionAsync.when(
        data: (auction) {
          if (auction == null) return const SizedBox.shrink();
          return _buildBody(context, _summaryDisplayFromAuction(auction));
        },
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, stackTrace) => const SizedBox.shrink(),
      );
    } else {
      final forSaleAsync = ref.watch(forSaleDetailProvider(forSaleId));
      child = forSaleAsync.when(
        data: (forSale) {
          if (forSale == null) return const SizedBox.shrink();
          return _buildBody(context, _summaryDisplayFromForSale(forSale));
        },
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, stackTrace) => const SizedBox.shrink(),
      );
    }
    return child;
  }

  Widget _buildBody(BuildContext context, _SummaryProductDisplay product) {
    return _OrderSummaryPost(
      product: product,
      previewResult: previewResult,
      title: context.l10n.checkoutProductSectionTitle,
      showProductInfo: true,
      showPriceBreakdown: false,
      isAuctionCheckout: isAuctionCheckout,
      quantity: quantity,
      isNegotiationCheckout: isNegotiationCheckout,
    );
  }
}

/// Payment Summary Section — the ONE complete calculation surface, placed at
/// the bottom immediately before the sticky action bar.
class _PaymentSummarySection extends ConsumerWidget {
  final String forSaleId;
  final bool isAuctionCheckout;
  final PreviewOrderResult? previewResult;
  final CheckoutReadiness readiness;
  final VoidCallback onRefreshPricing;
  final PreOrderPaymentPricing? preOrderPricing;
  final String? selectedMethodCode;
  final bool bindsPaymentMethodAtCreation;
  final int quantity;
  final bool isNegotiationCheckout;
  final bool suppressShippingPrerequisite;
  final DiscountValidationResult? appliedDiscount;

  const _PaymentSummarySection({
    required this.forSaleId,
    required this.isAuctionCheckout,
    this.previewResult,
    required this.readiness,
    required this.onRefreshPricing,
    this.preOrderPricing,
    this.selectedMethodCode,
    this.bindsPaymentMethodAtCreation = true,
    this.quantity = 1,
    this.isNegotiationCheckout = false,
    this.suppressShippingPrerequisite = false,
    this.appliedDiscount,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final Widget child;
    if (isAuctionCheckout) {
      final auctionAsync = ref.watch(auctionDetailProvider(forSaleId));
      child = auctionAsync.when(
        data: (auction) => auction == null
            ? const SizedBox.shrink()
            : _buildBody(context, _summaryDisplayFromAuction(auction)),
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, stackTrace) => const SizedBox.shrink(),
      );
    } else {
      final forSaleAsync = ref.watch(forSaleDetailProvider(forSaleId));
      child = forSaleAsync.when(
        data: (forSale) => forSale == null
            ? const SizedBox.shrink()
            : _buildBody(context, _summaryDisplayFromForSale(forSale)),
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, stackTrace) => const SizedBox.shrink(),
      );
    }
    return child;
  }

  Widget _buildBody(BuildContext context, _SummaryProductDisplay product) {
    return Column(
      key: const Key('checkout-payment-summary-section'),
      children: [
        _TokenValidityIndicator(
          readiness: readiness,
          onRefresh: onRefreshPricing,
          suppressShippingPrerequisite: suppressShippingPrerequisite,
        ),
        const SizedBox(height: 16),
        _OrderSummaryPost(
          product: product,
          title: context.l10n.checkoutPaymentSummaryTitle,
          showProductInfo: false,
          showPriceBreakdown: true,
          previewResult: previewResult,
          isAuctionCheckout: isAuctionCheckout,
          preOrderPricing: preOrderPricing,
          selectedMethodCode: selectedMethodCode,
          bindsPaymentMethodAtCreation: bindsPaymentMethodAtCreation,
          quantity: quantity,
          isNegotiationCheckout: isNegotiationCheckout,
          appliedDiscount: appliedDiscount,
        ),
      ],
    );
  }
}

/// Pricing readiness indicator: truthful per-state copy + refresh affordance.
class _TokenValidityIndicator extends StatelessWidget {
  final CheckoutReadiness readiness;
  final VoidCallback onRefresh;

  /// When the shipping section already explains (empty delivery options), the
  /// "select shipping" prerequisite is not repeated here — that section is the
  /// single location for this state.
  final bool suppressShippingPrerequisite;

  const _TokenValidityIndicator({
    required this.readiness,
    required this.onRefresh,
    this.suppressShippingPrerequisite = false,
  });

  /// No current preview yet, but every prerequisite is satisfied.
  Widget _buildLoading(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Row(
        children: [
          const SizedBox(
            width: 16,
            height: 16,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Text(
              checkoutReadinessMessage(context.l10n, readiness),
              style: context.typeRoles.bodyDense.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        ],
      ),
    );
  }

  /// A checkout prerequisite is missing — the buyer can act on this.
  Widget _buildPrerequisite(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: colorScheme.secondary.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(
          color: colorScheme.secondary.withValues(alpha: 0.25),
        ),
      ),
      child: Row(
        children: [
          Icon(
            Icons.info_outline,
            color: colorScheme.secondary,
            size: AppIconSize.action,
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  checkoutReadinessTitle(context.l10n, readiness),
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: FontWeight.bold,
                    color: colorScheme.secondary,
                  ),
                ),
                Text(
                  checkoutReadinessMessage(context.l10n, readiness),
                  style: context.typeRoles.bodyDense.copyWith(
                    color: colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  /// The applied preview cannot be used: it failed, is stale, or expired.
  Widget _buildRefreshRequired(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final isExpired = readiness == CheckoutReadiness.expired;
    // Expiry is an error condition (canonical `error` role); every other
    // not-ready reason is a business warning, which HiShumi models as its own
    // status colour rather than a Material role.
    final accent = isExpired ? colorScheme.error : context.statusColors.warning;
    final icon = isExpired
        ? Icons.timer_off_outlined
        : Icons.warning_amber_outlined;

    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: accent.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(color: accent),
      ),
      child: Row(
        children: [
          Icon(icon, color: accent, size: AppIconSize.action),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  checkoutReadinessTitle(context.l10n, readiness),
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: FontWeight.bold,
                    color: accent,
                  ),
                ),
                Text(
                  checkoutReadinessMessage(context.l10n, readiness),
                  style: context.typeRoles.bodyDense.copyWith(
                    color: colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
          ElevatedButton(
            onPressed: onRefresh,
            style: ElevatedButton.styleFrom(
              backgroundColor: accent,
              padding: const EdgeInsets.symmetric(
                horizontal: AppMetrics.p16,
                vertical: AppMetrics.p8,
              ),
              textStyle: Theme.of(context).textTheme.labelLarge,
            ),
            child: Text(context.l10n.checkoutRefreshAction),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    switch (readiness) {
      case CheckoutReadiness.ready:
        // Price locked: NO manual refresh affordance. Convergence is automatic
        // (input changes auto-preview; near-expiry auto-regenerates).
        return const SizedBox.shrink();
      case CheckoutReadiness.loading:
      case CheckoutReadiness.loadingPaymentMethods:
        return _buildLoading(context);
      case CheckoutReadiness.missingProduct:
      case CheckoutReadiness.missingAddress:
      case CheckoutReadiness.missingRecipientName:
      case CheckoutReadiness.missingRecipientPhone:
      case CheckoutReadiness.invalidRecipientPhone:
      case CheckoutReadiness.missingPaymentMethod:
      case CheckoutReadiness.shippingQuoteUnavailable:
      case CheckoutReadiness.shippingQuoteAddressMismatch:
        return _buildPrerequisite(context);
      case CheckoutReadiness.missingShipping:
        // Empty delivery options (no selectable shipping) are explained by the
        // shipping section itself; do not repeat an impossible instruction here.
        if (suppressShippingPrerequisite) return const SizedBox.shrink();
        return _buildPrerequisite(context);
      case CheckoutReadiness.error:
      case CheckoutReadiness.stale:
      case CheckoutReadiness.expired:
      case CheckoutReadiness.paymentMethodsError:
      case CheckoutReadiness.paymentMethodsUnavailable:
        return _buildRefreshRequired(context);
    }
  }
}

class _OrderSummaryPost extends StatelessWidget {
  final _SummaryProductDisplay product;
  final PreviewOrderResult? previewResult;
  final bool isAuctionCheckout;
  final PreOrderPaymentPricing? preOrderPricing;
  final String? selectedMethodCode;
  final bool bindsPaymentMethodAtCreation;
  final int quantity;
  final bool isNegotiationCheckout;
  final DiscountValidationResult? appliedDiscount;
  final String title;
  final bool showProductInfo;
  final bool showPriceBreakdown;

  const _OrderSummaryPost({
    required this.product,
    this.previewResult,
    this.isAuctionCheckout = false,
    this.preOrderPricing,
    this.selectedMethodCode,
    this.bindsPaymentMethodAtCreation = true,
    this.quantity = 1,
    this.isNegotiationCheckout = false,
    this.appliedDiscount,
    required this.title,
    this.showProductInfo = true,
    this.showPriceBreakdown = true,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    // INVENTORY MODEL IS THE QUANTITY AUTHORITY. A unique listing (and every
    // Auction) is one individual item even if a stray caller passes a larger
    // quantity; only an inventory listing carries a buyer-selected quantity.
    // The model is NEVER inferred from the quantity value.
    final effectiveQuantity =
        product.inventoryModel == ForSaleInventoryModel.inventory
        ? quantity
        : 1;

    final varietySizeDisplay = product.varietySizeDisplay;

    // All ORDER money is BACKEND AUTHORITY. The escrow base comes from the
    // applied preview; the buyer fee and FINAL payable come from the selected
    // method in the pre-order pricing response.
    //
    // The PRODUCT PRICE row is separate from ongkir/total: with a preview it is
    // the backend snapshot subtotal (so it can never contradict the preview);
    // without a preview it falls back to the sale-surface unit price × quantity
    // for the unambiguous contexts (for_sale + auction). Negotiation shows no
    // number before a preview — the agreed deal price is a backend fact.
    final hasPricing = previewResult != null;
    final applied = appliedDiscount;
    final hasApplied = applied != null && applied.isValid;
    final fallbackAmount =
        (!hasPricing && !isNegotiationCheckout && product.unitPrice != null)
        ? product.unitPrice! * effectiveQuantity
        : null;
    // Backend values win whenever a fresh preview exists. Before a preview, an
    // already validated promo carries the backend-resolved P/D/PD for the
    // CURRENT quantity (the input revalidates whenever quantity changes).
    final productAmount = hasPricing
        ? previewResult!.subtotal
        : hasApplied
        ? applied.subtotal.toDouble()
        : fallbackAmount;
    final discountAmount = hasPricing
        ? previewResult!.discountAmount
        : hasApplied
        ? applied.discountAmount
        : 0.0;
    final discountedProductAmount = hasPricing
        ? previewResult!.discountedProductAmount
        : hasApplied
        ? applied.discountedProductAmount.toDouble()
        : null;
    final hasDiscount = discountAmount > 0 && discountedProductAmount != null;
    // PRODUCT CARD FACTS: unit price / quantity / PRE-DISCOUNT subtotal (P).
    // They read the SAME `productAmount` as the summary, so the card can never
    // drift to the post-discount value and P always equals the summary's P.
    // A zero/absent amount is an unavailable fact, never a valid price.
    final cardSubtotal = (productAmount != null && productAmount > 0)
        ? productAmount
        : null;
    final cardUnitPrice = (cardSubtotal != null && effectiveQuantity > 0)
        ? cardSubtotal / effectiveQuantity
        : null;
    final selectedOption = preOrderPricing?.optionFor(selectedMethodCode);
    // Null while the fee is unknown: never substitute a fabricated 0.
    final serviceFee = selectedOption?.buyerPaymentFeeAmount.toDouble();
    // The SAME projection the bottom bar uses, so the summary and the action
    // can never claim different totals.
    final finalPayableAmount = checkoutFinalPayableAmount(
      previewResult: previewResult,
      selectedOption: selectedOption,
      bindsPaymentMethodAtCreation: bindsPaymentMethodAtCreation,
    );

    // SHIPPING MODE INDICATOR: Determine shipping label based on mode
    // - "quote": Manual shipping quote from seller (fixed price)
    // - "standard": Standard forSale shipping options
    //
    // **DEFENSIVE GUARD:** Source of truth is previewResult.shippingMode (backend snapshot)
    // - UI uses snapshot mode, NOT widget.shippingQuoteId param
    // - Ensures correct behavior even with deep link/refresh (param may be lost)
    // - Backend validates quote availability and returns authoritative mode
    final shippingMode = hasPricing ? previewResult!.shippingMode : 'standard';
    final isUsingQuote = shippingMode == 'quote';
    // BUSINESS TRUTH: the seller tariff is ALL-IN (shipping + packing).
    // Buyer-facing surfaces must label it "Ongkir + Packing", never bare
    // "Ongkir", so no cost feels hidden.
    final shippingLabel = isUsingQuote
        ? context.l10n.checkoutShippingPackingQuoteLabel
        : context.l10n.checkoutShippingPackingLabel;

    // **DEFENSIVE ASSERT:** Ensure quote mode state is valid
    // - Verifies snapshot mode is either 'quote' or 'standard'
    // - In debug builds, this will alert developers to unexpected backend responses
    assert(
      !hasPricing || const ['quote', 'standard'].contains(shippingMode),
      'Invalid shipping mode: "$shippingMode". Expected "quote" or "standard". '
      'Backend preview returned unexpected value.',
    );

    return Container(
      key: showProductInfo
          ? const Key('checkout-product-section')
          : const Key('checkout-payment-summary-card'),
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: colorScheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: colorScheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // F5 header (adaptive): section title + auction chip share one row
          // when the single-line pair fits, else the title stacks over the
          // intact chip.
          LayoutBuilder(
            builder: (BuildContext context, BoxConstraints constraints) {
              final TextStyle titleStyle = context.typeRoles.titleSection
                  .copyWith(fontWeight: FontWeight.bold);
              final TextStyle chipStyle = context.typeRoles.labelMicro.copyWith(
                fontWeight: FontWeight.bold,
              );
              final bool fits =
                  !isAuctionCheckout ||
                  _fitsTitleBadgeSingleLine(
                    context: context,
                    maxWidth: constraints.maxWidth,
                    title: title,
                    badge: context.l10n.checkoutAuctionBadge,
                    titleStyle: titleStyle,
                    badgeStyle: chipStyle,
                    fixedExtrasWidth:
                        8 + AppMetrics.p8 * 2 + AppIconSize.inlineGlyph + 3,
                  );
              if (fits) {
                return Row(
                  children: [
                    Text(
                      title,
                      style: context.typeRoles.titleSection.copyWith(
                        fontWeight: FontWeight.bold,
                      ),
                    ),
                    const SizedBox(width: 8),
                    // Auction badge - shows this is an auction-derived order
                    if (isAuctionCheckout)
                      Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: AppMetrics.p8,
                          vertical: AppMetrics.p4,
                        ),
                        decoration: BoxDecoration(
                          color: context.statusColors.success.withValues(
                            alpha: 0.15,
                          ),
                          borderRadius: BorderRadius.circular(AppShape.r4),
                          border: Border.all(
                            color: context.statusColors.success.withValues(
                              alpha: 0.4,
                            ),
                            width: 1,
                          ),
                        ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Icon(
                              Icons.emoji_events,
                              size: AppIconSize.inlineGlyph,
                              color: context.statusColors.success,
                            ),
                            const SizedBox(width: 3),
                            Text(
                              context.l10n.checkoutAuctionBadge,
                              style: context.typeRoles.labelMicro.copyWith(
                                fontWeight: FontWeight.bold,
                                color: context.statusColors.success,
                              ),
                            ),
                          ],
                        ),
                      ),
                  ],
                );
              }
              return Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    title,
                    style: context.typeRoles.titleSection.copyWith(
                      fontWeight: FontWeight.bold,
                    ),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                  // Auction badge - shows this is an auction-derived order
                  if (isAuctionCheckout) ...[
                    const SizedBox(height: 4),
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: AppMetrics.p8,
                        vertical: AppMetrics.p4,
                      ),
                      decoration: BoxDecoration(
                        color: context.statusColors.success.withValues(
                          alpha: 0.15,
                        ),
                        borderRadius: BorderRadius.circular(AppShape.r4),
                        border: Border.all(
                          color: context.statusColors.success.withValues(
                            alpha: 0.4,
                          ),
                          width: 1,
                        ),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(
                            Icons.emoji_events,
                            size: AppIconSize.inlineGlyph,
                            color: context.statusColors.success,
                          ),
                          const SizedBox(width: 3),
                          Text(
                            context.l10n.checkoutAuctionBadge,
                            style: context.typeRoles.labelMicro.copyWith(
                              fontWeight: FontWeight.bold,
                              color: context.statusColors.success,
                            ),
                            softWrap: true,
                          ),
                        ],
                      ),
                    ),
                  ],
                ],
              );
            },
          ),
          const SizedBox(height: 12),

          // Product Info — only in the product section.
          if (showProductInfo) ...[
            Row(
              children: [
                // Product Image
                if (product.imageUrl != null)
                  ClipRRect(
                    borderRadius: BorderRadius.circular(AppShape.r8),
                    child: AppImage(
                      imageUrl: product.imageUrl!,
                      width: 60,
                      height: 60,
                      fit: BoxFit.cover,
                      backgroundColor: colorScheme.surfaceContainerHighest,
                      errorWidget: Container(
                        width: 60,
                        height: 60,
                        color: colorScheme.surfaceContainerHighest,
                        child: const Icon(Icons.image),
                      ),
                    ),
                  ),
                const SizedBox(width: 12),

                // Product Details
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        product.title,
                        style: context.typeRoles.titleCompact.copyWith(
                          fontWeight: FontWeight.w600,
                        ),
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                      ),
                      const SizedBox(height: 4),
                      if (varietySizeDisplay.isNotEmpty)
                        Text(
                          varietySizeDisplay,
                          style: context.typeRoles.labelMicro.copyWith(
                            color: colorScheme.onSurfaceVariant,
                          ),
                        ),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 12),
            const Divider(height: 1),
            const SizedBox(height: 12),

            // PRODUCT PRICE FACT (never the order total).
            // Inventory keeps the SKU-style breakdown below; a unique listing
            // and Auction are one individual item, so only the price fact is
            // shown — no quantity row and no unit/subtotal table.
            if (product.inventoryModel != ForSaleInventoryModel.inventory) ...[
              if (cardUnitPrice != null)
                _PriceRow(context.l10n.checkoutPriceLabel, 1, cardUnitPrice)
              else
                _SummaryStatusRow(
                  context.l10n.checkoutPriceLabel,
                  context.l10n.checkoutPriceUndetermined,
                ),
            ] else ...[
              // PRODUCT MONEY FACTS (never the order total).
              // Subtotal is P (before discount) — the same amount the payment
              // summary's "Harga Produk" row shows. Discount rows stay in the
              // summary only.
              if (cardUnitPrice != null)
                _PriceRow(context.l10n.checkoutUnitPriceLabel, 1, cardUnitPrice)
              else
                _SummaryStatusRow(
                  context.l10n.checkoutUnitPriceLabel,
                  context.l10n.checkoutPriceUndetermined,
                ),
              const SizedBox(height: 8),
              _SummaryStatusRow(
                context.l10n.checkoutQuantityLabel,
                '$effectiveQuantity',
              ),
              const SizedBox(height: 8),
              if (cardSubtotal != null)
                _PriceRow(
                  context.l10n.checkoutProductSubtotalLabel,
                  1,
                  cardSubtotal,
                )
              else
                _SummaryStatusRow(
                  context.l10n.checkoutProductSubtotalLabel,
                  context.l10n.checkoutPriceUndetermined,
                ),
            ],
          ],

          // Price Breakdown — only in the bottom payment summary.
          if (showPriceBreakdown) ...[
            _PriceGroupLabel(context.l10n.checkoutProductSectionTitle),
            const SizedBox(height: 8),
            if (productAmount != null)
              _PriceRow(
                context.l10n.checkoutProductPriceLabel,
                1,
                productAmount,
              )
            else
              _SummaryStatusRow(
                context.l10n.checkoutProductPriceLabel,
                context.l10n.checkoutPriceUndetermined,
              ),
            if (hasDiscount) ...[
              const SizedBox(height: 8),
              _DiscountPriceRow(discountAmount),
              const SizedBox(height: 8),
              _PriceRow(
                context.l10n.checkoutPriceAfterDiscountLabel,
                1,
                discountedProductAmount,
              ),
            ],
            const SizedBox(height: 12),
            _PriceGroupLabel(context.l10n.shipping),
            const SizedBox(height: 8),
            if (hasPricing)
              _PriceRow(shippingLabel, 1, previewResult!.shippingCost)
            else
              _SummaryStatusRow(
                shippingLabel,
                context.l10n.checkoutAwaitingConfirmation,
              ),
            const SizedBox(height: 12),
            _PriceGroupLabel(context.l10n.payments),
            const SizedBox(height: 8),
            if (serviceFee != null)
              _PriceRow(context.l10n.checkoutServiceFeeLabel, 1, serviceFee)
            else
              _SummaryStatusRow(context.l10n.checkoutServiceFeeLabel, '—'),
            const SizedBox(height: 12),
            const Divider(),
            const SizedBox(height: 12),
            if (finalPayableAmount != null)
              _PriceRow(
                context.l10n.checkoutTotalPayment,
                1,
                finalPayableAmount.toDouble(),
                isTotal: true,
              )
            else
              _SummaryStatusRow(
                context.l10n.checkoutTotalPayment,
                context.l10n.checkoutNotAvailable,
                isTotal: true,
              ),
          ],
        ],
      ),
    );
  }
}

/// Small group label inside the payment summary.
class _PriceGroupLabel extends StatelessWidget {
  final String label;

  const _PriceGroupLabel(this.label);

  @override
  Widget build(BuildContext context) {
    return Text(
      label,
      style: context.typeRoles.labelMicro.copyWith(
        color: Theme.of(context).colorScheme.onSurfaceVariant,
        fontWeight: FontWeight.w600,
      ),
    );
  }
}

/// Discount row. The amount is backend-authoritative; the UI only formats it.
class _DiscountPriceRow extends StatelessWidget {
  final double amount;

  const _DiscountPriceRow(this.amount);

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        Expanded(
          child: Text(
            context.l10n.checkoutDiscountLabel,
            style: context.typeRoles.bodyDense,
          ),
        ),
        Text(
          '-${AppFormatters.formatCurrency(amount)}',
          style: context.typeRoles.titleCompact.copyWith(
            fontWeight: FontWeight.w600,
            color: context.statusColors.success,
          ),
        ),
      ],
    );
  }
}

/// Single pricing row in the checkout breakdown.
///
/// Amounts come from the backend. The UI never derives a discount or a total.
class _PriceRow extends StatelessWidget {
  final String label;
  final int quantity;
  final double price;
  final bool isTotal;

  const _PriceRow(
    this.label,
    this.quantity,
    this.price, {
    this.isTotal = false,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final total = quantity * price;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        Row(
          mainAxisAlignment: MainAxisAlignment.spaceBetween,
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    label,
                    style:
                        (isTotal
                                ? context.typeRoles.titleCompact
                                : context.typeRoles.bodyDense)
                            .copyWith(
                              fontWeight: isTotal
                                  ? FontWeight.bold
                                  : FontWeight.normal,
                              color: isTotal ? colorScheme.primary : null,
                            ),
                  ),
                ],
              ),
            ),
            Text(
              AppFormatters.formatCurrency(total),
              style:
                  (isTotal
                          ? context.typeRoles.titleSection
                          : context.typeRoles.titleCompact)
                      .copyWith(
                        fontWeight: isTotal ? FontWeight.bold : FontWeight.w600,
                        color: isTotal ? colorScheme.primary : null,
                      ),
            ),
          ],
        ),
      ],
    );
  }
}

/// Label + non-monetary status value row (e.g. "Belum ditentukan"). Used where
/// a money row would otherwise have to print a fabricated `0`; it deliberately
/// renders text, never a currency amount.
class _SummaryStatusRow extends StatelessWidget {
  final String label;
  final String value;
  final bool isTotal;

  const _SummaryStatusRow(this.label, this.value, {this.isTotal = false});

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        Expanded(
          child: Text(
            label,
            style:
                (isTotal
                        ? context.typeRoles.titleCompact
                        : context.typeRoles.bodyDense)
                    .copyWith(
                      fontWeight: isTotal ? FontWeight.bold : null,
                      color: isTotal ? colorScheme.primary : null,
                    ),
          ),
        ),
        Text(
          value,
          style: context.typeRoles.titleCompact.copyWith(
            fontWeight: FontWeight.w600,
            color: isTotal ? colorScheme.primary : colorScheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}
