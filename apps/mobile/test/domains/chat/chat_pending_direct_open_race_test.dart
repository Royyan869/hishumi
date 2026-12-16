// PENDING-DIRECT OPEN RACE (I-03).
//
// Canonical contract proven here, through the REAL ChatDetail provider and the
// REAL ChatDetailScreen:
//   - opening a direct conversation resolves an EXISTING room read-only and
//     loads its canonical page; it never creates a room;
//   - a missing room stays pending, and the FIRST ACCEPTED SEND is the only
//     act that persists the conversation (atomic server-side);
//   - an UNLOADED thread never renders the "Belum ada pesan" false-empty state;
//   - a slow resolution / failed resolution stays honest and retry is safe;
//   - repeated taps share ONE resolution; two entry points converge on the
//     SAME backend room id;
//   - every room-scoped operation after adoption uses that room id, never the
//     pending family key;
//   - a room event that proves the conversation now exists adopts it even
//     though the read-only open returned a miss;
//   - a reconnect requested during the pending → room transition is reconciled
//     once the room exists, without duplicate or regressed messages.
//
// The backend uniqueness/idempotency guarantee itself is proven against real
// Postgres in backend/internal/interaction/chat/delivery/
// chat_direct_lifecycle_integration_test.go.

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/generated/app_localizations_id.dart';
import 'package:intl/date_symbol_data_local.dart';

import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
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

const _me = '00000000-0000-0000-0000-00000000me01';
const _peer = '00000000-0000-0000-0000-00000000peer';
const _otherPeer = '00000000-0000-0000-0000-0000000other';
const _roomA = '00000000-0000-0000-0000-00000000room1';

Chat _chat(String id, {String peer = _peer, int unread = 0}) => Chat(
  id: id,
  type: ChatType.private,
  participantIds: [_me, peer],
  participantNames: {peer: 'Peer'},
  participantAvatars: {peer: null},
  createdAt: DateTime.utc(2026, 1, 1),
  unreadCount: unread,
);

Message _message(String id, String roomId, {String senderId = _peer}) =>
    Message(
      id: id,
      chatId: roomId,
      senderId: senderId,
      senderName: senderId == _me ? 'Me' : 'Peer',
      content: 'body-$id',
      type: MessageType.text,
      createdAt: DateTime.utc(2026, 1, 2),
      status: MessageStatus.sent,
    );

ChatRoomEventDto _roomEvent({
  String roomId = _roomA,
  String peer = _peer,
  String roomType = 'direct',
  WebSocketEventType type = WebSocketEventType.roomUpdated,
}) => ChatRoomEventDto(
  eventType: type,
  roomId: roomId,
  roomType: roomType,
  otherUserId: peer,
  unreadCount: 1,
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 2),
  lastMessageAt: DateTime.utc(2026, 1, 2),
);

class _RaceRepo extends Fake implements ChatRepository {
  int findCalls = 0;
  int getChatCalls = 0;
  int getMessagesCalls = 0;
  int directSendCalls = 0;
  int roomSendCalls = 0;
  int getOrCreateCalls = 0;
  int markReadCalls = 0;

  final List<String> directSendOtherUserIds = [];
  final List<String> roomSendChatIds = [];
  final List<String> readRoomIds = [];

  Result<Chat?> findResult = Result<Chat?>.success(null);
  Result<Chat> chatResult = Result<Chat>.error('unset');
  List<Message> messages = const [];
  Result<DirectMessageSendResult> directSendResult =
      Result<DirectMessageSendResult>.error('unset');
  Result<Message> roomSendResult = Result<Message>.error('unset');

  Completer<Result<Chat?>>? findGate;
  Completer<Result<List<Message>>>? messagesGate;

  @override
  Future<Result<Chat?>> findDirectRoom(String otherUserId) async {
    findCalls++;
    final gate = findGate;
    if (gate != null) return gate.future;
    return findResult;
  }

