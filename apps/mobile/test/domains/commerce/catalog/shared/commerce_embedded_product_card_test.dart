// CANONICAL EMBEDDED PRODUCT CARD — Owner layout contract (2026-10-17 rev).
//
// PRIMARY:  [ media 4:5 | title + price + secondary + status (ONE row) ]
// NOTHING below media except header above the row.
// Auction price matches AuctionCard: bare `Rp X` / `Belum ada penawaran`.

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/chat_resource_projection_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_embedded_product_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_resource_projection_card.dart';
import 'package:hishumi/domains/social/rating/presentation/providers/rating_provider.dart'
    show getUserRatingSummaryProvider;
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/widgets/app_image.dart';

Map<String, dynamic> _forSaleLive({
  String title = 'Kohaku Premium',
  String? thumbnail = 'https://cdn.example.test/koi.jpg',
  String mediaUrl = 'https://cdn.example.test/koi.jpg',
  String mediaKind = 'image',
  bool negotiationEnabled = true,
  String visibility = 'public',
}) {
  return {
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
        if (mediaUrl.isNotEmpty)
          {'url': mediaUrl, 'kind': mediaKind, 'width': 800, 'height': 1000},
      ],
      if (thumbnail != null) 'thumbnail_url': thumbnail,
      'price': {
        'amount': 1250000,
        'currency': 'IDR',
        'formatted': 'Rp 1.250.000',
      },
      'status': 'active',
      'visibility': visibility,
      'quantity_available': 1,
      'negotiation_enabled': negotiationEnabled,
      'seller': {
        'user': {'id': 'seller-1', 'username': 'yayan', 'lifecycle': 'active'},
        'farm_name': 'Farm Koi',
        'lifecycle': 'active',
      },
    },
  };
}

Map<String, dynamic> _auctionLive({
  String title = 'Lelang Kohaku',
  String mediaUrl = 'https://cdn.example.test/auction.jpg',
  String mediaKind = 'image',
  String? thumbnail = 'https://cdn.example.test/auction.jpg',
  int? currentBid = 1500000,
  int? buyNowPrice,
}) {
  return {
    'state': 'LIVE',
    'resource_type': 'auction',
    'resource_id': 'auction-1',
    'viewer_capabilities': {
      'can_view': true,
      'can_interact': false,
      'blocked_by_tombstone': false,
    },
    'auction': {
      'title': title,
      'media': [
        if (mediaUrl.isNotEmpty)
          {'url': mediaUrl, 'kind': mediaKind, 'width': 800, 'height': 1000},
      ],
      if (thumbnail != null) 'thumbnail_url': thumbnail,
      if (currentBid != null) 'current_bid': currentBid,
      if (buyNowPrice != null) 'buy_now_price': buyNowPrice,
      'end_at': '2027-01-01T00:00:00Z',
      'lifecycle': 'active',
      'has_winner': false,
      'seller': {
        'user': {'id': 'seller-1', 'username': 'yayan', 'lifecycle': 'active'},
        'farm_name': 'Farm Koi',
        'lifecycle': 'active',
      },
    },
  };
}

Map<String, dynamic> _forSaleTombstone() => {
  'state': 'TOMBSTONE',
  'resource_type': 'for_sale',
  'resource_id': 'sale-1',
  'viewer_capabilities': {
    'can_view': false,
    'can_interact': false,
    'blocked_by_tombstone': true,
  },
};

