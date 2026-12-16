import '../models/api/order_api_models.dart'
    show
        OrderApiResponse,
        OrderListApiResponse,
        OrderFilterParams,
        CheckDeliveryApiResponse,
        CheckDeliveryApiRequest;
import '../../domain/entities/order_params.dart';

/// Order Remote Datasource Interface
/// Abstract to allow different implementations (API, Mock, etc.)
abstract class OrderRemoteDatasource {
  Future<OrderApiResponse> getOrder(String orderId);
  Future<OrderListApiResponse> listMyOrders({OrderFilterParams? params});
  Future<OrderListApiResponse> listSellerOrders({OrderFilterParams? params});
  Future<OrderApiResponse> shipOrder(
    String orderId,
    MarkAsShippedParams params,
  );
  Future<OrderApiResponse> completeOrder(String orderId);
  Future<OrderApiResponse> cancelOrder(
    String orderId, {
    Map<String, dynamic>? body,
  });
  Future<CheckDeliveryApiResponse> checkDelivery(
    CheckDeliveryApiRequest request,
  );

  // ========================================
  // Canonical Resolution Case Operations
  // ========================================

  /// POST /orders/{id}/resolution-case
  Future<Map<String, dynamic>> createResolutionCase(
    String orderId, {
    required String reasonCode,
    String? description,
    List<String>? evidenceUrls,
  });

  /// POST /resolution-cases/{id}/seller-response
  Future<Map<String, dynamic>> respondResolutionCase(
    String caseId, {
    required String decision,
    String? refundType,
    String? notes,
    List<String>? evidenceUrls,
  });

  // ========================================
  // Order Action Operations (Decision V2)
  // ========================================

  /// Extend order confirmation deadline (buyer action)
  /// POST /orders/{id}/extend-confirmation
  /// Requires Idempotency-Key header
  Future<void> extendOrderConfirmation(String orderId);

  // ========================================
  // Pricing Preview Operations
  // ========================================

  /// Generate pricing preview and token via POST /pricing/preview
  /// Returns raw response map: { token, expires_at, pricing_snapshot: {...} }
  Future<Map<String, dynamic>> fetchPricingPreview(Map<String, dynamic> body);

  /// Read-only Buy KYC preflight via POST /orders/purchase-preflight.
  /// Returns raw response map: { kyc_required, decision }.
  Future<Map<String, dynamic>> purchasePreflight(Map<String, dynamic> body);
}
