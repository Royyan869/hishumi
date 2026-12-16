import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_validation_result.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/use_cases/validate_discount_update_use_case.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Resolves a typed discount-validation failure to localized copy.
String discountValidationFailureMessage(
  AppLocalizations l10n,
  DiscountValidationFailure failure,
) {
  return switch (failure) {
    DiscountValidationFailure.codeRequired => l10n.discountCodeRequired,
    DiscountValidationFailure.codeInvalidCharacters =>
      l10n.discountCodeInvalidChars,
    DiscountValidationFailure.codeTooShort => l10n.discountCodeTooShort,
    DiscountValidationFailure.codeTooLong => l10n.discountCodeTooLong,
    DiscountValidationFailure.invalidCode => l10n.discountInvalidCode,
    DiscountValidationFailure.inactive => l10n.discountInactive,
    DiscountValidationFailure.expired => l10n.discountExpired,
    DiscountValidationFailure.usageLimitExceeded =>
      l10n.discountUsageLimitExceeded,
    DiscountValidationFailure.minPurchaseNotMet =>
      l10n.discountMinPurchaseNotMet,
    DiscountValidationFailure.notApplicableToOrder =>
      l10n.discountNotApplicableForOrder,
    DiscountValidationFailure.contextUnavailable =>
      l10n.discountContextUnavailable,
    DiscountValidationFailure.network => l10n.discountCheckFailed,
    DiscountValidationFailure.system => l10n.discountSystemError,
  };
}

/// Resolves a typed discount-update validation failure to localized copy.
String discountUpdateFailureMessage(
  AppLocalizations l10n,
  DiscountUpdateFailure failure,
) {
  return switch (failure) {
    DiscountUpdateFailure.descriptionRequired =>
      l10n.discountUpdateDescriptionRequired,
    DiscountUpdateFailure.cannotShortenValidity =>
      l10n.discountUpdateCannotShortenValidity,
    DiscountUpdateFailure.usageLimitBelowCurrent =>
      l10n.discountUpdateUsageLimitBelowCurrent,
    DiscountUpdateFailure.unknown => l10n.discountUpdateValidationFailed,
  };
}
