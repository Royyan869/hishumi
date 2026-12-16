import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/remote/auction_remote_datasource.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/repositories/auction_repository_impl.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/remote/for_sale_remote_datasource.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/repositories/for_sale_repository_impl.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';
import 'package:hishumi/shared/services/logger_service.dart';

Map<String, dynamic> _organicForSale(String id) => <String, dynamic>{
  'id': id,
  'seller_id': 'seller-1',
  'title': 'Organic $id',
  'description': '',
  'media_urls': <String>[],
  'media': <Map<String, dynamic>>[],
  'price': 100000,
  'quantity': 1,
  'inventory_model': 'unique',
  'negotiation_enabled': false,
  'visibility': 'public',
  'status': 'active',
  'created_at': '2026-01-01T00:00:00Z',
  'updated_at': '2026-01-01T00:00:00Z',
};

Map<String, dynamic> _organicAuction(String id) => <String, dynamic>{
  'id': id,
  'seller_id': 'seller-1',
  'title': 'Organic $id',
  'description': '',
  'media_urls': <String>[],
  'media': <Map<String, dynamic>>[],
  'start_price': 100000,
  'bid_increment': 5000,
  'start_at': '2026-01-01T00:00:00Z',
  'end_at': '2027-01-01T00:00:00Z',
  'status': 'active',
  'created_at': '2026-01-01T00:00:00Z',
  'updated_at': '2026-01-01T00:00:00Z',
};

Map<String, dynamic> _promotedForSale(String ticket, String exposure) =>
    <String, dynamic>{
      'type': 'promoted_for_sale',
      'contract_id': 'contract-$ticket',
      'target_type': 'for_sale',
      'placement': 'marketplace_for_sale',
      'inject_at': 1,
      'for_sale_id': 'sale-promoted',
      'title': 'Promoted For Sale',
      'price_per_unit': 750000,
      'image_url': 'https://cdn.example.com/koi.jpg',
      'seller_username': 'seller',
      'seller_farm_name': 'Farm',
      'seller_lifecycle': 'active',
      'canonical_ticket_id': ticket,
      'canonical_exposure_id': exposure,
    };

Map<String, dynamic> _promotedExternalVideo() => <String, dynamic>{
  'type': 'promoted_external',
  'contract_id': 'contract-external',
  // Canonical wire vocabulary for External campaigns.
  'target_type': 'external_creative',
  'placement': 'marketplace_auction',
  'inject_at': 0,
  'title': 'External Video',
  'external_url': 'https://shop.example.com/video',
  'external_media_url': 'https://cdn.example.com/video.mp4',
  'media_type': 'video',
  'thumbnail_url': 'https://cdn.example.com/poster.jpg',
  'seller_username': 'brand',
  'seller_lifecycle': 'active',
  'canonical_ticket_id': 'ticket-external',
  'canonical_exposure_id': 'exposure-external',
};

class _CommerceWireAdapter implements HttpClientAdapter {
  _CommerceWireAdapter({required this.forSalePages, required this.auctionPage});

  final List<Map<String, dynamic>> forSalePages;
  final Map<String, dynamic> auctionPage;
  int _forSaleCalls = 0;

  ResponseBody _json(Map<String, dynamic> payload) {
    return ResponseBody.fromString(
      jsonEncode(<String, dynamic>{
        'success': true,
        'data': payload,
        'timestamp': '2026-01-01T00:00:00Z',
      }),
      200,
      headers: {
        'content-type': ['application/json'],
      },
    );
  }

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<List<int>>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    if (options.path.contains('/auctions')) {
      return _json(auctionPage);
    }
    final page = forSalePages[_forSaleCalls.clamp(0, forSalePages.length - 1)];
    _forSaleCalls++;
    return _json(page);
  }

  @override
  void close({bool force = false}) {}
}

ApiClient _api(_CommerceWireAdapter adapter) {
  final client = ApiClient(logger: null);
  client.dio.httpClientAdapter = adapter;
  return client;
}

