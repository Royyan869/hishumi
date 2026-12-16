// Search Behavior Refactor — consumer paging + continuation contract.
//
// Proves the behavior required by HANDOFF_FINAL_SEARCH_CONTRACT.md:
//   - Users and Posts expose and consume continuation like For Sale/Auction.
//   - Per-domain pagination is independent (paging one never resets another).
//   - Load-more appends without duplicates and never removes visible rows.
//   - A load-more failure keeps the existing results and the retry affordance.
//   - A new canonical query supersedes an in-flight load-more.
//   - Posts treat an empty / all-tombstoned page as terminal even when the
//     backend's pre-enforcement `has_more` is still true.

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/data/search_repository_impl.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/features/search/search/domain/repositories/search_repository.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/features/search/search/presentation/providers/search_notifier.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

SearchResult _user(String id) => SearchResult(
  id: id,
  type: SearchResultType.user,
  title: '@$id',
  createdAt: DateTime(2026),
);

SearchResult _auction(String id) =>
    SearchResult(id: id, type: SearchResultType.auction, title: 'A$id', createdAt: DateTime(2026));

SearchResult _forSale(String id) =>
    SearchResult(id: id, type: SearchResultType.forSale, title: 'F$id', createdAt: DateTime(2026));

SearchResult _post(String id) =>
    SearchResult(id: id, type: SearchResultType.post, title: 'P$id', createdAt: DateTime(2026));

PostSearchResult _rawPost(String id, {bool removed = false}) => PostSearchResult(
  id: id,
  title: 'raw-$id',
  status: 'active',
  lifecycle: removed ? ContentLifecycle.removed : ContentLifecycle.active,
  authorId: 'a-$id',
  authorUsername: 'author-$id',
  createdAt: DateTime(2026),
);

// ===========================================================================
// Repository-level: API -> page -> UnifiedSearchResults continuation.
// ===========================================================================

class _ApiStub implements SearchApiService {
  _ApiStub({this.usersTotal = 0, this.postsTotal = 0});
  final int usersTotal;
  final int postsTotal;

  @override
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async => UserSearchResponseDto(
    query: query,
    users: const [],
    total: usersTotal,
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
    total: postsTotal,
    limit: limit,
    offset: offset,
  );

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
  }) async => AuctionSearchResponseDto(
    query: query,
    auctions: const [],
    total: 0,
    limit: limit,
    offset: offset,
  );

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
  }) async => const ForSaleSearchResponseDto(forSales: []);

  @override
  Future<List<SearchHistoryDto>> getSearchHistory({int limit = 20}) async => const [];

  @override
  Future<void> clearSearchHistory() async {}

  @override
  Future<void> saveSearchHistory({required String query}) async {}

  @override
  Future<void> deleteSearchHistoryItem(String historyId) async {}
}

// ===========================================================================
// Notifier-level: fake repository with controllable page queues.
// ===========================================================================

class _FakeRepo implements SearchRepository {
  UnifiedSearchResults? all;
  final List<UserSearchPage> userPages = [];
  final List<PostSearchPage> postPages = [];
  Completer<UserSearchPage>? usersGate;
  bool failUsers = false;
  int userCalls = 0;

  @override
  Future<Result<UnifiedSearchResults>> searchAll({
    required String query,
    SearchFilters? filters,
    int limit = 20,
  }) async => Result.success(all!);

  @override
  Future<Result<UserSearchPage>> searchUsers({
    required String query,
    int page = 1,
    int pageSize = 20,
  }) async {
    userCalls++;
    if (failUsers) return Result.error('users down');
    if (usersGate != null) return Result.success(await usersGate!.future);
    return Result.success(userPages.removeAt(0));
  }

  @override
  Future<Result<PostSearchPage>> searchPosts({
    required String query,
    int page = 1,
    int pageSize = 20,
  }) async => Result.success(postPages.removeAt(0));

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
  }) async => Result.success(AuctionSearchPage());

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
  }) async => Result.success(ForSaleSearchPage());
}

Future<ProviderContainer> _containerWith(_FakeRepo repo) async {
  final container = ProviderContainer(
    overrides: [searchRepositoryProvider.overrideWithValue(repo)],
  );
  // SearchNotifier is an autoDispose provider: hold a subscription so the
  // state survives across reads within a test.
  final sub = container.listen(searchProvider, (_, _) {});
  addTearDown(sub.close);
  addTearDown(container.dispose);
  return container;
}

