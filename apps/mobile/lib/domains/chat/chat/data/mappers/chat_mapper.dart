import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/attachment_dto.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/attachment/attachment.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

/// Chat Mapper - Entity ↔ DTO conversion
///
/// **MESSAGE TYPE NORMALIZATION:**
/// - When SENDING to API: Media types (image, video, file) → "text"
/// - When PARSING from API: the render type is DERIVED from `media_urls`
///   (chat media is orthogonal to message_type: a foto/video message is
///   `text + media_urls` on the wire)
/// - Backend only recognizes: "text", "system", "negotiation_proposal"
///
/// **This is intentional:** Backend treats media as attachment payload, not message type.
/// Frontend UI uses separate enum values for rendering convenience only.
class ChatMapper {
  /// Convert DTO to Domain Entity
  static Chat toDomain(ChatDto dto) {
    return Chat(
      id: dto.id,
      type: _stringToChatType(dto.type),
      roomType: ChatRoomType.fromWire(dto.roomType),
      participantIds: dto.participantIds,
      participantNames: dto.participantNames,
      participantAvatars: dto.participantAvatars,
      lastMessage: dto.lastMessage != null
          ? _lastMessageToDomain(dto.lastMessage!)
          : null,
      createdAt: dto.createdAt,
      updatedAt: dto.updatedAt,
      unreadCount: dto.unreadCount,
      isActive: dto.isActive,
      status: _stringToChatStatus(dto.status),
      deletedBy: dto.deletedBy,
      supportCategory: dto.supportCategory != null
          ? _stringToSupportCategory(dto.supportCategory!)
          : null,
      supportPriority: dto.supportPriority != null
          ? _stringToSupportPriority(dto.supportPriority!)
          : null,
      supportStatus: dto.supportStatus != null
          ? _stringToSupportStatus(dto.supportStatus!)
          : null,
      assignedToAdmin: dto.assignedToAdmin,
      assignedAdminName: dto.assignedAdminName,
      assignedAt: dto.assignedAt,
      resolvedAt: dto.resolvedAt,
      resolvedBy: dto.resolvedBy,
      firstResponseAt: dto.firstResponseAt,
      linkedOrderId: dto.linkedOrderId,
      // E4.1/E4.2/E4.3 — Per-participant lifecycle. Wire strings converted
      // via ContentLifecycleParse.fromWire (null/unknown/missing → active
      // at parse time). Users ABSENT from the wire map fail closed to
      // unavailable via Chat.getParticipantLifecycle — missing wire is
      // never treated as active on display paths.
      participantLifecycles: _participantLifecyclesToDomain(
        dto.participantLifecycles,
      ),
      participantKycVerified: dto.participantKycVerified,
    );
  }

  /// Convert Domain Entity to DTO
  static ChatDto toDto(Chat entity) {
    return ChatDto(
      id: entity.id,
      type: _chatTypeToString(entity.type),
      roomType: _chatRoomTypeToString(entity.roomType),
      participantIds: entity.participantIds,
      participantNames: entity.participantNames,
      participantAvatars: entity.participantAvatars,
      lastMessage: entity.lastMessage != null
          ? _messageToLastMessageDto(entity.lastMessage!)
          : null,
      createdAt: entity.createdAt,
      updatedAt: entity.updatedAt,
      unreadCount: entity.unreadCount,
      isActive: entity.isActive,
      status: _chatStatusToString(entity.status),
      deletedBy: entity.deletedBy,
      supportCategory: entity.supportCategory != null
          ? _supportCategoryToString(entity.supportCategory!)
          : null,
      supportPriority: entity.supportPriority != null
          ? _supportPriorityToString(entity.supportPriority!)
          : null,
      supportStatus: entity.supportStatus != null
          ? _supportStatusToString(entity.supportStatus!)
          : null,
      assignedToAdmin: entity.assignedToAdmin,
      assignedAdminName: entity.assignedAdminName,
      assignedAt: entity.assignedAt,
      resolvedAt: entity.resolvedAt,
      resolvedBy: entity.resolvedBy,
      firstResponseAt: entity.firstResponseAt,
      linkedOrderId: entity.linkedOrderId,
      participantKycVerified: entity.participantKycVerified,
    );
  }

