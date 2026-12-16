import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/domains/chat/chat/data/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_notifier.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

// ============================================================================
// RETRY IDEMPOTENCY AUTHORITY
//
// One logical composer send = ONE idempotency key. The backend deduplicates by
// (sender_id, idempotency_key) + command fingerprint: the same key replays the
// already-persisted message, a different key creates a new one.
//
// This fake models that contract exactly, including the case the backend
// integration tests already prove: the command persisted but the response was
// lost. Retrying with the same key must converge on the persisted message —
// not create a second one, and not re-attach media that was already finalized.
// ============================================================================

const _roomId = 'room_1';
const _me = 'me';

class _ReplayChatRepository extends Fake implements ChatRepository {
  final Map<String, Message> persistedByKey = {};
  final List<String> keys = [];
  final List<List<String>> mediaPerAttempt = [];
  final List<ChatResourceOccurrenceRequest?> occurrencesPerAttempt = [];
  int attachCalls = 0;

  /// Simulates "the command committed but the response never reached the
  /// client".
  bool loseNextResponse = false;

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
    final key = idempotencyKey!;
    keys.add(key);
    mediaPerAttempt.add(List.of(mediaAssetIds));
    occurrencesPerAttempt.add(resourceOccurrence);

    // Backend replay authority: same actor + same key + same fingerprint
    // returns the canonical existing row with no second write/attach.
    final existing = persistedByKey[key];
    if (existing != null) return Result.success(existing);

    final message = Message(
      id: 'srv_${persistedByKey.length + 1}',
      chatId: chatId,
      senderId: senderId,
      senderName: senderName,
      content: content,
      type: type,
      createdAt: DateTime.utc(2026, 6, 1, 3),
      status: MessageStatus.sent,
      mentionedUserIds: const [],
      deletedBy: const [],
    );
    persistedByKey[key] = message;
    if (mediaAssetIds.isNotEmpty) attachCalls++;

    if (loseNextResponse) {
      loseNextResponse = false;
      return Result.error('response lost after persistence');
    }
    return Result.success(message);
  }
}

void main() {
  late _ReplayChatRepository repo;
  late ProviderContainer container;

  setUp(() {
    repo = _ReplayChatRepository();
    container = ProviderContainer(
      overrides: [
        chatRepositoryProvider.overrideWithValue(repo),
        currentUserIdProvider.overrideWith((ref) => _me),
      ],
    );
    container.listen(
      chatDetailProvider(_roomId),
      (_, _) {},
      fireImmediately: true,
    );
  });

  tearDown(() => container.dispose());

  ChatDetail notifier() => container.read(chatDetailProvider(_roomId).notifier);

  ChatDetailState threadState() => container.read(chatDetailProvider(_roomId));

  test(
    'retry after a lost response replays the SAME key and never duplicates',
    () async {
      repo.loseNextResponse = true;

      final first = await notifier().sendMessage(
        senderId: _me,
        senderName: 'Me',
        content: 'halo',
      );

      expect(first, isNull, reason: 'the response was lost');
      final failedId = threadState().messages.single.id;
      expect(threadState().messages.single.status, MessageStatus.failed);
      expect(repo.persistedByKey, hasLength(1));

      final retried = await notifier().retrySend(failedId);

      expect(retried, isNotNull);
      expect(repo.keys, hasLength(2));
      expect(
        repo.keys[0],
        repo.keys[1],
        reason: 'one logical send keeps ONE idempotency key across retries',
      );
      expect(
        repo.persistedByKey,
        hasLength(1),
        reason: 'the backend replays the persisted row instead of inserting',
      );
      expect(threadState().messages, hasLength(1));
      expect(threadState().messages.single.id, 'srv_1');
      expect(threadState().messages.single.status, MessageStatus.sent);
      expect(
        threadState().messages.any((m) => m.id.startsWith('local_')),
        isFalse,
        reason: 'the failed optimistic row is gone once the replay lands',
      );
    },
  );

  test('retry replays media asset ids without re-attaching them', () async {
    repo.loseNextResponse = true;

    final first = await notifier().sendMessage(
      senderId: _me,
      senderName: 'Me',
      content: '',
      attachments: [
        MediaPendingItem(File('/tmp/a.jpg'))
          ..assetId = 'asset-1'
          ..phase = MediaUploadPhase.uploaded,
        MediaPendingItem(File('/tmp/b.jpg'))
          ..assetId = 'asset-2'
          ..phase = MediaUploadPhase.uploaded,
      ],
    );

    expect(first, isNull);
    expect(repo.attachCalls, 1);

    await notifier().retrySend(threadState().messages.single.id);

    expect(repo.keys, hasLength(2));
    expect(repo.keys[0], repo.keys[1]);
    expect(repo.mediaPerAttempt, [
      ['asset-1', 'asset-2'],
      ['asset-1', 'asset-2'],
    ]);
    expect(
      repo.attachCalls,
      1,
      reason: 'a replay never finalizes/attaches the same media a second time',
    );
    expect(threadState().messages, hasLength(1));
  });

  test(
    'retry after a lost response replays the SAME product occurrence identity',
    () async {
      repo.loseNextResponse = true;
      final occurrence = ChatResourceOccurrenceRequest(
        operation: ChatResourceOccurrenceOperation.directCommerceInsertChat,
        resourceType: ChatResourceOccurrenceResourceType.forSale,
        resourceId: '00000000-0000-0000-0000-00000000f5a1',
      );

      final first = await notifier().sendMessage(
        senderId: _me,
        senderName: 'Me',
        content: '',
        resourceOccurrence: occurrence,
      );

      expect(first, isNull);
      expect(repo.occurrencesPerAttempt, [occurrence]);

      final retried = await notifier().retrySend(
        threadState().messages.single.id,
      );

      expect(retried, isNotNull);
      expect(repo.keys, hasLength(2));
      expect(repo.keys[0], repo.keys[1]);
      expect(repo.occurrencesPerAttempt, [occurrence, occurrence]);
      expect(
        repo.occurrencesPerAttempt[1]!.resourceType,
        ChatResourceOccurrenceResourceType.forSale,
      );
      expect(
        repo.occurrencesPerAttempt[1]!.resourceId,
        '00000000-0000-0000-0000-00000000f5a1',
      );
      expect(threadState().messages, hasLength(1));
    },
  );

  test('a NEW composer send gets a DIFFERENT idempotency key', () async {
    await notifier().sendMessage(
      senderId: _me,
      senderName: 'Me',
      content: 'first',
    );
    await notifier().sendMessage(
      senderId: _me,
      senderName: 'Me',
      content: 'second',
    );

    expect(repo.keys, hasLength(2));
    expect(repo.keys[0], isNot(repo.keys[1]));
    expect(repo.persistedByKey, hasLength(2));
    expect(threadState().messages, hasLength(2));
  });
}
