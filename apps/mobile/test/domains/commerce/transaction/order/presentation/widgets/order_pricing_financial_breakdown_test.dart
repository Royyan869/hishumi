// FINANCIAL BREAKDOWN PROOF — Buyer vs Seller perspectives.
//
// Business truth:
//   * Payment Fee (F) belongs to the buyer and NEVER appears in seller earnings.
//   * Seller Service Fee (C) belongs to the seller and NEVER appears in the
//     buyer payment breakdown.
//   * Seller net = PD + S − C (the canonical ledger release split).
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/widgets/order_widgets.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';

const ShippingInfo _shippingInfo = ShippingInfo(
  recipientName: 'Pembeli Nusantara',
  phone: '081234567890',
  address: 'Jl. Kolam Koi No. 48, Kota Malang',
  method: ShippingMethod.bus,
  shippingCost: 25000,
);

/// Buyer example from the task:
///   P 500.000 − D 20.000 + S 25.000 + F 5.000 = 510.000
Order _buyerOrder({
  OrderSource source = OrderSource.forSale,
  bool paymentBound = true,
}) {
  return Order(
    id: 'order-buyer-financial',
    buyerId: 'buyer-1',
    sellerId: 'seller-1',
    items: const [],
    status: OrderStatus.pending,
    paymentMethodCode: paymentBound ? 'bank_transfer' : null,
    paymentStatus: PaymentStatus.paid,
    shippingInfo: _shippingInfo,
    pricing: const OrderPricing(
      subtotal: 500000,
      discountAmount: 20000,
      discountedProductAmount: 480000,
      shippingCost: 25000,
      commissionAmount: 25000,
      sellerNetAmount: 480000,
      serviceFeeAmount: 5000,
      totalPayableAmount: 510000,
      buyerFundedBaseAmount: 505000,
    ),
    createdAt: DateTime(2026, 11, 10, 10),
    paidAt: DateTime(2026, 11, 10, 10, 30),
    source: source,
  );
}

/// Seller example from the task:
///   P 500.000 − D 20.000 − C 25.000 = 455.000 (no shipping on this order)
Order _sellerOrder({
  OrderStatus status = OrderStatus.completed,
  OrderSource source = OrderSource.forSale,
}) {
  return Order(
    id: 'order-seller-financial',
    buyerId: 'buyer-1',
    sellerId: 'seller-1',
    items: const [],
    status: status,
    paymentMethodCode: 'bank_transfer',
    paymentStatus: PaymentStatus.paid,
    shippingInfo: const ShippingInfo(
      recipientName: 'Pembeli Nusantara',
      phone: '081234567890',
      address: 'Jl. Kolam Koi No. 48, Kota Malang',
      method: ShippingMethod.bus,
      shippingCost: 0,
    ),
    pricing: const OrderPricing(
      subtotal: 500000,
      discountAmount: 20000,
      discountedProductAmount: 480000,
      shippingCost: 0,
      commissionAmount: 25000,
      sellerNetAmount: 455000,
      serviceFeeAmount: 5000,
      totalPayableAmount: 485000,
      buyerFundedBaseAmount: 480000,
    ),
    createdAt: DateTime(2026, 11, 10, 10),
    paidAt: DateTime(2026, 11, 10, 10, 30),
    completedAt: status == OrderStatus.completed
        ? DateTime(2026, 11, 12, 10)
        : null,
    source: source,
  );
}

Widget _harness(Widget subject) {
  return MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(
      body: SingleChildScrollView(
        padding: const EdgeInsets.all(16),
        child: subject,
      ),
    ),
  );
}

Future<void> _pump(WidgetTester tester, Widget subject) async {
  await tester.binding.setSurfaceSize(const Size(360, 1200));
  addTearDown(() => tester.binding.setSurfaceSize(null));
  await tester.pumpWidget(_harness(subject));
  await tester.pump();
}

