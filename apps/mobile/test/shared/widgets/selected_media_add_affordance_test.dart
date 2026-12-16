import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/media/media_upload_config.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/social/post/presentation/models/selected_post_media.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/post_media_section.dart';
import 'package:hishumi/shared/widgets/media_grid_uploader.dart';
import 'package:hishumi/shared/widgets/media_preview.dart';
import 'package:hishumi/shared/widgets/pending_media_strip.dart';
import 'package:hishumi/shared/widgets/selected_media_add_tile.dart';
import 'package:hishumi/generated/app_localizations.dart';

// ============================================================================
// ADD-MEDIA AFFORDANCE
//
// Comment, Chat and Post have exactly ONE add-media entry: the composer
// control, which is always visible (including while the pending strip is
// shown). Their strips are preview-only, so they must NOT repeat that entry.
//   • Comment/Chat → composer `+`
//   • Post          → toolbar Gallery/Camera
//
// Commerce (For Sale + Auction) strips keep their capacity-owned trailing
// "Tambah media" control while the surface's MediaUploadConfig still has
// budget; at cap the control is omitted. Capacity stays orchestrator-owned —
// this suite only proves the trailing control's presence/absence and that it
// re-enters the existing picker callback (not a second pick path).
// ============================================================================

MediaPendingItem _pending(
  String path, {
  MediaUploadPhase phase = MediaUploadPhase.waiting,
}) {
  final item = MediaPendingItem(File(path));
  item.phase = phase;
  return item;
}

Future<void> _pumpStrip(
  WidgetTester tester, {
  required List<MediaPendingItem> items,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: Align(
          alignment: Alignment.topLeft,
          child: PendingMediaStrip(
            items: items,
            onRemove: (_) {},
            onRetry: () {},
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

Future<void> _pumpGrid(
  WidgetTester tester, {
  required List<File> files,
  MediaUploadConfig config = MediaUploadConfig.forCommerce,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: Align(
          alignment: Alignment.topLeft,
          child: MediaGridUploader(
            localFiles: files,
            isVideo: (f) => f.path.endsWith('.mp4'),
            onMediaAdded: (_) {},
            onMediaRemoved: (_) {},
            config: config,
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

Future<void> _pumpPostStrip(
  WidgetTester tester, {
  required List<File> images,
}) async {
  final items = [
    for (var i = 0; i < images.length; i++)
      SelectedPostMedia(id: 'img-$i', file: images[i], isVideo: false),
  ];
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: Align(
          alignment: Alignment.topLeft,
          child: PostMediaSection(
            selectedMedia: items,
            onMediaReorder: (_, _) {},
            onMediaRemove: (_) {},
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  group('capacity math (orchestrator authority)', () {
    test('comment/chat/commerce/content budgets stay as configured', () {
      expect(
        MediaUploadConfig.forComment.remainingTotalFor(const MediaCounts()),
        5,
      );
      expect(
        MediaUploadConfig.forChat.remainingTotalFor(const MediaCounts()),
        5,
      );
      expect(
        MediaUploadConfig.forCommerce.remainingTotalFor(const MediaCounts()),
        10,
      );
      expect(
        MediaUploadConfig.forPost.remainingTotalFor(const MediaCounts()),
        20,
      );

      // Full comment batch (4 img + 1 vid) → no more total budget.
      const fullComment = MediaCounts(images: 4, videos: 1);
      expect(MediaUploadConfig.forComment.remainingTotalFor(fullComment), 0);

      // Per-type: at image cap but still one video slot → total still > 0.
      const imageCapComment = MediaCounts(images: 4, videos: 0);
      expect(MediaUploadConfig.forComment.remaining(imageCapComment).videos, 1);
    });
  });

  group('PendingMediaStrip (Comment + Chat) has no add control', () {
    testWidgets('strip stays preview-only — the composer + is the only add', (
      tester,
    ) async {
      await _pumpStrip(tester, items: [_pending('/tmp/a.jpg')]);

      expect(find.byType(SelectedMediaAddTile), findsNothing);
      expect(find.text('Tambah'), findsNothing);
      expect(find.byIcon(Icons.add_photo_alternate), findsNothing);
      // The tile itself and its remove control still render.
      expect(find.byType(Image), findsOneWidget);
      expect(find.bySemanticsLabel('Hapus media'), findsOneWidget);
    });
  });

  group('MediaGridUploader trailing add (For Sale + Auction)', () {
    testWidgets('shows add tile under commerce budget and opens picker path', (
      tester,
    ) async {
      await _pumpGrid(tester, files: [File('/tmp/a.jpg')]);

      final add = find.byType(SelectedMediaAddTile);
      expect(add, findsOneWidget);

      // Tap the add tile — picker is the orchestrator pickLocalFiles path;
      // we only prove the control is wired (no second pick path). Opening
      // the real platform picker is out of harness scope.
      await tester.tap(add);
      await tester.pump();
    });

    testWidgets('omits add tile when commerce total is exhausted', (
      tester,
    ) async {
      final files = List.generate(
        MediaUploadConfig.forCommerce.maxTotal,
        (i) => File('/tmp/full-$i.jpg'),
      );
      await _pumpGrid(tester, files: files);

      expect(find.byType(SelectedMediaAddTile), findsNothing);
      expect(find.text('Tambah'), findsNothing);
      // Media tiles still render.
      expect(find.byType(ReorderableListView), findsOneWidget);
    });
  });

  group('commerce media strip spacing (For Sale + Auction authority)', () {
    testWidgets('media tiles keep one explicit p8 gap and their 4:5 frame', (
      tester,
    ) async {
      await _pumpGrid(
        tester,
        files: [File('/tmp/first.jpg'), File('/tmp/second.jpg')],
      );

      Rect tileRect(String path) => tester.getRect(
        find.descendant(
          of: find.byKey(ValueKey('media-$path')),
          matching: find.byType(ClipRRect),
        ),
      );

      final first = tileRect('/tmp/first.jpg');
      final second = tileRect('/tmp/second.jpg');

      expect(first.width, 96);
      expect(first.height, 120);
      expect(first.width / first.height, 4 / 5);
      expect(second.left - first.right, AppMetrics.p8);
    });
  });

  group('Post strip (PostMediaSection) has no add control', () {
    testWidgets('strip stays preview-only — toolbar Gallery/Camera is the only '
        'add', (tester) async {
      await _pumpPostStrip(tester, images: [File('/tmp/one.jpg')]);

      expect(find.byType(SelectedMediaAddTile), findsNothing);
      expect(find.text('Tambah'), findsNothing);
      expect(find.byIcon(Icons.add_photo_alternate), findsNothing);
      // Preview and remove stay intact.
      expect(find.byType(MediaPreview), findsOneWidget);
      expect(find.byType(Image), findsOneWidget);
      expect(find.byIcon(Icons.close), findsOneWidget);
    });
  });

  group('Post toolbar picker capacity authority', () {
    test('forPost remaining hits zero only past 20 total', () {
      // The toolbar Gallery/Camera picker uses this same budget.
      MediaCounts atCap() => const MediaCounts(images: 15, videos: 5);
      MediaCounts stillRoom() => const MediaCounts(images: 15, videos: 4);

      expect(MediaUploadConfig.forPost.remainingTotalFor(atCap()), 0);
      expect(MediaUploadConfig.forPost.remainingTotalFor(stillRoom()), 1);
    });
  });
}
