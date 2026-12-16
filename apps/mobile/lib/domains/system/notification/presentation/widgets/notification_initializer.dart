/// Notification Initializer Widget
///
/// App-root seam for the notification domain's FCM lifecycle only.
///
/// Realtime synchronization does NOT live here. The app-root
/// [RealtimeCoordinator] owns the single raw WebSocket subscription and routes
/// `notification.created` / `notification.updated` through the canonical
/// reconciliation function. There is no periodic notification timer: realtime
/// events, reconnect/resume recovery, and mutation closures are the complete
/// set of convergence triggers.
///
/// Placement: mounted once in the app builder chain (app.dart).
library;

// Dart
import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/system/notification/data/notification_providers.dart';

// Flutter
import 'package:flutter/material.dart';

class NotificationInitializer extends ConsumerStatefulWidget {
  final Widget child;

  const NotificationInitializer({super.key, required this.child});

  @override
  ConsumerState<NotificationInitializer> createState() =>
      _NotificationInitializerState();
}

class _NotificationInitializerState
    extends ConsumerState<NotificationInitializer> {
  bool _initialized = false;
  String? _currentUserId;

  /// Cleanup FCM on logout.
  ///
  /// Removes FCM token from Firestore to prevent notifications from being sent
  /// to the wrong user after an account switch.
  Future<void> _cleanupFcm() async {
    if (_currentUserId == null) {
      _initialized = false;
      return;
    }

    try {
      final fcmService = ref.read(fcmServiceProvider);
      await fcmService.cleanup(userId: _currentUserId!);

      final logger = ref.read(loggerServiceProvider);
      await logger.info(
        'FCM cleanup completed on logout',
        extra: {'userId': _currentUserId},
      );
    } catch (e) {
      final logger = ref.read(loggerServiceProvider);
      await logger.error(
        'Failed to cleanup FCM on logout',
        extra: {'error': e.toString(), 'userId': _currentUserId},
      );
    } finally {
      _initialized = false;
      _currentUserId = null;
    }
  }

  Future<void> _initializeFcm(String userId) async {
    if (_initialized) return;

    try {
      final fcmService = ref.read(fcmServiceProvider);
      await fcmService.initialize(userId: userId);

      _initialized = true;

      final logger = ref.read(loggerServiceProvider);
      await logger.info('FCM initialized for user', extra: {'userId': userId});
    } catch (e) {
      final logger = ref.read(loggerServiceProvider);
      await logger.error(
        'Failed to initialize FCM',
        extra: {'error': e.toString(), 'userId': userId},
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    // One listener handles both app startup and login/logout events.
    ref.listen<AuthState>(authControllerProvider, (previous, next) {
      if (next is AuthStateAuthenticated && !_initialized) {
        _currentUserId = next.user.id;
        _initializeFcm(next.user.id);
      } else if (next is! AuthStateAuthenticated && _initialized) {
        _cleanupFcm();
      }
    });

    // Initial sync: ref.listen above only fires on CHANGES, so an app start
    // that is already authenticated must initialize FCM here. Failure is
    // swallowed — host/test environments without auth wiring still boot.
    try {
      final state = ref.read(authControllerProvider);
      if (state is AuthStateAuthenticated && !_initialized) {
        _currentUserId = state.user.id;
        unawaited(_initializeFcm(state.user.id));
      }
    } catch (_) {}

    return widget.child;
  }
}
