import 'package:hishumi/core/api/api_failure.dart';
import 'dart:async';

import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';

import '../domain/domain.dart';
import 'mappers/order_mapper.dart';
import 'models/api/order_api_models.dart';
import 'remote/order_api_datasource_impl.dart';
import 'remote/order_remote_datasource.dart';

/// Order Repository Implementation
///
/// API-based implementation of OrderRepository interface.
///
/// Reads are ONE-SHOT. Realtime convergence is driven by the app-root
/// RealtimeCoordinator (`order.paid` / `order.shipped` / `order.completed` →
/// provider invalidation), never by a repository polling loop.
class OrderRepositoryImpl implements OrderRepository {
  final OrderRemoteDatasource _datasource;
  final ILoggerService? _logger;

  OrderRepositoryImpl(this._datasource, {ILoggerService? logger})
    : _logger = logger;

  Result<T> _mapError<T>(Object e) {
    if (e is OrderApiException) {
      return Result.error(e.message, code: e.code, details: e.details);
    }
    return Result.error(e.toString());
  }

  // ========================================
  // Order Preview Operations
  // ========================================

  @override
  Future<Result<PreviewOrderResult>> previewOrder(
    PreviewOrderParams params,
  ) async {
    try {
      final body = <String, dynamic>{
        'product_id': params.productId ?? '',
        'source_type': params.sourceType,
        'source_id': params.sourceId,
        'quantity': params.quantity,
        if (params.addressId != null) 'address_id': params.addressId,
        if (params.shippingSetupId != null)
          'shipping_option_id': params.shippingSetupId,
        if (params.shippingQuoteId != null)
          'shipping_quote_id': params.shippingQuoteId,
        // Conversation scope for a manual shipping quote. Required by the
        // backend whenever shipping_quote_id is present.
        if (params.chatId != null) 'chat_id': params.chatId,
        if (params.negotiationId != null)
          'negotiation_id': params.negotiationId,
        if (params.discountCode != null) 'discount_code': params.discountCode,
      };
      final data = await _datasource.fetchPricingPreview(body);
      final snapshot = data['pricing_snapshot'] as Map<String, dynamic>? ?? {};
      final shippingQuoteJson = data['shipping_quote'];
      final shippingQuote = shippingQuoteJson is Map<String, dynamic>
          ? ShippingQuoteInfo.fromJson(shippingQuoteJson)
          : null;
      // The token is the authority for the shipping mode; the request param is
      // only an input. Never derive "quote" from widget state alone.
      final shippingMode =
          snapshot['shipping_mode']?.toString() ??
          (shippingQuote != null ? 'quote' : 'standard');
      return Result.success(
        PreviewOrderResult(
          pricing: OrderPricing(
            subtotal: (snapshot['subtotal'] as num?)?.toDouble() ?? 0.0,
            shippingCost:
                (snapshot['shipping_total'] as num?)?.toDouble() ?? 0.0,
            serviceFeeAmount:
                (snapshot['service_fee_amount'] as num?)?.toDouble() ?? 0.0,
            totalPayableAmount:
                (snapshot['total_payable_amount'] as num?)?.toDouble() ?? 0.0,
            discountAmount:
                (snapshot['discount_amount'] as num?)?.toDouble() ?? 0.0,
            discountedProductAmount:
                (snapshot['discounted_product_amount'] as num?)?.toDouble() ??
                0.0,
          ),
          pricingToken: data['token'] as String?,
          expiresAt: data['expires_at'] != null
              ? DateTime.tryParse(data['expires_at'] as String)
              : null,
          shippingMode: shippingMode,
          shippingQuote: shippingQuote,
        ),
      );
    } catch (e) {
      return _mapError(e);
    }
  }

  @override
  Future<Result<PurchasePreflightResult>> purchasePreflight(
    PurchasePreflightParams params,
  ) async {
    try {
      final data = await _datasource.purchasePreflight(params.toJson());
      return Result.success(PurchasePreflightResult.fromJson(data));
    } catch (e) {
      return _mapError(e);
    }
  }