void main() {
  setUpAll(() async {
    await initializeDateFormatting('id');
  });

  group('Buyer payment breakdown', () {
    testWidgets('shows product, discount, shipping, payment fee and total',
        (tester) async {
      await _pump(tester, OrderBuyerPricingCard(order: _buyerOrder()));

      expect(find.text('Rincian Pembayaran'), findsOneWidget);
      expect(find.text('Harga Produk'), findsOneWidget);
      expect(find.text('Diskon'), findsOneWidget);
      expect(
        find.text('-${AppFormatters.formatCurrency(20000)}'),
        findsOneWidget,
      );
      expect(find.text('Ongkir + Packing'), findsOneWidget);
      expect(find.text('Biaya Layanan Pembayaran'), findsOneWidget);
      expect(find.text(AppFormatters.formatCurrency(5000)), findsOneWidget);
      expect(find.text('Total Pembayaran'), findsOneWidget);
      expect(
        find.text(AppFormatters.formatCurrency(510000)),
        findsOneWidget,
      );
    });

    testWidgets('never renders seller-side deductions or net earnings',
        (tester) async {
      await _pump(tester, OrderBuyerPricingCard(order: _buyerOrder()));

      expect(find.text('Biaya Layanan Penjual'), findsNothing);
      expect(find.text('Pendapatan Bersih'), findsNothing);
      expect(find.text('Perkiraan Pendapatan Bersih'), findsNothing);
      expect(
        find.text('-${AppFormatters.formatCurrency(25000)}'),
        findsNothing,
      );
    });

    testWidgets('auction buyer sees the winning-bid label', (tester) async {
      await _pump(
        tester,
        OrderBuyerPricingCard(order: _buyerOrder(source: OrderSource.auction)),
      );

      expect(find.text('Harga Kemenangan'), findsOneWidget);
      expect(find.text('Harga Produk'), findsNothing);
    });

    testWidgets('unbound payment method defers fee and total to the server',
        (tester) async {
      await _pump(
        tester,
        OrderBuyerPricingCard(
          order: _buyerOrder(
            source: OrderSource.auction,
            paymentBound: false,
          ),
        ),
      );

      // Fee + total are not final before the winner selects a method.
      expect(find.text('Akan dihitung server'), findsNWidgets(2));
      expect(
        find.text(AppFormatters.formatCurrency(510000)),
        findsNothing,
      );
    });
  });

  group('Seller earnings breakdown', () {
    testWidgets('completed order shows canonical net earnings', (tester) async {
      await _pump(tester, OrderSellerPricingCard(order: _sellerOrder()));

      expect(find.text('Rincian Pendapatan'), findsOneWidget);
      expect(find.text('Harga Produk'), findsOneWidget);
      expect(find.text('Diskon Penjual'), findsOneWidget);
      expect(
        find.text('-${AppFormatters.formatCurrency(20000)}'),
        findsOneWidget,
      );
      expect(find.text('Biaya Layanan Penjual'), findsOneWidget);
      expect(
        find.text('-${AppFormatters.formatCurrency(25000)}'),
        findsOneWidget,
      );
      expect(find.text('Pendapatan Bersih'), findsOneWidget);
      expect(
        find.text(AppFormatters.formatCurrency(455000)),
        findsOneWidget,
      );
    });

    testWidgets('never renders the buyer payment fee', (tester) async {
      await _pump(tester, OrderSellerPricingCard(order: _sellerOrder()));

      expect(find.text('Biaya Layanan Pembayaran'), findsNothing);
      expect(find.text('Total Pembayaran'), findsNothing);
      expect(find.text(AppFormatters.formatCurrency(5000)), findsNothing);
    });

    testWidgets('pending order labels net as an estimate', (tester) async {
      await _pump(
        tester,
        OrderSellerPricingCard(order: _sellerOrder(status: OrderStatus.paid)),
      );

      expect(find.text('Perkiraan Pendapatan Bersih'), findsOneWidget);
      expect(find.text('Pendapatan Bersih'), findsNothing);
      expect(
        find.text('Dana akan tersedia setelah pesanan selesai.'),
        findsOneWidget,
      );
      expect(
        find.text(AppFormatters.formatCurrency(455000)),
        findsOneWidget,
      );
    });

    testWidgets('cancelled order does not present any net earnings',
        (tester) async {
      await _pump(
        tester,
        OrderSellerPricingCard(
          order: _sellerOrder(status: OrderStatus.cancelled),
        ),
      );

      expect(find.text('Pendapatan Bersih'), findsNothing);
      expect(find.text('Perkiraan Pendapatan Bersih'), findsNothing);
      expect(find.text(AppFormatters.formatCurrency(455000)), findsNothing);
      expect(
        find.text('Pesanan tidak selesai — tidak ada pendapatan.'),
        findsOneWidget,
      );
    });

    testWidgets('auction seller sees the winning-bid label', (tester) async {
      await _pump(
        tester,
        OrderSellerPricingCard(
          order: _sellerOrder(source: OrderSource.auction),
        ),
      );

      expect(find.text('Harga Kemenangan'), findsOneWidget);
      expect(find.text('Harga Produk'), findsNothing);
    });
  });
}
