// DIRECT-CONVERSATION LIFECYCLE — MOBILE RUNTIME PROOF
//
// The canonical contract proven on the client:
//   - Opening a pending-direct chat (by user id) and leaving WITHOUT sending
//     never creates a conversation and never adds a Messages row.
//   - A draft alone never creates a conversation.
//   - The FIRST successful direct send creates the room atomically
//     server-side, adopts it, and surfaces the row in the Messages list.
//   - A failed first send leaves no phantom row.
//   - Opening an EXISTING conversation (resolved read-only) keeps its row.
//   - A list refresh cannot resurrect a phantom row.

import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
import 'package:hishumi/domains/chat/chat/data/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/screens/chat_detail_screen.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_notifier.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_providers.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_state.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show avatarCacheServiceProvider;
import 'package:hishumi/domains/user/profile/data/services/avatar_cache_service.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart'
    show currentUserIdProvider;
import 'package:hishumi/shared/providers/block_state_provider.dart';

const _me = '00000000-0000-0000-0000-00000000me01';
const _peer = '00000000-0000-0000-0000-00000000peer';
const _roomA = '00000000-0000-0000-0000-00000000room1';

Chat _chat(String id, {List<String>? participants, String? linkedOrderId}) {
  return Chat(
    id: id,
    type: ChatType.private,
    participantIds: participants ?? const [_me, _peer],
    participantNames: const {},
    participantAvatars: const {},
    createdAt: DateTime.utc(2026, 1, 1),
    linkedOrderId: linkedOrderId,
  );
}

Message _message(String id, String roomId) {
  return Message(
    id: id,
    chatId: roomId,
    senderId: _me,
    senderName: 'Me',
    content: 'halo',
    createdAt: DateTime.utc(2026, 1, 2),
  );
}

/// Recording fake of the chat repository contract.
class _FakeChatRepository extends Fake implements ChatRepository {
  int findDirectRoomCalls = 0;
  int getOrCreateChatCalls = 0;
  int sendDirectMessageCalls = 0;
  int sendMessageCalls = 0;
  int getUserChatsCalls = 0;
  int markMessagesAsReadCalls = 0;
  final List<String> sendDirectMessageOtherUserIds = [];
  final List<String> sendMessageChatIds = [];

  /// Identity the pending-direct send handed to the repository: the first
  /// message carries the canonical resource occurrence, not room-scoped media.
  ChatResourceOccurrenceRequest? lastDirectOccurrence;
  String? lastDirectContent;

  Result<Chat?> findDirectRoomResult = Result<Chat?>.success(null);
  Result<DirectMessageSendResult> sendDirectMessageResult = Result.error(
    'unset',
  );
  Result<Message> sendMessageResult = Result.error('unset');
  Result<List<Chat>> getUserChatsResult = Result.success(const []);

  @override
  Future<Result<Chat?>> findDirectRoom(String otherUserId) async {
    findDirectRoomCalls++;
    return findDirectRoomResult;
  }

  @override
  Future<Result<Chat>> getOrCreateChat({
    required List<String> participantIds,
  }) async {
    getOrCreateChatCalls++;
    return Result.error('getOrCreateChat must never be called by open/send');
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
    sendDirectMessageCalls++;
    sendDirectMessageOtherUserIds.add(otherUserId);
    lastDirectOccurrence = resourceOccurrence;
    lastDirectContent = content;
    return sendDirectMessageResult;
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
    sendMessageCalls++;
    sendMessageChatIds.add(chatId);
    return sendMessageResult;
  }

  @override
  Future<Result<List<Chat>>> getUserChats({
    required String userId,
    int page = 1,
    int limit = 20,
  }) async {
    getUserChatsCalls++;
    return getUserChatsResult;
  }

  @override
  Future<Result<ChatReadReceipt>> markMessagesAsRead({
    required String chatId,
    required String userId,
    List<String>? messageIds,
    String? lastMessageId,
  }) async {
    markMessagesAsReadCalls++;
    return Result.success(
      ChatReadReceipt(
        roomId: chatId,
        unreadCount: 0,
        lastReadAt: DateTime.utc(2026, 1, 1),
      ),
    );
  }
}

class _FakeAuthController extends AuthController {
  @override
  AuthState build() {
    final now = DateTime.utc(2026, 7, 30, 8);
    final user = AuthUser(
      id: _me,
      createdAt: now,
      updatedAt: now,
      email: 'me@example.com',
      username: 'me',
      isEmailVerified: true,
      accountStatus: AccountStatus.active,
      hasSellerProfile: false,
      hasMarketAuthority: false,
      sellerSubscriptionStatus: 'none',
      roles: const [UserRole.user],
      provider: AuthProvider.email,
      lifecycle: ContentLifecycle.active,
    );
    return AuthState.authenticated(user, emailVerified: true);
  }
}

