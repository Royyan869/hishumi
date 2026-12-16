import 'package:hishumi/domains/commerce/pricing/discount/domain/use_cases/create_discount_use_case.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Resolves a typed create-discount failure to localized copy.
String createDiscountFailureMessage(
  AppLocalizations l10n,
  CreateDiscountFailure failure,
) {
  return switch (failure) {
    CreateDiscountFailure.codeAlreadyUsed => l10n.discountCreateCodeAlreadyUsed,
    CreateDiscountFailure.expiryNotFuture => l10n.discountCreateExpiryNotFuture,
    CreateDiscountFailure.percentageOutOfRange =>
      l10n.discountCreatePercentageOutOfRange,
    CreateDiscountFailure.amountNotPositive =>
      l10n.discountCreateAmountNotPositive,
    CreateDiscountFailure.sellerIdRequired => l10n.discountCreateSellerRequired,
    CreateDiscountFailure.unexpected => l10n.discountCreateFailed,
  };
}

/// Maps a `Result.errorCode` back to the typed failure vocabulary.
CreateDiscountFailure? createDiscountFailureFromCode(String? code) {
  for (final failure in CreateDiscountFailure.values) {
    if (failure.name == code) return failure;
  }
  return null;
}