void main() {
  group('repository — Users/Posts page continuation surfaces through searchAll', () {
    test('searchAll carries users + posts offset continuation', () async {
      final repo = SearchRepositoryImpl(_ApiStub(usersTotal: 57, postsTotal: 57));
      final results = (await repo.searchAll(query: 'koi')).data!;

      expect(results.usersHasMore, isTrue);
      expect(results.usersNextPage, 2);
      expect(results.postsHasMore, isTrue);
      expect(results.postsNextPage, 2);
      expect(results.canLoadMoreUsers, isTrue);
      expect(results.canLoadMorePosts, isTrue);
    });

    test('searchUsers/searchPosts return pages with exact metadata', () async {
      final repo = SearchRepositoryImpl(_ApiStub(usersTotal: 57, postsTotal: 41));

      final users = (await repo.searchUsers(query: 'koi')).data!;
      expect(users.total, 57);
      expect(users.hasMore, isTrue);
      expect(users.nextPage, 2);

      final posts = (await repo.searchPosts(query: 'koi')).data!;
      expect(posts.total, 41);
      expect(posts.hasMore, isTrue);
    });
  });

  group('notifier — Users load-more', () {
    test('appends new rows, dedupes, and advances continuation', () async {
      final repo = _FakeRepo()
        ..all = UnifiedSearchResults(
          query: 'koi',
          users: [_user('u1'), _user('u2')],
          usersHasMore: true,
          usersNextPage: 2,
        )
        ..userPages.add(
          const UserSearchPage(
            items: [UserSearchResult(id: 'u2', username: 'two'), UserSearchResult(id: 'u3', username: 'three')],
            total: 5,
            limit: 2,
            offset: 2,
          ),
        );
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');

      await notifier.loadMoreUsers();

      final state = container.read(searchProvider);
      expect(state.results!.users.map((r) => r.id), ['u1', 'u2', 'u3']);
      expect(state.isLoadingMoreUsers, isFalse);
      expect(state.results!.usersHasMore, isTrue);
      expect(state.results!.usersNextPage, 3);
    });

    test('failure preserves visible rows and the retry affordance', () async {
      final repo = _FakeRepo()
        ..all = UnifiedSearchResults(
          query: 'koi',
          users: [_user('u1')],
          usersHasMore: true,
          usersNextPage: 2,
        )
        ..failUsers = true;
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');

      await notifier.loadMoreUsers();

      final state = container.read(searchProvider);
      expect(state.results!.users.map((r) => r.id), ['u1']);
      expect(state.isLoadingMoreUsers, isFalse);
      expect(state.canLoadMoreUsers, isTrue, reason: 'failure keeps retry possible');
    });
  });

  group('notifier — Posts load-more terminal semantics', () {
    test('an empty visible page is terminal despite pre-enforcement has_more',
        () async {
      final repo = _FakeRepo()
        ..all = UnifiedSearchResults(
          query: 'koi',
          posts: [_post('p1')],
          postsHasMore: true,
          postsNextPage: 2,
        )
        ..postPages.add(
          const PostSearchPage(items: [], total: 50, limit: 20, offset: 20),
        );
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');

      await notifier.loadMorePosts();

      final state = container.read(searchProvider);
      expect(state.results!.posts.map((r) => r.id), ['p1']);
      expect(state.results!.postsHasMore, isFalse);
      expect(state.canLoadMorePosts, isFalse);
    });

    test('an all-tombstoned page is terminal and never appended', () async {
      final repo = _FakeRepo()
        ..all = UnifiedSearchResults(
          query: 'koi',
          posts: [_post('p1')],
          postsHasMore: true,
          postsNextPage: 2,
        )
        ..postPages.add(
          PostSearchPage(
            items: [_rawPost('p_removed', removed: true)],
            total: 50,
            limit: 20,
            offset: 20,
          ),
        );
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');

      await notifier.loadMorePosts();

      final state = container.read(searchProvider);
      expect(state.results!.posts.map((r) => r.id), ['p1']);
      expect(state.results!.postsHasMore, isFalse);
    });
  });

  group('notifier — independent per-domain pagination', () {
    test('paging Users preserves For Sale / Auction / Posts continuation',
        () async {
      final repo = _FakeRepo()
        ..all = UnifiedSearchResults(
          query: 'koi',
          users: [_user('u1')],
          usersHasMore: true,
          usersNextPage: 2,
          forSales: [_forSale('f1')],
          forSalesNextCursor: 'cursor-1',
          forSalesHasMore: true,
          auctions: [_auction('a1')],
          auctionsHasMore: true,
          auctionsNextPage: 2,
          posts: [_post('p1')],
          postsHasMore: true,
          postsNextPage: 2,
        )
        ..userPages.add(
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

      final r = container.read(searchProvider).results!;
      expect(r.users.map((x) => x.id), ['u1', 'u2']);
      expect(r.forSalesNextCursor, 'cursor-1');
      expect(r.forSalesHasMore, isTrue);
      expect(r.auctionsHasMore, isTrue);
      expect(r.auctionsNextPage, 2);
      expect(r.postsHasMore, isTrue);
      expect(r.postsNextPage, 2);
    });
  });

  group('notifier — query supersession', () {
    test('a new query drops an in-flight load-more and clears the loading flag',
        () async {
      final repo = _FakeRepo()
        ..all = UnifiedSearchResults(
          query: 'koi',
          users: [_user('u1')],
          usersHasMore: true,
          usersNextPage: 2,
        );
      final container = await _containerWith(repo);
      final notifier = container.read(searchProvider.notifier);
      await notifier.searchAll('koi');

      final gate = Completer<UserSearchPage>();
      repo.usersGate = gate;
      final stale = notifier.loadMoreUsers();
      expect(container.read(searchProvider).isLoadingMoreUsers, isTrue);

      // A new canonical query supersedes the in-flight page.
      repo.all = UnifiedSearchResults(query: 'kucing', users: [_user('uNew')]);
      await notifier.searchAll('kucing');

      // The stale page resolves late; it must not append into the new query.
      gate.complete(
        const UserSearchPage(
          items: [UserSearchResult(id: 'uStale', username: 'stale')],
          total: 9,
          limit: 1,
          offset: 1,
        ),
      );
      await stale;

      final state = container.read(searchProvider);
      expect(state.results!.query, 'kucing');
      expect(state.results!.users.map((r) => r.id), ['uNew']);
      expect(state.isLoadingMoreUsers, isFalse);
    });
  });
}
