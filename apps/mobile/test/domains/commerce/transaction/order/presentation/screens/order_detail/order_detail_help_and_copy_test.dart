// Order Details cleanup proof:
// - shipping info carries recipient/address/tracking only (no help CTA),
// - the single bottom help section renders for buyer AND seller with the
//   counterparty-chat label and Contact Support,
// - the tracking copy icon copies the REAL order tracking number and reports
//   success/failure through the canonical snackbar.
import 'package:flutter/material.dart' hide Action;
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/src/auth/app_role.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/commerce/transaction/order/order.dart'
    hide Action;
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

const String _orderId = 'order-0001';
const String _buyerId = 'buyer-1';
const String _sellerId = 'seller-1';
const String _trackingNumber = 'RESI-ABC-123456';

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._userId);

  final String _userId;

  @override
  AuthState build() {
    final now = DateTime.parse('2026-07-01T00:00:00.000Z');
    final user = AuthUser(
      id: _userId,
      createdAt: now,
      updatedAt: now,
      email: 'user@example.com',
      username: 'user1',
      isEmailVerified: true,
      accountStatus: AccountStatus.active,
      hasSellerProfile: false,
      sellerSubscriptionStatus: 'none',
      hasMarketAuthority: false,
      roles: const [UserRole.user],
      provider: AuthProvider.email,
      lifecycle: ContentLifecycle.active,
    );
    return AuthState.authenticated(user, emailVerified: true);
  }
}

const _shippingInfo = ShippingInfo(
  recipientName: 'Buyer',
  phone: '08123456789',
  address: 'Some address',
  method: ShippingMethod.bus,
  courierName: 'JNE',
  trackingNumber: _trackingNumber,
  referenceType: 'tracking',
  shippingCost: 10000,
);

const _pricing = OrderPricing(
  subtotal: 100000,
  shippingCost: 10000,
  commissionAmount: 0,
  buyerFundedBaseAmount: 110000,
  totalPayableAmount: 110000,
);

Order _order({ShippingInfo shippingInfo = _shippingInfo}) {
  return Order(
    id: _orderId,
    buyerId: _buyerId,
    sellerId: _sellerId,
    items: const [],
    status: OrderStatus.pending,
    paymentMethodCode: 'bank_transfer',
    paymentStatus: PaymentStatus.pending,
    shippingInfo: shippingInfo,
    pricing: _pricing,
    createdAt: DateTime.utc(2026, 7, 1),
    source: OrderSource.forSale,
  );
}

Widget _app({required Widget home}) {
  return MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    theme: AppTheme.lightTheme,
    home: home,
  );
}

Future<void> _pumpOrderDetail(
  WidgetTester tester, {
  required String authUserId,
}) async {
  // Tall viewport so the ListView builds the bottom help section.
  tester.view.physicalSize = const Size(1080, 8000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(
          () => _FakeAuthController(authUserId),
        ),
        watchOrderProvider(
          _orderId,
        ).overrideWith((ref) => Stream.value(_order())),
      ],
      child: _app(home: const OrderDetailScreen(orderId: _orderId)),
    ),
  );
  await tester.pump();
  await tester.pump();
}

Future<void> _pumpOrderDetailWithRouter(
  WidgetTester tester, {
  required String authUserId,
}) async {
  tester.view.physicalSize = const Size(1080, 8000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  final router = GoRouter(
    initialLocation: '/order',
    routes: [
      GoRoute(
        path: '/order',
        builder: (context, state) => const OrderDetailScreen(orderId: _orderId),
      ),
      GoRoute(
        path: '/chat/direct/:userId',
        builder: (context, state) =>
            Scaffold(body: Text('CHAT:${state.pathParameters['userId']}')),
      ),
    ],
  );

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(
          () => _FakeAuthController(authUserId),
        ),
        watchOrderProvider(
          _orderId,
        ).overrideWith((ref) => Stream.value(_order())),
      ],
      child: MaterialApp.router(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        theme: AppTheme.lightTheme,
        routerConfig: router,
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

void _mockClipboard(void Function(String? text) onCopy) {
  final messenger =
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
  messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
    if (call.method == 'Clipboard.setData') {
      onCopy((call.arguments as Map)['text'] as String?);
    }
    return null;
  });
  addTearDown(
    () => messenger.setMockMethodCallHandler(SystemChannels.platform, null),
  );
}

