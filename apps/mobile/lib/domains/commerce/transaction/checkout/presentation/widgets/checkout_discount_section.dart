part of '../screens/checkout_screen_impl.dart';

/// Kode Promo — the ONLY promo surface in checkout.
///
/// The section is available as soon as the checkout product context is known.
/// It never waits for an address, shipping quote, or shipping option.
///
/// This section owns the single success presentation. The input field owns
/// validation + errors; the two never duplicate a success card.
class _DiscountSection extends StatelessWidget {
  final String sourceType;
  final String sourceId;
  final int quantity;
  final DiscountValidationResult? appliedResult;
  final ValueChanged<DiscountValidationResult?> onValidationChanged;

  const _DiscountSection({
    required this.sourceType,
    required this.sourceId,
    required this.quantity,
    required this.appliedResult,
    required this.onValidationChanged,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Container(
      key: const Key('checkout-promo-section'),
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: colorScheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: colorScheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.checkoutPromoCodeTitle,
            style: context.typeRoles.titleSection.copyWith(
              fontWeight: FontWeight.bold,
            ),
          ),
          const SizedBox(height: 12),
          DiscountInputField(
            sourceType: sourceType,
            sourceId: sourceId,
            quantity: quantity,
            onValidationChanged: onValidationChanged,
          ),
          if (appliedResult != null && appliedResult!.isValid) ...[
            const SizedBox(height: 12),
            _appliedDiscountCard(context, appliedResult!),
          ],
        ],
      ),
    );
  }

  Widget _appliedDiscountCard(
    BuildContext context,
    DiscountValidationResult result,
  ) {
    final discount = result.discount;
    if (discount == null) return const SizedBox.shrink();
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: context.statusColors.success.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(
          color: context.statusColors.success.withValues(alpha: 0.3),
          width: 1,
        ),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            Icons.check_circle,
            color: context.statusColors.success,
            size: AppIconSize.action,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  context.l10n.checkoutPromoApplied(discount.code),
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: FontWeight.w600,
                    color: context.statusColors.success,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  context.l10n.checkoutDiscountAmount(
                    AppFormatters.formatCurrencyInt(result.discountAmountInt),
                  ),
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  context.l10n.checkoutPriceAfterDiscountAmount(
                    AppFormatters.formatCurrencyInt(
                      result.discountedProductAmount,
                    ),
                  ),
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
