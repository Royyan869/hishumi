package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	forSaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forSaleRepoInterface "github.com/hishumi/backend/internal/commerce/forsale/repository"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepo "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	addressRepoInterface "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/internal/platform/geography"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// MaxAddressesPerAccount is the server-side address-book limit. It is an
// invariant, not a UI hint: concurrent requests are serialized by the
// per-account address-book lock before the count is checked.
const MaxAddressesPerAccount = 10

// AddressService handles address business logic.
//
// IMPORTANT DESIGN NOTES:
// - Order must store address snapshot, NOT address_id
// - Address is soft-deleted (is_available_for_checkout = false)
// - Only one primary address per user is allowed
type AddressService struct {
	repo addressRepoInterface.AddressRepository
	geo  GeographyScopeValidator
	log  *zap.Logger
	// forSaleRepo is the For Sale surface used ONLY by GEO deferred-listing
	// healing (HealDeferredListings after reconcile). Wired via
	// SetForSaleRepository; a missing repository fails the address
	// transaction closed rather than silently skipping healing.
	forSaleRepo forSaleRepoInterface.ForSaleRepository
}

// GeographyScopeValidator is the canonical Geography write gate. The address
// book may only persist a Province -> Regency -> District -> Village chain
// that exists in the ONE Geography Master, and the stored names/postal code
// are the master's values — never the client's labels.
//
// It is REQUIRED in production: a missing validator fails closed, never skips.
type GeographyScopeValidator interface {
	ResolveAddressScope(
		ctx context.Context,
		tx db.Tx,
		provinceID, cityID, districtID, villageID string,
	) (geography.AddressScope, error)
}

// NewAddressService creates a new AddressService.
func NewAddressService() *AddressService {
	return &AddressService{
		repo: addressRepo.NewAddressRepository(),
		log:  zap.NewNop(),
	}
}

// SetLogger sets the logger for the service.
func (s *AddressService) SetLogger(log *zap.Logger) {
	s.log = log
}

// SetGeographyValidator wires the canonical Geography write gate.
func (s *AddressService) SetGeographyValidator(v GeographyScopeValidator) {
	s.geo = v
}

// SetForSaleRepository wires the For Sale surface used by GEO
// deferred-listing healing. Required in production: healing runs inside
// every address-book mutation, so a missing repository fails the
// transaction closed instead of silently leaving listings parked.
func (s *AddressService) SetForSaleRepository(r forSaleRepoInterface.ForSaleRepository) {
	s.forSaleRepo = r
}

// ============================================================================
// INPUT TYPES
// ============================================================================

// CreateAddressInput contains parameters for creating a location-only address.
// Region names and the postal code are NOT inputs: they are derived from the
// canonical Geography Master by resolveGeography.
type CreateAddressInput struct {
	UserID   uuid.UUID
	Nickname string

	ProvinceID string
	CityID     string
	DistrictID string
	VillageID  string

	StreetAddress string

	Latitude  *float64
	Longitude *float64

	// IsMapLocationShared is the EXPLICIT opt-in that publishes the map
	// location. A stored pinpoint is never published implicitly.
	IsMapLocationShared bool

	Notes string
}

// UpdateAddressInput contains parameters for updating a location-only address.
type UpdateAddressInput struct {
	AddressID uuid.UUID
	UserID    uuid.UUID

	Nickname string

	ProvinceID string
	CityID     string
	DistrictID string
	VillageID  string

	StreetAddress string

	Latitude  *float64
	Longitude *float64

	// IsMapLocationShared is the EXPLICIT opt-in that publishes the map
	// location. Withdrawing the opt-in unpublishes it without touching the
	// coordinates the owner still uses for delivery.
	IsMapLocationShared bool

	Notes string
}

// ============================================================================
// CREATE ADDRESS
// ============================================================================

