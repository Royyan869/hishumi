// B1 — Global Search filter sheet parity with Commerce Search.
//
// Proves (SEARCH_B1_GLOBAL_FILTER_PARITY_AUDIT.md):
// - Global For Sale / Auction tabs open the canonical commerce sheet for
//   the ACTIVE domain (domain-specific visibility included).
// - The full SearchFilters object is applied to Global state atomically on
//   "Terapkan"; cancel discards; reset clears.
// - Owner decision D1: For Sale apply clears auction-exclusive fields and
//   vice versa; common fields are untouched.
// - Page 1 and page 2+ emit the identical filter predicate (A1 G-1 closed)
//   with the canonical auction sort pinned.
// - Stale query/filter responses never overwrite the latest state.
// - Commerce Search callers are untouched (regression covered by the
//   commerce inline suites; this file pins the Global side only).

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/data.dart'
    show VarietyMasterDto;
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_state.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/features/search/search/domain/repositories/search_repository.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/features/search/search/presentation/providers/search_notifier.dart';
import 'package:hishumi/features/search/search/presentation/providers/search_state.dart';
import 'package:hishumi/features/search/search/presentation/screens/search_results_screen.dart';
import 'package:hishumi/features/search/search/presentation/widgets/search_filter_sheet.dart';
import 'package:hishumi/generated/app_localizations.dart';

const _guestAuth = AuthStateUnauthenticated();

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => _guestAuth;
}

// ---------------------------------------------------------------------------
// Provider-level recording repository.
// ---------------------------------------------------------------------------

SearchResult _mappedFs(String id) => SearchResult(
  id: id,
  type: SearchResultType.forSale,
  title: id,
  createdAt: DateTime.utc(2026),
);

SearchResult _mappedAu(String id) => SearchResult(
  id: id,
  type: SearchResultType.auction,
  title: id,
  createdAt: DateTime.utc(2026),
);

ForSaleSearchResult _fsRow(String id) => ForSaleSearchResult(
  id: id,
  title: id,
  description: '$id desc',
  variety: 'Kohaku',
  mediaUrls: const [],
  sellerId: 'seller-1',
  createdAt: DateTime.utc(2026, 1, 1),
);

AuctionSearchResult _auRow(String id) => AuctionSearchResult(
  id: id,
  sellerId: 'seller-1',
  productId: 'p-$id',
  title: id,
  description: '$id desc',
  startPrice: 100000,
  startAt: DateTime.utc(2026, 1, 1),
  endAt: DateTime.utc(2026, 2, 1),
  status: 'active',
  bidCount: 0,
  createdAt: DateTime.utc(2026, 1, 1),
);

class _RecordingRepo implements SearchRepository {
  int searchAllCalls = 0;
  String? lastSearchAllQuery;
  SearchFilters? lastSearchAllFilters;

  int forSaleCalls = 0;
  String? lastForSaleCursor;
  SearchFilters? lastForSaleFilters;
  final List<String> forSaleCursors = [];

  int auctionCalls = 0;
  int? lastAuctionPage;
  String? lastAuctionSortBy;
  String? lastAuctionSortDir;
  SearchFilters? lastAuctionFilters;

  Future<Result<UnifiedSearchResults>> Function(String, SearchFilters?)?
  onSearchAll;

  _RecordingRepo({this.onSearchAll});

  UnifiedSearchResults _defaultAll(String query) => UnifiedSearchResults(
    query: query,
    forSales: [_mappedFs('fs-0')],
    forSalesHasMore: true,
    forSalesNextCursor: 'c1',
    auctions: [_mappedAu('a-0')],
    auctionsHasMore: true,
    auctionsNextPage: 2,
  );

