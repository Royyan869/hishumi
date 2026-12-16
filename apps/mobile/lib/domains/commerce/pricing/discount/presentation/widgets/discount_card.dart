import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';

/// Widget card untuk display discount info
class DiscountCard extends StatelessWidget {
  final Discount discount;
  final VoidCallback? onTap;
  final VoidCallback? onEdit;
  final ValueChanged<bool>? onToggleActive;
  final bool isToggleLoading;
  final VoidCallback? onDelete;

  const DiscountCard({
    super.key,
    required this.discount,
    this.onTap,
    this.onEdit,
    this.onToggleActive,
    this.isToggleLoading = false,
    this.onDelete,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final isExpired = discount.isExpired;
    final isActive = discount.isActive;
    // The description is optional (see the create form). A blank or
    // whitespace-only value must render neither its widget nor its gap.
    final hasDescription = discount.description.trim().isNotEmpty;

    // Canonical bordered card frame: `cardTheme` owns surface/flat/radius but
    // carries NO border, so a bare `Card` on a surface scaffold is invisible.
    // The 1px `outlineVariant` border is the same frame the sibling
    // seller-management rows render — and keeping `Card` (a Material) keeps
    // the `InkWell` ripple visible above the fill.
    return Card(
      margin: const EdgeInsets.only(bottom: AppMetrics.p12),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppShape.r12),
        side: BorderSide(color: scheme.outlineVariant),
      ),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(AppShape.r12),
        child: Padding(
          padding: const EdgeInsets.all(AppMetrics.p16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              // Header — name (left), status badge and action menu (right).
              // `start` keeps the badge and the menu pinned to the top when a
              // long name wraps, so the name never collides with them.
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Expanded(
                    child: Text(
                      discount.code,
                      style: context.typeRoles.titleCompact.copyWith(
                        fontWeight: FontWeight.bold,
                      ),
                    ),
                  ),
                  const SizedBox(width: AppMetrics.p8),
                  _buildStatusBadge(context, isActive, isExpired),
                  const SizedBox(width: AppMetrics.p8),
                  _buildMoreButton(context),
                ],
              ),

              // Description (optional), full card width, between the header and
              // the two-column info block. The widget and its gap exist only
              // when there is text to show.
              if (hasDescription) ...[
                const SizedBox(height: AppMetrics.p8),
                Text(
                  discount.description,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
              const SizedBox(height: AppMetrics.p12),

              _buildInfoGrid(context),
            ],
          ),
        ),
      ),
    );
  }

  /// Two-column info block. Row 1: discount value + selling surface.
  /// Row 2: usage count + expiry. Each cell is an `Expanded`, so the two
  /// columns stay even on narrow screens.
  Widget _buildInfoGrid(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final metaStyle = context.typeRoles.labelMicro.copyWith(
      color: scheme.onSurfaceVariant,
    );

    return Column(
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(
              child: Text(
                _getDiscountValueText(context),
                style: context.typeRoles.titleCompact.copyWith(
                  fontWeight: FontWeight.w600,
                  color: context.statusColors.success,
                ),
              ),
            ),
            const SizedBox(width: AppMetrics.p16),
            Expanded(
              child: Align(
                alignment: Alignment.centerLeft,
                child: _buildAppliesToBadge(context),
              ),
            ),
          ],
        ),
        const SizedBox(height: AppMetrics.p8),
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(child: Text(_usageText(context), style: metaStyle)),
            const SizedBox(width: AppMetrics.p16),
            Expanded(
              child: Text(
                context.l10n.discountExpiresOn(
                  context.formatters.formatDate(discount.validUntil),
                ),
                style: metaStyle,
              ),
            ),
          ],
        ),
      ],
    );
  }

  /// Usage readout. `Used: n/limit` while a limit is set; `Used: n` when the
  /// code is unlimited (`totalUsageLimit` is optional — null = unlimited).
  String _usageText(BuildContext context) {
    final limit = discount.totalUsageLimit;
    return limit == null
        ? context.l10n.discountUsed(discount.currentUsageCount)
        : context.l10n.discountUsedOfLimit(discount.currentUsageCount, limit);
  }

  /// Applicable selling surface (For Sale / Auction / Both) in a NEUTRAL chip.
  ///
  /// Neutral `surfaceContainerHighest` — never a status tone — so it can never
  /// be read as the status badge (Active / Expired / Inactive).
  Widget _buildAppliesToBadge(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p4,
      ),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(AppShape.r12),
      ),
      child: Text(
        _appliesToLabel(context, discount.appliesTo),
        style: context.typeRoles.labelMicro.copyWith(
          color: scheme.onSurfaceVariant,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }

  /// Canonical selling-surface terminology (mirrors the create form's
  /// "Diskon Berlaku Untuk" selector: For Sale / Auction / Both).
  String _appliesToLabel(BuildContext context, DiscountAppliesTo appliesTo) {
    switch (appliesTo) {
      case DiscountAppliesTo.forSale:
        return context.l10n.discountAppliesForSale;
      case DiscountAppliesTo.auction:
        return context.l10n.discountAppliesAuction;
      case DiscountAppliesTo.both:
        return context.l10n.discountAppliesBoth;
    }
  }

  Widget _buildStatusBadge(
    BuildContext context,
    bool isActive,
    bool isExpired,
  ) {
    Color color;
    String text;

    if (isExpired) {
      color = Theme.of(context).colorScheme.onSurfaceVariant;
      text = context.l10n.discountStatusExpired;
    } else if (!isActive) {
      color = context.statusColors.warning;
      text = context.l10n.discountStatusInactive;
    } else {
      color = context.statusColors.success;
      text = context.l10n.discountStatusActive;
    }

    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p12,
        vertical: AppMetrics.p4,
      ),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: color),
      ),
      child: Text(
        text,
        style: context.typeRoles.labelMicro.copyWith(
          color: color,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }

  String _getDiscountValueText(BuildContext context) {
    switch (discount.type) {
      case DiscountType.percentage:
        return context.l10n.discountValuePercentOff(discount.value.toInt());
      case DiscountType.flatAmount:
        return context.l10n.discountValueAmountOff(
          CurrencyUtils.formatInt(discount.value.round()),
        );
    }
  }

  Widget _buildMoreButton(BuildContext context) {
    final canDelete = discount.currentUsageCount == 0;

    return PopupMenuButton<String>(
      icon: const Icon(Icons.more_vert),
      itemBuilder: (context) => [
        // Edit
        PopupMenuItem(
          value: 'edit',
          child: Row(
            children: [
              Icon(
                Icons.edit_outlined,
                size: AppIconSize.action,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 12),
              Text(context.l10n.discountEditAction),
            ],
          ),
        ),

        // Toggle Active/Inactive
        PopupMenuItem(
          enabled: !isToggleLoading,
          value: 'toggle',
          child: Row(
            children: [
              Icon(
                discount.isActive
                    ? Icons.visibility_off_outlined
                    : Icons.visibility_outlined,
                size: AppIconSize.action,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 12),
              Text(
                discount.isActive
                    ? context.l10n.discountDeactivateAction
                    : context.l10n.discountActivateAction,
              ),
            ],
          ),
        ),

        // Delete (conditional)
        if (canDelete)
          PopupMenuItem(
            value: 'delete',
            child: Row(
              children: [
                Icon(
                  Icons.delete_outline,
                  size: AppIconSize.action,
                  color: context.statusColors.error,
                ),
                const SizedBox(width: 12),
                Text(
                  context.l10n.delete,
                  style: TextStyle(color: context.statusColors.error),
                ),
              ],
            ),
          )
        else
          PopupMenuItem(
            enabled: false,
            child: Row(
              children: [
                Icon(
                  Icons.delete_outline,
                  size: AppIconSize.action,
                  color: Theme.of(context).colorScheme.outline,
                ),
                const SizedBox(width: 12),
                Text(
                  context.l10n.delete,
                  style: TextStyle(
                    color: Theme.of(context).colorScheme.outline,
                  ),
                ),
              ],
            ),
          ),
      ],
      onSelected: (value) {
        switch (value) {
          case 'edit':
            onEdit?.call();
            break;
          case 'toggle':
            onToggleActive?.call(!discount.isActive);
            break;
          case 'delete':
            onDelete?.call();
            break;
        }
      },
    );
  }
}
