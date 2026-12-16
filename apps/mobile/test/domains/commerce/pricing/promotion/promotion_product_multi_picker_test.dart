// ============================================================================
// PROMOTION PRODUCT MULTI-SELECT PICKER (INTERNAL ONLY)
//
// Proves the internal create-flow picker accumulates several products in one
// sheet: live counter, initial selection, deselect, 10-product ceiling,
// duplicate safety, cancel-without-mutation, and eligibility filtering.
//
// An external promotion never uses this picker: it promotes exactly one
// approved external product with no queue and no ceiling. That boundary is
// proven in `promotion_external_product_picker_test.dart`.
// ============================================================================

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/seller_auctions_pager.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/seller_for_sale_pager.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/models/promotion_product_selection.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/widgets/promotion_product_multi_picker.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _FakeForSalePager extends SellerForSalePagerController {
  _FakeForSalePager(this.items);
  final List<ForSale> items;

  @override
  SellerForSalePagerState build() => SellerForSalePagerState(
    items: items,
    hasMore: false,
    isInitialLoading: false,
    isLoadingMore: false,
    hasInitialError: false,
    hasLoadMoreError: false,
    ownerId: 'seller-1',
    pageSize: 20,
  );

  @override
  Future<void> loadInitial() async {}

  @override
  Future<void> retryInitial() async {}
}

class _FakeAuctionPager extends SellerAuctionsPagerController {
  _FakeAuctionPager(this.auctions);
  final List<Auction> auctions;

  @override
  SellerAuctionsPagerState build() => SellerAuctionsPagerState(
    activeFilter: null,
    auctions: auctions,
    pageSize: 20,
    hasMore: false,
    isInitialLoading: false,
    isLoadMoreLoading: false,
    isRefreshing: false,
    hasInitialError: false,
    hasLoadMoreError: false,
    hasRefreshError: false,
    ownerId: 'seller-1',
  );

  @override
  Future<void> loadInitial() async {}

  @override
  Future<void> retryInitial() async {}
}

ForSale _forSale(String id, {ForSaleStatus status = ForSaleStatus.active}) {
  return ForSale(
    forSaleId: id,
    title: 'For Sale $id',
    description: '',
    price: 100000,
    stock: 1,
    inventoryModel: ForSaleInventoryModel.inventory,
    sellerId: 'seller-1',
    status: status,
    createdAt: DateTime.utc(2026, 1, 1),
    updatedAt: DateTime.utc(2026, 1, 1),
  );
}

Auction _auction(String id, {AuctionStatus status = AuctionStatus.active}) {
  final now = DateTime.utc(2026, 1, 1);
  return Auction(
    id: id,
    sellerId: 'seller-1',
    title: 'Lelang $id',
    description: '',
    koiDetails: const KoiDetails(
      variety: 'Kohaku',
      sizeInCm: 30,
      ageInMonths: 12,
      gender: 'male',
    ),
    openingBid: 100000,
    currentBid: 100000,
    bidIncrement: 5000,
    startTime: now,
    endTime: now.add(const Duration(days: 1)),
    status: status,
    createdAt: now,
  );
}

class _PickerHost extends StatelessWidget {
  const _PickerHost({required this.initialSelection, required this.onResult});

  final List<PromotionProductSelection> initialSelection;
  final ValueChanged<List<PromotionProductSelection>?> onResult;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Center(
        child: ElevatedButton(
          onPressed: () async {
            final result = await PromotionProductMultiPickerSheet.show(
              context,
              initialSelection: initialSelection,
            );
            onResult(result);
          },
          child: const Text('OPEN'),
        ),
      ),
    );
  }
}

Widget _harness({
  List<PromotionProductSelection> initialSelection =
      const <PromotionProductSelection>[],
  List<ForSale> forSales = const <ForSale>[],
  List<Auction> auctions = const <Auction>[],
  required ValueChanged<List<PromotionProductSelection>?> onResult,
}) {
  return ProviderScope(
    overrides: [
      sellerForSalePagerProvider.overrideWith(
        () => _FakeForSalePager(forSales),
      ),
      sellerAuctionsPagerProvider.overrideWith(
        () => _FakeAuctionPager(auctions),
      ),
    ],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: _PickerHost(initialSelection: initialSelection, onResult: onResult),
    ),
  );
}

Future<void> _openPicker(WidgetTester tester) async {
  await tester.tap(find.text('OPEN'));
  await tester.pumpAndSettle();
}

