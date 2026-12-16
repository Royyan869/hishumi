import 'package:equatable/equatable.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/domains/chat/attachment/attachment.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

// Support ticket enums — canonical source is the Support/CS domain.
// Imported for use within this file; re-exported so Chat consumers that
// reference support fields on Chat entity don't need a second import.
import 'package:hishumi/domains/system/support/domain/entities/support_ticket.dart'
    show SupportCategory, SupportPriority, SupportStatus;
export 'package:hishumi/domains/system/support/domain/entities/support_ticket.dart'
    show SupportCategory, SupportPriority, SupportStatus;

/// Chat Type - tipe chat untuk mention logic
///
/// **BACKEND ALIGNMENT V1:**
/// Frontend ChatType aligns with backend canonical room types:
/// - Backend room types: `direct`, `negotiation`, `support`
/// - Frontend mapping: `direct`/`negotiation` → `private`, `support` → `support`
///
/// **ROOM MODEL CLARITY:**
/// - All chats use the SAME Chat entity structure - no special "negotiation room" types
/// - Room purpose is determined by `context` ShareReference (forSale, auction, content, etc)
/// - Negotiations happen within regular private chats between buyer and seller
/// - Backend "negotiation" rooms map to frontend "private" (same chat, different backend context)
///
/// **Type meanings:**
/// - private: 1-on-1 chat (mentions DISABLED) - used for buyer-seller commerce, includes both backend "direct" and "negotiation" rooms
/// - support: Support chat user-to-admin (mentions DISABLED)
enum ChatType {
  /// 1-on-1 chat (mentions DISABLED)
  /// Maps to backend: `direct` OR `negotiation` room types
  /// Used for buyer-seller commerce chats
  private,

  /// Support chat user-to-admin (mentions DISABLED)
  /// Maps to backend: `support` room type
  support,
}

/// Canonical backend room type.
///
/// [ChatType] is a UI/mention grouping and intentionally collapses `direct`
/// and `negotiation` into `private`. That collapsed value is NOT the backend
/// direct-room contract. Business rules that require one exact buyer (Private
/// For Sale creation) MUST read this raw room type instead.
enum ChatRoomType {
  direct,
  negotiation,
  support,

  /// Missing/unrecognised wire value. Fails closed: never treated as direct.
  unknown;

  static ChatRoomType fromWire(Object? value) {
    return switch (value) {
      'direct' => ChatRoomType.direct,
      'negotiation' => ChatRoomType.negotiation,
      'support' => ChatRoomType.support,
      _ => ChatRoomType.unknown,
    };
  }
}

/// Chat Status
enum ChatStatus { active, blocked, deleted }

/// Message Type
///
/// **IMPORTANT: Backend vs Frontend Alignment**
///
/// **Backend recognizes ONLY:**
/// - "text" - All regular messages including media (media carried in mediaUrls array)
/// - "system" - System-generated messages (order created, payment confirmed, etc)
/// - "negotiation_proposal" - Commerce: negotiation proposal message
///
/// **Frontend UI convenience types:**
/// - text, image, video, file - For UI rendering differentiation
/// - All media types NORMALIZE to "text" when sending to API
/// - Backend receives "text" with mediaUrls array for media content
///
/// **DOMAIN BOUNDARY:**
/// - Chat owns message delivery and rendering
/// - Commerce attachments (negotiation_proposal) are carried via Attachment payload
/// - Chat does NOT process commerce logic - only displays attachment state
///
/// **Migration Note:** Do NOT add new message types for business features.
/// Use ShareReference for object references (forSale, auction, content)
/// Use Attachment system for workflow payloads (NegotiationProposalAttachment, etc.)
enum MessageType {
  text,
  image, // UI-only - normalizes to "text" for API
  video, // UI-only - normalizes to "text" for API
  file, // UI-only - normalizes to "text" for API
  system, // System messages (order created, etc)
  negotiationProposal, // Commerce: negotiation proposal (aligns with backend "negotiation_proposal")
  shippingQuote, // Commerce: manual shipping quote (aligns with backend "shipping_quote")
}

/// Message Status
enum MessageStatus { sending, sent, delivered, read, failed }

