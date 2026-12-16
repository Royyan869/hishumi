import 'dart:async';

import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:hishumi/core/api/api_error_codes.dart' as api_codes;
import 'chat_state.dart';
import 'package:hishumi/core/media/media_upload_config.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/core/providers/core_providers.dart'
    show s3ServiceProvider;
import 'package:hishumi/domains/chat/chat/data/dto/chat_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_room_event_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart'
    show WebSocketEventType;
import 'package:hishumi/domains/chat/chat/data/mappers/chat_mapper.dart';
import 'package:hishumi/domains/chat/chat/data/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_recovery_registry.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/domain/usecases/chat_usecases.dart';
import 'package:hishumi/domains/system/notification/presentation/providers/notification_list_provider.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_providers.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart'
    show currentUserIdProvider;

part 'chat_notifier.g.dart';

/// Classifies a failed send as blocked (peer blocked either party).
///
/// Machine code wins: backend `USER_BLOCKED` (HTTP 403 from the chat guards)
/// is the authority. The message-substring fallback applies only when no code
/// survived the transport — structured error codes must never be
/// message-matched, and transport/network errors must never read as a block.
bool isBlockedSendFailure({required String? code, String? message}) {
  if (code == api_codes.userBlocked) return true;
  if (code != null) return false;
  return message?.toLowerCase().contains('blocked') ?? false;
}

// ========================================
// Chat List Notifier
// ========================================

/// Chat List Notifier - Manages chat list state
@riverpod
class ChatList extends _$ChatList {
  // Concurrency guards to prevent race conditions
  String? _loadingAccountId;
  bool _isGettingOrCreate = false;
  final Map<String, DateTime> _roomLastMessageAtByChatId = {};

  /// Account identity this notifier's state belongs to. Established from the
  /// authenticated session in [build] (or adopted by the first load in
  /// tests/host scopes). Every async apply is checked against it.
  String _accountId = '';
  bool _lastLiveAccountWasNonEmpty = false;
  int _accountGeneration = 0;

  /// Monotonic realtime-event sequence. REST snapshots capture the sequence
  /// they started at so an event observed during the request can never be
  /// overwritten by a response that predates it.
  int _eventSequence = 0;
  final Map<String, int> _roomEventSequence = {};
  final Map<String, DateTime> _roomUpdatedAtByChatId = {};

  /// Canonical read boundary per room: `(at, messageId)`. Learned from a
  /// successful read receipt or from a server-issued `read_at` room event.
  /// The id is the deterministic tie-break, never a clock.
  final Map<String, DateTime> _roomReadBoundaryAt = {};
  final Map<String, String?> _roomReadMessageId = {};

  /// Canonical unread count at the read boundary. A partial read that leaves a
  /// newer unseen message unread must preserve that count, not force zero.
  final Map<String, int> _roomReadUnreadAt = {};

  @override
  ChatListState build() {
    // AUTH IDENTITY IS THE ACCOUNT AUTHORITY. Watching it means an account
    // switch rebuilds this notifier BEFORE the new account's UI can read it,
    // regardless of whether an autoDispose happened to run.
    final liveAccountId = ref.watch(currentUserIdProvider);
    if (liveAccountId.isNotEmpty && liveAccountId != _accountId) {
      _switchAccount(liveAccountId);
    } else if (liveAccountId.isEmpty && _lastLiveAccountWasNonEmpty) {
      // Logout: the previous account's rows, unread counts, and boundaries
      // must die synchronously.
      _switchAccount('');
    }
    _lastLiveAccountWasNonEmpty = liveAccountId.isNotEmpty;

    ref.listen(chatRoomEventsProvider, (_, next) {
      next.when(
        data: _handleChatRoomEvent,
        loading: () {},
        error: (Object? error, StackTrace? stackTrace) {
          // Room-event transport failures are non-fatal. Keep the
          // chat-list state alive and let REST remain the recovery path.
        },
      );
    });
    ref.onDispose(_clearAccountScopedState);
    return ChatListState(accountId: _accountId);
  }

  /// Drops every account-scoped piece of in-memory state. The active account
  /// identity itself is set by the caller.
  void _clearAccountScopedState() {
    _roomLastMessageAtByChatId.clear();
    _roomEventSequence.clear();
    _roomUpdatedAtByChatId.clear();
    _roomReadBoundaryAt.clear();
    _roomReadMessageId.clear();
    _roomReadUnreadAt.clear();
    _eventSequence = 0;
  }

  void _switchAccount(String accountId) {
    _accountId = accountId;
    _accountGeneration++;
    _loadingAccountId = null;
    _isGettingOrCreate = false;
    _clearAccountScopedState();
  }

  /// True when this async caller no longer owns the active session.
  bool _isStaleAccountRequest(String requestAccount, int requestGeneration) {
    if (!ref.mounted) return true;
    if (requestGeneration != _accountGeneration) return true;
    if (_accountId != requestAccount) return true;
    final live = ref.read(currentUserIdProvider);
    return live.isNotEmpty && live != requestAccount;
  }

  ChatRepository get _repository => ref.read(chatRepositoryProvider);

  /// Load user's chats.
  ///
  /// LOADING FOUNDATION CONTRACT:
  /// - First load (no chats cached): [ChatListState.isLoading] drives the
  ///   full-content [LoadingIndicator]; failure sets [ChatListState.error]
  ///   (PageErrorState).
  /// - Refresh ([isRefresh] with chats cached): chats are NEVER cleared.
  ///   [ChatListState.isRefreshing] drives the update indicator while
  ///   last-known-good chats stay visible; failure sets
  ///   [ChatListState.refreshError] with an inline indication.
  Future<void> loadChats(String userId, {bool isRefresh = false}) async {
    if (userId.isEmpty) return;

    // A caller from a prior session must never write into the active account.
    final liveUserId = ref.read(currentUserIdProvider);
    if (liveUserId.isNotEmpty && liveUserId != userId) return;
    if (_accountId.isEmpty) {
      _accountId = userId;
    }
    if (_accountId != userId) return;

    // Guard concurrent calls FOR THE SAME ACCOUNT only. A new account's load
    // must not be blocked by the old account's in-flight request.
    if (_loadingAccountId == userId) return;

    final requestAccount = userId;
    final requestGeneration = _accountGeneration;
    final refreshingWithData = isRefresh && state.chats.isNotEmpty;
    final snapshot = List.of(state.chats);
    final requestSequence = _eventSequence;

    try {
      _loadingAccountId = userId;
      if (refreshingWithData) {
        state = state.copyWith(
          accountId: userId,
          isRefreshing: true,
          clearRefreshError: true,
        );
      } else {
        state = state.copyWith(
          accountId: userId,
          chats: const [],
          isLoading: true,
          clearError: true,
          clearRefreshError: true,
        );
      }

      final result = await _repository.getUserChats(userId: userId);

      // THE ACCOUNT GUARD: a late response from account A is inert once the
      // session belongs to B (or to nobody). This is the authority check, not
      // a UI cleanup.
      if (_isStaleAccountRequest(requestAccount, requestGeneration)) return;

      result.fold(
        (error) {
          if (refreshingWithData) {
            state = state.copyWith(
              chats: snapshot,
              isLoading: false,
              isRefreshing: false,
              hasRefreshError: true,
            );
          } else {
            state = state.failure();
          }
        },
        (chats) {
          final activeChats = chats.where((chat) {
            return !chat.isDeletedBy(userId);
          }).toList();

          final converged = _mergeRestSnapshot(
            activeChats,
            requestSequence: requestSequence,
          );
          state = ChatListState(
            accountId: requestAccount,
            chats: _sortChats(converged),
            hasMore: false,
          );
        },
      );
    } finally {
      if (_loadingAccountId == requestAccount) {
        _loadingAccountId = null;
      }
    }
  }

  /// EXPLICIT start-conversation action (repository get-or-create).
  ///
  /// NOT a conversation-open path: chat entry points must use the pending-
  /// direct thread (findDirectRoom on open, sendDirectMessage on first send)
  /// so opening a chat can never create a persistent empty room. The only
  /// production caller is the for-sale negotiation offer sheet, which starts
  /// a negotiation (an intentional business action that provisions the room
  /// for its proposal message).
  Future<Chat?> getOrCreateChat({
    required String userId,
    required String otherUserId,
  }) async {
    if (userId.isEmpty) return null;
    final liveUserId = ref.read(currentUserIdProvider);
    if (liveUserId.isNotEmpty && liveUserId != userId) return null;
    if (_accountId.isEmpty) _accountId = userId;
    if (_accountId != userId) return null;

    // Guard against concurrent calls for the same account.
    if (_isGettingOrCreate) return null;

    final requestGeneration = _accountGeneration;
    try {
      _isGettingOrCreate = true;
      state = state.copyWith(
        accountId: userId,
        isLoading: true,
        clearError: true,
      );

      final result = await _repository.getOrCreateChat(
        participantIds: [userId, otherUserId],
      );

      if (_isStaleAccountRequest(userId, requestGeneration)) return null;

      return result.fold(
        (error) {
          state = state.failure();
          return null;
        },
        (chat) {
          _mergeChat(chat);
          return chat;
        },
      );
    } finally {
      if (requestGeneration == _accountGeneration) {
        _isGettingOrCreate = false;
      }
    }
  }

