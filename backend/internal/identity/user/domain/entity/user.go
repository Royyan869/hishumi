package entity

import (
	"time"

	"github.com/google/uuid"
)

// User represents the core identity of a user in the system.
// This maps to the users table.
type User struct {
	ID uuid.UUID
	// FirebaseUID is the bound Firebase credential of this account. nil =
	// unbound: the account row exists but no provider identity is bound yet.
	// The canonical Firebase exchange is the only writer (see auth_handler).
	FirebaseUID     *string
	Email           *string
	PhoneNumber     *string
	EmailVerified   bool
	PhoneVerified   bool
	AccountStatus   string // active, suspended, banned
	EmailVerifiedAt *time.Time
	PhoneVerifiedAt *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	DeletedAt       *time.Time
}

// IsActive returns true if the user account is active and not deleted.
func (u *User) IsActive() bool {
	return u.AccountStatus == "active" && u.DeletedAt == nil
}

// GetDeletedAt exposes the soft-delete marker for auth status checks.
func (u *User) GetDeletedAt() *time.Time {
	return u.DeletedAt
}

// GetAccountStatus exposes the account lifecycle state for auth status checks.
func (u *User) GetAccountStatus() string {
	return u.AccountStatus
}

// UserPublicInfo represents publicly viewable user information.
// Used for displaying user profiles to other users.
//
// E5.1 — AccountStatus + IsDeleted carry raw lifecycle truth INSIDE the
// service boundary so viewercontext.CoarsenLifecycle can coarsen them at the
// single canonical mapping site. These fields are NEVER serialized to the
// wire; only the coarsened publiccard.UserCard.Lifecycle string crosses the
// public-card boundary.
type UserPublicInfo struct {
	UserID        uuid.UUID
	Username      string
	Bio           *string
	AvatarURL     *string
	CoverPhotoURL *string

	// Optional social media handles (jsonb). Presence of a value is the
	// visibility authority; there is no separate visibility toggle.
	SocialMedia map[string]interface{}

	// Social stats (public)
	FollowersCount int
	FollowingCount int

	// Verification status (public)
	IsEmailVerified bool

	// Role information (public)
	IsSeller bool
	Roles    []string

	CreatedAt string

	// Raw lifecycle truth — service-internal, coarsened at emit.
	AccountStatus string
	IsDeleted     bool
}

// MyProfileResponse represents the complete user profile for the authenticated user.
type MyProfileResponse struct {
	User    *User
	Profile *UserProfile
	Roles   []string
}

// UserRole represents a user role assignment.
type UserRole struct {
	UserID uuid.UUID
	Role   string
}
