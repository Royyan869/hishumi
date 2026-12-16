// Notification Repository API Implementation
// Implements INotificationRepository using HTTP API

// External
import 'package:dio/dio.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;

// Internal
import 'package:hishumi/domains/system/notification/data/datasources/notification_api_datasource.dart';
import 'package:hishumi/domains/system/notification/data/mappers/notification_api_mapper.dart';
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/domain/repositories/i_notification_repository.dart';

class NotificationRepositoryApi implements INotificationRepository {
  final NotificationApiDatasource _datasource;
  final ApiClient _apiClient;

  NotificationRepositoryApi(this._datasource, this._apiClient);

  // ============================================================================
  // Notification Operations
  // ============================================================================

  @override
  Future<Result<List<NotificationEntity>>> getNotifications({
    required String userId,
    int limit = 20,
  }) async {
    // ONE-SHOT canonical read (Phase 5). The old inline 10s `while (true)`
    // polling loop is gone: periodic refresh is owned by the ONE
    // reconciliation cadence in NotificationInitializer, which re-runs this
    // read by invalidating the canonical providers.
    try {
      final response = await _datasource.listNotifications(
        perPage: limit,
        unreadOnly: false,
      );
      final entities = NotificationApiMapper.toEntityList(
        response.notifications,
      );
      return Result.success(entities);
    } on DioException catch (e) {
      final exception = _apiClient.extractException(e);
      return Result.error(exception.message);
    } catch (e) {
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<int>> markAsRead({required String notificationId}) async {
    try {
      final unreadCount = await _datasource.markNotificationsAsRead([
        notificationId,
      ]);
      return Result.success(unreadCount);
    } on DioException catch (e) {
      final exception = _apiClient.extractException(e);
      return Result.error(exception.message);
    } catch (e) {
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<int>> markAllAsRead({required String userId}) async {
    try {
      final unreadCount = await _datasource.markAllNotificationsAsRead();
      return Result.success(unreadCount);
    } on DioException catch (e) {
      final exception = _apiClient.extractException(e);
      return Result.error(exception.message);
    } catch (e) {
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<int>> markAsReadByEntity({
    required String userId,
    required String entityType,
    required String entityId,
  }) async {
    try {
      final unreadCount = await _datasource.markAsReadByEntity(
        entityType: entityType,
        entityId: entityId,
      );
      return Result.success(unreadCount);
    } on DioException catch (e) {
      final exception = _apiClient.extractException(e);
      return Result.error(exception.message);
    } catch (e) {
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<int>> getUnreadCount({required String userId}) async {
    // ONE-SHOT canonical read (Phase 5) — see getNotifications above.
    try {
      final unread = await _datasource.getUnreadCount();
      return Result.success(unread.count);
    } on DioException catch (e) {
      final exception = _apiClient.extractException(e);
      return Result.error(exception.message);
    } catch (e) {
      return Result.error(ApiFailure.unknown.name);
    }
  }

  // ============================================================================
  // Deletion Operations
  // ============================================================================

  @override
  Future<Result<int>> deleteNotification({
    required String notificationId,
  }) async {
    try {
      final unreadCount = await _datasource.deleteNotification(notificationId);
      return Result.success(unreadCount);
    } on DioException catch (e) {
      final exception = _apiClient.extractException(e);
      return Result.error(exception.message);
    } catch (e) {
      return Result.error(ApiFailure.unknown.name);
    }
  }
}