  void removeChat(String chatId) {
    _roomLastMessageAtByChatId.remove(chatId);
    _roomEventSequence.remove(chatId);
    _roomUpdatedAtByChatId.remove(chatId);
    _roomReadBoundaryAt.remove(chatId);
    _roomReadMessageId.remove(chatId);
    _roomReadUnreadAt.remove(chatId);
    final updatedChats = state.chats
        .where((chat) => chat.id != chatId)
        .toList();
    state = state.copyWith(chats: updatedChats);
  }

  void updateChat(Chat updatedChat) {
    _mergeChat(updatedChat);
  }

  /// Applies the canonical server receipt of a successful read for ONE room.
  ///
  /// This is the local convergence authority after `POST /chat/rooms/:id/read`.
  /// It does not wait for the WebSocket echo. Only the read room changes; the
  /// total unread provider is derived from the same room state.
  ///
  /// ORDERING IS BY BOUNDARY, NOT ARRIVAL. A late response for an older read
  /// cannot regress a newer boundary, and a receipt whose boundary is older
  /// than a message already known cannot erase that message's unread.
  void applyReadReceipt(ChatReadReceipt receipt, {required String viewerId}) {
    // A receipt belongs to the account that issued it. Never let account A's
    // late read response mutate account B's list.
    if (viewerId.isEmpty) return;
    if (state.accountId.isNotEmpty && state.accountId != viewerId) return;
    final liveAccountId = ref.read(currentUserIdProvider);
    if (liveAccountId.isNotEmpty && liveAccountId != viewerId) return;

    final knownAt = _roomReadBoundaryAt[receipt.roomId];
    final knownId = _roomReadMessageId[receipt.roomId];

    if (knownAt != null &&
        compareChatBoundary(
              receipt.lastReadAt,
              receipt.lastReadMessageId,
              knownAt,
              knownId,
            ) <
            0) {
      // A late response from an older read must not regress a newer receipt.
      return;
    }

    _roomReadBoundaryAt[receipt.roomId] = receipt.lastReadAt;
    _roomReadMessageId[receipt.roomId] = receipt.lastReadMessageId;

    // Mark the room as advanced so an in-flight REST snapshot that started
    // before the read cannot overwrite this receipt with its older unread.
    _eventSequence++;
    _roomEventSequence[receipt.roomId] = _eventSequence;

    final existingIndex = state.chats.indexWhere(
      (chat) => chat.id == receipt.roomId,
    );
    if (existingIndex < 0) return;

    final existingChat = state.chats[existingIndex];
    final latestMessage = existingChat.lastMessage;
    final knownLastAt =
        _roomLastMessageAtByChatId[receipt.roomId] ?? latestMessage?.createdAt;
    // A tracked timestamp later than the last message we can name means the
    // newest content is beyond the receipt: treat it as newer (no identity).
    final latestId =
        latestMessage != null && latestMessage.createdAt == knownLastAt
        ? latestMessage.id
        : null;

    final receiptCoversKnownLatest =
        knownLastAt == null ||
        compareChatBoundary(
              knownLastAt,
              latestId,
              receipt.lastReadAt,
              receipt.lastReadMessageId,
            ) <=
            0;

    final int effectiveUnread;
    if (receiptCoversKnownLatest) {
      // The receipt covers everything this client knows about. The server
      // count is authoritative (it may still be > 0 if a message arrived
      // server-side after the boundary).
      effectiveUnread = receipt.unreadCount;
    } else {
      // Partial read: content newer than the receipt boundary is already known.
      // Never drop its unread. A message from the other participant means at
      // least one unread unit; the existing floor is preserved as well.
      final newerIncoming =
          latestMessage != null && latestMessage.senderId != viewerId;
      final preserved = existingChat.roomUnreadCount;
      effectiveUnread = [
        receipt.unreadCount,
        preserved,
        if (newerIncoming) 1,
      ].reduce((a, b) => a > b ? a : b);
    }
    _roomReadUnreadAt[receipt.roomId] = effectiveUnread;

    final nextChats = <Chat>[...state.chats];
    nextChats[existingIndex] = nextChats[existingIndex].copyWith(
      unreadCount: effectiveUnread,
    );
    state = state.copyWith(chats: nextChats);
    // The server receipt changes the badge total; re-read the projection.
    reconcileChatUnreadSummary(ref, viewerId);
  }

  /// Marks every room that has unread messages as read. Each room converges
  /// only through its own SUCCESSFUL server receipt â€” a failed read keeps its
  /// unread count, and a newer unseen message left unread by a partial read is
  /// preserved.
  Future<void> markAllRead(String userId) async {
    if (userId.isEmpty) return;
    if (state.accountId.isNotEmpty && state.accountId != userId) return;

    final unreadRooms = state.chats
        .where((chat) => chat.roomUnreadCount > 0)
        .toList();
    for (final chat in unreadRooms) {
      try {
        await ref.read(chatDetailProvider(chat.id).notifier).markAsRead(userId);
      } catch (_) {
        // One failed room must not block the remaining rooms â€” and it must
        // never be zeroed locally. Only a SUCCESSFUL receipt converges a room.
      }
    }
  }

  void clearError() {
    if (state.hasError || state.hasRefreshError) {
      state = state.copyWith(clearError: true, clearRefreshError: true);
    }
  }

  /// Dismisses the inline refresh-failure indication; cached chats stay.
  void clearRefreshError() {
    if (state.hasRefreshError) {
      state = state.copyWith(clearRefreshError: true);
    }
  }

  void _handleChatRoomEvent(ChatRoomEventDto event) {
    // ACCOUNT-SCOPED REALTIME: a frame from a previous session must never
    // merge a room/unread into the new account's list. The coordinator stamps
    // each event with the session it was dispatched under.
    if (state.accountId.isEmpty) return;
    final liveAccountId = ref.read(currentUserIdProvider);
    if (liveAccountId.isNotEmpty && liveAccountId != state.accountId) return;
    final eventAccountId = event.viewerUserId;
    if (eventAccountId != null && eventAccountId != state.accountId) return;

    try {
      final readAt = event.readAt;
      if (readAt != null) {
        final knownAt = _roomReadBoundaryAt[event.roomId];
        final knownId = _roomReadMessageId[event.roomId];
        if (knownAt == null ||
            compareChatBoundary(readAt, event.readMessageId, knownAt, knownId) >
                0) {
          _roomReadBoundaryAt[event.roomId] = readAt;
          _roomReadMessageId[event.roomId] = event.readMessageId;
          _roomReadUnreadAt[event.roomId] = event.unreadCount;
        }
      }

      // Out-of-order safety: a late frame for an older room state must not
      // move the row backward or overwrite newer last-message/unread state.
      if (_isStaleEvent(event.roomId, event.lastMessageAt, event.updatedAt)) {
        return;
      }

      _eventSequence++;
      var merged = _chatFromRoomEvent(event);
      final readAtBoundary = _roomReadBoundaryAt[event.roomId];
      if (readAtBoundary != null &&
          _eventIsCoveredByReadBoundary(event, readAtBoundary)) {
        // This frame describes content at or before the confirmed read
        // boundary. A delayed message frame must not resurrect unread after a
        // read, and must not erase a newer unseen message left unread by a
        // partial read.
        final readUnread = _roomReadUnreadAt[event.roomId] ?? 0;
        final currentIndex = state.chats.indexWhere(
          (chat) => chat.id == event.roomId,
        );
        final currentUnread = currentIndex >= 0
            ? state.chats[currentIndex].roomUnreadCount
            : 0;
        // A read-state frame carries the canonical unread AT the boundary. A
        // plain covered message frame is older than any newer content the
        // client already knows; it may only raise the boundary floor, never
        // lower a newer unread.
        final effectiveUnread = event.readAt != null
            ? readUnread
            : (readUnread > currentUnread ? readUnread : currentUnread);
        merged = merged.copyWith(unreadCount: effectiveUnread);
      }
      _mergeChat(
        merged,
        lastMessageAt: event.lastMessageAt,
        eventSequence: _eventSequence,
      );
      // BADGE: NOT this notifier's authority. The coordinator seam
      // ([applyChatRealtimeEvent]) invalidates the server badge projection for
      // EVERY accepted frame, mounted or not. Invalidating here as well would
      // be a second, conditional authority (and a double REST read).
    } catch (_) {
      // Fail closed: malformed or unexpected room-event payloads are
      // ignored so the list stays on the last known good snapshot.
    }
  }

  /// Whether the message content carried by [event] lies at or before the
  /// room's canonical read boundary.
  bool _eventIsCoveredByReadBoundary(
    ChatRoomEventDto event,
    DateTime boundaryAt,
  ) {
    final lastMessage = event.lastMessage;
    final messageAt = lastMessage?.createdAt ?? event.lastMessageAt;
    final messageId =
        lastMessage != null && lastMessage.createdAt == event.lastMessageAt
        ? lastMessage.id
        : null;
    if (messageId == null) {
      // No message identity to compare: only content STRICTLY older than the
      // boundary is provably covered. A tie stays unread.
      return messageAt.isBefore(boundaryAt);
    }
    return chatBoundaryCovers(
      messageAt,
      messageId,
      boundaryAt,
      _roomReadMessageId[event.roomId],
    );
  }

