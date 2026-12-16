// CHAT LIST ACCOUNT ISOLATION (I-05).
//
// The canonical accounting rule: the authenticated user id is the ONLY account
// authority. A Chat List state, an in-flight REST response, a read receipt and
// a realtime frame all belong to the account that started them. Once the auth
// identity changes, prior-account work is inert — it can never populate, merge,
// or zero the new account's list.
//
// These tests drive the REAL ChatList provider with a mutable authenticated
// account and deferred responses, so the ordering is deterministic.

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_room_event_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart'
    show WebSocketEventType;
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

const _accountA = '00000000-0000-0000-0000-00000000000a';
const _accountB = '00000000-0000-0000-0000-00000000000b';
const _peerA = '00000000-0000-0000-0000-0000000000a1';
const _peerB = '00000000-0000-0000-0000-0000000000b1';

class _AccountNotifier extends Notifier<String> {
  @override
  String build() => _accountA;

  void set(String value) => state = value;
}

final _accountProvider = NotifierProvider<_AccountNotifier, String>(
  _AccountNotifier.new,
);

Chat _chat(String roomId, {String peer = _peerA, int unread = 0}) => Chat(
  id: roomId,
  type: ChatType.private,
  participantIds: [peer],
  participantNames: {peer: 'Peer $peer'},
  participantAvatars: {peer: null},
  participantLifecycles: const {},
  createdAt: DateTime.utc(2026, 6, 1),
  unreadCount: unread,
);

class _AccountChatRepo extends Fake implements ChatRepository {
  final Map<String, List<Chat>> chatsByUser = {};
  final Map<String, Completer<Result<List<Chat>>>> gates = {};
  final Set<String> failingUsers = {};
  final List<String> requestedUserIds = [];
  Completer<Result<DirectMessageSendResult>>? directSendGate;

  @override
  Future<Result<DirectMessageSendResult>> sendDirectMessage({
    required String otherUserId,
    required String senderId,
    required String senderName,
    required String content,
    MessageType type = MessageType.text,
    List<String> mediaAssetIds = const [],
    ChatResourceOccurrenceRequest? resourceOccurrence,
    String? idempotencyKey,
  }) async {
    final gate = directSendGate;
    if (gate == null) return Result.error('direct send not configured');
    return gate.future;
  }

  @override
  Future<Result<List<Chat>>> getUserChats({
    required String userId,
    int page = 1,
    int limit = 20,
  }) async {
    requestedUserIds.add(userId);
    final gate = gates[userId];
    if (gate != null) return gate.future;
    if (failingUsers.contains(userId)) {
      return Result.error('load failed for $userId');
    }
    return Result.success(chatsByUser[userId] ?? const []);
  }

  @override
  Future<Result<Chat>> getOrCreateChat({
    required List<String> participantIds,
  }) async => Result.error('not used');
}

class _Harness {
  _Harness(this.container, this.events, this.chatListSub, this.unreadSub);

  final ProviderContainer container;
  final StreamController<ChatRoomEventDto> events;
  final ProviderSubscription<ChatListState> chatListSub;
  final ProviderSubscription<int> unreadSub;

  ChatListState get list => container.read(chatListProvider);
  int get unread => container.read(totalUnreadCountProvider);

  void switchTo(String accountId) {
    container.read(_accountProvider.notifier).set(accountId);
    // Force the same read the UI does on the next frame, so the auth-scoped
    // rebuild is deterministic in this unit-test scope.
    container.read(chatListProvider);
  }

  void dispose() {
    chatListSub.close();
    unreadSub.close();
    container.dispose();
    events.close();
  }
}

_Harness _harness(_AccountChatRepo repo) {
  final events = StreamController<ChatRoomEventDto>.broadcast();
  final container = ProviderContainer(
    overrides: [
      chatRepositoryProvider.overrideWithValue(repo),
      chatRoomEventsProvider.overrideWith((ref) => events.stream),
      currentUserIdProvider.overrideWith((ref) => ref.watch(_accountProvider)),
      // The badge authority is the server projection. This test double mirrors
      // the account-scoped room state (the notifier is already isolated by
      // account), so logout/switch assertions stay meaningful.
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
    ],
  );
  final chatListSub = container.listen(
    chatListProvider,
    (_, _) {},
    fireImmediately: true,
  );
  final unreadSub = container.listen(
    totalUnreadCountProvider,
    (_, _) {},
    fireImmediately: true,
  );
  return _Harness(container, events, chatListSub, unreadSub);
}

Future<void> _settle([int ticks = 20]) async {
  for (var i = 0; i < ticks; i++) {
    await Future<void>.delayed(Duration.zero);
  }
}