// CreateAddress creates a new address for a user.
//
// Validation:
//   - Required fields are present
//   - The account's FIRST address is automatically primary; a later address does
//     not steal the existing primary.
func (s *AddressService) CreateAddress(
	ctx context.Context,
	tx db.Tx,
	input CreateAddressInput,
) (*addressEntity.Address, error) {
	// Serialize every address-book mutation for this account. The count, the
	// first-address rule, and the primary flag are then decided against a
	// state no concurrent request can change underneath us.
	if err := s.repo.LockAddressBook(ctx, tx, input.UserID); err != nil {
		return nil, err
	}

	// Canonical Geography gate: the chain must exist in the ONE master, and
	// the persisted names/postal code are derived from that master.
	scope, err := s.resolveGeography(ctx, tx, input.ProvinceID, input.CityID, input.DistrictID, input.VillageID)
	if err != nil {
		return nil, err
	}

	count, err := s.repo.CountByUserID(ctx, tx, input.UserID)
	if err != nil {
		return nil, fmt.Errorf("failed to count addresses: %w", err)
	}
	if count.Total >= MaxAddressesPerAccount {
		return nil, &addressEntity.MaxAddressesReachedError{Max: MaxAddressesPerAccount}
	}

	// The SERVER owns primary-ness: the account's first active address is
	// primary; every later address is not. A client-supplied is_primary flag is
	// not part of the create contract.
	isPrimary, err := s.enforceSingleAddressRule(ctx, tx, input.UserID)
	if err != nil {
		return nil, err
	}

	// Create the address entity
	address, err := addressEntity.NewAddress(
		input.UserID,
		input.Nickname,
		scope.ProvinceID,
		scope.ProvinceName,
		scope.CityID,
		scope.CityName,
		scope.DistrictID,
		scope.DistrictName,
		scope.VillageID,
		scope.VillageName,
		input.StreetAddress,
		scope.PostalCode,
		input.Latitude,
		input.Longitude,
		input.Notes,
		isPrimary,
		input.IsMapLocationShared,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create address entity: %w", err)
	}

	// If setting as primary, unset existing primary addresses
	if isPrimary {
		if err := s.repo.UnsetAllPrimary(ctx, tx, input.UserID); err != nil {
			return nil, fmt.Errorf("failed to unset existing primary: %w", err)
		}
	}

	// The account lock rules out the first-address race; the partial unique
	// index remains the database backstop.
	if err := s.repo.Create(ctx, tx, address); err != nil {
		return nil, fmt.Errorf("failed to persist address: %w", err)
	}

	s.log.Info("Address created",
		zap.String("address_id", address.ID.String()),
		zap.String("user_id", input.UserID.String()),
		zap.Bool("is_primary", isPrimary),
	)

	if err := s.reconcile(ctx, tx, input.UserID); err != nil {
		return nil, err
	}

	// GEO deferred healing: runs after reconcile (final primary known),
	// inside this same transaction. Advisory → rows order preserved; a
	// missing/invalid origin is a clean no-op, infra errors abort.
	if err := forSaleApp.HealDeferredListings(ctx, tx, s.repo, s.forSaleRepo, input.UserID); err != nil {
		return nil, err
	}

	return address, nil
}

// ============================================================================
// GET ADDRESS
// ============================================================================

// GetAddress retrieves an address by ID.
// Validates that the user owns the address.
func (s *AddressService) GetAddress(
	ctx context.Context,
	tx db.Tx,
	addressID uuid.UUID,
	userID uuid.UUID,
) (*addressEntity.Address, error) {
	address, err := s.repo.GetByID(ctx, tx, addressID)
	if err != nil {
		return nil, err
	}

	// Verify ownership
	if address.UserID != userID {
		return nil, &addressEntity.AddressNotOwnedError{
			AddressID: addressID,
			UserID:    userID,
		}
	}

	return address, nil
}

// ============================================================================
// LIST USER ADDRESSES
// ============================================================================

// ListUserAddresses retrieves all addresses for a user.
func (s *AddressService) ListUserAddresses(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) ([]*addressEntity.Address, error) {
	addresses, err := s.repo.GetByUserID(ctx, tx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to list user addresses: %w", err)
	}

	return addresses, nil
}

// ============================================================================
// UPDATE ADDRESS
// ============================================================================

