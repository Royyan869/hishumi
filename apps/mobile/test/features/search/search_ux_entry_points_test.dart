// Search UX — entry points and the Commerce inline-search lock.
//
// Owner contract (Stage 1):
//   - Home opens GLOBAL Search (dedicated screen, All tab) — unchanged.
//   - Marketplace Search is INLINE: it never navigates to `/search`.
//   - The Marketplace surface carries a Search input and a Filter control.
//   - The shared app bar carries NO second search entry.

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/src/router/modules/search_module.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/auction_providers.dart'
    show auctionRepositoryProvider;
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/repositories/auction_repository.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/repositories/for_sale_repository.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/features/home/home.dart';
import 'package:hishumi/features/marketplace/marketplace.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart'
    show SearchResultType;
import 'package:hishumi/features/search/search/domain/repositories/search_repository.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/features/search/search/presentation/widgets/search_entry_capsule.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _EmptyFeedNotifier extends FeedNotifier {
  @override
  FeedState build() => const FeedState();
}

class _FakeNav extends Fake implements NavigationHandler {
  int searchCalls = 0;

  @override
  void navigateToSearch() => searchCalls++;
}

class _FakeForSaleRepository implements ForSaleRepository {
  @override
  Future<Result<List<ForSale>>> getForSales(GetForSalesParams params) async =>
      Result.success(const []);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeAuctionRepository implements AuctionRepository {
  @override
  Future<Result<List<Auction>>> getActiveAuctions({
    String? variety,
    double? minSize,
    double? maxSize,
    double? maxBid,
    int limit = 20,
    String? lastAuctionId,
  }) async => Result.success(const []);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _EmptySearchRepository implements SearchRepository {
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
  }) async => Result.success(const ForSaleSearchPage());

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
  }) async => Result.success(const AuctionSearchPage());

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Widget _l10n(Widget child) => MaterialApp(
  localizationsDelegates: AppLocalizations.localizationsDelegates,
  supportedLocales: AppLocalizations.supportedLocales,
  locale: const Locale('id'),
  home: child,
);

void main() {
  group('SearchEntryCapsule', () {
    testWidgets('renders the hint and fires onTap', (tester) async {
      var tapped = 0;
      await tester.pumpWidget(
        _l10n(
          Scaffold(
            body: SearchEntryCapsule(
              hintText: 'Cari apa saja',
              onTap: () => tapped++,
            ),
          ),
        ),
      );

      expect(find.text('Cari apa saja'), findsOneWidget);
      expect(find.byIcon(Icons.search), findsOneWidget);
      await tester.tap(find.byType(SearchEntryCapsule));
      expect(tapped, 1);
    });
  });

  group('Search route type param remains a deep-link vocabulary', () {
    test('known values resolve; unknown/absent falls back to All', () {
      expect(searchInitialTypeFromParam('for-sale'), SearchResultType.forSale);
      expect(searchInitialTypeFromParam('auction'), SearchResultType.auction);
      expect(searchInitialTypeFromParam('user'), SearchResultType.user);
      expect(searchInitialTypeFromParam('post'), SearchResultType.post);
      expect(searchInitialTypeFromParam(null), isNull);
      expect(searchInitialTypeFromParam('nonsense'), isNull);
    });
  });

  group('Home opens Global Search via the canonical capsule', () {
    testWidgets('tapping the Home capsule invokes navigateToSearch', (
      tester,
    ) async {
      final nav = _FakeNav();
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            navigationHandlerProvider.overrideWithValue(nav),
            feedProvider.overrideWith(_EmptyFeedNotifier.new),
          ],
          child: _l10n(const Scaffold(body: HomeScreen())),
        ),
      );
      await tester.pump();

      final capsule = find.byKey(const ValueKey('homeSearchCapsule'));
      expect(capsule, findsOneWidget);
      expect(find.text('Cari apa saja di HiShumi...'), findsOneWidget);

      await tester.tap(capsule);
      expect(nav.searchCalls, 1);
    });
  });

  group('Marketplace Search is inline and never navigates to /search', () {
    Future<void> pumpMarketplace(WidgetTester tester) async {
      final router = GoRouter(
        initialLocation: '/marketplace',
        routes: [
          GoRoute(
            path: '/marketplace',
            builder: (_, _) =>
                const Scaffold(body: MarketplaceScreen(initialTab: 0)),
          ),
          GoRoute(
            path: '/search',
            builder: (_, _) => const Scaffold(body: Text('GLOBAL SEARCH')),
          ),
        ],
      );
      addTearDown(router.dispose);

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            forSaleRepositoryProvider.overrideWithValue(
              _FakeForSaleRepository(),
            ),
            auctionRepositoryProvider.overrideWithValue(
              _FakeAuctionRepository(),
            ),
            searchRepositoryProvider.overrideWithValue(
              _EmptySearchRepository(),
            ),
          ],
          child: MaterialApp.router(
            routerConfig: router,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
          ),
        ),
      );
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));
    }

    testWidgets('submitting a query stays on the Marketplace surface', (
      tester,
    ) async {
      await pumpMarketplace(tester);

      expect(find.text('Cari produk atau lelang...'), findsOneWidget);
      final field = find.byKey(
        const ValueKey('marketplaceSearchField-forSale'),
      );
      expect(field, findsOneWidget);

      await tester.enterText(field, 'koi');
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.text('GLOBAL SEARCH'), findsNothing);
      expect(find.byType(MarketplaceScreen), findsOneWidget);
      expect(field, findsOneWidget);
    });

    testWidgets('filter control lives beside the search input', (tester) async {
      await pumpMarketplace(tester);
      expect(
        find.byKey(const ValueKey('marketplaceFilterButton')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey('marketplaceSearchField-forSale')),
        findsOneWidget,
      );
    });
  });

  group('no competing Search entry remains', () {
    test('the shared app bar carries no search action', () {
      final appBar = File(
        'lib/features/home/presentation/widgets/main_app_bar.dart',
      ).readAsStringSync();
      expect(appBar.contains('navigateToSearch'), isFalse);
      expect(appBar.contains('Icons.search'), isFalse);
    });

    test('Home wires the global capsule; Marketplace wires inline search', () {
      final home = File(
        'lib/features/home/presentation/screens/home_screen.dart',
      ).readAsStringSync();
      expect(home.contains('homeSearchCapsule'), isTrue);
      expect(home.contains('homeSearchHint'), isTrue);
      expect(home.contains('navigateToSearch'), isTrue);

      final marketplace = File(
        'lib/features/marketplace/presentation/screens/marketplace_screen.dart',
      ).readAsStringSync();
      expect(marketplace.contains('marketplaceSearchField'), isTrue);
      expect(marketplace.contains('marketplaceFilterButton'), isTrue);
      // A3-1: Commerce Search is fully inline — focused suggestions submit to
      // the active domain controller and never navigate to Global Search.
      expect(marketplace.contains('RoutePaths.search'), isFalse);
      expect(
        marketplace.contains('notifier.submitQuery(suggestion)'),
        isTrue,
      );
    });
  });
}