  bool _isStaleEvent(
    String roomId,
    DateTime lastMessageAt,
    DateTime? updatedAt,
  ) {
    final previousLastMessageAt = _roomLastMessageAtByChatId[roomId];
    if (previousLastMessageAt == null) return false;
    if (lastMessageAt.isBefore(previousLastMessageAt)) return true;
    if (lastMessageAt == previousLastMessageAt && updatedAt != null) {
      final previousUpdatedAt = _roomUpdatedAtByChatId[roomId];
      if (previousUpdatedAt != null && updatedAt.isBefore(previousUpdatedAt)) {
        return true;
      }
    }
    return false;
  }

  void _mergeChat(Chat chat, {DateTime? lastMessageAt, int eventSequence = 0}) {
    final existingIndex = state.chats.indexWhere((item) => item.id == chat.id);
    final previousChats = state.chats;

    final derivedLastMessageAt = lastMessageAt ?? _lastMessageAtForChat(chat);
    final previousLastMessageAt = _roomLastMessageAtByChatId[chat.id];

    if (previousLastMessageAt != null &&
        derivedLastMessageAt.isBefore(previousLastMessageAt)) {
      return;
    }
    final previousUpdatedAt = _roomUpdatedAtByChatId[chat.id];
    if (previousLastMessageAt == derivedLastMessageAt &&
        previousUpdatedAt != null &&
        chat.updatedAt != null &&
        chat.updatedAt!.isBefore(previousUpdatedAt)) {
      return;
    }

    // Keep the greatest known timestamps; never regress on a late frame.
    _roomLastMessageAtByChatId[chat.id] =
        previousLastMessageAt != null &&
            previousLastMessageAt.isAfter(derivedLastMessageAt)
        ? previousLastMessageAt
        : derivedLastMessageAt;
    if (chat.updatedAt != null &&
        (previousUpdatedAt == null ||
            chat.updatedAt!.isAfter(previousUpdatedAt))) {
      _roomUpdatedAtByChatId[chat.id] = chat.updatedAt!;
    }
    if (eventSequence > 0) {
      _roomEventSequence[chat.id] = eventSequence;
    }

    final nextChats = <Chat>[...previousChats];
    if (existingIndex >= 0) {
      final existing = nextChats[existingIndex];
      nextChats[existingIndex] = _mergeChatFields(
        existing: existing,
        incoming: chat,
      );
    } else {
      nextChats.add(chat);
    }

    final shouldPreserveOrder =
        existingIndex >= 0 &&
        previousLastMessageAt != null &&
        previousLastMessageAt == derivedLastMessageAt;

    state = state.copyWith(
      chats: shouldPreserveOrder ? nextChats : _sortChats(nextChats),
    );
  }

  Chat _mergeChatFields({required Chat existing, required Chat incoming}) {
    final mergedLastMessage = _mergeLastMessage(
      existing: existing,
      incoming: incoming,
    );

    return existing.copyWith(
      type: incoming.type,
      participantIds: incoming.participantIds.isNotEmpty
          ? incoming.participantIds
          : existing.participantIds,
      participantNames: incoming.participantNames.isNotEmpty
          ? incoming.participantNames
          : existing.participantNames,
      participantAvatars: incoming.participantAvatars.isNotEmpty
          ? incoming.participantAvatars
          : existing.participantAvatars,
      participantLifecycles: incoming.participantLifecycles.isNotEmpty
          ? incoming.participantLifecycles
          : existing.participantLifecycles,
      participantKycVerified: incoming.participantKycVerified.isNotEmpty
          ? incoming.participantKycVerified
          : existing.participantKycVerified,
      lastMessage: mergedLastMessage,
      createdAt: existing.createdAt,
      updatedAt: _laterDate(existing.updatedAt, incoming.updatedAt),
      // The server is the unread authority: adopt the incoming count when the
      // payload carried one (null = not provided â†’ preserve the known value).
      unreadCount: incoming.unreadCount ?? existing.unreadCount,
      linkedOrderId: incoming.linkedOrderId ?? existing.linkedOrderId,
    );
  }

  Message? _mergeLastMessage({required Chat existing, required Chat incoming}) {
    final next = incoming.lastMessage;
    if (next == null) return existing.lastMessage;
    final current = existing.lastMessage;
    if (current == null) return next;
    // A stale last message must never replace a newer one. Equal timestamps
    // let the incoming copy win (read-state/moderation updates carry the same
    // message identity).
    return next.createdAt.isBefore(current.createdAt) ? current : next;
  }

  DateTime? _laterDate(DateTime? current, DateTime? next) {
    if (current == null) return next;
    if (next == null) return current;
    return next.isAfter(current) ? next : current;
  }

  List<Chat> _sortChats(List<Chat> chats) {
    final sorted = [...chats];
    sorted.sort((a, b) {
      final lastMessageAtA = _lastMessageAtForChat(a);
      final lastMessageAtB = _lastMessageAtForChat(b);
      final lastMessageComparison = lastMessageAtB.compareTo(lastMessageAtA);
      if (lastMessageComparison != 0) {
        return lastMessageComparison;
      }

      final updatedAtA = a.updatedAt ?? a.createdAt;
      final updatedAtB = b.updatedAt ?? b.createdAt;
      final updatedComparison = updatedAtB.compareTo(updatedAtA);
      if (updatedComparison != 0) {
        return updatedComparison;
      }

      return a.id.compareTo(b.id);
    });
    return sorted;
  }

  DateTime _lastMessageAtForChat(Chat chat) {
    return _roomLastMessageAtByChatId[chat.id] ??
        chat.lastMessage?.createdAt ??
        chat.updatedAt ??
        chat.createdAt;
  }

  /// Converges a REST room-list snapshot without letting a stale response
  /// overwrite room state that a realtime event already advanced.
  ///
  /// REST remains the authority for the room SET. For each room, any realtime
  /// event observed after the request started wins; otherwise the REST copy
  /// wins. A room created by a realtime event during the request is preserved.
  List<Chat> _mergeRestSnapshot(
    List<Chat> restChats, {
    required int requestSequence,
  }) {
    final existingById = <String, Chat>{
      for (final chat in state.chats) chat.id: chat,
    };
    final merged = <Chat>[];

    for (final restChat in restChats) {
      final existing = existingById.remove(restChat.id);
      final realtimeAdvanced =
          existing != null &&
          (_roomEventSequence[restChat.id] ?? 0) > requestSequence;

      final Chat chosen = realtimeAdvanced ? existing : restChat;
      merged.add(chosen);

      final restLast = _lastMessageAtForChat(restChat);
      final knownLast = _roomLastMessageAtByChatId[restChat.id];
      _roomLastMessageAtByChatId[restChat.id] = realtimeAdvanced
          ? (knownLast ?? restLast)
          : restLast;
      final restUpdated = restChat.updatedAt;
      if (!realtimeAdvanced && restUpdated != null) {
        _roomUpdatedAtByChatId[restChat.id] = restUpdated;
      }
    }

    // Rooms absent from REST are dropped unless a realtime event created or
    // advanced them during this request.
    for (final entry in existingById.entries) {
      if ((_roomEventSequence[entry.key] ?? 0) > requestSequence) {
        merged.add(entry.value);
      } else {
        _roomLastMessageAtByChatId.remove(entry.key);
        _roomEventSequence.remove(entry.key);
        _roomUpdatedAtByChatId.remove(entry.key);
        _roomReadBoundaryAt.remove(entry.key);
        _roomReadMessageId.remove(entry.key);
        _roomReadUnreadAt.remove(entry.key);
      }
    }

    return merged;
  }

  Chat _chatFromRoomEvent(ChatRoomEventDto event) {
    final payload = <String, dynamic>{
      'id': event.roomId,
      'room_type': event.roomType,
      'other_user_id': event.otherUserId,
      if (event.otherUser != null)
        'other_user': <String, dynamic>{
          'id': event.otherUser!.id,
          'username':
              event.otherUser!.username ?? event.otherUser!.displayName ?? '',
          if (event.otherUser!.displayName != null)
            'display_name': event.otherUser!.displayName,
          if (event.otherUser!.avatarUrl != null)
            'avatar_url': event.otherUser!.avatarUrl,
          if (event.otherUser!.lifecycle != null)
            'lifecycle': event.otherUser!.lifecycle,
          'is_kyc_verified': event.otherUser!.isKycVerified,
        },
      if (event.linkedOrderId != null) 'linked_order_id': event.linkedOrderId,
      if (event.lastMessage != null)
        'last_message': <String, dynamic>{
          'id': event.lastMessage!.id,
          'room_id': event.lastMessage!.roomId,
          'sender_id': event.lastMessage!.senderId,
          'sender_name':
              event.otherUser?.displayName ?? event.otherUser?.username ?? '',
          'message_type': event.lastMessage!.messageType,
          if (event.lastMessage!.body != null) 'body': event.lastMessage!.body,
          if (event.lastMessage!.hasMedia) 'has_media': true,
          if (event.lastMessage!.attachmentJson != null)
            'attachment': event.lastMessage!.attachmentJson,
          'is_hidden': event.lastMessage!.isHidden,
          'created_at': event.lastMessage!.createdAt.toIso8601String(),
        },
      'unread_count': event.unreadCount,
      'created_at': event.createdAt.toIso8601String(),
      'updated_at': event.updatedAt.toIso8601String(),
    };

    final dto = ChatDto.fromJson(payload);
    return ChatMapper.toDomain(dto);
  }
}

// ========================================
// Chat Detail Notifier
// ========================================

