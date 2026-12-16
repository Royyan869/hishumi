import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/helpers/user_identity_formatter.dart';
import 'package:hishumi/features/search/search/domain/entities/user_search.dart';

/// User List Item Widget untuk New Chat Screen.
///
/// Canonical shape (C1B2): the row consumes the lightweight [UserSearch]
/// projection from the search domain — it never touches ProfileEntity or any
/// profile metadata (location / farm / verification). Identity label is the
/// canonical handle only (Owner truth: public identity = username).
class NewChatUserListWidget extends ConsumerWidget {
  final UserSearch user;

  const NewChatUserListWidget({super.key, required this.user});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    return InkWell(
      onTap: () => _handleTap(context, ref),
      child: Container(
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p16,
          vertical: AppMetrics.p12,
        ),
        decoration: BoxDecoration(
          border: Border(
            bottom: BorderSide(color: scheme.outlineVariant, width: 0.5),
          ),
        ),
        child: Row(
          children: [
            // Avatar — canonical: image or user icon. No initials exist
            // anywhere in the app (Owner decision 2026-09-24). The search
            // projection's avatarUrl is wired as the instant fallback while
            // AvatarCacheService resolves the fresh URL in the background.
            HybridAvatar(
              userId: user.userId,
              savedAvatarUrl: user.avatarUrl,
              size: 40,
            ),
            const SizedBox(width: 12),

            // Identity — canonical handle only: '@username', or the neutral
            // missing-identity label when the username is blank. No location
            // / farm / verification data exists in the search projection.
            // Never an identifier-derived fallback.
            Expanded(
              child: Text(
                UserIdentityFormatter.formatHandle(user.username) ??
                    context.l10n.identityUnavailable,
                style: context.typeRoles.titleCompact.copyWith(
                  fontWeight: FontWeight.w500,
                  color: scheme.onSurface,
                ),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ),

            // Arrow icon
            Icon(Icons.chevron_right, color: scheme.onSurfaceVariant),
          ],
        ),
      ),
    );
  }

  void _handleTap(BuildContext context, WidgetRef ref) {
    // Live principal read at tap time — never a captured constructor prop,
    // so a principal switch between build and tap cannot start a chat as
    // the stale identity.
    final livePrincipalId = ref.read(currentUserIdProvider);

    // Self-chat guard uses the same live principal.
    if (livePrincipalId == user.userId) return;

    // Check email verification before starting new chat
    final isEmailVerified = ref.read(isEmailVerifiedProvider);

    if (!isEmailVerified) {
      AppSnackBar.showWarning(
        context,
        context.l10n.chatEmailVerifyNewConversation,
      );
      return;
    }

    // LIFECYCLE CONTRACT: selection only navigates — it must NEVER create the
    // conversation. The pending-direct thread resolves an existing room
    // read-only on open; the first accepted message creates one atomically
    // server-side, so backing out of the thread leaves no phantom row in
    // Messages. Send-time failures (including being blocked) surface inside
    // the thread through the canonical error handling.
    if (context.canPop()) {
      context.pop();
    }
    context.push(RoutePaths.chatDirectWith(user.userId));
  }
}
