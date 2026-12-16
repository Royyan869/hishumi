// Final Search Contract — locks the aggregation / isolation / filter-scope
// semantics.
//
//   - Global Search executes ALL four canonical domain searches in one query;
//     domains resolve INDEPENDENTLY (A2-1 fan-out isolation): a failed domain
//     records a per-domain error and NEVER discards the successful domains.
//     Only an all-four failure fails the whole query.
//   - Empty results are NOT a failure (empty ≠ error); a failed domain is
//     NOT an empty success (it carries a DomainSearchError).
//   - Commerce filters reach ONLY For Sale and Auction; Users/Posts are still
//     part of the query but ignore them.
//   - For Sale and Auction continuations are independent (paging one never
//     resets the other).

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/data/search_repository_impl.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';

class _StubApi implements SearchApiService {
  _StubApi({
    this.auctions,
    this.failAuctions = false,
    this.failAll = false,
    this.forSaleNextCursor,
    this.forSaleHasMore = false,
  });

  final AuctionSearchResponseDto? auctions;
  final bool failAuctions;
  final bool failAll;
  final String? forSaleNextCursor;
  final bool forSaleHasMore;

  int? auctionMin;
  int? auctionMax;
  String? auctionVariety;
  int usersCalls = 0;
  int postsCalls = 0;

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
    if (failAll) throw StateError('for-sale down');
    return ForSaleSearchResponseDto(
      forSales: const [],
      nextCursor: forSaleNextCursor,
      hasMore: forSaleHasMore,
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
    auctionMin = minPrice;
    auctionMax = maxPrice;
    auctionVariety = variety;
    if (failAll || failAuctions) {
      throw StateError('engine down');
    }
    return auctions ??
        AuctionSearchResponseDto(
          query: query,
          auctions: const [],
          total: 0,
          limit: limit,
          offset: offset,
        );
  }

  @override
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    usersCalls++;
    if (failAll) throw StateError('users down');
    return UserSearchResponseDto(
      query: query,
      users: const [],
      total: 0,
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
    postsCalls++;
    if (failAll) throw StateError('posts down');
    return PostSearchResponseDto(
      query: query,
      posts: const [],
      total: 0,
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

void main() {
  group('Global Search — fan-out isolation and empty semantics', () {
    test('all-empty domains are EMPTY, not a failure', () async {
      final repo = SearchRepositoryImpl(_StubApi());
      final result = await repo.searchAll(query: 'koi');

      expect(result.isError, isFalse);
      expect(result.data!.isEmpty, isTrue);
      expect(result.data!.hasDomainErrors, isFalse);
    });

    test('a single domain failure isolates (partial success + domain error)',
        () async {
      final repo = SearchRepositoryImpl(_StubApi(failAuctions: true));
      final result = await repo.searchAll(query: 'koi');

      expect(result.isError, isFalse);
      expect(result.data!.auctions, isEmpty);
      expect(result.data!.auctionsError, isNotNull);
      expect(result.data!.hasDomainErrors, isTrue);
      // The other domains still executed and carry no error.
      expect(result.data!.usersError, isNull);
      expect(result.data!.forSalesError, isNull);
      expect(result.data!.postsError, isNull);
    });

    test('all-four failure fails the whole query', () async {
      final repo = SearchRepositoryImpl(_StubApi(failAll: true));
      final result = await repo.searchAll(query: 'koi');

      expect(result.isError, isTrue);
    });
  });

  group('Global Search — commerce filter scope', () {
    test('filters reach Auction (and For Sale) only; Users/Posts still queried',
        () async {
      final api = _StubApi();
      final repo = SearchRepositoryImpl(api);

      await repo.searchAll(
        query: 'koi',
        filters: const SearchFilters(
          minPrice: 100,
          maxPrice: 200,
          variety: 'Kohaku',
        ),
      );

      // Commerce domain received the filters.
      expect(api.auctionMin, 100);
      expect(api.auctionMax, 200);
      expect(api.auctionVariety, 'Kohaku');

      // The atomic query still executed every domain.
      expect(api.usersCalls, 1);
      expect(api.postsCalls, 1);
    });
  });

  group('Global Search — continuations surface through searchAll', () {
    test('For Sale keyset continuation is carried', () async {
      final repo = SearchRepositoryImpl(
        _StubApi(forSaleNextCursor: 'cursor-ab', forSaleHasMore: true),
      );
      final results = (await repo.searchAll(query: 'koi')).data!;

      expect(results.forSalesHasMore, isTrue);
      expect(results.forSalesNextCursor, 'cursor-ab');
    });

    test('Auction exact-total continuation is carried', () async {
      final repo = SearchRepositoryImpl(
        _StubApi(
          auctions: const AuctionSearchResponseDto(
            query: 'koi',
            auctions: [],
            total: 57,
            limit: 20,
            offset: 0,
          ),
        ),
      );
      final results = (await repo.searchAll(query: 'koi')).data!;

      expect(results.auctionsHasMore, isTrue);
      expect(results.auctionsNextPage, 2);
    });
  });

  group('Global Search — per-domain continuations are independent', () {
    test('For Sale and Auction continuations coexist and do not reset', () {
      const results = UnifiedSearchResults(
        query: 'koi',
        forSalesNextCursor: 'cursor-1',
        forSalesHasMore: true,
        auctionsHasMore: true,
        auctionsNextPage: 2,
      );

      expect(results.canLoadMoreForSales, isTrue);
      expect(results.canLoadMoreAuctions, isTrue);
    });

    test('a terminal Auction does not imply a terminal For Sale', () {
      const results = UnifiedSearchResults(
        query: 'koi',
        forSalesNextCursor: 'cursor-1',
        forSalesHasMore: true,
        auctionsHasMore: false,
      );

      expect(results.canLoadMoreForSales, isTrue);
      expect(results.canLoadMoreAuctions, isFalse);
    });
  });
}
