import 'package:hishumi/core/api/api_failure.dart';
import 'package:dio/dio.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';

import '../models/api/order_api_models.dart'
    show
        OrderApiResponse,
        OrderListApiResponse,
        OrderFilterParams,
        CheckDeliveryApiResponse,
        CheckDeliveryApiRequest;
import 'order_remote_datasource.dart';
import '../../domain/entities/order_params.dart';

class OrderApiException implements Exception {
  final String message;
  final String? code;
  final Map<String, dynamic>? details;

  const OrderApiException(this.message, {this.code, this.details});

  @override
  String toString() => code == null ? message : '[$code] $message';
}

/// Order API Datasource Implementation
///
/// Implements OrderRemoteDatasource interface
/// Returns DTOs directly, throws Exception on error
class OrderApiDatasourceImpl implements OrderRemoteDatasource {
  final ApiClient _apiClient;
  final ILoggerService? _logger;

  OrderApiDatasourceImpl(this._apiClient, {ILoggerService? logger})
    : _logger = logger;

  // Helper: Execute request and return data or throw
  Future<T> _executeRequest<T>(
    Future<Response<dynamic>> Function() request, {
    required T Function(dynamic data) parser,
  }) async {
    try {
      final response = await request();
      final data = response.data;

      if (data is Map<String, dynamic>) {
        // Handle standard API response with success field
        if (data['success'] == false && data['error'] != null) {
          final error = data['error'] as Map<String, dynamic>?;
          final detailsRaw = error?['details'];
          throw OrderApiException(
            error?['message']?.toString() ?? ApiFailure.unknown.name,
            code: error?['code']?.toString(),
            details: detailsRaw is Map<String, dynamic> ? detailsRaw : null,
          );
        }

        // Parse the data field if available, otherwise use entire response
        final parsedData = data['data'] ?? data;
        return parser(parsedData);
      }

      // Direct data (not wrapped in standard format)
      return parser(data);
    } on DioException catch (e) {
      final exception = _apiClient.extractException(e);
      _logger?.error(
        'API request failed: ${exception.message}',
        extra: {'code': exception.code, 'statusCode': exception.statusCode},
      );
      throw OrderApiException(
        exception.message,
        code: exception.code,
        details: exception.details is Map<String, dynamic>
            ? exception.details as Map<String, dynamic>
            : null,
      );
    } catch (e, stackTrace) {
      _logger?.error('Unexpected error: $e', stackTrace: stackTrace);
      if (e is OrderApiException) rethrow;
      throw OrderApiException(e.toString());
    }
  }

  // ========================================
  // Order CRUD Operations
  // ========================================

  @override
  Future<OrderApiResponse> getOrder(String orderId) async {
    return _executeRequest(
      () => _apiClient.get('/orders/$orderId'),
      parser: (data) => OrderApiResponse.fromJson(data as Map<String, dynamic>),
    );
  }

  @override
  Future<OrderListApiResponse> listMyOrders({OrderFilterParams? params}) async {
    final query = <String, dynamic>{
      'role': 'buyer',
      'limit': params?.pageSize ?? 20,
    };
    if (params?.status != null) {
      query['status'] = params!.toQueryParams()['status'];
    }
    return _executeRequest(
      () => _apiClient.get('/orders', queryParameters: query),
      parser: (data) => _parseOrderListResponse(data),
    );
  }

  @override
  Future<OrderListApiResponse> listSellerOrders({
    OrderFilterParams? params,
  }) async {
    final query = <String, dynamic>{
      'role': 'seller',
      'limit': params?.pageSize ?? 20,
    };
    if (params?.status != null) {
      query['status'] = params!.toQueryParams()['status'];
    }
    return _executeRequest(
      () => _apiClient.get('/orders', queryParameters: query),
      parser: (data) => _parseOrderListResponse(data),
    );
  }

  OrderListApiResponse _parseOrderListResponse(dynamic data) {
    if (data is Map<String, dynamic>) {
      return OrderListApiResponse.fromJson(data);
    }
    if (data is List) {
      return OrderListApiResponse.fromJson({'orders': data});
    }
    return OrderListApiResponse.fromJson({'orders': const []});
  }

  // ========================================
  // Order Lifecycle Operations
  // ========================================

  @override
  Future<OrderApiResponse> shipOrder(
    String orderId,
    MarkAsShippedParams params,
  ) async {
    final idempotencyKey =
        '${orderId}_ship_${DateTime.now().millisecondsSinceEpoch}';
    return _executeRequest(
      () => _apiClient.post(
        '/orders/$orderId/ship',
        data: params.toJson(),
        options: Options(headers: {'Idempotency-Key': idempotencyKey}),
      ),
      parser: (_) => OrderApiResponse.fromJson({'id': orderId}),
    );
  }