  /// Convert `List<DTO>` to `List<Entity>`
  static List<Chat> toDomainList(List<ChatDto> dtos) {
    return dtos.map((dto) => toDomain(dto)).toList();
  }

  /// Convert `List<Entity>` to `List<DTO>`
  static List<ChatDto> toDtoList(List<Chat> entities) {
    return entities.map((entity) => toDto(entity)).toList();
  }

  // ========================================
  // Message Mapping
  // ========================================

  /// Convert MessageDto to Domain Entity
  static Message messageToDomain(MessageDto dto) {
    if (dto.isHidden) {
      return Message(
        id: dto.id,
        chatId: dto.chatRoomId,
        senderId: dto.senderId,
        senderName: dto.senderName,
        senderUsername: dto.senderUsername,
        senderAvatar: dto.senderAvatar,
        content: '',
        isHidden: true,
        type: _stringToMessageType(dto.type),
        mediaUrls: const [],
        createdAt: dto.createdAt,
        status: _stringToMessageStatus(dto.status),
        isEdited: dto.isEdited,
        replyToId: null,
        mentionedUserIds: const [],
        deletedBy: const [],
        senderLifecycle: ContentLifecycleParse.fromWire(dto.senderLifecycle),
        attachmentSellerTrustLifecycle:
            dto.attachmentSellerTrustLifecycle != null
            ? ContentLifecycleParse.fromWire(dto.attachmentSellerTrustLifecycle)
            : ContentLifecycle.active,
      );
    }

    final attachments = _dtoAttachmentToDomain(dto.attachment);

    // Merge the viewer-scoped Commerce projection onto the shipping quote
    // attachment. The mapper CARRIES the projection verbatim — it never
    // recomputes quote lifecycle or buyer eligibility.
    final shippingQuote = _mergeShippingQuoteProjection(
      attachments['shippingQuote'] as ShippingQuoteAttachment?,
      dto.shippingQuoteProjection,
    );

    final media = _dtoMediaToDomain(dto);
    final mediaUrls = media.map((item) => item.url).toList();

    return Message(
      id: dto.id,
      chatId: dto.chatRoomId,
      senderId: dto.senderId,
      senderName: dto.senderName,
      senderUsername: dto.senderUsername,
      senderAvatar: dto.senderAvatar,
      content: dto.content,
      isHidden: dto.isHidden,
      type: _resolveMessageType(dto.type, mediaUrls),
      mediaUrls: mediaUrls,
      media: media,
      hasMedia: media.isNotEmpty,
      objectReference: attachments['objectReference'] as ShareReference?,
      negotiationProposal:
          attachments['negotiationProposal'] as NegotiationProposalAttachment?,
      shippingQuote: shippingQuote,
      location: attachments['location'] as LocationAttachment?,
      createdAt: dto.createdAt,
      status: _stringToMessageStatus(dto.status),
      isEdited: dto.isEdited,
      replyToId: dto.replyToId,
      mentionedUserIds: dto.mentionedUserIds ?? const [],
      deletedBy: const [],
      // E4.1 — Tolerant parse of the message-sender lifecycle. Null /
      // unknown / missing all fall back to ContentLifecycle.active, so
      // legacy backends (where senderLifecycle is always null) continue
      // to render exactly as today. Render-passive: no widget consumes
      // this field yet.
      senderLifecycle: ContentLifecycleParse.fromWire(dto.senderLifecycle),
      // B1/B2 — Seller trust lifecycle for the attachment's referenced item.
      // Null → active (legacy-safe; old backends don't emit this field).
      attachmentSellerTrustLifecycle: dto.attachmentSellerTrustLifecycle != null
          ? ContentLifecycleParse.fromWire(dto.attachmentSellerTrustLifecycle)
          : ContentLifecycle.active,
      // Server-resolved resource representation for the resource this message
      // references. Null when the message carries no occurrence.
      resourceProjection: dto.resourceProjection,
    );
  }

