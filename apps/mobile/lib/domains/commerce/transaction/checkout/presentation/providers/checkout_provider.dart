/// Checkout Provider
///
/// State management for checkout flow using Riverpod 3.x
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/api/api_error_codes.dart' as api_codes;
import 'package:hishumi/domains/commerce/transaction/checkout/domain/entities/checkout_request.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/domain/entities/checkout_response.dart';
// Re-exports CheckoutException (defined next to the repository implementation).
import 'package:hishumi/domains/commerce/transaction/checkout/data/checkout_providers.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/domain/usecases/checkout_usecase_providers.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/domain/usecases/create_order_usecase.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/presentation/providers/checkout_state.dart';
import 'package:hishumi/core/core.dart';

// =============================================================================
// CHECKOUT NOTIFIER
// =============================================================================

/// Checkout Notifier for managing checkout UI state
class CheckoutNotifier extends Notifier<CheckoutState> {
  ILoggerService? get _logger => ref.read(loggerServiceProvider);

  @override
  CheckoutState build() {
    return const CheckoutState();
  }

  /// Create order with the given checkout request
  ///
  /// Uses usecase for business logic and idempotency management.
  Future<CheckoutResponse?> createOrder(CheckoutRequest request) async {
    // ONE key per checkout attempt: reuse the key kept from a failed attempt
    // (the order may already exist even when the response was lost) and only
    // generate a new one for a genuinely new attempt.
    final idempotencyKey =
        state.idempotencyKey ?? CreateOrderUseCase.newIdempotencyKey();

    // Set loading state and persist the key so a retry reuses it.
    state = state.copyWith(
      isCreatingOrder: true,
      failure: null,
      idempotencyKey: idempotencyKey,
    );

    try {
      // Use usecase for order creation
      final createOrderUseCase = ref.read(createOrderUseCaseProvider);
      final result = await createOrderUseCase(
        request,
        idempotencyKey: idempotencyKey,
      );

      if (result.isError) {
        // DUPLICATE_IDEMPOTENCY_KEY proves the stored key is bound to a
        // DIFFERENT purchase (same-intent retries recover as 201 and never
        // land here). The key is poisoned for this checkout: rotate it so
        // the next user-initiated submit starts a fresh idempotency scope
        // instead of 409ing forever. Same-intent retries keep their key.
        final rotateKey =
            result.errorCode == api_codes.duplicateIdempotencyKey;
        state = state.copyWith(
          isCreatingOrder: false,
          failure:
              checkoutFailureFromCode(result.errorCode) ??
              CheckoutFailure.unknown,
          errorCode: result.errorCode,
          clearIdempotencyKey: rotateKey,
        );
        return null;
      }

      final response = result.data!;
      _logger?.info('Order created successfully: ${response.orderId}');
      // The attempt is confirmed: discard its key so the next order starts a
      // new idempotency scope.
      state = state.copyWith(isCreatingOrder: false, clearIdempotencyKey: true);
      return response;
    } on CheckoutException catch (e) {
      _logger?.error('Failed to create order: ${e.message}');
      // Preserve the structured error code so the UI can branch on
      // COMMERCE_RESTRICTED, EMAIL_VERIFICATION_REQUIRED, etc.
      // Rotate a poisoned key the same way as the Result path above.
      state = state.copyWith(
        isCreatingOrder: false,
        failure: e.failure,
        errorCode: e.code,
        clearIdempotencyKey: e.code == api_codes.duplicateIdempotencyKey,
      );
      return null;
    } catch (e, stackTrace) {
      _logger?.error('Failed to create order: $e', stackTrace: stackTrace);
      // Keep idempotency key for potential retry
      state = state.copyWith(
        isCreatingOrder: false,
        failure: CheckoutFailure.unexpected,
      );
      return null;
    }
  }

  /// Clear error but preserve idempotency key for retry
  void clearError() {
    state = state.copyWith(failure: null);
  }
}

// =============================================================================
// CHECKOUT STATE PROVIDER
// =============================================================================

/// Checkout State Provider
/// Usage: ref.watch(checkoutNotifierProvider) to get state
///        ref.read(checkoutNotifierProvider.notifier).createOrder(...) to create order
final checkoutNotifierProvider =
    NotifierProvider<CheckoutNotifier, CheckoutState>(CheckoutNotifier.new);
