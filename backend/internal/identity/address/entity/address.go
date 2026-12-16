package entity

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Address is the canonical saved-address record for an account.
//
// CANONICAL TRUTH (one authority, one address book):
//   - Address belongs to the ACCOUNT. An account owns one address book.
//   - Exactly ONE address per account is primary (enforced by
//     idx_addresses_user_active_primary_unique).
//   - The primary address is the account's single default address: it is the
//     default destination at checkout and the default origin for every product.
//   - Order stores an address snapshot, NOT address_id (for immutability).
//
// LOCATION ONLY (contact purge 000143): an address carries geography plus
// delivery notes. It carries NO identity: no recipient name, no phone.
// Contact authority is user_profiles.username (name) and users.phone_number
// (phone); per-order recipient data lives on the order snapshot.
//
// Nickname is a free, user-facing label (e.g., "Home", "Office") for
// recognition only. It carries no business role and no branching logic.
//
// FORBIDDEN DESIGN (killed, do not reintroduce):
//   - A separate address book / primary per role.
//   - A "purpose" column or "tags" set that classifies an address by role
//     (shipping/sender). There are no address roles.
//   - A product-level origin address (products.farm_address_id).
//   - Any profile-side copy of an address (origin line is derived, never stored).
//   - Recipient/phone columns on addresses (purged 000143). There is no
//     address-level contact authority.
type Address struct {
	ID     uuid.UUID
	UserID uuid.UUID

	// Nickname is an optional user-defined label for this address (e.g., "Home", "Office")
	Nickname string

	// Location information (Indonesia administrative regions)
	ProvinceID   string
	ProvinceName string
	CityID       string
	CityName     string
	DistrictID   string
	DistrictName string
	VillageID    string
	VillageName  string

	// Street address details
	StreetAddress string
	PostalCode    string

	// Optional coordinates for delivery verification.
	Latitude  *float64
	Longitude *float64

	// IsMapLocationShared is the EXPLICIT publication decision for the map
	// location. Coordinates may exist for delivery without ever being public:
	// a stored pinpoint is not consent to publish it. Only when the owner opts
	// in does the map location become visible to other users, and it is shown
	// as a map affordance — never as the address text.
	IsMapLocationShared bool

	// Optional notes for delivery instructions
	Notes string

	// Flags
	IsPrimary              bool
	IsAvailableForCheckout bool

	CreatedAt time.Time
	UpdatedAt time.Time
}

// ============================================================================
// BUSINESS ERRORS
// ============================================================================

// MissingRequiredFieldError is returned when a required field is missing.
type MissingRequiredFieldError struct {
	Field string
}

func (e *MissingRequiredFieldError) Error() string {
	return fmt.Sprintf("missing required field: %s", e.Field)
}

// AddressNotFoundError is returned when an address is not found.
type AddressNotFoundError struct {
	ID uuid.UUID
}

func (e *AddressNotFoundError) Error() string {
	return fmt.Sprintf("address not found: %s", e.ID)
}

// AddressNotOwnedError is returned when user tries to access another user's address.
type AddressNotOwnedError struct {
	AddressID uuid.UUID
	UserID    uuid.UUID
}

func (e *AddressNotOwnedError) Error() string {
	return fmt.Sprintf("address not owned by user: address_id=%s, user_id=%s", e.AddressID, e.UserID)
}

// AddressUnavailableError is returned when address is not available for checkout.
type AddressUnavailableError struct {
	ID uuid.UUID
}

func (e *AddressUnavailableError) Error() string {
	return fmt.Sprintf("address not available for checkout: %s", e.ID)
}

// MaxAddressesReachedError is returned when an account already owns the
// maximum number of active addresses. The limit is a server-side invariant.
type MaxAddressesReachedError struct {
	Max int
}

func (e *MaxAddressesReachedError) Error() string {
	return fmt.Sprintf("address book limit reached: max %d active addresses", e.Max)
}

// PrimaryAddressCannotBeDeletedError is returned when a caller tries to delete
// the account's current primary address. The user must explicitly choose
// another primary first; the address book can never be left without one while
// at least one active address remains.
type PrimaryAddressCannotBeDeletedError struct {
	ID uuid.UUID
}

func (e *PrimaryAddressCannotBeDeletedError) Error() string {
	return fmt.Sprintf("primary address cannot be deleted: %s; choose another primary first", e.ID)
}

// ============================================================================
// ENTITY METHODS
// ============================================================================

// CanBeUsedForCheckout checks if the address can be used for checkout.
func (a *Address) CanBeUsedForCheckout() bool {
	return a.IsAvailableForCheckout
}