  /// Convert `List<MessageDto>` to `List<Message>`
  static List<Message> messageListToDomain(List<MessageDto> dtos) {
    return dtos.map((dto) => messageToDomain(dto)).toList();
  }

  // ========================================
  // Helper Methods
  // ========================================

  /// E4.1 — Convert a wire-shaped participant-lifecycle map (keyed by user
  /// id → raw wire string) into a domain map (keyed by user id →
  /// ContentLifecycle).
  ///
  /// Each entry is converted via the canonical
  /// `ContentLifecycleParse.fromWire` helper, which tolerates null /
  /// unknown / empty values by collapsing them to `ContentLifecycle.active`
  /// at parse time. Empty input → empty map; participants absent from the
  /// wire map fail closed to `unavailable` via `Chat.getParticipantLifecycle`
  /// (missing wire is never active).
  static Map<String, ContentLifecycle> _participantLifecyclesToDomain(
    Map<String, String> wire,
  ) {
    if (wire.isEmpty) return const {};
    final out = <String, ContentLifecycle>{};
    wire.forEach((userId, raw) {
      out[userId] = ContentLifecycleParse.fromWire(raw);
    });
    return out;
  }

  static Message _lastMessageToDomain(LastMessageDto dto) {
    return Message(
      id: dto.id,
      chatId: '', // Not available in last message
      senderId: dto.senderId,
      senderName: dto.senderName,
      content: dto.content,
      isHidden: dto.isHidden,
      type: _stringToMessageType(dto.type),
      hasMedia: dto.hasMedia,
      createdAt: dto.createdAt,
      status: _stringToMessageStatus(dto.status),
    );
  }

  static LastMessageDto _messageToLastMessageDto(Message message) {
    return LastMessageDto(
      id: message.id,
      senderId: message.senderId,
      senderName: message.senderName,
      content: message.content,
      type: _messageTypeToString(message.type),
      hasMedia: message.hasMedia || message.mediaUrls.isNotEmpty,
      createdAt: message.createdAt,
      status: _messageStatusToString(message.status),
      isHidden: message.isHidden,
    );
  }

  // Chat Type conversions
  //
  // **BACKEND ALIGNMENT V1:**
  // Frontend ChatType aligns with backend canonical room types:
  // - Backend: `direct`, `negotiation`, `support`
  // - Frontend: `private` (maps to both direct/negotiation), `support`
  //
  // Legacy `group` and `channel` types were removed as they are not supported by backend.
  static ChatType _stringToChatType(String type) {
    switch (type) {
      case 'private':
      case 'direct': // Backend room type maps to frontend private
      case 'negotiation': // Backend room type maps to frontend private
        return ChatType.private;
      case 'support':
        return ChatType.support;
      default:
        return ChatType.private; // Default fallback
    }
  }

  static String _chatTypeToString(ChatType type) {
    // Frontend types map to backend for API calls
    // Backend uses: `direct`, `negotiation`, `support`
    switch (type) {
      case ChatType.private:
        return 'direct'; // Private chats map to backend 'direct' room type
      case ChatType.support:
        return 'support';
    }
  }

  static String _chatRoomTypeToString(ChatRoomType roomType) {
    return switch (roomType) {
      ChatRoomType.direct => 'direct',
      ChatRoomType.negotiation => 'negotiation',
      ChatRoomType.support => 'support',
      ChatRoomType.unknown => 'unknown',
    };
  }

  // Chat Status conversions
  static ChatStatus _stringToChatStatus(String status) {
    switch (status) {
      case 'active':
        return ChatStatus.active;
      case 'blocked':
        return ChatStatus.blocked;
      case 'deleted':
        return ChatStatus.deleted;
      default:
        return ChatStatus.active;
    }
  }

  static String _chatStatusToString(ChatStatus status) {
    switch (status) {
      case ChatStatus.active:
        return 'active';
      case ChatStatus.blocked:
        return 'blocked';
      case ChatStatus.deleted:
        return 'deleted';
    }
  }

