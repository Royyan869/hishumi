/// Order cancel result contract (Implementation 3B-2).
///
/// Buyer/seller cancel must surface success ONLY when the backend accepted
/// POST /orders/:id/cancel. The notifier returns the repository mutation
/// result VERBATIM and never writes presentation state after the await.
/// `orderProvider` is autoDispose and the cancel flow has no listener, so a
/// post-await `state = ...` throws `Cannot use the Ref of orderProvider after
/// it has been disposed` once the HTTP round-trip crosses a frame — which used
/// to reclassify a COMMITTED cancellation as "Gagal membatalkan pesanan".
///
/// Pinned here:
/// - accepted mutation → success result, presentation state untouched;
/// - rejected mutation → error result with the backend code preserved;
/// - transport failure code preserved (not turned into a business rejection);
/// - the in-flight mutation survives auto-dispose (the original false-failure
///   mechanism).
///
/// The POST-vs-refresh decoupling at the repository layer (an accepted
/// cancel must not become an error because a follow-up GET failed) is
/// pinned in `order_contract_p1_test.dart`.
library;

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_error_codes.dart' show requestTimeout;
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/mappers/order_mapper.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/models/api/order_api_models.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_notifier.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_state.dart';

class _FakeOrderRepository implements OrderRepository {
  _FakeOrderRepository(this.onCancelOrder);

  final Future<Result<void>> Function(String orderId, CancelOrderParams params)
  onCancelOrder;

