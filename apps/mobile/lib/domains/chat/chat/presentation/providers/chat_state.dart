import 'package:equatable/equatable.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';

/// Chat List State
///
/// LOADING SEMANTICS (owner-locked Loading Foundation):
/// - [isLoading] + empty [chats] = first load (LoadingIndicator; failure →
///   PageErrorState via [hasError]).
/// - [isRefreshing] + non-empty [chats] = refresh. Last-known-good chats stay
///   visible; failure sets [hasRefreshError] with an inline indication, never a
///   full-page error swap.
class ChatListState extends Equatable {
  /// Account identity this list belongs to. Empty means "not bound yet"
  /// (tests/host); production binds it from the authenticated session.
  final String accountId;
  final List<Chat> chats;
  final bool hasMore;
  final String? nextCursor;
  final bool isLoading;
  final bool isRefreshing;

  /// The list failed to load. The screen renders a generic PageErrorState; the
  /// raw server message is never shown.
  final bool hasError;

  /// A refresh failed while last-known-good chats are still visible.
  final bool hasRefreshError;

  const ChatListState({
    this.accountId = '',
    this.chats = const [],
    this.hasMore = false,
    this.nextCursor,
    this.isLoading = false,
    this.isRefreshing = false,
    this.hasError = false,
    this.hasRefreshError = false,
  });

  @override
  List<Object?> get props => [
    accountId,
    chats,
    hasMore,
    nextCursor,
    isLoading,
    isRefreshing,
    hasError,
    hasRefreshError,
  ];

  ChatListState copyWith({
    String? accountId,
    List<Chat>? chats,
    bool? hasMore,
    String? nextCursor,
    bool? isLoading,
    bool? isRefreshing,
    bool? hasError,
    bool clearError = false,
    bool? hasRefreshError,
    bool clearRefreshError = false,
  }) {
    return ChatListState(
      accountId: accountId ?? this.accountId,
      chats: chats ?? this.chats,
      hasMore: hasMore ?? this.hasMore,
      nextCursor: nextCursor ?? this.nextCursor,
      isLoading: isLoading ?? this.isLoading,
      isRefreshing: isRefreshing ?? this.isRefreshing,
      hasError: clearError ? false : hasError ?? this.hasError,
      hasRefreshError: clearRefreshError
          ? false
          : hasRefreshError ?? this.hasRefreshError,
    );
  }

  ChatListState loading() =>
      copyWith(isLoading: true, clearError: true, clearRefreshError: true);

  ChatListState failure() =>
      copyWith(isLoading: false, isRefreshing: false, hasError: true);
}

/// Typed detail failures. The presentation layer owns all copy.
enum ChatDetailFailure { loadFailed, sendBlocked, sendFailed }

/// Typed reconnect-reconciliation failures.
enum ChatRecoveryFailure { syncFailed, partialHistory }

/// Chat Detail State
class ChatDetailState extends Equatable {
  final Chat? chat;

  /// PENDING DIRECT CHAT: the user opened a conversation by user id and no
  /// room has been adopted yet. While non-null (and [chat] is null) the
  /// thread is in "new conversation" mode: nothing has been persisted, and
  /// the first successful send creates the conversation atomically
  /// server-side. Cleared the moment a real [Chat] is adopted.
  final String? pendingOtherUserId;

  /// Thread messages in the canonical order: **newest-first** (descending
  /// `createdAt`), so index 0 is the newest message.
  ///
  /// The detail list renders with `reverse: true`, which puts index 0 at the
  /// BOTTOM of the screen. That makes the order load-bearing: appending a
  /// just-sent message to the end parks the newest bubble at the TOP until the
  /// thread is re-read. Mutate this list only through the notifier's merge.
  final List<Message> messages;
  final bool hasMoreMessages;
  final String? nextMessageCursor;
  final int unreadCount;
  final bool isLoading;

  /// True while THIS thread owns an in-flight send (upload + persist).
  ///
  /// The send lifecycle lives in the notifier, so this is the ONE in-flight
  /// signal: the composer reads it for its button state and a second tap is
  /// rejected by the same authority.
  final bool isSending;

  /// True once the canonical OPEN sequence for this thread has completed at
  /// least once: room resolution finished AND (when a room exists) the latest
  /// message page was loaded. A pending direct conversation with no room is
  /// complete too — it is legitimately empty until its first message.
  ///
  /// The screen must never render the "No messages yet" empty state while this
  /// is false: an unloaded thread is not an empty thread. Defaults to true for
  /// a constructed state snapshot (tests/adapters provide loaded snapshots);
  /// [ChatDetail.build] starts it false.
  final bool hasLoadedThread;

