package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	ordermedia "github.com/hishumi/backend/internal/commerce/order/media"
	addressentity "github.com/hishumi/backend/internal/identity/address/entity"
	paymentRepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
)

// Decision Contract from Backend
//
// Backend is the SINGLE SOURCE OF TRUTH for all business decisions.
// Frontend MUST NOT derive state or allowed actions from other fields.
//
// Use decision.allowed_actions to determine which UI actions to show.
// Use decision.state for authoritative business state.
// Use decision.display for UI rendering hints (labels, badges, warnings).

// AllowedAction represents all possible actions that can be taken on an order.
// This enum is the single source of truth for valid actions.
type AllowedAction string

const (
	// ActionMarkShipped - Seller can mark order as shipped
	ActionMarkShipped AllowedAction = "mark_shipped"
	// ActionComplete - Buyer can complete/confirm the order (B4A: single-click from shipped)
	ActionComplete AllowedAction = "complete"
	// ActionOpenResolution - Buyer can open the ONE Resolution Case
	ActionOpenResolution AllowedAction = "open_resolution"
	// ActionViewResolution - Buyer/seller can view the active Resolution Case
	ActionViewResolution AllowedAction = "view_resolution"
	// ActionRespondResolution - Seller can accept/reject the active Resolution Case
	ActionRespondResolution AllowedAction = "respond_resolution"
	// ActionCancel - Buyer can cancel the order
	ActionCancel AllowedAction = "cancel"
	// ActionExtendConfirmation - Buyer can extend confirmation deadline
	ActionExtendConfirmation AllowedAction = "extend_confirmation"
	// ActionAcceptRefund - Seller can accept refund request
	ActionAcceptRefund AllowedAction = "accept_refund"
	// ActionRejectRefund - Seller can reject refund request
	ActionRejectRefund AllowedAction = "reject_refund"
	// ActionPay - Buyer can resume or continue payment
	ActionPay AllowedAction = "pay"
	// ActionRate - Buyer can submit a one-time rating/review for a completed order
	ActionRate AllowedAction = "rate"
	// ActionNone - No action available
	ActionNone AllowedAction = "none"
)

// String returns the string representation of the action
func (a AllowedAction) String() string {
	return string(a)
}

// =============================================================================
// MULTI-ACTION COMMAND ENGINE V3 - Production Hardened
// =============================================================================
// Backend defines ALL behavior. Frontend renders from action definitions.
//
// Action structure:
// - type: enum of the action
// - label_key: localization key for UI
// - enabled: whether action is currently available
// - blocked: why action is disabled (with resolution)
// - endpoint: API endpoint to call
// - method: HTTP method
// - requires_idempotency: whether action requires idempotency key (always true for mutations)
// - financial: whether this action affects money (requires ledger validation)
// - input_schema: structured input definition with validation
//
// Decision structure:
// - state: authoritative business state
// - version: decision version (for optimistic concurrency)
// - decision_version: increments when decision structure changes
// - primary_action: main CTA
// - secondary_actions: alternative actions
// - display: UI hints (badges, warnings)
//
// Action Request structure:
// - idempotency_key: required for all mutation actions
// - decision_version: client's decision version for optimistic concurrency
// - input: validated against input_schema
//
// Action Result structure:
// - success: boolean
// - next_state: new order state after action
// - refresh_targets: what UI elements to refresh
// - error: structured error with type, code, message_key
// =============================================================================

// ActionBlockedReason explains why an action is not available.
type ActionBlockedReason struct {
	Action           AllowedAction  `json:"action"`                      // The blocked action
	MessageKey       string         `json:"message_key"`                 // Localization key for error message
	Reason           string         `json:"reason,omitempty"`            // Human-readable reason (fallback)
	Code             string         `json:"code"`                        // Machine-readable reason code
	ResolutionAction *AllowedAction `json:"resolution_action,omitempty"` // Action to resolve the block
	ResolutionLabel  *string        `json:"resolution_label,omitempty"`  // Label for resolution button
}

// InputFieldType defines the type of input field.
type InputFieldType string

const (
	InputTypeText     InputFieldType = "text"
	InputTypeTextarea InputFieldType = "textarea"
	InputTypeFile     InputFieldType = "file"
	InputTypeNumber   InputFieldType = "number"
	InputTypeSelect   InputFieldType = "select"
	InputTypeDate     InputFieldType = "date"
)

// InputFieldValidation defines validation rules for an input field.
type InputFieldValidation struct {
	Required  *bool    `json:"required,omitempty"`
	MinLength *int     `json:"min_length,omitempty"`
	MaxLength *int     `json:"max_length,omitempty"`
	Min       *int64   `json:"min,omitempty"`
	Max       *int64   `json:"max,omitempty"`
	Pattern   *string  `json:"pattern,omitempty"`
	Options   []string `json:"options,omitempty"` // For select type
}

// InputFieldDefinition defines a single input field in the schema.
type InputFieldDefinition struct {
	Key         string                `json:"key"`                   // Field key for request body
	LabelKey    string                `json:"label_key"`             // Localization key for label
	Type        InputFieldType        `json:"type"`                  // Field type
	Placeholder *string               `json:"placeholder,omitempty"` // Placeholder text
	Validation  *InputFieldValidation `json:"validation,omitempty"`  // Validation rules
	Default     interface{}           `json:"default,omitempty"`     // Default value
}

// InputSchema defines the structured input for an action.
type InputSchema struct {
	Fields []InputFieldDefinition `json:"fields"` // Array of field definitions
}

// RefreshTarget defines what UI elements to refresh after action.
type RefreshTarget string

const (
	RefreshTargetOrder        RefreshTarget = "order"
	RefreshTargetDecision     RefreshTarget = "decision"
	RefreshTargetPayments     RefreshTarget = "payments"
	RefreshTargetMessages     RefreshTarget = "messages"
	RefreshTargetTimeline     RefreshTarget = "timeline"
	RefreshTargetParticipants RefreshTarget = "participants"
)

// Action represents a single executable action on an order.
// Frontend renders buttons directly from this structure - no business logic in UI.
type Action struct {
	Type                AllowedAction        `json:"type"`                   // Action type enum
	LabelKey            string               `json:"label_key"`              // Localization key for button label
	Enabled             bool                 `json:"enabled"`                // Whether the action is currently enabled
	Blocked             *ActionBlockedReason `json:"blocked,omitempty"`      // Why blocked (if disabled)
	Endpoint            string               `json:"endpoint"`               // API endpoint to call
	Method              string               `json:"method"`                 // HTTP method (POST, PATCH, etc.)
	RequiresIdempotency bool                 `json:"requires_idempotency"`   // Whether action requires idempotency key
	Financial           bool                 `json:"financial"`              // Whether action affects money (ledger validation)
	InputSchema         *InputSchema         `json:"input_schema,omitempty"` // Structured input definition
	// DEPRECATED: Use InputSchema instead
	RequiresInput bool    `json:"requires_input,omitempty"` // Whether action needs user input
	InputHint     *string `json:"input_hint,omitempty"`     // Placeholder/input hint if requires_input
	InputType     *string `json:"input_type,omitempty"`     // Input type: "text", "textarea", "file", etc.
}

// Decision represents the decision contract for an order (V3 - Production Hardened).
type Decision struct {
	State            string        `json:"state"`                       // Authoritative business state (order status)
	Version          string        `json:"version"`                     // Decision contract version
	DecisionVersion  int64         `json:"decision_version"`            // Optimistic concurrency counter
	PrimaryAction    *Action       `json:"primary_action,omitempty"`    // Main call-to-action
	SecondaryActions []Action      `json:"secondary_actions,omitempty"` // Alternative actions
	Display          *DisplayHints `json:"display,omitempty"`           // UI rendering hints
}

// =============================================================================
// ACTION REQUEST AND RESULT - V3 Production Hardened
// ============================================================================

// ErrorType defines the category of error.
type ErrorType string

const (
	ErrorTypeValidation ErrorType = "validation" // Input validation failed
	ErrorTypeBusiness   ErrorType = "business"   // Business rule violation
	ErrorTypeSystem     ErrorType = "system"     // Internal system error
	ErrorTypeAuth       ErrorType = "auth"       // Authorization/permission error
)

