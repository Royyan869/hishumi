// GLOBAL SEARCH — keyword-first domain tabs (owner decision).
//
// Canonical truth:
// - Opening Search shows ONLY the search input and the initial surface
//   (history / popular varieties). Domain tabs are hidden.
// - Domain tabs are navigation over an ACTIVE search. They appear under the
//   SAME predicate the screen already uses to leave the initial surface
//   (`SearchResultsScreen` query non-empty) — no new minimum-length rule.
// - `All` stays the default tab and tab navigation only switches the
//   projection: it never fetches, and the query is preserved.
// - Empty results and failed searches keep the tabs (tabs follow active
//   search status, never result presence).
// - Commerce Search (Marketplace inline search) is a separate flow and is
//   untouched: its browse tabs stay visible without any query.

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/auction_providers.dart'
    show auctionRepositoryProvider;
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/repositories/auction_repository.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/repositories/for_sale_repository.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/features/marketplace/marketplace.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/features/search/search/domain/repositories/search_repository.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/features/search/search/presentation/providers/search_notifier.dart';
import 'package:hishumi/features/search/search/presentation/screens/search_results_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/widgets/loading_indicator.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';

const _guestAuth = AuthStateUnauthenticated();

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => _guestAuth;
}

/// Counts every canonical domain call and records the query each domain saw,
/// so the tests can prove both "one request per domain per query" and
/// "tab navigation issues zero requests".
class _RecordingApiService implements SearchApiService {
  final int userCount;
  final int forSaleCount;
  final int auctionCount;
  final int contentCount;

  /// When true, the user domain fails — proving tabs survive a failed search.
  final bool failUsers;

  int userCalls = 0;
  int forSaleCalls = 0;
  int auctionCalls = 0;
  int contentCalls = 0;

  final Map<String, String> lastQueries = {};

  _RecordingApiService({
    this.userCount = 0,
    this.forSaleCount = 0,
    this.auctionCount = 0,
    this.contentCount = 0,
    this.failUsers = false,
  });

  int get totalCalls => userCalls + forSaleCalls + auctionCalls + contentCalls;

