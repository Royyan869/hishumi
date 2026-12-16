import 'dart:async';
import 'dart:io';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/auction_providers.dart'
    show auctionRepositoryProvider;
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart'
    show forSaleRepositoryProvider;
import 'package:hishumi/domains/social/post/post.dart';
import 'package:hishumi/shared/creation/creation_failure.dart';
import 'package:hishumi/shared/creation/creation_lifecycle.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:shared_preferences/shared_preferences.dart';

// ============================================================================
// CREATION LIFECYCLE — canonical contract for Post / ForSale / Auction
//
// One intent = one idempotency key; upload happens at commit (never at pick);
// backend confirmation is the only success; retries reuse URLs and the SAME
// key; dismiss is allowed only before any media reached S3.
// ============================================================================

class _FakeS3Service extends S3Service {
  int imageUploads = 0;
  int videoUploads = 0;

  /// When non-null, the Nth image upload (1-based) fails once.
  int? failOnImageUploadNumber;
  String failMessage = 'S3 down';

  @override
  Future<Result<MediaEntity>> uploadImageWithBlurhash(
    File imageFile, {
    required String folder,
    String? creationIntentId,
  }) async {
    imageUploads += 1;
    if (failOnImageUploadNumber == imageUploads) {
      failOnImageUploadNumber = null;
      return Result.error(failMessage);
    }
    return Result.success(
      MediaEntity(
        id: 'img-$imageUploads',
        originalUrl: 'https://cdn.test/$folder/img-$imageUploads.jpg',
        type: MediaType.image,
        blurhash: 'blur-$imageUploads',
        createdAt: DateTime.utc(2026, 1, 1),
      ),
    );
  }

  @override
  Future<Result<S3UploadResult>> uploadImageWithMeta(
    File imageFile, {
    required String folder,
    String? creationIntentId,
  }) async {
    imageUploads += 1;
    if (failOnImageUploadNumber == imageUploads) {
      failOnImageUploadNumber = null;
      return Result.error(failMessage);
    }
    return Result.success(
      S3UploadResult(
        key: '$folder/img-$imageUploads.jpg',
        url: 'https://cdn.test/$folder/img-$imageUploads.jpg',
      ),
    );
  }

  @override
  Future<Result<S3UploadResult>> uploadVideoWithMeta(
    File videoFile, {
    required String folder,
    String? creationIntentId,
  }) async {
    videoUploads += 1;
    return Result.success(
      S3UploadResult(
        key: '$folder/vid-$videoUploads.mp4',
        url: 'https://cdn.test/$folder/vid-$videoUploads.mp4',
      ),
    );
  }
}

class _RecordingPostRepository implements PostRepository {
  int createCalls = 0;
  String? lastIdempotencyKey;
  List<String> lastMediaUrls = [];
  bool failNextCreate = false;

  /// When set, the next create fails with this machine-readable code.
  String? failNextCreateCode;

  /// Test hook: awaited before the create result is produced (in-flight gate).
  Future<void> Function()? onBeforeCreate;

  @override
  Future<Result<Post>> createPost({
    required String authorId,
    String? authorUsername,
    String? authorAvatarUrl,
    required String post,
    List<MediaEntity> media = const [],
    List<String> tags = const [],
    List<MentionOccurrence> mentions = const [],
    List<String> taggedUserIds = const [],
    PostSettings settings = const PostSettings(),
    PostLocationInfo? location,
    String? idempotencyKey,
  }) async {
    createCalls += 1;
    lastIdempotencyKey = idempotencyKey;
    lastMediaUrls = [for (final m in media) m.originalUrl];
    final gate = onBeforeCreate;
    if (gate != null) {
      await gate();
    }
    if (failNextCreate) {
      failNextCreate = false;
      final code = failNextCreateCode;
      failNextCreateCode = null;
      return Result.error('create rejected', code: code);
    }
    return Result.success(
      Post(
        id: 'post-1',
        post: post,
        authorId: authorId,
        status: PostStatus.active,
        media: media,
        engagement: const PostEngagement(),
        createdAt: DateTime.utc(2026, 1, 1),
        updatedAt: DateTime.utc(2026, 1, 1),
      ),
    );
  }

