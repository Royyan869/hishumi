// CHAT READ AUTHORITY & UNREAD CONVERGENCE.
//
// Owner business truth:
//   - read only after room resolved + latest messages loaded + rendered;
//   - the SERVER owns the read timestamp;
//   - a successful read converges Chat List immediately, without a WS echo;
//   - a failed read never fabricates zero.
//
// These tests exercise behavior through the real ChatDetail provider/screen
// and the real ChatList state methods. They do not assert source strings.

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:intl/date_symbol_data_local.dart';

import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_room_event_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart'
    show WebSocketEventType;
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/domains/chat/chat/presentation/screens/chat_detail_screen.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_notifier.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_providers.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_state.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/providers/block_state_provider.dart';

const _me = '00000000-0000-0000-0000-000000000001';
const _other = '00000000-0000-0000-0000-000000000002';
const _room = '00000000-0000-0000-0000-0000000000aa';
const _otherRoom = '00000000-0000-0000-0000-0000000000bb';

final _readAt = DateTime.utc(2026, 8, 1);

class _FakeChatList extends ChatList {
  _FakeChatList(this._chats);

  final List<Chat> _chats;

  @override
  ChatListState build() => ChatListState(chats: _chats);

  @override
  Future<void> loadChats(String userId, {bool isRefresh = false}) async {}
}

class _FakeNegotiationNotifier extends NegotiationNotifier {
  @override
  NegotiationState build() => const NegotiationState();
}

Chat _chat(String id, {int unread = 0}) => Chat(
  id: id,
  participantIds: const [_me, _other],
  participantNames: const {_other: 'Other'},
  participantAvatars: const {_other: null},
  participantLifecycles: const {},
  createdAt: DateTime.utc(2026, 1, 1),
  unreadCount: unread,
);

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

class _ReadRepo extends Fake implements ChatRepository {
  _ReadRepo({
    this.chat,
    this.messages = const [],
    this.chatError,
    this.messagesError,
    this.readError,
  });

  Chat? chat;
  List<Message> messages;
  String? chatError;
  String? messagesError;
  String? readError;

  final List<String> calls = [];
  int markCalls = 0;
  int getMessagesCalls = 0;
  String? lastReadMessageId;

  @override
  Future<Result<Chat>> getChatById(String chatId) async {
    calls.add('getChat');
    if (chatError != null) return Result.error(chatError!);
    return Result.success(chat ?? _chat(chatId));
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
    calls.add('getMessages');
    getMessagesCalls++;
    if (messagesError != null) return Result.error(messagesError!);
    return Result.success(messages);
  }

  @override
  Future<Result<ChatReadReceipt>> markMessagesAsRead({
    required String chatId,
    required String userId,
    List<String>? messageIds,
    String? lastMessageId,
  }) async {
    calls.add('markRead');
    markCalls++;
    lastReadMessageId = lastMessageId;
    if (readError != null) return Result.error(readError!);
    return Result.success(
      ChatReadReceipt(roomId: chatId, unreadCount: 0, lastReadAt: _readAt),
    );
  }
}

ProviderScope _scope({
  required _ReadRepo repo,
  required List<Chat> chats,
  Stream<ChatRoomEventDto>? roomEvents,
}) {
  return ProviderScope(
    overrides: [
      chatRepositoryProvider.overrideWithValue(repo),
      currentUserIdProvider.overrideWith((ref) => _me),
      chatListProvider.overrideWith(() => _FakeChatList(chats)),
      // The badge authority is the server projection. This test double mirrors
      // the committed room state so the badge assertions stay meaningful.
      chatUnreadSummaryProvider.overrideWith((ref) {
        final state = ref.watch(chatListProvider);
        return ChatUnreadSummary(
          totalUnread: state.chats.fold<int>(
            0,
            (sum, chat) => sum + chat.roomUnreadCount,
          ),
          unreadRoomCount: state.chats
              .where((chat) => chat.roomUnreadCount > 0)
              .length,
        );
      }),
      negotiationNotifierProvider.overrideWith(_FakeNegotiationNotifier.new),
      blockedUserIdsProvider.overrideWith((ref) => Stream.value(<String>{})),
      if (roomEvents != null)
        chatRoomEventsProvider.overrideWith((ref) => roomEvents),
    ],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Consumer(
        builder: (context, ref, _) {
          // Keep the canonical chat list alive across the read mutation, as
          // the app-root badge/observer does in production.
          ref.watch(chatListProvider);
          return const ChatDetailScreen(chatId: _room);
        },
      ),
    ),
  );
}

