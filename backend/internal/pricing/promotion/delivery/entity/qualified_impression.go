package entity

import (
	"time"

	"github.com/google/uuid"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
)

// QualifiedImpression is the canonical immutable billable financial fact of
// the promotion domain.
//
// A Qualified Impression exists ONLY after server-side validation of a
// Delivery Ticket (issued, unexpired, unconsumed, contract active, target
// canonically eligible, viewer not the seller). One ticket produces at most
// one Qualified Impression — enforced structurally by the UNIQUE(ticket_id)
// database constraint, never merely by application pre-checks.
//
// The ledger charge for a QI equals finance.PromotionCharge(N, contract CPM
// snapshot) where N is the canonical per-contract sequential impression
// index. The row records the exact charge actually used so the finance
// verifier can reconcile QI -> CPM arithmetic -> ledger charge ->
// PROMOTION_ALLOCATION movement.
type QualifiedImpression struct {
	ID         uuid.UUID
	TicketID   uuid.UUID
	ContractID uuid.UUID
	// AllocationAccountID is the PROMOTION_ALLOCATION financial_accounts row
	// debited for this impression (the contract's holder-scoped allocation).
	AllocationAccountID uuid.UUID
	TargetType          promoentity.TargetType
	TargetID            uuid.UUID
	// Surface / Placement are the server-assigned delivery context snapshot.
	Surface   string
	Placement string
	// EvidenceID is the client idempotency identity of this viewability
	// attempt. It is unique across QVIs when non-NULL.
	EvidenceID uuid.UUID
	// MinVisibleFraction is the minimum visible fraction observed across the
	// continuous interval. A non-legacy QVI requires >= 0.5.
	MinVisibleFraction float64
	// ContinuousMS is the claimed continuous visible duration. A non-legacy
	// QVI requires >= 1000 and can never exceed the server-observed ticket age.
	ContinuousMS int64
	// SampleCount is the number of observations in the continuous interval.
	SampleCount int
	// SequenceN is the canonical sequential impression index for the
	// contract (1-based, unique per contract). Computed under the contract
	// row lock so concurrent qualifications cannot produce duplicate N.
	SequenceN int64
	// ChargeRupiah is the exact integer ledger charge S(N)-S(N-1) from the
	// canonical cumulative CPM arithmetic. May be 0 (Phase 1 zero-charge
	// case: a legitimate QI with NO money movement).
	ChargeRupiah int64
	// ServerOccurredAt is the DB-clock time the QI was validated.
	ServerOccurredAt time.Time
	CreatedAt        time.Time
}
