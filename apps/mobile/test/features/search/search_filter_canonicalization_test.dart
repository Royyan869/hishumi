// SEARCH CANONICALIZATION (Owner contract) — positive + negative proof.
//
// Canonical truth (Owner decision, Search UI canonicalization):
// - Tabs (All / For Sale / Auctions / User / Content) are the SOLE
//   category navigation of Search.
// - The search capsule is ONE widget (GlobalSearchBar) and never renders
//   category chips — a duplicate chip surface here was purged.
// - Commerce scope chips (Semua Commerce / For Sale / Auction) are DEAD:
//   SearchCommerceFilter, commerceFilter and setCommerceFilter no longer
//   exist anywhere in the Search feature.
// - The filter button sits beside the capsule ONLY on the For Sale and
//   Auctions tabs and opens the canonical AppBottomSheetBase family sheet
//   in commerce mode for the ACTIVE domain (price bounds, multi-select
//   exact variety chips, koi attribute filters, certificate presence,
//   location, plus the domain's exclusive toggles). Filters never appear
//   inline on the page.
// - The filter sheet is a STAGED editor: the bottom "Terapkan" CTA
//   (canonical sheet footer button) is the ONLY commit path; it runs
//   applySearchFilters with the full staged SearchFilters and closes the
//   sheet ONLY on success; dismissal discards the draft; reopening re-seeds
//   from the applied filters.
// - Variety is multi-select exact chips on the Global commerce sheet (one
//   tap toggles membership in the OR set). The legacy single-select
//   dropdown (with an empty "Semua" clear option) remains only as an
//   unreachable fallback, never as Global Search behavior.

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/data.dart'
    show VarietyMasterDto;
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_state.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/features/search/search/presentation/providers/search_notifier.dart';
import 'package:hishumi/features/search/search/presentation/providers/search_state.dart';
import 'package:hishumi/features/search/search/presentation/screens/search_results_screen.dart';
import 'package:hishumi/features/search/search/presentation/widgets/global_search_bar.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/generated/app_localizations.dart';

const _guestAuth = AuthStateUnauthenticated();

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => _guestAuth;
}

/// Minimal successful search backend — one row per domain so the screen
/// renders settled results on every tab. Records the last commerce
/// filter params seen by the for-sale domain so tests can prove atomic
/// applies (price + variety in ONE request) and unchanged-draft applies.
class _RecordingApiService implements SearchApiService {
  int userCalls = 0;
  int forSaleCalls = 0;
  int auctionCalls = 0;
  int contentCalls = 0;

  int? lastForSaleMin;
  int? lastForSaleMax;
  String? lastForSaleVariety;

  /// Full object committed by B1 showCommerce applies (null until the first
  /// commerce-sheet commit; legacy scalar applies leave it null).
  SearchFilters? lastForSaleFilters;

