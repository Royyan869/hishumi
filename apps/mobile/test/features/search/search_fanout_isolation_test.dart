// A2-1 FAN-OUT ISOLATION — SearchRepositoryImpl.searchAll resolves each
// domain independently.
//
// Proves the fix for B-1 (SEARCH_A2_FANOUT_ISOLATION_AUDIT.md):
// - A failed domain no longer discards the successful domains.
// - Each failed domain records an explicit per-domain error identity.
// - Successful empty remains distinguishable from unavailable.
// - All-fail preserves the previous whole-query error identity.
// - Loading settles, retry replaces partial results, loadMore stays isolated.
//
// Controlled fakes only — no real Elasticsearch outage required.

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/structured_api_exception.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_state.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/data/search_repository_impl.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/features/search/search/domain/repositories/search_repository.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/features/search/search/presentation/providers/search_notifier.dart';
import 'package:hishumi/features/search/search/presentation/screens/search_results_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/widgets/empty_state.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';

UserSearchResponseDto _usersPage({int total = 1}) => UserSearchResponseDto(
  query: 'koi',
  users: [
    for (var i = 1; i <= total; i++)
      UserSearchResultDto(id: 'u-$i', username: 'user-$i'),
  ],
  total: total,
  limit: 20,
  offset: 0,
);

PostSearchResponseDto _postsPage({int total = 1}) => PostSearchResponseDto(
  query: 'koi',
  posts: [
    for (var i = 1; i <= total; i++)
      PostSearchResultDto(
        id: 'p-$i',
        authorId: 'a-$i',
        authorUsername: 'author-$i',
        type: 'post',
        caption: 'caption-$i',
        mediaUrls: const [],
        createdAt: DateTime.utc(2026, 1, i),
      ),
  ],
  total: total,
  limit: 20,
  offset: 0,
);

AuctionSearchResponseDto _auctionsPage({int total = 1}) =>
    AuctionSearchResponseDto(
      query: 'koi',
      auctions: [
        for (var i = 1; i <= total; i++)
          AuctionSearchResultDto(
            id: 'a-$i',
            sellerId: 's-$i',
            productId: 'pr-$i',
            title: 'auction-$i',
            description: 'desc-$i',
            startPrice: 100,
            startAt: DateTime.utc(2026, 1, 1),
            endAt: DateTime.utc(2026, 2, 1),
            status: 'active',
            bidCount: 0,
            createdAt: DateTime.utc(2026, 1, i),
          ),
      ],
      total: total,
      limit: 20,
      offset: 0,
    );

ForSaleSearchResponseDto _forSalePage({int total = 1}) =>
    ForSaleSearchResponseDto(
      forSales: [
        for (var i = 1; i <= total; i++)
          ForSaleSearchResultDto(
            id: 'f-$i',
            title: 'forsale-$i',
            description: 'desc-$i',
            variety: 'Kohaku',
            mediaUrls: const [],
            sellerId: 's-$i',
            createdAt: DateTime.utc(2026, 1, i),
          ),
      ],
    );

/// Fake API service: canned per-domain pages + per-domain failure injection.
/// A non-null `failX` is thrown instead of answering that domain.
class _IsolatingApiStub implements SearchApiService {
  Object? failUsers;
  Object? failForSale;
  Object? failAuctions;
  Object? failPosts;

  @override
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    if (failUsers != null) throw failUsers!;
    return _usersPage();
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
    if (failForSale != null) throw failForSale!;
    return _forSalePage();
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
    if (failAuctions != null) throw failAuctions!;
    return _auctionsPage();
  }

  @override
  Future<PostSearchResponseDto> searchPosts({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    if (failPosts != null) throw failPosts!;
    return _postsPage();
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

/// Scripted repository for notifier-level tests.
class _ScriptedRepo implements SearchRepository {
  final List<Result<UnifiedSearchResults>> allQueue;
  int allCalls = 0;
  Result<UserSearchPage> usersPage = Result.success(UserSearchPage());
  Result<PostSearchPage> postsPage = Result.success(PostSearchPage());
  Result<AuctionSearchPage> auctionsPage = Result.success(AuctionSearchPage());
  Result<ForSaleSearchPage> forSalePage = Result.success(ForSaleSearchPage());

  _ScriptedRepo(this.allQueue);

  @override
  Future<Result<UnifiedSearchResults>> searchAll({
    required String query,
    SearchFilters? filters,
    int limit = 20,
  }) async => allQueue[allCalls++];

  @override
  Future<Result<UserSearchPage>> searchUsers({
    required String query,
    int page = 1,
    int pageSize = 20,
  }) async => usersPage;

  @override
  Future<Result<PostSearchPage>> searchPosts({
    required String query,
    int page = 1,
    int pageSize = 20,
  }) async => postsPage;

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
  }) async => auctionsPage;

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
  }) async => forSalePage;
}

