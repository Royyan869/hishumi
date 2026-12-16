import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/data/repositories/checkout_repository_impl.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/domain/entities/checkout_request.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/domain/entities/checkout_response.dart';
import 'package:uuid/uuid.dart';

/// Create Order Use Case
///
/// **DOMAIN:** Commerce → Transaction → Checkout
/// **RESPONSIBILITY:** Handle order creation with idempotency
/// **BOUNDARY:** Encapsulates order creation business logic
Result<T> _fail<T>(CheckoutFailure failure) =>
    Result.error(failure.name, code: failure.name);

class CreateOrderUseCase {
  final CheckoutRepository _repository;

  CreateOrderUseCase(this._repository);

  /// UUID v4 generator for idempotency keys
  static const _uuid = Uuid();

  /// Generates the idempotency key for one checkout attempt.
  ///
  /// The caller owns the lifetime: it must reuse the SAME key for every retry
  /// of that attempt and discard it only after the order is confirmed, so a
  /// lost response can never turn into a duplicate order.
  static String newIdempotencyKey() => _uuid.v4();

  /// Execute the use case
  ///
  /// Creates an order with the given checkout request.
  /// Generates a UUID v4 idempotency key for safe retries.
  Future<Result<CheckoutResponse>> call(
    CheckoutRequest request, {
    String? idempotencyKey,
  }) async {
    try {
      final validation = validateRequest(request);
      if (validation.isError) {
        return Result.error(
          validation.error ?? CheckoutFailure.validationFailed.name,
          code: validation.errorCode,
        );
      }

      // Generate idempotency key if not provided
      final key = idempotencyKey ?? _uuid.v4();

      final response = await _repository.createOrder(
        request,
        idempotencyKey: key,
      );

      return Result.success(response);
    } on CheckoutException catch (e) {
      // Preserve the API reason code so the call site can react to gating
      // signals like EMAIL_VERIFICATION_REQUIRED.
      return Result.error(e.failure.name, code: e.code ?? e.failure.name);
    } catch (e) {
      return Result.error(CheckoutFailure.unexpected.name);
    }
  }

  /// Validate checkout request
  ///
  /// Business Rules:
  /// - productId must not be empty
  /// - forSaleId must not be empty
  /// - pricingToken must not be empty
  /// - shippingAddress must be valid
  Result<void> validateRequest(CheckoutRequest request) {
    if (request.productId == null || request.productId!.isEmpty) {
      return _fail(CheckoutFailure.invalidProduct);
    }

    if (request.forSaleId.isEmpty) {
      return _fail(CheckoutFailure.invalidProduct);
    }

    if (request.pricingToken.isEmpty) {
      return _fail(CheckoutFailure.invalidPricingToken);
    }

    // RECIPIENT CONTACT: REQUIRED and explicit. The backend rejects missing
    // values; blocking here keeps a known-invalid submission from ever leaving
    // the device (no username/profile fallback exists).
    if (request.recipientName.trim().isEmpty) {
      return _fail(CheckoutFailure.recipientNameRequired);
    }

    if (request.recipientPhone.trim().isEmpty) {
      return _fail(CheckoutFailure.recipientPhoneRequired);
    }

    // Additional validation can be added here
    return Result.success(null);
  }
}
