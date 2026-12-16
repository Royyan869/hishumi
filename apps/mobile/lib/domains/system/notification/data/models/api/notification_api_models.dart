// Notification API Models
// DTOs matching Go backend communication domain

import 'package:json_annotation/json_annotation.dart';

part 'notification_api_models.g.dart';

// ============================================================================
// Core Notification DTOs
// ============================================================================

/// Actor identity carried by the canonical notification response.
///
/// B3: this is the ONLY actor-identity source for the notification inbox.
/// The backend emits it solely for visible human actors; system and
/// anonymized rows carry no `actor` object (their kind/display ride on
/// `actor_kind`/`actor_display`). A blank username is preserved as-is —
/// callers must render the safe fallback, never invent a name.
class NotificationActorResponse {
  final String id;
  final String username;
  final String? avatarUrl;

  const NotificationActorResponse({
    required this.id,
    required this.username,
    this.avatarUrl,
  });

  factory NotificationActorResponse.fromJson(Map<String, dynamic> json) {
    final rawAvatar =
        json['avatar_url'] as String? ?? json['avatarUrl'] as String?;
    return NotificationActorResponse(
      id: json['id'] as String? ?? '',
      username: json['username'] as String? ?? '',
      avatarUrl: (rawAvatar != null && rawAvatar.trim().isNotEmpty)
          ? rawAvatar
          : null,
    );
  }
}

/// Notification response from API
@JsonSerializable(createFactory: false)
class NotificationResponse {
  final String id;
  final String userId;
  final String type; // NotificationType enum as string
  final String title;
  final String body;
  final Map<String, dynamic>? data; // Navigation data
  final bool isRead;
  final DateTime createdAt;
  // B3: canonical identity fields. `actor` is present only for visible human
  // actors. `actorKind` is always present ("user", "system", "anonymized").
  // `actorDisplay` carries the role label for anonymized actors ("Penjual",
  // "Admin", ...) and is empty otherwise. `audience` classifies the row
  // ("personal", "admin_work", "admin_alert"); clients must not re-derive it.
  final NotificationActorResponse? actor;
  final String actorKind;
  final String actorDisplay;
  final String audience;

  const NotificationResponse({
    required this.id,
    required this.userId,
    required this.type,
    required this.title,
    required this.body,
    this.data,
    required this.isRead,
    required this.createdAt,
    this.actor,
    this.actorKind = '',
    this.actorDisplay = '',
    this.audience = 'personal',
  });

  factory NotificationResponse.fromJson(Map<String, dynamic> json) {
    final rawActor = json['actor'];
    return NotificationResponse(
      id: json['id'] as String? ?? '',
      userId: json['user_id'] as String? ?? json['userId'] as String? ?? '',
      type: json['type'] as String? ?? '',
      title: json['title'] as String? ?? '',
      body: json['body'] as String? ?? '',
      data: json['data'] as Map<String, dynamic>?,
      isRead: json['is_read'] as bool? ?? json['isRead'] as bool? ?? false,
      createdAt:
          DateTime.tryParse(
            json['created_at'] as String? ?? json['createdAt'] as String? ?? '',
          ) ??
          DateTime.now(),
      actor: rawActor is Map<String, dynamic>
          ? NotificationActorResponse.fromJson(rawActor)
          : null,
      actorKind:
          json['actor_kind'] as String? ?? json['actorKind'] as String? ?? '',
      actorDisplay:
          json['actor_display'] as String? ??
          json['actorDisplay'] as String? ??
          '',
      audience: json['audience'] as String? ?? 'personal',
    );
  }
  Map<String, dynamic> toJson() => _$NotificationResponseToJson(this);
}

/// List notifications response with pagination
@JsonSerializable(createFactory: false)
class ListNotificationsResponse {
  final List<NotificationResponse> notifications;
  final int totalCount;
  final int unreadCount;
  final int page;
  final int perPage;

  const ListNotificationsResponse({
    required this.notifications,
    required this.totalCount,
    required this.unreadCount,
    required this.page,
    required this.perPage,
  });

  factory ListNotificationsResponse.fromJson(Map<String, dynamic> json) {
    final list = (json['notifications'] as List<dynamic>? ?? const [])
        .whereType<Map<String, dynamic>>()
        .map(NotificationResponse.fromJson)
        .toList();
    return ListNotificationsResponse(
      notifications: list,
      totalCount:
          json['total_count'] as int? ??
          json['totalCount'] as int? ??
          list.length,
      unreadCount:
          json['unread_count'] as int? ?? json['unreadCount'] as int? ?? 0,
      page:
          json['page'] as int? ??
          (((json['offset'] as int? ?? 0) ~/ (json['limit'] as int? ?? 20)) +
              1),
      perPage:
          json['per_page'] as int? ??
          json['perPage'] as int? ??
          json['limit'] as int? ??
          20,
    );
  }
  Map<String, dynamic> toJson() => _$ListNotificationsResponseToJson(this);
}