// ActionError represents a structured error response.
type ActionError struct {
	Type       ErrorType `json:"type"`        // Error category
	Code       string    `json:"code"`        // Machine-readable error code
	MessageKey string    `json:"message_key"` // Localization key for message
	Message    string    `json:"message"`     // Human-readable fallback message
	Details    *struct {
		Field   *string                `json:"field,omitempty"`   // Field that caused the error (for validation)
		Reason  *string                `json:"reason,omitempty"`  // Detailed reason
		Context map[string]interface{} `json:"context,omitempty"` // Additional context
	} `json:"details,omitempty"`
}

// ActionResultMetadata contains metadata about the result of an action.
type ActionResultMetadata struct {
	Success        bool            `json:"success"`                   // Whether the action succeeded
	NextState      *string         `json:"next_state,omitempty"`      // New order state after action
	RefreshTargets []RefreshTarget `json:"refresh_targets,omitempty"` // UI elements to refresh
	Error          *ActionError    `json:"error,omitempty"`           // Error if success=false
	Data           interface{}     `json:"data,omitempty"`            // Additional data
}

// ActionRequest represents a client action execution request.
type ActionRequest struct {
	IdempotencyKey  string                 `json:"idempotency_key"`  // Required for all mutations
	DecisionVersion int64                  `json:"decision_version"` // Client's decision version for optimistic concurrency
	Input           map[string]interface{} `json:"input,omitempty"`  // Validated against input_schema
}

// NextAction represents the next recommended action with full context.
type NextAction struct {
	Type     AllowedAction        `json:"type"`              // Action type enum
	LabelKey string               `json:"label_key"`         // Localization key for the button label
	Enabled  bool                 `json:"enabled"`           // Whether the action is currently enabled
	Blocked  *ActionBlockedReason `json:"blocked,omitempty"` // Why blocked (if disabled)
}

// DisplayHints contains UI hints for rendering (NON-AUTHORITATIVE).
//
// These are UI hints ONLY. Frontend MUST NOT derive state or
// allowed_actions from these hints. Always use decision.state and
// decision.allowed_actions for logic.
type DisplayHints struct {
	Badge                *string `json:"badge,omitempty"`                  // Warning/info badge text
	BadgeVariant         *string `json:"badge_variant,omitempty"`          // Badge style (info, warning, error, success)
	Warning              *string `json:"warning,omitempty"`                // Warning message
	Info                 *string `json:"info,omitempty"`                   // Info message
	TimeRemainingSeconds *int    `json:"time_remaining_seconds,omitempty"` // Time remaining for action

	// Next Action - Full context object (replaces simple string fields)
	NextAction *NextAction `json:"next_action,omitempty"` // Complete next action with type, label, enabled status
}

// OrderDetailResponse represents the response for GET /api/v1/orders/{id}.
// It includes the order entity with decision contract.
//
// ARCHITECTURAL NOTES:
//   - DiscountedProductAmount (PD) and DiscountAmount (D) are derived from the
//     persisted canonical money model (P − D = PD = base − S); orders do not
//     persist a separate discount column.
//   - SellerNetAmount is the canonical release split (base − C), the exact
//     seller payable credit booked by RecordOrderRelease at settlement. It is
//     emitted ONLY to the seller perspective.
//   - Seller-side fields (commission_percent, commission_amount,
//     seller_net_amount) are withheld from the buyer perspective: the buyer
//     must never see seller deductions.
//   - BuyerFundedBaseAmount is the canonical buyer base from the pricing-token
//     snapshot (PD + S); commission C is seller/platform-side and is NOT
//     buyer-funded cash.
//   - Refund state is owned by the refund domain/ledger, not stored on Order.
type OrderDetailResponse struct {
	// Order fields (flattened from Order entity for response)
	ID          uuid.UUID `json:"id"`
	OrderNumber *string   `json:"order_number,omitempty"`
	BuyerID     uuid.UUID `json:"buyer_id"`
	SellerID    uuid.UUID `json:"seller_id"`
	// MediaThumbnailURL is DERIVED from the immutable order media snapshot at
	// response time (canonical first-image medium variant / video poster).
	MediaThumbnailURL *string `json:"media_thumbnail_url,omitempty"`
	// Media is the canonical typed media block projected from the same frozen
	// snapshot (MediaWireItems). Detail/viewer consumers render `url`; list
	// surfaces render `media_thumbnail_url`.
	Media        []map[string]interface{} `json:"media,omitempty"`
	BuyerName    string                   `json:"buyer_name"`
	BuyerAvatar  *string                  `json:"buyer_avatar,omitempty"`
	SellerAvatar *string                  `json:"seller_avatar,omitempty"`

	// Phase 5 Stage 1 — SELLER/FARM CONTRACT CONVERGENCE (additive).
	// These are populated alongside the legacy buyer_name field
	// fields with strict source separation (NEVER COALESCE, NEVER live):
	//   - buyer_username    ← user_profiles.username
	//   - seller_username   ← user_profiles.username  (NEVER store_name)
	//   - seller_farm_name  ← orders.seller_store_name_snapshot, frozen at
	//                         creation from seller_profiles.store_name
	//   - seller_avatar_url ← user_profiles.avatar_url
	BuyerUsername  string `json:"buyer_username"`
	SellerUsername string `json:"seller_username"`
	// SellerFarmName is the order's frozen store snapshot
	// (orders.seller_store_name_snapshot, NOT NULL). Never live data.
	SellerFarmName  string `json:"seller_farm_name"`
	SellerAvatarURL string `json:"seller_avatar_url"`

	// Source
	SourceType    string     `json:"source_type"`
	SourceID      uuid.UUID  `json:"source_id"`
	NegotiationID *uuid.UUID `json:"negotiation_id,omitempty"`

	// Pricing Snapshot (immutable at order creation)
	Quantity      int   `json:"quantity"`
	UnitPrice     int64 `json:"unit_price"`
	Subtotal      int64 `json:"subtotal"`
	ShippingTotal int64 `json:"shipping_total"`
	// DiscountAmount is D = P − PD. Shown to both perspectives: it is the
	// seller-funded product discount and part of the buyer's price story.
	DiscountAmount int64 `json:"discount_amount"`
	// DiscountedProductAmount is PD = (P − D), derived from the persisted
	// canonical base (base − S). Never re-derived from the buyer total.
	DiscountedProductAmount int64 `json:"discounted_product_amount"`
	// CommissionPercent/CommissionAmount (C) are SELLER-side deductions and are
	// omitted from the buyer perspective (omitempty + zeroed for buyers).
	CommissionPercent int64 `json:"commission_percent,omitempty"`
	CommissionAmount  int64 `json:"commission_amount,omitempty"`
	// SellerNetAmount is the canonical seller release split (base − C). It is
	// sellers-only; omitted from the buyer perspective.
	SellerNetAmount int64 `json:"seller_net_amount,omitempty"`
	// ServiceFeeAmount (F) is the BUYER payment fee. It is never part of the
	// seller deduction and never enters seller net earnings.
	ServiceFeeAmount   int64 `json:"service_fee_amount"`
	TotalPayableAmount int64 `json:"total_payable_amount"`
	// BuyerFundedBaseAmount is the canonical buyer-funded base PD+S.
	// It is the default refund amount and the money-base invariant.
	BuyerFundedBaseAmount int64 `json:"buyer_funded_base_amount"`

	// Shipping option snapshot
	ShippingSetupID       uuid.UUID `json:"shipping_option_id"`
	ShippingSetupName     string    `json:"shipping_option_name"`
	ShippingTransportType string    `json:"shipping_transport_type"`

	// Shipping Readiness Snapshot (for overdue calculation)
	PreparationTimeSnapshot *string `json:"preparation_time_snapshot,omitempty"`
	ReadyToShipBy           *int64  `json:"ready_to_ship_by,omitempty"`

	// Overdue Display Layer (computed, not persisted)
	OverdueTier *string `json:"overdue_tier,omitempty"` // none, overdue, severely_overdue, critical_overdue
	OverdueDays *int    `json:"overdue_days,omitempty"` // Days past ready_to_ship_by (0 if not overdue)
	IsOverdue   *bool   `json:"is_overdue,omitempty"`   // Convenience boolean

	// Shipping Proof (set when order is marked as shipped)
	ProofType          *string `json:"proof_type,omitempty"`           // "tracking" | "phone" | "manual"
	TrackingNumber     *string `json:"tracking_number,omitempty"`      // tracking number or phone
	ShippingProofMedia *string `json:"shipping_proof_media,omitempty"` // URL to proof image/document
	ShippingNote       *string `json:"shipping_note,omitempty"`        // Optional shipping note

	// Status
	Status string `json:"status"`
	// EscrowStatus is a READ-TIME view of the canonical escrow row's status
	// (escrows table — sole authority). Empty/omitted when the order has no
	// escrow row (unpaid orders never have one).
	EscrowStatus  string `json:"escrow_status,omitempty"`
	AutoReleaseAt *int64 `json:"auto_release_at,omitempty"`

	// Confirmation extension
	ConfirmationExtensionUsed bool   `json:"confirmation_extension_used"`
	ConfirmationExtendedAt    *int64 `json:"confirmation_extended_at,omitempty"`

	// Buyer notes (optional, set by buyer at checkout)
	BuyerNotes *string `json:"buyer_notes,omitempty"`

	// Payment reference
	PaymentID *uuid.UUID `json:"payment_id,omitempty"`
	// PaymentStatus is the status of the active/latest payment for this order.
	// Source: payments table, prioritised settlement > capture > pending > others.
	// Nil when no payment record exists (e.g. order still awaiting initial payment intent).
	PaymentStatus *string `json:"payment_status,omitempty"`
	// PaymentMethodCode is the EXACT payment method bound to this order at
	// checkout (orders.payment_method_code). When set, the order-detail retry
	// flow MUST pay with this method — the backend rejects any other. Nil for
	// orders created without a checkout selection (auction bid-win), which select
	// a method at first payment.
	PaymentMethodCode *string `json:"payment_method_code,omitempty"`

	// Timestamps
	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
	// PaidAt is the moment the gateway accepted the buyer's money
	// (payments.paid_at of the active settled/capture row). Nil until a
	// payment settles — never approximated from order timestamps.
	PaidAt *int64 `json:"paid_at,omitempty"`
	// ShippedAt is the seller's mark-ship time, reconstructed exactly from
	// orders.auto_release_at (minus the confirmation window and the one-time
	// extension when used). Orders store no shipped_at column; this is the
	// inverse of MarkShipped(), not a guess.
	ShippedAt *int64 `json:"shipped_at,omitempty"`
	// CompletedAt is exposed because the canonical mobile consumer renders the
	// completion step of the order status timeline from it.
	CompletedAt *int64 `json:"completed_at,omitempty"`

	// Decision Contract - Backend is SINGLE SOURCE OF TRUTH for business decisions
	Decision *Decision `json:"decision,omitempty"`

	// Active refund visibility for seller/buyer follow-up actions.
	// Source: refund service lookup in GET /orders/:id handler.
	HasActiveRefund bool                 `json:"has_active_refund"`
	ActiveRefund    *ActiveRefundSummary `json:"active_refund"`

	// Canonical resolution case (one door for order problems).
	ResolutionCase *ResolutionCaseSummary `json:"resolution_case,omitempty"`

	// CancelReason is the buyer's free-text cancellation reason from the
	// manual cancel dialog (owner canonical 3C-2). NULL for automatic/
	//system cancellations; omitted from the wire when absent.
	CancelReason *string `json:"cancel_reason,omitempty"`

	// Shipping Source + Origin (I1-C1: now persisted)
	ShippingSource *string                        `json:"shipping_source,omitempty"` // "for_sale" or "shipping_quote"
	ShippingOrigin *addressentity.AddressSnapshot `json:"shipping_origin,omitempty"` // Seller location snapshot (location only)

	// Sender + recipient contacts, frozen at order creation
	// (orders.sender_name/sender_phone/recipient_name/recipient_phone).
	// Sender resolves from the seller profile; the recipient is the EXPLICIT
	// checkout name/phone (no profile fallback). Addresses carry no contacts.
	SenderName     string `json:"sender_name"`
	SenderPhone    string `json:"sender_phone"`
	RecipientName  string `json:"recipient_name"`
	RecipientPhone string `json:"recipient_phone"`

	// Nested objects (optional, populated when available)
	Items []*OrderItemDTO `json:"items,omitempty"`

	// ShippingAddress is the immutable buyer address snapshot frozen at order
	// creation (persisted as orders.address_snapshot). The legacy
	// `shipping_destination` key was purged; `shipping_address` is the canonical
	// wire key and matches the admin order detail surface.
	ShippingAddress *addressentity.AddressSnapshot `json:"shipping_address,omitempty"`
}

