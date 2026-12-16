import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/post/presentation/models/selected_post_media.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/post_media_section.dart';
import 'package:hishumi/shared/widgets/media_image_item.dart';
import 'package:hishumi/shared/widgets/media_preview.dart';
import 'package:hishumi/shared/widgets/media_video_item.dart';
import 'package:hishumi/generated/app_localizations.dart';

// ============================================================================
// CREATE CONTENT SELECTED-MEDIA — 4:5 GEOMETRY CONTRACT
//
// Owner law (Task 5): the selected-media preview on Create Post is a 4:5
// portrait tile. Image fills with BoxFit.cover; video keeps the same outer
// frame. Production path under test:
//   PostMediaSection → MediaPreview → MediaImageItem | MediaVideoItem
//
// MEASUREMENT RULE (Task 8/9): the item widgets carry a right margin
// (`AppMetrics.p8`), so `getSize(MediaImageItem)` is the MARGIN-INCLUSIVE
// slot (96+8=104), not the media frame. The media frame is the ClipRRect
// child of that Container — that is what measures 96×120.
//
// Sizes come from the LAID-OUT tree (tester.getSize), not source probes.
// Lifecycle/upload and video playback are out of scope here.
// ============================================================================

const double _expectedTileWidth = 96;
const double _expectedTileHeight = 120;
const double _expectedItemSlotWidth = _expectedTileWidth + 8;

SelectedPostMedia _img(String name, {String? id}) => SelectedPostMedia(
  id: id ?? 'img-$name',
  file: File('/tmp/$name'),
  isVideo: false,
);

SelectedPostMedia _vid(String name, {String? id}) => SelectedPostMedia(
  id: id ?? 'vid-$name',
  file: File('/tmp/$name'),
  isVideo: true,
);

Finder _imageFrame() => find.descendant(
  of: find.byType(MediaImageItem),
  matching: find.byType(ClipRRect),
);

Finder _videoFrame() => find.descendant(
  of: find.byType(MediaVideoItem),
  matching: find.byType(ClipRRect),
);

Future<void> _pumpSection(
  WidgetTester tester, {
  required List<SelectedPostMedia> items,
}) async {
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

Future<void> _pumpPreview(
  WidgetTester tester, {
  required List<SelectedPostMedia> items,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: Align(
          alignment: Alignment.topLeft,
          child: MediaPreview(items: items),
        ),
      ),
    ),
  );
  await tester.pump();
}

void _expectMediaFrame(Size size, {required String which}) {
  expect(
    size.width,
    _expectedTileWidth,
    reason: '$which media frame width (ClipRRect, no item margin)',
  );
  expect(size.height, _expectedTileHeight, reason: '$which media frame height');
  expect(
    size.width / size.height,
    closeTo(4 / 5, 0.0001),
    reason: '$which media frame ratio must be 4:5',
  );
}

void main() {
  group('Create Post selected-media — 4:5 tile geometry', () {
    testWidgets('image media frame is 96×120 (4:5) with BoxFit.cover — '
        'item slot is wider only by the right margin', (tester) async {
      await _pumpSection(tester, items: [_img('satu.jpg'), _img('dua.jpg')]);

      final images = find.byType(Image);
      expect(images, findsNWidgets(2));

      final imageSize = tester.getSize(images.first);
      _expectMediaFrame(imageSize, which: 'image/Image');

      final imageWidget = tester.widget<Image>(images.first);
      expect(
        imageWidget.fit,
        BoxFit.cover,
        reason: 'image must fill the frame, never letterbox',
      );

      final frames = _imageFrame();
      expect(frames, findsNWidgets(2));
      _expectMediaFrame(tester.getSize(frames.first), which: 'image/ClipRRect');

      final slot = tester.getSize(find.byType(MediaImageItem).first);
      expect(slot.width, _expectedItemSlotWidth);
      expect(slot.height, _expectedTileHeight);
    });

    testWidgets('video media frame is the same 96×120 ClipRRect as images', (
      tester,
    ) async {
      await _pumpSection(tester, items: [_vid('clip.mp4')]);

      final videoTiles = find.byType(MediaVideoItem);
      expect(videoTiles, findsOneWidget);

      final frames = _videoFrame();
      expect(frames, findsOneWidget);
      _expectMediaFrame(tester.getSize(frames), which: 'video/ClipRRect');

      final slot = tester.getSize(videoTiles);
      expect(slot.width, _expectedItemSlotWidth);
      expect(slot.height, _expectedTileHeight);
    });

    testWidgets('mixed image + video: both media frames 96×120; strip height '
        '120', (tester) async {
      await _pumpSection(tester, items: [_img('satu.jpg'), _vid('clip.mp4')]);

      final imageFrames = _imageFrame();
      final videoFrames = _videoFrame();
      expect(imageFrames, findsOneWidget);
      expect(videoFrames, findsOneWidget);

      final imageSize = tester.getSize(imageFrames);
      final videoSize = tester.getSize(videoFrames);

      _expectMediaFrame(imageSize, which: 'mixed/image');
      _expectMediaFrame(videoSize, which: 'mixed/video');
      expect(
        videoSize,
        imageSize,
        reason: 'one media frame for image and video',
      );

      final strip = tester.getSize(find.byType(MediaPreview));
      expect(strip.height, _expectedTileHeight);
    });

    testWidgets('MediaPreview defaults read the same 4:5 authority without '
        'caller overrides', (tester) async {
      expect(selectedMediaTileWidth, _expectedTileWidth);
      expect(selectedMediaTileHeight, _expectedTileHeight);
      expect(
        selectedMediaTileWidth / selectedMediaTileHeight,
        closeTo(4 / 5, 0.0001),
      );

      await _pumpPreview(tester, items: [_img('default.jpg')]);

      final imageSize = tester.getSize(find.byType(Image).first);
      _expectMediaFrame(imageSize, which: 'defaults/Image');

      final frames = _imageFrame();
      expect(frames, findsOneWidget);
      _expectMediaFrame(tester.getSize(frames), which: 'defaults/ClipRRect');
    });

    testWidgets('remove control is present and does not resize the media '
        'frame', (tester) async {
      await _pumpSection(tester, items: [_img('satu.jpg')]);

      final closeIcons = find.byIcon(Icons.close);
      expect(closeIcons, findsOneWidget);
      expect(tester.widget<Icon>(closeIcons).semanticLabel, 'Hapus media');

      final imageSize = tester.getSize(find.byType(Image).first);
      _expectMediaFrame(imageSize, which: 'remove/Image');

      final frames = _imageFrame();
      expect(frames, findsOneWidget);
      _expectMediaFrame(tester.getSize(frames), which: 'remove/ClipRRect');
    });
  });
}
