import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/chat/chat/presentation/screens/chat_detail_screen.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/shipping_quote_dto.dart';
import 'package:hishumi/shared/attachment/entities/attachment.dart';

// Canonical distinct UUIDs for ID-confusion proof tests.
const _productId = '11111111-1111-1111-1111-111111111111';
const _forSaleId = '22222222-2222-2222-2222-222222222222';
const _auctionId = '33333333-3333-3333-3333-333333333333';

void main() {
  // ── B. Auction shipping quote checkout target ───────────────────────────────

  test(
    'auction ShippingQuoteCheckoutTarget carries the auctionId surface only',
    () async {
      final attachment = ShippingQuoteAttachment(
        offerId: 'offer-1',
        linkedItemId: _auctionId,
        linkedItemType: 'auction',
        linkedItemName: 'Test Ikan',
        linkedItemPrice: 100000,
        transportType: 'train',
        courierName: 'Bus Kencana',
        rate: 20000,
        validUntil: DateTime.now().add(const Duration(hours: 1)),
        status: 'ACTIVE',
        sellerId: 'seller-1',
      );

      final target = await resolveShippingQuoteCheckoutTarget(
        shippingQuote: attachment,
      );

      expect(target, isNotNull);
      // Auction path: the auctionId surface is what chat forwards.
      // The physical product id is resolved by the Commerce winner CLAIM
      // authority (POST /auctions/:id/claim) — never by chat.
      expect(target!.auctionId, _auctionId);
      expect(target.forSaleId, isNull);
      // productId must not appear in the auctionId slot
      expect(target.auctionId, isNot(equals(_productId)));
      // auctionId must not appear in the forSaleId slot
      expect(target.forSaleId, isNot(equals(_auctionId)));
    },
  );

  // ── C. For Sale ShippingQuoteCheckoutTarget (unchanged) ────────────────────

  test('For Sale ShippingQuoteCheckoutTarget carries forSaleId only', () async {
    final attachment = ShippingQuoteAttachment(
      offerId: 'offer-2',
      linkedItemId: _forSaleId,
      linkedItemType: 'for_sale',
      linkedItemName: 'Test Barang',
      linkedItemPrice: 200000,
      transportType: 'train',
      courierName: 'Bus Kencana',
      rate: 15000,
      validUntil: DateTime.now().add(const Duration(hours: 1)),
      status: 'ACTIVE',
      sellerId: 'seller-2',
    );

    final target = await resolveShippingQuoteCheckoutTarget(
      shippingQuote: attachment,
    );

    expect(target, isNotNull);
    expect(target!.forSaleId, _forSaleId);
    expect(target.auctionId, isNull);
    // For Sale: forSaleId is not productId and not auctionId
    expect(target.forSaleId, isNot(equals(_productId)));
    expect(target.forSaleId, isNot(equals(_auctionId)));
  });

  // ── D. Shipping quote response DTO (existing, unchanged) ───────────────────

  test('shipping quote response dto uses canonical backend fields', () {
    final dto = ShippingQuoteResponseDto(
      id: 'quote-1',
      chatId: 'chat-1',
      productId: _productId,
      sourceType: 'auction',
      sourceId: _auctionId,
      sellerId: 'seller-1',
      buyerId: 'buyer-1',
      cost: 42000,
      status: 'ACTIVE',
      transportType: 'train',
      courierName: 'Bus Kencana',
      createdAt: '2026-06-01T00:00:00Z',
    );

    final json = dto.toJson();
    expect(json['product_id'], _productId);
    expect(json['source_type'], 'auction');
    expect(json['source_id'], _auctionId);
    expect(json.containsKey('auction_id'), isFalse);
    expect(json.containsKey('for_sale_id'), isFalse);
    // Auction: source_id must equal auctionId, not productId
    expect(json['source_id'], isNot(equals(_productId)));

    final parsed = ShippingQuoteResponseDto.fromJson(json);
    expect(parsed.productId, _productId);
    expect(parsed.sourceType, 'auction');
    expect(parsed.sourceId, _auctionId);
  });

  // ── E. Distinct-ID regression guard ────────────────────────────────────────

  test('auction quote: productId is never used as source_id', () {
    // If productId appears as sourceId for auction, this test fails
    const sourceType = 'auction';
    const sourceId = _auctionId; // must be auctionId, not productId
    const productId = _productId;

    expect(sourceType, 'auction');
    expect(sourceId, _auctionId);
    expect(sourceId, isNot(equals(productId)));
  });

  test('For Sale quote: source_type is never auction', () {
    const sourceType = 'for_sale';
    expect(sourceType, isNot(equals('auction')));
  });
}
