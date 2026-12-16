/// Notification Repository Interface
///
/// Defines contract untuk data operations pada notifications.
/// Implementation ada di data layer (notification_repository_impl.dart).
///
/// Size: < 100 lines (per GUIDELINES)
library;

// Dart
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';

abstract class INotificationRepository {
  /// Get notifications untuk user — ONE-SHOT canonical read.
  ///
  /// Returns a single canonical page from the backend (GET /notifications).
  /// Periodic refresh is NOT this contract's concern: the ONE notification
  /// reconciliation cadence (NotificationInitializer) invalidates the
  /// canonical providers, which re-runs this read.
  Future<Result<List<NotificationEntity>>> getNotifications({
    required String userId,
    int limit = 20,
  });

  /// Mark single notification as read.
  ///
  /// Returns `Result<int>` carrying the canonical post-mutation
  /// `unread_count` from the backend mutation response.
  Future<Result<int>> markAsRead({required String notificationId});

  /// Mark notifications as read by entity type and entity ID
  ///
  /// Used for chat-notification sync: when user reads chat messages,
  /// mark corresponding chat notifications as read.
  ///
  /// Returns `Result<int>` carrying the canonical post-mutation
  /// `unread_count` from the backend mutation response — the same authority
  /// as every other mutation. No optimistic local arithmetic.
  Future<Result<int>> markAsReadByEntity({
    required String userId,
    required String entityType,
    required String entityId,
  });

  /// Mark all notifications as read untuk user.
  ///
  /// Returns `Result<int>` carrying the canonical post-mutation
  /// `unread_count` from the backend mutation response (normally 0).
  Future<Result<int>> markAllAsRead({required String userId});

  /// Get unread notification count — ONE-SHOT canonical read.
  ///
  /// Returns a single canonical count from the backend
  /// (GET /notifications/unread-count). Periodic refresh is owned by the ONE
  /// notification reconciliation cadence, never by this contract.
  Future<Result<int>> getUnreadCount({required String userId});

  /// Delete single notification.
  ///
  /// Returns `Result<int>` carrying the canonical post-mutation
  /// `unread_count` from the backend mutation response.
  Future<Result<int>> deleteNotification({required String notificationId});
}