// ActiveRefundSummary is the seller/buyer-safe refund payload surfaced in
// GET /orders/:id for active refund visibility.
type ActiveRefundSummary struct {
	ID              uuid.UUID `json:"id"`
	OrderID         uuid.UUID `json:"order_id"`
	BuyerID         uuid.UUID `json:"buyer_id"`
	SellerID        uuid.UUID `json:"seller_id"`
	Status          string    `json:"status"`
	Reason          string    `json:"reason"`
	Description     *string   `json:"description,omitempty"`
	RequestedAmount int64     `json:"requested_amount"`
	SellerNotes     *string   `json:"seller_notes,omitempty"`
	EvidenceURLs    []string  `json:"evidence_urls,omitempty"`
	CreatedAt       int64     `json:"created_at"`
	UpdatedAt       int64     `json:"updated_at"`
	AdminNotes      *string   `json:"admin_notes,omitempty"`
	ResolvedAt      *int64    `json:"resolved_at,omitempty"`
	GatewayStatus   *string   `json:"gateway_status,omitempty"`
}

// ResolutionCaseSummary is the one-door problem payload surfaced with order
// detail. It never carries financial-execution authority; it is a read view of
// the canonical resolution case.
type ResolutionCaseSummary struct {
	ID             uuid.UUID  `json:"id"`
	OrderID        uuid.UUID  `json:"order_id"`
	Status         string     `json:"status"`
	SettlementStatus string   `json:"settlement_status"`
	ReasonCode     string     `json:"reason_code"`
	Description    *string    `json:"description,omitempty"`
	EvidenceURLs   []string   `json:"evidence_urls,omitempty"`
	RequestedAmount int64     `json:"requested_amount"`
	ApprovedAmount *int64     `json:"approved_amount,omitempty"`
	SellerResponseDeadline *int64 `json:"seller_response_deadline,omitempty"`
	SellerDecision *string    `json:"seller_decision,omitempty"`
	SellerNotes    *string    `json:"seller_notes,omitempty"`
	SellerEvidenceURLs []string `json:"seller_evidence_urls,omitempty"`
	AdminDecision  *string    `json:"admin_decision,omitempty"`
	AdminDecisionAmount *int64 `json:"admin_decision_amount,omitempty"`
	AdminNotes     *string    `json:"admin_notes,omitempty"`
	OpenedAt       int64      `json:"opened_at"`
	DecidedAt      *int64     `json:"decided_at,omitempty"`
	ClosedAt       *int64     `json:"closed_at,omitempty"`
}

// OrderItemDTO represents an order item with snapshot data from order creation time.
// It reflects the OrderItem entity structure for API responses.
type OrderItemDTO struct {
	ID                uuid.UUID `json:"id"`
	ProductID         uuid.UUID `json:"product_id"`
	Name              string    `json:"name"`                // Product title snapshot
	UnitPriceSnapshot int64     `json:"unit_price_snapshot"` // Price per unit at order time
	Quantity          int       `json:"quantity"`
	// Immutable Product identity/model snapshot captured at order creation.
	Variety        string  `json:"variety"`
	SizeCM         *int    `json:"size_cm"`
	InventoryModel *string `json:"inventory_model"`
}

// =============================================================================
// DECISION V2 BUILDERS - Multi-Action Command Engine
// =============================================================================

const (
	// DecisionContractVersion is the current version of the decision contract format
	DecisionContractVersion = "3.0.0"
)

