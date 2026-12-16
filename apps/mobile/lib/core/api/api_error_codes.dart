/// Canonical API error code constants.
///
/// Backend returns these as the `code` field inside the error envelope:
/// ```json
/// { "success": false, "error": { "code": "COMMERCE_RESTRICTED", "message": "..." } }
/// ```
///
/// Every mobile layer that branches on an error code MUST reference these
/// constants instead of raw string literals. This file is the single
/// authority for mobile error code identity.
library;

/// User's commerce activity is restricted by the backend governance layer.
///
/// HTTP 403 — backend enforced via `commercegov.IsUserRestricted(...)`.
/// This is NOT an account suspension/ban. The user can still browse and
/// use non-commerce features.
const String commerceRestricted = 'COMMERCE_RESTRICTED';

/// Global KYC approval is required before the transaction action can proceed.
///
/// HTTP 403 + code `KYC_REQUIRED` from the backend transaction gates:
/// - `POST /orders` (order creation at/above the lifetime purchase threshold)
/// - `POST /orders/:id/complete` (final completion safety gate)
/// - `POST /auctions/:id/bid` (bid requires approved Global KYC)
///
/// The read-only preflight contracts (`POST /orders/purchase-preflight`,
/// `GET /auctions/:id/bid-preflight`) return the same backend decision before
/// the first transaction CTA. The backend is the only authority for the
/// threshold and for KYC eligibility. Mobile must never calculate either
/// locally; it only presents the decision/rejection and routes the user to the
/// global `/settings/verification` surface for explicit retry after approval.
const String kycRequired = 'KYC_REQUIRED';

/// User's email has not been verified.
///
/// HTTP 403 — backend enforced email verification gate.
const String emailVerificationRequired = 'EMAIL_VERIFICATION_REQUIRED';

/// Idempotency key is bound to a different purchase intent.
///
/// HTTP 409 from `POST /orders` when the same `Idempotency-Key` is reused
/// with a purchase intent that differs from the order already stored under
/// that key (see backend `samePurchaseIntent`). The same key with the SAME
/// intent returns the existing order (201) instead — that path never
/// surfaces this code. On this code the stored key is poisoned for the
/// current checkout; the client must rotate it so the next submit starts a
/// fresh idempotency scope.
const String duplicateIdempotencyKey = 'DUPLICATE_IDEMPOTENCY_KEY';

/// BNR (Buyer Not Rated) auction restriction.
///
/// HTTP 403 — user previously won an auction but did not complete payment.
const String bnrAuctionRestricted = 'BNR_AUCTION_RESTRICTED';

/// Payment cannot be processed in its current state.
///
/// HTTP 409 — backend `INVALID_PAYMENT_STATUS` (`paymentrepo.ErrInvalidStatusTransition`).
/// The payment domain's only payment-specific rejection code.
const String invalidPaymentStatus = 'INVALID_PAYMENT_STATUS';

/// A payment reference is required.
///
/// HTTP 400 — backend `REFERENCE_REQUIRED` (`paymentrepo.ErrReferenceIDRequired`).
const String referenceRequired = 'REFERENCE_REQUIRED';

/// The order cannot transition in its current state.
///
/// HTTP 409 — backend `INVALID_STATE` for order lifecycle rejections such as
/// marking an already-shipped order as shipped again.
const String invalidState = 'INVALID_STATE';

/// Completion is blocked because the order has an active dispute.
///
/// HTTP 409 — backend `DISPUTE_ACTIVE` from `POST /orders/:id/complete`
/// (`entity.DisputeActiveError`).
const String disputeActive = 'DISPUTE_ACTIVE';

/// Completion is blocked because the escrow row is not in a releasable state.
///
/// HTTP 409 — backend `INVALID_ESCROW_STATE` from `POST /orders/:id/complete`
/// (`entity.InvalidEscrowStatusError`).
const String invalidEscrowState = 'INVALID_ESCROW_STATE';

