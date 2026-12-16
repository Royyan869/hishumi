/// SHARE FEED SOURCE-CARD CONTRACT
///
/// Pins the per-source-type media contract of
/// [PostResourceProjectionCard] — the source-object card rendered on feed
/// entries created through Share:
///
/// - Post media is OPTIONAL: valid media renders the source photo; a
///   Post projection with NO media renders NO image section at all (never
///   a placeholder). A non-empty url that fails to load renders a DISTINCT
///   failed-state tile — never confused with "no media".
/// - For Sale / Auction media is MANDATORY per business contract and always
///   read from the canonical projection (`primaryImageUrl`: thumbnail, then
///   first media — never invented, never duplicated into the feed entry).
/// - Profile never uses the product frame: a LIVE profile renders the
///   dedicated profile design (canonical [ProfileAvatar] + identity from the
///   projection only); no avatar falls back to the design-system person icon,
///   never a product placeholder.
/// - TOMBSTONE keeps the generic unavailable treatment (type icon, title
///   `"<Type> tidak tersedia"`, TOMBSTONE badge, tap disabled).
///
/// PROOF BOUNDARY: projections below are hand-built wire maps mirroring the
/// backend envelope — these tests prove RENDERING, not backend integration.
/// Navigation taps run against a real [GoRouter].
library;

import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_resource_projection_card.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/profile_avatar.dart';

// ============================================================================
// Wire fixtures (mirror the backend envelope shapes)
// ============================================================================

Map<String, dynamic> _envelope({
  required String state,
  required String resourceType,
  required String resourceId,
  required String payloadKey,
  Map<String, dynamic>? payload,
  bool canInteract = true,
}) {
  final live = state == 'LIVE';
  final envelope = <String, dynamic>{
    'state': state,
    'resource_type': resourceType,
    'resource_id': resourceId,
    'viewer_capabilities': <String, dynamic>{
      'can_view': live,
      'can_interact': canInteract && live,
      'blocked_by_tombstone': !live,
    },
  };
  if (payload != null) envelope[payloadKey] = payload;
  return envelope;
}

Map<String, dynamic> _contentPayload({
  String? caption,
  List<Map<String, dynamic>> media = const [],
}) {
  final payload = <String, dynamic>{
    'media': media,
    'lifecycle': 'active',
    'created_at': '2026-09-01T10:00:00Z',
    'author': <String, dynamic>{'id': 'author-1', 'username': 'penulis'},
  };
  if (caption != null) payload['caption'] = caption;
  return payload;
}

Map<String, dynamic> _seller() => <String, dynamic>{
  'user': <String, dynamic>{'id': 'seller-1', 'username': 'juragan'},
};

Map<String, dynamic> _forSalePayload({String? thumbnailUrl}) {
  final payload = <String, dynamic>{
    'title': 'Showa 30cm',
    'media': <Map<String, dynamic>>[
      {'url': 'https://cdn.example.test/images/showa.jpg', 'kind': 'image'},
    ],
    'price': {'amount': 1500000, 'currency': 'IDR'},
    'status': 'active',
    'quantity_available': 2,
    'negotiation_enabled': false,
    'seller': _seller(),
  };
  if (thumbnailUrl != null) payload['thumbnail_url'] = thumbnailUrl;
  return payload;
}

Map<String, dynamic> _auctionPayload() {
  return <String, dynamic>{
    'title': 'Kohaku Lelang',
    'media': <Map<String, dynamic>>[
      {'url': 'https://cdn.example.test/images/kohaku.jpg', 'kind': 'image'},
    ],
    'thumbnail_url': 'https://cdn.example.test/images/kohaku-thumb.jpg',
    'lifecycle': 'active',
    'current_bid': 2000000,
    'end_at': '2026-10-01T10:00:00Z',
    'seller': _seller(),
  };
}

Map<String, dynamic> _profilePayload({String? avatarUrl}) {
  final payload = <String, dynamic>{
    'username': 'budiputra',
    'lifecycle': 'active',
  };
  if (avatarUrl != null) payload['avatar_url'] = avatarUrl;
  return payload;
}

// ============================================================================
// Harness
// ============================================================================

Widget _host(Widget child) {
  return MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(body: SingleChildScrollView(child: child)),
  );
}

