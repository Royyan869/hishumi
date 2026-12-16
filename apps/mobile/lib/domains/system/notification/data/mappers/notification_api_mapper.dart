// Notification API Mapper
// Converts between API models and Domain entities

// External
import 'package:hishumi/core/interfaces/i_notification_trigger.dart';

// Internal
import 'package:hishumi/domains/system/notification/data/models/api/notification_api_models.dart';
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';

class NotificationApiMapper {
  // ============================================================================
  // Notification Response → Domain Entity
  // ============================================================================

  /// Map NotificationResponse to NotificationEntity
  ///
  /// B3 identity gate: the hydrated `actor` card is preserved ONLY when the
  /// row's canonical kind is `user`. System and anonymized rows never expose
  /// an actor object to the domain — even if one were present — so a
  /// sensitive activity can never leak another party's identity through this
  /// chain. Audience is carried verbatim; non-personal audiences suppress
  /// user identity downstream in the presentation policy.
  static NotificationEntity toEntity(NotificationResponse response) {
    final kind = NotificationActorKind.fromString(response.actorKind);
    final rawActor = response.actor;
    final NotificationActor? actor =
        (kind == NotificationActorKind.user &&
                rawActor != null &&
                rawActor.id.isNotEmpty)
            ? NotificationActor(
                id: rawActor.id,
                username: rawActor.username,
                avatarUrl: rawActor.avatarUrl,
              )
            : null;
    return NotificationEntity(
      id: response.id,
      userId: response.userId,
      type: _mapNotificationType(response.type),
      title: response.title,
      body: response.body,
      data: response.data ?? {},
      isRead: response.isRead,
      createdAt: response.createdAt,
      actor: actor,
      actorKind: kind,
      actorDisplay: response.actorDisplay,
      audience: NotificationAudience.fromString(response.audience),
    );
  }

  /// Map list of NotificationResponse to list of NotificationEntity
  static List<NotificationEntity> toEntityList(
    List<NotificationResponse> responses,
  ) {
    return responses.map((r) => toEntity(r)).toList();
  }

  // ============================================================================
  // NotificationType Enum Mapping
  // ============================================================================

  /// Map backend notification type string to NotificationType enum.
  ///
  /// Matches on .value (the backend wire string), falling back to
  /// announcement for unknown types so new backend types don't crash the app.
  static NotificationType _mapNotificationType(String type) {
    return NotificationType.fromString(type);
  }

  static String notificationTypeToString(NotificationType type) {
    return type.value;
  }
}