// NewDecisionV3 creates a new Decision (V3) with state and actions.
func NewDecisionV3(state string, decisionVersion int64) *Decision {
	return &Decision{
		State:            state,
		Version:          DecisionContractVersion,
		DecisionVersion:  decisionVersion,
		PrimaryAction:    nil,
		SecondaryActions: []Action{},
	}
}

// DecisionInput is the explicit, complete input the canonical decision and
// display builders consume. It carries EXACTLY the fields the rule tables
// read — no more, no less — so both read surfaces can share one authority:
//   - the DETAIL path fills it from the fully-hydrated entity.Order;
//   - the LIST path fills it from the page projection plus one batch read
//     of the orders decision facts (payment_expires_at, ready_to_ship_by,
//     confirmation_extension_used).
//
// Neither path forms a partial entity.Order: the rules never read any field
// absent here, and this struct never claims to represent a full order.
type DecisionInput struct {
	OrderID   uuid.UUID
	SellerID  uuid.UUID
	Status    entity.Status
	UpdatedAt time.Time

	// PaymentExpiresAt is the canonical pay-window authority
	// (orders.payment_expires_at) — the exact predicate CreatePayment enforces.
	PaymentExpiresAt time.Time

	// ReadyToShipBy feeds the canonical overdue rules (status + deadline).
	ReadyToShipBy *time.Time

	// AutoReleaseAt feeds the shipped time-remaining hint and the
	// extend-confirmation window; ConfirmationExtensionUsed gates the
	// one-time extend action.
	AutoReleaseAt             *time.Time
	ConfirmationExtensionUsed bool

	// Caller/view context.
	Role               string
	PaymentStatus      *string // RAW payments.status (gateway vocabulary) — same as detail
	HasActiveRefund    bool
	ActiveRefundStatus *string
	EscrowHolding      bool

	// ResolutionCase is the active canonical order-problem case, if any.
	ResolutionCase *ResolutionCaseSummary

	// RatingExists reports whether the order already has a rating row
	// (ANY row, including an invalidated one — the rating domain rejects
	// re-rating after invalidation). Tri-state honesty:
	//   - nil  = unknown on this surface → the rate action is NEVER offered
	//   - false = not yet rated          → rate offered iff completed + buyer
	//   - true  = already rated          → rate never offered
	// The DETAIL surface resolves it through the canonical RatingReader;
	// surfaces that have not verified the fact (e.g. the list projection)
	// leave it nil rather than guessing false.
	RatingExists *bool
}

// BuildDecision is the single exported entry to the canonical decision
// builder. Every read surface (detail, list) must produce its Decision
// through this function; no surface may restate the rule tables.
func BuildDecision(in DecisionInput) *Decision {
	return buildDecisionV2ForOrder(in)
}

// WithDecisionVersion sets the decision version for optimistic concurrency.
func (d *Decision) WithDecisionVersion(version int64) *Decision {
	d.DecisionVersion = version
	return d
}

// WithPrimaryAction sets the primary action for the decision.
func (d *Decision) WithPrimaryAction(action *Action) *Decision {
	d.PrimaryAction = action
	return d
}

// WithSecondaryActions adds secondary actions to the decision.
func (d *Decision) WithSecondaryActions(actions ...Action) *Decision {
	d.SecondaryActions = append(d.SecondaryActions, actions...)
	return d
}

// WithDisplayV2 adds display hints to the decision (V2).
func (d *Decision) WithDisplayV2(display *DisplayHints) *Decision {
	d.Display = display
	return d
}

// NewAction creates a new Action with the given parameters.
func NewAction(actionType AllowedAction, labelKey string, endpoint string, method string) *Action {
	return &Action{
		Type:                actionType,
		LabelKey:            labelKey,
		Enabled:             true,
		Endpoint:            endpoint,
		Method:              method,
		RequiresIdempotency: true, // All mutations require idempotency by default
		Financial:           false,
		RequiresInput:       false,
	}
}

// WithIdempotency sets whether the action requires an idempotency key.
func (a *Action) WithIdempotency(requires bool) *Action {
	a.RequiresIdempotency = requires
	return a
}

// WithFinancial marks the action as affecting money (requires ledger validation).
func (a *Action) WithFinancial() *Action {
	a.Financial = true
	return a
}

// WithInputSchema sets the structured input schema for the action.
func (a *Action) WithInputSchema(schema *InputSchema) *Action {
	a.InputSchema = schema
	return a
}

// WithInputField adds a single input field to the action's input schema.
func (a *Action) WithInputField(key, labelKey, fieldType string, required bool) *Action {
	if a.InputSchema == nil {
		a.InputSchema = &InputSchema{Fields: []InputFieldDefinition{}}
	}
	req := required
	a.InputSchema.Fields = append(a.InputSchema.Fields, InputFieldDefinition{
		Key:        key,
		LabelKey:   labelKey,
		Type:       InputFieldType(fieldType),
		Validation: &InputFieldValidation{Required: &req},
	})
	return a
}

// WithInput sets input requirements for the action.
// DEPRECATED: Use WithInputSchema or WithInputField instead.
func (a *Action) WithInput(inputHint string, inputType string) *Action {
	a.RequiresInput = true
	a.InputHint = &inputHint
	a.InputType = &inputType
	return a
}

// WithBlocked sets the action as blocked with a reason.
func (a *Action) WithBlocked(messageKey string, code string, resolution *AllowedAction, resolutionLabel *string) *Action {
	a.Enabled = false
	a.Blocked = &ActionBlockedReason{
		Action:           a.Type,
		MessageKey:       messageKey,
		Code:             code,
		ResolutionAction: resolution,
		ResolutionLabel:  resolutionLabel,
	}
	return a
}

// NewDisplayHints creates a new DisplayHints.
func NewDisplayHints() *DisplayHints {
	return &DisplayHints{}
}

// WithBadge sets the badge and variant.
func (dh *DisplayHints) WithBadge(badge, variant string) *DisplayHints {
	dh.Badge = &badge
	dh.BadgeVariant = &variant
	return dh
}

// WithWarning sets the warning message.
func (dh *DisplayHints) WithWarning(warning string) *DisplayHints {
	dh.Warning = &warning
	return dh
}

// WithInfo sets the info message.
func (dh *DisplayHints) WithInfo(info string) *DisplayHints {
	dh.Info = &info
	return dh
}

// WithTimeRemaining sets the time remaining in seconds.
func (dh *DisplayHints) WithTimeRemaining(seconds int) *DisplayHints {
	dh.TimeRemainingSeconds = &seconds
	return dh
}

// WithNextAction sets the next action with full context (type, label, enabled, blocked reason).
func (dh *DisplayHints) WithNextAction(actionType AllowedAction, labelKey string, enabled bool) *DisplayHints {
	dh.NextAction = &NextAction{
		Type:     actionType,
		LabelKey: labelKey,
		Enabled:  enabled,
	}
	return dh
}

// WithNextActionBlocked sets the next action as blocked with a reason.
func (dh *DisplayHints) WithNextActionBlocked(actionType AllowedAction, labelKey string, reason string, code string) *DisplayHints {
	dh.NextAction = &NextAction{
		Type:     actionType,
		LabelKey: labelKey,
		Enabled:  false,
		Blocked: &ActionBlockedReason{
			Action: actionType,
			Reason: reason,
			Code:   code,
		},
	}
	return dh
}

// OrderToDetailResponse converts an Order entity to OrderDetailResponse with decision contract.
// callerID is used to determine the user's role and compute allowed actions.
// buyerName, buyerAvatar, sellerAvatar are optional participant info (LEGACY).
// orderItems is the list of order items for this order.
//
// Phase 5 Stage 1 — additive seller/farm convergence. Callers should
// use OrderToDetailResponseWithIdentity to populate the new explicit
// fields (buyer_username, seller_username, seller_farm_name,
// seller_avatar_url). This legacy entry point keeps existing callers
// compiling; new callers MUST use the With-variant.
func OrderToDetailResponse(
	order *entity.Order,
	callerID uuid.UUID,
	buyerName, buyerAvatar, sellerAvatar string,
	orderItems []*entity.OrderItem,
) *OrderDetailResponse {
	return OrderToDetailResponseWithIdentity(
		order, callerID,
		buyerName, buyerAvatar, sellerAvatar,
		// New explicit identity fields default to "" — preserves shape.
		// No store-name param: the response carries the order's frozen
		// snapshot only (see With-variant).
		"", "", "",
		orderItems,
		nil,
		false, nil, // No refund state available from legacy caller
		nil, // No payment status available from legacy caller
		nil, // No payment ID available from legacy caller
		nil, // No escrow row available from legacy caller
		nil, // No rating fact available from legacy caller (rate action withheld)
		nil, // No resolution case available from legacy caller
	)
}

