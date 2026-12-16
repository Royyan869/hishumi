import 'package:equatable/equatable.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_application.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';

/// Typed failure vocabulary for discount-code validation.
///
/// Display copy lives in the ARB catalog and is resolved by presentation; the
/// domain never owns sentences.
enum DiscountValidationFailure {
  codeRequired,
  codeInvalidCharacters,
  codeTooShort,
  codeTooLong,
  invalidCode,
  inactive,
  expired,
  usageLimitExceeded,
  minPurchaseNotMet,
  notApplicableToOrder,
  contextUnavailable,
  network,
  system,
}

/// Result of discount validation.
///
/// Success carries the backend-resolved application (product subtotal,
/// discount amount, and discounted product amount). Failure carries a typed
/// [failure] plus the machine code that produced it, so the UI can distinguish
/// an invalid code from a system failure without storing display copy.
class DiscountValidationResult extends Equatable {
  final bool isValid;
  final DiscountApplication? application;
  final DiscountValidationFailure? failure;
  final String? errorCode;
  final bool isSystemError;

  const DiscountValidationResult({
    required this.isValid,
    this.application,
    this.failure,
    this.errorCode,
    this.isSystemError = false,
  });

  Discount? get discount => application?.discount;
  double get discountAmount => application?.discountAmount.toDouble() ?? 0;
  int get discountAmountInt => application?.discountAmount ?? 0;
  int get subtotal => application?.subtotal ?? 0;
  int get discountedProductAmount => application?.discountedProductAmount ?? 0;
  int get unitPrice => application?.unitPrice ?? 0;
  int get quantity => application?.quantity ?? 0;

  DiscountValidationResult withPricing({
    required int unitPrice,
    required int quantity,
    required int subtotal,
    required int discountAmount,
    required int discountedProductAmount,
  }) {
    final current = application;
    if (current == null || !isValid) return this;
    return DiscountValidationResult(
      isValid: true,
      application: current.withPricing(
        unitPrice: unitPrice,
        quantity: quantity,
        subtotal: subtotal,
        discountAmount: discountAmount,
        discountedProductAmount: discountedProductAmount,
      ),
    );
  }

  /// Factory for success result.
  factory DiscountValidationResult.success({
    required DiscountApplication application,
  }) {
    return DiscountValidationResult(isValid: true, application: application);
  }

  /// Factory for a typed rejection (business rule or system failure).
  factory DiscountValidationResult.error(
    DiscountValidationFailure failure, {
    String? code,
    bool isSystemError = false,
  }) {
    return DiscountValidationResult(
      isValid: false,
      failure: failure,
      errorCode: code,
      isSystemError: isSystemError,
    );
  }

  @override
  List<Object?> get props => [
    isValid,
    application,
    failure,
    errorCode,
    isSystemError,
  ];
}
