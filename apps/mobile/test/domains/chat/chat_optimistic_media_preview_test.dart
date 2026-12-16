// CHAT SEND LIFECYCLE — ONE AUTHORITY.
//
// The notifier owns the whole logical send: the optimistic row appears at the
// moment Send is tapped, the local files upload inside that lifecycle, and a
// retry resumes at the stage that failed (upload or persist) under the SAME
// idempotency key. The screen/composer no longer uploads or guards sends, and
// local file paths never reach the wire.
import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/core/providers/core_providers.dart';
import 'package:hishumi/core/services/s3_service.dart';
import 'package:hishumi/domains/chat/chat/data/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_notifier.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/message_bubble.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/widgets/media_tile.dart';
import 'package:intl/date_symbol_data_local.dart';

const _roomId = 'room_1';
const _me = 'me';
const _photoPath = '/tmp/photo.jpg';
const _clipPath = '/tmp/clip.mp4';

MediaPendingItem _local(String path) => MediaPendingItem(File(path));

MediaPendingItem _uploaded(String path, String assetId) {
  return MediaPendingItem(File(path))
    ..assetId = assetId
    ..phase = MediaUploadPhase.uploaded
    ..url = 'https://cdn.example.test/${File(path).uri.pathSegments.last}';
}

class _GatedS3 extends Fake implements S3Service {
  Completer<void>? gate;
  int uploadCalls = 0;
  final List<String> uploadedPaths = [];
  Set<String> failPaths = {};

  @override
  void Function(int sent, int total)? onPutProgress;

  void hold() => gate = Completer<void>();

  void release() {
    final pending = gate;
    gate = null;
    pending?.complete();
  }

  @override
  Future<Result<ChatMediaUpload>> uploadChatMedia({
    required String roomId,
    required File file,
  }) async {
    uploadCalls++;
    uploadedPaths.add(file.path);

    final pending = gate;
    if (pending != null) await pending.future;

    if (failPaths.contains(file.path)) {
      return Result.error('upload failed');
    }
    return Result.success(
      ChatMediaUpload(
        assetId: 'asset-$uploadCalls',
        readUrl: 'https://cdn.example.test/${file.path}',
      ),
    );
  }
}

class _GatedRepository extends Fake implements ChatRepository {
  bool failNextSend = false;
  int sendCalls = 0;
  List<List<String>> mediaPerAttempt = [];
  List<String> keys = [];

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
    mediaPerAttempt = [...mediaPerAttempt, List.of(mediaAssetIds)];
    keys = [...keys, idempotencyKey ?? ''];

    if (failNextSend) {
      failNextSend = false;
      return Result.error('send failed');
    }

    return Result.success(
      Message(
        id: 'srv_$sendCalls',
        chatId: chatId,
        senderId: senderId,
        senderName: senderName,
        content: content,
        type: type,
        hasMedia: mediaAssetIds.isNotEmpty,
        createdAt: DateTime.utc(2026, 6, 1, 3),
        status: MessageStatus.sent,
      ),
    );
  }
}