SearchResult _user(String id) => SearchResult(
  id: id,
  type: SearchResultType.user,
  title: '@$id',
  createdAt: DateTime(2026),
);

Future<ProviderContainer> _containerWith(SearchRepository repo) async {
  final container = ProviderContainer(
    overrides: [searchRepositoryProvider.overrideWithValue(repo)],
  );
  final sub = container.listen(searchProvider, (_, _) {});
  addTearDown(sub.close);
  addTearDown(container.dispose);
  return container;
}

void main() {
  group('repository — fan-out isolation', () {
    test('1. all four domains succeed', () async {
      final repo = SearchRepositoryImpl(_IsolatingApiStub());
      final result = await repo.searchAll(query: 'koi');

      expect(result.isSuccess, isTrue);
      final data = result.data!;
      expect(data.users.map((r) => r.id), ['u-1']);
      expect(data.forSales.map((r) => r.id), ['f-1']);
      expect(data.auctions.map((r) => r.id), ['a-1']);
      expect(data.posts.map((r) => r.id), ['p-1']);
      expect(data.hasDomainErrors, isFalse);
      expect(data.usersError, isNull);
      expect(data.forSalesError, isNull);
      expect(data.auctionsError, isNull);
      expect(data.postsError, isNull);
      expect(data.query, 'koi');
    });

    test('2. users fail while other domains succeed', () async {
      final api = _IsolatingApiStub()..failUsers = Exception('users down');
      final repo = SearchRepositoryImpl(api);
      final result = await repo.searchAll(query: 'koi');

      expect(result.isSuccess, isTrue);
      final data = result.data!;
      expect(data.users, isEmpty);
      expect(data.usersError, isNotNull);
      expect(data.forSales.map((r) => r.id), ['f-1']);
      expect(data.auctions.map((r) => r.id), ['a-1']);
      expect(data.posts.map((r) => r.id), ['p-1']);
      expect(data.forSalesError, isNull);
      expect(data.auctionsError, isNull);
      expect(data.postsError, isNull);
      // Failed domain carries no continuation.
      expect(data.canLoadMoreUsers, isFalse);
    });

    test('3. for-sale fails while posts remain visible', () async {
      final api = _IsolatingApiStub()
        ..failForSale = Exception('es down');
      final repo = SearchRepositoryImpl(api);
      final result = await repo.searchAll(query: 'koi');

      expect(result.isSuccess, isTrue);
      final data = result.data!;
      expect(data.forSales, isEmpty);
      expect(data.forSalesError, isNotNull);
      expect(data.posts.map((r) => r.id), ['p-1']);
      expect(data.users.map((r) => r.id), ['u-1']);
      expect(data.auctions.map((r) => r.id), ['a-1']);
      expect(data.canLoadMoreForSales, isFalse);
    });

    test('4. auctions fail while users and posts remain visible', () async {
      final api = _IsolatingApiStub()
        ..failAuctions = Exception('auctions down');
      final repo = SearchRepositoryImpl(api);
      final result = await repo.searchAll(query: 'koi');

      expect(result.isSuccess, isTrue);
      final data = result.data!;
      expect(data.auctions, isEmpty);
      expect(data.auctionsError, isNotNull);
      expect(data.users.map((r) => r.id), ['u-1']);
      expect(data.posts.map((r) => r.id), ['p-1']);
      expect(data.canLoadMoreAuctions, isFalse);
    });

    test('5. posts fail while marketplace results remain visible', () async {
      final api = _IsolatingApiStub()..failPosts = Exception('posts down');
      final repo = SearchRepositoryImpl(api);
      final result = await repo.searchAll(query: 'koi');

      expect(result.isSuccess, isTrue);
      final data = result.data!;
      expect(data.posts, isEmpty);
      expect(data.postsError, isNotNull);
      expect(data.forSales.map((r) => r.id), ['f-1']);
      expect(data.auctions.map((r) => r.id), ['a-1']);
      expect(data.users.map((r) => r.id), ['u-1']);
      expect(data.canLoadMorePosts, isFalse);
    });

    test('6. multiple domains fail while successful domains remain', () async {
      final api = _IsolatingApiStub()
        ..failUsers = Exception('users down')
        ..failAuctions = Exception('auctions down');
      final repo = SearchRepositoryImpl(api);
      final result = await repo.searchAll(query: 'koi');

      expect(result.isSuccess, isTrue);
      final data = result.data!;
      expect(data.users, isEmpty);
      expect(data.auctions, isEmpty);
      expect(data.usersError, isNotNull);
      expect(data.auctionsError, isNotNull);
      expect(data.forSales.map((r) => r.id), ['f-1']);
      expect(data.posts.map((r) => r.id), ['p-1']);
      expect(data.hasDomainErrors, isTrue);
    });

    test('7. all domains fail → whole-query error (previous identity)', () async {
      final api = _IsolatingApiStub()
        ..failUsers = Exception('users down')
        ..failForSale = Exception('for-sale down')
        ..failAuctions = Exception('auctions down')
        ..failPosts = Exception('posts down');
      final repo = SearchRepositoryImpl(api);
      final result = await repo.searchAll(query: 'koi');

      expect(result.isError, isTrue);
      expect(result.error, contains('users down'));
    });

    test('8. successful empty differs from unavailable', () async {
      final api = _IsolatingApiStub()..failAuctions = Exception('es down');
      final repo = SearchRepositoryImpl(api);
      // users succeed with zero rows is covered at the notifier level;
      // here the failed domain must record an error while a succeeding
      // domain records none.
      final result = await repo.searchAll(query: 'koi');

      expect(result.isSuccess, isTrue);
      final data = result.data!;
      expect(data.auctions, isEmpty);
      expect(data.auctionsError, isNotNull);
      expect(data.usersError, isNull);
      expect(data.domainError(SearchResultType.auction), isNotNull);
      expect(data.domainError(SearchResultType.user), isNull);
      expect(
        data.domainError(SearchResultType.externalProduct),
        data.forSalesError,
      );
      expect(data.domainError(null), isNull);
    });

    test('9. HTTP 503 stays a domain error, never an empty success', () async {
      final api = _IsolatingApiStub()
        ..failAuctions = const StructuredApiException(
          message: 'Search is temporarily unavailable',
          code: 'SEARCH_UNAVAILABLE',
        );
      final repo = SearchRepositoryImpl(api);
      final result = await repo.searchAll(query: 'koi');

      expect(result.isSuccess, isTrue);
      final data = result.data!;
      expect(data.auctions, isEmpty);
      expect(data.auctionsError, isNotNull);
      expect(data.auctionsError!.code, 'SEARCH_UNAVAILABLE');
      // Healthy domains untouched by the 503.
      expect(data.users.map((r) => r.id), ['u-1']);
      expect(data.posts.map((r) => r.id), ['p-1']);
      expect(data.forSales.map((r) => r.id), ['f-1']);
    });

    test('10. malformed response does not discard healthy domains', () async {
      final api = _IsolatingApiStub()
        ..failForSale = FormatException('bad cursor');
      final repo = SearchRepositoryImpl(api);
      final result = await repo.searchAll(query: 'koi');

      expect(result.isSuccess, isTrue);
      final data = result.data!;
      expect(data.forSales, isEmpty);
      expect(data.forSalesError, isNotNull);
      expect(data.users.map((r) => r.id), ['u-1']);
      expect(data.auctions.map((r) => r.id), ['a-1']);
      expect(data.posts.map((r) => r.id), ['p-1']);
    });
  });

  group('notifier — state and pagination under partial failure', () {
    test('11. loading settles after mixed success/failure', () async {
      final repo = _ScriptedRepo([
        Result.success(
          UnifiedSearchResults(
            query: 'koi',
            usersError: const DomainSearchError(message: 'users down'),
          ),
        ),
      ]);
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');

      final state = container.read(searchProvider);
      expect(state.isSearching, isFalse);
      expect(state.error, isNull);
      expect(state.results, isNotNull);
      expect(state.results!.users, isEmpty);
      expect(state.results!.usersError, isNotNull);
    });

    test('12. retry replaces partial results without erasing', () async {
      final repo = _ScriptedRepo([
        Result.success(
          UnifiedSearchResults(
            query: 'koi',
            posts: [
              SearchResult(
                id: 'p1',
                type: SearchResultType.post,
                title: 'p1',
                createdAt: DateTime(2026),
              ),
            ],
            usersError: const DomainSearchError(message: 'users down'),
          ),
        ),
        Result.success(
          UnifiedSearchResults(
            query: 'koi',
            users: [_user('u1')],
            posts: [
              SearchResult(
                id: 'p1',
                type: SearchResultType.post,
                title: 'p1',
                createdAt: DateTime(2026),
              ),
            ],
          ),
        ),
      ]);
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');
      expect(
        container.read(searchProvider).results!.usersError,
        isNotNull,
      );

      await notifier.searchAll('koi');

      final state = container.read(searchProvider);
      expect(state.results!.users.map((r) => r.id), ['u1']);
      expect(state.results!.usersError, isNull);
      expect(state.results!.posts.map((r) => r.id), ['p1']);
      expect(state.error, isNull);
    });

    test('13. failed loadMore keeps existing rows and continuation', () async {
      final repo = _ScriptedRepo([
        Result.success(
          UnifiedSearchResults(
            query: 'koi',
            auctions: [
              SearchResult(
                id: 'a1',
                type: SearchResultType.auction,
                title: 'a1',
                createdAt: DateTime(2026),
              ),
            ],
            auctionsHasMore: true,
            auctionsNextPage: 2,
          ),
        ),
      ]);
      repo.auctionsPage = Result.error('auctions page 2 down');
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');

      await notifier.loadMoreAuctions();

      final state = container.read(searchProvider);
      expect(state.results!.auctions.map((r) => r.id), ['a1']);
      expect(state.isLoadingMoreAuctions, isFalse);
      expect(
        state.canLoadMoreAuctions,
        isTrue,
        reason: 'failure keeps retry possible',
      );
    });

    test('14. pagination stays isolated per domain under partial error',
        () async {
      final repo = _ScriptedRepo([
        Result.success(
          UnifiedSearchResults(
            query: 'koi',
            users: [_user('u1')],
            usersHasMore: true,
            usersNextPage: 2,
            auctionsError: const DomainSearchError(message: 'es down'),
          ),
        ),
      ]);
      repo.usersPage = Result.success(
        const UserSearchPage(
          items: [UserSearchResult(id: 'u2', username: 'two')],
          total: 3,
          limit: 1,
          offset: 1,
        ),
      );
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');

      await notifier.loadMoreUsers();

      final state = container.read(searchProvider);
      expect(state.results!.users.map((r) => r.id), ['u1', 'u2']);
      // The failed domain's error survives an unrelated domain's paging.
      expect(state.results!.auctionsError, isNotNull);
      expect(state.results!.auctions, isEmpty);
    });
  });

  group('widget — unavailable domain renders as error, not empty', () {
    testWidgets('failing users tab shows error; healthy posts tab renders',
        (tester) async {
      tester.view.physicalSize = const Size(900, 3200);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      final api = _IsolatingApiStub()..failUsers = Exception('users down');
      await tester.pumpWidget(
        ProviderScope(
          key: UniqueKey(),
          overrides: [
            searchApiServiceProvider.overrideWithValue(api),
            authControllerProvider.overrideWith(
              () => _GuestAuthController(),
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

      // Tab order: All(0) ForSale(1) Auctions(2) User(3) Post(4).
      final tabs = tester.widget<TabBar>(find.byType(TabBar));
      tabs.controller!.index = 3;
      await tester.pumpAndSettle();

      // Failing domain: canonical error surface, never the empty state.
      expect(find.byType(PageErrorState), findsOneWidget);
      expect(find.byType(EmptyState), findsNothing);

      // Healthy posts tab renders its rows.
      tabs.controller!.index = 4;
      await tester.pumpAndSettle();
      expect(find.text('caption-1'), findsWidgets);
      expect(find.byType(PageErrorState), findsNothing);
    });
  });
}

class _GuestAuthController extends AuthController {
  @override
  AuthState build() => const AuthStateUnauthenticated();
}