/// MessageType extension for backend string serialization
///
/// Note: This extension is for API response parsing (from backend to frontend).
/// When sending TO API, use ChatMapper.messageTypeToString() which normalizes media types to "text".
///
/// Backend message types: text, negotiation_proposal, shipping_quote, system (see message_type.go)
extension MessageTypeExtension on MessageType {
  String get value {
    switch (this) {
      case MessageType.text:
        return 'text';
      case MessageType.image:
        return 'text'; // Media types normalize to text for API
      case MessageType.video:
        return 'text'; // Media types normalize to text for API
      case MessageType.file:
        return 'text'; // Media types normalize to text for API
      case MessageType.system:
        return 'system';
      case MessageType.negotiationProposal:
        return 'negotiation_proposal';
      case MessageType.shippingQuote:
        return 'shipping_quote';
    }
  }

  static MessageType fromString(String value) {
    switch (value) {
      case 'text':
        return MessageType.text;
      case 'system':
        return MessageType.system;
      case 'negotiation_proposal':
        return MessageType.negotiationProposal;
      case 'shipping_quote':
        return MessageType.shippingQuote;
      default:
        return MessageType.text; // Default fallback for unknown types
    }
  }
}

// SupportCategory, SupportPriority, SupportStatus — re-exported from
// package:hishumi/domains/system/support/domain/entities/support_ticket.dart
// (see top-level export directive).  Do NOT redefine them here.

/// Chat Entity - untuk komunikasi buyer-seller
///
/// **DOMAIN BOUNDARY:**
/// - Chat is a COMMUNICATION LAYER - not a transaction system
/// - Chat carries object references via Message.attachment (per-message)
/// - Chat does NOT own commerce state - it only displays it
/// - Commerce actions (nego, quote, checkout) trigger domain operations
/// - Commerce results flow back through attachments in messages
///
/// **ROOM CONTEXT:**
/// - Room-level context (context_json / context_set_by) was removed from
///   the backend. Object references are now per-message via attachment.
/// - `linkedOrderId` connects chat to an order after checkout
/// - Chat type (private/support) defines mention behavior
class Chat extends Equatable {
  final String id;
  final ChatType type;

  /// Raw backend room type. Authority for direct-room business rules; never
  /// infer direct-ness from [type] (which also covers negotiation rooms).
  final ChatRoomType roomType;

  final List<String> participantIds;
  final Map<String, String> participantNames;
  final Map<String, String?> participantAvatars;

  /// E4.1 — Canonical governance lifecycle per participant, parallel to
  /// [participantNames] and [participantAvatars].
  ///
  /// Carries the coarsened public lifecycle state for each participant
  /// identity (PublicCard.UserCard.Lifecycle on the chat-participant seam)
  /// from the chat-room wire envelope. Users not present in the map fail
  /// closed to [ContentLifecycle.unavailable] via [getParticipantLifecycle]
  /// — a missing entry is treated as missing wire, not as active.
  ///
  /// Independent of [isActive] / [status] (which describe the ROOM state,
  /// not a participant's identity state) and of [deletedBy] (which is the
  /// per-user soft-delete bit, not author governance).
  ///
  /// E4.2 backend activation (2026-05-13): `other_user.lifecycle` is now
  /// emitted on the room list via buildChatParticipantCardsWithLifecycle.
  /// E4.3 render gate: ChatCard reads this map via getOtherParticipantLifecycle.
  final Map<String, ContentLifecycle> participantLifecycles;

  /// Canonical public KYC per participant (`is_kyc_verified`). Missing entry
  /// means false; legacy flags are never consulted.
  final Map<String, bool> participantKycVerified;

  final Message? lastMessage;
  final DateTime createdAt;
  final DateTime? updatedAt;

  /// Viewer-scoped unread count for this room, as reported by the server
  /// (room-list item `unread_count` / `chat.room.updated` payload).
  ///
  /// Null means the payload did not carry an unread count (e.g. the
  /// direct-room response), so a merge must preserve the known value instead
  /// of clobbering it with zero. Use [roomUnreadCount] for display.
  final int? unreadCount;
  final bool isActive;
  final ChatStatus status;
  final List<String> deletedBy;

