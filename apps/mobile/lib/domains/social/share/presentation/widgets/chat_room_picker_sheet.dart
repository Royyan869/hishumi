import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/new_chat_user_search_provider.dart';
import 'package:hishumi/domains/chat/chat/presentation/utils/chat_identity_display.dart';
import 'package:hishumi/features/search/search/domain/entities/user_search.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/helpers/user_identity_formatter.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart'
    show currentUserIdProvider;
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/profile_avatar.dart';

/// Selected recipient of a Share-to-Chat send.
///
/// Either an existing conversation room (canonical room list selection) or a
/// user found through search who may not have a room with the sender yet —
/// the direct atomic send path addresses that user by id instead.
sealed class ChatRoomPickerResult {
  const ChatRoomPickerResult();
}

/// An existing chat room picked from the canonical room list. The share is
/// sent through the room-scoped send path.
class RoomChatRecipient extends ChatRoomPickerResult {
  final String roomId;

  const RoomChatRecipient(this.roomId);
}

/// A user picked from search results. The share is sent through the atomic
/// direct-message path (`POST /chat/direct/:user_id/messages`) — the server
/// resolves (or creates in the same transaction as the message) the pair
/// room, so no empty room is ever left behind.
class UserChatRecipient extends ChatRoomPickerResult {
  final String userId;

  const UserChatRecipient(this.userId);
}

/// Bottom sheet for choosing the recipient a shared object is sent to.
///
/// Two discovery surfaces in one picker:
///  - the canonical room list ([chatListProvider]) for existing conversations;
///  - user search via [newChatUserSearchProvider] (canonical
///    `GET /api/v1/search/users`) so any active user can receive a share,
///    including users who have never chatted with the sender.
///
/// Self-exclusion is delegated to the search provider (live principal); block
/// and access rules are enforced by the canonical backend endpoints on both
/// search and send. Returns the selected [ChatRoomPickerResult], or null when
/// the user dismisses without choosing (cancel sends nothing).
class ChatRoomPickerSheet extends ConsumerStatefulWidget {
  const ChatRoomPickerSheet({super.key});

  /// Show the picker. Completes with the chosen recipient, or null on cancel.
  static Future<ChatRoomPickerResult?> show({required BuildContext context}) {
    return AppBottomSheetBase.show<ChatRoomPickerResult>(
      context: context,
      title: context.l10n.shareDestinationSendToChat,
      trailing: IconButton(
        icon: Icon(Icons.close, semanticLabel: context.l10n.close),
        onPressed: () => Navigator.of(context).pop(),
        padding: EdgeInsets.zero,
        constraints: const BoxConstraints(),
      ),
      content: const ChatRoomPickerSheet(),
    );
  }

  @override
  ConsumerState<ChatRoomPickerSheet> createState() =>
      _ChatRoomPickerSheetState();
}

class _ChatRoomPickerSheetState extends ConsumerState<ChatRoomPickerSheet> {
  final TextEditingController _searchController = TextEditingController();
  String _searchQuery = '';

