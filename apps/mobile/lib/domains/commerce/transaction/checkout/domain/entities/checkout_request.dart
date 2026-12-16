import 'package:equatable/equatable.dart';

/// Checkout Request for creating a direct buy order
/// Carries both the product authority ID and the for-sale surface ID.
///
/// PRICING TOKEN: Must include the pricing_token from preview response
/// to ensure the order uses the exact same pricing snapshot that was shown to the user.
///
/// ADDRESS: Backend expects address_id (UUID of a saved address), NOT an inline
/// shipping_address object. Use the address picker to select a saved address.
///
/// AUCTION CHECKOUT: Optional auctionId for auction checkout (winning bid or buy now)
class CheckoutRequest extends Equatable {
  /// Canonical Product authority ID.
  /// Must be provided by the upstream sale/product surface.
  final String? productId;

  /// Canonical for-sale surface ID.
  /// This is the sale surface / source_id authority.
  final String forSaleId;
  final int quantity;
  final String? notes;

  /// Saved address ID — backend resolves the full address from this UUID.
  final String addressId;

  /// PRICING TOKEN: Required snapshot ID from preview response
  /// Backend validates this token and uses the stored pricing snapshot
  /// Order creation will fail without a valid pricing token
  final String pricingToken;

  /// PAYMENT METHOD: the canonical method the buyer selected BEFORE order
  /// creation (from GET /payments/pre-order-methods). The backend computes the
  /// buyer fee from this method and binds the final amount onto the order, so
  /// the pre-order total the buyer saw cannot silently change.
  ///
  /// NULL for auction bid-win orders (Owner canonical): the winner chooses the
  /// method at Order Detail and the first POST /payments binds it. The backend
  /// REJECTS a method on bid-win order creation — there is no default or
  /// fallback method.
  final String? paymentMethodCode;

  /// PAYMENT METHOD QUOTE VERSION: the backend fee-configuration version of
  /// the selected pre-order quote. POST /orders rejects the order if the method
  /// fee changed after this quote was disclosed. Null for auction bid-win.
  final String? paymentMethodQuoteVersion;

  /// AUCTION ID: Optional auction context for auction checkout (winning bid or buy now)
  final String? auctionId;

  /// CHAT COMMERCE CONTEXT: Optional context for negotiation checkout
  final String? negotiationId;

  /// SHIPPING QUOTE ID: Optional shipping quote ID from seller's manual quote
  /// When provided, the preview and order will use the seller's quoted shipping price
  /// instead of standard forSale shipping options
  final String? shippingQuoteId;

  /// SHIPPING OPTION ID: Standard shipping option selected by buyer.
  /// Required when shippingQuoteId is not provided.
  /// Mutually exclusive with shippingQuoteId.
  final String? shippingOptionId;

  /// RECIPIENT NAME: REQUIRED, explicit per-order recipient name.
  ///
  /// OWNER CANONICAL: the checkout field always starts empty, is never seeded
  /// from `user_profiles.username` / the account name / the address, and the
  /// buyer must fill it on every checkout. The value is frozen on the order and
  /// never writes back to the profile or address book. The backend rejects a
  /// missing/blank name — there is NO username fallback.
  final String recipientName;

  /// RECIPIENT PHONE: REQUIRED, explicit per-order recipient phone.
  ///
  /// The checkout field is seeded from `users.phone_number` ONLY as an initial
  /// value; the buyer may change it (or clear it, in which case validation
  /// blocks submission instead of silently restoring the profile number). The
  /// value is frozen on the order and never writes back to the profile. The
  /// backend rejects a missing/blank/invalid phone — there is NO profile
  /// fallback.
  final String recipientPhone;

  const CheckoutRequest({
    this.productId,
    required this.forSaleId,
    this.quantity = 1,
    this.notes,
    required this.addressId,
    required this.pricingToken,
    this.paymentMethodCode,
    this.paymentMethodQuoteVersion,
    this.auctionId,
    this.negotiationId,
    this.shippingQuoteId,
    this.shippingOptionId,
    required this.recipientName,
    required this.recipientPhone,
  });

  // NOTE: the unused `copyWith` was purged. A checkout request is built exactly
  // once per submission from the screen state (the pricing token must belong to
  // the applied preview), so a mutator only invited building a request whose
  // token no longer matched its inputs.

  @override
  List<Object?> get props => [
    productId,
    forSaleId,
    quantity,
    notes,
    addressId,
    pricingToken,
    paymentMethodCode,
    paymentMethodQuoteVersion,
    auctionId,
    negotiationId,
    shippingQuoteId,
    shippingOptionId,
    recipientName,
    recipientPhone,
  ];
}
