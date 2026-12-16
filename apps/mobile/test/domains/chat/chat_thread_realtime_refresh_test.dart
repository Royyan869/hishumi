// OPEN-THREAD REALTIME REFRESH — end-to-end seam proof.
//
// The backend emits `chat.room.updated` (user-targeted, viewer-scoped) for
// every message in a room. The frame carries NO message body (ADR-005), so the
// open thread must re-read its canonical REST page and merge it.
//
// This proof goes through the REAL production pipeline:
//   WebSocket frame → RealtimeCoordinator → chat gateway → chatRoomEventsProvider
//   → ChatDetail listener → REST getMessages → rendered thread state
//
// It does NOT inject ChatRoomEventDto directly, so it locks the seam that was
// silently starved when the WS handshake was rejected on device.

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/websocket/websocket_message.dart' hide MessageType;
import 'package:hishumi/core/websocket/websocket_service.dart' as ws;
import 'package:hishumi/domains/chat/chat/data/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

const _me = '00000000-0000-0000-0000-000000000001';
const _other = '00000000-0000-0000-0000-000000000002';
const _room = '00000000-0000-0000-0000-0000000000aa';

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
  AuthState build() => _authFor(_me);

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

class _ThreadRepo extends Fake implements ChatRepository {
  List<Message> messages = const [];

  int getMessagesCalls = 0;

  @override
  Future<Result<Chat>> getChatById(String chatId) async {
    return Result.success(
      Chat(
        id: chatId,
        participantIds: const [_me, _other],
        participantNames: const {_other: 'Other'},
        participantAvatars: const {_other: null},
        participantLifecycles: const {},
        createdAt: DateTime.utc(2026, 1, 1),
        unreadCount: 0,
      ),
    );
  }

  @override
  Future<Result<List<Message>>> getMessages({
    required String chatId,
    required String userId,
    int page = 1,
    int limit = 50,
    DateTime? cursorCreatedAt,
    String? cursorId,
  }) async {
    getMessagesCalls++;
    return Result.success(messages);
  }

  @override
  Future<Result<ChatReadReceipt>> markMessagesAsRead({
    required String chatId,
    required String userId,
    List<String>? messageIds,
    String? lastMessageId,
  }) async {
    return Result.success(
      ChatReadReceipt(
        roomId: chatId,
        unreadCount: 0,
        lastReadAt: DateTime.utc(2026, 7, 1),
      ),
    );
  }
}

Message _message(String id, DateTime createdAt) => Message(
  id: id,
  chatId: _room,
  senderId: _other,
  senderName: 'Other',
  content: 'message $id',
  type: MessageType.text,
  createdAt: createdAt,
  status: MessageStatus.sent,
);

WebSocketMessage _roomUpdated(String eventId) => WebSocketMessage(
  id: eventId,
  type: 'chat.room.updated',
  from: 'server',
  data: {
    'room_id': _room,
    'room_type': 'direct',
    'other_user_id': _other,
    'other_user': {
      'id': _other,
      'username': 'Other',
      'avatar_url': null,
      'lifecycle': 'active',
    },
    'unread_count': 1,
    'created_at': '2026-06-02T10:00:00.000Z',
    'updated_at': '2026-07-01T10:05:00.000Z',
    'last_message_at': '2026-07-01T10:05:00.000Z',
  },
);

void main() {
  test(
    'an open thread shows the incoming message from a real room.updated frame',
    () async {
      final socket = _FakeSocket();
      final repo = _ThreadRepo()
        ..messages = [_message('m1', DateTime.utc(2026, 1, 2))];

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

      // The app-root realtime owner.
      container.read(realtimeCoordinatorProvider);

      // The user has this thread OPEN (provider bound + listener registered).
      final thread = container.listen(
        chatDetailProvider(_room),
        (_, _) {},
        fireImmediately: true,
      );
      addTearDown(thread.close);
      // The screen's canonical open sequence (ChatDetailScreen._loadChatData).
      final notifier = container.read(chatDetailProvider(_room).notifier);
      await notifier.loadChat(_me);
      await notifier.loadMessages(_me);
      await pumpEventQueue();

      expect(
        container.read(chatDetailProvider(_room)).messages.map((m) => m.id),
        ['m1'],
      );

      // The other participant sends a message: canonical REST page now carries
      // m2, and the backend signals the room change over the socket.
      repo.messages = [
        _message('m2', DateTime.utc(2026, 7, 1)),
        _message('m1', DateTime.utc(2026, 1, 2)),
      ];
      final callsBefore = repo.getMessagesCalls;
      socket.emit(_roomUpdated('evt-thread-1'));
      await pumpEventQueue();

      expect(
        repo.getMessagesCalls,
        callsBefore + 1,
        reason:
            'an open thread must re-read its canonical page on every accepted '
            'room frame (the frame carries no message body)',
      );
      expect(
        container.read(chatDetailProvider(_room)).messages.map((m) => m.id),
        contains('m2'),
        reason:
            'the incoming message must render without leaving/reopening the '
            'thread or pressing refresh',
      );
    },
  );
}
