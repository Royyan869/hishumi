// STAGE 3 — Auction Search Sort behavior lock.
//
// Proves:
//   - The three owner-approved options send EXACT `sort` + `sort_dir` pairs;
//     `end_at` is ALWAYS `asc` (never the backend `desc` default).
//   - Both parameters are always sent explicitly; Global Search's default
//     request is byte-identical to the backend defaults (relevance/desc).
//   - For Sale Search never sends a sort parameter.
//   - Sort state is independent per domain; For Sale cannot sort.
//   - A sort change restarts at page one; load-more forwards the same sort.
//   - New query / filters preserve sort; clearFilters does not drop sort.
//   - Auction Browse keeps the backend order (client-side `endTime` re-sort is
//     gone).

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/providers/core_providers.dart'
    show loggerServiceProvider;
import 'package:hishumi/domains/commerce/catalog/auction/data/auction_providers.dart'
    show auctionRepositoryProvider;
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/repositories/auction_repository.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart'
    show marketplaceAuctionsProvider;
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/repositories/for_sale_repository.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart'
    show forSaleRepositoryProvider;
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';
import 'package:hishumi/features/marketplace/marketplace.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/repositories/search_repository.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/services/logger_service.dart';

Auction _auction(String id, {DateTime? endTime}) {
  final now = DateTime.utc(2026, 6, 9);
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
    endTime: endTime ?? now.add(const Duration(days: 3)),
    status: AuctionStatus.active,
    createdAt: now,
  );
}

// ---------------------------------------------------------------------------
// API-level: exact query parameters (SearchApiService → ApiClient).
// ---------------------------------------------------------------------------

class _RecordingApiClient extends Fake implements ApiClient {
  final List<Map<String, dynamic>> calls = [];

  Map<String, dynamic>? lastQueryFor(String path) {
    final matches = calls.where((c) => c['path'] == path);
    return matches.isEmpty ? null : matches.last['query'] as Map<String, dynamic>;
  }

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    calls.add({'path': path, 'query': queryParameters});
    final Map<String, dynamic> data;
    if (path == '/search/auctions') {
      data = {'query': '', 'auctions': [], 'total': 0, 'limit': 20, 'offset': 0};
    } else if (path == '/search/for-sale') {
      data = {'for_sales': [], 'next_cursor': null, 'has_more': false};
    } else {
      data = {};
    }
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      statusCode: 200,
      data: {'data': data} as T,
    );
  }
}

// ---------------------------------------------------------------------------
// Controller-level: sort captured at the repository boundary.
// ---------------------------------------------------------------------------

class _SortRecordingRepository extends Fake implements SearchRepository {
  final List<String> auctionSortPairs = [];
  final List<int> auctionPages = [];
  final List<String> forSaleQueries = [];
  bool auctionHasMore = false;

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
    forSaleQueries.add(query);
    return Result.success(
      const ForSaleSearchPage(items: [], nextCursor: null, hasMore: false),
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
    auctionSortPairs.add('$sortBy|$sortDir');
    auctionPages.add(page);
    final offset = (page - 1) * pageSize;
    final total = auctionHasMore ? offset + 2 : offset + 1;
    return Result.success(
      AuctionSearchPage(
        items: [
          AuctionSearchResult(
            id: 'au-$page',
            sellerId: 'seller-1',
            productId: 'p-$page',
            title: 'AU $page',
            description: '',
            startPrice: 100000,
            currentBid: 150000,
            startAt: DateTime.utc(2026, 1, 1),
            endAt: DateTime.utc(2026, 1, 10),
            status: 'active',
            bidCount: 0,
            createdAt: DateTime.utc(2026, 1, 1),
            canonical: _auction('au-$page'),
          ),
        ],
        total: total,
        limit: pageSize,
        offset: offset,
      ),
    );
  }
}

class _FakeForSaleRepository implements ForSaleRepository {
  @override
  Future<Result<List<ForSale>>> getForSales(GetForSalesParams params) async =>
      Result.success(const []);