/// The supplied shipping proof is invalid.
///
/// HTTP 400 — backend `INVALID_PROOF` from the order ship contract.
const String invalidProof = 'INVALID_PROOF';

/// The seller's shipment deadline (ready-to-ship + grace period) has passed.
///
/// HTTP 409 — backend `SHIPMENT_DEADLINE_EXCEEDED`.
const String shipmentDeadlineExceeded = 'SHIPMENT_DEADLINE_EXCEEDED';

/// Shipping proof is immutable once the order has shipped.
///
/// HTTP 409 — backend `SHIPPING_PROOF_IMMUTABLE`.
const String shippingProofImmutable = 'SHIPPING_PROOF_IMMUTABLE';

// ============================================================================
// SHIPPING QUOTE ORDER-TIME REJECTIONS
//
// Produced by the Shipping order-consumption authority inside POST /orders
// (`shippingQuoteRejectionResponse` in the order HTTP handler). The backend is
// the decision-maker; mobile must preserve these codes and explain the real
// recovery instead of collapsing them into product/pricing copy.
// ============================================================================

/// The quote referenced by the pricing token no longer exists.
///
/// HTTP 404 — backend `SHIPPING_QUOTE_NOT_FOUND`.
const String shippingQuoteNotFound = 'SHIPPING_QUOTE_NOT_FOUND';

/// The quote passed its `expires_at` before order creation.
///
/// HTTP 410 — backend `SHIPPING_QUOTE_EXPIRED`.
const String shippingQuoteExpired = 'SHIPPING_QUOTE_EXPIRED';

/// The quote was superseded, already used, or is no longer the current ACTIVE
/// revision.
///
/// HTTP 409 — backend `SHIPPING_QUOTE_UNAVAILABLE`.
const String shippingQuoteUnavailable = 'SHIPPING_QUOTE_UNAVAILABLE';

/// The checkout address does not match the quote's locked destination.
///
/// HTTP 400 — backend `SHIPPING_QUOTE_ADDRESS_MISMATCH`.
const String shippingQuoteAddressMismatch = 'SHIPPING_QUOTE_ADDRESS_MISMATCH';

/// The quote does not belong to this checkout's chat/buyer/seller/product/source.
///
/// HTTP 409 — backend `SHIPPING_QUOTE_MISMATCH`.
const String shippingQuoteMismatch = 'SHIPPING_QUOTE_MISMATCH';

// ============================================================================
// SHIPPING QUOTE CREATE-TIME REJECTIONS
//
// Produced by POST /chat/:chat_id/shipping-quote when the seller asks for a
// quote against an ineligible listing/auction or a chat that is not the
// winner's. These are business rejections, not retryable transport failures.
// ============================================================================

/// The For Sale / auction referenced by the create request does not exist.
///
/// HTTP 404 — backend `SHIPPING_QUOTE_FOR_SALE_NOT_FOUND`.
const String shippingQuoteForSaleNotFound = 'SHIPPING_QUOTE_FOR_SALE_NOT_FOUND';

/// A For Sale quote was requested for a listing that is not `active`.
///
/// HTTP 409 — backend `SHIPPING_QUOTE_FOR_SALE_NOT_ELIGIBLE`.
const String shippingQuoteForSaleNotEligible =
    'SHIPPING_QUOTE_FOR_SALE_NOT_ELIGIBLE';

/// An auction quote was requested outside `waiting_settlement`.
///
/// HTTP 409 — backend `SHIPPING_QUOTE_AUCTION_NOT_ELIGIBLE`.
const String shippingQuoteAuctionNotEligible =
    'SHIPPING_QUOTE_AUCTION_NOT_ELIGIBLE';

/// The chat's other participant is not the auction winner who may receive the
/// quote (or the auction has no winner).
///
/// HTTP 409 — backend `SHIPPING_QUOTE_RECIPIENT_MISMATCH`.
const String shippingQuoteRecipientMismatch =
    'SHIPPING_QUOTE_RECIPIENT_MISMATCH';

