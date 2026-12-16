import 'package:hishumi/domains/commerce/pricing/discount/domain/discount_code_contract.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for the typed discount-code contract error.
String discountCodeErrorMessage(
  AppLocalizations l10n,
  DiscountCodeError error,
) {
  switch (error) {
    case DiscountCodeError.required:
      return l10n.discountCodeRequired;
    case DiscountCodeError.invalidCharacters:
      return l10n.discountCodeInvalidChars;
    case DiscountCodeError.tooShort:
      return l10n.discountCodeTooShort;
    case DiscountCodeError.tooLong:
      return l10n.discountCodeTooLong;
  }
}
