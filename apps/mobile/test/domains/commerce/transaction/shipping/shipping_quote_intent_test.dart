import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_error_codes.dart' as api_codes;
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/shipping_quote_intent.dart';
import 'package:hishumi/generated/app_localizations_id.dart';

// Canonical distinct UUIDs for ID-confusion proof.
const _productId = '11111111-1111-1111-1111-111111111111';
const _forSaleId = '22222222-2222-2222-2222-222222222222';
const _auctionId = '33333333-3333-3333-3333-333333333333';

void main() {
  final id = AppLocalizationsId();
  group('SellerShippingQuoteTarget', () {
    test('forSale target carries the for-sale surface only', () {
      const target = SellerShippingQuoteTarget.forSale(
        forSaleId: _forSaleId,
        title: 'Kohaku 50cm',
      );
      expect(target.forSaleId, _forSaleId);
      expect(target.auctionId, isNull);
      expect(target.title, 'Kohaku 50cm');
    });

    test('auction target carries the auction surface only', () {
      const target = SellerShippingQuoteTarget.auction(
        auctionId: _auctionId,
        title: 'Lelang Kohaku',
      );
      expect(target.auctionId, _auctionId);
      expect(target.forSaleId, isNull);
      expect(target.title, 'Lelang Kohaku');
    });
  });

  group('canonical create-quote wire (Shipping-owned builder)', () {
    test('for_sale request uses canonical backend fields', () {
      final request = buildShippingQuoteRequest(
        productId: _productId,
        sourceType: 'for_sale',
        sourceId: _forSaleId,
        cost: 25000,
        transportType: 'train',
        courierName: 'Bus Kencana',
        note: 'termasuk oksigen',
        destinationCityId: '3171',
        destinationProvinceId: '31',
      );

      final json = request.toJson();
      expect(json['product_id'], _productId);
      expect(json['source_type'], 'for_sale');
      expect(json['source_id'], _forSaleId);
      expect(json['cost'], 25000);
      expect(json['transport_type'], 'train');
      expect(json['courier_name'], 'Bus Kencana');
      expect(json['note'], 'termasuk oksigen');
      // Destination lock travels on every For Sale quote wire (kota/kabupaten).
      expect(json['destination_city_id'], '3171');
      expect(json['destination_province_id'], '31');
      // Stale aliases must never be emitted.
      expect(json.containsKey('for_sale_id'), isFalse);
      expect(json.containsKey('auction_id'), isFalse);
    });

    test('optional note is omitted when absent', () {
      final request = buildShippingQuoteRequest(
        productId: _productId,
        sourceType: 'for_sale',
        sourceId: _forSaleId,
        cost: 10000,
        transportType: 'train',
        courierName: 'Bus Kencana',
        destinationCityId: '3171',
        destinationProvinceId: '31',
      );
      final json = request.toJson();
      expect(json.containsKey('note'), isFalse);
    });

    test('auction request keeps source_id = auction id, never product id', () {
      final request = buildShippingQuoteRequest(
        productId: _productId,
        sourceType: 'auction',
        sourceId: _auctionId,
        cost: 20000,
        transportType: 'train',
        courierName: 'Bus Kencana',
        destinationCityId: '3171',
        destinationProvinceId: '31',
      );
      final json = request.toJson();
      expect(json['source_type'], 'auction');
      expect(json['source_id'], _auctionId);
      expect(json['source_id'], isNot(equals(_productId)));
      // OWNER DECISION: destination lock is mandatory for Auction too.
      expect(json['destination_city_id'], '3171');
      expect(json['destination_province_id'], '31');
    });
  });

  group('create-quote business rejection copy', () {
    test('ineligible For Sale is not "try again"', () {
      final message = shippingQuoteCreateErrorMessage(
        id,
        api_codes.shippingQuoteForSaleNotEligible,
      );
      expect(message, contains('produk yang sedang aktif'));
      expect(message, isNot(contains('Coba lagi')));
    });

    test('missing For Sale quote target is explained, not retried blindly', () {
      final message = shippingQuoteCreateErrorMessage(
        id,
        api_codes.shippingQuoteForSaleNotFound,
      );
      expect(message, contains('tidak ditemukan'));
      expect(message, isNot(contains('Coba lagi')));
    });

    test('ineligible auction names the waiting settlement state', () {
      final message = shippingQuoteCreateErrorMessage(
        id,
        api_codes.shippingQuoteAuctionNotEligible,
      );
      expect(message, contains('menunggu penyelesaian pembeli'));
      expect(message, isNot(contains('Coba lagi')));
    });

    test('recipient mismatch is explained, not retried blindly', () {
      final message = shippingQuoteCreateErrorMessage(
        id,
        api_codes.shippingQuoteRecipientMismatch,
      );
      expect(message, contains('pemenang lelang'));
      expect(message, isNot(contains('Coba lagi')));
    });

    test('forbidden and invalid input have specific copy', () {
      expect(
        shippingQuoteCreateErrorMessage(id, api_codes.forbidden),
        contains('tidak berwenang'),
      );
      expect(
        shippingQuoteCreateErrorMessage(id, 'BAD_REQUEST'),
        contains('tidak valid'),
      );
    });

    test('unknown failures keep the safe generic copy', () {
      expect(
        shippingQuoteCreateErrorMessage(id, 'SOMETHING_ELSE'),
        'Gagal mengirim penawaran ongkir. Coba lagi.',
      );
    });
  });
}
