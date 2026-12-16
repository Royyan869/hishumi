package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/user/domain/entity"
	"github.com/hishumi/backend/pkg/db"
)

// UserRepository defines the interface for user and user profile persistence.
// This is the SINGLE SOURCE OF TRUTH for all user-related data access.
// NO direct SQL access to users/user_profiles should exist outside this repository.
type UserRepository interface {
	// ============================================================================
	// USER QUERIES
	// ============================================================================

	// GetByID retrieves a user by ID without locking (for read-only operations).
	GetByID(ctx context.Context, tx db.Tx, userID uuid.UUID) (*entity.User, error)

	// GetByIDForUpdate retrieves a user with FOR UPDATE lock.
	// This prevents concurrent modifications and must be used within a transaction.
	GetByIDForUpdate(ctx context.Context, tx db.Tx, userID uuid.UUID) (*entity.User, error)

	// GetByFirebaseUID retrieves a user by Firebase UID.
	// Used in auth flow for user lookup and account linking.
	GetByFirebaseUID(ctx context.Context, tx db.Tx, firebaseUID string) (*entity.User, error)

	// GetByEmail retrieves a user by email (case-insensitive).
	// Used for account linking when same email exists across Firebase accounts.
	// Returns nil if not found.
	GetByEmail(ctx context.Context, tx db.Tx, email string) (*entity.User, error)

	// GetMultipleByIDs retrieves multiple users by their IDs in a single query.
	// Returns a map of userID -> User for efficient lookup.
	GetMultipleByIDs(ctx context.Context, tx db.Tx, userIDs []uuid.UUID) (map[uuid.UUID]*entity.User, error)

	// ============================================================================
	// USER PROFILE QUERIES
	// ============================================================================

	// GetProfileByID retrieves a user profile by user ID.
	// Returns nil if profile doesn't exist (user may not have completed profile).
	GetProfileByID(ctx context.Context, tx db.Tx, userID uuid.UUID) (*entity.UserProfile, error)

	// GetPublicInfo retrieves publicly viewable user information.
	// This includes user profile + roles + seller state for public display.
	GetPublicInfo(ctx context.Context, tx db.Tx, userID uuid.UUID, isOwnProfile bool) (*entity.UserPublicInfo, error)

	// GetPublicInfoMultiple retrieves public info for multiple users in a single query.
	// Returns a map of userID -> UserPublicInfo for efficient lookup.
	GetPublicInfoMultiple(ctx context.Context, tx db.Tx, userIDs []uuid.UUID) (map[uuid.UUID]*entity.UserPublicInfo, error)

	// GetMyProfile retrieves complete profile data for the authenticated user.
	// This includes user + profile + roles + seller state.
	GetMyProfile(ctx context.Context, tx db.Tx, userID uuid.UUID) (*entity.MyProfileResponse, error)

	// ============================================================================
	// USER MUTATIONS
	// ============================================================================

	// Create creates a new user within a transaction.
	Create(ctx context.Context, tx db.Tx, user *entity.User) error

	// Update updates user fields within a transaction.
	Update(ctx context.Context, tx db.Tx, user *entity.User) error

	// SoftDeleteUser sets deleted_at = NOW() for the given user.
	// Returns alreadyDeleted=true (and nil error) when deleted_at was already
	// set — callers treat this as idempotent success.
	SoftDeleteUser(ctx context.Context, tx db.Tx, userID uuid.UUID) (alreadyDeleted bool, err error)

	// ============================================================================
	// USER PROFILE MUTATIONS
	// ============================================================================

	// UpdateProfile updates user profile fields within a transaction.
	// Only updates non-nil fields from the input.
	UpdateProfile(ctx context.Context, tx db.Tx, userID uuid.UUID, input *entity.UpdateProfileInput) (*entity.UserProfile, error)

	// SyncPreferredLangIfNull atomically establishes the account locale ONLY
	// when user_profiles.preferred_lang is still NULL — the initial-sync
	// semantic. It never overwrites an established preference and never
	// performs a read-then-write: one conditional statement covers insert
	// (no profile row yet), set (NULL row), and keep (established value).
	// A successful fill bumps locale_version by exactly one; an established
	// value leaves locale_version and updated_at untouched.
	// Returns the effective persisted preference. lang must already be
	// normalized (see entity.NormalizePreferredLocale).
	SyncPreferredLangIfNull(ctx context.Context, tx db.Tx, userID uuid.UUID, lang string) (effective string, err error)

	// UpdatePreferredLangCAS is the explicit-change Compare-And-Swap writer
	// for the account locale. lang must already be normalized (see
	// entity.NormalizePreferredLocale).
	//
	// The expected version must equal the current locale_version, otherwise
	// a *LocaleVersionConflictError is returned carrying the current
	// preferred_lang and locale_version (the HTTP layer maps this to 409
	// LOCALE_CONFLICT). A missing profile row is equivalent to the baseline
	// (NULL, version 0): expected 0 creates the row at version 1, any other
	// expected version conflicts. The version is bumped by exactly one only
	// when the language actually changes; a same-value write succeeds
	// without a bump. Unique-violation races on insert are absorbed
	// internally (single re-read under lock) and never surface as errors.
	UpdatePreferredLangCAS(ctx context.Context, tx db.Tx, userID uuid.UUID, lang string, expectedVersion int64) (effectiveLang string, effectiveVersion int64, err error)

	// ============================================================================
	// ROLE QUERIES
	// ============================================================================

	// GetRoles retrieves all roles for a user.
	GetRoles(ctx context.Context, tx db.Tx, userID uuid.UUID) ([]string, error)

	// HasRole checks if a user has a specific role.
	HasRole(ctx context.Context, tx db.Tx, userID uuid.UUID, role string) (bool, error)

	// ============================================================================
	// USERNAME OPERATIONS
	// ============================================================================

	// GetUsername retrieves the username for a user.
	// Returns empty string if not found.
	GetUsername(ctx context.Context, tx db.Tx, userID uuid.UUID) (string, error)

	// IsUsernameTaken checks if a username is already taken.
	// excludeUserID is used to allow users to keep their current username.
	IsUsernameTaken(ctx context.Context, tx db.Tx, username string, excludeUserID uuid.UUID) (bool, error)
}