/// The requested availability window has ended.
///
/// HTTP 410 — backend `response.Gone(...)` sends code `GONE`. Its only
/// current producer is the CreatePayment payment-window guard
/// (`now >= orders.payment_expires_at` → 410 "Payment window has expired
/// for this order"). The payment-initiation flow maps this code to the
/// Indonesian business copy for an expired payment window.
const String gone = 'GONE';

// ============================================================================
// TRANSPORT-LEVEL CODES
//
// These codes are NOT backend `code` values — no HTTP response ever carried
// them. They are produced by the mobile API layer itself, one per
// `DioExceptionType`, and they are the ONLY machine-readable identity of a
// request that failed to produce a usable HTTP envelope. Consumers must never
// substring-match the accompanying human message to tell these apart.
// ============================================================================

/// The device could not complete the socket/handshake to the backend host.
///
/// `DioExceptionType.connectionError`. Distinct from the device having no
/// network at all — see [backendUnreachable] copy in the error interceptor.
const String backendUnreachable = 'BACKEND_UNREACHABLE';

/// The connection was established but stalled past the configured timeout.
///
/// `DioExceptionType.connectionTimeout` / `sendTimeout` / `receiveTimeout` /
/// `transformTimeout`.
const String requestTimeout = 'TIMEOUT';

/// The transport reported a plain network failure — `DioExceptionType.unknown`
/// carrying a `SocketException`, i.e. the request never reached the backend.
const String networkError = 'NETWORK_ERROR';

/// TLS handshake failed — `DioExceptionType.badCertificate`.
const String sslError = 'SSL_ERROR';

/// The request was cancelled by the caller — `DioExceptionType.cancel`.
/// Not a failure to show the user; callers abort deliberately.
const String requestCancelled = 'CANCELLED';

/// A transport failure the API layer could not classify further.
///
/// Honest "we do not know" — the previous behaviour of inventing a plausible
/// failure kind from message text is exactly what these constants replace.
const String unknownError = 'UNKNOWN_ERROR';

/// Mobile-only: the transport produced no HTTP response at all (for example,
/// the response object was null). Distinct from an unclassified transport
/// failure, which is [unknownError].
const String noResponse = 'NO_RESPONSE';

/// A mutation returned 2xx but the wire carried no usable entity — the
/// server outcome is UNKNOWN (success:true envelope without `data`, empty
/// body, intermediary response, version skew).
///
/// Distinct from both a proven server rejection (`success:false` envelope
/// with a machine code like MEDIA_STAGING_EXPIRED — the backend processed
/// the request and said NO) and a transport failure (no HTTP envelope at
/// all — see [isTransportFailureCode]).
///
/// Callers MUST treat this as "the entity may already exist under this
/// idempotency key": retry under the SAME key (never fork), never claim the
/// entity was not saved, and keep a failed intent retryable — never strand
/// it as a proven failure and never auto-delete it to hide the ambiguity.
const String createOutcomeUnknown = 'CREATE_OUTCOME_UNKNOWN';

/// Whether [code] is one of the transport-level codes above.
///
/// This is the single mobile authority for "the failure happened before any
/// HTTP envelope existed". Callers that need to react to transport failure
/// (retryable? show a connectivity message? degrade instead of failing?) must
/// use this predicate on `Result.errorCode` — never a message-text match.
///
/// [unknownError] is deliberately NOT included: it means "the API layer could
/// not classify this", which is not the same claim as "this was a transport
/// failure". Callers that treat it as transport are guessing.
bool isTransportFailureCode(String? code) {
  switch (code) {
    case backendUnreachable:
    case requestTimeout:
    case networkError:
    case sslError:
    case requestCancelled:
      return true;
  }
  return false;
}

/// Market authority required.
///
/// HTTP 403 — backend enforced active seller subscription / market authority
/// gate. This is the mobile canonical identity for the backend error code
/// `MARKET_AUTHORITY_REQUIRED` produced by `response.MarketAuthorityRequired(...)`
/// (HTTP 403 + code `MARKET_AUTHORITY_REQUIRED`).
///
/// Distinct from generic `FORBIDDEN` and from `COMMERCE_RESTRICTED`.
const String marketAuthorityRequired = 'MARKET_AUTHORITY_REQUIRED';

