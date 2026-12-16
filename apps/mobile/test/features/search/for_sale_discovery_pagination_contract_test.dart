// S2 — For Sale discovery pagination contract.
//
// Proves the two halves of the converged contract:
//
//   BROWSE (GET /api/v1/for-sale): page/limit + exact `total` + `has_more`.
//     A page length is never presented as a total, and a listing response
//     carries no dishonest metadata fallback.
//
//   SEARCH (GET /api/v1/search/for-sale): opaque keyset cursor + `has_more`.
//     The cursor must reach the caller — dropping it makes every result past
//     page one unreachable, which was the proven S2 gap.

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/features/search/search/domain/repositories/search_repository.dart';

void main() {
  group('S2 — browse list response carries honest page metadata', () {
    test('exact total and has_more are read from the wire, never page length',
        () {
      final dto = ForSaleListResponseDto.fromJson(const <String, dynamic>{
        'for_sales': <Map<String, dynamic>>[],
        'page': 2,
        'limit': 2,
        'total': 57,
        'has_more': true,
      });

      // A 0-length page with total 57 must NOT report 0 as the total.
      expect(dto.forSales, isEmpty);
      expect(dto.total, 57);
      expect(dto.hasMore, isTrue);
      expect(dto.page, 2);
    });

    test('terminal page: has_more false and total covers the whole set', () {
      final dto = ForSaleListResponseDto.fromJson(const <String, dynamic>{
        'for_sales': <Map<String, dynamic>>[],
        'page': 3,
        'limit': 20,
        'total': 41,
        'has_more': false,
      });

      expect(dto.total, 41);
      expect(dto.hasMore, isFalse);
    });

    test('a browse payload no longer accepts an auction list key', () {
      // `for_sales` / envelope `data` only — this is a For Sale DTO, so an
      // `auctions` key is not a tolerated second contract.
      final dto = ForSaleListResponseDto.fromJson(const <String, dynamic>{
        'auctions': <Map<String, dynamic>>[],
        'total': 3,
        'has_more': true,
      });

      expect(dto.forSales, isEmpty);
      expect(dto.total, 3);
    });

    test('absent has_more is derived conservatively from the exact total', () {
      final dto = ForSaleListResponseDto.fromJson(const <String, dynamic>{
        'for_sales': <Map<String, dynamic>>[],
        'page': 1,
        'limit': 1,
        'total': 5,
      });

      // 5 eligible rows, 0 delivered -> another page certainly exists.
      expect(dto.hasMore, isTrue);
    });
  });

  group('S2 — For Sale search page exposes its keyset continuation', () {
    test('page carries items, next cursor and has_more together', () {
      const page = ForSaleSearchPage(
        items: <ForSaleSearchResult>[],
        nextCursor: 'cursor-2',
        hasMore: true,
      );

      expect(page.items, isEmpty);
      expect(page.nextCursor, 'cursor-2');
      expect(page.hasMore, isTrue);
    });

    test('terminal page signals no continuation', () {
      const page = ForSaleSearchPage(
        items: <ForSaleSearchResult>[],
        hasMore: false,
      );

      expect(page.nextCursor, isNull);
      expect(page.hasMore, isFalse);
    });

    test('the canonical search DTO still parses the cursor contract', () {
      final dto = ForSaleSearchResponseDto.fromJson(const <String, dynamic>{
        'for_sales': <Map<String, dynamic>>[],
        'next_cursor': 'cursor-7',
        'has_more': true,
      });

      expect(dto.nextCursor, 'cursor-7');
      expect(dto.hasMore, isTrue);
    });
  });

  group('S2 — unified results expose the For Sale continuation', () {
    test('canLoadMoreForSales requires BOTH hasMore and a cursor', () {
      const withoutCursor = UnifiedSearchResults(
        query: 'koi',
        forSalesHasMore: true,
      );
      expect(withoutCursor.canLoadMoreForSales, isFalse);

      const withCursor = UnifiedSearchResults(
        query: 'koi',
        forSalesNextCursor: 'cursor-1',
        forSalesHasMore: true,
      );
      expect(withCursor.canLoadMoreForSales, isTrue);

      const noMore = UnifiedSearchResults(
        query: 'koi',
        forSalesNextCursor: 'cursor-1',
        forSalesHasMore: false,
      );
      expect(noMore.canLoadMoreForSales, isFalse);
    });

    test('default unified results do not claim a continuation', () {
      const results = UnifiedSearchResults(query: 'koi');
      expect(results.forSalesHasMore, isFalse);
      expect(results.forSalesNextCursor, isNull);
      expect(results.canLoadMoreForSales, isFalse);
    });
  });
}
