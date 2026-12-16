import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/data/search_repository_impl.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';

class _OverlappingPromotedSearchApiService implements SearchApiService {
  final Completer<void> forSaleASeen = Completer<void>();
  final Completer<void> forSaleBSeen = Completer<void>();
  final Completer<void> releaseAuctionA = Completer<void>();
  final Completer<void> releaseAuctionB = Completer<void>();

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
    final promotedId = query == 'A'
        ? 'pi-A-fixed-price-sale'
        : 'pi-B-fixed-price-sale';
    final seen = query == 'A' ? forSaleASeen : forSaleBSeen;
    if (!seen.isCompleted) {
      seen.complete();
    }

    return ForSaleSearchResponseDto(
      forSales: const [],
      nextCursor: null,
      hasMore: false,
      promotedItems: [
        PromotedSearchItemDto(
          type: 'promoted_for_sale',
          contractId: promotedId,
          targetType: 'for_sale',
          injectAt: 0,
          title: 'Promoted for-sale $query',
          imageUrl: 'https://example.com/$query-for-sale.jpg',
          forSaleId: 'for-sale-$query',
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
    if (query == 'A') {
      await releaseAuctionA.future;
    } else {
      await releaseAuctionB.future;
    }

    final promotedId = query == 'A' ? 'pi-A-auction' : 'pi-B-auction';
    return AuctionSearchResponseDto(
      query: query,
      auctions: const [],
      total: 0,
      limit: limit,
      offset: offset,
      promotedItems: [
        PromotedSearchItemDto(
          type: 'promoted_auction',
          contractId: promotedId,
          targetType: 'auction',
          injectAt: 0,
          title: 'Promoted auction $query',
          imageUrl: 'https://example.com/$query-auction.jpg',
          auctionId: 'auction-$query',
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
  test(
    'overlapping searchAll calls keep promoted sidecar request-local',
    () async {
      final api = _OverlappingPromotedSearchApiService();
      final repository = SearchRepositoryImpl(api);

      final searchAFuture = repository.searchAll(
        query: 'A',
        filters: const SearchFilters(),
      );
      await api.forSaleASeen.future;

      final searchBFuture = repository.searchAll(
        query: 'B',
        filters: const SearchFilters(),
      );
      await api.forSaleBSeen.future;

      api.releaseAuctionB.complete();
      final resultB = await searchBFuture;

      api.releaseAuctionA.complete();
      final resultA = await searchAFuture;

      expect(resultA.error, isNull);
      expect(resultB.error, isNull);

      final forSaleA = resultA.data!.forSales.singleWhere(
        (item) => item.isPromoted,
      );
      final auctionA = resultA.data!.auctions.singleWhere(
        (item) => item.isPromoted,
      );
      final forSaleB = resultB.data!.forSales.singleWhere(
        (item) => item.isPromoted,
      );
      final auctionB = resultB.data!.auctions.singleWhere(
        (item) => item.isPromoted,
      );

      expect(forSaleA.contractId, 'pi-A-fixed-price-sale');
      expect(auctionA.contractId, 'pi-A-auction');
      expect(forSaleB.contractId, 'pi-B-fixed-price-sale');
      expect(auctionB.contractId, 'pi-B-auction');
    },
  );
}