  /// True while a post-reconnect REST reconciliation of this thread is in
  /// flight. The last known good message list stays visible; this flag only
  /// drives an honest progress indicator.
  final bool isRecovering;

  /// Non-null when the last reconnect reconciliation FAILED. The thread keeps
  /// its last known good messages but must not present itself as synced.
  final ChatRecoveryFailure? recoveryFailure;

  /// Typed load/send failure. The screen resolves the copy from the catalog.
  final ChatDetailFailure? failure;

  /// Machine-readable backend code accompanying [failure], when present.
  final String? errorCode;

  const ChatDetailState({
    this.chat,
    this.pendingOtherUserId,
    this.messages = const [],
    this.hasMoreMessages = false,
    this.nextMessageCursor,
    this.unreadCount = 0,
    this.isLoading = false,
    this.isSending = false,
    this.hasLoadedThread = true,
    this.isRecovering = false,
    this.recoveryFailure,
    this.failure,
    this.errorCode,
  });

  /// True while the thread targets a direct conversation that does not exist
  /// (and must not be created) until its first message is accepted.
  bool get isPendingDirectChat => pendingOtherUserId != null && chat == null;

  @override
  List<Object?> get props => [
    chat,
    pendingOtherUserId,
    messages,
    hasMoreMessages,
    nextMessageCursor,
    unreadCount,
    isLoading,
    isSending,
    hasLoadedThread,
    isRecovering,
    recoveryFailure,
    failure,
    errorCode,
  ];

  ChatDetailState copyWith({
    Chat? chat,
    String? pendingOtherUserId,
    bool clearPendingOtherUserId = false,
    List<Message>? messages,
    bool? hasMoreMessages,
    String? nextMessageCursor,
    int? unreadCount,
    bool? isLoading,
    bool? isSending,
    bool? hasLoadedThread,
    bool? isRecovering,
    ChatRecoveryFailure? recoveryFailure,
    bool clearRecoveryFailure = false,
    ChatDetailFailure? failure,
    bool clearFailure = false,
    String? errorCode,
    bool clearErrorCode = false,
  }) {
    return ChatDetailState(
      chat: chat ?? this.chat,
      pendingOtherUserId: clearPendingOtherUserId
          ? null
          : pendingOtherUserId ?? this.pendingOtherUserId,
      messages: messages ?? this.messages,
      hasMoreMessages: hasMoreMessages ?? this.hasMoreMessages,
      nextMessageCursor: nextMessageCursor ?? this.nextMessageCursor,
      unreadCount: unreadCount ?? this.unreadCount,
      isLoading: isLoading ?? this.isLoading,
      isSending: isSending ?? this.isSending,
      hasLoadedThread: hasLoadedThread ?? this.hasLoadedThread,
      isRecovering: isRecovering ?? this.isRecovering,
      recoveryFailure: clearRecoveryFailure
          ? null
          : recoveryFailure ?? this.recoveryFailure,
      failure: clearFailure ? null : failure ?? this.failure,
      errorCode: clearErrorCode ? null : errorCode ?? this.errorCode,
    );
  }

  ChatDetailState loading() =>
      copyWith(isLoading: true, clearFailure: true, clearErrorCode: true);

  ChatDetailState failureState(ChatDetailFailure failure) =>
      copyWith(isLoading: false, failure: failure);
}

/// Message Send State
class MessageSendState extends Equatable {
  final Message? message;
  final bool isLoading;
  final String? error;
  final bool isSuccess;

  const MessageSendState({
    this.message,
    this.isLoading = false,
    this.error,
    this.isSuccess = false,
  });

  @override
  List<Object?> get props => [message, isLoading, error, isSuccess];

  MessageSendState copyWith({
    Message? message,
    bool? isLoading,
    String? error,
    bool? isSuccess,
  }) {
    return MessageSendState(
      message: message ?? this.message,
      isLoading: isLoading ?? this.isLoading,
      error: error ?? this.error,
      isSuccess: isSuccess ?? this.isSuccess,
    );
  }

  MessageSendState loading() => copyWith(isLoading: true, error: null);

  MessageSendState success(Message message) => copyWith(
    isLoading: false,
    error: null,
    isSuccess: true,
    message: message,
  );

  MessageSendState failure(String error) =>
      copyWith(isLoading: false, error: error, isSuccess: false);
}

/// Typing Indicator State
class TypingState extends Equatable {
  final Map<String, bool> typingUsers; // userId -> isTyping

  const TypingState({this.typingUsers = const {}});

  @override
  List<Object?> get props => [typingUsers];

  bool isUserTyping(String userId) => typingUsers[userId] ?? false;

  TypingState copyWith({Map<String, bool>? typingUsers}) {
    return TypingState(typingUsers: typingUsers ?? this.typingUsers);
  }
}
