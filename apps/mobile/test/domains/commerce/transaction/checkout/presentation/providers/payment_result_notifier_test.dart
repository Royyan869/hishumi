import 'dart:async';
import 'dart:io';

import 'package:fake_async/fake_async.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/providers/core_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment_intent.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/repositories/payment_repository.dart'
    as payment_repo;
import 'package:hishumi/domains/finance/transaction/payment/presentation/providers/payment_providers.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/presentation/providers/payment_result_notifier.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/presentation/providers/payment_result_state.dart';
import 'package:hishumi/shared/services/logger_service.dart';

class _FakeOrderRepository implements OrderRepository {
  _FakeOrderRepository(this._handler);

  final FutureOr<Result<Order>> Function(String orderId) _handler;
  int getCalls = 0;

  @override
  Future<Result<Order>> getOrderById(String orderId) async {
    getCalls++;
    return _handler(orderId);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakePaymentRepository implements payment_repo.PaymentRepository {
  _FakePaymentRepository(this._handler, {this.syncHandler});

  final FutureOr<Result<Payment>> Function(String paymentId) _handler;
  final FutureOr<Result<Map<String, dynamic>>> Function(String paymentId)?
  syncHandler;
  int syncCalls = 0;
  int getCalls = 0;
  String? lastSyncPaymentId;

  @override
  Future<Result<Payment>> getPayment(String paymentId) async {
    getCalls++;
    return _handler(paymentId);
  }

  @override
  Future<Result<Map<String, dynamic>>> syncPayment(String paymentId) async {
    syncCalls++;
    lastSyncPaymentId = paymentId;
    final handler = syncHandler;
    if (handler != null) return await handler(paymentId);
    return Result.error('sync not configured');
  }

  @override
  Future<Result<PaymentIntent>> createPayment(
    CreatePaymentRequest request,
  ) async {
    throw UnimplementedError();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Order _order({
  required OrderStatus status,
  required PaymentStatus paymentStatus,
  String? paymentId,
}) {
  return Order(
    id: 'order-1',
    buyerId: 'buyer-1',
    sellerId: 'seller-1',
    items: const [],
    status: status,
    paymentMethodCode: 'bank_transfer',
    paymentStatus: paymentStatus,
    shippingInfo: const ShippingInfo(
      recipientName: 'Buyer',
      phone: '08123',
      address: 'Address',
      method: ShippingMethod.bus,
      shippingCost: 10000,
    ),
    pricing: const OrderPricing(
      subtotal: 100000,
      shippingCost: 10000,
      commissionAmount: 0,
      buyerFundedBaseAmount: 110000,
      totalPayableAmount: 110000,
    ),
    createdAt: DateTime.utc(2026, 6, 1),
    source: OrderSource.forSale,
    paymentId: paymentId,
  );
}

Payment _payment({
  required String id,
  required PaymentStatus? status,
  String? paymentUrl,
  String? referenceId,
}) {
  return Payment(
    id: id,
    paymentNumber: 'PAY-1',
    userId: 'buyer-1',
    grossAmount: 110000,
    status: status,
    referenceType: 'order',
    referenceId: referenceId,
    createdAt: DateTime.utc(2026, 6, 1),
    // Relative to now: a hardcoded expiry turns into a time-bomb once it
    // passes (the reusable-URL contract is "URL + not expired").
    expiredAt: DateTime.now().add(const Duration(days: 30)),
    paymentUrl: paymentUrl,
  );
}

ProviderContainer _containerWithOrder(
  Order order, {
  payment_repo.PaymentRepository? paymentRepository,
  _FakeOrderRepository? orderRepository,
}) {
  return ProviderContainer(
    overrides: [
      loggerServiceProvider.overrideWithValue(LoggerService.instance),
      orderRepositoryProvider.overrideWithValue(
        orderRepository ?? _FakeOrderRepository((_) => Result.success(order)),
      ),
      if (paymentRepository != null)
        paymentRepositoryProvider.overrideWithValue(paymentRepository),
    ],
  );
}

void main() {
  group('PaymentResultNotifier authority', () {
    test(
      'order.status == paid succeeds even when paymentStatus is not paid',
      () async {
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.paid,
            paymentStatus: PaymentStatus.pending,
          ),
        );
        addTearDown(container.dispose);

        await container
            .read(paymentResultProvider.notifier)
            .startChecking('order-1');

        final state = container.read(paymentResultProvider);
        expect(state.status, PaymentResultScreenStatus.success);
        expect(state.isPaymentSuccessful, isTrue);
        expect(state.isPaymentFailed, isFalse);
      },
    );

    test(
      'order.status pending does not succeed even when paymentStatus is paid',
      () async {
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.pending,
            paymentStatus: PaymentStatus.paid,
          ),
        );
        addTearDown(container.dispose);

        await container
            .read(paymentResultProvider.notifier)
            .startChecking('order-1');

        final state = container.read(paymentResultProvider);
        expect(state.status, PaymentResultScreenStatus.checking);
        expect(state.isChecking, isTrue);
        expect(state.pollAttempts, 1);
        expect(state.isPaymentSuccessful, isFalse);
        expect(state.isPaymentPending, isTrue);
      },
    );

    test(
      'order.status pending succeeds when payment resource is settled',
      () async {
        final payment = _payment(
          id: 'pay-1',
          status: PaymentStatus.paid,
          paymentUrl: 'https://pay.example.com/snap/1',
          referenceId: 'order-1',
        );
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.pending,
            paymentStatus: PaymentStatus.pending,
            paymentId: 'pay-1',
          ),
          paymentRepository: _FakePaymentRepository(
            (_) => Result.success(payment),
          ),
        );
        addTearDown(container.dispose);

        await container
            .read(paymentResultProvider.notifier)
            .startChecking('order-1');

        final state = container.read(paymentResultProvider);
        expect(state.status, PaymentResultScreenStatus.success);
        expect(state.isPaymentSuccessful, isTrue);
        expect(state.order?.status, OrderStatus.pending);
        expect(state.paymentId, 'pay-1');
        expect(state.paymentUrl, 'https://pay.example.com/snap/1');
        expect(state.hasReusablePaymentUrl, isTrue);
      },
    );