  @override
  Future<Result<void>> cancelOrder(String orderId, CancelOrderParams params) =>
      onCancelOrder(orderId, params);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

ProviderContainer _containerWith(OrderRepository repository) {
  return ProviderContainer(
    overrides: [orderRepositoryProvider.overrideWithValue(repository)],
  );
}

void main() {
  group('OrderNotifier.cancelOrder result contract', () {
    test(
      'backend accepted cancellation → success result, no state write',
      () async {
        CancelOrderParams? seenParams;
        final container = _containerWith(
          _FakeOrderRepository((_, params) async {
            seenParams = params;
            return Result.success(null);
          }),
        );
        addTearDown(container.dispose);
        // Keep the provider alive for the duration of the call so this test
        // observes the notifier's own state rather than a fresh rebuild.
        final subscription = container.listen(orderProvider, (_, _) {});
        addTearDown(subscription.close);

        final notifier = container.read(orderProvider.notifier);
        final result = await notifier.cancelOrder('o1', 'change of mind');

        expect(result.isSuccess, isTrue);
        expect(
          container.read(orderProvider),
          isA<OrderInitial>(),
          reason:
              'a mutation result must never be turned into presentation state',
        );
        // Reason keeps travelling through the params object to the backend
        // (owner canonical 3C-2: persisted on orders.cancel_reason).
        expect(seenParams?.reason, 'change of mind');
      },
    );

    test('null reason is forwarded as null (no fabricated fallback)', () async {
      CancelOrderParams? seenParams;
      final container = _containerWith(
        _FakeOrderRepository((_, params) async {
          seenParams = params;
          return Result.success(null);
        }),
      );
      addTearDown(container.dispose);

      final notifier = container.read(orderProvider.notifier);
      final result = await notifier.cancelOrder('o1', null);

      expect(result.isSuccess, isTrue);
      expect(seenParams?.reason, isNull);
      expect(
        seenParams?.toJson(),
        isEmpty,
        reason: 'null reason must produce an empty body — no fallback key',
      );
    });

    test(
      'backend rejected cancellation → error result with code preserved (never a false success)',
      () async {
        final container = _containerWith(
          _FakeOrderRepository(
            (_, _) async => Result.error(
              'cannot cancel order: order already shipped',
              code: 'ALREADY_SHIPPED',
              statusCode: 409,
            ),
          ),
        );
        addTearDown(container.dispose);
        final subscription = container.listen(orderProvider, (_, _) {});
        addTearDown(subscription.close);

        final notifier = container.read(orderProvider.notifier);
        final result = await notifier.cancelOrder('o1', 'x');

        expect(result.isError, isTrue);
        expect(result.errorCode, 'ALREADY_SHIPPED');
        expect(container.read(orderProvider), isA<OrderInitial>());
      },
    );

    test('transport failure code survives verbatim', () async {
      final container = _containerWith(
        _FakeOrderRepository(
          (_, _) async =>
              Result.error('Connection timed out.', code: requestTimeout),
        ),
      );
      addTearDown(container.dispose);

      final notifier = container.read(orderProvider.notifier);
      final result = await notifier.cancelOrder('o1', 'x');

      expect(result.isError, isTrue);
      expect(result.errorCode, requestTimeout);
    });

    test(
      'in-flight cancellation survives auto-dispose of orderProvider',
      () async {
        final gate = Completer<Result<void>>();
        final container = _containerWith(
          _FakeOrderRepository((_, _) => gate.future),
        );
        addTearDown(container.dispose);

        // Exactly the cancel flow: read the notifier, never listen.
        final notifier = container.read(orderProvider.notifier);
        final pending = notifier.cancelOrder('o1', 'x');

        // A real HTTP round-trip crosses frames; the autoDispose element is
        // gone before the mutation result comes back.
        await container.pump();
        gate.complete(Result.success(null));

        final result = await pending;
        expect(
          result.isSuccess,
          isTrue,
          reason:
              'a committed cancellation must never be reclassified by a '
              'post-await state write on a disposed provider',
        );
      },
    );
  });

  // ==========================================================================
  // OWNER CANONICAL 3C-2: reason normalization (500 code points, trim,
  // empty → null) and the read path (wire `cancel_reason` → Order entity).
  // ==========================================================================

  group('CancelOrderParams.normalizeReason', () {
    test('trims surrounding whitespace', () {
      expect(CancelOrderParams.normalizeReason('  spaced  '), 'spaced');
    });

    test('empty and whitespace-only input become null', () {
      expect(CancelOrderParams.normalizeReason(''), isNull);
      expect(CancelOrderParams.normalizeReason('   \t\n '), isNull);
    });

    test('exactly 500 code points is accepted unchanged', () {
      final input = 'a' * 500;
      expect(CancelOrderParams.normalizeReason(input), input);
    });

    test('501 code points is rejected — never silently cut', () {
      final input = 'a' * 501;
      expect(
        () => CancelOrderParams.normalizeReason(input),
        throwsArgumentError,
      );
    });

    test('length counts Unicode code points, not UTF-16 units', () {
      // Each emoji is one code point but two UTF-16 units.
      final input = '😀' * 250; // 250 code points, 500 UTF-16 units
      expect(CancelOrderParams.normalizeReason(input), input);

      final overflow = '😀' * 251; // 251 code points > 500? no — 251 ≤ 500
      expect(CancelOrderParams.normalizeReason(overflow), overflow);

      final tooLong = '😀' * 501;
      expect(
        () => CancelOrderParams.normalizeReason(tooLong),
        throwsArgumentError,
      );
    });
  });

  group('cancel_reason read path (DTO → mapper → entity)', () {
    test('wire cancel_reason populates Order.cancelReason', () {
      final dto = OrderApiResponse.fromJson({
        'id': 'o1',
        'buyer_id': 'b1',
        'seller_id': 's1',
        'status': 'cancelled',
        'source_type': 'for_sale',
        'source_id': 'p1',
        'subtotal': 10000,
        'shipping_total': 1000,
        'commission_amount': 500,
        'buyer_funded_base_amount': 11000,
        'created_at': '2026-06-01T00:00:00Z',
        'updated_at': '2026-06-01T00:00:00Z',
        'cancel_reason': 'found a cheaper fish',
      });

      final order = OrderMapper.toOrder(dto);
      expect(order.cancelReason, 'found a cheaper fish');
    });

    test('absent cancel_reason stays null — no invented placeholder', () {
      final dto = OrderApiResponse.fromJson({
        'id': 'o1',
        'buyer_id': 'b1',
        'seller_id': 's1',
        'status': 'cancelled_timeout',
        'source_type': 'for_sale',
        'source_id': 'p1',
        'subtotal': 10000,
        'shipping_total': 1000,
        'commission_amount': 500,
        'buyer_funded_base_amount': 11000,
        'created_at': '2026-06-01T00:00:00Z',
        'updated_at': '2026-06-01T00:00:00Z',
      });

      final order = OrderMapper.toOrder(dto);
      expect(order.cancelReason, isNull);
    });
  });
}
