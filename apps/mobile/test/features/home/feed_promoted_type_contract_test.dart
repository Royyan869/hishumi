import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_embedded_product_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_metrics.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/features/home/domain/entities/feed_item.dart';
import 'package:hishumi/features/home/presentation/providers/feed_renderers.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/widgets/media_tile.dart';
import 'package:visibility_detector/visibility_detector.dart';

class _FactoryHost extends ConsumerWidget {
  final FeedItem item;

  const _FactoryHost({required this.item});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return MaterialApp(
      // The real feed scrolls; the harness must too now that a promoted
      // preview fills its slot at 4:5 instead of a capped height.
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: SingleChildScrollView(
          child: FeedCardFactory.buildCardForFeedItem(item, ref),
        ),
      ),
    );
  }
}

FeedItem _baseItem({
  required String id,
  required String content,
  required FeedItemType type,
  Map<String, dynamic> additionalData = const {},
}) {
  return FeedItem(
    id: id,
    content: content,
    authorId: 'author-1',
    authorUsername: 'author',
    type: type,
    createdAt: DateTime.utc(2026, 6, 2, 10, 0),
    additionalData: {
      'title': content,
      'caption': content,
      'status': 'active',
      'sellerLifecycle': 'active',
      ...additionalData,
    },
  );
}

class _NoopApiClient implements ApiClient {
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _NoopLogger implements ILoggerService {
  @override
  Future<Result<void>> info(
    String message, {
    Map<String, dynamic>? extra,
  }) async => Result.success(null);

  @override
  Future<Result<void>> warning(
    String message, {
    Map<String, dynamic>? extra,
  }) async => Result.success(null);

  @override
  Future<Result<void>> error(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => Result.success(null);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _GuestAuthController extends AuthController {
  @override
  AuthState build() => const AuthState.unauthenticated();
}

Future<void> _pumpFactory(WidgetTester tester, FeedItem item) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        // Guest auth — the default AuthController.build() walks into the
        // deliberate throwing placeholders (storage/session); the sibling
        // feed render test uses the same guest override.
        authControllerProvider.overrideWith(_GuestAuthController.new),
        apiClientProvider.overrideWithValue(_NoopApiClient()),
        loggerServiceProvider.overrideWithValue(_NoopLogger()),
      ],
      child: _FactoryHost(item: item),
    ),
  );
  // Never pumpAndSettle: feed cards carry AppImage shimmer skeletons that
  // animate forever by design — bounded pump instead (test follows codebase).
  await tester.pump(const Duration(milliseconds: 400));
}

