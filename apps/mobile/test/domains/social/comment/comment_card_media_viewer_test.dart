import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/src/router/route_paths.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/comment_card.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_resource_projection_card.dart';
import 'package:hishumi/features/home/presentation/widgets/feed_media_mosaic.dart';
import 'package:hishumi/shared/attachment/entities/share_reference.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/media_viewer_video_player.dart';
import 'package:hishumi/shared/widgets/media_viewer_widget.dart';

/// COMMENT MEDIA VIEWER CONTRACT (owner media law 2026-10-14).
///
/// Runtime proof (widget boundary, not source text) that a CommentCard with
/// media:
///  - renders the shared FeedMediaMosaic from the comment's media list;
///  - opens the canonical MediaViewerWidget on tile tap with the tapped
///    index and the FULL position-ordered list (image AND video pages);
///  - keeps the commerce attachment card on its own callback path — it never
///    opens the media viewer.
CommentMedia _commentMedia({
  required String id,
  required String url,
  String type = 'image',
  required int position,
  String? thumb,
}) {
  return CommentMedia(
    id: id,
    mediaUrl: url,
    mediaType: type,
    position: position,
    thumbnailUrl: thumb,
  );
}

Comment _comment({
  List<CommentMedia> media = const [],
  String type = 'normal',
  ShareReference? reference,
  ResourceProjection? projection,
}) {
  return Comment(
    id: 'c1',
    authorId: 'u1',
    postId: 'content-1',
    authorUsername: 'yayan',
    body: 'cek koi',
    type: type,
    createdAt: DateTime.utc(2026, 9, 16),
    media: media,
    reference: reference,
    resourceProjection: projection,
  );
}

Widget _wrap(Widget card) {
  return ProviderScope(
    child: MaterialApp.router(
      locale: const Locale('id'),
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      routerConfig: GoRouter(
        initialLocation: '/comment/post/content-1',
        routes: [
          GoRoute(
            path: '/comment/post/:postId',
            builder: (context, state) =>
                Scaffold(body: SingleChildScrollView(child: card)),
          ),
          GoRoute(
            path: RoutePaths.forSaleDetail,
            builder: (context, state) =>
                const Scaffold(body: Text('for-sale-detail')),
          ),
        ],
      ),
    ),
  );
}

Finder _tileHandlers(WidgetTester tester) {
  return find.descendant(
    of: find.byType(FeedMediaMosaic),
    matching: find.byType(GestureDetector),
  );
}