  // ── unused members ──
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _RecordingForSaleRepository implements ForSaleRepository {
  int createCalls = 0;
  String? lastIdempotencyKey;
  List<String> lastMediaUrls = [];
  List<String> lastShippingSetupIds = [];
  ForSaleInventoryModel? lastInventoryModel;
  ForSaleVisibility? lastVisibility;
  String? lastChatRoomId;
  bool failNextCreate = false;

  @override
  Future<Result<ForSale>> createForSale(
    CreateForSaleRequest request, {
    String? idempotencyKey,
  }) async {
    createCalls += 1;
    lastIdempotencyKey = idempotencyKey;
    lastMediaUrls = List.of(request.mediaUrls);
    lastShippingSetupIds = List.of(request.shippingSetupIds);
    lastInventoryModel = request.inventoryModel;
    lastVisibility = request.visibility;
    lastChatRoomId = request.chatRoomId;
    if (failNextCreate) {
      failNextCreate = false;
      return Result.error('create rejected');
    }
    return Result.success(
      ForSale(
        forSaleId: 'for-sale-1',
        sellerId: 'seller-1',
        title: request.title,
        description: request.description,
        price: request.price.toDouble(),
        stock: request.quantity,
        inventoryModel: request.inventoryModel,
        status: ForSaleStatus.active,
        isNegotiable: request.negotiationEnabled,
        certificates: request.certificates,
        createdAt: DateTime.utc(2026, 1, 1),
        updatedAt: DateTime.utc(2026, 1, 1),
      ),
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _RecordingAuctionRepository implements AuctionRepository {
  int createCalls = 0;
  String? lastIdempotencyKey;
  List<String> lastMediaUrls = [];
  List<String> lastShippingSetupIds = [];
  bool failNextCreate = false;

  @override
  Future<Result<Auction>> createAuction({
    required String sellerId,
    String? sellerUsername,
    String? sellerFarmName,
    String? sellerAvatar,
    required String title,
    required String description,
    required List<String> mediaUrls,
    required KoiDetails koiDetails,
    required int openingBid,
    required int bidIncrement,
    int? buyNowPrice,
    required String startMode,
    DateTime? scheduledStartAt,
    required DateTime endAt,
    required PreparationTime preparationTime,
    List<String> shippingSetupIds = const [],
    String? idempotencyKey,
  }) async {
    createCalls += 1;
    lastIdempotencyKey = idempotencyKey;
    lastMediaUrls = List.of(mediaUrls);
    lastShippingSetupIds = List.of(shippingSetupIds);
    if (failNextCreate) {
      failNextCreate = false;
      return Result.error('create rejected');
    }
    return Result.success(
      Auction(
        id: 'auction-1',
        sellerId: sellerId,
        title: title,
        description: description,
        koiDetails: koiDetails,
        openingBid: openingBid,
        currentBid: openingBid,
        bidIncrement: bidIncrement,
        startTime: DateTime.utc(2026, 1, 1),
        endTime: DateTime.utc(2026, 1, 2),
        status: AuctionStatus.active,
        createdAt: DateTime.utc(2026, 1, 1),
      ),
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

ProviderContainer _container({
  required _FakeS3Service s3,
  required _RecordingPostRepository contentRepo,
  required _RecordingForSaleRepository forSaleRepo,
  required _RecordingAuctionRepository auctionRepo,
}) {
  SharedPreferences.setMockInitialValues({});
  final c = ProviderContainer(
    overrides: [
      s3ServiceProvider.overrideWithValue(s3),
      postRepositoryProvider.overrideWithValue(contentRepo),
      forSaleRepositoryProvider.overrideWithValue(forSaleRepo),
      auctionRepositoryProvider.overrideWithValue(auctionRepo),
    ],
  );
  // Root manager must be alive for the whole test.
  final notifier = c.read(creationLifecycleProvider.notifier);
  // Point staging at a temp dir so submit()'s file staging is hermetic.
  final staging = Directory.systemTemp.createTempSync('creation_staging_test');
  notifier.debugStagingRoot = staging.path;
  addTearDown(() {
    if (staging.existsSync()) {
      staging.deleteSync(recursive: true);
    }
  });
  return c;
}

File _tempSourceFile(String name) {
  final f = File('${Directory.systemTemp.path}/$name');
  f.writeAsStringSync('bytes');
  addTearDown(() {
    if (f.existsSync()) f.deleteSync();
  });
  return f;
}

PostCreationPayload _contentPayload() => const PostCreationPayload(
  authorId: 'author-1',
  authorUsername: 'author',
  content: 'hello',
  hashtags: ['koi'],
  mentions: [],
  taggedUserIds: [],
  visibility: 'Public',
);

ForSaleCreationPayload _forSalePayload() => const ForSaleCreationPayload(
  title: 'Kohaku',
  description: 'desc',
  price: 100000,
  quantity: 1,
  inventoryModel: ForSaleInventoryModel.unique,
  negotiationEnabled: false,
  varietyCustom: 'Kohaku',
  sizeCm: 50,
  ageMonths: 12,
  certificates: [],
  shippingSetupIds: ['ship-1'],
  preparationTime: PreparationTime.days1_3,
);

AuctionCreationPayload _auctionPayload() => AuctionCreationPayload(
  sellerId: 'seller-1',
  title: 'Lelang Kohaku',
  description: 'desc',
  koiDetails: KoiDetails(
    variety: 'Kohaku',
    sizeInCm: 50,
    ageInMonths: 12,
    gender: 'male',
    certificates: [],
  ),
  openingBid: 100000,
  bidIncrement: 10000,
  startMode: 'now',
  endAt: DateTime.utc(2026, 1, 2),
  preparationTime: PreparationTime.days1_3,
  shippingSetupIds: ['ship-1'],
);

Future<CreationIntent> _waitForTerminal(CreationIntent intent) async {
  // `done` completes once (first terminal transition). After a retry the
  // intent processes again, so poll the phase for the FINAL terminal state.
  while (intent.phase == CreationPhase.uploading ||
      intent.phase == CreationPhase.creating) {
    await Future<void>.delayed(Duration.zero);
  }
  return intent;
}

Future<CreationIntent> _waitForRetryCycle(
  CreationIntent intent, {
  required CreationPhase terminal,
}) async {
  while (intent.phase != terminal) {
    await Future<void>.delayed(Duration.zero);
  }
  return intent;
}

void main() {
  group('CreationLifecycle — content', () {
    test(
      'submit uploads at commit, creates with STABLE intent id as Idempotency-Key, preserves media order',
      () async {
        final s3 = _FakeS3Service();
        final contentRepo = _RecordingPostRepository();
        final c = _container(
          s3: s3,
          contentRepo: contentRepo,
          forSaleRepo: _RecordingForSaleRepository(),
          auctionRepo: _RecordingAuctionRepository(),
        );
        addTearDown(c.dispose);

        final intent = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.content,
              description: 'hello',
              files: [_tempSourceFile('a.jpg'), _tempSourceFile('b.mp4')],
              isVideo: (f) => f.path.endsWith('.mp4'),
              payload: _contentPayload(),
            );

        expect(intent.id, isNotEmpty);
        expect(
          contentRepo.createCalls,
          0,
          reason: 'no create before upload finishes',
        );

        await _waitForTerminal(intent);

        expect(intent.phase, CreationPhase.succeeded);
        expect(intent.createdEntityId, 'post-1');
        expect(contentRepo.createCalls, 1);
        expect(
          contentRepo.lastIdempotencyKey,
          intent.id,
          reason:
              'backend key IS the intent id — never a fresh UUID per attempt',
        );
        expect(contentRepo.lastMediaUrls, [
          'https://cdn.test/images/content/img-1.jpg',
          'https://cdn.test/videos/content/vid-1.mp4',
        ]);
        expect(s3.imageUploads, 1);
        expect(s3.videoUploads, 1);

        // Completed intents auto-expire after the display window.
        await Future<void>.delayed(const Duration(milliseconds: 5100));
        expect(c.read(creationLifecycleProvider).intents, isEmpty);
      },
    );

    test('media-only Post succeeds', () async {
      final s3 = _FakeS3Service();
      final contentRepo = _RecordingPostRepository();
      final c = _container(
        s3: s3,
        contentRepo: contentRepo,
        forSaleRepo: _RecordingForSaleRepository(),
        auctionRepo: _RecordingAuctionRepository(),
      );
      addTearDown(c.dispose);

      final intent = await c
          .read(creationLifecycleProvider.notifier)
          .submit(
            kind: CreationKind.content,
            description: 'media',
            files: [_tempSourceFile('media.jpg')],
            isVideo: (_) => false,
            payload: const PostCreationPayload(
              authorId: 'author-1',
              content: '   ',
              hashtags: [],
              mentions: [],
              taggedUserIds: [],
              visibility: 'Public',
            ),
          );

      await _waitForTerminal(intent);
      expect(intent.phase, CreationPhase.succeeded);
      expect(contentRepo.createCalls, 1);
    });

    test(
      'empty Post fails before upload and remains visible for retry or dismiss',
      () async {
        final s3 = _FakeS3Service();
        final contentRepo = _RecordingPostRepository();
        final c = _container(
          s3: s3,
          contentRepo: contentRepo,
          forSaleRepo: _RecordingForSaleRepository(),
          auctionRepo: _RecordingAuctionRepository(),
        );
        addTearDown(c.dispose);

        final intent = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.content,
              description: 'empty',
              files: const [],
              payload: const PostCreationPayload(
                authorId: 'author-1',
                content: '   ',
                hashtags: [],
                mentions: [],
                taggedUserIds: [],
                visibility: 'Public',
              ),
            );

        expect(intent.phase, CreationPhase.failed);
        expect(intent.failure, CreationFailure.emptyContent);
        expect(contentRepo.createCalls, 0);
        expect(s3.imageUploads, 0);
      },
    );

    test(
      'upload failure mid-batch keeps uploaded URL; retry skips it and reuses the SAME key',
      () async {
        final s3 = _FakeS3Service();
        final contentRepo = _RecordingPostRepository();
        final c = _container(
          s3: s3,
          contentRepo: contentRepo,
          forSaleRepo: _RecordingForSaleRepository(),
          auctionRepo: _RecordingAuctionRepository(),
        );
        addTearDown(c.dispose);

        // Fail the SECOND file's upload (first already on S3).
        s3.failOnImageUploadNumber = 2;
        final intent = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.content,
              description: 'hello',
              files: [_tempSourceFile('a.jpg'), _tempSourceFile('b.jpg')],
              isVideo: (_) => false,
              payload: _contentPayload(),
            );

        await _waitForRetryCycle(intent, terminal: CreationPhase.failed);
        expect(contentRepo.createCalls, 0);
        expect(intent.media[0].uploaded, isTrue);
        expect(intent.media[1].uploaded, isFalse);
        final uploadsBeforeRetry = s3.imageUploads;

        c.read(creationLifecycleProvider.notifier).retry(intent.id);
        await _waitForRetryCycle(intent, terminal: CreationPhase.succeeded);

        expect(intent.phase, CreationPhase.succeeded);
        expect(
          s3.imageUploads,
          uploadsBeforeRetry + 1,
          reason: 'retry re-uploads ONLY the file that had no URL',
        );
        expect(contentRepo.lastIdempotencyKey, intent.id);
        expect(contentRepo.createCalls, 1);
      },
    );

    test(
      'backend create failure: retry reuses ALL uploaded URLs without re-upload, same key',
      () async {
        final s3 = _FakeS3Service();
        final contentRepo = _RecordingPostRepository();
        final c = _container(
          s3: s3,
          contentRepo: contentRepo,
          forSaleRepo: _RecordingForSaleRepository(),
          auctionRepo: _RecordingAuctionRepository(),
        );
        addTearDown(c.dispose);

        contentRepo.failNextCreate = true;
        final intent = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.content,
              description: 'hello',
              files: [_tempSourceFile('a.jpg')],
              isVideo: (_) => false,
              payload: _contentPayload(),
            );
        await _waitForRetryCycle(intent, terminal: CreationPhase.failed);
        expect(s3.imageUploads, 1);
        expect(contentRepo.lastIdempotencyKey, intent.id);

        c.read(creationLifecycleProvider.notifier).retry(intent.id);
        await _waitForRetryCycle(intent, terminal: CreationPhase.succeeded);

        expect(intent.phase, CreationPhase.succeeded);
        expect(
          s3.imageUploads,
          1,
          reason: 'retry must NOT re-upload a file that already has a URL',
        );
        expect(contentRepo.createCalls, 2);
        expect(
          contentRepo.lastIdempotencyKey,
          intent.id,
          reason: 'SAME key on retry',
        );
      },
    );

    test(
      'dismiss is allowed for ANY failed intent — uploaded media no longer strands the task (explicit user action removes it)',
      () async {
        final s3 = _FakeS3Service();
        final contentRepo = _RecordingPostRepository();
        contentRepo.failNextCreate = true;
        final c = _container(
          s3: s3,
          contentRepo: contentRepo,
          forSaleRepo: _RecordingForSaleRepository(),
          auctionRepo: _RecordingAuctionRepository(),
        );
        addTearDown(c.dispose);

        // Failure WITH uploaded media → dismiss removes it (the old
        // retry-only policy made this a permanent banner).
        final withMedia = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.content,
              description: 'a',
              files: [_tempSourceFile('a.jpg')],
              isVideo: (_) => false,
              payload: _contentPayload(),
            );
        await _waitForRetryCycle(withMedia, terminal: CreationPhase.failed);
        expect(withMedia.uploadedCount, 1);
        expect(withMedia.canDismiss, isTrue);
        await c.read(creationLifecycleProvider.notifier).dismiss(withMedia.id);
        expect(
          c.read(creationLifecycleProvider).intents.map((i) => i.id),
          isNot(contains(withMedia.id)),
        );

        // Failure with ZERO uploaded files → dismiss removes it.
        // Fail the NEXT image upload (counter already advanced by withMedia).
        s3.failOnImageUploadNumber = s3.imageUploads + 1;
        final noMedia = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.content,
              description: 'b',
              files: [_tempSourceFile('b.jpg')],
              isVideo: (_) => false,
              payload: _contentPayload(),
            );
        await _waitForRetryCycle(noMedia, terminal: CreationPhase.failed);
        expect(noMedia.uploadedCount, 0);
        expect(noMedia.canDismiss, isTrue);
        await c.read(creationLifecycleProvider.notifier).dismiss(noMedia.id);
        expect(
          c.read(creationLifecycleProvider).intents.map((i) => i.id),
          isNot(contains(noMedia.id)),
        );
      },
    );

    test(
      'dismissed failed intent stays gone after store restore (no permanent banner after restart)',
      () async {
        final s3 = _FakeS3Service();
        final contentRepo = _RecordingPostRepository();
        contentRepo.failNextCreate = true;
        final prefsStore = <String, Object>{};
        SharedPreferences.setMockInitialValues(prefsStore);
        final c = _container(
          s3: s3,
          contentRepo: contentRepo,
          forSaleRepo: _RecordingForSaleRepository(),
          auctionRepo: _RecordingAuctionRepository(),
        );
        final stagingRoot = c
            .read(creationLifecycleProvider.notifier)
            .debugStagingRoot;

        final intent = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.content,
              description: 'dismiss me',
              files: [_tempSourceFile('dismiss.jpg')],
              isVideo: (_) => false,
              payload: _contentPayload(),
            );
        await _waitForRetryCycle(intent, terminal: CreationPhase.failed);
        await c.read(creationLifecycleProvider.notifier).dismiss(intent.id);
        expect(
          c.read(creationLifecycleProvider).intents,
          isEmpty,
          reason: 'dismissed intent removed in-memory',
        );

        // Simulate restart: new container over the same persisted store.
        final prefs = await SharedPreferences.getInstance();
        final snapshot = prefs.getString('creation_intents_v1');
        // ignore: use_null_aware_elements — snapshot must be non-null to
        // restore; a null map VALUE would break setMockInitialValues typing.
        // ignore: use_null_aware_elements — snapshot must be non-null to
        // restore; a null map VALUE would break setMockInitialValues typing.
        SharedPreferences.setMockInitialValues({
          if (snapshot != null) 'creation_intents_v1': snapshot,
        });
        final c2 = ProviderContainer(
          overrides: [
            s3ServiceProvider.overrideWithValue(_FakeS3Service()),
            postRepositoryProvider.overrideWithValue(
              _RecordingPostRepository(),
            ),
            forSaleRepositoryProvider.overrideWithValue(
              _RecordingForSaleRepository(),
            ),
            auctionRepositoryProvider.overrideWithValue(
              _RecordingAuctionRepository(),
            ),
          ],
        );
        addTearDown(c2.dispose);
        c2.read(creationLifecycleProvider.notifier).debugStagingRoot =
            stagingRoot;
        await Future<void>.delayed(Duration.zero);
        await Future<void>.delayed(Duration.zero);

        expect(
          c2.read(creationLifecycleProvider).intents,
          isEmpty,
          reason: 'dismissed intent must not reappear after restart',
        );
        c.dispose();
      },
    );

    test(
      'active (uploading/creating) intents can never be dismissed',
      () async {
        final s3 = _FakeS3Service();
        final contentRepo = _RecordingPostRepository();
        final c = _container(
          s3: s3,
          contentRepo: contentRepo,
          forSaleRepo: _RecordingForSaleRepository(),
          auctionRepo: _RecordingAuctionRepository(),
        );
        addTearDown(c.dispose);

        // Gate the create so the intent sits in `creating` (active).
        final gate = Completer<void>();
        contentRepo.onBeforeCreate = () => gate.future;
        final intent = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.content,
              description: 'active',
              files: [_tempSourceFile('active.jpg')],
              isVideo: (_) => false,
              payload: _contentPayload(),
            );
        while (intent.phase != CreationPhase.creating) {
          await Future<void>.delayed(Duration.zero);
        }
        expect(intent.canDismiss, isFalse);
        await c.read(creationLifecycleProvider.notifier).dismiss(intent.id);
        expect(
          c.read(creationLifecycleProvider).intents.map((i) => i.id),
          contains(intent.id),
          reason: 'active intent must survive dismiss',
        );

        // Release the gate — the intent must still be able to succeed.
        gate.complete();
        await _waitForRetryCycle(intent, terminal: CreationPhase.succeeded);
        expect(intent.phase, CreationPhase.succeeded);
      },
    );

    test(
      'retry immediately locks the task as active: a dismiss racing the retry is refused',
      () async {
        final s3 = _FakeS3Service();
        final contentRepo = _RecordingPostRepository();
        contentRepo.failNextCreate = true;
        final c = _container(
          s3: s3,
          contentRepo: contentRepo,
          forSaleRepo: _RecordingForSaleRepository(),
          auctionRepo: _RecordingAuctionRepository(),
        );
        addTearDown(c.dispose);

        final intent = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.content,
              description: 'race',
              files: const [],
              payload: _contentPayload(),
            );
        await _waitForRetryCycle(intent, terminal: CreationPhase.failed);
        expect(contentRepo.createCalls, 1);
        final firstIntentId = intent.id;

        // Gate the retry's create so the retry stays in flight.
        final retryGate = Completer<void>();
        contentRepo.onBeforeCreate = () => retryGate.future;
        c.read(creationLifecycleProvider.notifier).retry(intent.id);
        while (intent.phase != CreationPhase.creating) {
          await Future<void>.delayed(Duration.zero);
        }

        // A dismiss racing the in-flight retry must be refused: the task
        // is active again, not failed.
        await c.read(creationLifecycleProvider.notifier).dismiss(intent.id);
        expect(
          c.read(creationLifecycleProvider).intents.map((i) => i.id),
          contains(firstIntentId),
          reason: 'dismiss must not remove an active retry',
        );

        retryGate.complete();
        await _waitForRetryCycle(intent, terminal: CreationPhase.succeeded);
        expect(contentRepo.createCalls, 2);
        expect(contentRepo.lastIdempotencyKey, firstIntentId);
        expect(intent.phase, CreationPhase.succeeded);
      },
    );