ChatRoomEventDto _roomEvent({
  required String viewer,
  required String roomId,
  required String peer,
  int unread = 1,
}) => ChatRoomEventDto.fromJson(
  {
    'room_id': roomId,
    'room_type': 'direct',
    'other_user_id': peer,
    'other_user': {
      'id': peer,
      'username': 'Peer $peer',
      'avatar_url': null,
      'lifecycle': 'active',
    },
    'unread_count': unread,
    'created_at': '2026-06-02T10:00:00.000Z',
    'updated_at': '2026-06-02T10:05:00.000Z',
    'last_message_at': '2026-06-02T10:04:00.000Z',
  },
  eventType: WebSocketEventType.roomUpdated,
  viewerUserId: viewer,
);

void main() {
  group('ACCOUNT ISOLATION — Chat List state', () {
    test('A loads only A data and is bound to A identity', () async {
      final repo = _AccountChatRepo()
        ..chatsByUser[_accountA] = [_chat('room_a', unread: 3)];
      final h = _harness(repo);
      addTearDown(h.dispose);

      await h.container.read(chatListProvider.notifier).loadChats(_accountA);

      expect(h.list.accountId, _accountA);
      expect(h.list.chats.map((c) => c.id), ['room_a']);
      expect(h.unread, 3);
    });

    test(
      'logout clears A rows and unread synchronously with auth identity',
      () async {
        final repo = _AccountChatRepo()
          ..chatsByUser[_accountA] = [_chat('room_a', unread: 5)];
        final h = _harness(repo);
        addTearDown(h.dispose);

        await h.container.read(chatListProvider.notifier).loadChats(_accountA);
        expect(h.list.chats, hasLength(1));

        h.switchTo('');

        expect(h.list.accountId, '');
        expect(h.list.chats, isEmpty);
        expect(h.unread, 0);
      },
    );

    test('B login shows only B data, never A rows', () async {
      final repo = _AccountChatRepo()
        ..chatsByUser[_accountA] = [_chat('room_a', unread: 5)]
        ..chatsByUser[_accountB] = [_chat('room_b', peer: _peerB, unread: 2)];
      final h = _harness(repo);
      addTearDown(h.dispose);

      await h.container.read(chatListProvider.notifier).loadChats(_accountA);
      h.switchTo(_accountB);
      expect(h.list.chats, isEmpty, reason: 'A state must die on switch');

      await h.container.read(chatListProvider.notifier).loadChats(_accountB);

      expect(h.list.accountId, _accountB);
      expect(h.list.chats.map((c) => c.id), ['room_b']);
      expect(h.unread, 2);
    });

    test('late A Chat List response cannot overwrite B state', () async {
      final repo = _AccountChatRepo()
        ..chatsByUser[_accountA] = [_chat('room_a', unread: 9)]
        ..chatsByUser[_accountB] = [_chat('room_b', peer: _peerB, unread: 1)];
      repo.gates[_accountA] = Completer<Result<List<Chat>>>();
      repo.gates[_accountB] = Completer<Result<List<Chat>>>();

      final h = _harness(repo);
      addTearDown(h.dispose);

      final notifier = h.container.read(chatListProvider.notifier);
      final loadA = notifier.loadChats(_accountA);
      await _settle(2);

      h.switchTo(_accountB);
      final loadB = notifier.loadChats(_accountB);
      await _settle(2);

      // A response arrives while B is the active account.
      repo.gates[_accountA]!.complete(
        Result.success([_chat('room_a', unread: 9)]),
      );
      await loadA;
      await _settle();

      expect(h.list.accountId, _accountB);
      expect(h.list.chats, isEmpty, reason: 'late A rows must be inert');

      repo.gates[_accountB]!.complete(
        Result.success([_chat('room_b', peer: _peerB, unread: 1)]),
      );
      await loadB;
      await _settle();

      expect(h.list.accountId, _accountB);
      expect(h.list.chats.map((c) => c.id), ['room_b']);
      expect(h.unread, 1);
    });

    test('logout while A request is in flight stays empty', () async {
      final repo = _AccountChatRepo()
        ..chatsByUser[_accountA] = [_chat('room_a', unread: 4)];
      repo.gates[_accountA] = Completer<Result<List<Chat>>>();
      final h = _harness(repo);
      addTearDown(h.dispose);

      final loadA = h.container
          .read(chatListProvider.notifier)
          .loadChats(_accountA);
      await _settle(2);

      h.switchTo('');
      repo.gates[_accountA]!.complete(
        Result.success([_chat('room_a', unread: 4)]),
      );
      await loadA;
      await _settle();

      expect(h.list.accountId, '');
      expect(h.list.chats, isEmpty);
      expect(h.unread, 0);
    });

    test('A → B → A never reuses the old A rows', () async {
      final repo = _AccountChatRepo()
        ..chatsByUser[_accountA] = [_chat('room_a_old', unread: 7)]
        ..chatsByUser[_accountB] = [_chat('room_b', peer: _peerB)];
      final h = _harness(repo);
      addTearDown(h.dispose);

      final notifier = h.container.read(chatListProvider.notifier);
      await notifier.loadChats(_accountA);
      expect(h.list.chats.map((c) => c.id), ['room_a_old']);

      h.switchTo(_accountB);
      await notifier.loadChats(_accountB);
      expect(h.list.chats.map((c) => c.id), ['room_b']);

      // Same account identity comes back, but the previous snapshot was
      // destroyed; only the fresh server read may populate the list.
      h.switchTo(_accountA);
      expect(h.list.chats, isEmpty);

      repo.chatsByUser[_accountA] = [_chat('room_a_fresh')];
      await notifier.loadChats(_accountA);
      expect(h.list.chats.map((c) => c.id), ['room_a_fresh']);
      expect(h.list.chats.map((c) => c.id), isNot(contains('room_a_old')));
    });

    test('B load failure never exposes A rows or A unread', () async {
      final repo = _AccountChatRepo()
        ..chatsByUser[_accountA] = [_chat('room_a', unread: 6)]
        ..failingUsers.add(_accountB);
      final h = _harness(repo);
      addTearDown(h.dispose);

      await h.container.read(chatListProvider.notifier).loadChats(_accountA);
      h.switchTo(_accountB);

      await h.container.read(chatListProvider.notifier).loadChats(_accountB);

      expect(h.list.accountId, _accountB);
      expect(h.list.chats, isEmpty);
      expect(h.list.hasError, isTrue);
      expect(h.unread, 0);
    });
  });

  group('ACCOUNT ISOLATION — realtime and read receipts', () {
    test('late A room event cannot mutate B list; B event still can', () async {
      final repo = _AccountChatRepo()
        ..chatsByUser[_accountB] = [_chat('room_b', peer: _peerB)];
      final h = _harness(repo);
      addTearDown(h.dispose);

      h.switchTo(_accountB);
      await h.container.read(chatListProvider.notifier).loadChats(_accountB);

      h.events.add(
        _roomEvent(viewer: _accountA, roomId: 'room_a_late', peer: _peerA),
      );
      await _settle();
      expect(h.list.chats.map((c) => c.id), ['room_b']);

      h.events.add(
        _roomEvent(
          viewer: _accountB,
          roomId: 'room_b_live',
          peer: _peerB,
          unread: 2,
        ),
      );
      await _settle();
      expect(
        h.list.chats.map((c) => c.id),
        containsAll(['room_b', 'room_b_live']),
      );
      expect(
        h.list.chats.firstWhere((c) => c.id == 'room_b_live').roomUnreadCount,
        2,
      );
    });

    test('A read receipt cannot clear or mutate B unread', () async {
      final repo = _AccountChatRepo()
        ..chatsByUser[_accountB] = [_chat('room_b', peer: _peerB, unread: 2)];
      final h = _harness(repo);
      addTearDown(h.dispose);

      h.switchTo(_accountB);
      await h.container.read(chatListProvider.notifier).loadChats(_accountB);
      expect(h.unread, 2);

      h.container
          .read(chatListProvider.notifier)
          .applyReadReceipt(
            ChatReadReceipt(
              roomId: 'room_a',
              unreadCount: 0,
              lastReadAt: DateTime.utc(2026, 6, 2),
            ),
            viewerId: _accountA,
          );

      expect(h.unread, 2);
      expect(h.list.chats.single.roomUnreadCount, 2);
    });

    test(
      'A direct-send response after switch cannot inject a room into B',
      () async {
        final repo = _AccountChatRepo()
          ..chatsByUser[_accountB] = [_chat('room_b', peer: _peerB)];
        repo.directSendGate = Completer<Result<DirectMessageSendResult>>();
        final h = _harness(repo);
        addTearDown(h.dispose);

        h.switchTo(_accountB);
        await h.container.read(chatListProvider.notifier).loadChats(_accountB);

        h.switchTo(_accountA);
        final detail = h.container.read(
          chatDetailProvider(ChatDetail.pendingDirectKey(_peerA)).notifier,
        );
        final send = detail.sendMessage(
          senderId: _accountA,
          senderName: 'A',
          content: 'hello from A',
        );
        await _settle(2);

        h.switchTo(_accountB);
        await h.container.read(chatListProvider.notifier).loadChats(_accountB);
        repo.directSendGate!.complete(
          Result.success(
            DirectMessageSendResult(
              message: Message(
                id: 'msg_a',
                chatId: 'room_from_a',
                senderId: _accountA,
                senderName: 'A',
                content: 'hello from A',
                createdAt: DateTime.utc(2026, 6, 2),
              ),
              chat: _chat('room_from_a'),
            ),
          ),
        );

        expect(await send, isNull, reason: 'the old session must go inert');
        expect(h.list.accountId, _accountB);
        expect(h.list.chats.map((c) => c.id), ['room_b']);
        expect(h.list.chats.map((c) => c.id), isNot(contains('room_from_a')));
      },
    );
  });
}
