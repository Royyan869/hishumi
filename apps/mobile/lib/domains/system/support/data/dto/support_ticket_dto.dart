library;

/// Data Transfer Objects (DTOs) for Support Module
/// Digunakan untuk serialization/deserialization dari API
/// Data layer - agnostic to data source
///
/// MIGRATED: Now uses Go Backend API (Firestore Timestamp handling removed)

import 'package:hishumi/domains/system/support/domain/domain.dart';

// ============================================
// TICKET DTO
// ============================================

/// Support Ticket DTO - untuk API serialization
class SupportTicketDto {
  final String id;
  final String type; // 'support'
  final List<String> participantIds;
  final Map<String, dynamic> participantNames;
  final Map<String, dynamic> participantAvatars;
  final String supportCategory;
  final String supportPriority;
  final String supportStatus;
  final String? subject;
  final String? description;
  final String? linkedOrderId;
  final String? assignedToAdmin;
  final String? assignedAdminName;
  final dynamic createdAt; // Timestamp or DateTime
  final dynamic updatedAt; // Timestamp or DateTime?
  final dynamic assignedAt; // Timestamp or DateTime?
  final dynamic resolvedAt; // Timestamp or DateTime?
  final String? resolvedBy;
  final dynamic firstResponseAt; // Timestamp or DateTime?
  final bool isActive;
  final String status; // 'active', 'blocked', 'deleted'

  // Last message preview
  final Map<String, dynamic>? lastMessage;

  const SupportTicketDto({
    required this.id,
    required this.type,
    required this.participantIds,
    required this.participantNames,
    required this.participantAvatars,
    required this.supportCategory,
    required this.supportPriority,
    required this.supportStatus,
    this.subject,
    this.description,
    this.linkedOrderId,
    this.assignedToAdmin,
    this.assignedAdminName,
    required this.createdAt,
    this.updatedAt,
    this.assignedAt,
    this.resolvedAt,
    this.resolvedBy,
    this.firstResponseAt,
    required this.isActive,
    required this.status,
    this.lastMessage,
  });

  /// Create from the canonical Support API response.
  ///
  /// The wire contract is the Go backend's snake_case response: id, user_id,
  /// username, category, priority, status, subject, description, chat_room_id,
  /// linked_order_id, assigned_admin_id, created_at, updated_at, assigned_at,
  /// resolved_at, closed_at, resolution_notes, close_reason. Category, priority
  /// and status carry canonical wire values only — no client-side translation.
  factory SupportTicketDto.fromMap(String id, Map<String, dynamic> data) {
    final userId = data['user_id'] as String? ?? '';
    final username = data['username'] as String? ?? '';

    return SupportTicketDto(
      id: id,
      type: 'support',
      participantIds: userId.isEmpty ? const <String>[] : <String>[userId],
      participantNames: userId.isEmpty
          ? const <String, dynamic>{}
          : <String, dynamic>{userId: username},
      participantAvatars: const <String, dynamic>{},
      supportCategory: data['category'] as String? ?? 'other',
      supportPriority: data['priority'] as String? ?? 'medium',
      supportStatus: data['status'] as String? ?? 'open',
      subject: data['subject'] as String?,
      description: data['description'] as String?,
      linkedOrderId: data['linked_order_id'] as String?,
      assignedToAdmin: data['assigned_admin_id'] as String?,
      assignedAdminName: null,
      createdAt: data['created_at'],
      updatedAt: data['updated_at'],
      assignedAt: data['assigned_at'],
      resolvedAt: data['resolved_at'],
      resolvedBy: null,
      firstResponseAt: null,
      isActive: true,
      status: 'active',
      lastMessage: null,
    );
  }

  /// Convert to Map (for API or Firestore)
  Map<String, dynamic> toMap() {
    return {
      'id': id,
      'type': type,
      'participantIds': participantIds,
      'participantNames': participantNames,
      'participantAvatars': participantAvatars,
      'supportCategory': supportCategory,
      'supportPriority': supportPriority,
      'supportStatus': supportStatus,
      if (linkedOrderId != null) 'linkedOrderId': linkedOrderId,
      if (assignedToAdmin != null) 'assignedToAdmin': assignedToAdmin,
      if (assignedAdminName != null) 'assignedAdminName': assignedAdminName,
      'createdAt': createdAt,
      if (updatedAt != null) 'updatedAt': updatedAt,
      if (assignedAt != null) 'assignedAt': assignedAt,
      if (resolvedAt != null) 'resolvedAt': resolvedAt,
      if (resolvedBy != null) 'resolvedBy': resolvedBy,
      if (firstResponseAt != null) 'firstResponseAt': firstResponseAt,
      'isActive': isActive,
      'status': status,
      if (lastMessage != null) 'lastMessage': lastMessage,
    };
  }

