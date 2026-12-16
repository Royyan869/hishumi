import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/media_grid_uploader.dart';
import 'package:hishumi/shared/widgets/media_video_item.dart';
import 'package:hishumi/generated/app_localizations.dart';

// ============================================================================
// COMMERCE SELECTED-MEDIA (For Sale + Auction) — 4:5 GEOMETRY CONTRACT
//
// Owner law (Task 11): MediaGridUploader is the shared authority for both
// create forms — a horizontal strip of 4:5 LOCAL tiles; image fills with
// cover; video keeps the same outer frame. Picking never uploads.
// Measured from the laid-out tree.
// ============================================================================

/// Mirrors the production authority pair in `media_grid_uploader.dart`.
const double _expectedTileWidth = 96;
const double _expectedTileHeight = 120;

File _image(String name) => File('${Directory.systemTemp.path}/$name');
File _video(String name) => File('${Directory.systemTemp.path}/$name');

bool _isVideo(File f) => f.path.endsWith('.mp4');

Future<void> _pump(
  WidgetTester tester, {
  required List<File> files,
  VoidCallback? onReordered,
  void Function(int)? onRemoved,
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
            isVideo: _isVideo,
            onMediaAdded: (_) {},
            onMediaRemoved: onRemoved ?? (_) {},
            onMediaReordered: onReordered == null
                ? null
                : (_, _) => onReordered(),
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

Finder _tiles() => find.descendant(
  of: find.byType(ReorderableListView),
  matching: find.byType(Stack),
);

void main() {
  group('MediaGridUploader — deferred local 4:5 strip', () {
    testWidgets('image tile is 96×120 (local file preview, no network image)', (
      tester,
    ) async {
      await _pump(
        tester,
        files: [_image('produk-a.jpg'), _image('produk-b.jpg')],
      );

      final lists = find.byType(ReorderableListView);
      expect(lists, findsOneWidget);
      expect(
        tester.widget<ReorderableListView>(lists).scrollDirection,
        Axis.horizontal,
      );

      final tiles = _tiles();
      expect(tiles, findsNWidgets(2));

      final size = tester.getSize(tiles.first);
      expect(size.width, _expectedTileWidth);
      expect(size.height, _expectedTileHeight);
      expect(size.width / size.height, closeTo(4 / 5, 0.0001));

      // Local preview uses Image.file — never AppImage (network).
      expect(find.byType(Image), findsWidgets);
      expect(find.byType(AppImage), findsNothing);

      // Strip viewport is the tile height.
      expect(tester.getSize(lists).height, _expectedTileHeight);
    });

    testWidgets('video tile uses MediaVideoItem in the same 96×120 frame', (
      tester,
    ) async {
      final videoFile = _video('clip.mp4');
      await _pump(tester, files: [_image('a.jpg'), videoFile]);

      final tiles = _tiles();
      expect(tiles, findsNWidgets(2));

      final imageSize = tester.getSize(tiles.at(0));
      final videoSize = tester.getSize(tiles.at(1));

      expect(imageSize.width, _expectedTileWidth);
      expect(imageSize.height, _expectedTileHeight);
      expect(videoSize, imageSize, reason: 'one frame for image and video');

      final videoItem = tester.widget<MediaVideoItem>(
        find.byType(MediaVideoItem),
      );
      expect(videoItem.video.path, videoFile.path);
      expect(videoItem.key, ValueKey('media-${videoFile.path}'));

      // The commerce strip must not keep its old static video placeholder.
      expect(find.byIcon(Icons.videocam), findsNothing);
      expect(find.byIcon(Icons.play_circle_fill), findsNothing);
    });

    testWidgets('video remove callback receives its ordered index', (
      tester,
    ) async {
      final removed = <int>[];
      await _pump(
        tester,
        files: [_image('a.jpg'), _video('clip.mp4')],
        onRemoved: removed.add,
      );

      final videoRemove = find.descendant(
        of: find.byType(MediaVideoItem),
        matching: find.byIcon(Icons.close),
      );
      expect(videoRemove, findsOneWidget);
      await tester.tap(videoRemove);
      await tester.pump();

      expect(removed, [1]);
    });

    testWidgets('video keeps its own p8 margin without a double gap', (
      tester,
    ) async {
      final videoFile = _video('clip.mp4');
      final imageFile = _image('after.jpg');
      await _pump(tester, files: [videoFile, imageFile]);

      Rect frameRect(String path) => tester.getRect(
        find.descendant(
          of: find.byKey(ValueKey('media-$path')),
          matching: find.byType(ClipRRect),
        ),
      );

      final videoFrame = frameRect(videoFile.path);
      final imageFrame = frameRect(imageFile.path);
      expect(videoFrame.width, _expectedTileWidth);
      expect(videoFrame.height, _expectedTileHeight);
      expect(
        imageFrame.left - videoFrame.right,
        AppMetrics.p8,
        reason: 'MediaVideoItem owns the trailing gap; no extra Padding',
      );
    });

    testWidgets('remove control is rendered and does not resize the tile', (
      tester,
    ) async {
      await _pump(tester, files: [_image('a.jpg')]);

      final closeIcons = find.byIcon(Icons.close);
      expect(closeIcons, findsOneWidget);
      expect(tester.widget<Icon>(closeIcons).semanticLabel, 'Hapus media');

      final size = tester.getSize(_tiles().first);
      expect(size.width, _expectedTileWidth);
      expect(size.height, _expectedTileHeight);
    });

    testWidgets('empty state copy is the deferred-pick hint', (tester) async {
      await _pump(tester, files: const []);

      expect(find.byIcon(Icons.add_photo_alternate), findsOneWidget);
      expect(find.text('Tap untuk memilih foto/video'), findsOneWidget);
      expect(find.byType(ReorderableListView), findsNothing);
    });

    testWidgets('reorder callback stays wired through the strip', (
      tester,
    ) async {
      var reordered = false;
      await _pump(
        tester,
        files: [_image('a.jpg'), _image('b.jpg')],
        onReordered: () => reordered = true,
      );

      final list = tester.widget<ReorderableListView>(
        find.byType(ReorderableListView),
      );
      // Drive the same onReorder path the drag handle uses.
      list.onReorder(1, 0);
      expect(reordered, isTrue);
    });
  });
}