  @override
  Future<Result<Chat>> getChatById(String chatId) async {
    getChatCalls++;
    return chatResult;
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
    if (gate != null) return gate.future;
    return Result.success(messages);
  }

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
    directSendCalls++;
    directSendOtherUserIds.add(otherUserId);
    return directSendResult;
  }

  @override
  Future<Result<Message>> sendMessage({
    required String chatId,
    required String senderId,
    required String senderName,
    required String content,
    MessageType type = MessageType.text,
    List<String> mediaAssetIds = const [],
    String? replyToId,
    List<String> mentionedUserIds = const [],
    ChatResourceOccurrenceRequest? resourceOccurrence,
    String? idempotencyKey,
  }) async {
    roomSendCalls++;
    roomSendChatIds.add(chatId);
    return roomSendResult;
  }

  @override
  Future<Result<ChatReadReceipt>> markMessagesAsRead({
    required String chatId,
    required String userId,
    List<String>? messageIds,
    String? lastMessageId,
  }) async {
    markReadCalls++;
    readRoomIds.add(chatId);
    return Result.success(
      ChatReadReceipt(
        roomId: chatId,
        unreadCount: 0,
        lastReadAt: DateTime.utc(2026, 1, 2),
      ),
    );
  }

  @override
  Future<Result<Chat>> getOrCreateChat({
    required List<String> participantIds,
  }) async {
    getOrCreateCalls++;
    return Result.error('getOrCreateChat must never run on conversation open');
  }
}

class _FakeChatList extends ChatList {
  @override
  ChatListState build() => const ChatListState();

  @override
  Future<void> loadChats(String userId, {bool isRefresh = false}) async {}
}

class _FakeNegotiationNotifier extends NegotiationNotifier {
  @override
  NegotiationState build() => const NegotiationState();
}

class _Harness {
  _Harness(this.container, this.events, this._sub);

  final ProviderContainer container;
  final StreamController<ChatRoomEventDto> events;
  final ProviderSubscription<ChatDetailState> _sub;

  void dispose() {
    _sub.close();
    container.dispose();
    events.close();
  }
}

_Harness _harness(_RaceRepo repo) {
  final events = StreamController<ChatRoomEventDto>.broadcast();
  final container = ProviderContainer(
    overrides: [
      chatRepositoryProvider.overrideWithValue(repo),
      chatRoomEventsProvider.overrideWith((ref) => events.stream),
      currentUserIdProvider.overrideWith((ref) => _me),
      chatListProvider.overrideWith(_FakeChatList.new),
      negotiationNotifierProvider.overrideWith(_FakeNegotiationNotifier.new),
      blockedUserIdsProvider.overrideWith((ref) => Stream.value(<String>{})),
    ],
  );
  final sub = container.listen(
    chatDetailProvider(ChatDetail.pendingDirectKey(_peer)),
    (_, _) {},
    fireImmediately: true,
  );
  return _Harness(container, events, sub);
}

Future<void> _settle([int ticks = 20]) async {
  for (var i = 0; i < ticks; i++) {
    await Future<void>.delayed(Duration.zero);
  }
}

Future<void> _settleWidget(WidgetTester tester, [int ticks = 20]) async {
  for (var i = 0; i < ticks; i++) {
    await tester.pump(const Duration(milliseconds: 10));
  }
}

Widget _screen(_RaceRepo repo) {
  return ProviderScope(
    overrides: [
      chatRepositoryProvider.overrideWithValue(repo),
      chatRoomEventsProvider.overrideWith((ref) => const Stream.empty()),
      currentUserIdProvider.overrideWith((ref) => _me),
      chatListProvider.overrideWith(_FakeChatList.new),
      negotiationNotifierProvider.overrideWith(_FakeNegotiationNotifier.new),
      blockedUserIdsProvider.overrideWith((ref) => Stream.value(<String>{})),
    ],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: ChatDetailScreen(otherUserId: _peer),
    ),
  );
}

