import 'package:hishumi/domains/commerce/transaction/checkout/data/repositories/checkout_repository_impl.dart'
    show CheckoutFailure;
import 'package:hishumi/generated/app_localizations.dart';

/// Resolves a typed checkout failure to localized copy.
String checkoutFailureMessage(AppLocalizations l10n, CheckoutFailure failure) {
  return switch (failure) {
    CheckoutFailure.invalidProduct => l10n.checkoutSelectAnotherProduct,
    CheckoutFailure.invalidPricingToken => l10n.checkoutHonestyTokenInvalidBody,
    CheckoutFailure.invalidResponse => l10n.checkoutInvalidResponse,
    CheckoutFailure.productNotFound => l10n.checkoutProductNotFound,
    CheckoutFailure.resourceConflict => l10n.checkoutResourceConflict,
    CheckoutFailure.validationFailed => l10n.checkoutValidationFailed,
    CheckoutFailure.network => l10n.checkoutNetworkError,
    CheckoutFailure.server => l10n.checkoutServerError,
    CheckoutFailure.unexpected ||
    CheckoutFailure.unknown => l10n.checkoutUnexpectedError,
    CheckoutFailure.incompleteResponse => l10n.checkoutIncompleteResponse,
    CheckoutFailure.pricingTokenExpired => l10n.checkoutTokenExpiredBody,
    CheckoutFailure.productUnavailable => l10n.checkoutProductSoldOut,
    CheckoutFailure.shippingInvalid || CheckoutFailure.addressInvalid =>
      l10n.checkoutHonestyShippingAddressInvalidBody,
    CheckoutFailure.previewInvalid => l10n.checkoutPreviewInvalid,
    CheckoutFailure.discountRejected => l10n.checkoutPromoInvalidBody,
    CheckoutFailure.commerceRestricted => l10n.checkoutCommerceRestricted,
    CheckoutFailure.shippingQuoteNotFound => l10n.checkoutQuoteNotFoundBody,
    CheckoutFailure.shippingQuoteExpired => l10n.checkoutQuoteExpiredBody,
    CheckoutFailure.shippingQuoteUnavailable ||
    CheckoutFailure.shippingQuoteGeneric => l10n.checkoutQuoteInvalidBody,
    CheckoutFailure.shippingQuoteAddressMismatch =>
      l10n.checkoutQuoteAddressMismatchBody,
    CheckoutFailure.shippingQuoteMismatch => l10n.checkoutQuoteMismatchBody,
    CheckoutFailure.recipientNameRequired => l10n.checkoutRecipientNameRequired,
    CheckoutFailure.recipientPhoneRequired =>
      l10n.checkoutRecipientPhoneRequired,
  };
}
