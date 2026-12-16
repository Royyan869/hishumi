// STAGE 5A — Order item identity + transaction quantity presentation.
//
// The OrderItem snapshot is the historical authority for variety/size/model;
// Order owns quantity and price. Unique and Auction are individual items and
// never render x1. Inventory renders the actual transaction quantity, even 1.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart'
    show ForSaleInventoryModel;
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/widgets/order_widgets.dart';

OrderItem _item({
  String? variety = 'Kohaku',
  double? sizeCm = 42,
  ForSaleInventoryModel? inventoryModel,
  int quantity = 1,
  double price = 125000,
}) => OrderItem(
  id: 'item-1',
  productId: 'product-1',
  name: 'Kohaku Premium',
  price: price,
  quantity: quantity,
  variety: variety,
  sizeCm: sizeCm,
  inventoryModel: inventoryModel,
);

Order _order(OrderItem item, {OrderSource source = OrderSource.forSale}) =>
    Order(
      id: 'order-1',
      buyerId: 'buyer-1',
      sellerId: 'seller-1',
      items: [item],
      status: OrderStatus.paid,
      paymentStatus: PaymentStatus.paid,
      shippingInfo: const ShippingInfo(
        recipientName: 'Buyer',
        phone: '08123',
        address: 'Address',
        method: ShippingMethod.bus,
        shippingCost: 10000,
      ),
      // Deliberately different from the item snapshot price: the tile must use
      // the OrderItem transaction price, never a recomputation.
      pricing: const OrderPricing(
        subtotal: 999999,
        shippingCost: 10000,
        commissionAmount: 0,
        buyerFundedBaseAmount: 1009999,
        totalPayableAmount: 1009999,
      ),
      createdAt: DateTime.utc(2026, 1, 1),
      source: source,
    );

Future<void> _pump(WidgetTester tester, Order order) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(body: OrderItemsCard(order: order)),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  group('Order item transaction presentation', () {
    testWidgets('unique ForSale shows identity and price, never x1', (
      tester,
    ) async {
      await _pump(
        tester,
        _order(
          _item(inventoryModel: ForSaleInventoryModel.unique, quantity: 1),
        ),
      );

      expect(find.text('Kohaku Premium'), findsOneWidget);
      expect(find.text('Kohaku'), findsOneWidget);
      expect(find.text('42 cm'), findsOneWidget);
      expect(find.textContaining('Rp'), findsWidgets);
      expect(find.text('x1'), findsNothing);
      expect(find.text('Jumlah'), findsNothing);
    });

    testWidgets('Auction is always individual and never shows x1', (
      tester,
    ) async {
      await _pump(
        tester,
        _order(
          _item(inventoryModel: ForSaleInventoryModel.unique, quantity: 1),
          source: OrderSource.auction,
        ),
      );

      expect(find.text('Kohaku'), findsOneWidget);
      expect(find.text('x1'), findsNothing);
    });

    testWidgets(
      'inventory quantity 1 renders the actual transaction quantity',
      (tester) async {
        await _pump(
          tester,
          _order(
            _item(inventoryModel: ForSaleInventoryModel.inventory, quantity: 1),
          ),
        );

        expect(find.text('x1'), findsOneWidget);
      },
    );

    testWidgets('inventory quantity greater than one renders the real number', (
      tester,
    ) async {
      await _pump(
        tester,
        _order(
          _item(inventoryModel: ForSaleInventoryModel.inventory, quantity: 3),
        ),
      );

      expect(find.text('x3'), findsOneWidget);
      expect(find.text('x1'), findsNothing);
    });

    testWidgets(
      'empty variety never becomes Koi/Unknown and size-only is hidden',
      (tester) async {
        await _pump(tester, _order(_item(variety: '', sizeCm: 30)));

        expect(find.text('Koi'), findsNothing);
        expect(find.text('Unknown'), findsNothing);
        expect(find.text('30 cm'), findsNothing);
      },
    );

    testWidgets('null size never fabricates 0 cm', (tester) async {
      await _pump(tester, _order(_item(variety: 'Kohaku', sizeCm: null)));

      expect(find.text('Kohaku'), findsOneWidget);
      expect(find.textContaining('cm'), findsNothing);
      expect(find.text('0 cm'), findsNothing);
    });

    testWidgets('price remains the OrderItem transaction snapshot', (
      tester,
    ) async {
      await _pump(tester, _order(_item(price: 125000)));

      expect(
        find.text('Rp 125.000'),
        findsOneWidget,
        reason: 'tile price must be the OrderItem transaction snapshot',
      );
    });
  });
}
