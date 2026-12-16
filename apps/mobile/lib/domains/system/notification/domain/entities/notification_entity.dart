import 'package:hishumi/core/interfaces/i_notification_trigger.dart';

/// Canonical actor kind of a notification row (B3).
///
/// Mirrors the backend `actor_kind` column — the single authority on who the
/// row's cause is visible as. UI must never re-derive this from the type,
/// the data map, or the presence of an actor object.
enum NotificationActorKind {
  user,
  system,
  anonymized,
  unknown;

  static NotificationActorKind fromString(String value) {
    switch (value) {
      case 'user':
        return NotificationActorKind.user;
      case 'system':
        return NotificationActorKind.system;
      case 'anonymized':
        return NotificationActorKind.anonymized;
      default:
        return NotificationActorKind.unknown;
    }
  }
}

/// Audience classification of a notification row (B3).
///
/// Mirrors the backend `audience` column. Personal consumers render only
/// `personal` rows with identity; any other audience suppresses user identity
/// (never leak internal Admin Work / Admin Alert context).
enum NotificationAudience {
  personal,
  adminWork,
  adminAlert,
  unknown;

  static NotificationAudience fromString(String value) {
    switch (value) {
      case 'personal':
        return NotificationAudience.personal;
      case 'admin_work':
        return NotificationAudience.adminWork;
      case 'admin_alert':
        return NotificationAudience.adminAlert;
      default:
        return NotificationAudience.unknown;
    }
  }
}

/// Visible human actor of a notification (B3).
///
/// Present only when the backend marks the row `user` AND hydrates the card.
/// A blank username is preserved (never synthesized): the presentation layer
/// renders the safe fallback instead.
class NotificationActor {
  final String id;
  final String username;
  final String? avatarUrl;

  const NotificationActor({
    required this.id,
    required this.username,
    this.avatarUrl,
  });
}

/// Notification Entity
///
/// Pure Dart business object representing a notification.
/// NO external dependencies (no Firebase, no Flutter).
///
/// Size: < 150 lines (per GUIDELINES)
class NotificationEntity {
  final String id;
  final String userId;
  final NotificationType type;
  final String title;
  final String body;
  final Map<String, dynamic>? data;
  final bool isRead;
  final DateTime createdAt;
  // B3: identity fields. `actor` is non-null only for rows the recipient is
  // authorized to see the person behind; system/anonymized rows leave it
  // null and describe the cause via `actorKind`/`actorDisplay`.
  final NotificationActor? actor;
  final NotificationActorKind actorKind;
  final String actorDisplay;
  final NotificationAudience audience;

  const NotificationEntity({
    required this.id,
    required this.userId,
    required this.type,
    required this.title,
    required this.body,
    this.data,
    required this.isRead,
    required this.createdAt,
    this.actor,
    this.actorKind = NotificationActorKind.unknown,
    this.actorDisplay = '',
    this.audience = NotificationAudience.personal,
  });

  /// Create copy with updated fields
  NotificationEntity copyWith({
    String? id,
    String? userId,
    NotificationType? type,
    String? title,
    String? body,
    Map<String, dynamic>? data,
    bool? isRead,
    DateTime? createdAt,
    NotificationActor? actor,
    NotificationActorKind? actorKind,
    String? actorDisplay,
    NotificationAudience? audience,
  }) {
    return NotificationEntity(
      id: id ?? this.id,
      userId: userId ?? this.userId,
      type: type ?? this.type,
      title: title ?? this.title,
      body: body ?? this.body,
      data: data ?? this.data,
      isRead: isRead ?? this.isRead,
      createdAt: createdAt ?? this.createdAt,
      actor: actor ?? this.actor,
      actorKind: actorKind ?? this.actorKind,
      actorDisplay: actorDisplay ?? this.actorDisplay,
      audience: audience ?? this.audience,
    );
  }

  /// Mark notification as read
  NotificationEntity markAsRead() {
    return copyWith(isRead: true);
  }

  /// Check if notification is recent (< 24 hours)
  bool get isRecent {
    final now = DateTime.now();
    final difference = now.difference(createdAt);
    return difference.inHours < 24;
  }

  /// Check if notification requires user action
  bool get requiresAction {
    // Moderation notifications that need attention
    if ((type == NotificationType.moderationPostRemoved ||
            type == NotificationType.moderationCommentRemoved ||
            type == NotificationType.moderationForSaleRemoved ||
            type == NotificationType.moderationAuctionRemoved ||
            type == NotificationType.moderationUserSuspended ||
            type == NotificationType.moderationWarningIssued) &&
        !isRead) {
      return true;
    }

    // Resolution case opened: the seller has the 24-hour response window.
    if (type == NotificationType.resolutionOpened) {
      final status = data?['status'] as String?;
      return status == 'awaiting_seller' && !isRead;
    }

    // Support tickets waiting for user response
    if (type == NotificationType.supportTicketCreated) {
      final status = data?['status'] as String?;
      return status == 'open' && !isRead;
    }
    if (type == NotificationType.supportTicketWaitingUser) {
      return !isRead;
    }

    return false;
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;

    return other is NotificationEntity &&
        other.id == id &&
        other.userId == userId &&
        other.type == type &&
        other.title == title &&
        other.body == body &&
        other.isRead == isRead &&
        other.createdAt == createdAt &&
        other.actorKind == actorKind &&
        other.actorDisplay == actorDisplay &&
        other.audience == audience;
  }

  @override
  int get hashCode {
    return id.hashCode ^
        userId.hashCode ^
        type.hashCode ^
        title.hashCode ^
        body.hashCode ^
        isRead.hashCode ^
        createdAt.hashCode ^
        actorKind.hashCode ^
        actorDisplay.hashCode ^
        audience.hashCode;
  }

  @override
  String toString() {
    return 'NotificationEntity(id: $id, userId: $userId, type: $type, title: $title, isRead: $isRead, createdAt: $createdAt, actorKind: $actorKind, audience: $audience)';
  }
}
