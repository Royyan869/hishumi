part of '../screens/checkout_screen_impl.dart';

/// The ONE transport-type icon mapping for the shipping-option presentation.
///
/// The icon is derived ONLY from the authoritative seller-authored
/// `transport_type` carried by the delivery option. `custom` (and any value
/// the canonical vocabulary does not recognise) gets a neutral package glyph:
/// the UI must never guess a transport mode it does not actually know.
IconData _shippingTransportIcon(String rawTransportType) {
  switch (ShippingType.fromString(rawTransportType)) {
    case ShippingType.train:
      return Icons.train;
    case ShippingType.bus:
      return Icons.directions_bus;
    case ShippingType.travel:
      return Icons.airport_shuttle;
    case ShippingType.plane:
      return Icons.flight;
    case ShippingType.custom:
    case null:
      return Icons.inventory_2_outlined;
  }
}

/// The user-facing TRANSPORT LABEL for the shipping-option presentation.
///
/// Derived ONLY from the authoritative seller-authored `transport_type`.
/// `custom` means the seller did not choose a concrete transport mode, and an
/// unrecognised value is equally unknown — both render NO type label rather
/// than guessing or inventing one.
String? _shippingTransportLabel(BuildContext context, String rawTransportType) {
  final type = ShippingType.fromString(rawTransportType);
  if (type == null || type == ShippingType.custom) return null;
  return transportLabel(context.l10n, type.name);
}

/// Shipping Option Picker Section — selects standard shipping option for direct buy
class _ShippingSetupPickerSection extends StatelessWidget {
  final List<DeliveryOption> deliveryOptions;
  final bool productConfigured;
  final String? selectedOptionId;
  final bool isLoading;
  final bool hasAddress;
  final ValueChanged<String> onSelected;

  /// Canonical "contact seller" channel — the SAME `_openChatWithSeller`
  /// helper the uncovered-area dialog uses. The picker owns no chat logic of
  /// its own; null hides the CTA.
  final VoidCallback? onContactSeller;

  /// Truthful request failure of the delivery check. Distinguishes a failed
  /// request from a legitimate empty result (seller configured nothing / buyer
  /// outside coverage): it renders an error affordance, never the empty state.
  final String? errorMessage;

  /// Retries the delivery check (the caller's single `_loadDeliveryOptions`).
  final VoidCallback? onRetry;

  const _ShippingSetupPickerSection({
    super.key,
    required this.deliveryOptions,
    required this.productConfigured,
    required this.selectedOptionId,
    required this.isLoading,
    required this.hasAddress,
    required this.onSelected,
    this.onContactSeller,
    this.errorMessage,
    this.onRetry,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Container(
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
            context.l10n.shippingSetupTitle,
            style: context.typeRoles.titleSection.copyWith(
              fontWeight: FontWeight.bold,
            ),
          ),
          const SizedBox(height: 12),
          if (!hasAddress)
            Text(
              context.l10n.checkoutSelectAddressFirst,
              style: TextStyle(color: colorScheme.onSurfaceVariant),
            )
          else if (isLoading)
            const Center(child: CircularProgressIndicator())
          else if (errorMessage != null)
            // Request FAILURE (network/server): NOT the business empty state.
            Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  context.l10n.checkoutShippingLoadFailedTitle,
                  style: TextStyle(
                    color: colorScheme.error,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  context.l10n.checkoutCheckConnection,
                  style: TextStyle(color: colorScheme.onSurfaceVariant),
                ),
                if (onRetry != null) ...[
                  const SizedBox(height: 12),
                  OutlinedButton.icon(
                    onPressed: onRetry,
                    icon: const Icon(Icons.refresh),
                    label: Text(context.l10n.tryAgain),
                  ),
                ],
              ],
            )
          else if (deliveryOptions.isEmpty)
            // Empty state is a DEAD END without an exit: the primary action
            // stays disabled (no shipping selection → no preview), so the
            // buyer must be able to reach the seller from here — not only
            // after a failed order creation.
            Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  productConfigured
                      ? context.l10n.checkoutAddressOutOfCoverage
                      : context.l10n.checkoutSellerNoShipping,
                  style: TextStyle(color: colorScheme.onSurfaceVariant),
                ),
                if (onContactSeller != null) ...[
                  const SizedBox(height: 8),
                  Text(
                    productConfigured
                        ? context.l10n.checkoutContactSellerOutOfCoverage
                        : context.l10n.checkoutContactSellerNoShipping,
                    style: TextStyle(color: colorScheme.onSurfaceVariant),
                  ),
                  const SizedBox(height: 12),
                  ElevatedButton.icon(
                    onPressed: onContactSeller,
                    icon: const Icon(Icons.local_shipping_outlined),
                    label: Text(context.l10n.contactSeller),
                  ),
                ],
              ],
            )
          else
            RadioGroup<String>(
              groupValue: selectedOptionId,
              onChanged: (v) => onSelected(v!),
              child: Column(
                children: deliveryOptions.map((option) {
                  final transportTypeLabel = _shippingTransportLabel(
                    context,
                    option.type,
                  );
                  return RadioListTile<String>(
                    value: option.shippingSetupId,
                    // Transport icon comes from the authoritative
                    // `transport_type`; an unknown/custom mode renders the
                    // neutral package glyph (never a guessed transport).
                    // The icon leads and the selection control trails, so
                    // the row reads: icon → type label → service name →
                    // cost → selected indicator.
                    secondary: Icon(
                      _shippingTransportIcon(option.type),
                      color: colorScheme.onSurfaceVariant,
                    ),
                    controlAffinity: ListTileControlAffinity.trailing,
                    // Type and service name are SEPARATE fields: the
                    // label is the backend `transport_type`, the name is
                    // the seller-authored `name`. They are never merged
                    // into one invented string.
                    title: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        if (transportTypeLabel != null) ...[
                          Text(
                            transportTypeLabel,
                            style: context.typeRoles.labelMicro.copyWith(
                              color: colorScheme.onSurfaceVariant,
                              fontWeight: FontWeight.w500,
                            ),
                          ),
                          const SizedBox(height: AppMetrics.p4),
                        ],
                        Text(
                          option.displayName,
                          style: context.typeRoles.titleCompact.copyWith(
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                      ],
                    ),
                    subtitle: Text(AppFormatters.formatCurrency(option.rate)),
                    // Selection colour is the canonical theme default
                    // (`colorScheme.primary`); no local override.
                    selected: option.shippingSetupId == selectedOptionId,
                    contentPadding: EdgeInsets.zero,
                  );
                }).toList(),
              ),
            ),
        ],
      ),
    );
  }
}

