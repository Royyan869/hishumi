part of 'order_widgets_impl.dart';

/// Compact order-line media tile — WIDTH is the slot's decision, HEIGHT is
/// DERIVED from the canonical 4:5 media frame (owner media law).
const double _orderItemThumbWidth = 60;
const double _orderItemThumbHeight = _orderItemThumbWidth * 5 / 4; // 75

class OrderItemsCard extends StatelessWidget {
  final Order order;

  const OrderItemsCard({super.key, required this.order});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return OrderSectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.orderItemsTitle(order.items.length),
            style: theme.textTheme.titleMedium?.copyWith(
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 12),
          ...order.items.map(
            (item) => _OrderItemTile(order: order, item: item),
          ),
          const SizedBox(height: 12),
          const Divider(),
          const SizedBox(height: 8),
          // Canonical adaptive money row: horizontal when label + amount
          // fit, vertical otherwise. The amount is never truncated.
          _PricingRow(
            label: context.l10n.orderTotalLabel,
            value: AppFormatters.formatCurrency(order.pricing.subtotal),
            isBold: true,
            valueColor: colorScheme.primary,
          ),
        ],
      ),
    );
  }
}

class _OrderItemTile extends StatelessWidget {
  final Order order;
  final OrderItem item;

  const _OrderItemTile({required this.order, required this.item});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Padding(
      padding: const EdgeInsets.only(bottom: core.AppMetrics.p12),
      child: Row(
        children: [
          // Item image
          ClipRRect(
            borderRadius: BorderRadius.circular(core.AppShape.r8),
            child: AppImage(
              imageUrl: order.mediaThumbnailUrl,
              width: _orderItemThumbWidth,
              height: _orderItemThumbHeight,
              fit: BoxFit.cover,
              backgroundColor: colorScheme.surfaceContainerHighest,
              errorWidget: Container(
                width: _orderItemThumbWidth,
                height: _orderItemThumbHeight,
                decoration: BoxDecoration(
                  color: colorScheme.surfaceContainerHighest,
                  borderRadius: BorderRadius.circular(core.AppShape.r8),
                ),
                child: Icon(
                  Icons.image_not_supported,
                  color: colorScheme.onSurfaceVariant,
                  size: AppIconSize.header,
                ),
              ),
            ),
          ),
          const SizedBox(width: 12),
          // Item details
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  item.name,
                  style: theme.textTheme.bodyMedium?.copyWith(
                    fontWeight: FontWeight.w500,
                  ),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                ),
                const SizedBox(height: 4),
                // Product identity snapshot: variety · size in one row. Absent
                // variety never becomes a synthetic label, and size alone is
                // not shown outside the pair.
                if ((item.variety ?? '').trim().isNotEmpty) ...[
                  CommerceMarketplaceCardProductIdentity(
                    variety: item.variety,
                    sizeCm: item.sizeCm,
                  ),
                  const SizedBox(height: 4),
                ],
                // Price and quantity: the quantity is a TRANSACTION fact and
                // is shown only for an inventory listing. Unique and Auction
                // are individual items — no `x1`, no quantity UI. The model
                // snapshot is authority; quantity is never used to infer it.
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Expanded(
                      child: Text(
                        AppFormatters.formatCurrency(item.price),
                        style: theme.textTheme.bodyMedium?.copyWith(
                          color: colorScheme.primary,
                          fontWeight: FontWeight.w600,
                        ),
                        softWrap: true,
                      ),
                    ),
                    if (item.inventoryModel ==
                        ForSaleInventoryModel.inventory) ...[
                      const SizedBox(width: 8),
                      Text(
                        'x${item.quantity}',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ],
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

// =============================================================================
// OrderShippingInfoCard - Order Shipping Info Card
// =============================================================================
