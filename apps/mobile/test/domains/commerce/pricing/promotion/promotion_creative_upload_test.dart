// ============================================================================
// PROMOTION EXTERNAL CREATIVE UPLOAD
//
// Proves Batch 5 against the canonical backend contracts:
//   POST /api/v1/media/upload-url {content_type, folder} →
//     {storage_key, upload_url, required_headers, read_url}
//     (mediaupload/handler.go), folders images/commerce + videos/commerce,
//     allow-list jpeg/png/webp/gif/mp4, image ≤10MiB, video ≤100MiB.
//   POST /api/v1/promotions/contracts creative {object_name, headline,
//     description?, cta_type, destination_url, media: [{storage_key}]}
//     (contract_handler.go ExternalCreativeRequest) — the client ships ONLY
//     backend-confirmed storage keys, in display order.
//
//   P1: supported media can be picked.
//   P2: unsupported formats are rejected before upload.
//   P3: files beyond the backend limit are rejected before upload.
//   P4: uploads use the canonical contract (folder per type).
//   P5: storage keys come only from successful uploads.
//   P6: failed uploads stay retryable and are never submitted.
//   P7: retry does not duplicate the creative reference.
//   P8: preview renders the canonical read URL.
//   P9: preview failure does not drop the valid storage key.
//   P10: submit is blocked while an upload is in flight.
//   P11: submit is blocked with only failed/unuploaded media.
//   P12: submit ships ordered backend-confirmed references.
//   P13: submit failure preserves valid uploads for retry.
//   P14: double pick does not duplicate the selection.
// ============================================================================

import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/repositories/promotion_contract_repository.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/providers/canonical_promotion_providers.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/screens/canonical_promotion_create_screen.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/widgets/promotion_creative_media_section.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/widgets/app_image.dart';

// ============================================================================
// Fakes.
// ============================================================================

class _FakeS3 extends S3Service {
  final List<String> folders = <String>[];
  Future<Result<S3UploadResult>> Function(File file)? onImage;
  Future<Result<S3UploadResult>> Function(File file)? onVideo;
  int imageCalls = 0;
  int videoCalls = 0;

  @override
  Future<Result<S3UploadResult>> uploadImageWithMeta(
    File imageFile, {
    required String folder,
    String? creationIntentId,
  }) async {
    imageCalls++;
    folders.add(folder);
    final handler = onImage;
    if (handler != null) return handler(imageFile);
    return Result.success(
      S3UploadResult(
        key: 'images/commerce/k$imageCalls.jpg',
        url: 'https://cdn.example/k$imageCalls.jpg',
      ),
    );
  }

  @override
  Future<Result<S3UploadResult>> uploadVideoWithMeta(
    File videoFile, {
    required String folder,
    String? creationIntentId,
  }) async {
    videoCalls++;
    folders.add(folder);
    final handler = onVideo;
    if (handler != null) return handler(videoFile);
    return Result.success(
      S3UploadResult(
        key: 'videos/commerce/v$videoCalls.mp4',
        url: 'https://cdn.example/v$videoCalls.mp4',
      ),
    );
  }
}

class _PickerFake {
  _PickerFake(this.first, {this.second});
  final List<String> first;
  final List<String>? second;
  int calls = 0;
  Completer<void>? gate;

  Future<List<String>?> call({
    required BuildContext context,
    int maxAssets = 10,
  }) async {
    calls++;
    final g = gate;
    if (g != null) await g.future;
    if (calls == 1) return first;
    return second ?? first;
  }
}

class _CreateCall {
  _CreateCall(this.creative);
  final PromotionCreativeInputDto? creative;
}

class _FakeRepository implements PromotionContractRepository {
  final List<_CreateCall> createCalls = <_CreateCall>[];
  Future<Result<PromotionFundingPreviewDto>> Function()? onPreview;
  Future<Result<PromotionContractDto>> Function(PromotionCreativeInputDto?)?
  onCreate;

