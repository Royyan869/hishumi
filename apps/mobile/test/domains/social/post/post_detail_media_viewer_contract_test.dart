/// CONTENT MEDIA FULLSCREEN RENDER CONTRACT
///
/// Pins the canonical Post media rendering path:
///   backend-resolved CloudFront URL
///     → `MediaEntity.originalUrl`
///     → `CommerceDetailMedia` (shared detail renderer, media law 2026-10-14)
///     → `MediaViewerWidget`
///     → image: `AppImage` (URL as-is)
///     → video: `MediaViewerVideoPlayer` (never the image widget).
///
/// NEGATIVE PROOF: the render decision comes from `MediaEntity.type`, never
/// from a URL file extension, and the detail screen hosts NO duplicate
/// media renderer — only the shared authority does.
library;

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/media_viewer_video_player.dart';
import 'package:hishumi/shared/widgets/media_viewer_widget.dart';
import 'package:hishumi/generated/app_localizations.dart';

MediaEntity _media({
  required String url,
  required MediaType type,
  required int position,
}) {
  return MediaEntity(
    id: 'media-$position',
    originalUrl: url,
    type: type,
    position: position,
    createdAt: DateTime.utc(2026, 9, 16),
  );
}

Widget _wrap(Widget child) {
  return MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: child,
  );
}

void main() {
  testWidgets('fullscreen viewer renders the backend URL as-is', (
    tester,
  ) async {
    const backendUrl =
        'https://cdn.example.test/images/1749600000002_detail.jpg';

    await tester.pumpWidget(
      _wrap(
        MediaViewerWidget(
          media: [_media(url: backendUrl, type: MediaType.image, position: 0)],
        ),
      ),
    );
    await tester.pump();

    expect(find.byType(AppImage), findsWidgets);
    final appImage = tester.widget<AppImage>(find.byType(AppImage).first);
    expect(appImage.imageUrl, backendUrl);
  });

  testWidgets('a video entity renders through the video primitive and never '
      'reaches the image widget', (tester) async {
    const videoUrl = 'https://cdn.example.test/videos/media';

    await tester.pumpWidget(
      _wrap(
        MediaViewerWidget(
          media: [_media(url: videoUrl, type: MediaType.video, position: 0)],
        ),
      ),
    );
    await tester.pump();

    expect(find.byType(MediaViewerVideoPlayer), findsOneWidget);
    expect(find.byType(AppImage), findsNothing);
  });

  testWidgets('an image entity whose URL has a video-looking suffix is still '
      'an image (type, not extension, is the authority)', (tester) async {
    const imageUrl = 'https://cdn.example.test/images/poster.mp4';

    await tester.pumpWidget(
      _wrap(
        MediaViewerWidget(
          media: [_media(url: imageUrl, type: MediaType.image, position: 0)],
        ),
      ),
    );
    await tester.pump();

    expect(find.byType(MediaViewerVideoPlayer), findsNothing);
    final appImage = tester.widget<AppImage>(find.byType(AppImage).first);
    expect(appImage.imageUrl, imageUrl);
  });

  group('detail media runs through the canonical CommerceDetailMedia', () {
    final screen = File(
      'lib/domains/social/post/presentation/screens/post_detail_screen.dart',
    ).readAsStringSync();
    final media = File(
      'lib/domains/commerce/catalog/shared/presentation/widgets/'
      'commerce_detail_media.dart',
    ).readAsStringSync();

    test(
      'screen mounts the shared renderer with the media list and @title',
      () {
        expect(screen.contains('CommerceDetailMedia('), isTrue);
        expect(screen.contains('media: post.media'), isTrue);
        expect(screen.contains(r"'@${post.authorUsername}'"), isTrue);
      },
    );

    test('screen hosts no duplicate media renderer', () {
      expect(screen.contains('MediaCarouselWidget('), isFalse);
      expect(screen.contains('MediaViewerWidget('), isFalse);
      expect(screen.contains('PageView.builder('), isFalse);
      expect(screen.contains('BoxFit.'), isFalse);
    });

    test(
      'canonical renderer owns the 4:5 cover carousel and shared viewer',
      () {
        expect(media.contains('MediaCarouselWidget('), isTrue);
        expect(media.contains('aspectRatio: 4 / 5'), isTrue);
        // Fit is the shared carousel's invariant (cover), never a per-call
        // knob here — a `fit:` argument could resurrect letterboxing.
        expect(media.contains('fit: BoxFit'), isFalse);
        expect(media.contains('MediaViewerWidget('), isTrue);
        expect(media.contains('aspectRatio: 4 / 3'), isFalse);
      },
    );
  });
}