    test(
      'order.status pending keeps polling when payment resource is processing',
      () async {
        final payment = _payment(
          id: 'pay-1',
          status: PaymentStatus.processing,
          paymentUrl: 'https://pay.example.com/snap/1',
          referenceId: 'order-1',
        );
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.pending,
            paymentStatus: PaymentStatus.pending,
            paymentId: 'pay-1',
          ),
          paymentRepository: _FakePaymentRepository(
            (_) => Result.success(payment),
          ),
        );
        addTearDown(container.dispose);

        await container
            .read(paymentResultProvider.notifier)
            .startChecking('order-1');

        final state = container.read(paymentResultProvider);
        expect(state.status, PaymentResultScreenStatus.checking);
        expect(state.isChecking, isTrue);
        expect(state.paymentUrl, 'https://pay.example.com/snap/1');
        expect(state.hasReusablePaymentUrl, isTrue);
        expect(state.pollAttempts, 1);
      },
    );

    test(
      'payment lookup failure falls back to order polling without crashing',
      () async {
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.pending,
            paymentStatus: PaymentStatus.pending,
            paymentId: 'pay-1',
          ),
          paymentRepository: _FakePaymentRepository(
            (_) => Result.error('payment lookup down'),
          ),
        );
        addTearDown(container.dispose);

        await container
            .read(paymentResultProvider.notifier)
            .startChecking('order-1');

        final state = container.read(paymentResultProvider);
        expect(state.status, PaymentResultScreenStatus.checking);
        expect(state.pollAttempts, 1);
        expect(state.paymentUrl, isNull);
      },
    );

    test(
      'order.status pending fails when payment resource is denied',
      () async {
        final payment = _payment(
          id: 'pay-1',
          status: PaymentStatus.failed,
          paymentUrl: 'https://pay.example.com/snap/1',
          referenceId: 'order-1',
        );
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.pending,
            paymentStatus: PaymentStatus.pending,
            paymentId: 'pay-1',
          ),
          paymentRepository: _FakePaymentRepository(
            (_) => Result.success(payment),
          ),
        );
        addTearDown(container.dispose);

        await container
            .read(paymentResultProvider.notifier)
            .startChecking('order-1');

        final state = container.read(paymentResultProvider);
        expect(state.status, PaymentResultScreenStatus.failed);
        expect(state.isPaymentFailed, isTrue);
        expect(state.order?.status, OrderStatus.pending);
        // Deny is the ONLY honest "Gagal" headline.
        expect(state.failure, PaymentResultFailure.paymentFailed);
      },
    );

    test(
      'order.status pending fails when payment resource is expired',
      () async {
        final payment = _payment(
          id: 'pay-1',
          status: PaymentStatus.expired,
          referenceId: 'order-1',
        );
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.pending,
            paymentStatus: PaymentStatus.pending,
            paymentId: 'pay-1',
          ),
          paymentRepository: _FakePaymentRepository(
            (_) => Result.success(payment),
          ),
        );
        addTearDown(container.dispose);

        await container
            .read(paymentResultProvider.notifier)
            .startChecking('order-1');

        final state = container.read(paymentResultProvider);
        expect(state.status, PaymentResultScreenStatus.failed);
        expect(state.isPaymentFailed, isTrue);
      },
    );

    test('cancelled order fails from canonical order.status', () async {
      final container = _containerWithOrder(
        _order(
          status: OrderStatus.cancelled,
          paymentStatus: PaymentStatus.paid,
        ),
      );
      addTearDown(container.dispose);

      await container
          .read(paymentResultProvider.notifier)
          .startChecking('order-1');

      final state = container.read(paymentResultProvider);
      expect(state.status, PaymentResultScreenStatus.failed);
      expect(state.isPaymentFailed, isTrue);
      // The headline must not accuse the buyer: cancel carries no verdict.
      expect(state.failure, PaymentResultFailure.orderCancelled);
      expect(state.failure, isNot(PaymentResultFailure.paymentFailed));
    });

    test('expired order fails from canonical order.status', () async {
      final container = _containerWithOrder(
        _order(status: OrderStatus.expired, paymentStatus: PaymentStatus.paid),
      );
      addTearDown(container.dispose);

      await container
          .read(paymentResultProvider.notifier)
          .startChecking('order-1');

      final state = container.read(paymentResultProvider);
      expect(state.status, PaymentResultScreenStatus.failed);
      expect(state.isPaymentFailed, isTrue);
      expect(state.failure, PaymentResultFailure.orderExpired);
    });

    test('network failure keeps existing network error behavior', () async {
      final container = ProviderContainer(
        overrides: [
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          orderRepositoryProvider.overrideWithValue(
            _FakeOrderRepository((_) => Result.error('network down')),
          ),
        ],
      );
      addTearDown(container.dispose);

      await container
          .read(paymentResultProvider.notifier)
          .startChecking('order-1');

      final state = container.read(paymentResultProvider);
      expect(state.status, PaymentResultScreenStatus.networkError);
      expect(state.errorMessage, contains('network down'));
    });
  });

  group('PaymentResultNotifier no-verdict parsing', () {
    test(
      'no-verdict payment resource does not crash, coerce, or drop URL recovery',
      () async {
        final payment = _payment(
          id: 'pay-1',
          status: null,
          paymentUrl: 'https://pay.example.com/snap/1',
          referenceId: 'order-1',
        );
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.pending,
            paymentStatus: PaymentStatus.pending,
            paymentId: 'pay-1',
          ),
          paymentRepository: _FakePaymentRepository(
            (_) => Result.success(payment),
          ),
        );
        addTearDown(container.dispose);

        await container
            .read(paymentResultProvider.notifier)
            .startChecking('order-1');

        final state = container.read(paymentResultProvider);
        expect(state.status, PaymentResultScreenStatus.checking);
        expect(state.payment, isNotNull);
        expect(state.payment!.status, isNull);
        expect(state.paymentUrl, payment.paymentUrl);
        expect(state.isPaymentSuccessful, isFalse);
        expect(state.isPaymentFailed, isFalse);
      },
    );

    test(
      'canonical order paid still wins when payment resource has no verdict',
      () async {
        final payment = _payment(id: 'pay-1', status: null);
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.paid,
            paymentStatus: PaymentStatus.pending,
            paymentId: 'pay-1',
          ),
          paymentRepository: _FakePaymentRepository(
            (_) => Result.success(payment),
          ),
        );
        addTearDown(container.dispose);

        await container
            .read(paymentResultProvider.notifier)
            .startChecking('order-1');

        final state = container.read(paymentResultProvider);
        expect(state.status, PaymentResultScreenStatus.success);
        expect(state.isPaymentSuccessful, isTrue);
        expect(state.isPaymentFailed, isFalse);
      },
    );

    test(
      'canonical order failure is not mislabeled as payment failure for no-verdict',
      () async {
        final payment = _payment(id: 'pay-1', status: null);
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.cancelled,
            paymentStatus: PaymentStatus.pending,
            paymentId: 'pay-1',
          ),
          paymentRepository: _FakePaymentRepository(
            (_) => Result.success(payment),
          ),
        );
        addTearDown(container.dispose);

        await container
            .read(paymentResultProvider.notifier)
            .startChecking('order-1');

        final state = container.read(paymentResultProvider);
        expect(state.status, PaymentResultScreenStatus.failed);
        expect(state.failure, PaymentResultFailure.orderCancelled);
        expect(state.failure, isNot(PaymentResultFailure.paymentFailed));
      },
    );
  });

  group('PaymentResultNotifier explicit buyer sync', () {
    test(
      'explicit retry syncs once with tracked payment ID then reads canonical state',
      () async {
        var orderReads = 0;
        var currentOrder = _order(
          status: OrderStatus.pending,
          paymentStatus: PaymentStatus.pending,
          paymentId: 'pay-1',
        );
        final payment = _payment(
          id: 'pay-1',
          status: PaymentStatus.pending,
          paymentUrl: 'https://pay.example.com/snap/1',
          referenceId: 'order-1',
        );
        final repo = _FakePaymentRepository(
          (_) => Result.success(payment),
          syncHandler: (paymentId) async {
            currentOrder = _order(
              status: OrderStatus.paid,
              paymentStatus: PaymentStatus.paid,
              paymentId: paymentId,
            );
            return Result.success(<String, dynamic>{
              'payment_id': paymentId,
              'status': 'pending',
              'provider_state': 'settled',
              'settled': true,
              'mutated': true,
            });
          },
        );
        final container = ProviderContainer(
          overrides: [
            loggerServiceProvider.overrideWithValue(LoggerService.instance),
            orderRepositoryProvider.overrideWithValue(
              _FakeOrderRepository((_) {
                orderReads++;
                return Result.success(currentOrder);
              }),
            ),
            paymentRepositoryProvider.overrideWithValue(repo),
          ],
        );
        addTearDown(container.dispose);
        final subscription = container.listen(paymentResultProvider, (_, _) {});
        addTearDown(subscription.close);

        final notifier = container.read(paymentResultProvider.notifier);
        await notifier.startChecking('order-1');
        expect(repo.syncCalls, 0);
        expect(
          container.read(paymentResultProvider).status,
          PaymentResultScreenStatus.checking,
        );

        await notifier.retry('order-1');

        expect(repo.syncCalls, 1);
        expect(repo.lastSyncPaymentId, 'pay-1');
        expect(orderReads, greaterThanOrEqualTo(2));
        expect(
          container.read(paymentResultProvider).status,
          PaymentResultScreenStatus.success,
        );
      },
    );

    test(
      'sync settled response is not final without canonical paid state',
      () async {
        final repo = _FakePaymentRepository(
          (_) => Result.success(
            _payment(id: 'pay-1', status: PaymentStatus.pending),
          ),
          syncHandler: (paymentId) async => Result.success(<String, dynamic>{
            'payment_id': paymentId,
            'status': 'paid',
            'provider_state': 'settled',
            'settled': true,
            'mutated': true,
          }),
        );
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.pending,
            paymentStatus: PaymentStatus.pending,
            paymentId: 'pay-1',
          ),
          paymentRepository: repo,
        );
        addTearDown(container.dispose);
        final subscription = container.listen(paymentResultProvider, (_, _) {});
        addTearDown(subscription.close);

        final notifier = container.read(paymentResultProvider.notifier);
        await notifier.startChecking('order-1');
        await notifier.retry('order-1');

        final state = container.read(paymentResultProvider);
        expect(repo.syncCalls, 1);
        expect(state.status, PaymentResultScreenStatus.checking);
        expect(state.isPaymentSuccessful, isFalse);
        expect(state.isPaymentFailed, isFalse);
      },
    );

    test('automatic start and resume never invoke gateway sync', () async {
      final repo = _FakePaymentRepository(
        (_) => Result.success(
          _payment(id: 'pay-1', status: PaymentStatus.pending),
        ),
        syncHandler: (_) async => Result.success(<String, dynamic>{}),
      );
      final container = _containerWithOrder(
        _order(
          status: OrderStatus.pending,
          paymentStatus: PaymentStatus.pending,
          paymentId: 'pay-1',
        ),
        paymentRepository: repo,
      );
      addTearDown(container.dispose);
      final subscription = container.listen(paymentResultProvider, (_, _) {});
      addTearDown(subscription.close);

      final notifier = container.read(paymentResultProvider.notifier);
      await notifier.startChecking('order-1');
      await notifier.recheckOnResume('order-1');

      expect(repo.syncCalls, 0);
    });

    test('scheduled poll timer never invokes gateway sync', () {
      fakeAsync((async) {
        final repo = _FakePaymentRepository(
          (_) => Result.success(
            _payment(id: 'pay-1', status: PaymentStatus.pending),
          ),
          syncHandler: (_) async => Result.success(<String, dynamic>{}),
        );
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.pending,
            paymentStatus: PaymentStatus.pending,
            paymentId: 'pay-1',
          ),
          paymentRepository: repo,
        );
        final subscription = container.listen(paymentResultProvider, (_, _) {});

        final notifier = container.read(paymentResultProvider.notifier);
        notifier.startChecking('order-1');
        async.flushMicrotasks();
        async.elapse(const Duration(seconds: 12));
        async.flushMicrotasks();

        expect(repo.syncCalls, 0);
        expect(
          container.read(paymentResultProvider).pollAttempts,
          greaterThan(1),
        );

        subscription.close();
        container.dispose();
      });
    });

    test('sync error does not become payment failure', () async {
      final repo = _FakePaymentRepository(
        (_) => Result.success(
          _payment(id: 'pay-1', status: PaymentStatus.pending),
        ),
        syncHandler: (_) async => Result.error('sync down'),
      );
      final container = _containerWithOrder(
        _order(
          status: OrderStatus.pending,
          paymentStatus: PaymentStatus.pending,
          paymentId: 'pay-1',
        ),
        paymentRepository: repo,
      );
      addTearDown(container.dispose);
      final subscription = container.listen(paymentResultProvider, (_, _) {});
      addTearDown(subscription.close);

      final notifier = container.read(paymentResultProvider.notifier);
      await notifier.startChecking('order-1');
      await notifier.retry('order-1');

      final state = container.read(paymentResultProvider);
      expect(repo.syncCalls, 1);
      expect(state.status, PaymentResultScreenStatus.checking);
      expect(state.isPaymentFailed, isFalse);
    });

    test('no sync is attempted when payment id is unavailable', () async {
      final repo = _FakePaymentRepository(
        (_) => Result.error('getPayment should not be called'),
        syncHandler: (_) async => Result.success(<String, dynamic>{}),
      );
      final container = _containerWithOrder(
        _order(
          status: OrderStatus.pending,
          paymentStatus: PaymentStatus.pending,
        ),
        paymentRepository: repo,
      );
      addTearDown(container.dispose);
      final subscription = container.listen(paymentResultProvider, (_, _) {});
      addTearDown(subscription.close);

      final notifier = container.read(paymentResultProvider.notifier);
      await notifier.startChecking('order-1');
      await notifier.retry('order-1');

      expect(repo.syncCalls, 0);
      expect(
        container.read(paymentResultProvider).status,
        PaymentResultScreenStatus.checking,
      );
    });
  });

  group('PaymentResultNotifier explicit retry concurrency guard', () {
    Order pendingOrder() => _order(
      status: OrderStatus.pending,
      paymentStatus: PaymentStatus.pending,
      paymentId: 'pay-1',
    );

    Future<
      ({
        ProviderContainer container,
        _FakeOrderRepository orderRepo,
        _FakePaymentRepository paymentRepo,
        PaymentResultNotifier notifier,
      })
    >
    setupRetryHarness({required _FakePaymentRepository paymentRepo}) async {
      final orderRepo = _FakeOrderRepository(
        (_) => Result.success(pendingOrder()),
      );
      final container = _containerWithOrder(
        pendingOrder(),
        orderRepository: orderRepo,
        paymentRepository: paymentRepo,
      );
      final subscription = container.listen(paymentResultProvider, (_, _) {});
      addTearDown(subscription.close);
      addTearDown(container.dispose);
      return (
        container: container,
        orderRepo: orderRepo,
        paymentRepo: paymentRepo,
        notifier: container.read(paymentResultProvider.notifier),
      );
    }

    test(
      'two overlapping retry calls create exactly one sync request',
      () async {
        final syncStarted = Completer<void>();
        final syncGate = Completer<Result<Map<String, dynamic>>>();
        final paymentRepo = _FakePaymentRepository(
          (_) => Result.success(
            _payment(id: 'pay-1', status: PaymentStatus.pending),
          ),
          syncHandler: (paymentId) {
            if (!syncStarted.isCompleted) syncStarted.complete();
            return syncGate.future;
          },
        );
        final harness = await setupRetryHarness(paymentRepo: paymentRepo);

        final firstRetry = harness.notifier.retry('order-1');
        final overlappingRetry = harness.notifier.retry('order-1');
        await overlappingRetry;
        await syncStarted.future.timeout(const Duration(seconds: 1));

        expect(paymentRepo.syncCalls, 1);
        expect(paymentRepo.lastSyncPaymentId, 'pay-1');

        syncGate.complete(Result.success(<String, dynamic>{}));
        await firstRetry;

        expect(paymentRepo.syncCalls, 1);
      },
    );

    test(
      'second retry during in-flight sync creates no duplicate sync or canonical read',
      () async {
        final syncStarted = Completer<void>();
        final syncGate = Completer<Result<Map<String, dynamic>>>();
        final paymentRepo = _FakePaymentRepository(
          (_) => Result.success(
            _payment(id: 'pay-1', status: PaymentStatus.pending),
          ),
          syncHandler: (paymentId) {
            if (!syncStarted.isCompleted) syncStarted.complete();
            return syncGate.future;
          },
        );
        final harness = await setupRetryHarness(paymentRepo: paymentRepo);

        final firstRetry = harness.notifier.retry('order-1');
        await syncStarted.future.timeout(const Duration(seconds: 1));
        final orderReadsDuringSync = harness.orderRepo.getCalls;
        expect(orderReadsDuringSync, 1);
        expect(paymentRepo.getCalls, 0);

        final secondRetry = harness.notifier.retry('order-1');
        await secondRetry;

        expect(paymentRepo.syncCalls, 1);
        expect(harness.orderRepo.getCalls, orderReadsDuringSync);
        expect(paymentRepo.getCalls, 0);

        syncGate.complete(Result.success(<String, dynamic>{}));
        await firstRetry;

        expect(paymentRepo.syncCalls, 1);
        expect(harness.orderRepo.getCalls, orderReadsDuringSync + 1);
        expect(paymentRepo.getCalls, 1);
      },
    );

    test(
      'recheckOnResume during explicit sync performs no canonical read',
      () async {
        final syncStarted = Completer<void>();
        final syncGate = Completer<Result<Map<String, dynamic>>>();
        final paymentRepo = _FakePaymentRepository(
          (_) => Result.success(
            _payment(id: 'pay-1', status: PaymentStatus.pending),
          ),
          syncHandler: (paymentId) {
            if (!syncStarted.isCompleted) syncStarted.complete();
            return syncGate.future;
          },
        );
        final harness = await setupRetryHarness(paymentRepo: paymentRepo);

        final retryFuture = harness.notifier.retry('order-1');
        await syncStarted.future.timeout(const Duration(seconds: 1));
        final orderReadsDuringSync = harness.orderRepo.getCalls;
        expect(orderReadsDuringSync, 1);
        expect(paymentRepo.getCalls, 0);

        await harness.notifier.recheckOnResume('order-1');

        expect(paymentRepo.syncCalls, 1);
        expect(harness.orderRepo.getCalls, orderReadsDuringSync);
        expect(paymentRepo.getCalls, 0);

        syncGate.complete(Result.success(<String, dynamic>{}));
        await retryFuture;

        expect(harness.orderRepo.getCalls, orderReadsDuringSync + 1);
        expect(paymentRepo.getCalls, 1);
      },
    );

    test('guard is released after sync success', () async {
      final syncStarted = Completer<void>();
      final syncGate = Completer<Result<Map<String, dynamic>>>();
      var syncAttempt = 0;
      final paymentRepo = _FakePaymentRepository(
        (_) => Result.success(
          _payment(id: 'pay-1', status: PaymentStatus.pending),
        ),
        syncHandler: (paymentId) {
          syncAttempt++;
          if (syncAttempt == 1) {
            if (!syncStarted.isCompleted) syncStarted.complete();
            return syncGate.future;
          }
          return Future.value(Result.success(<String, dynamic>{}));
        },
      );
      final harness = await setupRetryHarness(paymentRepo: paymentRepo);

      final firstRetry = harness.notifier.retry('order-1');
      await syncStarted.future.timeout(const Duration(seconds: 1));
      syncGate.complete(Result.success(<String, dynamic>{}));
      await firstRetry;

      expect(paymentRepo.syncCalls, 1);
      await harness.notifier.retry('order-1');
      expect(paymentRepo.syncCalls, 2);
    });

    test('guard is released after sync error', () async {
      final syncStarted = Completer<void>();
      final syncGate = Completer<Result<Map<String, dynamic>>>();
      var syncAttempt = 0;
      final paymentRepo = _FakePaymentRepository(
        (_) => Result.success(
          _payment(id: 'pay-1', status: PaymentStatus.pending),
        ),
        syncHandler: (paymentId) {
          syncAttempt++;
          if (syncAttempt == 1) {
            if (!syncStarted.isCompleted) syncStarted.complete();
            return syncGate.future;
          }
          return Future.value(Result.success(<String, dynamic>{}));
        },
      );
      final harness = await setupRetryHarness(paymentRepo: paymentRepo);

      final firstRetry = harness.notifier.retry('order-1');
      await syncStarted.future.timeout(const Duration(seconds: 1));
      syncGate.complete(Result.error('sync failed'));
      await firstRetry;

      expect(paymentRepo.syncCalls, 1);
      expect(
        harness.container.read(paymentResultProvider).isPaymentFailed,
        isFalse,
      );
      await harness.notifier.retry('order-1');
      expect(paymentRepo.syncCalls, 2);
    });

    test(
      'stopChecking does not release guard until canceled sync settles',
      () async {
        final syncStarted = Completer<void>();
        final syncGate = Completer<Result<Map<String, dynamic>>>();
        var syncAttempt = 0;
        final paymentRepo = _FakePaymentRepository(
          (_) => Result.success(
            _payment(id: 'pay-1', status: PaymentStatus.pending),
          ),
          syncHandler: (paymentId) {
            syncAttempt++;
            if (syncAttempt == 1) {
              if (!syncStarted.isCompleted) syncStarted.complete();
              return syncGate.future;
            }
            return Future.value(Result.success(<String, dynamic>{}));
          },
        );
        final harness = await setupRetryHarness(paymentRepo: paymentRepo);

        final firstRetry = harness.notifier.retry('order-1');
        await syncStarted.future.timeout(const Duration(seconds: 1));
        final orderReadsDuringSync = harness.orderRepo.getCalls;

        harness.notifier.stopChecking();
        final blockedRetry = harness.notifier.retry('order-1');
        await blockedRetry;

        expect(paymentRepo.syncCalls, 1);
        expect(harness.orderRepo.getCalls, orderReadsDuringSync);
        expect(paymentRepo.getCalls, 0);

        syncGate.complete(Result.success(<String, dynamic>{}));
        await firstRetry;

        expect(harness.orderRepo.getCalls, orderReadsDuringSync);
        expect(paymentRepo.getCalls, 0);

        await harness.notifier.retry('order-1');
        expect(paymentRepo.syncCalls, 2);
      },
    );

    test('disposal during sync releases retry lifecycle safely', () async {
      final syncStarted = Completer<void>();
      final syncGate = Completer<Result<Map<String, dynamic>>>();
      final paymentRepo = _FakePaymentRepository(
        (_) => Result.success(
          _payment(id: 'pay-1', status: PaymentStatus.pending),
        ),
        syncHandler: (paymentId) {
          if (!syncStarted.isCompleted) syncStarted.complete();
          return syncGate.future;
        },
      );
      final orderRepo = _FakeOrderRepository(
        (_) => Result.success(pendingOrder()),
      );
      final container = _containerWithOrder(
        pendingOrder(),
        orderRepository: orderRepo,
        paymentRepository: paymentRepo,
      );
      final subscription = container.listen(paymentResultProvider, (_, _) {});
      final notifier = container.read(paymentResultProvider.notifier);

      final retryFuture = notifier.retry('order-1');
      await syncStarted.future.timeout(const Duration(seconds: 1));
      final orderReadsDuringSync = orderRepo.getCalls;

      subscription.close();
      container.dispose();
      syncGate.complete(Result.success(<String, dynamic>{}));
      await retryFuture.timeout(const Duration(seconds: 1));

      expect(paymentRepo.syncCalls, 1);
      expect(orderRepo.getCalls, orderReadsDuringSync);
      expect(paymentRepo.getCalls, 0);
    });
  });

  group('PaymentResultNotifier resume recheck (F4)', () {
    test(
      'recheckOnResume performs a status-only recheck while checking',
      () async {
        final container = _containerWithOrder(
          _order(
            status: OrderStatus.pending,
            paymentStatus: PaymentStatus.pending,
          ),
        );
        addTearDown(container.dispose);

        final notifier = container.read(paymentResultProvider.notifier);
        await notifier.startChecking('order-1');

        final beforeAttempts = container
            .read(paymentResultProvider)
            .pollAttempts;
        await notifier.recheckOnResume('order-1');
        final state = container.read(paymentResultProvider);

        // Still pending/checking - the resume recheck re-asked the backend
        // (attempt count advanced) without regressing to a fresh session.
        expect(state.status, PaymentResultScreenStatus.checking);
        expect(state.pollAttempts, greaterThan(beforeAttempts));
      },
    );

    test('recheckOnResume is a no-op once status is success', () async {
      final container = _containerWithOrder(
        _order(status: OrderStatus.paid, paymentStatus: PaymentStatus.paid),
      );
      addTearDown(container.dispose);

      final notifier = container.read(paymentResultProvider.notifier);
      await notifier.startChecking('order-1');
      expect(
        container.read(paymentResultProvider).status,
        PaymentResultScreenStatus.success,
      );

      // Resuming after success must not regress the screen back to checking.
      await notifier.recheckOnResume('order-1');
      expect(
        container.read(paymentResultProvider).status,
        PaymentResultScreenStatus.success,
      );
    });

    test('recheckOnResume is a no-op once status is failed', () async {
      final container = _containerWithOrder(
        _order(
          status: OrderStatus.cancelled,
          paymentStatus: PaymentStatus.paid,
        ),
      );
      addTearDown(container.dispose);

      final notifier = container.read(paymentResultProvider.notifier);
      await notifier.startChecking('order-1');
      expect(
        container.read(paymentResultProvider).status,
        PaymentResultScreenStatus.failed,
      );

      await notifier.recheckOnResume('order-1');
      expect(
        container.read(paymentResultProvider).status,
        PaymentResultScreenStatus.failed,
      );
    });

    test('recheckOnResume is a no-op after stopChecking (cancelled)', () async {
      final container = _containerWithOrder(
        _order(
          status: OrderStatus.pending,
          paymentStatus: PaymentStatus.pending,
        ),
      );
      addTearDown(container.dispose);

      final notifier = container.read(paymentResultProvider.notifier);
      await notifier.startChecking('order-1');
      notifier.stopChecking();
      expect(container.read(paymentResultProvider).isCancelled, isTrue);

      await notifier.recheckOnResume('order-1');

      // Still cancelled - resume must not resurrect a user-stopped session.
      expect(container.read(paymentResultProvider).isCancelled, isTrue);
    });
  });

  group('PaymentResultState helper alignment', () {
    test('helper getters follow canonical order.status', () {
      final paidState = PaymentResultState(
        order: _order(
          status: OrderStatus.paid,
          paymentStatus: PaymentStatus.pending,
        ),
      );
      final pendingState = PaymentResultState(
        order: _order(
          status: OrderStatus.pending,
          paymentStatus: PaymentStatus.paid,
        ),
      );
      final cancelledState = PaymentResultState(
        order: _order(
          status: OrderStatus.cancelled,
          paymentStatus: PaymentStatus.paid,
        ),
      );

      expect(paidState.isPaymentSuccessful, isTrue);
      expect(pendingState.isPaymentSuccessful, isFalse);
      expect(pendingState.isPaymentPending, isTrue);
      expect(cancelledState.isPaymentFailed, isTrue);
    });

    test(
      'canContinuePayment requires a reusable URL and non-terminal payment status',
      () {
        final payment = _payment(
          id: 'pay-1',
          status: PaymentStatus.pending,
          paymentUrl: 'https://pay.example.com/snap/1',
        );
        final settledPayment = _payment(
          id: 'pay-1',
          status: PaymentStatus.paid,
          paymentUrl: 'https://pay.example.com/snap/1',
        );
        final noUrlPayment = _payment(
          id: 'pay-1',
          status: PaymentStatus.pending,
        );

        final continuable = PaymentResultState(payment: payment);
        final settled = PaymentResultState(payment: settledPayment);
        final noUrl = PaymentResultState(payment: noUrlPayment);
        final none = const PaymentResultState();

        expect(continuable.canContinuePayment, isTrue);
        expect(settled.canContinuePayment, isFalse);
        expect(noUrl.canContinuePayment, isFalse);
        expect(none.canContinuePayment, isFalse);
      },
    );
  });

  group('PaymentResultScreen recovery contract', () {
    test(
      'status-check and continue-payment are separate handlers, gated on canContinuePayment',
      () {
        final src = File(
          'lib/domains/commerce/transaction/checkout/presentation/screens/payment_result_screen_impl.dart',
        ).readAsStringSync();

        // Two distinct handlers - status-only recheck must never open a URL,
        // reopening the URL must be its own explicit action (Phase 2B-1 F2).
        expect(src, contains('_handleStatusCheck'));
        expect(src, contains('_handleContinuePayment'));
        expect(src, contains('_openExistingPaymentUrl'));
        // Payment URLs are presented exclusively inside HiShumi's internal WebView.
        // External-browser payment navigation is obsolete and must not be reintroduced.
        expect(src, contains('/payment-webview'));
        expect(src, isNot(contains('LaunchMode.externalApplication')));
        // The continue-payment button must be gated on the non-terminal
        // reusable-URL getter, not shown unconditionally.
        expect(src, contains('state.canContinuePayment'));
        // Status-check handler must not itself call the URL launcher.
        final statusCheckStart = src.indexOf('Future<void> _handleStatusCheck');
        final statusCheckEnd = src.indexOf('\n  }', statusCheckStart);
        final statusCheckBody = src.substring(statusCheckStart, statusCheckEnd);
        expect(statusCheckBody, isNot(contains('_openExistingPaymentUrl')));
        expect(statusCheckBody, isNot(contains('launchUrl')));
      },
    );

    test('app resume wires WidgetsBindingObserver to a status-only recheck', () {
      final src = File(
        'lib/domains/commerce/transaction/checkout/presentation/screens/payment_result_screen_impl.dart',
      ).readAsStringSync();

      expect(src, contains('WidgetsBindingObserver'));
      expect(src, contains('didChangeAppLifecycleState'));
      expect(src, contains('AppLifecycleState.resumed'));
      expect(src, contains('recheckOnResume'));
      expect(src, contains('WidgetsBinding.instance.addObserver(this)'));
      expect(src, contains('WidgetsBinding.instance.removeObserver(this)'));

      // The resume callback body must not open the payment URL directly.
      final resumeStart = src.indexOf('void didChangeAppLifecycleState');
      final resumeEnd = src.indexOf('\n  }', resumeStart);
      final resumeBody = src.substring(resumeStart, resumeEnd);
      expect(resumeBody, isNot(contains('_openExistingPaymentUrl')));
      expect(resumeBody, isNot(contains('launchUrl')));
    });
  });
}
