// PRICE FILTER (Owner contract) — focused proof.
//
// Canonical truth:
// - min_price / max_price are optional inclusive bounds on the request.
// - Empty input = no bound (key omitted) — never a fake zero.
// - Negative / non-integer / min > max rejected client-side before apply.
// - Price changes re-search; stale in-flight responses cannot overwrite.
// - Users remain on the All tab; query is untouched.
// - Backend is the filter authority (no client-side result filtering).
// - Filters live ONLY in the canonical bottom sheet opened by the filter
//   button beside the search capsule, and the button exists ONLY on the
//   For Sale / Auctions tabs (tabs are the sole category navigation).

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_state.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/data/search_repository_impl.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/features/search/search/presentation/screens/search_results_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';

const _guestAuth = AuthStateUnauthenticated();

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => _guestAuth;
}

/// Records the last price bounds seen on For Sale / Auction calls and
/// counts domain requests. [holdForSale] delays the first for-sale
/// response so a price change can win the race (stale-response proof).
class _PriceRecordingApiService implements SearchApiService {
  final int userCount;
  final bool holdForSale;
  final Completer<void> releaseForSale = Completer<void>();

  int userCalls = 0;
  int forSaleCalls = 0;
  int auctionCalls = 0;
  int contentCalls = 0;

  int? lastForSaleMin;
  int? lastForSaleMax;
  int? lastAuctionMin;
  int? lastAuctionMax;
  String? lastForSaleQuery;
  String? lastAuctionQuery;

  /// True when any call carried a zero price bound (forbidden).
  bool sawZeroBound = false;

  _PriceRecordingApiService({this.userCount = 2, this.holdForSale = false});

  void _noteBounds(int? minPrice, int? maxPrice) {
    if (minPrice == 0 || maxPrice == 0) sawZeroBound = true;
  }