// MakeUnavailableForCheckout marks this address as unavailable for checkout.
func (a *Address) MakeUnavailableForCheckout() {
	a.IsAvailableForCheckout = false
	a.UpdatedAt = time.Now()
}

// MakeAvailableForCheckout marks this address as available for checkout.
func (a *Address) MakeAvailableForCheckout() {
	a.IsAvailableForCheckout = true
	a.UpdatedAt = time.Now()
}

// ============================================================================
// SNAPSHOT FOR ORDER
// ============================================================================

// AddressSnapshot is the LOCATION data frozen into an order.
// Location only: no recipient name, no phone (contact purge 000143).
// Recipient/sender contacts live on dedicated order columns; this struct
// carries geography plus delivery notes.
type AddressSnapshot struct {
	ProvinceID   string `json:"province_id"`
	ProvinceName string `json:"province_name"`
	CityID       string `json:"city_id"`
	CityName     string `json:"city_name"`
	DistrictID   string `json:"district_id"`
	DistrictName string `json:"district_name"`
	VillageID    string `json:"village_id"`
	VillageName  string `json:"village_name"`

	StreetAddress string `json:"street_address"`
	PostalCode    string `json:"postal_code"`

	// Notes carries the delivery instruction written on the address book row
	// (e.g. "titip di satpam"). Frozen at order creation like every other
	// snapshot field: later edits of the address notes never rewrite history.
	// omitempty keeps pre-notes snapshots (key absent) decoding to "".
	Notes string `json:"notes,omitempty"`

	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
}

// ToSnapshot creates an immutable snapshot of this address for order storage.
func (a *Address) ToSnapshot() AddressSnapshot {
	var lat, lon *float64
	if a.Latitude != nil {
		lat = a.Latitude
	}
	if a.Longitude != nil {
		lon = a.Longitude
	}

	return AddressSnapshot{
		ProvinceID:   a.ProvinceID,
		ProvinceName: a.ProvinceName,
		CityID:       a.CityID,
		CityName:     a.CityName,
		DistrictID:   a.DistrictID,
		DistrictName: a.DistrictName,
		VillageID:    a.VillageID,
		VillageName:  a.VillageName,

		StreetAddress: a.StreetAddress,
		PostalCode:    a.PostalCode,

		Notes: a.Notes,

		Latitude:  lat,
		Longitude: lon,
	}
}

// ============================================================================
// FACTORY
// ============================================================================

// NewAddress creates a new location-only address.
//
// Validation:
// - At least ProvinceID/CityID are required
// - StreetAddress is required
// Contacts are NOT part of an address (purged 000143).
func NewAddress(
	userID uuid.UUID,
	nickname string,
	provinceID string,
	provinceName string,
	cityID string,
	cityName string,
	districtID string,
	districtName string,
	villageID string,
	villageName string,
	streetAddress string,
	postalCode string,
	latitude *float64,
	longitude *float64,
	notes string,
	isPrimary bool,
	isMapLocationShared bool,
) (*Address, error) {
	// Validate required fields
	if provinceID == "" {
		return nil, &MissingRequiredFieldError{Field: "province_id"}
	}

	if cityID == "" {
		return nil, &MissingRequiredFieldError{Field: "city_id"}
	}

	if districtID == "" {
		return nil, &MissingRequiredFieldError{Field: "district_id"}
	}

	if villageID == "" {
		return nil, &MissingRequiredFieldError{Field: "village_id"}
	}

	if streetAddress == "" {
		return nil, &MissingRequiredFieldError{Field: "street_address"}
	}

	// Publishing a map location requires an actual pinpoint. Sharing without
	// coordinates would be a promise the viewer cannot keep.
	if isMapLocationShared && (latitude == nil || longitude == nil) {
		return nil, &MissingRequiredFieldError{Field: "map_location_coordinates"}
	}

	now := time.Now()

	return &Address{
		ID:                     uuid.New(),
		UserID:                 userID,
		Nickname:               nickname,
		ProvinceID:             provinceID,
		ProvinceName:           provinceName,
		CityID:                 cityID,
		CityName:               cityName,
		DistrictID:             districtID,
		DistrictName:           districtName,
		VillageID:              villageID,
		VillageName:            villageName,
		StreetAddress:          streetAddress,
		PostalCode:             postalCode,
		Latitude:               latitude,
		Longitude:              longitude,
		IsMapLocationShared:    isMapLocationShared,
		Notes:                  notes,
		IsPrimary:              isPrimary,
		IsAvailableForCheckout: true,
		CreatedAt:              now,
		UpdatedAt:              now,
	}, nil
}
