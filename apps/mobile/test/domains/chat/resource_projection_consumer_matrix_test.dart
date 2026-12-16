import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/chat_resource_projection_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_embedded_product_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/domains/social/rating/presentation/providers/rating_provider.dart'
    show getUserRatingSummaryProvider;
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/governance/seller_tier_badge.dart';
import 'package:hishumi/shared/widgets/profile_source_card.dart';

Map<String, dynamic> _profileLiveJson({
  String resourceId = 'user-resource-1',
  String username = 'alice',
  String? avatarUrl = 'https://cdn.example.test/alice.png',
  String? storeName = 'Toko Alice',
  bool canInteract = false,
  String lifecycle = 'active',
}) {
  final profile = <String, dynamic>{
    'username': username,
    'is_seller': true,
    'lifecycle': lifecycle,
  };
  if (avatarUrl != null) {
    profile['avatar_url'] = avatarUrl;
  }
  if (storeName != null) {
    profile['store_name'] = storeName;
  }

  return {
    'state': 'LIVE',
    'resource_type': 'profile',
    'resource_id': resourceId,
    'viewer_capabilities': {
      'can_view': true,
      'can_interact': canInteract,
      'can_manage': false,
      'can_offer_shipping_quote': false,
      'blocked_by_tombstone': false,
    },
    'profile': profile,
  };
}

Map<String, dynamic> _profileTombstoneJson({
  String resourceId = 'user-resource-1',
}) {
  return {
    'state': 'TOMBSTONE',
    'resource_type': 'profile',
    // Canonical wire: identity survives death (resource_id is always present).
    'resource_id': resourceId,
    'viewer_capabilities': {
      'can_view': false,
      'can_interact': false,
      'can_manage': false,
      'can_offer_shipping_quote': false,
      'blocked_by_tombstone': true,
    },
  };
}

Map<String, dynamic> _contentLiveJson({Map<String, dynamic>? nestedResource}) {
  final content = <String, dynamic>{
    'caption': 'Konten utama',
    'media': [
      {'url': 'https://cdn.example.test/content-1.jpg', 'kind': 'image'},
    ],
    'lifecycle': 'active',
    'created_at': '2026-08-08T10:11:12Z',
    'author': {
      'id': 'author-1',
      'username': 'author_user',
      'avatar_url': 'https://cdn.example.test/author.png',
      'lifecycle': 'active',
    },
  };
  if (nestedResource != null) {
    content['nested_resource'] = nestedResource;
  }

  return {
    'state': 'LIVE',
    'resource_type': 'post',
    'resource_id': 'content-resource-1',
    'viewer_capabilities': {
      'can_view': true,
      'can_interact': false,
      'can_manage': false,
      'can_offer_shipping_quote': false,
      'blocked_by_tombstone': false,
    },
    'post': content,
  };
}

Map<String, dynamic> _contentTombstoneJson() {
  return {
    'state': 'TOMBSTONE',
    'resource_type': 'post',
    'resource_id': 'content-resource-1',
    'viewer_capabilities': {
      'can_view': false,
      'can_interact': false,
      'can_manage': false,
      'can_offer_shipping_quote': false,
      'blocked_by_tombstone': true,
    },
  };
}

Map<String, dynamic> _forSaleLiveJson({
  String resourceId = 'fps-resource-1',
  bool negotiationEnabled = false,
  String status = 'active',
  int quantityAvailable = 4,
}) {
  return {
    'state': 'LIVE',
    'resource_type': 'for_sale',
    'resource_id': resourceId,
    'viewer_capabilities': {
      'can_view': true,
      'can_interact': false,
      'can_manage': false,
      'can_offer_shipping_quote': false,
      'blocked_by_tombstone': false,
    },
    'for_sale': {
      'title': 'Koi Premium',
      'media': [
        {'url': 'https://cdn.example.test/fps.jpg', 'kind': 'image'},
      ],
      'price': {'amount': 1250000, 'currency': 'IDR'},
      'status': status,
      'quantity_available': quantityAvailable,
      'negotiation_enabled': negotiationEnabled,
      'seller': {
        'user': {
          'id': 'seller-1',
          'username': 'seller_user',
          'avatar_url': 'https://cdn.example.test/seller.png',
          'lifecycle': 'active',
        },
        'farm_name': 'Tambak Alice',
        'avatar_url': 'https://cdn.example.test/seller.png',
        'lifecycle': 'active',
      },
    },
  };
}