  @override
  void initState() {
    super.initState();
    // Populate the canonical room list on first open; a cached list is
    // reused as-is (loadChats is a no-op while a load is in flight).
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final userId = ref.read(currentUserIdProvider);
      final chats = ref.read(chatListProvider).chats;
      if (userId.isNotEmpty && chats.isEmpty) {
        ref.read(chatListProvider.notifier).loadChats(userId);
      }
    });
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final userId = ref.watch(currentUserIdProvider);
    final listState = ref.watch(chatListProvider);

    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        _buildSearchField(scheme),
        Flexible(
          child: _searchQuery.isEmpty
              ? _buildRoomList(context, userId, listState)
              : _buildSearchResults(context),
        ),
        const SizedBox(height: AppMetrics.p24),
      ],
    );
  }

  Widget _buildSearchField(ColorScheme scheme) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        AppMetrics.p0,
        AppMetrics.p12,
        AppMetrics.p0,
        AppMetrics.p12,
      ),
      child: TextField(
        controller: _searchController,
        onChanged: (value) {
          setState(() {
            _searchQuery = value.trim();
          });
        },
        decoration:
            AppTheme.searchDecoration(
              scheme,
              hintText: context.l10n.sharePickerSearchHint,
            ).copyWith(
              prefixIcon: const Icon(Icons.search),
              suffixIcon: _searchQuery.isNotEmpty
                  ? IconButton(
                      icon: Icon(
                        Icons.clear,
                        semanticLabel: context.l10n.newChatSearchClear,
                      ),
                      onPressed: () {
                        _searchController.clear();
                        setState(() {
                          _searchQuery = '';
                        });
                      },
                    )
                  : null,
            ),
      ),
    );
  }

  /// Search results for the active query — the canonical user-search provider
  /// (GET /search/users) with self-exclusion on the live principal. Block and
  /// access rules are enforced server-side on this endpoint and again on the
  /// direct send.
  Widget _buildSearchResults(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final searchAsync = ref.watch(newChatUserSearchProvider(_searchQuery));

    return searchAsync.when(
      loading: () => const Padding(
        padding: EdgeInsets.symmetric(vertical: AppMetrics.p24),
        child: Center(child: CircularProgressIndicator()),
      ),
      error: (error, stack) => Padding(
        padding: const EdgeInsets.symmetric(vertical: AppMetrics.p24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              context.l10n.sharePickerSearchFailed,
              style: Theme.of(context).textTheme.bodyMedium,
            ),
            const SizedBox(height: 12),
            OutlinedButton(
              onPressed: () =>
                  ref.invalidate(newChatUserSearchProvider(_searchQuery)),
              child: Text(context.l10n.sellerWizardRetry),
            ),
          ],
        ),
      ),
      data: (List<UserSearch> users) {
        if (users.isEmpty) {
          return Padding(
            padding: const EdgeInsets.symmetric(vertical: AppMetrics.p24),
            child: Text(
              context.l10n.sharePickerUserNotFound,
              style: Theme.of(context).textTheme.bodyMedium,
              textAlign: TextAlign.center,
            ),
          );
        }

        return ListView.separated(
          shrinkWrap: true,
          itemCount: users.length,
          separatorBuilder: (_, _) => Divider(
            height: 1,
            color: Theme.of(context).colorScheme.outlineVariant,
          ),
          itemBuilder: (context, index) {
            final user = users[index];
            return _buildUserRow(context, scheme, user);
          },
        );
      },
    );
  }

  Widget _buildUserRow(
    BuildContext context,
    ColorScheme scheme,
    UserSearch user,
  ) {
    // Canonical identity label: the @username handle (Owner truth: public
    // identity is username only). Blank usernames collapse to the neutral
    // missing-identity label — never an identifier-derived fallback.
    final displayName =
        UserIdentityFormatter.formatHandle(user.username) ??
        context.l10n.identityUnavailable;
    return InkWell(
      onTap: () => Navigator.pop(context, UserChatRecipient(user.userId)),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: AppMetrics.p12),
        child: Row(
          children: [
            ProfileAvatar(
              userId: user.userId,
              size: 44,
              imageUrl: user.avatarUrl,
              showShadow: false,
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Text(
                displayName,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  fontWeight: FontWeight.w600,
                  color: scheme.onSurface,
                ),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ),
            Icon(Icons.chevron_right, color: scheme.onSurfaceVariant),
          ],
        ),
      ),
    );
  }

  Widget _buildRoomList(
    BuildContext context,
    String userId,
    ChatListState listState,
  ) {
    if (listState.isLoading && listState.chats.isEmpty) {
      return const Padding(
        padding: EdgeInsets.symmetric(vertical: AppMetrics.p24),
        child: Center(child: CircularProgressIndicator()),
      );
    }

    if (listState.hasError && listState.chats.isEmpty) {
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: AppMetrics.p24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              context.l10n.sharePickerLoadRoomsFailed,
              style: Theme.of(context).textTheme.bodyMedium,
            ),
            const SizedBox(height: 12),
            OutlinedButton(
              onPressed: () => ref
                  .read(chatListProvider.notifier)
                  .loadChats(userId, isRefresh: true),
              child: Text(context.l10n.sellerWizardRetry),
            ),
          ],
        ),
      );
    }

    if (listState.chats.isEmpty) {
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: AppMetrics.p24),
        child: Text(
          context.l10n.sharePickerEmptyRooms,
          style: Theme.of(context).textTheme.bodyMedium,
          textAlign: TextAlign.center,
        ),
      );
    }

    return ListView.separated(
      shrinkWrap: true,
      itemCount: listState.chats.length,
      separatorBuilder: (_, _) => Divider(
        height: 1,
        color: Theme.of(context).colorScheme.outlineVariant,
      ),
      itemBuilder: (context, index) {
        final chat = listState.chats[index];
        return _buildRoomRow(context, userId, chat);
      },
    );
  }

  Widget _buildRoomRow(BuildContext context, String userId, Chat chat) {
    final scheme = Theme.of(context).colorScheme;
    String otherId;
    String displayName;
    String? avatarUrl;
    try {
      otherId = chat.getOtherParticipantId(userId);
      // Canonical peer resolution, same contract as ChatCard: degraded →
      // redaction, active-but-nameless → neutral missing label, missing
      // lifecycle → fail-closed. Never a UUID-derived fallback.
      final lifecycle = chat.getOtherParticipantLifecycle(userId);
      displayName = resolveChatPeerDisplayName(
        l10n: context.l10n,
        participantNames: chat.participantNames,
        otherUserId: otherId,
        lifecycle: lifecycle,
      );
      // Redacted peers never surface a network image; an active peer keeps
      // its genuine envelope avatar even when the name is missing.
      avatarUrl = lifecycle.isDegraded
          ? null
          : chat.participantAvatars[otherId];
    } catch (_) {
      otherId = '';
      displayName = context.l10n.sharePickerConversationFallback;
      avatarUrl = null;
    }
    final preview = chat.lastMessage?.content.trim() ?? '';

    return InkWell(
      onTap: () => Navigator.pop(context, RoomChatRecipient(chat.id)),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: AppMetrics.p12),
        child: Row(
          children: [
            ProfileAvatar(
              userId: otherId,
              size: 44,
              imageUrl: avatarUrl,
              showShadow: false,
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(
                    displayName,
                    style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                      fontWeight: FontWeight.w600,
                      color: scheme.onSurface,
                    ),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                  if (preview.isNotEmpty)
                    Text(
                      preview,
                      style: Theme.of(context).textTheme.bodySmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                ],
              ),
            ),
            Icon(Icons.chevron_right, color: scheme.onSurfaceVariant),
          ],
        ),
      ),
    );
  }
}
