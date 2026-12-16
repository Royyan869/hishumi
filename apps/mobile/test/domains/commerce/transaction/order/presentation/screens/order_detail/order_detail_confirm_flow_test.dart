// CANONICAL BUYER CONFIRM-RECEIPT FLOW — OrderDetailScreen end-to-end proof.
//
// The backend mutation result is the completion authority. Post-success
// presentation work (refresh + success feedback) must never be reported as
// "Gagal mengonfirmasi penerimaan", and an ambiguous outcome (transport / 5xx)
// must never be claimed as a proven failure.
import 'package:flutter/material.dart' hide Action;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_error_codes.dart'
    show
        disputeActive,
        forbidden,
        invalidState,
        kycRequired,
        networkError,
        requestTimeout;
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/navigation/navigation_handler.dart';
import 'package:hishumi/core/navigation/navigation_provider.dart';
import 'package:hishumi/core/src/auth/app_role.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/entities/order.dart'
    show Action;
import 'package:hishumi/domains/commerce/transaction/order/order.dart'
    hide Action;
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

const String _orderId = 'order-confirm-1';
const String _buyerId = 'buyer-confirm-1';
const String _sellerId = 'seller-confirm-1';

class _FakeBuyerAuthController extends AuthController {
  @override
  AuthState build() {
    final now = DateTime.parse('2026-07-01T00:00:00.000Z');
    final user = AuthUser(
      id: _buyerId,
      createdAt: now,
      updatedAt: now,
      email: 'buyer@example.com',
      username: 'buyer1',
      isEmailVerified: true,
      accountStatus: AccountStatus.active,
      hasSellerProfile: false,
      roles: const [UserRole.user],
      provider: AuthProvider.email,
      lifecycle: ContentLifecycle.active,
    );
    return AuthState.authenticated(user, emailVerified: true);
  }
}

class _RecordingOrderRepository implements OrderRepository {
  _RecordingOrderRepository(this.order);
  final Order order;
  final List<String> completeCalls = [];
  Result<void> completeResult = Result.success(null);
  Object? completeThrow;
  int orderSurfaceBuilds = 0;

