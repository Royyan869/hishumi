package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/seller/entity"
	"github.com/hishumi/backend/pkg/db"
)

// SellerRepository defines the persistence operations for seller domain.
//
// This repository handles:
// - SellerProfile CRUD operations
// - SellerReputationState upsert and reads (LIVE REPUTATION AUTHORITY)
//
// No business logic - all validation belongs in service layer.
type SellerRepository interface {
	// InsertProfileTx creates a new seller profile within a transaction.
	InsertProfileTx(ctx context.Context, tx db.Tx, p *entity.SellerProfile) error

	// GetByUserID retrieves a seller profile by user ID.
	// Returns nil if not found.
	GetByUserID(ctx context.Context, tx db.Tx, userID uuid.UUID) (*entity.SellerProfile, error)

	// GetByUserIDForUpdate retrieves a seller profile by user ID with row-level lock (FOR UPDATE).
	// Use this for updates to prevent concurrent modifications during onboarding.
	GetByUserIDForUpdate(ctx context.Context, tx db.Tx, userID uuid.UUID) (*entity.SellerProfile, error)

	// EnsureProfileExistsTx safely creates or retrieves a seller profile within a transaction.
	// Behavior:
	// - If profile exists for userID: returns existing profile
	// - If not exists: creates new profile with basic tier
	// Atomic inside tx - uses UNIQUE(user_id) for race protection.
	// Returns the profile (existing or newly created).
	EnsureProfileExistsTx(ctx context.Context, tx db.Tx, userID uuid.UUID, storeName string) (*entity.SellerProfile, error)

	// EnsureProfileExistsTxWithImage is the canonical variant that persists optional store_image_url at creation.
	EnsureProfileExistsTxWithImage(ctx context.Context, tx db.Tx, userID uuid.UUID, storeName string, storeImageURL *string) (*entity.SellerProfile, error)

	// UpdateSellerProfileTx atomically updates store_name and/or store_image_url.
	// expectedStoreImageVersion is the optimistic-concurrency token: REQUIRED
	// when storeImageURL is non-nil (photo change/removal), ignored for
	// name-only updates. Returns ErrStaleStoreImageVersion on version
	// mismatch, ErrStoreImageVersionRequired when a photo change omits the
	// version, and ErrStoreImageKeyClaimed when the requested key is claimed
	// for cleanup.
	UpdateSellerProfileTx(ctx context.Context, tx db.Tx, userID uuid.UUID, storeName *string, storeImageURL *string, expectedStoreImageVersion *int64) (*entity.SellerProfile, error)

	// GetByIDForUpdate retrieves a seller profile by ID with row-level lock (FOR UPDATE).
	// Use this for updates to prevent concurrent modifications.
	GetByIDForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.SellerProfile, error)

	// UpdateTierTx updates the tier of a seller profile.
	UpdateTierTx(ctx context.Context, tx db.Tx, id uuid.UUID, tier entity.Tier) error

	// UpsertReputationStateTx creates or overwrites the live reputation state for a seller.
	// Called by SellerReputationRecomputeWorker on every nightly cycle.
	// Safe to call multiple times — last-write-wins (UPSERT semantics).
	UpsertReputationStateTx(ctx context.Context, tx db.Tx, state *entity.SellerReputationState) error

	// GetReputationStateForUpdate retrieves the live reputation state with a row-level lock.
	// Returns nil if no state row exists yet (seller not yet processed by recompute worker).
	// sellerID is the canonical commerce seller identity (users.id), NOT seller_profiles.id.
	GetReputationStateForUpdate(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (*entity.SellerReputationState, error)

	// GetReputationState retrieves the live reputation state WITHOUT a row-level lock.
	// Read projection only (e.g. Seller Performance). Returns nil if no state row exists.
	// sellerID is the canonical commerce seller identity (users.id), NOT seller_profiles.id.
	GetReputationState(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (*entity.SellerReputationState, error)

	// ClaimStoreImageCleanup atomically claims a storage key for cleanup.
	// Sets store_image_cleanup_claim = key ONLY when:
	//   - the key is NOT the currently active store_image_url, AND
	//   - no LIVE claim is currently held. A claim whose lease
	//     (store_image_cleanup_claim_at) is older than the repository's lease
	//     window is considered abandoned (crashed worker) and may be
	//     re-acquired. A NULL lease timestamp is treated as infinitely stale
	//     so legacy claims are recoverable.
	// Returns (true, nil) when the claim was acquired; (false, nil) when the
	// key is active or a live claim is held. The caller must call
	// ReleaseStoreImageCleanup when done.
	ClaimStoreImageCleanup(ctx context.Context, tx db.Tx, userID uuid.UUID, key string) (bool, error)

	// ReleaseStoreImageCleanup clears the cleanup claim (sets the claim and
	// its lease timestamp to NULL) if the claim currently equals the given
	// key. Safe to call multiple times (idempotent).
	ReleaseStoreImageCleanup(ctx context.Context, tx db.Tx, userID uuid.UUID, key string) error

	// GetAllActiveStoreImageKeys returns all non-NULL store_image_url values
	// across all seller profiles. Used by the reconciliation worker to build
	// the set of active keys that must never be deleted.
	GetAllActiveStoreImageKeys(ctx context.Context, tx db.Tx) (map[string]uuid.UUID, error)

	// GetClaimedStoreImageKeys returns every non-NULL cleanup claim together
	// with its lease timestamp. Used by the reconciliation worker to recover
	// claims left behind by a crashed pass: a claim whose object is already
	// gone (the DELETE succeeded but the release never ran) is released so it
	// cannot block PATCH activation forever.
	GetClaimedStoreImageKeys(ctx context.Context, tx db.Tx) ([]StoreImageClaim, error)
}

// StoreImageClaim is a storage key currently claimed for cleanup, with the
// lease timestamp recorded when the claim was taken.
type StoreImageClaim struct {
	UserID    uuid.UUID
	Key       string
	ClaimedAt time.Time
}
