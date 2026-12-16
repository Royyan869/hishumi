// Dart
// FIRESTORE SUNSET (2025-02-20): Firestore removed - now uses Backend API
//
// B2: compatibility stubs removed. This class exposes ONLY the FCM token
// persistence methods (`saveUserToken` / `deleteUserToken`), which delegate
// to the canonical [NotificationApiDatasource]
// (POST/DELETE /notifications/fcm/token). All other notification
// operations go through [NotificationApiDatasource] directly.

import 'package:hishumi/core/api/platform/platform_io.dart'
    if (dart.library.html) 'package:hishumi/core/api/platform/platform_web.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/domains/system/notification/data/datasources/notification_api_datasource.dart';
import 'package:hishumi/domains/system/notification/data/models/api/notification_api_models.dart';

/// Notification Remote Datasource
///
/// B2: compatibility stubs removed. This class exposes ONLY FCM token
/// persistence (`saveUserToken` / `deleteUserToken`), which delegate to the
/// canonical [NotificationApiDatasource]. Everywhere else uses
/// [NotificationApiDatasource] directly.
class NotificationRemoteDatasource {
  final NotificationApiDatasource? _apiDatasource;
  final ILoggerService? _logger;

  NotificationRemoteDatasource({
    NotificationApiDatasource? apiDatasource,
    ILoggerService? logger,
  }) : _apiDatasource = apiDatasource,
       _logger = logger;

  // B2: Firestore-compat stubs (getNotifications stream, markAsRead(All),
  // markAsReadByEntity, getUnreadCount, getPreferences, updatePreferences,
  // deleteNotification) removed — zero callers; canonical paths use
  // NotificationApiDatasource directly.

  /// Register the device's FCM token with the backend so push
  /// notifications can be routed to this device. Delegates to the
  /// canonical `POST /notifications/fcm/token`.
  ///
  /// The current FCM token is reused as the stable `deviceId` — FCM
  /// guarantees the token is unique per app install, and using it here
  /// gives us a deterministic key to pass back to
  /// `removeFCMToken(deviceId)` on logout / token rotation without
  /// having to maintain a separate persistent device-id store.
  ///
  /// When [_apiDatasource] is null (legacy bootstrap) we log a warning
  /// and return — the call no longer pretends to have succeeded.
  /// Errors are rethrown so [FCMTokenManager] can apply its own
  /// retry/backoff policy.
  Future<void> saveUserToken({
    required String userId,
    required String token,
  }) async {
    final api = _apiDatasource;
    if (api == null) {
      _logger?.warning(
        'FCM saveUserToken: no NotificationApiDatasource wired — '
        'backend registration skipped (push will not arrive on this device)',
      );
      return;
    }
    try {
      final platform = _resolvePlatform();
      final result = await api.registerFCMToken(
        RegisterFCMTokenRequest(
          token: token,
          platform: platform,
          // FCM token reused as deviceId so the matching
          // removeFCMToken(deviceId) call has a precise target.
          deviceId: token,
        ),
      );
      _logger?.info(
        'FCM saveUserToken: backend registration OK '
        '(id=${result.id}, platform=$platform)',
      );
    } catch (e, stackTrace) {
      _logger?.error(
        'FCM saveUserToken: backend registration failed',
        extra: {'error': e.toString(), 'userId': userId},
        stackTrace: stackTrace,
      );
      rethrow;
    }
  }

  /// Deregister an FCM token from the backend so push notifications
  /// stop being routed to this device — critical on logout to avoid
  /// cross-account push leakage. Delegates to
  /// `DELETE /notifications/fcm/token?device_id=...`.
  ///
  /// When [_apiDatasource] is null (legacy bootstrap) we log a
  /// warning instead of silently returning. Errors are rethrown so
  /// [FCMTokenManager.deleteToken] can decide how to handle them
  /// (logout must always complete, so it currently logs-and-continues).
  Future<void> deleteUserToken({
    required String userId,
    required String token,
  }) async {
    final api = _apiDatasource;
    if (api == null) {
      _logger?.warning(
        'FCM deleteUserToken: no NotificationApiDatasource wired — '
        'backend deregistration skipped (orphan token may remain server-side)',
      );
      return;
    }
    try {
      // The FCM token was registered as the deviceId in saveUserToken,
      // so it is also the precise key to remove.
      await api.removeFCMToken(token);
      _logger?.info(
        'FCM deleteUserToken: backend deregistration OK (userId=$userId)',
      );
    } catch (e, stackTrace) {
      _logger?.error(
        'FCM deleteUserToken: backend deregistration failed',
        extra: {'error': e.toString(), 'userId': userId},
        stackTrace: stackTrace,
      );
      rethrow;
    }
  }

  String _resolvePlatform() {
    if (platformDetector.isIOS) return 'ios';
    if (platformDetector.isAndroid) return 'android';
    return 'web';
  }
}
