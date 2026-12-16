import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/providers/core_providers.dart'
    show loggerServiceProvider;
import 'package:hishumi/domains/commerce/catalog/auction/data/auction_providers.dart'
    show auctionRepositoryProvider;
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/repositories/auction_repository.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_card.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/repositories/for_sale_repository.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart'
    show forSaleRepositoryProvider;
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/widgets/for_sale_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';
import 'package:hishumi/features/marketplace/marketplace.dart';
import 'package:hishumi/features/marketplace/presentation/widgets/promoted_commerce_card.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/promotion/promotion_acknowledgement.dart';
import 'package:hishumi/shared/promotion/promotion_viewability_tracker.dart';
import 'package:hishumi/shared/widgets/media_tile.dart';
import 'package:visibility_detector/visibility_detector.dart';
import 'package:hishumi/shared/services/logger_service.dart';

/// Marketplace promotion injection proof.
///
/// Promotions are interleaved from the backend `promoted_items` sidecar at the
/// explicit `inject_at` position. Organic items keep their order. There is no
/// standalone promoted section, and the legacy discovery service
/// (/promotions/discover → PromotionDiscoveryService) stays purged.
class _FakeForSaleRepository implements ForSaleRepository {
  final List<ForSale> forSales;
  final List<PromotedCommerceItem> promoted;

  _FakeForSaleRepository(this.forSales, {this.promoted = const []});

  @override
  Future<Result<List<ForSale>>> getForSales(GetForSalesParams params) async {
    return Result.success(forSales);
  }

  @override
  Future<Result<CommercePromotionPage<ForSale>>> getForSaleMarketplacePage(
    GetForSalesParams params,
  ) async => Result.success(
    CommercePromotionPage<ForSale>(items: forSales, promotedItems: promoted),
  );

  @override
  Future<Result<ForSale?>> getForSaleById(String forSaleId) async {
    final forSale =
        forSales.where((item) => item.forSaleId == forSaleId).isEmpty
        ? null
        : forSales.firstWhere((item) => item.forSaleId == forSaleId);
    return Result.success(forSale);
  }

  @override
  Future<Result<List<ForSale>>> getSellerForSales(
    String sellerId, {
    int page = 1,
    int pageSize = 20,
    bool includeWithdrawn = false,
  }) async {
    return Result.success(const []);
  }

