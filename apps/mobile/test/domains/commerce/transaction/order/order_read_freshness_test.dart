// ORDER READ FRESHNESS — CONVERGENCE CONTRACT
//
// Backend REST is the single authority for order state. These tests encode the
// invariant that used to be violated at runtime:
//
//   A surface must never render a cached order the backend has already moved
//   past. Closing a surface discards its read, and any mutation/realtime
//   signal invalidates the SAME read the surface renders.
//
// They exist because the widget tests mock `watchOrderProvider` and therefore
// could never catch a dead-state (buyer paid, detail still says "Bayar
// Sekarang"). These tests exercise the real providers + real repository seam.
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_providers.dart';

const _orderId = 'order-1';
const _buyerId = 'buyer-1';
const _sellerId = 'seller-1';

/// Test seam: exposes the container's own [Ref] so the canonical invalidation
/// function can be driven exactly as the app drives it.
final _refProvider = Provider<Ref>((ref) => ref);

class _FakeOrderRepository implements OrderRepository {
  OrderStatus status = OrderStatus.pending;
  final Map<String, int> detailReads = {};
  int buyerListReads = 0;

  @override
  Stream<Order> watchOrder(String orderId) async* {
    detailReads.update(orderId, (value) => value + 1, ifAbsent: () => 1);
    yield _order(orderId, status: status);
  }

  @override
  Stream<List<Order>> watchBuyerOrders(WatchOrdersParams params) async* {
    buyerListReads++;
    yield <Order>[_order(_orderId, status: status)];
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Order _order(String id, {required OrderStatus status}) => Order(
  id: id,
  buyerId: _buyerId,
  sellerId: _sellerId,
  items: const [],
  status: status,
  source: OrderSource.forSale,
  paymentStatus: status == OrderStatus.pending
      ? PaymentStatus.pending
      : PaymentStatus.paid,
  shippingInfo: const ShippingInfo(
    recipientName: 'Buyer',
    phone: '08123',
    address: 'Address',
    method: ShippingMethod.bus,
    shippingCost: 0,
  ),
  pricing: const OrderPricing(subtotal: 0, shippingCost: 0),
  createdAt: DateTime.utc(2026, 1, 1),
);

ProviderContainer _container(_FakeOrderRepository repository) =>
    ProviderContainer(
      overrides: [orderRepositoryProvider.overrideWithValue(repository)],
    );

void main() {
  group('Order read freshness', () {
    test(
      'Order Detail discards its read on close, so re-entry re-reads backend',
      () async {
        final repository = _FakeOrderRepository();
        final container = _container(repository);
        addTearDown(container.dispose);

        final first = container.listen(watchOrderProvider(_orderId), (_, _) {});
        final initial = await container.read(
          watchOrderProvider(_orderId).future,
        );
        expect(initial.status, OrderStatus.pending);
        expect(repository.detailReads[_orderId], 1);

        // The screen is popped (last listener leaves).
        first.close();
        await container.pump();

        // Backend moves the order without any realtime frame in this test.
        repository.status = OrderStatus.paid;

        final second = container.listen(
          watchOrderProvider(_orderId),
          (_, _) {},
        );
        final reopened = await container.read(
          watchOrderProvider(_orderId).future,
        );

        expect(
          reopened.status,
          OrderStatus.paid,
          reason:
              'a re-opened Order Detail must read the backend, not render the '
              'pre-payment snapshot that produced the dead "Bayar Sekarang" UI',
        );
        expect(repository.detailReads[_orderId], 2);
        second.close();
      },
    );

    test(
      'buyer order list discards its read on close, so re-entry re-reads',
      () async {
        final repository = _FakeOrderRepository();
        final container = _container(repository);
        addTearDown(container.dispose);

        final provider = watchBuyerOrdersProvider(
          buyerId: _buyerId,
          status: null,
        );
        final first = container.listen(provider, (_, _) {});
        final initial = await container.read(provider.future);
        expect(initial.single.status, OrderStatus.pending);
        expect(repository.buyerListReads, 1);

        first.close();
        await container.pump();

        repository.status = OrderStatus.paid;

        final second = container.listen(provider, (_, _) {});
        final reopened = await container.read(provider.future);

        expect(reopened.single.status, OrderStatus.paid);
        expect(repository.buyerListReads, 2);
        second.close();
      },
    );

    test(
      'the canonical invalidation re-reads a mounted detail surface',
      () async {
        final repository = _FakeOrderRepository();
        final container = _container(repository);
        addTearDown(container.dispose);

        final subscription = container.listen(
          watchOrderProvider(_orderId),
          (_, _) {},
        );
        await container.read(watchOrderProvider(_orderId).future);
        expect(repository.detailReads[_orderId], 1);

        // A payment/mutation boundary (or a realtime frame) publishes the change.
        repository.status = OrderStatus.paid;
        reconcileOrderState(container.read(_refProvider), orderId: _orderId);
        await container.pump();

        // Await the re-read itself: during reload the provider may still hold
        // the previous value, so asserting `.value` right after invalidation
        // would observe the stale snapshot rather than the new emission.
        final refreshed = await container.read(
          watchOrderProvider(_orderId).future,
        );

        expect(refreshed.status, OrderStatus.paid);
        expect(repository.detailReads[_orderId], 2);
        subscription.close();
      },
    );
  });
}
