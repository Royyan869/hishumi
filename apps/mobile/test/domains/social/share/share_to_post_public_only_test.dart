// TASK 4 — unified public-only Post sharing across EVERY channel:
// Share to Post, Share to Chat, external share and copy link. For Sale, Auction
// and Profile are deliberately unaffected.

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/social/share/data/datasources/share_api_datasource.dart';
import 'package:hishumi/domains/social/share/data/remote/native_share_service.dart';
import 'package:hishumi/domains/social/share/data/repositories/share_repository_api.dart';
import 'package:hishumi/domains/social/share/domain/domain.dart';
import 'package:hishumi/domains/social/share/domain/entities/share_eligibility.dart';
import 'package:hishumi/domains/social/share/presentation/labels/share_failure_labels.dart';
import 'package:hishumi/domains/social/share/presentation/providers/share_providers.dart';
import 'package:hishumi/domains/social/share/presentation/widgets/share_as_post_dialog.dart';
import 'package:hishumi/domains/social/share/presentation/widgets/share_bottom_sheet.dart';
import 'package:hishumi/domains/social/share/presentation/widgets/share_button_grid.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

class _StubShareRepository implements ShareRepository {
  _StubShareRepository({this.projection});

  final Map<String, dynamic>? projection;

  @override
  Future<Result<String>> shareAsPost({
    required ShareTarget target,
    String? caption,
  }) async => Result.success('new-post-id');

  @override
  Future<Result<ResourceProjection>> fetchResourceProjection({
    required ShareTarget target,
  }) async => Result.success(ResourceProjection.fromJson(projection!));

  @override
  Future<Result<ShareResult>> shareViaExternal({
    required ShareTarget target,
    required ShareDestinationType destination,
    required String shareText,
  }) async => Result.success(ShareResult.success(destination));

  @override
  Future<Result<ShareResult>> sendToChat({
    required ShareTarget target,
    required String roomId,
    required String senderId,
    required String senderName,
    String? message,
  }) async => Result.success(ShareResult.success(ShareDestinationType.sendToChat));

  @override
  Future<Result<ShareResult>> sendToChatDirect({
    required ShareTarget target,
    required String userId,
    required String senderId,
    required String senderName,
    String? message,
  }) async => Result.success(ShareResult.success(ShareDestinationType.sendToChat));
}