// UpdateAddress updates an existing address.
//
// Validation:
// - Address exists and is owned by the user
// - If updating to primary, unsets existing primary addresses
func (s *AddressService) UpdateAddress(
	ctx context.Context,
	tx db.Tx,
	input UpdateAddressInput,
) (*addressEntity.Address, error) {
	// Cross-request serialization for this account's address book.
	if err := s.repo.LockAddressBook(ctx, tx, input.UserID); err != nil {
		return nil, err
	}

	// Get the existing address with lock
	address, err := s.repo.GetForUpdate(ctx, tx, input.AddressID)
	if err != nil {
		return nil, err
	}

	// Verify ownership
	if address.UserID != input.UserID {
		return nil, &addressEntity.AddressNotOwnedError{
			AddressID: input.AddressID,
			UserID:    input.UserID,
		}
	}

	// Canonical Geography gate: the chain must exist in the ONE master, and
	// the stored names/postal code are derived from that master.
	scope, err := s.resolveGeography(ctx, tx, input.ProvinceID, input.CityID, input.DistrictID, input.VillageID)
	if err != nil {
		return nil, err
	}

	// Update fields
	address.Nickname = input.Nickname
	address.ProvinceID = scope.ProvinceID
	address.ProvinceName = scope.ProvinceName
	address.CityID = scope.CityID
	address.CityName = scope.CityName
	address.DistrictID = scope.DistrictID
	address.DistrictName = scope.DistrictName
	address.VillageID = scope.VillageID
	address.VillageName = scope.VillageName
	address.StreetAddress = input.StreetAddress
	address.PostalCode = scope.PostalCode
	address.Latitude = input.Latitude
	address.Longitude = input.Longitude
	// Publication is an explicit decision. A shared map location with no
	// coordinates cannot be published, so update clears the flag rather than
	// persisting an unpublishable promise (the DB check enforces the same rule).
	address.IsMapLocationShared = input.IsMapLocationShared &&
		input.Latitude != nil && input.Longitude != nil
	address.Notes = input.Notes
	address.UpdatedAt = time.Now()

	// If setting as primary, unset other primary addresses
	if address.IsPrimary {
		if err := s.repo.UnsetAllPrimary(ctx, tx, input.UserID); err != nil {
			return nil, fmt.Errorf("failed to unset existing primary: %w", err)
		}
	}

	// Persist changes
	if err := s.repo.Update(ctx, tx, address); err != nil {
		return nil, fmt.Errorf("failed to update address: %w", err)
	}

	s.log.Info("Address updated",
		zap.String("address_id", address.ID.String()),
		zap.String("user_id", input.UserID.String()),
	)

	if err := s.reconcile(ctx, tx, input.UserID); err != nil {
		return nil, err
	}

	// GEO deferred healing: runs after reconcile (final primary known),
	// inside this same transaction. Advisory → rows order preserved; a
	// missing/invalid origin is a clean no-op, infra errors abort.
	if err := forSaleApp.HealDeferredListings(ctx, tx, s.repo, s.forSaleRepo, input.UserID); err != nil {
		return nil, err
	}

	return address, nil
}

// ============================================================================
// DELETE ADDRESS
// ============================================================================

// DeleteAddress soft-deletes an address (marks as unavailable for checkout).
//
// Validation:
//   - Address exists and is owned by the user
//   - The primary address cannot be deleted. The user must explicitly choose a
//     replacement primary first, so the account is never left without the
//     default address while it still owns addresses.
func (s *AddressService) DeleteAddress(
	ctx context.Context,
	tx db.Tx,
	addressID uuid.UUID,
	userID uuid.UUID,
) error {
	// Cross-request serialization for this account's address book.
	if err := s.repo.LockAddressBook(ctx, tx, userID); err != nil {
		return err
	}

	// Verify ownership against the locked row.
	address, err := s.repo.GetForUpdate(ctx, tx, addressID)
	if err != nil {
		return err
	}

	if address.UserID != userID {
		return &addressEntity.AddressNotOwnedError{
			AddressID: addressID,
			UserID:    userID,
		}
	}

	if address.IsPrimary {
		return &addressEntity.PrimaryAddressCannotBeDeletedError{ID: addressID}
	}

	// Soft delete
	if err := s.repo.Delete(ctx, tx, addressID); err != nil {
		return fmt.Errorf("failed to delete address: %w", err)
	}

	s.log.Info("Address deleted",
		zap.String("address_id", addressID.String()),
		zap.String("user_id", userID.String()),
	)

	if err := s.reconcile(ctx, tx, userID); err != nil {
		return err
	}

	// GEO deferred healing: the deleted row was never primary (deletion of
	// the primary is rejected above), so the primary is unchanged — but a
	// currently-valid primary still converges any parked listings.
	return forSaleApp.HealDeferredListings(ctx, tx, s.repo, s.forSaleRepo, userID)
}

