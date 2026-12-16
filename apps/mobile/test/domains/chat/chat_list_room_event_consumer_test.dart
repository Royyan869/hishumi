import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/chat/chat/data/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_room_event_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_notifier.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

final _readM = DateTime.utc(2026, 6, 2, 10, 5);
final _readOlder = DateTime.utc(2026, 6, 2, 10, 4);

Message _lastMessage(
  String roomId,
  String messageId,
  String senderId,
  DateTime createdAt, {
  bool isHidden = false,
  String content = 'preview',
}) {
  return Message(
    id: messageId,
    chatId: roomId,
    senderId: senderId,
    senderName: '',
    content: content,
    isHidden: isHidden,
    type: MessageType.text,
    createdAt: createdAt,
    status: MessageStatus.sent,
    deletedBy: const [],
  );
}

Chat _chat({
  required String roomId,
  required String otherUserId,
  required String otherUsername,
  required DateTime createdAt,
  required DateTime updatedAt,
  required DateTime lastMessageAt,
  required int unreadCount,
  Message? lastMessage,
  String? linkedOrderId,
  ChatType type = ChatType.private,
}) {
  return Chat(
    id: roomId,
    type: type,
    participantIds: [otherUserId],
    participantNames: {otherUserId: otherUsername},
    participantAvatars: const {},
    lastMessage: lastMessage,
    createdAt: createdAt,
    updatedAt: updatedAt,
    unreadCount: unreadCount,
    linkedOrderId: linkedOrderId,
  );
}

Map<String, dynamic> _roomEventPayload({
  required String roomId,
  required String otherUserId,
  required String otherUsername,
  required DateTime createdAt,
  required DateTime updatedAt,
  required DateTime lastMessageAt,
  required int unreadCount,
  String? linkedOrderId,
  Map<String, dynamic>? lastMessage,
  DateTime? readAt,
  String? readMessageId,
}) {
  return <String, dynamic>{
    'room_id': roomId,
    'room_type': 'direct',
    'other_user_id': otherUserId,
    'other_user': <String, dynamic>{
      'id': otherUserId,
      'username': otherUsername,
      'display_name': 'Display $otherUsername',
      'avatar_url': 'https://example.com/$otherUserId.png',
      'lifecycle': 'active',
    },
    if (linkedOrderId != null) 'linked_order_id': linkedOrderId,
    if (lastMessage != null) 'last_message': lastMessage,
    'unread_count': unreadCount,
    'created_at': createdAt.toIso8601String(),
    'updated_at': updatedAt.toIso8601String(),
    'last_message_at': lastMessageAt.toIso8601String(),
    if (readAt != null) 'read_at': readAt.toIso8601String(),
    if (readMessageId != null) 'last_read_message_id': readMessageId,
  };
}

Map<String, dynamic> _lastMessagePayload({
  required String messageId,
  required String roomId,
  required String senderId,
  required String messageType,
  required DateTime createdAt,
  String? body,
  bool hasMedia = false,
  bool isHidden = false,
}) {
  return <String, dynamic>{
    'id': messageId,
    'room_id': roomId,
    'sender_id': senderId,
    'message_type': messageType,
    if (body != null) 'body': body,
    if (hasMedia) 'has_media': true,
    'is_hidden': isHidden,
    'created_at': createdAt.toIso8601String(),
  };
}

class _FakeChatRepository implements ChatRepository {
  final List<Chat> initialChats;
  final StreamController<ChatRoomEventDto> events =
      StreamController<ChatRoomEventDto>.broadcast();
  int getUserChatsCalls = 0;
  int getMessagesCalls = 0;

  /// Optional gate to hold a REST snapshot in flight while a realtime event
  /// advances the same room.
  Completer<void>? userChatsGate;

  _FakeChatRepository(this.initialChats);