/// Token-bound shipping-quote card.
///
/// Renders ONLY the quote projection carried by the applied pricing token
/// (`shipping_quote` in the preview response), so the buyer sees exactly the
/// offer the order will consume. It never reads the chat card or recomputes
/// quote lifecycle; `checkoutUsable` is the server's answer.
class _ShippingQuoteSection extends StatelessWidget {
  final ShippingQuoteInfo quote;

  /// Whether the selected address province/city matches the quote lock.
  final bool addressMatches;
  final String? selectedAddressLabel;

  const _ShippingQuoteSection({
    required this.quote,
    required this.addressMatches,
    this.selectedAddressLabel,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final transport =
        ShippingType.fromString(quote.transportType) ?? ShippingType.custom;

    return Container(
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: colorScheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: colorScheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.local_shipping_outlined,
                size: AppIconSize.action,
                color: colorScheme.primary,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  context.l10n.checkoutShippingQuoteTitle,
                  style: context.typeRoles.titleSection.copyWith(
                    fontWeight: FontWeight.bold,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          _quoteDetailRow(
            context,
            context.l10n.checkoutTransportLabel,
            '${transport.emoji} ${transportLabel(context.l10n, transport.name)}',
          ),
          if (quote.courierName.trim().isNotEmpty) ...[
            const SizedBox(height: 6),
            _quoteDetailRow(
              context,
              context.l10n.checkoutCourierLabel,
              quote.courierName,
            ),
          ],
          if (quote.destinationLabel != null) ...[
            const SizedBox(height: 6),
            _quoteDetailRow(
              context,
              context.l10n.checkoutDestinationLabel,
              quote.destinationLabel!,
            ),
          ],
          const SizedBox(height: 6),
          _quoteDetailRow(
            context,
            context.l10n.checkoutShippingPackingLabel,
            AppFormatters.formatCurrency(quote.cost.toDouble()),
          ),
          if (quote.expiresAt != null) ...[
            const SizedBox(height: 6),
            _quoteDetailRow(
              context,
              context.l10n.checkoutValidUntil,
              context.formatters.formatDateTime(quote.expiresAt!.toLocal()),
            ),
          ],
          if (!quote.checkoutUsable) ...[
            const SizedBox(height: 12),
            _quoteWarning(context, context.l10n.checkoutQuoteExpired),
          ] else if (!addressMatches) ...[
            const SizedBox(height: 12),
            _quoteWarning(
              context,
              context.l10n.checkoutQuoteAddressMismatch(
                selectedAddressLabel == null ? '' : ' ($selectedAddressLabel)',
                quote.destinationLabel == null
                    ? ''
                    : ' (${quote.destinationLabel})',
              ),
            ),
          ],
        ],
      ),
    );
  }

  Widget _quoteDetailRow(BuildContext context, String label, String value) {
    final colorScheme = Theme.of(context).colorScheme;
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          label,
          style: context.typeRoles.labelMicro.copyWith(
            color: colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(width: AppMetrics.p8),
        Expanded(
          child: Text(
            value,
            textAlign: TextAlign.right,
            style: context.typeRoles.labelMicro.copyWith(
              color: colorScheme.onSurface,
              fontWeight: FontWeight.w500,
            ),
          ),
        ),
      ],
    );
  }

  Widget _quoteWarning(BuildContext context, String message) {
    final colorScheme = Theme.of(context).colorScheme;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: colorScheme.errorContainer,
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            Icons.info_outline,
            size: AppIconSize.inlineGlyph,
            color: colorScheme.onErrorContainer,
          ),
          const SizedBox(width: AppMetrics.p8),
          Expanded(
            child: Text(
              message,
              style: context.typeRoles.labelMicro.copyWith(
                color: colorScheme.onErrorContainer,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
