part of 'order_widgets_impl.dart';

/// Single help section for Order Details.
///
/// Both parties render the SAME section; the caller supplies the role-aware
/// chat label and the existing chat/support handlers. There is no second
/// help/support surface elsewhere on the order detail page.
class OrderNeedHelpSection extends StatelessWidget {
  final String chatLabel;
  final VoidCallback? onChat;
  final VoidCallback? onContactSupport;

  const OrderNeedHelpSection({
    super.key,
    required this.chatLabel,
    this.onChat,
    this.onContactSupport,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return OrderSectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.help_outline,
                size: AppIconSize.action,
                color: colorScheme.secondary,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  context.l10n.orderNeedHelp,
                  style: theme.textTheme.titleMedium?.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                  softWrap: true,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Text(
            context.l10n.orderNeedHelpDescription,
            style: context.typeRoles.bodyDense.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 16),
          SizedBox(
            width: double.infinity,
            child: ElevatedButton.icon(
              onPressed: onChat,
              icon: const Icon(
                Icons.chat_bubble_outline,
                size: AppIconSize.action,
              ),
              label: Text(chatLabel),
            ),
          ),
          const SizedBox(height: 8),
          SizedBox(
            width: double.infinity,
            child: OutlinedButton.icon(
              onPressed: onContactSupport,
              icon: const Icon(Icons.support_agent, size: AppIconSize.action),
              label: Text(context.l10n.orderContactSupport),
            ),
          ),
        ],
      ),
    );
  }
}