/// Chat Detail Notifier - Manages single chat state
///
/// LIFECYCLE AUTHORITY: a conversation becomes persistent exactly when its
/// first message is accepted server-side â€” never when the chat surface is
/// opened. Two modes share this notifier:
///
///  - ADOPTED room (`chatId` is a real room id): reads and writes target that
///    room directly.
///  - PENDING direct chat (`chatId` is [ChatDetail.pendingDirectKey]): the
///    thread is keyed by the OTHER USER's id. Opening resolves an existing
///    room read-only ([ChatRepository.findDirectRoom]); a miss keeps the
///    thread pending and the first send goes through the atomic
///    [ChatRepository.sendDirectMessage] path, which creates the room and the
///    message as one unit. A room event naming the same peer also adopts the
///    room (the conversation may have been created after the read-only miss).
///    Nothing is ever optimistically inserted into the Messages list.
@riverpod
class ChatDetail extends _$ChatDetail {
  // Concurrency guards to prevent race conditions
  bool _isLoadingMessages = false;
  bool _isLoadingMore = false;
  bool _isRefreshingFromEvent = false;

  /// The ONE in-flight room-resolution read for this thread. Repeated taps,
  /// the screen bootstrap and a room event adoption all await the same read
  /// instead of racing separate resolutions that could overwrite each other.
  Future<bool>? _chatLoadInFlight;

  /// True while a still-pending direct thread is adopting a room discovered
  /// from a room event. The newest event is coalesced and drained once.
  bool _isAdoptingPendingRoom = false;
  ChatRoomEventDto? _queuedPendingEvent;

  /// True while a post-reconnect REST reconciliation of this thread is in
  /// flight. Event refreshes are queued behind it so the two paths never
  /// interleave on the same message state.
  bool _isRecovering = false;

  /// One coalesced recovery request that arrived while another refresh was in
  /// flight. It is drained once, so a reconnect burst cannot loop forever.
  bool _recoveryQueued = false;

  /// Server-issued read boundary of the last successful acknowledgement for
  /// this open thread: `(at, messageId)`. Used only to avoid re-reading the
  /// same content; never sent as a read timestamp.
  DateTime? _lastReadBoundaryAt;
  String? _lastReadBoundaryMessageId;

  /// Latest room event that arrived while a REST refresh was in flight. It is
  /// drained once after the current refresh so a burst of events cannot leave
  /// the open thread one message behind.
  ChatRoomEventDto? _queuedRoomEvent;

  /// Account identity this thread was opened under. Async responses from a
  /// prior session must not adopt rooms, send updates, or mutate the Chat List
  /// of the new account.
  String _boundUserId = '';

  static const String _pendingDirectPrefix = 'direct_new:';

  /// Canonical family key for a PENDING direct conversation opened by user id.
  static String pendingDirectKey(String otherUserId) =>
      '$_pendingDirectPrefix$otherUserId';

  /// Whether [key] addresses a pending direct chat instead of a room id.
  static bool isPendingDirectKey(String key) =>
      key.startsWith(_pendingDirectPrefix);

  /// The other user's id while the thread is still pending; null once a real
  /// room has been adopted (or when the family key is a real room id).
  String? get pendingOtherUserId {
    if (!ChatDetail.isPendingDirectKey(chatId)) return null;
    return chatId.substring(_pendingDirectPrefix.length);
  }

  /// The adopted room id, or null while the conversation is still pending.
  ///
  /// For a real-room family key the room id is [chatId] itself â€” independent
  /// of whether the chat SUMMARY has loaded â€” so event matching, reads and
  /// writes keep working during bootstrap. A pending-direct key resolves to
  /// null until a room is adopted.
  String? get _roomId {
    final adopted = state.chat?.id;
    if (adopted != null) return adopted;
    return ChatDetail.isPendingDirectKey(chatId) ? null : chatId;
  }

  /// The actual backend room id for this thread, or null while a pending
  /// direct conversation has not been adopted yet.
  ///
  /// This is the canonical identifier for every room-scoped operation
  /// (refresh, media upload, read state). A pending-direct family key like
  /// `direct_new:<userId>` is NEVER a backend room id.
  String? get roomId => _roomId;

  ChatRepository get _repository => ref.read(chatRepositoryProvider);

  @override
  ChatDetailState build(String chatId) {
    _boundUserId = ref.read(currentUserIdProvider);

    // CANONICAL REALTIME AUTHORITY FOR AN OPEN THREAD.
    //
    // The backend emits `chat.room.updated` (user-targeted, viewer-scoped)
    // for every message sent to this room, for moderation hide/restore, for
    // read-state changes and for order linking. The WS frame intentionally
    // carries no message body (ADR-005), so the thread re-fetches over REST â€”
    // one authority, one refresh path. Message-level WS signals
    // (`chat.message.sent` minimal envelope) require a room subscription and
    // are NOT this authority.
    ref.listen(chatRoomEventsProvider, (_, next) {
      next.when(
        data: _handleRoomEvent,
        loading: () {},
        error: (Object? error, StackTrace? stackTrace) {
          // Room-event transport failures are non-fatal: REST reload on
          // next open remains the recovery path.
        },
      );
    });

    // A reconnect must reconcile EVERY open thread, not only the Chat List.
    // The registry is the only handle Riverpod gives us to mounted family
    // instances; recovery itself is still driven by RealtimeCoordinator.
    final registry = ref.read(chatOpenThreadRegistryProvider);
    registry.register(chatId);
    ref.onDispose(() => registry.unregister(chatId));

    return ChatDetailState(
      pendingOtherUserId: pendingOtherUserId,
      hasLoadedThread: false,
    );
  }

  /// True once the authenticated account is no longer the one that opened
  /// this thread. Fail-closed: prior-session async work becomes inert.
  bool get _sessionChanged {
    if (_boundUserId.isEmpty) return false;
    return ref.read(currentUserIdProvider) != _boundUserId;
  }

  void _handleRoomEvent(ChatRoomEventDto event) {
    if (_sessionChanged) return;
    if (event.viewerUserId != null &&
        _boundUserId.isNotEmpty &&
        event.viewerUserId != _boundUserId) {
      return;
    }
    // A PENDING direct thread has no room yet, so it cannot match on room id.
    // A room event that names the peer is the authoritative signal that the
    // room now exists (e.g. the other participant sent the first message while
    // our read-only open was resolving a 404). Ignoring it left the thread
    // permanently pending even though the conversation was already persistent.
    final pendingUserId = pendingOtherUserId;
    if (pendingUserId != null && state.chat == null) {
      if (event.roomType != 'direct' ||
          event.otherUserId != pendingUserId ||
          (event.eventType != WebSocketEventType.roomUpdated &&
              event.eventType != WebSocketEventType.roomCreated)) {
        return;
      }
      unawaited(_adoptPendingRoom(event));
      return;
    }

    // Events are matched against the ADOPTED room id.
    final roomId = _roomId;
    if (roomId == null ||
        event.roomId != roomId ||
        event.eventType != WebSocketEventType.roomUpdated) {
      return;
    }
    unawaited(_refreshFromRoomEvent(event));
  }

  /// Adopts the canonical room for a pending direct thread after a room event
  /// proved it exists, then reconciles the canonical REST page.
  ///
  /// The event is a SIGNAL only (ADR-005): the room identity is re-read through
  /// the read-only resolver and the message body through REST. If several
  /// events arrive during adoption, only the latest is drained afterwards.
  Future<void> _adoptPendingRoom(ChatRoomEventDto event) async {
    if (_isAdoptingPendingRoom) {
      _queuedPendingEvent = event;
      return;
    }
    final userId = ref.read(currentUserIdProvider);
    if (userId.isEmpty) return;

    _isAdoptingPendingRoom = true;
    try {
      final ready = await loadChat(userId);
      if (ready) {
        // Route through the ONE event-refresh path so an in-flight recovery or
        // event refresh keeps ownership: the event is queued behind it instead
        // of interleaving two REST responses on the same thread.
        await _refreshFromRoomEvent(event);
      }
    } catch (_) {
      // Adoption is best-effort: the thread keeps its pending state and the
      // next room event (or the first send) is the recovery path.
    } finally {
      _isAdoptingPendingRoom = false;
      final queued = _queuedPendingEvent;
      _queuedPendingEvent = null;
      if (queued != null && ref.mounted) {
        unawaited(_adoptPendingRoom(queued));
      }
    }
  }

  /// Refreshes the open thread from REST after a `chat.room.updated` signal.
  ///
  /// Always re-fetches (never trusts the event body as message content):
  /// a moderation tombstone for a mid-thread message produces no distinct
  /// payload, so an id-based short-circuit would silently keep hidden
  /// content on screen.
  Future<void> _refreshFromRoomEvent(ChatRoomEventDto event) async {
    // A recovery owns the REST fetch while it runs. Queue the latest event so
    // it is reconciled immediately afterwards instead of interleaving two
    // responses on the same thread.
    if (_isRefreshingFromEvent || _isRecovering) {
      _queuedRoomEvent = event;
      return;
    }
    final userId = ref.read(currentUserIdProvider);
    if (userId.isEmpty) return;

    _isRefreshingFromEvent = true;
    try {
      await _refreshThread(event, userId);
    } catch (_) {
      // A realtime refresh is best-effort: the thread keeps its last known
      // good state and REST reload on next open/event remains the recovery
      // path. Never let a transport/decode failure break the open screen.
    } finally {
      _isRefreshingFromEvent = false;
      final queued = _queuedRoomEvent;
      _queuedRoomEvent = null;
      final recoveryQueued = _recoveryQueued;
      _recoveryQueued = false;
      if (queued != null) {
        unawaited(_refreshFromRoomEvent(queued));
      }
      if (recoveryQueued) {
        unawaited(recoverAfterReconnect(userId));
      }
    }
  }

