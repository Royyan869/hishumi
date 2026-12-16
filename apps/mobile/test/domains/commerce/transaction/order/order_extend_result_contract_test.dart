/// Order extend-confirmation result contract (Implementation 3B-3).
///
/// Buyer "Perpanjang Konfirmasi" must surface success ONLY when the backend
/// accepted POST /orders/:id/extend-confirmation. The notifier returns the
/// repository mutation result VERBATIM and never writes presentation state
/// after the await. `orderProvider` is autoDispose and the extend flow has no
/// listener, so a post-await `state = ...` throws once the HTTP round-trip
/// crosses a frame — which used to reclassify a COMMITTED extension as
/// "Gagal memperpanjang konfirmasi".
///
/// Pinned here:
/// - accepted mutation → success result, presentation state untouched;
/// - rejected mutation → error result with the backend code preserved;
/// - transport failure code preserved (not turned into a business rejection);
/// - the in-flight mutation survives auto-dispose (the original false-failure
///   mechanism).
///
/// The POST-vs-refresh decoupling at the repository layer (an accepted
/// extension must not become an error because a follow-up GET failed) is
/// pinned in `order_contract_p1_test.dart`.
library;

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_error_codes.dart' show requestTimeout;
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_notifier.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_state.dart';

class _FakeOrderRepository implements OrderRepository {
  _FakeOrderRepository(this.onExtendOrderConfirmation);

  final Future<Result<void>> Function(String orderId) onExtendOrderConfirmation;

  @override
  Future<Result<void>> extendOrderConfirmation(String orderId) =>
      onExtendOrderConfirmation(orderId);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

ProviderContainer _containerWith(OrderRepository repository) {
  return ProviderContainer(
    overrides: [orderRepositoryProvider.overrideWithValue(repository)],
  );
}

void main() {
  group('OrderNotifier.extendOrderConfirmation result contract', () {
    test(
      'backend accepted extension → success result, no state write',
      () async {
        final container = _containerWith(
          _FakeOrderRepository((_) async => Result.success(null)),
        );
        addTearDown(container.dispose);
        // Keep the provider alive for the duration of the call so this test
        // observes the notifier's own state rather than a fresh rebuild.
        final subscription = container.listen(orderProvider, (_, _) {});
        addTearDown(subscription.close);

        final notifier = container.read(orderProvider.notifier);
        final result = await notifier.extendOrderConfirmation('o1');

        expect(result.isSuccess, isTrue);
        expect(
          container.read(orderProvider),
          isA<OrderInitial>(),
          reason:
              'a mutation result must never be turned into presentation state',
        );
      },
    );

    test(
      'backend rejected extension → error result with code preserved (never a false success)',
      () async {
        final container = _containerWith(
          _FakeOrderRepository(
            (_) async => Result.error(
              'extension only allowed near expiry',
              code: 'INVALID_STATE',
              statusCode: 409,
            ),
          ),
        );
        addTearDown(container.dispose);
        final subscription = container.listen(orderProvider, (_, _) {});
        addTearDown(subscription.close);

        final notifier = container.read(orderProvider.notifier);
        final result = await notifier.extendOrderConfirmation('o1');

        expect(result.isError, isTrue);
        expect(result.errorCode, 'INVALID_STATE');
        expect(container.read(orderProvider), isA<OrderInitial>());
      },
    );

    test('transport failure code survives verbatim', () async {
      final container = _containerWith(
        _FakeOrderRepository(
          (_) async =>
              Result.error('Connection timed out.', code: requestTimeout),
        ),
      );
      addTearDown(container.dispose);

      final notifier = container.read(orderProvider.notifier);
      final result = await notifier.extendOrderConfirmation('o1');

      expect(result.isError, isTrue);
      expect(result.errorCode, requestTimeout);
    });

    test(
      'in-flight extension survives auto-dispose of orderProvider',
      () async {
        final gate = Completer<Result<void>>();
        final container = _containerWith(
          _FakeOrderRepository((_) => gate.future),
        );
        addTearDown(container.dispose);

        // Exactly the extend flow: read the notifier, never listen.
        final notifier = container.read(orderProvider.notifier);
        final pending = notifier.extendOrderConfirmation('o1');

        // A real HTTP round-trip crosses frames; the autoDispose element is
        // gone before the mutation result comes back.
        await container.pump();
        gate.complete(Result.success(null));

        final result = await pending;
        expect(
          result.isSuccess,
          isTrue,
          reason:
              'a committed extension must never be reclassified by a '
              'post-await state write on a disposed provider',
        );
      },
    );
  });
}