// OrderToDetailResponseWithIdentity converts an Order entity to
// OrderDetailResponse with the additive Phase 5 Stage 1 seller/farm
// convergence identity fields populated.
//
// Strict source separation (NEVER COALESCE, NEVER live fallback):
//   - buyerUsername    ← user_profiles.username
//   - sellerUsername   ← user_profiles.username   (NEVER store_name)
//   - SellerFarmName   ← order.SellerStoreNameSnapshot, frozen at creation
//     from seller_profiles.store_name (NEVER live, NEVER
//     username). There is no live fallback: every order
//     carries its snapshot (fail-closed at creation).
//   - sellerAvatarURL  ← user_profiles.avatar_url
//
// Legacy buyerName/buyerAvatar/sellerAvatar are passed
// through unchanged for backward compatibility.
// OrderToDetailResponseWithIdentity preserves the legacy detail signature.
// New consumers that carry a Resolution Case use
// OrderToDetailResponseWithResolution.
func OrderToDetailResponseWithIdentity(
	order *entity.Order,
	callerID uuid.UUID,
	buyerName, buyerAvatar, sellerAvatar string,
	buyerUsername, sellerUsername, sellerAvatarURL string,
	orderItems []*entity.OrderItem,
	activeRefund *ActiveRefundSummary,
	hasActiveRefund bool,
	activeRefundStatus *string,
	paymentStatus *string,
	paymentID *uuid.UUID,
	escrowStatus *string,
	ratingExists *bool,
	opts ...DetailOption,
) *OrderDetailResponse {
	return orderToDetailResponse(
		order, callerID, buyerName, buyerAvatar, sellerAvatar,
		buyerUsername, sellerUsername, sellerAvatarURL, orderItems,
		activeRefund, hasActiveRefund, activeRefundStatus,
		paymentStatus, paymentID, escrowStatus, ratingExists, nil, opts...,
	)
}

// OrderToDetailResponseWithResolution carries the canonical Resolution Case
// read view in the same detail response.
func OrderToDetailResponseWithResolution(
	order *entity.Order,
	callerID uuid.UUID,
	buyerName, buyerAvatar, sellerAvatar string,
	buyerUsername, sellerUsername, sellerAvatarURL string,
	orderItems []*entity.OrderItem,
	activeRefund *ActiveRefundSummary,
	hasActiveRefund bool,
	activeRefundStatus *string,
	paymentStatus *string,
	paymentID *uuid.UUID,
	escrowStatus *string,
	ratingExists *bool,
	resolutionCase *ResolutionCaseSummary,
	opts ...DetailOption,
) *OrderDetailResponse {
	return orderToDetailResponse(
		order, callerID, buyerName, buyerAvatar, sellerAvatar,
		buyerUsername, sellerUsername, sellerAvatarURL, orderItems,
		activeRefund, hasActiveRefund, activeRefundStatus,
		paymentStatus, paymentID, escrowStatus, ratingExists, resolutionCase, opts...,
	)
}

