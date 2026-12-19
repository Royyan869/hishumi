// Package entity holds the canonical Promotion Contract aggregate types.
//
// The Promotion Contract is the lifecycle authority for one Promotion. It is
// NOT a financial authority: money authority stays in the immutable finance
// ledger (FinanceService). The contract carries the immutable pricing
// snapshot and the pacing boundary (planned_start / planned_finish).
package entity

import (
	"time"

	"github.com/google/uuid"
)

// Kind identifies the promotion subject domain.
type Kind string

const (
	// KindInternal promotes For Sale / Auction targets.
	KindInternal Kind = "internal"
	// KindExternal promotes external subjects (Event / Business).
	KindExternal Kind = "external"
)

// IsValid reports whether k is a canonical contract kind.
func (k Kind) IsValid() bool {
	switch k {
	case KindInternal, KindExternal:
		return true
	default:
		return false
	}
}

// Status is the canonical contract lifecycle state.
type Status string

const (
	// StatusPendingReview means the campaign has been submitted and is
	// waiting for an Admin decision. No funding snapshot, no billing, no
	// credit movement, and no delivery exist in this state. It occupies the
	// seller slot and never expires automatically.
	StatusPendingReview Status = "pending_review"
	// StatusRejected is terminal: Admin rejected the submitted campaign.
	// No money moved and the seller slot is freed. Resubmission is a NEW
	// campaign (there is no in-place resubmit).
	StatusRejected Status = "rejected"
	// StatusPrepared means the campaign is approved and awaiting its direct
	// payment. Reachable ONLY through approval. V1 has no future-start
	// feature; 'prepared' still occupies the seller slot.
	StatusPrepared Status = "prepared"
	// StatusActive means the contract is delivering (or ready to deliver).
	StatusActive Status = "active"
	// StatusPaused means the seller or the platform suspended delivery.
	// A paused contract delivers nothing and bills nothing, but it still
	// occupies the seller slot, keeps its allocation, and keeps its
	// PURCHASED delivery window intact: resume shifts planned_finish forward
	// by the total paused duration, so paused time never consumes the
	// duration the seller paid for.
	StatusPaused Status = "paused"
	// StatusFinalizing means canonical financial finalization is in flight
	// (outstanding delivery settlement). In the current phase — before the
	// Delivery Ticket domain exists — finalizing is transient within the
	// finalization transaction.
	StatusFinalizing Status = "finalizing"
	// StatusFinalized is the terminal state. The seller slot is freed and
	// remaining allocation has been released exactly once.
	StatusFinalized Status = "finalized"
)

// IsReviewPending reports whether the campaign is waiting for Admin review.
func (s Status) IsReviewPending() bool { return s == StatusPendingReview }

// IsRejected reports whether the campaign was terminally rejected.
func (s Status) IsRejected() bool { return s == StatusRejected }

// IsApproved reports whether the campaign has passed the Admin review gate.
// Only approval makes funding/payment/activation legal.
func (s Status) IsApproved() bool {
	switch s {
	case StatusPrepared, StatusActive, StatusPaused, StatusFinalizing, StatusFinalized:
		return true
	default:
		return false
	}
}

// IsNonFinalized reports whether the status still occupies the seller slot.
// pending_review occupies the slot; rejected/released states do not.
func (s Status) IsNonFinalized() bool {
	switch s {
	case StatusPendingReview, StatusPrepared, StatusActive, StatusPaused, StatusFinalizing:
		return true
	default:
		return false
	}
}

// IsTerminal reports whether no further lifecycle transition is legal.
// rejected and finalized are terminal (rejected is a terminal review decision
// even though it never had money).
func (s Status) IsTerminal() bool {
	return s == StatusFinalized || s == StatusRejected
}

// IsDelivering reports whether the status permits delivery/ticket issuance.
// Paused deliberately returns false: a paused contract must never issue a
// Delivery Ticket or produce a billable impression.
func (s Status) IsDelivering() bool {
	return s == StatusActive
}

// CanPause reports whether a pause transition is legal from this status.
// Only an actively delivering contract can be paused; a prepared contract has
// not started (its funding window governs it) and terminal states are final.
func (s Status) CanPause() bool {
	return s == StatusActive
}

// CanResume reports whether a resume transition is legal from this status.
func (s Status) CanResume() bool {
	return s == StatusPaused
}

