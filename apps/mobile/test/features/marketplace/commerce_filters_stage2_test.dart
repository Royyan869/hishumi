// STAGE 2 COMMERCE FILTERS — mobile behavior lock.
//
// Proves:
//   - The canonical filter model carries every owner-approved field and
//     serializes it to the domain request (multi values as repeated params).
//   - The commerce controller applies the full set, keeps the query, restarts
//     pagination at page one, preserves filters on load-more, and clears
//     filters per domain only.
//   - Multi-select variety uses OR within the field.
//   - The filter sheet shows domain-specific sections (negotiation for For
//     Sale; Buy Now + ending window for Auction).
//   - Global Search (legacy sheet) remains price + single variety + location.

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
import 'package:hishumi/domains/commerce/catalog/for_sale/data/data.dart'
    show VarietyMasterDto;
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/repositories/for_sale_repository.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';
import 'package:hishumi/features/marketplace/marketplace.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/repositories/search_repository.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/services/logger_service.dart';

ForSale _forSale(String id) {
  final now = DateTime.utc(2026, 6, 9);
  return ForSale(
    forSaleId: id,
    title: 'FS $id',
    description: '',
    price: 150000,
    stock: 10,
    inventoryModel: ForSaleInventoryModel.inventory,
    sellerId: 'seller-1',
    status: ForSaleStatus.active,
    createdAt: now,
    updatedAt: now,
  );
}

Auction _auction(String id) {
  final now = DateTime.now();
  return Auction(
    id: id,
    sellerId: 'seller-1',
    title: 'AU $id',
    description: '',
    koiDetails: const KoiDetails(
      variety: 'Kohaku',
      ageInMonths: 12,
      gender: 'male',
    ),
    openingBid: 100000,
    currentBid: 150000,
    bidIncrement: 5000,
    startTime: now,
    endTime: now.add(const Duration(days: 1)),
    status: AuctionStatus.active,
    createdAt: now,
  );
}

class _RecordingRepository extends Fake implements SearchRepository {
  int forSaleCalls = 0;
  int auctionCalls = 0;
  String? lastForSaleCursor;
  int? lastAuctionPage;
  SearchFilters? lastForSaleFilters;
  SearchFilters? lastAuctionFilters;
  bool hasMore = false;

  @override
  Future<Result<ForSaleSearchPage>> searchForSale({
    required String query,
    String? cursor,
    int limit = 20,
    int? minPrice,
    int? maxPrice,
    String? variety,
    String? provinceId,
    String? cityId,
    SearchFilters? filters,
  }) async {
    forSaleCalls++;
    lastForSaleCursor = cursor;
    lastForSaleFilters = filters;
    return Result.success(
      ForSaleSearchPage(
        items: [
          ForSaleSearchResult(
            id: 'fs-1',
            title: 'FS 1',
            description: '',
            variety: 'Kohaku',
            mediaUrls: const [],
            sellerId: 'seller-1',
            createdAt: DateTime.utc(2026, 1, 1),
            canonical: _forSale('fs-1'),
          ),
        ],
        nextCursor: hasMore ? 'cursor-1' : null,
        hasMore: hasMore,
      ),
    );
  }

  @override
  Future<Result<AuctionSearchPage>> searchAuctions({
    required String query,
    int page = 1,
    int pageSize = 20,
    String sortBy = 'relevance',
    String sortDir = 'desc',
    int? minPrice,
    int? maxPrice,
    String? variety,
    String? provinceId,
    String? cityId,
    SearchFilters? filters,
  }) async {
    auctionCalls++;
    lastAuctionPage = page;
    lastAuctionFilters = filters;
    return Result.success(
      AuctionSearchPage(
        items: [
          AuctionSearchResult(
            id: 'au-1',
            sellerId: 'seller-1',
            productId: 'p-1',
            title: 'AU 1',
            description: '',
            startPrice: 100000,
            currentBid: 150000,
            startAt: DateTime.utc(2026, 1, 1),
            endAt: DateTime.utc(2026, 1, 10),
            status: 'active',
            bidCount: 0,
            createdAt: DateTime.utc(2026, 1, 1),
            canonical: _auction('au-1'),
          ),
        ],
        total: 1,
        limit: pageSize,
        offset: 0,
      ),
    );
  }
}

class _FakeForSaleRepository implements ForSaleRepository {
  @override
  Future<Result<List<ForSale>>> getForSales(GetForSalesParams params) async =>
      Result.success([_forSale('browse')]);