void main() {
  group('single help section', () {
    testWidgets('buyer sees Chat Seller + Contact Support at the bottom', (
      tester,
    ) async {
      await _pumpOrderDetail(tester, authUserId: _buyerId);

      expect(find.text('Butuh Bantuan?'), findsOneWidget);
      expect(
        find.text(
          'Pilih cara Anda ingin mendapatkan bantuan untuk pesanan ini.',
        ),
        findsOneWidget,
      );
      expect(find.text('Chat Penjual'), findsOneWidget);
      expect(find.text('Hubungi Support'), findsOneWidget);
      // The old shipping-info CTA is gone.
      expect(find.text('Masalah dengan pengiriman?'), findsNothing);
    });

    testWidgets('seller sees Chat Buyer + Contact Support at the bottom', (
      tester,
    ) async {
      await _pumpOrderDetail(tester, authUserId: _sellerId);

      expect(find.text('Butuh Bantuan?'), findsOneWidget);
      expect(find.text('Chat Pembeli'), findsOneWidget);
      expect(find.text('Hubungi Support'), findsOneWidget);
      expect(find.text('Chat Penjual'), findsNothing);
      expect(find.text('Masalah dengan pengiriman?'), findsNothing);
    });

    testWidgets('buyer chat opens the seller side of this order', (
      tester,
    ) async {
      await _pumpOrderDetailWithRouter(tester, authUserId: _buyerId);

      await tester.tap(find.text('Chat Penjual'));
      await tester.pump();
      await tester.pump();

      expect(find.text('CHAT:$_sellerId'), findsOneWidget);
    });

    testWidgets('seller chat opens the buyer side of this order', (
      tester,
    ) async {
      await _pumpOrderDetailWithRouter(tester, authUserId: _sellerId);

      await tester.tap(find.text('Chat Pembeli'));
      await tester.pump();
      await tester.pump();

      expect(find.text('CHAT:$_buyerId'), findsOneWidget);
    });
  });

  group('tracking number copy', () {
    testWidgets('copies the real order tracking number and reports success', (
      tester,
    ) async {
      String? copied;
      _mockClipboard((text) => copied = text);

      await tester.pumpWidget(
        _app(
          home: Scaffold(
            body: SingleChildScrollView(
              padding: const EdgeInsets.all(16),
              child: OrderShippingInfoCard(order: _order()),
            ),
          ),
        ),
      );

      // Shipping info keeps the delivery truth but owns no help CTA.
      expect(find.text('Info Pengiriman'), findsOneWidget);
      expect(find.text(_trackingNumber), findsOneWidget);
      expect(find.text('Butuh Bantuan?'), findsNothing);
      expect(find.text('Chat Penjual'), findsNothing);
      expect(find.text('Hubungi Support'), findsNothing);

      await tester.tap(find.byIcon(Icons.copy));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      expect(copied, _trackingNumber);
      expect(find.text('Nomor resi disalin'), findsOneWidget);
    });

    testWidgets('reports a failed copy instead of claiming success', (
      tester,
    ) async {
      final messenger =
          TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
      messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
        if (call.method == 'Clipboard.setData') {
          throw PlatformException(code: 'clipboard_unavailable');
        }
        return null;
      });
      addTearDown(
        () => messenger.setMockMethodCallHandler(SystemChannels.platform, null),
      );

      await tester.pumpWidget(
        _app(
          home: Scaffold(
            body: SingleChildScrollView(
              padding: const EdgeInsets.all(16),
              child: OrderShippingInfoCard(order: _order()),
            ),
          ),
        ),
      );

      await tester.tap(find.byIcon(Icons.copy));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.text('Gagal menyalin nomor resi'), findsOneWidget);
      expect(find.text('Nomor resi disalin'), findsNothing);
    });

    testWidgets('no copy control when the tracking number is empty', (
      tester,
    ) async {
      const ShippingInfo emptyReference = ShippingInfo(
        recipientName: 'Buyer',
        phone: '08123456789',
        address: 'Some address',
        method: ShippingMethod.bus,
        trackingNumber: '',
        referenceType: 'tracking',
        shippingCost: 10000,
      );

      await tester.pumpWidget(
        _app(
          home: Scaffold(
            body: SingleChildScrollView(
              padding: const EdgeInsets.all(16),
              child: OrderShippingInfoCard(
                order: _order(shippingInfo: emptyReference),
              ),
            ),
          ),
        ),
      );

      expect(find.byIcon(Icons.copy), findsNothing);
    });
  });
}