  @override
  Future<Result<void>> markAsDelivered(String orderId) async {
    completeCalls.add(orderId);
    final thrown = completeThrow;
    if (thrown != null) throw thrown;
    return completeResult;
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _RecordingNavigationHandler extends Fake implements NavigationHandler {
  int verificationCalls = 0;

  @override
  void navigateToUserVerification() => verificationCalls++;
}

/// A ScaffoldMessenger whose snackbar surface fails. It proves the success
/// feedback exception is caught by the confirm flow and never re-labelled as a
/// completion failure (no second error-snackbar attempt).
class _ThrowingScaffoldMessenger extends ScaffoldMessenger {
  const _ThrowingScaffoldMessenger({
    required this.showCalls,
    required super.child,
  });

  final ValueNotifier<int> showCalls;

  @override
  _ThrowingScaffoldMessengerState createState() =>
      _ThrowingScaffoldMessengerState();
}

class _ThrowingScaffoldMessengerState extends ScaffoldMessengerState {
  @override
  ScaffoldFeatureController<SnackBar, SnackBarClosedReason> showSnackBar(
    SnackBar snackBar, {
    AnimationStyle? snackBarAnimationStyle,
  }) {
    (widget as _ThrowingScaffoldMessenger).showCalls.value++;
    throw StateError('snackbar surface failure');
  }
}

const _shippingInfo = ShippingInfo(
  recipientName: 'Buyer',
  phone: '08123456789',
  address: 'Some address',
  method: ShippingMethod.bus,
  shippingCost: 100000,
);

const _pricing = OrderPricing(
  subtotal: 100000,
  shippingCost: 100000,
  commissionAmount: 0,
  buyerFundedBaseAmount: 200000,
  totalPayableAmount: 200000,
);

const _confirmDecision = DecisionContract(
  state: 'shipped',
  primaryAction: Action(
    type: 'complete',
    labelKey: 'action.confirm_receipt',
    enabled: true,
    endpoint: '/api/v1/orders/order-confirm-1/complete',
    method: 'POST',
    requiresIdempotency: true,
    financial: true,
  ),
);

Order _shippedOrder() {
  return Order(
    id: _orderId,
    buyerId: _buyerId,
    sellerId: _sellerId,
    items: const [],
    status: OrderStatus.shipped,
    paymentMethodCode: 'bank_transfer',
    paymentStatus: PaymentStatus.paid,
    shippingInfo: _shippingInfo,
    pricing: _pricing,
    createdAt: DateTime.utc(2026, 7, 1),
    source: OrderSource.forSale,
    decision: _confirmDecision,
  );
}

Future<_RecordingOrderRepository> _pumpOrderDetail(
  WidgetTester tester, {
  required Order order,
  ValueNotifier<int>? throwingShowCalls,
  _RecordingNavigationHandler? navigation,
}) async {
  tester.view.physicalSize = const Size(1080, 4000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  final repository = _RecordingOrderRepository(order);
  final page = throwingShowCalls == null
      ? OrderDetailScreen(orderId: order.id)
      : _ThrowingScaffoldMessenger(
          showCalls: throwingShowCalls,
          child: OrderDetailScreen(orderId: order.id),
        );

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(_FakeBuyerAuthController.new),
        orderRepositoryProvider.overrideWithValue(repository),
        watchOrderProvider(order.id).overrideWith((ref) {
          // Counts canonical order-surface reads. A mutation must invalidate
          // this provider; the screen renders whatever this read returns.
          repository.orderSurfaceBuilds++;
          return Stream.value(order);
        }),
        navigationHandlerProvider.overrideWithValue(
          navigation ?? _RecordingNavigationHandler(),
        ),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        theme: AppTheme.lightTheme,
        home: page,
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
  return repository;
}

Future<void> _submitConfirmation(WidgetTester tester) async {
  await tester.tap(find.text('Terima Barang'));
  await tester.pumpAndSettle();

  await tester.tap(find.text('Ya, Terima Barang'));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('successful receipt → mutation, refresh, and success feedback', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _shippedOrder());
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitConfirmation(tester);

    expect(repository.completeCalls, hasLength(1));
    expect(repository.completeCalls.single, _orderId);
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(find.text('Penerimaan pesanan dikonfirmasi'), findsOneWidget);
    expect(find.textContaining('Gagal mengonfirmasi penerimaan'), findsNothing);
  });

  testWidgets('rejected receipt → explicit failure feedback, never silent', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _shippedOrder());
    repository.completeResult = Result.error(
      'Order cannot be completed in current state',
      code: invalidState,
      statusCode: 409,
    );
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitConfirmation(tester);

    expect(repository.completeCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(
      find.text('Pesanan tidak dapat diterima pada status saat ini.'),
      findsOneWidget,
    );
    expect(find.text('Penerimaan pesanan dikonfirmasi'), findsNothing);
  });

  testWidgets('dispute rejection keeps its business meaning', (tester) async {
    final repository = await _pumpOrderDetail(tester, order: _shippedOrder());
    repository.completeResult = Result.error(
      'Cannot complete order with active dispute',
      code: disputeActive,
      statusCode: 409,
    );

    await _submitConfirmation(tester);

    expect(
      find.text('Pesanan tidak dapat diterima karena ada sengketa aktif.'),
      findsOneWidget,
    );
    expect(find.text('Penerimaan pesanan dikonfirmasi'), findsNothing);
  });

