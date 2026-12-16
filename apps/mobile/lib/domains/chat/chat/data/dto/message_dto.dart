import 'package:equatable/equatable.dart';
import 'attachment_dto.dart';
import 'chat_dto.dart';
import 'chat_resource_occurrence_request.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

/// One ordered chat media item from the wire.
///
/// `thumbnail_url` is the PERSISTED display derivative (video poster) once the
/// backend readiness worker has proven it exists. It is empty while the poster
/// is still processing; the client then renders its play tile.
class ChatMediaDto extends Equatable {
  final String url;
  final String type;
  final String? thumbnailUrl;

  const ChatMediaDto({
    required this.url,
    required this.type,
    this.thumbnailUrl,
  });

  factory ChatMediaDto.fromJson(Map<String, dynamic> json) {
    final rawThumb = json['thumbnail_url'];
    final thumb = rawThumb is String && rawThumb.trim().isNotEmpty
        ? rawThumb.trim()
        : null;
    return ChatMediaDto(
      url: json['url'] as String? ?? '',
      type: (json['type'] as String?) ?? 'image',
      thumbnailUrl: thumb,
    );
  }

  @override
  List<Object?> get props => [url, type, thumbnailUrl];
}

/// Message DTO from API
class MessageDto extends Equatable {
  final String id;
  final String chatRoomId;
  final String senderId;
  final String senderName;
  final String senderUsername;
  final String? senderAvatar;
  final String content;
  final bool isHidden;
  final String type;
  final List<String>? mediaUrls;
  final List<ChatMediaDto> media;
  final AttachmentDto? attachment;
  final String status;
  final bool isRead;
  final bool isEdited;
  final DateTime? editedAt;
  final String? replyToId;
  final ReplyPreviewDto? replyPreview;
  final List<String>? mentionedUserIds;
  final DateTime createdAt;
  final DateTime updatedAt;

  /// E4.1 — Sender lifecycle wire string, parsed from the nested canonical
  /// `sender` UserCard (publiccard.UserCard.Lifecycle on the message-sender
  /// seam in backend/internal/interaction/chat/delivery/http/chat_handler.go
  /// messageToResponse). Always tolerant: null / missing / unknown is
  /// converted to `ContentLifecycle.active` at the mapper layer.
  ///
  /// Backend emits `null` today (publiccard.New is still in use on the
  /// chat sender hydrator at chat_handler.go:1255-1291); this field exists
  /// so the mobile ingestion seam is in place before any backend activation.
  /// No build_runner regeneration is needed — MessageDto.fromJson is hand-
  /// written, so the new field is read inline.
  final String? senderLifecycle;

  /// B1/B2 — Seller trust lifecycle for the item referenced in this message's
  /// attachment. Emitted by the backend at the top level of attachment_json.
  /// Null when absent (legacy-safe; mapper defaults to active).
  final String? attachmentSellerTrustLifecycle;

  /// Chat resource projection: the server-resolved, viewer-aware representation
  /// of the resource this message references. Null when the message carries no
  /// resource occurrence. Chat renders this; it never derives Commerce truth.
  final ResourceProjection? resourceProjection;

  /// Viewer-scoped shipping quote projection (`shipping_quote_projection`),
  /// present on messages carrying a shipping quote. Commerce owns the values;
  /// the conversation only reads them.
  final ShippingQuoteProjectionDto? shippingQuoteProjection;

  const MessageDto({
    required this.id,
    required this.chatRoomId,
    required this.senderId,
    required this.senderName,
    this.senderUsername = '',
    this.senderAvatar,
    required this.content,
    this.isHidden = false,
    required this.type,
    this.mediaUrls,
    this.media = const [],
    this.attachment,
    required this.status,
    required this.isRead,
    required this.isEdited,
    this.editedAt,
    this.replyToId,
    this.replyPreview,
    this.mentionedUserIds,
    required this.createdAt,
    required this.updatedAt,
    this.senderLifecycle,
    this.attachmentSellerTrustLifecycle,
    this.resourceProjection,
    this.shippingQuoteProjection,
  });