  @override
  Future<Result<CommercePromotionPage<ForSale>>> getForSaleMarketplacePage(
    GetForSalesParams params,
  ) async => Result.success(const CommercePromotionPage<ForSale>(items: []));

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
  group('Auction Search request contract', () {
    test('ending soon sends sort=end_at with sort_dir=asc (never the default)',
        () async {
      final client = _RecordingApiClient();
      final api = SearchApiService(client);

      await api.searchAuctions(
        query: 'koi',
        sortBy: 'end_at',
        sortDir: 'asc',
      );

      final q = client.lastQueryFor('/search/auctions')!;
      expect(q['sort'], 'end_at');
      expect(q['sort_dir'], 'asc');
    });

    test('newest sends sort=created_at, sort_dir=desc', () async {
      final client = _RecordingApiClient();
      final api = SearchApiService(client);

      await api.searchAuctions(
        query: 'koi',
        sortBy: 'created_at',
        sortDir: 'desc',
      );

      final q = client.lastQueryFor('/search/auctions')!;
      expect(q['sort'], 'created_at');
      expect(q['sort_dir'], 'desc');
    });

    test('default request sends explicit relevance/desc (Global Search unchanged)',
        () async {
      final client = _RecordingApiClient();
      final api = SearchApiService(client);

      await api.searchAuctions(query: 'koi');

      final q = client.lastQueryFor('/search/auctions')!;
      // Both keys are now always present; values equal the backend defaults,
      // so Global Search behavior is identical.
      expect(q['sort'], 'relevance');
      expect(q['sort_dir'], 'desc');
    });

    test('For Sale search never sends sort or sort_dir', () async {
      final client = _RecordingApiClient();
      final api = SearchApiService(client);

      await api.searchForSale(query: 'koi');

      final q = client.lastQueryFor('/search/for-sale')!;
      expect(q.containsKey('sort'), isFalse);
      expect(q.containsKey('sort_dir'), isFalse);
    });
  });

