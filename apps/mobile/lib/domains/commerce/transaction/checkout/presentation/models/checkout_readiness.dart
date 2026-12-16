/// Checkout Readiness Projection
///
/// **CHECKOUT OWNS NO PRICING.** This projection answers exactly one question:
/// "may the buyer press 'Buat Pesanan' right now, and if not, why?"
///
/// It is a PURE projection of facts that already exist on the checkout screen
/// (prerequisites + the applied backend preview + its request identity). It
/// duplicates no backend state and creates no second pricing producer.
///
/// READINESS INVARIANT:
///   ready
///     ⟺ product identity present
///       AND address present
///       AND a recipient name is filled in
///       AND a recipient phone is filled in with a valid canonical format
///       AND (shipping option selected when the checkout is option-driven)
///       AND a backend preview HAS been applied
///       AND that preview still matches the current preview inputs
///       AND its pricing token is not expired
///       AND that token is usable (non-empty)
///       AND (a payment method is selected WHEN this checkout binds one at
///           creation — auction bid-win does NOT: its method is chosen at
///           Order Detail and the first payment binds it)
///
/// The recipient contact facts are REQUIRED prerequisites (Owner canonical):
/// the backend rejects a blank name and a blank/invalid phone — there is no
/// username/profile fallback. The projection only consumes the facts; it never
/// derives a contact value.
///
/// `forSale.price` is NEVER an input to this projection: a local price can
/// never make checkout ready.
library;

/// The truthful readiness of the checkout pricing step.
///
/// The order of [CheckoutReadiness.values] is NOT a precedence order; use
/// [evaluateCheckoutReadiness] for precedence.
enum CheckoutReadiness {
  /// The product authority id is missing, so no backend preview is possible.
  missingProduct,

  /// No saved shipping address has been selected yet.
  missingAddress,

  /// The required recipient name has not been filled in.
  missingRecipientName,

  /// The required recipient phone has not been filled in.
  missingRecipientPhone,

  /// The recipient phone is filled in but does not match the canonical
  /// Indonesian phone format.
  invalidRecipientPhone,

  /// The checkout is shipping-option driven and no option is selected yet.
  missingShipping,

  /// Prerequisites are complete but no current backend preview is available.
  loading,

  /// The preview request failed and no applicable preview exists.
  error,

  /// A preview exists but it was computed for DIFFERENT inputs.
  stale,

  /// The applied preview's pricing token has expired.
  expired,

  /// The pre-order payment methods are being loaded for the current token.
  /// (Only exists on checkouts that bind a method at creation; bid-win never
  /// loads pre-order methods.)
  loadingPaymentMethods,

  /// The pre-order payment methods failed to load (method-binding checkouts
  /// only).
  paymentMethodsError,

  /// The backend offers NO payment method for this token (method-binding
  /// checkouts only). This is a distinct, honest state from "choose one":
  /// the buyer cannot act on a selection that does not exist.
  paymentMethodsUnavailable,

  /// The methods are available but the buyer has not selected one yet
  /// (method-binding checkouts only; never reached for auction bid-win).
  missingPaymentMethod,

  /// The token-bound shipping quote is no longer usable (expired, superseded,
  /// used, or invalidated). The backend rejects it at order creation.
  shippingQuoteUnavailable,

  /// The selected address does not match the quote's locked destination.
  /// The quote is NOT rewritten to follow the buyer.
  shippingQuoteAddressMismatch,

  /// A current, non-expired backend preview exists AND a payment method is
  /// selected, so the buyer knows the final payable. Checkout may proceed.
  ready;

  /// Whether the buyer may proceed to order creation.
  bool get isReady => this == CheckoutReadiness.ready;

  /// Whether a pricing refresh can move this state forward.
  bool get isRefreshable =>
      this == CheckoutReadiness.error ||
      this == CheckoutReadiness.stale ||
      this == CheckoutReadiness.expired ||
      this == CheckoutReadiness.paymentMethodsError ||
      this == CheckoutReadiness.paymentMethodsUnavailable;
}

/// Facts that determine checkout readiness.
///
/// Every field is derived from the checkout screen's own state or from the
/// applied backend preview. No money is computed here.
class CheckoutReadinessInputs {
  /// Canonical product authority id is available.
  final bool hasProductId;

  /// A saved shipping address is selected.
  final bool hasAddress;

  /// The required per-order recipient name is filled in.
  final bool hasRecipientName;

  /// The required per-order recipient phone is filled in.
  final bool hasRecipientPhone;

  /// The recipient phone matches the canonical phone format.
  final bool isRecipientPhoneValid;

  /// This checkout requires a shipping option selection (standard mode, i.e.
  /// not a seller shipping quote).
  final bool requiresShippingSelection;

  /// A shipping option is selected.
  final bool hasShippingSelection;

  /// A backend preview has been applied to the screen.
  final bool hasPreview;

  /// The applied preview was computed for the CURRENT preview inputs.
  final bool isPreviewCurrent;

  /// The applied preview's pricing token is expired.
  final bool isPreviewExpired;

  /// The applied preview carries a usable (non-empty) pricing token.
  final bool hasPricingToken;

  /// A preview request is currently in flight.
  final bool isLoadingPreview;

  /// The last preview request failed.
  final bool hasPreviewError;

  /// The pre-order payment methods are currently being loaded.
  final bool isLoadingPaymentMethods;

  /// The pre-order payment methods request failed.
  final bool hasPaymentMethodsError;

