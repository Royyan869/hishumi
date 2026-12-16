// Order Details visual cleanup — overflow audit.
//
// Renders the real Order Details section widgets inside the same horizontal
// contract as the screen (16dp page padding + the card's own 16dp padding)
// across narrow widths and large text scales. A RenderFlex overflow, or a card
// wider than the surface, fails the test.
import 'package:flutter/material.dart' hide Action;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart'
    show ForSaleInventoryModel;
import 'package:hishumi/domains/commerce/transaction/order/order.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/screens/order_detail/order_confirmation_section.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';
import 'package:hishumi/generated/app_localizations.dart';

const List<double> _widths = <double>[320, 360, 412];
const List<double> _scales = <double>[1.0, 1.3, 2.0];

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => const AuthState.unauthenticated();
}

class _AuthenticatedBuyer extends AuthController {
  @override
  AuthState build() {
    final DateTime now = DateTime.utc(2026, 10, 19);
    return AuthState.authenticated(
      AuthUser(
        id: 'buyer-1',
        createdAt: now,
        updatedAt: now,
        email: 'buyer@example.com',
        username: 'buyer',
        isEmailVerified: true,
        roles: const [],
        provider: AuthProvider.email,
      ),
      emailVerified: true,
    );
  }
}

Order _order({
  OrderStatus status = OrderStatus.pending,
  bool withLongIdentity = true,
  PaymentStatus paymentStatus = PaymentStatus.pending,
  DateTime? paidAt,
  DateTime? shippedAt,
  DateTime? autoReleaseAt,
  DateTime? readyToShipBy,
  bool? isOverdue,
  String? overdueTier,
  int? overdueDays,
  DecisionContract? decision,
}) {
  return Order(
    id: 'order-0001',
    orderNumber: 'ORD-20261019-ABCD1234',
    buyerId: 'buyer-1',
    sellerId: 'seller-1',
    items: [
      OrderItem(
        id: 'item-1',
        productId: 'product-1',
        name:
            'Ikan Koi Kohaku Nusantara Super Jumbo Dengan Nama Sangat Panjang',
        price: 50000000,
        quantity: 3,
        variety: 'Kohaku',
        sizeCm: 65,
        inventoryModel: ForSaleInventoryModel.inventory,
      ),
    ],
    status: status,
    paymentMethodCode: 'bank_transfer',
    paymentStatus: paymentStatus,
    shippingInfo: const ShippingInfo(
      recipientName: 'Pembeli Nusantara Dengan Nama Sangat Panjang Sekali',
      phone: '081234567890',
      address:
          'Jl. Kolam Koi No. 48, Gang Melati, Kecamatan Blimbing, Kota Malang',
      districtName: 'Kecamatan Blimbing',
      cityName: 'Kota Malang',
      postalCode: '65126',
      method: ShippingMethod.bus,
      courierName: 'JNE Trucking Dengan Nama Layanan Yang Panjang',
      trackingNumber: 'TRACKING-1234567890-ABCDEF',
      referenceType: 'tracking',
      shippingNote:
          'Barang berangkat malam ini, dititip ke sopir travel. Mohon standby.',
      shippingCost: 25000,
    ),
    pricing: const OrderPricing(
      subtotal: 125000000,
      shippingCost: 25000,
      commissionAmount: 0,
      serviceFeeAmount: 5000,
      totalPayableAmount: 125030000,
      buyerFundedBaseAmount: 125025000,
    ),
    createdAt: DateTime(2026, 10, 19, 10),
    paidAt: paidAt,
    shippedAt: shippedAt,
    autoReleaseAt: autoReleaseAt,
    readyToShipBy: readyToShipBy,
    isOverdue: isOverdue,
    overdueTier: overdueTier,
    overdueDays: overdueDays,
    decision: decision,
    notes: 'Tolong dikemas dengan hati-hati dan diberi oksigen.',
    source: OrderSource.forSale,
    sellerUsername: withLongIdentity
        ? 'penjual_koi_nusantara_dengan_nama_panjang'
        : null,
    sellerFarmName: withLongIdentity
        ? 'Koi Farm Nusantara Dengan Nama Toko Yang Panjang'
        : null,
  );
}

