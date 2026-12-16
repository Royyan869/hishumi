part of 'order_widgets_impl.dart';

class OrderShippingInfoCard extends StatelessWidget {
  final Order order;

  const OrderShippingInfoCard({super.key, required this.order});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final shipping = order.shippingInfo;

    return OrderSectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.local_shipping_outlined,
                size: AppIconSize.action,
                color: colorScheme.secondary,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  context.l10n.orderShippingInfoTitle,
                  style: theme.textTheme.titleMedium?.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                  softWrap: true,
                ),
              ),
            ],
          ),
          const SizedBox(height: 16),
          // Recipient name
          _ShippingInfoRow(
            icon: Icons.person_outline,
            label: context.l10n.orderRecipientLabel,
            value: shipping.recipientName,
          ),
          const SizedBox(height: 12),
          // Phone
          _ShippingInfoRow(
            icon: Icons.phone_outlined,
            label: context.l10n.orderPhoneLabel,
            value: shipping.phone,
          ),
          const SizedBox(height: 12),
          // Address
          _ShippingAddressRow(
            icon: Icons.location_on_outlined,
            label: context.l10n.orderAddressLabel,
            // The snapshot's own fields rendered through the ONE address-line
            // rule — never a manual partial composition.
            address: shipping.fullAddress,
            // The order's frozen pinpoint (private fulfillment data): lets the
            // seller open the destination, independent of the buyer's profile
            // map-publication setting.
            latitude: shipping.latitude,
            longitude: shipping.longitude,
          ),
          // Shipping method
          if (shipping.courierName != null) ...[
            const SizedBox(height: 12),
            _ShippingInfoRow(
              icon: Icons.delivery_dining_outlined,
              label: context.l10n.orderCourierLabel,
              value: shipping.courierName!,
            ),
          ],
          // Tracking number
          if (shipping.trackingNumber != null &&
              shipping.trackingNumber!.isNotEmpty) ...[
            const SizedBox(height: 12),
            _ShippingReferenceRow(shipping: shipping),
          ],

          // SHIPPING CONFIRMATION TRUTH: Shipping note from seller
          if (shipping.shippingNote != null &&
              shipping.shippingNote!.isNotEmpty) ...[
            const SizedBox(height: 12),
            _ShippingNoteSection(note: shipping.shippingNote!),
          ],
        ],
      ),
    );
  }
}

/// SHIPPING CONFIRMATION TRUTH: Shipping reference row with honest label
///
/// Displays the shipping reference with appropriate labeling:
/// - "tracking" → "Nomor Resi" with receipt icon
/// - "phone" → "No. HP / WA Pengiriman" with phone icon, tap-to-call
/// - "other" → "Referensi Pengiriman" with description icon
class _ShippingReferenceRow extends StatelessWidget {
  final ShippingInfo shipping;

  const _ShippingReferenceRow({required this.shipping});

  @override
  Widget build(BuildContext context) {
    final referenceType = shipping.referenceType ?? 'tracking';
    final reference = shipping.trackingNumber!;

    // Get honest label and icon based on reference type
    IconData getIcon() {
      switch (referenceType) {
        case 'phone':
          return Icons.phone_outlined;
        case 'other':
          return Icons.description_outlined;
        case 'tracking':
        default:
          return Icons.receipt_long_outlined;
      }
    }

    String getLabel() {
      switch (referenceType) {
        case 'phone':
          return context.l10n.orderShippingReferencePhone;
        case 'other':
          return context.l10n.orderShippingReferenceOther;
        case 'tracking':
        default:
          return context.l10n.orderShippingReferenceTracking;
      }
    }

    // Phone-type reference: show as tappable phone number
    if (referenceType == 'phone') {
      return _PhoneShippingRow(
        icon: getIcon(),
        label: getLabel(),
        phone: reference,
      );
    }

    // Tracking or other: show as info row with copy
    return _ShippingInfoRow(
      icon: getIcon(),
      label: getLabel(),
      value: reference,
      isMonospace: true,
      showCopy: true,
    );
  }
}

/// Phone-type shipping reference row with tap-to-call functionality
class _PhoneShippingRow extends StatelessWidget {
  final IconData icon;
  final String label;
  final String phone;

