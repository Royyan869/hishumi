// S3 — Auction discovery pagination contract.
//
// Proves the converged contract between GET /api/v1/search/auctions and the
// Search Auction consumer:
//
//   - the backend emits `{ auctions, total, limit, offset }` with an EXACT
//     eligible `total` (not this page's length);
//   - the repository surfaces that total as an [AuctionSearchPage] and the
//     unified result set carries the offset continuation, so results past
//     page one are reachable (the proven S3 gap: they were dropped);
//   - continuation is derived from the exact total, so a SHORT page is not
//     mistaken for a terminal one.

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/data/search_repository_impl.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';

SearchApiService _apiWithAuctions(AuctionSearchResponseDto auctions) =>
    _StubApiService(auctions);

Map<String, dynamic> _auctionRow(String id) => <String, dynamic>{
  'id': id,
  'seller_id': 'seller-1',
  'product_id': 'product-1',
  'title': 'Kohaku Auction $id',
  'description': 'desc',
  'start_price': 100000,
  'current_bid': 150000,
  'buy_now_price': null,
  'start_at': '2026-11-01T00:00:00Z',
  'end_at': '2026-11-02T00:00:00Z',
  'status': 'active',
  'bid_count': 3,
  'created_at': '2026-10-30T00:00:00Z',
};

AuctionSearchResponseDto _response({
  required int total,
  required int offset,
  required int limit,
  required int rows,
}) => AuctionSearchResponseDto.fromJson(<String, dynamic>{
  'query': 'kohaku',
  'auctions': <Map<String, dynamic>>[
    for (var i = 0; i < rows; i++) _auctionRow('auction-$offset-$i'),
  ],
  'total': total,
  'limit': limit,
  'offset': offset,
});

class _StubApiService implements SearchApiService {
  final AuctionSearchResponseDto auctions;
  _StubApiService(this.auctions);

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
  }) async => auctions;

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
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async =>
      UserSearchResponseDto(query: query, users: const [], total: 0, limit: limit, offset: offset);

  @override
  Future<PostSearchResponseDto> searchPosts({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async =>
      PostSearchResponseDto(query: query, posts: const [], total: 0, limit: limit, offset: offset);

  @override
  Future<List<SearchHistoryDto>> getSearchHistory({int limit = 20}) async => const [];

  @override
  Future<void> clearSearchHistory() async {}

  @override
  Future<void> saveSearchHistory({required String query}) async {}

  @override
  Future<void> deleteSearchHistoryItem(String historyId) async {}
}

void main() {
  group('S3 — auction wire page carries the exact total, not the page length', () {
    test('short page with eligible rows remaining is not terminal', () {
      final dto = _response(total: 57, offset: 0, limit: 20, rows: 3);
      expect(dto.total, 57);
      expect(dto.auctions.length, 3);
      expect(dto.hasMore, isTrue, reason: '3 of 57 → more remain');
    });

    test('terminal page: offset + delivered == total', () {
      final dto = _response(total: 3, offset: 0, limit: 20, rows: 3);
      expect(dto.hasMore, isFalse);
    });
  });

  group('S3 — repository surfaces the auction continuation', () {
    test('searchAuctions returns an AuctionSearchPage carrying total', () async {
      final repo = SearchRepositoryImpl(
        _apiWithAuctions(_response(total: 57, offset: 0, limit: 20, rows: 20)),
      );

      final result = await repo.searchAuctions(query: 'kohaku');
      final page = result.data!;

      expect(page.items.length, 20);
      expect(page.total, 57);
      expect(page.offset, 0);
      expect(page.limit, 20);
      expect(page.hasMore, isTrue);
      expect(page.nextPage, 2);
    });

    test('terminal auction page reports no continuation', () async {
      final repo = SearchRepositoryImpl(
        _apiWithAuctions(_response(total: 20, offset: 0, limit: 20, rows: 20)),
      );

      final page = (await repo.searchAuctions(query: 'kohaku')).data!;
      expect(page.hasMore, isFalse);
    });

    test('searchAll exposes the auction offset continuation', () async {
      final repo = SearchRepositoryImpl(
        _apiWithAuctions(_response(total: 57, offset: 0, limit: 20, rows: 2)),
      );

      final results = (await repo.searchAll(query: 'kohaku')).data!;
      expect(results.auctionsHasMore, isTrue);
      expect(results.auctionsNextPage, 2);
      expect(results.canLoadMoreAuctions, isTrue);
    });
  });

  group('S3 — unified continuation requires BOTH flags', () {
    test('hasMore without a next page cannot load', () {
      const results = UnifiedSearchResults(
        query: 'koi',
        auctionsHasMore: true,
      );
      expect(results.canLoadMoreAuctions, isFalse);
    });

    test('next page without hasMore cannot load', () {
      const results = UnifiedSearchResults(
        query: 'koi',
        auctionsNextPage: 2,
      );
      expect(results.canLoadMoreAuctions, isFalse);
    });

    test('default unified results do not claim an auction continuation', () {
      const results = UnifiedSearchResults(query: 'koi');
      expect(results.auctionsHasMore, isFalse);
      expect(results.auctionsNextPage, isNull);
      expect(results.canLoadMoreAuctions, isFalse);
    });
  });
}