ChatRoomEventDto _roomEvent({required int unread, required DateTime at}) {
  return ChatRoomEventDto(
    eventType: WebSocketEventType.roomUpdated,
    roomId: _room,
    roomType: 'direct',
    otherUserId: _other,
    unreadCount: unread,
    createdAt: DateTime.utc(2026, 1, 1),
    updatedAt: at,
    lastMessageAt: at,
  );
}

Future<void> _settleRead(WidgetTester tester) async {
  for (var i = 0; i < 8; i++) {
    await tester.pump(const Duration(milliseconds: 50));
  }
}

void main() {
  setUpAll(() => initializeDateFormatting('id'));

  testWidgets(
    'room + messages loaded and rendered → server read is called once, no WS echo',
    (tester) async {
      final repo = _ReadRepo(
        chat: _chat(_room, unread: 4),
        messages: [_message('m1', DateTime.utc(2026, 1, 2))],
      );

      await tester.pumpWidget(
        _scope(repo: repo, chats: [_chat(_room, unread: 4)]),
      );
      await _settleRead(tester);

      expect(repo.markCalls, 1, reason: 'displayed latest page must be read');
      expect(
        repo.calls,
        containsAllInOrder(['getChat', 'getMessages', 'markRead']),
      );
      expect(
        repo.lastReadMessageId,
        'm1',
        reason: 'read boundary must be the latest rendered message id',
      );

      final container = ProviderScope.containerOf(
        tester.element(find.byType(ChatDetailScreen)),
      );
      expect(container.read(chatListProvider).chats.single.roomUnreadCount, 0);
      expect(container.read(totalUnreadCountProvider), 0);
    },
  );

  testWidgets('message load failure → no read acknowledgement', (tester) async {
    final repo = _ReadRepo(
      chat: _chat(_room, unread: 4),
      messagesError: 'messages unavailable',
    );

    await tester.pumpWidget(
      _scope(repo: repo, chats: [_chat(_room, unread: 4)]),
    );
    await _settleRead(tester);

    expect(repo.markCalls, 0);
  });

  testWidgets('room resolve failure → no read acknowledgement', (tester) async {
    final repo = _ReadRepo(chatError: 'room unavailable');

    await tester.pumpWidget(
      _scope(repo: repo, chats: [_chat(_room, unread: 4)]),
    );
    await _settleRead(tester);

    expect(repo.markCalls, 0);
  });

  testWidgets('read request failure never zeroes unread', (tester) async {
    final repo = _ReadRepo(
      chat: _chat(_room, unread: 4),
      readError: 'read unavailable',
      messages: [_message('m1', DateTime.utc(2026, 1, 2))],
    );

    await tester.pumpWidget(
      _scope(repo: repo, chats: [_chat(_room, unread: 4)]),
    );
    await _settleRead(tester);

    expect(repo.markCalls, 1);
    final container = ProviderScope.containerOf(
      tester.element(find.byType(ChatDetailScreen)),
    );
    expect(container.read(chatListProvider).chats.single.roomUnreadCount, 4);
    expect(container.read(totalUnreadCountProvider), 4);
  });

  testWidgets(
    'only the read room changes; total follows canonical room state',
    (tester) async {
      final repo = _ReadRepo(
        chat: _chat(_room, unread: 4),
        messages: [_message('m1', DateTime.utc(2026, 1, 2))],
      );

      await tester.pumpWidget(
        _scope(
          repo: repo,
          chats: [_chat(_room, unread: 4), _chat(_otherRoom, unread: 2)],
        ),
      );
      await _settleRead(tester);

      final container = ProviderScope.containerOf(
        tester.element(find.byType(ChatDetailScreen)),
      );
      final state = container.read(chatListProvider);
      expect(state.chats.firstWhere((c) => c.id == _room).roomUnreadCount, 0);
      expect(
        state.chats.firstWhere((c) => c.id == _otherRoom).roomUnreadCount,
        2,
      );
      expect(container.read(totalUnreadCountProvider), 2);
    },
  );

  test('optimistic local row is never sent as the read boundary', () async {
    final repo = _ReadRepo();
    final container = ProviderContainer(
      overrides: [
        chatRepositoryProvider.overrideWithValue(repo),
        currentUserIdProvider.overrideWith((ref) => _me),
        chatListProvider.overrideWith(
          () => _FakeChatList([_chat(_room, unread: 1)]),
        ),
      ],
    );
    addTearDown(container.dispose);
    final sub = container.listen(
      chatDetailProvider(_room),
      (_, _) {},
      fireImmediately: true,
    );
    addTearDown(sub.close);

    final notifier = container.read(chatDetailProvider(_room).notifier);
    notifier.state = ChatDetailState(
      chat: _chat(_room, unread: 1),
      messages: [
        Message(
          id: 'local_pending',
          chatId: _room,
          senderId: _me,
          senderName: 'Me',
          content: 'sending',
          type: MessageType.text,
          createdAt: DateTime.utc(2026, 8, 2),
          status: MessageStatus.sending,
        ),
        _message('m1', DateTime.utc(2026, 1, 2)),
      ],
    );

    expect(await notifier.markAsRead(_me), isTrue);
    expect(repo.lastReadMessageId, 'm1');
  });

  testWidgets(
    'incoming message is read only after its page loads and is displayed; repeat is inert',
    (tester) async {
      final events = StreamController<ChatRoomEventDto>.broadcast();
      addTearDown(events.close);
      final repo = _ReadRepo(
        chat: _chat(_room, unread: 0),
        messages: [_message('m1', DateTime.utc(2026, 1, 2))],
      );

      await tester.pumpWidget(
        _scope(repo: repo, chats: [_chat(_room)], roomEvents: events.stream),
      );
      await _settleRead(tester);
      expect(repo.markCalls, 0, reason: 'nothing unread on open');

      // A live message arrives. Its REST page must be loaded before read.
      repo.messages = [
        _message('m2', DateTime.utc(2026, 7, 1)),
        _message('m1', DateTime.utc(2026, 1, 2)),
      ];
      final callsBefore = repo.calls.length;
      events.add(_roomEvent(unread: 1, at: DateTime.utc(2026, 7, 1)));
      await _settleRead(tester);

      expect(repo.markCalls, 1, reason: 'new unread content must be read');
      expect(
        repo.lastReadMessageId,
        'm2',
        reason: 'the live read boundary is the newly rendered message',
      );
      final liveCalls = repo.calls.sublist(callsBefore);
      expect(
        liveCalls,
        containsAllInOrder(['getMessages', 'markRead']),
        reason: 'read must follow the loaded page, never precede it',
      );

      final container = ProviderScope.containerOf(
        tester.element(find.byType(ChatDetailScreen)),
      );
      expect(
        container.read(chatDetailProvider(_room)).messages.first.id,
        'm2',
        reason: 'messages must be in state before read is acknowledged',
      );

      // A duplicate/late frame for the same content is already covered by the
      // server-issued read cursor and must not issue another read.
      events.add(_roomEvent(unread: 1, at: DateTime.utc(2026, 7, 1)));
      await _settleRead(tester);
      expect(repo.markCalls, 1);
    },
  );

  testWidgets(
    'reconnect recovery failure is shown honestly and keeps the thread',
    (tester) async {
      final repo = _ReadRepo(
        chat: _chat(_room, unread: 0),
        messages: [_message('m1', DateTime.utc(2026, 1, 2))],
      );

      await tester.pumpWidget(_scope(repo: repo, chats: [_chat(_room)]));
      await _settleRead(tester);
      expect(find.text('message m1'), findsOneWidget);

      final container = ProviderScope.containerOf(
        tester.element(find.byType(ChatDetailScreen)),
      );
      repo.messagesError = 'offline';
      await container
          .read(chatDetailProvider(_room).notifier)
          .recoverAfterReconnect(_me);
      await tester.pump();
      await tester.pump();

      expect(
        find.text('Gagal menyinkronkan percakapan setelah koneksi pulih.'),
        findsOneWidget,
        reason: 'a failed recovery must not look like a synced thread',
      );
      expect(
        container.read(chatDetailProvider(_room)).messages.map((m) => m.id),
        contains('m1'),
        reason: 'last known good messages stay visible',
      );
    },
  );
}
