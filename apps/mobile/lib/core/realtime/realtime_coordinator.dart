/// HiShumi mobile realtime synchronization authority.
///
/// ONE app-root owner of raw WebSocket message consumption:
///
///   AuthController → WebSocketService → RealtimeCoordinator
///                                            │
///                      ┌─────────────────────┼─────────────────────┐
///                  Notification            Chat                  Order
///
/// The coordinator owns:
///   - the single production subscription to [WebSocketService.messages];
///   - the single production subscription to [WebSocketService.connectionState];
///   - envelope validation and bounded event-ID deduplication;
///   - dispatch to domain-specific synchronization handlers;
///   - the canonical reconnect / app-resume recovery signal;
///   - account/session lifecycle cleanup.
///
/// It does NOT own business data. Every handler re-reads canonical REST state
/// through the existing domain providers. WebSocket frames are invalidation
/// signals, never business truth.
library;

import 'dart:async';
import 'dart:collection';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/providers/core_providers.dart'
    show localStorageServiceProvider, webSocketServiceProvider;
import 'package:hishumi/core/src/providers/presence_provider.dart';
import 'package:hishumi/core/websocket/websocket_message.dart';
import 'package:hishumi/core/websocket/websocket_service.dart' as ws;
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart'
    show applyChatRealtimeEvent, reconcileChatState;
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_realtime_providers.dart'
    show reconcileAuctionRecovery, reconcileAuctionState;
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_providers.dart'
    show reconcileOrderState;
import 'package:hishumi/domains/social/follow/presentation/providers/follow_status_provider.dart'
    show reconcileFollowState;
import 'package:hishumi/domains/social/post/presentation/providers/post_engagement_realtime.dart'
    show reconcilePostEngagement;
import 'package:hishumi/domains/system/notification/presentation/providers/notification_list_provider.dart'
    show reconcileNotificationState;
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';

/// Why the canonical recovery signal fired.
enum RealtimeRecoveryReason { reconnect, appResume, accountSwitch }

/// Event names that currently have a proven backend producer and mobile
/// consumer. Unknown event names are ignored without touching domain state.
abstract final class RealtimeEventType {
  static const notificationCreated = 'notification.created';
  static const notificationUpdated = 'notification.updated';
  static const chatRoomCreated = 'chat.room.created';
  static const chatRoomUpdated = 'chat.room.updated';
  // ONE outbound order contract. Every backend lifecycle transition
  // (created/paid/shipped/completed/cancelled/cancelled_timeout/expired/
  // refunded/partially_refunded/confirmation_extended) arrives as
  // this single type; the client re-reads the canonical order over REST.
  static const orderUpdated = 'order.updated';
  static const auctionBidUpdated = 'auction.bid.updated';
  static const auctionEnded = 'auction.ended';
  static const auctionWaitingSettlement = 'auction.waiting_settlement';
  static const presenceChanged = 'presence.changed';

  // Social realtime: ONE engagement contract (like/unlike/comment/reply) and
  // ONE graph contract (follow/unfollow/block). Both are targeted signals; the
  // client re-reads canonical REST state.
  static const postEngagementChanged = 'post.engagement.changed';
  static const userGraphChanged = 'user.graph.changed';

  static const Set<String> known = {
    notificationCreated,
    notificationUpdated,
    chatRoomCreated,
    chatRoomUpdated,
    orderUpdated,
    auctionBidUpdated,
    auctionEnded,
    auctionWaitingSettlement,
    presenceChanged,
    postEngagementChanged,
    userGraphChanged,
  };
}

/// Bounded in-memory event-ID deduplication. One outbox event ID is processed
/// at most once per authenticated session. State is reset on account switch or
/// logout; it is NOT reset on reconnect because the backend may redeliver the
/// same outbox event after a transport interruption.
class RealtimeCoordinator {
  RealtimeCoordinator(this._ref) {
    _ref.listen<AuthState>(
      authControllerProvider,
      (_, next) => _onAuthState(next),
      fireImmediately: true,
    );
  }