Map<String, dynamic> _forSaleTombstoneJson({
  String resourceId = 'fps-resource-1',
}) {
  return {
    'state': 'TOMBSTONE',
    'resource_type': 'for_sale',
    'resource_id': resourceId,
    'viewer_capabilities': {
      'can_view': false,
      'can_interact': false,
      'can_manage': false,
      'can_offer_shipping_quote': false,
      'blocked_by_tombstone': true,
    },
  };
}

Map<String, dynamic> _auctionLiveJson({
  String resourceId = 'auction-resource-1',
  String endAt = '2026-08-10T12:34:56Z',
}) {
  return {
    'state': 'LIVE',
    'resource_type': 'auction',
    'resource_id': resourceId,
    'viewer_capabilities': {
      'can_view': true,
      'can_interact': false,
      'can_manage': false,
      'can_offer_shipping_quote': false,
      'blocked_by_tombstone': false,
    },
    'auction': {
      'title': 'Auction Premium',
      'media': [
        {'url': 'https://cdn.example.test/auction.jpg', 'kind': 'image'},
      ],
      'current_bid': 1450000,
      'buy_now_price': 1750000,
      'end_at': endAt,
      'lifecycle': 'active',
      'seller': {
        'user': {
          'id': 'seller-2',
          'username': 'auction_seller',
          'avatar_url': 'https://cdn.example.test/auction-seller.png',
          'lifecycle': 'active',
        },
        'farm_name': 'Auction Farm',
        'avatar_url': 'https://cdn.example.test/auction-seller.png',
        'lifecycle': 'active',
      },
    },
  };
}

Map<String, dynamic> _auctionTombstoneJson() {
  return {
    'state': 'TOMBSTONE',
    'resource_type': 'auction',
    'resource_id': 'auction-resource-1',
    'viewer_capabilities': {
      'can_view': false,
      'can_interact': false,
      'can_manage': false,
      'can_offer_shipping_quote': false,
      'blocked_by_tombstone': true,
    },
  };
}

ResourceProjection _parseProjection(Map<String, dynamic> json) {
  return ResourceProjection.fromJson(json);
}

Widget _projectionCard(ResourceProjection projection) {
  return MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(
      body: SingleChildScrollView(
        child: ChatResourceProjectionCard(resourceProjection: projection),
      ),
    ),
  );
}

