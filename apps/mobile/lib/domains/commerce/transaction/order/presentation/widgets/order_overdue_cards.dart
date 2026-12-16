part of 'order_widgets_impl.dart';

/// Shipping proof data class for ship order action
///
/// SHIPPING CONFIRMATION TRUTH:
/// - shippingReference: REQUIRED - resi, phone/WA, or other reference
/// - referenceType: Optional hint for UI ("tracking" | "phone" | "other")
/// - note: Optional shipping note
class ShippingProofData {
  final String shippingReference;
  final String? referenceType;
  final String? note;

  const ShippingProofData({
    required this.shippingReference,
    this.referenceType,
    this.note,
  });

  Map<String, dynamic> toJson() => {
    'shippingReference': shippingReference,
    'referenceType': referenceType,
    'note': note,
  };
}

// =============================================================================
// OVERDUE INDICATOR WIDGET - Seller Awareness
// =============================================================================

/// OrderOverdueIndicator - Shows overdue status badge on order cards
///
/// This widget provides seller awareness for overdue orders.
/// It displays a badge indicating the overdue tier when an order is past
/// the ready_to_ship_by deadline.
///
/// BUSINESS RULES:
/// - Only shows for paid orders that are overdue
/// - Does NOT show for shipped, completed, cancelled orders
/// - Badge color and text based on overdue tier
class OrderOverdueIndicator extends StatelessWidget {
  final Order order;

  const OrderOverdueIndicator({super.key, required this.order});