  const _PhoneShippingRow({
    required this.icon,
    required this.label,
    required this.phone,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);

    return InkWell(
      onTap: () => _callPhone(context, phone),
      borderRadius: BorderRadius.circular(core.AppShape.r8),
      child: Container(
        padding: const EdgeInsets.all(core.AppMetrics.p8),
        decoration: BoxDecoration(
          color: context.statusColors.success.withValues(alpha: 0.1),
          borderRadius: BorderRadius.circular(core.AppShape.r8),
        ),
        child: Row(
          children: [
            Icon(
              icon,
              size: AppIconSize.action,
              color: context.statusColors.success,
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    label,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: context.statusColors.success,
                    ),
                  ),
                  Text(
                    phone,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: context.statusColors.success,
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                ],
              ),
            ),
            Icon(
              Icons.call,
              size: AppIconSize.action,
              color: context.statusColors.success,
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _callPhone(BuildContext context, String phone) async {
    final uri = Uri(scheme: 'tel', path: phone);
    try {
      if (await canLaunchUrl(uri)) {
        await launchUrl(uri, mode: LaunchMode.externalApplication);
        return;
      }
    } catch (_) {
      // Fall through to the user-facing error below.
    }
    if (context.mounted) {
      AppSnackBar.showError(context, context.l10n.orderCannotOpenPhone);
    }
  }
}

/// SHIPPING CONFIRMATION TRUTH: Shipping note section
///
/// Displays seller's shipping note to provide buyer context
/// like "berangkat malam ini", "dititip ke sopir travel"
class _ShippingNoteSection extends StatelessWidget {
  final String note;

  const _ShippingNoteSection({required this.note});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Container(
      padding: const EdgeInsets.all(core.AppMetrics.p12),
      decoration: BoxDecoration(
        color: colorScheme.secondaryContainer,
        borderRadius: BorderRadius.circular(core.AppShape.r8),
        border: Border.all(color: colorScheme.secondary.withValues(alpha: 0.4)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.note_alt_outlined,
                size: AppIconSize.inlineGlyph,
                color: colorScheme.secondary,
              ),
              const SizedBox(width: 6),
              Expanded(
                child: Text(
                  context.l10n.orderShippingNoteTitle,
                  style: theme.textTheme.bodySmall?.copyWith(
                    fontWeight: FontWeight.w500,
                    color: colorScheme.secondary,
                  ),
                  softWrap: true,
                ),
              ),
            ],
          ),
          const SizedBox(height: 4),
          Text(
            note,
            style: theme.textTheme.bodySmall?.copyWith(
              color: colorScheme.onSurface,
              fontStyle: FontStyle.italic,
            ),
          ),
        ],
      ),
    );
  }
}

class _ShippingInfoRow extends StatelessWidget {
  final IconData icon;
  final String label;
  final String value;
  final bool isMonospace;
  final bool showCopy;

  const _ShippingInfoRow({
    required this.icon,
    required this.label,
    required this.value,
    this.isMonospace = false,
    this.showCopy = false,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(
          icon,
          size: AppIconSize.action,
          color: colorScheme.onSurfaceVariant,
        ),
        const SizedBox(width: 8),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                label,
                style: theme.textTheme.bodySmall?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              Row(
                children: [
                  Expanded(
                    child: Text(
                      value,
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: colorScheme.onSurface,
                        fontFamily: isMonospace ? 'monospace' : null,
                      ),
                    ),
                  ),
                  if (showCopy && value.trim().isNotEmpty)
                    InkWell(
                      onTap: () => _copyValue(context),
                      borderRadius: BorderRadius.circular(core.AppShape.r8),
                      child: Padding(
                        padding: const EdgeInsets.all(core.AppMetrics.p4),
                        child: Icon(
                          Icons.copy,
                          size: AppIconSize.inlineGlyph,
                          color: colorScheme.secondary,
                          semanticLabel: context.l10n.orderCopySemantic,
                        ),
                      ),
                    ),
                ],
              ),
            ],
          ),
        ),
      ],
    );
  }

  Future<void> _copyValue(BuildContext context) async {
    try {
      await Clipboard.setData(ClipboardData(text: value));
      if (!context.mounted) return;
      AppSnackBar.showSuccess(context, context.l10n.orderTrackingCopied);
    } catch (_) {
      if (!context.mounted) return;
      AppSnackBar.showError(context, context.l10n.orderTrackingCopyFailed);
    }
  }
}

class _ShippingAddressRow extends StatelessWidget {
  final IconData icon;
  final String label;

  /// Already formatted by the owner of the snapshot fields
  /// (`ShippingInfo.fullAddress`). This widget never composes an address.
  final String address;

  /// The order snapshot's OWN pinpoint, when one was frozen at creation.
  ///
  /// This is PRIVATE TRANSACTION data, not a profile publication: the buyer's
  /// `is_map_location_shared` flag is deliberately NOT consulted. The order
  /// address is visible only to the order's participants (backend-enforced);
  /// the seller needs it to deliver. No coordinates ⇒ plain text, never a
  /// fabricated pin and never the buyer's profile pin.
  final double? latitude;
  final double? longitude;

  const _ShippingAddressRow({
    required this.icon,
    required this.label,
    required this.address,
    this.latitude,
    this.longitude,
  });

  /// Only a complete, in-range snapshot pin is a shared map location.
  MapLocation? get _mapLocation {
    final lat = latitude;
    final lng = longitude;
    if (lat == null || lng == null) return null;
    final location = MapLocation(label: address, latitude: lat, longitude: lng);
    return location.isValid ? location : null;
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(
          icon,
          size: AppIconSize.action,
          color: colorScheme.onSurfaceVariant,
        ),
        const SizedBox(width: 8),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                label,
                style: theme.textTheme.bodySmall?.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              LocationMapLink(
                location: _mapLocation,
                text: address,
                mode: AddressLocationMode.detail,
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: colorScheme.onSurface,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

// =============================================================================
// OrderPaymentInfoCard - Order Payment Info Card
// =============================================================================