  factory MessageDto.fromJson(Map<String, dynamic> json) {
    final senderName =
        (json['sender_name'] as String?) ??
        (json['sender'] is Map<String, dynamic>
            ? (json['sender']['username'] as String?)
            : null) ??
        '';
    final senderUsername =
        (json['sender_username'] as String?) ??
        (json['sender'] is Map<String, dynamic>
            ? (json['sender']['username'] as String?)
            : null) ??
        '';
    final type =
        (json['type'] as String?) ??
        (json['message_type'] as String?) ??
        'text';
    final content =
        (json['content'] as String?) ?? (json['body'] as String?) ?? '';
    final isHidden = _readIsHidden(json);
    final rawAttachment = json['attachment'] ?? json['attachment_json'];
    final attachment = _readAttachment(rawAttachment);

    final media =
        (json['media'] as List<dynamic>?)
            ?.whereType<Map<String, dynamic>>()
            .map(ChatMediaDto.fromJson)
            .toList() ??
        const <ChatMediaDto>[];
    final mediaUrls = media.isNotEmpty
        ? media.map((item) => item.url).toList()
        : (json['media_urls'] as List<dynamic>?)?.cast<String>();

    return MessageDto(
      id: json['id'] as String,
      chatRoomId:
          (json['chat_room_id'] as String?) ?? (json['room_id'] as String),
      senderId: json['sender_id'] as String,
      senderName: senderName,
      senderUsername: senderUsername,
      senderAvatar: json['sender_avatar'] as String?,
      content: content,
      isHidden: isHidden,
      type: type,
      mediaUrls: mediaUrls,
      media: media,
      attachment: attachment,
      status: (json['status'] as String?) ?? 'sent',
      isRead: (json['is_read'] as bool?) ?? false,
      isEdited: (json['is_edited'] as bool?) ?? false,
      editedAt: json['edited_at'] != null
          ? DateTime.parse(json['edited_at'] as String)
          : null,
      replyToId: json['reply_to_id'] as String?,
      replyPreview: json['reply_preview'] != null
          ? ReplyPreviewDto.fromJson(
              json['reply_preview'] as Map<String, dynamic>,
            )
          : null,
      mentionedUserIds: (json['mentioned_user_ids'] as List<dynamic>?)
          ?.cast<String>(),
      createdAt: DateTime.parse(json['created_at'] as String),
      updatedAt: json['updated_at'] != null
          ? DateTime.parse(json['updated_at'] as String)
          : DateTime.parse(json['created_at'] as String),
      senderLifecycle: _readSenderLifecycle(json),
      attachmentSellerTrustLifecycle: _readAttachmentSellerTrustLifecycle(json),
      resourceProjection: _readResourceProjection(json),
      shippingQuoteProjection: _readShippingQuoteProjection(json),
    );
  }

  Map<String, dynamic> toJson() => {
    'id': id,
    'chat_room_id': chatRoomId,
    'sender_id': senderId,
    'sender_name': senderName,
    if (senderUsername.isNotEmpty) 'sender_username': senderUsername,
    if (senderAvatar != null) 'sender_avatar': senderAvatar,
    'content': content,
    'is_hidden': isHidden,
    'type': type,
    if (mediaUrls != null) 'media_urls': mediaUrls,
    if (media.isNotEmpty)
      'media': [
        for (final item in media)
          {
            'url': item.url,
            'type': item.type,
            if (item.thumbnailUrl != null) 'thumbnail_url': item.thumbnailUrl,
          },
      ],
    if (attachment != null) 'attachment': attachment!.toJson(),
    'status': status,
    'is_read': isRead,
    'is_edited': isEdited,
    if (editedAt != null) 'edited_at': editedAt!.toIso8601String(),
    if (replyToId != null) 'reply_to_id': replyToId,
    if (replyPreview != null) 'reply_preview': replyPreview!.toJson(),
    if (mentionedUserIds != null) 'mentioned_user_ids': mentionedUserIds,
    'created_at': createdAt.toIso8601String(),
    'updated_at': updatedAt.toIso8601String(),
  };

  @override
  List<Object?> get props => [
    id,
    chatRoomId,
    senderId,
    senderUsername,
    status,
    media,
    createdAt,
  ];
}

