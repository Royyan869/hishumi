import 'package:hishumi/core/api/api_failure.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart';
import 'package:hishumi/domains/chat/chat/data/mappers/chat_mapper.dart';
import 'package:hishumi/domains/chat/chat/data/remote/chat_api_datasource.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';

/// Chat Repository Implementation
///
/// REST carries every read/write. Chat has NO realtime transport dependency:
/// the app-root RealtimeCoordinator owns the raw WebSocket subscription and
/// forwards `chat.room.created` / `chat.room.updated` to the domain gateway.
///
/// CANONICAL REALTIME AUTHORITY: room summary events only. The backend emits
/// `chat.room.updated` (user-targeted, viewer-scoped) for each message sent
/// to a room, for moderation hide/restore, for read-state changes and for
/// order linking. Consumers re-fetch message bodies over REST (ADR-005: no
/// message payload in WS frames).
///
/// KILLED DESIGNS (do not reintroduce):
/// - a repository/screen-level raw WebSocket listener;
/// - a message-level stream (`watchMessages`) that required a room
///   subscription and had no consumer;
/// - patching thread state from an event body;
/// - typing indicators and read-receipt streams (backend has no such
///   events);
/// - `chat.message.hidden` / `chat.message.restored` / `message.read`
///   handling — those event names are not emitted by the backend.
class ChatRepositoryImpl implements ChatRepository {
  final ChatApiDatasource _apiDatasource;

  ChatRepositoryImpl({required ChatApiDatasource apiDatasource})
    : _apiDatasource = apiDatasource;

  // ========================================
  // Chat Operations
  // ========================================

  @override
  Future<Result<Chat>> getOrCreateChat({
    required List<String> participantIds,
  }) async {
    // participantIds should have exactly 2 users: current user and other user
    if (participantIds.length != 2) {
      return Result.error('Direct chat requires exactly 2 participants');
    }

    final otherUserId = participantIds.last;

    // Call the datasource
    final result = await _apiDatasource.getOrCreateDirectRoom(otherUserId);

    return result.fold((error) => Result.error(error), (dto) {
      // Convert ChatDto to domain Chat entity
      final chat = ChatMapper.toDomain(dto);
      // Ensure participant IDs are set correctly from the original request
      return Result.success(chat.copyWith(participantIds: participantIds));
    });
  }

  @override
  Future<Result<Chat?>> findDirectRoom(String otherUserId) async {
    final result = await _apiDatasource.getDirectRoom(otherUserId);
    return result.fold((error) {
      // 404 = "no conversation yet" — a legitimate read outcome, not a
      // failure. Every other error (transport, 5xx, auth) stays an error so
      // open never silently masquerades as "no room".
      if (result.errorCode == 'NOT_FOUND' || result.statusCode == 404) {
        return Result<Chat?>.success(null);
      }
      return Result<Chat?>.error(error);
    }, (dto) => Result<Chat?>.success(ChatMapper.toDomain(dto)));
  }

  @override
  Future<Result<DirectMessageSendResult>> sendDirectMessage({
    required String otherUserId,
    required String senderId,
    required String senderName,
    required String content,
    MessageType type = MessageType.text,
    List<String> mediaAssetIds = const [],
    ChatResourceOccurrenceRequest? resourceOccurrence,
    String? idempotencyKey,
  }) async {
    final request = SendMessageDto(
      body: content,
      messageType: ChatMapper.messageTypeToString(type),
      // The logical-send owner supplies the key so a retry replays the same
      // command. Callers that do not own retry still get an actor-scoped key;
      // the pair-scoped suffix keeps keys distinct across conversations.
      idempotencyKey:
          idempotencyKey ??
          '${senderId}_${DateTime.now().microsecondsSinceEpoch}_direct_$otherUserId',
      mediaAssetIds: mediaAssetIds.isEmpty ? null : mediaAssetIds,
      resourceOccurrence: resourceOccurrence,
    );

    final result = await _apiDatasource.sendDirectMessage(otherUserId, request);
    if (result.isError) {
      // Forward the machine code so share callers can present the specific
      // public-only UX for a rejected Post share instead of a raw backend text.
      return Result.error(
        result.error ?? ApiFailure.unknown.name,
        code: result.errorCode,
        statusCode: result.statusCode,
      );
    }
    final dto = result.data!;
    return Result.success(
      DirectMessageSendResult(
        message: ChatMapper.messageToDomain(dto.message),
        chat: ChatMapper.toDomain(dto.room),
      ),
    );
  }

