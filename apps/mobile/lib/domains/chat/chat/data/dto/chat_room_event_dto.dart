import 'package:equatable/equatable.dart';
import 'package:hishumi/shared/utils/public_kyc_wire.dart';

import 'message_dto.dart';

/// Chat room WebSocket event DTO.
///
/// This models the backend `chat.room.created` / `chat.room.updated` payload
/// as a typed room-summary snapshot. It is intentionally parse-only for now:
/// consumers can deserialize it without mutating chat-list state yet.
class ChatRoomEventDto extends Equatable {
  final WebSocketEventType eventType;
  final String roomId;
  final String roomType;
  final String otherUserId;
  final ChatRoomParticipantDto? otherUser;
  final String? linkedOrderId;
  final ChatRoomLastMessageDto? lastMessage;
  final int unreadCount;
  final DateTime createdAt;
  final DateTime updatedAt;
  final DateTime lastMessageAt;

  /// Session/account identity of the viewer this frame was dispatched under.
  ///
  /// TRANSPORT METADATA ONLY: it never comes from the backend wire and is not
  /// serialized by [toJson]. [RealtimeCoordinator] stamps it from the active
  /// authenticated session before handing the frame to the chat gateway, so a
  /// frame emitted under account A can never mutate account B's state after a
  /// switch.
  final String? viewerUserId;

  /// Viewer read boundary carried by a read-state `chat.room.updated` frame.
  /// Absent on message/created/moderation events.
  final DateTime? readAt;

  /// Identity half of [readAt] — the same `(timestamp, id)` boundary the REST
  /// read receipt returns. Null only for the empty-room server-time boundary.
  final String? readMessageId;

  const ChatRoomEventDto({
    required this.eventType,
    required this.roomId,
    required this.roomType,
    required this.otherUserId,
    this.otherUser,
    this.linkedOrderId,
    this.lastMessage,
    required this.unreadCount,
    required this.createdAt,
    required this.updatedAt,
    required this.lastMessageAt,
    this.viewerUserId,
    this.readAt,
    this.readMessageId,
  });

  factory ChatRoomEventDto.fromWebSocketEvent(WebSocketEventDto event) {
    if (event.type != WebSocketEventType.roomCreated &&
        event.type != WebSocketEventType.roomUpdated) {
      throw FormatException('unsupported chat room event type: ${event.type}');
    }
    return ChatRoomEventDto.fromJson(event.payload, eventType: event.type);
  }

  factory ChatRoomEventDto.fromJson(
    Map<String, dynamic> json, {
    required WebSocketEventType eventType,
    String? viewerUserId,
  }) {
    final roomId = json['room_id'] as String?;
    final roomType = json['room_type'] as String?;
    final otherUserId = json['other_user_id'] as String?;
    final unreadCount = _readUnreadCount(json);
    final createdAt = _readDateTime(json, 'created_at');
    final updatedAt = _readDateTime(json, 'updated_at');
    final lastMessageAt = _readDateTime(json, 'last_message_at');
    final readAt = _readOptionalDateTime(json, 'read_at');
    final rawReadMessageId = json['last_read_message_id'];
    final readMessageId =
        rawReadMessageId is String && rawReadMessageId.isNotEmpty
        ? rawReadMessageId
        : null;

    if (roomId == null || roomId.isEmpty) {
      throw const FormatException('room_id is required');
    }
    if (roomType == null || roomType.isEmpty) {
      throw const FormatException('room_type is required');
    }
    if (otherUserId == null || otherUserId.isEmpty) {
      throw const FormatException('other_user_id is required');
    }

    final otherUser = _readOtherUser(json);
    // CANONICAL IDENTITY: a direct/negotiation room summary must carry the
    // peer's public card (username/avatar/lifecycle), exactly like the REST
    // room-list item. Without it a consumer would either invent a name or
    // fail closed to an "unavailable" participant — losing identity truth.
    // Support rooms have no human counterparty, so the card is not required.
    if (roomType != 'support') {
      if (otherUser == null) {
        throw const FormatException(
          'other_user is required for a direct room event',
        );
      }
      if (otherUser.id != otherUserId) {
        throw const FormatException('other_user.id must match other_user_id');
      }
    }

    final lastMessage = json['last_message'] is Map<String, dynamic>
        ? ChatRoomLastMessageDto.fromJson(
            json['last_message'] as Map<String, dynamic>,
          )
        : null;
    // ENTITY/ROOM CONSISTENCY: a last-message summary may only describe the
    // room this frame is about. A mismatched room_id is cross-room identity
    // corruption, not a mergeable edge case.
    if (lastMessage != null && lastMessage.roomId != roomId) {
      throw const FormatException('last_message.room_id must match room_id');
    }

    return ChatRoomEventDto(
      eventType: eventType,
      roomId: roomId,
      roomType: roomType,
      otherUserId: otherUserId,
      otherUser: otherUser,
      linkedOrderId: json['linked_order_id'] as String?,
      lastMessage: lastMessage,
      unreadCount: unreadCount,
      createdAt: createdAt,
      updatedAt: updatedAt,
      lastMessageAt: lastMessageAt,
      viewerUserId: viewerUserId,
      readAt: readAt,
      readMessageId: readMessageId,
    );
  }