  // Message Type conversions
  /// One ordered media list from the wire. `media[]` is canonical (it carries
  /// the persisted video poster); the flat `media_urls` path remains for
  /// optimistic/local fixtures where no item metadata exists.
  static List<ChatMediaItem> _dtoMediaToDomain(MessageDto dto) {
    if (dto.media.isNotEmpty) {
      return [
        for (final item in dto.media)
          ChatMediaItem(
            url: item.url,
            type: item.type,
            thumbnailUrl: item.thumbnailUrl,
          ),
      ];
    }
    return [
      for (final url in dto.mediaUrls ?? const <String>[])
        ChatMediaItem(
          url: url,
          type: MediaUploadOrchestrator.isVideoUrl(url) ? 'video' : 'image',
        ),
    ];
  }

  /// Resolve the RENDER type of a message.
  ///
  /// Chat media is orthogonal to `message_type` on the wire: a foto/video
  /// message is stored and delivered as `text` plus `media_urls`. The bubble
  /// therefore derives image|video from the media itself, and video detection
  /// stays owned by the single authority (`MediaUploadOrchestrator.isVideoUrl`)
  /// instead of being re-guessed here.
  static MessageType _resolveMessageType(
    String wireType,
    List<String> mediaUrls,
  ) {
    final parsed = _stringToMessageType(wireType);
    if (mediaUrls.isEmpty) return parsed;
    return MediaUploadOrchestrator.isVideoUrl(mediaUrls.first)
        ? MessageType.video
        : MessageType.image;
  }

  static MessageType _stringToMessageType(String type) {
    switch (type) {
      case 'text':
        return MessageType.text;
      case 'image':
        return MessageType.image;
      case 'video':
        return MessageType.video;
      case 'file':
        return MessageType.file;
      case 'system':
        return MessageType.system;
      case 'negotiation_proposal':
        return MessageType.negotiationProposal;
      default:
        return MessageType
            .text; // Fallback for unknown types (including legacy offer_reference)
    }
  }

  static String _messageTypeToString(MessageType type) {
    // SEND contract: media never travels as urls. A foto/video message is sent as
    // "text" (its caption, if any) plus `media_asset_ids` — the PENDING assets
    // registered through POST /chat/rooms/:room_id/media. The backend attaches
    // them atomically, so `message_type` stays "text" on the wire by design;
    // image|video is derived on READ from the projected `media_urls`.
    switch (type) {
      case MessageType.text:
      case MessageType.image:
      case MessageType.video:
      case MessageType.file:
        return 'text';
      case MessageType.system:
        return 'system';
      case MessageType.negotiationProposal:
        return 'negotiation_proposal';
      case MessageType.shippingQuote:
        return 'shipping_quote';
    }
  }

  // Message Status conversions
  static MessageStatus _stringToMessageStatus(String status) {
    switch (status) {
      case 'sending':
        return MessageStatus.sending;
      case 'sent':
        return MessageStatus.sent;
      case 'delivered':
        return MessageStatus.delivered;
      case 'read':
        return MessageStatus.read;
      case 'failed':
        return MessageStatus.failed;
      default:
        return MessageStatus.sent;
    }
  }

  static String _messageStatusToString(MessageStatus status) {
    switch (status) {
      case MessageStatus.sending:
        return 'sending';
      case MessageStatus.sent:
        return 'sent';
      case MessageStatus.delivered:
        return 'delivered';
      case MessageStatus.read:
        return 'read';
      case MessageStatus.failed:
        return 'failed';
    }
  }

  // Support Category conversions — canonical wire values only.
  static SupportCategory _stringToSupportCategory(String category) {
    return SupportCategory.fromWire(category) ?? SupportCategory.other;
  }

  static String _supportCategoryToString(SupportCategory category) {
    return category.wireValue;
  }

  // Support Priority conversions
  static SupportPriority _stringToSupportPriority(String priority) {
    return SupportPriority.values.firstWhere(
      (e) => e.name == priority,
      orElse: () => SupportPriority.medium,
    );
  }

