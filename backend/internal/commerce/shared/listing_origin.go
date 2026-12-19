package shared

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	addressRepo "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/pkg/db"
)

// ErrListingOriginNotConfigured is returned when a listing cannot inherit its
// search location because the seller has no valid canonical primary address.
// Callers map it to their own domain sentinel; the wire contract stays
// SELLER_ORIGIN_NOT_CONFIGURED.
var ErrListingOriginNotConfigured = errors.New("seller requires a valid primary address")

// ResolveListingOriginForWrite resolves the seller's canonical primary
// address for create-time geo initialization and returns its province/city.
//
// GEO-1 (owner-approved: listing location mirrors the seller's primary
// address). The listing tables carry a denormalized copy (province_id,
// city_id) that Search filters on. The create path stamps that copy itself;
// subsequent primary-address mutations propagate through the Identity
// identity.address.changed outbox event and the Commerce-local projection
// consumer.
//
// Concurrency: the seller's address book is locked first via
// LockAddressBook — the SAME advisory lock every address-book mutation
// (create / update / delete / set-primary) takes — so the read-then-insert
// cannot race a concurrent primary switch inside the listing transaction.
// If the primary changes immediately after this transaction commits, the
// Commerce projection consumer overwrites the copy from current Identity
// state. No second address authority is introduced.
//
// Error taxonomy (callers branch on this):
//   - Business-invalid origin (no primary, unavailable, blank province/city):
//     the returned error wraps ErrListingOriginNotConfigured. The caller may
//     complete its business path with a degraded outcome (reject create with
//     SELLER_ORIGIN_NOT_CONFIGURED, or defer a reactivation).
//   - Infrastructure failure (nil repository, lock failure, query failure):
//     a plain error that MUST abort the caller's transaction. It never
//     represents a business decision and must never be converted into defer.
func ResolveListingOriginForWrite(
	ctx context.Context,
	tx db.Tx,
	repo addressRepo.AddressRepository,
	sellerID uuid.UUID,
) (provinceID, cityID string, err error) {
	if repo == nil {
		// Infrastructure/programmer error: a missing repository can never
		// satisfy the origin contract. This MUST NOT wrap
		// ErrListingOriginNotConfigured — callers classify wrapped errors as
		// business-invalid origin (proceed + defer), while a nil repository
		// must abort the transaction.
		return "", "", fmt.Errorf("address repository not wired")
	}
	// Serialize against concurrent primary-address changes for this seller.
	if err := repo.LockAddressBook(ctx, tx, sellerID); err != nil {
		return "", "", fmt.Errorf("lock seller address book failed: %w", err)
	}
	primary, err := repo.GetPrimaryByUserID(ctx, tx, sellerID)
	if err != nil {
		// Infrastructure failure (query error): MUST NOT wrap
		// ErrListingOriginNotConfigured — callers classify wrapped errors as
		// business-invalid origin (proceed + defer), while a failed lookup
		// must abort the transaction.
		return "", "", fmt.Errorf("resolve seller primary address failed: %w", err)
	}
	if primary == nil {
		return "", "", fmt.Errorf("seller has no primary address: %w", ErrListingOriginNotConfigured)
	}
	if primary.ProvinceID == "" || primary.CityID == "" {
		return "", "", fmt.Errorf("seller primary address has no valid province/city: %w", ErrListingOriginNotConfigured)
	}
	return primary.ProvinceID, primary.CityID, nil
}
