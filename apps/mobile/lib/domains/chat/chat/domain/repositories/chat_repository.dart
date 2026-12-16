import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';

/// Chat Repository Interface
///
/// Defines contract for chat data operations.
///
/// CANONICAL REALTIME CONTRACT: the app-root RealtimeCoordinator owns the raw
/// WebSocket subscription and forwards `chat.room.created` /
/// `chat.room.updated` (user-targeted) to the chat domain gateway. This
/// repository has no realtime transport dependency. Consumers re-fetch message
/// bodies over REST — the WS frame intentionally carries no message content
/// (ADR-005). There is no message stream, no typing stream and no read-receipt
/// stream.
abstract class ChatRepository {
  // ========================================
  // Chat Operations
  // ========================================

  /// Get or create chat between two users
  ///
  /// EXPLICIT start-conversation action only. Chat entry points must NEVER
  /// call this to open a conversation — use [findDirectRoom] on open and
  /// [sendDirectMessage] on first send, so opening a chat cannot create a
  /// persistent empty room.
  Future<Result<Chat>> getOrCreateChat({required List<String> participantIds});

  /// READ-ONLY resolution of the EXISTING direct conversation with
  /// [otherUserId], or null when none exists yet.
  ///
  /// A 404 from the server is a legitimate "no conversation yet" and maps to
  /// `Result.success(null)`; transport and server failures remain errors.
  /// This NEVER creates a conversation.
  Future<Result<Chat?>> findDirectRoom(String otherUserId);

  /// Get chat by ID
  Future<Result<Chat>> getChatById(String chatId);

  /// Get user's chats with pagination
  Future<Result<List<Chat>>> getUserChats({
    required String userId,
    int page = 1,
    int limit = 20,
  });

  /// Server-authoritative unread badge projection.
  ///
  /// This is the ONLY source of the app-level chat badge. It is never derived
  /// from the loaded room page; the backend computes it from the same room
  /// visibility and read-boundary authority as the room list.
  Future<Result<ChatUnreadSummary>> getUnreadSummary();

  /// Link order to chat for commerce continuity (order↔chat alignment)
  /// Used when:
  /// - Order is created from chat (chat-born order)
  /// - User navigates from order detail to chat (direct order → chat continuity)
  Future<Result<Chat>> linkOrderToChat({
    required String roomId,
    required String orderId,
  });

  // ========================================
  // Message Operations
  // ========================================

  /// Send message
  ///
  /// A commerce product attachment travels ONLY as a canonical
  /// [ChatResourceOccurrenceRequest] (`direct_commerce_insert_chat`); there is
  /// no object-reference send path and no client attachment snapshot.
  Future<Result<Message>> sendMessage({
    required String chatId,
    required String senderId,
    required String senderName,
    required String content,
    MessageType type,

    /// Canonical chat media: the PENDING asset ids (register step) this message
    /// attaches, in display order. Raw media urls are never sent — the backend
    /// owns asset validation, ownership and the pending window.
    List<String> mediaAssetIds,
    String? replyToId,
    List<String> mentionedUserIds,
    // Explicit resource occurrence (composer direct-commerce attach).
    ChatResourceOccurrenceRequest? resourceOccurrence,

    /// Identity of ONE logical send. Callers that own retry MUST reuse it on
    /// every attempt; the backend deduplicates by
    /// (sender_id, idempotency_key). Null asks the repository to mint one.
    String? idempotencyKey,
  });

  /// ATOMIC first-message send addressed by [otherUserId]
  /// (`POST /chat/direct/:user_id/messages`).
  ///
  /// The server creates the conversation (when absent) and persists the
  /// message as ONE unit — a failed send leaves no phantom conversation. The
  /// result carries both the message and the room so the caller can adopt the
  /// conversation id without a second read.
  Future<Result<DirectMessageSendResult>> sendDirectMessage({
    required String otherUserId,
    required String senderId,
    required String senderName,
    required String content,
    MessageType type,
    List<String> mediaAssetIds = const [],
    ChatResourceOccurrenceRequest? resourceOccurrence,

    /// Identity of ONE logical send, replayed by a retry.
    String? idempotencyKey,
  });

  /// Get messages with pagination
  Future<Result<List<Message>>> getMessages({
    required String chatId,
    required String userId,
    int page = 1,
    int limit = 50,
    DateTime? cursorCreatedAt,
    String? cursorId,
  });

  // ========================================
  // Read Receipts
  // ========================================

  /// Mark messages as read. Returns the canonical server-issued receipt.
  /// [lastMessageId] is the latest message rendered by this device; the server
  /// uses its stored timestamp as the read boundary. It is never a device time.
  Future<Result<ChatReadReceipt>> markMessagesAsRead({
    required String chatId,
    required String userId,
    List<String>? messageIds,
    String? lastMessageId,
  });

  // NOTE: commerce write operations (negotiation, shipping quote) do NOT
  // belong here — they are owned by their commerce domains (Owner rule
  // 2026-10-01: chat never handles shipping; the Shipping domain owns the
  // manual shipping quote end-to-end).
}
