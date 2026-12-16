import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/entities/order_params.dart';

// Wire contract: the checkout quote card is rendered from the projection the
// pricing token was BUILT from (backend `shipping_quote`), never from the chat
// card or a client recomputation of quote lifecycle.
void main() {
  test('parses the token-bound quote projection verbatim', () {
    final info = ShippingQuoteInfo.fromJson({
      'id': 'quote-1',
      'status': 'ACTIVE',
      'transport_type': 'train',
      'courier_name': 'Bus Kencana',
      'cost': 25000,
      'destination_province_id': '31',
      'destination_province_name': 'DKI Jakarta',
      'destination_city_id': '3171',
      'destination_city_name': 'Jakarta Selatan',
      'expires_at': '2026-10-26T12:00:00Z',
      'checkout_usable': true,
    });

    expect(info.id, 'quote-1');
    expect(info.transportType, 'train');
    expect(info.courierName, 'Bus Kencana');
    expect(info.cost, 25000);
    expect(info.destinationProvinceId, '31');
    expect(info.destinationCityId, '3171');
    expect(info.destinationLabel, 'Jakarta Selatan, DKI Jakarta');
    expect(info.checkoutUsable, isTrue);
    expect(info.expiresAt, isNotNull);
  });

  test('missing optional geography names never fabricate a destination', () {
    final info = ShippingQuoteInfo.fromJson({
      'id': 'quote-2',
      'status': 'ACTIVE',
      'transport_type': 'bus',
      'courier_name': 'Bus Kencana',
      'cost': 0,
      'checkout_usable': true,
    });

    expect(info.destinationLabel, isNull);
    expect(info.destinationProvinceId, isNull);
    expect(info.destinationCityId, isNull);
  });

  test('safe absence: an unusable quote defaults to not usable', () {
    final info = ShippingQuoteInfo.fromJson({
      'id': 'quote-3',
      'status': 'EXPIRED',
      'transport_type': 'plane',
      'courier_name': 'Kargo Udara',
      'cost': 50000,
    });

    expect(info.checkoutUsable, isFalse);
  });
}
