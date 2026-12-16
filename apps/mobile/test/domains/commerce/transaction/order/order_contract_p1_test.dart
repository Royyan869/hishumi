import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/api_error_codes.dart' show kycRequired;
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart'
    show ForSaleInventoryModel;
import 'package:hishumi/domains/commerce/transaction/order/data/order_repository_impl.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/remote/order_api_datasource_impl.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/remote/order_remote_datasource.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/models/api/order_api_models.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/entities/order_params.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/entities/order_source.dart';

class _RecordingApiClient implements ApiClient {
  String? lastGetPath;
  String? lastPostPath;
  String? lastPutPath;
  Map<String, dynamic>? lastGetQuery;
  dynamic lastPostData;

  dynamic getPayload = <String, dynamic>{
    'success': true,
    'data': <String, dynamic>{},
  };
  dynamic postPayload = <String, dynamic>{
    'success': true,
    'data': <String, dynamic>{},
  };
  dynamic putPayload = <String, dynamic>{
    'success': true,
    'data': <String, dynamic>{},
  };

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    lastGetPath = path;
    lastGetQuery = queryParameters;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: getPayload as T,
      statusCode: 200,
    );
  }

  @override
  Future<Response<T>> post<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    lastPostPath = path;
    lastPostData = data;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: postPayload as T,
      statusCode: 200,
    );
  }

  @override
  Future<Response<T>> put<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    lastPutPath = path;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: putPayload as T,
      statusCode: 200,
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Map<String, dynamic> _orderPayload(String id) => {
  'id': id,
  'buyer_id': 'b1',
  'seller_id': 's1',
  'status': 'paid',
  'source_type': 'for_sale',
  'source_id': 'p1',
  'subtotal': 10000,
  'shipping_total': 1000,
  'commission_amount': 500,
  'buyer_funded_base_amount': 11000,
  'created_at': '2026-06-01T00:00:00Z',
  'updated_at': '2026-06-01T00:00:00Z',
};

class _FakeDatasource implements OrderRemoteDatasource {
  final List<String> calls = [];
  String? lastOrderId;
  Map<String, dynamic>? cancelBody;
  OrderApiException? failWith;
  OrderApiException? failShip;
  OrderApiException? failGet;
  Map<String, dynamic> Function(Map<String, dynamic> body)?
  pricingPreviewCallback;

  /// Overrides the canonical GET /orders/:id payload when set.
  Map<String, dynamic>? getOrderPayload;

  void _maybeThrow() {
    if (failWith != null) throw failWith!;
  }

  @override
  Future<OrderApiResponse> cancelOrder(
    String orderId, {
    Map<String, dynamic>? body,
  }) async {
    calls.add('cancel');
    cancelBody = body;
    lastOrderId = orderId;
    _maybeThrow();
    return OrderApiResponse.fromJson({'id': orderId});
  }

  @override
  Future<CheckDeliveryApiResponse> checkDelivery(
    CheckDeliveryApiRequest request,
  ) async {
    throw UnsupportedError('not used');
  }

  @override
  Future<OrderApiResponse> completeOrder(String orderId) async {
    calls.add('complete');
    lastOrderId = orderId;
    _maybeThrow();
    return OrderApiResponse.fromJson({'id': orderId});
  }

  @override
  Future<Map<String, dynamic>> createResolutionCase(
    String orderId, {
    required String reasonCode,
    String? description,
    List<String>? evidenceUrls,
  }) async {
    calls.add('create-resolution');
    lastOrderId = orderId;
    _maybeThrow();
    return {'id': 'case-1', 'order_id': orderId, 'status': 'awaiting_seller'};
  }

  @override
  Future<Map<String, dynamic>> respondResolutionCase(
    String caseId, {
    required String decision,
    String? refundType,
    String? notes,
    List<String>? evidenceUrls,
  }) async {
    calls.add('respond-resolution');
    _maybeThrow();
    return {
      'id': caseId,
      'status': decision == 'accepted' ? 'resolved_refund' : 'admin_review',
    };
  }