/// Mark notifications as read by entity request
/// Used for cross-domain sync (e.g., chat read → chat notifications read)
class MarkAsReadByEntityRequest {
  final String entityType; // e.g., "chat"
  final String entityId; // UUID of the entity

  const MarkAsReadByEntityRequest({
    required this.entityType,
    required this.entityId,
  });

  factory MarkAsReadByEntityRequest.fromJson(Map<String, dynamic> json) =>
      MarkAsReadByEntityRequest(
        entityType: json['entity_type'] as String? ?? '',
        entityId: json['entity_id'] as String? ?? '',
      );
  Map<String, dynamic> toJson() => {
    'entity_type': entityType,
    'entity_id': entityId,
  };
}

/// Unread count response from canonical backend endpoint.
class UnreadCountResponse {
  final int count;

  const UnreadCountResponse({required this.count});

  factory UnreadCountResponse.fromJson(Map<String, dynamic> json) {
    return UnreadCountResponse(count: json['count'] as int? ?? 0);
  }
}

/// Canonical post-mutation unread count carried by the mutation responses of
/// POST /notifications/:id/read, POST /notifications/read-all,
/// POST /notifications/read-by-entity and DELETE /notifications/:id
/// (`data.unread_count`). This is the same authority as
/// GET /notifications/unread-count, measured AFTER the mutation.
class MutationUnreadCountResponse {
  final int unreadCount;

  const MutationUnreadCountResponse({required this.unreadCount});

  factory MutationUnreadCountResponse.fromJson(Map<String, dynamic> json) {
    return MutationUnreadCountResponse(
      unreadCount:
          json['unread_count'] as int? ?? json['unreadCount'] as int? ?? 0,
    );
  }
}

// ============================================================================
// FCM Token DTOs
// ============================================================================

/// Register FCM token request
class RegisterFCMTokenRequest {
  final String token;
  final String platform; // "android" | "ios" | "web"
  final String? deviceId;
  final String? deviceName;
  final String? appVersion;

  const RegisterFCMTokenRequest({
    required this.token,
    required this.platform,
    this.deviceId,
    this.deviceName,
    this.appVersion,
  });

  factory RegisterFCMTokenRequest.fromJson(
    Map<String, dynamic> json,
  ) => RegisterFCMTokenRequest(
    token: json['token'] as String? ?? '',
    platform: json['platform'] as String? ?? '',
    deviceId: json['device_id'] as String? ?? json['deviceId'] as String?,
    deviceName: json['device_name'] as String? ?? json['deviceName'] as String?,
    appVersion: json['app_version'] as String? ?? json['appVersion'] as String?,
  );
  Map<String, dynamic> toJson() => {
    'token': token,
    'platform': platform,
    if (deviceId != null) 'device_id': deviceId,
    if (deviceName != null) 'device_name': deviceName,
    if (appVersion != null) 'app_version': appVersion,
  };
}

/// FCM token response
@JsonSerializable(createFactory: false)
class FCMTokenResponse {
  final String id;
  final String userId;
  final String token;
  final String platform;
  final String? deviceId;
  final String? deviceName;
  final String? appVersion;
  final bool isActive;
  final DateTime? lastUsedAt;
  final DateTime createdAt;
  final DateTime updatedAt;

  const FCMTokenResponse({
    required this.id,
    required this.userId,
    required this.token,
    required this.platform,
    this.deviceId,
    this.deviceName,
    this.appVersion,
    required this.isActive,
    this.lastUsedAt,
    required this.createdAt,
    required this.updatedAt,
  });

  factory FCMTokenResponse.fromJson(
    Map<String, dynamic> json,
  ) => FCMTokenResponse(
    // Canonical backend currently returns minimal {success, token_id}.
    id: json['token_id'] as String? ?? json['id'] as String? ?? '',
    userId: json['user_id'] as String? ?? json['userId'] as String? ?? '',
    token: json['token'] as String? ?? '',
    platform: json['platform'] as String? ?? '',
    deviceId: json['device_id'] as String? ?? json['deviceId'] as String?,
    deviceName: json['device_name'] as String? ?? json['deviceName'] as String?,
    appVersion: json['app_version'] as String? ?? json['appVersion'] as String?,
    isActive: json['is_active'] as bool? ?? json['isActive'] as bool? ?? true,
    lastUsedAt:
        (json['last_used_at'] as String? ?? json['lastUsedAt'] as String?) !=
            null
        ? DateTime.tryParse(
            (json['last_used_at'] as String? ?? json['lastUsedAt'] as String?)!,
          )
        : null,
    createdAt:
        DateTime.tryParse(
          json['created_at'] as String? ?? json['createdAt'] as String? ?? '',
        ) ??
        DateTime.now(),
    updatedAt:
        DateTime.tryParse(
          json['updated_at'] as String? ?? json['updatedAt'] as String? ?? '',
        ) ??
        DateTime.now(),
  );
  Map<String, dynamic> toJson() => _$FCMTokenResponseToJson(this);
}