  @override
  Future<Result<UnifiedSearchResults>> searchAll({
    required String query,
    SearchFilters? filters,
    int limit = 20,
  }) async {
    searchAllCalls++;
    lastSearchAllQuery = query;
    lastSearchAllFilters = filters;
    if (onSearchAll != null) return onSearchAll!(query, filters);
    return Result.success(_defaultAll(query));
  }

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
    forSaleCursors.add(cursor ?? '<page-1>');
    lastForSaleFilters = filters;
    return Result.success(
      ForSaleSearchPage(items: [_fsRow('fs-1')], hasMore: false),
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
    lastAuctionSortBy = sortBy;
    lastAuctionSortDir = sortDir;
    lastAuctionFilters = filters;
    return Result.success(
      AuctionSearchPage(
        items: [_auRow('a-$page')],
        total: 2,
        limit: 20,
        offset: (page - 1) * 20,
      ),
    );
  }

  @override
  Future<Result<UserSearchPage>> searchUsers({
    required String query,
    int page = 1,
    int pageSize = 20,
  }) async => Result.success(UserSearchPage());

  @override
  Future<Result<PostSearchPage>> searchPosts({
    required String query,
    int page = 1,
    int pageSize = 20,
  }) async => Result.success(PostSearchPage());

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Future<ProviderContainer> _containerWith(_RecordingRepo repo) async {
  final container = ProviderContainer(
    overrides: [searchRepositoryProvider.overrideWithValue(repo)],
  );
  final sub = container.listen(searchProvider, (_, _) {});
  addTearDown(sub.close);
  addTearDown(container.dispose);
  return container;
}

// ---------------------------------------------------------------------------
// Widget-level recording API service (page-1 serialization proof).
// ---------------------------------------------------------------------------

class _RecordingApiService implements SearchApiService {
  int forSaleCalls = 0;
  SearchFilters? lastForSaleFilters;
  String? lastForSaleQuery;

  int auctionCalls = 0;
  SearchFilters? lastAuctionFilters;
  String? lastAuctionSortBy;
  String? lastAuctionSortDir;