void main() {
  test('For Sale page parses organic + promoted sidecar identities', () async {
    final adapter = _CommerceWireAdapter(
      forSalePages: [
        {
          'for_sales': [_organicForSale('fs-1')],
          'page': 1,
          'limit': 20,
          'total': 1,
          'has_more': false,
          'promoted_items': [_promotedForSale('ticket-1', 'exposure-1')],
        },
      ],
      auctionPage: const {},
    );
    final repo = ForSaleRepositoryImpl(
      datasource: ForSaleRemoteDatasource(_api(adapter)),
      logger: LoggerService.instance,
    );

    final result = await repo.getForSaleMarketplacePage(
      const GetForSalesParams(page: 1, limit: 20),
    );

    final page = result.data!;
    expect(page.items.map((e) => e.forSaleId), ['fs-1']);
    expect(page.promotedItems, hasLength(1));
    final promoted = page.promotedItems.single;
    expect(promoted.kind, PromotedCommerceKind.forSale);
    expect(promoted.injectAt, 1);
    expect(promoted.canonicalTicketId, 'ticket-1');
    expect(promoted.canonicalExposureId, 'exposure-1');
  });

  test('Auction page parses organic + external video media contract', () async {
    final adapter = _CommerceWireAdapter(
      forSalePages: const [],
      auctionPage: {
        'data': [_organicAuction('auction-1')],
        'next_cursor': 'cursor-2',
        'has_more': true,
        'promoted_items': [_promotedExternalVideo()],
      },
    );
    final repo = AuctionRepositoryImpl(
      datasource: AuctionRemoteDatasource(_api(adapter)),
      logger: LoggerService.instance,
    );

    final result = await repo.getAuctionMarketplacePage(limit: 20);

    final page = result.data!;
    expect(page.items.map((e) => e.id), ['auction-1']);
    expect(page.nextCursor, 'cursor-2');
    expect(page.hasMore, isTrue);
    final promoted = page.promotedItems.single;
    expect(promoted.kind, PromotedCommerceKind.externalProduct);
    expect(promoted.mediaType, 'video');
    expect(promoted.thumbnailUrl, 'https://cdn.example.com/poster.jpg');
    expect(promoted.mediaUrl, 'https://cdn.example.com/video.mp4');
  });

  test(
    'page 2 carries its own ticket/exposure, never page 1 identity',
    () async {
      final adapter = _CommerceWireAdapter(
        forSalePages: [
          {
            'for_sales': [_organicForSale('fs-page1')],
            'page': 1,
            'limit': 1,
            'total': 2,
            'has_more': true,
            'promoted_items': [
              _promotedForSale('ticket-page1', 'exposure-page1'),
            ],
          },
          {
            'for_sales': [_organicForSale('fs-page2')],
            'page': 2,
            'limit': 1,
            'total': 2,
            'has_more': false,
            'promoted_items': [
              _promotedForSale('ticket-page2', 'exposure-page2'),
            ],
          },
        ],
        auctionPage: const {},
      );
      final repo = ForSaleRepositoryImpl(
        datasource: ForSaleRemoteDatasource(_api(adapter)),
        logger: LoggerService.instance,
      );

      final page1 = (await repo.getForSaleMarketplacePage(
        const GetForSalesParams(page: 1, limit: 1),
      )).data!;
      final page2 = (await repo.getForSaleMarketplacePage(
        const GetForSalesParams(page: 2, limit: 1),
      )).data!;

      expect(page1.promotedItems.single.canonicalTicketId, 'ticket-page1');
      expect(page2.promotedItems.single.canonicalTicketId, 'ticket-page2');
      expect(
        page2.promotedItems.single.canonicalExposureId,
        isNot(page1.promotedItems.single.canonicalExposureId),
      );
      expect(
        page2.promotedItems.single.contractId,
        isNot(page1.promotedItems.single.contractId),
      );
    },
  );
}
