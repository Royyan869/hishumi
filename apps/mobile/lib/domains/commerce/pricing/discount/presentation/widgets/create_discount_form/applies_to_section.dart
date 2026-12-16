import 'package:flutter/material.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/widgets/app_dropdown_field.dart';

/// Section untuk discount applicability
///
/// CANONICAL MODEL: Discount applicability is by SELLING SURFACE TYPE only.
/// No specific item/surface targeting. Seller selects For Sale / Auction / Both.
class AppliesToSection extends StatelessWidget {
  final DiscountAppliesTo appliesTo;
  final ValueChanged<DiscountAppliesTo> onAppliesToChanged;

  const AppliesToSection({
    super.key,
    required this.appliesTo,
    required this.onAppliesToChanged,
  });

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r12),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            l10n.discountAppliesToTitle,
            style: context.typeRoles.titleSection.copyWith(
              fontWeight: FontWeight.bold,
              color: Theme.of(context).colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: 12),

          AppDropdownField<DiscountAppliesTo>(
            value: appliesTo,
            labelText: l10n.discountSalesTypeLabel,
            hintText: l10n.discountSalesTypeHint,
            items: [
              DropdownMenuItem(
                value: DiscountAppliesTo.forSale,
                child: Text(l10n.discountSalesTypeForSale),
              ),
              DropdownMenuItem(
                value: DiscountAppliesTo.auction,
                child: Text(l10n.discountSalesTypeAuction),
              ),
              DropdownMenuItem(
                value: DiscountAppliesTo.both,
                child: Text(l10n.discountSalesTypeBoth),
              ),
            ],
            onChanged: (value) {
              if (value != null) {
                onAppliesToChanged(value);
              }
            },
          ),
          const SizedBox(height: 8),
          Text(
            l10n.discountAppliesToBody,
            style: context.typeRoles.bodyDense.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}