  // ========================================
  // Order CRUD Operations
  // ========================================

  @override
  Future<Result<Order>> getOrderById(String orderId) async {
    try {
      final result = await _datasource.getOrder(orderId);
      return Result.success(OrderMapper.toOrder(result));
    } catch (e) {
      return _mapError(e);
    }
  }

  @override
  Future<Result<List<Order>>> getBuyerOrders(GetOrdersParams params) async {
    try {
      final queryParams = OrderFilterParams(
        status: params.status,
        pageSize: params.limit ?? 20,
      );

      final result = await _datasource.listMyOrders(params: queryParams);
      return Result.success(OrderMapper.toOrderList(result.data));
    } catch (e) {
      return _mapError(e);
    }
  }

  @override
  Future<Result<List<Order>>> getSellerOrders(GetOrdersParams params) async {
    try {
      final queryParams = OrderFilterParams(
        status: params.status,
        pageSize: params.limit ?? 20,
      );

      final result = await _datasource.listSellerOrders(params: queryParams);
      return Result.success(OrderMapper.toOrderList(result.data));
    } catch (e) {
      return _mapError(e);
    }
  }

  // ========================================
  // Order Status Operations
  // ========================================

  @override
  Future<Result<void>> cancelOrder(
    String orderId,
    CancelOrderParams params,
  ) async {
    try {
      await _datasource.cancelOrder(orderId, body: params.toJson());
      return Result.success(null);
    } catch (e) {
      return _mapError(e);
    }
  }

  @override
  Future<Result<void>> markAsShipped(MarkAsShippedParams params) async {
    try {
      await _datasource.shipOrder(params.orderId, params);
      return Result.success(null);
    } catch (e) {
      return _mapError(e);
    }
  }

  @override
  Future<Result<void>> markAsDelivered(String orderId) async {
    try {
      await _datasource.completeOrder(orderId);
      return Result.success(null);
    } catch (e) {
      return _mapError(e);
    }
  }

  // ========================================
  // Order Action Operations (Decision V2)
  // ========================================

  @override
  Future<Result<void>> extendOrderConfirmation(String orderId) async {
    try {
      await _datasource.extendOrderConfirmation(orderId);
      return Result.success(null);
    } catch (e) {
      _logger?.error('Failed to extend order confirmation: $e');
      return _mapError(e);
    }
  }

  // ========================================
  // One-shot read streams
  //
  // The provider wrapper re-creates these streams only when the canonical
  // order invalidation fires (order.paid, reconnect, resume, explicit
  // refresh). They must NEVER poll.
  // ========================================

  @override
  Stream<Order> watchOrder(String orderId) async* {
    final result = await getOrderById(orderId);
    if (result.isSuccess && result.data != null) {
      yield result.data!;
      return;
    }
    final error = result.error ?? ApiFailure.unknown.name;
    _logger?.warning('Order fetch failed: $error');
    throw Exception(error);
  }

  @override
  Stream<List<Order>> watchBuyerOrders(WatchOrdersParams params) async* {
    final result = await getBuyerOrders(
      GetOrdersParams(userId: params.userId, status: params.status),
    );
    if (result.isSuccess && result.data != null) {
      yield result.data!;
      return;
    }
    final error = result.error ?? ApiFailure.unknown.name;
    _logger?.warning('Buyer orders fetch failed: $error');
    throw Exception(error);
  }

  @override
  Stream<List<Order>> watchSellerOrders(WatchOrdersParams params) async* {
    final result = await getSellerOrders(
      GetOrdersParams(userId: params.userId, status: params.status),
    );
    if (result.isSuccess && result.data != null) {
      yield result.data!;
      return;
    }
    final error = result.error ?? ApiFailure.unknown.name;
    _logger?.warning('Seller orders fetch failed: $error');
    throw Exception(error);
  }
}