  group('Controller sort state', () {
    ProviderContainer makeContainer(_SortRecordingRepository repo) {
      final container = ProviderContainer(
        overrides: [searchRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);
      return container;
    }

    test('each option maps to its exact sort pair', () async {
      final repo = _SortRecordingRepository();
      final container = makeContainer(repo);
      final au = commerceSearchProvider(CommerceSearchDomain.auction);
      container.listen(au, (_, _) {});
      final notifier = container.read(au.notifier);

      await notifier.submitQuery('koi'); // default relevance|desc
      await notifier.changeSort(CommerceAuctionSort.newest);
      await notifier.changeSort(CommerceAuctionSort.endingSoon);
      await notifier.changeSort(CommerceAuctionSort.relevance);

      expect(container.read(au).auctionSort, CommerceAuctionSort.relevance);
      expect(repo.auctionSortPairs, [
        'relevance|desc',
        'created_at|desc',
        'end_at|asc',
        'relevance|desc',
      ]);
    });

    test('sort change restarts at page one', () async {
      final repo = _SortRecordingRepository()..auctionHasMore = true;
      final container = makeContainer(repo);
      final au = commerceSearchProvider(CommerceSearchDomain.auction);
      container.listen(au, (_, _) {});
      final notifier = container.read(au.notifier);

      await notifier.submitQuery('koi');
      await notifier.loadMore();
      expect(repo.auctionPages, [1, 2]);

      await notifier.changeSort(CommerceAuctionSort.endingSoon);
      expect(repo.auctionPages.last, 1, reason: 'sort change restarts page 1');
      expect(repo.auctionSortPairs.last, 'end_at|asc');
    });

    test('load-more forwards the same sort', () async {
      final repo = _SortRecordingRepository()..auctionHasMore = true;
      final container = makeContainer(repo);
      final au = commerceSearchProvider(CommerceSearchDomain.auction);
      container.listen(au, (_, _) {});
      final notifier = container.read(au.notifier);

      await notifier.submitQuery('koi');
      await notifier.changeSort(CommerceAuctionSort.endingSoon);
      await notifier.loadMore();

      expect(repo.auctionPages.last, 2);
      expect(repo.auctionSortPairs.last, 'end_at|asc');
    });

    test('new query preserves sort', () async {
      final repo = _SortRecordingRepository();
      final container = makeContainer(repo);
      final au = commerceSearchProvider(CommerceSearchDomain.auction);
      container.listen(au, (_, _) {});
      final notifier = container.read(au.notifier);

      await notifier.changeSort(CommerceAuctionSort.newest); // staged, no query
      await notifier.submitQuery('koi');

      expect(container.read(au).auctionSort, CommerceAuctionSort.newest);
      expect(repo.auctionSortPairs.last, 'created_at|desc');
    });

    test('applying filters preserves sort', () async {
      final repo = _SortRecordingRepository();
      final container = makeContainer(repo);
      final au = commerceSearchProvider(CommerceSearchDomain.auction);
      container.listen(au, (_, _) {});
      final notifier = container.read(au.notifier);

      await notifier.submitQuery('koi');
      await notifier.changeSort(CommerceAuctionSort.endingSoon);
      await notifier.applyFilters(const SearchFilters(minPrice: 10));

      expect(container.read(au).auctionSort, CommerceAuctionSort.endingSoon);
      expect(repo.auctionSortPairs.last, 'end_at|asc');
    });

    test('clearFilters does not drop sort', () async {
      final repo = _SortRecordingRepository();
      final container = makeContainer(repo);
      final au = commerceSearchProvider(CommerceSearchDomain.auction);
      container.listen(au, (_, _) {});
      final notifier = container.read(au.notifier);

      await notifier.submitQuery('koi');
      await notifier.changeSort(CommerceAuctionSort.endingSoon);
      await notifier.applyFilters(const SearchFilters(minPrice: 10));
      await notifier.clearFilters();

      expect(container.read(au).auctionSort, CommerceAuctionSort.endingSoon);
      expect(container.read(au).filters.hasFilters, isFalse);
      expect(repo.auctionSortPairs.last, 'end_at|asc');
    });

    test('sort is isolated per domain; For Sale cannot sort', () async {
      final repo = _SortRecordingRepository();
      final container = makeContainer(repo);
      final fs = commerceSearchProvider(CommerceSearchDomain.forSale);
      final au = commerceSearchProvider(CommerceSearchDomain.auction);
      container.listen(fs, (_, _) {});
      container.listen(au, (_, _) {});

      await container.read(au.notifier).submitQuery('koi');
      await container.read(au.notifier).changeSort(
        CommerceAuctionSort.endingSoon,
      );
      await container.read(fs.notifier).submitQuery('koi');
      // For Sale ignores sort entirely (no-op).
      await container.read(fs.notifier).changeSort(
        CommerceAuctionSort.newest,
      );

      expect(
        container.read(au).auctionSort,
        CommerceAuctionSort.endingSoon,
      );
      expect(
        container.read(fs).auctionSort,
        CommerceAuctionSort.relevance,
        reason: 'For Sale has no sort surface; it never changes',
      );
      expect(repo.forSaleQueries, ['koi']);
      expect(repo.auctionSortPairs.last, 'end_at|asc');
    });
  });

  group('Auction Browse ordering', () {
    test('keeps backend order instead of client endTime re-sort', () async {
      // Both end in the future (the browse provider drops rows whose end time
      // is already more than 5 minutes past). Backend order is created_at DESC:
      // the FIRST row ends LATER. A client `endTime` re-sort would hoist the
      // second row to index 0 — this test proves that re-sort is gone.
      final newestCreated = _auction(
        'newest-created',
        endTime: DateTime.utc(2027, 12, 30),
      );
      final oldestCreated = _auction(
        'oldest-created',
        endTime: DateTime.utc(2027, 12, 1),
      );

      final container = ProviderContainer(
        overrides: [
          auctionRepositoryProvider.overrideWithValue(
            _FakeAuctionRepository([newestCreated, oldestCreated]),
          ),
        ],
      );
      addTearDown(container.dispose);

      final auctions = await container.read(marketplaceAuctionsProvider.future);

      expect(
        auctions.map((a) => a.id),
        ['newest-created', 'oldest-created'],
        reason: 'backend order is preserved verbatim; no endTime re-sort',
      );
    });
  });

  group('Marketplace widget sort control', () {
    Future<void> pumpAuctionMarketplace(
      WidgetTester tester,
      _SortRecordingRepository repo,
    ) async {
      await tester.binding.setSurfaceSize(const Size(1080, 2400));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final router = GoRouter(
        initialLocation: '/marketplace',
        routes: [
          GoRoute(
            path: '/marketplace',
            builder: (_, _) =>
                const Scaffold(body: MarketplaceScreen(initialTab: 1)),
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
              _FakeAuctionRepository(const []),
            ),
            searchRepositoryProvider.overrideWithValue(repo),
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

    testWidgets('hidden before a query, visible after, sends chosen sort', (
      tester,
    ) async {
      final repo = _SortRecordingRepository();
      await pumpAuctionMarketplace(tester, repo);

      // No active query -> no sort control.
      expect(
        find.byKey(const ValueKey('commerceAuctionSort-relevance')),
        findsNothing,
      );

      final field = find.byKey(const ValueKey('marketplaceSearchField-auction'));
      await tester.enterText(field, 'lelang');
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pumpAndSettle();

      expect(
        find.byKey(const ValueKey('commerceAuctionSort-relevance')),
        findsOneWidget,
      );
      expect(find.text('Paling relevan'), findsOneWidget);
      expect(find.text('Terbaru'), findsOneWidget);
      expect(find.text('Segera berakhir'), findsOneWidget);

      await tester.tap(
        find.byKey(const ValueKey('commerceAuctionSort-endingSoon')),
      );
      await tester.pumpAndSettle();

      expect(repo.auctionSortPairs.last, 'end_at|asc');
    });
  });
}
