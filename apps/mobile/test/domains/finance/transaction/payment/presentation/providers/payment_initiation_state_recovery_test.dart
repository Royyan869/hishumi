import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment_intent.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/repositories/payment_repository.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/providers/payment_initiation_notifier.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/providers/payment_initiation_state.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/providers/payment_providers.dart';

class _StubLogger implements core.ILoggerService {
  @override
  dynamic noSuchMethod(Invocation invocation) =>
      Future.value(Result<void>.success(null));
}

class _SequencedPaymentRepository implements PaymentRepository {
  _SequencedPaymentRepository(this._onCreate);

  final Future<Result<PaymentIntent>> Function(CreatePaymentRequest) _onCreate;
  int calls = 0;

  @override
  Future<Result<PaymentIntent>> createPayment(CreatePaymentRequest request) {
    calls++;
    return _onCreate(request);
  }

  @override
  Future<Result<Payment>> getPayment(String paymentId) async {
    throw UnimplementedError('not needed for payment initiation state proof');
  }

  @override
  Future<Result<Map<String, dynamic>>> syncPayment(String paymentId) async {
    throw UnimplementedError('not needed for payment initiation state proof');
  }

  @override
  Future<Result<List<PaymentMethodOption>>> getPaymentMethodOptions(
    String orderId,
  ) async {
    throw UnimplementedError('not needed for payment initiation state proof');
  }

  @override
  Future<Result<PreOrderPaymentPricing>> getPreOrderPaymentPricing(
    String pricingToken,
  ) async {
    throw UnimplementedError('not needed for payment initiation state proof');
  }
}

const _request = InitiatePaymentRequest(
  orderId: 'order-1',
  paymentMethodCode: 'bank_transfer',
);

const _successIntent = PaymentIntent(
  paymentId: 'pay-1',
  paymentNumber: 'PAY-1',
  status: 'pending',
  paymentUrl: 'https://gateway.example/pay',
  buyerPaymentFeeAmount: 4000,
  grossAmount: 104000,
  referenceType: 'order',
  referenceId: 'order-1',
);

ProviderContainer _container(_SequencedPaymentRepository repository) {
  final container = ProviderContainer(
    overrides: [
      paymentRepositoryProvider.overrideWithValue(repository),
      core.loggerServiceProvider.overrideWith((ref) => _StubLogger()),
    ],
  );
  addTearDown(container.dispose);
  return container;
}

void main() {
  test(
    'failure clears loading/error state and an immediate retry succeeds',
    () async {
      final firstCall = Completer<Result<PaymentIntent>>();
      var attempt = 0;
      final repository = _SequencedPaymentRepository((request) {
        attempt++;
        if (attempt == 1) return firstCall.future;
        return Future.value(Result.success(_successIntent));
      });
      final container = _container(repository);
      final notifier = container.read(paymentInitiationProvider.notifier);

      final firstAttempt = notifier.initiatePayment(_request);
      expect(
        container.read(paymentInitiationProvider).isInitiating,
        isTrue,
        reason: 'CTA loading state must be true while the request is in flight',
      );

      firstCall.complete(Result.error('gateway down'));
      expect(await firstAttempt, isNull);

      final failed = container.read(paymentInitiationProvider);
      expect(
        failed.isInitiating,
        isFalse,
        reason: 'loading must recover after failure',
      );
      expect(failed.failure, PaymentInitiationFailure.unknown);
      expect(failed.serverMessage, 'gateway down');
      expect(
        failed.isInitiated,
        isFalse,
        reason: 'a failed attempt is not a success',
      );

      final secondAttempt = await notifier.initiatePayment(_request);
      expect(
        secondAttempt,
        _successIntent,
        reason: 'retry must be allowed immediately',
      );

      final succeeded = container.read(paymentInitiationProvider);
      expect(succeeded.isInitiating, isFalse);
      expect(succeeded.failure, isNull);
      expect(succeeded.isInitiated, isTrue);
      expect(repository.calls, 2);
    },
  );

  test('a second tap while in flight is ignored', () async {
    final firstCall = Completer<Result<PaymentIntent>>();
    final repository = _SequencedPaymentRepository(
      (request) => firstCall.future,
    );
    final container = _container(repository);
    final notifier = container.read(paymentInitiationProvider.notifier);

    final firstAttempt = notifier.initiatePayment(_request);
    final duplicate = await notifier.initiatePayment(_request);

    expect(duplicate, isNull);
    expect(
      repository.calls,
      1,
      reason: 'double tap must not issue a second request',
    );
    expect(container.read(paymentInitiationProvider).isInitiating, isTrue);

    firstCall.complete(Result.success(_successIntent));
    expect(await firstAttempt, _successIntent);
  });
}
