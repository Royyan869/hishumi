import 'package:hishumi/core/interfaces/i_notification_trigger.dart';

/// Notification Trigger Implementation
///
/// Implements INotificationTrigger untuk digunakan oleh modul lain.
///
/// **NOTIFICATION CREATION DISABLED:** Firestore writes disabled.
/// Notification creation moved to backend. This class is retained only as
/// the DI implementation behind the INotificationTrigger seam consumed by
/// existing providers. It performs no network or Firebase operations.
///
/// **IMPORTANT:** This file does NOT import Firebase SDK directly.

/// Notification trigger wiring: no creation methods remain (B2). The backend
/// owns notification creation; this implementation exists solely to satisfy
/// the INotificationTrigger seam.
class NotificationTriggerImpl implements INotificationTrigger {
  const NotificationTriggerImpl();
}
