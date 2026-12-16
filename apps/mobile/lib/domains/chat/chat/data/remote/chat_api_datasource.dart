import 'package:hishumi/core/api/api.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart';

/// Chat API Datasource
///
/// Handles HTTP calls to Go backend for chat operations.
class ChatApiDatasource extends BaseApiRepository {
  ChatApiDatasource(super.apiClient, {super.logger});

  // ========================================
  // Room Operations
  // ========================================

  /// Get or create a direct chat room with another user
  Future<Result<ChatDto>> getOrCreateDirectRoom(String otherUserId) async {
    return executeRequest(
      () => apiClient.post('/chat/direct/$otherUserId'),
      parser: (data) => ChatDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// READ-ONLY resolution of an existing direct room by user id
  /// (`GET /chat/direct/{userId}`).
  ///
  /// A missing room is a 404 (`NOT_FOUND`) — opening a conversation NEVER
  /// creates one. The conversation becomes persistent only through the atomic
  /// first-message send ([sendDirectMessage]).
  Future<Result<ChatDto>> getDirectRoom(String otherUserId) async {
    return executeRequest(
      () => apiClient.get('/chat/direct/$otherUserId'),
      parser: (data) => ChatDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// ATOMIC first-message send addressed by user id
  /// (`POST /chat/direct/{userId}/messages`).
  ///
  /// The room (when absent) and the message commit as ONE server-side unit —
  /// a failed send leaves no phantom conversation. The response carries the
  /// canonical sent-message shape plus the `room` summary.
  Future<Result<DirectMessageSendDto>> sendDirectMessage(
    String otherUserId,
    SendMessageDto request,
  ) async {
    return executeRequest(
      () => apiClient.post(
        '/chat/direct/$otherUserId/messages',
        data: request.toJson(),
      ),
      parser: (data) {
        final map = data as Map<String, dynamic>;
        return DirectMessageSendDto.fromJson(map);
      },
    );
  }

  /// Link an order to a chat room for commerce continuity.
  ///
  /// This enables order↔chat alignment by linking an order to an existing chat room.
  /// Used when:
  /// - Order is created from chat (chat-born order)
  /// - User navigates from order detail to chat (direct order → chat continuity)
  Future<Result<ChatDto>> linkOrderToChat(String roomId, String orderId) async {
    return executeRequest(
      () => apiClient.put(
        '/chat/rooms/$roomId/link-order',
        data: {'order_id': orderId},
      ),
      parser: (data) => ChatDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// List all chat rooms for the authenticated user.
  ///
  /// Uses cursor-based pagination.
  /// Returns rooms ordered by last_message_at DESC (newest first).
  Future<Result<List<ChatDto>>> listRooms({
    String? cursorLastMessageAt,
    String? cursorId,
    int limit = 50,
  }) async {
    final queryParams = <String, dynamic>{
      'limit': limit,
      if (cursorLastMessageAt != null)
        'cursor_last_message_at': cursorLastMessageAt,
      if (cursorId != null) 'cursor_id': cursorId,
    };

    return executeRequest(
      () => apiClient.get('/chat/rooms', queryParameters: queryParams),
      parser: (data) {
        final list = data['data'] as List<dynamic>;
        return list
            .map((e) => ChatDto.fromJson(e as Map<String, dynamic>))
            .toList();
      },
    );
  }

  /// Canonical unread badge projection (`GET /chat/unread-summary`).
  ///
  /// Server-authoritative: the total is computed from the same visibility and
  /// read-boundary rules as the room list. The client never sums a page.
  Future<Result<ChatUnreadSummaryDto>> getUnreadSummary() async {
    return executeRequest(
      () => apiClient.get('/chat/unread-summary'),
      parser: (data) =>
          ChatUnreadSummaryDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Get a single chat room by id.
  ///
  /// Canonical conversation-open read (`GET /chat/rooms/:room_id`). Returns the
  /// same room-summary contract as a room-list item, so the conversation
  /// surface resolves the room identity it was opened for.
  Future<Result<ChatDto>> getRoom(String roomId) async {
    return executeRequest(
      () => apiClient.get('/chat/rooms/$roomId'),
      parser: (data) => ChatDto.fromJson(data as Map<String, dynamic>),
    );
  }

  // ========================================
  // Message Operations
  // ========================================

  /// Send a message to a chat room
  Future<Result<MessageDto>> sendMessage(
    String chatRoomId,
    SendMessageDto request,
  ) async {
    return executeRequest(
      () => apiClient.post(
        '/chat/rooms/$chatRoomId/messages',
        data: request.toJson(),
      ),
      parser: (data) => MessageDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// List messages in a chat room with pagination
  Future<Result<ListMessagesDto>> listMessages(
    String chatRoomId, {
    DateTime? cursorCreatedAt,
    String? cursorId,
    int limit = 20,
  }) async {
    final queryParams = <String, dynamic>{
      'limit': limit,
      if (cursorCreatedAt != null)
        'cursor_created_at': cursorCreatedAt.toUtc().toIso8601String(),
      if (cursorId != null && cursorId.isNotEmpty) 'cursor_id': cursorId,
    };

    return executeRequest(
      () => apiClient.get(
        '/chat/rooms/$chatRoomId/messages',
        queryParameters: queryParams,
      ),
      parser: (data) => ListMessagesDto.fromJson(data as Map<String, dynamic>),
    );
  }

  // ========================================
  // Read Receipts
  // ========================================

  /// Mark messages as read in a chat room.
  ///
  /// The read cursor is server-owned; the request carries no client time.
  Future<Result<MarkReadResponseDto>> markMessagesAsRead(
    String chatRoomId, {
    String? lastMessageId,
  }) async {
    return executeRequest(
      () => apiClient.post(
        '/chat/rooms/$chatRoomId/read',
        data: lastMessageId == null
            ? null
            : <String, dynamic>{'last_message_id': lastMessageId},
      ),
      parser: (data) =>
          MarkReadResponseDto.fromJson(data as Map<String, dynamic>),
    );
  }

  // NOTE: commerce write endpoints (negotiation, shipping quote) are owned
  // by their commerce domains — never call them from the chat datasource.
}