  // Support-specific fields
  final SupportCategory? supportCategory;
  final SupportPriority? supportPriority;
  final SupportStatus? supportStatus;
  final String? assignedToAdmin;
  final String? assignedAdminName;
  final DateTime? assignedAt;
  final DateTime? resolvedAt;
  final String? resolvedBy;
  final DateTime? firstResponseAt;
  final String? linkedOrderId;

  const Chat({
    required this.id,
    this.type = ChatType.private,
    this.roomType = ChatRoomType.unknown,
    required this.participantIds,
    required this.participantNames,
    required this.participantAvatars,
    this.lastMessage,
    required this.createdAt,
    this.updatedAt,
    this.unreadCount,
    this.isActive = true,
    this.status = ChatStatus.active,
    this.deletedBy = const [],
    this.supportCategory,
    this.supportPriority,
    this.supportStatus,
    this.assignedToAdmin,
    this.assignedAdminName,
    this.assignedAt,
    this.resolvedAt,
    this.resolvedBy,
    this.firstResponseAt,
    this.linkedOrderId,
    this.participantLifecycles = const {},
    this.participantKycVerified = const {},
  });

  bool get isMentionEnabled =>
      false; // No chat types support mentions (group/channel removed in V1)
  bool get isPrivateChat => type == ChatType.private;
  bool get isSupportChat => type == ChatType.support;

  /// True only for a persisted backend `direct` room. A negotiation/support
  /// room (or an unknown wire value) is never a direct-room authority.
  bool get isDirectRoom => roomType == ChatRoomType.direct;

  bool get isSupportAssigned => isSupportChat && assignedToAdmin != null;
  bool get isSupportResolved =>
      isSupportChat && supportStatus == SupportStatus.resolved;

  String getOtherParticipantId(String currentUserId) {
    return participantIds.firstWhere((id) => id != currentUserId);
  }

  /// E4.1 — Lookup helper for the per-participant governance lifecycle.
  ///
  /// FAIL CLOSED: returns [ContentLifecycle.unavailable] for any user id not
  /// present in the [participantLifecycles] map. A missing entry means the
  /// room-list wire did not carry lifecycle for that participant — treat it
  /// the same as missing wire elsewhere (3-state truth doctrine).
  ContentLifecycle getParticipantLifecycle(String userId) {
    return participantLifecycles[userId] ?? ContentLifecycle.unavailable;
  }

  /// E4.1 — Convenience over [getParticipantLifecycle] for the canonical
  /// "the other user in a direct chat" axis.
  ContentLifecycle getOtherParticipantLifecycle(String currentUserId) {
    return getParticipantLifecycle(getOtherParticipantId(currentUserId));
  }

  bool getParticipantKycVerified(String userId) =>
      participantKycVerified[userId] ?? false;

  bool getOtherParticipantKycVerified(String currentUserId) =>
      getParticipantKycVerified(getOtherParticipantId(currentUserId));

  /// Canonical unread badge value for this room (0 when the server has not
  /// reported a count yet).
  int get roomUnreadCount => unreadCount ?? 0;

  bool isDeletedBy(String userId) {
    return deletedBy.contains(userId);
  }

  @override
  List<Object?> get props => [
    id,
    type,
    roomType,
    participantIds,
    participantNames,
    participantAvatars,
    lastMessage,
    createdAt,
    updatedAt,
    unreadCount,
    isActive,
    status,
    deletedBy,
    supportCategory,
    supportPriority,
    supportStatus,
    assignedToAdmin,
    assignedAdminName,
    assignedAt,
    resolvedAt,
    resolvedBy,
    firstResponseAt,
    linkedOrderId,
    participantLifecycles,
    participantKycVerified,
  ];

