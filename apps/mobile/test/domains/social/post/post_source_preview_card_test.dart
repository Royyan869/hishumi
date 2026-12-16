// CONTENT SOURCE PREVIEW — consolidation contract (Owner 2026-10-17).
//
// Feed share and chat share of LIVE content must use the SAME canonical
// [PostSourcePreviewCard]: author → caption → 4:5 media; never re-badge
// with Konten/LIVE; never invent lifecycle captions.

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/chat_resource_projection_card.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_resource_projection_card.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_source_preview_card.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:visibility_detector/visibility_detector.dart';

Map<String, dynamic> _contentLiveJson({
  String caption = 'Kolam koi baru',
  bool withMedia = true,
  bool withNested = false,
}) {
  return {
    'state': 'LIVE',
    'resource_type': 'post',
    'resource_id': 'content-src-1',
    'viewer_capabilities': {
      'can_view': true,
      'can_interact': false,
      'blocked_by_tombstone': false,
    },
    'post': {
      'caption': caption,
      'media': [
        if (withMedia)
          {'url': 'https://cdn.example.test/content.jpg', 'kind': 'image'},
      ],
      'lifecycle': 'active',
      'created_at': '2026-09-16T10:11:12Z',
      'author': {
        'id': 'author-9',
        'username': 'pemilik_konten',
        'avatar_url': null,
        'lifecycle': 'active',
      },
      if (withNested)
        'nested_resource': {
          'resource_type': 'for_sale',
          'resource_id': 'sale-nested-1',
        },
    },
  };
}