  @override
  Future<void> extendOrderConfirmation(String orderId) async {
    calls.add('extend-confirmation');
    lastOrderId = orderId;
    _maybeThrow();
  }

  @override
  Future<Map<String, dynamic>> fetchPricingPreview(
    Map<String, dynamic> body,
  ) async {
    if (pricingPreviewCallback != null) {
      return pricingPreviewCallback!(body);
    }
    throw UnsupportedError('not used');
  }

  @override
  Future<Map<String, dynamic>> purchasePreflight(
    Map<String, dynamic> body,
  ) async {
    calls.add('purchase-preflight');
    return {'kyc_required': false, 'decision': 'eligible'};
  }

  @override
  Future<OrderApiResponse> getOrder(String orderId) async {
    calls.add('get-order');
    if (failGet != null) throw failGet!;
    return OrderApiResponse.fromJson(getOrderPayload ?? _orderPayload(orderId));
  }

  @override
  Future<OrderListApiResponse> listMyOrders({OrderFilterParams? params}) async {
    throw UnsupportedError('not used');
  }

  @override
  Future<OrderListApiResponse> listSellerOrders({
    OrderFilterParams? params,
  }) async {
    throw UnsupportedError('not used');
  }

  @override
  Future<OrderApiResponse> shipOrder(
    String orderId,
    MarkAsShippedParams params,
  ) async {
    calls.add('ship');
    lastOrderId = orderId;
    _maybeThrow();
    if (failShip != null) throw failShip!;
    return OrderApiResponse.fromJson({'id': orderId});
  }
}

