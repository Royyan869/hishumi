import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/config/seller_upgrade_config_entity.dart';
import 'package:hishumi/core/config/seller_upgrade_config_provider.dart';
import 'package:hishumi/domains/commerce/transaction/order/order.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart'
    show shippingNotifierProvider;
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/shipping_notifier.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/shipping_state.dart';
import 'package:hishumi/domains/user/identity/verification/verification.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_earnings.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription.dart';
import 'package:hishumi/domains/user/preference/seller/domain/repositories/seller_repository.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_dashboard_screen.dart';
import 'package:hishumi/domains/user/preference/seller/seller_di.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/providers/authenticated_account_provider.dart';

const _sellerId = 'seller-queue-001';

class _StaticAuthController extends AuthController {
  _StaticAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

class _StaticUserVerificationNotifier extends UserVerificationNotifier {
  _StaticUserVerificationNotifier(this._state);

  final UserVerificationState _state;

  @override
  UserVerificationState build() => _state;

  @override
  Future<void> loadStatus({bool force = false}) async {}
}

class _StaticShippingNotifier extends ShippingNotifier {
  _StaticShippingNotifier(this._state);

  final ShippingSetupsListState _state;

  @override
  ShippingSetupsListState build() => _state;
}

/// Minimal stub whose getSubscription fails. Used to prove the REAL
/// sellerSubscriptionFutureProvider surfaces an AsyncError instead of a
/// fabricated SellerSubscription.empty() when the backend call fails.
class _FailingSubscriptionSellerRepository implements SellerRepository {
  @override
  Future<Result<SellerSubscription>> getSubscription(String sellerId) async {
    return Result.error('network down');
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => throw UnimplementedError(
    'Not implemented in test stub: ${invocation.memberName}',
  );
}

AuthUser _sellerUser({
  required bool hasMarketAuthority,
  required String sellerSubscriptionStatus,
}) {
  final now = DateTime.now();
  return AuthUser(
    id: _sellerId,
    createdAt: now,
    updatedAt: now,
    email: 'seller@example.com',
    username: 'seller-queue',
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: true,
    sellerSubscriptionStatus: sellerSubscriptionStatus,
    hasMarketAuthority: hasMarketAuthority,
  );
}

OrderItem _orderItem({required String id, required String label}) {
  return OrderItem(
    id: id,
    productId: 'product-$id',
    name: label,
    price: 100000,
    quantity: 1,
  );
}

Order _order({required String id, required OrderStatus status}) {
  final now = DateTime.now();
  return Order(
    id: id,
    buyerId: 'buyer-001',
    sellerId: _sellerId,
    items: [_orderItem(id: id, label: 'Order $id')],
    status: status,
    paymentMethodCode: 'bank_transfer',
    paymentStatus: PaymentStatus.pending,
    shippingInfo: const ShippingInfo(
      recipientName: 'Buyer',
      phone: '08123456789',
      address: 'Jl. Contoh 1',
      method: ShippingMethod.bus,
      shippingCost: 10000,
    ),
    pricing: const OrderPricing(
      subtotal: 100000,
      shippingCost: 10000,
      commissionAmount: 0,
      buyerFundedBaseAmount: 110000,
      totalPayableAmount: 110000,
    ),
    createdAt: now,
    source: OrderSource.forSale,
  );
}

ShippingSetup _activeShippingSetup() {
  final now = DateTime.now();
  return ShippingSetup(
    id: 'shipping-1',
    name: 'Bus Kencana',
    type: ShippingType.bus,
    coverageAreas: const [],
    isActive: true,
    createdAt: now,
    updatedAt: now,
  );
}

SellerSubscription _subscription({required Duration expiresIn}) {
  final now = DateTime.now();
  return SellerSubscription(
    isActive: true,
    yearlyFee: 70000,
    startDate: now.subtract(const Duration(days: 30)),
    expiryDate: now.add(expiresIn),
    status: SubscriptionStatus.active,
    paymentId: 'pay-001',
    createdAt: now.subtract(const Duration(days: 30)),
  );
}

SellerUpgradeConfigEntity _upgradeConfig({int renewalReminderDays = 7}) {
  return SellerUpgradeConfigEntity(
    yearlyFee: 70000,
    durationDays: 365,
    isEnabled: true,
    renewalReminderDays: renewalReminderDays,
  );
}

SellerEarnings _earnings() {
  return SellerEarnings(
    sellerId: _sellerId,
    lifetimeEarnings: 890000,
    availableBalance: 125000,
    withdrawalFeeAmount: 5000,
    totalWithdrawn: 420000,
  );
}

dynamic _dashboardOverrides({
  required AuthUser user,
  required List<Order> pendingOrders,
  required List<Order> paidOrders,
  required UserVerificationState verificationState,
  required ShippingSetupsListState shippingState,
  required SellerSubscription subscription,
  required SellerUpgradeConfigEntity upgradeConfig,
}) {
  return [
    authControllerProvider.overrideWith(
      () => _StaticAuthController(
        AuthState.authenticated(user, emailVerified: true),
      ),
    ),
    authenticatedUserProvider.overrideWith((ref) => user),
    userVerificationNotifierProvider.overrideWith(
      () => _StaticUserVerificationNotifier(verificationState),
    ),
    shippingNotifierProvider.overrideWith(
      () => _StaticShippingNotifier(shippingState),
    ),
    sellerEarningsProvider(_sellerId).overrideWith((ref) async => _earnings()),
    watchSellerOrdersProvider(
      sellerId: _sellerId,
      status: OrderStatus.pending,
    ).overrideWith((ref) => Stream.value(pendingOrders)),
    watchSellerOrdersProvider(
      sellerId: _sellerId,
      status: OrderStatus.paid,
    ).overrideWith((ref) => Stream.value(paidOrders)),
    sellerSubscriptionFutureProvider(
      _sellerId,
    ).overrideWith((ref) async => subscription),
    sellerUpgradeConfigProvider.overrideWith((ref) async => upgradeConfig),
  ];
}

GoRouter _router() {
  return GoRouter(
    initialLocation: RoutePaths.sellerDashboard,
    routes: [
      GoRoute(
        path: RoutePaths.sellerDashboard,
        builder: (context, state) => const SellerDashboardScreen(),
      ),
      GoRoute(
        path: '/seller/orders',
        builder: (context, state) =>
            Scaffold(body: Center(child: Text(state.uri.toString()))),
      ),
      GoRoute(
        path: RoutePaths.addresses,
        builder: (context, state) =>
            Scaffold(body: Center(child: Text(state.uri.toString()))),
      ),
      GoRoute(
        path: RoutePaths.sellerShipping,
        builder: (context, state) =>
            Scaffold(body: Center(child: Text(state.uri.toString()))),
      ),
      GoRoute(
        path: RoutePaths.sellerForSales,
        builder: (context, state) =>
            Scaffold(body: Center(child: Text(state.uri.toString()))),
      ),
      GoRoute(
        path: RoutePaths.sellerForSales,
        builder: (context, state) =>
            Scaffold(body: Center(child: Text(state.uri.toString()))),
      ),
      GoRoute(
        path: RoutePaths.userVerification,
        builder: (context, state) =>
            Scaffold(body: Center(child: Text(state.uri.toString()))),
      ),
      GoRoute(
        path: RoutePaths.sellerUpgrade,
        builder: (context, state) =>
            Scaffold(body: Center(child: Text(state.uri.toString()))),
      ),
    ],
  );
}

Widget _buildApp(dynamic overrides) {
  return ProviderScope(
    overrides: overrides,
    child: MaterialApp.router(
      routerConfig: _router(),
      theme: ThemeData(useMaterial3: true),
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
    ),
  );
}

Future<void> _pumpDashboard(
  WidgetTester tester, {
  required dynamic overrides,
}) async {
  await tester.pumpWidget(_buildApp(overrides));
  await tester.pumpAndSettle();
}

Future<void> _showActionQueue(
  WidgetTester tester, {
  required Finder anchor,
}) async {
  await tester.dragUntilVisible(
    anchor,
    find.byType(Scrollable),
    const Offset(0, -300),
  );
  await tester.pumpAndSettle();
}

Future<void> _tapAndExpectRoute(
  WidgetTester tester, {
  required dynamic overrides,
  required Finder anchor,
  required Key key,
  required String expectedLocation,
}) async {
  await _pumpDashboard(tester, overrides: overrides);
  await _showActionQueue(tester, anchor: anchor);
  await tester.tap(find.byKey(key));
  await tester.pumpAndSettle();

  expect(find.text(expectedLocation), findsOneWidget);
}

Future<void> _tapDashboardQuickActionAndExpectRoute(
  WidgetTester tester, {
  required dynamic overrides,
  required Finder target,
  required String expectedLocation,
}) async {
  await _pumpDashboard(tester, overrides: overrides);
  await tester.dragUntilVisible(
    target,
    find.byType(Scrollable),
    const Offset(0, -300),
  );
  await tester.pumpAndSettle();
  await tester.tap(target);
  await tester.pumpAndSettle();

  expect(find.text(expectedLocation), findsOneWidget);
}

void main() {
  group('SellerDashboardScreen operational action queue', () {
    testWidgets('renders every actionable seller task in one queue', (
      tester,
    ) async {
      await _pumpDashboard(
        tester,
        overrides: _dashboardOverrides(
          user: _sellerUser(
            hasMarketAuthority: false,
            sellerSubscriptionStatus: 'expired',
          ),
          pendingOrders: [_order(id: 'pending-1', status: OrderStatus.pending)],
          paidOrders: [_order(id: 'paid-1', status: OrderStatus.paid)],
          verificationState: const UserVerificationState.success(
            status: UserVerificationStatus.needsResubmission,
          ),
          shippingState: const ShippingSetupsListLoaded([]),
          subscription: _subscription(expiresIn: const Duration(days: -1)),
          upgradeConfig: _upgradeConfig(),
        ),
      );

      await _showActionQueue(
        tester,
        anchor: find.byKey(const Key('seller-action-queue-pending-orders')),
      );

      expect(
        find.byKey(const Key('seller-action-queue-pending-orders')),
        findsOneWidget,
      );
      expect(
        find.byKey(const Key('seller-action-queue-paid-orders')),
        findsOneWidget,
      );
      expect(
        find.byKey(const Key('seller-action-queue-verification')),
        findsOneWidget,
      );
      expect(
        find.byKey(const Key('seller-action-queue-sender-address')),
        findsOneWidget,
      );
      expect(
        find.byKey(const Key('seller-action-queue-shipping-option')),
        findsOneWidget,
      );
      // Expired is banner-owned now — the queue must NOT repeat it.
      expect(
        find.byKey(const Key('seller-action-queue-subscription-expired')),
        findsNothing,
      );
      expect(find.text('Antrian Tindakan Operasional'), findsOneWidget);
    });

    testWidgets('routes the order queue CTA to /seller/orders', (tester) async {
      await _pumpDashboard(
        tester,
        overrides: _dashboardOverrides(
          user: _sellerUser(
            hasMarketAuthority: false,
            sellerSubscriptionStatus: 'expired',
          ),
          pendingOrders: [_order(id: 'pending-1', status: OrderStatus.pending)],
          paidOrders: [_order(id: 'paid-1', status: OrderStatus.paid)],
          verificationState: const UserVerificationState.success(
            status: UserVerificationStatus.needsResubmission,
          ),
          shippingState: const ShippingSetupsListLoaded([]),
          subscription: _subscription(expiresIn: const Duration(days: -1)),
          upgradeConfig: _upgradeConfig(),
        ),
      );

      await _tapAndExpectRoute(
        tester,
        overrides: _dashboardOverrides(
          user: _sellerUser(
            hasMarketAuthority: false,
            sellerSubscriptionStatus: 'expired',
          ),
          pendingOrders: [_order(id: 'pending-1', status: OrderStatus.pending)],
          paidOrders: [_order(id: 'paid-1', status: OrderStatus.paid)],
          verificationState: const UserVerificationState.success(
            status: UserVerificationStatus.needsResubmission,
          ),
          shippingState: const ShippingSetupsListLoaded([]),
          subscription: _subscription(expiresIn: const Duration(days: -1)),
          upgradeConfig: _upgradeConfig(),
        ),
        anchor: find.byKey(const Key('seller-action-queue-pending-orders')),
        key: const Key('seller-action-queue-pending-orders'),
        expectedLocation: '/seller/orders',
      );
    });

    testWidgets('routes the non-order queue CTAs to canonical pages', (
      tester,
    ) async {
      await _pumpDashboard(
        tester,
        overrides: _dashboardOverrides(
          user: _sellerUser(
            hasMarketAuthority: false,
            sellerSubscriptionStatus: 'expired',
          ),
          pendingOrders: [_order(id: 'pending-1', status: OrderStatus.pending)],
          paidOrders: [_order(id: 'paid-1', status: OrderStatus.paid)],
          verificationState: const UserVerificationState.success(
            status: UserVerificationStatus.needsResubmission,
          ),
          shippingState: const ShippingSetupsListLoaded([]),
          subscription: _subscription(expiresIn: const Duration(days: -1)),
          upgradeConfig: _upgradeConfig(),
        ),
      );

      await _tapAndExpectRoute(
        tester,
        overrides: _dashboardOverrides(
          user: _sellerUser(
            hasMarketAuthority: false,
            sellerSubscriptionStatus: 'expired',
          ),
          pendingOrders: [_order(id: 'pending-1', status: OrderStatus.pending)],
          paidOrders: [_order(id: 'paid-1', status: OrderStatus.paid)],
          verificationState: const UserVerificationState.success(
            status: UserVerificationStatus.needsResubmission,
          ),
          shippingState: const ShippingSetupsListLoaded([]),
          subscription: _subscription(expiresIn: const Duration(days: -1)),
          upgradeConfig: _upgradeConfig(),
        ),
        anchor: find.byKey(const Key('seller-action-queue-sender-address')),
        key: const Key('seller-action-queue-sender-address'),
        expectedLocation: '/profile/addresses',
      );
      await _tapAndExpectRoute(
        tester,
        overrides: _dashboardOverrides(
          user: _sellerUser(
            hasMarketAuthority: false,
            sellerSubscriptionStatus: 'expired',
          ),
          pendingOrders: [_order(id: 'pending-1', status: OrderStatus.pending)],
          paidOrders: [_order(id: 'paid-1', status: OrderStatus.paid)],
          verificationState: const UserVerificationState.success(
            status: UserVerificationStatus.needsResubmission,
          ),
          shippingState: const ShippingSetupsListLoaded([]),
          subscription: _subscription(expiresIn: const Duration(days: -1)),
          upgradeConfig: _upgradeConfig(),
        ),
        anchor: find.byKey(const Key('seller-action-queue-shipping-option')),
        key: const Key('seller-action-queue-shipping-option'),
        expectedLocation: '/seller/shipping',
      );
      await _tapAndExpectRoute(
        tester,
        overrides: _dashboardOverrides(
          user: _sellerUser(
            hasMarketAuthority: false,
            sellerSubscriptionStatus: 'expired',
          ),
          pendingOrders: [_order(id: 'pending-1', status: OrderStatus.pending)],
          paidOrders: [_order(id: 'paid-1', status: OrderStatus.paid)],
          verificationState: const UserVerificationState.success(
            status: UserVerificationStatus.needsResubmission,
          ),
          shippingState: const ShippingSetupsListLoaded([]),
          subscription: _subscription(expiresIn: const Duration(days: -1)),
          upgradeConfig: _upgradeConfig(),
        ),
        anchor: find.byKey(const Key('seller-action-queue-verification')),
        key: const Key('seller-action-queue-verification'),
        expectedLocation: '/settings/verification',
      );
    });

    testWidgets('routes For Sale Saya to the canonical seller inventory page', (
      tester,
    ) async {
      final overrides = _dashboardOverrides(
        user: _sellerUser(
          hasMarketAuthority: false,
          sellerSubscriptionStatus: 'expired',
        ),
        pendingOrders: [_order(id: 'pending-1', status: OrderStatus.pending)],
        paidOrders: [_order(id: 'paid-1', status: OrderStatus.paid)],
        verificationState: const UserVerificationState.success(
          status: UserVerificationStatus.needsResubmission,
        ),
        shippingState: const ShippingSetupsListLoaded([]),
        subscription: _subscription(expiresIn: const Duration(days: -1)),
        upgradeConfig: _upgradeConfig(),
      );

      await _tapDashboardQuickActionAndExpectRoute(
        tester,
        overrides: overrides,
        target: find.text('For Sale Saya'),
        expectedLocation: '/seller/for-sale',
      );
    });

    testWidgets('shows the expiring soon warning inside the reminder window', (
      tester,
    ) async {
      await _pumpDashboard(
        tester,
        overrides: _dashboardOverrides(
          user: _sellerUser(
            hasMarketAuthority: true,
            sellerSubscriptionStatus: 'active',
          ),
          pendingOrders: const [],
          paidOrders: const [],
          verificationState: const UserVerificationState.success(
            status: UserVerificationStatus.approved,
          ),
          shippingState: ShippingSetupsListLoaded([_activeShippingSetup()]),
          subscription: _subscription(expiresIn: const Duration(days: 5)),
          upgradeConfig: _upgradeConfig(renewalReminderDays: 7),
        ),
      );

      await _showActionQueue(
        tester,
        anchor: find.text('Subscription Segera Berakhir'),
      );

      expect(
        find.byKey(const Key('seller-action-queue-subscription-expiring')),
        findsOneWidget,
      );
      expect(find.text('Subscription Segera Berakhir'), findsOneWidget);
      expect(find.textContaining('Berakhir dalam'), findsOneWidget);
    });

    testWidgets('shows the ready state when no action remains', (tester) async {
      await _pumpDashboard(
        tester,
        overrides: _dashboardOverrides(
          user: _sellerUser(
            hasMarketAuthority: true,
            sellerSubscriptionStatus: 'active',
          ),
          pendingOrders: const [],
          paidOrders: const [],
          verificationState: const UserVerificationState.success(
            status: UserVerificationStatus.approved,
          ),
          shippingState: ShippingSetupsListLoaded([_activeShippingSetup()]),
          subscription: _subscription(expiresIn: const Duration(days: 60)),
          upgradeConfig: _upgradeConfig(),
        ),
      );

      await _showActionQueue(
        tester,
        anchor: find.text('Operasional toko siap'),
      );

      expect(find.text('Operasional toko siap'), findsOneWidget);
      expect(
        find.text('Tidak ada tindakan yang menunggu saat ini.'),
        findsOneWidget,
      );
      expect(
        find.byKey(const Key('seller-action-queue-pending-orders')),
        findsNothing,
      );
      expect(
        find.byKey(const Key('seller-action-queue-paid-orders')),
        findsNothing,
      );
      expect(
        find.byKey(const Key('seller-action-queue-verification')),
        findsNothing,
      );
      expect(
        find.byKey(const Key('seller-action-queue-sender-address')),
        findsNothing,
      );
      expect(
        find.byKey(const Key('seller-action-queue-shipping-option')),
        findsNothing,
      );
      expect(
        find.byKey(const Key('seller-action-queue-subscription-expiring')),
        findsNothing,
      );
      expect(
        find.byKey(const Key('seller-action-queue-subscription-expired')),
        findsNothing,
      );
    });

    test(
      'subscription provider surfaces AsyncError instead of a fabricated empty() when the fetch fails',
      () async {
        // Failure path (regression lock): a repository error must surface as
        // AsyncError — NOT a fabricated SellerSubscription.empty() that would
        // read as "expiring now" in OperationalActionQueueSection.
        final container = ProviderContainer(
          overrides: [
            sellerRepositoryProvider.overrideWith(
              (ref) => _FailingSubscriptionSellerRepository(),
            ),
          ],
        );
        addTearDown(container.dispose);

        final sub = container.listen(
          sellerSubscriptionFutureProvider(_sellerId),
          (_, _) {},
        );
        await container.pump();

        final state = sub.read();
        expect(
          state.hasError,
          isTrue,
          reason: 'fetch failure must surface as AsyncError',
        );
        expect(
          state.asData,
          isNull,
          reason: 'no fabricated subscription data on failure',
        );
      },
    );
  });
}
