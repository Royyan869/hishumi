// VISUAL REGRESSION — Embedded Product Card Owner contract (2026-10-17).
//
// Golden geometry (canonical):
//   chat/comment/feed: [media 4:5 left | ALL product info right]
//     — title, price, secondary, and status stay in the right column
//     — info group vertically centered vs media when space allows
//     — status (Nego · Tersedia/Berlangsung) is ONE row
//   discovery: media ON TOP (vertical) — separate authority, never this card
//
// Run with: flutter test test/domains/commerce/catalog/shared/embedded_product_card_visual_validation_test.dart

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/chat_resource_projection_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_resource_projection_card.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

void setUpPathProviderMock() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const channel = MethodChannel('plugins.flutter.io/path_provider');
  TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
      .setMockMethodCallHandler(channel, (call) async {
        if (call.method == 'getTemporaryDirectory' ||
            call.method == 'getApplicationSupportDirectory' ||
            call.method == 'getApplicationDocumentsDirectory') {
          return '.';
        }
        return null;
      });
  addTearDown(() {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(channel, null);
  });
}

Map<String, dynamic> _forSaleProjection({
  String title = 'Kohaku Premium 45cm',
  bool nego = true,
}) => {
  'state': 'LIVE',
  'resource_type': 'for_sale',
  'resource_id': 'sale-1',
  'viewer_capabilities': {
    'can_view': true,
    'can_interact': false,
    'blocked_by_tombstone': false,
  },
  'for_sale': {
    'title': title,
    'media': [
      {
        'url': 'https://cdn.example.test/koi.jpg',
        'kind': 'image',
        'width': 800,
        'height': 1000,
      },
    ],
    'thumbnail_url': 'https://cdn.example.test/koi.jpg',
    'price': {
      'amount': 1250000,
      'currency': 'IDR',
      'formatted': 'Rp 1.250.000',
    },
    'status': 'active',
    'quantity_available': 1,
    'negotiation_enabled': nego,
    'seller': {
      'user': {'id': 's1', 'username': 'yayan', 'lifecycle': 'active'},
      'farm_name': 'Farm Koi',
      'lifecycle': 'active',
    },
  },
};

Map<String, dynamic> _auction() => {
  'state': 'LIVE',
  'resource_type': 'auction',
  'resource_id': 'auc-1',
  'viewer_capabilities': {
    'can_view': true,
    'can_interact': false,
    'blocked_by_tombstone': false,
  },
  'auction': {
    'title': 'Lelang Kohaku Showa',
    'media': [
      {
        'url': 'https://cdn.example.test/auction.jpg',
        'kind': 'image',
        'width': 800,
        'height': 1000,
      },
    ],
    'thumbnail_url': 'https://cdn.example.test/auction.jpg',
    'current_bid': 1500000,
    'end_at': '2027-01-01T00:00:00Z',
    'lifecycle': 'active',
    'has_winner': false,
    'seller': {
      'user': {'id': 's1', 'username': 'yayan', 'lifecycle': 'active'},
      'lifecycle': 'active',
    },
  },
};

Future<void> _pumpAt(
  WidgetTester tester,
  Widget child, {
  required double width,
  required double height,
}) async {
  tester.view.physicalSize = Size(width, height);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        backgroundColor: const Color(0xFFF5F5F5),
        body: Center(
          child: ConstrainedBox(
            constraints: BoxConstraints(maxWidth: width * 0.75 - 32),
            child: child,
          ),
        ),
      ),
    ),
  );
  // Network images never load in tests; let placeholder/error paint.
  await tester.pump(const Duration(milliseconds: 100));
}

void main() {
  setUp(setUpPathProviderMock);

  testWidgets('VIS chat FS narrow bubble 320', (tester) async {
    await _pumpAt(
      tester,
      ChatResourceProjectionCard(
        resourceProjection: ResourceProjection.fromJson(_forSaleProjection()),
      ),
      width: 320,
      height: 200,
    );
    await expectLater(
      find.byType(ChatResourceProjectionCard),
      matchesGoldenFile('goldens/embedded_chat_fs_320.png'),
    );
  });

  testWidgets('VIS chat FS normal 360', (tester) async {
    await _pumpAt(
      tester,
      ChatResourceProjectionCard(
        resourceProjection: ResourceProjection.fromJson(_forSaleProjection()),
      ),
      width: 360,
      height: 200,
    );
    await expectLater(
      find.byType(ChatResourceProjectionCard),
      matchesGoldenFile('goldens/embedded_chat_fs_360.png'),
    );
  });

  testWidgets('VIS chat auction LIVE 360', (tester) async {
    await _pumpAt(
      tester,
      ChatResourceProjectionCard(
        resourceProjection: ResourceProjection.fromJson(_auction()),
      ),
      width: 360,
      height: 200,
    );
    await expectLater(
      find.byType(ChatResourceProjectionCard),
      matchesGoldenFile('goldens/embedded_chat_auction_360.png'),
    );
  });

  testWidgets('VIS chat auction no bid + buy-now 360', (tester) async {
    final json = _auction();
    final auction = Map<String, dynamic>.from(json['auction'] as Map);
    auction.remove('current_bid');
    auction['buy_now_price'] = 2000000;
    json['auction'] = auction;
    await _pumpAt(
      tester,
      ChatResourceProjectionCard(
        resourceProjection: ResourceProjection.fromJson(json),
      ),
      width: 360,
      height: 220,
    );
    await expectLater(
      find.byType(ChatResourceProjectionCard),
      matchesGoldenFile('goldens/embedded_chat_auction_no_bid_360.png'),
    );
  });

  testWidgets('VIS comment FS compact 360', (tester) async {
    await _pumpAt(
      tester,
      PostResourceProjectionCard(
        resourceProjection: ResourceProjection.fromJson(_forSaleProjection()),
        compact: true,
      ),
      width: 360,
      height: 200,
    );
    await expectLater(
      find.byType(PostResourceProjectionCard),
      matchesGoldenFile('goldens/embedded_comment_fs_360.png'),
    );
  });

  testWidgets('VIS feed FS attachment 390 (secondary reference)', (
    tester,
  ) async {
    // Feed-like full width without chat bubble cap.
    tester.view.physicalSize = const Size(390, 280);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          backgroundColor: const Color(0xFFFFFFFF),
          body: ListView(
            children: [
              Container(
                height: 80,
                color: const Color(0xFFE8F5E9),
                alignment: Alignment.centerLeft,
                padding: const EdgeInsets.all(12),
                child: const Text('Author · post body stand-in'),
              ),
              PostResourceProjectionCard(
                resourceProjection: ResourceProjection.fromJson(
                  _forSaleProjection(),
                ),
              ),
            ],
          ),
        ),
      ),
    );
    await tester.pump(const Duration(milliseconds: 100));
    await expectLater(
      find.byType(PostResourceProjectionCard),
      matchesGoldenFile('goldens/embedded_feed_fs_390.png'),
    );
  });

  testWidgets('VIS discovery shell still vertical', (tester) async {
    await _pumpAt(
      tester,
      SizedBox(
        width: 160,
        child: CommerceMarketplaceCardShell(
          media: const CommerceMarketplaceCardMedia(
            imageUrl: null,
            fallback: Icon(Icons.image_outlined, size: 48),
          ),
          title: 'Discovery Card',
          value: const CommerceMarketplaceCardValue(value: 'Rp 99.000'),
        ),
      ),
      width: 360,
      height: 320,
    );
    await expectLater(
      find.byType(CommerceMarketplaceCardShell),
      matchesGoldenFile('goldens/embedded_discovery_vertical.png'),
    );
  });
}