  Chat copyWith({
    String? id,
    ChatType? type,
    ChatRoomType? roomType,
    List<String>? participantIds,
    Map<String, String>? participantNames,
    Map<String, String?>? participantAvatars,
    Message? lastMessage,
    DateTime? createdAt,
    DateTime? updatedAt,
    int? unreadCount,
    bool? isActive,
    ChatStatus? status,
    List<String>? deletedBy,
    SupportCategory? supportCategory,
    SupportPriority? supportPriority,
    SupportStatus? supportStatus,
    String? assignedToAdmin,
    String? assignedAdminName,
    DateTime? assignedAt,
    DateTime? resolvedAt,
    String? resolvedBy,
    DateTime? firstResponseAt,
    String? linkedOrderId,
    Map<String, ContentLifecycle>? participantLifecycles,
    Map<String, bool>? participantKycVerified,
  }) {
    return Chat(
      id: id ?? this.id,
      type: type ?? this.type,
      roomType: roomType ?? this.roomType,
      participantIds: participantIds ?? this.participantIds,
      participantNames: participantNames ?? this.participantNames,
      participantAvatars: participantAvatars ?? this.participantAvatars,
      lastMessage: lastMessage ?? this.lastMessage,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
      unreadCount: unreadCount ?? this.unreadCount,
      isActive: isActive ?? this.isActive,
      status: status ?? this.status,
      deletedBy: deletedBy ?? this.deletedBy,
      supportCategory: supportCategory ?? this.supportCategory,
      supportPriority: supportPriority ?? this.supportPriority,
      supportStatus: supportStatus ?? this.supportStatus,
      assignedToAdmin: assignedToAdmin ?? this.assignedToAdmin,
      assignedAdminName: assignedAdminName ?? this.assignedAdminName,
      assignedAt: assignedAt ?? this.assignedAt,
      resolvedAt: resolvedAt ?? this.resolvedAt,
      resolvedBy: resolvedBy ?? this.resolvedBy,
      firstResponseAt: firstResponseAt ?? this.firstResponseAt,
      linkedOrderId: linkedOrderId ?? this.linkedOrderId,
      participantLifecycles:
          participantLifecycles ?? this.participantLifecycles,
      participantKycVerified:
          participantKycVerified ?? this.participantKycVerified,
    );
  }
}

/// Message dalam chat
///
/// **REFERENCE TRUTH ALIGNMENT V1:**
/// Message memiliki EXPLICIT ATTACHMENT FIELDS (message-level):
/// - "pesan ini mengirim apa" - object yang dikirim dalam pesan ini
/// - Setiap pesan bisa membawa attachment berbeda
/// - Bersifat ephemeral per pesan
/// - BISA berbeda dari room context (Chat.context)
///
/// **RELATIONSHIP TO ROOM CONTEXT:**
/// - Chat.context = room-level, persistent topic untuk seluruh conversation
/// - Message attachment fields = message-level, specific object dalam pesan ini
/// - Message attachment TIDAK mengubah room context
///
/// **ATTACHMENT SIMPLIFICATION:**
/// Removed MessageAttachment wrapper abstraction - now using explicit fields for clarity.
/// Each attachment type has its own nullable field:
/// - objectReference: ShareReference (forSale, auction, content, profile)
/// - negotiationProposal: NegotiationProposalAttachment (live backend proposal payload)
/// - shippingQuote: ShippingQuoteAttachment (shipping offer data)
/// - location: LocationAttachment (location data)
///
/// Contoh:
/// - Room context = ForSale A (chat dimulai dari ForSale A)
/// - Message 1 = text "hai"
/// - Message 2 = objectReference Auction B (user kirim auction lain)
/// -> Room context TETAP ForSale A, Message 2 objectReference Auction B
/// One ordered media item carried by a message.
///
/// [url] is the original object the client uploaded (always exists).
/// [thumbnailUrl] is the PERSISTED display derivative (video poster) once the
/// backend readiness worker has proven it exists; for images it is the original.
/// It is null while the poster is still processing — the bubble then renders a
/// play tile, never a broken image.
class ChatMediaItem {
  final String url;
  final String type; // image | video
  final String? thumbnailUrl;

  const ChatMediaItem({
    required this.url,
    required this.type,
    this.thumbnailUrl,
  });

  bool get isVideo => type == 'video';
}