/// E4.1 — Extract the embedded message-sender lifecycle string from the
/// chat-message wire envelope.
///
/// Preference order (mirrors the E2.1 feed / E3.1 comment patterns):
///   1. `sender.lifecycle`        — populated by a future backend slice via
///                                   publiccard.NewWithLifecycle on the
///                                   message-sender card. Returns nil today
///                                   (publiccard.New is still in use at
///                                   chat_handler.go hydrateMessageSenders).
///   2. `sender_lifecycle`        — flat top-level fallback for envelope
///                                   shapes that may sidecar the lifecycle
///                                   string alongside the legacy
///                                   `sender_id` / `sender_name` scalars.
///                                   Not currently emitted; included for
///                                   forward-compat parity.
///
/// Returns null when both paths are absent / empty / non-string. The mapper
/// layer converts null into `ContentLifecycle.active` via the canonical
/// `ContentLifecycleParse.fromWire` helper. Never throws.
String? _readSenderLifecycle(Map<String, dynamic> json) {
  final sender = json['sender'];
  if (sender is Map<String, dynamic>) {
    final lc = sender['lifecycle'];
    if (lc is String && lc.isNotEmpty) return lc;
  }
  final flat = json['sender_lifecycle'];
  if (flat is String && flat.isNotEmpty) return flat;
  return null;
}

