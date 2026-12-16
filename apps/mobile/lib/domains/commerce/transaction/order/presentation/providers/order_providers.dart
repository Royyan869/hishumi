import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/order_providers.dart';

// =============================================================================
// ORDER READ AUTHORITY
// =============================================================================
// Backend REST is the single authority for order state. Every order read is an
// autoDispose provider: mounting a screen performs one canonical read, and the
// cached value is discarded when the last listener leaves, so re-entering a
// screen can never render a value the backend has already moved past.
//
// Realtime frames (`order.paid` / `order.shipped` / `order.completed`) and
// reconnect/resume recovery are ACCELERATORS: they invalidate these same reads
// through [reconcileOrderState]. They are never the only path to freshness.
// No polling exists; a mutation must invalidate the reads it contradicts.
// =============================================================================

// =============================================================================
// ORDER LIST SCREEN PROVIDERS
// =============================================================================

/// Provider for watching seller orders.
/// Uses named parameters to match existing code in order_list_screen.dart.
final _watchSellerOrdersProviderFamily = StreamProvider.autoDispose
    .family<List<Order>, ({String sellerId, OrderStatus? status})>((
      ref,
      params,
    ) {
      final repository = ref.watch(orderRepositoryProvider);
      return repository.watchSellerOrders(
        WatchOrdersParams(userId: params.sellerId, status: params.status),
      );
    });

/// Proxy function for watchSellerOrdersProvider with named parameters
StreamProvider<List<Order>> watchSellerOrdersProvider({
  required String sellerId,
  OrderStatus? status,
}) {
  return _watchSellerOrdersProviderFamily((sellerId: sellerId, status: status));
}

/// Provider for watching buyer orders.
/// Uses named parameters to match existing code in order_list_screen.dart.
final _watchBuyerOrdersProviderFamily = StreamProvider.autoDispose
    .family<List<Order>, ({String buyerId, OrderStatus? status})>((
      ref,
      params,
    ) {
      final repository = ref.watch(orderRepositoryProvider);
      return repository.watchBuyerOrders(
        WatchOrdersParams(userId: params.buyerId, status: params.status),
      );
    });

/// Proxy function for watchBuyerOrdersProvider with named parameters
StreamProvider<List<Order>> watchBuyerOrdersProvider({
  required String buyerId,
  OrderStatus? status,
}) {
  return _watchBuyerOrdersProviderFamily((buyerId: buyerId, status: status));
}

/// One-shot recent seller orders provider for dashboard summary cards.
///
/// Uses the same canonical seller orders endpoint but resolves once so the
/// dashboard section can render loading, empty, error, or data without getting
/// stuck behind the polling stream lifecycle.
final recentSellerOrdersProvider = FutureProvider.autoDispose
    .family<List<Order>, String>((ref, sellerId) async {
      final repository = ref.watch(orderRepositoryProvider);
      final result = await repository.getSellerOrders(
        GetOrdersParams(userId: sellerId, limit: 3),
      );

      if (result.isError) {
        throw Exception(result.error ?? 'Failed to load recent orders');
      }

      return result.data ?? <Order>[];
    });

/// Provider for a single order — the ONE detail read authority.
///
/// `autoDispose` is the freshness contract: the value is discarded when the
/// last listener leaves, so opening (or re-opening) Order Detail always reads
/// the backend once instead of re-rendering a cached decision. Realtime and
/// resume recovery invalidate this same provider.
final watchOrderProvider = StreamProvider.autoDispose.family<Order, String>((
  ref,
  orderId,
) {
  final repository = ref.watch(orderRepositoryProvider);
  return repository.watchOrder(orderId);
});

/// Canonical order invalidation — the ONE freshness entry point.
///
/// Fire it at every boundary that can contradict what a surface is showing:
///   - realtime `order.paid` / `order.shipped` / `order.completed`
///     (accelerator: may be missed when no socket is connected);
///   - reconnect / app-resume recovery;
///   - the completion of a mutation (create order, payment result, ship,
///     complete, cancel, extend, rate).
///
/// [orderId] scopes a single-order event to that detail surface; omit it to
/// refresh whichever order surfaces are mounted. Only providers with a live
/// listener re-read immediately — autoDispose surfaces read on next mount.
///
/// The invalidated surface set is restated for each Ref flavour because
/// Riverpod does not export a common `ProviderOrFamily` type that a shared
/// callback could accept. Keep the two bodies identical.
void reconcileOrderState(Ref ref, {String? orderId}) {
  if (orderId != null) {
    ref.invalidate(watchOrderProvider(orderId));
  } else {
    ref.invalidate(watchOrderProvider);
  }
  // Both role families are invalidated; only the mounted role surface issues
  // a request. A mismatch can never mutate the other role's state because no
  // provider there is listening.
  ref.invalidate(_watchBuyerOrdersProviderFamily);
  ref.invalidate(_watchSellerOrdersProviderFamily);
  ref.invalidate(recentSellerOrdersProvider);
}

/// Widget-facing entry point for the same invalidation contract. Screens and
/// handlers use this so the freshness rule lives in exactly one place.
void reconcileOrderStateFromWidget(WidgetRef ref, {String? orderId}) {
  if (orderId != null) {
    ref.invalidate(watchOrderProvider(orderId));
  } else {
    ref.invalidate(watchOrderProvider);
  }
  ref.invalidate(_watchBuyerOrdersProviderFamily);
  ref.invalidate(_watchSellerOrdersProviderFamily);
  ref.invalidate(recentSellerOrdersProvider);
}

// =============================================================================
// ORDER PREVIEW PROVIDER
// =============================================================================

/// Provider for previewing order pricing before order creation.
///
/// This provider calls the canonical pricing preview boundary
/// (`POST /pricing/preview`) to get backend-calculated pricing. The pricing from
/// this provider must be used for checkout validation instead of
/// `forSale.price`.
///
/// RETRY IS DELIBERATELY DISABLED.
///
/// Riverpod retries a failed FutureProvider automatically (exponential backoff,
/// up to ~10 attempts). While that retry loop runs, the provider stays in a
/// retrying loading state and `provider.future` NEVER completes, so a checkout
/// screen awaiting it cannot tell a failure from a slow network: the buyer sees
/// an endless spinner instead of an actionable error. Silent retries would also
/// mint a fresh pricing token on every attempt, so the screen that owns the
/// refresh affordance must be the only authority that retries. With retry
/// disabled a failure settles into a deterministic AsyncError, the awaited
/// future throws, and checkout reports the failure truthfully.
final orderPreviewProvider =
    FutureProvider.family<PreviewOrderResult, PreviewOrderParams>((
      ref,
      params,
    ) async {
      final repository = ref.watch(orderRepositoryProvider);
      final result = await repository.previewOrder(params);

      if (result.isError || result.data == null) {
        throw Exception(result.error ?? 'Failed to preview order');
      }

      return result.data!;
    }, retry: (retryCount, error) => null);