/// Upload state of ONE local file inside an optimistic send row.
///
/// Owned by the chat send lifecycle; never persisted and never part of the
/// wire contract.
enum LocalMediaState { waiting, uploading, uploaded, failed }

/// Local, not-yet-uploaded media carried ONLY by an optimistic row.
///
/// [path] is the device file the composer held at Send time. It is display
/// input for the in-flight bubble and never survives into a server message:
/// the canonical wire contract remains `media_asset_ids`.
class LocalMediaPreview extends Equatable {
  final String path;
  final bool isVideo;
  final LocalMediaState state;

  /// Upload progress of this file, 0..1. Only meaningful while [state] is
  /// [LocalMediaState.uploading].
  final double progress;

  const LocalMediaPreview({
    required this.path,
    required this.isVideo,
    this.state = LocalMediaState.waiting,
    this.progress = 0,
  });

  LocalMediaPreview copyWith({LocalMediaState? state, double? progress}) {
    return LocalMediaPreview(
      path: path,
      isVideo: isVideo,
      state: state ?? this.state,
      progress: progress ?? this.progress,
    );
  }

  @override
  List<Object?> get props => [path, isVideo, state, progress];
}

class Message extends Equatable {
  final String id;
  final String chatId;
  final String senderId;
  final String senderName;
  final String senderUsername;
  final String? senderAvatar;
  final String content;
  final bool isHidden;
  final MessageType type;
  final List<String> mediaUrls;
  final List<ChatMediaItem> media;

  /// True when the message carries at least one chat media asset.
  ///
  /// Mirrors the wire `has_media` signal. Previews use it when the wire carries
  /// no media type; the client never guesses a media type from a URL.
  final bool hasMedia;

  /// Local files of an IN-FLIGHT composer send, rendered by the bubble so the
  /// sender sees their own photo/video immediately instead of a placeholder.
  /// Empty on every server-confirmed row — the server message carries the
  /// uploaded media.
  final List<LocalMediaPreview> localMedia;

  /// MESSAGE EMBEDDED REFERENCE (message-level)
  /// Object yang dikirim dalam pesan ini
  /// This is DIFFERENT from Chat.context (room-level reference)
  /// Each message can have a different attachment
  ///
  /// **SIMPLIFIED:** Explicit attachment fields instead of wrapper abstraction

  /// Object Reference - ShareReference for forSale, auction, content, profile
  final ShareReference? objectReference;

  /// Negotiation Proposal - live backend proposal payload (initial / counter)
  final NegotiationProposalAttachment? negotiationProposal;

  /// Shipping Quote - shipping offer data
  final ShippingQuoteAttachment? shippingQuote;

  /// Location - location data
  final LocationAttachment? location;

  final DateTime createdAt;
  final MessageStatus status;
  final bool isEdited;
  final String? replyToId;
  final List<String> mentionedUserIds;
  final List<String> deletedBy;

  /// E4.1 — Canonical governance lifecycle for the message SENDER identity
  /// (PublicCard.UserCard.Lifecycle on the message-sender seam at
  /// backend/internal/interaction/chat/delivery/http/chat_handler.go
  /// messageToResponse).
  ///
  /// Independent of [status] (which is the message's own delivery state) and
  /// of [deletedBy] (which is the per-user soft-delete bit, not author
  /// governance). Defaults to [ContentLifecycle.active] for null / unknown /
  /// missing wire values so legacy backend payloads keep rendering today's
  /// behavior.
  ///
  /// Mobile preparation only — backend currently emits `null` for this
  /// field. The mobile ingestion seam is wired ahead of any backend
  /// activation per E4.1 doctrine. No widget reads this field yet.
  final ContentLifecycle senderLifecycle;

  /// B1/B2 — Seller trust lifecycle for the item referenced in this message's
  /// attachment. Defaults to [ContentLifecycle.active] when absent (legacy-safe).
  /// Used by the CTA gate and badge display on embedded commerce cards.
  final ContentLifecycle attachmentSellerTrustLifecycle;

  /// Server-resolved, viewer-aware projection of the resource this message
  /// references (LIVE or TOMBSTONE). Null when the message carries no resource
  /// occurrence. Chat only DISPLAYS this — the owning domain remains the
  /// authority for the resource.
  final ResourceProjection? resourceProjection;

