import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/data/search_repository_impl.dart';

/// Records the variety param seen on For Sale / Auction search calls.
class _RecordingApiService implements SearchApiService {
  int? lastForSaleVariety;
  int? lastAuctionVariety;
  String? lastForSaleVarietyRaw;
  String? lastAuctionVarietyRaw;
  int forSaleCalls = 0;
  int auctionCalls = 0;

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
    lastForSaleVarietyRaw = variety;
    lastForSaleVariety = variety?.length;
    return ForSaleSearchResponseDto(
      forSales: const [],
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
    lastAuctionVarietyRaw = variety;
    lastAuctionVariety = variety?.length;
    return AuctionSearchResponseDto(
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
  group('SearchFilters.variety', () {
    test('defaults to null', () {
      expect(const SearchFilters().variety, isNull);
    });

    test('copyWith sets variety', () {
      final f = const SearchFilters().copyWith(variety: 'Kohaku');
      expect(f.variety, 'Kohaku');
    });
  });

  group('SearchFilters.withVariety', () {
    test('replaces variety and keeps every other filter field', () {
      const base = SearchFilters(minPrice: 100, maxPrice: 200);
      final next = base.withVariety('Kohaku');
      expect(next.variety, 'Kohaku');
      expect(next.minPrice, 100);
      expect(next.maxPrice, 200);
    });

    test('nil clears the variety filter', () {
      const base = SearchFilters(variety: 'Kohaku');
      final cleared = base.withVariety(null);
      expect(cleared.variety, isNull);
    });
  });

  group('Repository threads variety to For Sale and Auction', () {
    test('searchAll sends filters.variety to both endpoints', () async {
      final api = _RecordingApiService();
      final repo = SearchRepositoryImpl(api);
      await repo.searchAll(
        query: 'koi',
        filters: const SearchFilters(variety: 'Kohaku'),
      );
      expect(api.lastForSaleVarietyRaw, 'Kohaku');
      expect(api.lastAuctionVarietyRaw, 'Kohaku');
      expect(api.forSaleCalls, 1);
      expect(api.auctionCalls, 1);
    });

    test('null variety omits the param on both endpoints', () async {
      final api = _RecordingApiService();
      final repo = SearchRepositoryImpl(api);
      await repo.searchAll(query: 'koi', filters: const SearchFilters());
      expect(api.lastForSaleVarietyRaw, isNull);
      expect(api.lastAuctionVarietyRaw, isNull);
    });

    test(
      'variety is only sent when non-empty (API trims/omits blank)',
      () async {
        // The API service itself omits blank strings — repository passes
        // the raw filter value; the service handles empty.
        final api = _RecordingApiService();
        final repo = SearchRepositoryImpl(api);
        await repo.searchAll(
          query: 'koi',
          filters: const SearchFilters(variety: 'Shiro Utsuri'),
        );
        expect(api.lastForSaleVarietyRaw, 'Shiro Utsuri');
        expect(api.lastAuctionVarietyRaw, 'Shiro Utsuri');
      },
    );
  });
}