func orderToDetailResponse(
	order *entity.Order,
	callerID uuid.UUID,
	buyerName, buyerAvatar, sellerAvatar string,
	buyerUsername, sellerUsername, sellerAvatarURL string,
	orderItems []*entity.OrderItem,
	activeRefund *ActiveRefundSummary,
	hasActiveRefund bool,
	activeRefundStatus *string, // nil if no active refund; e.g. "pending_seller_review", "seller_rejected"
	paymentStatus *string, // nil when no payment record exists for the order
	paymentID *uuid.UUID, // nil when no payment record exists for the order
	escrowStatus *string, // nil when the order has no escrow row (unpaid); else the live escrows.status
	ratingExists *bool, // nil when the rating fact was not resolved on this request; false = not yet rated; true = already rated
	resolutionCase *ResolutionCaseSummary, // active canonical order-problem case, if any
	opts ...DetailOption, // read-time facts not stored on the Order entity
) *OrderDetailResponse {
	// Determine caller's role
	role := "buyer"
	if order.SellerID == callerID {
		role = "seller"
	}

	// Live escrow state from the canonical escrows table (sole authority).
	// escrowHolding gates the CTA surfaces that must only appear while funds
	// are actually held.
	escrowHolding := escrowStatus != nil && *escrowStatus == "holding"
	escrowStatusWire := ""
	if escrowStatus != nil {
		escrowStatusWire = *escrowStatus
	}

	// Build the canonical decision through the ONE shared authority.
	// Every field the rule tables read is taken from the fully-hydrated
	// entity.Order — no loss relative to the previous direct call.
	decision := BuildDecision(DecisionInput{
		OrderID:                   order.ID,
		SellerID:                  order.SellerID,
		Status:                    order.Status,
		UpdatedAt:                 order.UpdatedAt,
		PaymentExpiresAt:          order.PaymentExpiresAt,
		ReadyToShipBy:             order.ReadyToShipBy,
		AutoReleaseAt:             order.AutoReleaseAt,
		ConfirmationExtensionUsed: order.ConfirmationExtensionUsed,
		Role:                      role,
		PaymentStatus:             paymentStatus,
		HasActiveRefund:           hasActiveRefund,
		ActiveRefundStatus:        activeRefundStatus,
		EscrowHolding:             escrowHolding,
		RatingExists:              ratingExists,
		ResolutionCase:            resolutionCase,
	})

	// Convert timestamps
	var autoReleaseAt *int64
	if order.AutoReleaseAt != nil {
		ts := order.AutoReleaseAt.Unix()
		autoReleaseAt = &ts
	}

	var confirmationExtendedAt *int64
	if order.ConfirmationExtendedAt != nil {
		ts := order.ConfirmationExtendedAt.Unix()
		confirmationExtendedAt = &ts
	}

	var completedAt *int64
	if order.CompletedAt != nil {
		ts := order.CompletedAt.Unix()
		completedAt = &ts
	}

	var shippedAt *int64
	if markShippedAt := order.MarkShippedAt(); markShippedAt != nil {
		ts := markShippedAt.Unix()
		shippedAt = &ts
	}

	// Convert shipping address snapshot (orders.address_snapshot)
	var shippingAddress *addressentity.AddressSnapshot
	if order.AddressSnapshot != nil {
		shippingAddress = order.AddressSnapshot
	}

	// Convert avatar strings to pointers
	var buyerAvatarPtr, sellerAvatarPtr *string
	if buyerAvatar != "" {
		buyerAvatarPtr = &buyerAvatar
	}
	if sellerAvatar != "" {
		sellerAvatarPtr = &sellerAvatar
	}

	// Convert order items to DTOs
	var itemsDTO []*OrderItemDTO
	if len(orderItems) > 0 {
		itemsDTO = make([]*OrderItemDTO, len(orderItems))
		for i, item := range orderItems {
			itemsDTO[i] = &OrderItemDTO{
				ID:                item.ID,
				ProductID:         item.ProductID,
				Name:              item.Name,
				UnitPriceSnapshot: item.UnitPriceSnapshot.Int64(),
				Quantity:          item.Quantity,
				Variety:           item.Variety,
				SizeCM:            item.SizeCM,
				InventoryModel:    item.InventoryModel,
			}
		}
	}

	// Convert preparation time snapshot (string field, nullable if empty).
	// The 1-3 day range IS meaningful information for the buyer — emit whenever
	// the order carries a snapshot (the old "immediate means nothing to say"
	// concept died with the 4-value vocabulary).
	var preparationTimeSnapshot *string
	if order.PreparationTimeSnapshot != "" {
		preparationTimeSnapshot = &order.PreparationTimeSnapshot
	}

	// Convert ready_to_ship_by to timestamp
	var readyToShipBy *int64
	if order.ReadyToShipBy != nil {
		ts := order.ReadyToShipBy.Unix()
		readyToShipBy = &ts
	}

	// =========================================================================
	// FINANCIAL BREAKDOWN (canonical identities — no new fee formula)
	// =========================================================================
	// D  = P − PD           (seller-funded discount)
	// PD = base − S         (canonical discounted product amount)
	// Net= base − C         (the exact seller payable credit at release)
	//
	// All three are derived from the persisted pricing snapshot via the order
	// entity's canonical money-base derivation. No client or server may invent
	// a second money base. Seller-side deductions are emitted ONLY when the
	// caller is the seller — a buyer must never receive seller financials.
	discountAmount := int64(0)
	discountedProductAmount := int64(0)
	sellerNetAmount := int64(0)
	commissionPercent := int64(0)
	commissionAmount := int64(0)
	// The funded gross (PD + S) must be positive for any real order; it is the
	// same guard ReleaseGatewayEscrowToSeller enforces. A 100%-discounted order
	// (PD = 0) is still representable for display.
	if order.BuyerFundedBaseAmount.Int64() > 0 {
		discountedProductAmount = order.DiscountedProductAmount().Int64()
		discountAmount = order.Subtotal.Int64() - discountedProductAmount
		if role == "seller" {
			commissionPercent = order.CommissionPercent
			commissionAmount = order.CommissionAmount.Int64()
			sellerNetAmount = order.BuyerFundedBaseAmount.Int64() - commissionAmount
		}
	}

	// Calculate overdue info
	overdueInfo := order.CalculateOverdueInfo()
	var overdueTier *string
	var overdueDays *int
	var isOverdue *bool
	if overdueInfo.IsOverdue {
		tierStr := string(overdueInfo.Tier)
		overdueTier = &tierStr
		overdueDays = &overdueInfo.DaysOverdue
		isOverdueVal := true
		isOverdue = &isOverdueVal
	}

	resp := &OrderDetailResponse{
		ID:                order.ID,
		OrderNumber:       order.OrderNumber,
		BuyerID:           order.BuyerID,
		SellerID:          order.SellerID,
		MediaThumbnailURL: ordermedia.Thumbnail(order.MediaSnapshot),
		Media:             ordermedia.WireItems(order.MediaSnapshot, order.CreatedAt),
		BuyerName:         buyerName,
		BuyerAvatar:       buyerAvatarPtr,
		SellerAvatar:      sellerAvatarPtr,
		// Phase 5 Stage 1 additive identity fields (strict separation).
		// SellerFarmName is the order's frozen snapshot
		// (orders.seller_store_name_snapshot) — never live data.
		BuyerUsername:           buyerUsername,
		SellerUsername:          sellerUsername,
		SellerFarmName:          order.SellerStoreNameSnapshot,
		SellerAvatarURL:         sellerAvatarURL,
		SourceType:              string(order.SourceType),
		SourceID:                order.SourceID,
		NegotiationID:           order.NegotiationID,
		Quantity:                order.Quantity,
		UnitPrice:               order.UnitPrice.Int64(),
		Subtotal:                order.Subtotal.Int64(),
		ShippingTotal:           order.ShippingTotal.Int64(),
		DiscountAmount:          discountAmount,
		DiscountedProductAmount: discountedProductAmount,
		CommissionPercent:       commissionPercent,
		CommissionAmount:        commissionAmount,
		SellerNetAmount:         sellerNetAmount,
		ServiceFeeAmount:        order.ServiceFeeAmount.Int64(),
		TotalPayableAmount:      order.TotalPayableAmount.Int64(),
		BuyerFundedBaseAmount:   order.BuyerFundedBaseAmount.Int64(),
		ShippingSetupID:         getShippingSetupID(order.ShippingSetupID),
		ShippingSetupName:       order.ShippingSetupName,
		ShippingTransportType:   order.ShippingTransportType,
		PreparationTimeSnapshot: preparationTimeSnapshot,
		ReadyToShipBy:           readyToShipBy,
		OverdueTier:             overdueTier,
		OverdueDays:             overdueDays,
		IsOverdue:               isOverdue,
		// Shipping Proof fields
		ProofType:          order.ProofType,
		TrackingNumber:     order.TrackingNumber,
		ShippingProofMedia: order.ShippingProofMedia,
		ShippingNote:       order.ShippingNote,
		// Shipping Source + Origin (location snapshots)
		ShippingSource: order.ShippingSource,
		ShippingOrigin: order.ShippingOrigin,
		// Sender + recipient contacts (frozen order columns)
		SenderName:     order.SenderName,
		SenderPhone:    order.SenderPhone,
		RecipientName:  order.RecipientName,
		RecipientPhone: order.RecipientPhone,
		// Status
		Status:                    string(order.Status),
		EscrowStatus:              escrowStatusWire,
		AutoReleaseAt:             autoReleaseAt,
		ConfirmationExtensionUsed: order.ConfirmationExtensionUsed,
		ConfirmationExtendedAt:    confirmationExtendedAt,
		BuyerNotes:                nil, // Field not yet implemented in entity
		PaymentID:                 paymentID,
		PaymentStatus:             paymentRepo.CanonicalWireStatusPtr(paymentStatus),
		PaymentMethodCode:         order.PaymentMethodCode,
		CreatedAt:                 order.CreatedAt.Unix(),
		UpdatedAt:                 order.UpdatedAt.Unix(),
		ShippedAt:                 shippedAt,
		CompletedAt:               completedAt,
		CancelReason:              order.CancelReason,
		Decision:                  decision,
		HasActiveRefund:           hasActiveRefund,
		ActiveRefund:              activeRefund,
		ResolutionCase:            resolutionCase,
		Items:                     itemsDTO,
		ShippingAddress:           shippingAddress,
	}

	for _, opt := range opts {
		opt(resp)
	}
	return resp
}

// DetailOption customizes read-time facts that are NOT stored on the Order
// entity (e.g. payments.paid_at). Options keep the ONE detail builder as the
// only place response fields are assembled while the positional signature
// stays stable — adding facts must never grow the parameter list again.
type DetailOption func(*OrderDetailResponse)

// WithPaidAt sets the settled-payment timestamp read from payments.paid_at.
// A nil value leaves the field absent: unpaid/pending orders claim no payment
// time.
func WithPaidAt(paidAt *time.Time) DetailOption {
	return func(resp *OrderDetailResponse) {
		if paidAt == nil {
			return
		}
		ts := paidAt.Unix()
		resp.PaidAt = &ts
	}
}

// selectPayActionLabelKey chooses the label_key for the executable "pay"
// action on a pending buyer order based on the currently selected payment
// row (if any). The action TYPE and ENDPOINT stay constant (pay,
// POST /api/v1/payments) - only the label communicates whether this is a
// fresh payment, a continuation of an active one, a status check on one
// already settling, or a retry after a failed attempt.
//
// CANONICAL PAY WINDOW: this function is only reachable while the order's
// payment window is still open — buildDecisionV2ForOrder / the display
// hints gate exposure on `now < order.PaymentExpiresAt` (the single expiry
// source, same predicate CreatePayment enforces). A pending payment row
// therefore always means "continue within the open window"; the old
// "pending row whose payments.expired_at has lapsed" branch is gone with
// the closed window: no pay action is offered at all.
//
// paymentStatus is the raw gateway status string from the payments table
// (nil when no payment row exists yet).
func selectPayActionLabelKey(paymentStatus *string) string {
	if paymentStatus == nil {
		return "action.pay_now"
	}

	// Settled = the canonical payment predicate (settlement or capture), never a
	// local status list: the payment resource already shows success but the order
	// hasn't caught up yet (webhook/order-sync lag) - buyer should check status,
	// not pay again.
	if paymentRepo.IsSettledStatus(*paymentStatus) {
		return "action.payment_check_status"
	}

	switch *paymentStatus {
	case "challenge":
		// Fraud-review hold - still resolving, not yet actionable either way.
		return "action.payment_check_status"
	case "pending":
		// Window is open (exposure gate) — the row is an active continuation.
		return "action.payment_continue"
	case "deny", "cancel", "expire":
		// Terminal negative outcome on the payment row while the order is
		// still pending AND the window is still open - safest path is a
		// fresh payment attempt.
		return "action.pay_again"
	default:
		return "action.pay_now"
	}
}

