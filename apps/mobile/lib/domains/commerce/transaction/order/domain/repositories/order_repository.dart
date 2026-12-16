/// Order Repository Interface
library;

import 'package:hishumi/core/common/result.dart';
import '../domain.dart';

abstract class OrderRepository {
  // Order Preview Operations
  Future<Result<PreviewOrderResult>> previewOrder(PreviewOrderParams params);

  /// Read-only Buy KYC preflight for the first transaction CTA.
  ///
  /// The backend is the sole eligibility authority: no price, threshold, or
  /// lifetime accumulation is computed on the client.
  Future<Result<PurchasePreflightResult>> purchasePreflight(
    PurchasePreflightParams params,
  );

  // Order CRUD Operations
  Future<Result<Order>> getOrderById(String orderId);
  Future<Result<List<Order>>> getBuyerOrders(GetOrdersParams params);
  Future<Result<List<Order>>> getSellerOrders(GetOrdersParams params);

  // Order Status Operations
  //
  // cancelOrder is MUTATION-ONLY (POST /orders/:id/cancel): success reflects
  // the POST outcome alone and is never coupled to a follow-up detail
  // refresh. The CancelOrderParams reason is collected by the UI; persisting
  // it is a separate, not-yet-implemented backend capability.
  Future<Result<void>> cancelOrder(String orderId, CancelOrderParams params);

  // Ship + complete actions.
  //
  // These are the canonical repository entry points for the backend
  // POST /orders/:id/ship and POST /orders/:id/complete contracts.
  // Buyer "Terima Barang" and seller "Kirim" flow through these.
  //
  // Both are MUTATION-ONLY: success reflects the POST outcome alone and is
  // never coupled to a follow-up detail refresh. Callers refresh through the
  // watch/refresh-trigger providers after a confirmed success.
  Future<Result<void>> markAsShipped(MarkAsShippedParams params);
  Future<Result<void>> markAsDelivered(String orderId);

  // ========================================
  // Order Action Operations (Decision V2)
  // ========================================

  /// Extend order confirmation deadline (buyer action from Decision V2 contract)
  /// POST /orders/{id}/extend-confirmation
  Future<Result<void>> extendOrderConfirmation(String orderId);

  // One-shot read streams. Realtime invalidation re-creates them through the
  // canonical provider refresh triggers; they never poll.
  Stream<Order> watchOrder(String orderId);
  Stream<List<Order>> watchBuyerOrders(WatchOrdersParams params);
  Stream<List<Order>> watchSellerOrders(WatchOrdersParams params);
}
