import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/mappers/order_mapper.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/models/api/order_api_response_dtos.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/widgets/order_widgets.dart';

/// Canonical Order fixture: the card derives the buyer/seller identity from the
/// order itself, so identity assertions must travel through `Order`.
Order _order({
  String? sellerUsername,
  String? sellerFarmName,
  String? sellerAvatarUrl,
  String? buyerUsername,
  String? buyerAvatarUrl,
}) {
  return Order(
    id: 'order-1',
    buyerId: 'buyer-1',
    sellerId: 'seller-1',
    items: const [],
    status: OrderStatus.pending,
    paymentMethodCode: 'bank_transfer',
    paymentStatus: PaymentStatus.pending,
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
    createdAt: DateTime(2026, 6, 1),
    source: OrderSource.forSale,
    sellerUsername: sellerUsername,
    sellerFarmName: sellerFarmName,
    sellerAvatarUrl: sellerAvatarUrl,
    buyerUsername: buyerUsername,
    buyerAvatarUrl: buyerAvatarUrl,
  );
}

Widget _wrap({
  required String currentUserId,
  String? sellerUsername,
  String? sellerFarmName,
  String? sellerAvatarUrl,
  String? buyerUsername,
  String? buyerAvatarUrl,
}) {
  return ProviderScope(
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: OrderUserInfoCard(
          order: _order(
            sellerUsername: sellerUsername,
            sellerFarmName: sellerFarmName,
            sellerAvatarUrl: sellerAvatarUrl,
            buyerUsername: buyerUsername,
            buyerAvatarUrl: buyerAvatarUrl,
          ),
          currentUserId: currentUserId,
        ),
      ),
    ),
  );
}

void main() {
  testWidgets('Order Detail Seller Section renders @username then store_name', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        currentUserId: 'buyer-1',
        sellerUsername: 'yayan',
        sellerFarmName: 'Farm Koi Nusantara',
        sellerAvatarUrl: 'https://example.com/avatar.png',
      ),
    );

    expect(find.text('Penjual'), findsOneWidget);
    expect(find.text('@yayan'), findsOneWidget);
    expect(find.text('Farm Koi Nusantara'), findsOneWidget);
    expect(find.byType(Image), findsOneWidget);
    expect(find.text('Chat'), findsNothing);
  });

  testWidgets('Store missing fallback renders @username only', (tester) async {
    await tester.pumpWidget(
      _wrap(
        currentUserId: 'buyer-1',
        sellerUsername: 'yayan',
        sellerFarmName: null,
        sellerAvatarUrl: null,
      ),
    );

    expect(find.text('@yayan'), findsOneWidget);
    expect(find.text('Farm Koi Nusantara'), findsNothing);
  });

  testWidgets('Buyer-side seller section does not render technical id', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        currentUserId: 'buyer-1',
        sellerUsername: 'yayan',
        sellerFarmName: 'Farm Koi Nusantara',
      ),
    );

    expect(find.text('seller-1'), findsNothing);
    expect(find.text('@yayan'), findsOneWidget);
  });

  group('Info Pembeli — buyer identity', () {
    testWidgets('renders buyer avatar and @username, never the buyer id', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrap(
          currentUserId: 'seller-1',
          sellerUsername: 'yayan',
          sellerAvatarUrl: 'https://example.com/seller.png',
          buyerUsername: 'budi',
          buyerAvatarUrl: 'https://example.com/buyer.png',
        ),
      );

      expect(find.text('Info Pembeli'), findsOneWidget);
      expect(find.text('Pembeli'), findsOneWidget);
      expect(find.text('@budi'), findsOneWidget);
      expect(find.byType(Image), findsOneWidget);

      // The counterparty id must never surface as displayed identity.
      expect(find.text('buyer-1'), findsNothing);
      expect(find.text('seller-1'), findsNothing);
    });

    testWidgets('keeps the buyer identity distinct from the seller identity', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrap(
          currentUserId: 'seller-1',
          sellerUsername: 'yayan',
          sellerAvatarUrl: 'https://example.com/seller.png',
          buyerUsername: 'budi',
          buyerAvatarUrl: 'https://example.com/buyer.png',
        ),
      );

      // Seller identity stays on the buyer's own card only — the seller
      // never renders its own identity inside "Info Pembeli".
      expect(find.text('@yayan'), findsNothing);
      expect(find.text('Penjual'), findsNothing);
      expect(find.text('@budi'), findsOneWidget);
    });

    testWidgets('incomplete buyer profile hides the label instead of an id', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrap(currentUserId: 'seller-1', sellerUsername: 'yayan'),
      );

      expect(find.text('Info Pembeli'), findsOneWidget);
      expect(find.text('Pembeli'), findsOneWidget);

      // No username on the wire → hide rather than fabricate; no id fallback.
      expect(find.text('@budi'), findsNothing);
      expect(find.text('buyer-1'), findsNothing);
      expect(find.text('seller-1'), findsNothing);
      // Canonical avatar fallback is the user icon (no initials, no id).
      expect(find.byIcon(Icons.person_outline), findsOneWidget);
    });

    testWidgets('card keeps its canonical chevron affordance', (tester) async {
      await tester.pumpWidget(
        _wrap(
          currentUserId: 'seller-1',
          buyerUsername: 'budi',
          buyerAvatarUrl: 'https://example.com/buyer.png',
        ),
      );

      expect(find.byIcon(Icons.chevron_right), findsOneWidget);
    });
  });

  group('buyer identity wire → entity', () {
    test('buyer_avatar maps onto Order.buyerAvatarUrl', () {
      final dto = OrderApiResponse.fromJson({
        'id': 'order-1',
        'buyer_id': 'buyer-1',
        'seller_id': 'seller-1',
        'source_type': 'for_sale',
        'status': 'pending_payment',
        'payment_status': 'pending',
        'created_at': '2026-10-05T10:00:00Z',
        'buyer_username': 'budi',
        'buyer_avatar': 'https://cdn.example/buyer.png',
      });

      final order = OrderMapper.toOrder(dto);

      expect(order.buyerUsername, 'budi');
      expect(order.buyerAvatarUrl, 'https://cdn.example/buyer.png');
    });

    test('absent buyer_avatar stays null without inventing a value', () {
      final dto = OrderApiResponse.fromJson({
        'id': 'order-2',
        'buyer_id': 'buyer-1',
        'seller_id': 'seller-1',
        'source_type': 'for_sale',
        'status': 'pending_payment',
        'payment_status': 'pending',
        'created_at': '2026-10-05T10:00:00Z',
      });

      expect(OrderMapper.toOrder(dto).buyerAvatarUrl, isNull);
    });
  });
}