  @override
  Future<Result<PromotionFundingPreviewDto>> previewFunding({
    required String kind,
    required int budgetRupiah,
    required int durationDays,
    required List<String> cityIds,
    required bool nationwide,
    required List<PromotionTargetDto> targets,
    PromotionCreativeInputDto? creative,
  }) async {
    final handler = onPreview;
    if (handler == null) {
      return Result<PromotionFundingPreviewDto>.error('preview not configured');
    }
    return handler();
  }

  @override
  Future<Result<PromotionContractDto>> createContract({
    required String kind,
    required int budgetRupiah,
    required int durationDays,
    required List<String> cityIds,
    required bool nationwide,
    required List<PromotionTargetDto> targets,
    PromotionCreativeInputDto? creative,
    required String idempotencyKey,
  }) async {
    createCalls.add(_CreateCall(creative));
    final handler = onCreate;
    if (handler == null) {
      return Result<PromotionContractDto>.error('create not configured');
    }
    return handler(creative);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

PromotionContractDto _pendingDto() => PromotionContractDto(
  id: 'contract-1',
  sellerId: 'seller-1',
  kind: 'external',
  status: 'pending_review',
  budgetRupiah: 30000,
  cpmRupiah: 25000,
  durationDays: 3,
  creditAppliedRupiah: 0,
  amountDueRupiah: 0,
  fundingExpiresAt: '',
  allocationAccountId: 'alloc-1',
  submittedAt: '2026-11-01T10:00:00Z',
  createdAt: '2026-11-01T10:00:00Z',
  updatedAt: '2026-11-01T10:00:00Z',
  cityIds: const <String>[],
  canPay: false,
  canCancel: true,
);

PromotionFundingPreviewDto _preview() => PromotionFundingPreviewDto(
  requiredCost: 30000,
  availableFunding: 10000,
  creditApplied: 10000,
  shortage: 20000,
  paymentRequired: true,
  estimatedImpressions: 4000,
);

// ============================================================================
// Harness.
// ============================================================================

String _tempFileSync(String name, int bytes) {
  // Synchronous file creation: awaiting real dart:io futures after a view
  // metrics change can stall the fake-async test zone, so temp media is
  // written synchronously before any pump.
  final dir = Directory.systemTemp.createTempSync('promo_creative');
  final file = File('${dir.path}/$name')
    ..writeAsBytesSync(List<int>.filled(bytes, 0));
  return file.path;
}

Widget _harness({
  required _FakeRepository repo,
  required _FakeS3 s3,
  required _PickerFake photos,
  required _PickerFake videos,
}) {
  final router = GoRouter(
    initialLocation: '/create',
    routes: [
      GoRoute(
        path: '/',
        builder: (_, _) => const Scaffold(body: Center(child: Text('ROOT'))),
        routes: [
          GoRoute(
            path: 'create',
            builder: (_, _) => CanonicalPromotionCreateScreen(
              pickPhotos: photos.call,
              pickVideos: videos.call,
            ),
          ),
        ],
      ),
    ],
  );
  return ProviderScope(
    overrides: <Object>[
      promotionContractRepositoryProvider.overrideWithValue(repo),
      s3ServiceProvider.overrideWithValue(s3),
    ].cast(),
    child: MaterialApp.router(
      routerConfig: router,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
    ),
  );
}

Future<void> _switchToExternal(WidgetTester tester) async {
  await tester.tap(find.text('Internal (For Sale/Lelang)'));
  await tester.pumpAndSettle();
  await tester.tap(find.text('Eksternal (Event/Bisnis)').last);
  await tester.pumpAndSettle();
}

Future<void> _enterExternalField(
  WidgetTester tester,
  String label,
  String value,
) async {
  final field = find.ancestor(
    of: find.text(label),
    matching: find.byType(TextFormField),
  );
  await tester.ensureVisible(field);
  await tester.pumpAndSettle();
  await tester.enterText(field, value);
  await tester.pumpAndSettle();
}

Future<void> _fillExternalBasics(WidgetTester tester) async {
  await _switchToExternal(tester);
  await _enterExternalField(tester, 'Nama objek', 'Toko Kopi');
  await _enterExternalField(tester, 'Judul', 'Kopi segar');
  await _enterExternalField(tester, 'URL tujuan', 'https://ex.com/p');
  final tile = find.text('Seluruh Indonesia');
  await tester.ensureVisible(tile);
  await tester.pumpAndSettle();
  await tester.tap(tile, warnIfMissed: false);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 450));
  await tester.pumpAndSettle();
}

