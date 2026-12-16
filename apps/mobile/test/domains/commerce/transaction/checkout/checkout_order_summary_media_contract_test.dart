/// CHECKOUT MEDIA CONTRACT — the order summary renders the product's
/// canonical preview via `List<MediaEntity>.previewImageUrl` (first image's
/// original URL, else the first video poster, else null).
///
/// Owner media law (ONE rule, mirror of backend `ResolveReadableCardThumbnailURL`):
/// image → original read URL (a Lambda variant is an optimisation, never a
/// prerequisite for rendering); video → poster derivative; a video reference
/// is never handed to an image decoder.
library;

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/widgets/app_image.dart';

String _read(String path) => File(path).readAsStringSync();

void main() {
  group('checkout order summary media source contract', () {
    final source = _read(
      'lib/domains/commerce/transaction/checkout/presentation/widgets/checkout_order_summary_section.dart',
    );

    test('ForSale summary uses the canonical preview rule', () {
      expect(source, contains('forSale.media.previewImageUrl'));
      expect(source, isNot(contains('first.thumbnailUrl')));
    });

    test('Auction summary uses the canonical preview rule', () {
      expect(source, contains('auction.media.previewImageUrl'));
      expect(source, isNot(contains('first.thumbnailUrl')));
    });

    test('summary never hands a raw video URL to the image renderer', () {
      // NEGATIVE: no raw original path may reach AppImage. The canonical
      // accessor resolves video-first to the poster, never to the mp4.
      expect(source, isNot(contains('Image.network')));
    });
  });

  group('MediaEntity.thumbnailUrl is image-renderable only', () {
    test('image without a thumbnail variant falls back to originalUrl', () {
      final media = MediaEntity(
        id: 'm1',
        originalUrl: 'https://cdn.example/koi.jpg',
        type: MediaType.image,
        createdAt: DateTime.utc(2026, 1, 1),
      );
      expect(media.thumbnailUrl, 'https://cdn.example/koi.jpg');
    });

    test('video without a thumbnail variant has no preview URL', () {
      final media = MediaEntity(
        id: 'm2',
        originalUrl: 'https://cdn.example/clip.mp4',
        type: MediaType.video,
        createdAt: DateTime.utc(2026, 1, 1),
      );
      expect(media.thumbnailUrl, isNull);
    });

    test('video with a thumbnail variant uses the poster frame', () {
      final media = MediaEntity(
        id: 'm3',
        originalUrl: 'https://cdn.example/clip.mp4',
        type: MediaType.video,
        createdAt: DateTime.utc(2026, 1, 1),
        variants: const {'thumbnail': 'https://cdn.example/clip_poster.jpg'},
      );
      expect(media.thumbnailUrl, 'https://cdn.example/clip_poster.jpg');
    });
  });

  group('AppImage treats absent media as unavailable', () {
    testWidgets('null thumbnail URL renders the placeholder', (tester) async {
      await tester.pumpWidget(
        MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(body: AppImage(imageUrl: null)),
        ),
      );
      expect(find.byIcon(Icons.image_outlined), findsOneWidget);
    });

    testWidgets('empty thumbnail URL renders the placeholder', (tester) async {
      await tester.pumpWidget(
        MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(body: AppImage(imageUrl: '')),
        ),
      );
      expect(find.byIcon(Icons.image_outlined), findsOneWidget);
    });
  });
}
