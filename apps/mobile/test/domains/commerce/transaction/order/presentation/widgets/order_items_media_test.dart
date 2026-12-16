/// ORDER ITEMS MEDIA — entity → widget proof.
///
/// The Order Details "Item Pesanan" tile and the My Orders / Incoming Orders
/// card both render the order-level frozen snapshot `order.mediaThumbnailUrl`
/// through the canonical [AppImage]. This test proves the URL reaches the
/// widget (not a placeholder) when present, and that the placeholder is the
/// fallback when the snapshot is absent.
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/widgets/order_widgets.dart';
import 'package:hishumi/shared/widgets/app_image.dart';

Order _order({String? mediaThumbnailUrl}) {
  return Order(
    id: 'order-media',
    buyerId: 'buyer-1',
    sellerId: 'seller-1',
    items: const [
      OrderItem(
        id: 'item-1',
        productId: 'product-1',
        name: 'Koi Kohaku',
        price: 100000,
        quantity: 1,
      ),
    ],
    mediaThumbnailUrl: mediaThumbnailUrl,
    status: OrderStatus.paid,
    paymentStatus: PaymentStatus.paid,
    paymentMethodCode: 'bank_transfer',
    shippingInfo: const ShippingInfo(
      recipientName: 'Buyer',
      phone: '08123',
      address: 'Address',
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
    createdAt: DateTime.utc(2026, 6, 1),
    source: OrderSource.forSale,
  );
}

Future<void> _pump(WidgetTester tester, Order order) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(body: OrderItemsCard(order: order)),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  testWidgets(
    'order item tile renders order.mediaThumbnailUrl through AppImage',
    (tester) async {
      const url = 'https://cdn.example/koi-medium.jpg';
      await _pump(tester, _order(mediaThumbnailUrl: url));

      final image = tester.widget<AppImage>(find.byType(AppImage));
      expect(
        image.imageUrl,
        url,
        reason: 'the order media snapshot must flow to the item tile widget',
      );
      // Canonical 4:5 media frame.
      expect(image.height! / image.width!, closeTo(5 / 4, 0.001));
      // The order name is still rendered (media did not replace content).
      expect(find.text('Koi Kohaku'), findsOneWidget);
    },
  );

  testWidgets('order item tile falls back to the placeholder without media', (
    tester,
  ) async {
    await _pump(tester, _order());

    final image = tester.widget<AppImage>(find.byType(AppImage));
    expect(image.imageUrl, isNull);
    // AppImage renders its static placeholder icon when no URL is available.
    expect(find.byIcon(Icons.image_outlined), findsOneWidget);
  });
}
