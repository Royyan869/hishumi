package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/address/entity"
	"github.com/hishumi/backend/pkg/db"
)

// AddressCount holds the address count for an account.
type AddressCount struct {
	Total int64
}

// AddressRepository defines the interface for address persistence.
type AddressRepository interface {
	// Create persists a new address within a transaction.
	Create(ctx context.Context, tx db.Tx, address *entity.Address) error

	// GetByID retrieves an address without locking (for read-only operations).
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Address, error)

	// GetForUpdate retrieves an address with FOR UPDATE lock.
	// This prevents concurrent modifications and must be used within a transaction.
	GetForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Address, error)

	// Update persists changes to an address within a transaction.
	Update(ctx context.Context, tx db.Tx, address *entity.Address) error

	// Delete soft-deletes an address within a transaction.
	// Sets is_available_for_checkout to false and clears is_primary, so a
	// removed address can never remain the active primary.
	Delete(ctx context.Context, tx db.Tx, id uuid.UUID) error

	// GetByUserID retrieves all addresses for a user (read-only).
	GetByUserID(ctx context.Context, tx db.Tx, userID uuid.UUID) ([]*entity.Address, error)

	// GetByUserIDForDisplay retrieves a user's USABLE addresses for PUBLIC
	// display surfaces (profile origin line, seller card origin).
	//
	// Only active rows participate: a soft-deleted address is not a valid
	// origin and must never be shown as the current location. This is the same
	// availability rule the checkout read uses.
	GetByUserIDForDisplay(ctx context.Context, tx db.Tx, userID uuid.UUID) ([]*entity.Address, error)

	// LockAddressBook serializes every address-book mutation for one account
	// inside the current transaction. Concurrent create / set-primary / update
	// / delete requests for the same user therefore cannot interleave their
	// primary invariant checks.
	LockAddressBook(ctx context.Context, tx db.Tx, userID uuid.UUID) error

	// GetPrimaryByUserID retrieves the primary address for a user (read-only).
	// Returns nil if no primary address is set.
	GetPrimaryByUserID(ctx context.Context, tx db.Tx, userID uuid.UUID) (*entity.Address, error)

	// SetPrimary sets an address as primary and unsets all other primary addresses for the user.
	// This must be executed within a transaction to ensure consistency.
	SetPrimary(ctx context.Context, tx db.Tx, addressID uuid.UUID) error

	// UnsetAllPrimary removes the primary flag from all addresses for a user.
	// Used internally when setting a new primary address.
	UnsetAllPrimary(ctx context.Context, tx db.Tx, userID uuid.UUID) error

	// CountByUserID returns the account's active address count.
	CountByUserID(ctx context.Context, tx db.Tx, userID uuid.UUID) (*AddressCount, error)
}
