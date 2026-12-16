// Seller Earnings — Riwayat Penghasilan section contract.
//
// Locks the order-level ledger behaviour on the `/seller/earnings` surface:
// the section renders credited earnings (For Sale and Auction rows), opens the
// per-order breakdown sheet on tap, pages through `next_offset`, and shows
// explicit loading/empty/error states — never a blank section.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/user/identity/verification/verification.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_earnings.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_earning_history.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/withdrawal.dart';
import 'package:hishumi/domains/user/preference/seller/domain/repositories/seller_repository.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/providers/withdraw_notifier.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_earnings_screen.dart';
import 'package:hishumi/domains/user/preference/seller/seller_di.dart';

const String _sellerId = 'seller-1';

class _StaticAuthController extends AuthController {
  _StaticAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

class _StaticVerificationNotifier extends UserVerificationNotifier {
  @override
  UserVerificationState build() => const UserVerificationState.success(
    status: UserVerificationStatus.notSubmitted,
  );

  @override
  Future<void> ensureLoaded() async {}

  @override
  Future<void> loadStatus({bool force = false}) async {}
}

AuthUser _sellerUser() {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: _sellerId,
    createdAt: now,
    updatedAt: now,
    email: 'seller@example.com',
    username: 'seller',
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: true,
    sellerSubscriptionStatus: 'active',
    hasMarketAuthority: true,
  );
}

SellerEarnings _earnings() => SellerEarnings(
  sellerId: _sellerId,
  lifetimeEarnings: 340000,
  availableBalance: 340000,
  withdrawalFeeAmount: 5000,
  totalWithdrawn: 0,
);

SellerEarningRecord _forSale() => SellerEarningRecord(
  orderId: 'order-001',
  orderNumber: 'ORD-FS-001',
  sourceType: 'for_sale',
  orderStatus: 'completed',
  financialStatus: 'released',
  creditedAt: DateTime.utc(2026, 10, 3, 9),
  netAmount: 101000,
  productPrice: 100000,
  discountAmount: 15000,
  discountedProductAmount: 85000,
  shippingTotal: 20000,
  sellerServiceFee: 4000,
);

SellerEarningRecord _auction() => SellerEarningRecord(
  orderId: 'order-002',
  orderNumber: 'ORD-AUC-002',
  sourceType: 'auction',
  orderStatus: 'completed',
  financialStatus: 'released',
  creditedAt: DateTime.utc(2026, 10, 8, 14),
  netAmount: 240000,
  productPrice: 250000,
  shippingTotal: 10000,
  sellerServiceFee: 10000,
);

SellerEarningRecord _refunded() => SellerEarningRecord(
  orderId: 'order-003',
  orderNumber: 'ORD-FS-003',
  sourceType: 'for_sale',
  orderStatus: 'refunded',
  financialStatus: 'refunded',
  creditedAt: DateTime.utc(2026, 10, 11, 16),
  netAmount: 0,
  productPrice: 50000,
  sellerServiceFee: 0,
  hasRefundAdjustment: true,
);