Widget _harness({
  required Size surface,
  required double scale,
  required Widget subject,
}) {
  return ProviderScope(
    overrides: [authControllerProvider.overrideWith(_FakeAuthController.new)],
    child: MaterialApp(
      theme: AppTheme.lightTheme,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: MediaQuery(
        data: MediaQueryData(
          size: surface,
          textScaler: TextScaler.linear(scale),
        ),
        child: Scaffold(
          body: SingleChildScrollView(
            padding: const EdgeInsets.all(16),
            child: subject,
          ),
        ),
      ),
    ),
  );
}

Future<void> _pump(
  WidgetTester tester, {
  required double width,
  required double scale,
  required Widget subject,
}) async {
  final Size surface = Size(width, 1400);
  await tester.binding.setSurfaceSize(surface);
  addTearDown(() => tester.binding.setSurfaceSize(null));
  await tester.pumpWidget(
    _harness(surface: surface, scale: scale, subject: subject),
  );
  await tester.pump();
}

void _expectNoHorizontalOverflow(
  WidgetTester tester, {
  required String subject,
  required double width,
  required double scale,
}) {
  final Object? exception = tester.takeException();
  expect(
    exception,
    isNull,
    reason:
        'layout overflow: $subject at ${width}dp @scale $scale '
        '($exception)',
  );
  final Finder finder = find.byType(OrderSectionCard);
  if (finder.evaluate().isNotEmpty) {
    for (final Element element in finder.evaluate()) {
      final Rect rect = tester.getRect(
        find.byElementPredicate((e) => identical(e, element)),
      );
      expect(
        rect.right,
        lessThanOrEqualTo(width - 16 + 0.5),
        reason:
            '$subject card wider than the padded surface at '
            '${width}dp @scale $scale',
      );
    }
  }
}

DecisionContract _pendingDecision() => const DecisionContract(
  state: 'pending',
  primaryAction: Action(
    type: 'pay',
    labelKey: 'action.payment_continue',
    enabled: true,
    endpoint: '/api/v1/payments',
    method: 'POST',
    requiresIdempotency: true,
    financial: false,
  ),
  secondaryActions: [
    Action(
      type: 'cancel',
      labelKey: 'action.cancel_order',
      enabled: true,
      endpoint: '/api/v1/orders/order-0001/cancel',
      method: 'POST',
      requiresIdempotency: false,
      financial: false,
    ),
  ],
);