/// B1/B2 — Extract seller trust lifecycle from the message's attachment JSON.
///
/// The backend emits `seller_trust_lifecycle` at the TOP level of the
/// attachment_json map (not inside `data`). Checks both `attachment_json`
/// (backend wire key) and `attachment` (mobile DTO key) to handle both
/// API response formats and WebSocket payloads.
///
/// Returns null when absent — mapper layer defaults to ContentLifecycle.active.
String? _readAttachmentSellerTrustLifecycle(Map<String, dynamic> json) {
  // Primary: backend emits under response-side metadata
  final attachmentMetadata = json['attachment_metadata'];
  if (attachmentMetadata is Map<String, dynamic>) {
    final lc = attachmentMetadata['seller_trust_lifecycle'];
    if (lc is String && lc.isNotEmpty) return lc;
  }

  // Primary: backend emits under "attachment_json" key
  final attachmentJson = json['attachment_json'];
  if (attachmentJson is Map<String, dynamic>) {
    final lc = attachmentJson['seller_trust_lifecycle'];
    if (lc is String && lc.isNotEmpty) return lc;
  }
  // Fallback: mobile DTO format uses "attachment" key
  final attachment = json['attachment'];
  if (attachment is Map<String, dynamic>) {
    final lc = attachment['seller_trust_lifecycle'];
    if (lc is String && lc.isNotEmpty) return lc;
  }
  return null;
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

/// Parse the optional message attachment defensively (F1 isolation policy).
///
/// An attachment is display decoration, never message authority: a malformed
/// or unknown attachment type is dropped (null) so the message itself still
/// parses. Core message fields keep their strict contract — this helper never
/// swallows errors from required message fields.
///
/// A non-map attachment value is also dropped rather than throwing: the wire
/// carries maps for attachments, anything else is transport noise.
AttachmentDto? _readAttachment(Object? rawAttachment) {
  if (rawAttachment is! Map<String, dynamic>) return null;
  try {
    return parseAttachmentDto(rawAttachment);
    // ignore: avoid_catches_without_on_clauses
  } catch (_) {
    // Intentionally broad: typed DTO factories throw FormatException for
    // unknown shapes, but failed `as` casts surface as TypeError (an Error,
    // not an Exception). Either way the attachment is decoration — drop it.
    return null;
  }
}

/// Parse the optional server-resolved resource projection.
///
/// A malformed projection is dropped rather than failing the whole message:
/// the projection is display decoration, not message authority. Absent → null.
ResourceProjection? _readResourceProjection(Map<String, dynamic> json) {
  final raw = json['resource_projection'];
  if (raw is! Map<String, dynamic>) return null;
  try {
    return ResourceProjection.fromJson(raw);
  } on FormatException {
    return null;
  }
}

/// Parse the optional server-projected shipping quote projection.
///
/// A malformed projection is dropped rather than failing the whole message:
/// the projection is display decoration, not message authority. Absent → null.
ShippingQuoteProjectionDto? _readShippingQuoteProjection(
  Map<String, dynamic> json,
) {
  final raw = json['shipping_quote_projection'];
  if (raw is! Map<String, dynamic>) return null;
  return ShippingQuoteProjectionDto.fromJson(raw);
}

/// Viewer-scoped shipping quote projection.
///
/// Produced by the Shipping commerce authority and carried on the shipping
/// quote message. The conversation renders these values verbatim and must never
/// recompute quote lifecycle or buyer eligibility.
class ShippingQuoteProjectionDto extends Equatable {
  /// Read-time lifecycle for the badge:
  /// `active | expired | used | superseded | invalid | unavailable`.
  ///
  /// Null when the server did not send a usable string. UI must render a
  /// neutral state for null/unknown values. Never derived from the attachment
  /// snapshot or from `valid_until`.
  final String? lifecycle;

  final bool isCurrent;
  final bool viewerActionable;

  const ShippingQuoteProjectionDto({
    this.lifecycle,
    required this.isCurrent,
    required this.viewerActionable,
  });

  factory ShippingQuoteProjectionDto.fromJson(Map<String, dynamic> json) {
    final rawLifecycle = json['lifecycle'];
    final lifecycle = rawLifecycle is String && rawLifecycle.trim().isNotEmpty
        ? rawLifecycle.trim().toLowerCase()
        : null;

    // Defensive casts: a malformed/missing boolean must never fail the whole
    // message. Missing or wrong-typed values are fail-closed (non-actionable).
    return ShippingQuoteProjectionDto(
      lifecycle: lifecycle,
      isCurrent: json['is_current'] == true,
      viewerActionable: json['viewer_actionable'] == true,
    );
  }

  @override
  List<Object?> get props => [lifecycle, isCurrent, viewerActionable];
}

/// Reply Preview DTO
class ReplyPreviewDto extends Equatable {
  final String content;
  final String senderName;
  final String type;

  const ReplyPreviewDto({
    required this.content,
    required this.senderName,
    required this.type,
  });

  factory ReplyPreviewDto.fromJson(Map<String, dynamic> json) {
    return ReplyPreviewDto(
      content: json['content'] as String,
      senderName: json['sender_name'] as String,
      type: json['type'] as String,
    );
  }

  Map<String, dynamic> toJson() => {
    'content': content,
    'sender_name': senderName,
    'type': type,
  };

  @override
  List<Object?> get props => [content, senderName, type];
}

/// Send Message Request DTO
class SendMessageDto {
  final String body;
  final String messageType;

  /// Chat media assets this message carries, in display order. Each id is
  /// minted by POST /chat/rooms/:room_id/media (the register step) and attached
  /// atomically with the message — a message never carries raw media urls, so
  /// media can never bypass asset validation, ownership or the pending window.
  final List<String>? mediaAssetIds;
  final String? replyToId;
  final List<String>? mentionedUserIds;
  final String idempotencyKey;

  /// Communication reference the message carries (what the message is about).
  /// Identity only — never Commerce business state.
  final ChatResourceOccurrenceRequest? resourceOccurrence;

  const SendMessageDto({
    required this.body,
    required this.messageType,
    required this.idempotencyKey,
    this.mediaAssetIds,
    this.replyToId,
    this.mentionedUserIds,
    this.resourceOccurrence,
  });

  Map<String, dynamic> toJson() => {
    'body': body,
    'message_type': messageType,
    'idempotency_key': idempotencyKey,
    if (mediaAssetIds != null && mediaAssetIds!.isNotEmpty)
      'media_asset_ids': mediaAssetIds,
    if (replyToId != null) 'reply_to_id': replyToId,
    if (mentionedUserIds != null) 'mentioned_user_ids': mentionedUserIds,
    if (resourceOccurrence != null)
      'resource_occurrence': resourceOccurrence!.toJson(),
  };
}

/// List Messages Response DTO
class ListMessagesDto {
  final List<MessageDto> messages;
  final bool hasMore;
  final String? nextCursor;

  const ListMessagesDto({
    required this.messages,
    required this.hasMore,
    this.nextCursor,
  });

  factory ListMessagesDto.fromJson(Map<String, dynamic> json) {
    final list = (json['messages'] ?? json['data']) as List<dynamic>;
    return ListMessagesDto(
      messages: list
          .map((e) => MessageDto.fromJson(e as Map<String, dynamic>))
          .toList(),
      hasMore: (json['has_more'] as bool?) ?? false,
      nextCursor: json['next_cursor'] as String?,
    );
  }

  List<Object?> get props => [messages, hasMore, nextCursor];
}

/// Canonical response DTO for `POST /chat/rooms/:room_id/read`.
///
/// The backend owns the read timestamp. The request carries no timestamp.
class MarkReadResponseDto {
  final String roomId;
  final int unreadCount;
  final DateTime lastReadAt;

  /// Identity half of the canonical read boundary. Null only for the
  /// empty-room server-time boundary.
  final String? lastReadMessageId;

  const MarkReadResponseDto({
    required this.roomId,
    required this.unreadCount,
    required this.lastReadAt,
    this.lastReadMessageId,
  });

  factory MarkReadResponseDto.fromJson(Map<String, dynamic> json) {
    final roomId = json['room_id'] as String?;
    final rawUnread = json['unread_count'];
    final rawLastReadAt = json['last_read_at'];
    final rawLastReadMessageId = json['last_read_message_id'];

    if (roomId == null || roomId.isEmpty) {
      throw const FormatException('room_id is required');
    }
    if (rawUnread is! num) {
      throw const FormatException('unread_count is required');
    }
    if (rawLastReadAt is! String || rawLastReadAt.isEmpty) {
      throw const FormatException('last_read_at is required');
    }

    return MarkReadResponseDto(
      roomId: roomId,
      unreadCount: rawUnread.toInt(),
      lastReadAt: DateTime.parse(rawLastReadAt),
      lastReadMessageId:
          rawLastReadMessageId is String && rawLastReadMessageId.isNotEmpty
          ? rawLastReadMessageId
          : null,
    );
  }
}

/// WebSocket Event DTO
class WebSocketEventDto {
  final WebSocketEventType type;
  final Map<String, dynamic> payload;

  const WebSocketEventDto({required this.type, required this.payload});

  factory WebSocketEventDto.fromJson(Map<String, dynamic> json) {
    return WebSocketEventDto(
      type: WebSocketEventType.fromString(json['type'] as String),
      payload: (json['payload'] as Map<String, dynamic>),
    );
  }
}

/// WebSocket Event Type
///
/// CANONICAL CHAT WIRE CONTRACT (backend `internal/realtime`):
/// - `chat.room.created` / `chat.room.updated` → user-targeted room summary.
///
/// `chat.message.sent` has a backend producer but NO mobile consumer (the
/// canonical live-message signal is the viewer-scoped `chat.room.updated`
/// summary; room subscription/message-level delivery has no client caller).
/// It therefore maps to [WebSocketEventType.unknown] and is ignored by the
/// coordinator. The same applies to the killed names below.
///
/// FORBIDDEN / KILLED: `chat.message.sent`, `chat.message.hidden`,
/// `chat.message.restored`, `message.read`, `message.new`, `typing.started`,
/// `typing.stopped`, `user.online`, `user.offline`.
enum WebSocketEventType {
  roomCreated,
  roomUpdated,
  unknown;

  static WebSocketEventType fromString(String value) {
    switch (value) {
      case 'chat.room.created':
        return roomCreated;
      case 'chat.room.updated':
        return roomUpdated;
      default:
        return unknown;
    }
  }
}

/// Wire shape of the atomic direct first-message send
/// (`POST /chat/direct/{userId}/messages`): the persisted message plus the
/// room summary of the conversation it created or joined, so the client can
/// adopt the conversation id without a second read.
class DirectMessageSendDto extends Equatable {
  final MessageDto message;
  final ChatDto room;

  const DirectMessageSendDto({required this.message, required this.room});

  factory DirectMessageSendDto.fromJson(Map<String, dynamic> json) {
    return DirectMessageSendDto(
      message: MessageDto.fromJson(json['message'] as Map<String, dynamic>),
      room: ChatDto.fromJson(json['room'] as Map<String, dynamic>),
    );
  }

  @override
  List<Object?> get props => [message, room];
}