  Map<String, dynamic> toJson() => {
    'room_id': roomId,
    'room_type': roomType,
    'other_user_id': otherUserId,
    if (otherUser != null) 'other_user': otherUser!.toJson(),
    if (linkedOrderId != null) 'linked_order_id': linkedOrderId,
    if (lastMessage != null) 'last_message': lastMessage!.toJson(),
    'unread_count': unreadCount,
    'created_at': createdAt.toIso8601String(),
    'updated_at': updatedAt.toIso8601String(),
    'last_message_at': lastMessageAt.toIso8601String(),
    if (readAt != null) 'read_at': readAt!.toIso8601String(),
    if (readMessageId != null) 'last_read_message_id': readMessageId,
  };

  @override
  List<Object?> get props => [
    eventType,
    roomId,
    roomType,
    otherUserId,
    otherUser,
    linkedOrderId,
    lastMessage,
    unreadCount,
    createdAt,
    updatedAt,
    lastMessageAt,
    viewerUserId,
    readAt,
    readMessageId,
  ];
}

class ChatRoomParticipantDto extends Equatable {
  final String id;
  final String? username;
  final String? displayName;
  final String? avatarUrl;
  final String? lifecycle;
  final bool isKycVerified;

  const ChatRoomParticipantDto({
    required this.id,
    this.username,
    this.displayName,
    this.avatarUrl,
    this.lifecycle,
    this.isKycVerified = false,
  });

  factory ChatRoomParticipantDto.fromJson(Map<String, dynamic> json) {
    final id = (json['id'] as String?) ?? (json['user_id'] as String?) ?? '';
    if (id.isEmpty) {
      throw const FormatException('other_user.id is required');
    }

    return ChatRoomParticipantDto(
      id: id,
      username: json['username'] as String?,
      displayName: json['display_name'] as String?,
      avatarUrl:
          (json['avatar_url'] as String?) ?? (json['avatarUrl'] as String?),
      lifecycle: json['lifecycle'] as String?,
      isKycVerified: publicKycVerifiedFromUserCard(json),
    );
  }

  Map<String, dynamic> toJson() => {
    'id': id,
    if (username != null) 'username': username,
    if (displayName != null) 'display_name': displayName,
    if (avatarUrl != null) 'avatar_url': avatarUrl,
    if (lifecycle != null) 'lifecycle': lifecycle,
    'is_kyc_verified': isKycVerified,
  };

  @override
  List<Object?> get props => [
    id,
    username,
    displayName,
    avatarUrl,
    lifecycle,
    isKycVerified,
  ];
}

class ChatRoomLastMessageDto extends Equatable {
  final String id;
  final String roomId;
  final String senderId;
  final String messageType;
  final String? body;
  final Map<String, dynamic>? attachmentJson;