GoRouter _routerWith(Widget card) {
  Widget routeBody(String label) => Scaffold(
    body: Center(child: Text(label, key: ValueKey(label))),
  );
  return GoRouter(
    initialLocation: '/',
    routes: [
      GoRoute(
        path: '/',
        builder: (_, _) => Scaffold(body: SingleChildScrollView(child: card)),
      ),
      GoRoute(
        path: '/post/:id',
        builder: (_, s) => routeBody('content ${s.pathParameters['id']}'),
      ),
      GoRoute(
        path: '/for-sale/:id',
        builder: (_, s) => routeBody('for-sale ${s.pathParameters['id']}'),
      ),
      GoRoute(
        path: '/auction/:id',
        builder: (_, s) => routeBody('auction ${s.pathParameters['id']}'),
      ),
      GoRoute(
        path: '/user/:id',
        builder: (_, s) => routeBody('user ${s.pathParameters['id']}'),
      ),
    ],
  );
}

ResourceProjection _projection(Map<String, dynamic> wire) =>
    ResourceProjection.fromJson(
      jsonDecode(jsonEncode(wire)) as Map<String, dynamic>,
    );

// ============================================================================
// Tests
// ============================================================================

void main() {
  group('content source card', () {
    testWidgets('content with valid media renders the source photo', (
      tester,
    ) async {
      const url = 'https://cdn.example.test/images/koi.jpg';
      final projection = _projection(
        _envelope(
          state: 'LIVE',
          resourceType: 'post',
          resourceId: 'content-1',
          payloadKey: 'post',
          canInteract: false,
          payload: _contentPayload(
            caption: 'Lihat koi ini',
            media: [
              {'url': url, 'kind': 'image'},
            ],
          ),
        ),
      );

      await tester.pumpWidget(
        _host(PostResourceProjectionCard(resourceProjection: projection)),
      );
      await tester.pump();

      final appImage = tester.widget<AppImage>(find.byType(AppImage));
      expect(appImage.imageUrl, url);
      expect(find.byIcon(Icons.article_outlined), findsNothing);
      expect(find.byIcon(Icons.broken_image_outlined), findsNothing);
      expect(find.text('Gagal memuat gambar'), findsNothing);
      expect(find.text('Lihat koi ini'), findsOneWidget);
    });

    testWidgets('content without media renders no image section at all', (
      tester,
    ) async {
      final projection = _projection(
        _envelope(
          state: 'LIVE',
          resourceType: 'post',
          resourceId: 'content-2',
          payloadKey: 'post',
          canInteract: false,
          payload: _contentPayload(caption: 'Cerita tanpa foto'),
        ),
      );

      await tester.pumpWidget(
        _host(PostResourceProjectionCard(resourceProjection: projection)),
      );
      await tester.pump();

      // No photo frame, no placeholder, no image widget of any kind —
      // text and identity stay per the projection contract.
      expect(find.byType(CommerceMarketplaceCardMedia), findsNothing);
      expect(find.byType(AppImage), findsNothing);
      expect(find.byIcon(Icons.article_outlined), findsNothing);
      expect(find.byIcon(Icons.broken_image_outlined), findsNothing);
      expect(find.text('Cerita tanpa foto'), findsOneWidget);
      expect(find.text('@penulis'), findsOneWidget);
    });

    testWidgets('content photo that fails to load shows the failed state', (
      tester,
    ) async {
      // WIRING PROOF (no network in widget tests: fetching is owned by the
      // cache package — same boundary the marketplace primitives test uses):
      // the card hands AppImage a DEDICATED failed-state widget, not the
      // type-icon fallback used for genuinely-missing media.
      const url = 'https://cdn.example.test/images/gone.jpg';
      final projection = _projection(
        _envelope(
          state: 'LIVE',
          resourceType: 'post',
          resourceId: 'content-3',
          payloadKey: 'post',
          canInteract: false,
          payload: _contentPayload(
            caption: 'Foto hilang',
            media: [
              {'url': url, 'kind': 'image'},
            ],
          ),
        ),
      );

      await tester.pumpWidget(
        _host(PostResourceProjectionCard(resourceProjection: projection)),
      );
      await tester.pump();

      final appImage = tester.widget<AppImage>(find.byType(AppImage));
      expect(appImage.imageUrl, url);
      final errorWidget = appImage.errorWidget;
      expect(errorWidget, isNotNull);

      // The handed-over widget renders the distinct failed visual (never
      // the placeholder icon): mount it and read the pixels it owns.
      await tester.pumpWidget(_host(errorWidget!));
      await tester.pump();
      expect(find.byIcon(Icons.broken_image_outlined), findsOneWidget);
      expect(find.text('Gagal memuat gambar'), findsOneWidget);
      expect(find.byIcon(Icons.article_outlined), findsNothing);
    });
  });

  group('commerce source cards', () {
    testWidgets('for sale renders the canonical product photo', (tester) async {
      const thumb = 'https://cdn.example.test/images/showa-thumb.jpg';
      final projection = _projection(
        _envelope(
          state: 'LIVE',
          resourceType: 'for_sale',
          resourceId: 'sale-1',
          payloadKey: 'for_sale',
          payload: _forSalePayload(thumbnailUrl: thumb),
        ),
      );

      await tester.pumpWidget(
        _host(PostResourceProjectionCard(resourceProjection: projection)),
      );
      await tester.pump();

      final appImage = tester.widget<AppImage>(find.byType(AppImage));
      expect(appImage.imageUrl, thumb);
      expect(find.byIcon(Icons.storefront_outlined), findsNothing);
      expect(find.byIcon(Icons.broken_image_outlined), findsNothing);
      expect(find.text('Showa 30cm'), findsOneWidget);
      expect(find.text('Rp 1.500.000'), findsOneWidget);
    });

    testWidgets('auction renders the canonical auction photo', (tester) async {
      const thumb = 'https://cdn.example.test/images/kohaku-thumb.jpg';
      final projection = _projection(
        _envelope(
          state: 'LIVE',
          resourceType: 'auction',
          resourceId: 'auction-1',
          payloadKey: 'auction',
          payload: _auctionPayload(),
        ),
      );

      await tester.pumpWidget(
        _host(PostResourceProjectionCard(resourceProjection: projection)),
      );
      await tester.pump();

      final appImage = tester.widget<AppImage>(find.byType(AppImage));
      expect(appImage.imageUrl, thumb);
      expect(find.byIcon(Icons.gavel_rounded), findsNothing);
      expect(find.byIcon(Icons.broken_image_outlined), findsNothing);
      expect(find.text('Kohaku Lelang'), findsOneWidget);
      // Bare current-bid amount (AuctionCard reference shape).
      expect(find.text('Rp 2.000.000'), findsOneWidget);
      expect(find.textContaining('Bid saat ini'), findsNothing);
    });
  });

  group('profile source card', () {
    testWidgets(
      'profile renders avatar and profile layout, not the product frame',
      (tester) async {
        const avatar = 'https://cdn.example.test/avatars/budi.jpg';
        final projection = _projection(
          _envelope(
            state: 'LIVE',
            resourceType: 'profile',
            resourceId: 'profile-1',
            payloadKey: 'profile',
            canInteract: false,
            payload: _profilePayload(avatarUrl: avatar),
          ),
        );

        await tester.pumpWidget(
          _host(PostResourceProjectionCard(resourceProjection: projection)),
        );
        await tester.pump();

        final avatarWidget = tester.widget<ProfileAvatar>(
          find.byType(ProfileAvatar),
        );
        expect(avatarWidget.imageUrl, avatar);
        expect(avatarWidget.userId, 'profile-1');
        // No product frame: no commerce media section, no product placeholders.
        expect(find.byType(CommerceMarketplaceCardMedia), findsNothing);
        expect(find.byIcon(Icons.storefront_outlined), findsNothing);
        expect(find.byIcon(Icons.gavel_rounded), findsNothing);
        expect(find.byIcon(Icons.article_outlined), findsNothing);
        expect(find.text('@budiputra'), findsOneWidget);
      },
    );

    testWidgets(
      'profile without avatar uses the design-system avatar fallback',
      (tester) async {
        final projection = _projection(
          _envelope(
            state: 'LIVE',
            resourceType: 'profile',
            resourceId: 'profile-2',
            payloadKey: 'profile',
            canInteract: false,
            payload: _profilePayload(),
          ),
        );

        await tester.pumpWidget(
          _host(PostResourceProjectionCard(resourceProjection: projection)),
        );
        await tester.pump();

        final avatarWidget = tester.widget<ProfileAvatar>(
          find.byType(ProfileAvatar),
        );
        expect(avatarWidget.imageUrl, isNull);
        // Canonical avatar fallback (person icon) — never a product placeholder.
        expect(find.byIcon(Icons.person), findsOneWidget);
        expect(find.byType(CommerceMarketplaceCardMedia), findsNothing);
        expect(find.byIcon(Icons.storefront_outlined), findsNothing);
        expect(find.byIcon(Icons.gavel_rounded), findsNothing);
        expect(find.byIcon(Icons.article_outlined), findsNothing);
        expect(find.text('@budiputra'), findsOneWidget);
      },
    );
  });

  group('unavailable source', () {
    testWidgets(
      'tombstone keeps the unavailable treatment and stays untappable',
      (tester) async {
        final projection = _projection(
          _envelope(
            state: 'TOMBSTONE',
            resourceType: 'for_sale',
            resourceId: 'sale-gone',
            payloadKey: 'for_sale',
          ),
        );
        final router = _routerWith(
          PostResourceProjectionCard(resourceProjection: projection),
        );
        await tester.pumpWidget(
          MaterialApp.router(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            routerConfig: router,
          ),
        );
        await tester.pump();

        expect(find.byIcon(Icons.storefront_outlined), findsOneWidget);
        expect(find.text('For Sale tidak tersedia'), findsOneWidget);
        expect(find.text('Tidak dapat ditampilkan'), findsOneWidget);

        await tester.ensureVisible(find.text('For Sale tidak tersedia'));
        await tester.tap(find.text('For Sale tidak tersedia'));
        await tester.pump();
        expect(router.state.uri.toString(), '/');
      },
    );
  });

  group('canonical navigation', () {
    testWidgets('content card taps through to the content detail', (
      tester,
    ) async {
      final router = _routerWith(
        PostResourceProjectionCard(
          resourceProjection: _projection(
            _envelope(
              state: 'LIVE',
              resourceType: 'post',
              resourceId: 'content-9',
              payloadKey: 'post',
              canInteract: false,
              payload: _contentPayload(caption: 'Buka detail'),
            ),
          ),
        ),
      );
      await tester.pumpWidget(
        MaterialApp.router(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          routerConfig: router,
        ),
      );
      await tester.pump();

      await tester.tap(find.text('Buka detail'));
      await tester.pump();
      expect(router.state.uri.toString(), '/post/content-9');
    });

    testWidgets('for sale card taps through to the product detail', (
      tester,
    ) async {
      final router = _routerWith(
        PostResourceProjectionCard(
          resourceProjection: _projection(
            _envelope(
              state: 'LIVE',
              resourceType: 'for_sale',
              resourceId: 'sale-9',
              payloadKey: 'for_sale',
              payload: _forSalePayload(thumbnailUrl: null),
            ),
          ),
        ),
      );
      await tester.pumpWidget(
        MaterialApp.router(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          routerConfig: router,
        ),
      );
      await tester.pump();

      await tester.ensureVisible(find.text('Showa 30cm'));
      await tester.tap(find.text('Showa 30cm'));
      await tester.pump();
      expect(router.state.uri.toString(), '/for-sale/sale-9');
    });

    testWidgets('auction card taps through to the auction detail', (
      tester,
    ) async {
      final router = _routerWith(
        PostResourceProjectionCard(
          resourceProjection: _projection(
            _envelope(
              state: 'LIVE',
              resourceType: 'auction',
              resourceId: 'auction-9',
              payloadKey: 'auction',
              payload: _auctionPayload(),
            ),
          ),
        ),
      );
      await tester.pumpWidget(
        MaterialApp.router(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          routerConfig: router,
        ),
      );
      await tester.pump();

      await tester.ensureVisible(find.text('Kohaku Lelang'));
      await tester.tap(find.text('Kohaku Lelang'));
      await tester.pump();
      expect(router.state.uri.toString(), '/auction/auction-9');
    });

    testWidgets('profile card taps through to the canonical profile detail', (
      tester,
    ) async {
      final router = _routerWith(
        PostResourceProjectionCard(
          resourceProjection: _projection(
            _envelope(
              state: 'LIVE',
              resourceType: 'profile',
              resourceId: 'profile-9',
              payloadKey: 'profile',
              canInteract: false,
              payload: _profilePayload(),
            ),
          ),
        ),
      );
      await tester.pumpWidget(
        MaterialApp.router(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          routerConfig: router,
        ),
      );
      await tester.pump();

      await tester.ensureVisible(find.text('@budiputra'));
      await tester.tap(find.text('@budiputra'));
      await tester.pump();
      expect(router.state.uri.toString(), '/user/profile-9');
    });
  });
}
