/// COMMERCE PREVIEW CONVERGENCE — picker + pending chips.
///
/// Preview surfaces must feed the image renderer a decoder-safe URL only:
/// THE canonical preview rule (`List<MediaEntity>.previewImageUrl` —
/// first image's proven derivative or original, else a video's poster,
/// else null). A video without a proven display derivative has NO preview
/// URL and must fall back to the placeholder — its `.mp4` original must
/// never reach [AppImage].
///
/// Proof is layered: a model contract for `MediaEntity.thumbnailUrl`, a widget
/// contract for the shared [PendingCommerceChip] renderer, and a source
/// contract binding the three surfaces to the canonical accessor.
library;

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/pending_commerce_chip.dart';

String _read(String path) => File(path).readAsStringSync();

void main() {
  // ── Model contract: MediaEntity.thumbnailUrl is image-renderable only ────
  group('MediaEntity.thumbnailUrl is image-renderable only', () {
    test('image falls back to its original (image) URL', () {
      final media = MediaEntity(
        id: 'i',
        originalUrl: 'https://cdn.example/koi.jpg',
        type: MediaType.image,
        createdAt: DateTime.utc(2026, 1, 1),
      );
      expect(media.thumbnailUrl, 'https://cdn.example/koi.jpg');
    });

    test('video with a poster uses the poster, never the mp4 original', () {
      final media = MediaEntity(
        id: 'v',
        originalUrl: 'https://cdn.example/clip.mp4',
        type: MediaType.video,
        createdAt: DateTime.utc(2026, 1, 1),
        variants: const {'thumbnail': 'https://cdn.example/clip_poster.jpg'},
      );
      expect(media.thumbnailUrl, 'https://cdn.example/clip_poster.jpg');
      expect(media.thumbnailUrl, isNot(media.originalUrl));
    });

    test('video without a poster has NO preview URL', () {
      final media = MediaEntity(
        id: 'v0',
        originalUrl: 'https://cdn.example/clip.mp4',
        type: MediaType.video,
        createdAt: DateTime.utc(2026, 1, 1),
      );
      expect(media.thumbnailUrl, isNull);
    });
  });

  // ── Widget contract: PendingCommerceChip renders preview / placeholder ───
  group('PendingCommerceChip media slot', () {
    testWidgets('renders the poster URL through AppImage', (tester) async {
      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(
            body: PendingCommerceChip(
              title: 'Koi',
              imageUrl: 'https://cdn.example/clip_poster.jpg',
            ),
          ),
        ),
      );
      final image = tester.widget<AppImage>(find.byType(AppImage));
      expect(image.imageUrl, 'https://cdn.example/clip_poster.jpg');
      expect(image.imageUrl, isNot(contains('.mp4')));
    });

    testWidgets('falls back to the placeholder when no preview exists', (
      tester,
    ) async {
      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(body: PendingCommerceChip(title: 'Koi')),
        ),
      );
      expect(find.byType(AppImage), findsNothing);
      expect(find.byIcon(Icons.image_not_supported), findsOneWidget);
    });
  });

  // ── Source contract: the three surfaces delegate to THE preview rule ─────
  group('preview surfaces use the canonical preview rule', () {
    test('commerce picker tiles use previewImageUrl', () {
      final source = _read(
        'lib/domains/social/comment/presentation/widgets/commerce_resource_picker.dart',
      );
      expect(source, contains('.previewImageUrl'));
      expect(source, isNot(contains('.first.thumbnailUrl')));
      expect(source, isNot(contains('.firstUrl')));
      expect(source, isNot(contains('.originalUrl')));
    });

    test('chat pending chip from a new for-sale uses previewImageUrl', () {
      final source = _read(
        'lib/domains/chat/chat/presentation/screens/chat_detail_screen.dart',
      );
      expect(source, contains('data.media.previewImageUrl'));
      expect(source, isNot(contains('.originalUrl')));
    });

    test('comment pending reference from a new for-sale uses previewImageUrl', () {
      final source = _read(
        'lib/domains/social/comment/presentation/widgets/comment_input_with_commerce_reference.dart',
      );
      expect(source, contains('result.media.previewImageUrl'));
      expect(source, isNot(contains('.originalUrl')));
    });
  });
}