  @override
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    userCalls++;
    lastQueries['user'] = query;
    if (failUsers) throw Exception('user search failed');
    return UserSearchResponseDto(
      query: query,
      users: [
        for (var i = 1; i <= userCount; i++)
          UserSearchResultDto(id: 'u-$i', username: 'u-$i'),
      ],
      total: userCount,
      limit: limit,
      offset: offset,
    );
  }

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
    lastQueries['forSale'] = query;
    return ForSaleSearchResponseDto(
      forSales: [
        for (var i = 1; i <= forSaleCount; i++)
          ForSaleSearchResultDto(
            id: 'fs-$i',
            title: 'fs-$i',
            description: '',
            variety: 'Showa',
            mediaUrls: const [],
            sellerId: 'seller-$i',
            createdAt: DateTime.utc(2026, 1, i),
          ),
      ],
      nextCursor: null,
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
    lastQueries['auction'] = query;
    return AuctionSearchResponseDto(
      query: query,
      auctions: [
        for (var i = 1; i <= auctionCount; i++)
          AuctionSearchResultDto(
            id: 'a-$i',
            sellerId: 'seller-$i',
            productId: 'p-$i',
            title: 'a-$i',
            description: '',
            startPrice: 100000 * i,
            startAt: DateTime.utc(2026, 1, 1),
            endAt: DateTime.utc(2026, 1, 10),
            status: 'scheduled',
            bidCount: 0,
            createdAt: DateTime.utc(2026, 1, i),
          ),
      ],
      total: auctionCount,
      limit: limit,
      offset: offset,
    );
  }

  @override
  Future<PostSearchResponseDto> searchPosts({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    contentCalls++;
    lastQueries['post'] = query;
    return PostSearchResponseDto(
      query: query,
      posts: [
        for (var i = 1; i <= contentCount; i++)
          PostSearchResultDto(
            id: 'c-$i',
            authorId: 'author-$i',
            authorUsername: 'author-$i',
            type: 'post',
            caption: 'c-$i',
            mediaUrls: const [],
            createdAt: DateTime.utc(2026, 1, i),
            lifecycle: 'active',
            authorLifecycle: 'active',
          ),
      ],
      total: contentCount,
      limit: limit,
      offset: offset,
    );
  }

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

Future<void> _pumpSearch(
  WidgetTester tester,
  _RecordingApiService api, {
  String query = '',
  SearchResultType? initialType,
}) async {
  tester.view.physicalSize = const Size(900, 2400);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);

  await tester.pumpWidget(
    ProviderScope(
      key: UniqueKey(),
      overrides: [
        searchApiServiceProvider.overrideWithValue(api),
        authControllerProvider.overrideWith(() => _FakeAuthController()),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: SearchResultsScreen(query: query, initialType: initialType),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

ProviderContainer _container(WidgetTester tester) => ProviderScope.containerOf(
  tester.element(find.byType(SearchResultsScreen)),
  listen: false,
);

Finder _tab(String label) => find.widgetWithText(Tab, label);

TabController _tabController(WidgetTester tester) =>
    tester.widget<TabBar>(find.byType(TabBar)).controller!;

/// Canonical tab labels under the test locale (`id`). The app renders
/// localized tab titles, so English labels never match a Global Search tab.
const _tabLabels = ['Semua', 'Dijual', 'Lelang', 'Pengguna', 'Postingan'];

void main() {
  group('Before search', () {
    testWidgets('initial state hides the domain tabs and keeps the input', (
      tester,
    ) async {
      final api = _RecordingApiService(userCount: 3, forSaleCount: 3);
      await _pumpSearch(tester, api);

      // Search input is present; the initial surface is rendered.
      expect(find.byType(TextField), findsOneWidget);
      expect(find.text('Varietas Koi Populer'), findsOneWidget);

      // No domain tabs, no tab pager, and no requests.
      expect(find.byType(TabBar), findsNothing);
      expect(find.byType(TabBarView), findsNothing);
      for (final label in _tabLabels) {
        expect(find.widgetWithText(Tab, label), findsNothing, reason: label);
      }
      expect(api.totalCalls, 0);
    });

    testWidgets(
      'a route-supplied domain does not reveal tabs without keyword',
      (tester) async {
        final api = _RecordingApiService(userCount: 3);
        await _pumpSearch(tester, api, initialType: SearchResultType.auction);

        // Keyword first: a deep-linked domain alone is not an active search.
        expect(find.byType(TabBar), findsNothing);
        expect(
          _container(tester).read(searchProvider).selectedType,
          SearchResultType.auction,
        );
        expect(api.totalCalls, 0);
      },
    );
  });

  group('After search — tabs become search-scoped navigation', () {
    testWidgets('submitting a keyword reveals the tabs with All as default', (
      tester,
    ) async {
      final api = _RecordingApiService(
        userCount: 2,
        forSaleCount: 2,
        auctionCount: 2,
        contentCount: 2,
      );
      await _pumpSearch(tester, api);
      expect(find.byType(TabBar), findsNothing);

      // Typing alone never fetches (existing search behavior unchanged).
      await tester.enterText(find.byType(TextField), 'koi');
      await tester.pump();
      expect(api.totalCalls, 0);

      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pumpAndSettle();

      // Tabs visible, full canonical domain set, All selected by default.
      expect(find.byType(TabBar), findsOneWidget);
      for (final label in _tabLabels) {
        expect(_tab(label), findsOneWidget, reason: label);
      }
      expect(_tabController(tester).index, 0);
      expect(_container(tester).read(searchProvider).selectedType, isNull);

      // One request per canonical domain for the submitted query.
      expect(api.totalCalls, 4);
      expect(api.lastQueries.values.toSet(), {'koi'});
    });

    testWidgets('tabs stay visible when the search returns no results', (
      tester,
    ) async {
      final api = _RecordingApiService(); // every domain returns zero rows
      await _pumpSearch(tester, api, query: 'tidak ada');

      expect(find.byType(TabBar), findsOneWidget);
      for (final label in _tabLabels) {
        expect(_tab(label), findsOneWidget, reason: label);
      }
      // Successful zero-result -> canonical empty state.
      expect(find.text('Tidak Ada Hasil'), findsOneWidget);
      expect(api.totalCalls, 4);
    });

    testWidgets('tabs stay visible when one domain fails (A2 partial)', (
      tester,
    ) async {
      final api = _RecordingApiService(failUsers: true, contentCount: 2);
      await _pumpSearch(tester, api, query: 'gagal');

      // Tabs stay visible and healthy domains render — a partial failure
      // never becomes a full-page error.
      expect(find.byType(TabBar), findsOneWidget);
      expect(find.byType(PageErrorState), findsNothing);
      expect(find.text('c-1'), findsWidgets);

      // The failing domain surfaces its error on its own tab, with retry.
      await tester.tap(_tab('Pengguna'));
      await tester.pumpAndSettle();
      expect(find.byType(PageErrorState), findsOneWidget);
    });

    testWidgets('switching tabs preserves the query and adds no requests', (
      tester,
    ) async {
      final api = _RecordingApiService(
        userCount: 4,
        forSaleCount: 4,
        auctionCount: 4,
        contentCount: 4,
      );
      await _pumpSearch(tester, api, query: 'koi kohaku');
      expect(api.totalCalls, 4);

      await tester.tap(_tab('Pengguna'));
      await tester.pumpAndSettle();

      expect(_tabController(tester).index, 3);
      final container = _container(tester);
      // Query preserved on the provider and in the field.
      expect(container.read(searchProvider).query, 'koi kohaku');
      expect(
        container.read(searchProvider).selectedType,
        SearchResultType.user,
      );
      expect(
        tester.widget<TextField>(find.byType(TextField)).controller!.text,
        'koi kohaku',
      );
      // Tab navigation is a projection switch, never a search.
      expect(api.totalCalls, 4);

      // Back to All — still zero requests.
      await tester.tap(_tab('Semua'));
      await tester.pumpAndSettle();
      expect(_tabController(tester).index, 0);
      expect(container.read(searchProvider).query, 'koi kohaku');
      expect(api.totalCalls, 4);

      // Commerce Search state was never touched by Global Search.
      final commerce = container.read(
        commerceSearchProvider(CommerceSearchDomain.forSale),
      );
      expect(commerce.query, isEmpty);
      expect(commerce.forSales, isEmpty);
    });

    testWidgets('clearing the keyword returns to the pre-search surface', (
      tester,
    ) async {
      final api = _RecordingApiService(userCount: 2, forSaleCount: 2);
      await _pumpSearch(tester, api, query: 'koi');
      expect(find.byType(TabBar), findsOneWidget);

      await tester.enterText(find.byType(TextField), '');
      await tester.pumpAndSettle();

      expect(find.byType(TabBar), findsNothing);
      expect(find.text('Varietas Koi Populer'), findsOneWidget);
      expect(api.totalCalls, 4);
    });
  });

  group('Query lifecycle — no misleading spinner or stale results', () {
    testWidgets('typing without submitting keeps the pre-search surface', (
      tester,
    ) async {
      final api = _RecordingApiService(userCount: 2);
      await _pumpSearch(tester, api);

      await tester.enterText(find.byType(TextField), 'koi');
      await tester.pump();

      expect(find.byType(TabBar), findsNothing);
      expect(find.byType(LoadingIndicator), findsNothing);
      expect(find.text('Varietas Koi Populer'), findsOneWidget);
      expect(api.totalCalls, 0);
    });

    testWidgets('submitting a short query never reveals stale results', (
      tester,
    ) async {
      final api = _RecordingApiService(userCount: 2, forSaleCount: 2);
      await _pumpSearch(tester, api, query: 'koi');
      expect(find.byType(TabBar), findsOneWidget);
      expect(api.totalCalls, 4);

      await tester.enterText(find.byType(TextField), 'k');
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pumpAndSettle();

      // Pre-search surface, no new requests, no stale rows from 'koi'.
      expect(find.byType(TabBar), findsNothing);
      expect(find.byType(LoadingIndicator), findsNothing);
      expect(find.text('Varietas Koi Populer'), findsOneWidget);
      expect(find.text('u-1'), findsNothing);
      expect(api.totalCalls, 4);
    });

    testWidgets('a short route query never spins forever', (tester) async {
      final api = _RecordingApiService(userCount: 2);
      await _pumpSearch(tester, api, query: 'k');

      expect(find.byType(TabBar), findsNothing);
      expect(find.byType(LoadingIndicator), findsNothing);
      expect(find.text('Varietas Koi Populer'), findsOneWidget);
      expect(api.totalCalls, 0);
    });
  });

  group('Commerce Search is unaffected', () {
    testWidgets('Marketplace keeps its browse tabs and inline search', (
      tester,
    ) async {
      final router = GoRouter(
        initialLocation: '/marketplace',
        routes: [
          GoRoute(
            path: '/marketplace',
            builder: (_, _) =>
                const Scaffold(body: MarketplaceScreen(initialTab: 0)),
          ),
        ],
      );
      addTearDown(router.dispose);

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            forSaleRepositoryProvider.overrideWithValue(
              _FakeForSaleRepository(),
            ),
            auctionRepositoryProvider.overrideWithValue(
              _FakeAuctionRepository(),
            ),
            searchRepositoryProvider.overrideWithValue(
              _EmptySearchRepository(),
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
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      // Commerce tabs are browse-scoped and remain visible with NO keyword,
      // and they are NOT the Global Search domain tabs.
      expect(find.byType(TabBar), findsOneWidget);
      expect(find.widgetWithText(Tab, 'For Sale'), findsOneWidget);
      expect(find.widgetWithText(Tab, 'Auction'), findsOneWidget);
      expect(find.widgetWithText(Tab, 'All'), findsNothing);
      expect(
        find.byKey(const ValueKey('marketplaceSearchField-forSale')),
        findsOneWidget,
      );
    });
  });
}

class _FakeForSaleRepository implements ForSaleRepository {
  @override
  Future<Result<List<ForSale>>> getForSales(GetForSalesParams params) async =>
      Result.success(const []);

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
  }) async => Result.success(const []);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _EmptySearchRepository implements SearchRepository {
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
  }) async => Result.success(const ForSaleSearchPage());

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
  }) async => Result.success(const AuctionSearchPage());

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}
