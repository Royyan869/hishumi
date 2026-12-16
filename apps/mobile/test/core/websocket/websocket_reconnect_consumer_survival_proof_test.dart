// PHASE 4.1 IMPLEMENTATION PROOF — STABLE WEBSOCKET MESSAGE STREAM.
//
// Runtime regression for the fixed transport lifecycle: ONE stable `messages`
// stream per WebSocketService lifetime. Reconnect only swaps the transport
// channel; consumers that subscribed before a reconnect keep receiving on the
// SAME stream without re-subscribing.
//
// Drives PRODUCTION pieces end-to-end:
//   - REAL WebSocketService.connect()/disconnect()/dispose();
//   - REAL RealtimeCoordinator (production raw-socket owner);
//   - REAL chat gateway + notification reconciliation consumers;
//   - REAL frame-ingestion seam handleMessageForTest.
//
// Proves: stable stream · chat survival · notification survival · duplicate
// protection · multiple reconnect cycles · disconnect→reconnect · dispose.
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/domains/chat/chat/data/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_room_event_dto.dart';
import 'package:hishumi/domains/system/notification/data/notification_providers.dart';
import 'package:hishumi/domains/system/notification/domain/repositories/i_notification_repository.dart';
import 'package:hishumi/domains/system/notification/presentation/providers/unread_count_provider.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

class _FixedAuthController extends AuthController {
  @override
  AuthState build() => AuthState.authenticated(
    AuthUser(
      id: 'u1',
      email: 'u1@test.invalid',
      username: 'u1',
      isEmailVerified: true,
      createdAt: DateTime.utc(2026, 1, 1),
      updatedAt: DateTime.utc(2026, 1, 1),
      roles: const [UserRole.user],
      provider: AuthProvider.email,
    ),
    emailVerified: true,
  );

  @override
  Future<void> forceRefreshAuthState() async {}
}

/// Counting canonical backend for the notification consumer.
class _CountingNotificationRepository implements INotificationRepository {
  int countSubscriptions = 0;

