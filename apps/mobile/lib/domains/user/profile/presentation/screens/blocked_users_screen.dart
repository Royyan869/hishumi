import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/presentation/labels/block_action_labels.dart';
import 'package:hishumi/shared/presentation/labels/relative_time_labels.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/providers/block_state_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/blocked_users_provider.dart';

/// Blocked Users Screen
/// Displays list of users that have been blocked by the current user
///
/// Features:
/// - View blocked users list
/// - Unblock users
/// - Empty state
///
/// Size: < 250 lines (per GUIDELINES)
class BlockedUsersScreen extends ConsumerWidget {
  const BlockedUsersScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final authState = ref.watch(authControllerProvider);

    if (authState is! AuthStateAuthenticated) {
      return Scaffold(
        appBar: AppBarCustom(title: context.l10n.settingsBlockedUsersTitle),
        body: Center(
          child: Text(
            context.l10n.blockedLoginRequired,
            style: TextStyle(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ),
      );
    }

    final blockedUsersAsync = ref.watch(
      blockedUsersProvider(authState.user.id),
    );

    return Scaffold(
      appBar: AppBarCustom(title: context.l10n.settingsBlockedUsersTitle),
      body: SafeArea(
        child: blockedUsersAsync.when(
          data: (blockedUsers) {
            if (blockedUsers.isEmpty) {
              return _buildEmptyState(context);
            }

            return ListView.builder(
              padding: const EdgeInsets.symmetric(vertical: AppMetrics.p8),
              itemCount: blockedUsers.length,
              itemBuilder: (context, index) {
                final blockedUser = blockedUsers[index];
                return _BlockedUserTile(
                  userId: blockedUser.id,
                  username: blockedUser.username,
                  avatarUrl: blockedUser.avatarUrl,
                  blockedAt: blockedUser.blockedAt,
                  onUnblock: () => _handleUnblock(
                    context,
                    ref,
                    authState.user.id,
                    blockedUser.id,
                    blockedUser.username,
                  ),
                );
              },
            );
          },
          loading: () => const Center(child: CircularProgressIndicator()),
          error: (error, _) => Center(
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Icon(
                  Icons.error_outline,
                  size: AppIconSize.display,
                  color: Theme.of(context).colorScheme.error,
                ),
                const SizedBox(height: 16),
                Text(
                  context.l10n.blockedLoadFailed,
                  style: context.typeRoles.titleCompact.copyWith(
                    color: Theme.of(context).colorScheme.onSurface,
                  ),
                ),
                const SizedBox(height: 8),
                Text(
                  context.l10n.pageErrorMessage,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 16),
                FilledButton.icon(
                  // Retry re-reads the list through Riverpod — a fresh
                  // provider evaluation, not a side request.
                  onPressed: () => ref.invalidate(
                    blockedUsersProvider(authState.user.id),
                  ),
                  icon: const Icon(Icons.refresh),
                  label: Text(context.l10n.retryAction),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildEmptyState(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p32),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.block_outlined,
              size: AppIconSize.display,
              color: scheme.onSurfaceVariant,
            ),
            const SizedBox(height: 16),
            Text(
              context.l10n.blockedEmptyTitle,
              style: context.typeRoles.titleSection.copyWith(
                fontWeight: FontWeight.bold,
                color: scheme.onSurface,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              context.l10n.blockedEmptyBody,
              style: context.typeRoles.bodyDense.copyWith(
                color: scheme.onSurfaceVariant,
                height: 1.5,
              ),
              textAlign: TextAlign.center,
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _handleUnblock(
    BuildContext context,
    WidgetRef ref,
    String currentUserId,
    String blockedUserId,
    String username,
  ) async {
    final confirmed = await AppDialog.confirm(
      context: context,
      title: context.l10n.blockedUnblockTitle,
      message: context.l10n.blockedUnblockMessage(username),
      confirmLabel: context.l10n.blockedUnblockConfirm,
      cancelLabel: context.l10n.cancel,
    );

    if (!confirmed || !context.mounted) return;
    // Single mutation authority: the notifier performs the unblock,
    // invalidates both the canonical set and the manage list, and tracks
    // per-target pending state for the row spinner.
    final success = await ref
        .read(blockActionsProvider.notifier)
        .unblockUser(targetUserId: blockedUserId, targetDisplayName: username);
    if (!context.mounted) return;
    if (success) {
      AppSnackBar.showSuccess(context, context.l10n.blockedUnblocked);
    } else {
      final failure = ref.read(blockActionsProvider).failure;
      AppSnackBar.showError(
        context,
        blockActionFailureMessage(
          context.l10n,
          failure ?? BlockActionFailure.unblockFailed,
        ),
      );
    }
  }
}

/// Blocked User List Tile Widget
class _BlockedUserTile extends ConsumerWidget {
  final String userId;
  final String username;
  final String? avatarUrl;
  final DateTime blockedAt;
  final VoidCallback onUnblock;

  const _BlockedUserTile({
    required this.userId,
    required this.username,
    this.avatarUrl,
    required this.blockedAt,
    required this.onUnblock,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    // Per-row single-flight: the button is inert with a spinner while this
    // row's unblock is running; other rows stay interactive.
    final isPending = ref.watch(
      blockActionsProvider.select((s) => s.pendingTargetIds.contains(userId)),
    );

    return ListTile(
      contentPadding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p16,
        vertical: AppMetrics.p8,
      ),
      leading: ProfileAvatar(userId: userId, size: 48, imageUrl: avatarUrl),
      title: Text(
        '@$username',
        style: TextStyle(fontWeight: FontWeight.w600, color: scheme.onSurface),
      ),
      subtitle: Text(
        context.l10n.blockedSince(context.formatRelativeTime(blockedAt)),
        style: context.typeRoles.labelMicro.copyWith(
          color: scheme.onSurfaceVariant,
        ),
      ),
      trailing: OutlinedButton(
        onPressed: isPending ? null : onUnblock,
        style: OutlinedButton.styleFrom(
          padding: const EdgeInsets.symmetric(
            horizontal: AppMetrics.p16,
            vertical: AppMetrics.p8,
          ),
        ),
        child:
            isPending
                ? const SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
                : Text(
                  context.l10n.blockedUnblockConfirm,
                  style: Theme.of(
                    context,
                  ).textTheme.labelLarge?.copyWith(
                    color: scheme.primary,
                    fontWeight: FontWeight.w600,
                  ),
                ),
      ),
    );
  }
}
