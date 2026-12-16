import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/search_repository_impl.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';

class _FakeSearchApiService implements SearchApiService {
  @override
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    return const UserSearchResponseDto(
      query: '',
      users: [],
      total: 0,
      limit: 20,
      offset: 0,
    );
  }

  @override
  Future<PostSearchResponseDto> searchPosts({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    return const PostSearchResponseDto(
      query: '',
      posts: [],
      total: 0,
      limit: 20,
      offset: 0,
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
    return ForSaleSearchResponseDto(
      forSales: const [],
      nextCursor: null,
      hasMore: false,
      promotedItems: const [
        PromotedSearchItemDto(
          type: 'promoted_for_sale',
          contractId: 'pi-for-sale',
          targetType: 'for_sale',
          injectAt: 0,
          title: 'Promoted for-sale',
          imageUrl: 'https://example.com/for-sale.jpg',
          sellerUsername: 'seller_user',
          forSaleId: 'for-sale-1',
          pricePerUnit: 150000,
        ),
      ],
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
    return AuctionSearchResponseDto(
      query: query,
      auctions: const [],
      total: 0,
      limit: limit,
      offset: offset,
      promotedItems: const [
        PromotedSearchItemDto(
          type: 'promoted_auction',
          contractId: 'pi-auction',
          targetType: 'auction',
          injectAt: 0,
          title: 'Promoted auction',
          imageUrl: 'https://example.com/auction.jpg',
          sellerUsername: 'seller_user',
          auctionId: 'auction-1',
          startPrice: 250000,
        ),
      ],
    );
  }

  @override
  Future<List<SearchHistoryDto>> getSearchHistory({int limit = 20}) async {
    return const [];
  }

  @override
  Future<void> clearSearchHistory() async {}

  @override
  Future<void> saveSearchHistory({required String query}) async {}

  @override
  Future<void> deleteSearchHistoryItem(String historyId) async {}
}

void main() {
  test('promoted search uses split seller identity', () async {
    final repository = SearchRepositoryImpl(_FakeSearchApiService());

    final result = await repository.searchAll(
      query: 'koi',
      filters: const SearchFilters(),
      limit: 8,
    );

    expect(result.error, isNull);

    final data = result.data!;
    final promotedForSale = data.forSales.singleWhere(
      (item) => item.contractId == 'pi-for-sale',
    );
    final promotedAuction = data.auctions.singleWhere(
      (item) => item.contractId == 'pi-auction',
    );

    expect(promotedForSale.subtitle, '@seller_user');
    expect(promotedAuction.subtitle, '@seller_user');
    // No flat allResults authority: promoted items are counted across the
    // canonical domain collections that back the All sections.
    final promotedAcrossDomains =
        data.forSales.where((item) => item.isPromoted).length +
        data.auctions.where((item) => item.isPromoted).length +
        data.users.where((item) => item.isPromoted).length +
        data.posts.where((item) => item.isPromoted).length;
    expect(promotedAcrossDomains, 2);
  });
}