  @override
  Future<Result<int>> getUnreadCount({required String userId}) async {
    countSubscriptions++;
    return Result.success(0);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

// Payload shape mirrors the proven chat_room_event_stream_test fixture so
// ChatRoomEventDto.fromWebSocketEvent accepts it.
Map<String, dynamic> _roomUpdatedData(int sequence) => <String, dynamic>{
  'room_id': 'room_1',
  'room_type': 'direct',
  'other_user_id': 'user_other',
  'other_user': <String, dynamic>{
    'id': 'user_other',
    'display_name': 'Other User',
    'username': 'other_user',
    'avatar_url': 'https://example.com/avatar.png',
    'lifecycle': 'active',
  },
  'linked_order_id': null,
  'last_message': null,
  // Distinct value per frame: Riverpod StreamProvider suppresses identical
  // consecutive AsyncData values, while we are proving transport delivery.
  'unread_count': sequence + 1,
  'created_at': '2026-06-02T10:00:00.000Z',
  'updated_at': '2026-06-02T10:05:00.000Z',
  'last_message_at': '2026-06-02T10:04:00.000Z',
};

var _frameCounter = 0;

String _chatRoomUpdatedFrame() {
  final id = _frameCounter++;
  return jsonEncode({
    'id': 'evt-chat-$id',
    'type': 'chat.room.updated',
    'timestamp': DateTime.now().toUtc().toIso8601String(),
    'from': 'server',
    'data': _roomUpdatedData(id),
  });
}

String _notificationCreatedFrame() {
  final id = _frameCounter++;
  return jsonEncode({
    'id': 'evt-notif-$id',
    'type': 'notification.created',
    'timestamp': DateTime.now().toUtc().toIso8601String(),
    'from': 'server',
    'data': {
      'notification_id': 'n$id',
      'type': 'chat_message',
      'unread_count': 1,
    },
  });
}

void main() {
  test('STABLE STREAM PROOF: chat + notification consumers survive multiple '
      'reconnects and disconnect→reconnect; dispose ends delivery', () async {
    // Unreachable server: the REAL connect() still executes its synchronous
    // prologue (channel + create-once controller) before failing at the
    // handshake await — the same code path production reconnect takes.
    final service = WebSocketService(baseUrl: 'ws://127.0.0.1:1/unreachable');

    // ── INITIAL CONNECT (production lifecycle entry) ───────────────────
    await service.connect('token-1').catchError((Object _) {});

    // ── THE production raw-socket owner + domain consumers ─────────────
    final chatEvents = <ChatRoomEventDto>[];
    final notifRepo = _CountingNotificationRepository();
    final container = ProviderContainer(
      overrides: [
        webSocketServiceProvider.overrideWithValue(service),
        authControllerProvider.overrideWith(() => _FixedAuthController()),
        notificationRepositoryProvider.overrideWithValue(notifRepo),
        currentUserIdProvider.overrideWith((ref) => 'u1'),
      ],
    );
    addTearDown(container.dispose);
    container.read(realtimeCoordinatorProvider);
    container.listen(chatRoomEventsProvider, (_, next) {
      next.whenData(chatEvents.add);
    });
    container.listen(unreadCountProvider('u1'), (_, _) {});
    await pumpEventQueue();

    // ── SEGMENT 1: pre-reconnect delivery ──────────────────────────────
    service.handleMessageForTest(_chatRoomUpdatedFrame());
    service.handleMessageForTest(_notificationCreatedFrame());
    await pumpEventQueue();
    expect(
      chatEvents,
      hasLength(1),
      reason: 'chat consumer must receive the pre-reconnect event',
    );
    // 1 activation subscribe + 1 event-driven refetch.
    expect(
      notifRepo.countSubscriptions,
      2,
      reason: 'notification consumer must reconcile the pre-reconnect event',
    );

    // ── SEGMENT 2: after FIRST reconnect ───────────────────────────────
    await service.connect('token-2').catchError((Object _) {});
    service.handleMessageForTest(_chatRoomUpdatedFrame());
    service.handleMessageForTest(_notificationCreatedFrame());
    await pumpEventQueue();
    expect(
      chatEvents,
      hasLength(2),
      reason:
          'SAME chat consumer must receive after reconnect #1 — no re-subscribe',
    );
    expect(
      notifRepo.countSubscriptions,
      3,
      reason:
          'SAME notification consumer must reconcile after reconnect #1 — no re-subscribe',
    );

    // ── SEGMENT 3: after SECOND reconnect (multiple-cycle proof) ───────
    await service.connect('token-3').catchError((Object _) {});
    service.handleMessageForTest(_chatRoomUpdatedFrame());
    service.handleMessageForTest(_notificationCreatedFrame());
    await pumpEventQueue();
    expect(
      chatEvents,
      hasLength(3),
      reason: 'chat survival holds across repeated reconnects',
    );
    expect(
      notifRepo.countSubscriptions,
      4,
      reason: 'notification survival holds across repeated reconnects',
    );

    // ── SEGMENT 4: disconnect (logout transport) then reconnect ────────
    await service.disconnect();
    await service.connect('token-4').catchError((Object _) {});
    service.handleMessageForTest(_chatRoomUpdatedFrame());
    service.handleMessageForTest(_notificationCreatedFrame());
    await pumpEventQueue();
    expect(
      chatEvents,
      hasLength(4),
      reason:
          'disconnect() must NOT close the stable stream — consumers keep receiving after re-login connect',
    );
    expect(
      notifRepo.countSubscriptions,
      5,
      reason:
          'disconnect() must NOT close the stable stream — same for the notification consumer',
    );

    // ── DUPLICATE PROTECTION ───────────────────────────────────────────
    // Exact totals prove exactly one live consumption path per event:
    // 4 chat frames → 4 repo events; 4 notification frames → 4 refetches
    // on top of the single activation. No duplicate subscription or event.
    expect(chatEvents, hasLength(4));
    expect(notifRepo.countSubscriptions, 5);

    // ── DISPOSE: streams close; delivery ends ──────────────────────────
    final doneBeforeDispose = <bool>[];
    final chatDoneSub = service.messages.listen(
      (_) {},
      onDone: () => doneBeforeDispose.add(true),
    );
    await service.dispose();
    await pumpEventQueue();
    expect(
      doneBeforeDispose,
      hasLength(1),
      reason: 'dispose() is the ONLY owner that closes the stable stream',
    );

    service.handleMessageForTest(_chatRoomUpdatedFrame());
    service.handleMessageForTest(_notificationCreatedFrame());
    await pumpEventQueue();
    expect(chatEvents, hasLength(4), reason: 'no chat delivery after dispose');
    expect(
      notifRepo.countSubscriptions,
      5,
      reason: 'no notification reconciliation after dispose',
    );

    await chatDoneSub.cancel();
  }, timeout: const Timeout(Duration(seconds: 120)));
}
