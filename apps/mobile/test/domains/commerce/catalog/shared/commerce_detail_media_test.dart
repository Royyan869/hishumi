import 'package:cached_network_image/cached_network_image.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_media.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/media_carousel_widget.dart';
import 'package:hishumi/shared/widgets/media_viewer_widget.dart';

/// Widget tests for the ONE canonical commerce detail media renderer
/// (media law 2026-10-14) — both ForSale and Auction detail screens mount
/// this widget, so its carousel, 4:5 cover preview and fullscreen hand-off
/// are locked here once instead of per channel.
Widget _wrap(List<MediaEntity> media) {
  return MaterialApp(
    home: Scaffold(
      body: CommerceDetailMedia(media: media, title: 'Sanke Auction'),
    ),
  );
}

MediaEntity _image(String id, String url) {
  return MediaEntity(
    id: id,
    originalUrl: url,
    type: MediaType.image,
    createdAt: DateTime.parse('2026-01-01T00:00:00.000Z'),
  );
}

String _resolveImageUrl(ImageProvider<Object> provider) {
  final resolved = provider is ResizeImage ? provider.imageProvider : provider;
  // The canonical carousel loads through CachedNetworkImage; only legacy
  // paths produce a raw NetworkImage.
  if (resolved is CachedNetworkImageProvider) return resolved.url;
  return (resolved as NetworkImage).url;
}

