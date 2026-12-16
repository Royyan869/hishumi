/// Payment Initiation Notifier
///
/// Handles payment initiation flow with safety mechanisms:
/// - Double-tap guard via immediate lock flag
/// - Cooldown between attempts
/// - Backend authority for payment state
/// - Clear error handling with user-friendly messages
///
/// IDEMPOTENCY: POST /api/v1/payments is made idempotent by the backend
/// (order + active-payment reuse: CorePaymentHandler.CreatePayment returns the
/// existing non-expired pending payment instead of creating a second one). The
/// client sends no idempotency key — the backend binds no such field for this
/// endpoint, and the previous client-side UUID was never transmitted.
library;

import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:hishumi/core/core.dart' as core;
import '../../domain/entities/payment.dart';
import '../../domain/entities/payment_intent.dart';
import 'payment_initiation_state.dart';
import 'payment_providers.dart' show paymentRepositoryProvider;

part 'payment_initiation_notifier.g.dart';

// ============================================================================
// PAYMENT INITIATION REQUEST
// ============================================================================

/// Request for initiating payment from order
///
/// PASS_18V: backend is sole authority for the buyer payment fee and gross
/// amount, both derived from [paymentMethodCode]. The client never computes
/// or sends an amount — see PaymentRepository.getPaymentMethodOptions for
/// the method list + fee the buyer picks from before calling this.
class InitiatePaymentRequest {
  /// Order ID to create payment for
  final String orderId;

  /// Canonical payment method code the buyer selected (required).
  final String paymentMethodCode;

  /// Price snapshot ID from order (optional, for backend validation)
  final String? priceSnapshotId;

  const InitiatePaymentRequest({
    required this.orderId,
    required this.paymentMethodCode,
    this.priceSnapshotId,
  });

  /// Validate request before sending to backend.
  PaymentInitiationFailure? validate() {
    if (orderId.isEmpty) {
      return PaymentInitiationFailure.orderIdRequired;
    }
    if (paymentMethodCode.isEmpty) {
      return PaymentInitiationFailure.paymentMethodRequired;
    }
    return null;
  }

  /// Convert to CreatePaymentRequest for repository — matches backend struct
  CreatePaymentRequest toCreatePaymentRequest() {
    return CreatePaymentRequest(
      orderId: orderId,
      paymentMethodCode: paymentMethodCode,
      priceSnapshotId: priceSnapshotId,
    );
  }
}

// ============================================================================
// PAYMENT INITIATION NOTIFIER
// ============================================================================

/// Payment initiation notifier with safety mechanisms
///
/// SAFETY GUARDS:
/// 1. IMMEDIATE LOCK - isInitiating set synchronously before async operation
/// 2. BACKEND AUTHORITY - All payment state from backend, no client calculation
/// 3. EXPLICIT ERROR - All errors mapped to user-friendly messages
/// 4. COOLDOWN - 5 second cooldown between attempts to prevent spam
@riverpod
class PaymentInitiationNotifier extends _$PaymentInitiationNotifier {
  /// Minimum cooldown between payment initiation attempts (seconds)
  static const _cooldownSeconds = 5;

  @override
  PaymentInitiationState build() {
    return const PaymentInitiationState();
  }

  /// Initiate payment for an order with safety mechanisms
  ///
  /// FLOW:
  /// 1. Check immediate lock (isInitiating) - return early if locked
  /// 2. Check cooldown - return early if within cooldown period
  /// 3. Validate request - return error if invalid
  /// 4. Set initiating state (IMMEDIATE LOCK)
  /// 5. Call backend API
  /// 6. Handle response (success/failure)
  /// 7. Clear initiating lock
  ///
  /// IDEMPOTENCY: the backend owns it (order + active-payment reuse). A retry
  /// after a failure simply calls the same endpoint again — the backend returns
  /// the same reusable pending payment rather than creating a duplicate.
  Future<PaymentIntent?> initiatePayment(InitiatePaymentRequest request) async {
    // SAFETY GUARD 1: IMMEDIATE LOCK CHECK
    if (state.isInitiating) {
      _logger?.warning(
        'Payment initiation already in progress - ignoring duplicate request',
      );
      return null;
    }

    // SAFETY GUARD 2: COOLDOWN CHECK
    if (state.isInitiated && !state.hasCooldownPassed) {
      _logger?.warning('Payment initiation cooldown active - ignoring request');
      state = state.copyWith(
        failure: PaymentInitiationFailure.cooldown,
        cooldownSeconds: _cooldownSeconds,
      );
      return null;
    }

    // SAFETY GUARD 3: REQUEST VALIDATION
    final validationFailure = request.validate();
    if (validationFailure != null) {
      state = state.copyWith(failure: validationFailure);
      return null;
    }

    // IMMEDIATE LOCK: Set loading state BEFORE async operation
    state = state.copyWith(
      isInitiating: true,
      lastInitiatedAt: DateTime.now(),
      failure: null,
      serverMessage: null,
      cooldownSeconds: null,
    );

    try {
      final repo = ref.read(paymentRepositoryProvider);
      final createRequest = request.toCreatePaymentRequest();

      _logger?.info('Initiating payment for order ${request.orderId}');

      final result = await repo.createPayment(createRequest);

      return result.fold(
        (error) {
          _logger?.error('Payment initiation failed: $error');

          final failure = _mapFailure(result.errorCode);
          state = state.copyWith(
            failure: failure,
            serverMessage: failure == PaymentInitiationFailure.unknown
                ? error
                : null,
            isInitiating: false,
          );

          return null;
        },
        (intent) {
          _logger?.info('Payment initiated successfully: ${intent.paymentId}');

          // SUCCESS: Store intent
          state = PaymentInitiationState.success(intent: intent);
          return intent;
        },
      );
    } catch (e, stackTrace) {
      _logger?.error(
        'Unexpected error during payment initiation',
        extra: {'error': e.toString()},
        stackTrace: stackTrace,
      );

      state = state.copyWith(
        failure: PaymentInitiationFailure.unknown,
        isInitiating: false,
      );
      return null;
    }
  }

  /// Reset state for new payment initiation
  ///
  /// Clears all state. Call this when starting a completely new payment flow.
  void reset() {
    state = const PaymentInitiationState();
  }

  /// Clear error but preserve other state
  void clearError() {
    state = state.copyWith(
      failure: null,
      serverMessage: null,
      cooldownSeconds: null,
    );
  }

  /// Map a backend/transport error code to a typed failure. The code is the
  /// authority; only codes the app does not know fall back to the server
  /// message.
  PaymentInitiationFailure _mapFailure(String? code) {
    if (code == core.gone) {
      return PaymentInitiationFailure.paymentWindowClosed;
    }
    if (code == core.invalidPaymentStatus) {
      return PaymentInitiationFailure.invalidStatus;
    }
    if (code == core.referenceRequired) {
      return PaymentInitiationFailure.referenceRequired;
    }
    if (core.isTransportFailureCode(code)) {
      return PaymentInitiationFailure.transportFailure;
    }
    return PaymentInitiationFailure.unknown;
  }

  core.ILoggerService? get _logger => ref.read(core.loggerServiceProvider);
}