  /// The loaded pre-order pricing offers at least one method to choose from.
  /// False only when the backend genuinely returned an empty method list.
  final bool hasPaymentMethods;

  /// A payment method is selected from the loaded pre-order pricing.
  final bool hasSelectedPaymentMethod;

  /// Whether THIS checkout binds a payment method at order creation.
  /// True for for_sale and auction buy-now; FALSE for auction bid-win, whose
  /// method is chosen at Order Detail and bound by the first payment — so the
  /// payment-method states never gate its readiness.
  final bool requiresPaymentMethodSelection;

  /// This checkout is driven by a manual shipping quote (token-bound mode).
  final bool isShippingQuoteCheckout;

  /// The token-bound quote is still buyer-usable per the server projection.
  final bool shippingQuoteUsable;

  /// The selected address matches the quote's locked destination IDs.
  final bool shippingQuoteAddressMatches;

  const CheckoutReadinessInputs({
    required this.hasProductId,
    required this.hasAddress,
    required this.hasRecipientName,
    required this.hasRecipientPhone,
    required this.isRecipientPhoneValid,
    required this.requiresShippingSelection,
    required this.hasShippingSelection,
    required this.hasPreview,
    required this.isPreviewCurrent,
    required this.isPreviewExpired,
    required this.hasPricingToken,
    required this.isLoadingPreview,
    required this.hasPreviewError,
    this.isLoadingPaymentMethods = false,
    this.hasPaymentMethodsError = false,
    this.hasPaymentMethods = true,
    this.hasSelectedPaymentMethod = false,
    this.requiresPaymentMethodSelection = true,
    this.isShippingQuoteCheckout = false,
    this.shippingQuoteUsable = true,
    this.shippingQuoteAddressMatches = true,
  });
}

/// Resolves the single truthful readiness state.
///
/// PRECEDENCE:
///  1. Pricing prerequisites (most actionable for the buyer) — product,
///     address, shipping selection.
///  2. No applied preview → the last failure is shown only when it is the
///     real blocker; otherwise the state is [CheckoutReadiness.loading].
///  3. An applied preview → a preview computed for other inputs is stale
///     (while it is being refreshed the honest state is
///     [CheckoutReadiness.loading], not a permanently stale banner); then
///     expired; then a preview without a usable token is unusable
///     ([CheckoutReadiness.error]).
///  4. Token-bound quote lifecycle/destination.
///  5. Recipient contact (explicit name + phone, canonical phone format).
///  6. Payment-method binding (method-binding checkouts only).
CheckoutReadiness evaluateCheckoutReadiness(CheckoutReadinessInputs inputs) {
  if (!inputs.hasProductId) {
    return CheckoutReadiness.missingProduct;
  }
  if (!inputs.hasAddress) {
    return CheckoutReadiness.missingAddress;
  }
  if (inputs.requiresShippingSelection && !inputs.hasShippingSelection) {
    return CheckoutReadiness.missingShipping;
  }
  if (!inputs.hasPreview) {
    return inputs.hasPreviewError
        ? CheckoutReadiness.error
        : CheckoutReadiness.loading;
  }
  if (!inputs.isPreviewCurrent) {
    return inputs.isLoadingPreview
        ? CheckoutReadiness.loading
        : CheckoutReadiness.stale;
  }
  if (inputs.isPreviewExpired) {
    return CheckoutReadiness.expired;
  }
  if (!inputs.hasPricingToken) {
    // The backend preview cannot drive an order without its snapshot token.
    return CheckoutReadiness.error;
  }
  // Quote lifecycle + destination lock are server-owned facts carried by the
  // token-bound projection. The buyer can fix the address; an unusable quote
  // requires a new offer from the seller.
  if (inputs.isShippingQuoteCheckout) {
    if (!inputs.shippingQuoteUsable) {
      return CheckoutReadiness.shippingQuoteUnavailable;
    }
    if (!inputs.shippingQuoteAddressMatches) {
      return CheckoutReadiness.shippingQuoteAddressMismatch;
    }
  }
  // Recipient contact is a REQUIRED, buyer-owned prerequisite. It is checked
  // after the pricing/quote facts (so the pricing indicator keeps telling the
  // truth while prices load or fail) and before payment-method selection.
  if (!inputs.hasRecipientName) {
    return CheckoutReadiness.missingRecipientName;
  }
  if (!inputs.hasRecipientPhone) {
    return CheckoutReadiness.missingRecipientPhone;
  }
  if (!inputs.isRecipientPhoneValid) {
    return CheckoutReadiness.invalidRecipientPhone;
  }
  // Payment-method binding is a creation-time rule of method-binding
  // checkouts only. Auction bid-win creates the order unbound — its method
  // is chosen at Order Detail — so these states never gate it.
  if (inputs.requiresPaymentMethodSelection) {
    if (inputs.hasPaymentMethodsError) {
      return CheckoutReadiness.paymentMethodsError;
    }
    if (inputs.isLoadingPaymentMethods) {
      return CheckoutReadiness.loadingPaymentMethods;
    }
    if (!inputs.hasPaymentMethods) {
      // An empty method list is NOT "choose one": no choice exists. Asking the
      // buyer to select would be an impossible instruction.
      return CheckoutReadiness.paymentMethodsUnavailable;
    }
    if (!inputs.hasSelectedPaymentMethod) {
      return CheckoutReadiness.missingPaymentMethod;
    }
  }
  return CheckoutReadiness.ready;
}