void main() {
  testWidgets('canonical detail media renders media in declared order', (
    tester,
  ) async {
    const firstUrl =
        'https://cdn.example.com/auctions/auction-1-first.jpg?X-Amz-Signature=one';
    const secondUrl =
        'https://cdn.example.com/auctions/auction-1-second.jpg?X-Amz-Signature=two';

    await tester.pumpWidget(
      _wrap([_image('first', firstUrl), _image('second', secondUrl)]),
    );

    final pageView = find.byType(PageView);
    expect(pageView, findsOneWidget);

    // Only the current page is built initially; it is the FIRST declared item.
    var images = tester.widgetList<Image>(find.byType(Image)).toList();
    expect(images, hasLength(1));
    expect(_resolveImageUrl(images.first.image), firstUrl);

    final controller = tester.widget<PageView>(pageView).controller;
    expect(controller, isNotNull);

    await tester.drag(pageView, const Offset(-900, 0));
    // Bounded pumps: the carousel's loading shimmer never settles under
    // fake async.
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 600));

    // The pager reaches the second declared item.
    expect(controller!.page, closeTo(1.0, 0.01));
    images = tester.widgetList<Image>(find.byType(Image)).toList();
    expect(images, isNotEmpty);
    final urls = images.map((i) => _resolveImageUrl(i.image)).toList();
    expect(urls, contains(secondUrl));
    // The title is NOT part of the media block — both detail channels render
    // it as the first body item (canonical detail skeleton).
    expect(find.byType(MediaCarouselWidget), findsOneWidget);
  });

  testWidgets('canonical detail media preserves page controller on refresh', (
    tester,
  ) async {
    const firstUrl =
        'https://cdn.example.com/auctions/auction-1-first.jpg?X-Amz-Signature=one';
    const secondUrl =
        'https://cdn.example.com/auctions/auction-1-second.jpg?X-Amz-Signature=two';
    const firstUrlUpdated =
        'https://cdn.example.com/auctions/auction-1-first.jpg?X-Amz-Signature=updated';
    const secondUrlUpdated =
        'https://cdn.example.com/auctions/auction-1-second.jpg?X-Amz-Signature=updated';

    await tester.pumpWidget(
      _wrap([_image('first', firstUrl), _image('second', secondUrl)]),
    );

    final controllerBefore = tester
        .widget<PageView>(find.byType(PageView))
        .controller;
    expect(find.byType(MediaCarouselWidget), findsOneWidget);

    await tester.drag(find.byType(PageView), const Offset(-900, 0));
    // Bounded pumps: the carousel's loading shimmer never settles under
    // fake async.
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 600));

    await tester.pumpWidget(
      _wrap([
        _image('first', firstUrlUpdated),
        _image('second', secondUrlUpdated),
      ]),
    );
    // Bounded pumps: the carousel's loading shimmer never settles under
    // fake async.
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 600));

    final controllerAfter = tester
        .widget<PageView>(find.byType(PageView))
        .controller;
    expect(identical(controllerBefore, controllerAfter), isTrue);
    // The refresh keeps the pager on the second declared item.
    expect(controllerAfter?.page, closeTo(1.0, 0.01));

    // Every rendered page picked up the refreshed URLs.
    final images = tester.widgetList<Image>(find.byType(Image)).toList();
    expect(images, isNotEmpty);
    final urls = images.map((i) => _resolveImageUrl(i.image)).toSet();
    for (final url in urls) {
      expect(url, anyOf(firstUrlUpdated, secondUrlUpdated));
    }
    expect(urls, contains(secondUrlUpdated));
  });

  testWidgets(
    'detail gallery uses the 4:5 cover preview and opens fullscreen',
    (tester) async {
      const firstUrl = 'https://cdn.example.com/auctions/cover.jpg';

      await tester.pumpWidget(_wrap([_image('first', firstUrl)]));
      await tester.pump();

      // Preview law (owner 2026-10-14): 4:5 frame filled with cover — no
      // letterbox. The fullscreen viewer keeps contain.
      final frame = tester.widget<AspectRatio>(
        find
            .descendant(
              of: find.byType(MediaCarouselWidget),
              matching: find.byType(AspectRatio),
            )
            .first,
      );
      expect(frame.aspectRatio, 4 / 5);
      final preview = tester.widget<AppImage>(
        find
            .descendant(
              of: find.byType(MediaCarouselWidget),
              matching: find.byType(AppImage),
            )
            .first,
      );
      expect(
        preview.fit,
        BoxFit.cover,
        reason: 'the preview frame is filled — letterbox is forbidden',
      );

      // Tap opens the shared fullscreen viewer.
      await tester.tap(find.byType(MediaCarouselWidget));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.byType(MediaViewerWidget), findsOneWidget);
    },
  );

  testWidgets(
    'detail preview renders the proven display derivative with blurhash and decode budget',
    (tester) async {
      // Owner law: a proven persisted display derivative wins; blurhash and
      // one decode budget stay.
      const originalUrl = 'https://cdn.example.com/auctions/original.jpg';
      const thumbnailUrl = 'https://cdn.example.com/auctions/thumb.jpg';
      const hash = 'LKO2?U%2Tw=w]~RBVZRi};RPxuwH';

      await tester.pumpWidget(
        _wrap([
          MediaEntity(
            id: 'thumbed',
            originalUrl: originalUrl,
            type: MediaType.image,
            blurhash: hash,
            createdAt: DateTime.parse('2026-01-01T00:00:00.000Z'),
            variants: const {'thumbnail': thumbnailUrl},
          ),
        ]),
      );
      await tester.pump();

      // ONE render policy, shared with the marketplace card and the feed
      // mosaic: the persisted display derivative, its blurhash, and one
      // decode budget.
      final preview = tester.widget<AppImage>(
        find
            .descendant(
              of: find.byType(MediaCarouselWidget),
              matching: find.byType(AppImage),
            )
            .first,
      );
      expect(preview.imageUrl, thumbnailUrl);
      expect(preview.blurhash, hash);
      expect(preview.cacheWidth, 600);
      expect(preview.fit, BoxFit.cover);

      // The blurhash layer cross-fades the image in, which issues a real image
      // request; the harness answers 400. Drain that expected service-level
      // failure — it is not part of this contract.
      await tester.pump(const Duration(milliseconds: 600));
      while (tester.takeException() != null) {}
    },
  );

  testWidgets('canonical detail media renders the neutral placeholder when '
      'the payload has no usable URL', (tester) async {
    await tester.pumpWidget(_wrap(const []));
    await tester.pump();

    expect(find.byType(MediaCarouselWidget), findsNothing);
    expect(find.byType(MediaViewerWidget), findsNothing);
    expect(find.byIcon(Icons.image_outlined), findsOneWidget);
  });
}