  @override
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    userCalls++;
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
    lastForSaleQuery = query;
    lastForSaleMin = minPrice;
    lastForSaleMax = maxPrice;
    _noteBounds(minPrice, maxPrice);
    if (holdForSale && forSaleCalls == 1) await releaseForSale.future;
    return ForSaleSearchResponseDto(
      forSales: [
        ForSaleSearchResultDto(
          id: 'fs-1',
          title: 'fs-1',
          description: '',
          variety: 'Kohaku',
          mediaUrls: const [],
          sellerId: 'seller-1',
          createdAt: DateTime.utc(2026, 1, 1),
          price: minPrice ?? 100000,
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
    lastAuctionQuery = query;
    lastAuctionMin = minPrice;
    lastAuctionMax = maxPrice;
    _noteBounds(minPrice, maxPrice);
    return AuctionSearchResponseDto(
      query: query,
      auctions: [
        AuctionSearchResultDto(
          id: 'a-1',
          sellerId: 'seller-1',
          productId: 'p-1',
          title: 'a-1',
          description: '',
          startPrice: 10000,
          startAt: DateTime.utc(2026, 1, 1),
          endAt: DateTime.utc(2026, 1, 10),
          status: 'scheduled',
          bidCount: 0,
          createdAt: DateTime.utc(2026, 1, 1),
        ),
      ],
      total: 1,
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

Future<void> _pumpResults(
  WidgetTester tester,
  _PriceRecordingApiService api,
) async {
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
        home: const Scaffold(body: SearchResultsScreen(query: 'koi kohaku')),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> _useTallSurface(WidgetTester tester) async {
  tester.view.physicalSize = const Size(1200, 3200);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);
}

Finder _tab(String label) => find.widgetWithText(Tab, label);

/// The canonical bottom CTA (AppBottomSheetBase footer button). There is
/// exactly one "Terapkan" on screen while the sheet is open.
Finder _applyCta() => find.widgetWithText(ElevatedButton, 'Terapkan');

/// Move to the For Sale tab (where the filter button lives) and open the
/// canonical filter bottom sheet. [settle] must stay false while a search
/// is in flight — the indeterminate progress indicator never settles.
Future<void> _openFilterSheet(WidgetTester tester, {bool settle = true}) async {
  await tester.tap(_tab('Dijual'));
  if (settle) {
    await tester.pumpAndSettle();
  } else {
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));
  }

  await tester.tap(find.byKey(const ValueKey('searchFilterButton')));
  if (settle) {
    await tester.pumpAndSettle();
  } else {
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));
  }
}

/// Stage a price draft in the open sheet and commit it via the bottom
/// CTA. A successful apply closes the sheet itself (tryApply pops).
Future<void> _applyPrice(
  WidgetTester tester, {
  String min = '',
  String max = '',
}) async {
  await _openFilterSheet(tester);
  await tester.enterText(find.byKey(const ValueKey('priceFilterMin')), min);
  await tester.enterText(find.byKey(const ValueKey('priceFilterMax')), max);
  await tester.tap(_applyCta());
  await tester.pumpAndSettle();
}

void main() {
  group('SearchFilters.parsePriceBound', () {
    test('empty → null (no bound)', () {
      expect(SearchFilters.parsePriceBound(''), isNull);
      expect(SearchFilters.parsePriceBound('   '), isNull);
    });

    test('valid non-negative integers parse', () {
      expect(SearchFilters.parsePriceBound('0'), 0);
      expect(SearchFilters.parsePriceBound('150000'), 150000);
      expect(SearchFilters.parsePriceBound(' 2500 '), 2500);
    });

    test('negative and malformed throw FormatException', () {
      expect(() => SearchFilters.parsePriceBound('-1'), throwsFormatException);
      expect(() => SearchFilters.parsePriceBound('abc'), throwsFormatException);
      expect(
        () => SearchFilters.parsePriceBound('12.5'),
        throwsFormatException,
      );
    });
  });

  group('SearchFilters.isInvalidPriceRange', () {
    test('min > max is invalid; equal and single-sided are valid', () {
      expect(SearchFilters.isInvalidPriceRange(200, 100), isTrue);
      expect(SearchFilters.isInvalidPriceRange(100, 100), isFalse);
      expect(SearchFilters.isInvalidPriceRange(100, null), isFalse);
      expect(SearchFilters.isInvalidPriceRange(null, 100), isFalse);
      expect(SearchFilters.isInvalidPriceRange(null, null), isFalse);
    });
  });

  group('withPriceBounds', () {
    test('replaces bounds and keeps every other filter field', () {
      const base = SearchFilters(variety: 'Kohaku');
      final next = base.withPriceBounds(minPrice: 100, maxPrice: 200);
      expect(next.minPrice, 100);
      expect(next.maxPrice, 200);
      expect(next.variety, 'Kohaku');
    });

    test('nil clears a bound', () {
      const base = SearchFilters(minPrice: 100, maxPrice: 200);
      final cleared = base.withPriceBounds(minPrice: null, maxPrice: 200);
      expect(cleared.minPrice, isNull);
      expect(cleared.maxPrice, 200);
    });
  });

  group('Repository request wiring', () {
    test('searchAll threads price bounds to For Sale and Auction', () async {
      final api = _PriceRecordingApiService();
      final repo = SearchRepositoryImpl(api);
      await repo.searchAll(
        query: 'koi',
        filters: const SearchFilters(minPrice: 150000, maxPrice: 250000),
      );
      expect(api.lastForSaleMin, 150000);
      expect(api.lastForSaleMax, 250000);
      expect(api.lastAuctionMin, 150000);
      expect(api.lastAuctionMax, 250000);
      expect(api.sawZeroBound, isFalse);
    });

    test('absent bounds omit min_price/max_price (null, never 0)', () async {
      final api = _PriceRecordingApiService();
      final repo = SearchRepositoryImpl(api);
      await repo.searchAll(query: 'koi', filters: const SearchFilters());
      expect(api.lastForSaleMin, isNull);
      expect(api.lastForSaleMax, isNull);
      expect(api.lastAuctionMin, isNull);
      expect(api.lastAuctionMax, isNull);
      expect(api.sawZeroBound, isFalse);
    });
  });

  group('SearchResultsScreen — price filter via bottom sheet', () {
    testWidgets('apply sends min only as min_price; max omitted', (
      tester,
    ) async {
      await _useTallSurface(tester);
      final api = _PriceRecordingApiService();
      await _pumpResults(tester, api);

      await _applyPrice(tester, min: '150000');

      expect(api.lastForSaleMin, 150000);
      expect(api.lastForSaleMax, isNull);
      expect(api.lastAuctionMin, 150000);
      expect(api.lastAuctionMax, isNull);
      expect(api.sawZeroBound, isFalse);
    });

    testWidgets('apply sends max only as max_price; min omitted', (
      tester,
    ) async {
      await _useTallSurface(tester);
      final api = _PriceRecordingApiService();
      await _pumpResults(tester, api);

      await _applyPrice(tester, max: '250000');

      expect(api.lastForSaleMin, isNull);
      expect(api.lastForSaleMax, 250000);
      expect(api.lastAuctionMax, 250000);
      expect(api.sawZeroBound, isFalse);
    });

    testWidgets('apply sends both bounds; empty after clear omits both', (
      tester,
    ) async {
      await _useTallSurface(tester);
      final api = _PriceRecordingApiService();
      await _pumpResults(tester, api);

      await _applyPrice(tester, min: '100', max: '900');
      expect(api.lastForSaleMin, 100);
      expect(api.lastForSaleMax, 900);

      // Clear both → no fake zero.
      await _applyPrice(tester);
      expect(api.lastForSaleMin, isNull);
      expect(api.lastForSaleMax, isNull);
      expect(api.lastAuctionMin, isNull);
      expect(api.sawZeroBound, isFalse);
    });

    testWidgets('negative and invalid input show error and do not search', (
      tester,
    ) async {
      await _useTallSurface(tester);
      final api = _PriceRecordingApiService();
      await _pumpResults(tester, api);
      final forSaleBefore = api.forSaleCalls;

      await _openFilterSheet(tester);
      await tester.enterText(
        find.byKey(const ValueKey('priceFilterMin')),
        '-1',
      );
      await tester.tap(_applyCta());
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('priceFilterError')), findsOneWidget);
      expect(api.forSaleCalls, forSaleBefore, reason: 'no search on invalid');

      await tester.enterText(
        find.byKey(const ValueKey('priceFilterMin')),
        'abc',
      );
      await tester.tap(_applyCta());
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('priceFilterError')), findsOneWidget);
      expect(api.forSaleCalls, forSaleBefore);
      // Invalid draft keeps the sheet open (stay-open-on-failure).
      expect(_applyCta(), findsOneWidget);
    });

    testWidgets('min > max shows error and does not search', (tester) async {
      await _useTallSurface(tester);
      final api = _PriceRecordingApiService();
      await _pumpResults(tester, api);
      final forSaleBefore = api.forSaleCalls;

      await _openFilterSheet(tester);
      await tester.enterText(
        find.byKey(const ValueKey('priceFilterMin')),
        '200000',
      );
      await tester.enterText(
        find.byKey(const ValueKey('priceFilterMax')),
        '100000',
      );
      await tester.tap(_applyCta());
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('priceFilterError')), findsOneWidget);
      expect(api.forSaleCalls, forSaleBefore);
    });

    testWidgets('price change re-searches; Users remain; query kept', (
      tester,
    ) async {
      await _useTallSurface(tester);
      final api = _PriceRecordingApiService(userCount: 3);
      await _pumpResults(tester, api);
      final userBefore = api.userCalls;

      await _applyPrice(tester, min: '150000', max: '250000');

      // Re-search fired with the same query intact.
      expect(api.userCalls, userBefore + 1);
      expect(api.lastForSaleQuery, 'koi kohaku');
      expect(api.lastAuctionQuery, 'koi kohaku');
      expect(api.lastForSaleMin, 150000);
      expect(api.lastForSaleMax, 250000);

      // Users section still present on All tab after price filter.
      await tester.tap(_tab('Semua'));
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('seeAll-User')), findsOneWidget);
      expect(find.text('@u-1'), findsWidgets);
    });

    testWidgets('stale for-sale response cannot overwrite newer price state', (
      tester,
    ) async {
      await _useTallSurface(tester);
      final api = _PriceRecordingApiService(holdForSale: true);
      // Manual pumps: for-sale is held so pumpAndSettle would hang on
      // the loading indicator.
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
            home: const Scaffold(
              body: SearchResultsScreen(query: 'koi kohaku'),
            ),
          ),
        ),
      );
      await tester.pump();
      await tester.pump();
      expect(api.forSaleCalls, 1);
      expect(api.lastForSaleMin, isNull);

      // Second search with price while first for-sale is still held.
      await _openFilterSheet(tester, settle: false);
      await tester.enterText(
        find.byKey(const ValueKey('priceFilterMin')),
        '150000',
      );
      await tester.enterText(
        find.byKey(const ValueKey('priceFilterMax')),
        '250000',
      );
      await tester.tap(_applyCta());
      // tryApply commits + pops the sheet; advance past the close
      // animation without settling (for-sale is still held).
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      expect(api.forSaleCalls, 2);
      expect(api.lastForSaleMin, 150000);

      api.releaseForSale.complete();
      await tester.pumpAndSettle();

      // Latest bounds remain; no third unfiltered search was issued.
      expect(api.lastForSaleMin, 150000);
      expect(api.lastForSaleMax, 250000);
      expect(api.forSaleCalls, 2);
      // Filter apply kept the user on the For Sale tab (re-search is
      // never a navigation action).
      expect(find.byKey(const ValueKey('seeAll-User')), findsNothing);

      // Back to All: the Users section is still there.
      await tester.tap(_tab('Semua'));
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('seeAll-User')), findsOneWidget);
      // Still exactly two searches — the stale one never wrote state.
      expect(api.userCalls, 2);
      expect(api.auctionCalls, 2);
    });
  });
}