  static const int maxRememberedEventIds = 512;

  final Ref _ref;
  final Queue<String> _rememberedOrder = Queue<String>();
  final Set<String> _remembered = <String>{};

  StreamSubscription<WebSocketMessage>? _messageSubscription;
  StreamSubscription<ws.ConnectionState>? _connectionSubscription;
  ws.WebSocketService? _socket;

  String _userId = '';
  bool _sawSocketDown = false;

  /// Test-only visibility into bounded dedupe state.
  @visibleForTesting
  int get rememberedEventCount => _remembered.length;

  /// Test-only bounded-dedupe membership probe.
  @visibleForTesting
  bool remembersEvent(String eventId) => _remembered.contains(eventId);

  /// Test-only visibility into the active authenticated scope.
  @visibleForTesting
  String get activeUserId => _userId;

  /// App lifecycle entry point owned by SessionLifecycleObserver.
  ///
  /// Resume with a healthy socket reconciles immediately. Resume with a dead
  /// socket asks the transport to reconnect and defers the reconcile to the
  /// canonical disconnected→connected recovery transition, so one lifecycle
  /// coincidence produces exactly one reconciliation.
  void handleAppResumed() {
    if (_userId.isEmpty) return;
    final socket = _socket;
    if (socket == null) return;

    socket.reconnectNow();
    if (socket.isConnected) {
      recover(RealtimeRecoveryReason.appResume);
    } else {
      _sawSocketDown = true;
    }
  }

  /// The ONE recovery signal. Domain handlers decide what to reconcile.
  @visibleForTesting
  void recover(RealtimeRecoveryReason reason) {
    if (_userId.isEmpty) return;
    _reconcileNotification();
    _reconcileChat(reason);
    // On an account switch, order screens still mounted under the old account
    // are about to be replaced. Let the new account's screens perform their
    // canonical initial load instead of re-reading an old account's orders.
    if (reason != RealtimeRecoveryReason.accountSwitch) {
      _reconcileOrders();
      _reconcileAuctionLists();
    }
    // Presence is ephemeral, server-pushed, and version-ordered. There is no
    // REST reconciliation for the whole presence map; a reconnect simply
    // resumes the live feed.
    debugPrint('[REALTIME] recovery: ${reason.name}');
  }

  void _onAuthState(AuthState state) {
    final nextUserId = state is AuthStateAuthenticated ? state.user.id : '';
    if (nextUserId == _userId) return;

    final switchedAccount = _userId.isNotEmpty && nextUserId.isNotEmpty;
    final previousSocket = _socket;
    _stopSession();
    _userId = nextUserId;

    if (_userId.isEmpty) {
      _disconnectTransport(previousSocket);
      return;
    }

    if (switchedAccount) {
      _disconnectTransport(previousSocket);
    }
    _startSession();
    _connectTransport();
    if (switchedAccount) {
      recover(RealtimeRecoveryReason.accountSwitch);
    }
  }

  void _startSession() {
    try {
      final socket = _ref.read(webSocketServiceProvider);
      _socket = socket;
      final sessionUserId = _userId;
      _messageSubscription = socket.messages.listen(
        (message) => _onMessage(message, sessionUserId: sessionUserId),
        onError: _onStreamError,
      );
      _connectionSubscription = socket.connectionState.listen(
        _onConnectionState,
      );
    } catch (_) {
      // Host/test environments without WS wiring stay functional. The
      // coordinator never creates a connection of its own.
      _socket = null;
    }
  }

  void _stopSession() {
    unawaited(_messageSubscription?.cancel());
    unawaited(_connectionSubscription?.cancel());
    _messageSubscription = null;
    _connectionSubscription = null;
    _socket = null;
    _sawSocketDown = false;
    _remembered.clear();
    _rememberedOrder.clear();
  }

