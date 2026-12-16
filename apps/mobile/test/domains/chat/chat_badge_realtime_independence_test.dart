// CHAT BADGE REALTIME AUTHORITY — positive + negative proof.
//
// CANONICAL TRUTH:
//   - The app-bar chat badge is the SERVER projection
//     (GET /chat/unread-summary), invalidated by the ONE chat realtime seam
//     (`applyChatRealtimeEvent`) for every accepted `chat.room.*` frame.
//   - The badge must converge while the user stays on Home, so it may NEVER
//     depend on Chat List / Chat Detail being mounted.
//   - Exactly ONE invalidation per accepted frame. A mounted consumer that
//     also invalidates is a second (conditional) authority and is forbidden.
//
// NEGATIVE CONTRACT:
//   - No chat surface mounted + valid frame → badge still updates.
//   - Invalid payload → no fabricated refresh.

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/websocket/websocket_message.dart';
import 'package:hishumi/core/websocket/websocket_service.dart' as ws;
import 'package:hishumi/domains/chat/chat/data/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

const _userA = 'user-a';

AuthState _authFor(String userId) => AuthState.authenticated(
  AuthUser(
    id: userId,
    email: '$userId@test.invalid',
    username: userId,
    isEmailVerified: true,
    createdAt: DateTime.utc(2026, 1, 1),
    updatedAt: DateTime.utc(2026, 1, 1),
    roles: const [UserRole.user],
    provider: AuthProvider.email,
  ),
  emailVerified: true,
);

class _FakeAuth extends AuthController {
  @override
  AuthState build() => _authFor(_userA);

  @override
  Future<void> forceRefreshAuthState() async {}
}

class _FakeSocket extends ws.WebSocketService {
  _FakeSocket() : super(baseUrl: 'ws://example.invalid') {
    messagesController = StreamController<WebSocketMessage>.broadcast();
    stateController = StreamController<ws.ConnectionState>.broadcast();
  }

  late final StreamController<WebSocketMessage> messagesController;
  late final StreamController<ws.ConnectionState> stateController;

  @override
  Stream<WebSocketMessage> get messages => messagesController.stream;

  @override
  Stream<ws.ConnectionState> get connectionState => stateController.stream;

  @override
  bool get isConnected => false;

  @override
  Future<void> disconnect() async {}

  @override
  void reconnectNow() {}

  void emit(WebSocketMessage message) => messagesController.add(message);
}

class _ScriptedChatRepo implements ChatRepository {
  int totalUnread = 0;
  int summaryCalls = 0;

  @override
  Future<Result<ChatUnreadSummary>> getUnreadSummary() async {
    summaryCalls++;
    return Result.success(
      ChatUnreadSummary(totalUnread: totalUnread, unreadRoomCount: totalUnread),
    );
  }

  @override
  Future<Result<List<Chat>>> getUserChats({
    required String userId,
    int page = 1,
    int limit = 20,
  }) async {
    return Result.success(const <Chat>[]);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

WebSocketMessage _chatUpdated(String eventId, {bool valid = true}) =>
    WebSocketMessage(
      id: eventId,
      type: 'chat.room.updated',
      from: 'server',
      data: {
        'room_id': 'room-1',
        'room_type': 'direct',
        'other_user_id': 'other',
        'other_user': {
          'id': 'other',
          'username': 'other_user',
          'avatar_url': null,
          'lifecycle': 'active',
        },
        if (valid) 'updated_at': '2026-06-02T10:05:00.000Z',
        if (valid) 'last_message_at': '2026-06-02T10:04:00.000Z',
        'created_at': '2026-06-02T10:00:00.000Z',
        'unread_count': 1,
      },
    );

({ProviderContainer container, _FakeSocket socket, _ScriptedChatRepo repo})
_harness() {
  final socket = _FakeSocket();
  final repo = _ScriptedChatRepo();
  final container = ProviderContainer(
    overrides: [
      webSocketServiceProvider.overrideWithValue(socket),
      authControllerProvider.overrideWith(_FakeAuth.new),
      chatRepositoryProvider.overrideWithValue(repo),
      currentUserIdProvider.overrideWith((ref) {
        final state = ref.watch(authControllerProvider);
        return state is AuthStateAuthenticated ? state.user.id : '';
      }),
    ],
  );
  addTearDown(() async {
    container.dispose();
    await socket.messagesController.close();
    await socket.stateController.close();
  });
  // THE app-root realtime owner (HiShumiApp does this in build()).
  container.read(realtimeCoordinatorProvider);
  return (container: container, socket: socket, repo: repo);
}

void main() {
  test(
    'badge converges from a chat frame while NO chat surface is mounted',
    () async {
      final h = _harness();
      final badge = h.container.listen(totalUnreadCountProvider, (_, _) {});
      addTearDown(badge.close);
      await pumpEventQueue();

      final readsBefore = h.repo.summaryCalls;
      expect(h.container.read(totalUnreadCountProvider), 0);
      expect(
        h.container.exists(chatListProvider),
        isFalse,
        reason: 'the Home-only scenario never opens the Chat List',
      );

      h.repo.totalUnread = 3;
      h.socket.emit(_chatUpdated('evt-badge-home'));
      await pumpEventQueue();

      expect(
        h.container.read(totalUnreadCountProvider),
        3,
        reason:
            'the app-bar badge is a server projection and must not depend on '
            'Chat List / Chat Detail being mounted',
      );
      expect(h.repo.summaryCalls, readsBefore + 1);
      expect(h.container.exists(chatListProvider), isFalse);
    },
  );

  test(
    'one accepted frame invalidates the badge exactly once with the List mounted',
    () async {
      final h = _harness();
      final list = h.container.listen(chatListProvider, (_, _) {});
      addTearDown(list.close);
      final badge = h.container.listen(totalUnreadCountProvider, (_, _) {});
      addTearDown(badge.close);
      await pumpEventQueue();

      final readsBefore = h.repo.summaryCalls;
      h.repo.totalUnread = 1;
      h.socket.emit(_chatUpdated('evt-badge-list'));
      await pumpEventQueue();

      expect(
        h.container.read(chatListProvider).chats.single.id,
        'room-1',
        reason: 'the gateway still merges the room into mounted list state',
      );
      expect(h.container.read(totalUnreadCountProvider), 1);
      expect(
        h.repo.summaryCalls,
        readsBefore + 1,
        reason:
            'the coordinator seam is the ONLY badge invalidation authority; a '
            'mounted consumer must not add a second REST read',
      );
    },
  );

  test('an invalid chat payload never refreshes the badge', () async {
    final h = _harness();
    final badge = h.container.listen(totalUnreadCountProvider, (_, _) {});
    addTearDown(badge.close);
    await pumpEventQueue();

    final readsBefore = h.repo.summaryCalls;
    h.repo.totalUnread = 9;
    h.socket.emit(_chatUpdated('evt-badge-invalid', valid: false));
    await pumpEventQueue();

    expect(
      h.repo.summaryCalls,
      readsBefore,
      reason:
          'a contract-violating frame must not trigger a fabricated refresh',
    );
    expect(h.container.read(totalUnreadCountProvider), 0);
  });
}