  const Message({
    required this.id,
    required this.chatId,
    required this.senderId,
    required this.senderName,
    this.senderUsername = '',
    this.senderAvatar,
    required this.content,
    this.isHidden = false,
    this.type = MessageType.text,
    this.mediaUrls = const [],
    this.media = const [],
    this.hasMedia = false,
    this.localMedia = const [],
    this.objectReference,
    this.negotiationProposal,
    this.shippingQuote,
    this.location,
    required this.createdAt,
    this.status = MessageStatus.sent,
    this.isEdited = false,
    this.replyToId,
    this.mentionedUserIds = const [],
    this.deletedBy = const [],
    this.senderLifecycle = ContentLifecycle.active,
    this.attachmentSellerTrustLifecycle = ContentLifecycle.active,
    this.resourceProjection,
  });

  bool isFromUser(String userId) => senderId == userId;
  bool isDeletedBy(String userId) => deletedBy.contains(userId);

  /// Check if message has any attachment
  bool get hasAttachment =>
      objectReference != null ||
      negotiationProposal != null ||
      shippingQuote != null ||
      location != null;

  @override
  List<Object?> get props => [
    id,
    chatId,
    senderId,
    senderName,
    senderUsername,
    senderAvatar,
    content,
    isHidden,
    type,
    mediaUrls,
    media,
    hasMedia,
    localMedia,
    objectReference,
    negotiationProposal,
    shippingQuote,
    location,
    createdAt,
    status,
    isEdited,
    replyToId,
    mentionedUserIds,
    deletedBy,
    senderLifecycle,
    attachmentSellerTrustLifecycle,
    resourceProjection,
  ];

  Message copyWith({
    String? id,
    String? chatId,
    String? senderId,
    String? senderName,
    String? senderUsername,
    String? senderAvatar,
    String? content,
    bool? isHidden,
    MessageType? type,
    List<String>? mediaUrls,
    List<ChatMediaItem>? media,
    bool? hasMedia,
    List<LocalMediaPreview>? localMedia,
    ShareReference? objectReference,
    NegotiationProposalAttachment? negotiationProposal,
    ShippingQuoteAttachment? shippingQuote,
    LocationAttachment? location,
    DateTime? createdAt,
    MessageStatus? status,
    bool? isEdited,
    String? replyToId,
    List<String>? mentionedUserIds,
    List<String>? deletedBy,
    ContentLifecycle? senderLifecycle,
    ContentLifecycle? attachmentSellerTrustLifecycle,
    ResourceProjection? resourceProjection,
  }) {
    return Message(
      id: id ?? this.id,
      chatId: chatId ?? this.chatId,
      senderId: senderId ?? this.senderId,
      senderName: senderName ?? this.senderName,
      senderUsername: senderUsername ?? this.senderUsername,
      senderAvatar: senderAvatar ?? this.senderAvatar,
      content: content ?? this.content,
      isHidden: isHidden ?? this.isHidden,
      type: type ?? this.type,
      mediaUrls: mediaUrls ?? this.mediaUrls,
      media: media ?? this.media,
      hasMedia: hasMedia ?? this.hasMedia,
      localMedia: localMedia ?? this.localMedia,
      objectReference: objectReference ?? this.objectReference,
      negotiationProposal: negotiationProposal ?? this.negotiationProposal,
      shippingQuote: shippingQuote ?? this.shippingQuote,
      location: location ?? this.location,
      createdAt: createdAt ?? this.createdAt,
      status: status ?? this.status,
      isEdited: isEdited ?? this.isEdited,
      replyToId: replyToId ?? this.replyToId,
      mentionedUserIds: mentionedUserIds ?? this.mentionedUserIds,
      deletedBy: deletedBy ?? this.deletedBy,
      senderLifecycle: senderLifecycle ?? this.senderLifecycle,
      attachmentSellerTrustLifecycle:
          attachmentSellerTrustLifecycle ?? this.attachmentSellerTrustLifecycle,
      resourceProjection: resourceProjection ?? this.resourceProjection,
    );
  }