  static const int _recoveryPageLimit = 50;
  static const int _maxRecoveryPages = 10;

  /// Reconciles this OPEN thread with canonical REST state after the realtime
  /// transport recovered.
  ///
  /// A reconnect is NOT proof that missed `chat.room.updated` frames were
  /// delivered (the backend has no replay buffer), so the only safe recovery
  /// is to re-read the canonical page(s). The merge keeps already-loaded older
  /// history, deduplicates by message id and re-sorts canonically.
  ///
  /// GAP CLOSING: when the whole latest page is newer than everything this
  /// thread already knows (more than one page arrived while offline), paging
  /// backwards until an already-known message is reached is what prevents a
  /// silent hole between the recovered page and loaded history. The walk is
  /// bounded; an unclosed gap is reported as a recovery error, never hidden.
  ///
  /// Failure is surfaced honestly through [ChatDetailState.recoveryError];
  /// the last known good thread is never replaced with a fake "synced" state.
  Future<void> recoverAfterReconnect(String userId) async {
    if (userId.isEmpty) return;

    // A pending-direct thread has no room yet; there is nothing server-side to
    // reconcile until the first send (or a room event) adopts one. The request
    // is REMEMBERED, not dropped: once the transition adopts a room the open
    // thread must still reconcile the frames missed during the transition.
    final roomId = _roomId;
    if (roomId == null) {
      _recoveryQueued = true;
      return;
    }

    if (_isRecovering || _isRefreshingFromEvent) {
      // Coalesce: repeated reconnect/resume signals during one fetch produce
      // exactly ONE follow-up reconciliation, never an unbounded loop.
      _recoveryQueued = true;
      return;
    }

    _isRecovering = true;
    state = state.copyWith(isRecovering: true, clearRecoveryFailure: true);
    try {
      final page = await _fetchRecoveryPage(roomId: roomId, userId: userId);

      if (page.messages.isEmpty && page.failure != null) {
        state = state.copyWith(
          isRecovering: false,
          recoveryFailure: page.failure,
        );
        return;
      }

      if (page.messages.isNotEmpty) {
        _mergeRefreshedMessages(page.messages);
      }

      // Room summary carries the canonical unread and room-level fields. A
      // failed summary read means the thread cannot claim full convergence.
      final roomLoaded = await loadChat(userId);
      if (!roomLoaded) {
        state = state.copyWith(
          isRecovering: false,
          recoveryFailure: ChatRecoveryFailure.syncFailed,
        );
        return;
      }

      if (!page.complete) {
        // The bounded backwards walk did not reach known history. Keep what was
        // recovered, but never call the thread synced and never open the read
        // gate on a partially recovered thread.
        state = state.copyWith(
          isRecovering: false,
          recoveryFailure: page.failure ?? ChatRecoveryFailure.partialHistory,
        );
        return;
      }

      // READ GATE (locked contract): only after the canonical page(s) were
      // merged into state AND the room summary loaded. Never before the fetch,
      // and never on a failed/partial recovery.
      final incoming = page.messages.isEmpty ? null : page.messages.first;
      if (incoming != null &&
          incoming.senderId != userId &&
          !_isCoveredByReadBoundary(incoming)) {
        final unread = state.chat?.roomUnreadCount ?? 0;
        if (unread > 0) {
          await markAsRead(userId);
        }
      }

      state = state.copyWith(isRecovering: false, clearRecoveryFailure: true);
    } catch (error) {
      state = state.copyWith(
        isRecovering: false,
        recoveryFailure: ChatRecoveryFailure.syncFailed,
      );
    } finally {
      _isRecovering = false;
      final queuedEvent = _queuedRoomEvent;
      _queuedRoomEvent = null;
      final recoveryQueued = _recoveryQueued;
      _recoveryQueued = false;
      if (queuedEvent != null) {
        unawaited(_refreshFromRoomEvent(queuedEvent));
      }
      if (recoveryQueued) {
        unawaited(recoverAfterReconnect(userId));
      }
    }
  }

  /// Fetch the latest page, then walk backwards until it overlaps a
  /// server-confirmed message already in this thread (or history ends).
  ///
  /// `complete=false` means the bounded walk stopped before finding overlap;
  /// the caller must report that instead of pretending the gap is closed.
  Future<
    ({List<Message> messages, bool complete, ChatRecoveryFailure? failure})
  >
  _fetchRecoveryPage({required String roomId, required String userId}) async {
    final knownIds = state.messages
        .where(
          (message) =>
              !message.id.startsWith('local_') &&
              message.status != MessageStatus.sending &&
              message.status != MessageStatus.failed,
        )
        .map((message) => message.id)
        .toSet();

    final collected = <Message>[];
    DateTime? cursorCreatedAt;
    String? cursorId;
    var complete = false;

    for (var page = 0; page < _maxRecoveryPages; page++) {
      final result = await _getMessagesUseCase(
        chatId: roomId,
        userId: userId,
        page: page + 1,
        limit: _recoveryPageLimit,
        cursorCreatedAt: cursorCreatedAt,
        cursorId: cursorId,
      );

      if (!result.isSuccess || result.data == null) {
        return (
          messages: collected,
          complete: false,
          failure: ChatRecoveryFailure.syncFailed,
        );
      }

      final pageMessages = result.data!;
      collected.addAll(pageMessages);

      if (pageMessages.isEmpty) {
        complete = true;
        break;
      }
      if (knownIds.isEmpty) {
        // No known anchor: the latest page is a normal first page, not a gap.
        complete = true;
        break;
      }
      if (pageMessages.any((message) => knownIds.contains(message.id))) {
        complete = true;
        break;
      }
      if (pageMessages.length < _recoveryPageLimit) {
        complete = true;
        break;
      }

      final oldest = pageMessages.reduce(
        (a, b) => a.createdAt.isBefore(b.createdAt) ? a : b,
      );
      cursorCreatedAt = oldest.createdAt;
      cursorId = oldest.id;
    }

    return (
      messages: collected,
      complete: complete,
      failure: complete ? null : ChatRecoveryFailure.partialHistory,
    );
  }

  /// True when this message is already inside the server-issued read boundary.
  bool _isCoveredByReadBoundary(Message message) {
    final readAt = _lastReadBoundaryAt;
    if (readAt == null) return false;
    return chatBoundaryCovers(
      message.createdAt,
      message.id,
      readAt,
      _lastReadBoundaryMessageId,
    );
  }

  Future<bool> _refreshThread(ChatRoomEventDto event, String userId) async {
    // Room-scoped reads must target the adopted room, never the provider
    // family key: a pending-direct key (`direct_new:<userId>`) is not a
    // backend room id. A pending thread that already adopted a room resolves
    // the real id here; a still-pending thread has no room to refresh.
    final roomId = _roomId;
    if (roomId == null) return false;

    final result = await _getMessagesUseCase(
      chatId: roomId,
      userId: userId,
      limit: 50,
    );
    if (!ref.mounted) return false;
    final loaded = result.isSuccess && result.data != null;
    if (!loaded) {
      // A best-effort live refresh keeps the last-known-good thread. A thread
      // that has never loaded has no last-known-good state to keep, so the
      // failure must be visible instead of an eternal loading indicator.
      if (!state.hasLoadedThread) {
        state = state.copyWith(
          failure: ChatDetailFailure.loadFailed,
          errorCode: result.errorCode,
          isLoading: false,
        );
      }
      return false;
    }

    // Same client-side filter as the canonical initial load.
    final active = <Message>[
      ...result.data!.where((message) => !message.isDeletedBy(userId)),
    ];
    if (active.isNotEmpty) {
      _mergeRefreshedMessages(active);
    }

    // The canonical page for an adopted room has been read. From here an empty
    // list is genuinely empty, never "still loading".
    state = state.copyWith(
      hasLoadedThread: true,
      isLoading: false,
      clearFailure: true,
    );

    // Room summary drift that changes a canonical chat field needs the room
    // read as well. That is not only the order link: the same realtime frame
    // carries the peer's canonical identity/lifecycle card, and an open thread
    // must apply a participant lifecycle transition (e.g. active â†’ removed)
    // without waiting for reopen/reconnect.
    final linkedOrderChanged =
        event.linkedOrderId != null &&
        event.linkedOrderId != state.chat?.linkedOrderId;
    if (linkedOrderChanged || _participantIdentityChanged(event, userId)) {
      await loadChat(userId);
    }

    // A message that arrived while the user is looking at this thread must
    // clear its own unread count through the canonical read authority â€” only
    // after the canonical page loaded and was merged into the thread state.
    final incoming = active.isEmpty ? null : active.first;
    final hasUnreadContentAfterRead =
        incoming != null && !_isCoveredByReadBoundary(incoming);
    if (event.unreadCount > 0 &&
        userId.isNotEmpty &&
        incoming != null &&
        incoming.senderId != userId &&
        hasUnreadContentAfterRead) {
      await markAsRead(userId);
    }

    // CTA LIVENESS: a message can also move the negotiation session â€” a
    // counter arrives, or accept / reject / counter emits the proposal
    // message. The proposal card reads the SESSION for its CTA authority,
    // not the message list, so a message-bearing signal re-pulls the
    // per-room session (exact-set contract: it also clears a session the
    // server no longer returns). Body-less signals (read state, order link)
    // leave the session read alone. Best-effort with an isolated catch: a
    // failing session read must never break the message refresh or the
    // read-marking above â€” the card keeps its last known session.
    if (event.lastMessage != null) {
      try {
        await ref
            .read(negotiationNotifierProvider.notifier)
            .getNegotiation(chatRoomId: _roomId ?? event.roomId);
      } catch (_) {
        // Session liveness is display refresh, not message truth.
      }
    }
    return true;
  }

