import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_validation_result.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/repositories/i_discount_repository.dart';

/// Use case untuk validasi discount code.
///
/// Backend authority: delegates validation to POST /api/v1/discounts/validate.
/// The backend resolves the seller, product, unit price, and product subtotal
/// from `source_type` + `source_id` + `quantity`; the client submits only the
/// transaction context and the code.
///
/// Mobile never calculates discount amounts. It surfaces the backend application
/// result and distinguishes business rejections from system failures.
class ValidateDiscountUseCase {
  final IDiscountRepository _repository;

  ValidateDiscountUseCase(this._repository);

  Future<Result<DiscountValidationResult>> call(
    ValidateDiscountParams params,
  ) async {
    try {
      final result = await _repository.validateDiscountCode(
        code: params.code,
        sourceType: params.sourceType,
        sourceId: params.sourceId,
        quantity: params.quantity,
      );

      return result.fold(
        (_) {
          final code = result.errorCode;
          final businessFailure = _businessFailure(code);
          if (businessFailure != null) {
            return Result.success(
              DiscountValidationResult.error(businessFailure, code: code),
            );
          }
          return Result.success(
            DiscountValidationResult.error(
              _systemFailure(code),
              code: code,
              isSystemError: true,
            ),
          );
        },
        (application) => Result.success(
          DiscountValidationResult.success(application: application),
        ),
      );
    } catch (_) {
      return Result.success(
        DiscountValidationResult.error(
          DiscountValidationFailure.system,
          isSystemError: true,
        ),
      );
    }
  }

  static DiscountValidationFailure? _businessFailure(String? code) {
    switch (code) {
      case 'INVALID_DISCOUNT_CODE':
        return DiscountValidationFailure.invalidCode;
      case 'DISCOUNT_INACTIVE':
        return DiscountValidationFailure.inactive;
      case 'DISCOUNT_EXPIRED':
        return DiscountValidationFailure.expired;
      case 'TOTAL_USAGE_LIMIT_EXCEEDED':
        return DiscountValidationFailure.usageLimitExceeded;
      case 'MIN_PURCHASE_NOT_MET':
        return DiscountValidationFailure.minPurchaseNotMet;
      case 'DISCOUNT_INVALID':
        return DiscountValidationFailure.notApplicableToOrder;
      case 'DISCOUNT_CONTEXT_UNAVAILABLE':
        return DiscountValidationFailure.contextUnavailable;
    }
    return null;
  }

  static DiscountValidationFailure _systemFailure(String? code) =>
      isTransportFailureCode(code)
      ? DiscountValidationFailure.network
      : DiscountValidationFailure.system;
}

class ValidateDiscountParams {
  final String code;
  final String sourceType;
  final String sourceId;
  final int quantity;

  const ValidateDiscountParams({
    required this.code,
    required this.sourceType,
    required this.sourceId,
    required this.quantity,
  });
}