  @override
  Future<Result<List<Chat>>> getUserChats({
    required String userId,
    int page = 1,
    int limit = 20,
  }) async {
    getUserChatsCalls++;
    final gate = userChatsGate;
    if (gate != null) await gate.future;
    return Result.success(List<Chat>.from(initialChats));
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
    return Result.success(const []);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

ProviderSubscription<ChatListState> _keepChatListAlive(
  ProviderContainer container,
) {
  return container.listen(chatListProvider, (_, __) {}, fireImmediately: true);
}

void main() {
  group('ChatListNotifier room-event consumer', () {
    test(
      'room.created inserts a new row and duplicate events do not create a second row',
      () async {
        final roomA = _chat(
          roomId: 'room_a',
          otherUserId: 'user_a',
          otherUsername: 'alice',
          createdAt: DateTime.utc(2026, 6, 2, 10, 0),
          updatedAt: DateTime.utc(2026, 6, 2, 10, 0),
          lastMessageAt: DateTime.utc(2026, 6, 2, 10, 0),
          unreadCount: 1,
          lastMessage: _lastMessage(
            'room_a',
            'msg_a',
            'user_a',
            DateTime.utc(2026, 6, 2, 10, 0),
          ),
        );
        final repo = _FakeChatRepository([roomA]);
        final container = ProviderContainer(
          overrides: [
            chatRepositoryProvider.overrideWithValue(repo),
            chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
            currentUserIdProvider.overrideWith((ref) => 'user_me'),
          ],
        );
        final chatListSubscription = _keepChatListAlive(container);
        addTearDown(chatListSubscription.close);
        addTearDown(container.dispose);

        final notifier = container.read(chatListProvider.notifier);
        await notifier.loadChats('user_me');

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_b',
              otherUserId: 'user_b',
              otherUsername: 'bob',
              createdAt: DateTime.utc(2026, 6, 2, 10, 5),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 5),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 5),
              unreadCount: 3,
              linkedOrderId: 'order_b',
            ),
            eventType: WebSocketEventType.roomCreated,
          ),
        );

        await Future<void>.delayed(Duration.zero);

        var state = container.read(chatListProvider);
        expect(state.chats, hasLength(2));
        expect(state.chats.first.id, 'room_b');
        expect(state.chats.first.linkedOrderId, 'order_b');
        expect(state.chats.first.roomUnreadCount, 3);
        // IDENTITY + LIFECYCLE: a room first seen over realtime carries the
        // SAME peer card as REST, so the row never renders anonymous or
        // fail-closed "unavailable".
        expect(state.chats.first.participantNames['user_b'], 'bob');
        expect(
          state.chats.first.participantAvatars['user_b'],
          'https://example.com/user_b.png',
        );
        expect(
          state.chats.first.getOtherParticipantLifecycle('user_me'),
          ContentLifecycle.active,
        );

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_b',
              otherUserId: 'user_b',
              otherUsername: 'bob',
              createdAt: DateTime.utc(2026, 6, 2, 10, 5),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 6),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 5),
              unreadCount: 4,
              linkedOrderId: 'order_b',
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );

        await Future<void>.delayed(Duration.zero);

        state = container.read(chatListProvider);
        expect(state.chats, hasLength(2));
        expect(state.chats.where((chat) => chat.id == 'room_b'), hasLength(1));
        expect(state.chats.first.id, 'room_b');
        expect(state.chats.first.roomUnreadCount, 4);
      },
    );

    test(
      'room.updated preserves position when last_message_at is unchanged, but reorders when a new message arrives',
      () async {
        final roomA = _chat(
          roomId: 'room_a',
          otherUserId: 'user_a',
          otherUsername: 'alice',
          createdAt: DateTime.utc(2026, 6, 2, 10, 0),
          updatedAt: DateTime.utc(2026, 6, 2, 10, 0),
          lastMessageAt: DateTime.utc(2026, 6, 2, 10, 10),
          unreadCount: 1,
          lastMessage: _lastMessage(
            'room_a',
            'msg_a',
            'user_a',
            DateTime.utc(2026, 6, 2, 10, 10),
          ),
        );
        final roomB = _chat(
          roomId: 'room_b',
          otherUserId: 'user_b',
          otherUsername: 'bob',
          createdAt: DateTime.utc(2026, 6, 2, 10, 0),
          updatedAt: DateTime.utc(2026, 6, 2, 10, 0),
          lastMessageAt: DateTime.utc(2026, 6, 2, 10, 5),
          unreadCount: 1,
          lastMessage: _lastMessage(
            'room_b',
            'msg_b',
            'user_b',
            DateTime.utc(2026, 6, 2, 10, 5),
          ),
        );
        final repo = _FakeChatRepository([roomA, roomB]);
        final container = ProviderContainer(
          overrides: [
            chatRepositoryProvider.overrideWithValue(repo),
            chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
            currentUserIdProvider.overrideWith((ref) => 'user_me'),
          ],
        );
        final chatListSubscription = _keepChatListAlive(container);
        addTearDown(chatListSubscription.close);
        addTearDown(container.dispose);

        final notifier = container.read(chatListProvider.notifier);
        await notifier.loadChats('user_me');

        var state = container.read(chatListProvider);
        expect(state.chats.map((chat) => chat.id), ['room_a', 'room_b']);

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_b',
              otherUserId: 'user_b',
              otherUsername: 'bob',
              createdAt: DateTime.utc(2026, 6, 2, 10, 0),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 7),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 5),
              unreadCount: 0,
              lastMessage: _lastMessagePayload(
                messageId: 'msg_b',
                roomId: 'room_b',
                senderId: 'user_b',
                messageType: 'text',
                createdAt: DateTime.utc(2026, 6, 2, 10, 5),
                body: 'read-state only',
              ),
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );

        await Future<void>.delayed(Duration.zero);

        state = container.read(chatListProvider);
        expect(state.chats.map((chat) => chat.id), ['room_a', 'room_b']);
        expect(state.chats.last.roomUnreadCount, 0);

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_b',
              otherUserId: 'user_b',
              otherUsername: 'bob',
              createdAt: DateTime.utc(2026, 6, 2, 10, 0),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 11),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 11),
              unreadCount: 1,
              lastMessage: _lastMessagePayload(
                messageId: 'msg_b2',
                roomId: 'room_b',
                senderId: 'user_b',
                messageType: 'text',
                createdAt: DateTime.utc(2026, 6, 2, 10, 11),
                body: 'new message',
              ),
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );

        await Future<void>.delayed(Duration.zero);

        state = container.read(chatListProvider);
        expect(state.chats.map((chat) => chat.id), ['room_b', 'room_a']);
        expect(state.chats.first.roomUnreadCount, 1);
      },
    );

    test(
      'created room with null last_message and hidden tombstone room.updated are handled safely',
      () async {
        final roomA = _chat(
          roomId: 'room_a',
          otherUserId: 'user_a',
          otherUsername: 'alice',
          createdAt: DateTime.utc(2026, 6, 2, 10, 0),
          updatedAt: DateTime.utc(2026, 6, 2, 10, 0),
          lastMessageAt: DateTime.utc(2026, 6, 2, 10, 0),
          unreadCount: 1,
        );
        final repo = _FakeChatRepository([roomA]);
        final container = ProviderContainer(
          overrides: [
            chatRepositoryProvider.overrideWithValue(repo),
            chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
            currentUserIdProvider.overrideWith((ref) => 'user_me'),
          ],
        );
        final chatListSubscription = _keepChatListAlive(container);
        addTearDown(chatListSubscription.close);
        addTearDown(container.dispose);

        final notifier = container.read(chatListProvider.notifier);
        await notifier.loadChats('user_me');

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_new',
              otherUserId: 'user_new',
              otherUsername: 'newbie',
              createdAt: DateTime.utc(2026, 6, 2, 10, 1),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 1),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 1),
              unreadCount: 0,
            ),
            eventType: WebSocketEventType.roomCreated,
          ),
        );

        await Future<void>.delayed(Duration.zero);

        var state = container.read(chatListProvider);
        expect(state.chats.any((chat) => chat.id == 'room_new'), isTrue);
        final createdRoom = state.chats.firstWhere(
          (chat) => chat.id == 'room_new',
        );
        expect(createdRoom.lastMessage, isNull);

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_a',
              otherUserId: 'user_a',
              otherUsername: 'alice',
              createdAt: DateTime.utc(2026, 6, 2, 10, 0),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 2),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 2),
              unreadCount: 1,
              lastMessage: _lastMessagePayload(
                messageId: 'msg_hidden',
                roomId: 'room_a',
                senderId: 'user_a',
                messageType: 'text',
                createdAt: DateTime.utc(2026, 6, 2, 10, 2),
                isHidden: true,
              ),
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );

        await Future<void>.delayed(Duration.zero);

        state = container.read(chatListProvider);
        final hiddenRoom = state.chats.firstWhere(
          (chat) => chat.id == 'room_a',
        );
        expect(hiddenRoom.lastMessage, isNotNull);
        expect(hiddenRoom.lastMessage!.isHidden, isTrue);
        expect(hiddenRoom.lastMessage!.content, isEmpty);
        expect(hiddenRoom.lastMessage!.mediaUrls, isEmpty);
      },
    );

    test(
      'REST refresh still replaces the list snapshot and malformed stream errors do not mutate state',
      () async {
        final roomA = _chat(
          roomId: 'room_a',
          otherUserId: 'user_a',
          otherUsername: 'alice',
          createdAt: DateTime.utc(2026, 6, 2, 10, 0),
          updatedAt: DateTime.utc(2026, 6, 2, 10, 0),
          lastMessageAt: DateTime.utc(2026, 6, 2, 10, 0),
          unreadCount: 1,
        );
        final roomB = _chat(
          roomId: 'room_b',
          otherUserId: 'user_b',
          otherUsername: 'bob',
          createdAt: DateTime.utc(2026, 6, 2, 10, 5),
          updatedAt: DateTime.utc(2026, 6, 2, 10, 5),
          lastMessageAt: DateTime.utc(2026, 6, 2, 10, 5),
          unreadCount: 2,
        );
        final repo = _FakeChatRepository([roomA]);
        final container = ProviderContainer(
          overrides: [
            chatRepositoryProvider.overrideWithValue(repo),
            chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
            currentUserIdProvider.overrideWith((ref) => 'user_me'),
          ],
        );
        final chatListSubscription = _keepChatListAlive(container);
        addTearDown(chatListSubscription.close);
        addTearDown(container.dispose);

        final notifier = container.read(chatListProvider.notifier);
        await notifier.loadChats('user_me');

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_b',
              otherUserId: 'user_b',
              otherUsername: 'bob',
              createdAt: DateTime.utc(2026, 6, 2, 10, 5),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 6),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 6),
              unreadCount: 2,
            ),
            eventType: WebSocketEventType.roomCreated,
          ),
        );

        await Future<void>.delayed(Duration.zero);

        var state = container.read(chatListProvider);
        expect(state.chats, hasLength(2));

        repo.initialChats
          ..clear()
          ..add(roomA);
        repo.initialChats.add(roomB);
        await notifier.loadChats('user_me');

        state = container.read(chatListProvider);
        expect(state.chats, hasLength(2));
        expect(state.chats.map((chat) => chat.id), ['room_b', 'room_a']);

        final before = state.chats;
        repo.events.addError(StateError('malformed room frame'));
        await Future<void>.delayed(Duration.zero);

        state = container.read(chatListProvider);
        expect(state.chats, before);
      },
    );

    test('room event for the open room re-reads REST, other rooms leave the '
        'thread untouched', () async {
      // CANONICAL (P1-A): an open thread listens to `chat.room.updated` for
      // ITS OWN room and re-reads the message list over REST. It never
      // patches state from the event body, and events for other rooms are
      // ignored outright.
      final roomA = _chat(
        roomId: 'room_a',
        otherUserId: 'user_a',
        otherUsername: 'alice',
        createdAt: DateTime.utc(2026, 6, 2, 10, 0),
        updatedAt: DateTime.utc(2026, 6, 2, 10, 0),
        lastMessageAt: DateTime.utc(2026, 6, 2, 10, 0),
        unreadCount: 1,
      );
      final repo = _FakeChatRepository([roomA]);
      final container = ProviderContainer(
        overrides: [
          chatRepositoryProvider.overrideWithValue(repo),
          chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
          currentUserIdProvider.overrideWith((ref) => 'user_me'),
        ],
      );
      final chatListSubscription = _keepChatListAlive(container);
      final detailSubscription = container.listen(
        chatDetailProvider('room_a'),
        (_, __) {},
      );
      addTearDown(chatListSubscription.close);
      addTearDown(detailSubscription.close);
      addTearDown(container.dispose);

      final listNotifier = container.read(chatListProvider.notifier);
      await listNotifier.loadChats('user_me');

      expect(container.read(chatDetailProvider('room_a')).messages, isEmpty);

      // Another room's event must not trigger a re-read for this thread.
      repo.events.add(
        ChatRoomEventDto.fromJson(
          _roomEventPayload(
            roomId: 'room_b',
            otherUserId: 'user_b',
            otherUsername: 'bob',
            createdAt: DateTime.utc(2026, 6, 2, 10, 0),
            updatedAt: DateTime.utc(2026, 6, 2, 10, 1),
            lastMessageAt: DateTime.utc(2026, 6, 2, 10, 1),
            unreadCount: 3,
          ),
          eventType: WebSocketEventType.roomUpdated,
        ),
      );

      await pumpEventQueue();

      expect(repo.getMessagesCalls, 0);
      expect(container.read(chatDetailProvider('room_a')).messages, isEmpty);

      // The open room's event drives exactly one canonical REST re-read.
      repo.events.add(
        ChatRoomEventDto.fromJson(
          _roomEventPayload(
            roomId: 'room_a',
            otherUserId: 'user_a',
            otherUsername: 'alice',
            createdAt: DateTime.utc(2026, 6, 2, 10, 0),
            updatedAt: DateTime.utc(2026, 6, 2, 10, 2),
            lastMessageAt: DateTime.utc(2026, 6, 2, 10, 2),
            unreadCount: 0,
          ),
          eventType: WebSocketEventType.roomUpdated,
        ),
      );

      await pumpEventQueue();

      expect(repo.getMessagesCalls, 1);
      expect(container.read(chatDetailProvider('room_a')).messages, isEmpty);
    });

    test(
      'WS media-only last message keeps the has_media signal on the list row',
      () async {
        final repo = _FakeChatRepository(const []);
        final container = ProviderContainer(
          overrides: [
            chatRepositoryProvider.overrideWithValue(repo),
            chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
            currentUserIdProvider.overrideWith((ref) => 'user_me'),
          ],
        );
        final chatListSubscription = _keepChatListAlive(container);
        addTearDown(chatListSubscription.close);
        addTearDown(container.dispose);

        final notifier = container.read(chatListProvider.notifier);
        await notifier.loadChats('user_me');

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_media',
              otherUserId: 'user_media',
              otherUsername: 'media',
              createdAt: DateTime.utc(2026, 6, 2, 10, 0),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 1),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 1),
              unreadCount: 1,
              lastMessage: _lastMessagePayload(
                messageId: 'msg_media',
                roomId: 'room_media',
                senderId: 'user_media',
                messageType: 'text',
                createdAt: DateTime.utc(2026, 6, 2, 10, 1),
                hasMedia: true,
              ),
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );

        await pumpEventQueue();

        final row = container.read(chatListProvider).chats.single;
        expect(row.lastMessage, isNotNull);
        expect(row.lastMessage!.hasMedia, isTrue);
        expect(row.lastMessage!.content, isEmpty);
        expect(row.lastMessage!.type, MessageType.text);
      },
    );

    test(
      'server read cursor prevents a late same-content frame from resurrecting unread',
      () async {
        final room = _chat(
          roomId: 'room_a',
          otherUserId: 'user_a',
          otherUsername: 'alice',
          createdAt: DateTime.utc(2026, 6, 2, 10, 0),
          updatedAt: DateTime.utc(2026, 6, 2, 10, 5),
          lastMessageAt: DateTime.utc(2026, 6, 2, 10, 5),
          unreadCount: 4,
          lastMessage: _lastMessage(
            'room_a',
            'msg_read',
            'user_a',
            DateTime.utc(2026, 6, 2, 10, 5),
          ),
        );
        final repo = _FakeChatRepository([room]);
        final container = ProviderContainer(
          overrides: [
            chatRepositoryProvider.overrideWithValue(repo),
            chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
            currentUserIdProvider.overrideWith((ref) => 'user_me'),
          ],
        );
        final chatListSubscription = _keepChatListAlive(container);
        addTearDown(chatListSubscription.close);
        addTearDown(container.dispose);

        await container.read(chatListProvider.notifier).loadChats('user_me');
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          4,
        );

        // Canonical read event: server cursor at 10:10 covers msg_read.
        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_a',
              otherUserId: 'user_a',
              otherUsername: 'alice',
              createdAt: DateTime.utc(2026, 6, 2, 10, 0),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 5),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 5),
              unreadCount: 0,
              readAt: DateTime.utc(2026, 6, 2, 10, 10),
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );
        await pumpEventQueue();
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          0,
        );

        // Late duplicate message frame for the same content. It must not
        // resurrect unread after the confirmed read cursor.
        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_a',
              otherUserId: 'user_a',
              otherUsername: 'alice',
              createdAt: DateTime.utc(2026, 6, 2, 10, 0),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 5),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 5),
              unreadCount: 1,
              lastMessage: _lastMessagePayload(
                messageId: 'msg_read',
                roomId: 'room_a',
                senderId: 'user_a',
                messageType: 'text',
                createdAt: DateTime.utc(2026, 6, 2, 10, 5),
                body: 'old read content',
              ),
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );
        await pumpEventQueue();
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          0,
        );

        // Genuinely newer content after the cursor is still unread.
        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_a',
              otherUserId: 'user_a',
              otherUsername: 'alice',
              createdAt: DateTime.utc(2026, 6, 2, 10, 0),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 20),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 20),
              unreadCount: 1,
              lastMessage: _lastMessagePayload(
                messageId: 'msg_new',
                roomId: 'room_a',
                senderId: 'user_a',
                messageType: 'text',
                createdAt: DateTime.utc(2026, 6, 2, 10, 20),
                body: 'new',
              ),
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );
        await pumpEventQueue();
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          1,
        );
      },
    );

    test(
      'partial read receipt keeps newer unread while a late old frame is inert',
      () async {
        final room = _chat(
          roomId: 'room_a',
          otherUserId: 'user_a',
          otherUsername: 'alice',
          createdAt: DateTime.utc(2026, 6, 2, 10, 0),
          updatedAt: DateTime.utc(2026, 6, 2, 10, 5),
          lastMessageAt: DateTime.utc(2026, 6, 2, 10, 5),
          unreadCount: 4,
          lastMessage: _lastMessage(
            'room_a',
            'msg_displayed',
            'user_a',
            DateTime.utc(2026, 6, 2, 10, 5),
          ),
        );
        final repo = _FakeChatRepository([room]);
        final container = ProviderContainer(
          overrides: [
            chatRepositoryProvider.overrideWithValue(repo),
            chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
            currentUserIdProvider.overrideWith((ref) => 'user_me'),
          ],
        );
        final chatListSubscription = _keepChatListAlive(container);
        addTearDown(chatListSubscription.close);
        addTearDown(container.dispose);

        final list = container.read(chatListProvider.notifier);
        await list.loadChats('user_me');

        // Displayed page ends at 10:05; a newer message arrived after it.
        list.applyReadReceipt(
          ChatReadReceipt(
            roomId: 'room_a',
            unreadCount: 1,
            lastReadAt: DateTime.utc(2026, 6, 2, 10, 5),
            lastReadMessageId: 'msg_displayed',
          ),
          viewerId: 'user_me',
        );
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          1,
        );

        // A late response from an older read must not regress the newer receipt.
        list.applyReadReceipt(
          ChatReadReceipt(
            roomId: 'room_a',
            unreadCount: 3,
            lastReadAt: DateTime.utc(2026, 6, 2, 10, 4),
            lastReadMessageId: 'msg_older',
          ),
          viewerId: 'user_me',
        );
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          1,
        );

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_a',
              otherUserId: 'user_a',
              otherUsername: 'alice',
              createdAt: DateTime.utc(2026, 6, 2, 10, 0),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 5),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 5),
              unreadCount: 1,
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );
        await pumpEventQueue();
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          1,
          reason: 'late old frame must preserve the newer unread floor',
        );

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_a',
              otherUserId: 'user_a',
              otherUsername: 'alice',
              createdAt: DateTime.utc(2026, 6, 2, 10, 0),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 20),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 20),
              unreadCount: 2,
              lastMessage: _lastMessagePayload(
                messageId: 'msg_new',
                roomId: 'room_a',
                senderId: 'user_a',
                messageType: 'text',
                createdAt: DateTime.utc(2026, 6, 2, 10, 20),
                body: 'new',
              ),
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );
        await pumpEventQueue();
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          2,
        );
      },
    );

    test(
      'a stale read receipt for M never erases unread for a newer known message N',
      () async {
        final room = _chat(
          roomId: 'room_a',
          otherUserId: 'user_a',
          otherUsername: 'alice',
          createdAt: DateTime.utc(2026, 6, 2, 10, 0),
          updatedAt: DateTime.utc(2026, 6, 2, 10, 20),
          lastMessageAt: DateTime.utc(2026, 6, 2, 10, 20),
          unreadCount: 1,
          lastMessage: _lastMessage(
            'room_a',
            'msg_n',
            'user_a',
            DateTime.utc(2026, 6, 2, 10, 20),
          ),
        );
        final repo = _FakeChatRepository([room]);
        final container = ProviderContainer(
          overrides: [
            chatRepositoryProvider.overrideWithValue(repo),
            chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
            currentUserIdProvider.overrideWith((ref) => 'user_me'),
          ],
        );
        final chatListSubscription = _keepChatListAlive(container);
        addTearDown(chatListSubscription.close);
        addTearDown(container.dispose);

        final list = container.read(chatListProvider.notifier);
        await list.loadChats('user_me');

        // Receipt for M (10:05) arrives AFTER message N (10:20) is known.
        // Its zero count must not erase N's unread.
        list.applyReadReceipt(
          ChatReadReceipt(
            roomId: 'room_a',
            unreadCount: 0,
            lastReadAt: _readM,
            lastReadMessageId: 'msg_m',
          ),
          viewerId: 'user_me',
        );
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          1,
          reason: 'newer unseen message N must stay unread',
        );

        // An even older receipt is inert (boundary order, not arrival order).
        list.applyReadReceipt(
          ChatReadReceipt(
            roomId: 'room_a',
            unreadCount: 0,
            lastReadAt: _readOlder,
            lastReadMessageId: 'msg_older',
          ),
          viewerId: 'user_me',
        );
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          1,
        );
      },
    );

    test(
      'timestamp tie is resolved by the canonical boundary identity',
      () async {
        final at = DateTime.utc(2026, 6, 2, 10, 5);
        final room = _chat(
          roomId: 'room_a',
          otherUserId: 'user_a',
          otherUsername: 'alice',
          createdAt: DateTime.utc(2026, 6, 2, 10, 0),
          updatedAt: at,
          lastMessageAt: at,
          unreadCount: 1,
          lastMessage: _lastMessage('room_a', 'msg_b', 'user_a', at),
        );
        final repo = _FakeChatRepository([room]);
        final container = ProviderContainer(
          overrides: [
            chatRepositoryProvider.overrideWithValue(repo),
            chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
            currentUserIdProvider.overrideWith((ref) => 'user_me'),
          ],
        );
        final chatListSubscription = _keepChatListAlive(container);
        addTearDown(chatListSubscription.close);
        addTearDown(container.dispose);

        final list = container.read(chatListProvider.notifier);
        await list.loadChats('user_me');

        // Same timestamp, boundary id msg_a < the known message msg_b:
        // msg_b was NOT displayed and must stay unread.
        list.applyReadReceipt(
          ChatReadReceipt(
            roomId: 'room_a',
            unreadCount: 0,
            lastReadAt: at,
            lastReadMessageId: 'msg_a',
          ),
          viewerId: 'user_me',
        );
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          1,
          reason: 'a same-timestamp message after the boundary stays unread',
        );

        // Advancing to msg_b covers the known content.
        list.applyReadReceipt(
          ChatReadReceipt(
            roomId: 'room_a',
            unreadCount: 0,
            lastReadAt: at,
            lastReadMessageId: 'msg_b',
          ),
          viewerId: 'user_me',
        );
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          0,
        );
      },
    );

    test(
      'database-precision read event converges without a false stale drop',
      () async {
        final precise = DateTime.parse('2026-06-02T10:05:00.123456Z');
        final repo = _FakeChatRepository(const []);
        final container = ProviderContainer(
          overrides: [
            chatRepositoryProvider.overrideWithValue(repo),
            chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
            currentUserIdProvider.overrideWith((ref) => 'user_me'),
          ],
        );
        final chatListSubscription = _keepChatListAlive(container);
        addTearDown(chatListSubscription.close);
        addTearDown(container.dispose);

        await container.read(chatListProvider.notifier).loadChats('user_me');

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_a',
              otherUserId: 'user_a',
              otherUsername: 'alice',
              createdAt: DateTime.utc(2026, 6, 2, 10, 0),
              updatedAt: precise,
              lastMessageAt: precise,
              unreadCount: 1,
              lastMessage: _lastMessagePayload(
                messageId: 'msg_precise',
                roomId: 'room_a',
                senderId: 'user_a',
                messageType: 'text',
                createdAt: precise,
                body: 'same microsecond',
              ),
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );
        await pumpEventQueue();
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          1,
        );

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_a',
              otherUserId: 'user_a',
              otherUsername: 'alice',
              createdAt: DateTime.utc(2026, 6, 2, 10, 0),
              updatedAt: precise,
              lastMessageAt: precise,
              unreadCount: 0,
              readAt: precise,
              readMessageId: 'msg_precise',
              lastMessage: _lastMessagePayload(
                messageId: 'msg_precise',
                roomId: 'room_a',
                senderId: 'user_a',
                messageType: 'text',
                createdAt: precise,
                body: 'same microsecond',
              ),
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );
        await pumpEventQueue();
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          0,
          reason: 'the read event for the same microsecond must not be stale',
        );
      },
    );

    test('late out-of-order room event never regresses the row', () async {
      final room = _chat(
        roomId: 'room_a',
        otherUserId: 'user_a',
        otherUsername: 'alice',
        createdAt: DateTime.utc(2026, 6, 2, 10, 0),
        updatedAt: DateTime.utc(2026, 6, 2, 10, 11),
        lastMessageAt: DateTime.utc(2026, 6, 2, 10, 11),
        unreadCount: 4,
        lastMessage: _lastMessage(
          'room_a',
          'msg_new',
          'user_a',
          DateTime.utc(2026, 6, 2, 10, 11),
        ),
      );
      final repo = _FakeChatRepository([room]);
      final container = ProviderContainer(
        overrides: [
          chatRepositoryProvider.overrideWithValue(repo),
          chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
          currentUserIdProvider.overrideWith((ref) => 'user_me'),
        ],
      );
      final chatListSubscription = _keepChatListAlive(container);
      addTearDown(chatListSubscription.close);
      addTearDown(container.dispose);

      await container.read(chatListProvider.notifier).loadChats('user_me');
      expect(container.read(chatListProvider).chats.single.roomUnreadCount, 4);

      // A late frame from the older state (10:05, unread 1) must be inert.
      repo.events.add(
        ChatRoomEventDto.fromJson(
          _roomEventPayload(
            roomId: 'room_a',
            otherUserId: 'user_a',
            otherUsername: 'alice',
            createdAt: DateTime.utc(2026, 6, 2, 10, 0),
            updatedAt: DateTime.utc(2026, 6, 2, 10, 5),
            lastMessageAt: DateTime.utc(2026, 6, 2, 10, 5),
            unreadCount: 1,
            lastMessage: _lastMessagePayload(
              messageId: 'msg_old',
              roomId: 'room_a',
              senderId: 'user_a',
              messageType: 'text',
              createdAt: DateTime.utc(2026, 6, 2, 10, 5),
              body: 'stale',
            ),
          ),
          eventType: WebSocketEventType.roomUpdated,
        ),
      );

      await pumpEventQueue();

      final row = container.read(chatListProvider).chats.single;
      expect(row.roomUnreadCount, 4);
      expect(row.lastMessage!.id, 'msg_new');
      expect(row.lastMessage!.createdAt, DateTime.utc(2026, 6, 2, 10, 11));
    });

    test(
      'stale REST response cannot overwrite a realtime-advanced room',
      () async {
        final room = _chat(
          roomId: 'room_a',
          otherUserId: 'user_a',
          otherUsername: 'alice',
          createdAt: DateTime.utc(2026, 6, 2, 10, 0),
          updatedAt: DateTime.utc(2026, 6, 2, 10, 1),
          lastMessageAt: DateTime.utc(2026, 6, 2, 10, 1),
          unreadCount: 1,
          lastMessage: _lastMessage(
            'room_a',
            'msg_old',
            'user_a',
            DateTime.utc(2026, 6, 2, 10, 1),
          ),
        );
        final repo = _FakeChatRepository([room]);
        final container = ProviderContainer(
          overrides: [
            chatRepositoryProvider.overrideWithValue(repo),
            chatRoomEventsProvider.overrideWith((ref) => repo.events.stream),
            currentUserIdProvider.overrideWith((ref) => 'user_me'),
          ],
        );
        final chatListSubscription = _keepChatListAlive(container);
        addTearDown(chatListSubscription.close);
        addTearDown(container.dispose);

        final notifier = container.read(chatListProvider.notifier);
        await notifier.loadChats('user_me');

        // Start a REST request, then let a newer event arrive before it returns.
        repo.userChatsGate = Completer<void>();
        final pendingLoad = notifier.loadChats('user_me', isRefresh: true);

        repo.events.add(
          ChatRoomEventDto.fromJson(
            _roomEventPayload(
              roomId: 'room_a',
              otherUserId: 'user_a',
              otherUsername: 'alice',
              createdAt: DateTime.utc(2026, 6, 2, 10, 0),
              updatedAt: DateTime.utc(2026, 6, 2, 10, 11),
              lastMessageAt: DateTime.utc(2026, 6, 2, 10, 11),
              unreadCount: 4,
              lastMessage: _lastMessagePayload(
                messageId: 'msg_new',
                roomId: 'room_a',
                senderId: 'user_a',
                messageType: 'text',
                createdAt: DateTime.utc(2026, 6, 2, 10, 11),
                body: 'newer',
              ),
            ),
            eventType: WebSocketEventType.roomUpdated,
          ),
        );
        await pumpEventQueue();
        expect(
          container.read(chatListProvider).chats.single.roomUnreadCount,
          4,
        );

        // The stale REST snapshot (10:01 / unread 1) completes afterwards.
        repo.userChatsGate!.complete();
        await pendingLoad;
        await pumpEventQueue();

        final row = container.read(chatListProvider).chats.single;
        expect(row.roomUnreadCount, 4);
        expect(row.lastMessage!.id, 'msg_new');
        expect(row.lastMessage!.createdAt, DateTime.utc(2026, 6, 2, 10, 11));
      },
    );
  });
}
