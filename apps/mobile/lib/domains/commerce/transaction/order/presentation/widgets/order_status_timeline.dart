part of 'order_widgets_impl.dart';

// =============================================================================
// OrderStatusTimeline - Order Status Timeline Widget
// =============================================================================

/// Timeline step data class
class _TimelineStep {
  final String label;
  final String? sublabel;
  final IconData icon;
  final bool isActive;
  final bool isCompleted;
  final DateTime? timestamp;

  const _TimelineStep({
    required this.label,
    this.sublabel,
    required this.icon,
    required this.isActive,
    required this.isCompleted,
    this.timestamp,
  });
}

class OrderStatusTimeline extends StatelessWidget {
  final Order order;

  const OrderStatusTimeline({super.key, required this.order});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    final steps = _buildTimelineSteps(context);

    return Container(
      padding: const EdgeInsets.all(core.AppMetrics.p16),
      decoration: BoxDecoration(
        color: colorScheme.surface,
        borderRadius: BorderRadius.circular(core.AppShape.r12),
        border: Border.all(color: colorScheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.orderStatusTimelineTitle,
            style: theme.textTheme.titleMedium?.copyWith(
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 16),
          ...steps.map(
            (step) => _TimelineStepTile(step: step, isLast: steps.last == step),
          ),
        ],
      ),
    );
  }

  /// Build timeline steps based on order status
  List<_TimelineStep> _buildTimelineSteps(BuildContext context) {
    final l10n = context.l10n;
    final steps = <_TimelineStep>[];

    // B4A: Timeline progression is now:
    // pending -> paid -> shipped -> completed (selesai)
    // No separate "Barang Diterima" step — acceptance is implicit in completion.
    // cancelled/refunded/expired are terminal states

    final currentStatus = order.status;

    // Determine which steps are active/completed
    final isPending = currentStatus == OrderStatus.pending;
    final isPaid = currentStatus == OrderStatus.paid;
    final isShipped = currentStatus == OrderStatus.shipped;
    final isCompleted = currentStatus == OrderStatus.completed;
    final isCancelled = currentStatus == OrderStatus.cancelled;
    final isCancelledTimeout = currentStatus == OrderStatus.cancelledTimeout;
    final isRefunded = currentStatus == OrderStatus.refunded;
    final isExpired = currentStatus == OrderStatus.expired;

    // Special handling for terminal states (cancelled/cancelledTimeout/refunded/expired)
    if (isCancelled || isCancelledTimeout || isRefunded || isExpired) {
      steps.add(
        _TimelineStep(
          label: _getStatusLabel(l10n, currentStatus),
          sublabel: _getStatusSublabel(l10n, currentStatus),
          icon: (isCancelled || isCancelledTimeout)
              ? Icons.cancel
              : (isRefunded ? Icons.currency_exchange : Icons.timer_off),
          isActive: true,
          isCompleted: false,
          timestamp: order.cancelledAt,
        ),
      );
      return steps;
    }

    // Normal progression steps.
    // `pending_payment` = awaiting BUYER payment (directly payable). There is no
    // seller-confirmation step, so the sublabel is the canonical payment CTA and
    // is shown only while the order is actually awaiting payment.
    steps.add(
      _TimelineStep(
        label: l10n.orderTimelineCreated,
        sublabel: isPending ? l10n.orderTimelinePayNow : null,
        icon: Icons.shopping_cart_outlined,
        isActive: isPending,
        isCompleted: !isPending,
        timestamp: order.createdAt,
      ),
    );

    if (isPaid || isShipped || isCompleted) {
      steps.add(
        _TimelineStep(
          label: l10n.orderStatusPaid,
          sublabel: order.paidAt != null
              ? context.formatters.formatDateTime(order.paidAt!)
              : null,
          icon: Icons.check_circle_outline,
          isActive: false,
          isCompleted: true,
          timestamp: order.paidAt,
        ),
      );
    }

    // B4A: Shipped step — active while awaiting buyer acceptance,
    // completed once buyer accepts (→ completed).
    if (isShipped || isCompleted) {
      steps.add(
        _TimelineStep(
          label: l10n.orderStatusShipped,
          sublabel: order.shippedAt != null
              ? context.formatters.formatDateTime(order.shippedAt!)
              : null,
          icon: Icons.local_shipping_outlined,
          isActive: isShipped,
          isCompleted: isCompleted,
          timestamp: order.shippedAt,
        ),
      );
    }

    // B4A: "Selesai" = buyer accepted + escrow released.
    if (isCompleted) {
      steps.add(
        _TimelineStep(
          label: l10n.orderStatusCompleted,
          sublabel: order.completedAt != null
              ? context.formatters.formatDateTime(order.completedAt!)
              : null,
          icon: Icons.done_all,
          isActive: false,
          isCompleted: true,
          timestamp: order.completedAt,
        ),
      );
    }

    return steps;
  }

  String _getStatusLabel(AppLocalizations l10n, OrderStatus status) {
    switch (status) {
      case OrderStatus.pending:
        return l10n.orderStatusPending;
      case OrderStatus.paid:
        return l10n.orderStatusPaid;
      case OrderStatus.shipped:
        return l10n.orderStatusShipped;
      case OrderStatus.completed:
        return l10n.orderStatusCompleted;
      case OrderStatus.cancelled:
        return l10n.orderStatusCancelled;
      case OrderStatus.cancelledTimeout:
        return l10n.orderStatusCancelledTimeout;
      case OrderStatus.refunded:
        return l10n.orderStatusRefunded;
      case OrderStatus.partiallyRefunded:
        return l10n.orderStatusPartiallyRefunded;
      case OrderStatus.expired:
        return l10n.orderStatusExpired;
    }
  }

  String? _getStatusSublabel(AppLocalizations l10n, OrderStatus status) {
    switch (status) {
      case OrderStatus.cancelled:
        final reason = order.cancelReason;
        return reason != null && reason.isNotEmpty
            ? l10n.orderTimelineCancelReason(reason)
            : l10n.orderTimelineCancelled;
      case OrderStatus.cancelledTimeout:
        return l10n.orderTimelineCancelledTimeout;
      case OrderStatus.refunded:
        return l10n.orderTimelineRefundProcessing;
      case OrderStatus.expired:
        return l10n.orderTimelineExpired;
      default:
        return null;
    }
  }
}

