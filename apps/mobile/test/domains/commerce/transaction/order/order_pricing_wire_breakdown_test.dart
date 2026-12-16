// Wire proof: the Order Details pricing breakdown is parsed verbatim from the
// backend keys. Seller-side fields are absent for buyers and arrive as 0 —
// the client never reconstructs them from other amounts.
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/mappers/order_mapper.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/models/api/order_api_models.dart';

Map<String, dynamic> _wire({
  required bool sellerPerspective,
}) {
  return {
    'id': 'order-1',
    'buyer_id': 'buyer-1',
    'seller_id': 'seller-1',
    'source_type': 'for_sale',
    'source_id': 'source-1',
    'status': 'completed',
    'created_at': '2026-11-10T00:00:00Z',
    'quantity': 1,
    'subtotal': 500000,
    'discount_amount': 20000,
    'discounted_product_amount': 480000,
    'shipping_total': 25000,
    'service_fee_amount': 5000,
    'total_payable_amount': 510000,
    'buyer_funded_base_amount': 505000,
    // Seller-only keys are omitted for the buyer perspective.
    if (sellerPerspective) 'commission_percent': 5,
    if (sellerPerspective) 'commission_amount': 24000,
    if (sellerPerspective) 'seller_net_amount': 481000,
  };
}

void main() {
  test('seller wire maps discount, service fee and canonical net', () {
    final order = OrderMapper.toOrder(
      OrderApiResponse.fromJson(_wire(sellerPerspective: true)),
    );

    expect(order.pricing.subtotal, 500000);
    expect(order.pricing.discountAmount, 20000);
    expect(order.pricing.discountedProductAmount, 480000);
    expect(order.pricing.shippingCost, 25000);
    expect(order.pricing.commissionAmount, 24000);
    expect(order.pricing.sellerNetAmount, 481000);
    expect(order.pricing.serviceFeeAmount, 5000);
    expect(order.pricing.totalPayableAmount, 510000);
  });

  test('buyer wire has no seller deductions', () {
    final order = OrderMapper.toOrder(
      OrderApiResponse.fromJson(_wire(sellerPerspective: false)),
    );

    expect(order.pricing.discountAmount, 20000);
    expect(order.pricing.discountedProductAmount, 480000);
    expect(order.pricing.serviceFeeAmount, 5000);
    expect(order.pricing.totalPayableAmount, 510000);
    expect(order.pricing.commissionAmount, 0);
    expect(order.pricing.sellerNetAmount, 0);
  });
}