  /// THE transport connection authority.
  ///
  /// Every authenticated session — fresh login, session restored from stored
  /// credentials, account switch — starts here and nowhere else. Auth flows
  /// must not connect the socket themselves: a second connection owner is what
  /// previously let a restored session stay realtime-dead until the next
  /// explicit login.
  void _connectTransport() {
    final socket = _socket;
    if (socket == null) return;
    try {
      socket.setHiShumiTokenProvider(() async {
        final result = await _ref
            .read(localStorageServiceProvider)
            .readHiShumiAccessToken();
        return result.data?.trim();
      });
      // Idempotent and safe while the access token is not readable yet
      // (refresh in flight): reconnectNow() defers, it never leaves the socket
      // permanently dead.
      socket.reconnectNow();
    } catch (error) {
      debugPrint('[REALTIME] transport connect failed: $error');
    }
  }

  void _disconnectTransport(ws.WebSocketService? socket) {
    if (socket == null) return;
    unawaited(
      socket.disconnect().catchError((Object error) {
        debugPrint('[REALTIME] transport disconnect failed: $error');
      }),
    );
  }

  void _onStreamError(Object error, StackTrace stackTrace) {
    // A malformed transport frame must never kill the subscription or mutate
    // domain state. WebSocketService keeps the message stream open.
    debugPrint('[REALTIME] message stream error: $error');
  }

  void _onConnectionState(ws.ConnectionState state) {
    switch (state) {
      case ws.ConnectionState.disconnected:
      case ws.ConnectionState.reconnecting:
        _sawSocketDown = true;
      case ws.ConnectionState.connected:
        if (_sawSocketDown) {
          _sawSocketDown = false;
          recover(RealtimeRecoveryReason.reconnect);
        }
      case ws.ConnectionState.connecting:
        break;
    }
  }

  void _onMessage(WebSocketMessage message, {required String sessionUserId}) {
    if (_userId.isEmpty) return;
    if (_userId != sessionUserId) return;
    if (!RealtimeEventType.known.contains(message.type)) return;
    if (message.id.trim().isEmpty) {
      debugPrint('[REALTIME] dropped ${message.type}: empty event id');
      return;
    }
    if (!_isValidPayload(message)) {
      debugPrint(
        '[REALTIME] dropped ${message.type} id=${message.id}: '
        'invalid payload',
      );
      return;
    }
    if (!_remember(message.id)) return;

    try {
      _dispatch(message, sessionUserId: sessionUserId);
    } catch (error) {
      // Dispatch failure is isolated per event; one malformed/domain failure
      // must not poison the socket subscription or the dedupe state.
      debugPrint('[REALTIME] dispatch failed for ${message.type}: $error');
    }
  }

  bool _isValidPayload(WebSocketMessage message) {
    final data = message.data;
    switch (message.type) {
      case RealtimeEventType.notificationCreated:
        return _nonEmptyString(data['notification_id']);
      case RealtimeEventType.notificationUpdated:
        return data['unread_count'] is num;
      case RealtimeEventType.chatRoomCreated:
      case RealtimeEventType.chatRoomUpdated:
        return _nonEmptyString(data['room_id']) &&
            _nonEmptyString(data['room_type']) &&
            _nonEmptyString(data['other_user_id']) &&
            data['updated_at'] is String &&
            data['last_message_at'] is String;
      case RealtimeEventType.orderUpdated:
        return _nonEmptyString(data['order_id']);
      case RealtimeEventType.auctionBidUpdated:
      case RealtimeEventType.auctionEnded:
      case RealtimeEventType.auctionWaitingSettlement:
        return _nonEmptyString(data['auction_id']);
      case RealtimeEventType.presenceChanged:
        return _nonEmptyString(data['user_id']) &&
            data['is_online'] is bool &&
            data['version'] is num;
      case RealtimeEventType.postEngagementChanged:
        return _nonEmptyString(data['post_id']);
      case RealtimeEventType.userGraphChanged:
        return _nonEmptyString(data['user_id']) &&
            _nonEmptyString(data['actor_id']);
      default:
        return false;
    }
  }

