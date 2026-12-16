// Package entity owns the canonical Resolution Case lifecycle.
//
// A Resolution Case is the ONLY authority for an order problem. Refund is an
// outcome of a final case decision, never a separate buyer intake.
package entity

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Status is the business lifecycle of a Resolution Case.
type Status string

const (
	StatusAwaitingSeller        Status = "awaiting_seller"
	StatusAdminReview           Status = "admin_review"
	StatusResolvedRefund        Status = "resolved_refund"
	StatusResolvedProductRefund Status = "resolved_product_refund"
	StatusResolvedRelease       Status = "resolved_release"
)

// IsActive reports whether the case still blocks order auto-completion and
// release. A final refund decision remains active until settlement succeeds.
// A release decision closes immediately after escrow release.
func (s Status) IsActive() bool {
	return s == StatusAwaitingSeller || s == StatusAdminReview ||
		s == StatusResolvedRefund || s == StatusResolvedProductRefund
}

// IsDecisionFinal reports whether the business decision is already final.
func (s Status) IsDecisionFinal() bool {
	return s == StatusResolvedRefund || s == StatusResolvedProductRefund || s == StatusResolvedRelease
}

// SettlementStatus is the financial-execution axis. It is deliberately
// separate from Status so a gateway failure never erases the business decision.
type SettlementStatus string

const (
	SettlementNone      SettlementStatus = "none"
	SettlementPending   SettlementStatus = "pending"
	SettlementSucceeded SettlementStatus = "succeeded"
	SettlementFailed    SettlementStatus = "failed"
)

// SellerDecision is the seller's response to a case that is awaiting seller.
type SellerDecision string

const (
	SellerAccepted SellerDecision = "accepted"
	SellerRejected SellerDecision = "rejected"
)

// RefundType is the canonical refund outcome. There are exactly two refund
// types; free-form partial amounts are forbidden. The seller acceptance path
// is always a full refund; the product-price outcome exists only on the
// admin decision path.
type RefundType string

const (
	RefundTypeFull         RefundType = "full_refund"
	RefundTypeProductPrice RefundType = "product_price_refund"
)

// IsValid reports whether the value is a canonical refund type.
func (r RefundType) IsValid() bool {
	return r == RefundTypeFull || r == RefundTypeProductPrice
}

// AdminDecision is the final admin decision.
type AdminDecision string

const (
	AdminFullRefund         AdminDecision = "full_refund"
	AdminProductPriceRefund AdminDecision = "product_price_refund"
	AdminRelease            AdminDecision = "release"
)

// ReasonCode is the single canonical problem taxonomy used by buyer, seller,
// admin, and the router.
type ReasonCode string

const (
	ReasonItemNotReceived    ReasonCode = "item_not_received"
	ReasonItemNotAsDescribed ReasonCode = "item_not_as_described"
	ReasonItemDamaged        ReasonCode = "item_damaged"
	ReasonDefectiveItem      ReasonCode = "defective_item"
	ReasonWrongItem          ReasonCode = "wrong_item"
	ReasonIncompleteItem     ReasonCode = "incomplete_item"
	ReasonDeliveryDelay      ReasonCode = "delivery_delay"
	ReasonOther              ReasonCode = "other"
)

var validReasons = map[ReasonCode]bool{
	ReasonItemNotReceived:    true,
	ReasonItemNotAsDescribed: true,
	ReasonItemDamaged:        true,
	ReasonDefectiveItem:      true,
	ReasonWrongItem:          true,
	ReasonIncompleteItem:     true,
	ReasonDeliveryDelay:      true,
	ReasonOther:              true,
}

// IsValid reports whether the reason is in the canonical taxonomy.
func (r ReasonCode) IsValid() bool { return validReasons[r] }

