import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';

/// Typed failure vocabulary for discount-update validation.
enum DiscountUpdateFailure {
  descriptionRequired,
  cannotShortenValidity,
  usageLimitBelowCurrent,
  unknown,
}

Result<T> _fail<T>(DiscountUpdateFailure failure) =>
    Result.error(failure.name, code: failure.name);

/// Validate Discount Update Use Case
///
/// **DOMAIN:** Commerce - Pricing - Discount domain
/// **RESPONSIBILITY:** Validate discount update operations
/// **BOUNDARY:** Ensures business rules for discount modifications are enforced
class ValidateDiscountUpdateUseCase {
  /// Execute the use case
  ///
  /// Validates discount update according to business rules:
  /// - Description cannot be empty
  /// - Used discounts cannot have validity period shortened
  /// - Used discounts cannot have usage limit decreased below current usage
  Result<void> call({
    required String description,
    required DateTime validUntil,
    required int? totalUsageLimit,
    required Discount originalDiscount,
  }) {
    // Business Rule: Description cannot be empty
    if (description.trim().isEmpty) {
      return _fail(DiscountUpdateFailure.descriptionRequired);
    }

    // Business Rule: For used discounts, restricted fields validation
    if (originalDiscount.currentUsageCount > 0) {
      // Cannot shorten validUntil for used discounts
      if (validUntil.isBefore(originalDiscount.validUntil)) {
        return _fail(DiscountUpdateFailure.cannotShortenValidity);
      }

      // Cannot decrease totalUsageLimit below current usage
      if (totalUsageLimit != null &&
          totalUsageLimit < originalDiscount.currentUsageCount) {
        return _fail(DiscountUpdateFailure.usageLimitBelowCurrent);
      }
    }

    return Result.success(null);
  }
}

/// Maps a `Result.errorCode` back to the typed update failure vocabulary.
DiscountUpdateFailure? discountUpdateFailureFromCode(String? code) {
  for (final failure in DiscountUpdateFailure.values) {
    if (failure.name == code) return failure;
  }
  return null;
}
