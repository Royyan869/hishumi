/// Order confirm-delivery result contract (buyer "Terima Barang").
///
/// The notifier returns the repository mutation result VERBATIM and never
/// writes presentation state after the await. `orderProvider` is autoDispose
/// and the confirm flow has no listener, so a post-await `state = ...` throws
/// `Cannot use the Ref of orderProvider after it has been disposed` once the
/// HTTP round-trip crosses a frame — which used to reclassify a COMMITTED
/// completion as "Gagal mengonfirmasi penerimaan. Coba lagi."
///
/// Pinned here:
/// - accepted mutation → success result, presentation state untouched;
/// - rejected mutation → error result with the backend code preserved;
/// - transport failure code preserved (not turned into a business rejection);
/// - the in-flight mutation survives auto-dispose (the original false-failure
///   mechanism).
library;

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_error_codes.dart'
    show kycRequired, requestTimeout;
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_notifier.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_state.dart';

class _FakeOrderRepository implements OrderRepository {
  _FakeOrderRepository(this.onMarkAsDelivered);

  final Future<Result<void>> Function(String orderId) onMarkAsDelivered;

  @override
  Future<Result<void>> markAsDelivered(String orderId) =>
      onMarkAsDelivered(orderId);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

ProviderContainer _containerWith(OrderRepository repository) {
  return ProviderContainer(
    overrides: [orderRepositoryProvider.overrideWithValue(repository)],
  );
}

void main() {
  group('OrderNotifier.confirmDelivery result contract', () {
    test(
      'backend accepted completion → success result, no state write',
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
        final result = await notifier.confirmDelivery('o1');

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
      'backend rejected completion → error result with code preserved (never a false success)',
      () async {
        final container = _containerWith(
          _FakeOrderRepository(
            (_) async => Result.error(
              'Order cannot be completed in current state',
              code: 'INVALID_STATE',
              statusCode: 409,
            ),
          ),
        );
        addTearDown(container.dispose);
        final subscription = container.listen(orderProvider, (_, _) {});
        addTearDown(subscription.close);

        final notifier = container.read(orderProvider.notifier);
        final result = await notifier.confirmDelivery('o1');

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
      final result = await notifier.confirmDelivery('o1');

      expect(result.isError, isTrue);
      expect(result.errorCode, requestTimeout);
    });

    test('KYC_REQUIRED code survives verbatim', () async {
      final container = _containerWith(
        _FakeOrderRepository(
          (_) async =>
              Result.error('KYC required', code: kycRequired, statusCode: 403),
        ),
      );
      addTearDown(container.dispose);

      final notifier = container.read(orderProvider.notifier);
      final result = await notifier.confirmDelivery('o1');

      expect(result.isError, isTrue);
      expect(result.errorCode, kycRequired);
      expect(result.statusCode, 403);
    });

    test(
      'in-flight completion survives auto-dispose of orderProvider',
      () async {
        final gate = Completer<Result<void>>();
        final container = _containerWith(
          _FakeOrderRepository((_) => gate.future),
        );
        addTearDown(container.dispose);

        // Exactly the confirm flow: read the notifier, never listen.
        final notifier = container.read(orderProvider.notifier);
        final pending = notifier.confirmDelivery('o1');

        // A real HTTP round-trip crosses frames; the autoDispose element is
        // gone before the mutation result comes back.
        await container.pump();
        gate.complete(Result.success(null));

        final result = await pending;
        expect(
          result.isSuccess,
          isTrue,
          reason:
              'a committed completion must never be reclassified by a '
              'post-await state write on a disposed provider',
        );
      },
    );
  });
}