class _StubChatRepository implements ChatRepository {
  ChatResourceOccurrenceRequest? lastOccurrence;
  String? lastRoomId;
  Result<Message>? sendResult;
  Result<DirectMessageSendResult>? directResult;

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
    lastRoomId = chatId;
    lastOccurrence = resourceOccurrence;
    return sendResult ??
        Result.success(
          Message(
            id: 'msg-1',
            chatId: chatId,
            senderId: senderId,
            senderName: senderName,
            content: content,
            createdAt: DateTime.utc(2026, 1, 1),
          ),
        );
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
    lastOccurrence = resourceOccurrence;
    return directResult ??
        Result.success(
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

class _StubNativeShareService implements NativeShareService {
  String? lastCopiedText;

  @override
  Future<Result<bool>> copyToClipboard({required String text}) async {
    lastCopiedText = text;
    return Result.success(true);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _ThrowingApiClient implements ApiClient {
  _ThrowingApiClient(this.exception);

  final ApiException exception;

  @override
  Future<Response<T>> post<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw exception;

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

Map<String, dynamic> _liveProjection() => {
  'state': 'LIVE',
  'resource_type': 'post',
  'resource_id': '11111111-1111-1111-1111-111111111111',
  'viewer_capabilities': {
    'can_view': true,
    'can_interact': false,
    'can_manage': false,
    'blocked_by_tombstone': false,
  },
  'post': {
    'caption': 'Konten contoh',
    'media': <dynamic>[],
    'lifecycle': 'active',
    'created_at': '2026-10-18T00:00:00Z',
    'author': {
      'id': '22222222-2222-2222-2222-222222222222',
      'username': 'budi',
      'lifecycle': 'active',
    },
  },
};

Widget _wrap(Widget child, {ShareRepository? repository}) {
  return ProviderScope(
    overrides: [
      shareRepositoryProvider.overrideWithValue(
        repository ?? _StubShareRepository(projection: _liveProjection()),
      ),
    ],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(body: SingleChildScrollView(child: child)),
    ),
  );
}

ShareTarget _post({String? visibility}) => ShareTarget(
  id: '11111111-1111-1111-1111-111111111111',
  type: ExternalShareType.post,
  title: 'Post',
  description: 'desc',
  originalVisibility: visibility,
);

ElevatedButton _publishButton(WidgetTester tester) => tester.widget<ElevatedButton>(
  find.widgetWithText(ElevatedButton, 'Bagikan ke Feed'),
);

void main() {
  group('one canonical rule for all four channels', () {
    test('public Post is eligible through every channel', () {
      final target = _post(visibility: 'public');
      expect(canShare(target), isTrue);
      expect(canShareAsPost(target), isTrue);
      expect(canShareToChat(target), isTrue);
      expect(canShareExternally(target), isTrue);
    });

    for (final visibility in ['followers_only', 'private']) {
      test('$visibility Post is ineligible through every channel', () {
        final target = _post(visibility: visibility);
        expect(canShare(target), isFalse);
        expect(canShareAsPost(target), isFalse);
        expect(canShareToChat(target), isFalse);
        expect(canShareExternally(target), isFalse);
      });
    }

    test('unknown / missing visibility fails closed for every channel', () {
      for (final target in [_post(), _post(visibility: 'something_else')]) {
        expect(canShare(target), isFalse);
        expect(canShareAsPost(target), isFalse);
        expect(canShareToChat(target), isFalse);
        expect(canShareExternally(target), isFalse);
      }
    });

    test('For Sale, Auction and Profile remain shareable on every channel', () {
      for (final type in [
        ExternalShareType.forSale,
        ExternalShareType.auction,
        ExternalShareType.profile,
      ]) {
        final target = ShareTarget(id: 'x', type: type, title: 't', description: 'd');
        expect(canShare(target), isTrue, reason: '$type');
        expect(canShareToChat(target), isTrue, reason: '$type');
        expect(canShareExternally(target), isTrue, reason: '$type');
      }
    });
  });

  group('share composer — every channel disabled for non-public Post', () {
    testWidgets('public Post keeps every share action enabled', (tester) async {
      await tester.pumpWidget(
        _wrap(ShareAsPostDialog(target: _post(visibility: 'public'))),
      );
      await tester.pumpAndSettle();

      expect(_publishButton(tester).onPressed, isNotNull);
      for (final label in ['Chat', 'Salin Tautan', 'Lainnya']) {
        final button = tester.widget<TextButton>(
          find.widgetWithText(TextButton, label),
        );
        expect(button.onPressed, isNotNull, reason: '$label');
      }
      expect(
        find.text('Konten ini hanya dapat dibagikan jika visibilitasnya Public.'),
        findsNothing,
      );
    });

    for (final visibility in ['followers_only', 'private']) {
      testWidgets('$visibility disables all four channels with an explanation', (
        tester,
      ) async {
        await tester.pumpWidget(
          _wrap(ShareAsPostDialog(target: _post(visibility: visibility))),
        );
        await tester.pumpAndSettle();

        expect(_publishButton(tester).onPressed, isNull);
        for (final label in ['Chat', 'Salin Tautan', 'Lainnya']) {
          final button = tester.widget<TextButton>(
            find.widgetWithText(TextButton, label),
          );
          expect(button.onPressed, isNull, reason: '$label must be disabled');
        }
        expect(
          find.text(
            'Konten ini hanya dapat dibagikan jika visibilitasnya Public.',
          ),
          findsOneWidget,
        );
      });
    }

    testWidgets('missing visibility fails closed for all channels', (tester) async {
      await tester.pumpWidget(_wrap(ShareAsPostDialog(target: _post())));
      await tester.pumpAndSettle();

      expect(_publishButton(tester).onPressed, isNull);
      for (final label in ['Chat', 'Salin Tautan', 'Lainnya']) {
        final button = tester.widget<TextButton>(
          find.widgetWithText(TextButton, label),
        );
        expect(button.onPressed, isNull, reason: '$label');
      }
      expect(
        find.text(
          'Konten ini hanya dapat dibagikan jika visibilitasnya Public.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('destination grid disables every share channel', (tester) async {
      await tester.pumpWidget(
        _wrap(ShareBottomSheet(target: _post(visibility: 'followers_only'))),
      );
      await tester.pumpAndSettle();

      expect(
        find.text(
          'Konten ini hanya dapat dibagikan jika visibilitasnya Public.',
        ),
        findsOneWidget,
      );
      final grid = find.byType(ShareButtonGrid);
      final tiles = tester.widgetList<InkWell>(
        find.descendant(of: grid, matching: find.byType(InkWell)),
      );
      // All 8 grid destinations are share channels; none may be tappable.
      expect(tiles.length, 8);
      for (final tile in tiles) {
        expect(tile.onTap, isNull);
      }
    });

    testWidgets('non-Post targets keep every channel enabled', (tester) async {
      for (final type in [ExternalShareType.forSale, ExternalShareType.auction]) {
        await tester.pumpWidget(
          _wrap(
            ShareAsPostDialog(
              target: ShareTarget(
                id: 'x',
                type: type,
                title: 't',
                description: 'd',
              ),
            ),
          ),
        );
        await tester.pumpAndSettle();
        expect(_publishButton(tester).onPressed, isNotNull, reason: '$type');
        for (final label in ['Chat', 'Salin Tautan', 'Lainnya']) {
          final button = tester.widget<TextButton>(
            find.widgetWithText(TextButton, label),
          );
          expect(button.onPressed, isNotNull, reason: '$type / $label');
        }
      }
    });
  });

  group('repository authority — no channel can send a non-public Post', () {
    ShareRepository buildRepo({
      required _StubChatRepository chat,
      required _StubNativeShareService native,
    }) =>
        ShareRepositoryApi(
          datasource: ShareApiDatasource(_ThrowingApiClient(
            const ForbiddenException(message: 'unused'),
          )),
          nativeShareService: native,
          chatRepository: chat,
        );

    test('shareAsPost rejects non-public', () async {
      final repo = buildRepo(
        chat: _StubChatRepository(),
        native: _StubNativeShareService(),
      );
      final result = await repo.shareAsPost(target: _post(visibility: 'private'));
      expect(result.isError, isTrue);
      expect(result.error, ShareFailure.repostOriginalNotPublic.name);
    });

    test('sendToChat and sendToChatDirect reject non-public', () async {
      final chatRepository = _StubChatRepository();
      final repo = buildRepo(chat: chatRepository, native: _StubNativeShareService());
      for (final visibility in ['followers_only', 'private']) {
        final target = _post(visibility: visibility);
        final room = await repo.sendToChat(
          target: target,
          roomId: 'room-1',
          senderId: 'sender-1',
          senderName: 'Sender',
        );
        expect(room.isError, isTrue);
        expect(room.error, ShareFailure.shareOriginalNotPublic.name);

        final direct = await repo.sendToChatDirect(
          target: target,
          userId: 'user-2',
          senderId: 'sender-1',
          senderName: 'Sender',
        );
        expect(direct.isError, isTrue);
        expect(direct.error, ShareFailure.shareOriginalNotPublic.name);
      }
      expect(chatRepository.lastOccurrence, isNull);
    });

    test('copy link and external share reject non-public and never copy a URL',
        () async {
      final native = _StubNativeShareService();
      final repo = buildRepo(chat: _StubChatRepository(), native: native);
      for (final destination in [
        ShareDestinationType.copyLink,
        ShareDestinationType.whatsapp,
        ShareDestinationType.more,
      ]) {
        final result = await repo.shareViaExternal(
          target: _post(visibility: 'private'),
          destination: destination,
          shareText: 'text',
        );
        expect(result.isError, isTrue, reason: '$destination');
        expect(result.error, ShareFailure.shareOriginalNotPublic.name);
      }
      expect(native.lastCopiedText, isNull);
    });

    test('public Post and commerce targets keep every channel working',
        () async {
      final chatRepository = _StubChatRepository();
      final native = _StubNativeShareService();
      final repo = buildRepo(chat: chatRepository, native: native);

      final chat = await repo.sendToChat(
        target: _post(visibility: 'public'),
        roomId: 'room-1',
        senderId: 'sender-1',
        senderName: 'Sender',
      );
      expect(chat.isSuccess, isTrue);
      expect(chatRepository.lastOccurrence!.resourceId, _post().id);
      expect(
        chatRepository.lastOccurrence!.operation,
        ChatResourceOccurrenceOperation.shareToChat,
      );

      final copy = await repo.shareViaExternal(
        target: _post(visibility: 'public'),
        destination: ShareDestinationType.copyLink,
        shareText: 'text',
      );
      expect(copy.isSuccess, isTrue);
      expect(native.lastCopiedText, isNotNull);

      for (final type in [
        ExternalShareType.forSale,
        ExternalShareType.auction,
      ]) {
        final target = ShareTarget(
          id: '123e4567-e89b-12d3-a456-426614174000',
          type: type,
          title: 't',
          description: 'd',
        );
        final saleChat = await repo.sendToChat(
          target: target,
          roomId: 'room-1',
          senderId: 'sender-1',
          senderName: 'Sender',
        );
        expect(saleChat.isSuccess, isTrue, reason: '$type chat: ${saleChat.error}');
        final saleCopy = await repo.shareViaExternal(
          target: target,
          destination: ShareDestinationType.copyLink,
          shareText: 'text',
        );
        expect(saleCopy.isSuccess, isTrue, reason: '$type copy');
      }
    });
  });

  group('backend rejection mapping', () {
    ShareRepository buildRepo(ApiException exception, _StubChatRepository chat) =>
        ShareRepositoryApi(
          datasource: ShareApiDatasource(_ThrowingApiClient(exception)),
          nativeShareService: _StubNativeShareService(),
          chatRepository: chat,
        );

    test('403 REPOST_ORIGINAL_NOT_PUBLIC maps to a typed, localizable failure',
        () async {
      final repo = buildRepo(
        const ForbiddenException(
          message: 'original post is not public',
          code: repostOriginalNotPublic,
          statusCode: 403,
        ),
        _StubChatRepository(),
      );
      final result = await repo.shareAsPost(target: _post(visibility: 'public'));
      expect(result.isError, isTrue);
      expect(result.error, ShareFailure.repostOriginalNotPublic.name);
      expect(result.errorCode, repostOriginalNotPublic);
      expect(result.statusCode, 403);
      final l10n = lookupAppLocalizations(const Locale('id'));
      expect(
        shareFailureMessage(l10n, result.error),
        'Posting ulang tidak tersedia karena konten aslinya bukan Public.',
      );
    });

    test('403 SHARE_ORIGINAL_NOT_PUBLIC from chat maps to its own UX', () async {
      final chat = _StubChatRepository()
        ..sendResult = Result.error(
          'This content can only be shared when its visibility is Public.',
          code: shareOriginalNotPublic,
          statusCode: 403,
        );
      final repo = buildRepo(
        const ForbiddenException(message: 'unused'),
        chat,
      );
      final result = await repo.sendToChat(
        target: _post(visibility: 'public'),
        roomId: 'room-1',
        senderId: 'sender-1',
        senderName: 'Sender',
      );
      expect(result.isError, isTrue);
      expect(result.error, ShareFailure.shareOriginalNotPublic.name);
      final l10n = lookupAppLocalizations(const Locale('id'));
      expect(
        shareFailureMessage(l10n, result.error),
        'Konten ini tidak dapat dibagikan karena visibilitasnya bukan Public.',
      );
    });

    test('a different 403 keeps its own handling', () async {
      final chat = _StubChatRepository()
        ..sendResult = Result.error(
          'email verification required',
          code: emailVerificationRequired,
          statusCode: 403,
        );
      final repo = buildRepo(
        const ForbiddenException(
          message: 'email verification required',
          code: emailVerificationRequired,
          statusCode: 403,
        ),
        chat,
      );
      final share = await repo.shareAsPost(target: _post(visibility: 'public'));
      expect(share.errorCode, emailVerificationRequired);
      expect(share.error, 'email verification required');

      final chatResult = await repo.sendToChat(
        target: _post(visibility: 'public'),
        roomId: 'room-1',
        senderId: 'sender-1',
        senderName: 'Sender',
      );
      expect(chatResult.error, 'email verification required');
      expect(chatResult.error, isNot(ShareFailure.shareOriginalNotPublic.name));
    });
  });
}
