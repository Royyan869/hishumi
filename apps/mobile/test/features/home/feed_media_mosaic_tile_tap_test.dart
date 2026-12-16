import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/features/home/presentation/widgets/feed_media_mosaic.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/widgets/app_image.dart';

/// FEED MEDIA MOSAIC TILE-TAP CONTRACT (owner media law 2026-10-14).
///
/// Locks the optional [FeedMediaMosaic.onTileTap] seam added for the Comment
/// fullscreen-viewer path:
///  - with a callback, each tile reports ITS OWN index (1-tile, multi-tile,
///    and the "+N" overlay tile alike — never a hidden media index);
///  - without a callback, the mosaic installs NO tap handler of its own, so
///    the enclosing card keeps the legacy bubble-up behaviour.
///
/// Geometry and `BoxFit.cover` stay locked by
/// `content_card_media_network_contract_test.dart` — not duplicated here.
MediaEntity _media(
  String id,
  String url, {
  MediaType type = MediaType.image,
  int position = 0,
}) {
  return MediaEntity(
    id: id,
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
    home: Scaffold(body: SingleChildScrollView(child: child)),
  );
}

Finder _tileHandlers(WidgetTester tester) {
  return find.descendant(
    of: find.byType(FeedMediaMosaic),
    matching: find.byType(GestureDetector),
  );
}

void main() {
  testWidgets('single tile with a callback reports index 0', (tester) async {
    final tapped = <int>[];
    await tester.pumpWidget(
      _wrap(
        FeedMediaMosaic(
          media: [
            _media('m0', 'https://cdn.example.test/images/a.jpg', position: 0),
          ],
          onTileTap: tapped.add,
        ),
      ),
    );
    await tester.pump();

    expect(find.byType(FeedMediaMosaic), findsOneWidget);
    expect(_tileHandlers(tester), findsOneWidget);

    await tester.tap(find.byType(AppImage).first);
    await tester.pump();

    expect(tapped, [0]);
  });

  testWidgets('multi-tile layout reports the tapped tile index', (
    tester,
  ) async {
    final tapped = <int>[];
    await tester.pumpWidget(
      _wrap(
        FeedMediaMosaic(
          media: [
            _media('m0', 'https://cdn.example.test/images/a.jpg', position: 0),
            _media(
              'm1',
              'https://cdn.example.test/videos/clip.mp4',
              type: MediaType.video,
              position: 1,
            ),
          ],
          onTileTap: tapped.add,
        ),
      ),
    );
    await tester.pump();

    // Two tiles → exactly two mosaic-owned handlers (image + video).
    expect(_tileHandlers(tester), findsNWidgets(2));

    await tester.tap(find.byType(AppImage).first); // tile 0 (image poster)
    await tester.pump();
    expect(tapped, [0]);

    await tester.tap(find.byIcon(Icons.play_circle_outline)); // tile 1 (video)
    await tester.pump();
    expect(tapped, [0, 1]);
  });

  testWidgets('the "+N" overlay tile reports its own tile index, not a '
      'hidden media index', (tester) async {
    final tapped = <int>[];
    await tester.pumpWidget(
      _wrap(
        // Constrained width: 4:5 tiles stack taller than the old square grid,
        // so a full-width surface (800px) would push the "+N" tile below the
        // 600px test viewport.
        SizedBox(
          width: 400,
          child: FeedMediaMosaic(
            media: List.generate(
              5,
              (i) => _media(
                'm$i',
                'https://cdn.example.test/images/$i.jpg',
                position: i,
              ),
            ),
            onTileTap: tapped.add,
          ),
        ),
      ),
    );
    await tester.pump();

    // 2x2 grid: four rendered tiles (the fifth lives behind the overlay).
    expect(_tileHandlers(tester), findsNWidgets(4));
    expect(find.text('+1'), findsOneWidget);

    await tester.tap(find.text('+1')); // overlay sits on tile index 3
    await tester.pump();

    expect(tapped, [3], reason: 'overlay tile = index 3, never hidden index 4');
  });

  testWidgets('without a callback the mosaic installs no handler and the '
      'enclosing card keeps the tap', (tester) async {
    var parentTapped = false;
    await tester.pumpWidget(
      _wrap(
        GestureDetector(
          onTap: () => parentTapped = true,
          child: FeedMediaMosaic(
            media: [
              _media(
                'm0',
                'https://cdn.example.test/images/a.jpg',
                position: 0,
              ),
            ],
          ),
        ),
      ),
    );
    await tester.pump();

    // Structural: no mosaic-owned GestureDetector…
    expect(_tileHandlers(tester), findsNothing);

    // …and the behavioural proof: the tap reaches the enclosing handler.
    await tester.tap(find.byType(AppImage).first);
    await tester.pump();
    expect(parentTapped, isTrue);
  });
}