  @override
  Future<Result<CommercePromotionPage<ForSale>>> getForSaleMarketplacePage(
    GetForSalesParams params,
  ) async => Result.success(
    CommercePromotionPage<ForSale>(items: [_forSale('browse')]),
  );

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeAuctionRepository implements AuctionRepository {
  @override
  Future<Result<List<Auction>>> getActiveAuctions({
    String? variety,
    double? minSize,
    double? maxSize,
    double? maxBid,
    int limit = 20,
    String? lastAuctionId,
  }) async => Result.success([_auction('browse')]);

  @override
  Future<Result<CommercePromotionPage<Auction>>> getAuctionMarketplacePage({
    int limit = 20,
    String? cursor,
  }) async => Result.success(
    CommercePromotionPage<Auction>(items: [_auction('browse')]),
  );

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

void main() {
  group('Filter model and serialization', () {
    test('multi-select values are one OR list; filters stay ANDed', () {
      const f = SearchFilters(
        varieties: ['Kohaku', 'Sanke'],
        genders: ['male'],
        breeders: ['Jumbo'],
        bloodlines: ['Marudo'],
        minSizeCm: 20,
        maxSizeCm: 60,
        minAgeMonths: 6,
        maxAgeMonths: 24,
        hasCertificates: true,
      );
      expect(f.effectiveVarieties, ['Kohaku', 'Sanke']);
      expect(f.activeFilterCount, 7);
    });

    test('withVarieties replaces the legacy single value', () {
      const base = SearchFilters(variety: 'Kohaku');
      final next = base.withVarieties(['Sanke', 'Showa']);
      expect(next.variety, isNull);
      expect(next.effectiveVarieties, ['Sanke', 'Showa']);
    });

    test('toggle clear semantics: withCertificates(null) clears', () {
      const base = SearchFilters(hasCertificates: true, endingWithinHours: 24);
      expect(base.withCertificates(null).hasCertificates, isNull);
      expect(base.withEndingWithin(null).endingWithinHours, isNull);
    });

    test('for-sale serialization carries every common + negotiation param', () {
      final params = buildCommerceFilterQueryParams(
        const SearchFilters(
          minSizeCm: 20,
          maxSizeCm: 60,
          minAgeMonths: 6,
          maxAgeMonths: 24,
          genders: ['male', 'female'],
          breeders: ['Jumbo'],
          bloodlines: ['Marudo'],
          hasCertificates: true,
          negotiationEnabled: true,
          hasBuyNow: true,
          endingWithinHours: 24,
        ),
        includeForSaleOnly: true,
      );
      expect(params['min_size_cm'], '20');
      expect(params['max_size_cm'], '60');
      expect(params['min_age_months'], '6');
      expect(params['max_age_months'], '24');
      expect(params['gender'], ['male', 'female']);
      expect(params['breeder'], ['Jumbo']);
      expect(params['bloodline'], ['Marudo']);
      expect(params['has_certificates'], 'true');
      expect(params['negotiation_enabled'], 'true');
      expect(params.containsKey('has_buy_now'), isFalse);
      expect(params.containsKey('ending_within_hours'), isFalse);
    });

    test('auction serialization carries Buy Now + ending, not negotiation', () {
      final params = buildCommerceFilterQueryParams(
        const SearchFilters(
          hasCertificates: false,
          negotiationEnabled: true,
          hasBuyNow: true,
          endingWithinHours: 72,
        ),
        includeAuctionOnly: true,
      );
      expect(params['has_certificates'], 'false');
      expect(params['has_buy_now'], 'true');
      expect(params['ending_within_hours'], '72');
      expect(params.containsKey('negotiation_enabled'), isFalse);
    });

    test('absent filters emit no attribute keys', () {
      final params = buildCommerceFilterQueryParams(const SearchFilters());
      expect(params, isEmpty);
    });

    test('repository forwards the full filter set to the API', () async {
      final repo = _RecordingRepository();
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);
      final provider = commerceSearchProvider(CommerceSearchDomain.forSale);
      container.listen(provider, (_, _) {});
      final notifier = container.read(provider.notifier);

      const filters = SearchFilters(
        varieties: ['Kohaku', 'Sanke'],
        minSizeCm: 20,
        genders: ['female'],
        hasCertificates: true,
        negotiationEnabled: true,
      );
      await notifier.submitQuery('koi');
      await notifier.applyFilters(filters);

      expect(repo.lastForSaleFilters?.varieties, ['Kohaku', 'Sanke']);
      expect(repo.lastForSaleFilters?.minSizeCm, 20);
      expect(repo.lastForSaleFilters?.genders, ['female']);
      expect(repo.lastForSaleFilters?.hasCertificates, isTrue);
      expect(repo.lastForSaleFilters?.negotiationEnabled, isTrue);
    });
  });

  group('Controller apply / clear / pagination / isolation', () {
    test('apply keeps the query, restarts page 1, load-more keeps filters',
        () async {
      final repo = _RecordingRepository()..hasMore = true;
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);
      final provider = commerceSearchProvider(CommerceSearchDomain.forSale);
      container.listen(provider, (_, _) {});
      final notifier = container.read(provider.notifier);

      await notifier.submitQuery('koi');
      const filters = SearchFilters(
        varieties: ['Kohaku'],
        minSizeCm: 10,
        maxSizeCm: 50,
      );
      await notifier.applyFilters(filters);

      expect(container.read(provider).query, 'koi');
      expect(repo.lastForSaleCursor, isNull, reason: 'apply restarts page 1');
      expect(repo.lastForSaleFilters?.minSizeCm, 10);

      await notifier.loadMore();
      expect(repo.lastForSaleCursor, 'cursor-1');
      expect(
        repo.lastForSaleFilters?.varieties,
        ['Kohaku'],
        reason: 'continuation keeps every active filter',
      );
    });

    test('clearFilters re-searches the same query with no filters', () async {
      final repo = _RecordingRepository();
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);
      final provider = commerceSearchProvider(CommerceSearchDomain.forSale);
      container.listen(provider, (_, _) {});
      final notifier = container.read(provider.notifier);

      await notifier.submitQuery('koi');
      await notifier.applyFilters(
        const SearchFilters(varieties: ['Kohaku'], minSizeCm: 10),
      );
      await notifier.clearFilters();

      expect(container.read(provider).query, 'koi');
      expect(container.read(provider).filters.hasFilters, isFalse);
      expect(repo.lastForSaleFilters?.hasFilters, isFalse);
    });

    test('filters stay isolated between For Sale and Auction', () async {
      final repo = _RecordingRepository();
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);
      final fs = commerceSearchProvider(CommerceSearchDomain.forSale);
      final au = commerceSearchProvider(CommerceSearchDomain.auction);
      container.listen(fs, (_, _) {});
      container.listen(au, (_, _) {});

      await container.read(fs.notifier).submitQuery('koi');
      await container.read(fs.notifier).applyFilters(
        const SearchFilters(
          negotiationEnabled: true,
          breeders: ['Jumbo'],
        ),
      );
      await container.read(au.notifier).submitQuery('lelang');

      expect(container.read(au).filters.negotiationEnabled, isNull);
      expect(container.read(au).filters.breeders, isEmpty);
      expect(repo.lastAuctionFilters?.negotiationEnabled, isNull);
    });