void main() {
  setUp(() {
    VisibilityDetectorController.instance.updateInterval = Duration.zero;
  });

  testWidgets('promoted forSale renders PromotedForSaleCard', (tester) async {
    await _pumpFactory(
      tester,
      _baseItem(
        id: 'promo-forSale-1',
        content: 'promoted forSale',
        type: FeedItemType.promotedForSale,
        additionalData: const {
          'contractId': 'pi-1',
          'targetType': 'forSale',
          'forSaleId': 'forSale-1',
          'pricePerUnit': 150000,
          'imageUrl': 'https://example.com/forSale.jpg',
          'sellerUsername': 'seller_user',
          'sellerFarmName': 'Farm Name',
          'title': 'promoted forSale',
        },
      ),
    );

    expect(find.byType(PromotedForSaleCard), findsOneWidget);
    expect(find.byType(PromotedAuctionCard), findsNothing);
    expect(find.byType(PromotedExternalCard), findsNothing);
    expect(find.byType(FeedCard), findsNothing);
  });

  testWidgets('promoted auction renders PromotedAuctionCard', (tester) async {
    await _pumpFactory(
      tester,
      _baseItem(
        id: 'promo-auction-1',
        content: 'promoted auction',
        type: FeedItemType.promotedAuction,
        additionalData: const {
          'contractId': 'pi-2',
          'targetType': 'auction',
          'auctionId': 'auction-1',
          'startPrice': 250000,
          'currentBid': 300000,
          'bidCount': 4,
          'status': 'active',
          'endAt': '2026-06-02T12:00:00Z',
          'imageUrl': 'https://example.com/auction.jpg',
          'sellerUsername': 'seller_user',
          'sellerFarmName': 'Farm Name',
          'title': 'promoted auction',
        },
      ),
    );

    expect(find.byType(PromotedAuctionCard), findsOneWidget);
    expect(find.byType(PromotedForSaleCard), findsNothing);
    expect(find.byType(PromotedExternalCard), findsNothing);
    expect(find.byType(FeedCard), findsNothing);
  });

  testWidgets('promoted external renders PromotedExternalCard', (tester) async {
    await _pumpFactory(
      tester,
      _baseItem(
        id: 'promo-external-1',
        content: 'promoted external',
        type: FeedItemType.promotedExternal,
        additionalData: const {
          'contractId': 'pi-3',
          // Canonical wire vocabulary for External campaigns.
          'targetType': 'external_creative',
          'externalUrl': 'https://example.com/product',
          'externalMediaUrl': 'https://example.com/product.jpg',
          'title': 'promoted external',
        },
      ),
    );

    expect(find.byType(PromotedExternalCard), findsOneWidget);
    expect(find.byType(PromotedForSaleCard), findsNothing);
    expect(find.byType(PromotedAuctionCard), findsNothing);
    expect(find.byType(FeedCard), findsNothing);
  });

  testWidgets('promoted forSale renders split seller identity', (tester) async {
    await _pumpFactory(
      tester,
      _baseItem(
        id: 'promo-forSale-2',
        content: 'promoted forSale 2',
        type: FeedItemType.promotedForSale,
        additionalData: const {
          'contractId': 'pi-4',
          'targetType': 'forSale',
          'forSaleId': 'forSale-2',
          'pricePerUnit': 150000,
          'imageUrl': 'https://example.com/forSale.jpg',
          'sellerUsername': 'seller_user',
          'sellerFarmName': 'Farm Name',
          'title': 'promoted forSale 2',
        },
      ),
    );

    expect(find.text('@seller_user • Farm Name'), findsOneWidget);
  });

  testWidgets('promoted forSale renders split seller identity only', (
    tester,
  ) async {
    await _pumpFactory(
      tester,
      _baseItem(
        id: 'promo-forSale-3',
        content: 'promoted forSale 3',
        type: FeedItemType.promotedForSale,
        additionalData: const {
          'contractId': 'pi-5',
          'targetType': 'forSale',
          'forSaleId': 'forSale-3',
          'pricePerUnit': 150000,
          'imageUrl': 'https://example.com/forSale.jpg',
          'sellerUsername': 'seller_user',
          'title': 'promoted forSale 3',
        },
      ),
    );

    expect(find.text('@seller_user'), findsOneWidget);
  });

  testWidgets(
    'promoted external video renders its poster, never the video URL',
    (tester) async {
      const videoUrl = 'https://example.com/product.mp4';
      const posterUrl = 'https://example.com/product-poster.jpg';

      await _pumpFactory(
        tester,
        _baseItem(
          id: 'promo-external-video',
          content: 'promoted external video',
          type: FeedItemType.promotedExternal,
          additionalData: const {
            'contractId': 'pi-video',
            // Canonical wire vocabulary for External campaigns.
            'targetType': 'external_creative',
            'externalUrl': 'https://example.com/product',
            'externalMediaUrl': videoUrl,
            'mediaType': 'video',
            'thumbnailUrl': posterUrl,
            'title': 'promoted external video',
          },
        ),
      );

      final tile = tester.widget<MediaTile>(find.byType(MediaTile));
      expect(tile.kind, MediaKind.video);
      expect(tile.url, videoUrl);
      expect(tile.thumbnailUrl, posterUrl);
    },
  );

  testWidgets('degraded promoted seller identity is redacted', (tester) async {
    await _pumpFactory(
      tester,
      _baseItem(
        id: 'promo-degraded-seller',
        content: 'promoted degraded seller',
        type: FeedItemType.promotedForSale,
        additionalData: const {
          'contractId': 'pi-degraded',
          'targetType': 'forSale',
          'forSaleId': 'forSale-degraded',
          'pricePerUnit': 150000,
          'imageUrl': 'https://example.com/forSale.jpg',
          'sellerUsername': 'seller_user',
          'sellerFarmName': 'Farm Name',
          'sellerLifecycle': 'removed',
          'title': 'promoted degraded seller',
        },
      ),
    );

    expect(find.text('Pengguna dihapus'), findsOneWidget);
    expect(find.text('@seller_user • Farm Name'), findsNothing);
  });

  testWidgets('missing promoted seller lifecycle fails closed', (tester) async {
    await _pumpFactory(
      tester,
      _baseItem(
        id: 'promo-missing-seller-lifecycle',
        content: 'promoted missing seller lifecycle',
        type: FeedItemType.promotedForSale,
        additionalData: const {
          'contractId': 'pi-missing-seller',
          'targetType': 'forSale',
          'forSaleId': 'forSale-missing-seller',
          'pricePerUnit': 150000,
          'imageUrl': 'https://example.com/forSale.jpg',
          'sellerUsername': 'seller_user',
          'sellerFarmName': 'Farm Name',
          'sellerLifecycle': null,
          'title': 'promoted missing seller lifecycle',
        },
      ),
    );

    expect(find.text('Pengguna tidak tersedia'), findsOneWidget);
    expect(find.text('@seller_user • Farm Name'), findsNothing);
  });

  testWidgets('universal content renders through FeedCard', (tester) async {
    await _pumpFactory(
      tester,
      _baseItem(
        id: 'content-1',
        content: 'normal content',
        type: FeedItemType.content,
      ),
    );

    expect(find.byType(FeedCard), findsOneWidget);
    expect(find.text('normal content'), findsOneWidget);
  });

  testWidgets(
    'consecutive product promotions pair two-per-row; never use embedded product card',
    (tester) async {
      final items = [
        _baseItem(
          id: 'p1',
          content: 'promo left',
          type: FeedItemType.promotedForSale,
          additionalData: const {
            'contractId': 'pair-1',
            'forSaleId': 'fs-1',
            'pricePerUnit': 100000,
            'imageUrl': 'https://example.com/a.jpg',
            'sellerUsername': 'alice',
          },
        ),
        _baseItem(
          id: 'p2',
          content: 'promo right',
          type: FeedItemType.promotedAuction,
          additionalData: const {
            'contractId': 'pair-2',
            'auctionId': 'auc-1',
            'imageUrl': 'https://example.com/b.jpg',
            'sellerUsername': 'bob',
          },
        ),
        _baseItem(
          id: 'p3',
          content: 'promo solo',
          type: FeedItemType.promotedForSale,
          additionalData: const {
            'contractId': 'pair-3',
            'forSaleId': 'fs-2',
            'pricePerUnit': 200000,
            'imageUrl': 'https://example.com/c.jpg',
            'sellerUsername': 'carol',
          },
        ),
      ];

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(_GuestAuthController.new),
            apiClientProvider.overrideWithValue(_NoopApiClient()),
            loggerServiceProvider.overrideWithValue(_NoopLogger()),
          ],
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: Scaffold(body: _PairHost(items: items)),
          ),
        ),
      );
      await tester.pump(const Duration(milliseconds: 400));

      // Pair row: left FS + right auction; third promo full-width solo.
      expect(find.byType(PromotedForSaleCard), findsNWidgets(2));
      expect(find.byType(PromotedAuctionCard), findsOneWidget);
      // Discovery language — never the horizontal embedded product card.
      expect(find.byType(CommerceEmbeddedProductCard), findsNothing);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('promoted media fills its card slot at 4:5 — no height cap', (
    tester,
  ) async {
    await _pumpFactory(
      tester,
      _baseItem(
        id: 'promo-forSale-media',
        content: 'promoted forSale media',
        type: FeedItemType.promotedForSale,
        additionalData: const {
          'contractId': 'pi-media',
          'targetType': 'forSale',
          'forSaleId': 'forSale-media',
          'pricePerUnit': 150000,
          'imageUrl': 'https://example.com/forSale.jpg',
          'sellerUsername': 'seller_user',
          'title': 'promoted forSale media',
        },
      ),
    );

    final cardOuterWidth = tester.getSize(find.byType(Card).first).width;
    final mediaSize = tester.getSize(find.byType(CommerceMarketplaceCardMedia));

    // The card owns the slot width; the frame derives height from it. A
    // height cap would silently narrow the media inside this slot.
    expect(
      mediaSize.width,
      greaterThanOrEqualTo(
        cardOuterWidth - CommerceMarketplaceMetrics.gridEdgePadding * 2,
      ),
      reason: 'the preview must fill the slot the card gives it',
    );
    expect(mediaSize.width / mediaSize.height, closeTo(4 / 5, 0.01));
  });

  test('promoted rows never cap media height', () {
    final source = File(
      'lib/features/home/presentation/providers/feed_renderers.dart',
    ).readAsStringSync();

    expect(
      source.contains('maxHeight'),
      isFalse,
      reason: 'a height cap above a 4:5 frame inverts the ratio',
    );
  });
}

class _PairHost extends ConsumerWidget {
  final List<FeedItem> items;
  const _PairHost({required this.items});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    // Build EVERY row: a 4:5 preview makes a row taller than the 600px test
    // viewport, and a lazy ListView would leave the later rows unbuilt.
    return SingleChildScrollView(
      child: Column(
        children: [
          for (var i = 0; i < items.length; i++)
            FeedCardFactory.buildFeedRowAt(items, i, ref) ??
                const SizedBox.shrink(),
        ],
      ),
    );
  }
}