// canRateOrder reports whether the Decision V2 contract may offer the rate
// action for this order. The rule is intentionally narrow and mirrors the
// rating domain's CreateRating guards at the contract level (the POST
// endpoint remains the final authority and re-validates everything):
//   - buyer perspective only (rating direction is buyer→seller)
//   - order completed (the only rateable status)
//   - rating existence VERIFIED as false on this surface (nil = unknown →
//     never offer; true = already rated → never offer — one rating per
//     order, immutable after submission)
//
// Rating eligibility lives in the rating domain (completed + buyer + unrated);
// this contract does not model resolution state because the canonical guard
// lives in order completion, not rating — if the POST still rejects,
// the UI surfaces the backend error.
func canRateOrder(in DecisionInput) bool {
	return in.Role == "buyer" &&
		in.Status == entity.StatusCompleted &&
		in.RatingExists != nil &&
		!*in.RatingExists
}

// rateActionInputSchema is the structured input for the rate action. It
// restates the POST /orders/:id/ratings contract (rating_value: required
// 1-5; comment: optional free text) so the UI form and the endpoint share
// one wire definition.
func rateActionInputSchema() *InputSchema {
	required := true
	optional := false
	minValue := int64(1)
	maxValue := int64(5)
	return &InputSchema{
		Fields: []InputFieldDefinition{
			{
				Key:        "rating_value",
				LabelKey:   "label.rating_value",
				Type:       InputTypeNumber,
				Validation: &InputFieldValidation{Required: &required, Min: &minValue, Max: &maxValue},
			},
			{
				Key:        "comment",
				LabelKey:   "label.comment",
				Type:       InputTypeTextarea,
				Validation: &InputFieldValidation{Required: &optional},
			},
		},
	}
}

// buildDisplayHintsForOrder creates display hints for a single order.
// role is either "buyer" or "seller" - determines which user's perspective to use.
// paymentStatus is the buyer's currently selected payment row (nil when none
// exists yet) - see selectPayActionLabelKey.
//
// CANONICAL PAY WINDOW: the buyer pay hint is only offered while
// `now < in.PaymentExpiresAt` — the same predicate CreatePayment enforces
// (single expiry source: orders.payment_expires_at). Past the window the
// hint promises nothing until the lifecycle sweep flips the order to expired.
func buildDisplayHintsForOrder(in DecisionInput) *DisplayHints {
	hints := &DisplayHints{}

	now := time.Now()
	overdueInfo := entity.ComputeOverdueInfo(in.Status, in.ReadyToShipBy)

	switch in.Status {
	case entity.StatusPending:
		badge := "Menunggu Pembayaran"
		variant := "warning"
		hints.WithBadge(badge, variant)
		if now.Before(in.PaymentExpiresAt) {
			hints.WithInfo("Selesaikan pembayaran sebelum waktu habis")
			// Next action: wait for payment
			if in.Role == "seller" {
				hints.WithNextAction(ActionNone, "action.wait_payment", false)
			} else {
				hints.WithNextAction(ActionPay, selectPayActionLabelKey(in.PaymentStatus), true)
			}
		} else {
			// Payment window closed: do not promise an action CreatePayment
			// will reject with 410. The expiry sweep closes the order next.
			hints.WithNextAction(ActionNone, "action.wait_payment", false)
		}

	case entity.StatusPaid:
		// Check for overdue status first
		if overdueInfo.IsOverdue {
			// Use overdue badge and warning
			badge := entity.OverdueBadgeLabel(overdueInfo)
			variant := entity.OverdueBadgeVariant(overdueInfo)
			hints.WithBadge(badge, variant)
			hints.WithWarning(entity.OverdueWarningMessage(overdueInfo))

			// Add info message for buyer based on tier
			if in.Role == "buyer" {
				switch overdueInfo.Tier {
				case entity.OverdueTier1:
					hints.WithInfo("Jika perlu, Anda dapat mengingatkan penjual")
				case entity.OverdueTier2:
					hints.WithInfo("Anda dapat menghubungi penjual atau support")
				case entity.OverdueTier3:
					hints.WithInfo("Disarankan menghubungi support bantuan")
				}
				hints.WithNextAction(ActionNone, "action.wait_shipping", false)
			} else {
				// Seller perspective
				hints.WithInfo("Pesanan ini melewati estimasi siap kirim")
				hints.WithNextAction(ActionMarkShipped, "action.mark_shipped", true)
			}
		} else {
			// Normal paid order (not overdue)
			badge := "Menunggu Pengiriman"
			variant := "info"
			hints.WithBadge(badge, variant)
			if in.Role == "seller" {
				hints.WithNextAction(ActionMarkShipped, "action.mark_shipped", true)
			} else {
				hints.WithNextAction(ActionNone, "action.wait_shipping", false)
			}
		}

	case entity.StatusShipped:
		// B4A: SHIPPED is the buyer decision screen.
		// "Terima Barang" = final acceptance (Complete, financial action).
		// "Ada Masalah" = resolution path (single problem intake).
		badge := "Dalam Pengiriman"
		variant := "success"
		hints.WithBadge(badge, variant)
		if in.Role == "buyer" {
			hints.WithNextAction(ActionComplete, "action.confirm_receipt", true)
		} else {
			hints.WithNextAction(ActionNone, "action.wait_buyer_confirm", false)
		}

		// Add time remaining if auto_release_at is set
		if in.AutoReleaseAt != nil && in.AutoReleaseAt.After(now) {
			remaining := int(time.Until(*in.AutoReleaseAt).Seconds())
			hints.WithTimeRemaining(remaining)
			hints.WithInfo("Otomatis selesai dalam 5 hari")
		}

	case entity.StatusCompleted:
		badge := "Selesai"
		variant := "success"
		hints.WithBadge(badge, variant)
		if canRateOrder(in) {
			hints.WithNextAction(ActionRate, "action.rate_seller", true)
		} else {
			hints.WithNextAction(ActionNone, "action.order_completed", false)
		}

	case entity.StatusCancelled:
		badge := "Dibatalkan"
		variant := "error"
		hints.WithBadge(badge, variant)
		hints.WithNextAction(ActionNone, "action.order_cancelled", false)

	case entity.StatusExpired:
		badge := "Kadaluarsa"
		variant := "error"
		hints.WithBadge(badge, variant)
		hints.WithNextAction(ActionNone, "action.order_expired", false)

	case entity.StatusCancelledTimeout:
		badge := "Dibatalkan (Timeout)"
		variant := "error"
		hints.WithBadge(badge, variant)
		hints.WithInfo("Penjual tidak mengirim dalam batas waktu")
		hints.WithNextAction(ActionNone, "action.order_cancelled_timeout", false)

	case entity.StatusPartiallyRefunded:
		badge := "Refund Sebagian"
		variant := "warning"
		hints.WithBadge(badge, variant)
		hints.WithNextAction(ActionNone, "action.partially_refunded", false)

	case entity.StatusRefunded:
		badge := "Refund"
		variant := "error"
		hints.WithBadge(badge, variant)
		hints.WithNextAction(ActionNone, "action.refunded", false)
	}

	return hints
}

// =============================================================================
// DECISION V2 BUILDER - Multi-Action Command Engine
// =============================================================================

