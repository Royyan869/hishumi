part of 'order_widgets_impl.dart';

/// Buyer-facing label for the product / winning-bid price.
///
/// Auction winners paid their winning bid; calling it "product price" would be
/// misleading. The value is still the same canonical P (subtotal) snapshot.
String _orderProductPriceLabel(BuildContext context, Order order) {
  return order.source == OrderSource.auction
      ? context.l10n.orderPricingAuctionPriceLabel
      : context.l10n.checkoutProductPriceLabel;
}

/// OrderBuyerPricingCard - Display pricing breakdown for buyer
///
/// Renders ONLY canonical backend pricing (no client-side derivation):
/// - subtotal                  (P)
/// - discountAmount            (D, seller-funded product discount)
/// - shippingCost              (S)
/// - serviceFeeAmount          (F, buyer payment fee; "Akan dihitung server"
///                              when the payment method is not bound yet)
/// - totalPayableAmount        (PD + S + F — the buyer's gross payable)
///
/// Payment fee belongs to the buyer. Seller service fee / commission and
/// seller net earnings are NEVER rendered here.
class OrderBuyerPricingCard extends StatelessWidget {
  final Order order;

  const OrderBuyerPricingCard({super.key, required this.order});

  @override
  Widget build(BuildContext context) {
    return _CommercePricingCard(order: order);
  }
}

/// Commerce pricing card for product / auction / offer orders
class _CommercePricingCard extends StatelessWidget {
  final Order order;

  const _CommercePricingCard({required this.order});

  @override
  Widget build(BuildContext context) {
    final pricing = order.pricing;
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final Color discountColor = context.statusColors.success;
    // The payment fee (F) and gross total are bound at checkout for for-sale /
    // buy-now orders. An auction bid-win order has no method until the winner
    // pays, so F/total are NOT final yet — showing the base as "total" would
    // understate the real obligation.
    final bool paymentSelectionKnown = order.paymentMethodCode != null;

    return OrderSectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.orderPricingDetailTitle,
            style: theme.textTheme.titleMedium?.copyWith(
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 16),
          _PricingRow(
            label: _orderProductPriceLabel(context, order),
            value: AppFormatters.formatCurrency(pricing.subtotal),
          ),
          if (pricing.discountAmount > 0)
            _PricingRow(
              label: context.l10n.checkoutDiscountLabel,
              value:
                  '-${AppFormatters.formatCurrency(pricing.discountAmount)}',
              valueColor: discountColor,
            ),
          if (pricing.shippingCost > 0)
            _PricingRow(
              // Seller tariff is ALL-IN (shipping + packing) — see
              // checkout_order_summary_section.dart for the label contract.
              label: context.l10n.checkoutShippingPackingLabel,
              value: AppFormatters.formatCurrency(pricing.shippingCost),
            ),
          if (paymentSelectionKnown && pricing.serviceFeeAmount != null)
            _PricingRow(
              label: context.l10n.orderServiceFeeLabel,
              value: AppFormatters.formatCurrency(pricing.serviceFeeAmount!),
            )
          else
            _PricingRow(
              label: context.l10n.orderServiceFeeLabel,
              value: context.l10n.orderCalculatedByServer,
              valueColor: colorScheme.onSurfaceVariant,
            ),
          const Divider(height: 24),
          _PricingRow(
            label: context.l10n.checkoutTotalPayment,
            value: paymentSelectionKnown && pricing.totalPayableAmount != null
                ? AppFormatters.formatCurrency(pricing.totalPayableAmount!)
                : context.l10n.orderCalculatedByServer,
            isBold: true,
            valueColor: colorScheme.onSurface,
          ),
        ],
      ),
    );
  }
}

/// OrderSellerPricingCard - Display pricing breakdown for seller
///
/// Renders the seller-side economics only. Payment fee (F) is a buyer cost and
/// is never shown here, never subtracted from seller earnings.
///
///   P  − D  + S  − C  =  Net
///
/// Net is the canonical backend split (PD + S − C) — exactly the amount the
/// ledger credits to SELLER_PAYABLE at release. It is labelled "Pendapatan
/// Bersih" only after completion; before that it is explicitly an estimate, and
/// non-earning terminal orders show no net figure at all.
class OrderSellerPricingCard extends StatelessWidget {
  final Order order;

  const OrderSellerPricingCard({super.key, required this.order});