void main() {
  testWidgets('renders the shared FeedMediaMosaic from the comment media', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        CommentCard(
          comment: _comment(
            media: [
              _commentMedia(
                id: 'm0',
                url: 'https://cdn.example.test/images/a.jpg',
                position: 0,
              ),
              _commentMedia(
                id: 'm1',
                url: 'https://cdn.example.test/images/b.jpg',
                position: 1,
              ),
            ],
          ),
          userName: '@yayan',
        ),
      ),
    );
    await tester.pump();

    expect(find.byType(FeedMediaMosaic), findsOneWidget);
    expect(find.byType(AppImage), findsNWidgets(2));
  });

  testWidgets(
    'tile tap opens the canonical viewer at the tapped index with the full '
    'position-ordered list',
    (tester) async {
      // Deliberately UNsorted: position 1 arrives before position 0.
      await tester.pumpWidget(
        _wrap(
          CommentCard(
            comment: _comment(
              media: [
                _commentMedia(
                  id: 'm1',
                  url: 'https://cdn.example.test/images/b.jpg',
                  position: 1,
                ),
                _commentMedia(
                  id: 'm0',
                  url: 'https://cdn.example.test/images/a.jpg',
                  position: 0,
                ),
              ],
            ),
            userName: '@yayan',
          ),
        ),
      );
      await tester.pump();

      // Tap the SECOND rendered tile (position 1 after the sort).
      await tester.tap(_tileHandlers(tester).at(1));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.byType(MediaViewerWidget), findsOneWidget);
      final viewer = tester.widget<MediaViewerWidget>(
        find.byType(MediaViewerWidget),
      );
      expect(viewer.initialIndex, 1);
      expect(viewer.title, '@yayan');
      expect(
        viewer.media.map((m) => m.originalUrl).toList(),
        [
          'https://cdn.example.test/images/a.jpg',
          'https://cdn.example.test/images/b.jpg',
        ],
        reason: 'the viewer receives the FULL list in position order',
      );
    },
  );

  testWidgets('a video tile opens the viewer with the shared video player', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        CommentCard(
          comment: _comment(
            media: [
              _commentMedia(
                id: 'm0',
                url: 'https://cdn.example.test/images/a.jpg',
                position: 0,
              ),
              _commentMedia(
                id: 'm1',
                url: 'https://cdn.example.test/videos/clip.mp4',
                type: 'video',
                position: 1,
                thumb: 'https://cdn.example.test/videos/clip_poster.jpg',
              ),
            ],
          ),
          userName: '@yayan',
        ),
      ),
    );
    await tester.pump();

    await tester.tap(_tileHandlers(tester).at(1));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));

    expect(find.byType(MediaViewerWidget), findsOneWidget);
    final viewer = tester.widget<MediaViewerWidget>(
      find.byType(MediaViewerWidget),
    );
    expect(viewer.initialIndex, 1);
    expect(viewer.media[1].type, MediaType.video);
    expect(viewer.media[0].type, MediaType.image);

    // Video renders through the shared playback primitive inside the viewer.
    // (A global "no AppImage" negative is deliberately NOT asserted: the
    // dialog does not unmount the CommentCard mosaic behind it, and the
    // player may render a poster backdrop — the player-selection proof
    // above is the meaningful decoder-path contract.)
    expect(find.byType(MediaViewerVideoPlayer), findsOneWidget);
  });

  testWidgets(
    'the commerce attachment keeps its own navigation and never opens the '
    'media viewer',
    (tester) async {
      final projection = ResourceProjection.fromJson(const {
        'state': 'LIVE',
        'resource_type': 'for_sale',
        'resource_id': 'sale-1',
        'viewer_capabilities': {
          'can_view': true,
          'can_interact': true,
          'blocked_by_tombstone': false,
        },
        'for_sale': {
          'title': 'Kohaku 50cm',
          'media': <Map<String, dynamic>>[],
          'price': {'amount': 500000, 'currency': 'IDR'},
          'status': 'active',
          'quantity_available': 3,
          'negotiation_enabled': true,
          'seller': {
            'user': {'id': 'seller-1', 'username': 'seller'},
          },
        },
      });

      await tester.pumpWidget(
        _wrap(
          CommentCard(
            comment: _comment(
              type: 'commerce_reference',
              media: [
                _commentMedia(
                  id: 'm0',
                  url: 'https://cdn.example.test/images/a.jpg',
                  position: 0,
                ),
              ],
              reference: ShareReference.forSale(
                forSaleId: 'sale-1',
                title: 'snapshot-title',
              ),
              projection: projection,
            ),
            userName: '@seller',
          ),
        ),
      );
      await tester.pump();

      expect(find.byType(FeedMediaMosaic), findsOneWidget);
      expect(find.byType(PostResourceProjectionCard), findsOneWidget);

      // The 4:5 media mosaic pushes the attachment card below the 600px
      // test viewport — scroll it into view before tapping.
      await tester.scrollUntilVisible(
        find.byType(PostResourceProjectionCard),
        200,
        scrollable: find.byType(Scrollable),
      );
      await tester.pump();

      await tester.tap(find.byType(PostResourceProjectionCard));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      expect(
        find.text('for-sale-detail'),
        findsOneWidget,
        reason: 'the attachment card opens the canonical For Sale detail',
      );
      expect(
        find.byType(MediaViewerWidget),
        findsNothing,
        reason: 'the attachment card must never open the comment media viewer',
      );
    },
  );
}
