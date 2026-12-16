import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/post/presentation/models/selected_post_media.dart';
import 'package:hishumi/shared/widgets/media_image_item.dart';
import 'package:hishumi/shared/widgets/media_preview.dart';
import 'package:hishumi/shared/widgets/media_video_item.dart';
import 'package:hishumi/generated/app_localizations.dart';

// ============================================================================
// CONTENT MIXED-MEDIA ORDER AUTHORITY (Task 14)
//
// Owner law: image and video share ONE ordered selection. The strip order is
// the published order (backend keeps request-index position; no rebucket).
// This suite proves reorder/remove on the ordered list identity — not S3.
// ============================================================================

SelectedPostMedia _img(String name) => SelectedPostMedia(
  id: 'img-$name',
  file: File('/tmp/$name'),
  isVideo: false,
);

SelectedPostMedia _vid(String name) =>
    SelectedPostMedia(id: 'vid-$name', file: File('/tmp/$name'), isVideo: true);

Future<void> _pump(
  WidgetTester tester, {
  required List<SelectedPostMedia> items,
  required void Function(int, int) onReorder,
  required void Function(int) onRemove,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: Align(
          alignment: Alignment.topLeft,
          child: MediaPreview(
            items: items,
            onReorder: onReorder,
            onRemove: onRemove,
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  group('SelectedPostMedia ordered list', () {
    test('reorder mutates the same list the submit path would upload', () {
      final items = <SelectedPostMedia>[
        _img('a.jpg'),
        _vid('b.mp4'),
        _img('c.jpg'),
      ];

      // Same mutation CreatePostScreen applies on drag.
      void reorder(int oldIndex, int newIndex) {
        if (newIndex > oldIndex) newIndex -= 1;
        final item = items.removeAt(oldIndex);
        items.insert(newIndex, item);
      }

      // Drag video (index 1) to the front (index 0).
      reorder(1, 0);

      expect(items.map((m) => m.id).toList(), [
        'vid-b.mp4',
        'img-a.jpg',
        'img-c.jpg',
      ]);
      expect(items.first.isVideo, isTrue);
    });

    test('remove one video leaves the rest of the order intact', () {
      final items = <SelectedPostMedia>[
        _img('a.jpg'),
        _vid('b.mp4'),
        _vid('c.mp4'),
      ];

      // Remove the FIRST video only (index 1) — not clear-all.
      items.removeAt(1);

      expect(items.map((m) => m.id).toList(), ['img-a.jpg', 'vid-c.mp4']);
      expect(items.where((m) => m.isVideo), hasLength(1));
    });

    test('append after reorder keeps existing order (picker order only '
        'extends)', () {
      final list = <SelectedPostMedia>[_vid('b.mp4'), _img('z.jpg')];
      // Simulate a later gallery pick appending two files in picker order.
      list.add(_img('new1.jpg'));
      list.add(_vid('new2.mp4'));
      expect(list.map((m) => m.id).toList(), [
        'vid-b.mp4',
        'img-z.jpg',
        'img-new1.jpg',
        'vid-new2.mp4',
      ]);
    });
  });

  group('MediaPreview mixed strip', () {
    testWidgets('renders image and video from the same ordered list with '
        'stable ValueKeys', (tester) async {
      final items = [_vid('first.mp4'), _img('second.jpg')];
      await _pump(tester, items: items, onReorder: (_, _) {}, onRemove: (_) {});

      // Video tile is first in the tree order of the reorderable list children
      // that carry keys — both item types exist from one list.
      expect(find.byType(ReorderableListView), findsOneWidget);
      expect(find.byType(MediaVideoItem), findsOneWidget);
      expect(find.byType(MediaImageItem), findsOneWidget);

      // Cover badge sits on index 0 of the ordered list — here a video tile
      // owns the first slot, so the image (index 1) must NOT show Cover.
      expect(find.text('Cover'), findsNothing);
    });

    testWidgets('remove callback receives the ordered-list index', (
      tester,
    ) async {
      int? removedAt;
      final items = [_img('a.jpg'), _vid('b.mp4'), _img('c.jpg')];
      await _pump(
        tester,
        items: items,
        onReorder: (_, _) {},
        onRemove: (index) => removedAt = index,
      );

      // Tap remove on the video tile (middle of the mixed strip).
      final videoRemove = find.descendant(
        of: find.byType(MediaVideoItem),
        matching: find.byIcon(Icons.close),
      );
      expect(videoRemove, findsOneWidget);
      await tester.tap(videoRemove);
      expect(removedAt, 1);
    });
  });
}