  @override
  Widget build(BuildContext context) {
    final pricing = order.pricing;
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final bool isCompleted = order.status == OrderStatus.completed;
    final bool hasNoEarnings =
        order.status == OrderStatus.cancelled ||
        order.status == OrderStatus.cancelledTimeout ||
        order.status == OrderStatus.expired ||
        order.status == OrderStatus.refunded;
    final bool isPartiallyRefunded =
        order.status == OrderStatus.partiallyRefunded;

    return OrderSectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.orderSellerEarningsDetailTitle,
            style: theme.textTheme.titleMedium?.copyWith(
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 16),
          _PricingRow(
            label: _orderProductPriceLabel(context, order),
            value: AppFormatters.formatCurrency(pricing.subtotal),
          ),
          if (pricing.discountAmount > 0)
            _PricingRow(
              label: context.l10n.orderPricingSellerDiscount,
              value:
                  '-${AppFormatters.formatCurrency(pricing.discountAmount)}',
              valueColor: context.statusColors.success,
            ),
          if (pricing.shippingCost > 0)
            _PricingRow(
              label: context.l10n.checkoutShippingPackingLabel,
              value: AppFormatters.formatCurrency(pricing.shippingCost),
            ),
          if (pricing.commissionAmount > 0)
            _PricingRow(
              label: context.l10n.orderPricingSellerServiceFee,
              value:
                  '-${AppFormatters.formatCurrency(pricing.commissionAmount)}',
              valueColor: colorScheme.error,
            ),
          const Divider(height: 24),
          if (hasNoEarnings)
            _NetEarningsNote(
              text: context.l10n.orderPricingNetCancelledNote,
            )
          else if (isPartiallyRefunded)
            _NetEarningsNote(
              text: context.l10n.orderPricingNetPartiallyRefundedNote,
            )
          else ...[
            _PricingRow(
              label: isCompleted
                  ? context.l10n.orderPricingNetEarnings
                  : context.l10n.orderPricingEstimatedNetEarnings,
              value: AppFormatters.formatCurrency(pricing.sellerNetAmount),
              isBold: true,
              valueColor: isCompleted
                  ? context.statusColors.success
                  : colorScheme.onSurface,
            ),
            if (!isCompleted) ...[
              const SizedBox(height: 4),
              _NetEarningsNote(
                text: context.l10n.orderPricingNetPendingNote,
              ),
            ],
          ],
        ],
      ),
    );
  }
}

/// Muted explanatory line under the seller net earnings row.
class _NetEarningsNote extends StatelessWidget {
  final String text;

  const _NetEarningsNote({required this.text});

  @override
  Widget build(BuildContext context) {
    return Text(
      text,
      style: Theme.of(context).textTheme.bodySmall?.copyWith(
        color: Theme.of(context).colorScheme.onSurfaceVariant,
      ),
    );
  }
}

/// Pricing row widget for displaying label-value pairs.
///
/// F2 CANONICAL COMPOSITION (Owner decisions: money is never truncated):
/// horizontal `Row` when the single-line label + value provably fit the
/// incoming width, vertical `Column` (label over value) otherwise.
///
/// Width ownership is explicit — the label owns the remainder through
/// `Expanded` (single line, ellipsis backstop; labels are compressible) and
/// the value renders from a bounded `Flexible` slot with `softWrap` and NO
/// ellipsis, so monetary values stay fully visible and can never overflow.
/// The horizontal/vertical decision comes from [LayoutBuilder] constraints +
/// measured single-line text widths — never a hardcoded device breakpoint,
/// never `MediaQuery` width arithmetic, never `IntrinsicWidth`.
bool _fitsOrderLabelValueSingleLine({
  required BuildContext context,
  required double maxWidth,
  required String label,
  required String value,
  required TextStyle? labelStyle,
  required TextStyle? valueStyle,
  required double fixedExtrasWidth,
}) {
  // Unbounded incoming width (never expected inside OrderSectionCard):
  // stack vertically, which is always safe.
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

  // 2px safety margin: TextPainter measurement vs real Row layout can differ
  // by subpixels. Err toward stacking (safe direction), never toward a
  // hairline overflow.
  const double safetyMargin = 2;
  final double required =
      singleLineWidth(label, labelStyle) +
      fixedExtrasWidth +
      singleLineWidth(value, valueStyle) +
      safetyMargin;
  return required <= maxWidth;
}

/// Pricing row widget for displaying label-value pairs
class _PricingRow extends StatelessWidget {
  final String label;
  final String value;
  final bool isBold;
  final Color? valueColor;

  const _PricingRow({
    required this.label,
    required this.value,
    this.isBold = false,
    this.valueColor,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final TextStyle? labelStyle = theme.textTheme.bodyMedium?.copyWith(
      color: colorScheme.onSurfaceVariant,
      fontWeight: isBold ? FontWeight.w600 : FontWeight.normal,
    );
    final TextStyle? valueStyle = theme.textTheme.bodyMedium?.copyWith(
      color: valueColor ?? (isBold ? null : colorScheme.onSurfaceVariant),
      fontWeight: isBold ? FontWeight.w600 : FontWeight.normal,
    );

    return Padding(
      padding: const EdgeInsets.only(bottom: core.AppMetrics.p8),
      child: LayoutBuilder(
        builder: (BuildContext context, BoxConstraints constraints) {
          // Horizontal gap between label and value in the Row branch.
          const double gapWidth = 12;
          final bool fits = _fitsOrderLabelValueSingleLine(
            context: context,
            maxWidth: constraints.maxWidth,
            label: label,
            value: value,
            labelStyle: labelStyle,
            valueStyle: valueStyle,
            fixedExtrasWidth: gapWidth,
          );
          if (fits) {
            return Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(
                  child: Text(
                    label,
                    style: labelStyle,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
                const SizedBox(width: gapWidth),
                Flexible(
                  child: Text(
                    value,
                    style: valueStyle,
                    textAlign: TextAlign.end,
                    // NEVER ellipsis here: monetary values must remain fully
                    // visible. softWrap is a layout backstop only (the fit
                    // check above already proved single-line fit); it wraps
                    // instead of overflowing, never truncates.
                    softWrap: true,
                  ),
                ),
              ],
            );
          }
          // Canonical vertical fallback: label over value, both fully visible.
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(label, style: labelStyle, softWrap: true),
              const SizedBox(height: 4),
              Text(value, style: valueStyle, softWrap: true),
            ],
          );
        },
      ),
    );
  }
}

// =============================================================================
// =============================================================================