  @override
  Future<OrderApiResponse> completeOrder(String orderId) async {
    final idempotencyKey =
        '${orderId}_complete_${DateTime.now().millisecondsSinceEpoch}';
    return _executeRequest(
      () => _apiClient.post(
        '/orders/$orderId/complete',
        options: Options(headers: {'Idempotency-Key': idempotencyKey}),
      ),
      parser: (_) => OrderApiResponse.fromJson({'id': orderId}),
    );
  }

  @override
  Future<OrderApiResponse> cancelOrder(
    String orderId, {
    Map<String, dynamic>? body,
  }) async {
    final idempotencyKey =
        '${orderId}_cancel_${DateTime.now().millisecondsSinceEpoch}';
    return _executeRequest(
      () => _apiClient.post(
        '/orders/$orderId/cancel',
        data: body,
        options: Options(headers: {'Idempotency-Key': idempotencyKey}),
      ),
      parser: (_) => OrderApiResponse.fromJson({'id': orderId}),
    );
  }

  // ========================================
  // Shipping Operations
  // ========================================

  @override
  Future<CheckDeliveryApiResponse> checkDelivery(
    CheckDeliveryApiRequest request,
  ) async {
    return _executeRequest(
      () => _apiClient.post('/shipping/check', data: request.toJson()),
      parser: (data) =>
          CheckDeliveryApiResponse.fromJson(data as Map<String, dynamic>),
    );
  }

  // ========================================
  // Canonical Resolution Case Operations
  // ========================================

  @override
  Future<Map<String, dynamic>> createResolutionCase(
    String orderId, {
    required String reasonCode,
    String? description,
    List<String>? evidenceUrls,
  }) async {
    final idempotencyKey =
        '${orderId}_resolution_${DateTime.now().millisecondsSinceEpoch}';
    return _executeRequest(
      () => _apiClient.post(
        '/orders/$orderId/resolution-case',
        data: {
          'reason_code': reasonCode,
          if (description != null && description.isNotEmpty)
            'description': description,
          if (evidenceUrls != null && evidenceUrls.isNotEmpty)
            'evidence_urls': evidenceUrls,
        },
        options: Options(headers: {'Idempotency-Key': idempotencyKey}),
      ),
      parser: (data) => data as Map<String, dynamic>,
    );
  }

  @override
  Future<Map<String, dynamic>> respondResolutionCase(
    String caseId, {
    required String decision,
    String? refundType,
    String? notes,
    List<String>? evidenceUrls,
  }) async {
    return _executeRequest(
      () => _apiClient.post(
        '/resolution-cases/$caseId/seller-response',
        data: {
          'decision': decision,
          if (refundType != null && refundType.isNotEmpty)
            'refund_type': refundType,
          if (notes != null && notes.isNotEmpty) 'notes': notes,
          if (evidenceUrls != null && evidenceUrls.isNotEmpty)
            'evidence_urls': evidenceUrls,
        },
      ),
      parser: (data) => data as Map<String, dynamic>,
    );
  }

  // ========================================
  // Pricing Preview Operations
  // ========================================

  @override
  Future<Map<String, dynamic>> fetchPricingPreview(
    Map<String, dynamic> body,
  ) async {
    return _executeRequest(
      () => _apiClient.post('/pricing/preview', data: body),
      parser: (data) => data as Map<String, dynamic>,
    );
  }

  @override
  Future<Map<String, dynamic>> purchasePreflight(
    Map<String, dynamic> body,
  ) async {
    return _executeRequest(
      () => _apiClient.post('/orders/purchase-preflight', data: body),
      parser: (data) => data as Map<String, dynamic>,
    );
  }

  // ========================================
  // Order Action Operations (Decision V2)
  // ========================================

  @override
  Future<void> extendOrderConfirmation(String orderId) async {
    // Generate idempotency key for this request
    final idempotencyKey =
        '${orderId}_${DateTime.now().millisecondsSinceEpoch}';

    try {
      await _apiClient.post(
        '/orders/$orderId/extend-confirmation',
        options: Options(headers: {'Idempotency-Key': idempotencyKey}),
      );
    } on DioException catch (e) {
      final exception = _apiClient.extractException(e);
      _logger?.error(
        'Failed to extend order confirmation: ${exception.message}',
        extra: {'code': exception.code, 'statusCode': exception.statusCode},
      );
      throw Exception(exception.message);
    } catch (e, stackTrace) {
      _logger?.error(
        'Unexpected error extending confirmation: $e',
        stackTrace: stackTrace,
      );
      throw Exception(e.toString());
    }
  }
}