  /// True when the event's canonical peer card differs from the identity the
  /// open thread currently renders. A lifecycle/name/avatar difference must
  /// trigger the room-summary re-read; a plain message frame whose card is
  /// unchanged does not add a second request.
  bool _participantIdentityChanged(ChatRoomEventDto event, String userId) {
    final chat = state.chat;
    final card = event.otherUser;
    if (chat == null) return card != null;
    if (card == null) return false;

    String otherUserId;
    try {
      otherUserId = chat.getOtherParticipantId(userId);
    } catch (_) {
      return true;
    }
    if (card.id != otherUserId) return false;

    if (chat.getParticipantLifecycle(otherUserId) !=
        ContentLifecycleParse.fromWire(card.lifecycle)) {
      return true;
    }
    if (chat.getParticipantKycVerified(otherUserId) != card.isKycVerified) {
      return true;
    }
    final username = card.username;
    if (username != null &&
        username.isNotEmpty &&
        chat.participantNames[otherUserId] != username) {
      return true;
    }
    if (card.avatarUrl != null &&
        chat.participantAvatars[otherUserId] != card.avatarUrl) {
      return true;
    }
    return false;
  }

  /// Merges the canonical latest page into local state.
  ///
  /// [fetched] wins every id collision (the server is the authority on a
  /// message) and local messages the page does not carry are kept. Where they
  /// end up is decided by [_mergeNewestFirst] from their timestamps â€” never by
  /// where a local copy happened to sit in the list. A live refresh therefore
  /// never collapses read history and never demotes a just-sent message to the
  /// top of the screen when the server page predates it.
  void _mergeRefreshedMessages(List<Message> fetched) {
    final fetchedIds = fetched.map((message) => message.id).toSet();
    final keepOlder = state.messages.any(
      (message) => !fetchedIds.contains(message.id),
    );

    state = state.copyWith(
      messages: _mergeNewestFirst(fetched),
      hasMoreMessages: keepOlder ? state.hasMoreMessages : fetched.length >= 50,
      nextMessageCursor: keepOlder
          ? state.nextMessageCursor
          : _encodeMessageCursorFromMessages(fetched),
      clearFailure: true,
      clearErrorCode: true,
    );
  }

  /// The ONE way messages enter thread state.
  ///
  /// [incoming] wins every id collision and the result is ordered newest-first
  /// by construction, so the canonical list order cannot depend on which side a
  /// caller spliced a new message in from. A `reverse: true` list renders index
  /// 0 at the BOTTOM: appending a just-sent message to the end is what parked
  /// the newest bubble at the top of the screen until the thread was reopened.
  List<Message> _mergeNewestFirst(List<Message> incoming, {String? dropId}) {
    final seen = <String>{};
    // An optimistic id being replaced by its server twin must not survive the
    // merge, or the thread would show the same message twice.
    if (dropId != null) seen.add(dropId);
    final merged = <Message>[];
    for (final message in [...incoming, ...state.messages]) {
      if (!seen.add(message.id)) continue;
      merged.add(message);
    }
    merged.sort(_byNewestFirst);
    return merged;
  }

  /// Canonical thread order: newest first. Ties break on id descending, which is
  /// the same tiebreak the backend applies (`ORDER BY created_at DESC, id DESC`)
  /// and therefore the same order the keyset cursor is derived from.
  static int _byNewestFirst(Message a, Message b) {
    final byTime = b.createdAt.compareTo(a.createdAt);
    return byTime != 0 ? byTime : b.id.compareTo(a.id);
  }

  // UseCases injected via providers
  GetChatUseCase get _getChatUseCase => ref.read(getChatUseCaseProvider);
  GetMessagesUseCase get _getMessagesUseCase =>
      ref.read(getMessagesUseCaseProvider);
  SendMessageUseCase get _sendMessageUseCase =>
      ref.read(sendMessageUseCaseProvider);
  MarkMessagesAsReadUseCase get _markMessagesReadUseCase =>
      ref.read(markMessagesReadUseCaseProvider);

  /// Resolves the thread's canonical room identity (read-only for a pending
  /// direct conversation).
  ///
  /// CONCURRENCY: the screen bootstrap, repeated taps and a room-event
  /// adoption share ONE in-flight resolution. Two parallel reads could finish
  /// out of order and let an older snapshot overwrite an adopted room.
  Future<bool> loadChat(String userId) {
    final inFlight = _chatLoadInFlight;
    if (inFlight != null) return inFlight;

    final future = _loadChat(userId);
    _chatLoadInFlight = future;
    return future.whenComplete(() {
      if (identical(_chatLoadInFlight, future)) _chatLoadInFlight = null;
    });
  }

  /// Ensures a pending direct thread has a persisted room before an action
  /// that is room-scoped (media upload or private commerce). Opening remains
  /// read-only; this is called only at the user's explicit first action.
  /// The backend pair constraint and transaction make this idempotent and safe
  /// when multiple callers race.
  Future<String?> ensurePersistedDirectRoom(String userId) async {
    final existing = _roomId;
    if (existing != null && existing.isNotEmpty) return existing;

    final otherUserId = pendingOtherUserId;
    if (otherUserId == null || otherUserId.isEmpty || userId.isEmpty) {
      return null;
    }

    final result = await _repository.getOrCreateChat(
      participantIds: [userId, otherUserId],
    );
    if (!ref.mounted || result.isError || result.data == null) return null;

    final room = result.data!;
    state = state.copyWith(
      chat: room,
      clearPendingOtherUserId: true,
      isLoading: false,
      clearFailure: true,
      clearErrorCode: true,
    );
    return room.id;
  }

  Future<bool> _loadChat(String userId) async {
    // PENDING DIRECT CHAT: resolve the EXISTING room by user id (read-only).
    // A miss keeps the thread pending â€” opening must NEVER create a room.
    final pendingUserId = pendingOtherUserId;
    if (pendingUserId != null && state.chat == null) {
      state = state.copyWith(
        isLoading: true,
        clearFailure: true,
        clearErrorCode: true,
      );
      final result = await _repository.findDirectRoom(pendingUserId);
      if (!ref.mounted) return false;

      // A concurrent first send may have adopted the room while this
      // read-only resolution was in flight. That adopted room carries the
      // newer server state (including the accepted message); never replace it
      // with a snapshot that started earlier.
      if (state.chat != null) {
        state = state.copyWith(
          clearPendingOtherUserId: true,
          isLoading: false,
          clearFailure: true,
        );
        return true;
      }

      if (result.isSuccess) {
        final room = result.data;
        if (room != null) {
          // Room identity is known; the message page is NOT loaded yet.
          // `hasLoadedThread` stays false so the UI cannot render an empty
          // thread in this window.
          state = state.copyWith(
            chat: room,
            clearPendingOtherUserId: true,
            isLoading: false,
            hasLoadedThread: false,
            clearFailure: true,
          );
          _drainQueuedRecovery(userId);
          return true;
        }
        // No conversation yet â€” a legitimately empty new conversation.
        // Nothing was persisted; the first accepted send is the creator.
        state = state.copyWith(
          isLoading: false,
          hasLoadedThread: true,
          clearFailure: true,
          clearErrorCode: true,
        );
        return false;
      }
      state = state.copyWith(
        failure: ChatDetailFailure.loadFailed,
        errorCode: result.errorCode,
        isLoading: false,
        hasLoadedThread: false,
      );
      return false;
    }

    final roomId = _roomId;
    if (roomId == null) return false;

    final wasLoaded = state.hasLoadedThread;
    state = state.copyWith(
      isLoading: true,
      clearFailure: true,
      clearErrorCode: true,
    );

    final result = await _getChatUseCase(roomId);
    if (!ref.mounted) return false;

    if (result.isSuccess && result.data != null) {
      state = state.copyWith(
        chat: result.data,
        isLoading: false,
        hasLoadedThread: wasLoaded,
        clearFailure: true,
      );
      return true;
    }
    state = state.copyWith(
      failure: ChatDetailFailure.loadFailed,
      errorCode: result.errorCode,
      isLoading: false,
      hasLoadedThread: wasLoaded,
    );
    return false;
  }

  /// Runs a reconnect reconciliation that was requested while this thread was
  /// still pending and could not be reconciled yet. Exactly one follow-up.
  void _drainQueuedRecovery(String userId) {
    if (!_recoveryQueued) return;
    _recoveryQueued = false;
    unawaited(
      Future<void>.microtask(() async {
        if (!ref.mounted) return;
        await recoverAfterReconnect(userId);
      }),
    );
  }