Future<void> _tapProduct(WidgetTester tester, String title) async {
  final finder = find.text(title);
  await tester.ensureVisible(finder);
  await tester.pumpAndSettle();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

bool _isChecked(WidgetTester tester, String title) {
  final tile = tester.widget<CheckboxListTile>(
    find.ancestor(
      of: find.text(title),
      matching: find.byType(CheckboxListTile),
    ),
  );
  return tile.value ?? false;
}

void main() {
  testWidgets('selects several products in one sheet and confirms all', (
    tester,
  ) async {
    List<PromotionProductSelection>? result;
    await tester.pumpWidget(
      _harness(
        forSales: [_forSale('A'), _forSale('B')],
        auctions: [_auction('D')],
        onResult: (value) => result = value,
      ),
    );
    await _openPicker(tester);

    expect(find.text('0/10 produk dipilih'), findsOneWidget);
    await _tapProduct(tester, 'For Sale A');
    expect(find.text('1/10 produk dipilih'), findsOneWidget);
    await _tapProduct(tester, 'For Sale B');
    await _tapProduct(tester, 'Lelang D');
    expect(find.text('3/10 produk dipilih'), findsOneWidget);

    await tester.tap(find.text('Simpan'));
    await tester.pumpAndSettle();

    expect(result, isNotNull);
    expect(result!.map((p) => p.targetId).toList(), <String>['A', 'B', 'D']);
  });

  testWidgets('renders existing queue items as selected and deselects', (
    tester,
  ) async {
    List<PromotionProductSelection>? result;
    await tester.pumpWidget(
      _harness(
        forSales: [_forSale('A'), _forSale('B')],
        auctions: [_auction('D')],
        initialSelection: const <PromotionProductSelection>[
          PromotionProductSelection(
            targetType: 'for_sale',
            targetId: 'A',
            title: 'For Sale A',
          ),
          PromotionProductSelection(
            targetType: 'auction',
            targetId: 'D',
            title: 'Lelang D',
          ),
        ],
        onResult: (value) => result = value,
      ),
    );
    await _openPicker(tester);

    expect(find.text('2/10 produk dipilih'), findsOneWidget);
    expect(_isChecked(tester, 'For Sale A'), isTrue);
    expect(_isChecked(tester, 'Lelang D'), isTrue);

    await _tapProduct(tester, 'For Sale A');
    expect(find.text('1/10 produk dipilih'), findsOneWidget);
    expect(_isChecked(tester, 'For Sale A'), isFalse);
    expect(_isChecked(tester, 'Lelang D'), isTrue);

    await tester.tap(find.text('Simpan'));
    await tester.pumpAndSettle();
    expect(result!.map((p) => p.targetId).toList(), <String>['D']);
  });

  testWidgets('dismissing the sheet returns null without a selection', (
    tester,
  ) async {
    List<PromotionProductSelection>? result;
    await tester.pumpWidget(
      _harness(forSales: [_forSale('A')], onResult: (value) => result = value),
    );
    await _openPicker(tester);
    await _tapProduct(tester, 'For Sale A');
    expect(find.text('1/10 produk dipilih'), findsOneWidget);

    // Tap the modal barrier above the sheet.
    await tester.tapAt(const Offset(5, 5));
    await tester.pumpAndSettle();

    expect(result, isNull);
  });

  testWidgets('rejects the 11th product without dropping existing choices', (
    tester,
  ) async {
    List<PromotionProductSelection>? result;
    await tester.pumpWidget(
      _harness(
        forSales: [for (var i = 1; i <= 11; i++) _forSale('P$i')],
        onResult: (value) => result = value,
      ),
    );
    await _openPicker(tester);

    for (var i = 1; i <= 10; i++) {
      await _tapProduct(tester, 'For Sale P$i');
    }
    expect(find.text('10/10 produk dipilih'), findsOneWidget);

    await _tapProduct(tester, 'For Sale P11');
    expect(find.text('10/10 produk dipilih'), findsOneWidget);
    expect(find.text('Maksimal 10 produk per promosi'), findsOneWidget);

    await tester.tap(find.text('Simpan'));
    await tester.pumpAndSettle();
    expect(result, hasLength(10));
    expect(result!.map((p) => p.targetId).toSet(), hasLength(10));
  });

  testWidgets('never duplicates a target id in the confirmed selection', (
    tester,
  ) async {
    List<PromotionProductSelection>? result;
    await tester.pumpWidget(
      _harness(
        forSales: [_forSale('A'), _forSale('B')],
        initialSelection: const <PromotionProductSelection>[
          PromotionProductSelection(
            targetType: 'for_sale',
            targetId: 'A',
            title: 'For Sale A',
          ),
          PromotionProductSelection(
            targetType: 'for_sale',
            targetId: 'A',
            title: 'For Sale A',
          ),
        ],
        onResult: (value) => result = value,
      ),
    );
    await _openPicker(tester);
    expect(find.text('1/10 produk dipilih'), findsOneWidget);

    await _tapProduct(tester, 'For Sale B');
    await tester.tap(find.text('Simpan'));
    await tester.pumpAndSettle();

    expect(result!.map((p) => p.targetId).toList(), <String>['A', 'B']);
  });

  testWidgets('only active For Sale and promotable Auctions are eligible', (
    tester,
  ) async {
    await tester.pumpWidget(
      _harness(
        forSales: [
          _forSale('active'),
          _forSale('withdrawn', status: ForSaleStatus.withdrawn),
        ],
        auctions: [
          _auction('scheduled', status: AuctionStatus.scheduled),
          _auction('ended', status: AuctionStatus.ended),
        ],
        onResult: (_) {},
      ),
    );
    await _openPicker(tester);

    expect(find.text('For Sale active'), findsOneWidget);
    expect(find.text('For Sale withdrawn'), findsNothing);
    expect(find.text('Lelang scheduled'), findsOneWidget);
    expect(find.text('Lelang ended'), findsNothing);
  });

  testWidgets(
    'internal picker never offers an external product or a queue for it',
    (tester) async {
      List<PromotionProductSelection>? result;
      await tester.pumpWidget(
        _harness(
          forSales: [_forSale('A')],
          onResult: (value) => result = value,
        ),
      );
      await _openPicker(tester);

      // The internal surface is exactly the internal product sources.
      expect(find.text('For Sale A'), findsOneWidget);
      expect(find.text('Produk Eksternal'), findsNothing);
      expect(find.text('Pilih Produk Eksternal'), findsNothing);

      await _tapProduct(tester, 'For Sale A');
      await tester.tap(find.text('Simpan'));
      await tester.pumpAndSettle();
      expect(result!.single.targetType, 'for_sale');
    },
  );
}
