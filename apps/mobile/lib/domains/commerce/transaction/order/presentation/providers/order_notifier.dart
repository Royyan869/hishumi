import 'package:hishumi/core/common/result.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';
import '../../domain/domain.dart';
import '../../data/order_providers.dart';
import 'order_state.dart';

part 'order_notifier.g.dart';

@riverpod
class OrderNotifier extends _$OrderNotifier {
  @override
  OrderState build() {
    return const OrderInitial();
  }

  // Lazy initialization - repository is fetched when methods are called
  OrderRepository get _orderRepository => ref.read(orderRepositoryProvider);

  Future<void> getOrderById(String orderId) async {
    state = const OrderLoading();
    final result = await _orderRepository.getOrderById(orderId);
    result.fold((e) => state = OrderError(e), (o) => state = OrderLoaded(o));
  }

  Future<void> getBuyerOrders({
    required String buyerId,
    OrderStatus? status,
    int page = 1,
    int limit = 20,
  }) async {
    state = OrderListLoading(buyerId);
    final result = await _orderRepository.getBuyerOrders(
      GetOrdersParams(
        userId: buyerId,
        status: status,
        page: page,
        limit: limit,
      ),
    );
    result.fold(
      (e) => state = OrderError(e),
      (o) => state = OrderListLoaded(o, hasMore: o.length >= limit),
    );
  }

  Future<void> getSellerOrders({
    required String sellerId,
    OrderStatus? status,
    int page = 1,
    int limit = 20,
  }) async {
    state = const OrderLoading();
    final result = await _orderRepository.getSellerOrders(
      GetOrdersParams(
        userId: sellerId,
        status: status,
        page: page,
        limit: limit,
      ),
    );
    result.fold(
      (e) => state = OrderError(e),
      (o) => state = OrderListLoaded(o, hasMore: o.length >= limit),
    );
  }

  /// Seller: ship order with proof.
  ///
  /// Returns the repository result directly. The shipment outcome is the
  /// backend's mutation result — never a post-await presentation-state write
  /// that could throw after the backend committed. Callers own success/failure
  /// feedback and the post-success refresh.
  Future<Result<void>> shipOrder(
    String orderId,
    String shippingReference, {
    String? referenceType,
    String? note,
  }) {
    return _orderRepository.markAsShipped(
      MarkAsShippedParams(
        orderId: orderId,
        shippingReference: shippingReference,
        referenceType: referenceType,
        note: note,
      ),
    );
  }

  /// Buyer "Terima Barang" (POST /orders/:id/complete).
  ///
  /// Returns the repository result directly. The completion outcome is the
  /// backend's mutation result — never a post-await presentation-state write
  /// that could throw after the backend committed (this provider is
  /// autoDispose and the confirm flow has no listener, so a post-await
  /// `state = ...` throws and used to turn a confirmed receipt into a false
  /// failure). Callers own success/failure feedback and the post-success
  /// refresh.
  Future<Result<void>> confirmDelivery(String orderId) {
    return _orderRepository.markAsDelivered(orderId);
  }

  /// Buyer cancel (POST /orders/:id/cancel).
  ///
  /// Returns the repository mutation result VERBATIM. A rejected mutation
  /// (already shipped, invalid transition, not eligible for overdue cancel,
  /// ...) stays an error result — callers must not report success from an
  /// unchecked future. [reason] is the buyer's OPTIONAL free text (owner
  /// canonical 3C-2): null/empty stores SQL NULL — there is no fabricated
  /// fallback.
  ///
  /// No presentation state is written after the await: `orderProvider` is
  /// autoDispose and the cancel flow has no listener, so a post-await
  /// `state = ...` throws once the HTTP round-trip crosses a frame — which
  /// used to reclassify a COMMITTED cancellation as a failure. Callers own
  /// success/failure feedback and the post-mutation refresh.
  Future<Result<void>> cancelOrder(String orderId, String? reason) {
    return _orderRepository.cancelOrder(
      orderId,
      CancelOrderParams(reason: reason),
    );
  }

  /// Extend order confirmation deadline (Decision V2 action,
  /// POST /orders/:id/extend-confirmation).
  ///
  /// Returns the repository mutation result VERBATIM. A rejected mutation
  /// (extension window not open, invalid transition, ...) stays an error
  /// result — callers must not report success from an unchecked future.
  ///
  /// No presentation state is written after the await: `orderProvider` is
  /// autoDispose and the extend flow has no listener, so a post-await
  /// `state = ...` throws once the HTTP round-trip crosses a frame — which
  /// used to reclassify a COMMITTED extension as a failure. Callers own
  /// success/failure feedback and the post-mutation refresh.
  Future<Result<void>> extendOrderConfirmation(String orderId) {
    return _orderRepository.extendOrderConfirmation(orderId);
  }
}