  /// Loads the canonical latest message page.
  ///
  /// Returns true only when the read succeeded and the state was updated with
  /// the canonical page. Read acknowledgement is allowed only after this.
  Future<bool> loadMessages(String userId) async {
    // Guard against concurrent calls
    if (_isLoadingMessages) return false;

    // A pending direct chat has no room (and no history) yet.
    final roomId = _roomId;
    if (roomId == null) return false;

    try {
      _isLoadingMessages = true;
      state = state.copyWith(
        isLoading: true,
        clearFailure: true,
        clearErrorCode: true,
      );
      final result = await _getMessagesUseCase(
        chatId: roomId,
        userId: userId,
        limit: 50,
      );
      if (!ref.mounted) return false;

      if (result.isSuccess && result.data != null) {
        final activeMessages = result.data!.where((msg) {
          return !msg.isDeletedBy(userId);
        }).toList();

        state = state.copyWith(
          messages: _mergeNewestFirst(activeMessages),
          hasMoreMessages: activeMessages.length == 50,
          nextMessageCursor: _encodeMessageCursorFromMessages(activeMessages),
          isLoading: false,
          // The canonical open sequence is complete: an empty list from here
          // on is a genuinely empty thread, not an unloaded one.
          hasLoadedThread: true,
          clearFailure: true,
        );
        return true;
      }
      state = state.copyWith(
        failure: ChatDetailFailure.loadFailed,
        errorCode: result.errorCode,
        isLoading: false,
      );
      return false;
    } finally {
      _isLoadingMessages = false;
    }
  }

  Future<void> loadMoreMessages(String userId) async {
    // Guard against concurrent pagination
    if (_isLoadingMore) return;
    if (!state.hasMoreMessages || state.nextMessageCursor == null) return;
    final roomId = _roomId;
    if (roomId == null) return;
    final cursor = _decodeMessageCursor(state.nextMessageCursor!);
    if (cursor == null) return;

    try {
      _isLoadingMore = true;
      final result = await _getMessagesUseCase(
        chatId: roomId,
        userId: userId,
        page: 2,
        limit: 50,
        cursorCreatedAt: cursor.createdAt,
        cursorId: cursor.messageId,
      );

      if (result.isSuccess && result.data != null) {
        state = state.copyWith(
          messages: _mergeNewestFirst(result.data!),
          hasMoreMessages: result.data!.length == 50,
          nextMessageCursor: _encodeMessageCursorFromMessages(result.data!),
        );
      } else {
        state = state.copyWith(
          failure: ChatDetailFailure.loadFailed,
          errorCode: result.errorCode,
        );
      }
    } finally {
      _isLoadingMore = false;
    }
  }

  /// ONE in-flight logical send per optimistic message id.
  ///
  /// The intent owns the whole lifecycle â€” local files, their upload state,
  /// the idempotency key and the retry stage â€” so the bubble and the retry
  /// payload can never disagree.
  final Map<String, _ChatSendIntent> _sendIntents = {};

  Future<Message?> sendMessage({
    required String senderId,
    required String senderName,
    required String content,
    MessageType type = MessageType.text,

    /// Local files the composer hands over at Send. This lifecycle uploads
    /// them; only their resulting asset ids ever reach the wire.
    List<MediaPendingItem> attachments = const [],
    ChatResourceOccurrenceRequest? resourceOccurrence,

    /// Identity of ONE logical send. A retry of the same logical send MUST
    /// reuse this key; a fresh composer send passes null and gets a new one.
    /// The backend deduplicates by (sender_id, idempotency_key), so reusing
    /// the key is what makes a lost response replay instead of duplicate.
    String? idempotencyKey,
  }) async {
    // ONE concurrency authority for this thread: a second Send (or a retry)
    // while a send is in flight is rejected here, not in the screen.
    if (state.isSending) return null;

    final intent = _ChatSendIntent(
      localMessageId: 'local_${DateTime.now().microsecondsSinceEpoch}',
      idempotencyKey: idempotencyKey ?? _newIdempotencyKey(senderId),
      senderId: senderId,
      senderName: senderName,
      content: content,
      type: type,
      attachments: attachments,
      resourceOccurrence: resourceOccurrence,
    );
    _sendIntents[intent.localMessageId] = intent;

    // The bubble exists BEFORE uploads start: tapping Send IS the transition,
    // not the round trip.
    _insertOptimistic(intent);
    return _drive(intent);
  }

  /// Retries a failed send from its own bubble.
  ///
  /// The SAME optimistic row is kept (no flash, no duplicate) and the SAME
  /// idempotency key is replayed. The retry resumes at the stage that failed:
  /// files without an asset id are uploaded again, files that already reached
  /// the room are only re-attached.
  Future<Message?> retrySend(String localMessageId) async {
    final intent = _sendIntents[localMessageId];
    if (intent == null || state.isSending) return null;

    for (final item in intent.attachments) {
      if (!item.uploaded) {
        item.phase = MediaUploadPhase.waiting;
        item.error = null;
        item.progress = 0;
      }
    }
    _setMessageStatus(intent.localMessageId, MessageStatus.sending);
    _refreshLocalMedia(intent);
    return _drive(intent);
  }

  /// Runs ONE intent: upload what is missing, then persist the message.
  ///
  /// The stage is implied by the attachments, so a retry can never re-upload a
  /// file that already succeeded or skip one that never made it.
  Future<Message?> _drive(_ChatSendIntent intent) async {
    final token = ++intent.runToken;
    bool alive() =>
        identical(_sendIntents[intent.localMessageId], intent) &&
        intent.runToken == token;

    state = state.copyWith(
      isSending: true,
      clearFailure: true,
      clearErrorCode: true,
    );

    try {
      final attachments = intent.attachments;

      // â”€â”€ upload stage â”€â”€
      if (attachments.isNotEmpty && attachments.any((item) => !item.uploaded)) {
        final roomId = _roomId;
        if (roomId == null) {
          _failIntent(intent, null);
          return null;
        }
        _refreshLocalMedia(intent);
        final upload = await MediaUploadOrchestrator.uploadPendingAssets(
          s3: ref.read(s3ServiceProvider),
          config: MediaUploadConfig.forChat,
          items: attachments,
          roomId: roomId,
          onChanged: () {
            if (alive()) _refreshLocalMedia(intent);
          },
        );
        if (!ref.mounted || _sessionChanged || !alive()) return null;
        if (!upload.ok) {
          _failIntent(intent, upload.message);
          return null;
        }
      }
      if (!alive()) return null;
      _refreshLocalMedia(intent);

      // â”€â”€ persist stage â”€â”€
      final assetIds = [for (final item in attachments) item.assetId!];
      final pendingUserId = pendingOtherUserId;
      final useDirectPath = pendingUserId != null && state.chat == null;

      final Message? serverMessage;
      if (useDirectPath) {
        // PENDING DIRECT CHAT: the first message is the act that creates the
        // conversation â€” atomically, server-side. On failure nothing was
        // persisted (no phantom room) and the optimistic row stays marked
        // failed with its retry payload.
        final outcome = await _repository.sendDirectMessage(
          otherUserId: pendingUserId,
          senderId: intent.senderId,
          senderName: intent.senderName,
          content: intent.content,
          type: intent.type,
          mediaAssetIds: assetIds,
          resourceOccurrence: intent.resourceOccurrence,
          idempotencyKey: intent.idempotencyKey,
        );
        if (!ref.mounted || _sessionChanged || !alive()) return null;
        if (outcome.isSuccess && outcome.data != null) {
          final data = outcome.data!;
          // Adopt the room created/joined by this send and surface the
          // conversation in the Messages list through the SAME merge
          // authority the list already uses for server-confirmed state.
          state = state.copyWith(
            chat: data.chat,
            clearPendingOtherUserId: true,
            messages: _mergeNewestFirst([
              data.message,
            ], dropId: intent.localMessageId),
            isLoading: false,
            hasLoadedThread: true,
            clearFailure: true,
          );
          ref.read(chatListProvider.notifier).updateChat(data.chat);
          _sendIntents.remove(intent.localMessageId);
          // A reconnect that happened while this thread was still pending is
          // reconciled now that the canonical room exists.
          _drainQueuedRecovery(intent.senderId);
          serverMessage = data.message;
        } else {
          _failIntent(intent, outcome.error, code: outcome.errorCode);
          serverMessage = null;
        }
      } else {
        final result = await _sendMessageUseCase(
          chatId: state.chat?.id ?? chatId,
          senderId: intent.senderId,
          senderName: intent.senderName,
          content: intent.content,
          type: intent.type,
          mediaAssetIds: assetIds,
          resourceOccurrence: intent.resourceOccurrence,
          idempotencyKey: intent.idempotencyKey,
        );

        if (!ref.mounted || _sessionChanged || !alive()) return null;
        if (result.isSuccess && result.data != null) {
          // The server message REPLACES the optimistic row: one row, one order
          // authority, and the local id never survives a successful send.
          _sendIntents.remove(intent.localMessageId);
          state = state.copyWith(
            messages: _mergeNewestFirst([
              result.data!,
            ], dropId: intent.localMessageId),
            clearFailure: true,
          );
          serverMessage = result.data;
        } else {
          _failIntent(intent, result.error, code: result.errorCode);
          serverMessage = null;
        }
      }

      if (serverMessage != null) {
        // A successful send advances the sender's read cursor server-side, so
        // the badge total can change even though the sender authored the row.
        reconcileChatUnreadSummary(ref, intent.senderId);
      }
      return serverMessage;
    } catch (_) {
      // A throw is a failed send too: the row stays, marked, with its retry.
      _failIntent(intent, null);
      rethrow;
    } finally {
      if (ref.mounted) {
        state = state.copyWith(isSending: false);
      }
    }
  }