  /// Same media signal as the REST room-list last_message (`has_media`).
  final bool hasMedia;
  final bool isHidden;
  final DateTime createdAt;

  const ChatRoomLastMessageDto({
    required this.id,
    required this.roomId,
    required this.senderId,
    required this.messageType,
    this.body,
    this.attachmentJson,
    this.hasMedia = false,
    required this.isHidden,
    required this.createdAt,
  });

  factory ChatRoomLastMessageDto.fromJson(Map<String, dynamic> json) {
    final id = json['id'] as String?;
    final roomId = json['room_id'] as String?;
    final senderId = json['sender_id'] as String?;
    final messageType =
        (json['message_type'] as String?) ??
        (json['type'] as String?) ??
        'text';
    final isHidden = _readIsHidden(json);
    final createdAt = _readDateTime(json, 'created_at');

    if (id == null || id.isEmpty) {
      throw const FormatException('last_message.id is required');
    }
    if (roomId == null || roomId.isEmpty) {
      throw const FormatException('last_message.room_id is required');
    }
    if (senderId == null || senderId.isEmpty) {
      throw const FormatException('last_message.sender_id is required');
    }

    return ChatRoomLastMessageDto(
      id: id,
      roomId: roomId,
      senderId: senderId,
      messageType: messageType,
      body: isHidden
          ? null
          : (json['body'] as String?) ?? (json['content'] as String?),
      attachmentJson: json['attachment_json'] is Map<String, dynamic>
          ? json['attachment_json'] as Map<String, dynamic>
          : json['attachment'] is Map<String, dynamic>
          ? json['attachment'] as Map<String, dynamic>
          : null,
      hasMedia: _readHasMedia(json),
      isHidden: isHidden,
      createdAt: createdAt,
    );
  }

  Map<String, dynamic> toJson() => {
    'id': id,
    'room_id': roomId,
    'sender_id': senderId,
    'message_type': messageType,
    if (body != null) 'body': body,
    if (attachmentJson != null) 'attachment_json': attachmentJson,
    if (hasMedia) 'has_media': true,
    if (isHidden) 'is_hidden': true,
    'created_at': createdAt.toIso8601String(),
  };

  @override
  List<Object?> get props => [
    id,
    roomId,
    senderId,
    messageType,
    body,
    attachmentJson,
    hasMedia,
    isHidden,
    createdAt,
  ];
}

DateTime _readDateTime(Map<String, dynamic> json, String key) {
  final raw = json[key];
  if (raw is String && raw.isNotEmpty) {
    return DateTime.parse(raw);
  }
  throw FormatException('$key is required');
}

DateTime? _readOptionalDateTime(Map<String, dynamic> json, String key) {
  final raw = json[key];
  if (raw is String && raw.isNotEmpty) {
    return DateTime.tryParse(raw);
  }
  return null;
}

int _readUnreadCount(Map<String, dynamic> json) {
  final raw = json['unread_count'];
  if (raw is int) return raw;
  if (raw is num) return raw.toInt();
  if (raw is String) return int.tryParse(raw) ?? 0;
  return 0;
}

bool _readIsHidden(Map<String, dynamic> json) {
  final raw = json['is_hidden'];
  if (raw is bool) return raw;
  if (raw is num) return raw != 0;
  if (raw is String) {
    final normalized = raw.trim().toLowerCase();
    return normalized == 'true' || normalized == '1';
  }
  return false;
}

bool _readHasMedia(Map<String, dynamic> json) {
  final raw = json['has_media'];
  if (raw is bool) return raw;
  if (raw is num) return raw != 0;
  if (raw is String) {
    final normalized = raw.trim().toLowerCase();
    return normalized == 'true' || normalized == '1';
  }
  return false;
}

ChatRoomParticipantDto? _readOtherUser(Map<String, dynamic> json) {
  final raw = json['other_user'];
  if (raw is Map<String, dynamic>) {
    return ChatRoomParticipantDto.fromJson(raw);
  }
  return null;
}
