// CANONICAL BUYER CANCEL FLOW — OrderDetailScreen end-to-end proof.
//
// The backend mutation result is the cancellation authority. A committed
// cancellation must surface the success snackbar even though `orderProvider`
// is autoDispose and the cancel flow never listens to it. A rejected mutation
// (or an in-flight request) must never be reported as success.
import 'dart:async';

import 'package:flutter/material.dart' hide Action;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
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

const String _orderId = 'order-cancel-1';
const String _buyerId = 'buyer-cancel-1';
const String _sellerId = 'seller-cancel-1';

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
  final List<CancelOrderParams> cancelCalls = [];
  Result<void>? cancelResult;
  Completer<Result<void>>? cancelGate;
  int orderSurfaceBuilds = 0;

  @override
  Future<Result<void>> cancelOrder(
    String orderId,
    CancelOrderParams params,
  ) async {
    cancelCalls.add(params);
    final gate = cancelGate;
    if (gate != null) return gate.future;
    return cancelResult ?? Result.success(null);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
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

const _cancelDecision = DecisionContract(
  state: 'pending_payment',
  primaryAction: Action(
    type: 'cancel',
    labelKey: 'action.cancel_order',
    enabled: true,
    endpoint: '/api/v1/orders/order-cancel-1/cancel',
    method: 'POST',
    requiresIdempotency: true,
    financial: false,
  ),
);

Order _pendingOrder() {
  return Order(
    id: _orderId,
    buyerId: _buyerId,
    sellerId: _sellerId,
    items: const [],
    status: OrderStatus.pending,
    paymentMethodCode: 'bank_transfer',
    paymentStatus: PaymentStatus.pending,
    shippingInfo: _shippingInfo,
    pricing: _pricing,
    createdAt: DateTime.utc(2026, 7, 1),
    source: OrderSource.forSale,
    decision: _cancelDecision,
  );
}

Future<_RecordingOrderRepository> _pumpOrderDetail(
  WidgetTester tester, {
  required Order order,
}) async {
  tester.view.physicalSize = const Size(1080, 4000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  final repository = _RecordingOrderRepository(order);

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
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        theme: AppTheme.lightTheme,
        home: OrderDetailScreen(orderId: order.id),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
  return repository;
}

Future<void> _openCancelDialog(WidgetTester tester) async {
  await tester.tap(find.text('Batalkan'));
  await tester.pumpAndSettle();
}

Future<void> _confirmCancel(WidgetTester tester) async {
  await tester.tap(find.widgetWithText(ElevatedButton, 'Batalkan Pesanan'));
  await tester.pumpAndSettle();
}

Future<void> _submitCancel(WidgetTester tester) async {
  await _openCancelDialog(tester);
  await _confirmCancel(tester);
}

void main() {
  testWidgets('successful cancel → mutation, refresh, and success feedback', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _pendingOrder());
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitCancel(tester);

    expect(repository.cancelCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(find.text('Pesanan berhasil dibatalkan'), findsOneWidget);
    expect(find.textContaining('Gagal membatalkan pesanan'), findsNothing);
    // The committed mutation must not be reclassified by a post-await state
    // write on the autoDispose provider.
    expect(tester.takeException(), isNull);
  });

  testWidgets('rejected cancel → failure feedback, never success', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _pendingOrder());
    repository.cancelResult = Result.error(
      'Cannot cancel order that has already been shipped',
      code: 'ALREADY_SHIPPED',
      statusCode: 409,
    );
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitCancel(tester);

    expect(repository.cancelCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(find.text('Gagal membatalkan pesanan. Coba lagi.'), findsOneWidget);
    expect(find.text('Pesanan berhasil dibatalkan'), findsNothing);
  });

  testWidgets('in-flight cancel is not mapped to success', (tester) async {
    final repository = await _pumpOrderDetail(tester, order: _pendingOrder());
    final gate = Completer<Result<void>>();
    repository.cancelGate = gate;

    await _openCancelDialog(tester);
    await tester.tap(find.widgetWithText(ElevatedButton, 'Batalkan Pesanan'));
    await tester.pump();

    expect(repository.cancelCalls, hasLength(1));
    expect(find.text('Pesanan berhasil dibatalkan'), findsNothing);
    expect(find.text('Gagal membatalkan pesanan. Coba lagi.'), findsNothing);

    gate.complete(Result.success(null));
    await tester.pumpAndSettle();

    expect(find.text('Pesanan berhasil dibatalkan'), findsOneWidget);
  });
}