  /// Inserts the optimistic row for [intent], marked [MessageStatus.sending].
  ///
  /// It rides the SAME list and the same order authority as server messages, so
  /// an in-flight message lands at the bottom like any newest message instead of
  /// needing a second rendering path.
  void _insertOptimistic(_ChatSendIntent intent) {
    state = state.copyWith(
      clearFailure: true,
      clearErrorCode: true,
      messages: _mergeNewestFirst([
        Message(
          id: intent.localMessageId,
          chatId: _roomId ?? '',
          senderId: intent.senderId,
          senderName: intent.senderName,
          content: intent.content,
          type: intent.type,
          hasMedia: intent.attachments.isNotEmpty,
          localMedia: _previewsOf(intent),
          createdAt: DateTime.now().toUtc(),
          status: MessageStatus.sending,
        ),
      ]),
    );
  }

  /// Projects the intent's per-file upload state onto its bubble.
  void _refreshLocalMedia(_ChatSendIntent intent) {
    final previews = _previewsOf(intent);
    state = state.copyWith(
      messages: [
        for (final message in state.messages)
          message.id == intent.localMessageId
              ? message.copyWith(localMedia: previews)
              : message,
      ],
    );
  }

  List<LocalMediaPreview> _previewsOf(_ChatSendIntent intent) => [
    for (final item in intent.attachments) _previewOf(item),
  ];

  static LocalMediaPreview _previewOf(MediaPendingItem item) {
    LocalMediaState state;
    switch (item.phase) {
      case MediaUploadPhase.waiting:
        state = LocalMediaState.waiting;
      case MediaUploadPhase.uploading:
        state = LocalMediaState.uploading;
      case MediaUploadPhase.uploaded:
        state = LocalMediaState.uploaded;
      case MediaUploadPhase.failed:
        state = LocalMediaState.failed;
    }
    return LocalMediaPreview(
      path: item.file.path,
      isVideo: item.isVideo,
      state: state,
      progress: item.progress,
    );
  }

  void _setMessageStatus(String localMessageId, MessageStatus status) {
    state = state.copyWith(
      messages: [
        for (final message in state.messages)
          message.id == localMessageId
              ? message.copyWith(status: status)
              : message,
      ],
    );
  }

  /// Keeps a failed send in the thread as an actionable row (retry), instead of
  /// discarding it behind a transient snackbar.
  ///
  /// The intent is RETAINED so the retry can resume the same logical send.
  void _failIntent(_ChatSendIntent intent, String? error, {String? code}) {
    _refreshLocalMedia(intent);
    _setMessageStatus(intent.localMessageId, MessageStatus.failed);
    final blocked = isBlockedSendFailure(code: code, message: error);
    state = state.copyWith(
      failure: blocked
          ? ChatDetailFailure.sendBlocked
          : ChatDetailFailure.sendFailed,
      errorCode: code,
    );
  }

  Future<bool> markAsRead(String userId) async {
    // A pending direct chat has no room yet â€” there is nothing to mark.
    final roomId = _roomId;
    if (roomId == null) return false;

    // The boundary must be a server-confirmed message. An optimistic local
    // row (`local_â€¦`, sending/failed) has no server identity and must never be
    // sent as a read boundary.
    String? lastMessageId;
    for (final message in state.messages) {
      if (message.id.startsWith('local_') ||
          message.status == MessageStatus.sending ||
          message.status == MessageStatus.failed) {
        continue;
      }
      lastMessageId = message.id;
      break;
    }
    final result = await _markMessagesReadUseCase(
      chatId: roomId,
      userId: userId,
      lastMessageId: lastMessageId,
    );

    return result.fold(
      (_) {
        // Read failed: never fabricate zero or notify downstream.
        return false;
      },
      (receipt) {
        // LOCAL CONVERGENCE: the response IS the server's post-read state.
        // Apply it to the one room immediately; no WebSocket echo required.
        ref
            .read(chatListProvider.notifier)
            .applyReadReceipt(receipt, viewerId: userId);

        if (state.chat != null) {
          state = state.copyWith(
            chat: state.chat!.copyWith(unreadCount: receipt.unreadCount),
          );
        }
        final knownReadAt = _lastReadBoundaryAt;
        if (knownReadAt == null ||
            compareChatBoundary(
                  receipt.lastReadAt,
                  receipt.lastReadMessageId,
                  knownReadAt,
                  _lastReadBoundaryMessageId,
                ) >
                0) {
          _lastReadBoundaryAt = receipt.lastReadAt;
          _lastReadBoundaryMessageId = receipt.lastReadMessageId;
        }

        // CHAT READ COMPLETES CHAT NOTIFICATIONS SERVER-SIDE (Task 3).
        //
        // The backend marks this room's chat notifications read in the SAME
        // transaction as the chat read cursor (POST /chat/rooms/:id/read), so
        // there is NO second /notifications/read-by-entity mutation from the
        // client. Notification read truth stays with the notification domain;
        // chat stays with chat. After the single successful read, converge via
        // THE canonical notification reconciliation path (Phase 4.3).
        reconcileNotificationState(
          invalidate: (provider) => ref.invalidate(provider),
          userId: userId,
        );
        // The read receipt is a committed chat-state change: re-read the ONE
        // server badge projection.
        reconcileChatUnreadSummary(ref, userId);
        return true;
      },
    );
  }

  void updateMessage(Message updatedMessage) {
    final updatedMessages = state.messages.map((msg) {
      return msg.id == updatedMessage.id ? updatedMessage : msg;
    }).toList();

    state = state.copyWith(messages: updatedMessages);
  }

  /// Orderâ†”chat continuity for entry points that arrive with an order id
  /// (order surfaces). NON-FATAL by contract â€” same semantics the previous
  /// commerce opener had: linking failures never block the conversation. No-op
  /// while the thread is still pending (nothing to link yet; the link is
  /// re-attempted after the first message adopts a room).
  Future<void> ensureOrderLinked(String orderId) async {
    if (_sessionChanged) return;
    final roomId = state.chat?.id;
    if (roomId == null) return;
    final chat = state.chat!;
    if (chat.linkedOrderId == orderId) return;

    final result = await ref
        .read(linkOrderToChatUseCaseProvider)
        .call(chatId: roomId, orderId: orderId);
    if (!ref.mounted || _sessionChanged) return;
    if (result.isSuccess) {
      final linked = chat.copyWith(linkedOrderId: orderId);
      state = state.copyWith(chat: linked);
      ref.read(chatListProvider.notifier).updateChat(linked);
    }
  }

  void clearError() {
    if (state.failure != null) {
      state = state.copyWith(clearFailure: true, clearErrorCode: true);
    }
  }

  /// Identity for ONE logical composer send.
  ///
  /// Actor-scoped like the backend uniqueness authority; the thread key only
  /// keeps keys distinct across conversations. Generated once per logical
  /// send and carried by `_ChatSendIntent` into every retry.
  String _newIdempotencyKey(String senderId) =>
      '${senderId}_${DateTime.now().microsecondsSinceEpoch}_$chatId';

  /// Cursor for the NEXT OLDER page.
  ///
  /// Derived from the order itself (the oldest message), not from a list
  /// position: a thread list that was mutated from the wrong side would
  /// otherwise hand the server its NEWEST message as "older than this",
  /// silently re-reading the newest page as history.
  String? _encodeMessageCursorFromMessages(List<Message> messages) {
    if (messages.isEmpty) return null;
    final oldest = messages.reduce((a, b) => _byNewestFirst(a, b) <= 0 ? b : a);
    return '${oldest.createdAt.toUtc().toIso8601String()}|${oldest.id}';
  }

  _MessageCursor? _decodeMessageCursor(String raw) {
    final separator = raw.indexOf('|');
    if (separator <= 0 || separator >= raw.length - 1) return null;
    final ts = raw.substring(0, separator);
    final messageId = raw.substring(separator + 1);
    final createdAt = DateTime.tryParse(ts);
    if (createdAt == null || messageId.isEmpty) return null;
    return _MessageCursor(createdAt: createdAt, messageId: messageId);
  }
}

/// ONE logical send, owned by the notifier from the moment Send is tapped.
///
/// Holds the source files (whose per-file upload state is rendered by the
/// optimistic row), the idempotency key and a run token so a stale run can
/// never overwrite a retry.
class _ChatSendIntent {
  _ChatSendIntent({
    required this.localMessageId,
    required this.idempotencyKey,
    required this.senderId,
    required this.senderName,
    required this.content,
    required this.type,
    required this.attachments,
    this.resourceOccurrence,
  });

  /// The optimistic message id this intent drives.
  final String localMessageId;

  /// Identity of the logical send, replayed by [ChatDetail.retrySend].
  final String idempotencyKey;

  final String senderId;
  final String senderName;
  final String content;
  final MessageType type;
  final List<MediaPendingItem> attachments;
  final ChatResourceOccurrenceRequest? resourceOccurrence;

  /// Bumped on every retry; a late completion from an older run is a no-op.
  int runToken = 0;
}

class _MessageCursor {
  final DateTime createdAt;
  final String messageId;

  const _MessageCursor({required this.createdAt, required this.messageId});
}