Future<void> _pump(
  WidgetTester tester,
  Widget card, {
  double width = 360,
}) async {
  tester.view.physicalSize = Size(width, 800);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    MaterialApp(
      locale: const Locale('id'),
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      home: Scaffold(
        body: SingleChildScrollView(
          child: Align(alignment: Alignment.topLeft, child: card),
        ),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  setUp(() {
    VisibilityDetectorController.instance.updateInterval = Duration.zero;
  });

  testWidgets('chat share uses PostSourcePreviewCard with source hierarchy', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson(_contentLiveJson());
    await _pump(
      tester,
      ChatResourceProjectionCard(resourceProjection: projection),
    );

    expect(find.byType(PostSourcePreviewCard), findsOneWidget);
    // Hierarchy: author first, caption, media — not marketplace title/value.
    expect(find.text('@pemilik_konten'), findsOneWidget);
    expect(find.text('Kolam koi baru'), findsOneWidget);
    // No share-only re-badges.
    expect(find.text('Konten'), findsNothing);
    expect(find.text('LIVE'), findsNothing);
    // Same authority as feed path.
    expect(find.byType(ChatResourceProjectionCard), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('feed share uses the same PostSourcePreviewCard authority', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson(_contentLiveJson());
    await _pump(
      tester,
      PostResourceProjectionCard(resourceProjection: projection),
      width: 390,
    );

    expect(find.byType(PostSourcePreviewCard), findsOneWidget);
    expect(find.text('@pemilik_konten'), findsOneWidget);
    expect(find.text('Kolam koi baru'), findsOneWidget);
    expect(find.text('Konten'), findsNothing);
    expect(find.text('LIVE'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('chat and feed render the same author, caption, and media keys', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson(_contentLiveJson());

    await _pump(
      tester,
      ChatResourceProjectionCard(resourceProjection: projection),
    );
    expect(find.byKey(PostSourcePreviewCard.authorKey), findsOneWidget);
    expect(find.byKey(PostSourcePreviewCard.captionKey), findsOneWidget);
    expect(find.byKey(PostSourcePreviewCard.mediaKey), findsOneWidget);
    expect(find.byType(PostSourcePreviewCard), findsOneWidget);

    await _pump(
      tester,
      PostResourceProjectionCard(resourceProjection: projection),
    );
    expect(find.byKey(PostSourcePreviewCard.authorKey), findsOneWidget);
    expect(find.byKey(PostSourcePreviewCard.captionKey), findsOneWidget);
    expect(find.byKey(PostSourcePreviewCard.mediaKey), findsOneWidget);
    expect(find.byType(PostSourcePreviewCard), findsOneWidget);
  });

  testWidgets('media 4:5 and no media section when source has none', (
    tester,
  ) async {
    final withMedia = ResourceProjection.fromJson(_contentLiveJson());
    await _pump(
      tester,
      PostResourceProjectionCard(resourceProjection: withMedia),
    );
    final mediaBox = tester.getSize(find.byKey(PostSourcePreviewCard.mediaKey));
    expect(
      mediaBox.height,
      moreOrLessEquals(mediaBox.width * 5 / 4, epsilon: 1.0),
    );

    final noMedia = ResourceProjection.fromJson(
      _contentLiveJson(withMedia: false),
    );
    await _pump(
      tester,
      PostResourceProjectionCard(resourceProjection: noMedia),
    );
    expect(find.byKey(PostSourcePreviewCard.mediaKey), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('nested product link stays as informational badge only', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson(
      _contentLiveJson(withNested: true),
    );
    await _pump(
      tester,
      ChatResourceProjectionCard(resourceProjection: projection),
    );

    expect(find.text('For Sale'), findsOneWidget);
    // Nested badge only — no envelope LIVE re-badge.
    expect(find.text('LIVE'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('navigates to content detail on card tap', (tester) async {
    final projection = ResourceProjection.fromJson(_contentLiveJson());
    var tapped = 0;
    await _pump(
      tester,
      PostResourceProjectionCard(
        resourceProjection: projection,
        onTap: () => tapped++,
      ),
    );

    await tester.tap(find.byKey(PostSourcePreviewCard.cardKey));
    await tester.pump();
    expect(tapped, 1);
  });

  testWidgets('chat card fills available bubble content width (text + media)', (
    tester,
  ) async {
    // Mirror MessageBubble: maxWidth = 0.75×viewport, horizontal padding 16.
    const viewport = 360.0;
    final bubbleMax = viewport * 0.75;
    final bubbleContent = bubbleMax - 32;
    tester.view.physicalSize = Size(viewport, 800);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.reset);

    final projection = ResourceProjection.fromJson(_contentLiveJson());
    await tester.pumpWidget(
      MaterialApp(
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        home: Scaffold(
          body: Align(
            alignment: Alignment.topLeft,
            child: ConstrainedBox(
              constraints: BoxConstraints(maxWidth: bubbleMax),
              child: Container(
                padding: const EdgeInsets.symmetric(horizontal: 16),
                child: ChatResourceProjectionCard(
                  resourceProjection: projection,
                ),
              ),
            ),
          ),
        ),
      ),
    );
    await tester.pump();

    final card = tester.getSize(find.byKey(PostSourcePreviewCard.cardKey));
    final media = tester.getSize(find.byKey(PostSourcePreviewCard.mediaKey));

    // Card fills the bubble content column (not intrinsic media/content width).
    expect(
      card.width,
      moreOrLessEquals(bubbleContent, epsilon: 1.0),
      reason: 'card must fill bubble content width, not shrink to media',
    );
    // Media spans the full card (minus compact padding 8 each side = 16).
    expect(
      media.width,
      moreOrLessEquals(card.width - 16, epsilon: 1.0),
      reason: 'media follows full card width',
    );
    // True 4:5: height = width × 5/4.
    expect(media.height, moreOrLessEquals(media.width * 5 / 4, epsilon: 1.0));
    // No horizontal overflow.
    expect(tester.takeException(), isNull);
  });

  testWidgets('video media stays inside card and does not overflow bubble', (
    tester,
  ) async {
    const viewport = 360.0;
    final bubbleMax = viewport * 0.75;
    final bubbleContent = bubbleMax - 32;
    tester.view.physicalSize = Size(viewport, 800);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.reset);

    // VisibilityDetector zero interval (repo convention for video in tests).
    // ignore: depend_on_referenced_packages
    // VideoPlayer is stubbed by missing plugin → error mat, still sized.

    final json = _contentLiveJson();
    final postPayload = Map<String, dynamic>.from(json['post'] as Map);
    postPayload['media'] = [
      {'url': 'https://cdn.example.test/clip.mp4', 'kind': 'video'},
    ];
    json['post'] = postPayload;

    await tester.pumpWidget(
      MaterialApp(
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        home: Scaffold(
          body: Align(
            alignment: Alignment.topLeft,
            child: ConstrainedBox(
              constraints: BoxConstraints(maxWidth: bubbleMax),
              child: Container(
                padding: const EdgeInsets.symmetric(horizontal: 16),
                child: ChatResourceProjectionCard(
                  resourceProjection: ResourceProjection.fromJson(json),
                ),
              ),
            ),
          ),
        ),
      ),
    );
    await tester.pump();

    final card = tester.getSize(find.byKey(PostSourcePreviewCard.cardKey));
    final media = tester.getSize(find.byKey(PostSourcePreviewCard.mediaKey));

    expect(card.width, moreOrLessEquals(bubbleContent, epsilon: 1.0));
    expect(media.width, moreOrLessEquals(card.width - 16, epsilon: 1.0));
    expect(media.height, moreOrLessEquals(media.width * 5 / 4, epsilon: 1.0));
    // Video must not paint outside the card/bubble.
    final mediaRect = tester.getRect(
      find.byKey(PostSourcePreviewCard.mediaKey),
    );
    final cardRect = tester.getRect(find.byKey(PostSourcePreviewCard.cardKey));
    expect(mediaRect.left, greaterThanOrEqualTo(cardRect.left - 0.5));
    expect(mediaRect.right, lessThanOrEqualTo(cardRect.right + 0.5));
    expect(tester.takeException(), isNull);
  });
}
