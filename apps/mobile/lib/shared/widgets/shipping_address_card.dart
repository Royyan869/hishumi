import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/shared/widgets/address_location_view.dart';

/// Canonical SHIPPING-ADDRESS selection surfaces.
///
/// ONE AUTHORITY for every flow that lets a viewer choose where goods ship
/// from — checkout and the auction claim sheet, plus anything after them.
/// Both screens used to keep their own copy, and the copies had drifted:
/// selected fill `alpha 0.05` vs `0.08`, a Material radio icon in one and a
/// hand-drawn circle in the other, badge weight `w500` vs `w600` at two
/// different alphas, a nickname line in one but not the other, an address
/// line assembled by hand in one and read from `AddressEntity.fullAddress`
/// in the other, and `maxLines 3` vs `2`.
///
/// The split of responsibility: LAYOUT lives here, the ACTION belongs to the
/// caller. The empty state renders one button, each flow decides what it
/// does (checkout pushes the address book; the claim sheet closes itself),
/// because that difference is about navigation, not about how the card looks.
class ShippingAddressCard extends StatelessWidget {
  const ShippingAddressCard({
    super.key,
    required this.address,
    required this.isSelected,
    required this.onTap,
  });

  /// The address being offered for selection.
  final AddressEntity address;

  /// Whether this card is the current pick.
  final bool isSelected;

  /// Selection handler — the card itself never mutates provider state.
  final VoidCallback onTap;

  /// Accessibility label: the address read as one sentence.
  String get _semanticLabel {
    final parts = <String>[
      if (address.nickname != null) address.nickname!,
      address.fullAddress,
    ];
    return parts.join(', ');
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    // Canonical tappable-surface behavior: real InkWell (ripple + focus +
    // tap affordance) inside a selected-state Semantics boundary. No generic
    // selectable-card foundation — this contract stays with this card.
    return Semantics(
      button: true,
      selected: isSelected,
      label: _semanticLabel,
      onTapHint: context.l10n.shippingAddressSelectHint,
      child: Material(
        color: Colors.transparent,
        borderRadius: BorderRadius.circular(AppShape.r8),
        child: InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(AppShape.r8),
          child: Container(
            margin: const EdgeInsets.only(bottom: AppMetrics.p8),
            padding: const EdgeInsets.all(AppMetrics.p12),
            decoration: BoxDecoration(
              color: isSelected
                  ? scheme.primary.withValues(alpha: 0.05)
                  : scheme.surface,
              borderRadius: BorderRadius.circular(AppShape.r8),
              border: Border.all(
                color: isSelected ? scheme.primary : scheme.outlineVariant,
                width: isSelected ? 2 : 1,
              ),
            ),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Icon(
                  isSelected
                      ? Icons.radio_button_checked
                      : Icons.radio_button_off,
                  color: isSelected ? scheme.primary : scheme.onSurfaceVariant,
                  size: AppIconSize.action,
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      // Labelled addresses (Home, Gudang, …) lead with the
                      // label. Addresses carry no recipient/phone since the
                      // contact purge — the label or location is the title.
                      // The primary badge sits BESIDE that title (not on a
                      // second line): the title row is the card's first
                      // content, so the badge stays at the top edge instead of
                      // being pushed down by an otherwise empty line.
                      Row(
                        children: [
                          Flexible(
                            child: Text(
                              address.nickname ?? address.city.name,
                              style: context.typeRoles.titleCompact.copyWith(
                                fontWeight: FontWeight.w600,
                              ),
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                          if (address.isPrimary) ...[
                            const SizedBox(width: AppMetrics.p8),
                            Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: AppMetrics.p8,
                                vertical: AppMetrics.p4,
                              ),
                              decoration: BoxDecoration(
                                color: scheme.primary.withValues(alpha: 0.1),
                                borderRadius: BorderRadius.circular(
                                  AppShape.r4,
                                ),
                              ),
                              child: Text(
                                context.l10n.shippingAddressPrimaryBadge,
                                style: context.typeRoles.labelMicro.copyWith(
                                  color: scheme.primary,
                                  fontWeight: FontWeight.w500,
                                ),
                              ),
                            ),
                          ],
                        ],
                      ),
                      const SizedBox(height: 4),
                      // The entity owns how an address string is composed; the
                      // detail mode lets it wrap, bounded to three lines here.
                      AddressLocationText(
                        location: address.fullAddress,
                        mode: AddressLocationMode.detail,
                        maxLines: 3,
                        style: context.typeRoles.labelMicro.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Canonical empty prompt shown when the viewer has no shipping address yet.
///
/// The button LOOK is owned here; [onAdd] is owned by the flow, so a caller
/// can close a sheet, push the address book, or both — without forking the
/// layout to do it.
class ShippingAddressEmptyState extends StatelessWidget {
  const ShippingAddressEmptyState({super.key, required this.onAdd});

  /// What "Tambah Alamat" does in the calling flow.
  final VoidCallback onAdd;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: Column(
        children: [
          Icon(
            Icons.location_off,
            size: AppIconSize.emphasis,
            color: scheme.onSurfaceVariant,
          ),
          const SizedBox(height: 8),
          Text(
            context.l10n.shippingAddressEmptyTitle,
            style: const TextStyle(fontWeight: FontWeight.w500),
          ),
          const SizedBox(height: 4),
          Text(
            context.l10n.shippingAddressEmptyBody,
            style: context.typeRoles.labelMicro.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 12),
          ElevatedButton.icon(
            onPressed: onAdd,
            icon: const Icon(Icons.add, size: AppIconSize.inlineGlyph),
            label: Text(context.l10n.shippingAddressAddAction),
          ),
        ],
      ),
    );
  }
}