Future<void> _pumpOrderDetailScreen(WidgetTester tester, Order order) async {
  await tester.binding.setSurfaceSize(const Size(320, 3200));
  addTearDown(() => tester.binding.setSurfaceSize(null));

  await tester.pumpWidget(
    ProviderScope(
      key: ValueKey(
        'order-screen-${order.status}-${order.isOverdue}-${order.overdueTier}',
      ),
      overrides: [
        authControllerProvider.overrideWith(_AuthenticatedBuyer.new),
        watchOrderProvider(order.id).overrideWith((ref) => Stream.value(order)),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        theme: AppTheme.lightTheme,
        builder: (context, child) => MediaQuery(
          data: MediaQuery.of(
            context,
          ).copyWith(textScaler: const TextScaler.linear(2.0)),
          child: child!,
        ),
        home: OrderDetailScreen(orderId: order.id),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

void main() {
  setUpAll(() async {
    // AppFormatters.formatDateTime uses DateFormat(..., 'id_ID').
    await initializeDateFormatting('id');
  });

  group('OrderInfoCard — no horizontal overflow', () {
    for (final double width in _widths) {
      for (final double scale in _scales) {
        testWidgets('${width}dp @scale $scale', (tester) async {
          await _pump(
            tester,
            width: width,
            scale: scale,
            subject: OrderInfoCard(order: _order()),
          );
          _expectNoHorizontalOverflow(
            tester,
            subject: 'OrderInfoCard',
            width: width,
            scale: scale,
          );
          expect(find.text('Informasi Pesanan'), findsOneWidget);
          expect(find.text('ORD-20261019-ABCD1234'), findsOneWidget);
        });
      }
    }
  });

  group('OrderItemsCard — no horizontal overflow', () {
    for (final double width in _widths) {
      for (final double scale in _scales) {
        testWidgets('${width}dp @scale $scale', (tester) async {
          await _pump(
            tester,
            width: width,
            scale: scale,
            subject: OrderItemsCard(order: _order()),
          );
          _expectNoHorizontalOverflow(
            tester,
            subject: 'OrderItemsCard',
            width: width,
            scale: scale,
          );
          expect(find.text('Item Pesanan (1)'), findsOneWidget);
          expect(find.text('Total'), findsOneWidget);

          // The item subtotal is money: it must stay complete and unclipped.
          final String money = AppFormatters.formatCurrency(125000000);
          expect(find.text(money), findsOneWidget);
          final Text amount = tester.widget<Text>(find.text(money));
          expect(amount.overflow, isNot(TextOverflow.ellipsis));
          expect(amount.maxLines, isNull);
        });
      }
    }
  });

  group('OrderUserInfoCard — no horizontal overflow', () {
    for (final double width in _widths) {
      for (final double scale in _scales) {
        testWidgets('${width}dp @scale $scale', (tester) async {
          await _pump(
            tester,
            width: width,
            scale: scale,
            subject: OrderUserInfoCard(
              order: _order(),
              currentUserId: 'buyer-1',
            ),
          );
          _expectNoHorizontalOverflow(
            tester,
            subject: 'OrderUserInfoCard',
            width: width,
            scale: scale,
          );
          expect(find.text('Info Penjual'), findsOneWidget);
        });
      }
    }
  });

  group('OrderShippingInfoCard — no horizontal overflow', () {
    for (final double width in _widths) {
      for (final double scale in _scales) {
        testWidgets('${width}dp @scale $scale', (tester) async {
          await _pump(
            tester,
            width: width,
            scale: scale,
            subject: OrderShippingInfoCard(order: _order()),
          );
          _expectNoHorizontalOverflow(
            tester,
            subject: 'OrderShippingInfoCard',
            width: width,
            scale: scale,
          );
          expect(find.text('Info Pengiriman'), findsOneWidget);
          // Shipping info keeps recipient/address/tracking truth only. The
          // help CTA lives in the single bottom help section.
          expect(find.text('Nomor Resi'), findsOneWidget);
          expect(find.text('Masalah dengan pengiriman?'), findsNothing);
        });
      }
    }
  });

  group('OrderStatusTimeline — no horizontal overflow', () {
    for (final double width in _widths) {
      for (final double scale in _scales) {
        testWidgets('${width}dp @scale $scale', (tester) async {
          await _pump(
            tester,
            width: width,
            scale: scale,
            subject: OrderStatusTimeline(order: _order()),
          );
          _expectNoHorizontalOverflow(
            tester,
            subject: 'OrderStatusTimeline',
            width: width,
            scale: scale,
          );
          expect(find.text('Status Pesanan'), findsOneWidget);
        });
      }
    }
  });

  group('OrderNeedHelpSection — no horizontal overflow', () {
    for (final double width in _widths) {
      for (final double scale in _scales) {
        testWidgets('${width}dp @scale $scale', (tester) async {
          await _pump(
            tester,
            width: width,
            scale: scale,
            subject: OrderNeedHelpSection(
              chatLabel: 'Chat Penjual',
              onChat: () {},
              onContactSupport: () {},
            ),
          );
          _expectNoHorizontalOverflow(
            tester,
            subject: 'OrderNeedHelpSection',
            width: width,
            scale: scale,
          );
          expect(find.text('Butuh Bantuan?'), findsOneWidget);
          expect(find.text('Chat Penjual'), findsOneWidget);
          expect(find.text('Hubungi Support'), findsOneWidget);
        });
      }
    }
  });

  group('OrderDetailScreen — full page at 320dp @scale 2.0', () {
    testWidgets('pending order: every section and both actions fit', (
      tester,
    ) async {
      await _pumpOrderDetailScreen(
        tester,
        _order(decision: _pendingDecision()),
      );

      expect(
        tester.takeException(),
        isNull,
        reason: 'full Order Details page must not overflow horizontally',
      );
      expect(find.text('Status Pesanan'), findsOneWidget);
      expect(find.text('Item Pesanan (1)'), findsOneWidget);
      // The lower cards are lazily built by the ListView at this scale; the
      // card-level matrix above already covers them. The persistent bottom
      // bar is always built and exposes both backend actions.
      expect(find.text('Lanjutkan Pembayaran'), findsOneWidget);
    });

    testWidgets('paid order: preparation badge and target date fit', (
      tester,
    ) async {
      await _pumpOrderDetailScreen(
        tester,
        _order(
          status: OrderStatus.paid,
          paymentStatus: PaymentStatus.paid,
          paidAt: DateTime(2026, 10, 19, 11),
          readyToShipBy: DateTime(2026, 10, 22),
          isOverdue: false,
          decision: const DecisionContract(state: 'paid'),
        ),
      );

      expect(
        tester.takeException(),
        isNull,
        reason: 'preparation section must not overflow horizontally',
      );
      expect(find.textContaining('Estimasi siap kirim:'), findsOneWidget);
      expect(find.textContaining('Target siap kirim:'), findsOneWidget);
    });

    testWidgets('paid overdue order: overdue badge and target date fit', (
      tester,
    ) async {
      await _pumpOrderDetailScreen(
        tester,
        _order(
          status: OrderStatus.paid,
          paymentStatus: PaymentStatus.paid,
          paidAt: DateTime(2026, 10, 19, 11),
          readyToShipBy: DateTime(2026, 10, 22),
          isOverdue: true,
          overdueTier: 'critical_overdue',
          overdueDays: 3,
          decision: const DecisionContract(state: 'paid'),
        ),
      );

      expect(
        tester.takeException(),
        isNull,
        reason: 'overdue preparation section must not overflow horizontally',
      );
      expect(find.text('Pesanan Terlambat'), findsOneWidget);
      // Both the overdue info card and the preparation section carry the
      // backend deadline; the point of this test is that neither overflows.
      expect(find.textContaining('Target siap kirim:'), findsWidgets);
    });
  });

  group('OrderConfirmationSection — shipped order at 320dp @scale 2.0', () {
    testWidgets('header, reference, note and auto-release date fit', (
      tester,
    ) async {
      final Order order = _order(
        status: OrderStatus.shipped,
        paymentStatus: PaymentStatus.paid,
        paidAt: DateTime(2026, 10, 19, 11),
        shippedAt: DateTime(2026, 10, 20, 9),
        autoReleaseAt: DateTime.now().add(const Duration(days: 3)),
        decision: const DecisionContract(state: 'shipped'),
      );

      await _pump(
        tester,
        width: 320,
        scale: 2.0,
        subject: OrderConfirmationSection(
          order: order,
          isBuyer: true,
          currentUserId: 'buyer-1',
        ),
      );

      expect(
        tester.takeException(),
        isNull,
        reason: 'shipping confirmation must not overflow horizontally',
      );
      expect(find.text('Pesanan Dikirim'), findsOneWidget);
      expect(find.textContaining('Berakhir:'), findsOneWidget);
      expect(find.textContaining('TRACKING-1234567890-ABCDEF'), findsOneWidget);
    });
  });
}