void main() {
  group('strict union negative cases', () {
    test('LIVE missing resource_id is rejected', () {
      expect(
        () => _parseProjection({..._profileLiveJson(), 'resource_id': ''}),
        throwsFormatException,
      );
    });

    test('TOMBSTONE missing resource_id is rejected', () {
      final canonical = _profileTombstoneJson();
      final withoutId = Map<String, dynamic>.from(canonical)
        ..remove('resource_id');
      expect(() => _parseProjection(withoutId), throwsFormatException);
    });

    test('LIVE missing required payload is rejected', () {
      expect(
        () => _parseProjection({..._profileLiveJson(), 'profile': null}),
        throwsFormatException,
      );
    });

    test('Profile projection with Post payload is rejected', () {
      expect(
        () => _parseProjection({
          ..._profileLiveJson(),
          'post': {
            'caption': 'wrong payload',
            'media': [],
            'lifecycle': 'active',
            'created_at': '2026-08-08T10:11:12Z',
            'author': {'id': 'author-1', 'username': 'author_user'},
          },
        }),
        throwsFormatException,
      );
    });

    test('multiple LIVE payloads present is rejected', () {
      expect(
        () => _parseProjection({
          ..._profileLiveJson(),
          'post': _contentLiveJson()['content'],
        }),
        throwsFormatException,
      );
    });

    test('TOMBSTONE containing payload is rejected', () {
      expect(
        () => _parseProjection({
          ..._profileTombstoneJson(),
          'profile': _profileLiveJson()['profile'],
        }),
        throwsFormatException,
      );
    });

    test(
      'payload-level can_interact is dead — envelope carries capabilities',
      () {
        // A legacy content-era for_sale payload (payload can_interact, scalar
        // price, image_url) must not parse: the envelope shape is the authority.
        expect(
          () => _parseProjection({
            'state': 'LIVE',
            'resource_type': 'for_sale',
            'resource_id': 'fps-legacy-1',
            'for_sale': {
              'title': 'Koi',
              'media': const [],
              'price': 500000,
              'status': 'active',
              'quantity_available': 1,
              'can_interact': true,
              'seller': {
                'user': {'id': 'seller-1', 'username': 'seller'},
              },
            },
          }),
          throwsFormatException,
        );
      },
    );

    test('unknown projection state is rejected', () {
      expect(
        () =>
            _parseProjection({..._profileLiveJson(), 'state': 'UNKNOWN_STATE'}),
        throwsFormatException,
      );
    });

    test('unknown resource type is rejected', () {
      expect(
        () =>
            _parseProjection({..._profileLiveJson(), 'resource_type': 'order'}),
        throwsFormatException,
      );
    });
  });

  group('round trip', () {
    test('profile LIVE round trips canonically', () {
      final json = _profileLiveJson();
      final projection = _parseProjection(json);

      expect(projection.toJson(), json);
      expect(projection.resourceType, ResourceProjectionType.profile);
      expect(projection.state, ResourceProjectionState.live);
    });

    test('profile TOMBSTONE round trips canonically and keeps identity', () {
      final json = _profileTombstoneJson();
      final projection = _parseProjection(json);

      expect(projection.toJson(), json);
      expect(projection.isTombstone, isTrue);
      expect(projection.resourceId, 'user-resource-1');
    });

    test('content LIVE round trips canonically', () {
      final json = _contentLiveJson(
        nestedResource: {
          'resource_type': 'profile',
          'resource_id': 'profile-nested-1',
        },
      );
      final projection = _parseProjection(json);

      expect(projection.toJson(), json);
      expect(projection.resourceType, ResourceProjectionType.post);
      expect(projection.state, ResourceProjectionState.live);
    });

    test('For Sale LIVE round trips canonically', () {
      final json = _forSaleLiveJson(negotiationEnabled: true);
      final projection = _parseProjection(json);

      expect(projection.toJson(), json);
      expect(projection.resourceType, ResourceProjectionType.forSale);
      expect(projection.state, ResourceProjectionState.live);
    });

    test('auction LIVE round trips canonically', () {
      final json = _auctionLiveJson();
      final projection = _parseProjection(json);

      expect(projection.toJson(), json);
      expect(projection.resourceType, ResourceProjectionType.auction);
      expect(projection.state, ResourceProjectionState.live);
    });
  });

  group('profile/post/for-sale/auction render authority', () {
    testWidgets(
      'Profile LIVE renders the canonical profile-source card and can navigate',
      (tester) async {
        final projection = _parseProjection(_profileLiveJson());
        final router = GoRouter(
          initialLocation: '/',
          routes: [
            GoRoute(
              path: '/',
              builder: (context, state) => Scaffold(
                body: SingleChildScrollView(
                  child: ChatResourceProjectionCard(
                    resourceProjection: projection,
                  ),
                ),
              ),
            ),
            GoRoute(
              path: '/user/user-resource-1',
              builder: (context, state) =>
                  const Scaffold(body: Text('profile destination')),
            ),
          ],
        );

        await tester.pumpWidget(
          ProviderScope(
            overrides: [
              // NOTE 4E-4: legacy profileStreamProvider seal removed — unread
              // in production (canonical reads use profileViewDataProvider).
              getUserRatingSummaryProvider.overrideWith(
                (ref, String userId) async =>
                    Result.error('no rating in matrix'),
              ),
            ],
            child: MaterialApp.router(
              localizationsDelegates: AppLocalizations.localizationsDelegates,
              supportedLocales: AppLocalizations.supportedLocales,
              locale: const Locale('id'),
              routerConfig: router,
            ),
          ),
        );
        await tester.pump(const Duration(milliseconds: 400));

        // Owner design: store name primary, @handle secondary, tier trailing —
        // and NO envelope badges/metadata on the profile card.
        expect(find.text('Toko Alice'), findsOneWidget);
        expect(find.text('@alice'), findsOneWidget);
        expect(find.byType(SellerTierBadge), findsNothing);
        expect(find.text('Profil'), findsNothing);
        expect(find.text('LIVE'), findsNothing);
        expect(find.byType(ProfileSourceCard), findsOneWidget);

        await tester.tap(find.byType(ProfileSourceCard));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 400));

        expect(find.text('profile destination'), findsOneWidget);
      },
    );

    testWidgets('Profile TOMBSTONE is privacy-safe and cannot navigate', (
      tester,
    ) async {
      final projection = _parseProjection(_profileTombstoneJson());
      await tester.pumpWidget(_projectionCard(projection));

      final shell = tester.widget<CommerceMarketplaceCardShell>(
        find.byType(CommerceMarketplaceCardShell),
      );
      expect(shell.onTap, isNull);
      expect(find.text('Profil tidak tersedia'), findsOneWidget);
      expect(find.text('Tidak dapat ditampilkan'), findsOneWidget);
    });

    testWidgets('Post LIVE renders canonical payload and nested indicator', (
      tester,
    ) async {
      final projection = _parseProjection(
        _contentLiveJson(
          nestedResource: {
            'resource_type': 'profile',
            'resource_id': 'profile-nested-1',
          },
        ),
      );
      await tester.pumpWidget(_projectionCard(projection));

      expect(find.text('Konten utama'), findsOneWidget);
      expect(find.text('@author_user'), findsOneWidget);
      // Share must not re-badge the original content (Owner 2026-10-17):
      // no type badge, no envelope LIVE badge, no system metadata line.
      expect(find.text('Post'), findsNothing);
      expect(find.text('LIVE'), findsNothing);
      expect(find.textContaining('Konten -'), findsNothing);
      // Nested product link remains as informational context only.
      expect(find.text('Profil'), findsWidgets);
      expect(projection.rawTitle, 'Konten utama');
      expect(
        projection.toJson(),
        _contentLiveJson(
          nestedResource: {
            'resource_type': 'profile',
            'resource_id': 'profile-nested-1',
          },
        ),
      );
    });

    testWidgets('Post TOMBSTONE is privacy-safe', (tester) async {
      final projection = _parseProjection(_contentTombstoneJson());
      await tester.pumpWidget(_projectionCard(projection));

      expect(find.text('Post tidak tersedia'), findsOneWidget);
      expect(find.text('Tidak dapat ditampilkan'), findsOneWidget);
    });

    testWidgets('For Sale capability flags never render a Commerce CTA', (
      tester,
    ) async {
      final projection = _parseProjection(
        _forSaleLiveJson(negotiationEnabled: true),
      );
      await tester.pumpWidget(_projectionCard(projection));

      // The generic card is display/reference only: no capability flag can
      // turn it into a Commerce action surface (no Beli / Ongkir CTA).
      expect(find.text('Beli Sekarang'), findsNothing);
      expect(find.text('Kirim Ongkir'), findsNothing);
      expect(find.byType(FilledButton), findsNothing);

      // Only the "Nego" product attribute remains; viewer capability badges
      // (Chat, Kelola) are purged.
      expect(find.text('Beli'), findsNothing);
      expect(find.text('Chat'), findsNothing);
      expect(find.text('Nego'), findsOneWidget);
      expect(find.text('Kelola'), findsNothing);
      // Envelope LIVE is not a user badge on product cards (Owner 2026-10-17).
      expect(find.text('LIVE'), findsNothing);

      // Every surface renders the canonical money (owner decision) and keeps
      // the availability label as the caption.
      expect(find.text('Rp 1.250.000'), findsOneWidget);
      expect(find.text('Tersedia'), findsOneWidget);
    });

    testWidgets('For Sale TOMBSTONE cannot navigate', (tester) async {
      final projection = _parseProjection(_forSaleTombstoneJson());
      await tester.pumpWidget(_projectionCard(projection));

      final card = tester.widget<InkWell>(
        find.byKey(CommerceEmbeddedProductCard.cardKey),
      );
      expect(card.onTap, isNull);
      expect(find.byType(CommerceEmbeddedProductCard), findsOneWidget);
    });

    testWidgets('Auction capability flags never render a Bid / Buy CTA', (
      tester,
    ) async {
      final projection = _parseProjection(_auctionLiveJson());
      await tester.pumpWidget(_projectionCard(projection));

      // Bid and buy-now stay on the canonical auction detail, never here.
      expect(find.text('Bid'), findsNothing);
      expect(find.text('Beli Sekarang'), findsNothing);
      expect(find.byType(FilledButton), findsNothing);

      // Viewer capability badges (Chat, Kelola) are purged; auction carries
      // no negotiation product attribute.
      expect(find.text('Chat'), findsNothing);
      expect(find.text('Kelola'), findsNothing);
      expect(find.text('Nego'), findsNothing);
      expect(find.text('Beli'), findsNothing);
      // Envelope LIVE is not a user badge — lifecycle caption owns the truth.
      expect(find.text('LIVE'), findsNothing);
    });

    testWidgets('Auction TOMBSTONE cannot navigate', (tester) async {
      final projection = _parseProjection(_auctionTombstoneJson());
      await tester.pumpWidget(_projectionCard(projection));

      final card = tester.widget<InkWell>(
        find.byKey(CommerceEmbeddedProductCard.cardKey),
      );
      expect(card.onTap, isNull);
      expect(find.byType(CommerceEmbeddedProductCard), findsOneWidget);
    });
  });
}
