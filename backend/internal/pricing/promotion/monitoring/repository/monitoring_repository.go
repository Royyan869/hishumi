// Package repository defines the READ-ONLY persistence surface for Admin
// Promotion monitoring.
//
// This repository carries no lifecycle or financial authority. It only projects
// canonical rows that already exist:
//   - promotion_contracts        (contract identity, status, immutable funding snapshot)
//   - financial_accounts.balance (allocation truth)
//   - ledger_transactions/entries (funding, charge, release movements)
//   - promotion_qualified_impressions (QVI billing facts)
//   - canonical_promotion_delivery_events (included/impression/click, NOT QVI)
//   - promotion_delivery_tickets (authorization state)
//   - promotion_contract_targets / promotion_contract_geographies
package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrContractNotFound is returned when no promotion contract row matches the id.
var ErrContractNotFound = errors.New("promotion contract not found")

// ListFilter is the canonical read filter for the Admin contract list.
//
// CreatedTo is inclusive. The HTTP layer normalizes a date-only `created_to`
// to the end of that UTC day before constructing this filter.
type ListFilter struct {
	Page        int
	PageSize    int
	Status      string
	Kind        string
	SellerID    *uuid.UUID
	CreatedFrom *time.Time
	CreatedTo   *time.Time
}

// StatusCount is the contract count for one canonical status.
type StatusCount struct {
	Status string
	Count  int64
}

// ContractListItem is one contract row with pre-aggregated monitoring facts.
type ContractListItem struct {
	ContractID  uuid.UUID
	SellerID    uuid.UUID
	SellerEmail string
	// SellerUsername is the user_profiles.username value (nullable).
	SellerUsername *string

	Kind   string
	Status string

	CreatedAt     time.Time
	PlannedStart  *time.Time
	PlannedFinish *time.Time
	FinalizedAt   *time.Time

	// PausedAt is the start of the CURRENT pause (NULL unless paused).
	PausedAt *time.Time
	// TotalPausedSeconds is the accumulated paused duration. Resume shifts
	// planned_finish by the same amount, so purchased duration is preserved.
	TotalPausedSeconds int64
	// PauseReason is why the contract most recently entered paused (NULL when
	// never paused with a recorded cause, including historical paused rows).
	// It is distinct from TerminalReason and is retained on finalized rows.
	PauseReason *string
	// TerminalReason is why a finalized contract ended (NULL for non-terminal
	// rows and for historical rows finalized before the feature existed).
	TerminalReason *string

	BudgetRupiah        int64
	CPMRupiah           int64
	DurationDays        int64
	CreditAppliedRupiah int64
	AmountDueRupiah     int64

	// FundingStatus is billing_transactions.status for the single
	// promotion_contract_funding obligation. nil when no obligation exists.
	FundingStatus *string

	// DirectFundedRupiah / CreditFundedRupiah are ledger movements into the
	// contract's PROMOTION_ALLOCATION account, split by funding reference type.
	DirectFundedRupiah int64
	CreditFundedRupiah int64

	// AllocationBalanceRupiah is financial_accounts.balance for the holder-
	// scoped PROMOTION_ALLOCATION account. It is the remaining allocation; it
	// is NOT derived from budget minus charges.
	AllocationBalanceRupiah int64
	// AllocationAccountID is the holder-scoped account identity (used by the
	// detail read to reconcile promotion_qi ledger movement). It is not part
	// of the Admin list wire shape.
	AllocationAccountID uuid.UUID

	QVICount        int64
	QVIChargeRupiah int64

	// Release split from the single promotion_allocation_release transaction.
	ReleasedToCreditRupiah        int64
	ReleasedToRefundPendingRupiah int64

	// PastPlannedFinishAwaitingFinalization is a DERIVED operational indicator
	// only. The contract status itself is never changed.
	PastPlannedFinishAwaitingFinalization bool
}

// ListResult is the list page plus summary metadata.
//
// StatusCounts is computed with the same kind/seller/created filters but
// WITHOUT the status filter, so the Admin can see the distribution while a
// status filter is applied.
type ListResult struct {
	Contracts    []ContractListItem
	TotalCount   int64
	StatusCounts []StatusCount
}

// QVIPeriodPoint is QVI count/charge for one UTC day.
type QVIPeriodPoint struct {
	Date         string
	Count        int64
	ChargeRupiah int64
}

// QVISurfaceBreakdown is QVI count/charge for one surface/placement snapshot.
type QVISurfaceBreakdown struct {
	Surface      string
	Placement    string
	Count        int64
	ChargeRupiah int64
}

// DeliveryEventCounts are canonical delivery measurement observations. They
// are NOT Qualified Impressions.
type DeliveryEventCounts struct {
	Included   int64
	Impression int64
	Click      int64
}

// TicketStatusCount is one delivery ticket status count.
type TicketStatusCount struct {
	Status string
	Count  int64
}

// ContractTarget is one queue entry.
type ContractTarget struct {
	TargetType string
	TargetID   uuid.UUID
	Position   int
	AddedAt    time.Time
}

// ContractGeography is one city/regency targeting row.
type ContractGeography struct {
	CityID     string
	CityName   string
	ProvinceID string
}

// BillingInfo is the promotion_contract_funding obligation projection.
type BillingInfo struct {
	ID          uuid.UUID
	Status      string
	GrossAmount int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ContractDetail is the full read-only monitoring projection for one contract.
//
// Contract is the same shape as a list row (including pre-aggregated QVI,
// allocation, funding, and release split). The remaining fields are the
// 1:N projections, each read with its own aggregation query so they can never
// multiply the contract row.
type ContractDetail struct {
	Contract ContractListItem

	QVIPeriod      []QVIPeriodPoint
	QVISurfaces    []QVISurfaceBreakdown
	DeliveryEvents DeliveryEventCounts
	Tickets        []TicketStatusCount
	Targets        []ContractTarget
	Geographies    []ContractGeography

	Billing *BillingInfo

	// LateCaptureRefundRupiah is REFUND_PENDING from a gateway capture that
	// arrived after the contract/payment became terminal. It is separate from
	// the finalization release split.
	LateCaptureRefundRupiah int64

	// QVIChargeLedgerRupiah is the PROMOTION_ALLOCATION debit movement for
	// promotion_qi transactions on this contract's holder account. It must
	// reconcile with QVIChargeRupiah (zero-charge QVIs have no ledger row).
	QVIChargeLedgerRupiah int64
}

// AdminMonitoringRepository is the READ-ONLY Admin monitoring surface.
// Implementations MUST issue SELECT statements only.
type AdminMonitoringRepository interface {
	ListContracts(ctx context.Context, filter ListFilter) (*ListResult, error)
	GetContract(ctx context.Context, contractID uuid.UUID) (*ContractDetail, error)
}