  static String _supportPriorityToString(SupportPriority priority) {
    return priority.name;
  }

  // Support Status conversions — canonical lifecycle wire values only.
  static SupportStatus _stringToSupportStatus(String status) {
    return SupportStatus.fromWire(status) ?? SupportStatus.open;
  }

  static String _supportStatusToString(SupportStatus status) {
    return status.wireValue;
  }

  // ========================================
  // Attachment Mapping (Message attachments only)
  // ========================================

  /// Carries the backend-provided shipping quote projection onto the domain
  /// attachment. Pure read-through: no lifecycle evaluation happens here.
  static ShippingQuoteAttachment? _mergeShippingQuoteProjection(
    ShippingQuoteAttachment? attachment,
    ShippingQuoteProjectionDto? projection,
  ) {
    if (attachment == null || projection == null) return attachment;
    return attachment.copyWith(
      lifecycle: projection.lifecycle,
      isCurrent: projection.isCurrent,
      viewerActionable: projection.viewerActionable,
    );
  }

  static Map<String, dynamic> _dtoAttachmentToDomain(AttachmentDto? dto) {
    if (dto == null) return {};

    // Handle ShareReference (object reference)
    if (dto.type == 'reference') {
      try {
        return {
          'objectReference': ShareReferenceAttachmentDto.fromJson({
            'type': dto.type,
            'data': dto.data,
          }).toShareReference(),
        };
      } catch (_) {
        return {};
      }
    }

    // Convert API format (snake_case) to domain format (camelCase)
    final map = <String, dynamic>{'type': dto.type};

    switch (dto.type) {
      case 'negotiation_proposal':
        final proposalDto = dto as NegotiationProposalAttachmentDto;
        map['sessionId'] = proposalDto.sessionId;
        map['proposalSequence'] = proposalDto.proposalSequence;
        map['price'] = proposalDto.price;
        map['resourceType'] = proposalDto.resourceType;
        map['resourceId'] = proposalDto.resourceId;
        map['note'] = proposalDto.note;
        break;
      case 'shipping_quote':
        map['offerId'] = dto.data['offer_id'];
        map['linkedItemId'] = dto.data['linked_item_id'];
        map['linkedItemType'] = dto.data['linked_item_type'];
        map['linkedItemName'] = dto.data['linked_item_name'];
        map['linkedItemImage'] = dto.data['linked_item_image'];
        map['linkedItemPrice'] = dto.data['linked_item_price'];
        map['transportType'] = dto.data['transport_type'];
        map['courierName'] = dto.data['courier_name'];
        map['destinationProvinceId'] = dto.data['destination_province_id'];
        map['destinationProvinceName'] = dto.data['destination_province_name'];
        map['destinationCityId'] = dto.data['destination_city_id'];
        map['destinationCityName'] = dto.data['destination_city_name'];
        map['rate'] = dto.data['rate'];
        map['notes'] = dto.data['notes'];
        map['validUntil'] = dto.data['valid_until'];
        map['status'] = dto.data['status'];
        map['sellerId'] = dto.data['seller_id'];
        break;
      case 'location':
        map['latitude'] = dto.data['latitude'];
        map['longitude'] = dto.data['longitude'];
        map['placeName'] = dto.data['placeName'];
        map['address'] = dto.data['address'];
        break;
      default:
        map.addAll(dto.data);
    }

    // Convert to specific attachment types
    final attachment = AttachmentMapper.fromMap(map);

    if (attachment is NegotiationProposalAttachment) {
      return {'negotiationProposal': attachment};
    } else if (attachment is ShippingQuoteAttachment) {
      return {'shippingQuote': attachment};
    } else if (attachment is LocationAttachment) {
      return {'location': attachment};
    }

    // Note: Object reference attachments (forSale, auction, post, request) removed
    // These should now use ShareReference directly instead of Attachment wrappers

    return {};
  }

  // ========================================
  // Public Helper Methods for Repository
  // ========================================

  /// Convert MessageType enum to String (public for repository use)
  static String messageTypeToString(MessageType type) {
    return _messageTypeToString(type);
  }
}