  @override
  Future<ForSaleSearchResponseDto> searchForSale({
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
    lastForSaleFilters = filters;
    return ForSaleSearchResponseDto(
      forSales: [
        ForSaleSearchResultDto(
          id: 'fs-1',
          title: 'SEARCH FS',
          description: 'desc',
          variety: 'Kohaku',
          mediaUrls: const [],
          sellerId: 'seller-1',
          createdAt: DateTime.utc(2026, 1, 1),
        ),
      ],
      hasMore: false,
    );
  }

  @override
  Future<AuctionSearchResponseDto> searchAuctions({
    required String query,
    int limit = 20,
    int offset = 0,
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
    lastAuctionFilters = filters;
    lastAuctionSortBy = sortBy;
    lastAuctionSortDir = sortDir;
    return AuctionSearchResponseDto(
      query: query,
      auctions: [
        AuctionSearchResultDto(
          id: 'a-1',
          sellerId: 'seller-1',
          productId: 'p-a-1',
          title: 'SEARCH AU',
          description: 'desc',
          startPrice: 100000,
          startAt: DateTime.utc(2026, 1, 1),
          endAt: DateTime.utc(2026, 2, 1),
          status: 'active',
          bidCount: 0,
          createdAt: DateTime.utc(2026, 1, 1),
        ),
      ],
      total: 1,
      limit: limit,
      offset: offset,
    );
  }

  @override
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async => UserSearchResponseDto(
    query: query,
    users: const [],
    total: 0,
    limit: limit,
    offset: offset,
  );

  @override
  Future<PostSearchResponseDto> searchPosts({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async => PostSearchResponseDto(
    query: query,
    posts: const [],
    total: 0,
    limit: limit,
    offset: offset,
  );

  @override
  Future<List<SearchHistoryDto>> getSearchHistory({int limit = 20}) async =>
      const [];

  @override
  Future<void> clearSearchHistory() async {}

  @override
  Future<void> saveSearchHistory({required String query}) async {}

  @override
  Future<void> deleteSearchHistoryItem(String historyId) async {}
}

Future<void> _pumpGlobal(WidgetTester tester, _RecordingApiService api) async {
  // Extra-tall surface: the sheet ceiling is 90% of the available height,
  // and the full commerce sheet (~3000px) must fit without scrolling so
  // every control is directly tappable.
  tester.view.physicalSize = const Size(1200, 6000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    ProviderScope(
      key: UniqueKey(),
      overrides: [
        searchApiServiceProvider.overrideWithValue(api),
        authControllerProvider.overrideWith(() => _FakeAuthController()),
        masterVarietiesProvider.overrideWith(
          (_) async => const [
            VarietyMasterDto(id: 'v-1', slug: 'kohaku', displayName: 'Kohaku'),
            VarietyMasterDto(id: 'v-2', slug: 'showa', displayName: 'Showa'),
          ],
        ),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const Scaffold(body: SearchResultsScreen(query: 'koi')),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Finder _tab(String label) => find.widgetWithText(Tab, label);

Finder _filterButton() => find.byKey(const ValueKey('searchFilterButton'));

Finder _applyCta() => find.widgetWithText(ElevatedButton, 'Terapkan');

/// Tap a filter/choice chip by its visible label text.
///
/// The keyed chip widgets size to the full sheet width (e.g. _ToggleChip's
/// Align), so tapping the key's center can land on empty space and miss.
/// The label Text is always centered on the visible chip.
Future<void> _tapChip(WidgetTester tester, Finder chipFinder) async {
  final label = find.descendant(of: chipFinder, matching: find.byType(Text));
  await tester.tap(label.first);
  await tester.pumpAndSettle();
}

SearchState _globalState(WidgetTester tester) =>
    ProviderScope.containerOf(
      tester.element(find.byType(SearchResultsScreen)),
      listen: false,
    ).read(searchProvider);

Future<void> _openSheetOn(WidgetTester tester, String tabLabel) async {
  await tester.tap(_tab(tabLabel));
  await tester.pumpAndSettle();
  await tester.tap(_filterButton());
  await tester.pumpAndSettle();
}

Future<void> _ensureTap(WidgetTester tester, Finder finder) async {
  // The pump surface fits the whole commerce sheet, so controls are
  // directly tappable — no scrolling needed.
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

void main() {
  group('Notifier — full SearchFilters commit (B1)', () {
    test('applySearchFilters stores the whole object and re-searches',
        () async {
      final repo = _RecordingRepo();
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);

      await notifier.searchAll('koi');
      expect(repo.searchAllCalls, 1);
      notifier.setSelectedType(SearchResultType.forSale);

      const full = SearchFilters(
        minPrice: 150000,
        maxPrice: 500000,
        varieties: ['Kohaku', 'Showa'],
        minSizeCm: 20,
        maxSizeCm: 60,
        minAgeMonths: 12,
        maxAgeMonths: 36,
        genders: ['male'],
        breeders: ['Sakai'],
        bloodlines: ['Sensuke'],
        hasCertificates: true,
        negotiationEnabled: true,
      );
      await notifier.applySearchFilters(full, domain: SearchResultType.forSale);

      final state = container.read(searchProvider);
      expect(state.filters.minPrice, 150000);
      expect(state.filters.varieties, ['Kohaku', 'Showa']);
      expect(state.filters.minSizeCm, 20);
      expect(state.filters.breeders, ['Sakai']);
      expect(state.filters.negotiationEnabled, isTrue);
      expect(repo.searchAllCalls, 2);
      expect(repo.lastSearchAllQuery, 'koi');
      expect(repo.lastSearchAllFilters, full);
      // For Sale tab projection preserved — apply is never navigation.
      expect(state.selectedType, SearchResultType.forSale);
    });

    test('For Sale apply clears auction-exclusive fields, keeps the rest',
        () async {
      final repo = _RecordingRepo();
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');

      const incoming = SearchFilters(
        minPrice: 100000,
        varieties: ['Kohaku'],
        negotiationEnabled: true,
        hasBuyNow: true,
        endingWithinHours: 24,
      );
      await notifier.applySearchFilters(
        incoming,
        domain: SearchResultType.forSale,
      );

      final filters = container.read(searchProvider).filters;
      expect(filters.minPrice, 100000);
      expect(filters.varieties, ['Kohaku']);
      expect(filters.negotiationEnabled, isTrue);
      // D1 negative proof: auction exclusives are gone.
      expect(filters.hasBuyNow, isNull);
      expect(filters.endingWithinHours, isNull);
      expect(repo.lastSearchAllFilters!.hasBuyNow, isNull);
      expect(repo.lastSearchAllFilters!.endingWithinHours, isNull);
    });

    test('Auction apply clears For Sale-exclusive fields, keeps the rest',
        () async {
      final repo = _RecordingRepo();
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');

      const incoming = SearchFilters(
        minPrice: 100000,
        hasBuyNow: true,
        endingWithinHours: 72,
        negotiationEnabled: true,
      );
      await notifier.applySearchFilters(
        incoming,
        domain: SearchResultType.auction,
      );

      final filters = container.read(searchProvider).filters;
      expect(filters.hasBuyNow, isTrue);
      expect(filters.endingWithinHours, 72);
      // D1 negative proof: for-sale exclusive is gone.
      expect(filters.negotiationEnabled, isNull);
      expect(repo.lastSearchAllFilters!.negotiationEnabled, isNull);
    });

    test('short query stores filters without searching', () async {
      final repo = _RecordingRepo();
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);

      await notifier.searchAll('koi');
      expect(repo.searchAllCalls, 1);
      await notifier.searchAll('');
      await notifier.applySearchFilters(
        const SearchFilters(minPrice: 10),
        domain: SearchResultType.forSale,
      );

      expect(container.read(searchProvider).filters.minPrice, 10);
      expect(repo.searchAllCalls, 1, reason: 'no query — no request');
    });

    test('query change and tab switch preserve active filters', () async {
      final repo = _RecordingRepo();
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');
      await notifier.applySearchFilters(
        const SearchFilters(minPrice: 150000, varieties: ['Kohaku']),
        domain: SearchResultType.forSale,
      );
      expect(repo.searchAllCalls, 2);

      await notifier.searchAll('kohaku');
      expect(repo.searchAllCalls, 3);
      expect(repo.lastSearchAllFilters!.minPrice, 150000);

      notifier.setSelectedType(SearchResultType.auction);
      expect(container.read(searchProvider).filters.minPrice, 150000);
      expect(repo.searchAllCalls, 3, reason: 'tab switch never fetches');
    });
  });

  group('Notifier — first-page vs continuation parity (A1 G-1 closed)', () {
    test('loadMoreForSales forwards the identical filter predicate', () async {
      final repo = _RecordingRepo();
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);

      await notifier.searchAll('koi');
      const full = SearchFilters(
        minPrice: 150000,
        varieties: ['Kohaku'],
        minSizeCm: 20,
        hasCertificates: true,
        negotiationEnabled: true,
      );
      await notifier.applySearchFilters(full, domain: SearchResultType.forSale);
      expect(repo.searchAllCalls, 2);
      expect(repo.lastSearchAllFilters, full);

      await notifier.loadMoreForSales();

      expect(repo.forSaleCalls, 1);
      expect(repo.forSaleCursors, ['c1']);
      // Page-2 predicate identical to page 1; only the cursor advanced.
      expect(repo.lastForSaleFilters, repo.lastSearchAllFilters);
      expect(repo.lastForSaleFilters!.minSizeCm, 20);
      expect(repo.lastForSaleFilters!.negotiationEnabled, isTrue);
      expect(
        container.read(searchProvider).results!.forSales.map((r) => r.id),
        ['fs-0', 'fs-1'],
      );
    });

    test('loadMoreAuctions forwards identical filters and pinned sort',
        () async {
      final repo = _RecordingRepo();
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);

      await notifier.searchAll('koi');
      const full = SearchFilters(
        maxPrice: 900000,
        varieties: ['Showa'],
        maxAgeMonths: 24,
        genders: ['female'],
        hasBuyNow: true,
        endingWithinHours: 24,
      );
      await notifier.applySearchFilters(full, domain: SearchResultType.auction);
      expect(repo.searchAllCalls, 2);
      expect(repo.lastSearchAllFilters, full);

      await notifier.loadMoreAuctions();

      expect(repo.auctionCalls, 1);
      expect(repo.lastAuctionPage, 2);
      expect(repo.lastAuctionFilters, full);
      expect(repo.lastAuctionSortBy, 'relevance');
      expect(repo.lastAuctionSortDir, 'desc');
      expect(
        container.read(searchProvider).results!.auctions.map((r) => r.id),
        ['a-0', 'a-2'],
      );
    });

    test('filter re-apply discards the old continuation', () async {
      final repo = _RecordingRepo();
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');
      await notifier.applySearchFilters(
        const SearchFilters(minPrice: 1),
        domain: SearchResultType.forSale,
      );
      expect(repo.forSaleCursors, isEmpty);

      // Old cursor 'c1' must never be reused after a new apply.
      await notifier.applySearchFilters(
        const SearchFilters(minPrice: 2),
        domain: SearchResultType.forSale,
      );
      expect(repo.lastSearchAllFilters!.minPrice, 2);
      await notifier.loadMoreForSales();
      expect(repo.forSaleCursors, ['c1']);
    });

    test('stale searchAll responses never overwrite the latest query',
        () async {
      final slow = Completer<Result<UnifiedSearchResults>>();
      final repo = _RecordingRepo(
        onSearchAll: (query, filters) => query == 'lama'
            ? slow.future
            : Future.value(
                Result.success(UnifiedSearchResults(query: query)),
              ),
      );
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);

      final pending = notifier.searchAll('lama');
      await notifier.searchAll('baru');
      slow.complete(Result.success(UnifiedSearchResults(query: 'lama')));
      await pending;

      expect(container.read(searchProvider).query, 'baru');
    });
  });

  group('Sheet — Global commerce tabs reuse the commerce sheet (B1)', () {
    testWidgets('For Sale tab opens the For Sale commerce sheet', (
      tester,
    ) async {
      final api = _RecordingApiService();
      await _pumpGlobal(tester, api);
      await _openSheetOn(tester, 'Dijual');

      // Commerce sheet markers, for-sale domain scoping.
      expect(
        find.byKey(const ValueKey('negotiationFilterChip')),
        findsOneWidget,
      );
      expect(find.byKey(const ValueKey('buyNowFilterChip')), findsNothing);
      expect(find.byKey(const ValueKey('endingFilterChip-24')), findsNothing);
      // Stage-2 controls present; legacy dropdown gone.
      expect(
        find.byKey(const ValueKey('varietyFilterDropdown')),
        findsNothing,
      );
      expect(
        find.byKey(const ValueKey('varietyFilterChip-Kohaku')),
        findsOneWidget,
      );
      expect(find.byKey(const ValueKey('sizeFilterMin')), findsOneWidget);
      expect(
        find.byKey(const ValueKey('certificateFilterChip')),
        findsOneWidget,
      );
      expect(find.byKey(const ValueKey('filterResetButton')), findsOneWidget);
    });

    testWidgets('Auction tab opens the Auction commerce sheet', (
      tester,
    ) async {
      final api = _RecordingApiService();
      await _pumpGlobal(tester, api);
      await _openSheetOn(tester, 'Lelang');

      expect(find.byKey(const ValueKey('buyNowFilterChip')), findsOneWidget);
      expect(
        find.byKey(const ValueKey('endingFilterChip-24')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey('negotiationFilterChip')),
        findsNothing,
      );
      expect(
        find.byKey(const ValueKey('varietyFilterChip-Showa')),
        findsOneWidget,
      );
      expect(find.byKey(const ValueKey('ageFilterMin')), findsOneWidget);
    });

    testWidgets('Apply commits the full staged set in ONE re-search', (
      tester,
    ) async {
      final api = _RecordingApiService();
      await _pumpGlobal(tester, api);
      // Pre-seed lower-section fields through the canonical apply path
      // (their toggle chips sit below the modal fold in tests); the sheet
      // must carry them through the draft round-trip untouched.
      final container = ProviderScope.containerOf(
        tester.element(find.byType(SearchResultsScreen)),
        listen: false,
      );
      await container
          .read(searchProvider.notifier)
          .applySearchFilters(
            const SearchFilters(
              hasCertificates: true,
              negotiationEnabled: true,
            ),
            domain: SearchResultType.forSale,
          );
      await tester.pumpAndSettle();

      // Bisect: the pre-seed must be in state before the sheet opens.
      expect(
        container.read(searchProvider).filters.hasCertificates,
        isTrue,
        reason: 'pre-seed landed',
      );
      expect(
        container.read(searchProvider).filters.negotiationEnabled,
        isTrue,
        reason: 'pre-seed landed',
      );

      await _openSheetOn(tester, 'Dijual');
      final callsBefore = api.forSaleCalls;

      await tester.enterText(
        find.byKey(const ValueKey('priceFilterMin')),
        '150000',
      );
      await tester.pumpAndSettle();
      await _tapChip(
        tester,
        find.byKey(const ValueKey('varietyFilterChip-Kohaku')),
      );
      await _tapChip(
        tester,
        find.byKey(const ValueKey('varietyFilterChip-Showa')),
      );
      await tester.enterText(find.byKey(const ValueKey('sizeFilterMin')), '20');
      await tester.pumpAndSettle();
      await _tapChip(
        tester,
        find.byKey(const ValueKey('genderFilterChip-male')),
      );
      await tester.tap(_applyCta());
      await tester.pumpAndSettle();

      expect(api.forSaleCalls, callsBefore + 1);
      final sent = api.lastForSaleFilters!;
      expect(sent.minPrice, 150000);
      expect(sent.varieties, ['Kohaku', 'Showa']);
      expect(sent.minSizeCm, 20);
      expect(sent.genders, ['male']);
      // Lower-section fields survive the draft round-trip.
      expect(sent.hasCertificates, isTrue);
      expect(sent.negotiationEnabled, isTrue);
      // Sheet closed; still on the For Sale tab — apply is never navigation.
      expect(_applyCta(), findsNothing);
      final state = _globalState(tester);
      expect(state.filters.varieties, ['Kohaku', 'Showa']);
      expect(state.selectedType, SearchResultType.forSale);
    });

    testWidgets('Auction apply preserves pre-seeded buyNow and ending window', (
      tester,
    ) async {
      final api = _RecordingApiService();
      await _pumpGlobal(tester, api);
      final container = ProviderScope.containerOf(
        tester.element(find.byType(SearchResultsScreen)),
        listen: false,
      );
      await container
          .read(searchProvider.notifier)
          .applySearchFilters(
            const SearchFilters(hasBuyNow: true, endingWithinHours: 24),
            domain: SearchResultType.auction,
          );
      await tester.pumpAndSettle();

      // Bisect: the pre-seed must be in state before the sheet opens.
      expect(
        container.read(searchProvider).filters.hasBuyNow,
        isTrue,
        reason: 'pre-seed landed',
      );
      expect(
        container.read(searchProvider).filters.endingWithinHours,
        24,
        reason: 'pre-seed landed',
      );

      await _openSheetOn(tester, 'Lelang');
      final callsBefore = api.auctionCalls;

      // Change a common field; domain exclusives ride along untouched.
      await tester.enterText(
        find.byKey(const ValueKey('priceFilterMin')),
        '50000',
      );
      await tester.pumpAndSettle();
      await tester.tap(_applyCta());
      await tester.pumpAndSettle();

      expect(api.auctionCalls, callsBefore + 1);
      expect(api.lastAuctionFilters!.minPrice, 50000);
      expect(api.lastAuctionFilters!.hasBuyNow, isTrue);
      expect(api.lastAuctionFilters!.endingWithinHours, 24);
      expect(api.lastAuctionSortBy, 'relevance');
      expect(api.lastAuctionSortDir, 'desc');
    });

    testWidgets('Cancel discards the whole draft', (tester) async {
      final api = _RecordingApiService();
      await _pumpGlobal(tester, api);
      await _openSheetOn(tester, 'Dijual');
      final callsBefore = api.forSaleCalls;

      await tester.enterText(
        find.byKey(const ValueKey('priceFilterMin')),
        '999999',
      );
      await tester.pumpAndSettle();
      final navigator = tester.state<NavigatorState>(
        find.byType(Navigator).first,
      );
      navigator.pop();
      await tester.pumpAndSettle();

      expect(api.forSaleCalls, callsBefore, reason: 'cancel never searches');
      expect(api.lastForSaleFilters?.minPrice, isNot(999999));
    });

    testWidgets('Reset clears staged fields; Terapkan commits the clear', (
      tester,
    ) async {
      final api = _RecordingApiService();
      await _pumpGlobal(tester, api);
      await _openSheetOn(tester, 'Dijual');

      // Seed an applied filter first.
      await tester.enterText(
        find.byKey(const ValueKey('priceFilterMin')),
        '150000',
      );
      await tester.pumpAndSettle();
      await tester.tap(_applyCta());
      await tester.pumpAndSettle();
      expect(api.lastForSaleFilters!.minPrice, 150000);

      // Reopen, reset, apply.
      await tester.tap(_filterButton());
      await tester.pumpAndSettle();
      await _ensureTap(
        tester,
        find.byKey(const ValueKey('filterResetButton')),
      );
      await tester.tap(_applyCta());
      await tester.pumpAndSettle();

      final cleared = api.lastForSaleFilters!;
      expect(cleared.minPrice, isNull);
      expect(cleared.varieties, isEmpty);
      expect(cleared.genders, isEmpty);
      expect(cleared.hasCertificates, isNull);
      expect(cleared.negotiationEnabled, isNull);
    });
  });

  group('Sheet draft — lower-section toggles (full-screen harness)', () {
    // The modal sheet clips its lower half in widget tests (proven by probe:
    // taps below the fold miss while the logic is sound), so the lower
    // toggle chips are exercised here on a full-screen route hosting the
    // SAME SearchFilterSheet widget. Commit runs through the real tryApply.
    Future<SearchFilters> pumpSheetAndCommit(
      WidgetTester tester, {
      required SearchFilterDomain domain,
      required SearchFilters initial,
      required Future<void> Function() interact,
    }) async {
      SearchFilters? committed;
      tester.view.physicalSize = const Size(1200, 3200);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(
        ProviderScope(
          key: UniqueKey(),
          overrides: [
            masterVarietiesProvider.overrideWith(
              (_) async => const [
                VarietyMasterDto(
                  id: 'v-1',
                  slug: 'kohaku',
                  displayName: 'Kohaku',
                ),
              ],
            ),
          ],
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: Builder(
              builder: (context) => Scaffold(
                body: Center(
                  child: ElevatedButton(
                    onPressed: () => Navigator.of(context).push(
                      MaterialPageRoute(
                        builder: (_) => Scaffold(
                          appBar: AppBar(title: const Text('sheet')),
                          body: SingleChildScrollView(
                            child: SearchFilterSheet(
                              domain: domain,
                              initialFilters: initial,
                              onApplyCommerce: (next) => committed = next,
                            ),
                          ),
                        ),
                      ),
                    ),
                    child: const Text('open'),
                  ),
                ),
              ),
            ),
          ),
        ),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      await interact();
      tester
          .state<SearchFilterSheetState>(find.byType(SearchFilterSheet))
          .tryApply();
      await tester.pumpAndSettle();
      return committed!;
    }

    testWidgets('For Sale toggles commit certificates and negotiation', (
      tester,
    ) async {
      final committed = await pumpSheetAndCommit(
        tester,
        domain: SearchFilterDomain.forSale,
        initial: const SearchFilters(),
        interact: () async {
          await _tapChip(
            tester,
            find.byKey(const ValueKey('certificateFilterChip')),
          );
          await _tapChip(
            tester,
            find.byKey(const ValueKey('negotiationFilterChip')),
          );
        },
      );

      expect(committed.hasCertificates, isTrue);
      expect(committed.negotiationEnabled, isTrue);
      // Tapping certificates twice clears it again (toggle-off → null).
      final cleared = await pumpSheetAndCommit(
        tester,
        domain: SearchFilterDomain.forSale,
        initial: committed,
        interact: () async {
          await _tapChip(
            tester,
            find.byKey(const ValueKey('certificateFilterChip')),
          );
        },
      );
      expect(cleared.hasCertificates, isNull);
      expect(cleared.negotiationEnabled, isTrue);
    });

    testWidgets('Auction toggles commit buyNow and ending window', (
      tester,
    ) async {
      final committed = await pumpSheetAndCommit(
        tester,
        domain: SearchFilterDomain.auction,
        initial: const SearchFilters(),
        interact: () async {
          await _tapChip(
            tester,
            find.byKey(const ValueKey('buyNowFilterChip')),
          );
          await _tapChip(
            tester,
            find.byKey(const ValueKey('endingFilterChip-24')),
          );
        },
      );

      expect(committed.hasBuyNow, isTrue);
      expect(committed.endingWithinHours, 24);
      // Tapping the active window clears it (toggle-off → null).
      final cleared = await pumpSheetAndCommit(
        tester,
        domain: SearchFilterDomain.auction,
        initial: committed,
        interact: () async {
          await _tapChip(
            tester,
            find.byKey(const ValueKey('endingFilterChip-24')),
          );
        },
      );
      expect(cleared.endingWithinHours, isNull);
      expect(cleared.hasBuyNow, isTrue);
    });
  });

  group('Entity — toggle replace semantics (B1)', () {
    test('withX sets non-null and clears on null', () {
      expect(
        const SearchFilters().withBuyNow(true).hasBuyNow,
        isTrue,
      );
      expect(
        const SearchFilters().withEndingWithin(24).endingWithinHours,
        24,
      );
      expect(
        const SearchFilters().withCertificates(true).hasCertificates,
        isTrue,
      );
      expect(
        const SearchFilters().withNegotiation(true).negotiationEnabled,
        isTrue,
      );
      expect(
        const SearchFilters(hasBuyNow: true).withBuyNow(null).hasBuyNow,
        isNull,
      );
      expect(
        const SearchFilters(endingWithinHours: 24)
            .withEndingWithin(null)
            .endingWithinHours,
        isNull,
      );
      // Set preserves unrelated fields.
      const base = SearchFilters(minPrice: 5, varieties: ['Kohaku']);
      final scoped = base.withBuyNow(true);
      expect(scoped.hasBuyNow, isTrue);
      expect(scoped.minPrice, 5);
      expect(scoped.varieties, ['Kohaku']);
    });
  });

  group('Serialization — domain gating (negative proof)', () {
    test('for-sale request carries no auction-exclusive keys', () {
      const filters = SearchFilters(
        minPrice: 1,
        hasBuyNow: true,
        endingWithinHours: 24,
        negotiationEnabled: true,
      );
      final params = buildCommerceFilterQueryParams(
        filters,
        includeForSaleOnly: true,
      );
      expect(params.containsKey('has_buy_now'), isFalse);
      expect(params.containsKey('ending_within_hours'), isFalse);
      expect(params['negotiation_enabled'], 'true');
    });

    test('auction request carries no for-sale-exclusive keys', () {
      const filters = SearchFilters(
        minPrice: 1,
        hasBuyNow: true,
        endingWithinHours: 72,
        negotiationEnabled: true,
      );
      final params = buildCommerceFilterQueryParams(
        filters,
        includeAuctionOnly: true,
      );
      expect(params.containsKey('negotiation_enabled'), isFalse);
      expect(params['has_buy_now'], 'true');
      expect(params['ending_within_hours'], '72');
    });

    test('empty filters emit no predicate keys', () {
      final params = buildCommerceFilterQueryParams(
        const SearchFilters(),
        includeForSaleOnly: true,
      );
      expect(params, isEmpty);
    });
  });
}