/// Timeline step tile widget
class _TimelineStepTile extends StatelessWidget {
  final _TimelineStep step;
  final bool isLast;

  const _TimelineStepTile({required this.step, required this.isLast});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    // Determine colors based on state
    Color iconColor;
    Color iconBgColor;
    Color lineColor;

    if (step.isActive) {
      iconColor = colorScheme.primary;
      iconBgColor = colorScheme.primary.withValues(alpha: 0.1);
      lineColor = colorScheme.primary;
    } else if (step.isCompleted) {
      iconColor = context.statusColors.success;
      iconBgColor = context.statusColors.success.withValues(alpha: 0.1);
      lineColor = context.statusColors.success;
    } else {
      iconColor = colorScheme.onSurfaceVariant;
      iconBgColor = colorScheme.surfaceContainerHighest;
      lineColor = colorScheme.outlineVariant;
    }

    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        // Icon column
        Column(
          children: [
            Container(
              width: 40,
              height: 40,
              decoration: BoxDecoration(
                color: iconBgColor,
                shape: BoxShape.circle,
              ),
              child: Icon(
                step.icon,
                color: iconColor,
                size: AppIconSize.action,
              ),
            ),
            if (!isLast)
              Container(
                width: 2,
                height: 40,
                color: lineColor.withValues(alpha: 0.5),
              ),
          ],
        ),
        const SizedBox(width: 12),
        // Post column
        Expanded(
          child: Padding(
            padding: EdgeInsets.only(
              bottom: isLast ? core.AppMetrics.p0 : core.AppMetrics.p8,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  step.label,
                  style: theme.textTheme.bodyMedium?.copyWith(
                    fontWeight: step.isActive
                        ? FontWeight.w600
                        : FontWeight.normal,
                    color: step.isActive ? iconColor : colorScheme.onSurface,
                  ),
                ),
                if (step.sublabel != null)
                  Text(
                    step.sublabel!,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: colorScheme.onSurfaceVariant,
                    ),
                  ),
              ],
            ),
          ),
        ),
      ],
    );
  }
}