  @override
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    userCalls++;
    return UserSearchResponseDto(
      query: query,
      users: [UserSearchResultDto(id: 'u-1', username: 'u-1')],
      total: 1,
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
    lastForSaleMin = minPrice;
    lastForSaleMax = maxPrice;
    lastForSaleVariety = variety;
    lastForSaleFilters = filters;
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

Future<void> _pumpResults(WidgetTester tester, _RecordingApiService api) async {
  await tester.pumpWidget(
    ProviderScope(
      key: UniqueKey(),
      overrides: [
        searchApiServiceProvider.overrideWithValue(api),
        authControllerProvider.overrideWith(() => _FakeAuthController()),
        masterVarietiesProvider.overrideWith(
          (_) async => const [
            VarietyMasterDto(id: 'v-1', slug: 'kohaku', displayName: 'Kohaku'),
            VarietyMasterDto(id: 'v-2', slug: 'showa', displayName: 'Showa'),
          ],
        ),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const Scaffold(body: SearchResultsScreen(query: 'koi')),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> _useTallSurface(WidgetTester tester) async {
  // Extra-tall surface: the commerce sheet exceeds a phone-height viewport,
  // and every control must be tappable without modal-clip interference.
  tester.view.physicalSize = const Size(1200, 6000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);
}

Finder _tab(String label) => find.widgetWithText(Tab, label);

Finder _filterButton() => find.byKey(const ValueKey('searchFilterButton'));

Finder _applyCta() => find.widgetWithText(ElevatedButton, 'Terapkan');

Future<void> _openSheet(WidgetTester tester) async {
  await tester.tap(_tab('Dijual'));
  await tester.pumpAndSettle();
  await tester.tap(_filterButton());
  await tester.pumpAndSettle();
}

/// Tap a multi-select chip by its visible label text. Tapping the keyed
/// chip widget directly can miss: some chip wrappers size to the full sheet
/// width while the visible chip sits left-aligned.
Future<void> _tapChip(WidgetTester tester, Finder chipFinder) async {
  final label = find.descendant(of: chipFinder, matching: find.byType(Text));
  await tester.tap(label.first);
  await tester.pumpAndSettle();
}

Finder _varietyChip(String displayName) =>
    find.byKey(ValueKey('varietyFilterChip-$displayName'));

bool _chipSelected(WidgetTester tester, Finder chipFinder) =>
    tester.widget<FilterChip>(chipFinder).selected;

SearchState _searchState(WidgetTester tester) => ProviderScope.containerOf(
  tester.element(find.byType(SearchResultsScreen)),
  listen: false,
).read(searchProvider);

/// Sweep [roots] for forbidden design tokens.
/// Returns every surviving occurrence as `path:line — match`.
/// [search_filter_canonicalization_test.dart] is excluded — this gate
/// necessarily NAMES the tokens it forbids.
List<String> _sweepForbiddenTokens(List<String> roots) {
  const forbidden = [
    'SearchCommerceFilter',
    'commerceFilter',
    'setCommerceFilter',
    'showCategoryChips',
    '_CommerceFilterBar',
    'setPriceBounds',
    'setVarietyFilter',
    'varietyChip',
    '_VarietySection',
  ];
  final hits = <String>[];
  for (final root in roots) {
    final entity = FileSystemEntity.isDirectorySync(root)
        ? Directory(root)
        : File(root);
    final files = entity is Directory
        ? entity
              .listSync(recursive: true)
              .whereType<File>()
              .where((f) => f.path.endsWith('.dart'))
        : [entity as File];
    for (final file in files) {
      if (file.path.endsWith('search_filter_canonicalization_test.dart')) {
        continue;
      }
      final lines = file.readAsLinesSync();
      for (var i = 0; i < lines.length; i++) {
        for (final token in forbidden) {
          if (lines[i].contains(token)) {
            hits.add('${file.path}:${i + 1} — $token');
          }
        }
      }
    }
  }
  return hits;
}

void main() {
  group('Negative contract — killed duplicate designs stay dead', () {
    test('no commerce-filter / category-chip / dead-setter residue in lib', () {
      final hits = _sweepForbiddenTokens(['lib/features/search']);
      expect(hits, isEmpty, reason: 'Forbidden residue:\n${hits.join('\n')}');
    });

    test(
      'no commerce-filter / dead-setter / variety-chip residue in tests',
      () {
        final hits = _sweepForbiddenTokens(['test/features/search']);
        expect(hits, isEmpty, reason: 'Forbidden residue:\n${hits.join('\n')}');
      },
    );

    test('the old commerce filter test file stays deleted', () {
      expect(
        File(
          'test/features/search/search_commerce_filter_test.dart',
        ).existsSync(),
        isFalse,
      );
    });

    test('GlobalSearchBar source carries no FilterChip surface', () {
      final source = File(
        'lib/features/search/search/presentation/widgets/global_search_bar.dart',
      ).readAsStringSync();
      expect(source.contains('FilterChip'), isFalse);
      expect(source.contains('showCategoryChips'), isFalse);
    });

    test('filter sheet: canonical sheet family; legacy dropdown, commerce multi-select', () {
      final source = File(
        'lib/features/search/search/presentation/widgets/search_filter_sheet.dart',
      ).readAsStringSync();
      expect(source.contains('AppBottomSheetBase.show'), isTrue);
      // The commit CTA is the base sheet's OWN footer button — the sheet
      // must not birth a second in-content apply button.
      expect(source.contains('showSaveButton: true'), isTrue);
      // Copy lives in the canonical catalog; the sheet only wires the key.
      expect(source.contains('searchFilterApply'), isTrue);
      expect(source.contains("saveButtonText: 'Terapkan'"), isFalse);
      // ONE sheet implementation serves both presentations: the legacy
      // Global Search dropdown and the Commerce multi-select sections.
      expect(source.contains('AppDropdownField<String>'), isTrue);
      expect(source.contains('SearchFilterDomain'), isTrue);
      expect(source.contains('FilterChip'), isTrue);
      expect(source.contains('ChoiceChip'), isTrue);
      expect(source.contains('showModalBottomSheet'), isFalse);
    });
  });

  group('Positive contract — filter button + canonical bottom sheet', () {
    testWidgets('filter button is absent on All, User and Content tabs', (
      tester,
    ) async {
      await _useTallSurface(tester);
      await _pumpResults(tester, _RecordingApiService());

      // All tab — no filter button.
      expect(_filterButton(), findsNothing);

      await tester.tap(_tab('Pengguna'));
      await tester.pumpAndSettle();
      expect(_filterButton(), findsNothing);

      await tester.tap(_tab('Postingan'));
      await tester.pumpAndSettle();
      expect(_filterButton(), findsNothing);
    });

    testWidgets('filter button is present on For Sale and Auctions tabs', (
      tester,
    ) async {
      await _useTallSurface(tester);
      await _pumpResults(tester, _RecordingApiService());

      await tester.tap(_tab('Dijual'));
      await tester.pumpAndSettle();
      expect(_filterButton(), findsOneWidget);

      await tester.tap(_tab('Lelang'));
      await tester.pumpAndSettle();
      expect(_filterButton(), findsOneWidget);

      // Back to All — the button is gone again.
      await tester.tap(_tab('Semua'));
      await tester.pumpAndSettle();
      expect(_filterButton(), findsNothing);
    });

    testWidgets(
      'sheet carries the bottom CTA, price fields and multi-select variety chips — no dropdown, no inline apply',
      (tester) async {
        await _useTallSurface(tester);
        await _pumpResults(tester, _RecordingApiService());
        await _openSheet(tester);

        // Canonical sheet surface (handle comes from AppDragHandle only).
        expect(find.byType(AppDragHandle), findsOneWidget);
        expect(find.text('Filter'), findsOneWidget);

        // The ONLY apply affordance is the base-sheet footer CTA at the
        // bottom of the modal — never an inline TextButton in content.
        expect(_applyCta(), findsOneWidget);
        expect(find.widgetWithText(TextButton, 'Terapkan'), findsNothing);

        // Price fields inside the sheet.
        expect(find.byKey(const ValueKey('priceFilterMin')), findsOneWidget);
        expect(find.byKey(const ValueKey('priceFilterMax')), findsOneWidget);

        // For Sale commerce sheet: multi-select variety chips and the
        // for-sale-exclusive toggle — never the legacy single dropdown and
        // never the auction-exclusive controls.
        expect(
          find.byKey(const ValueKey('varietyFilterDropdown')),
          findsNothing,
        );
        expect(_varietyChip('Kohaku'), findsOneWidget);
        expect(_varietyChip('Showa'), findsOneWidget);
        expect(
          find.byKey(const ValueKey('negotiationFilterChip')),
          findsOneWidget,
        );
        expect(find.byKey(const ValueKey('buyNowFilterChip')), findsNothing);
        expect(find.byKey(const ValueKey('endingFilterChip-24')), findsNothing);
      },
    );

    testWidgets(
      'staged chip selection shows a visible selected state and never mutates the active filter',
      (tester) async {
        await _useTallSurface(tester);
        final api = _RecordingApiService();
        await _pumpResults(tester, api);
        final callsBefore = api.userCalls;
        await _openSheet(tester);

        // Tapping Kohaku stages it as selected without touching the active
        // filters and without searching.
        await _tapChip(tester, _varietyChip('Kohaku'));
        expect(_chipSelected(tester, _varietyChip('Kohaku')), isTrue);

        expect(_searchState(tester).filters.varieties, isEmpty);
        expect(api.userCalls, callsBefore);
        expect(api.lastForSaleFilters!.varieties, isEmpty);
      },
    );

    testWidgets(
      'multi-select chips accumulate; cancel (dismiss) discards the whole draft',
      (tester) async {
        await _useTallSurface(tester);
        final api = _RecordingApiService();
        await _pumpResults(tester, api);
        final callsBefore = api.userCalls;
        await _openSheet(tester);

        await _tapChip(tester, _varietyChip('Kohaku'));
        await _tapChip(tester, _varietyChip('Showa'));

        // Multi-select OR: both stay selected (no single-select replace).
        expect(_chipSelected(tester, _varietyChip('Kohaku')), isTrue);
        expect(_chipSelected(tester, _varietyChip('Showa')), isTrue);

        // Stage a price too, then DISMISS (barrier pop = cancel).
        await tester.enterText(
          find.byKey(const ValueKey('priceFilterMin')),
          '999999',
        );
        final navigator = tester.state<NavigatorState>(
          find.byType(Navigator).first,
        );
        navigator.pop();
        await tester.pumpAndSettle();

        // Cancellation never mutates active filters and never searches.
        final state = _searchState(tester);
        expect(state.filters.varieties, isEmpty);
        expect(state.filters.minPrice, isNull);
        expect(api.userCalls, callsBefore);
        expect(api.lastForSaleFilters!.varieties, isEmpty);
        expect(api.lastForSaleFilters!.minPrice, isNull);
      },
    );

    testWidgets(
      'Terapkan commits the staged draft atomically (price + varieties in ONE search) and closes the sheet',
      (tester) async {
        await _useTallSurface(tester);
        final api = _RecordingApiService();
        await _pumpResults(tester, api);
        final callsBefore = api.userCalls;
        await _openSheet(tester);

        await tester.enterText(
          find.byKey(const ValueKey('priceFilterMin')),
          '150000',
        );
        await _tapChip(tester, _varietyChip('Kohaku'));
        await tester.tap(_applyCta());
        await tester.pumpAndSettle();

        // ONE re-search carrying BOTH staged values; sheet closed.
        expect(api.userCalls, callsBefore + 1);
        expect(api.forSaleCalls, 2);
        expect(api.lastForSaleMin, 150000);
        expect(api.lastForSaleFilters!.varieties, ['Kohaku']);
        expect(_applyCta(), findsNothing);

        final state = _searchState(tester);
        expect(state.filters.minPrice, 150000);
        expect(state.filters.varieties, ['Kohaku']);
        // Still on the For Sale tab — apply is never navigation.
        expect(find.byKey(const ValueKey('seeAll-User')), findsNothing);
      },
    );

    testWidgets('reset clears the staged set; Terapkan commits the clear', (
      tester,
    ) async {
      await _useTallSurface(tester);
      final api = _RecordingApiService();
      await _pumpResults(tester, api);
      await _openSheet(tester);

      // Apply a variety first.
      await _tapChip(tester, _varietyChip('Kohaku'));
      await tester.tap(_applyCta());
      await tester.pumpAndSettle();
      expect(api.lastForSaleFilters!.varieties, ['Kohaku']);

      // Reopen, reset drafts, apply.
      await _openSheet(tester);
      expect(
        _chipSelected(tester, _varietyChip('Kohaku')),
        isTrue,
        reason: 're-seeded',
      );
      await _tapChip(
        tester,
        find.byKey(const ValueKey('filterResetButton')),
      );
      await tester.tap(_applyCta());
      await tester.pumpAndSettle();

      expect(api.lastForSaleFilters!.varieties, isEmpty);
      expect(_searchState(tester).filters.varieties, isEmpty);
      expect(_applyCta(), findsNothing);
    });

    testWidgets(
      'Terapkan with an unchanged draft still responds (re-search + close)',
      (tester) async {
        await _useTallSurface(tester);
        final api = _RecordingApiService();
        await _pumpResults(tester, api);
        final callsBefore = api.userCalls;
        await _openSheet(tester);

        // Nothing staged — press Terapkan anyway.
        await tester.tap(_applyCta());
        await tester.pumpAndSettle();

        // The button is never silent: the canonical apply runs (re-search
        // with the same, empty filter set) and the sheet closes.
        expect(api.userCalls, callsBefore + 1);
        expect(_applyCta(), findsNothing);
      },
    );

    testWidgets(
      'failed apply (invalid price) shows the inline error and keeps the sheet open',
      (tester) async {
        await _useTallSurface(tester);
        final api = _RecordingApiService();
        await _pumpResults(tester, api);
        final callsBefore = api.userCalls;
        await _openSheet(tester);

        await _tapChip(tester, _varietyChip('Kohaku'));
        await tester.enterText(
          find.byKey(const ValueKey('priceFilterMin')),
          '-5',
        );
        await tester.tap(_applyCta());
        await tester.pumpAndSettle();

        expect(find.byKey(const ValueKey('priceFilterError')), findsOneWidget);
        expect(_applyCta(), findsOneWidget, reason: 'sheet stays open');
        expect(api.userCalls, callsBefore, reason: 'no search on failure');
        expect(api.lastForSaleFilters!.varieties, isEmpty);

        // Fixing the draft and re-pressing succeeds.
        await tester.enterText(
          find.byKey(const ValueKey('priceFilterMin')),
          '1000',
        );
        await tester.tap(_applyCta());
        await tester.pumpAndSettle();
        expect(api.userCalls, callsBefore + 1);
        expect(api.lastForSaleFilters!.varieties, ['Kohaku']);
        expect(_applyCta(), findsNothing);
      },
    );

    testWidgets(
      'reopening the sheet re-seeds the draft from the applied filters',
      (tester) async {
        await _useTallSurface(tester);
        final api = _RecordingApiService();
        await _pumpResults(tester, api);
        await _openSheet(tester);

        await tester.enterText(
          find.byKey(const ValueKey('priceFilterMin')),
          '150000',
        );
        await tester.enterText(
          find.byKey(const ValueKey('priceFilterMax')),
          '250000',
        );
        await _tapChip(tester, _varietyChip('Showa'));
        await tester.tap(_applyCta());
        await tester.pumpAndSettle();

        // Reopen: the draft shows the APPLIED values.
        await _openSheet(tester);

        final minField = tester.widget<TextFormField>(
          find.descendant(
            of: find.byKey(const ValueKey('priceFilterMin')),
            matching: find.byType(TextFormField),
          ),
        );
        final maxField = tester.widget<TextFormField>(
          find.descendant(
            of: find.byKey(const ValueKey('priceFilterMax')),
            matching: find.byType(TextFormField),
          ),
        );
        expect(minField.controller!.text, '150000');
        expect(maxField.controller!.text, '250000');
        expect(
          _chipSelected(tester, _varietyChip('Showa')),
          isTrue,
          reason: 're-seeded',
        );
        expect(_searchState(tester).filters.varieties, ['Showa']);
      },
    );

    testWidgets(
      'active filters persist across swipe; the gesture never searches',
      (tester) async {
        await _useTallSurface(tester);
        final api = _RecordingApiService();
        await _pumpResults(tester, api);

        // Apply a price filter from the For Sale tab.
        await _openSheet(tester);
        await tester.enterText(
          find.byKey(const ValueKey('priceFilterMin')),
          '150000',
        );
        await tester.tap(_applyCta());
        await tester.pumpAndSettle();
        expect(api.userCalls, 2, reason: 'initial + one apply re-search');

        // Swipe to Auctions and back — pure navigation: the active filter
        // is untouched and NO extra request is issued.
        await tester.drag(find.byType(TabBarView), const Offset(-900, 0));
        await tester.pumpAndSettle();
        expect(_searchState(tester).filters.minPrice, 150000);
        await tester.drag(find.byType(TabBarView), const Offset(900, 0));
        await tester.pumpAndSettle();
        expect(_searchState(tester).filters.minPrice, 150000);
        expect(api.userCalls, 2, reason: 'swipe never searches');

        // Reopen the sheet on the For Sale tab: the draft still shows the
        // persisted filter.
        await tester.tap(_filterButton());
        await tester.pumpAndSettle();
        final minField = tester.widget<TextFormField>(
          find.descendant(
            of: find.byKey(const ValueKey('priceFilterMin')),
            matching: find.byType(TextFormField),
          ),
        );
        expect(minField.controller!.text, '150000');
      },
    );

    testWidgets('GlobalSearchBar alone renders zero category chips', (
      tester,
    ) async {
      await tester.pumpWidget(
        MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(body: GlobalSearchBar(initialQuery: 'koi')),
        ),
      );
      expect(find.byType(FilterChip), findsNothing);
      expect(find.byType(ChoiceChip), findsNothing);
    });
  });
}