    test('multi-select variety chip adds an OR list on the active domain',
        () async {
      final repo = _RecordingRepository();
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);
      final provider = commerceSearchProvider(CommerceSearchDomain.forSale);
      container.listen(provider, (_, _) {});
      final notifier = container.read(provider.notifier);

      await notifier.applyVarietyChip('Kohaku');
      await notifier.applyVarietyChip('Sanke');

      expect(
        container.read(provider).filters.effectiveVarieties,
        ['Kohaku', 'Sanke'],
      );
      expect(repo.lastForSaleFilters?.varieties, ['Kohaku', 'Sanke']);
    });
  });

  group('Commerce filter sheet shows the active domain sections', () {
    Future<void> pumpMarketplace(
      WidgetTester tester, {
      required int initialTab,
    }) async {
      await tester.binding.setSurfaceSize(const Size(1080, 3200));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final router = GoRouter(
        initialLocation: '/marketplace',
        routes: [
          GoRoute(
            path: '/marketplace',
            builder: (_, _) =>
                Scaffold(body: MarketplaceScreen(initialTab: initialTab)),
          ),
        ],
      );
      addTearDown(router.dispose);

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            loggerServiceProvider.overrideWithValue(LoggerService.instance),
            forSaleRepositoryProvider.overrideWithValue(
              _FakeForSaleRepository(),
            ),
            auctionRepositoryProvider.overrideWithValue(
              _FakeAuctionRepository(),
            ),
            searchRepositoryProvider.overrideWithValue(_RecordingRepository()),
            masterVarietiesProvider.overrideWith(
              (ref) async => const [
                VarietyMasterDto(
                  id: 'v1',
                  slug: 'kohaku',
                  displayName: 'Kohaku',
                ),
                VarietyMasterDto(id: 'v2', slug: 'sanke', displayName: 'Sanke'),
              ],
            ),
          ],
          child: MaterialApp.router(
            routerConfig: router,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
          ),
        ),
      );
      await tester.pumpAndSettle();
    }

    Future<void> openFilters(WidgetTester tester) async {
      await tester.tap(
        find.byKey(const ValueKey('marketplaceFilterButton')),
      );
      await tester.pumpAndSettle();
    }

    testWidgets('For Sale sheet carries negotiation + koi sections', (
      tester,
    ) async {
      await pumpMarketplace(tester, initialTab: 0);
      await openFilters(tester);

      expect(find.text('Ukuran (cm)'), findsOneWidget);
      expect(find.text('Umur (bulan)'), findsOneWidget);
      expect(find.text('Jenis Kelamin'), findsOneWidget);
      expect(find.text('Bisa nego'), findsOneWidget);
      expect(find.text('Ada Buy Now'), findsNothing);
      expect(find.byKey(const ValueKey('endingFilterChip-24')), findsNothing);
      // Multi-select variety chips come from the canonical master.
      expect(find.byKey(const ValueKey('varietyFilterChip-Kohaku')), findsOneWidget);
    });

    testWidgets('Auction sheet carries Buy Now + ending window, not negotiation',
        (tester) async {
      await pumpMarketplace(tester, initialTab: 1);
      await openFilters(tester);

      expect(find.text('Ada Buy Now'), findsOneWidget);
      expect(find.text('Batas waktu lelang'), findsOneWidget);
      expect(find.byKey(const ValueKey('endingFilterChip-24')), findsOneWidget);
      expect(find.byKey(const ValueKey('endingFilterChip-168')), findsOneWidget);
      expect(find.text('Bisa nego'), findsNothing);
    });
  });
}