  @override
  Widget build(BuildContext context) {
    // Only show for paid overdue orders
    if (order.status != OrderStatus.paid) {
      return const SizedBox.shrink();
    }
    if (order.isOverdue != true || order.overdueTier == null) {
      return const SizedBox.shrink();
    }

    final tier = order.overdueTier!;
    final daysOverdue = order.overdueDays ?? 0;

    Color getBadgeColor() {
      if (tier == 'critical_overdue') return context.statusColors.error;
      if (tier == 'severely_overdue') return context.statusColors.error;
      return context.statusColors.warning;
    }

    String getBadgeLabel() {
      if (tier == 'critical_overdue') {
        return context.l10n.orderOverdueBadgeCritical;
      }
      if (tier == 'severely_overdue') {
        return context.l10n.orderOverdueBadgeSevere;
      }
      return context.l10n.orderOverdueBadgeWarningShort;
    }

    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: core.AppMetrics.p8,
        vertical: core.AppMetrics.p4,
      ),
      decoration: BoxDecoration(
        color: getBadgeColor().withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(core.AppShape.r4),
        border: Border.all(
          color: getBadgeColor().withValues(alpha: 0.3),
          width: 1,
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            Icons.warning_amber_rounded,
            size: AppIconSize.inlineGlyph,
            color: getBadgeColor(),
          ),
          const SizedBox(width: 4),
          Text(
            getBadgeLabel(),
            style: context.typeRoles.labelMicro.copyWith(
              fontWeight: FontWeight.w600,
              color: getBadgeColor(),
            ),
          ),
          if (daysOverdue > 0) ...[
            const SizedBox(width: 4),
            Text(
              context.l10n.orderOverdueDaysCount(daysOverdue),
              style: context.typeRoles.labelMicro.copyWith(
                color: getBadgeColor().withValues(alpha: 0.8),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

/// OrderOverdueInfoCard - Detailed overdue information for seller order detail
///
/// Shows comprehensive overdue information including:
/// - Overdue tier badge
/// - Days overdue count
/// - Ready to ship by deadline
/// - Warning message for seller
class OrderOverdueInfoCard extends StatelessWidget {
  final Order order;

  const OrderOverdueInfoCard({super.key, required this.order});

  @override
  Widget build(BuildContext context) {
    // Only show for paid overdue orders
    if (order.status != OrderStatus.paid) {
      return const SizedBox.shrink();
    }
    if (order.isOverdue != true || order.overdueTier == null) {
      return const SizedBox.shrink();
    }

    final tier = order.overdueTier!;
    final daysOverdue = order.overdueDays ?? 0;
    final colorScheme = Theme.of(context).colorScheme;

    Color getBadgeColor() {
      if (tier == 'critical_overdue') return context.statusColors.error;
      if (tier == 'severely_overdue') return context.statusColors.error;
      return context.statusColors.warning;
    }

    String getBadgeLabel() {
      if (tier == 'critical_overdue') {
        return context.l10n.orderOverdueBadgeCritical;
      }
      if (tier == 'severely_overdue') {
        return context.l10n.orderOverdueBadgeSevere;
      }
      return context.l10n.orderOverdueBadgeWarning;
    }

    String getWarningMessage() {
      if (tier == 'critical_overdue') {
        return context.l10n.orderOverdueCardCritical;
      } else if (tier == 'severely_overdue') {
        return context.l10n.orderOverdueCardSevere;
      } else {
        return context.l10n.orderOverdueCardWarning;
      }
    }

    return OrderSectionCard(
      margin: const EdgeInsets.only(bottom: core.AppMetrics.p16),
      backgroundColor: context.statusColors.error.withValues(alpha: 0.06),
      borderColor: context.statusColors.error.withValues(alpha: 0.3),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Header with badge
          Row(
            children: [
              Container(
                padding: const EdgeInsets.all(core.AppMetrics.p8),
                decoration: BoxDecoration(
                  color: getBadgeColor().withValues(alpha: 0.15),
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  Icons.warning_amber_rounded,
                  size: AppIconSize.action,
                  color: getBadgeColor(),
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      context.l10n.orderOverdueInfoTitle,
                      style: context.typeRoles.titleCompact.copyWith(
                        fontWeight: FontWeight.w600,
                        color: colorScheme.onSurface,
                      ),
                    ),
                    Text(
                      getBadgeLabel(),
                      style: context.typeRoles.labelMicro.copyWith(
                        color: getBadgeColor(),
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),

          const SizedBox(height: 12),

          // Warning message
          Container(
            padding: const EdgeInsets.all(core.AppMetrics.p12),
            decoration: BoxDecoration(
              color: colorScheme.surfaceContainerHigh,
              borderRadius: BorderRadius.circular(core.AppShape.r8),
            ),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Icon(
                  Icons.info_outline,
                  size: AppIconSize.inlineGlyph,
                  color: getBadgeColor(),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    getWarningMessage(),
                    style: context.typeRoles.bodyDense.copyWith(
                      color: colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
              ],
            ),
          ),

          // Ready to ship by deadline.
          // F5 Case B: both ends carry data (deadline date + late count),
          // so neither truncates. Horizontal when the single-line pair fits
          // the incoming width, vertical (date over late count) otherwise.
          // Same fit-measure as the F2 pricing rows (same library).
          if (order.readyToShipBy != null) ...[
            const SizedBox(height: 12),
            LayoutBuilder(
              builder: (BuildContext context, BoxConstraints constraints) {
                final TextStyle dateStyle = context.typeRoles.labelMicro
                    .copyWith(color: colorScheme.onSurfaceVariant);
                final TextStyle lateStyle = context.typeRoles.labelMicro
                    .copyWith(
                      fontWeight: FontWeight.w600,
                      color: getBadgeColor(),
                    );
                final String dateText = context.l10n.orderReadyToShipTarget(
                  context.formatters.formatShortDate(order.readyToShipBy!),
                );
                final String lateText = context.l10n.orderOverdueLateDays(
                  daysOverdue,
                );
                final bool showLate = daysOverdue > 0;
                final bool fits =
                    !showLate ||
                    _fitsOrderLabelValueSingleLine(
                      context: context,
                      maxWidth: constraints.maxWidth,
                      label: dateText,
                      value: lateText,
                      labelStyle: dateStyle,
                      valueStyle: lateStyle,
                      fixedExtrasWidth: AppIconSize.inlineGlyph + 6,
                    );
                if (fits) {
                  // Exact original composition: proven single-line fit, so
                  // both ends render intrinsically with the Spacer pushing
                  // the late count to the edge.
                  return Row(
                    children: [
                      Icon(
                        Icons.event,
                        size: AppIconSize.inlineGlyph,
                        color: colorScheme.onSurfaceVariant,
                      ),
                      const SizedBox(width: 6),
                      Text(dateText, style: dateStyle),
                      if (showLate) ...[
                        const Spacer(),
                        Flexible(
                          child: Text(
                            lateText,
                            style: lateStyle,
                            softWrap: true,
                          ),
                        ),
                      ],
                    ],
                  );
                }
                return Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Icon(
                          Icons.event,
                          size: AppIconSize.inlineGlyph,
                          color: colorScheme.onSurfaceVariant,
                        ),
                        const SizedBox(width: 6),
                        Expanded(
                          child: Text(
                            dateText,
                            style: dateStyle,
                            softWrap: true,
                          ),
                        ),
                      ],
                    ),
                    if (showLate) ...[
                      const SizedBox(height: 4),
                      Text(lateText, style: lateStyle, softWrap: true),
                    ],
                  ],
                );
              },
            ),
          ],
        ],
      ),
    );
  }
}
