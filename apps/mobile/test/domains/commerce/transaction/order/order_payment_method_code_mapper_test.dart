import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/mappers/order_mapper.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/models/api/order_api_response_dtos.dart';

void main() {
  test(
    'OrderApiResponse maps payment_method_code onto Order.paymentMethodCode',
    () {
      final dto = OrderApiResponse.fromJson({
        'id': 'order-1',
        'buyer_id': 'buyer-1',
        'seller_id': 'seller-1',
        'source_type': 'for_sale',
        'status': 'pending_payment',
        'payment_status': 'pending',
        'payment_method_code': 'bank_transfer',
        'created_at': '2026-10-05T10:00:00Z',
      });
      final order = OrderMapper.toOrder(dto);
      expect(order.paymentMethodCode, 'bank_transfer');
    },
  );

  test('order media snapshot maps to Order.mediaThumbnailUrl', () {
    final dto = OrderApiResponse.fromJson({
      'id': 'order-media',
      'buyer_id': 'buyer-1',
      'seller_id': 'seller-1',
      'source_type': 'for_sale',
      'status': 'pending_payment',
      'payment_status': 'pending',
      'media_thumbnail_url': 'https://cdn.example/koi-medium.jpg',
      'created_at': '2026-10-05T10:00:00Z',
    });
    final order = OrderMapper.toOrder(dto);
    expect(order.mediaThumbnailUrl, 'https://cdn.example/koi-medium.jpg');
  });

  test('missing order media snapshot maps to null', () {
    final dto = OrderApiResponse.fromJson({
      'id': 'order-no-media',
      'buyer_id': 'buyer-1',
      'seller_id': 'seller-1',
      'source_type': 'for_sale',
      'status': 'pending_payment',
      'payment_status': 'pending',
      'created_at': '2026-10-05T10:00:00Z',
    });
    final order = OrderMapper.toOrder(dto);
    expect(order.mediaThumbnailUrl, isNull);
  });

  test('unbound order (no payment_method_code) maps to null', () {
    final dto = OrderApiResponse.fromJson({
      'id': 'order-2',
      'buyer_id': 'buyer-1',
      'seller_id': 'seller-1',
      'source_type': 'for_sale',
      'status': 'pending_payment',
      'payment_status': 'pending',
      'created_at': '2026-10-05T10:00:00Z',
    });
    final order = OrderMapper.toOrder(dto);
    expect(order.paymentMethodCode, isNull);
  });
}