// buildDecisionV2ForOrder creates a complete Decision (V2) with primary and secondary actions.
// Frontend will render buttons directly from the action definitions.
//
// hasActiveRefund: true if order has a non-terminal refund request.
// activeRefundStatus: the refund's current status string (nil if no active refund).
// hasActiveRefund / activeRefundStatus are threaded for the one-door rule
// below. The only problem intake emitted is the Resolution Case CTA;
// there is no separate refund/dispute CTA.
//
// paymentStatus is the buyer's currently selected payment row (nil when none
// exists yet) - see selectPayActionLabelKey.
//
// CANONICAL PAY WINDOW: the pay action is exposed only while
// `now < in.PaymentExpiresAt` — the single expiry source and the exact
// predicate CreatePayment enforces (POST /api/v1/payments returns 410 past
// the window). The decision contract must never offer an action the
// enforcement authority will reject.
func buildDecisionV2ForOrder(in DecisionInput) *Decision {
	// Compute decision version from order state and timestamps
	// This version changes whenever order state changes, enabling optimistic concurrency
	decisionVersion := in.UpdatedAt.Unix()

	// Start with base decision
	decision := NewDecisionV3(string(in.Status), decisionVersion)

	// Build display hints for UI
	display := buildDisplayHintsForOrder(in)
	decision.WithDisplayV2(display)

	// CANONICAL ONE-DOOR: an active Resolution Case owns the buyer/seller
	// action surface. No complete/refund/dispute action may be emitted while
	// the case is still open.
	if in.ResolutionCase != nil && in.ResolutionCase.ClosedAt == nil {
		view := NewAction(
			ActionViewResolution,
			"action.view_resolution",
			"/api/v1/orders/"+in.OrderID.String()+"/resolution-case",
			"GET",
		)
		switch in.Role {
		case "seller":
			if in.ResolutionCase.Status == "awaiting_seller" {
				respond := NewAction(
					ActionRespondResolution,
					"action.respond_resolution",
					"/api/v1/resolution-cases/"+in.ResolutionCase.ID.String()+"/seller-response",
					"POST",
				)
				decision.WithPrimaryAction(respond)
			} else {
				decision.WithPrimaryAction(view)
			}
		default:
			decision.WithPrimaryAction(view)
		}
		return decision
	}

	overdueInfo := entity.ComputeOverdueInfo(in.Status, in.ReadyToShipBy)

	// Build primary and secondary actions
	var primaryAction *Action
	var secondaryActions []Action

	switch in.Status {
	case entity.StatusPaid:
		if in.Role == "seller" {
			// Seller: Mark Shipped (primary with input)
			primaryAction = NewAction(
				ActionMarkShipped,
				"action.mark_shipped",
				"/api/v1/orders/"+in.OrderID.String()+"/ship",
				"POST",
			).WithInput("tracking_number", "text")
		} else {
			// Buyer: Check if overdue to provide appropriate actions
			if overdueInfo.IsOverdue {
				// Buyer has cancel action once past the enforcement grace
				// boundary (>48h after ready_to_ship_by) — the same predicate
				// CancelOverdue enforces, so an offered action is never
				// rejected. The 72h display tier stays for presentation only.
				if entity.IsBuyerCancelEligiblePastGrace(in.Status, in.ReadyToShipBy, time.Now()) {
					// Primary action: Cancel Order (SLA enforcement)
					primaryAction = NewAction(
						ActionCancel,
						"action.cancel_order_overdue",
						"/api/v1/orders/"+in.OrderID.String()+"/cancel",
						"POST",
					).WithInput("reason", "textarea")
				} else {
					primaryAction = nil
				}

				// Secondary action: Contact Seller (chat)
				contactSellerAction := NewAction(
					"contact_seller",
					"action.chat_seller",
					"/chat/direct/"+in.SellerID.String(),
					"POST",
				).WithIdempotency(false) // Chat doesn't require idempotency
				secondaryActions = append(secondaryActions, *contactSellerAction)

				// Secondary action: Contact Support (Tier 2+)
				if overdueInfo.Tier == entity.OverdueTier2 || overdueInfo.Tier == entity.OverdueTier3 {
					contactSupportAction := NewAction(
						"contact_support",
						"action.contact_support",
						"/support/tickets",
						"POST",
					).WithInput("message", "textarea").WithIdempotency(false)
					secondaryActions = append(secondaryActions, *contactSupportAction)
				}
			} else {
				// Buyer: Wait for shipping (no action)
				primaryAction = nil
			}
		}

	case entity.StatusShipped:
		if in.Role == "buyer" {
			// B4A: "Terima Barang" = final acceptance (single click).
			// Calls Complete() directly → releases escrow to seller.
			// Marked as financial action — mobile must show confirmation dialog.
			primaryAction = NewAction(
				ActionComplete,
				"action.confirm_receipt",
				"/api/v1/orders/"+in.OrderID.String()+"/complete",
				"POST",
			).WithFinancial()

			// Secondary: Extend Confirmation (on day 5, if eligible)
			// BUSINESS RULE: Only show when within 24 hours of auto_release_at (day 5)
			// and the canonical escrow row is still holding and not yet extended
			if in.EscrowHolding &&
				!in.ConfirmationExtensionUsed &&
				in.AutoReleaseAt != nil {
				// Show extend button within 24 hours of auto_release_at (day 5)
				hoursUntilRelease := time.Until(*in.AutoReleaseAt).Hours()
				if hoursUntilRelease > 0 && hoursUntilRelease <= 24 {
					extendAction := NewAction(
						ActionExtendConfirmation,
						"action.extend_confirmation",
						"/api/v1/orders/"+in.OrderID.String()+"/extend-confirmation",
						"POST",
					)
					secondaryActions = append(secondaryActions, *extendAction)
				}
			}

			// Secondary: ONE problem intake. The old separate refund and
			// dispute CTAs are purged; the backend case router decides whether
			// the case starts with the seller or directly in admin review.
			if in.EscrowHolding {
				resolutionAction := NewAction(
					ActionOpenResolution,
					"action.open_resolution",
					"/api/v1/orders/"+in.OrderID.String()+"/resolution-case",
					"POST",
				).WithInput("reason_code", "textarea")
				secondaryActions = append(secondaryActions, *resolutionAction)
			}
		}

	case entity.StatusPending:
		if in.Role == "buyer" && time.Now().Before(in.PaymentExpiresAt) {
			// Buyer: Pay (primary) — always calls POST /api/v1/payments with
			// order_id; label_key varies by payment state so the CTA reflects
			// whether this is a fresh payment, a continuation of a status
			// check, or a retry after a failed attempt (see
			// selectPayActionLabelKey).
			//
			// CANONICAL PAY WINDOW (owner-locked): past in.PaymentExpiresAt
			// no pay action is exposed — CreatePayment would reject every
			// request with 410. The lifecycle sweep (PaymentExpiryWorker)
			// closes the order; until then the contract promises nothing.
			primaryAction = NewAction(
				ActionPay,
				selectPayActionLabelKey(in.PaymentStatus),
				"/api/v1/payments",
				"POST",
			).WithInputField("order_id", "label.order_id", "hidden", true)
		}
		if in.Role == "buyer" {
			// Secondary: Cancel Order (available for the whole pending
			// lifecycle, independent of the payment window)
			cancelAction := NewAction(
				ActionCancel,
				"action.cancel_order",
				"/api/v1/orders/"+in.OrderID.String()+"/cancel",
				"POST",
			).WithInput("reason", "textarea")
			secondaryActions = append(secondaryActions, *cancelAction)
		}

	case entity.StatusCompleted:
		// Buyer + verified-unrated completed order: the rate action is the
		// only executable CTA (primary). Already-rated / unknown-rating /
		// seller perspective → no actions (one rating per order, immutable).
		if canRateOrder(in) {
			primaryAction = NewAction(
				ActionRate,
				"action.rate_seller",
				"/api/v1/orders/"+in.OrderID.String()+"/ratings",
				"POST",
			).
				// The endpoint takes no Idempotency-Key header; duplicate
				// protection is the natural UNIQUE(order_id) guard, which
				// rejects a second submission with 409 ALREADY_RATED.
				WithIdempotency(false).
				WithInputSchema(rateActionInputSchema())
		}

	case entity.StatusCancelled, entity.StatusExpired, entity.StatusCancelledTimeout:
		// No actions available
		primaryAction = nil
	}

	// TODO: Handle refund review actions when refund service is integrated
	// Special case: Seller refund review actions
	// if hasActiveRefund && role == "seller" {
	// 	// Primary: Accept Refund
	// 	acceptAction := NewAction(...)
	//
	// 	// Secondary: Reject Refund
	// 	rejectAction := NewAction(...)
	//
	// 	primaryAction = acceptAction
	// 	secondaryActions = append([]Action{*rejectAction}, secondaryActions...)
	// }

	// Apply actions to decision
	if primaryAction != nil {
		decision.WithPrimaryAction(primaryAction)
	}
	if len(secondaryActions) > 0 {
		decision.WithSecondaryActions(secondaryActions...)
	}

	return decision
}

// getShippingSetupID safely dereferences a nullable UUID
func getShippingSetupID(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}
