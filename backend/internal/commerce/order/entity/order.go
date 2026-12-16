// DOMAIN: COMMERCE
// NOTE: Unified transaction engine for all commerce types

package entity

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	addressentity "github.com/hishumi/backend/internal/identity/address/entity"
	"github.com/hishumi/backend/pkg/money"
)

// Order represents a buyer-seller transaction with escrow.
// This is the unified transaction engine for all commerce types.
type Order struct {
	ID       uuid.UUID `json:"id"`
	BuyerID  uuid.UUID `json:"buyer_id"`
	SellerID uuid.UUID `json:"seller_id"`

	// OrderNumber is a human-readable order number for display and customer service.
	// Format: ORD-YYYYMMDD-XXXXXXXX (e.g., ORD-20260309-AB12CD34)
	// Generated at order creation time, stored in database, unique.
	OrderNumber *string `json:"order_number" db:"order_number"`

	// Unified source metadata
	// SourceType is the purchase surface this order originated from
	// (for_sale/auction). A negotiation purchase is a for_sale order; the agreed
	// deal is carried separately in negotiation_id.
	SourceType OrderSourceType `json:"source_type"`
	// SourceID is the ID of the source entity (for_sale_id/auction_id)
	SourceID uuid.UUID `json:"source_id"`
	// MediaSnapshot is the IMMUTABLE product media captured from
	// Product.MediaURLs when the order was created. It reuses the canonical
	// commerce ProductMedia value object; `url` values are stable storage
	// references (never resolved/presigned read URLs). Read surfaces derive the
	// display thumbnail and typed media block through the canonical
	// mediaresolve / commerceshared rules at response time. There is no live
	// product lookup and no second snapshot authority.
	MediaSnapshot []productentity.ProductMedia `json:"media_snapshot,omitempty" db:"media_snapshot"`
	// NegotiationID is optional, used for negotiated price purchases
	NegotiationID *uuid.UUID `json:"negotiation_id,omitempty"`

	// ============================================================================
	// PRICING SNAPSHOT (immutable after creation)
	// ============================================================================
	// These fields capture the pricing state at order creation time.
	// They are NEVER recalculated and NEVER used as source of truth for finance.
	// For financial truth, query the Ledger service.
	//
	// RULES:
	// - Immutable after order creation
	// - For display/reference only
	// - NOT used for financial calculations
	// - Ledger is single source of money
	// ============================================================================

	Quantity              int         `json:"quantity"`                 // Number of units ordered
	UnitPrice             money.Money `json:"unit_price"`               // Price per unit at order time
	Subtotal              money.Money `json:"subtotal"`                 // Quantity * UnitPrice (snapshot)
	ShippingTotal         money.Money `json:"shipping_total"`           // Shipping cost snapshot
	CommissionPercent     int64       `json:"commission_percent"`       // Commission percentage (e.g., 5 for 5%)
	CommissionAmount      money.Money `json:"commission_amount"`        // Commission amount snapshot
	ServiceFeeAmount      money.Money `json:"service_fee_amount"`       // Buyer-facing service fee projection for the selected payment method
	TotalPayableAmount    money.Money `json:"total_payable_amount"`     // Buyer-facing gross payable projection after payment selection
	BuyerFundedBaseAmount money.Money `json:"buyer_funded_base_amount"` // Canonical buyer base before payment fee

	// Shipping option snapshot (no FK - immutable snapshot at order creation)
	ShippingSetupID       *uuid.UUID `json:"shipping_option_id,omitempty"` // Snapshot of shipping option ID (NULL when using shipping quote)
	ShippingSetupName     string     `json:"shipping_option_name"`         // Snapshot of shipping option name
	ShippingTransportType string     `json:"shipping_transport_type"`      // Snapshot of transport type (train, bus, travel, plane, custom, manual)

	// Shipping source indicates where the shipping cost originated
	// - "for_sale": Shipping cost from the for-sale surface shipping options (default)
	// - "shipping_quote": Shipping cost from manual shipping quote provided by seller
	ShippingSource *string `json:"shipping_source,omitempty" db:"shipping_source"` // Nullable for backward compatibility

	// Shipping Quote Snapshot - frozen at order creation time (TASK F)
	// When using a shipping quote, store the quote ID and price for audit trail
	// This preserves the quote reference even if the original quote is modified/deleted
	ShippingQuoteID    *uuid.UUID `json:"shipping_quote_id,omitempty" db:"shipping_quote_id"`       // Quote ID used for this order
	ShippingQuotePrice *int64     `json:"shipping_quote_price,omitempty" db:"shipping_quote_price"` // Quote cost snapshot (for audit)

	// Shipping proof information (REQUIRED when marking as shipped)
	//
	// SHIPPING PROOF TRUTH:
	// - ProofType: REQUIRED - Type of proof provided ("tracking" | "phone" | "manual")
	// - TrackingNumber: REQUIRED for tracking/phone - resi, phone/WA, or other reference
	// - ShippingProofMedia: REQUIRED for manual - URL to proof image/document
	// - ShippingNote: Optional note from seller to buyer
	//
	// PROOF REQUIREMENTS:
	// - proof_type = "tracking": requires tracking_number (tracking number)
	// - proof_type = "phone": requires tracking_number (valid phone format)
	// - proof_type = "manual": requires shipping_proof_media (image/document URL)
	ProofType          *string `json:"proof_type,omitempty" db:"proof_type"`                     // REQUIRED: "tracking" | "phone" | "manual"
	TrackingNumber     *string `json:"tracking_number,omitempty" db:"tracking_number"`           // REQUIRED for tracking/phone: resi, phone/WA reference
	ShippingProofMedia *string `json:"shipping_proof_media,omitempty" db:"shipping_proof_media"` // REQUIRED for manual: URL to proof image/document
	ShippingNote       *string `json:"shipping_note,omitempty" db:"shipping_note"`               // Optional: shipping note from seller

	// Shipping Readiness Snapshot - frozen at order creation time
	// This preserves the buyer's expectation at purchase time, even if seller
	// later changes the listing/auction preparation time
	PreparationTimeSnapshot string     `json:"preparation_time_snapshot"`  // Frozen preparation time from source (listing/auction)
	ReadyToShipBy           *time.Time `json:"ready_to_ship_by,omitempty"` // Calculated deadline: paid_at + preparation_days (null until paid)

	// Shipping Address Snapshot - frozen at order creation time
	// This preserves the shipping address for order fulfillment, even if buyer
	// modifies or deletes their address from the address book.
	//
	// CANONICAL: the persisted column is orders.address_snapshot and the wire key
	// is shipping_address. The legacy name `shipping_destination` (column and
	// JSON key) was purged; the identifier was renamed to match the column.
	AddressSnapshot *addressentity.AddressSnapshot `json:"address_snapshot,omitempty" db:"address_snapshot"` // Stored as JSONB in database

	// Shipping Origin Snapshot - frozen at order creation time
	// This preserves the seller's address for order fulfillment, even if the
	// seller modifies or deletes their address from the address book.
	// Populated from the seller account's primary address at order creation.
	ShippingOrigin *addressentity.AddressSnapshot `json:"shipping_origin,omitempty" db:"shipping_origin_snapshot"` // Stored as JSONB in database

	// Seller Store Snapshot - frozen at order creation time.
	// Captures seller_profiles.store_name as it was when the order was
	// created. seller_profiles stays the authority for the CURRENT name;
	// this field is the historical record for THIS order. Fail-closed:
	// order creation must always populate it (see ApplySellerStoreSnapshot
	// and the creation-service integrity check); it is never backfilled
	// from live display data.
	SellerStoreNameSnapshot string `json:"seller_store_name_snapshot" db:"seller_store_name_snapshot"` // NOT NULL text column

	// Sender Contact Snapshot - frozen at order creation time.
	// The seller's identity as sender: user_profiles.username and
	// users.phone_number read at creation. Addresses carry no contacts, so
	// the origin snapshot below is location-only; this is where the sender's
	// name and phone live. Fail-closed like the store snapshot.
	SenderName  string `json:"sender_name" db:"sender_name"`   // NOT NULL text column
	SenderPhone string `json:"sender_phone" db:"sender_phone"` // NOT NULL text column

	// Recipient Contact Snapshot - frozen at order creation time.
	// The buyer's per-order contact: explicit checkout override when given,
	// otherwise the buyer's profile (username/phone) as default. Editing it
	// for one order never writes back to the profile or the address book.
	RecipientName  string `json:"recipient_name" db:"recipient_name"`   // NOT NULL text column
	RecipientPhone string `json:"recipient_phone" db:"recipient_phone"` // NOT NULL text column

	Status                    Status     `json:"status"`
	AutoReleaseAt             *time.Time `json:"auto_release_at,omitempty"` // Auto-release timestamp for buyer confirmation
	ConfirmationExtensionUsed bool       `json:"confirmation_extension_used"`        // Whether buyer has used the one-time confirmation extension (3 days)
	ConfirmationExtendedAt    *time.Time `json:"confirmation_extended_at,omitempty"` // When the confirmation period was extended
	IdempotencyKey            *string    `json:"-"`                                  // Optional idempotency key for retry-safe creation (not exposed in JSON)

	// PricingTokenID links this order to the pricing token used for creation
	// This provides an audit trail and prevents double-ordering with the same token
	// UNIQUE constraint ensures token can only be used once
	PricingTokenID *uuid.UUID `json:"-" db:"pricing_token_id"` // Pricing token used for this order (prevents double-ordering)

	// ============================================================================
	// PAYMENT EXPIRY (SINGLE SOURCE OF TRUTH)
	// ============================================================================
	// PaymentExpiresAt is when the payment window closes - after this time, payment
	// is rejected and order becomes expired. Its duration is derived once, at
	// creation, from PricingSnapshot.PaymentMethod (see calculatePaymentExpiry in
	// order_creation_service.go) and then persisted here.
	//
	// CRITICAL: This is the ONLY source of truth for payment expiry.
	// - No dual logic with created_at + interval
	// - No separate payment.expired_at field
	// - Workers query this field directly
	//
	// PAYMENT METHOD BINDING (PHASE 2 FOLLOW-UP): PaymentMethodCode is the EXACT
	// canonical method the buyer selected BEFORE "Buat Pesanan" — a checkout
	// decision, not a payment-domain detail. It is the order-side binding
	// authority: POST /payments MUST request this same method (a different
	// method is rejected), so the method actually used can never silently differ
	// from the method the buyer chose. It is NULL only for orders created
	// without a checkout selection (auction bid-win), where the first payment
	// binds it. payments.payment_method_code records the method actually used
	// and must equal this value.
	// ============================================================================
	PaymentExpiresAt  time.Time  `json:"payment_expires_at"` // When payment window closes (single source of truth)
	PaymentMethodCode *string    `json:"payment_method_code,omitempty" db:"payment_method_code"`
	CompletedAt       *time.Time `json:"completed_at,omitempty"` // When order was completed (NULL for non-completed orders)
	// CancelReason is the buyer's free-text cancellation reason from the
	// manual cancel dialog (owner canonical 3C-2). Optional: empty input
	// stores NULL. Written only by Cancel/CancelOverdue with a
	// user-supplied reason, in the same transaction as the status
	// transition. Automatic/system cancellations keep NULL.
	CancelReason *string   `json:"cancel_reason,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// InvalidTransitionError is returned when attempting an invalid state transition.
type InvalidTransitionError struct {
	CurrentStatus Status
	TargetStatus  Status
}

func (e *InvalidTransitionError) Error() string {
	return fmt.Sprintf("invalid order status transition: %s -> %s", e.CurrentStatus, e.TargetStatus)
}

// InvalidEscrowStatusError is returned when the canonical escrow row's status
// is not valid for the operation. The statuses are read from the escrows table
// (the sole escrow authority) — never from a persisted order projection.
type InvalidEscrowStatusError struct {
	CurrentStatus  string
	RequiredStatus string
}

func (e *InvalidEscrowStatusError) Error() string {
	return fmt.Sprintf("invalid escrow status: %s (required: %s)", e.CurrentStatus, e.RequiredStatus)
}

// ErrInvalidRefundAmount is returned when refund amount is invalid.
type ErrInvalidRefundAmount struct {
	RefundAmount int64
	EscrowAmount int64
	Reason       string
}

func (e *ErrInvalidRefundAmount) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("invalid refund amount: %s", e.Reason)
	}
	return fmt.Sprintf("invalid refund amount: %d (escrow: %d)", e.RefundAmount, e.EscrowAmount)
}

// ErrSelfPurchase is returned when a buyer attempts to purchase their own listing.
type ErrSelfPurchase struct {
	BuyerID  uuid.UUID
	SellerID uuid.UUID
	Source   string // Where the purchase was initiated (listing/auction/negotiation/etc)
}

func (e *ErrSelfPurchase) Error() string {
	return fmt.Sprintf("buyer cannot purchase their own For Sale: buyer_id=%s, seller_id=%s, source=%s",
		e.BuyerID, e.SellerID, e.Source)
}

// ErrShipmentDeadlineExceeded is returned when seller tries to ship after deadline.
type ErrShipmentDeadlineExceeded struct {
	OrderID        uuid.UUID
	ReadyToShipBy  time.Time
	GracePeriodEnd time.Time
}

func (e *ErrShipmentDeadlineExceeded) Error() string {
	return fmt.Sprintf("shipment deadline exceeded: order_id=%s, ready_by=%s, grace_period_end=%s",
		e.OrderID, e.ReadyToShipBy.Format(time.RFC3339), e.GracePeriodEnd.Format(time.RFC3339))
}

// ErrBuyerNotEligibleForCancel is returned when buyer tries to cancel before grace period.
type ErrBuyerNotEligibleForCancel struct {
	OrderID        uuid.UUID
	ReadyToShipBy  time.Time
	GracePeriodEnd time.Time
}

func (e *ErrBuyerNotEligibleForCancel) Error() string {
	return fmt.Sprintf("buyer not eligible for cancel: order_id=%s, ready_by=%s, grace_period_end=%s",
		e.OrderID, e.ReadyToShipBy.Format(time.RFC3339), e.GracePeriodEnd.Format(time.RFC3339))
}

// ============================================================================
// SHIPPING PROOF CONSTANTS
// ============================================================================

// Proof type constants - defines the type of shipping proof provided.
const (
	ProofTypeTracking = "tracking" // Tracking number (resi)
	ProofTypePhone    = "phone"    // Phone/WA number for delivery contact
	ProofTypeManual   = "manual"   // Manual proof (photo/document)
)

// ============================================================================
// SHIPPING SOURCE CONSTANTS
// ============================================================================

// Shipping source constants - defines where the shipping cost originated.
const (
	ShippingSourceForSale       = "for_sale"       // Shipping cost from for-sale surface shipping options
	ShippingSourceShippingQuote = "shipping_quote" // Shipping cost from manual shipping quote
)

// ============================================================================
// FULFILLMENT DEADLINE CONSTANTS
// ============================================================================

const (
	// FulfillmentGracePeriodDays is the grace period after ReadyToShipBy for seller to ship.
	// This allows for reasonable delays while still protecting buyers.
	FulfillmentGracePeriodDays = 2 // 2 days grace period

	// AutoReleaseDuration is the buyer confirmation window set at mark-ship time.
	// AutoReleaseAt = time.Now() + AutoReleaseDuration when MarkShipped() is called.
	AutoReleaseDuration = 5 * 24 * time.Hour

	// ConfirmationExtensionDuration is the ONE-TIME extension added to the buyer
	// confirmation window by ExtendConfirmationPeriod(). It is the single
	// authority for the extension length and for reversing it when the
	// mark-ship time is reconstructed.
	ConfirmationExtensionDuration = 3 * 24 * time.Hour

	// MaxCancelReasonLength bounds the buyer's free-text cancellation
	// reason (owner canonical 3C-2). Counted in Unicode code points after
	// trim; mirrors the schema CHECK orders_cancel_reason_len_check and
	// the Flutter rune-count validation.
	MaxCancelReasonLength = 500
)

// InvalidShippingProofError is returned when shipping proof requirements are not met.
type InvalidShippingProofError struct {
	Reason string
}

func (e *InvalidShippingProofError) Error() string {
	return fmt.Sprintf("invalid shipping proof: %s", e.Reason)
}

// ErrImmutableShippingProof is returned when attempting to modify immutable shipping proof fields.
type ErrImmutableShippingProof struct {
	Field  string
	Reason string
}

func (e *ErrImmutableShippingProof) Error() string {
	return fmt.Sprintf("shipping proof field '%s' is immutable: %s", e.Field, e.Reason)
}

// isValidPhoneFormat validates Indonesian phone number format.
// Accepts formats: 08xxxxxxxxxx, +628xxxxxxxxxx, 628xxxxxxxxxx
// Minimum 10 digits required, must be numeric (except for + prefix).
func isValidPhoneFormat(phone string) bool {
	if len(phone) < 10 {
		return false
	}
	// Check if starts with valid Indonesian prefix
	if len(phone) >= 2 && phone[0:2] == "08" {
		// Validate all characters are digits
		for _, ch := range phone {
			if ch < '0' || ch > '9' {
				return false
			}
		}
		return true
	}
	if len(phone) >= 3 && phone[0:3] == "+62" {
		// Validate all remaining characters are digits
		for i, ch := range phone {
			if i == 0 {
				continue // Skip the + sign
			}
			if ch < '0' || ch > '9' {
				return false
			}
		}
		return true
	}
	if len(phone) >= 3 && phone[0:3] == "628" {
		// Validate all characters are digits
		for _, ch := range phone {
			if ch < '0' || ch > '9' {
				return false
			}
		}
		return true
	}
	return false
}

// isValidTrackingNumber validates tracking number format.
// Requires minimum 6 characters to be a valid tracking number.
func isValidTrackingNumber(tracking string) bool {
	// Remove whitespace for validation
	cleaned := tracking
	// Simple min-length check - most tracking numbers are at least 6 chars
	return len(cleaned) >= 6
}

// MarkPaid transitions the order from pending to paid.
//
// CANONICAL ESCROW MODEL: escrow existence and state live ONLY in the
// escrows table. This method never fabricates escrow state. The settlement
// transaction (CanonicalFinalizationService) creates the escrow row BEFORE
// calling the order-side MarkPaid service, in the same database transaction.
//
// This method ONLY:
// - Validates order status transition (pending -> paid)
// - Sets order status to paid
// - Calculates ready_to_ship_by based on preparation_time_snapshot
func (o *Order) MarkPaid() error {
	// Validate order status transition
	if !canTransition(o.Status, StatusPaid) {
		return &InvalidTransitionError{
			CurrentStatus: o.Status,
			TargetStatus:  StatusPaid,
		}
	}

	o.Status = StatusPaid

	// Calculate ready_to_ship_by based on preparation_time_snapshot
	// This is the deadline when seller should have the item ready for shipping
	// EVERY paid order MUST have a deadline — 1-3 days = 3 days, unknown = 3 days (safe fallback)
	preparationDays := preparationTimeToDays(o.PreparationTimeSnapshot)
	readyBy := time.Now().Add(time.Duration(preparationDays) * 24 * time.Hour)
	o.ReadyToShipBy = &readyBy

	o.UpdatedAt = time.Now()
	return nil
}

// preparationTimeToDays converts preparation time string to days.
// Every value returns > 0 so that ALL paid orders get a shipment deadline.
// The deadline is the UPPER bound of the promised range (owner decision:
// seller may take up to N days to prepare the koi after checkout).
//
// Mapping:
//
//	1_3_days  = 3 days
//	4_7_days  = 7 days
//	8_15_days = 15 days
//	unknown   = 3 days (safe fallback = default 1-3 day range)
func preparationTimeToDays(preparationTime string) int {
	switch preparationTime {
	case "4_7_days":
		return 7
	case "8_15_days":
		return 15
	case "1_3_days":
		return 3
	default:
		return 3 // Safe fallback: unknown → default 1-3 day range (3 days)
	}
}

// IsExpired returns true if the current time is past the payment expiry deadline.
// This provides a single source of truth for expiry checks across the system.
//
// CRITICAL: This is the ONLY method that should be used to check order expiry.
// Do NOT use created_at + interval logic anywhere.
func (o *Order) IsExpired() bool {
	return time.Now().After(o.PaymentExpiresAt)
}

// IsInvalidForPaymentFinalization is the SINGLE canonical authority for the
// REC-6 decision: a gateway SUCCESS has arrived for an order that can no longer
// be applied by the canonical payment-finalization path.
//
// It reproduces EXACTLY the two guards enforced by
// OrderCompletionService.MarkPaid -> Order.MarkPaid:
//  1. the order must not be past payment_expires_at (Order.IsExpired), and
//  2. the order must still be allowed to transition to paid — only
//     pending_payment may transition to paid (canTransition).
//
// It takes the raw orders-table columns so webhook ingestion, payment discovery,
// and orphan recovery can all share ONE authority instead of each re-implementing
// the status/time rule. A gateway success satisfying this predicate must be
// converted into a canonical refund intent; it must never be finalized and never
// be recorded as a successfully processed event without that intent.
func IsInvalidForPaymentFinalization(status Status, paymentExpiresAt time.Time) bool {
	// paid is the canonical IDEMPOTENT-SUCCESS state: OrderCompletionService.MarkPaid
	// returns nil for an already-paid order without performing any transition, so a
	// paid order (expired or not) is NOT invalid for payment finalization and must
	// never produce a REC-6 refund intent.
	if status == StatusPaid {
		return false
	}
	o := Order{Status: status, PaymentExpiresAt: paymentExpiresAt}
	return o.IsExpired() || !canTransition(o.Status, StatusPaid)
}

// ============================================================================
// FULFILLMENT DEADLINE METHODS
// ============================================================================

// IsShipmentOverdue returns true if the order is past the ReadyToShipBy deadline + grace period.
// This is used to determine if buyer can force cancel.
func (o *Order) IsShipmentOverdue() bool {
	if o.ReadyToShipBy == nil {
		return false // No deadline set, not overdue
	}

	gracePeriodEnd := o.ReadyToShipBy.Add(FulfillmentGracePeriodDays * 24 * time.Hour)
	return time.Now().After(gracePeriodEnd)
}

// IsBuyerEligibleForCancel returns true if buyer can cancel the order due to shipment delay.
// Buyer can cancel after ReadyToShipBy + grace period has passed.
func (o *Order) IsBuyerEligibleForCancel() bool {
	return o.Status == StatusPaid && o.IsShipmentOverdue()
}

// MarkShippedAt reconstructs the exact time the seller marked the order
// shipped.
//
// DERIVATION AUTHORITY: MarkShipped() sets
// AutoReleaseAt = shipTime + AutoReleaseDuration, and ExtendConfirmationPeriod()
// adds exactly ConfirmationExtensionDuration once (guarded by
// ConfirmationExtensionUsed). Reversing both is exact, so no extra column is
// needed and no approximate timestamp is ever emitted.
//
// Returns nil when the order was never shipped (no AutoReleaseAt).
func (o *Order) MarkShippedAt() *time.Time {
	if o.AutoReleaseAt == nil {
		return nil
	}
	window := AutoReleaseDuration
	if o.ConfirmationExtensionUsed {
		window += ConfirmationExtensionDuration
	}
	markShipTime := o.AutoReleaseAt.Add(-window)
	return &markShipTime
}

// IsRefundWindowOpen reports whether the buyer's refund / escalation opportunity
// is still inside the order's own lifecycle window.
//
// AUTHORITY: the order lifecycle owns this question (order status and the
// auto-release deadline). The refund domain owns whether a given refund row
// still has an open decision. Together they answer "must this refund block
// order release?" — see refundEntity.Refund.BlocksOrderRelease.
//
// The window is open while the order is SHIPPED (the only state in which a
// refund request can be created) and has not yet reached its auto-release
// deadline. Once the window closes, the normal lifecycle owns the outcome:
// an undecided refund no longer blocks completion (locked business truth —
// seller reject with no escalation may end through normal completion).
func (o *Order) IsRefundWindowOpen() bool {
	if o.Status != StatusShipped {
		return false
	}
	if o.AutoReleaseAt == nil {
		return true
	}
	return time.Now().Before(*o.AutoReleaseAt)
}

// GetGracePeriodEnd returns the end of the grace period for shipment.
// This is when buyer can start taking action if seller hasn't shipped.
func (o *Order) GetGracePeriodEnd() *time.Time {
	if o.ReadyToShipBy == nil {
		return nil
	}

	gracePeriodEnd := o.ReadyToShipBy.Add(FulfillmentGracePeriodDays * 24 * time.Hour)
	return &gracePeriodEnd
}

// MarkShipped transitions the order from paid to shipped.
//
// BUSINESS TRUTH: The 5-day auto-complete timer starts HERE, when the seller marks SHIPPED
// with valid proof. This is the buyer protection window - it does NOT wait for buyer delivery
// confirmation. The timer is: now + 5 days, stored in auto_release_at.
//
// SHIPPING PROOF REQUIREMENTS (STRICT - NO FAKE SHIPMENT):
// - proofType: REQUIRED - must be one of "tracking" | "phone" | "manual"
// - shippingReference: REQUIRED for proof_type="tracking" or "phone"
// - shippingProofMedia: REQUIRED for proof_type="manual"
// - shippingNote: Optional shipping note from seller to buyer
//
// VALIDATION:
// - ONLY allows transition from PAID status (blocks double-submit)
// - Cannot mark shipped without valid proof
// - Cannot mark shipped after ReadyToShipBy + grace period (FULFILLMENT DEADLINE)
// - Timer starts after proof validation passes (now + 5 days)
// - Tracking number must be at least 6 characters
// - Phone number must be at least 10 digits (Indonesian format)
func (o *Order) MarkShipped(proofType *string, trackingNumber *string, shippingProofMedia *string, note *string) error {
	// DOUBLE SUBMIT PROTECTION: Only allow transition from PAID status
	if o.Status != StatusPaid {
		return &InvalidTransitionError{
			CurrentStatus: o.Status,
			TargetStatus:  StatusShipped,
		}
	}

	// ðŸ”¥ PHASE 1: FULFILLMENT DEADLINE ENFORCEMENT (P0)
	// Block late shipments to prevent indefinite buyer waiting
	if o.ReadyToShipBy != nil {
		gracePeriodEnd := o.ReadyToShipBy.Add(FulfillmentGracePeriodDays * 24 * time.Hour)
		now := time.Now()

		if now.After(gracePeriodEnd) {
			return &ErrShipmentDeadlineExceeded{
				OrderID:        o.ID,
				ReadyToShipBy:  *o.ReadyToShipBy,
				GracePeriodEnd: gracePeriodEnd,
			}
		}
	}

	// VALIDATE: proof_type is required
	if proofType == nil || *proofType == "" {
		return &InvalidShippingProofError{
			Reason: "proof_type is required",
		}
	}

	// VALIDATE: proof_type must be one of the allowed values
	pt := *proofType
	if pt != ProofTypeTracking && pt != ProofTypePhone && pt != ProofTypeManual {
		return &InvalidShippingProofError{
			Reason: "proof_type must be one of: tracking, phone, manual",
		}
	}

	// VALIDATE: tracking_number is required for tracking/phone
	if (pt == ProofTypeTracking || pt == ProofTypePhone) && (trackingNumber == nil || *trackingNumber == "") {
		return &InvalidShippingProofError{
			Reason: "tracking_number is required for proof_type=" + pt,
		}
	}

	// VALIDATE: shipping_proof_media is required for manual
	if pt == ProofTypeManual && (shippingProofMedia == nil || *shippingProofMedia == "") {
		return &InvalidShippingProofError{
			Reason: "shipping_proof_media is required for proof_type=manual",
		}
	}

	// VALIDATE: tracking number format (minimum 6 characters)
	if pt == ProofTypeTracking && trackingNumber != nil {
		if !isValidTrackingNumber(*trackingNumber) {
			return &InvalidShippingProofError{
				Reason: "tracking number must be at least 6 characters",
			}
		}
	}

	// VALIDATE: phone format for phone proof type (minimum 10 digits)
	if pt == ProofTypePhone && trackingNumber != nil {
		if !isValidPhoneFormat(*trackingNumber) {
			return &InvalidShippingProofError{
				Reason: "phone number must be at least 10 digits (Indonesian format: 08xxxxxxxxxx, +628xxxxxxxxxx, or 628xxxxxxxxxx)",
			}
		}
	}

	// All validations passed - transition to shipped
	o.Status = StatusShipped

	// TIMER RESET PROTECTION: Only set timer if not already set
	// This prevents abuse where seller could repeatedly "ship" to reset the timer
	if o.AutoReleaseAt == nil {
		autoRelease := time.Now().Add(AutoReleaseDuration)
		o.AutoReleaseAt = &autoRelease
	}

	// Store shipping proof information
	o.ProofType = proofType
	o.TrackingNumber = trackingNumber
	o.ShippingProofMedia = shippingProofMedia
	o.ShippingNote = note
	o.UpdatedAt = time.Now()
	return nil
}

// Complete transitions the order from shipped to completed and releases escrow to seller.
//
// BUSINESS RULE: The auto-complete timer starts at SHIPPED. Shipped is the only
// state awaiting buyer acceptance (B4A); there is no delivered checkpoint.
//
// CRITICAL SAFETY GUARDS (defended in depth):
// - Can complete from "shipped" only
//
// The service layer additionally blocks completion while a Resolution Case is
// active (HasActiveCase) and while a refund must still be respected
// (RefundReleaseGuard). Escrow release validation (escrow row must exist and
// be holding) is the escrow service's responsibility and runs inside the
// release transaction.
// AutoReleaseNotDueError is returned when auto-release is attempted before the
// order's current buyer-protection deadline has ended. The deadline is the
// authoritative one persisted on the order (including a one-time extension).
type AutoReleaseNotDueError struct {
	OrderID   uuid.UUID
	Deadline  time.Time
	CheckedAt time.Time
}

func (e *AutoReleaseNotDueError) Error() string {
	return fmt.Sprintf(
		"order auto-release deadline has not been reached: order=%s deadline=%s checked_at=%s",
		e.OrderID, e.Deadline.UTC().Format(time.RFC3339Nano), e.CheckedAt.UTC().Format(time.RFC3339Nano),
	)
}

// AutoReleaseDeadlineMissingError is returned when an order has no persisted
// auto-release deadline. Auto-release must fail closed instead of guessing a
// deadline from an older selection.
type AutoReleaseDeadlineMissingError struct {
	OrderID uuid.UUID
}

func (e *AutoReleaseDeadlineMissingError) Error() string {
	return fmt.Sprintf("order auto-release deadline missing: order=%s", e.OrderID)
}

// ValidateAutoReleaseDue is the entity-level authority for one question:
// "has this order's CURRENT buyer-protection deadline ended?"
//
// AUTO-RELEASE ONLY. Buyer-initiated completion ("Terima Barang") is a separate
// path and is intentionally not gated by this deadline.
//
// The check must receive the authoritative current time read inside the same
// transaction that holds the order lock. It must never use a timestamp captured
// when the worker selected a candidate, because the buyer may have extended the
// deadline since then.
func (o *Order) ValidateAutoReleaseDue(checkedAt time.Time) error {
	if o.Status != StatusShipped {
		return &InvalidTransitionError{
			CurrentStatus: o.Status,
			TargetStatus:  StatusCompleted,
		}
	}
	if o.AutoReleaseAt == nil {
		return &AutoReleaseDeadlineMissingError{OrderID: o.ID}
	}
	if checkedAt.Before(*o.AutoReleaseAt) {
		return &AutoReleaseNotDueError{
			OrderID:   o.ID,
			Deadline:  *o.AutoReleaseAt,
			CheckedAt: checkedAt,
		}
	}
	return nil
}

// ValidateComplete validates that an order can be completed without modifying state.
// This allows validation to happen BEFORE escrow operations.
func (o *Order) ValidateComplete() error {
	// GUARD 0: Can ONLY complete from "shipped" status
	if o.Status != StatusShipped {
		return &InvalidTransitionError{
			CurrentStatus: o.Status,
			TargetStatus:  StatusCompleted,
		}
	}

	// NOTE: EscrowStatus validation removed - that's the escrow service's responsibility
	// This method only validates order-level state
	// EscrowService will validate escrow state when release is called

	return nil
}

// Cancel transitions the order from pending to cancelled.
//
// EXPLICIT GUARD: Cannot cancel after shipped.
// This provides an explicit safety check on top of the state machine transition.
func (o *Order) Cancel() error {
	// EXPLICIT GUARD: Cannot cancel after order has been shipped
	if o.Status == StatusShipped {
		return fmt.Errorf("cannot cancel order: already shipped (status=%s)", o.Status)
	}

	// State machine transition check
	if !canTransition(o.Status, StatusCancelled) {
		return &InvalidTransitionError{
			CurrentStatus: o.Status,
			TargetStatus:  StatusCancelled,
		}
	}
	o.Status = StatusCancelled
	o.UpdatedAt = time.Now()
	return nil
}

// ValidateCancelTimeout validates that an order can be cancelled due to timeout without modifying state.
// This allows validation to happen BEFORE escrow operations.
func (o *Order) ValidateCancelTimeout() error {
	if !canTransition(o.Status, StatusCancelledTimeout) {
		return &InvalidTransitionError{
			CurrentStatus: o.Status,
			TargetStatus:  StatusCancelledTimeout,
		}
	}

	// NOTE: EscrowStatus validation removed - that's the escrow service's responsibility
	// This method only validates order-level state
	// EscrowService will validate escrow state when refund is called

	return nil
}

// MarkExpired transitions the order from pending to expired.
// This is called when payment expires without completion.
func (o *Order) MarkExpired() error {
	if !canTransition(o.Status, StatusExpired) {
		return &InvalidTransitionError{
			CurrentStatus: o.Status,
			TargetStatus:  StatusExpired,
		}
	}
	o.Status = StatusExpired
	o.UpdatedAt = time.Now()
	return nil
}

// MarkPartiallyRefunded transitions the order to partially_refunded state.
// This is called when a partial refund is processed via resolution.
//
// The escrow row (canonical authority) keeps its own lifecycle: a partial
// refund flips escrows.status only when the gateway acknowledges the
// refund; until then the escrow stays holding. Order.Status = "partially_refunded"
// tracks the order-level outcome; the escrow lifecycle is independent and
// authoritative in the escrows table.
//
// TRANSITIONS: shipped -> partially_refunded
//
// GUARDS:
// - Can only be called from shipped status
// - Sets order status to partially_refunded
func (o *Order) MarkPartiallyRefunded() error {
	// Validate order status transition
	if !canTransition(o.Status, StatusPartiallyRefunded) {
		return &InvalidTransitionError{
			CurrentStatus: o.Status,
			TargetStatus:  StatusPartiallyRefunded,
		}
	}

	o.Status = StatusPartiallyRefunded
	o.UpdatedAt = time.Now()
	return nil
}

// MarkRefunded transitions the order to refunded state.
//
// This is the single entity authority for full refunds. The escrow flip
// (holding → refunded) is performed by the refund gateway-ack pipeline in
// the same transaction — the escrows table is the sole escrow authority and
// is never mirrored onto the order. Order status follows via this method.
//
// TRANSITIONS: paid -> refunded, shipped -> refunded
//
// GUARDS:
// - Can only be called from paid or shipped status
// - Sets order status to refunded
func (o *Order) MarkRefunded() error {
	// Validate order status transition
	if !canTransition(o.Status, StatusRefunded) {
		return &InvalidTransitionError{
			CurrentStatus: o.Status,
			TargetStatus:  StatusRefunded,
		}
	}

	o.Status = StatusRefunded
	o.UpdatedAt = time.Now()
	return nil
}

// ExtendConfirmationPeriod extends the buyer confirmation period by 3 days.
// This allows buyer more time to inspect the item before auto-release.
//
// BUSINESS RULES:
// - status must be 'shipped'
// - confirmation_extension_used must be false
// - auto_release_at must be in the future
// - extension only allowed within last 24 hours of current deadline (ANTI-ABUSE)
//
// ACTION:
// - auto_release_at += 3 days
// - confirmation_extension_used = true
// - confirmation_extended_at = now()
func (o *Order) ExtendConfirmationPeriod() error {
	// GUARD 1: Can only extend from shipped status
	if o.Status != StatusShipped {
		return &InvalidTransitionError{
			CurrentStatus: o.Status,
			TargetStatus:  StatusShipped,
		}
	}

	// GUARD 2: Can only extend once
	if o.ConfirmationExtensionUsed {
		return fmt.Errorf("confirmation period already extended for order: %s", o.ID)
	}

	// GUARD 4: auto_release_at must be set
	if o.AutoReleaseAt == nil {
		return fmt.Errorf("auto_release_at not set for order: %s", o.ID)
	}

	// GUARD 5: Cannot extend expired order (SAFETY CHECK)
	now := time.Now()
	if o.AutoReleaseAt.Before(now) {
		return fmt.Errorf("cannot extend expired order: %s (auto_release_at passed)", o.ID)
	}

	// GUARD 6: Extension only allowed near expiry (ANTI-ABUSE)
	// Buyer can only extend in the last 24 hours of the confirmation period.
	// This prevents extending on day 1 and abusing the +3 days.
	remaining := o.AutoReleaseAt.Sub(now)
	if remaining > 24*time.Hour {
		return fmt.Errorf("extension only allowed near expiry (last 24 hours): %s (remaining: %v)", o.ID, remaining)
	}

	// All guards passed - extend by the canonical extension duration
	extendedTime := o.AutoReleaseAt.Add(ConfirmationExtensionDuration)
	o.AutoReleaseAt = &extendedTime
	o.ConfirmationExtensionUsed = true
	o.ConfirmationExtendedAt = &now
	o.UpdatedAt = now

	return nil
}

// SetAutoRelease sets the auto-release timestamp for buyer confirmation.
func (o *Order) SetAutoRelease(at time.Time) {
	o.AutoReleaseAt = &at
	o.UpdatedAt = time.Now()
}

// ============================================================================
// CANONICAL BUYER-FUNDED MONEY BASE
// ============================================================================
//
// AUTHORITY: the pricing token snapshot persisted at order creation.
//
//	buyer_funded_base_amount = PD + S   (buyer-funded base, fee F excluded)
//	DiscountedProductAmount   = PD       (= base - S)
//	total_payable_amount      = PD + S + F (after payment-method selection)
//
// Subtotal is P (price before discount) and is NEVER the discounted product
// value. There is exactly ONE PD derivation (base - S) and ONE base definition
// (buyer_funded_base_amount); consumers MUST fail closed through
// HasCanonicalMoneyBase() instead of falling back to P or P+S.

// DiscountedProductAmount returns the canonical discounted product value PD.
//
// PD = buyer_funded_base_amount - shipping_total = (P - D).
// It is derived from the persisted buyer-funded base, never from Subtotal (P).
func (o *Order) DiscountedProductAmount() money.Money {
	return o.BuyerFundedBaseAmount.Sub(o.ShippingTotal)
}

// HasCanonicalMoneyBase reports whether the persisted buyer-funded base
// (PD + S) and the derived PD are both positive. Money-base-dependent
// operations (refund, release, reward, cap) MUST fail closed when this is
// false — there is no fallback to P, P+S, or P+S+C.
func (o *Order) HasCanonicalMoneyBase() bool {
	if o.BuyerFundedBaseAmount.Int64() <= 0 {
		return false
	}
	return o.DiscountedProductAmount().Int64() > 0
}

// ApplyAddressSnapshot applies the shipping address snapshot to the order.
//
// This is called AFTER address validation and BEFORE order persistence.
// It stores the immutable snapshot of the shipping address (orders.address_snapshot).
//
// IMMUTABILITY GUARANTEE:
// - The snapshot is frozen at order creation time
// - Buyer can modify or delete their address without affecting this order
// - Seller always has the correct shipping destination for fulfillment
//
// This snapshot is used for:
// - Shipping label generation
// - Order detail display
// - Fulfillment and delivery
// - Refund/resolution (shipping proof)
// - Audit and compliance
func (o *Order) ApplyAddressSnapshot(snapshot addressentity.AddressSnapshot) {
	o.AddressSnapshot = &snapshot
	o.UpdatedAt = time.Now()
}

// ApplyShippingOrigin applies the shipping origin snapshot to the order.
//
// This is called AFTER seller-primary-address validation and BEFORE order
// persistence. It stores the immutable snapshot of the seller's primary
// address (there is no separate farm/warehouse address).
//
// IMMUTABILITY GUARANTEE:
// - The snapshot is frozen at order creation time from the seller's primary address
// - Seller can modify or delete their address without affecting this order
// - Buyer always has the correct shipping origin for tracking and returns
//
// This snapshot is used for:
// - Shipping label generation
// - Order detail display
// - Return shipping calculations
// - Fulfillment logistics
// - Audit and compliance
func (o *Order) ApplyShippingOrigin(snapshot addressentity.AddressSnapshot) {
	o.ShippingOrigin = &snapshot
	o.UpdatedAt = time.Now()
}

// ApplySellerStoreSnapshot freezes the seller's canonical store name
// (seller_profiles.store_name) onto the order. Called once at order
// creation, before persistence. The name must come from the seller profile
// authority — never from user input. Empty names are rejected: an order
// without a frozen store name must never exist.
//
// IMMUTABILITY GUARANTEE:
// - The snapshot is frozen at order creation time
// - Seller can rename the store without affecting this order
func (o *Order) ApplySellerStoreSnapshot(storeName string) error {
	if strings.TrimSpace(storeName) == "" {
		return fmt.Errorf("seller store snapshot requires a non-empty store name")
	}
	o.SellerStoreNameSnapshot = storeName
	o.UpdatedAt = time.Now()
	return nil
}

// ApplySenderContact freezes the seller's profile contact (username +
// phone) as the order's sender. The values must come from the profile
// authorities (user_profiles.username, users.phone_number) — never from an
// address. Empty values are rejected: an order without sender contact must
// never exist. Phone format is not re-validated here: the profile is the
// authority for its own data, and no OTP policy exists.
func (o *Order) ApplySenderContact(username, phone string) error {
	if strings.TrimSpace(username) == "" {
		return fmt.Errorf("sender snapshot requires a non-empty username")
	}
	if strings.TrimSpace(phone) == "" {
		return fmt.Errorf("sender snapshot requires a non-empty phone number")
	}
	o.SenderName = username
	o.SenderPhone = phone
	o.UpdatedAt = time.Now()
	return nil
}

// ApplyRecipientContact freezes the buyer's per-order contact. The values are
// the explicit checkout values (Owner canonical): a name the buyer filled in on
// this checkout, and the phone number the buyer confirmed (seeded from the
// profile but never silently restored from it). Empty and invalid values are
// rejected — no order may exist without a real recipient contact, and there is
// no username/profile fallback.
func (o *Order) ApplyRecipientContact(name, phone string) error {
	name = strings.TrimSpace(name)
	phone = strings.TrimSpace(phone)
	if name == "" {
		return ErrRecipientNameRequired
	}
	if phone == "" {
		return ErrRecipientPhoneRequired
	}
	if !IsValidRecipientPhone(phone) {
		return ErrRecipientPhoneInvalid
	}
	o.RecipientName = name
	o.RecipientPhone = phone
	o.UpdatedAt = time.Now()
	return nil
}

// NewOrderFromSource creates a new pending order with explicit source metadata.
// This is the ONLY method for order creation - all orders must use pricing snapshot.
//
// CRITICAL: PricingSnapshot is MANDATORY - no fallback calculation exists.
// If PricingSnapshot is nil → HARD FAIL
//
// Parameters:
//   - sourceType: The purchase source of this order (for_sale/auction)
//   - sourceID: The ID of the source entity
//   - negotiationID: Optional, for negotiated purchases
//   - quantity: Number of units (must be > 0)
//   - unitPrice: Price per unit
//   - subtotal: Subtotal amount from pricing snapshot (Quantity * UnitPrice)
//   - shippingTotal: Shipping cost
//   - commissionPercent: Commission percentage for record (e.g., 5 for 5%)
//   - escrowBase: CANONICAL buyer-funded base from the pricing token = PD + S.
//     The payment/service fee (F) is NOT part of it: TotalPayableAmount is derived
//     as escrowBase + serviceFeeAmount, so F can never leak into the base.
//   - commissionAmount: Commission amount snapshot from pricing token
//   - shippingSource: "for_sale" or "shipping_quote"
//   - shippingQuoteID: Quote ID when using shipping quote (TASK F)
//   - shippingQuotePrice: Quote price snapshot when using shipping quote (TASK F)
//   - paymentExpiresAt: When payment window closes (SINGLE SOURCE OF TRUTH)
//
// NOTE: the order does not carry auction settlement metadata (a pricing-token/
// auction concern validated at creation). The buyer's selected payment method
// IS carried on the order (PaymentMethodCode) as of the Phase 2 follow-up: the
// selection is a checkout decision made before order creation, so the order is
// its binding authority and POST /payments enforces against it. This is set by
// the caller after construction (nil for orders without a checkout selection).
//
// VALIDATION GUARDS:
// - Panics if quantity <= 0
// - Panics if unitPrice is negative
// - Panics if escrowBase is negative
// - Panics if sourceType is invalid
//
// FINANCIAL TRUTH:
// - Escrow is managed by the escrow service, NOT calculated here
// - Refunds are tracked in the refund domain, NOT in Order
// - Discounts are applied at order creation with pricing token
// - Buyer-funded base is escrowBase (PD + S); fee F is never part of the base
func NewOrderFromSource(
	buyerID, sellerID uuid.UUID,
	sourceType OrderSourceType,
	sourceID uuid.UUID,
	negotiationID *uuid.UUID,
	quantity int,
	unitPrice, subtotal, shippingTotal money.Money,
	commissionPercent int64,
	commissionAmount money.Money, // Commission amount from pricing snapshot
	serviceFeeAmount money.Money, // Flat buyer checkout service fee snapshot
	escrowBase money.Money, // CANONICAL buyer-funded base = PD + S (payment fee F is NOT part of it)
	shippingSetupID *uuid.UUID, // NULLABLE: nil when using shipping quote
	shippingSetupName string,
	shippingTransportType string,
	preparationTimeSnapshot string,
	shippingSource *string, // Shipping source ("for_sale" or "shipping_quote")
	shippingQuoteID *uuid.UUID, // TASK F: Quote ID when using shipping quote
	shippingQuotePrice *int64, // TASK F: Quote price snapshot
	pricingTokenID *uuid.UUID, // Pricing token used for this order (prevents double-ordering)
	paymentExpiresAt time.Time, // When payment window closes (SINGLE SOURCE OF TRUTH)
) *Order {
	// Validation guards
	if quantity <= 0 {
		panic("order: quantity must be positive")
	}
	if unitPrice.IsNegative() {
		panic("order: unit price cannot be negative")
	}
	if escrowBase.IsNegative() {
		panic("order: escrow base (PD + S) cannot be negative")
	}

	// D2: Max price cap validation
	// Prevents absurd prices that could cause system issues or fraud
	// Cap: 50,000,000,000 (50 billion in smallest currency unit = 500M IDR)
	// This is a reasonable upper bound for any legitimate transaction
	const maxUnitPrice = 50_000_000_000
	if unitPrice.Int64() > maxUnitPrice {
		panic(fmt.Sprintf("order: unit price exceeds maximum allowed: %d > %d", unitPrice.Int64(), maxUnitPrice))
	}

	// Validation guard: source type must be valid
	if !sourceType.IsValid() {
		panic(fmt.Sprintf("order: invalid source type: %s", sourceType))
	}

	now := time.Now()
	orderNum := GenerateOrderNumber()

	// Subtotal is provided from pricing snapshot (NO calculation)
	// commissionPercent is kept for record only

	return &Order{
		ID:                        uuid.New(),
		OrderNumber:               &orderNum,
		BuyerID:                   buyerID,
		SellerID:                  sellerID,
		SourceType:                sourceType,
		SourceID:                  sourceID,
		NegotiationID:             negotiationID,
		Quantity:                  quantity,
		UnitPrice:                 unitPrice,
		Subtotal:                  subtotal,
		ShippingTotal:             shippingTotal,
		CommissionPercent:         commissionPercent,
		CommissionAmount:          commissionAmount,
		ServiceFeeAmount:          serviceFeeAmount,
		BuyerFundedBaseAmount:     escrowBase,                       // CANONICAL: PD + S
		TotalPayableAmount:        escrowBase.Add(serviceFeeAmount), // PD + S + F
		ShippingSetupID:           shippingSetupID,
		ShippingSetupName:         shippingSetupName,
		ShippingTransportType:     shippingTransportType,
		ShippingSource:            shippingSource,
		ShippingQuoteID:           shippingQuoteID,    // TASK F: Store quote ID
		ShippingQuotePrice:        shippingQuotePrice, // TASK F: Store quote price
		PricingTokenID:            pricingTokenID,     // Store pricing token ID (prevents double-ordering)
		PreparationTimeSnapshot:   preparationTimeSnapshot,
		ReadyToShipBy:             nil, // Will be calculated when order is marked as paid
		Status:                    StatusPending,
		AutoReleaseAt:             nil,
		ConfirmationExtensionUsed: false,
		ConfirmationExtendedAt:    nil,
		PaymentExpiresAt:          paymentExpiresAt, // SINGLE SOURCE OF TRUTH for expiry
		CreatedAt:                 now,
		UpdatedAt:                 now,
	}
}