Future<void> _pump(
  WidgetTester tester,
  Widget card, {
  double width = 360,
  double textScale = 1.0,
  double? bubbleMaxWidth,
}) async {
  tester.view.physicalSize = Size(width, 800);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);

  final maxW = bubbleMaxWidth ?? (width * 0.75 - 32);
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        // NOTE 4E-4: the legacy profileStreamProvider seal was removed — no
        // production widget under test reads it (canonical reads use
        // profileViewDataProvider). Hermeticity comes from the fakes below.
        getUserRatingSummaryProvider.overrideWith(
          (ref, String userId) async => Result.error('not used'),
        ),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: MediaQuery(
          data: MediaQueryData(
            size: Size(width, 800),
            textScaler: TextScaler.linear(textScale),
          ),
          child: Scaffold(
            body: Align(
              alignment: Alignment.topLeft,
              child: ConstrainedBox(
                constraints: BoxConstraints(maxWidth: maxW),
                child: card,
              ),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

Rect _rect(WidgetTester tester, Finder finder) => tester.getRect(finder);

void main() {
  testWidgets('private For Sale shows lock and Private badge', (tester) async {
    final projection = ResourceProjection.fromJson(
      _forSaleLive(visibility: 'private'),
    );
    await _pump(
      tester,
      CommerceEmbeddedProductCard(resourceProjection: projection),
    );
    expect(find.text('Privat'), findsOneWidget);
    expect(find.byIcon(Icons.lock_outline), findsOneWidget);
  });

  testWidgets('public For Sale does not show a visibility badge', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson(
      _forSaleLive(visibility: 'public'),
    );
    await _pump(
      tester,
      CommerceEmbeddedProductCard(resourceProjection: projection),
    );
    expect(find.text('Public'), findsNothing);
    expect(find.text('Private'), findsNothing);
  });

  testWidgets(
    'PRIMARY: info right of media; status ONE row; no secondary below',
    (tester) async {
      final projection = ResourceProjection.fromJson(_forSaleLive());
      await _pump(
        tester,
        CommerceEmbeddedProductCard(resourceProjection: projection),
        width: 400,
      );

      final media = _rect(
        tester,
        find.byKey(CommerceEmbeddedProductCard.mediaKey),
      );
      final title = _rect(
        tester,
        find.byKey(CommerceEmbeddedProductCard.titleKey),
      );
      final price = _rect(
        tester,
        find.byKey(CommerceEmbeddedProductCard.valueKey),
      );
      final status = _rect(
        tester,
        find.byKey(CommerceEmbeddedProductCard.statusRowKey),
      );
      final card = _rect(
        tester,
        find.byKey(CommerceEmbeddedProductCard.cardKey),
      );

      // Media left of all product info.
      expect(media.left, lessThan(title.left));
      expect(media.left, lessThan(price.left));
      expect(media.left, lessThan(status.left));

      // 4:5 media.
      expect(media.height, moreOrLessEquals(media.width * 5 / 4, epsilon: 0.5));
      expect(find.byType(AppImage), findsOneWidget);

      // Info group is vertically centered against media (not top-stuck).
      final info = _rect(
        tester,
        find.byKey(CommerceEmbeddedProductCard.infoColumnKey),
      );
      expect(
        (info.center.dy - media.center.dy).abs(),
        lessThan(24.0),
        reason: 'info column midline should match media midline',
      );
      // Midline of info is at or below media top (never hung above the media).
      expect(info.center.dy, greaterThanOrEqualTo(media.top - 0.5));

      // Status is BELOW title/price but still INSIDE the right column
      // (status.right ≈ info column right, not full card under media).
      expect(status.top, greaterThanOrEqualTo(price.bottom - 0.5));
      expect(status.right, lessThanOrEqualTo(card.right + 0.5));
      // Status does not start left of media (not a full-width under-card row).
      expect(status.left, greaterThanOrEqualTo(title.left - 0.5));

      // Single status row contains Nego + lifecycle together.
      expect(find.text('Nego'), findsOneWidget);
      expect(find.text('Tersedia'), findsOneWidget);
      expect(
        tester
            .getSize(find.byKey(CommerceEmbeddedProductCard.statusRowKey))
            .height,
        lessThan(36),
        reason: 'status must stay one compact row',
      );

      expect(find.text('Kohaku Premium'), findsOneWidget);
      expect(find.text('Rp 1.250.000'), findsOneWidget);
      expect(find.text('LIVE'), findsNothing);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('Auction: bare Rp amount (no Bid saat ini), status one row', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson(_auctionLive());
    await _pump(
      tester,
      CommerceEmbeddedProductCard(resourceProjection: projection),
    );

    expect(find.text('Lelang'), findsOneWidget);
    expect(find.text('Lelang Kohaku'), findsOneWidget);
    // AuctionCard reference shape: bare amount, never "Bid saat ini:".
    expect(find.text('Rp 1.500.000'), findsOneWidget);
    expect(find.textContaining('Bid saat ini'), findsNothing);
    expect(find.byKey(CommerceEmbeddedProductCard.buyNowKey), findsNothing);
    expect(find.text('Aktif'), findsOneWidget);

    final status = find.byKey(CommerceEmbeddedProductCard.statusRowKey);
    expect(status, findsOneWidget);
    expect(tester.getSize(status).height, lessThan(36));
    expect(tester.takeException(), isNull);
  });

  testWidgets('Auction no bid: Belum ada penawaran; buy-now separate line', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson(
      _auctionLive(currentBid: null, buyNowPrice: 2000000),
    );
    await _pump(
      tester,
      CommerceEmbeddedProductCard(resourceProjection: projection),
    );

    expect(find.text('Belum ada penawaran'), findsOneWidget);
    expect(find.text('Beli langsung Rp 2.000.000'), findsOneWidget);
    expect(find.text('Rp 2.000.000'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('For Sale video poster is used instead of video URL', (
    tester,
  ) async {
    const poster = 'https://cdn.example.test/videos/sale_poster.jpg';
    final projection = ResourceProjection.fromJson(
      _forSaleLive(
        thumbnail: poster,
        mediaUrl: 'https://cdn.example.test/videos/sale.mp4',
        mediaKind: 'video',
      ),
    );
    await _pump(
      tester,
      CommerceEmbeddedProductCard(resourceProjection: projection),
    );

    final image = tester.widget<AppImage>(find.byType(AppImage));
    expect(image.imageUrl, poster);
    expect(image.fit, BoxFit.cover);
    final media = _rect(
      tester,
      find.byKey(CommerceEmbeddedProductCard.mediaKey),
    );
    expect(media.height, moreOrLessEquals(media.width * 5 / 4, epsilon: 0.5));
    expect(image.imageUrl, isNot(endsWith('.mp4')));
  });

  testWidgets('Auction video poster is used instead of video URL', (
    tester,
  ) async {
    const poster = 'https://cdn.example.test/videos/auction_poster.jpg';
    final projection = ResourceProjection.fromJson(
      _auctionLive(
        thumbnail: poster,
        mediaUrl: 'https://cdn.example.test/videos/auction.mp4',
        mediaKind: 'video',
      ),
    );
    await _pump(
      tester,
      CommerceEmbeddedProductCard(resourceProjection: projection),
    );

    final image = tester.widget<AppImage>(find.byType(AppImage));
    expect(image.imageUrl, poster);
    expect(image.fit, BoxFit.cover);
    expect(image.imageUrl, isNot(endsWith('.mp4')));
  });

  testWidgets('product without media keeps product placeholder', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson(
      _forSaleLive(thumbnail: null, mediaUrl: ''),
    );
    await _pump(
      tester,
      CommerceEmbeddedProductCard(resourceProjection: projection),
    );

    expect(find.byType(AppImage), findsNothing);
    expect(find.byIcon(Icons.storefront_outlined), findsOneWidget);
  });

  testWidgets('TOMBSTONE: unavailable value, no tap, no overflow', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson(_forSaleTombstone());
    await _pump(
      tester,
      CommerceEmbeddedProductCard(resourceProjection: projection),
    );

    expect(find.byKey(CommerceEmbeddedProductCard.mediaKey), findsOneWidget);
    expect(find.text('Tidak dapat ditampilkan'), findsOneWidget);

    final ink = tester.widget<InkWell>(
      find.byKey(CommerceEmbeddedProductCard.cardKey),
    );
    expect(ink.onTap, isNull);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'narrow bubble 180: no overflow; status stays one row; info visible',
    (tester) async {
      final projection = ResourceProjection.fromJson(
        _forSaleLive(
          title: 'Kohaku Showa Super Premium Collection Limited Edition 2026',
          negotiationEnabled: true,
        ),
      );
      await _pump(
        tester,
        CommerceEmbeddedProductCard(resourceProjection: projection),
        width: 320,
        bubbleMaxWidth: 180,
      );

      expect(tester.takeException(), isNull);
      expect(find.byKey(CommerceEmbeddedProductCard.titleKey), findsOneWidget);
      expect(find.text('Rp 1.250.000'), findsOneWidget);
      expect(find.text('Nego'), findsOneWidget);
      expect(find.text('Tersedia'), findsOneWidget);

      final status = tester.getSize(
        find.byKey(CommerceEmbeddedProductCard.statusRowKey),
      );
      expect(status.height, lessThan(40), reason: 'status stays one row');

      final card = _rect(
        tester,
        find.byKey(CommerceEmbeddedProductCard.cardKey),
      );
      final title = _rect(
        tester,
        find.byKey(CommerceEmbeddedProductCard.titleKey),
      );
      expect(title.right, lessThanOrEqualTo(card.right + 0.5));
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('wide price digits + long title at 200: no overflow', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson(
      _auctionLive(
        title: 'Lelang Kohaku Showa Premium',
        currentBid: 9999999999,
      ),
    );
    await _pump(
      tester,
      CommerceEmbeddedProductCard(resourceProjection: projection),
      width: 320,
      bubbleMaxWidth: 200,
    );

    expect(tester.takeException(), isNull);
    expect(find.byKey(CommerceEmbeddedProductCard.valueKey), findsOneWidget);
    expect(find.text('Aktif'), findsOneWidget);
  });

  testWidgets('text scale 1.5 at 200 bubble: no overflow exception', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson(_forSaleLive());
    await _pump(
      tester,
      CommerceEmbeddedProductCard(resourceProjection: projection),
      width: 360,
      textScale: 1.5,
      bubbleMaxWidth: 200,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('chat projection FS uses embedded card, compact', (tester) async {
    final projection = ResourceProjection.fromJson(_forSaleLive());
    await _pump(
      tester,
      ChatResourceProjectionCard(resourceProjection: projection),
    );

    expect(find.byType(CommerceEmbeddedProductCard), findsOneWidget);
    expect(find.byType(CommerceMarketplaceCardShell), findsNothing);
    final card = tester.widget<CommerceEmbeddedProductCard>(
      find.byType(CommerceEmbeddedProductCard),
    );
    expect(card.compact, isTrue);
    expect(find.text('Rp 1.250.000'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('comment/content projection FS compact uses embedded card', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson(_forSaleLive());
    await _pump(
      tester,
      PostResourceProjectionCard(resourceProjection: projection, compact: true),
    );

    expect(find.byType(CommerceEmbeddedProductCard), findsOneWidget);
    expect(find.byType(CommerceMarketplaceCardShell), findsNothing);
    expect(find.text('Rp 1.250.000'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('content projection profile stays on marketplace shell', (
    tester,
  ) async {
    final projection = ResourceProjection.fromJson({
      'state': 'LIVE',
      'resource_type': 'profile',
      'resource_id': 'user-1',
      'viewer_capabilities': {
        'can_view': true,
        'can_interact': false,
        'blocked_by_tombstone': false,
      },
      'profile': {
        'username': 'alice',
        'avatar_url': null,
        'lifecycle': 'active',
        'store_name': 'Toko Alice',
        'is_seller': true,
      },
    });
    await _pump(
      tester,
      PostResourceProjectionCard(resourceProjection: projection),
    );

    expect(find.byType(CommerceEmbeddedProductCard), findsNothing);
    expect(find.text('@alice'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('discovery marketplace shell remains vertical authority', (
    tester,
  ) async {
    await _pump(
      tester,
      const SizedBox(
        width: 160,
        child: CommerceMarketplaceCardShell(
          media: CommerceMarketplaceCardMedia(
            imageUrl: null,
            fallback: SizedBox.shrink(),
          ),
          title: 'Discovery',
          value: CommerceMarketplaceCardValue(value: 'Rp 1'),
        ),
      ),
    );
    expect(find.byType(CommerceEmbeddedProductCard), findsNothing);
    expect(find.byType(CommerceMarketplaceCardShell), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
