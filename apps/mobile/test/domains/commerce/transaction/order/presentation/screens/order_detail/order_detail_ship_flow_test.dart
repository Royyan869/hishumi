// CANONICAL SELLER SHIP FLOW — OrderDetailScreen end-to-end proof.
//
// The backend mutation result is the shipment authority. Post-success
// presentation work (refresh + success feedback) must never be reported as
// "Gagal mengirim pesanan".
import 'package:flutter/material.dart' hide Action;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_error_codes.dart' show requestTimeout;
import 'package:hishumi/core/common/result.dart';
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

const String _orderId = 'order-ship-1';
const String _buyerId = 'buyer-ship-1';
const String _sellerId = 'seller-ship-1';
const String _reference = 'JNE123456789';

class _FakeSellerAuthController extends AuthController {
  @override
  AuthState build() {
    final now = DateTime.parse('2026-07-01T00:00:00.000Z');
    final user = AuthUser(
      id: _sellerId,
      createdAt: now,
      updatedAt: now,
      email: 'seller@example.com',
      username: 'seller1',
      isEmailVerified: true,
      accountStatus: AccountStatus.active,
      hasSellerProfile: true,
      sellerSubscriptionStatus: 'active',
      hasMarketAuthority: true,
      roles: const [UserRole.user],
      provider: AuthProvider.email,
      lifecycle: ContentLifecycle.active,
    );
    return AuthState.authenticated(user, emailVerified: true);
  }
}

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
      sellerSubscriptionStatus: null,
      hasMarketAuthority: false,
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
  final List<MarkAsShippedParams> shipCalls = [];
  Result<void> shipResult = Result.success(null);
  int orderSurfaceBuilds = 0;

  @override
  Future<Result<void>> markAsShipped(MarkAsShippedParams params) async {
    shipCalls.add(params);
    return shipResult;
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

/// A ScaffoldMessenger whose snackbar surface fails. It proves the success
/// feedback exception is caught by the ship flow and never re-labelled as a
/// shipment failure (no second error-snackbar attempt).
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

const _shipDecision = DecisionContract(
  state: 'paid',
  primaryAction: Action(
    type: 'mark_shipped',
    labelKey: 'action.mark_shipped',
    enabled: true,
    endpoint: '/api/v1/orders/order-ship-1/ship',
    method: 'POST',
    requiresIdempotency: true,
    financial: false,
  ),
);

Order _paidOrder() {
  return Order(
    id: _orderId,
    buyerId: _buyerId,
    sellerId: _sellerId,
    items: const [],
    status: OrderStatus.paid,
    paymentMethodCode: 'bank_transfer',
    paymentStatus: PaymentStatus.paid,
    shippingInfo: _shippingInfo,
    pricing: _pricing,
    createdAt: DateTime.utc(2026, 7, 1),
    source: OrderSource.forSale,
    decision: _shipDecision,
  );
}

const _shippedShippingInfo = ShippingInfo(
  recipientName: 'Buyer',
  phone: '08123456789',
  address: 'Some address',
  method: ShippingMethod.bus,
  shippingCost: 100000,
  trackingNumber: _reference,
  referenceType: 'tracking',
);

const _shippedSellerDecision = DecisionContract(state: 'shipped');

const _shippedBuyerDecision = DecisionContract(
  state: 'shipped',
  primaryAction: Action(
    type: 'complete',
    labelKey: 'action.confirm_receipt',
    enabled: true,
    endpoint: '/api/v1/orders/order-ship-1/complete',
    method: 'POST',
    requiresIdempotency: true,
    financial: true,
  ),
);

Order _shippedOrder({required DecisionContract decision}) {
  return Order(
    id: _orderId,
    buyerId: _buyerId,
    sellerId: _sellerId,
    items: const [],
    status: OrderStatus.shipped,
    paymentMethodCode: 'bank_transfer',
    paymentStatus: PaymentStatus.paid,
    shippingInfo: _shippedShippingInfo,
    pricing: _pricing,
    createdAt: DateTime.utc(2026, 7, 1),
    source: OrderSource.forSale,
    decision: decision,
  );
}

Future<_RecordingOrderRepository> _pumpOrderDetail(
  WidgetTester tester, {
  required Order order,
  AuthController Function()? authController,
  ValueNotifier<int>? throwingShowCalls,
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
        authControllerProvider.overrideWith(
          authController ?? _FakeSellerAuthController.new,
        ),
        orderRepositoryProvider.overrideWithValue(repository),
        watchOrderProvider(order.id).overrideWith((ref) {
          // Counts canonical order-surface reads. A mutation must invalidate
          // this provider; the screen renders whatever this read returns.
          repository.orderSurfaceBuilds++;
          return Stream.value(order);
        }),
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

Future<void> _submitShipment(WidgetTester tester) async {
  await tester.tap(find.text('Kirim Pesanan'));
  await tester.pumpAndSettle();

  await tester.enterText(find.byType(TextField).first, _reference);
  await tester.tap(
    find.widgetWithText(ElevatedButton, 'Konfirmasi Pengiriman'),
  );
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('successful ship → mutation, refresh, and success feedback', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _paidOrder());
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitShipment(tester);

    expect(repository.shipCalls, hasLength(1));
    expect(repository.shipCalls.single.orderId, _orderId);
    expect(repository.shipCalls.single.shippingReference, _reference);
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(find.text('Pesanan berhasil dikirim'), findsOneWidget);
    expect(find.textContaining('Gagal mengirim pesanan'), findsNothing);
  });

  testWidgets('rejected ship → explicit failure feedback, never silent', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _paidOrder());
    repository.shipResult = Result.error(
      'Order cannot be marked shipped in current state',
      code: 'INVALID_STATE',
      statusCode: 409,
    );
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitShipment(tester);

    expect(repository.shipCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(
      find.text('Pesanan tidak dapat dikirim pada status saat ini.'),
      findsOneWidget,
    );
    expect(find.text('Pesanan berhasil dikirim'), findsNothing);
  });

  testWidgets('transport failure remains an ambiguous outcome, not a failure', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _paidOrder());
    repository.shipResult = Result.error(
      'Connection timed out. Please try again.',
      code: requestTimeout,
    );
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitShipment(tester);

    expect(repository.shipCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(
      find.text(
        'Status pengiriman belum dapat dipastikan. Periksa detail pesanan.',
      ),
      findsOneWidget,
    );
    expect(find.textContaining('Gagal mengirim pesanan'), findsNothing);
    expect(find.text('Pesanan berhasil dikirim'), findsNothing);
  });

  testWidgets('5xx outcome remains ambiguous, not a proven failure', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _paidOrder());
    repository.shipResult = Result.error(
      'Something went wrong',
      code: 'INTERNAL_SERVER_ERROR',
      statusCode: 500,
    );
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitShipment(tester);

    expect(repository.shipCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(
      find.text(
        'Status pengiriman belum dapat dipastikan. Periksa detail pesanan.',
      ),
      findsOneWidget,
    );
    expect(find.textContaining('Gagal mengirim pesanan'), findsNothing);
    expect(find.text('Pesanan berhasil dikirim'), findsNothing);
  });

  testWidgets('post-success feedback exception never becomes a false failure', (
    tester,
  ) async {
    final showCalls = ValueNotifier<int>(0);
    addTearDown(showCalls.dispose);
    final repository = await _pumpOrderDetail(
      tester,
      order: _paidOrder(),
      throwingShowCalls: showCalls,
    );
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitShipment(tester);

    // Exactly one snackbar attempt (success). No fallback error snackbar.
    expect(showCalls.value, 1);
    expect(repository.shipCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(find.textContaining('Gagal mengirim pesanan'), findsNothing);
    expect(
      find.text(
        'Status pengiriman belum dapat dipastikan. Periksa detail pesanan.',
      ),
      findsNothing,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'shipped seller sees the stored reference but no update-reference CTA',
    (tester) async {
      final repository = await _pumpOrderDetail(
        tester,
        order: _shippedOrder(decision: _shippedSellerDecision),
        authController: _FakeSellerAuthController.new,
      );

      // The reference is a read-only fact on the order detail surface.
      expect(find.text(_reference), findsWidgets);
      expect(find.text('Nomor Resi'), findsWidgets);

      // The retired update-reference feature has no reachable surface.
      expect(find.text('Update Nomor Resi'), findsNothing);
      expect(find.text('Update Tracking'), findsNothing);
      expect(find.text('Update Referensi Pengiriman'), findsNothing);
      expect(find.text('Konfirmasi Pengiriman'), findsNothing);
      expect(repository.shipCalls, isEmpty);
    },
  );

  testWidgets('shipped buyer can read the stored shipping reference', (
    tester,
  ) async {
    await _pumpOrderDetail(
      tester,
      order: _shippedOrder(decision: _shippedBuyerDecision),
      authController: _FakeBuyerAuthController.new,
    );

    expect(find.text(_reference), findsWidgets);
    expect(find.text('Nomor Resi'), findsWidgets);
    // Buyer's own shipped action remains intact.
    expect(find.text('Terima Barang'), findsWidgets);
    expect(find.text('Update Nomor Resi'), findsNothing);
  });
}
