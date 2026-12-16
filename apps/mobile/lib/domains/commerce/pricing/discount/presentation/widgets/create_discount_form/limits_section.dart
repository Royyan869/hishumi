import 'package:flutter/material.dart';
import 'package:hishumi/shared/utils/money_input_formatter.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';

/// Section untuk limits dan minimum purchase.
///
/// CANONICAL MODEL: totalUsageLimit (optional), minPurchase (optional).
/// Activation/deactivation is an explicit action on the seller list, never an
/// attribute of the edit form.
class LimitsSection extends StatefulWidget {
  final int? totalUsageLimit;
  final double minPurchase;

  /// Locks the Minimum Purchase field. The backend freezes min_purchase once a
  /// discount has been used (Owner decision); the form mirrors that so the UI
  /// never offers an edit the backend will reject.
  final bool minPurchaseLocked;
  final ValueChanged<int?> onTotalUsageLimitChanged;
  final ValueChanged<double> onMinPurchaseChanged;

  const LimitsSection({
    super.key,
    this.totalUsageLimit,
    this.minPurchase = 0.0,
    this.minPurchaseLocked = false,
    required this.onTotalUsageLimitChanged,
    required this.onMinPurchaseChanged,
  });

  @override
  State<LimitsSection> createState() => _LimitsSectionState();
}

class _LimitsSectionState extends State<LimitsSection> {
  late TextEditingController _totalUsageLimitController;
  late TextEditingController _minPurchaseController;

  @override
  void initState() {
    super.initState();
    _totalUsageLimitController = TextEditingController(
      text: widget.totalUsageLimit?.toString() ?? '',
    );
    _minPurchaseController = TextEditingController(
      // Minimum purchase is money: seed in the canonical grouped form.
      text: widget.minPurchase > 0
          ? MoneyInputFormatter.display(widget.minPurchase.round())
          : '',
    );
  }

  @override
  void dispose() {
    _totalUsageLimitController.dispose();
    _minPurchaseController.dispose();
    super.dispose();
  }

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
            l10n.discountLimitsTitle,
            style: context.typeRoles.titleSection.copyWith(
              fontWeight: FontWeight.bold,
              color: Theme.of(context).colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: 16),

          // Minimum Purchase Amount
          AppTextField(
            key: const Key('discount-min-purchase-field'),
            controller: _minPurchaseController,
            enabled: !widget.minPurchaseLocked,
            labelText: l10n.discountMinPurchaseLabel,
            hintText: l10n.discountAmountHint,
            prefixIcon: Icons.shopping_cart,
            keyboardType: const TextInputType.numberWithOptions(
              decimal: true,
              signed: true,
            ),
            onChanged: (value) {
              final trimmed = value.trim();
              final parsed = MoneyInputFormatter.parseAmount(trimmed) ?? -1;
              final numValue = trimmed.isEmpty
                  ? 0.0
                  : (trimmed.contains('-') ? -1 : parsed).toDouble();
              widget.onMinPurchaseChanged(numValue);
            },
            validator: (value) {
              // Empty = 0 (no minimum). Non-empty must be a non-negative
              // amount; unparseable input maps to -1.0 via onChanged, which
              // the readiness gate rejects — this message paints it inline.
              final trimmed = (value ?? '').trim();
              if (trimmed.isEmpty) return null;
              final parsed = MoneyInputFormatter.parseAmount(trimmed) ?? -1;
              final numValue = (trimmed.contains('-') ? -1 : parsed).toDouble();
              if (numValue < 0) {
                return l10n.discountMinPurchaseInvalid;
              }
              return null;
            },
          ),
          const SizedBox(height: 8),
          Text(
            l10n.discountMinPurchaseBody,
            style: context.typeRoles.bodyDense.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 16),

          // Total Usage Limit
          AppTextField(
            controller: _totalUsageLimitController,
            labelText: l10n.discountUsageLimitLabel,
            hintText: l10n.discountUsageLimitHint,
            prefixIcon: Icons.groups,
            keyboardType: const TextInputType.numberWithOptions(signed: true),
            onChanged: (value) {
              final trimmed = value.trim();
              final numValue = trimmed.isEmpty
                  ? null
                  : int.tryParse(trimmed) ?? -1;
              widget.onTotalUsageLimitChanged(numValue);
            },
            validator: (value) {
              // Empty = null (unlimited). Non-empty must be a non-negative
              // integer; unparseable input maps to -1 via onChanged, which
              // the readiness gate rejects — this message paints it inline.
              final trimmed = (value ?? '').trim();
              if (trimmed.isEmpty) return null;
              final numValue = int.tryParse(trimmed) ?? -1;
              if (numValue < 0) {
                return l10n.discountUsageLimitInvalid;
              }
              return null;
            },
          ),
          const SizedBox(height: 8),
          Text(
            l10n.discountUsageLimitBody,
            style: context.typeRoles.bodyDense.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}