  @override
  Future<Result<ForSale>> createForSale(
    CreateForSaleRequest request, {
    String? idempotencyKey,
  }) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<ForSale>> updateForSale(
    String forSaleId,
    UpdateForSaleRequest request,
  ) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<void>> deleteForSale(String forSaleId) async {
    throw UnimplementedError();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeAuctionRepository implements AuctionRepository {
  final List<Auction> auctions;
  final List<PromotedCommerceItem> promoted;

  _FakeAuctionRepository(this.auctions, {this.promoted = const []});

  @override
  Future<Result<List<Auction>>> getActiveAuctions({
    String? variety,
    double? minSize,
    double? maxSize,
    double? maxBid,
    int limit = 20,
    String? lastAuctionId,
  }) async {
    return Result.success(auctions);
  }

  @override
  Future<Result<CommercePromotionPage<Auction>>> getAuctionMarketplacePage({
    int limit = 20,
    String? cursor,
  }) async => Result.success(
    CommercePromotionPage<Auction>(items: auctions, promotedItems: promoted),
  );

  @override
  Future<Result<List<Auction>>> getUserAuctions({
    required String sellerId,
    AuctionStatus? status,
    int limit = 20,
    String? lastAuctionId,
  }) async {
    return Result.success(const []);
  }

  @override
  Future<Result<Auction>> getAuctionById(String auctionId) async {
    return Result.success(
      auctions.firstWhere((auction) => auction.id == auctionId),
    );
  }

  @override
  Future<Result<List<Auction>>> getAuctionsByIds(
    List<String> auctionIds,
  ) async {
    return Result.success(
      auctions.where((auction) => auctionIds.contains(auction.id)).toList(),
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

ForSale _forSale({required String id, required String title}) {
  final now = DateTime.utc(2026, 6, 9);
  return ForSale(
    forSaleId: id,
    title: title,
    description: '$title description',
    price: 150000,
    stock: 10,
    inventoryModel: ForSaleInventoryModel.inventory,
    sellerId: 'seller-1',
    sellerUsername: 'seller_user',
    sellerFarmName: 'Farm Name',
    status: ForSaleStatus.active,
    createdAt: now,
    updatedAt: now,
  );
}

Auction _auction({required String id, required String title}) {
  final now = DateTime.now();
  return Auction(
    id: id,
    sellerId: 'seller-1',
    sellerUsername: 'seller_user',
    sellerFarmName: 'Farm Name',
    title: title,
    description: '$title description',
    koiDetails: const KoiDetails(
      variety: 'Kohaku',
      sizeInCm: 30,
      ageInMonths: 12,
      gender: 'male',
    ),
    openingBid: 150000,
    currentBid: 200000,
    bidIncrement: 5000,
    startTime: now,
    endTime: now.add(const Duration(days: 1)),
    status: AuctionStatus.active,
    createdAt: now,
  );
}

PromotedCommerceItem _promoted({
  required PromotedCommerceKind kind,
  required CommercePromotionPlacement placement,
  required int injectAt,
  String contractId = 'contract-promoted',
  String title = 'Promoted Koi',
  String? mediaType,
  String? thumbnailUrl,
}) {
  return PromotedCommerceItem(
    contractId: contractId,
    kind: kind,
    placement: placement,
    injectAt: injectAt,
    title: title,
    imageUrl: 'https://example.com/promoted.jpg',
    mediaType: mediaType,
    thumbnailUrl: thumbnailUrl,
    forSaleId: kind == PromotedCommerceKind.forSale ? 'promoted-sale' : null,
    pricePerUnit: kind == PromotedCommerceKind.forSale ? 750000 : null,
    auctionId: kind == PromotedCommerceKind.auction ? 'promoted-auction' : null,
    startPrice: kind == PromotedCommerceKind.auction ? 500000 : null,
    currentBid: kind == PromotedCommerceKind.auction ? 650000 : null,
    bidCount: kind == PromotedCommerceKind.auction ? 4 : null,
    endAt: kind == PromotedCommerceKind.auction ? '2027-01-01T00:00:00Z' : null,
    status: kind == PromotedCommerceKind.auction ? 'active' : null,
    externalUrl: kind == PromotedCommerceKind.externalProduct
        ? 'https://shop.example.com/product'
        : null,
    externalMediaUrl: kind == PromotedCommerceKind.externalProduct
        ? 'https://example.com/external.mp4'
        : null,
    sellerUsername: 'seller',
    sellerFarmName: 'Farm',
    sellerLifecycle: 'active',
    canonicalTicketId: 'ticket-$contractId',
    canonicalExposureId: 'exposure-$contractId',
  );
}

Widget _wrapExplore({
  required Widget child,
  required List<ForSale> forSales,
  required List<Auction> auctions,
  List<PromotedCommerceItem> promotedForSales = const [],
  List<PromotedCommerceItem> promotedAuctions = const [],
}) {
  final router = GoRouter(
    routes: [
      GoRoute(
        path: '/',
        builder: (context, state) => Scaffold(body: child),
      ),
      GoRoute(
        path: '/for-sale/:forSaleId',
        builder: (context, state) => Scaffold(
          body: Text('for-sale detail ${state.pathParameters['forSaleId']}'),
        ),
      ),
      GoRoute(
        path: '/auction/:auctionId',
        builder: (context, state) => Scaffold(
          body: Text('auction detail ${state.pathParameters['auctionId']}'),
        ),
      ),
    ],
    initialLocation: '/',
  );

  return ProviderScope(
    overrides: [
      loggerServiceProvider.overrideWithValue(LoggerService.instance),
      forSaleRepositoryProvider.overrideWithValue(
        _FakeForSaleRepository(forSales, promoted: promotedForSales),
      ),
      auctionRepositoryProvider.overrideWithValue(
        _FakeAuctionRepository(auctions, promoted: promotedAuctions),
      ),
    ],
    child: MaterialApp.router(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      routerConfig: router,
    ),
  );
}

void main() {
  setUp(() {
    resetCanonicalPromotionAcks();
    resetPromotionViewabilityState();
    VisibilityDetectorController.instance.updateInterval = Duration.zero;
  });

  testWidgets('forSale tab renders organic forSales without promoted section', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(1080, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await tester.pumpWidget(
      _wrapExplore(
        child: const MarketplaceScreen(initialTab: 0),
        forSales: [
          _forSale(id: 'for-sale-1', title: 'Koi A'),
          _forSale(id: 'for-sale-2', title: 'Koi B'),
        ],
        auctions: const [],
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Koi A'), findsOneWidget);
    expect(find.text('Koi B'), findsOneWidget);
    // Negative proof: no promoted section may exist.
    expect(find.text('ForSale Dipromosikan'), findsNothing);
    expect(find.byType(ForSaleCard), findsNWidgets(2));
  });

  testWidgets('forSale tab card navigates to for-sale detail', (tester) async {
    await tester.binding.setSurfaceSize(const Size(1080, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await tester.pumpWidget(
      _wrapExplore(
        child: const MarketplaceScreen(initialTab: 0),
        forSales: [_forSale(id: 'for-sale-1', title: 'Koi A')],
        auctions: const [],
      ),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byType(ForSaleCard).first);
    await tester.pumpAndSettle();

    expect(find.text('for-sale detail for-sale-1'), findsOneWidget);
  });

  testWidgets('auction tab renders organic auctions without promoted section', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(1080, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await tester.pumpWidget(
      _wrapExplore(
        child: const MarketplaceScreen(initialTab: 1),
        forSales: const [],
        auctions: [
          _auction(id: 'auction-1', title: 'Lelang A'),
          _auction(id: 'auction-2', title: 'Lelang B'),
        ],
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Lelang A'), findsOneWidget);
    expect(find.text('Lelang B'), findsOneWidget);
    // Negative proof: no promoted section may exist.
    expect(find.text('Lelang Dipromosikan'), findsNothing);
    expect(find.byType(AuctionCard), findsNWidgets(2));
  });

  testWidgets('auction tab card navigates to auction detail', (tester) async {
    await tester.binding.setSurfaceSize(const Size(1080, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await tester.pumpWidget(
      _wrapExplore(
        child: const MarketplaceScreen(initialTab: 1),
        forSales: const [],
        auctions: [_auction(id: 'auction-1', title: 'Lelang A')],
      ),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byType(AuctionCard).first);
    await tester.pumpAndSettle();

    expect(find.text('auction detail auction-1'), findsOneWidget);
  });

  testWidgets('For Sale tab injects an internal promoted card at inject_at', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(1080, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await tester.pumpWidget(
      _wrapExplore(
        child: const MarketplaceScreen(initialTab: 0),
        forSales: [
          _forSale(id: 'for-sale-1', title: 'Koi A'),
          _forSale(id: 'for-sale-2', title: 'Koi B'),
          _forSale(id: 'for-sale-3', title: 'Koi C'),
        ],
        auctions: const [],
        promotedForSales: [
          _promoted(
            kind: PromotedCommerceKind.forSale,
            placement: CommercePromotionPlacement.forSale,
            injectAt: 2,
            title: 'Promoted Internal For Sale',
          ),
        ],
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byType(ForSaleCard), findsNWidgets(3));
    expect(find.byType(PromotedCommerceCard), findsOneWidget);
    expect(find.text('Promoted Internal For Sale'), findsOneWidget);
    expect(find.text('Koi A'), findsOneWidget);
    expect(find.text('Koi B'), findsOneWidget);
    expect(find.text('Koi C'), findsOneWidget);
    expect(find.text('Dipromosikan'), findsOneWidget);
  });

  testWidgets('Auction tab injects an internal promoted auction card', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(1080, 2400));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await tester.pumpWidget(
      _wrapExplore(
        child: const MarketplaceScreen(initialTab: 1),
        forSales: const [],
        auctions: [
          _auction(id: 'auction-1', title: 'Lelang A'),
          _auction(id: 'auction-2', title: 'Lelang B'),
          _auction(id: 'auction-3', title: 'Lelang C'),
        ],
        promotedAuctions: [
          _promoted(
            kind: PromotedCommerceKind.auction,
            placement: CommercePromotionPlacement.auction,
            injectAt: 1,
            title: 'Promoted Internal Auction',
          ),
        ],
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byType(AuctionCard), findsNWidgets(3));
    expect(find.byType(PromotedCommerceCard), findsOneWidget);
    expect(find.text('Promoted Internal Auction'), findsOneWidget);
    expect(find.text('Lelang A'), findsOneWidget);
  });

  testWidgets(
    'external promotion renders in both tabs from backend placement',
    (tester) async {
      await tester.binding.setSurfaceSize(const Size(1080, 2400));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      await tester.pumpWidget(
        _wrapExplore(
          child: const MarketplaceScreen(initialTab: 0),
          forSales: [
            _forSale(id: 'for-sale-1', title: 'Koi A'),
            _forSale(id: 'for-sale-2', title: 'Koi B'),
            _forSale(id: 'for-sale-3', title: 'Koi C'),
          ],
          auctions: const [],
          promotedForSales: [
            _promoted(
              kind: PromotedCommerceKind.externalProduct,
              placement: CommercePromotionPlacement.forSale,
              injectAt: 0,
              contractId: 'external-fs',
              title: 'External For Sale',
              mediaType: 'video',
              thumbnailUrl: 'https://example.com/poster.jpg',
            ),
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byType(PromotedCommerceCard), findsOneWidget);
      expect(find.text('External For Sale'), findsOneWidget);
      final tile = tester.widget<MediaTile>(find.byType(MediaTile).first);
      expect(tile.kind, MediaKind.video);
      expect(tile.thumbnailUrl, 'https://example.com/poster.jpg');

      await tester.pumpWidget(
        _wrapExplore(
          child: const MarketplaceScreen(initialTab: 1),
          forSales: const [],
          auctions: [
            _auction(id: 'auction-1', title: 'Lelang A'),
            _auction(id: 'auction-2', title: 'Lelang B'),
            _auction(id: 'auction-3', title: 'Lelang C'),
          ],
          promotedAuctions: [
            _promoted(
              kind: PromotedCommerceKind.externalProduct,
              placement: CommercePromotionPlacement.auction,
              injectAt: 0,
              contractId: 'external-au',
              title: 'External Auction',
            ),
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byType(PromotedCommerceCard), findsOneWidget);
      expect(find.text('External Auction'), findsOneWidget);
    },
  );
}