  /// Returns a tombstoned copy for hidden/deleted moderation states.
  ///
  /// Hidden messages must not retain content or attachment affordances in
  /// memory, even if the client had previously cached the visible version.
  Message tombstone({bool isHidden = true}) {
    return Message(
      id: id,
      chatId: chatId,
      senderId: senderId,
      senderName: senderName,
      senderUsername: senderUsername,
      senderAvatar: senderAvatar,
      content: '',
      isHidden: isHidden,
      type: type,
      mediaUrls: const [],
      hasMedia: false,
      localMedia: const [],
      createdAt: createdAt,
      status: status,
      isEdited: isEdited,
      replyToId: null,
      mentionedUserIds: const [],
      deletedBy: deletedBy,
      senderLifecycle: senderLifecycle,
      attachmentSellerTrustLifecycle: attachmentSellerTrustLifecycle,
    );
  }
}

/// Outcome of the ATOMIC first-message send to a direct conversation
/// addressed by user id (`POST /chat/direct/:user_id/messages`).
///
/// Carries the persisted message AND the conversation it created or joined,
/// so the client adopts the room id from the same unit of work that accepted
/// the message — a failed send yields no message and no conversation.
class DirectMessageSendResult extends Equatable {
  final Message message;
  final Chat chat;

  const DirectMessageSendResult({required this.message, required this.chat});

  @override
  List<Object?> get props => [message, chat];
}

/// Canonical acknowledgement returned by the chat read authority.
///
/// [lastReadAt] is issued by the SERVER. The client never supplies it and never
/// derives it from the device clock. [unreadCount] is the canonical post-read
/// count for that room (0 unless a newer message arrived during the read).
///
/// [lastReadMessageId] is the identity half of the boundary. Together with
/// [lastReadAt] it forms the SAME total order the thread uses
/// (`createdAt`, then `id`), so a receipt can never claim coverage of a newer
/// message that merely shares a timestamp. It is null only for the empty-room
/// server-time boundary; in that case a message at the same instant is treated
/// as NOT covered (conservative).
class ChatReadReceipt extends Equatable {
  final String roomId;
  final int unreadCount;
  final DateTime lastReadAt;
  final String? lastReadMessageId;

  const ChatReadReceipt({
    required this.roomId,
    required this.unreadCount,
    required this.lastReadAt,
    this.lastReadMessageId,
  });

  @override
  List<Object?> get props => [
    roomId,
    unreadCount,
    lastReadAt,
    lastReadMessageId,
  ];
}

/// Server-authoritative chat badge projection.
///
/// [totalUnread] and [unreadRoomCount] are computed by the backend from the
/// SAME room-visibility and read-boundary authority as the room list. The
/// client NEVER derives them by summing a page of rooms — a user with more
/// rooms than one page would otherwise see a wrong badge.
class ChatUnreadSummary extends Equatable {
  final int totalUnread;
  final int unreadRoomCount;

  const ChatUnreadSummary({this.totalUnread = 0, this.unreadRoomCount = 0});

  static const empty = ChatUnreadSummary();

  @override
  List<Object?> get props => [totalUnread, unreadRoomCount];
}

/// Canonical chat order/boundary comparison: `(at, id)`.
///
/// The id is a deterministic tie-break, never a clock. A null id is the
/// timestamp-only boundary and sorts BELOW every real message id, so a message
/// at the exact same instant is considered newer (unread) when no identity was
/// recorded.
int compareChatBoundary(DateTime atA, String? idA, DateTime atB, String? idB) {
  final byTime = atA.compareTo(atB);
  if (byTime != 0) return byTime;
  if (idA == idB) return 0;
  if (idA == null) return -1;
  if (idB == null) return 1;
  return idA.compareTo(idB);
}

/// True when the canonical read boundary covers `(messageAt, messageId)`.
bool chatBoundaryCovers(
  DateTime messageAt,
  String messageId,
  DateTime boundaryAt,
  String? boundaryMessageId,
) {
  return compareChatBoundary(
        messageAt,
        messageId,
        boundaryAt,
        boundaryMessageId,
      ) <=
      0;
}
