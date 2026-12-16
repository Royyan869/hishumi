import 'package:hishumi/domains/commerce/transaction/checkout/presentation/models/checkout_readiness.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for the checkout readiness projection.
///
/// The readiness enum owns typed business truth only; all display copy lives
/// in the l10n catalog and is resolved here.
String checkoutReadinessTitle(
  AppLocalizations l10n,
  CheckoutReadiness readiness,
) {
  switch (readiness) {
    case CheckoutReadiness.missingProduct:
      return l10n.checkoutReadinessMissingProductTitle;
    case CheckoutReadiness.missingAddress:
      return l10n.checkoutReadinessMissingAddressTitle;
    case CheckoutReadiness.missingRecipientName:
      return l10n.checkoutReadinessMissingRecipientNameTitle;
    case CheckoutReadiness.missingRecipientPhone:
      return l10n.checkoutReadinessMissingRecipientPhoneTitle;
    case CheckoutReadiness.invalidRecipientPhone:
      return l10n.checkoutReadinessInvalidRecipientPhoneTitle;
    case CheckoutReadiness.missingShipping:
      return l10n.checkoutReadinessMissingShippingTitle;
    case CheckoutReadiness.loading:
      return l10n.checkoutReadinessLoadingTitle;
    case CheckoutReadiness.error:
      return l10n.checkoutReadinessErrorTitle;
    case CheckoutReadiness.stale:
      return l10n.checkoutReadinessStaleTitle;
    case CheckoutReadiness.expired:
      return l10n.checkoutReadinessExpiredTitle;
    case CheckoutReadiness.loadingPaymentMethods:
      return l10n.checkoutReadinessLoadingPaymentMethodsTitle;
    case CheckoutReadiness.paymentMethodsError:
      return l10n.checkoutReadinessPaymentMethodsErrorTitle;
    case CheckoutReadiness.paymentMethodsUnavailable:
      return l10n.checkoutReadinessPaymentMethodsUnavailableTitle;
    case CheckoutReadiness.missingPaymentMethod:
      return l10n.checkoutReadinessMissingPaymentMethodTitle;
    case CheckoutReadiness.shippingQuoteUnavailable:
      return l10n.checkoutQuoteInvalidTitle;
    case CheckoutReadiness.shippingQuoteAddressMismatch:
      return l10n.checkoutReadinessQuoteAddressMismatchTitle;
    case CheckoutReadiness.ready:
      return l10n.checkoutReadinessReadyTitle;
  }
}

String checkoutReadinessMessage(
  AppLocalizations l10n,
  CheckoutReadiness readiness,
) {
  switch (readiness) {
    case CheckoutReadiness.missingProduct:
      return l10n.checkoutReadinessMissingProductMessage;
    case CheckoutReadiness.missingAddress:
      return l10n.checkoutSelectAddressFirst;
    case CheckoutReadiness.missingRecipientName:
      return l10n.checkoutReadinessMissingRecipientNameMessage;
    case CheckoutReadiness.missingRecipientPhone:
      return l10n.checkoutReadinessMissingRecipientPhoneMessage;
    case CheckoutReadiness.invalidRecipientPhone:
      return l10n.checkoutReadinessInvalidRecipientPhoneMessage;
    case CheckoutReadiness.missingShipping:
      return l10n.checkoutReadinessMissingShippingMessage;
    case CheckoutReadiness.loading:
      return l10n.checkoutReadinessLoadingMessage;
    case CheckoutReadiness.error:
    case CheckoutReadiness.paymentMethodsError:
      return l10n.checkoutReadinessRetryMessage;
    case CheckoutReadiness.stale:
      return l10n.checkoutReadinessStaleMessage;
    case CheckoutReadiness.expired:
      return l10n.checkoutReadinessExpiredMessage;
    case CheckoutReadiness.loadingPaymentMethods:
      return l10n.checkoutReadinessLoadingPaymentMethodsMessage;
    case CheckoutReadiness.paymentMethodsUnavailable:
      return l10n.checkoutReadinessPaymentMethodsUnavailableMessage;
    case CheckoutReadiness.missingPaymentMethod:
      return l10n.checkoutReadinessMissingPaymentMethodMessage;
    case CheckoutReadiness.shippingQuoteUnavailable:
      return l10n.checkoutReadinessQuoteUnavailableMessage;
    case CheckoutReadiness.shippingQuoteAddressMismatch:
      return l10n.checkoutReadinessQuoteAddressMismatchMessage;
    case CheckoutReadiness.ready:
      return '';
  }
}