void main() {
  setUpAll(() => initializeDateFormatting('id'));

  group('PENDING-DIRECT OPEN — canonical room identity', () {
    test(
      'existing room is resolved read-only and its page is loaded',
      () async {
        final repo = _RaceRepo()
          ..findResult = Result.success(_chat(_roomA))
          ..chatResult = Result.success(_chat(_roomA))
          ..messages = [_message('m1', _roomA)];
        final h = _harness(repo);
        addTearDown(h.dispose);

        final notifier = h.container.read(
          chatDetailProvider(ChatDetail.pendingDirectKey(_peer)).notifier,
        );

        expect(await notifier.loadChat(_me), isTrue);
        expect(notifier.roomId, _roomA);
        expect(
          h.container
              .read(chatDetailProvider(ChatDetail.pendingDirectKey(_peer)))
              .isPendingDirectChat,
          isFalse,
        );

        expect(await notifier.loadMessages(_me), isTrue);
        final state = h.container.read(
          chatDetailProvider(ChatDetail.pendingDirectKey(_peer)),
        );
        expect(state.messages.map((m) => m.id), ['m1']);
        expect(state.hasLoadedThread, isTrue);
        expect(state.isLoading, isFalse);

        expect(repo.findCalls, 1);
        expect(repo.getOrCreateCalls, 0);
        expect(repo.directSendCalls, 0);
        expect(repo.roomSendCalls, 0);
      },
    );

    test('missing room stays pending and persists nothing', () async {
      final repo = _RaceRepo();
      final h = _harness(repo);
      addTearDown(h.dispose);

      final key = ChatDetail.pendingDirectKey(_peer);
      final notifier = h.container.read(chatDetailProvider(key).notifier);

      expect(await notifier.loadChat(_me), isFalse);
      final state = h.container.read(chatDetailProvider(key));
      expect(state.isPendingDirectChat, isTrue);
      expect(state.hasLoadedThread, isTrue);
      expect(state.isLoading, isFalse);
      expect(state.messages, isEmpty);
      expect(notifier.roomId, isNull);
      expect(await notifier.loadMessages(_me), isFalse);

      expect(repo.findCalls, 1);
      expect(repo.getOrCreateCalls, 0);
      expect(repo.directSendCalls, 0);
      expect(h.container.read(chatListProvider).chats, isEmpty);
    });

    test('repeated concurrent opens share ONE room resolution', () async {
      final repo = _RaceRepo();
      repo.findGate = Completer<Result<Chat?>>();
      final h = _harness(repo);
      addTearDown(h.dispose);

      final notifier = h.container.read(
        chatDetailProvider(ChatDetail.pendingDirectKey(_peer)).notifier,
      );
      final first = notifier.loadChat(_me);
      final second = notifier.loadChat(_me);

      expect(repo.findCalls, 1, reason: 'only one resolution may be in flight');
      repo.findGate!.complete(Result.success(_chat(_roomA)));

      expect(await first, isTrue);
      expect(await second, isTrue);
      expect(notifier.roomId, _roomA);
      expect(repo.findCalls, 1);
      expect(repo.getOrCreateCalls, 0);
    });

    test('two entry points converge on the SAME canonical room id', () async {
      final repo = _RaceRepo()
        ..findResult = Result.success(_chat(_roomA))
        ..chatResult = Result.success(_chat(_roomA))
        ..messages = [_message('m1', _roomA)]
        ..roomSendResult = Result.success(
          _message('sent', _roomA, senderId: _me),
        );
      final h = _harness(repo);
      addTearDown(h.dispose);

      final pendingKey = ChatDetail.pendingDirectKey(_peer);
      final pending = h.container.read(chatDetailProvider(pendingKey).notifier);
      final adopted = h.container.read(chatDetailProvider(_roomA).notifier);

      expect(await pending.loadChat(_me), isTrue);
      expect(await pending.loadMessages(_me), isTrue);
      expect(await adopted.loadChat(_me), isTrue);
      expect(await adopted.loadMessages(_me), isTrue);

      expect(pending.roomId, _roomA);
      expect(adopted.roomId, _roomA);
      expect(pending.roomId, adopted.roomId);

      await pending.sendMessage(
        senderId: _me,
        senderName: 'Me',
        content: 'from pending',
      );
      await adopted.sendMessage(
        senderId: _me,
        senderName: 'Me',
        content: 'from room',
      );

      expect(repo.roomSendChatIds, [_roomA, _roomA]);
      expect(repo.directSendCalls, 0);
      expect(repo.getOrCreateCalls, 0);
    });

    test(
      'send after adoption enters the canonical room, not the family key',
      () async {
        final repo = _RaceRepo()
          ..findResult = Result.success(_chat(_roomA))
          ..chatResult = Result.success(_chat(_roomA))
          ..messages = [_message('m1', _roomA)]
          ..roomSendResult = Result.success(
            _message('m2', _roomA, senderId: _me),
          );
        final h = _harness(repo);
        addTearDown(h.dispose);

        final key = ChatDetail.pendingDirectKey(_peer);
        final notifier = h.container.read(chatDetailProvider(key).notifier);
        await notifier.loadChat(_me);

        final sent = await notifier.sendMessage(
          senderId: _me,
          senderName: 'Me',
          content: 'after adoption',
        );

        expect(sent, isNotNull);
        expect(repo.roomSendChatIds, [_roomA]);
        expect(repo.roomSendChatIds.single, isNot(key));
        expect(repo.directSendCalls, 0);
        expect(repo.getOrCreateCalls, 0);
      },
    );

    test(
      'pending state is no longer an authority after room adoption',
      () async {
        final repo = _RaceRepo()
          ..findResult = Result.success(_chat(_roomA))
          ..chatResult = Result.success(_chat(_roomA))
          ..messages = [_message('m1', _roomA)];
        final h = _harness(repo);
        addTearDown(h.dispose);

        final key = ChatDetail.pendingDirectKey(_peer);
        final notifier = h.container.read(chatDetailProvider(key).notifier);
        await notifier.loadChat(_me);
        await notifier.loadMessages(_me);

        final state = h.container.read(chatDetailProvider(key));
        expect(state.pendingOtherUserId, isNull);
        expect(state.isPendingDirectChat, isFalse);
        expect(state.chat?.id, _roomA);

        // A second open resolves through the room summary, never by user id.
        await notifier.loadChat(_me);
        expect(
          repo.findCalls,
          1,
          reason: 'pending resolution must not run again',
        );
        expect(repo.getChatCalls, 1);
      },
    );
  });

  group('PENDING-DIRECT OPEN — no false empty thread', () {
    testWidgets('slow room resolution never renders the empty thread', (
      tester,
    ) async {
      final repo = _RaceRepo();
      repo.findGate = Completer<Result<Chat?>>();
      repo.messagesGate = Completer<Result<List<Message>>>();

      await tester.pumpWidget(_screen(repo));
      await tester.pump();
      await _settleWidget(tester, 2);

      // Room resolution is still in flight: not an empty conversation.
      expect(find.text('Belum ada pesan'), findsNothing);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);

      repo.findGate!.complete(Result.success(_chat(_roomA)));
      await _settleWidget(tester, 2);

      // Room identity is known but the canonical page is still loading: still
      // not an empty conversation.
      expect(find.text('Belum ada pesan'), findsNothing);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);

      repo.messagesGate!.complete(Result.success([_message('m1', _roomA)]));
      await _settleWidget(tester);

      expect(find.text('Belum ada pesan'), findsNothing);
      expect(find.text('body-m1'), findsOneWidget);
      expect(repo.findCalls, 1);
      expect(repo.directSendCalls, 0);
      expect(repo.getOrCreateCalls, 0);
    });

    testWidgets('a genuinely new conversation shows the empty state only after '
        'resolution completes', (tester) async {
      final repo = _RaceRepo();
      repo.findGate = Completer<Result<Chat?>>();

      await tester.pumpWidget(_screen(repo));
      await tester.pump();
      await _settleWidget(tester, 2);

      expect(find.text('Belum ada pesan'), findsNothing);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);

      repo.findGate!.complete(Result<Chat?>.success(null));
      await _settleWidget(tester);

      expect(find.text('Belum ada pesan'), findsOneWidget);
      expect(find.byType(CircularProgressIndicator), findsNothing);
      expect(repo.directSendCalls, 0);
      expect(repo.getOrCreateCalls, 0);
    });

    testWidgets('resolution failure is visible and retry converges safely', (
      tester,
    ) async {
      final repo = _RaceRepo()
        ..findResult = Result.error('room resolution failed');
      repo.messages = [_message('m1', _roomA)];

      await tester.pumpWidget(_screen(repo));
      await _settleWidget(tester);

      expect(
        find.text(AppLocalizationsId().chatFailedLoadMessages),
        findsOneWidget,
      );
      expect(find.text('Coba Lagi'), findsOneWidget);
      expect(find.text('Belum ada pesan'), findsNothing);
      expect(repo.directSendCalls, 0);
      expect(repo.getOrCreateCalls, 0);

      // Retry: the same pending thread now finds its canonical room.
      repo.findResult = Result.success(_chat(_roomA));
      await tester.tap(find.text('Coba Lagi'));
      await _settleWidget(tester);

      expect(find.text('body-m1'), findsOneWidget);
      expect(
        find.text(AppLocalizationsId().chatFailedLoadMessages),
        findsNothing,
      );
      expect(repo.findCalls, 2);
      expect(repo.directSendCalls, 0);
      expect(repo.getOrCreateCalls, 0);
    });
  });

  group('PENDING-DIRECT OPEN — room created after the read-only miss', () {
    test('a room event naming the peer adopts the persistent room', () async {
      final repo = _RaceRepo();
      final h = _harness(repo);
      addTearDown(h.dispose);

      final key = ChatDetail.pendingDirectKey(_peer);
      final notifier = h.container.read(chatDetailProvider(key).notifier);
      expect(await notifier.loadChat(_me), isFalse);
      expect(
        h.container.read(chatDetailProvider(key)).isPendingDirectChat,
        isTrue,
      );

      // The other participant sends the first message: the room now exists.
      repo.findResult = Result.success(_chat(_roomA));
      repo.chatResult = Result.success(_chat(_roomA));
      repo.messages = [_message('m1', _roomA)];
      h.events.add(_roomEvent());
      await _settle();

      final state = h.container.read(chatDetailProvider(key));
      expect(state.chat?.id, _roomA);
      expect(state.pendingOtherUserId, isNull);
      expect(state.messages.map((m) => m.id), ['m1']);
      expect(state.hasLoadedThread, isTrue);
      expect(state.isLoading, isFalse);
      expect(repo.findCalls, 2, reason: 'event triggers one read-only re-read');
      expect(repo.directSendCalls, 0);
    });

    test('a room event for another peer never adopts the wrong room', () async {
      final repo = _RaceRepo();
      final h = _harness(repo);
      addTearDown(h.dispose);

      final key = ChatDetail.pendingDirectKey(_peer);
      final notifier = h.container.read(chatDetailProvider(key).notifier);
      await notifier.loadChat(_me);
      expect(repo.findCalls, 1);

      repo.findResult = Result.success(_chat(_roomA, peer: _otherPeer));
      h.events.add(_roomEvent(peer: _otherPeer));
      await _settle();

      final state = h.container.read(chatDetailProvider(key));
      expect(state.isPendingDirectChat, isTrue);
      expect(state.chat, isNull);
      expect(repo.findCalls, 1);
    });
  });

  group('PENDING-DIRECT OPEN — reconnect during the transition', () {
    test(
      'reconnect requested while pending is reconciled once the room exists',
      () async {
        final repo = _RaceRepo();
        final h = _harness(repo);
        addTearDown(h.dispose);

        final key = ChatDetail.pendingDirectKey(_peer);
        final notifier = h.container.read(chatDetailProvider(key).notifier);
        await notifier.loadChat(_me);
        expect(
          h.container.read(chatDetailProvider(key)).isPendingDirectChat,
          isTrue,
        );

        // Reconnect happens BEFORE the room exists: it cannot be reconciled yet,
        // but the obligation is remembered rather than dropped.
        await notifier.recoverAfterReconnect(_me);
        expect(repo.getMessagesCalls, 0);

        // The first accepted send creates/adopts the room.
        repo.directSendResult = Result.success(
          DirectMessageSendResult(
            message: _message('m1', _roomA, senderId: _me),
            chat: _chat(_roomA),
          ),
        );
        repo.chatResult = Result.success(_chat(_roomA, unread: 1));
        repo.messages = [
          _message('m2', _roomA),
          _message('m1', _roomA, senderId: _me),
        ];

        await notifier.sendMessage(
          senderId: _me,
          senderName: 'Me',
          content: 'first',
        );
        await _settle();

        final state = h.container.read(chatDetailProvider(key));
        expect(state.chat?.id, _roomA);
        expect(state.pendingOtherUserId, isNull);
        expect(state.messages.map((m) => m.id), ['m2', 'm1']);
        expect(
          state.messages.map((m) => m.id).toSet().length,
          state.messages.length,
          reason: 'transition recovery must not duplicate a message',
        );
        expect(repo.getMessagesCalls, greaterThanOrEqualTo(1));
        expect(repo.readRoomIds, isNot(contains(key)));
        expect(repo.directSendCalls, 1);
      },
    );
  });
}
