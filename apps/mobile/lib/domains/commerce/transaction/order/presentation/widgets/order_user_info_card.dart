part of 'order_widgets_impl.dart';

class OrderUserInfoCard extends ConsumerWidget {
  final Order order;
  final String currentUserId;

  const OrderUserInfoCard({
    super.key,
    required this.order,
    required this.currentUserId,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    // Determine which user info to show based on current user
    final isSeller = currentUserId == order.sellerId;
    final isBuyer = currentUserId == order.buyerId;

    // Show the other party's info
    final showSellerInfo = isBuyer;
    final showBuyerInfo = isSeller;

    return OrderSectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  isSeller
                      ? context.l10n.orderBuyerInfoTitle
                      : context.l10n.orderSellerInfoTitle,
                  style: Theme.of(context).textTheme.titleMedium?.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                  softWrap: true,
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          if (showSellerInfo)
            _UserInfoTile(
              label: context.l10n.orderSellerLabel,
              identity: SellerIdentityData(
                userId: order.sellerId,
                username: order.sellerUsername,
                storeName: order.sellerFarmName,
                avatarUrl: order.sellerAvatarUrl,
              ),
            ),
          if (showBuyerInfo)
            _UserInfoTile(
              label: context.l10n.orderBuyerLabel,
              identity: SellerIdentityData(
                userId: order.buyerId,
                username: order.buyerUsername,
                avatarUrl: order.buyerAvatarUrl,
                isSeller: false,
              ),
            ),
        ],
      ),
    );
  }
}

class _UserInfoTile extends ConsumerWidget {
  final String label;

  /// The counterparty's identity — ONE authority for avatar + label pairing.
  /// The tile never renders a raw technical id.
  final SellerIdentityData identity;

  const _UserInfoTile({required this.label, required this.identity});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;
    // ONE identity authority: the canonical pairing (store name primary,
    // handle secondary) comes from the identity model, and missing truth is
    // HIDDEN — never fabricated, never replaced by an internal id.
    final avatarUrl = identity.normalizedAvatarUrl;
    final primaryLabel = identity.primaryLabel;
    final secondaryLabel = identity.secondaryLabel;

    return Row(
      children: [
        Container(
          width: 40,
          height: 40,
          decoration: BoxDecoration(
            color: colorScheme.primary.withValues(alpha: 0.1),
            shape: BoxShape.circle,
          ),
          child: avatarUrl != null
              ? ClipOval(
                  child: AppImage(
                    imageUrl: avatarUrl,
                    fit: BoxFit.cover,
                    isCircle: true,
                    width: 40,
                    height: 40,
                    backgroundColor: colorScheme.primary.withValues(alpha: 0.1),
                    errorWidget: Icon(
                      Icons.person_outline,
                      color: colorScheme.primary,
                      size: AppIconSize.action,
                    ),
                  ),
                )
              : Icon(
                  Icons.person_outline,
                  color: colorScheme.primary,
                  size: AppIconSize.action,
                ),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Text(
                    label,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: colorScheme.onSurfaceVariant,
                    ),
                  ),
                  const SizedBox(width: 8),
                ],
              ),
              if (primaryLabel != null) ...[
                Text(
                  primaryLabel,
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                ),
                if (secondaryLabel != null) ...[
                  const SizedBox(height: 2),
                  Text(
                    secondaryLabel,
                    style: context.typeRoles.labelMicro,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                ],
              ],
            ],
          ),
        ),
        Icon(
          Icons.chevron_right,
          color: colorScheme.onSurfaceVariant,
          size: AppIconSize.action,
        ),
      ],
    );
  }
}

// =============================================================================
// OrderItemsCard - Order Items Card
// =============================================================================