Future<void> _tapCreateSubmit(WidgetTester tester) async {
  final button = find.widgetWithText(ElevatedButton, 'Buat Promosi');
  await tester.ensureVisible(button);
  await tester.pumpAndSettle();
  await tester.tap(button);
  await tester.pumpAndSettle();
}

Future<void> _tapSheetCreate(WidgetTester tester) async {
  final button = find.descendant(
    of: find.byType(BottomSheet),
    matching: find.widgetWithText(ElevatedButton, 'Buat Promosi'),
  );
  await tester.ensureVisible(button);
  await tester.pumpAndSettle();
  await tester.tap(button);
  await tester.pumpAndSettle();
}

void main() {
  group('rules: client mirror of backend limits', () {
    test('allow-list matches the upload-url contract', () {
      for (final ext in ['jpg', 'jpeg', 'png', 'webp', 'gif', 'mp4']) {
        expect(
          PromotionCreativeMediaRules.isSupportedExtension(ext),
          isTrue,
          reason: ext,
        );
      }
      for (final ext in ['txt', 'pdf', 'exe', 'mov', 'avi', '']) {
        expect(
          PromotionCreativeMediaRules.isSupportedExtension(ext),
          isFalse,
          reason: ext,
        );
      }
      expect(PromotionCreativeMediaRules.isVideoExtension('mp4'), isTrue);
      expect(PromotionCreativeMediaRules.isVideoExtension('jpg'), isFalse);
    });

    test('byte limits mirror image 10MiB / video 100MiB', () {
      expect(
        PromotionCreativeMediaRules.isWithinSizeLimit(
          10 * 1024 * 1024,
          isVideo: false,
        ),
        isTrue,
      );
      expect(
        PromotionCreativeMediaRules.isWithinSizeLimit(
          10 * 1024 * 1024 + 1,
          isVideo: false,
        ),
        isFalse,
      );
      expect(
        PromotionCreativeMediaRules.isWithinSizeLimit(
          100 * 1024 * 1024,
          isVideo: true,
        ),
        isTrue,
      );
      expect(
        PromotionCreativeMediaRules.isWithinSizeLimit(
          100 * 1024 * 1024 + 1,
          isVideo: true,
        ),
        isFalse,
      );
      expect(
        PromotionCreativeMediaRules.isWithinSizeLimit(0, isVideo: false),
        isFalse,
      );
    });
  });

  group('widget: pick and upload', () {
    testWidgets('P1/P4/P5/P8: supported image uploads and previews', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(800, 2400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() => tester.view.resetPhysicalSize());
      addTearDown(() => tester.view.resetDevicePixelRatio());

      final path = _tempFileSync('kopi.jpg', 1024);
      final repo = _FakeRepository();
      final s3 = _FakeS3();
      await tester.pumpWidget(
        _harness(
          repo: repo,
          s3: s3,
          photos: _PickerFake([path]),
          videos: _PickerFake(const []),
        ),
      );
      await tester.pumpAndSettle();
      await _switchToExternal(tester);

      await tester.tap(find.text('Tambah Foto'));
      await tester.pumpAndSettle();

      // Canonical contract: commerce folder for images.
      expect(s3.folders, ['images/commerce']);
      // Preview renders the backend-issued read URL, never a raw key.
      expect(
        find.byWidgetPredicate(
          (w) =>
              w is AppImage && w.imageUrl == 'https://cdn.example/k1.jpg',
        ),
        findsOneWidget,
      );
      expect(find.textContaining('kopi.jpg'), findsOneWidget);
    });

    testWidgets('P2: unsupported format is rejected before upload', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(800, 2400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() => tester.view.resetPhysicalSize());
      addTearDown(() => tester.view.resetDevicePixelRatio());

      final path = _tempFileSync('note.txt', 100);
      final repo = _FakeRepository();
      final s3 = _FakeS3();
      await tester.pumpWidget(
        _harness(
          repo: repo,
          s3: s3,
          photos: _PickerFake([path]),
          videos: _PickerFake(const []),
        ),
      );
      await tester.pumpAndSettle();
      await _switchToExternal(tester);

      await tester.tap(find.text('Tambah Foto'));
      await tester.pumpAndSettle();

      expect(s3.imageCalls, 0);
      expect(
        find.text(
          'Format file tidak didukung. Gunakan JPG, PNG, WEBP, GIF, atau MP4.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('P3: oversize image is rejected before upload', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(800, 2400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() => tester.view.resetPhysicalSize());
      addTearDown(() => tester.view.resetDevicePixelRatio());

      final path = _tempFileSync('besar.jpg', 11 * 1024 * 1024);
      final repo = _FakeRepository();
      final s3 = _FakeS3();
      await tester.pumpWidget(
        _harness(
          repo: repo,
          s3: s3,
          photos: _PickerFake([path]),
          videos: _PickerFake(const []),
        ),
      );
      await tester.pumpAndSettle();
      await _switchToExternal(tester);

      await tester.tap(find.text('Tambah Foto'));
      await tester.pumpAndSettle();

      expect(s3.imageCalls, 0);
      expect(
        find.text('Ukuran file melebihi batas maksimal.'),
        findsOneWidget,
      );
    });

    testWidgets('P4: video uploads use the videos/commerce folder', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(800, 2400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() => tester.view.resetPhysicalSize());
      addTearDown(() => tester.view.resetDevicePixelRatio());

      final path = _tempFileSync('klip.mp4', 1024);
      final repo = _FakeRepository();
      final s3 = _FakeS3();
      await tester.pumpWidget(
        _harness(
          repo: repo,
          s3: s3,
          photos: _PickerFake(const []),
          videos: _PickerFake([path]),
        ),
      );
      await tester.pumpAndSettle();
      await _switchToExternal(tester);

      await tester.tap(find.text('Tambah Video'));
      await tester.pumpAndSettle();

      expect(s3.folders, ['videos/commerce']);
    });

    testWidgets('P6/P7/P11: failed upload retries without duplicating', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(800, 2400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() => tester.view.resetPhysicalSize());
      addTearDown(() => tester.view.resetDevicePixelRatio());

      final path = _tempFileSync('kopi.jpg', 1024);
      final repo = _FakeRepository();
      repo.onPreview = () async => Result.success(_preview());
      repo.onCreate = (_) async => Result.success(_pendingDto());
      final s3 = _FakeS3();
      var attempts = 0;
      s3.onImage = (_) async {
        attempts++;
        if (attempts == 1) return Result.error('uploadFailed');
        return Result.success(
          S3UploadResult(
            key: 'images/commerce/retry.jpg',
            url: 'https://cdn.example/retry.jpg',
          ),
        );
      };
      await tester.pumpWidget(
        _harness(
          repo: repo,
          s3: s3,
          photos: _PickerFake([path]),
          videos: _PickerFake(const []),
        ),
      );
      await tester.pumpAndSettle();
      await _fillExternalBasics(tester);

      await tester.tap(find.text('Tambah Foto'));
      await tester.pumpAndSettle();

      expect(find.text('Unggah gagal. Coba lagi.'), findsOneWidget);

      // Failed media blocks submit; nothing is sent.
      await _tapCreateSubmit(tester);
      expect(repo.createCalls, isEmpty);
      // Let the error toast expire so it cannot cover the CTA below.
      await tester.pump(const Duration(seconds: 7));
      await tester.pumpAndSettle();

      // Retry succeeds on the same tile; still a single creative reference.
      await tester.tap(find.text('Unggah Ulang'));
      await tester.pumpAndSettle();
      expect(find.text('Unggah gagal. Coba lagi.'), findsNothing);

      await _tapCreateSubmit(tester);
      await _tapSheetCreate(tester);

      expect(repo.createCalls, hasLength(1));
      final media = repo.createCalls.single.creative!.media;
      expect(
        media.map((m) => m.storageKey).toList(),
        ['images/commerce/retry.jpg'],
      );
    });

    testWidgets('P9: preview failure keeps the valid key', (tester) async {
      tester.view.physicalSize = const Size(800, 2400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() => tester.view.resetPhysicalSize());
      addTearDown(() => tester.view.resetDevicePixelRatio());

      final path = _tempFileSync('kopi.jpg', 1024);
      final repo = _FakeRepository();
      repo.onPreview = () async => Result.success(_preview());
      repo.onCreate = (_) async => Result.success(_pendingDto());
      final s3 = _FakeS3();
      s3.onImage = (_) async => Result.success(
        S3UploadResult(
          key: 'images/commerce/k9.jpg',
          url: 'https://invalid.example/missing.jpg',
        ),
      );
      await tester.pumpWidget(
        _harness(
          repo: repo,
          s3: s3,
          photos: _PickerFake([path]),
          videos: _PickerFake(const []),
        ),
      );
      await tester.pumpAndSettle();
      await _fillExternalBasics(tester);

      await tester.tap(find.text('Tambah Foto'));
      await tester.pumpAndSettle();

      await _tapCreateSubmit(tester);
      await _tapSheetCreate(tester);

      expect(repo.createCalls, hasLength(1));
      expect(
        repo.createCalls.single.creative!.media.map((m) => m.storageKey),
        ['images/commerce/k9.jpg'],
      );
    });

    testWidgets('P10: submit waits for in-flight uploads', (tester) async {
      tester.view.physicalSize = const Size(800, 2400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() => tester.view.resetPhysicalSize());
      addTearDown(() => tester.view.resetDevicePixelRatio());

      final path = _tempFileSync('kopi.jpg', 1024);
      final repo = _FakeRepository();
      repo.onPreview = () async => Result.success(_preview());
      repo.onCreate = (_) async => Result.success(_pendingDto());
      final s3 = _FakeS3();
      final gate = Completer<Result<S3UploadResult>>();
      s3.onImage = (_) => gate.future;
      await tester.pumpWidget(
        _harness(
          repo: repo,
          s3: s3,
          photos: _PickerFake([path]),
          videos: _PickerFake(const []),
        ),
      );
      await tester.pumpAndSettle();
      await _fillExternalBasics(tester);

      await tester.tap(find.text('Tambah Foto'));
      await tester.pump();

      // The spinner never settles while the upload is pending, so use
      // fixed pumps instead of pumpAndSettle here.
      final cta = find.widgetWithText(ElevatedButton, 'Buat Promosi');
      await tester.ensureVisible(cta);
      await tester.pump();
      await tester.tap(cta);
      await tester.pump();
      await tester.pump();
      expect(repo.createCalls, isEmpty);
      expect(
        find.text('Tunggu unggahan selesai sebelum mengirim.'),
        findsOneWidget,
      );

      gate.complete(
        Result.success(
          S3UploadResult(
            key: 'images/commerce/gated.jpg',
            url: 'https://cdn.example/gated.jpg',
          ),
        ),
      );
      await tester.pumpAndSettle();

      await _tapCreateSubmit(tester);
      await _tapSheetCreate(tester);
      expect(repo.createCalls, hasLength(1));
    });

    testWidgets('P12: submit ships ordered backend-confirmed references', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(800, 2400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() => tester.view.resetPhysicalSize());
      addTearDown(() => tester.view.resetDevicePixelRatio());

      final first = _tempFileSync('satu.jpg', 1024);
      final second = _tempFileSync('dua.jpg', 1024);
      final repo = _FakeRepository();
      repo.onPreview = () async => Result.success(_preview());
      repo.onCreate = (_) async => Result.success(_pendingDto());
      final s3 = _FakeS3();
      var n = 0;
      s3.onImage = (_) async {
        n++;
        return Result.success(
          S3UploadResult(
            key: 'images/commerce/k$n.jpg',
            url: 'https://cdn.example/k$n.jpg',
          ),
        );
      };
      final photos = _PickerFake([first], second: [second]);
      await tester.pumpWidget(
        _harness(
          repo: repo,
          s3: s3,
          photos: photos,
          videos: _PickerFake(const []),
        ),
      );
      await tester.pumpAndSettle();
      await _fillExternalBasics(tester);

      await tester.tap(find.text('Tambah Foto'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Tambah Foto'));
      await tester.pumpAndSettle();

      await _tapCreateSubmit(tester);
      await _tapSheetCreate(tester);

      expect(repo.createCalls, hasLength(1));
      expect(
        repo.createCalls.single.creative!.media
            .map((m) => m.storageKey)
            .toList(),
        ['images/commerce/k1.jpg', 'images/commerce/k2.jpg'],
      );
    });

    testWidgets('P13: submit failure preserves valid uploads', (tester) async {
      tester.view.physicalSize = const Size(800, 2400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() => tester.view.resetPhysicalSize());
      addTearDown(() => tester.view.resetDevicePixelRatio());

      final path = _tempFileSync('kopi.jpg', 1024);
      final repo = _FakeRepository();
      repo.onPreview = () async => Result.success(_preview());
      var attempts = 0;
      repo.onCreate = (_) async {
        attempts++;
        if (attempts == 1) return Result.error('boom', code: 'networkError');
        return Result.success(_pendingDto());
      };
      final s3 = _FakeS3();
      await tester.pumpWidget(
        _harness(
          repo: repo,
          s3: s3,
          photos: _PickerFake([path]),
          videos: _PickerFake(const []),
        ),
      );
      await tester.pumpAndSettle();
      await _fillExternalBasics(tester);

      await tester.tap(find.text('Tambah Foto'));
      await tester.pumpAndSettle();

      await _tapCreateSubmit(tester);
      await _tapSheetCreate(tester);
      expect(repo.createCalls, hasLength(1));
      expect(find.text('boom'), findsOneWidget);
      // Let the error toast expire so it cannot cover the CTA below.
      await tester.pump(const Duration(seconds: 7));
      await tester.pumpAndSettle();

      // The uploaded reference survives; the retry reuses it verbatim.
      await tester
          .tap(find.widgetWithText(ElevatedButton, 'Buat Promosi').first);
      await tester.pumpAndSettle();
      await _tapSheetCreate(tester);

      expect(repo.createCalls, hasLength(2));
      for (final call in repo.createCalls) {
        expect(
          call.creative!.media.map((m) => m.storageKey).toList(),
          ['images/commerce/k1.jpg'],
        );
      }
    });

    testWidgets('P14: double pick opens a single session', (tester) async {
      tester.view.physicalSize = const Size(800, 2400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() => tester.view.resetPhysicalSize());
      addTearDown(() => tester.view.resetDevicePixelRatio());

      final path = _tempFileSync('kopi.jpg', 1024);
      final repo = _FakeRepository();
      final s3 = _FakeS3();
      final photos = _PickerFake([path]);
      final gate = Completer<void>();
      photos.gate = gate;
      await tester.pumpWidget(
        _harness(
          repo: repo,
          s3: s3,
          photos: photos,
          videos: _PickerFake(const []),
        ),
      );
      await tester.pumpAndSettle();
      await _switchToExternal(tester);

      await tester.tap(find.text('Tambah Foto'));
      await tester.pump();
      await tester.tap(find.text('Tambah Foto'), warnIfMissed: false);
      await tester.pump();
      expect(photos.calls, 1);

      gate.complete();
      await tester.pumpAndSettle();
      expect(find.textContaining('kopi.jpg'), findsOneWidget);
    });
  });
}