/// Paged fake: page 1 carries the two normal rows and `next_offset = 2`,
/// page 2 carries the refunded row and no further offset.
class _FakeEarningsHistoryRepository extends Object
    implements SellerRepository {
  _FakeEarningsHistoryRepository({this.fail = false, this.empty = false});

  /// When true, both history calls return an error.
  final bool fail;

  /// When true, the history is an empty page (empty state).
  final bool empty;

  /// Hard data recorded for assertions: (limit, offset) per list call.
  final List<(int, int)> historyCalls = [];
  final List<String> detailCalls = [];

  @override
  Future<Result<SellerEarningsHistoryPage>> getEarningsHistory({
    int limit = 20,
    int offset = 0,
  }) async {
    historyCalls.add((limit, offset));
    if (fail) return Result.error('network down');
    if (empty) {
      return Result<SellerEarningsHistoryPage>.success(
        const SellerEarningsHistoryPage(items: []),
      );
    }
    if (offset == 0) {
      return Result<SellerEarningsHistoryPage>.success(
        SellerEarningsHistoryPage(
          items: [_forSale(), _auction()],
          nextOffset: 2,
        ),
      );
    }
    return Result<SellerEarningsHistoryPage>.success(
      SellerEarningsHistoryPage(items: [_refunded()]),
    );
  }

  @override
  Future<Result<SellerEarningRecord>> getEarningDetail(String orderId) async {
    detailCalls.add(orderId);
    if (fail) return Result.error('network down');
    switch (orderId) {
      case 'order-001':
        return Result<SellerEarningRecord>.success(_forSale());
      case 'order-002':
        return Result<SellerEarningRecord>.success(_auction());
      default:
        return Result<SellerEarningRecord>.success(_refunded());
    }
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Widget _app(_FakeEarningsHistoryRepository repo) => ProviderScope(
  retry: (retryCount, error) => null,
  overrides: [
    authControllerProvider.overrideWith(
      () => _StaticAuthController(
        AuthState.authenticated(_sellerUser(), emailVerified: true),
      ),
    ),
    userVerificationNotifierProvider.overrideWith(
      _StaticVerificationNotifier.new,
    ),
    sellerEarningsProvider(_sellerId).overrideWith((ref) async => _earnings()),
    withdrawalHistoryProvider.overrideWith((ref) async => const <Withdrawal>[]),
    sellerRepositoryProvider.overrideWithValue(repo),
  ],
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: const SellerEarningsScreen(),
  ),
);

void main() {
  testWidgets('renders credited For Sale and Auction earnings', (tester) async {
    final repo = _FakeEarningsHistoryRepository();

    await tester.pumpWidget(_app(repo));
    await tester.pumpAndSettle();

    expect(find.text('Riwayat Penghasilan'), findsOneWidget);
    expect(find.text('ORD-FS-001'), findsOneWidget);
    expect(find.text('ORD-AUC-002'), findsOneWidget);
    expect(find.text('For Sale'), findsWidgets);
    expect(find.text('Lelang'), findsWidgets);
    expect(find.text('Dana diteruskan'), findsWidgets);
    // The amount for the For Sale row (Rp 101 000) is visible.
    expect(find.text('Rp 101.000'), findsOneWidget);
    expect(find.text('Rp 240.000'), findsOneWidget);
  });

  testWidgets('load more fetches the next page via offset', (tester) async {
    final repo = _FakeEarningsHistoryRepository();

    await tester.pumpWidget(_app(repo));
    await tester.pumpAndSettle();

    expect(repo.historyCalls, [(20, 0)]);
    expect(find.text('ORD-FS-003'), findsNothing);

    await tester.ensureVisible(find.text('Muat lebih banyak'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Muat lebih banyak'));
    await tester.pumpAndSettle();

    expect(repo.historyCalls, [(20, 0), (20, 2)]);
    expect(find.text('ORD-FS-003'), findsOneWidget);
    // Last page reached — no more "load more" CTA.
    expect(find.text('Muat lebih banyak'), findsNothing);
  });

  testWidgets('tapping a row opens the per-order earning detail', (
    tester,
  ) async {
    final repo = _FakeEarningsHistoryRepository();

    await tester.pumpWidget(_app(repo));
    await tester.pumpAndSettle();

    await tester.tap(find.text('ORD-FS-001'));
    await tester.pumpAndSettle();

    expect(repo.detailCalls, ['order-001']);
    expect(find.text('Rincian Pendapatan'), findsOneWidget);
    expect(find.text('Harga Produk'), findsOneWidget);
    expect(find.text('Diskon Penjual'), findsOneWidget);
    expect(find.text('Biaya Layanan Penjual'), findsOneWidget);
    expect(find.text('Pendapatan Bersih'), findsOneWidget);
    expect(find.text('Rp 101.000'), findsWidgets);
  });

  testWidgets('error state is shown with retry affordance', (tester) async {
    final repo = _FakeEarningsHistoryRepository(fail: true);

    await tester.pumpWidget(_app(repo));
    await tester.pumpAndSettle();

    expect(find.text('Gagal memuat riwayat penghasilan'), findsWidgets);
    expect(find.text('Coba Lagi'), findsOneWidget);
  });

  testWidgets('empty state is shown when no earnings are credited', (
    tester,
  ) async {
    final repo = _FakeEarningsHistoryRepository(empty: true);

    await tester.pumpWidget(_app(repo));
    await tester.pumpAndSettle();

    expect(find.text('Belum ada pendapatan yang dikreditkan'), findsOneWidget);
  });
}