  @override
  Future<Result<Chat>> getChatById(String chatId) async {
    final result = await _apiDatasource.getRoom(chatId);
    return result.fold(
      (error) => Result.error(error),
      (dto) => Result.success(ChatMapper.toDomain(dto)),
    );
  }

  @override
  Future<Result<List<Chat>>> getUserChats({
    required String userId,
    int page = 1,
    int limit = 20,
  }) async {
    final result = await _apiDatasource.listRooms(limit: limit);
    return result.fold(
      (error) => Result.error(error),
      (dtos) => Result.success(ChatMapper.toDomainList(dtos)),
    );
  }

  @override
  Future<Result<ChatUnreadSummary>> getUnreadSummary() async {
    final result = await _apiDatasource.getUnreadSummary();
    return result.fold(
      (error) => Result.error(error),
      (dto) => Result.success(
        ChatUnreadSummary(
          totalUnread: dto.totalUnread,
          unreadRoomCount: dto.unreadRoomCount,
        ),
      ),
    );
  }

  @override
  Future<Result<Chat>> linkOrderToChat({
    required String roomId,
    required String orderId,
  }) async {
    final result = await _apiDatasource.linkOrderToChat(roomId, orderId);
    return result.fold(
      (error) => Result.error(error),
      (dto) => Result.success(ChatMapper.toDomain(dto)),
    );
  }

  // ========================================
  // Message Operations
  // ========================================

  @override
  Future<Result<Message>> sendMessage({
    required String chatId,
    required String senderId,
    required String senderName,
    required String content,
    MessageType type = MessageType.text,
    List<String> mediaAssetIds = const [],
    String? replyToId,
    List<String> mentionedUserIds = const [],
    ChatResourceOccurrenceRequest? resourceOccurrence,
    String? idempotencyKey,
  }) async {
    final request = SendMessageDto(
      body: content,
      messageType: ChatMapper.messageTypeToString(type),
      // One key per logical send: a retry must replay the same command so the
      // backend converges on the already-persisted message.
      idempotencyKey:
          idempotencyKey ??
          '${senderId}_${DateTime.now().microsecondsSinceEpoch}_$chatId',
      mediaAssetIds: mediaAssetIds.isEmpty ? null : mediaAssetIds,
      replyToId: replyToId,
      mentionedUserIds: mentionedUserIds,
      // Declare what the message is about (communication reference only).
      resourceOccurrence: resourceOccurrence,
    );

    final result = await _apiDatasource.sendMessage(chatId, request);
    if (result.isError) {
      // Forward the machine code so share callers can present the specific
      // public-only UX for a rejected Post share instead of a raw backend text.
      return Result.error(
        result.error ?? ApiFailure.unknown.name,
        code: result.errorCode,
        statusCode: result.statusCode,
      );
    }
    return Result.success(ChatMapper.messageToDomain(result.data!));
  }

  @override
  Future<Result<List<Message>>> getMessages({
    required String chatId,
    required String userId,
    int page = 1,
    int limit = 50,
    DateTime? cursorCreatedAt,
    String? cursorId,
  }) async {
    final result = await _apiDatasource.listMessages(
      chatId,
      cursorCreatedAt: cursorCreatedAt,
      cursorId: cursorId,
      limit: limit,
    );
    return result.fold(
      (error) => Result.error(error),
      (dto) => Result.success(ChatMapper.messageListToDomain(dto.messages)),
    );
  }

  // ========================================
  // Read Receipts
  // ========================================

  @override
  Future<Result<ChatReadReceipt>> markMessagesAsRead({
    required String chatId,
    required String userId,
    List<String>? messageIds,
    String? lastMessageId,
  }) async {
    final result = await _apiDatasource.markMessagesAsRead(
      chatId,
      lastMessageId: lastMessageId,
    );
    return result.fold(
      (error) => Result.error(error),
      (dto) => Result.success(
        ChatReadReceipt(
          roomId: dto.roomId,
          unreadCount: dto.unreadCount,
          lastReadAt: dto.lastReadAt,
          lastReadMessageId: dto.lastReadMessageId,
        ),
      ),
    );
  }
}