// Case is the canonical order-resolution aggregate.
type Case struct {
	ID       uuid.UUID
	OrderID  uuid.UUID
	BuyerID  uuid.UUID
	SellerID uuid.UUID

	Status           Status
	SettlementStatus SettlementStatus

	ReasonCode   ReasonCode
	Description  *string
	EvidenceURLs []string

	RequestedAmount int64
	ApprovedAmount  *int64

	SellerResponseDeadline *time.Time
	SellerRespondedAt      *time.Time
	SellerDecision         *SellerDecision
	SellerNotes            *string
	SellerEvidenceURLs     []string

	AdminDecision       *AdminDecision
	AdminDecisionAmount *int64
	AdminNotes          *string
	DecidedBy           *uuid.UUID
	DecidedAt           *time.Time

	RefundID *uuid.UUID

	OpenedAt  time.Time
	UpdatedAt time.Time
	ClosedAt  *time.Time
}

// New creates a case in the correct initial state.
//
// EVERY buyer reason goes through the seller's 24-hour response window first.
// Reason taxonomy never bypasses seller review.
func New(
	orderID, buyerID, sellerID uuid.UUID,
	reason ReasonCode,
	description *string,
	evidenceURLs []string,
	requestedAmount int64,
	now time.Time,
) (*Case, error) {
	if orderID == uuid.Nil || buyerID == uuid.Nil || sellerID == uuid.Nil {
		return nil, errors.New("resolution case: order/buyer/seller required")
	}
	if !reason.IsValid() {
		return nil, fmt.Errorf("resolution case: invalid reason %q", reason)
	}
	if requestedAmount <= 0 {
		return nil, errors.New("resolution case: requested amount must be positive")
	}
	deadline := now.Add(24 * time.Hour)
	return &Case{
		ID:                     uuid.New(),
		OrderID:                orderID,
		BuyerID:                buyerID,
		SellerID:               sellerID,
		Status:                 StatusAwaitingSeller,
		SettlementStatus:       SettlementNone,
		ReasonCode:             reason,
		Description:            description,
		EvidenceURLs:           nonNilStrings(evidenceURLs),
		RequestedAmount:        requestedAmount,
		SellerResponseDeadline: &deadline,
		OpenedAt:               now,
		UpdatedAt:              now,
	}, nil
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return append([]string{}, values...)
}

// ErrAlreadyDecided is returned when a final decision already exists.
type ErrAlreadyDecided struct{ Status Status }

func (e *ErrAlreadyDecided) Error() string {
	return fmt.Sprintf("resolution case already decided: %s", e.Status)
}

// ErrSellerWindowExpired is returned when the 24h seller window has closed.
type ErrSellerWindowExpired struct{}

func (e *ErrSellerWindowExpired) Error() string {
	return "resolution case: seller response window expired"
}

// SellerRespond records the seller's decision on an awaiting-seller case.
//
// Canonical business rule: acceptance ALWAYS means a Full Refund. The seller
// cannot select a Product-Only outcome; any non-full refund type on an
// acceptance is rejected. Rejection requires a reason; supporting evidence
// is optional. The system-calculated amount for a Full Refund is the only
// accepted amount; a free-form amount is never accepted.
func (c *Case) SellerRespond(
	decision SellerDecision,
	refundType RefundType,
	amount int64,
	notes *string,
	evidence []string,
	now time.Time,
) error {
	if c.Status != StatusAwaitingSeller {
		return &ErrAlreadyDecided{Status: c.Status}
	}
	if c.SellerResponseDeadline != nil && now.After(*c.SellerResponseDeadline) {
		return &ErrSellerWindowExpired{}
	}
	if decision != SellerAccepted && decision != SellerRejected {
		return fmt.Errorf("resolution case: invalid seller decision %q", decision)
	}
	if decision == SellerAccepted {
		if refundType != RefundTypeFull {
			return fmt.Errorf("resolution case: seller acceptance is always a full refund, got %q", refundType)
		}
		if amount <= 0 {
			return errors.New("resolution case: seller refund amount must be positive")
		}
	}
	if decision == SellerRejected {
		if notes == nil || strings.TrimSpace(*notes) == "" {
			return errors.New("resolution case: seller rejection requires a reason")
		}
	}
	c.SellerDecision = &decision
	c.SellerNotes = notes
	c.SellerEvidenceURLs = nonNilStrings(evidence)
	c.SellerRespondedAt = &now
	c.UpdatedAt = now
	if decision == SellerRejected {
		c.Status = StatusAdminReview
		return nil
	}
	// Acceptance is always a Full Refund (enforced above); the product-price
	// outcome exists only on the admin decision path.
	c.Status = StatusResolvedRefund
	c.ApprovedAmount = int64Ptr(amount)
	return nil
}