/// A Share to Post was rejected because the original Post is not public.
///
/// HTTP 403 — backend `REPOST_ORIGINAL_NOT_PUBLIC` from `POST /api/v1/shares`.
/// Public-only is an absolute rule (even the author cannot repost a
/// followers-only/private Post), so this code is distinct from the generic
/// [forbidden] and from every other 403. Mobile preserves the code through
/// `Result.errorCode` so the share UI can show the specific, non-technical
/// explanation without collapsing unrelated 403s.
const String repostOriginalNotPublic = 'REPOST_ORIGINAL_NOT_PUBLIC';

/// Chat-share identity of the same public-only rule.
///
/// HTTP 403 — backend `SHARE_ORIGINAL_NOT_PUBLIC` from chat message sends that
/// carry a `share_to_chat` Post reference. Kept distinct from generic 403s so
/// mobile can show one consistent public-only explanation across channels.
const String shareOriginalNotPublic = 'SHARE_ORIGINAL_NOT_PUBLIC';

// ============================================================================
// DISCOUNT / PROMO REJECTIONS
//
// Produced by POST /discounts/validate and by order-time discount integrity
// checks. These are business rejections, not transport failures.
// ============================================================================

const String discountInvalid = 'DISCOUNT_INVALID';
const String discountInactive = 'DISCOUNT_INACTIVE';
const String discountExpired = 'DISCOUNT_EXPIRED';
const String discountUsageLimitExceeded = 'TOTAL_USAGE_LIMIT_EXCEEDED';
const String discountMinPurchaseNotMet = 'MIN_PURCHASE_NOT_MET';
const String invalidDiscountCode = 'INVALID_DISCOUNT_CODE';
const String discountContextUnavailable = 'DISCOUNT_CONTEXT_UNAVAILABLE';
const String invalidDiscountRequest = 'INVALID_DISCOUNT_REQUEST';

/// Whether [code] is a promo business rejection.
bool isDiscountRejectionCode(String? code) {
  switch (code) {
    case discountInvalid:
    case discountInactive:
    case discountExpired:
    case discountUsageLimitExceeded:
    case discountMinPurchaseNotMet:
    case invalidDiscountCode:
    case discountContextUnavailable:
      return true;
  }
  return false;
}

// ============================================================================
// GENERIC HTTP ENVELOPE CODES
//
// Produced by the backend's `response.Forbidden/NotFound/Unauthorized`
// helpers (`internal/platform/response/response.go`) and mirrored as the
// default `code` on the matching mobile ApiException subclasses. Branching on
// these must still go through these constants — never a raw literal.
// ============================================================================

/// Generic authorization denial.
///
/// HTTP 403 + code `FORBIDDEN`. For domain-specific denials prefer that
/// domain's code (e.g. [marketAuthorityRequired]); this is the fallback the
/// backend sends for an ownership/permission rule with no dedicated code.
const String forbidden = 'FORBIDDEN';

/// Generic not-found.
///
/// HTTP 404 + code `NOT_FOUND` — the row is unknown to the backend (e.g.
/// `entity.ErrCommentNotFound` on comment delete), not an infrastructure
/// failure.
const String notFound = 'NOT_FOUND';

/// Generic authentication required.
///
/// HTTP 401 + code `UNAUTHORIZED` — no (or expired) session credential.
const String unauthorized = 'UNAUTHORIZED';

// ============================================================================
// SOCIAL / BLOCK REJECTIONS
//
// Produced by the chat room/message guards when either participant blocked
// the other. Mobile branches on this code instead of matching message text.
// ============================================================================

/// Chat send or room creation denied because either participant blocked the
/// other.
///
/// HTTP 403 — backend `USER_BLOCKED` from the chat room/message guards
/// (`internal/interaction/chat/delivery/http/chat_handler.go`).
const String userBlocked = 'USER_BLOCKED';