void main() {
  late _GatedRepository repo;
  late _GatedS3 s3;
  late ProviderContainer container;

  setUpAll(() => initializeDateFormatting());

  setUp(() {
    repo = _GatedRepository();
    s3 = _GatedS3();
    container = ProviderContainer(
      overrides: [
        chatRepositoryProvider.overrideWithValue(repo),
        s3ServiceProvider.overrideWithValue(s3),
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
    'the optimistic row exists BEFORE upload and carries per-file state',
    () async {
      s3.hold();

      final pending = notifier().sendMessage(
        senderId: _me,
        senderName: 'Me',
        content: '',
        attachments: [_local(_photoPath)],
      );

      final row = threadState().messages.single;
      expect(row.status, MessageStatus.sending);
      expect(row.content, isEmpty);
      expect(row.hasMedia, isTrue);
      expect(row.localMedia.single.path, _photoPath);
      expect(
        row.localMedia.single.state,
        LocalMediaState.uploading,
        reason: 'Send is the transition: the bubble renders the upload itself',
      );
      expect(repo.sendCalls, 0, reason: 'nothing is persisted before upload');
      expect(threadState().isSending, isTrue);

      s3.release();
      final sent = await pending;

      expect(sent, isNotNull);
      expect(repo.sendCalls, 1);
      expect(repo.mediaPerAttempt.single, ['asset-1']);
      expect(
        threadState().messages.single.localMedia,
        isEmpty,
        reason: 'the server row replaces the optimistic row',
      );
      expect(threadState().isSending, isFalse);
    },
  );

  test(
    'one in-flight send: a second Send is rejected by the same authority',
    () async {
      s3.hold();

      final first = notifier().sendMessage(
        senderId: _me,
        senderName: 'Me',
        content: '',
        attachments: [_local(_photoPath)],
      );
      final second = await notifier().sendMessage(
        senderId: _me,
        senderName: 'Me',
        content: '',
        attachments: [_local(_clipPath)],
      );

      expect(second, isNull);
      expect(s3.uploadCalls, 1);
      expect(threadState().messages, hasLength(1));

      s3.release();
      await first;
      expect(repo.sendCalls, 1);
    },
  );

  test(
    'upload-stage retry re-uploads only the failed file and never persists early',
    () async {
      // One file already reached the room; the other failed mid-upload.
      s3.failPaths = {_photoPath};

      final first = await notifier().sendMessage(
        senderId: _me,
        senderName: 'Me',
        content: '',
        attachments: [_uploaded(_clipPath, 'asset-clip'), _local(_photoPath)],
      );

      expect(first, isNull);
      expect(repo.sendCalls, 0, reason: 'a failed upload must not send');
      expect(s3.uploadedPaths, [
        _photoPath,
      ], reason: 'an already-uploaded file is never re-uploaded');

      final failed = threadState().messages.single;
      expect(failed.status, MessageStatus.failed);
      expect(failed.localMedia[0].state, LocalMediaState.uploaded);
      expect(failed.localMedia[1].state, LocalMediaState.failed);
      expect(threadState().isSending, isFalse);

      s3.failPaths = {};
      final retried = await notifier().retrySend(failed.id);

      expect(retried, isNotNull);
      expect(
        s3.uploadedPaths,
        [_photoPath, _photoPath],
        reason: 'retry resumes at the upload stage for the failed file ONLY',
      );
      expect(repo.sendCalls, 1);
      expect(repo.mediaPerAttempt.single, ['asset-clip', 'asset-2']);
      expect(threadState().messages.single.status, MessageStatus.sent);
    },
  );

  test(
    'persist-stage retry reuses the asset ids and never re-uploads',
    () async {
      repo.failNextSend = true;

      final first = await notifier().sendMessage(
        senderId: _me,
        senderName: 'Me',
        content: 'halo',
        attachments: [_uploaded(_photoPath, 'asset-photo')],
      );

      expect(first, isNull);
      expect(s3.uploadCalls, 0);
      final failed = threadState().messages.single;
      expect(failed.status, MessageStatus.failed);
      expect(failed.localMedia.single.state, LocalMediaState.uploaded);

      final retried = await notifier().retrySend(failed.id);

      expect(retried, isNotNull);
      expect(s3.uploadCalls, 0, reason: 'a persist retry never uploads again');
      expect(repo.mediaPerAttempt, [
        ['asset-photo'],
        ['asset-photo'],
      ]);
      expect(repo.keys[0], repo.keys[1]);
      expect(threadState().messages, hasLength(1));
      expect(threadState().messages.single.id, 'srv_2');
    },
  );

  test('the competitors stay dead', () {
    final notifierSource = File(
      'lib/domains/chat/chat/presentation/providers/chat_notifier.dart',
    ).readAsStringSync();
    final screenSource = File(
      'lib/domains/chat/chat/presentation/screens/chat_detail_screen.dart',
    ).readAsStringSync();
    final stripSource = File(
      'lib/shared/widgets/pending_media_strip.dart',
    ).readAsStringSync();

    // Placeholder text for a media send: the row renders the real files.
    expect(notifierSource.contains('Mengirim media'), isFalse);

    // Screen-owned send lifecycle and its duplicate guard.
    expect(screenSource.contains('_isSendingMessage'), isFalse);
    expect(
      screenSource.contains('MediaUploadOrchestrator.uploadPending'),
      isFalse,
    );

    // Retry payload keyed separately from the row it drives.
    expect(notifierSource.contains('_pendingSends'), isFalse);
    expect(notifierSource.contains('class _PendingSend'), isFalse);

    // Second local-media renderer inside the composer strip.
    expect(stripSource.contains('Image.file'), isFalse);
  });

  testWidgets('the bubble renders per-file upload state on the shared tile', (
    tester,
  ) async {
    await tester.pumpWidget(
      ProviderScope(
        child: MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(
            body: SingleChildScrollView(
              child: MessageBubble(
                message: Message(
                  id: 'local_1',
                  chatId: _roomId,
                  senderId: _me,
                  senderName: 'Me',
                  content: '',
                  hasMedia: true,
                  localMedia: const [
                    LocalMediaPreview(
                      path: _photoPath,
                      isVideo: false,
                      state: LocalMediaState.uploading,
                      progress: 0.5,
                    ),
                    LocalMediaPreview(
                      path: _clipPath,
                      isVideo: true,
                      state: LocalMediaState.failed,
                    ),
                  ],
                  createdAt: DateTime.utc(2026, 6, 1, 3),
                  status: MessageStatus.sending,
                ),
                isFromUser: true,
                currentUserId: _me,
              ),
            ),
          ),
        ),
      ),
    );
    await tester.pump();

    final tiles = tester.widgetList<MediaTile>(find.byType(MediaTile)).toList();
    expect(tiles, hasLength(2));
    expect(tiles.first.localPath, _photoPath);
    expect(tiles.first.status, MediaProcessingStatus.ready);
    expect(tiles.last.kind, MediaKind.video);
    expect(tiles.last.status, MediaProcessingStatus.failed);

    final progress = tester.widget<CircularProgressIndicator>(
      find.byType(CircularProgressIndicator),
    );
    expect(progress.value, 0.5);
    expect(find.text('Mengirim media…'), findsNothing);
  });
}
