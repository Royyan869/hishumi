// I-02 — CHAT THREAD RECOVERY AFTER RECONNECT.
//
// A reconnect is NOT proof that missed `chat.room.updated` frames were
// delivered: the backend keeps no replay buffer. The canonical recovery is a
// REST re-read of the open thread, serialized against live event refreshes and
// merged by message identity so nothing is lost or duplicated.

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/websocket/websocket_message.dart'
    show WebSocketMessage;
import 'package:hishumi/core/websocket/websocket_service.dart' as ws;
import 'package:hishumi/domains/chat/chat/data/dto/chat_room_event_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart'
    show WebSocketEventType;
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

const _me = 'user-me';
const _other = 'user-other';
const _roomId = 'room-1';

class _TestAuthController extends AuthController {
  @override
  AuthState build() => AuthState.authenticated(
    AuthUser(
      id: _me,
      email: 'me@test.invalid',
      username: 'me',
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

class _FakeSocket extends ws.WebSocketService {
  _FakeSocket() : super(baseUrl: 'ws://example.invalid') {
    messagesController = StreamController<WebSocketMessage>.broadcast(
      onListen: () => messageListeners++,
    );
    stateController = StreamController<ws.ConnectionState>.broadcast(
      onListen: () => stateListeners++,
    );
  }

  late final StreamController<WebSocketMessage> messagesController;
  late final StreamController<ws.ConnectionState> stateController;

  int messageListeners = 0;
  int stateListeners = 0;
  bool connected = false;

  @override
  Stream<WebSocketMessage> get messages => messagesController.stream;

  @override
  Stream<ws.ConnectionState> get connectionState => stateController.stream;

  @override
  bool get isConnected => connected;

  @override
  void reconnectNow() {}

  void emitState(ws.ConnectionState state) {
    connected = state == ws.ConnectionState.connected;
    stateController.add(state);
  }
}

class _ScriptedChatRepo implements ChatRepository {
  _ScriptedChatRepo({required this.room, required this.messages});

  Chat room;
  List<Message> messages;

  String? messagesError;
  Completer<void>? messagesGate;
  int getChatCalls = 0;
  int getMessagesCalls = 0;
  int getUserChatsCalls = 0;
  int markReadCalls = 0;

  @override
  Future<Result<Chat>> getChatById(String chatId) async {
    getChatCalls++;
    return Result.success(room);
  }

  @override
  Future<Result<List<Chat>>> getUserChats({
    required String userId,
    int page = 1,
    int limit = 20,
  }) async {
    getUserChatsCalls++;
    return Result.success([room]);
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
    final gate = messagesGate;
    if (gate != null) await gate.future;
    if (messagesError != null) return Result.error(messagesError!);

    var listed = messages;
    if (cursorId != null) {
      final index = listed.indexWhere((message) => message.id == cursorId);
      if (index >= 0) {
        listed = listed.sublist(index + 1);
      } else if (cursorCreatedAt != null) {
        listed = listed
            .where((message) => message.createdAt.isBefore(cursorCreatedAt))
            .toList();
      }
    }
    return Result.success(listed.take(limit).toList());
  }

  @override
  Future<Result<ChatReadReceipt>> markMessagesAsRead({
    required String chatId,
    required String userId,
    List<String>? messageIds,
    String? lastMessageId,
  }) async {
    markReadCalls++;
    final latest = messages.isEmpty ? null : messages.first;
    return Result.success(
      ChatReadReceipt(
        roomId: chatId,
        unreadCount: 0,
        lastReadAt: latest?.createdAt ?? DateTime.utc(2026, 1, 1),
        lastReadMessageId: lastMessageId ?? latest?.id,
      ),
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _Harness {
  _Harness({
    required this.container,
    required this.socket,
    required this.repo,
    required this.events,
    required this.detailSubscription,
  });

  final ProviderContainer container;
  final _FakeSocket socket;
  final _ScriptedChatRepo repo;
  final StreamController<ChatRoomEventDto> events;
  final ProviderSubscription<ChatDetailState> detailSubscription;
}

Chat _chat({int unread = 0}) => Chat(
  id: _roomId,
  participantIds: const [_me, _other],
  participantNames: const {_other: 'Other'},
  participantAvatars: const {_other: null},
  createdAt: DateTime.utc(2026, 6, 1),
  unreadCount: unread,
);

Message _message(String id, int minute) => Message(
  id: id,
  chatId: _roomId,
  senderId: _other,
  senderName: 'Other',
  content: id,
  type: MessageType.text,
  createdAt: DateTime.utc(2026, 6, 1, 10, minute),
  status: MessageStatus.sent,
);

ChatRoomEventDto _event({int unread = 1, int minute = 5}) {
  final at = DateTime.utc(2026, 6, 1, 10, minute);
  return ChatRoomEventDto(
    eventType: WebSocketEventType.roomUpdated,
    roomId: _roomId,
    roomType: 'direct',
    otherUserId: _other,
    unreadCount: unread,
    createdAt: DateTime.utc(2026, 6, 1),
    updatedAt: at,
    lastMessageAt: at,
  );
}

Future<void> _settle([int ticks = 12]) async {
  for (var i = 0; i < ticks; i++) {
    await Future<void>.delayed(Duration.zero);
  }
}

Future<void> _waitFor(bool Function() condition) async {
  for (var i = 0; i < 300; i++) {
    if (condition()) return;
    await Future<void>.delayed(Duration.zero);
  }
  expect(condition(), isTrue, reason: 'timed out waiting for recovery');
}

Future<_Harness> _openThread({
  required List<Message> initial,
  int unread = 0,
}) async {
  final repo = _ScriptedChatRepo(
    room: _chat(unread: unread),
    messages: initial,
  );
  final socket = _FakeSocket();
  final events = StreamController<ChatRoomEventDto>.broadcast();
  final container = ProviderContainer(
    overrides: [
      webSocketServiceProvider.overrideWithValue(socket),
      authControllerProvider.overrideWith(() => _TestAuthController()),
      chatRepositoryProvider.overrideWithValue(repo),
      currentUserIdProvider.overrideWith((ref) => _me),
      chatRoomEventsProvider.overrideWith((ref) => events.stream),
    ],
  );
  addTearDown(() async {
    container.dispose();
    await events.close();
    await socket.messagesController.close();
    await socket.stateController.close();
  });

  container.read(realtimeCoordinatorProvider);

  final detailSubscription = container.listen(
    chatDetailProvider(_roomId),
    (_, _) {},
    fireImmediately: true,
  );
  addTearDown(detailSubscription.close);

  final notifier = container.read(chatDetailProvider(_roomId).notifier);
  await notifier.loadChat(_me);
  await notifier.loadMessages(_me);

  return _Harness(
    container: container,
    socket: socket,
    repo: repo,
    events: events,
    detailSubscription: detailSubscription,
  );
}

List<String> _messageIds(_Harness h) => h.container
    .read(chatDetailProvider(_roomId))
    .messages
    .map((message) => message.id)
    .toList();

void main() {
  test(
    'a healthy room event still re-reads and shows the new message',
    () async {
      final h = await _openThread(initial: [_message('m1', 0)]);

      h.repo.messages = [_message('m2', 5), _message('m1', 0)];
      h.events.add(_event());
      await _settle();

      expect(_messageIds(h), ['m2', 'm1']);
    },
  );

  test(
    'reconnect recovers messages that arrived while the socket was down',
    () async {
      final h = await _openThread(initial: [_message('m1', 0)]);
      expect(_messageIds(h), ['m1']);

      // Missed during disconnect: two newer messages, newest-first as REST sends.
      h.repo.messages = [
        _message('m3', 10),
        _message('m2', 5),
        _message('m1', 0),
      ];

      h.socket.emitState(ws.ConnectionState.disconnected);
      await _settle();
      h.socket.emitState(ws.ConnectionState.connected);
      await _waitFor(() => _messageIds(h).length == 3);

      expect(_messageIds(h), ['m3', 'm2', 'm1']);
      expect(h.repo.getMessagesCalls, greaterThanOrEqualTo(2));
    },
  );

  test('a realtime event during recovery is queued, not interleaved', () async {
    final h = await _openThread(initial: [_message('m1', 0)]);
    h.repo.messages = [_message('m2', 5), _message('m1', 0)];
    h.repo.messagesGate = Completer<void>();

    h.socket.emitState(ws.ConnectionState.disconnected);
    await _settle();
    h.socket.emitState(ws.ConnectionState.connected);
    await _waitFor(() => h.repo.getMessagesCalls == 2);

    // A live signal arrives while the recovery fetch is still in flight.
    h.events.add(_event());
    await _settle();
    expect(_messageIds(h), [
      'm1',
    ], reason: 'recovery has not been allowed to complete yet');
    expect(
      h.repo.getMessagesCalls,
      2,
      reason: 'the event must wait for the in-flight recovery',
    );

    h.repo.messagesGate!.complete();
    await _settle(24);

    expect(_messageIds(h), [
      'm2',
      'm1',
    ], reason: 'each message must appear exactly once');
    expect(h.repo.getMessagesCalls, greaterThanOrEqualTo(3));
    expect(_messageIds(h).toSet().length, _messageIds(h).length);
  });

  test(
    'an older event response after recovery never overwrites newer state',
    () async {
      final h = await _openThread(initial: [_message('m1', 0)]);
      h.repo.messages = [
        _message('m3', 10),
        _message('m2', 5),
        _message('m1', 0),
      ];

      h.socket.emitState(ws.ConnectionState.disconnected);
      await _settle();
      h.socket.emitState(ws.ConnectionState.connected);
      await _waitFor(() => _messageIds(h).length == 3);
      expect(_messageIds(h), ['m3', 'm2', 'm1']);

      // A delayed event now answers with an older canonical page.
      h.repo.messages = [_message('m2', 5), _message('m1', 0)];
      h.events.add(_event(minute: 10));
      await _settle(20);

      expect(
        _messageIds(h),
        ['m3', 'm2', 'm1'],
        reason: 'merge keeps local messages the stale page no longer carries',
      );
    },
  );

  test(
    'a gap larger than one REST page is closed by walking to known history',
    () async {
      final h = await _openThread(initial: [_message('m1', 0)]);
      expect(_messageIds(h), ['m1']);

      // 60 messages arrived while offline: the first canonical page (newest 50)
      // does NOT include the last message this thread knew.
      final all = <Message>[for (var i = 60; i >= 1; i--) _message('m$i', i)];
      h.repo.messages = all;

      h.socket.emitState(ws.ConnectionState.disconnected);
      await _settle();
      h.socket.emitState(ws.ConnectionState.connected);
      await _waitFor(() => _messageIds(h).length == 60);

      final ids = _messageIds(h);
      expect(ids.length, 60);
      expect(ids.toSet().length, 60, reason: 'no duplicate message ids');
      expect(ids.first, 'm60');
      expect(ids.last, 'm1');
      expect(
        h.repo.getMessagesCalls,
        greaterThanOrEqualTo(3),
        reason: 'latest page + one backwards page to reach known history',
      );
      expect(
        h.container.read(chatDetailProvider(_roomId)).recoveryFailure,
        isNull,
      );
    },
  );

  test(
    'recovery failure keeps last-known-good messages and reports honestly',
    () async {
      final h = await _openThread(initial: [_message('m1', 0)]);

      h.repo.messagesError = 'offline';
      h.socket.emitState(ws.ConnectionState.disconnected);
      await _settle();
      h.socket.emitState(ws.ConnectionState.connected);
      await _waitFor(
        () =>
            h.container.read(chatDetailProvider(_roomId)).recoveryFailure !=
            null,
      );

      final state = h.container.read(chatDetailProvider(_roomId));
      expect(state.messages.map((message) => message.id), ['m1']);
      expect(state.isRecovering, isFalse);
      expect(state.recoveryFailure, isNotNull);
    },
  );

  test(
    'recovery never marks read before the canonical page is loaded',
    () async {
      final h = await _openThread(initial: [_message('m1', 0)], unread: 1);
      h.repo.messages = [_message('m2', 5), _message('m1', 0)];
      h.repo.messagesGate = Completer<void>();

      h.socket.emitState(ws.ConnectionState.disconnected);
      await _settle();
      h.socket.emitState(ws.ConnectionState.connected);
      await _waitFor(() => h.repo.getMessagesCalls == 2);

      expect(
        h.repo.markReadCalls,
        0,
        reason: 'the read gate opens only after the latest page is merged',
      );

      h.repo.messagesGate!.complete();
      await _waitFor(() => h.repo.markReadCalls == 1);

      expect(h.repo.markReadCalls, 1);
    },
  );

  test('a failed recovery never marks read', () async {
    final h = await _openThread(initial: [_message('m1', 0)], unread: 1);

    h.repo.messagesError = 'offline';
    h.socket.emitState(ws.ConnectionState.disconnected);
    await _settle();
    h.socket.emitState(ws.ConnectionState.connected);
    await _waitFor(
      () =>
          h.container.read(chatDetailProvider(_roomId)).recoveryFailure != null,
    );

    expect(h.repo.markReadCalls, 0);
  });

  test(
    'repeated reconnect is bounded and never duplicates subscriptions or messages',
    () async {
      final h = await _openThread(initial: [_message('m1', 0)]);
      h.repo.messages = [_message('m2', 5), _message('m1', 0)];

      for (var i = 0; i < 2; i++) {
        h.socket.emitState(ws.ConnectionState.disconnected);
        await _settle();
        h.socket.emitState(ws.ConnectionState.connected);
        await _waitFor(() => h.repo.getMessagesCalls >= 2 + i);
        await _settle();
      }

      expect(_messageIds(h), ['m2', 'm1']);
      expect(_messageIds(h).toSet().length, 2);
      expect(h.repo.getMessagesCalls, 3);
      expect(h.socket.messageListeners, 1);
      expect(h.socket.stateListeners, 1);

      // A repeated healthy state is not a new interruption.
      h.socket.emitState(ws.ConnectionState.connected);
      await _settle();
      expect(h.repo.getMessagesCalls, 3);
    },
  );
}
