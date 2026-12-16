// CANONICAL BUYER EXTEND-CONFIRMATION FLOW — OrderDetailScreen end-to-end proof.
//
// The backend mutation result is the extension authority. A committed
// extension must surface the success snackbar even though `orderProvider` is
// autoDispose and the extend flow never listens to it. A rejected mutation or
// an in-flight request must never be reported as success.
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

const String _orderId = 'order-extend-1';
const String _buyerId = 'buyer-extend-1';
const String _sellerId = 'seller-extend-1';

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
  final List<String> extendCalls = [];
  Result<void>? extendResult;
  Completer<Result<void>>? extendGate;
  Object? extendThrow;
  int orderSurfaceBuilds = 0;

  @override
  Future<Result<void>> extendOrderConfirmation(String orderId) async {
    extendCalls.add(orderId);
    final thrown = extendThrow;
    if (thrown != null) throw thrown;
    final gate = extendGate;
    if (gate != null) return gate.future;
    return extendResult ?? Result.success(null);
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

const _extendDecision = DecisionContract(
  state: 'shipped',
  primaryAction: Action(
    type: 'extend_confirmation',
    labelKey: 'action.extend_confirmation',
    enabled: true,
    endpoint: '/api/v1/orders/order-extend-1/extend-confirmation',
    method: 'POST',
    requiresIdempotency: true,
    financial: false,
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
    decision: _extendDecision,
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

Future<void> _openExtendDialog(WidgetTester tester) async {
  await tester.tap(find.text('Perpanjang Konfirmasi'));
  await tester.pumpAndSettle();
}

Future<void> _confirmExtend(WidgetTester tester) async {
  await tester.tap(find.text('Perpanjang'));
  await tester.pumpAndSettle();
}

Future<void> _submitExtend(WidgetTester tester) async {
  await _openExtendDialog(tester);
  await _confirmExtend(tester);
}

void main() {
  testWidgets('successful extend → mutation, refresh, and success feedback', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _shippedOrder());
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitExtend(tester);

    expect(repository.extendCalls, hasLength(1));
    expect(repository.extendCalls.single, _orderId);
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(find.text('Masa konfirmasi berhasil diperpanjang'), findsOneWidget);
    expect(find.textContaining('Gagal memperpanjang konfirmasi'), findsNothing);
    // The committed mutation must not be reclassified by a post-await state
    // write on the autoDispose provider.
    expect(tester.takeException(), isNull);
  });

  testWidgets('rejected extend → failure feedback, never success', (
    tester,
  ) async {
    final repository = await _pumpOrderDetail(tester, order: _shippedOrder());
    repository.extendResult = Result.error(
      'extension only allowed near expiry',
      code: 'INVALID_STATE',
      statusCode: 409,
    );
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitExtend(tester);

    expect(repository.extendCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(
      find.text('Gagal memperpanjang konfirmasi. Coba lagi.'),
      findsOneWidget,
    );
    expect(find.text('Masa konfirmasi berhasil diperpanjang'), findsNothing);
  });

  testWidgets('thrown mutation never claims a proven failure', (tester) async {
    final repository = await _pumpOrderDetail(tester, order: _shippedOrder());
    repository.extendThrow = StateError('socket closed mid-flight');
    final initialRefreshTriggerBuilds = repository.orderSurfaceBuilds;

    await _submitExtend(tester);

    expect(repository.extendCalls, hasLength(1));
    expect(
      repository.orderSurfaceBuilds,
      greaterThan(initialRefreshTriggerBuilds),
    );
    expect(
      find.text(
        'Status perpanjangan belum dapat dipastikan. Periksa detail pesanan.',
      ),
      findsOneWidget,
    );
    expect(find.text('Masa konfirmasi berhasil diperpanjang'), findsNothing);
    expect(
      find.text('Gagal memperpanjang konfirmasi. Coba lagi.'),
      findsNothing,
    );
  });

  testWidgets('in-flight extend is not mapped to success', (tester) async {
    final repository = await _pumpOrderDetail(tester, order: _shippedOrder());
    final gate = Completer<Result<void>>();
    repository.extendGate = gate;

    await _openExtendDialog(tester);
    await tester.tap(find.text('Perpanjang'));
    await tester.pump();

    expect(repository.extendCalls, hasLength(1));
    expect(find.text('Masa konfirmasi berhasil diperpanjang'), findsNothing);
    expect(
      find.text('Gagal memperpanjang konfirmasi. Coba lagi.'),
      findsNothing,
    );

    gate.complete(Result.success(null));
    await tester.pumpAndSettle();

    expect(find.text('Masa konfirmasi berhasil diperpanjang'), findsOneWidget);
  });
}
