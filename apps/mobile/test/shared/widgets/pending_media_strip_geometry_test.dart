import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/media/media_upload_failure.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/shared/widgets/pending_media_strip.dart';
import 'package:hishumi/generated/app_localizations.dart';

// ============================================================================
// PENDING MEDIA STRIP — 4:5 GEOMETRY CONTRACT
//
// Owner law (Task 1): every selected-media preview on the deferred composers
// (comment + chat) is a 4:5 portrait tile. Image fills with BoxFit.cover;
// video keeps the same frame and play badge. This suite measures the LAID-OUT
// tile sizes from the real widget tree — not source-string probes — so a
// regression that re-inlines a square 72×72 (or any other ratio) fails here
// even if the ratchet frozen-extent lock still sees only named constants.
//
// Lifecycle (upload, retry, order) is NOT under test here; that lives in
// test/core/media/media_upload_progress_contract_test.dart.
// ============================================================================

/// Mirrors the production authority pair in
/// `lib/shared/widgets/pending_media_strip.dart`:
/// `_tileHeight = 80`, `_tileWidth = _tileHeight * 4 / 5`.
const double _expectedTileWidth = 64;
const double _expectedTileHeight = 80;

MediaPendingItem _imageItem(String path) => MediaPendingItem(File(path));

MediaPendingItem _videoItem(String path) => MediaPendingItem(File(path));

MediaPendingItem _failedItem(String path) {
  final item = MediaPendingItem(File(path));
  item.phase = MediaUploadPhase.failed;
  item.error = MediaUploadFailure.uploadFailed;
  return item;
}

Future<void> _pumpStrip(
  WidgetTester tester,
  List<MediaPendingItem> items,
) async {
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
  // Image.file resolves off-stage; let the errorBuilder frame land without
  // hanging pumpAndSettle on a decode that never succeeds for a fake path.
  await tester.pump();
}

Finder _tileStacks() => find.byWidgetPredicate((widget) {
  final key = widget.key;
  return key is ValueKey<String> && key.value.startsWith('pending-media-tile-');
});

void main() {
  group('PendingMediaStrip — 4:5 tile geometry', () {
    testWidgets('image tile lays out at 64×80 (w:h = 4:5)', (tester) async {
      await _pumpStrip(tester, [
        _imageItem('/tmp/satu.jpg'),
        _imageItem('/tmp/dua.jpg'),
      ]);

      final images = find.byType(Image);
      expect(images, findsNWidgets(2));

      final size = tester.getSize(images.first);
      expect(size.width, _expectedTileWidth);
      expect(size.height, _expectedTileHeight);
      expect(
        size.width / size.height,
        closeTo(4 / 5, 0.0001),
        reason: 'selected-media tiles are locked to the 4:5 portrait law',
      );
    });

    testWidgets('video tile uses the same 64×80 frame as images', (
      tester,
    ) async {
      await _pumpStrip(tester, [
        _imageItem('/tmp/satu.jpg'),
        _videoItem('/tmp/clip.mp4'),
      ]);

      // Video never reaches the image decoder — the shared MediaTile renders a
      // play mat — but the frame must match the image tile.
      expect(find.byIcon(Icons.play_circle_outline), findsOneWidget);
      expect(find.byType(Image), findsOneWidget);

      final stacks = _tileStacks();
      expect(stacks, findsNWidgets(2));

      final imageTile = tester.getSize(stacks.at(0));
      final videoTile = tester.getSize(stacks.at(1));

      expect(imageTile.width, _expectedTileWidth);
      expect(imageTile.height, _expectedTileHeight);
      expect(videoTile, imageTile, reason: 'one frame for image and video');
      expect(videoTile.width / videoTile.height, closeTo(4 / 5, 0.0001));
    });

    testWidgets('failed tile keeps the same 4:5 frame', (tester) async {
      await _pumpStrip(tester, [
        _failedItem('/tmp/gagal.jpg'),
        _imageItem('/tmp/satu.jpg'),
      ]);

      expect(find.text('Coba lagi'), findsOneWidget);

      final stacks = _tileStacks();
      expect(stacks, findsNWidgets(2));

      final failedTile = tester.getSize(stacks.at(0));
      final imageTile = tester.getSize(stacks.at(1));

      expect(failedTile.width, _expectedTileWidth);
      expect(failedTile.height, _expectedTileHeight);
      expect(failedTile, imageTile);
    });

    testWidgets('strip is horizontal, as tall as one tile, and can show '
        'multiple tiles', (tester) async {
      await _pumpStrip(tester, [
        _imageItem('/tmp/satu.jpg'),
        _imageItem('/tmp/dua.jpg'),
        _videoItem('/tmp/clip.mp4'),
      ]);

      final listView = tester.widget<ListView>(find.byType(ListView));
      expect(listView.scrollDirection, Axis.horizontal);

      final strip = tester.getSize(find.byType(ListView));
      expect(
        strip.height,
        _expectedTileHeight,
        reason: 'the strip viewport IS the tile height — no clipping band',
      );

      // Three non-positioned tile frames: separators are SizedBox(width) only.
      expect(_tileStacks(), findsNWidgets(3));
      expect(find.byType(Image), findsNWidgets(2));
      expect(find.byIcon(Icons.play_circle_outline), findsOneWidget);
    });

    testWidgets('remove control still sits on the tile without resizing it', (
      tester,
    ) async {
      await _pumpStrip(tester, [_imageItem('/tmp/satu.jpg')]);

      // Hapus is offered while the item has not started uploading.
      expect(find.bySemanticsLabel('Hapus media'), findsOneWidget);

      final size = tester.getSize(find.byType(Image).first);
      expect(size.width, _expectedTileWidth);
      expect(size.height, _expectedTileHeight);
    });
  });
}