// IsFinalized reports whether the status is terminal.
func (s Status) IsFinalized() bool {
	return s == StatusFinalized
}

// ApprovalSource identifies who approved the campaign configuration.
// New approvals are always 'admin'. 'legacy_implicit' exists only for rows
// created before review-before-payment V1; it is never produced by new code.
type ApprovalSource string

const (
	// ApprovalSourceAdmin: an explicit Admin review decision.
	ApprovalSourceAdmin ApprovalSource = "admin"
	// ApprovalSourceLegacyImplicit: historical pre-review campaign.
	ApprovalSourceLegacyImplicit ApprovalSource = "legacy_implicit"
)

// IsValid reports whether the source is canonical.
func (a ApprovalSource) IsValid() bool {
	return a == ApprovalSourceAdmin || a == ApprovalSourceLegacyImplicit
}

// Contract is the canonical promotion contract aggregate.
//
// Field immutability: budget_rupiah, cpm_rupiah (pricing snapshot),
// duration_days, credit_applied_rupiah, amount_due_rupiah, funding_expires_at,
// kind and the holder scope of allocation_account_id are immutable after
// creation — no update path rewrites them.
//
// PlannedStart / PlannedFinish use the zero time.Time while the contract is
// prepared. The database stores NULL for that state; the zero value is the
// single in-process representation of "delivery window not started".
type Contract struct {
	ID                  uuid.UUID
	SellerID            uuid.UUID
	Kind                Kind
	Status              Status
	BudgetRupiah        int64
	CPMRupiah           int64 // immutable pricing snapshot at creation
	DurationDays        int64
	CreditAppliedRupiah int64
	AmountDueRupiah     int64
	FundingExpiresAt    time.Time
	PlannedStart        time.Time
	PlannedFinish       time.Time
	AllocationAccountID uuid.UUID // financial_accounts PROMOTION_ALLOCATION row
	FinalizedAt         *time.Time
	// SubmittedAt is when the campaign entered pending_review. It is the
	// immutable submission timestamp (not created_at for legacy rows that
	// were backfilled from created_at).
	SubmittedAt time.Time
	// ApprovedAt is the Admin approval instant read from the DB clock after
	// the contract lock. Nil until approval; the 24-hour funding window is
	// derived from this value, never from created_at.
	ApprovedAt *time.Time
	// ApprovedBy is the Admin user for an explicit approval. Nil for
	// legacy_implicit rows.
	ApprovedBy *uuid.UUID
	// RejectedAt/RejectedBy/ReviewReason are populated only for rejected rows.
	RejectedAt   *time.Time
	RejectedBy   *uuid.UUID
	ReviewReason *string
	// ReviewedAt is the approval or rejection decision instant.
	ReviewedAt *time.Time
	// ApprovalSource is 'admin' or 'legacy_implicit'. Empty while pending.
	ApprovalSource ApprovalSource
	// Placement optionally binds the campaign to one closed V1 placement.
	// Empty means any compatible placement (revalidated at ticket issuance).
	Placement string
	// PausedAt is the DB-clock instant the current pause began. Non-nil only
	// while Status is paused (enforced by a DB CHECK).
	PausedAt *time.Time
	// TotalPausedSeconds is the accumulated paused duration across every
	// completed pause of this contract. Pacing subtracts it from elapsed time
	// so a pause never looks like "time already spent".
	TotalPausedSeconds int64
	// PauseReason is why the contract most recently entered paused. Empty on
	// active/prepared rows, and on historical paused rows created before the
	// reason existed. It is retained after finalization as audit history.
	PauseReason PauseReason
	// TerminalReason is why the contract reached finalized. Nil for
	// historical rows finalized before this feature existed and while the
	// contract is not terminal.
	TerminalReason TerminalReason
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// PauseReason is the truthful cause of entering the paused state.
//
// Only causes with a real transition path exist here:
//   - SELLER_REQUESTED  the seller explicitly paused the campaign;
//   - TARGET_INELIGIBLE the promoted External Advertisement object is no longer
//     eligible (automatic pause).
//
// It is deliberately distinct from TerminalReason. Admin Stop is terminal, so
// there is no ADMIN_PAUSED reason.
type PauseReason string

const (
	// PauseSellerRequested: the seller explicitly called Pause.
	PauseSellerRequested PauseReason = "SELLER_REQUESTED"
	// PauseTargetIneligible: automatic pause because the External Advertisement
	// object became ineligible (rejected/hidden/invalid).
	PauseTargetIneligible PauseReason = "TARGET_INELIGIBLE"
)

// IsValid reports whether r is a canonical pause reason.
func (r PauseReason) IsValid() bool {
	switch r {
	case PauseSellerRequested, PauseTargetIneligible:
		return true
	default:
		return false
	}
}

// String returns the string representation.
func (r PauseReason) String() string { return string(r) }

// TerminalReason is the truthful, user-reportable cause of finalization.
//
// Only reasons with a REAL lifecycle path exist here. Creative rejection and
// object ineligibility are deliberately absent: campaign review now happens on
// the contract BEFORE funding can begin, and every object ineligibility
// condition PAUSES the campaign instead of terminating it.
type TerminalReason string

const (
	// TerminalPaymentExpired: a prepared contract whose funding window elapsed.
	TerminalPaymentExpired TerminalReason = "PAYMENT_EXPIRED"
	// TerminalFundingFailed: payment settled but the campaign could not start
	// (seller or target no longer eligible at activation time).
	TerminalFundingFailed TerminalReason = "FUNDING_FAILED"
	// TerminalScheduleCompleted: an active contract reached planned_finish.
	TerminalScheduleCompleted TerminalReason = "SCHEDULE_COMPLETED"
	// TerminalSellerStopped: the seller finalized the campaign.
	TerminalSellerStopped TerminalReason = "SELLER_STOPPED"
	// TerminalAdminStopped: an admin stopped the campaign.
	TerminalAdminStopped TerminalReason = "ADMIN_STOPPED"
	// TerminalTargetIneligible: internal only — every target became
	// permanently inoperable (sold/ended/cancelled/deleted).
	TerminalTargetIneligible TerminalReason = "TARGET_INELIGIBLE"
)

// IsValid reports whether r is a canonical terminal reason.
func (r TerminalReason) IsValid() bool {
	switch r {
	case TerminalPaymentExpired, TerminalFundingFailed, TerminalScheduleCompleted,
		TerminalSellerStopped, TerminalAdminStopped, TerminalTargetIneligible:
		return true
	default:
		return false
	}
}

// String returns the string representation.
func (r TerminalReason) String() string { return string(r) }

// IsValidForStatus reports whether `reason` is a truthful cause of finalizing a
// contract that is currently in `status`.
//
// This is the single status↔reason coherence authority. It exists so a
// finalization can never record a reason that contradicts the state it came
// from (for example: PAYMENT_EXPIRED on a contract that was already
// delivering, or TARGET_INELIGIBLE on an external campaign whose object
// ineligibility is a PAUSE, not a termination).
//
// Rules:
//   - prepared  → PAYMENT_EXPIRED (window elapsed), FUNDING_FAILED (payment
//     settled but the campaign could not start), or SELLER_STOPPED (the seller
//     abandons the unpaid campaign). Admin stop is also legal: the platform may
//     terminate an unpaid obligation.
//   - pending_review → SELLER_STOPPED (seller withdraws before approval) or
//     ADMIN_STOPPED. No money exists, so no funding reason is truthful.
//   - active    → SCHEDULE_COMPLETED, SELLER_STOPPED, ADMIN_STOPPED,
//     or TARGET_INELIGIBLE (internal sweep)
//   - paused    → SELLER_STOPPED or ADMIN_STOPPED only. A paused campaign is
//     never terminated by the clock or by object state.
//   - rejected  → terminal; not a legal source state for a new transition.
//   - finalizing/finalized → not a legal source state for a new transition.
func (r TerminalReason) IsValidForStatus(s Status) bool {
	switch s {
	case StatusPendingReview:
		return r == TerminalSellerStopped || r == TerminalAdminStopped
	case StatusPrepared:
		return r == TerminalPaymentExpired || r == TerminalFundingFailed ||
			r == TerminalSellerStopped || r == TerminalAdminStopped
	case StatusActive:
		return r == TerminalScheduleCompleted || r == TerminalSellerStopped ||
			r == TerminalAdminStopped || r == TerminalTargetIneligible
	case StatusPaused:
		return r == TerminalSellerStopped || r == TerminalAdminStopped
	default:
		return false
	}
}
