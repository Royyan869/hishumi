part of '../screens/checkout_screen_impl.dart';

/// The ONE final-payable projection shared by the order summary and the bottom
/// bar.
///
/// It returns `null` whenever a required cost component is still unavailable,
/// so neither surface can present a number the backend has not produced:
/// - a checkout that binds a payment method at creation has no final payable
///   before the buyer selects a method (the preview total is the PRE-FEE escrow
///   base, not the payable);
/// - without a current preview there is no backend total at all.
///
/// Bid-win binds no method at creation, so its current preview total IS the
/// honest payable (the fee is chosen later at Order Detail).
int? checkoutFinalPayableAmount({
  required PreviewOrderResult? previewResult,
  required PreOrderPaymentMethodOption? selectedOption,
  required bool bindsPaymentMethodAtCreation,
}) {
  if (selectedOption != null) return selectedOption.finalPayableAmount;
  if (!bindsPaymentMethodAtCreation) {
    return previewResult?.totalPayableAmount?.round();
  }
  return null;
}

/// Checkout Bottom Bar — business state only.
///
/// Chrome (surface, separator, padding, Safe Area, keyboard, button height,
/// loading presentation) is owned by [BottomActionBar]. This widget only
/// decides CONTENT: the final payable header and the action label.
///
/// The label/header show the FINAL payable amount for the buyer's selected
/// payment method (backend-computed). Before a method is selected the amount is
/// unknown, so no amount is shown. The reason a checkout is not ready is NOT
/// repeated here: it lives once in the order-summary readiness indicator.
class _CheckoutBottomBar extends StatelessWidget {
  final bool isCreatingOrder;
  final bool isSubmitting;

  /// Readiness of the checkout step (see CheckoutReadiness). This is the single
  /// gate for the primary action: no local value can enable it.
  final bool isReady;

  /// The FINAL payable amount (backend) for the selected method, or null when
  /// no method is selected yet.
  final int? finalPayableAmount;
  final VoidCallback onCreateOrder;

  /// Auction bid-win: winner framing on the CTA. Buy-now uses the regular
  /// purchase label.
  final bool isBidWin;

  const _CheckoutBottomBar({
    required this.isCreatingOrder,
    required this.isSubmitting,
    required this.isReady,
    this.finalPayableAmount,
    required this.onCreateOrder,
    this.isBidWin = false,
  });

  /// Builds the button text based on auction bid-win context.
  String _buildButtonText(BuildContext context) {
    if (finalPayableAmount != null) {
      // The label owns the 'Rp ' prefix so no caller can interpolate a bare
      // number behind it (money authority: formatGroupedAmount).
      final total = CurrencyUtils.formatInt(finalPayableAmount!);

      if (isBidWin) {
        // Winner framing: "Secure Your Victory - Rp X"
        return context.l10n.checkoutSecureWinWithTotal(total);
      }
      // Regular purchase: "Create Order - Rp X"
      return context.l10n.checkoutCreateOrderWithTotal(total);
    }
    return isBidWin
        ? context.l10n.checkoutSecureWin
        : context.l10n.checkoutCreateOrder;
  }

  @override
  Widget build(BuildContext context) {
    // Combine the submission locks with the readiness projection. Checkout's
    // ONLY durable write is order creation; while it is on the wire the CTA is
    // disabled AND spinning, so a buyer cannot double-submit.
    final isDisabled = isSubmitting || isCreatingOrder || !isReady;
    final colorScheme = Theme.of(context).colorScheme;

    return BottomActionBar(
      header: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Text(
            context.l10n.checkoutTotalPayment,
            style: context.typeRoles.bodyDense.copyWith(
              fontWeight: FontWeight.w600,
            ),
          ),
          Text(
            finalPayableAmount != null
                ? CurrencyUtils.formatInt(finalPayableAmount!)
                : context.l10n.checkoutNotAvailable,
            style: context.typeRoles.titleCompact.copyWith(
              fontWeight: FontWeight.bold,
              color: finalPayableAmount != null
                  ? colorScheme.primary
                  : colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
      primary: BottomBarAction(
        label: _buildButtonText(context),
        onPressed: isDisabled ? null : onCreateOrder,
        isLoading: isCreatingOrder,
      ),
    );
  }
}
