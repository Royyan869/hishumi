import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/shared/widgets/hybrid_avatar.dart';
import 'package:hishumi/features/search/search/search.dart'; // R3.1: Import mention providers from search domain
import 'package:hishumi/core/core.dart';

/// Compact mention autocomplete surface shared by Post and Comment.
///
/// The popup is intentionally small and grows with its content up to
/// [maxHeight]; anything beyond that scrolls. Loading, prompt, empty, error,
/// and result states are visually distinct — an unavailable search is never
/// rendered as "No users found".
class MentionSuggestionOverlay extends ConsumerWidget {
  final String query;
  final List<String>? allowedUserIds;
  final Function(UserSearch user) onUserSelected;
  final VoidCallback onDismiss;
  final bool showSpecialMentions;

  /// Maximum height supplied by the anchor so the popup always fits the
  /// space available above/below the composer.
  final double maxHeight;

  const MentionSuggestionOverlay({
    super.key,
    required this.query,
    this.allowedUserIds,
    required this.onUserSelected,
    required this.onDismiss,
    this.showSpecialMentions = false,
    this.maxHeight = 280,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    final trimmedQuery = query.trim();
    final hasSpecialMention =
        showSpecialMentions && (allowedUserIds?.length ?? 0) >= 3;

    // `@` alone opens the surface with a prompt. Only a real query reaches the
    // canonical search endpoint.
    if (trimmedQuery.isEmpty && !hasSpecialMention) {
      return _shell(
        context,
        _stateRow(
          context,
          icon: Icons.alternate_email,
          label: context.l10n.mentionTypeUsername,
        ),
      );
    }

    final searchParams = MentionSearchParams(
      query: trimmedQuery,
      allowedUserIds: allowedUserIds,
    );
    final usersAsync = ref.watch(mentionUserSearchProvider(searchParams));

    return _shell(
      context,
      usersAsync.when(
        loading: () => _stateRow(
          context,
          leading: SizedBox(
            width: AppIconSize.inlineGlyph,
            height: AppIconSize.inlineGlyph,
            child: CircularProgressIndicator(
              strokeWidth: 2,
              color: scheme.primary,
            ),
          ),
          label: context.l10n.mentionSearching,
        ),
        error: (error, _) => _stateRow(
          context,
          icon: Icons.cloud_off_outlined,
          label: context.l10n.mentionLoadFailed,
          color: scheme.error,
          action: TextButton(
            onPressed: () =>
                ref.invalidate(mentionUserSearchProvider(searchParams)),
            style: TextButton.styleFrom(
              visualDensity: VisualDensity.compact,
              padding: const EdgeInsets.symmetric(horizontal: AppMetrics.p8),
            ),
            child: Text(context.l10n.mentionRetry),
          ),
        ),
        data: (users) {
          if (users.isEmpty && !hasSpecialMention) {
            return _stateRow(
              context,
              icon: Icons.person_search_outlined,
              label: context.l10n.mentionNoUsers,
            );
          }

          return ListView(
            shrinkWrap: true,
            padding: const EdgeInsets.symmetric(vertical: AppMetrics.p4),
            children: [
              // Special mentions (for group chat)
              if (hasSpecialMention) ...[
                _buildSpecialMentionTile(
                  context,
                  icon: Icons.group,
                  username: '@everyone',
                  subtitle: context.l10n.mentionNotifyAll(
                    allowedUserIds!.length,
                  ),
                  onTap: () {
                    // Create fake search projection for @everyone
                    final everyoneUser = UserSearch(
                      userId: 'everyone',
                      username: 'everyone',
                    );
                    onUserSelected(everyoneUser);
                  },
                ),
                if (users.isNotEmpty)
                  Divider(height: 1, color: scheme.outlineVariant),
              ],

              // User mentions
              ...users.map(
                (user) => _buildUserMentionTile(
                  context,
                  user: user,
                  onTap: () => onUserSelected(user),
                ),
              ),
            ],
          );
        },
      ),
    );
  }

  Widget _shell(BuildContext context, Widget child) {
    final scheme = Theme.of(context).colorScheme;
    return Material(
      elevation: AppElevation.overlay,
      color: scheme.surface,
      clipBehavior: Clip.antiAlias,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppShape.r12),
        side: BorderSide(color: scheme.outlineVariant),
      ),
      child: ConstrainedBox(
        constraints: BoxConstraints(maxHeight: maxHeight),
        child: child,
      ),
    );
  }

  Widget _stateRow(
    BuildContext context, {
    IconData? icon,
    Widget? leading,
    required String label,
    Color? color,
    Widget? action,
  }) {
    final scheme = Theme.of(context).colorScheme;
    final foreground = color ?? scheme.onSurfaceVariant;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p12,
        vertical: AppMetrics.p8,
      ),
      child: Row(
        children: [
          if (leading != null)
            leading
          else if (icon != null)
            Icon(icon, size: AppIconSize.inlineGlyph, color: foreground),
          const SizedBox(width: AppMetrics.p8),
          Expanded(
            child: Text(
              label,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: context.typeRoles.bodyDense.copyWith(color: foreground),
            ),
          ),
          ?action,
        ],
      ),
    );
  }

  Widget _buildSpecialMentionTile(
    BuildContext context, {
    required IconData icon,
    required String username,
    required String subtitle,
    required VoidCallback onTap,
  }) {
    final scheme = Theme.of(context).colorScheme;
    return ListTile(
      dense: true,
      visualDensity: VisualDensity.compact,
      contentPadding: const EdgeInsets.symmetric(horizontal: AppMetrics.p12),
      leading: CircleAvatar(
        backgroundColor: scheme.primary.withValues(alpha: 0.1),
        child: Icon(icon, color: scheme.primary, size: AppIconSize.action),
      ),
      title: Text(
        username,
        style: TextStyle(fontWeight: FontWeight.w600, color: scheme.primary),
      ),
      subtitle: Text(
        subtitle,
        style: context.typeRoles.labelMicro.copyWith(
          color: scheme.onSurfaceVariant,
        ),
      ),
      onTap: onTap,
    );
  }

  Widget _buildUserMentionTile(
    BuildContext context, {
    required UserSearch user,
    required VoidCallback onTap,
  }) {
    final scheme = Theme.of(context).colorScheme;
    return ListTile(
      dense: true,
      visualDensity: VisualDensity.compact,
      contentPadding: const EdgeInsets.symmetric(horizontal: AppMetrics.p12),
      leading: HybridAvatar(
        userId: user.userId,
        size: 32,
        savedAvatarUrl: user.avatarUrl,
      ),
      title: Text(
        '@${user.username}',
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(fontWeight: FontWeight.w600, color: scheme.secondary),
      ),
      trailing: Icon(
        Icons.alternate_email,
        size: AppIconSize.inlineGlyph,
        color: scheme.primary,
      ),
      onTap: onTap,
    );
  }
}