    test(
      'MEDIA_STAGING_EXPIRED failure clears uploaded URLs so retry re-uploads',
      () async {
        final s3 = _FakeS3Service();
        final contentRepo = _RecordingPostRepository();
        contentRepo.failNextCreate = true;
        contentRepo.failNextCreateCode = 'MEDIA_STAGING_EXPIRED';
        final c = _container(
          s3: s3,
          contentRepo: contentRepo,
          forSaleRepo: _RecordingForSaleRepository(),
          auctionRepo: _RecordingAuctionRepository(),
        );
        addTearDown(c.dispose);

        final intent = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.content,
              description: 'staging expired',
              files: [_tempSourceFile('expired.jpg')],
              isVideo: (_) => false,
              payload: _contentPayload(),
            );
        await _waitForRetryCycle(intent, terminal: CreationPhase.failed);
        expect(intent.errorCode, 'MEDIA_STAGING_EXPIRED');
        expect(
          intent.media.single.uploaded,
          isFalse,
          reason: 'expired URLs must be cleared for re-upload',
        );

        c.read(creationLifecycleProvider.notifier).retry(intent.id);
        await _waitForRetryCycle(intent, terminal: CreationPhase.succeeded);
        expect(intent.phase, CreationPhase.succeeded);
        expect(s3.imageUploads, 2, reason: 'retry must re-upload once');
        expect(contentRepo.lastIdempotencyKey, intent.id);
      },
    );

    test(
      'outcome-unknown failure keeps the SAME key on retry and stays dismissible',
      () async {
        final s3 = _FakeS3Service();
        final contentRepo = _RecordingPostRepository();
        contentRepo.failNextCreate = true;
        contentRepo.failNextCreateCode = 'CREATE_OUTCOME_UNKNOWN';
        final c = _container(
          s3: s3,
          contentRepo: contentRepo,
          forSaleRepo: _RecordingForSaleRepository(),
          auctionRepo: _RecordingAuctionRepository(),
        );
        addTearDown(c.dispose);

        final intent = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.content,
              description: 'unknown outcome',
              files: const [],
              payload: _contentPayload(),
            );
        await _waitForRetryCycle(intent, terminal: CreationPhase.failed);
        expect(intent.errorCode, 'CREATE_OUTCOME_UNKNOWN');
        // TEXT-ONLY intents may also be dismissed explicitly — no banner
        // is ever permanent.
        expect(intent.canDismiss, isTrue);

        c.read(creationLifecycleProvider.notifier).retry(intent.id);
        await _waitForRetryCycle(intent, terminal: CreationPhase.succeeded);
        expect(contentRepo.createCalls, 2);
        expect(
          contentRepo.lastIdempotencyKey,
          intent.id,
          reason:
              'unknown-outcome retry must reuse the SAME key (replay, never fork)',
        );
      },
    );
  });

  group('CreationLifecycle — forSale & auction', () {
    test('forSale create carries ordered URLs and the intent id key', () async {
      final s3 = _FakeS3Service();
      final forSaleRepo = _RecordingForSaleRepository();
      final c = _container(
        s3: s3,
        contentRepo: _RecordingPostRepository(),
        forSaleRepo: forSaleRepo,
        auctionRepo: _RecordingAuctionRepository(),
      );
      addTearDown(c.dispose);

      final intent = await c
          .read(creationLifecycleProvider.notifier)
          .submit(
            kind: CreationKind.forSale,
            description: 'Kohaku',
            files: [_tempSourceFile('a.jpg'), _tempSourceFile('b.mp4')],
            isVideo: (f) => f.path.endsWith('.mp4'),
            payload: _forSalePayload(),
          );
      await _waitForTerminal(intent);

      expect(intent.phase, CreationPhase.succeeded);
      expect(intent.createdEntityId, 'for-sale-1');
      expect(forSaleRepo.lastIdempotencyKey, intent.id);
      expect(forSaleRepo.lastInventoryModel, ForSaleInventoryModel.unique);
      expect(forSaleRepo.lastMediaUrls, [
        'https://cdn.test/images/commerce/img-1.jpg',
        'https://cdn.test/videos/commerce/vid-1.mp4',
      ]);
    });

    test('auction create carries ordered URLs and the intent id key', () async {
      final s3 = _FakeS3Service();
      final auctionRepo = _RecordingAuctionRepository();
      final c = _container(
        s3: s3,
        contentRepo: _RecordingPostRepository(),
        forSaleRepo: _RecordingForSaleRepository(),
        auctionRepo: auctionRepo,
      );
      addTearDown(c.dispose);

      final intent = await c
          .read(creationLifecycleProvider.notifier)
          .submit(
            kind: CreationKind.auction,
            description: 'Lelang Kohaku',
            files: [_tempSourceFile('a.jpg')],
            isVideo: (_) => false,
            payload: _auctionPayload(),
          );
      await _waitForTerminal(intent);

      expect(intent.phase, CreationPhase.succeeded);
      expect(intent.createdEntityId, 'auction-1');
      expect(auctionRepo.lastIdempotencyKey, intent.id);
      expect(auctionRepo.lastMediaUrls, [
        'https://cdn.test/images/commerce/img-1.jpg',
      ]);
    });

    test(
      'forSale create with empty shipping forwards empty and succeeds',
      () async {
        final s3 = _FakeS3Service();
        final forSaleRepo = _RecordingForSaleRepository();
        final c = _container(
          s3: s3,
          contentRepo: _RecordingPostRepository(),
          forSaleRepo: forSaleRepo,
          auctionRepo: _RecordingAuctionRepository(),
        );
        addTearDown(c.dispose);

        const payload = ForSaleCreationPayload(
          title: 'Kohaku',
          description: 'desc',
          price: 100000,
          quantity: 1,
          inventoryModel: ForSaleInventoryModel.unique,
          negotiationEnabled: false,
          varietyCustom: 'Kohaku',
          sizeCm: 50,
          ageMonths: 12,
          certificates: [],
          shippingSetupIds: [],
          preparationTime: PreparationTime.days1_3,
        );
        final intent = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.forSale,
              description: 'Kohaku',
              files: [_tempSourceFile('a.jpg')],
              isVideo: (_) => false,
              payload: payload,
            );
        await _waitForTerminal(intent);

        expect(intent.phase, CreationPhase.succeeded);
        expect(forSaleRepo.createCalls, 1);
        expect(forSaleRepo.lastShippingSetupIds, isEmpty);
      },
    );

    test(
      'forSale forwards visibility and chat context to repository boundary',
      () async {
        for (final visibility in ForSaleVisibility.values) {
          final s3 = _FakeS3Service();
          final forSaleRepo = _RecordingForSaleRepository();
          final c = _container(
            s3: s3,
            contentRepo: _RecordingPostRepository(),
            forSaleRepo: forSaleRepo,
            auctionRepo: _RecordingAuctionRepository(),
          );
          addTearDown(c.dispose);

          final payload = ForSaleCreationPayload(
            title: 'Kohaku',
            description: 'desc',
            price: 100000,
            quantity: 1,
            inventoryModel: ForSaleInventoryModel.unique,
            negotiationEnabled: false,
            varietyCustom: 'Kohaku',
            sizeCm: 50,
            ageMonths: 12,
            certificates: const [],
            shippingSetupIds: const [],
            preparationTime: PreparationTime.days1_3,
            visibility: visibility,
            chatRoomId: visibility == ForSaleVisibility.private
                ? 'room-1'
                : null,
          );
          final intent = await c
              .read(creationLifecycleProvider.notifier)
              .submit(
                kind: CreationKind.forSale,
                description: 'Kohaku',
                files: [_tempSourceFile('visibility-${visibility.name}.jpg')],
                isVideo: (_) => false,
                payload: payload,
              );
          await _waitForTerminal(intent);

          expect(intent.phase, CreationPhase.succeeded);
          expect(forSaleRepo.lastVisibility, visibility);
          expect(
            forSaleRepo.lastChatRoomId,
            visibility == ForSaleVisibility.private ? 'room-1' : isNull,
          );
        }
      },
    );

    test(
      'auction create with empty shipping forwards empty and succeeds',
      () async {
        final s3 = _FakeS3Service();
        final auctionRepo = _RecordingAuctionRepository();
        final c = _container(
          s3: s3,
          contentRepo: _RecordingPostRepository(),
          forSaleRepo: _RecordingForSaleRepository(),
          auctionRepo: auctionRepo,
        );
        addTearDown(c.dispose);

        final payload = AuctionCreationPayload(
          sellerId: 'seller-1',
          title: 'Lelang Kohaku',
          description: 'desc',
          koiDetails: KoiDetails(
            variety: 'Kohaku',
            sizeInCm: 50,
            ageInMonths: 12,
            gender: 'male',
            certificates: [],
          ),
          openingBid: 100000,
          bidIncrement: 10000,
          startMode: 'now',
          endAt: DateTime.utc(2026, 1, 2),
          preparationTime: PreparationTime.days1_3,
          shippingSetupIds: [],
        );
        final intent = await c
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.auction,
              description: 'Lelang Kohaku',
              files: [_tempSourceFile('a.jpg')],
              isVideo: (_) => false,
              payload: payload,
            );
        await _waitForTerminal(intent);

        expect(intent.phase, CreationPhase.succeeded);
        expect(auctionRepo.createCalls, 1);
        expect(auctionRepo.lastShippingSetupIds, isEmpty);
      },
    );
  });

  group('CreationLifecycle — app-kill recovery', () {
    test(
      'a mid-flight intent is restored from the store after "process death" and finishes under the SAME key',
      () async {
        // ── Process 1: submit, let the first file upload, then "kill" the
        // container BEFORE the create call (simulate process death by
        // disposing without reaching a terminal phase).
        final s3 = _FakeS3Service();
        final contentRepo = _RecordingPostRepository();
        final prefsStore = <String, Object>{};
        SharedPreferences.setMockInitialValues(prefsStore);

        final c1 = _container(
          s3: s3,
          contentRepo: contentRepo,
          forSaleRepo: _RecordingForSaleRepository(),
          auctionRepo: _RecordingAuctionRepository(),
        );
        final stagingRoot = c1
            .read(creationLifecycleProvider.notifier)
            .debugStagingRoot;

        // Make create hang so we can kill mid-"creating".
        final gate = Completer<void>();
        contentRepo.onBeforeCreate = () => gate.future;

        final intent = await c1
            .read(creationLifecycleProvider.notifier)
            .submit(
              kind: CreationKind.content,
              description: 'recover me',
              files: [_tempSourceFile('recover.jpg')],
              isVideo: (_) => false,
              payload: _contentPayload(),
            );
        final intentId = intent.id;

        // Wait until create is entered (upload done, phase creating) so the
        // store has the uploaded URL + creating phase persisted.
        while (intent.phase != CreationPhase.creating) {
          await Future<void>.delayed(Duration.zero);
        }
        expect(intent.media.single.uploaded, isTrue);

        // "Kill": drop the process (container) while create is in flight.
        // The completer never completes — process death would abandon it.
        final prefs = await SharedPreferences.getInstance();
        final storeSnapshot = prefs.getString('creation_intents_v1');
        expect(
          storeSnapshot,
          isNotNull,
          reason: 'intent must be persisted before kill',
        );
        c1.dispose();

        // ── Process 2: new container, SAME persisted store + staging root.
        SharedPreferences.setMockInitialValues({
          'creation_intents_v1': storeSnapshot!,
        });
        final s3b = _FakeS3Service();
        // Do NOT count this as a fresh upload of the same file — recovery
        // must skip it because the URL was persisted.
        final contentRepo2 = _RecordingPostRepository();
        final c2 = ProviderContainer(
          overrides: [
            s3ServiceProvider.overrideWithValue(s3b),
            postRepositoryProvider.overrideWithValue(contentRepo2),
            forSaleRepositoryProvider.overrideWithValue(
              _RecordingForSaleRepository(),
            ),
            auctionRepositoryProvider.overrideWithValue(
              _RecordingAuctionRepository(),
            ),
          ],
        );
        addTearDown(c2.dispose);
        final notifier2 = c2.read(creationLifecycleProvider.notifier);
        // Same staging root as process 1 so staged files still resolve.
        notifier2.debugStagingRoot = stagingRoot;

        // Allow the restore microtask to run.
        await Future<void>.delayed(Duration.zero);
        await Future<void>.delayed(Duration.zero);

        final restored = c2.read(creationLifecycleProvider).intents;
        expect(restored, hasLength(1), reason: 'intent must survive restart');
        final recovered = restored.single;
        expect(
          recovered.id,
          intentId,
          reason: 'SAME intent id = SAME idempotency key',
        );
        expect(recovered.media.single.uploaded, isTrue);

        await _waitForRetryCycle(recovered, terminal: CreationPhase.succeeded);
        expect(recovered.phase, CreationPhase.succeeded);
        expect(contentRepo2.createCalls, 1);
        expect(
          contentRepo2.lastIdempotencyKey,
          intentId,
          reason: 'restart must NOT mint a new key',
        );
        expect(s3b.imageUploads, 0, reason: 'uploaded file must not re-upload');
      },
    );
  });
}
