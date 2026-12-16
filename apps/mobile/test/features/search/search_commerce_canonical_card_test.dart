// Search commerce canonical card integration.
//
// Proves:
//   - The search wire row builds a REAL `ForSale`/`Auction` domain entity via
//     the SAME Marketplace mappers (no fabricated values).
//   - The For Sale / Auction search tabs render the canonical Marketplace
//     `ForSaleCard` / `AuctionCard`.
//   - A row without the canonical fields is NOT turned into a fabricated card
//     (it falls back to the canonical Search row).

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_card.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/widgets/for_sale_card.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_state.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/mappers/search_commerce_canonical_mapper.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/features/search/search/presentation/screens/search_results_screen.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/generated/app_localizations.dart';

const _guestAuth = AuthStateUnauthenticated();

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => _guestAuth;
}

Map<String, dynamic> _media() => <String, dynamic>{
  'id': 'm1',
  'type': 'image',
  'url': 'https://cdn.example/x.jpg',
  'position': 0,
  'thumbnail_url': 'https://cdn.example/x.jpg',
  'status': 'ready',
};

Map<String, dynamic> _fullForSaleRow() => <String, dynamic>{
  'id': 'fs-1',
  'product_id': 'p-1',
  'seller_id': 's-1',
  'title': 'Kohaku Jumbo',
  'description': 'desc',
  'media_urls': ['https://cdn.example/x.jpg'],
  'canonical_media': [_media()],
  'variety': 'Kohaku',
  'size_cm': 45,
  'age_months': 12,
  'gender': 'female',
  'breeder': null,
  'bloodline': null,
  'certificates': <String>[],
  'price': 150000,
  'quantity': 3,
  'inventory_model': 'inventory',
  'negotiation_enabled': true,
  'visibility': 'public',
  'status': 'active',
  'preparation_time': '1_3_days',
  'created_at': '2026-01-01T00:00:00Z',
  'updated_at': '2026-01-02T00:00:00Z',
  'seller_username': 'alice',
  'seller_farm_name': 'Alice Farm',
  'seller_avatar_url': null,
};

Map<String, dynamic> _fullAuctionRow() => <String, dynamic>{
  'id': 'a-1',
  'seller_id': 's-1',
  'product_id': 'p-1',
  'title': 'Kohaku Auction',
  'description': 'desc',
  'start_price': 100000,
  'bid_increment': 10000,
  'buy_now_price': 300000,
  'current_bid': 150000,
  'start_at': '2026-01-01T00:00:00Z',
  'end_at': '2026-01-02T00:00:00Z',
  'status': 'active',
  'bid_count': 5,
  'created_at': '2026-01-01T00:00:00Z',
  'updated_at': '2026-01-01T01:00:00Z',
  'seller_username': 'alice',
  'seller_farm_name': 'Alice Farm',
  'seller_avatar_url': null,
  'canonical_media': [_media()],
  'variety': 'Kohaku',
  'size_cm': 45,
  'age_months': 12,
  'gender': 'female',
  'breeder': null,
  'bloodline': null,
  'certificates': <String>[],
  'preparation_time': '1_3_days',
};

class _FakeApi implements SearchApiService {
  _FakeApi({this.forSaleRow, this.auctionRow});
  final Map<String, dynamic>? forSaleRow;
  final Map<String, dynamic>? auctionRow;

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
  }) async => ForSaleSearchResponseDto.fromJson(<String, dynamic>{
    'for_sales': [?forSaleRow],
    'has_more': false,
  });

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
  }) async => AuctionSearchResponseDto.fromJson(<String, dynamic>{
    'auctions': [?auctionRow],
    'total': auctionRow == null ? 0 : 1,
    'limit': limit,
    'offset': offset,
  });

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

Future<void> _pump(
  WidgetTester tester,
  _FakeApi api,
  SearchResultType type,
) async {
  tester.view.physicalSize = const Size(900, 3200);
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
        home: Scaffold(
          body: SearchResultsScreen(query: 'koi', initialType: type),
        ),
      ),
    ),
  );
  // Post-frame dispatches the canonical search; settle the async result.
  // No pumpAndSettle: the auction card runs a live countdown ticker.
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 350));
}

void main() {
  group('search wire → canonical entity (no fabrication)', () {
    test('For Sale row builds a real ForSale', () {
      final forSale = canonicalForSaleFromSearchRow(_fullForSaleRow());
      expect(forSale, isNotNull);
      expect(forSale!.forSaleId, 'fs-1');
      expect(forSale.title, 'Kohaku Jumbo');
      expect(forSale.price, 150000);
      expect(forSale.stock, 3);
      expect(forSale.inventoryModel, ForSaleInventoryModel.inventory);
      expect(forSale.status, ForSaleStatus.active);
      expect(forSale.variety, 'Kohaku');
      expect(forSale.sizeCm, 45);
      expect(forSale.isNegotiable, isTrue);
      expect(forSale.media, isNotEmpty);
    });

    test('Auction row builds a real Auction', () {
      final auction = canonicalAuctionFromSearchRow(_fullAuctionRow());
      expect(auction, isNotNull);
      expect(auction!.id, 'a-1');
      expect(auction.openingBid, 100000);
      expect(auction.bidIncrement, 10000);
      expect(auction.currentBid, 150000);
      expect(auction.bidCount, 5);
      expect(auction.koiDetails.variety, 'Kohaku');
      expect(auction.koiDetails.sizeInCm, 45);
      expect(auction.media, isNotEmpty);
    });

    test('a row without canonical fields is NOT fabricated', () {
      expect(canonicalForSaleFromSearchRow(const {'id': 'x'}), isNull);
      expect(canonicalAuctionFromSearchRow(const {'id': 'x'}), isNull);
    });
  });

  group('commerce search renders canonical Marketplace cards', () {
    testWidgets('For Sale tab renders ForSaleCard', (tester) async {
      await _pump(
        tester,
        _FakeApi(forSaleRow: _fullForSaleRow()),
        SearchResultType.forSale,
      );

      expect(find.byType(ForSaleCard), findsOneWidget);
      expect(find.text('Kohaku Jumbo'), findsWidgets);
    });

    testWidgets('Auction tab renders AuctionCard', (tester) async {
      await _pump(
        tester,
        _FakeApi(auctionRow: _fullAuctionRow()),
        SearchResultType.auction,
      );

      expect(find.byType(AuctionCard), findsOneWidget);
      expect(find.text('Kohaku Auction'), findsWidgets);
    });

    testWidgets('a payload without canonical data falls back to the row (no fake card)',
        (tester) async {
      await _pump(
        tester,
        _FakeApi(forSaleRow: const {'id': 'fs-skinny', 'title': 'Skinny', 'created_at': '2026-01-01T00:00:00Z'}),
        SearchResultType.forSale,
      );

      expect(find.byType(ForSaleCard), findsNothing);
      expect(find.text('Skinny'), findsWidgets);
    });
  });
}