  /// Convert to Entity
  SupportTicket toEntity() {
    // Extract user info (not support pool)
    final userId = participantIds.firstWhere(
      (id) => id.trim().isNotEmpty,
      orElse: () => '',
    );
    final userName = (participantNames[userId] ?? 'Unknown User') as String;
    final userAvatar = participantAvatars[userId] as String?;

    // Extract last message info
    String? lastMessagePost;
    DateTime? lastMessageDateTime;
    if (lastMessage != null) {
      final message = lastMessage!;
      lastMessagePost = message['content'] as String?;
      final createdAt = message['createdAt'];
      if (createdAt is DateTime) {
        lastMessageDateTime = createdAt;
      } else if (createdAt is String) {
        lastMessageDateTime = DateTime.tryParse(createdAt);
      }
    }

    return SupportTicket(
      id: id,
      userId: userId,
      userName: userName,
      userAvatar: userAvatar,
      category:
          SupportCategory.fromWire(supportCategory) ?? SupportCategory.other,
      priority: SupportPriority.values.firstWhere(
        (e) => e.name == supportPriority,
        orElse: () => SupportPriority.medium,
      ),
      status: SupportStatus.fromWire(supportStatus) ?? SupportStatus.open,
      subject: subject,
      description: description,
      linkedOrderId: linkedOrderId,
      assignedToAdmin: assignedToAdmin,
      assignedAdminName: assignedAdminName,
      createdAt: _toDateTime(createdAt) ?? DateTime.now(),
      updatedAt: _toDateTime(updatedAt),
      assignedAt: _toDateTime(assignedAt),
      resolvedAt: _toDateTime(resolvedAt),
      resolvedBy: resolvedBy,
      firstResponseAt: _toDateTime(firstResponseAt),
      lastMessage: lastMessagePost,
      lastMessageAt: lastMessageDateTime,
      isActive: isActive,
    );
  }

  /// Helper: convert ISO String/DateTime to DateTime
  DateTime? _toDateTime(dynamic value) {
    if (value == null) return null;
    if (value is DateTime) return value;
    if (value is String) return DateTime.tryParse(value);
    return null;
  }
}

// ============================================
// MESSAGE DTO
// ============================================

/// Message DTO untuk Firestore
class MessageDto {
  final String id;
  final String chatId;
  final String senderId;
  final String senderName;
  final String? senderAvatar;
  final String content;
  final String type;
  final List<String> mediaUrls;
  final dynamic createdAt; // Timestamp or DateTime
  final String status;
  final bool isEdited;
  final List<String> mentionedUserIds;

  const MessageDto({
    required this.id,
    required this.chatId,
    required this.senderId,
    required this.senderName,
    this.senderAvatar,
    required this.content,
    required this.type,
    required this.mediaUrls,
    required this.createdAt,
    required this.status,
    this.isEdited = false,
    this.mentionedUserIds = const [],
  });

  /// Create from Map
  factory MessageDto.fromMap(Map<String, dynamic> data) {
    return MessageDto(
      id: data['id'] as String? ?? '',
      chatId: data['chatId'] as String? ?? '',
      senderId: data['senderId'] as String? ?? '',
      senderName: data['senderName'] as String? ?? '',
      senderAvatar: data['senderAvatar'] as String?,
      content: data['content'] as String? ?? '',
      type: data['type'] as String? ?? 'text',
      mediaUrls: List<String>.from(data['mediaUrls'] ?? []),
      createdAt: data['createdAt'],
      status: data['status'] as String? ?? 'sent',
      isEdited: data['isEdited'] as bool? ?? false,
      mentionedUserIds: List<String>.from(data['mentionedUserIds'] ?? []),
    );
  }

  /// Convert to Map (for API or Firestore)
  Map<String, dynamic> toMap() {
    return {
      'id': id,
      'chatId': chatId,
      'senderId': senderId,
      'senderName': senderName,
      if (senderAvatar != null) 'senderAvatar': senderAvatar,
      'content': content,
      'type': type,
      'mediaUrls': mediaUrls,
      'createdAt': createdAt,
      'status': status,
      'isEdited': isEdited,
      'mentionedUserIds': mentionedUserIds,
    };
  }
}

// ============================================
// EVENT DTO
// ============================================

/// Support Event DTO - for API serialization
class SupportEventDto {
  final String id;
  final String ticketId;
  final String eventType;
  final String? actorId;
  final String? oldStatus;
  final String? newStatus;
  final String? notes;
  final Map<String, dynamic>? metadata;
  final DateTime createdAt;

  const SupportEventDto({
    required this.id,
    required this.ticketId,
    required this.eventType,
    this.actorId,
    this.oldStatus,
    this.newStatus,
    this.notes,
    this.metadata,
    required this.createdAt,
  });

  /// Create from Map (API response)
  factory SupportEventDto.fromMap(Map<String, dynamic> data) {
    return SupportEventDto(
      id: data['id'] as String? ?? '',
      ticketId: data['ticket_id'] as String? ?? '',
      eventType: data['event_type'] as String? ?? 'unknown',
      actorId: data['actor_id'] as String?,
      oldStatus: data['old_status'] as String?,
      newStatus: data['new_status'] as String?,
      notes: data['notes'] as String?,
      metadata: data['metadata'] as Map<String, dynamic>?,
      createdAt: data['created_at'] != null
          ? DateTime.parse(data['created_at'] as String)
          : DateTime.now(),
    );
  }

  /// Convert to Entity
  SupportEvent toEntity({String? actorName}) {
    return SupportEvent(
      id: id,
      ticketId: ticketId,
      eventType: SupportEvent.parseEventType(eventType),
      actorId: actorId,
      actorName: actorName,
      oldStatus: oldStatus,
      newStatus: newStatus,
      notes: notes,
      metadata: metadata,
      createdAt: createdAt,
    );
  }
}