  testWidgets('KYC_REQUIRED → canonical verification CTA, no automatic retry', (
    tester,
  ) async {
    final navigation = _RecordingNavigationHandler();
    final repository = await _pumpOrderDetail(
      tester,
      order: _shippedOrder(),
      navigation: navigation,
    );
    repository.completeResult = Result.error(
      'KYC_REQUIRED',
      code: kycRequired,
      statusCode: 403,
    );
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitConfirmation(tester);

    expect(find.text('Verifikasi Identitas Diperlukan'), findsOneWidget);
    expect(
      find.text(
        'Demi keamanan transaksi di HiShumi, verifikasi identitas diperlukan saat akumulasi pembelian Anda mencapai Rp1.000.000.\n\nSilakan verifikasi identitas Anda. Setelah disetujui, Anda dapat melanjutkan pembelian.',
      ),
      findsOneWidget,
    );
    expect(find.text('Buka Verifikasi Identitas'), findsOneWidget);
    expect(repository.completeCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(navigation.verificationCalls, 0);

    await tester.tap(find.text('Buka Verifikasi Identitas'));
    await tester.pumpAndSettle();

    expect(navigation.verificationCalls, 1);
    // The rejected completion is never retried automatically.
    expect(repository.completeCalls, hasLength(1));
    expect(find.textContaining('Gagal mengonfirmasi penerimaan'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('KYC_REQUIRED dismissal keeps state and does not navigate', (
    tester,
  ) async {
    final navigation = _RecordingNavigationHandler();
    final repository = await _pumpOrderDetail(
      tester,
      order: _shippedOrder(),
      navigation: navigation,
    );
    repository.completeResult = Result.error(
      'KYC_REQUIRED',
      code: kycRequired,
      statusCode: 403,
    );

    await _submitConfirmation(tester);
    await tester.tap(find.text('Batal'));
    await tester.pumpAndSettle();

    expect(navigation.verificationCalls, 0);
    expect(repository.completeCalls, hasLength(1));
    expect(tester.takeException(), isNull);
  });

  testWidgets('other 403 keeps its existing completion behavior', (
    tester,
  ) async {
    final navigation = _RecordingNavigationHandler();
    final repository = await _pumpOrderDetail(
      tester,
      order: _shippedOrder(),
      navigation: navigation,
    );
    repository.completeResult = Result.error(
      'Only the buyer can confirm acceptance.',
      code: forbidden,
      statusCode: 403,
    );

    await _submitConfirmation(tester);

    expect(find.text('Verifikasi Identitas Diperlukan'), findsNothing);
    expect(navigation.verificationCalls, 0);
    expect(
      find.text('Hanya pembeli yang dapat mengonfirmasi penerimaan.'),
      findsOneWidget,
    );
  });

  testWidgets('network failure is not misclassified as KYC_REQUIRED', (
    tester,
  ) async {
    final navigation = _RecordingNavigationHandler();
    final repository = await _pumpOrderDetail(
      tester,
      order: _shippedOrder(),
      navigation: navigation,
    );
    repository.completeResult = Result.error(
      'Network unreachable',
      code: networkError,
    );

    await _submitConfirmation(tester);

    expect(find.text('Verifikasi Identitas Diperlukan'), findsNothing);
    expect(navigation.verificationCalls, 0);
    expect(
      find.text(
        'Status penerimaan belum dapat dipastikan. Periksa detail pesanan.',
      ),
      findsOneWidget,
    );
  });

  testWidgets('transport failure remains an ambiguous outcome, not a failure', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _shippedOrder());
    repository.completeResult = Result.error(
      'Connection timed out. Please try again.',
      code: requestTimeout,
    );
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitConfirmation(tester);

    expect(repository.completeCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(
      find.text(
        'Status penerimaan belum dapat dipastikan. Periksa detail pesanan.',
      ),
      findsOneWidget,
    );
    expect(find.textContaining('Gagal mengonfirmasi penerimaan'), findsNothing);
    expect(find.text('Penerimaan pesanan dikonfirmasi'), findsNothing);
  });

  testWidgets('5xx outcome remains ambiguous, not a proven failure', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _shippedOrder());
    repository.completeResult = Result.error(
      'Something went wrong',
      code: 'INTERNAL_SERVER_ERROR',
      statusCode: 500,
    );

    await _submitConfirmation(tester);

    expect(
      find.text(
        'Status penerimaan belum dapat dipastikan. Periksa detail pesanan.',
      ),
      findsOneWidget,
    );
    expect(find.textContaining('Gagal mengonfirmasi penerimaan'), findsNothing);
  });

  testWidgets('thrown request never claims the completion failed', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _shippedOrder());
    repository.completeThrow = StateError('socket closed mid-flight');
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitConfirmation(tester);

    expect(repository.completeCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(
      find.text(
        'Status penerimaan belum dapat dipastikan. Periksa detail pesanan.',
      ),
      findsOneWidget,
    );
    expect(find.textContaining('Gagal mengonfirmasi penerimaan'), findsNothing);
  });

  testWidgets('post-success feedback exception never becomes a false failure', (
    tester,
  ) async {
    final showCalls = ValueNotifier<int>(0);
    addTearDown(showCalls.dispose);
    final repository = await _pumpOrderDetail(
      tester,
      order: _shippedOrder(),
      throwingShowCalls: showCalls,
    );
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitConfirmation(tester);

    // Exactly one snackbar attempt (success). No fallback error snackbar.
    expect(showCalls.value, 1);
    expect(repository.completeCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(find.textContaining('Gagal mengonfirmasi penerimaan'), findsNothing);
    expect(
      find.text(
        'Status penerimaan belum dapat dipastikan. Periksa detail pesanan.',
      ),
      findsNothing,
    );
    expect(tester.takeException(), isNull);
  });
}