// EscalateToAdmin moves an awaiting-seller case to admin review because the
// seller did not respond inside the 24h window.
func (c *Case) EscalateToAdmin(now time.Time) error {
	if c.Status != StatusAwaitingSeller {
		return &ErrAlreadyDecided{Status: c.Status}
	}
	c.Status = StatusAdminReview
	c.UpdatedAt = now
	return nil
}

// Decide records the admin's final decision.
//
// The admin chooses a canonical outcome, never an arbitrary amount. The
// service supplies the two system-calculated amounts derived from the
// immutable order pricing snapshot; the entity selects the matching one.
func (c *Case) Decide(
	decision AdminDecision,
	adminID uuid.UUID,
	notes *string,
	fullAmount int64,
	productAmount int64,
	now time.Time,
) error {
	if c.Status != StatusAdminReview {
		return &ErrAlreadyDecided{Status: c.Status}
	}
	var amount int64
	switch decision {
	case AdminFullRefund:
		amount = fullAmount
		if amount <= 0 {
			return errors.New("resolution case: full refund amount must be positive")
		}
		c.Status = StatusResolvedRefund
	case AdminProductPriceRefund:
		amount = productAmount
		if amount <= 0 {
			return errors.New("resolution case: product-price refund amount must be positive")
		}
		c.Status = StatusResolvedProductRefund
	case AdminRelease:
		amount = 0
		c.Status = StatusResolvedRelease
	default:
		return fmt.Errorf("resolution case: invalid admin decision %q", decision)
	}
	c.AdminDecision = &decision
	c.AdminDecisionAmount = &amount
	c.AdminNotes = notes
	c.DecidedBy = &adminID
	c.DecidedAt = &now
	c.UpdatedAt = now
	return nil
}

// MarkSettlementPending records that execution was dispatched.
//
// MONOTONIC: a late/racing write must never downgrade a verified success or
// reopen a closed case. Pending is a forward-only transition from none/failed.
func (c *Case) MarkSettlementPending(refundID *uuid.UUID, now time.Time) {
	if c.SettlementStatus == SettlementSucceeded || c.ClosedAt != nil {
		return
	}
	c.SettlementStatus = SettlementPending
	if refundID != nil && *refundID != uuid.Nil {
		c.RefundID = refundID
	}
	c.UpdatedAt = now
}

// MarkSettlementSucceeded closes the case. Idempotent: success never regresses.
func (c *Case) MarkSettlementSucceeded(now time.Time) {
	if c.SettlementStatus == SettlementSucceeded && c.ClosedAt != nil {
		return
	}
	c.SettlementStatus = SettlementSucceeded
	c.UpdatedAt = now
	c.ClosedAt = &now
}

// MarkSettlementFailed preserves the decision and leaves the case open so the
// admin can retry execution. A verified success is immutable.
func (c *Case) MarkSettlementFailed(now time.Time) {
	if c.SettlementStatus == SettlementSucceeded {
		return
	}
	c.SettlementStatus = SettlementFailed
	c.UpdatedAt = now
	c.ClosedAt = nil
}

func int64Ptr(v int64) *int64 { return &v }