// ============================================================================
// SET PRIMARY
// ============================================================================

// SetPrimary sets an address as the primary address for the user.
//
// Validation:
// - Address exists and is owned by the user
// - Unsets all other primary addresses for the user
func (s *AddressService) SetPrimary(
	ctx context.Context,
	tx db.Tx,
	addressID uuid.UUID,
	userID uuid.UUID,
) error {
	// Cross-request serialization for this account's address book.
	if err := s.repo.LockAddressBook(ctx, tx, userID); err != nil {
		return err
	}

	// Verify ownership against the locked row.
	address, err := s.repo.GetForUpdate(ctx, tx, addressID)
	if err != nil {
		return err
	}

	if address.UserID != userID {
		return &addressEntity.AddressNotOwnedError{
			AddressID: addressID,
			UserID:    userID,
		}
	}

	if !address.CanBeUsedForCheckout() {
		return &addressEntity.AddressUnavailableError{ID: addressID}
	}

	// Set as primary (also unsets other primary addresses)
	if err := s.repo.SetPrimary(ctx, tx, addressID); err != nil {
		return fmt.Errorf("failed to set primary address: %w", err)
	}

	s.log.Info("Primary address set",
		zap.String("address_id", addressID.String()),
		zap.String("user_id", userID.String()),
	)

	if err := s.reconcile(ctx, tx, userID); err != nil {
		return err
	}

	// GEO deferred healing: runs after reconcile (final primary known),
	// inside this same transaction. Advisory → rows order preserved; a
	// missing/invalid origin is a clean no-op, infra errors abort.
	return forSaleApp.HealDeferredListings(ctx, tx, s.repo, s.forSaleRepo, userID)
}

// resolveGeography enforces the canonical Geography Master gate and returns
// the master's names/postal code. A missing validator is a hard failure: the
// geography invariant can never be silently disabled by forgetting wiring.
func (s *AddressService) resolveGeography(
	ctx context.Context,
	tx db.Tx,
	provinceID, cityID, districtID, villageID string,
) (geography.AddressScope, error) {
	if s.geo == nil {
		return geography.AddressScope{}, fmt.Errorf("address geography validator is not configured")
	}
	return s.geo.ResolveAddressScope(ctx, tx, provinceID, cityID, districtID, villageID)
}

// ============================================================================
// RECONCILER (contract A2 — the ONE write-side invariant)
// ============================================================================

// reconcile runs after every write to the address book:
//
//	0 active addresses -> no primary (an empty address book is legal)
//	1 active address   -> that address is primary
//	2+ active addresses -> EXACTLY ONE primary exists (the oldest is
//	                      promoted when none is flagged)
//
// It lives here — never in a UI — so mobile, web and direct API writes
// cannot disagree about what an address book means.
func (s *AddressService) reconcile(ctx context.Context, tx db.Tx, userID uuid.UUID) error {
	addresses, err := s.repo.GetByUserID(ctx, tx, userID)
	if err != nil {
		return fmt.Errorf("failed to reconcile addresses: %w", err)
	}

	switch len(addresses) {
	case 0:
		// Empty address book: no primary.
		return nil

	case 1:
		only := addresses[0]
		if !only.IsPrimary {
			if err := s.repo.SetPrimary(ctx, tx, only.ID); err != nil {
				return fmt.Errorf("failed to reconcile primary address: %w", err)
			}
		}
		return nil

	default:
		for _, address := range addresses {
			if address.IsPrimary {
				return nil // exactly one primary (the unique index caps it)
			}
		}
		// No primary flagged: promote the oldest active address.
		oldest := oldestActive(addresses)
		if err := s.repo.SetPrimary(ctx, tx, oldest.ID); err != nil {
			return fmt.Errorf("failed to promote primary address: %w", err)
		}
		return nil
	}
}