  static bool _nonEmptyString(Object? value) =>
      value is String && value.trim().isNotEmpty;

  bool _remember(String eventId) {
    if (_remembered.contains(eventId)) return false;
    _remembered.add(eventId);
    _rememberedOrder.add(eventId);
    while (_rememberedOrder.length > maxRememberedEventIds) {
      _remembered.remove(_rememberedOrder.removeFirst());
    }
    return true;
  }

  void _dispatch(WebSocketMessage message, {required String sessionUserId}) {
    switch (message.type) {
      case RealtimeEventType.notificationCreated:
      case RealtimeEventType.notificationUpdated:
        _reconcileNotification();
      case RealtimeEventType.chatRoomCreated:
      case RealtimeEventType.chatRoomUpdated:
        applyChatRealtimeEvent(_ref, sessionUserId, message.type, message.data);
      case RealtimeEventType.orderUpdated:
        _reconcileOrders(orderId: message.data['order_id'] as String);
      case RealtimeEventType.auctionBidUpdated:
      case RealtimeEventType.auctionEnded:
      case RealtimeEventType.auctionWaitingSettlement:
        _reconcileAuction(message.data['auction_id'] as String);
      case RealtimeEventType.presenceChanged:
        _applyPresence(message.data);
      case RealtimeEventType.postEngagementChanged:
        reconcilePostEngagement(_ref, message.data['post_id'] as String);
      case RealtimeEventType.userGraphChanged:
        reconcileFollowState(
          _ref,
          userIds: [
            message.data['user_id'] as String,
            message.data['actor_id'] as String,
          ],
        );
    }
  }

  void _reconcileNotification() {
    if (_userId.isEmpty) return;
    try {
      reconcileNotificationState(
        invalidate: (provider) => _ref.invalidate(provider),
        userId: _userId,
      );
    } catch (_) {
      // Notification providers may not be mounted in host/test scopes.
    }
  }

  void _reconcileChat(RealtimeRecoveryReason reason) {
    if (_userId.isEmpty) return;
    try {
      // On account switch the old account's screens are about to be replaced;
      // their open threads must not be re-read under the new scope.
      reconcileChatState(
        _ref,
        _userId,
        recoverThreads: reason != RealtimeRecoveryReason.accountSwitch,
      );
    } catch (_) {
      // Chat providers may not be mounted in host/test scopes.
    }
  }

  void _reconcileOrders({String? orderId}) {
    try {
      reconcileOrderState(_ref, orderId: orderId);
    } catch (_) {
      // Order providers may not be mounted in host/test scopes.
    }
  }

  void _reconcileAuction(String auctionId) {
    if (_userId.isEmpty) return;
    try {
      reconcileAuctionState(_ref, auctionId: auctionId, userId: _userId);
    } catch (_) {
      // Auction providers may not be mounted in host/test scopes.
    }
  }

  void _reconcileAuctionLists() {
    if (_userId.isEmpty) return;
    try {
      reconcileAuctionRecovery(_ref, _userId);
    } catch (_) {
      // Auction providers may not be mounted in host/test scopes.
    }
  }

  void _applyPresence(Map<String, dynamic> data) {
    try {
      _ref.read(presenceProvider.notifier).applyRealtimeEvent(data);
    } catch (_) {
      // Presence is optional in host/test scopes.
    }
  }

  void dispose() {
    _stopSession();
    _userId = '';
  }
}

/// App-lifetime coordinator. Watching it once at the app root starts the one
/// production raw-socket subscriber; it never creates a connection itself.
final realtimeCoordinatorProvider = Provider<RealtimeCoordinator>((ref) {
  final coordinator = RealtimeCoordinator(ref);
  ref.onDispose(coordinator.dispose);
  return coordinator;
});