class _FakeNegotiationNotifier extends NegotiationNotifier {
  @override
  NegotiationState build() => const NegotiationState();
}

class _NoOpAvatarCacheService extends AvatarCacheService {
  _NoOpAvatarCacheService() : super(datasource: _NoOpUserApiDatasource());

  @override
  Future<String?> getUserAvatarUrl(String userId) async => null;
}

class _NoOpUserApiDatasource extends Fake implements UserApiDatasource {}

/// Returns `dynamic` to sidestep riverpod's Override export variance across
/// versions (same pattern as the sibling chat runtime tests).
dynamic _overrides(_FakeChatRepository repo) => [
  chatRepositoryProvider.overrideWith((ref) => repo),
  currentUserIdProvider.overrideWith((ref) => _me),
  authControllerProvider.overrideWith(() => _FakeAuthController()),
  negotiationNotifierProvider.overrideWith(_FakeNegotiationNotifier.new),
  avatarCacheServiceProvider.overrideWith((ref) => _NoOpAvatarCacheService()),
  blockedUserIdsProvider.overrideWith((ref) => Stream.value(<String>{})),
];

String get _pendingKey => ChatDetail.pendingDirectKey(_peer);

void main() {
  group('DIRECT LIFECYCLE — open never creates', () {
    testWidgets(
      'open pending chat + back WITHOUT sending: no create, no Messages row',
      (tester) async {
        final repo = _FakeChatRepository();
        repo.findDirectRoomResult = Result<Chat?>.success(null);

        await tester.pumpWidget(
          ProviderScope(
            overrides: _overrides(repo),
            child: MaterialApp(
              localizationsDelegates: AppLocalizations.localizationsDelegates,
              supportedLocales: AppLocalizations.supportedLocales,
              locale: const Locale('id'),
              home: ChatDetailScreen(otherUserId: _peer),
            ),
          ),
        );
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 100));
        await tester.pump(const Duration(milliseconds: 100));

        // Conversation-open resolution ran (read-only) and NOTHING created.
        expect(repo.findDirectRoomCalls, greaterThanOrEqualTo(1));
        expect(repo.getOrCreateChatCalls, 0);
        expect(repo.sendDirectMessageCalls, 0);
        expect(repo.sendMessageCalls, 0);

        // Leaving the screen without sending persists nothing anywhere.
        final container = ProviderScope.containerOf(
          tester.element(find.byType(ChatDetailScreen)),
        );
        await tester.pumpWidget(
          ProviderScope(
            overrides: _overrides(repo),
            child: MaterialApp(
              localizationsDelegates: AppLocalizations.localizationsDelegates,
              supportedLocales: AppLocalizations.supportedLocales,
              locale: const Locale('id'),
              home: SizedBox(),
            ),
          ),
        );
        await tester.pump();

        expect(container.read(chatListProvider).chats, isEmpty);
        expect(repo.getOrCreateChatCalls, 0);
        expect(repo.sendDirectMessageCalls, 0);
      },
    );

    testWidgets('typing a draft and leaving never creates a conversation', (
      tester,
    ) async {
      final repo = _FakeChatRepository();
      repo.findDirectRoomResult = Result<Chat?>.success(null);

      await tester.pumpWidget(
        ProviderScope(
          overrides: _overrides(repo),
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: ChatDetailScreen(otherUserId: _peer),
          ),
        ),
      );
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));

      // Type a draft into the composer — a draft is ephemeral client state.
      await tester.enterText(find.byType(TextField), 'permintaan ongkir?');
      await tester.pump();

      await tester.pumpWidget(
        ProviderScope(
          overrides: _overrides(repo),
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: SizedBox(),
          ),
        ),
      );
      await tester.pump();

      expect(repo.getOrCreateChatCalls, 0);
      expect(repo.sendDirectMessageCalls, 0);
      expect(repo.sendMessageCalls, 0);
    });

    test('notifier bootstrap in pending mode never writes', () async {
      final repo = _FakeChatRepository();
      repo.findDirectRoomResult = Result<Chat?>.success(null);
      final container = ProviderContainer(overrides: _overrides(repo));
      addTearDown(container.dispose);

      final notifier = container.read(chatDetailProvider(_pendingKey).notifier);
      await notifier.loadChat(_me);
      await notifier.loadMessages(_me);
      await notifier.markAsRead(_me);

      expect(repo.findDirectRoomCalls, 1);
      expect(repo.getOrCreateChatCalls, 0);
      expect(repo.sendDirectMessageCalls, 0);
      expect(repo.sendMessageCalls, 0);
      expect(
        repo.markMessagesAsReadCalls,
        0,
        reason: 'no room → nothing to mark',
      );

      final state = container.read(chatDetailProvider(_pendingKey));
      expect(state.isPendingDirectChat, isTrue);
      expect(state.chat, isNull);
      expect(container.read(chatListProvider).chats, isEmpty);
    });
  });

  group('DIRECT LIFECYCLE — first accepted message creates the room', () {
    test(
      'successful direct send adopts the room and adds the list row',
      () async {
        final repo = _FakeChatRepository();
        repo.findDirectRoomResult = Result<Chat?>.success(null);
        final created = _chat(_roomA);
        repo.sendDirectMessageResult = Result.success(
          DirectMessageSendResult(
            message: _message('msg-1', _roomA),
            chat: created,
          ),
        );

        final container = ProviderContainer(overrides: _overrides(repo));
        addTearDown(container.dispose);

        final notifier = container.read(
          chatDetailProvider(_pendingKey).notifier,
        );
        await notifier.loadChat(_me);

        final sent = await notifier.sendMessage(
          senderId: _me,
          senderName: 'Me',
          content: 'halo',
        );

        expect(sent, isNotNull);
        expect(repo.sendDirectMessageCalls, 1);
        expect(repo.sendDirectMessageOtherUserIds, [_peer]);
        expect(
          repo.sendMessageCalls,
          0,
          reason: 'pending chat never uses the room-scoped send',
        );
        expect(repo.getOrCreateChatCalls, 0);

        final state = container.read(chatDetailProvider(_pendingKey));
        expect(state.chat?.id, _roomA);
        expect(state.isPendingDirectChat, isFalse);
        expect(state.messages.single.id, 'msg-1');

        // THE acceptance criterion: the Messages list gains the conversation
        // ONLY after the first message was accepted.
        final list = container.read(chatListProvider).chats;
        expect(list.map((c) => c.id), contains(_roomA));
      },
    );

    test(
      'failed direct send leaves no phantom row and keeps the draft retry',
      () async {
        final repo = _FakeChatRepository();
        repo.findDirectRoomResult = Result<Chat?>.success(null);
        repo.sendDirectMessageResult = Result.error('USER_BLOCKED');

        final container = ProviderContainer(overrides: _overrides(repo));
        addTearDown(container.dispose);

        final notifier = container.read(
          chatDetailProvider(_pendingKey).notifier,
        );
        final sent = await notifier.sendMessage(
          senderId: _me,
          senderName: 'Me',
          content: 'halo',
        );

        expect(sent, isNull);
        final state = container.read(chatDetailProvider(_pendingKey));
        expect(state.chat, isNull, reason: 'no room may be adopted on failure');
        expect(state.isPendingDirectChat, isTrue);
        // The optimistic row stays as an actionable failed send.
        expect(state.messages.single.status, MessageStatus.failed);
        expect(container.read(chatListProvider).chats, isEmpty);
      },
    );

    test(
      'product-only first message uses the direct send and keeps the canonical '
      'resource occurrence',
      () async {
        final repo = _FakeChatRepository();
        repo.findDirectRoomResult = Result<Chat?>.success(null);
        repo.sendDirectMessageResult = Result.success(
          DirectMessageSendResult(
            message: _message('msg-product', _roomA),
            chat: _chat(_roomA),
          ),
        );

        final container = ProviderContainer(overrides: _overrides(repo));
        addTearDown(container.dispose);

        final notifier = container.read(
          chatDetailProvider(_pendingKey).notifier,
        );
        await notifier.loadChat(_me);

        // Owner decision: a product reference is allowed as the FIRST message,
        // with no opening text.
        final occurrence = ChatResourceOccurrenceRequest(
          operation: ChatResourceOccurrenceOperation.directCommerceInsertChat,
          resourceType: ChatResourceOccurrenceResourceType.forSale,
          resourceId: '00000000-0000-0000-0000-00000000f5a1',
        );

        final sent = await notifier.sendMessage(
          senderId: _me,
          senderName: 'Me',
          content: '',
          resourceOccurrence: occurrence,
        );

        expect(sent, isNotNull);
        expect(repo.sendDirectMessageCalls, 1);
        expect(
          repo.sendMessageCalls,
          0,
          reason: 'a pending chat never uses the room-scoped send',
        );
        expect(repo.getOrCreateChatCalls, 0);
        expect(repo.lastDirectOccurrence, occurrence);
        expect(repo.lastDirectContent, isEmpty);
        expect(
          container.read(chatDetailProvider(_pendingKey)).chat?.id,
          _roomA,
          reason:
              'the first product message creates/adopts the room atomically',
        );
        expect(
          container.read(chatDetailProvider(_pendingKey)).messages,
          hasLength(1),
        );
      },
    );
  });

  group('DIRECT LIFECYCLE — existing conversation', () {
    test(
      'existing room is resolved read-only and sends use the room path',
      () async {
        final repo = _FakeChatRepository();
        final existing = _chat(_roomA);
        repo.findDirectRoomResult = Result<Chat?>.success(existing);
        repo.sendMessageResult = Result.success(_message('msg-2', _roomA));

        final container = ProviderContainer(overrides: _overrides(repo));
        addTearDown(container.dispose);

        final notifier = container.read(
          chatDetailProvider(_pendingKey).notifier,
        );
        await notifier.loadChat(_me);
        await notifier.loadMessages(_me);
        await notifier.markAsRead(_me);

        final state = container.read(chatDetailProvider(_pendingKey));
        expect(state.chat?.id, _roomA);
        expect(state.isPendingDirectChat, isFalse);
        expect(repo.findDirectRoomCalls, 1);
        expect(repo.getOrCreateChatCalls, 0);
        expect(repo.markMessagesAsReadCalls, 1);

        final sent = await notifier.sendMessage(
          senderId: _me,
          senderName: 'Me',
          content: 'lanjut',
        );
        expect(sent, isNotNull);
        expect(
          repo.sendMessageCalls,
          1,
          reason: 'adopted room uses the room-scoped send',
        );
        expect(repo.sendDirectMessageCalls, 0);
      },
    );

    test('list refresh does not resurrect a phantom row', () async {
      final repo = _FakeChatRepository();
      repo.findDirectRoomResult = Result<Chat?>.success(null);
      // Server truth after refresh: still no conversations.
      repo.getUserChatsResult = Result.success(const []);

      final container = ProviderContainer(overrides: _overrides(repo));
      addTearDown(container.dispose);

      // Open + leave without sending.
      final detail = container.read(chatDetailProvider(_pendingKey).notifier);
      await detail.loadChat(_me);

      // Refresh the Messages list.
      final listNotifier = container.read(chatListProvider.notifier);
      await listNotifier.loadChats(_me, isRefresh: true);

      expect(container.read(chatListProvider).chats, isEmpty);
      expect(repo.getOrCreateChatCalls, 0);
      expect(repo.sendDirectMessageCalls, 0);
    });
  });

  group(
    'THREAD ROOM IDENTITY — room-scoped operations never use the family key',
    () {
      test('adopted pending-direct room resolves the ACTUAL room id', () async {
        final repo = _FakeChatRepository();
        repo.findDirectRoomResult = Result<Chat?>.success(_chat(_roomA));
        repo.sendMessageResult = Result.success(_message('msg-3', _roomA));

        final container = ProviderContainer(overrides: _overrides(repo));
        addTearDown(container.dispose);

        final notifier = container.read(
          chatDetailProvider(_pendingKey).notifier,
        );
        await notifier.loadChat(_me);

        expect(
          notifier.roomId,
          _roomA,
          reason: 'the adopted room is the backend room id',
        );
        expect(
          notifier.roomId,
          isNot(_pendingKey),
          reason: 'direct_new:<uuid> is a family key, never a room id',
        );

        // A media-bearing logical send is room-scoped: the repository must
        // receive the adopted room id, not the composer family key.
        await notifier.sendMessage(
          senderId: _me,
          senderName: 'Me',
          content: '',
          attachments: [
            MediaPendingItem(File('/tmp/a.jpg'))
              ..assetId = 'asset-1'
              ..phase = MediaUploadPhase.uploaded,
          ],
        );

        expect(repo.sendMessageChatIds, [_roomA]);
        expect(repo.sendDirectMessageCalls, 0);
      });

      test(
        'a still-pending thread exposes NO room id (never an invalid id)',
        () async {
          final repo = _FakeChatRepository();
          repo.findDirectRoomResult = Result<Chat?>.success(null);

          final container = ProviderContainer(overrides: _overrides(repo));
          addTearDown(container.dispose);

          final notifier = container.read(
            chatDetailProvider(_pendingKey).notifier,
          );
          await notifier.loadChat(_me);

          expect(notifier.roomId, isNull);
        },
      );

      test('a thread opened by room id keeps that room id', () async {
        final repo = _FakeChatRepository();

        final container = ProviderContainer(overrides: _overrides(repo));
        addTearDown(container.dispose);

        final notifier = container.read(chatDetailProvider(_roomA).notifier);
        expect(notifier.roomId, _roomA);
      });
    },
  );
}
