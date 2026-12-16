// Inline Commerce Search — Stage 1 behavior lock.
//
// Proves:
//   - For Sale search calls ONLY the For Sale domain (never Auction/User/Post).
//   - Auction search calls ONLY the Auction domain.
//   - For Sale and Auction query/filter state are isolated.
//   - Results render the canonical ForSaleCard / AuctionCard.
//   - Clearing the query returns to the browse catalog.
//   - Pagination reset on filter change and continuation on load-more.
//   - Focus suggestions submit inline on the ACTIVE commerce domain
//     (A3-1: never navigate to Global Search).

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
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/widgets/for_sale_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';
import 'package:hishumi/features/marketplace/marketplace.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/features/search/search/domain/repositories/search_repository.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/services/logger_service.dart';

ForSale _forSale(String id, String title) {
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
    status: ForSaleStatus.active,
    createdAt: now,
    updatedAt: now,
  );
}

Auction _auction(String id, String title) {
  final now = DateTime.now();
  return Auction(
    id: id,
    sellerId: 'seller-1',
    sellerUsername: 'seller_user',
    title: title,
    description: '$title description',
    koiDetails: const KoiDetails(
      variety: 'Kohaku',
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

class _FsPage {
  final List<ForSale> items;
  final bool hasMore;
  const _FsPage(this.items, {this.hasMore = false});
}

class _AuPage {
  final List<Auction> items;
  final bool hasMore;
  const _AuPage(this.items, {this.hasMore = false});
}

class _FakeSearchRepository implements SearchRepository {
  List<_FsPage> forSalePages;
  List<_AuPage> auctionPages;

  int forSaleCalls = 0;
  int auctionCalls = 0;
  int allCalls = 0;
  int userCalls = 0;
  int postCalls = 0;

  int? lastForSaleMin;
  int? lastAuctionMin;
  String? lastForSaleQuery;
  String? lastAuctionQuery;
  String? lastForSaleVariety;
  String? lastAuctionVariety;
  String? lastForSaleCursor;
  int? lastAuctionPage;
  String? lastAuctionSortBy;
  String? lastAuctionSortDir;
  SearchFilters? lastForSaleFilters;
  SearchFilters? lastAuctionFilters;

  int _fsPageIndex = 0;
  int _auPageIndex = 0;

  _FakeSearchRepository({
    this.forSalePages = const [],
    this.auctionPages = const [],
  });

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
    lastForSaleQuery = query;
    lastForSaleCursor = cursor;
    lastForSaleFilters = filters;
    lastForSaleMin = filters?.minPrice ?? minPrice;
    lastForSaleVariety =
        filters != null && filters.effectiveVarieties.isNotEmpty
        ? filters.effectiveVarieties.first
        : variety;
    if (cursor == null) _fsPageIndex = 0;
    final page = forSalePages.isEmpty
        ? const _FsPage([])
        : forSalePages[_fsPageIndex.clamp(0, forSalePages.length - 1)];
    _fsPageIndex++;
    return Result.success(
      ForSaleSearchPage(
        items: [
          for (final entity in page.items)
            ForSaleSearchResult(
              id: entity.forSaleId,
              title: entity.title,
              description: entity.description,
              variety: 'Kohaku',
              mediaUrls: const [],
              sellerId: entity.sellerId,
              createdAt: entity.createdAt,
              canonical: entity,
            ),
        ],
        nextCursor: page.hasMore ? 'fs-cursor-$_fsPageIndex' : null,
        hasMore: page.hasMore,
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
    lastAuctionQuery = query;
    lastAuctionPage = page;
    lastAuctionSortBy = sortBy;
    lastAuctionSortDir = sortDir;
    lastAuctionFilters = filters;
    lastAuctionMin = filters?.minPrice ?? minPrice;
    lastAuctionVariety =
        filters != null && filters.effectiveVarieties.isNotEmpty
        ? filters.effectiveVarieties.first
        : variety;
    if (page == 1) _auPageIndex = 0;
    final auPage = auctionPages.isEmpty
        ? const _AuPage([])
        : auctionPages[_auPageIndex.clamp(0, auctionPages.length - 1)];
    _auPageIndex++;
    final offset = (page - 1) * pageSize;
    final total = auPage.hasMore
        ? offset + auPage.items.length + 1
        : offset + auPage.items.length;
    return Result.success(
      AuctionSearchPage(
        items: [
          for (final entity in auPage.items)
            AuctionSearchResult(
              id: entity.id,
              sellerId: entity.sellerId,
              productId: 'p-${entity.id}',
              title: entity.title,
              description: entity.description,
              startPrice: entity.openingBid,
              currentBid: entity.currentBid,
              startAt: entity.startTime,
              endAt: entity.endTime,
              status: 'active',
              bidCount: entity.bidCount,
              createdAt: entity.createdAt,
              canonical: entity,
            ),
        ],
        total: total,
        limit: pageSize,
        offset: offset,
      ),
    );
  }

  @override
  Future<Result<UnifiedSearchResults>> searchAll({
    required String query,
    SearchFilters? filters,
    int limit = 20,
  }) async {
    allCalls++;
    throw StateError('searchAll() must never be used by Commerce Search');
  }

  @override
  Future<Result<UserSearchPage>> searchUsers({
    required String query,
    int page = 1,
    int pageSize = 20,
  }) async {
    userCalls++;
    throw StateError('searchUsers() must never be used by Commerce Search');
  }

  @override
  Future<Result<PostSearchPage>> searchPosts({
    required String query,
    int page = 1,
    int pageSize = 20,
  }) async {
    postCalls++;
    throw StateError('searchPosts() must never be used by Commerce Search');
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeForSaleRepository implements ForSaleRepository {
  final List<ForSale> items;
  _FakeForSaleRepository(this.items);

  @override
  Future<Result<List<ForSale>>> getForSales(GetForSalesParams params) async =>
      Result.success(items);

  @override
  Future<Result<CommercePromotionPage<ForSale>>> getForSaleMarketplacePage(
    GetForSalesParams params,
  ) async => Result.success(CommercePromotionPage<ForSale>(items: items));

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeAuctionRepository implements AuctionRepository {
  final List<Auction> items;
  _FakeAuctionRepository(this.items);

  @override
  Future<Result<List<Auction>>> getActiveAuctions({
    String? variety,
    double? minSize,
    double? maxSize,
    double? maxBid,
    int limit = 20,
    String? lastAuctionId,
  }) async => Result.success(items);

  @override
  Future<Result<CommercePromotionPage<Auction>>> getAuctionMarketplacePage({
    int limit = 20,
    String? cursor,
  }) async => Result.success(CommercePromotionPage<Auction>(items: items));

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

void main() {
  group('Domain isolation and per-domain filter state', () {
    test('For Sale search calls only For Sale; Auction only Auction', () async {
      final repo = _FakeSearchRepository(
        forSalePages: [
          _FsPage([_forSale('fs-1', 'FS 1')]),
        ],
        auctionPages: [
          _AuPage([_auction('au-1', 'AU 1')]),
        ],
      );
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);

      final fsProvider = commerceSearchProvider(CommerceSearchDomain.forSale);
      final auProvider = commerceSearchProvider(CommerceSearchDomain.auction);
      container.listen(fsProvider, (_, _) {});
      container.listen(auProvider, (_, _) {});

      await container.read(fsProvider.notifier).submitQuery('koi');
      expect(repo.forSaleCalls, 1);
      expect(repo.auctionCalls, 0);
      expect(repo.allCalls, 0);
      expect(repo.userCalls, 0);
      expect(repo.postCalls, 0);

      await container.read(auProvider.notifier).submitQuery('lelang');
      expect(repo.auctionCalls, 1);
      expect(repo.forSaleCalls, 1);
      expect(repo.allCalls, 0);
      expect(repo.userCalls, 0);
      expect(repo.postCalls, 0);
    });

    test('filters committed on one domain do not touch the other', () async {
      final repo = _FakeSearchRepository(
        forSalePages: [
          _FsPage([_forSale('fs-1', 'FS 1')]),
        ],
        auctionPages: [
          _AuPage([_auction('au-1', 'AU 1')]),
        ],
      );
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);

      final fsProvider = commerceSearchProvider(CommerceSearchDomain.forSale);
      final auProvider = commerceSearchProvider(CommerceSearchDomain.auction);
      container.listen(fsProvider, (_, _) {});
      container.listen(auProvider, (_, _) {});

      await container.read(fsProvider.notifier).submitQuery('koi');
      await container
          .read(fsProvider.notifier)
          .applyFilters(
            const SearchFilters(
              minPrice: 100000,
              maxPrice: 500000,
              varieties: ['Kohaku'],
            ),
          );

      expect(container.read(fsProvider).filters.minPrice, 100000);
      expect(container.read(fsProvider).filters.varieties, ['Kohaku']);

      await container.read(auProvider.notifier).submitQuery('lelang');

      expect(container.read(auProvider).filters.minPrice, isNull);
      expect(container.read(auProvider).filters.varieties, isEmpty);
      expect(repo.lastAuctionMin, isNull);
      expect(repo.lastAuctionVariety, isNull);
      expect(repo.lastForSaleMin, 100000);
      expect(repo.lastForSaleVariety, 'Kohaku');
    });
  });

  group('Pagination', () {
    test('filter change restarts at page one; load-more continues', () async {
      final repo = _FakeSearchRepository(
        forSalePages: [
          _FsPage([_forSale('fs-1', 'FS 1')], hasMore: true),
          _FsPage([_forSale('fs-2', 'FS 2')]),
        ],
      );
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);
      final provider = commerceSearchProvider(CommerceSearchDomain.forSale);
      container.listen(provider, (_, _) {});
      final notifier = container.read(provider.notifier);

      await notifier.submitQuery('koi');
      expect(container.read(provider).forSales.map((e) => e.forSaleId), [
        'fs-1',
      ]);
      expect(container.read(provider).canLoadMore, isTrue);
      expect(repo.lastForSaleCursor, isNull);

      await notifier.loadMore();
      expect(container.read(provider).forSales.map((e) => e.forSaleId), [
        'fs-1',
        'fs-2',
      ]);
      expect(repo.lastForSaleCursor, 'fs-cursor-1');
      expect(container.read(provider).canLoadMore, isFalse);

      await notifier.applyFilters(const SearchFilters(minPrice: 10));
      expect(repo.lastForSaleCursor, isNull, reason: 'filter restarts page 1');
      expect(container.read(provider).forSales.map((e) => e.forSaleId), [
        'fs-1',
      ]);
    });

    test('auction continuation requests the next offset page', () async {
      final repo = _FakeSearchRepository(
        auctionPages: [
          _AuPage([_auction('au-1', 'AU 1')], hasMore: true),
          _AuPage([_auction('au-2', 'AU 2')]),
        ],
      );
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);
      final provider = commerceSearchProvider(CommerceSearchDomain.auction);
      container.listen(provider, (_, _) {});
      final notifier = container.read(provider.notifier);

      await notifier.submitQuery('lelang');
      expect(repo.lastAuctionPage, 1);
      expect(container.read(provider).auctions.map((e) => e.id), ['au-1']);

      await notifier.loadMore();
      expect(repo.lastAuctionPage, 2);
      expect(container.read(provider).auctions.map((e) => e.id), [
        'au-1',
        'au-2',
      ]);
    });
  });

  group('Popular variety chip', () {
    test('applies an exact variety filter on the active domain only', () async {
      final repo = _FakeSearchRepository(
        forSalePages: [
          _FsPage([_forSale('fs-1', 'FS 1')]),
        ],
      );
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);
      final provider = commerceSearchProvider(CommerceSearchDomain.forSale);
      container.listen(provider, (_, _) {});

      await container.read(provider.notifier).applyVarietyChip('Shiro Utsuri');

      final state = container.read(provider);
      expect(state.filters.varieties, ['Shiro Utsuri']);
      expect(state.query, 'Shiro Utsuri');
      expect(repo.lastForSaleVariety, 'Shiro Utsuri');
      expect(repo.lastForSaleQuery, 'Shiro Utsuri');
      expect(repo.auctionCalls, 0);
      expect(repo.allCalls, 0);
    });
  });

  group('Suggestion state contract (A3-1)', () {
    test('For Sale suggestion preserves staged filters', () async {
      final repo = _FakeSearchRepository(
        forSalePages: [
          _FsPage([_forSale('fs-1', 'FS 1')]),
        ],
      );
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);
      final provider = commerceSearchProvider(CommerceSearchDomain.forSale);
      container.listen(provider, (_, _) {});

      // Stage filters with no active query: no request, filters kept.
      await container
          .read(provider.notifier)
          .applyFilters(
            const SearchFilters(minPrice: 100000, varieties: ['Sanke']),
          );
      expect(repo.forSaleCalls, 0);

      // Suggestion-tap equivalent: only the query is replaced.
      await container.read(provider.notifier).submitQuery('Kohaku');

      expect(repo.forSaleCalls, 1);
      expect(repo.lastForSaleQuery, 'Kohaku');
      expect(repo.lastForSaleMin, 100000);
      expect(repo.lastForSaleVariety, 'Sanke');
      expect(container.read(provider).filters.minPrice, 100000);
      expect(container.read(provider).filters.varieties, ['Sanke']);
      expect(repo.allCalls, 0);
      expect(repo.auctionCalls, 0);
    });

    test('Auction suggestion preserves sort and filters', () async {
      final repo = _FakeSearchRepository(
        auctionPages: [
          _AuPage([_auction('au-1', 'AU 1')]),
        ],
      );
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);
      final provider = commerceSearchProvider(CommerceSearchDomain.auction);
      container.listen(provider, (_, _) {});
      final notifier = container.read(provider.notifier);

      await notifier.changeSort(CommerceAuctionSort.endingSoon);
      await notifier.applyFilters(const SearchFilters(minPrice: 50000));
      expect(repo.auctionCalls, 0);

      await notifier.submitQuery('Kohaku');

      expect(repo.auctionCalls, 1);
      expect(repo.lastAuctionQuery, 'Kohaku');
      expect(repo.lastAuctionMin, 50000);
      expect(repo.lastAuctionSortBy, 'end_at');
      expect(repo.lastAuctionSortDir, 'asc');
      expect(
        container.read(provider).auctionSort,
        CommerceAuctionSort.endingSoon,
      );
      expect(repo.allCalls, 0);
      expect(repo.forSaleCalls, 0);
    });

    test('short query fallback returns to browse without a request', () async {
      final repo = _FakeSearchRepository(
        forSalePages: [
          _FsPage([_forSale('fs-1', 'FS 1')]),
        ],
      );
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);
      final provider = commerceSearchProvider(CommerceSearchDomain.forSale);
      container.listen(provider, (_, _) {});
      final notifier = container.read(provider.notifier);

      await notifier.submitQuery('Kohaku');
      expect(repo.forSaleCalls, 1);
      expect(container.read(provider).isActive, isTrue);

      // Deliberate fallback (established submitQuery contract): a query
      // below the 2-char minimum clears results and returns to browse.
      await notifier.submitQuery('x');

      expect(repo.forSaleCalls, 1);
      expect(container.read(provider).isActive, isFalse);
      expect(container.read(provider).forSales, isEmpty);
      expect(repo.allCalls, 0);
    });
  });

  group('Marketplace widget', () {
    Future<Widget> buildApp(_FakeSearchRepository searchRepo) async {
      final router = GoRouter(
        initialLocation: '/marketplace',
        routes: [
          GoRoute(
            path: '/marketplace',
            builder: (_, _) =>
                const Scaffold(body: MarketplaceScreen(initialTab: 0)),
          ),
          GoRoute(
            path: '/for-sale/:id',
            builder: (_, _) => const Scaffold(body: Text('FOR SALE DETAIL')),
          ),
          GoRoute(
            path: '/auction/:id',
            builder: (_, _) => const Scaffold(body: Text('AUCTION DETAIL')),
          ),
          GoRoute(
            path: '/search',
            builder: (_, state) => Scaffold(
              body: Text('GLOBAL SEARCH: ${state.uri.queryParameters['q']}'),
            ),
          ),
        ],
      );
      return ProviderScope(
        overrides: [
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          forSaleRepositoryProvider.overrideWithValue(
            _FakeForSaleRepository([_forSale('browse-fs', 'BROWSE FS')]),
          ),
          auctionRepositoryProvider.overrideWithValue(
            _FakeAuctionRepository([_auction('browse-au', 'BROWSE AU')]),
          ),
          searchRepositoryProvider.overrideWithValue(searchRepo),
        ],
        child: MaterialApp.router(
          routerConfig: router,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
        ),
      );
    }

    Future<void> submit(WidgetTester tester, String key, String query) async {
      final field = find.byKey(ValueKey(key));
      await tester.enterText(field, query);
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pumpAndSettle();
    }

    testWidgets('renders canonical cards and clears back to browse', (
      tester,
    ) async {
      await tester.binding.setSurfaceSize(const Size(1080, 2400));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final repo = _FakeSearchRepository(
        forSalePages: [
          _FsPage([_forSale('search-fs', 'SEARCH FS')]),
        ],
      );
      await tester.pumpWidget(await buildApp(repo));
      await tester.pumpAndSettle();

      expect(find.text('BROWSE FS'), findsOneWidget);
      expect(find.byType(ForSaleCard), findsOneWidget);

      await submit(tester, 'marketplaceSearchField-forSale', 'koi');

      expect(find.text('SEARCH FS'), findsOneWidget);
      expect(find.text('BROWSE FS'), findsNothing);
      expect(find.byType(ForSaleCard), findsOneWidget);
      expect(repo.auctionCalls, 0);

      // Clear the query via the search bar's clear affordance.
      final clear = find.descendant(
        of: find.byKey(const ValueKey('marketplaceSearchField-forSale')),
        matching: find.byIcon(Icons.clear),
      );
      await tester.tap(clear);
      await tester.pumpAndSettle();

      expect(find.text('BROWSE FS'), findsOneWidget);
      expect(find.text('SEARCH FS'), findsNothing);
    });

    testWidgets('auction tab searches only the auction domain', (tester) async {
      await tester.binding.setSurfaceSize(const Size(1080, 2400));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final repo = _FakeSearchRepository(
        auctionPages: [
          _AuPage([_auction('search-au', 'SEARCH AU')]),
        ],
      );
      await tester.pumpWidget(await buildApp(repo));
      await tester.pumpAndSettle();

      await tester.tap(find.widgetWithText(Tab, 'Auction'));
      await tester.pumpAndSettle();
      expect(find.text('BROWSE AU'), findsOneWidget);

      await submit(tester, 'marketplaceSearchField-auction', 'lelang');

      expect(find.text('SEARCH AU'), findsOneWidget);
      expect(find.byType(AuctionCard), findsOneWidget);
      expect(repo.forSaleCalls, 0);
      expect(repo.allCalls, 0);
      expect(repo.userCalls, 0);
      expect(repo.postCalls, 0);
    });

    testWidgets('switching tabs preserves the other domain search context', (
      tester,
    ) async {
      await tester.binding.setSurfaceSize(const Size(1080, 2400));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final repo = _FakeSearchRepository(
        forSalePages: [
          _FsPage([_forSale('search-fs', 'SEARCH FS')]),
        ],
      );
      await tester.pumpWidget(await buildApp(repo));
      await tester.pumpAndSettle();

      await submit(tester, 'marketplaceSearchField-forSale', 'koi');
      expect(find.text('SEARCH FS'), findsOneWidget);

      await tester.tap(
        find.byKey(const ValueKey('marketplaceSearchField-forSale')),
      );
      await tester.pumpAndSettle();
      expect(
        find.byKey(const ValueKey('commerceSearchSuggestion-Kohaku')),
        findsOneWidget,
      );

      await tester.tap(find.widgetWithText(Tab, 'Auction'));
      await tester.pumpAndSettle();
      expect(
        find.byKey(const ValueKey('commerceSearchSuggestion-Kohaku')),
        findsNothing,
      );
      expect(find.text('BROWSE AU'), findsOneWidget);

      await tester.tap(find.widgetWithText(Tab, 'For Sale'));
      await tester.pumpAndSettle();
      expect(find.text('SEARCH FS'), findsOneWidget);
      expect(repo.auctionCalls, 0);
    });

    testWidgets('suggestions appear only while Commerce Search is focused', (
      tester,
    ) async {
      await tester.binding.setSurfaceSize(const Size(1080, 2400));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final repo = _FakeSearchRepository();
      await tester.pumpWidget(await buildApp(repo));
      await tester.pumpAndSettle();

      final searchField = find.byKey(
        const ValueKey('marketplaceSearchField-forSale'),
      );
      expect(
        tester.getTopLeft(searchField).dy,
        greaterThan(tester.getBottomRight(find.byType(TabBar)).dy),
      );

      expect(
        find.byKey(const ValueKey('commerceSearchSuggestion-Kohaku')),
        findsNothing,
      );
      await tester.tap(
        find.byKey(const ValueKey('marketplaceSearchField-forSale')),
      );
      await tester.pumpAndSettle();

      expect(
        find.byKey(const ValueKey('commerceSearchSuggestion-Kohaku')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey('commerceSearchSuggestion-Sanke')),
        findsOneWidget,
      );
      expect(
        tester
            .getSize(
              find.byKey(const ValueKey('commerceSearchSuggestion-Kohaku')),
            )
            .height,
        lessThanOrEqualTo(40),
      );
      expect(
        find.byKey(const ValueKey('commerceVarietyChip-Kohaku')),
        findsNothing,
      );
      expect(repo.forSaleCalls, 0);

      await tester.tap(find.byKey(const ValueKey('marketplaceFilterButton')));
      await tester.pumpAndSettle();
      expect(
        find.byKey(const ValueKey('commerceSearchSuggestion-Kohaku')),
        findsNothing,
      );
    });

    testWidgets(
      'For Sale suggestion submits an inline For Sale commerce search',
      (tester) async {
        await tester.binding.setSurfaceSize(const Size(1080, 2400));
        addTearDown(() => tester.binding.setSurfaceSize(null));
        final repo = _FakeSearchRepository(
          forSalePages: [
            _FsPage([_forSale('search-fs', 'SEARCH FS')]),
          ],
        );
        await tester.pumpWidget(await buildApp(repo));
        await tester.pumpAndSettle();

        await tester.tap(
          find.byKey(const ValueKey('marketplaceSearchField-forSale')),
        );
        await tester.pumpAndSettle();
        await tester.tap(
          find.byKey(const ValueKey('commerceSearchSuggestion-Kohaku')),
        );
        await tester.pumpAndSettle();

        // A3-1: stays in Commerce Search — no Global Search navigation.
        expect(find.text('GLOBAL SEARCH: Kohaku'), findsNothing);
        expect(find.text('SEARCH FS'), findsOneWidget);
        expect(find.byType(ForSaleCard), findsOneWidget);
        expect(repo.lastForSaleQuery, 'Kohaku');
        expect(repo.forSaleCalls, 1);
        expect(repo.auctionCalls, 0);
        expect(repo.allCalls, 0);
        expect(repo.userCalls, 0);
        expect(repo.postCalls, 0);
      },
    );

    testWidgets(
      'Auction suggestion submits an inline Auction commerce search',
      (tester) async {
        await tester.binding.setSurfaceSize(const Size(1080, 2400));
        addTearDown(() => tester.binding.setSurfaceSize(null));
        final repo = _FakeSearchRepository(
          auctionPages: [
            _AuPage([_auction('search-au', 'SEARCH AU')]),
          ],
        );
        await tester.pumpWidget(await buildApp(repo));
        await tester.pumpAndSettle();

        await tester.tap(find.widgetWithText(Tab, 'Auction'));
        await tester.pumpAndSettle();
        await tester.tap(
          find.byKey(const ValueKey('marketplaceSearchField-auction')),
        );
        await tester.pumpAndSettle();
        await tester.tap(
          find.byKey(const ValueKey('commerceSearchSuggestion-Kohaku')),
        );
        await tester.pumpAndSettle();

        // A3-1: stays on the Auction commerce domain — never Global Search.
        expect(find.text('GLOBAL SEARCH: Kohaku'), findsNothing);
        expect(find.text('SEARCH AU'), findsOneWidget);
        expect(find.byType(AuctionCard), findsOneWidget);
        expect(repo.lastAuctionQuery, 'Kohaku');
        expect(repo.auctionCalls, 1);
        expect(repo.forSaleCalls, 0);
        expect(repo.allCalls, 0);
        expect(repo.userCalls, 0);
        expect(repo.postCalls, 0);
      },
    );

    testWidgets(
      'repeated suggestion selection runs the latest query, never stale state',
      (tester) async {
        await tester.binding.setSurfaceSize(const Size(1080, 2400));
        addTearDown(() => tester.binding.setSurfaceSize(null));
        final repo = _FakeSearchRepository(
          forSalePages: [
            _FsPage([_forSale('search-fs', 'SEARCH FS')]),
          ],
        );
        await tester.pumpWidget(await buildApp(repo));
        await tester.pumpAndSettle();

        final field = find.byKey(
          const ValueKey('marketplaceSearchField-forSale'),
        );
        await tester.tap(field);
        await tester.pumpAndSettle();
        await tester.tap(
          find.byKey(const ValueKey('commerceSearchSuggestion-Kohaku')),
        );
        await tester.pumpAndSettle();
        expect(repo.lastForSaleQuery, 'Kohaku');
        expect(repo.forSaleCalls, 1);

        // Suggestions hide on unfocus; refocus and pick another suggestion.
        await tester.tap(field);
        await tester.pumpAndSettle();
        await tester.tap(
          find.byKey(const ValueKey('commerceSearchSuggestion-Sanke')),
        );
        await tester.pumpAndSettle();

        expect(repo.lastForSaleQuery, 'Sanke');
        expect(repo.forSaleCalls, 2);
        expect(find.text('GLOBAL SEARCH: Sanke'), findsNothing);
        expect(find.text('SEARCH FS'), findsOneWidget);
        expect(find.byType(ForSaleCard), findsOneWidget);
      },
    );

    testWidgets(
      'suggestion search context survives tab switches back to For Sale',
      (tester) async {
        await tester.binding.setSurfaceSize(const Size(1080, 2400));
        addTearDown(() => tester.binding.setSurfaceSize(null));
        final repo = _FakeSearchRepository(
          forSalePages: [
            _FsPage([_forSale('search-fs', 'SEARCH FS')]),
          ],
        );
        await tester.pumpWidget(await buildApp(repo));
        await tester.pumpAndSettle();

        await tester.tap(
          find.byKey(const ValueKey('marketplaceSearchField-forSale')),
        );
        await tester.pumpAndSettle();
        await tester.tap(
          find.byKey(const ValueKey('commerceSearchSuggestion-Kohaku')),
        );
        await tester.pumpAndSettle();
        expect(find.text('SEARCH FS'), findsOneWidget);

        await tester.tap(find.widgetWithText(Tab, 'Auction'));
        await tester.pumpAndSettle();
        expect(find.text('BROWSE AU'), findsOneWidget);

        await tester.tap(find.widgetWithText(Tab, 'For Sale'));
        await tester.pumpAndSettle();
        expect(find.text('SEARCH FS'), findsOneWidget);
        expect(find.text('GLOBAL SEARCH: Kohaku'), findsNothing);
        expect(repo.forSaleCalls, 1);
        expect(repo.auctionCalls, 0);
      },
    );

    testWidgets('focused suggestions fit above keyboard during list scroll', (
      tester,
    ) async {
      await tester.binding.setSurfaceSize(const Size(390, 844));
      tester.view.viewInsets = const FakeViewPadding(bottom: 300);
      addTearDown(() {
        tester.view.resetViewInsets();
        tester.binding.setSurfaceSize(null);
      });

      await tester.pumpWidget(await buildApp(_FakeSearchRepository()));
      await tester.pumpAndSettle();
      await tester.tap(
        find.byKey(const ValueKey('marketplaceSearchField-forSale')),
      );
      await tester.pumpAndSettle();

      expect(tester.takeException(), isNull);
      expect(
        find.byKey(const ValueKey('commerceSearchSuggestion-Kohaku')),
        findsOneWidget,
      );

      await tester.drag(
        find.byType(CustomScrollView).last,
        const Offset(0, -120),
      );
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(
        find.byKey(const ValueKey('commerceSearchSuggestion-Kohaku')),
        findsNothing,
      );
    });

    testWidgets('Commerce background uses the scaffold background token', (
      tester,
    ) async {
      await tester.binding.setSurfaceSize(const Size(1080, 2400));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      await tester.pumpWidget(await buildApp(_FakeSearchRepository()));
      await tester.pumpAndSettle();

      final material = tester.widget<Material>(
        find
            .descendant(
              of: find.byType(MarketplaceScreen),
              matching: find.byType(Material),
            )
            .first,
      );
      final context = tester.element(find.byType(MarketplaceScreen));
      expect(material.color, Theme.of(context).scaffoldBackgroundColor);
    });
  });
}
