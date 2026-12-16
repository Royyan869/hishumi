import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/social/share/data/datasources/share_api_datasource.dart';
import 'package:hishumi/domains/social/share/data/remote/native_share_service.dart';
import 'package:hishumi/domains/social/share/data/repositories/share_repository_api.dart';
import 'package:hishumi/domains/social/share/domain/entities/share_destination.dart';
import 'package:hishumi/domains/social/share/domain/entities/share_failure.dart';
import 'package:hishumi/domains/social/share/domain/entities/share_target.dart';

class _RecordingApiClient implements ApiClient {
  String? lastPostPath;
  dynamic lastPostData;
  dynamic postPayload = <String, dynamic>{
    'data': <String, dynamic>{'id': 'ok'},
  };

  @override
  Future<Response<T>> post<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    lastPostPath = path;
    lastPostData = data;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: postPayload as T,
      statusCode: 200,
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _StubNativeShareService implements NativeShareService {
  String? lastCopiedText;

  @override
  Future<Result<bool>> copyToClipboard({required String text}) async {
    lastCopiedText = text;
    return Result.success(true);
  }

  @override
  Future<Result<bool>> shareViaDialog({
    required String text,
    String? subject,
  }) async => Result.success(true);

  @override
  Future<Result<bool>> shareViaEmail({
    required String subject,
    required String body,
  }) async => Result.success(true);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _StubChatRepository implements ChatRepository {
  String? lastChatId;
  String? lastSenderId;
  String? lastSenderName;
  String? lastContent;
  ChatResourceOccurrenceRequest? lastOccurrence;
  int sendCalls = 0;
  bool shouldFail = false;

  // Direct-path recording (sendToChatDirect contract).
  String? lastDirectOtherUserId;
  String? lastDirectSenderId;
  String? lastDirectSenderName;
  String? lastDirectContent;
  ChatResourceOccurrenceRequest? lastDirectOccurrence;
  int sendDirectCalls = 0;
  bool shouldFailDirect = false;

  Message _sentMessage(String chatId) => Message(
    id: 'msg-1',
    chatId: chatId,
    senderId: lastSenderId ?? 'sender-1',
    senderName: lastSenderName ?? 'Sender',
    content: lastContent ?? '',
    createdAt: DateTime.utc(2026, 1, 1),
  );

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
    sendCalls++;
    lastChatId = chatId;
    lastSenderId = senderId;
    lastSenderName = senderName;
    lastContent = content;
    lastOccurrence = resourceOccurrence;
    if (shouldFail) return Result.error('network down');
    return Result.success(_sentMessage(chatId));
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
    sendDirectCalls++;
    lastDirectOtherUserId = otherUserId;
    lastDirectSenderId = senderId;
    lastDirectSenderName = senderName;
    lastDirectContent = content;
    lastDirectOccurrence = resourceOccurrence;
    if (shouldFailDirect) return Result.error('network down');
    return Result.success(
      DirectMessageSendResult(
        message: Message(
          id: 'dmsg-1',
          chatId: 'room-direct-1',
          senderId: senderId,
          senderName: senderName,
          content: content,
          createdAt: DateTime.utc(2026, 1, 1),
        ),
        chat: Chat(
          id: 'room-direct-1',
          participantIds: [senderId, otherUserId],
          participantNames: const {},
          participantAvatars: const {},
          createdAt: DateTime.utc(2026, 1, 1),
        ),
      ),
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _RecordingShareApiDatasource extends ShareApiDatasource {
  String? lastCall;
  String? lastTargetType;
  String? lastTargetId;
  String? lastCaption;

  _RecordingShareApiDatasource() : super(_RecordingApiClient());

  @override
  Future<Map<String, dynamic>> createShare({
    required String targetType,
    required String targetId,
    String? caption,
  }) async {
    lastCall = 'createShare';
    lastTargetType = targetType;
    lastTargetId = targetId;
    lastCaption = caption;
    return <String, dynamic>{'id': 'share-id'};
  }
}

void main() {
  group('share sheet rewire contract', () {
    test(
      'createShare posts target_type and target_id to the canonical endpoint',
      () async {
        final client = _RecordingApiClient();
        final datasource = ShareApiDatasource(client);

        final cases = <(ShareTarget, String)>[
          (
            ShareTarget(
              id: 'post-1',
              type: ExternalShareType.post,
              title: 'Post title',
              description: 'Post description',
            ),
            'content',
          ),
          (
            ShareTarget(
              id: 'forSale-1',
              type: ExternalShareType.forSale,
              title: 'ForSale title',
              description: 'ForSale description',
              imageUrl: 'https://img.example/forSale.jpg',
            ),
            'for_sale',
          ),
          (
            ShareTarget(
              id: 'auction-1',
              type: ExternalShareType.auction,
              title: 'Auction title',
              description: 'Auction description',
              imageUrl: 'https://img.example/auction.jpg',
            ),
            'auction',
          ),
          (
            ShareTarget(
              id: 'profile-1',
              type: ExternalShareType.profile,
              title: 'Profile title',
              description: 'Profile description',
              imageUrl: 'https://img.example/profile.jpg',
            ),
            'profile',
          ),
        ];

        for (final (target, wantType) in cases) {
          await datasource.createShare(
            targetType: wantType,
            targetId: target.id,
            caption: 'Shared caption',
          );

          // Single resource-agnostic endpoint for every object type.
          expect(client.lastPostPath, '/shares');
          final body = client.lastPostData as Map<String, dynamic>;
          expect(body['target_type'], wantType);
          expect(body['target_id'], target.id);
          expect(body['caption'], 'Shared caption');
          // No client preview or attribution on the wire.
          expect(body.containsKey('original_content_id'), isFalse);
          expect(body.containsKey('original_author_id'), isFalse);
          expect(body.containsKey('original_content_title'), isFalse);
          expect(body.containsKey('original_content_image_url'), isFalse);
        }
      },
    );

    test('createShare omits caption when empty', () async {
      final client = _RecordingApiClient();
      final datasource = ShareApiDatasource(client);

      await datasource.createShare(targetType: 'post', targetId: 'post-1');

      expect(client.lastPostPath, '/shares');
      final body = client.lastPostData as Map<String, dynamic>;
      expect(body.containsKey('caption'), isFalse);
    });

    test('shareAsPost routes ALL share types through createShare', () async {
      final datasource = _RecordingShareApiDatasource();
      final repo = ShareRepositoryApi(
        datasource: datasource,
        nativeShareService: _StubNativeShareService(),
        chatRepository: _StubChatRepository(),
      );

      final cases = <ExternalShareType, String>{
        ExternalShareType.post: 'post',
        ExternalShareType.forSale: 'for_sale',
        ExternalShareType.auction: 'auction',
        ExternalShareType.profile: 'profile',
      };

      for (final entry in cases.entries) {
        datasource.lastCall = null;
        final result = await repo.shareAsPost(
          target: ShareTarget(
            id: '${entry.key.name}-1',
            type: entry.key,
            title: '${entry.key.name} title',
            description: '${entry.key.name} description',
            imageUrl: 'https://img.example/${entry.key.name}.jpg',
            // The share eligibility rule requires a public original for Post.
            originalVisibility: entry.key == ExternalShareType.post ? 'public' : null,
          ),
          caption: 'Caption',
        );

        result.fold(
          (error) => fail('unexpected failure: $error'),
          (value) => expect(value, 'share-id'),
        );

        expect(datasource.lastCall, 'createShare');
        expect(datasource.lastTargetType, entry.value);
        expect(datasource.lastTargetId, '${entry.key.name}-1');
        expect(datasource.lastCaption, 'Caption');
      }
    });

    test(
      'sendToChat sends share_to_chat identity for ALL object types',
      () async {
        final chatRepository = _StubChatRepository();
        final repo = ShareRepositoryApi(
          datasource: _RecordingShareApiDatasource(),
          nativeShareService: _StubNativeShareService(),
          chatRepository: chatRepository,
        );

        final cases = <ExternalShareType, String>{
          ExternalShareType.post: 'post',
          ExternalShareType.forSale: 'for_sale',
          ExternalShareType.auction: 'auction',
          ExternalShareType.profile: 'profile',
        };

        for (final entry in cases.entries) {
          const resourceId = '123e4567-e89b-12d3-a456-426614174000';
          final result = await repo.sendToChat(
            target: ShareTarget(
              id: resourceId,
              type: entry.key,
              title: '${entry.key.name} title',
              description: '${entry.key.name} description',
              imageUrl: 'https://img.example/${entry.key.name}.jpg',
              originalVisibility: entry.key == ExternalShareType.post ? 'public' : null,
            ),
            roomId: 'room-1',
            senderId: 'sender-1',
            senderName: 'Sender',
          );

          result.fold((error) => fail('unexpected failure: $error'), (
            shareResult,
          ) {
            expect(shareResult.success, isTrue);
            expect(shareResult.destination, ShareDestinationType.sendToChat);
          });

          // Single shared flow: canonical room, identity-only occurrence.
          expect(chatRepository.lastChatId, 'room-1');
          expect(chatRepository.lastSenderId, 'sender-1');
          expect(chatRepository.lastSenderName, 'Sender');
          final occurrence = chatRepository.lastOccurrence;
          expect(occurrence, isNotNull);
          expect(
            occurrence!.operation,
            ChatResourceOccurrenceOperation.shareToChat,
          );
          expect(occurrence.resourceType.wireValue, entry.value);
          expect(occurrence.resourceId, resourceId);
        }
      },
    );

    test('sendToChat sends no preview or source data', () async {
      final chatRepository = _StubChatRepository();
      final repo = ShareRepositoryApi(
        datasource: _RecordingShareApiDatasource(),
        nativeShareService: _StubNativeShareService(),
        chatRepository: chatRepository,
      );

      const resourceId = '123e4567-e89b-12d3-a456-426614174000';
      final result = await repo.sendToChat(
        target: ShareTarget(
          id: resourceId,
          type: ExternalShareType.forSale,
          title: 'Priced title',
          description: 'Secret description',
          imageUrl: 'https://img.example/secret.jpg',
        ),
        roomId: 'room-9',
        senderId: 'sender-1',
        senderName: 'Sender',
      );

      result.fold(
        (error) => fail('unexpected failure: $error'),
        (shareResult) => expect(shareResult.success, isTrue),
      );

      // The chat wire carries identity only — title/price/image never leave
      // the share target. The occurrence DTO has no preview-shaped fields.
      expect(chatRepository.lastContent, isEmpty);
      expect(chatRepository.lastOccurrence!.resourceId, resourceId);
      expect(
        chatRepository.lastOccurrence!.toJson(),
        equals({
          'operation': 'share_to_chat',
          'resource_type': 'for_sale',
          'resource_id': resourceId,
        }),
      );
    });

    test('sendToChat failure surfaces the backend error', () async {
      final chatRepository = _StubChatRepository()..shouldFail = true;
      final repo = ShareRepositoryApi(
        datasource: _RecordingShareApiDatasource(),
        nativeShareService: _StubNativeShareService(),
        chatRepository: chatRepository,
      );

      const resourceId = '123e4567-e89b-12d3-a456-426614174000';
      final result = await repo.sendToChat(
        target: ShareTarget(
          id: resourceId,
          type: ExternalShareType.profile,
          title: 'Profile title',
          description: 'Profile description',
        ),
        roomId: 'room-1',
        senderId: 'sender-1',
        senderName: 'Sender',
      );

      result.fold(
        (error) => expect(error, contains('network down')),
        (_) => fail('expected failure, got success'),
      );
      expect(chatRepository.sendCalls, 1);
    });

    test('sendToChat rejects a non-UUID target id', () async {
      final chatRepository = _StubChatRepository();
      final repo = ShareRepositoryApi(
        datasource: _RecordingShareApiDatasource(),
        nativeShareService: _StubNativeShareService(),
        chatRepository: chatRepository,
      );

      final result = await repo.sendToChat(
        target: const ShareTarget(
          id: 'not-a-uuid',
          type: ExternalShareType.post,
          title: 'Post title',
          description: 'Post description',
          originalVisibility: 'public',
        ),
        roomId: 'room-1',
        senderId: 'sender-1',
        senderName: 'Sender',
      );

      result.fold(
        (error) => expect(error, contains(ShareFailure.invalidTarget.name)),
        (_) => fail('expected failure, got success'),
      );
      expect(chatRepository.sendCalls, 0);
    });

    test('sendToChatDirect sends share_to_chat identity through the atomic '
        'direct path for ALL object types', () async {
      final chatRepository = _StubChatRepository();
      final repo = ShareRepositoryApi(
        datasource: _RecordingShareApiDatasource(),
        nativeShareService: _StubNativeShareService(),
        chatRepository: chatRepository,
      );

      final cases = <ExternalShareType, String>{
        ExternalShareType.post: 'post',
        ExternalShareType.forSale: 'for_sale',
        ExternalShareType.auction: 'auction',
        ExternalShareType.profile: 'profile',
      };

      var iteration = 0;
      for (final entry in cases.entries) {
        iteration++;
        const resourceId = '123e4567-e89b-12d3-a456-426614174000';
        final result = await repo.sendToChatDirect(
          target: ShareTarget(
            id: resourceId,
            type: entry.key,
            title: '${entry.key.name} title',
            description: '${entry.key.name} description',
            imageUrl: 'https://img.example/${entry.key.name}.jpg',
            originalVisibility: entry.key == ExternalShareType.post ? 'public' : null,
          ),
          userId: 'user-2',
          senderId: 'sender-1',
          senderName: 'Sender',
        );

        result.fold((error) => fail('unexpected failure: $error'), (
          shareResult,
        ) {
          expect(shareResult.success, isTrue);
          expect(shareResult.destination, ShareDestinationType.sendToChat);
        });

        // Atomic direct path: addressed by user id, identity-only occurrence.
        expect(chatRepository.sendDirectCalls, iteration);
        expect(chatRepository.lastDirectOtherUserId, 'user-2');
        expect(chatRepository.lastDirectSenderId, 'sender-1');
        expect(chatRepository.lastDirectSenderName, 'Sender');
        final occurrence = chatRepository.lastDirectOccurrence;
        expect(occurrence, isNotNull);
        expect(
          occurrence!.operation,
          ChatResourceOccurrenceOperation.shareToChat,
        );
        expect(occurrence.resourceType.wireValue, entry.value);
        expect(occurrence.resourceId, resourceId);
        // The room-scoped send must never fire on the direct path.
        expect(chatRepository.sendCalls, 0);
      }
    });

    test('sendToChatDirect sends no preview or source data', () async {
      final chatRepository = _StubChatRepository();
      final repo = ShareRepositoryApi(
        datasource: _RecordingShareApiDatasource(),
        nativeShareService: _StubNativeShareService(),
        chatRepository: chatRepository,
      );

      const resourceId = '123e4567-e89b-12d3-a456-426614174000';
      final result = await repo.sendToChatDirect(
        target: ShareTarget(
          id: resourceId,
          type: ExternalShareType.forSale,
          title: 'Priced title',
          description: 'Secret description',
          imageUrl: 'https://img.example/secret.jpg',
        ),
        userId: 'user-2',
        senderId: 'sender-1',
        senderName: 'Sender',
      );

      result.fold(
        (error) => fail('unexpected failure: $error'),
        (shareResult) => expect(shareResult.success, isTrue),
      );

      // Same wire contract as the room path: identity only — title/price/
      // image never leave the share target; the body stays empty.
      expect(chatRepository.lastDirectContent, isEmpty);
      expect(chatRepository.lastDirectOccurrence!.resourceId, resourceId);
      expect(
        chatRepository.lastDirectOccurrence!.toJson(),
        equals({
          'operation': 'share_to_chat',
          'resource_type': 'for_sale',
          'resource_id': resourceId,
        }),
      );
    });

    test('sendToChatDirect failure surfaces the backend error', () async {
      final chatRepository = _StubChatRepository()..shouldFailDirect = true;
      final repo = ShareRepositoryApi(
        datasource: _RecordingShareApiDatasource(),
        nativeShareService: _StubNativeShareService(),
        chatRepository: chatRepository,
      );

      const resourceId = '123e4567-e89b-12d3-a456-426614174000';
      final result = await repo.sendToChatDirect(
        target: const ShareTarget(
          id: resourceId,
          type: ExternalShareType.profile,
          title: 'Profile title',
          description: 'Profile description',
        ),
        userId: 'user-2',
        senderId: 'sender-1',
        senderName: 'Sender',
      );

      result.fold(
        (error) => expect(error, contains('network down')),
        (_) => fail('expected failure, got success'),
      );
      expect(chatRepository.sendDirectCalls, 1);
    });

    test(
      'sendToChatDirect rejects a non-UUID target id before any request',
      () async {
        final chatRepository = _StubChatRepository();
        final repo = ShareRepositoryApi(
          datasource: _RecordingShareApiDatasource(),
          nativeShareService: _StubNativeShareService(),
          chatRepository: chatRepository,
        );

        final result = await repo.sendToChatDirect(
          target: const ShareTarget(
            id: 'not-a-uuid',
            type: ExternalShareType.post,
            title: 'Post title',
            description: 'Post description',
            originalVisibility: 'public',
          ),
          userId: 'user-2',
          senderId: 'sender-1',
          senderName: 'Sender',
        );

        result.fold(
          (error) => expect(error, contains(ShareFailure.invalidTarget.name)),
          (_) => fail('expected failure, got success'),
        );
        expect(chatRepository.sendDirectCalls, 0);
        expect(chatRepository.sendCalls, 0);
      },
    );

    test('copyLink for profile shares emits the public profile URL', () async {
      final nativeShareService = _StubNativeShareService();
      final repo = ShareRepositoryApi(
        datasource: _RecordingShareApiDatasource(),
        nativeShareService: nativeShareService,
        chatRepository: _StubChatRepository(),
      );

      final result = await repo.shareViaExternal(
        target: ShareTarget(
          id: 'profile-1',
          type: ExternalShareType.profile,
          title: 'Profile title',
          description: 'Profile description',
        ),
        destination: ShareDestinationType.copyLink,
        shareText: 'Profile title\n\n${kPublicBaseUrl}/profile/profile-1',
      );

      result.fold((error) => fail('unexpected failure: $error'), (shareResult) {
        expect(shareResult.success, isTrue);
        expect(shareResult.destination, ShareDestinationType.copyLink);
      });

      expect(
        nativeShareService.lastCopiedText,
        equals('$kPublicBaseUrl/profile/profile-1'),
      );
    });
  });
}