void main() {
  group('Order contract P1 datasource', () {
    test('GET /orders uses role=buyer and limit, not page/page_size', () async {
      final client = _RecordingApiClient();
      final ds = OrderApiDatasourceImpl(client);
      client.getPayload = {
        'success': true,
        'data': {'data': <dynamic>[]},
      };

      await ds.listMyOrders(params: OrderFilterParams(page: 4, pageSize: 25));
      expect(client.lastGetPath, '/orders');
      expect(client.lastGetQuery?['role'], 'buyer');
      expect(client.lastGetQuery?['limit'], 25);
      expect(client.lastGetQuery?.containsKey('page'), isFalse);
      expect(client.lastGetQuery?.containsKey('page_size'), isFalse);
    });

    test('GET /orders uses role=seller and limit', () async {
      final client = _RecordingApiClient();
      final ds = OrderApiDatasourceImpl(client);
      client.getPayload = {
        'success': true,
        'data': {'data': <dynamic>[]},
      };

      await ds.listSellerOrders(params: OrderFilterParams(pageSize: 15));
      expect(client.lastGetPath, '/orders');
      expect(client.lastGetQuery?['role'], 'seller');
      expect(client.lastGetQuery?['limit'], 15);
    });

    test('GET /orders parses seller list envelope with empty orders', () async {
      final client = _RecordingApiClient();
      final ds = OrderApiDatasourceImpl(client);
      client.getPayload = {
        'success': true,
        'data': {'orders': <dynamic>[], 'limit': 3},
      };

      final result = await ds.listSellerOrders(
        params: OrderFilterParams(pageSize: 3),
      );
      expect(result.data, isEmpty);
    });

    test(
      'GET /orders list item maps source_type into the Order source',
      () async {
        final client = _RecordingApiClient();
        client.getPayload = {
          'success': true,
          'data': {
            'orders': [
              {
                'id': 'o-1',
                'buyer_id': 'b1',
                'seller_id': 's1',
                'status': 'paid',
                'source_type': 'auction',
                'source_id': 'a-1',
                'subtotal': 10000,
                'shipping_total': 1000,
                'commission_amount': 500,
                'total_payable_amount': 11000,
                'created_at': '2026-06-01T00:00:00Z',
                'updated_at': '2026-06-01T00:00:00Z',
              },
            ],
          },
        };

        final repo = OrderRepositoryImpl(OrderApiDatasourceImpl(client));
        final result = await repo.getBuyerOrders(
          const GetOrdersParams(userId: 'b1'),
        );

        expect(result.isSuccess, isTrue);
        expect(result.data!.single.source, OrderSource.auction);
        expect(result.data!.single.sourceId, 'a-1');
      },
    );

    test('GET /orders tolerates legacy raw list payloads', () async {
      final client = _RecordingApiClient();
      final ds = OrderApiDatasourceImpl(client);
      client.getPayload = {'success': true, 'data': <dynamic>[]};

      final result = await ds.listSellerOrders(
        params: OrderFilterParams(pageSize: 3),
      );
      expect(result.data, isEmpty);
    });

    test('resolution create sends canonical one-door payload', () async {
      final client = _RecordingApiClient();
      final ds = OrderApiDatasourceImpl(client);

      await ds.createResolutionCase(
        'o1',
        reasonCode: 'item_damaged',
        evidenceUrls: const [],
      );

      expect(client.lastPostPath, '/orders/o1/resolution-case');
      final body = client.lastPostData as Map<String, dynamic>;
      expect(body['reason_code'], 'item_damaged');
      expect(body.containsKey('requested_amount'), isFalse);
      expect(body.containsKey('evidence_urls'), isFalse);
    });

    test('seller Resolution response sends canonical refund_type', () async {
      final client = _RecordingApiClient();
      final ds = OrderApiDatasourceImpl(client);

      await ds.respondResolutionCase(
        'case-1',
        decision: 'accepted',
        refundType: 'product_price_refund',
      );

      expect(client.lastPostPath, '/resolution-cases/case-1/seller-response');
      final body = client.lastPostData as Map<String, dynamic>;
      expect(body['decision'], 'accepted');
      expect(body['refund_type'], 'product_price_refund');
    });

    // The obsolete order-lifecycle and legacy refund/dispute endpoints were
    // purged from OrderRemoteDatasource. Their absence is enforced by the
    // type system: referencing them fails compilation.
  });

  test('free-form shipping reference stays in tracking_number payload', () {
    const params = MarkAsShippedParams(
      orderId: 'o1',
      shippingReference: 'Keterangan kurir 12345678',
    );

    expect(params.toJson(), {
      'proof_type': 'tracking',
      'tracking_number': 'Keterangan kurir 12345678',
    });
  });

  group('Order contract P1 repository', () {
    test(
      'ship and complete perform mutations without coupling success to detail refresh',
      () async {
        final ds = _FakeDatasource();
        final repo = OrderRepositoryImpl(ds);

        final shipped = await repo.markAsShipped(
          const MarkAsShippedParams(orderId: 'o1', shippingReference: 'R123'),
        );
        expect(shipped.isSuccess, isTrue);
        expect(ds.calls, ['ship']);
        ds.calls.clear();

        final completed = await repo.markAsDelivered('o1');
        expect(completed.isSuccess, isTrue);
        expect(ds.calls, ['complete']);
        ds.calls.clear();

        final cancelled = await repo.cancelOrder(
          'o1',
          const CancelOrderParams(reason: 'x'),
        );
        expect(cancelled.isSuccess, isTrue);
        expect(ds.calls, ['cancel']);
        ds.calls.clear();

        final extended = await repo.extendOrderConfirmation('o1');
        expect(extended.isSuccess, isTrue);
        expect(ds.calls, ['extend-confirmation']);
      },
    );

    test('ship POST failure remains an error', () async {
      final ds = _FakeDatasource()
        ..failShip = const OrderApiException(
          'ship failed',
          code: 'INVALID_STATE',
        );
      final result = await OrderRepositoryImpl(ds).markAsShipped(
        const MarkAsShippedParams(orderId: 'o1', shippingReference: 'R123'),
      );

      expect(result.isError, isTrue);
      expect(result.errorCode, 'INVALID_STATE');
      expect(ds.calls, ['ship']);
    });

    test('ship POST success does not depend on a follow-up GET', () async {
      final ds = _FakeDatasource()
        ..failGet = const OrderApiException('refresh failed');
      final result = await OrderRepositoryImpl(ds).markAsShipped(
        const MarkAsShippedParams(orderId: 'o1', shippingReference: 'R123'),
      );

      expect(result.isSuccess, isTrue);
      expect(ds.calls, ['ship']);
    });

    test(
      'ship POST success returns success when no refresh is required',
      () async {
        final ds = _FakeDatasource();
        final result = await OrderRepositoryImpl(ds).markAsShipped(
          const MarkAsShippedParams(orderId: 'o1', shippingReference: 'R123'),
        );

        expect(result.isSuccess, isTrue);
        expect(ds.calls, ['ship']);
      },
    );

    test('complete POST failure remains an error', () async {
      final ds = _FakeDatasource()
        ..failWith = const OrderApiException(
          'cannot complete order: refund still blocking release',
          code: 'INVALID_STATE',
        );
      final result = await OrderRepositoryImpl(ds).markAsDelivered('o1');

      expect(result.isError, isTrue);
      expect(result.errorCode, 'INVALID_STATE');
      expect(ds.calls, ['complete']);
    });

    test('complete KYC_REQUIRED failure preserves the canonical code', () async {
      final ds = _FakeDatasource()
        ..failWith = const OrderApiException(
          'Identity verification (KYC) is required before this purchase can be completed.',
          code: kycRequired,
        );
      final result = await OrderRepositoryImpl(ds).markAsDelivered('o1');

      expect(result.isError, isTrue);
      expect(result.errorCode, kycRequired);
      expect(result.statusCode, isNull);
      expect(ds.calls, ['complete']);
    });

    test('complete POST success does not depend on a follow-up GET', () async {
      final ds = _FakeDatasource()
        ..failGet = const OrderApiException('refresh failed');
      final result = await OrderRepositoryImpl(ds).markAsDelivered('o1');

      expect(result.isSuccess, isTrue);
      expect(ds.calls, ['complete']);
    });

    test('cancel POST failure remains an error', () async {
      final ds = _FakeDatasource()
        ..failWith = const OrderApiException(
          'cannot cancel order: order already shipped',
          code: 'ALREADY_SHIPPED',
        );
      final result = await OrderRepositoryImpl(
        ds,
      ).cancelOrder('o1', const CancelOrderParams(reason: 'x'));

      expect(result.isError, isTrue);
      expect(result.errorCode, 'ALREADY_SHIPPED');
      expect(ds.calls, ['cancel']);
    });

    test('cancel POST success does not depend on a follow-up GET', () async {
      final ds = _FakeDatasource()
        ..failGet = const OrderApiException('refresh failed');
      final result = await OrderRepositoryImpl(
        ds,
      ).cancelOrder('o1', const CancelOrderParams(reason: 'x'));

      expect(result.isSuccess, isTrue);
      expect(ds.calls, ['cancel']);
    });

    test('cancel forwards the buyer reason in the request body', () async {
      final ds = _FakeDatasource();
      final result = await OrderRepositoryImpl(ds).cancelOrder(
        'o1',
        const CancelOrderParams(reason: 'found a cheaper fish'),
      );

      expect(result.isSuccess, isTrue);
      expect(
        ds.cancelBody,
        {'reason': 'found a cheaper fish'},
        reason: 'the canonical params.reason must reach the POST body',
      );
    });

    test('cancel without a reason sends no reason key (no fallback)', () async {
      final ds = _FakeDatasource();
      final result = await OrderRepositoryImpl(
        ds,
      ).cancelOrder('o1', const CancelOrderParams());

      expect(result.isSuccess, isTrue);
      expect(ds.cancelBody, isEmpty);
      expect(ds.cancelBody?.containsKey('reason'), isFalse);
    });

    test('extend POST failure remains an error', () async {
      final ds = _FakeDatasource()
        ..failWith = const OrderApiException(
          'extension only allowed near expiry',
          code: 'INVALID_STATE',
        );
      final result = await OrderRepositoryImpl(
        ds,
      ).extendOrderConfirmation('o1');

      expect(result.isError, isTrue);
      expect(result.errorCode, 'INVALID_STATE');
      expect(ds.calls, ['extend-confirmation']);
    });

    test('extend POST success does not depend on a follow-up GET', () async {
      final ds = _FakeDatasource()
        ..failGet = const OrderApiException('refresh failed');
      final result = await OrderRepositoryImpl(
        ds,
      ).extendOrderConfirmation('o1');

      expect(result.isSuccess, isTrue);
      expect(ds.calls, ['extend-confirmation']);
    });

    test('preserves backend error code into Result', () async {
      final ds = _FakeDatasource()
        ..failWith = const OrderApiException(
          'blocked',
          code: 'ACCOUNT_SUSPENDED',
          details: {'reason': 'suspended'},
        );
      final repo = OrderRepositoryImpl(ds);

      final result = await repo.markAsDelivered('o1');
      expect(result.isError, isTrue);
      expect(result.errorCode, 'ACCOUNT_SUSPENDED');
      expect(result.errorDetails?['reason'], 'suspended');
    });
  });

  // ========================================================================
  // STAGE 13 — OrderRepositoryImpl.previewOrder wire contract proof
  // ========================================================================
  group('OrderRepositoryImpl.previewOrder shipping option contract', () {
    test(
      'standard shipping: wire payload contains shipping_option_id, not shipping_setup_id',
      () async {
        Map<String, dynamic>? capturedBody;
        final ds = _FakeDatasource()
          ..pricingPreviewCallback = (body) {
            capturedBody = body;
            return {
              'token': 'tok-1',
              'expires_at': '2026-12-31T23:59:59Z',
              'pricing_snapshot': {
                'subtotal': 10000,
                'shipping_total': 5000,
                'total_payable_amount': 15000,
              },
            };
          };
        final repo = OrderRepositoryImpl(ds);

        final result = await repo.previewOrder(
          const PreviewOrderParams(
            productId: '11111111-1111-1111-1111-111111111111',
            sourceType: 'for_sale',
            sourceId: '22222222-2222-2222-2222-222222222222',
            quantity: 1,
            addressId: '44444444-4444-4444-4444-444444444444',
            shippingSetupId: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
          ),
        );

        expect(result.isSuccess, isTrue);
        expect(capturedBody, isNotNull);
        expect(
          capturedBody!['shipping_option_id'],
          'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
        );
        expect(
          capturedBody!.containsKey('shipping_setup_id'),
          isFalse,
          reason: 'stale wire key must never appear in live pricing preview',
        );
      },
    );

    test(
      'value trace: selected shipping option ID travels unchanged as shipping_option_id',
      () async {
        const selectedOptionId = 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb';
        Map<String, dynamic>? capturedBody;
        final ds = _FakeDatasource()
          ..pricingPreviewCallback = (body) {
            capturedBody = body;
            return {
              'token': 'tok-2',
              'expires_at': '2026-12-31T23:59:59Z',
              'pricing_snapshot': {
                'subtotal': 10000,
                'shipping_total': 5000,
                'total_payable_amount': 15000,
              },
            };
          };
        final repo = OrderRepositoryImpl(ds);

        await repo.previewOrder(
          const PreviewOrderParams(
            productId: '11111111-1111-1111-1111-111111111111',
            sourceType: 'for_sale',
            sourceId: '22222222-2222-2222-2222-222222222222',
            quantity: 1,
            addressId: '44444444-4444-4444-4444-444444444444',
            shippingSetupId: selectedOptionId,
          ),
        );

        expect(capturedBody!['shipping_option_id'], equals(selectedOptionId));
      },
    );

    test(
      'quote mode: no shipping_option_id when shippingQuoteId is set',
      () async {
        Map<String, dynamic>? capturedBody;
        final ds = _FakeDatasource()
          ..pricingPreviewCallback = (body) {
            capturedBody = body;
            return {
              'token': 'tok-3',
              'expires_at': '2026-12-31T23:59:59Z',
              'pricing_snapshot': {
                'subtotal': 10000,
                'shipping_total': 5000,
                'total_payable_amount': 15000,
              },
            };
          };
        final repo = OrderRepositoryImpl(ds);

        await repo.previewOrder(
          const PreviewOrderParams(
            productId: '11111111-1111-1111-1111-111111111111',
            sourceType: 'for_sale',
            sourceId: '22222222-2222-2222-2222-222222222222',
            quantity: 1,
            addressId: '44444444-4444-4444-4444-444444444444',
            shippingQuoteId: 'quote-abc',
          ),
        );

        expect(capturedBody!['shipping_quote_id'], 'quote-abc');
        expect(capturedBody!.containsKey('shipping_option_id'), isFalse);
        expect(capturedBody!.containsKey('shipping_setup_id'), isFalse);
      },
    );

    test(
      'negative stale-key guard: no live preview request emits shipping_setup_id',
      () async {
        Map<String, dynamic>? capturedBody;
        final ds = _FakeDatasource()
          ..pricingPreviewCallback = (body) {
            capturedBody = body;
            return {
              'token': 'tok-4',
              'expires_at': '2026-12-31T23:59:59Z',
              'pricing_snapshot': {
                'subtotal': 10000,
                'shipping_total': 0,
                'total_payable_amount': 10000,
              },
            };
          };
        final repo = OrderRepositoryImpl(ds);

        // With standard shipping option
        await repo.previewOrder(
          const PreviewOrderParams(
            productId: '11111111-1111-1111-1111-111111111111',
            sourceType: 'for_sale',
            sourceId: '22222222-2222-2222-2222-222222222222',
            quantity: 1,
            addressId: '44444444-4444-4444-4444-444444444444',
            shippingSetupId: 'opt-111',
          ),
        );
        expect(capturedBody!.containsKey('shipping_setup_id'), isFalse);

        // With no shipping
        await repo.previewOrder(
          const PreviewOrderParams(
            productId: '11111111-1111-1111-1111-111111111111',
            sourceType: 'for_sale',
            sourceId: '22222222-2222-2222-2222-222222222222',
            quantity: 1,
            addressId: '44444444-4444-4444-4444-444444444444',
          ),
        );
        expect(capturedBody!.containsKey('shipping_setup_id'), isFalse);
      },
    );

    test(
      'FIN-R01E-D: preview payable comes from the single canonical total_payable_amount key',
      () async {
        final ds = _FakeDatasource()
          ..pricingPreviewCallback = (_) => {
            'token': 'tok-canonical',
            'expires_at': '2026-12-31T23:59:59Z',
            'pricing_snapshot': {
              'subtotal': 100000,
              'shipping_total': 10000,
              'discount_amount': 15000,
              // canonical pricing-preview payable key (escrow + service fee)
              'total_payable_amount': 95000,
              // persisted ORDER column name — MUST NOT be honored as a fallback
              'buyer_funded_base_amount': 999999,
            },
          };
        final repo = OrderRepositoryImpl(ds);

        final result = await repo.previewOrder(
          const PreviewOrderParams(
            productId: '11111111-1111-1111-1111-111111111111',
            sourceType: 'for_sale',
            sourceId: '22222222-2222-2222-2222-222222222222',
            quantity: 1,
            addressId: '44444444-4444-4444-4444-444444444444',
          ),
        );

        expect(result.isSuccess, isTrue);
        // Canonical payable: no `total` compatibility alias may exist.
        expect(result.data!.pricing.totalPayableAmount, 95000);
      },
    );
  });

  group('Canonical GET /orders/:id payload mapping', () {
    test('maps shipping_address snapshot, items[] and shipping proof', () async {
      final ds = _FakeDatasource()
        ..getOrderPayload = {
          'id': 'o-1',
          'order_number': 'ORD-1',
          'buyer_id': 'b1',
          'seller_id': 's1',
          'quantity': 1,
          'source_type': 'auction',
          'source_id': 'auction-1',
          'status': 'shipped',
          'subtotal': 100000,
          'shipping_total': 10000,
          'commission_amount': 5000,
          'service_fee_amount': 2000,
          'buyer_funded_base_amount': 110000,
          'total_payable_amount': 112000,
          // Canonical vocabulary: the backend normalises a settled payment row
          // (raw "settlement") to "paid" before exposing payment_status.
          'payment_status': 'paid',
          // Contacts are TOP-LEVEL order fields (orders.recipient_name /
          // recipient_phone), never part of the address snapshot.
          'recipient_name': 'Budi',
          'recipient_phone': '0812345678',
          'tracking_number': 'RESI-123',
          'proof_type': 'phone',
          'shipping_note': 'diantar malam ini',
          'completed_at': 1767225600,
          'items': [
            {
              'id': 'i-1',
              'product_id': 'p-1',
              'name': 'Koi Kohaku 30cm',
              'unit_price_snapshot': 100000,
              'quantity': 1,
              'variety': 'Kohaku',
              'size_cm': 30,
              'inventory_model': 'unique',
            },
          ],
          'shipping_address': {
            // Location-only snapshot: no recipient/phone here.
            'street_address': 'Jl. Mawar No. 1',
            'province_name': 'Jawa Barat',
            'city_name': 'Bandung',
            'district_name': 'Coblong',
            'postal_code': '40132',
            'latitude': -6.9,
            'longitude': 107.6,
          },
        };
      final repo = OrderRepositoryImpl(ds);

      final result = await repo.getOrderById('o-1');
      expect(result.isSuccess, isTrue);
      final order = result.data!;

      // Canonical money — read directly from the persisted fields.
      expect(order.pricing.subtotal, 100000);
      expect(order.pricing.shippingCost, 10000);
      expect(order.pricing.commissionAmount, 5000);
      expect(order.pricing.serviceFeeAmount, 2000);
      expect(order.pricing.buyerFundedBaseAmount, 110000);
      expect(order.pricing.totalPayableAmount, 112000);

      // Canonical address snapshot: orders.address_snapshot → shipping_address.
      expect(order.shippingInfo.recipientName, 'Budi');
      expect(order.shippingInfo.phone, '0812345678');
      expect(order.shippingInfo.address, 'Jl. Mawar No. 1');
      expect(order.shippingInfo.cityName, 'Bandung');
      expect(order.shippingInfo.provinceName, 'Jawa Barat');
      expect(order.shippingInfo.districtName, 'Coblong');
      expect(order.shippingInfo.postalCode, '40132');
      expect(order.shippingInfo.latitude, -6.9);

      // Canonical line items — backend `items[]`.
      expect(order.items.single.name, 'Koi Kohaku 30cm');
      expect(order.items.single.productId, 'p-1');
      expect(order.items.single.price, 100000);
      expect(order.items.single.quantity, 1);
      expect(order.items.single.variety, 'Kohaku');
      expect(order.items.single.sizeCm, 30);
      expect(order.items.single.inventoryModel, ForSaleInventoryModel.unique);
      expect(
        order.source,
        OrderSource.auction,
        reason: 'source_type is authority; never hardcoded to for_sale',
      );

      // Shipping proof: tracking_number + proof_type → UI reference vocabulary.
      expect(order.shippingInfo.trackingNumber, 'RESI-123');
      expect(order.shippingInfo.referenceType, 'phone');
      expect(order.shippingInfo.shippingNote, 'diantar malam ini');

      // Canonical completion timestamp.
      expect(order.completedAt, isNotNull);
    });

    test(
      'unknown/missing source_type fails loudly instead of defaulting to for_sale',
      () {
        expect(
          () => OrderSourceExtension.fromJson('negotiation'),
          throwsA(isA<FormatException>()),
        );
        expect(
          () => OrderSourceExtension.fromJson(null),
          throwsA(isA<FormatException>()),
        );
      },
    );
  });
}
