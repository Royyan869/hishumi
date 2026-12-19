// Package repository defines the persistence surface for the canonical
// Promotion Contract aggregate.
package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/pkg/db"
)

// ErrContractNotFound is returned when no contract row matches the requested id.
var ErrContractNotFound = errors.New("promotion contract not found")

// Repository persists promotion contracts. All methods run inside the
// caller-provided transaction so lifecycle changes stay atomic with their
// ledger movements.
type Repository interface {
	// Create inserts a contract row.
	Create(ctx context.Context, tx db.Tx, contract *entity.Contract) error

	// GetByID reads a contract without locking (read-only operations).
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Contract, error)

	// GetForUpdate reads a contract with FOR UPDATE so concurrent lifecycle
	// transitions serialize on the row.
	GetForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Contract, error)

	// ListBySeller returns every contract owned by the seller, newest first.
	// Read-only (no row locks): seller-scoped reads are safe without locks
	// because lifecycle correctness is protected by the FOR UPDATE paths.
	ListBySeller(ctx context.Context, tx db.Tx, sellerID uuid.UUID) ([]*entity.Contract, error)

	// Update persists the mutable lifecycle fields (status, planned window,
	// finalized_at, planned_finish shift, pause state/reason, terminal reason).
	// Immutable fields are never written.
	Update(ctx context.Context, tx db.Tx, contract *entity.Contract) error

	// Approve persists the single Admin approval decision and funding snapshot.
	// It only succeeds from pending_review.
	Approve(ctx context.Context, tx db.Tx, contract *entity.Contract) error

	// SetAllocationAccountID binds the Finance-owned allocation account id
	// after the Finance local command creates it. Idempotent while unset.
	SetAllocationAccountID(ctx context.Context, tx db.Tx, id, allocationAccountID uuid.UUID) error

	// Reject persists the terminal Admin rejection. It only succeeds from
	// pending_review.
	Reject(ctx context.Context, tx db.Tx, contract *entity.Contract) error

	// ListByStatus returns contracts in one lifecycle status (read-only).
	ListByStatus(ctx context.Context, tx db.Tx, status entity.Status, limit, offset int) ([]*entity.Contract, error)

	// GetDBTime returns the database clock. All lifecycle-sensitive time
	// (planned_start, planned_finish shifts) MUST use the DB clock, never the
	// application clock.
	GetDBTime(ctx context.Context, tx db.Tx) (time.Time, error)

	// ListDueForFinalization returns the ids of delivery-exhausted contracts
	// whose planned delivery window has reached planned_finish and whose
	// lifecycle is still finalizable (prepared / active). Finalization itself
	// stays in the canonical PromotionContractService boundary — this query is
	// read-only observation.
	ListDueForFinalization(ctx context.Context, tx db.Tx, now time.Time, limit int) ([]uuid.UUID, error)

	// ListActiveContractIDsAfter returns active contract ids greater than
	// after, ordered by id. It feeds the no-operable-target safety sweep, which
	// must eventually observe every active contract without a mutable offset.
	// Pass uuid.Nil for the first page and advance with the last returned id.
	ListActiveContractIDsAfter(ctx context.Context, tx db.Tx, after uuid.UUID, limit int) ([]uuid.UUID, error)
}