// oldestActive returns the oldest active address — created_at ASC, id ASC —
// the canonical surviving-primary selection rule.
func oldestActive(addresses []*addressEntity.Address) *addressEntity.Address {
	oldest := addresses[0]
	for _, address := range addresses[1:] {
		if address.CreatedAt.Before(oldest.CreatedAt) ||
			(address.CreatedAt.Equal(oldest.CreatedAt) && address.ID.String() < oldest.ID.String()) {
			oldest = address
		}
	}
	return oldest
}

// enforceSingleAddressRule applies the count==1 half of the reconciler to a
// row that is ABOUT to be created: when the account owns no active address,
// the new row becomes primary; otherwise it is created non-primary. Applied
// before persisting (not only after) so the response the caller receives
// already matches the stored row.
func (s *AddressService) enforceSingleAddressRule(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (bool, error) {
	active, err := s.repo.GetByUserID(ctx, tx, userID)
	if err != nil {
		return false, fmt.Errorf("failed to list active addresses: %w", err)
	}

	return len(active) == 0, nil
}

// ============================================================================
// PRIMARY
// ============================================================================

// GetPrimaryFiltered retrieves the account's primary address.
// Returns nil when the account owns no primary (or no address at all).
func (s *AddressService) GetPrimaryFiltered(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (*addressEntity.Address, error) {
	return s.repo.GetPrimaryByUserID(ctx, tx, userID)
}

// ============================================================================
// COUNT
// ============================================================================

// CountByUserID returns the account's active address count.
func (s *AddressService) CountByUserID(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (*addressRepoInterface.AddressCount, error) {
	return s.repo.CountByUserID(ctx, tx, userID)
}

// ============================================================================
// CHECKOUT INTEGRATION
// ============================================================================

// GetAddressForCheckout retrieves an address for use during checkout.
//
// Validation:
// - Address exists and is owned by the user
// - Address is available for checkout (is_available_for_checkout = true)
func (s *AddressService) GetAddressForCheckout(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
	addressID uuid.UUID,
) (*addressEntity.Address, error) {
	address, err := s.repo.GetByID(ctx, tx, addressID)
	if err != nil {
		return nil, fmt.Errorf("address not found: %w", err)
	}

	// Verify ownership
	if address.UserID != userID {
		return nil, &addressEntity.AddressNotOwnedError{
			AddressID: addressID,
			UserID:    userID,
		}
	}

	// Check if available for checkout
	if !address.CanBeUsedForCheckout() {
		return nil, &addressEntity.AddressUnavailableError{ID: addressID}
	}

	return address, nil
}

// GetPrimaryAddressForCheckout retrieves the user's primary address for checkout.
// Returns nil if no primary address is set.
func (s *AddressService) GetPrimaryAddressForCheckout(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (*addressEntity.Address, error) {
	address, err := s.repo.GetPrimaryByUserID(ctx, tx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get primary address: %w", err)
	}

	// No primary address set
	if address == nil {
		return nil, nil
	}

	// Check if available for checkout
	if !address.CanBeUsedForCheckout() {
		return nil, nil // Primary address exists but not available
	}

	return address, nil
}

// ============================================================================
// ERROR HELPERS
// ============================================================================

// IsAddressNotOwnedError checks if an error is an AddressNotOwnedError.
func IsAddressNotOwnedError(err error) bool {
	var notOwnedErr *addressEntity.AddressNotOwnedError
	return errors.As(err, &notOwnedErr)
}

// IsAddressUnavailableError checks if an error is an AddressUnavailableError.
func IsAddressUnavailableError(err error) bool {
	var unavailableErr *addressEntity.AddressUnavailableError
	return errors.As(err, &unavailableErr)
}

// IsAddressNotFoundError checks if an error is an AddressNotFoundError.
func IsAddressNotFoundError(err error) bool {
	var notFoundErr *addressEntity.AddressNotFoundError
	return errors.As(err, &notFoundErr)
}

// IsMaxAddressesReachedError checks if the account already owns the maximum
// number of active addresses.
func IsMaxAddressesReachedError(err error) bool {
	var maxErr *addressEntity.MaxAddressesReachedError
	return errors.As(err, &maxErr)
}

// IsPrimaryAddressCannotBeDeletedError checks if the caller tried to delete
// the account's current primary address.
func IsPrimaryAddressCannotBeDeletedError(err error) bool {
	var primaryErr *addressEntity.PrimaryAddressCannotBeDeletedError
	return errors.As(err, &primaryErr)
}
