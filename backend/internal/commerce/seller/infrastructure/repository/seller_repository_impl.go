package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	sellerEntity "github.com/hishumi/backend/internal/commerce/seller/entity"
	sellerrepo "github.com/hishumi/backend/internal/commerce/seller/repository"
	"github.com/hishumi/backend/pkg/db"
)

// Sentinel errors for store-image concurrency and cleanup coordination.
// The HTTP handler maps these to 409 Conflict.
var (
	// ErrStaleStoreImageVersion is returned when the expected version does
	// not match the current store_image_version (concurrent photo change).
	ErrStaleStoreImageVersion = errors.New("store_image version conflict")
	// ErrStoreImageVersionRequired is returned when a photo change is
	// requested without providing expected_store_image_version.
	ErrStoreImageVersionRequired = errors.New("expected_store_image_version is required for photo changes")
	// ErrStoreImageKeyClaimed is returned when the requested key is
	// currently claimed for cleanup by the reconciliation worker.
	ErrStoreImageKeyClaimed = errors.New("store image key is claimed for cleanup")
)

// SellerRepositoryImpl handles seller domain persistence using pgx-based DB layer.
// No business logic - all SQL, all data access.
type SellerRepositoryImpl struct{}

// NewSellerRepository creates a new SellerRepositoryImpl.
func NewSellerRepository() *SellerRepositoryImpl {
	return &SellerRepositoryImpl{}
}

// InsertProfileTx creates a new seller profile within a transaction.
func (r *SellerRepositoryImpl) InsertProfileTx(
	ctx context.Context,
	tx db.Tx,
	p *sellerEntity.SellerProfile,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO seller_profiles (
			id, user_id, store_name, store_image_url, store_image_updated_at,
			tier,
			created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`,
		p.ID,
		p.UserID,
		p.StoreName,
		p.StoreImageURL,
		p.StoreImageUpdatedAt,
		p.Tier,
		p.CreatedAt,
		p.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("insert seller profile failed: %w", err)
	}

	return nil
}

// GetByUserID retrieves a seller profile by user ID without locking.
// Returns nil if not found.
func (r *SellerRepositoryImpl) GetByUserID(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (*sellerEntity.SellerProfile, error) {
	var id uuid.UUID
	var storeName string
	var storeImageURL *string
	var storeImageUpdatedAt *time.Time
	var storeImageVersion int64
	var storeImageCleanupClaim *string
	var tier sellerEntity.Tier
	var createdAt, updatedAt time.Time

	err := tx.QueryRow(ctx, `
		SELECT id, store_name, store_image_url, store_image_updated_at,
		       store_image_version, store_image_cleanup_claim,
		       tier, created_at, updated_at
		FROM seller_profiles
		WHERE user_id = $1
	`, userID).Scan(
		&id,
		&storeName,
		&storeImageURL,
		&storeImageUpdatedAt,
		&storeImageVersion,
		&storeImageCleanupClaim,
		&tier,
		&createdAt,
		&updatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("get seller profile by user id failed: %w", err)
	}

	return &sellerEntity.SellerProfile{
		ID:                     id,
		UserID:                 userID,
		StoreName:              storeName,
		StoreImageURL:          storeImageURL,
		StoreImageUpdatedAt:    storeImageUpdatedAt,
		StoreImageVersion:      storeImageVersion,
		StoreImageCleanupClaim: storeImageCleanupClaim,
		Tier:                   tier,
		CreatedAt:              createdAt,
		UpdatedAt:              updatedAt,
	}, nil
}

// GetByUserIDForUpdate retrieves a seller profile by user ID with row-level lock.
// Uses FOR UPDATE to prevent concurrent modifications during onboarding.
func (r *SellerRepositoryImpl) GetByUserIDForUpdate(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (*sellerEntity.SellerProfile, error) {
	var id uuid.UUID
	var storeName string
	var storeImageURL *string
	var storeImageUpdatedAt *time.Time
	var storeImageVersion int64
	var storeImageCleanupClaim *string
	var tier sellerEntity.Tier
	var createdAt, updatedAt time.Time

	err := tx.QueryRow(ctx, `
		SELECT id, store_name, store_image_url, store_image_updated_at,
		       store_image_version, store_image_cleanup_claim,
		       tier, created_at, updated_at
		FROM seller_profiles
		WHERE user_id = $1
		FOR UPDATE
	`, userID).Scan(
		&id,
		&storeName,
		&storeImageURL,
		&storeImageUpdatedAt,
		&storeImageVersion,
		&storeImageCleanupClaim,
		&tier,
		&createdAt,
		&updatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("get seller profile by user id for update failed: %w", err)
	}

	return &sellerEntity.SellerProfile{
		ID:                     id,
		UserID:                 userID,
		StoreName:              storeName,
		StoreImageURL:          storeImageURL,
		StoreImageUpdatedAt:    storeImageUpdatedAt,
		StoreImageVersion:      storeImageVersion,
		StoreImageCleanupClaim: storeImageCleanupClaim,
		Tier:                   tier,
		CreatedAt:              createdAt,
		UpdatedAt:              updatedAt,
	}, nil
}

// EnsureProfileExistsTx safely creates or retrieves a seller profile within a transaction.
// Behavior:
// - If profile exists for userID: returns existing profile
// - If not exists: creates new profile with basic tier
// Atomic inside tx - uses INSERT ... ON CONFLICT (user_id) DO NOTHING for race protection.
func (r *SellerRepositoryImpl) EnsureProfileExistsTx(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
	storeName string,
) (*sellerEntity.SellerProfile, error) {
	return r.EnsureProfileExistsTxWithImage(ctx, tx, userID, storeName, nil)
}

// EnsureProfileExistsTxWithImage is the canonical variant that also persists the optional store image.
// If storeImageURL is nil or empty, the column remains NULL (placeholder contract).
func (r *SellerRepositoryImpl) EnsureProfileExistsTxWithImage(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
	storeName string,
	storeImageURL *string,
) (*sellerEntity.SellerProfile, error) {
	now := time.Now()
	var imageURL *string
	var imageUpdatedAt *time.Time
	if storeImageURL != nil && *storeImageURL != "" {
		imageURL = storeImageURL
		imageUpdatedAt = &now
	}
	newProfile := &sellerEntity.SellerProfile{
		ID:                  uuid.New(),
		UserID:              userID,
		StoreName:           storeName,
		StoreImageURL:       imageURL,
		StoreImageUpdatedAt: imageUpdatedAt,
		Tier:                sellerEntity.TierBasic,
		CreatedAt:           now,
		UpdatedAt:           now,
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO seller_profiles (
			id, user_id, store_name, store_image_url, store_image_updated_at,
			tier,
			created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (user_id) DO NOTHING
	`,
		newProfile.ID,
		newProfile.UserID,
		newProfile.StoreName,
		newProfile.StoreImageURL,
		newProfile.StoreImageUpdatedAt,
		newProfile.Tier,
		newProfile.CreatedAt,
		newProfile.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("insert seller profile failed: %w", err)
	}

	// Always fetch and return the profile (either the one we just inserted or existing)
	profile, err := r.GetByUserID(ctx, tx, userID)
	if err != nil {
		return nil, fmt.Errorf("get seller profile failed: %w", err)
	}

	if profile == nil {
		// This should never happen if the database is working correctly
		return nil, fmt.Errorf("profile not found after insert/fetch")
	}

	return profile, nil
}

// GetByIDForUpdate retrieves a seller profile by ID with row-level lock.
// Uses FOR UPDATE to prevent concurrent modifications.
func (r *SellerRepositoryImpl) GetByIDForUpdate(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
) (*sellerEntity.SellerProfile, error) {
	var userID uuid.UUID
	var storeName string
	var storeImageURL *string
	var storeImageUpdatedAt *time.Time
	var storeImageVersion int64
	var storeImageCleanupClaim *string
	var tier sellerEntity.Tier
	var createdAt, updatedAt time.Time

	err := tx.QueryRow(ctx, `
		SELECT user_id, store_name, store_image_url, store_image_updated_at,
		       store_image_version, store_image_cleanup_claim,
		       tier, created_at, updated_at
		FROM seller_profiles
		WHERE id = $1
		FOR UPDATE
	`, id).Scan(
		&userID,
		&storeName,
		&storeImageURL,
		&storeImageUpdatedAt,
		&storeImageVersion,
		&storeImageCleanupClaim,
		&tier,
		&createdAt,
		&updatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("get seller profile by id for update failed: %w", err)
	}

	return &sellerEntity.SellerProfile{
		ID:                     id,
		UserID:                 userID,
		StoreName:              storeName,
		StoreImageURL:          storeImageURL,
		StoreImageUpdatedAt:    storeImageUpdatedAt,
		StoreImageVersion:      storeImageVersion,
		StoreImageCleanupClaim: storeImageCleanupClaim,
		Tier:                   tier,
		CreatedAt:              createdAt,
		UpdatedAt:              updatedAt,
	}, nil
}

// UpdateTierTx updates the tier of a seller profile.
func (r *SellerRepositoryImpl) UpdateTierTx(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
	tier sellerEntity.Tier,
) error {
	_, err := tx.Exec(ctx, `
		UPDATE seller_profiles
		SET tier = $1, updated_at = NOW()
		WHERE id = $2
	`, tier, id)

	if err != nil {
		return fmt.Errorf("update seller tier failed: %w", err)
	}

	return nil
}

// UpdateSellerProfileTx atomically updates store_name and/or store_image_url.
//
// Nil pointer for storeImageURL means "no change" for that column;
// empty string means clear to NULL (photo removal).
//
// storeImageVersion is the expected optimistic-concurrency value. It is
// REQUIRED when storeImageURL is non-nil (photo change or removal). When
// storeImageURL is nil (name-only update) the version is not checked.
//
// The row is locked with FOR UPDATE, so concurrent PATCHes serialize.
// If the expected version does not match the current store_image_version,
// the update is rejected with ErrStaleStoreImageVersion (handler maps
// this to HTTP 409).
//
// If store_image_cleanup_claim is set and matches the requested key, the
// update is rejected with ErrStoreImageKeyClaimed (handler maps to 409).
//
// store_image_version is bumped atomically (same UPDATE) only when the
// image actually changes. Name-only updates leave the version untouched.
func (r *SellerRepositoryImpl) UpdateSellerProfileTx(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
	storeName *string,
	storeImageURL *string,
	expectedStoreImageVersion *int64,
) (*sellerEntity.SellerProfile, error) {
	existing, err := r.GetByUserIDForUpdate(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, fmt.Errorf("seller profile not found")
	}

	// Determine new values
	newStoreName := existing.StoreName
	if storeName != nil {
		trimmed := *storeName
		if trimmed == "" {
			return nil, fmt.Errorf("store_name is required")
		}
		newStoreName = trimmed
	}

	// storeImageURL semantics: nil=no change, ""=clear, valid URL=set
	var newImageURL *string = existing.StoreImageURL
	var newImageUpdatedAt *time.Time = existing.StoreImageUpdatedAt
	newImageVersion := existing.StoreImageVersion
	imageChanged := false
	if storeImageURL != nil {
		// Photo change or removal: expected version is REQUIRED.
		if expectedStoreImageVersion == nil {
			return nil, ErrStoreImageVersionRequired
		}
		// Optimistic concurrency: reject stale version.
		if *expectedStoreImageVersion != existing.StoreImageVersion {
			return nil, ErrStaleStoreImageVersion
		}
		// Reject activation of a key currently claimed for cleanup.
		if existing.StoreImageCleanupClaim != nil &&
			storeImageURL != nil && *storeImageURL != "" &&
			*existing.StoreImageCleanupClaim == *storeImageURL {
			return nil, ErrStoreImageKeyClaimed
		}

		if *storeImageURL == "" {
			if existing.StoreImageURL != nil {
				imageChanged = true
			}
			newImageURL = nil
		} else {
			if existing.StoreImageURL == nil || *existing.StoreImageURL != *storeImageURL {
				imageChanged = true
			}
			newImageURL = storeImageURL
		}
		if imageChanged {
			now := time.Now()
			newImageUpdatedAt = &now
			newImageVersion = existing.StoreImageVersion + 1
		}
	}
	// Validate image URL if being set
	if newImageURL != nil {
		if err := validateStoreImageURL(*newImageURL); err != nil {
			return nil, err
		}
	}
	// Only update if something changed
	if newStoreName == existing.StoreName && !imageChanged {
		return existing, nil
	}
	_, err = tx.Exec(ctx, `
		UPDATE seller_profiles
		SET store_name = $1, store_image_url = $2, store_image_updated_at = $3,
		    store_image_version = $4, updated_at = NOW()
		WHERE user_id = $5
	`, newStoreName, newImageURL, newImageUpdatedAt, newImageVersion, userID)
	if err != nil {
		return nil, fmt.Errorf("update seller profile failed: %w", err)
	}
	return r.GetByUserID(ctx, tx, userID)
}

func validateStoreImageURL(raw string) error {
	if raw == "" {
		return fmt.Errorf("store_image_url must be images/stores/{user_id}.jpg")
	}
	// Canonical persisted form is a raw storage key, not an absolute URL.
	if len(raw) >= 8 && (raw[:8] == "https://" || raw[:7] == "http://") {
		return fmt.Errorf("store_image_url must be images/stores/{user_id}.jpg (got absolute URL)")
	}
	if raw[:14] != "images/stores/" || raw[len(raw)-4:] != ".jpg" {
		return fmt.Errorf("store_image_url must be images/stores/{user_id}.jpg")
	}
	if containsDotDot(raw) {
		return fmt.Errorf("store_image_url must be images/stores/{user_id}.jpg")
	}
	return nil
}

func containsDotDot(s string) bool {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '.' && s[i+1] == '.' {
			return true
		}
	}
	return false
}

// storeImageCleanupClaimLease is how long a cleanup claim is honoured before
// it is considered abandoned. The worker's per-key processing is seconds, so
// a lease of one hour is far longer than any healthy in-flight claim while
// still making a crashed worker's claim recoverable within a single
// reconciliation interval (24h).
const storeImageCleanupClaimLease = "1 hour"

// ClaimStoreImageCleanup atomically claims a storage key for cleanup by the
// reconciliation worker. It sets store_image_cleanup_claim = key (and the
// lease timestamp) ONLY when the key is not the currently active
// store_image_url AND no LIVE claim is held. A claim whose lease is older
// than storeImageCleanupClaimLease — or that has no lease timestamp (legacy
// claim) — is considered abandoned (crashed worker) and is re-acquirable.
// Returns (true, nil) on success; (false, nil) when the key is active or a
// live claim is held.
func (r *SellerRepositoryImpl) ClaimStoreImageCleanup(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
	key string,
) (bool, error) {
	result, err := tx.Exec(ctx, `
		UPDATE seller_profiles
		SET store_image_cleanup_claim = $1, store_image_cleanup_claim_at = NOW()
		WHERE user_id = $2
		  AND (store_image_url IS NULL OR store_image_url != $1)
		  AND (
		    store_image_cleanup_claim IS NULL
		    OR store_image_cleanup_claim_at IS NULL
		    OR store_image_cleanup_claim_at < NOW() - $3::interval
		  )
	`, key, userID, storeImageCleanupClaimLease)
	if err != nil {
		return false, fmt.Errorf("claim store image cleanup failed: %w", err)
	}
	return result.RowsAffected() > 0, nil
}

// ReleaseStoreImageCleanup clears the cleanup claim (and its lease) if the
// claim currently equals the given key. Safe to call multiple times
// (idempotent).
func (r *SellerRepositoryImpl) ReleaseStoreImageCleanup(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
	key string,
) error {
	_, err := tx.Exec(ctx, `
		UPDATE seller_profiles
		SET store_image_cleanup_claim = NULL, store_image_cleanup_claim_at = NULL
		WHERE user_id = $1
		  AND store_image_cleanup_claim = $2
	`, userID, key)
	if err != nil {
		return fmt.Errorf("release store image cleanup failed: %w", err)
	}
	return nil
}

// GetAllActiveStoreImageKeys returns all non-NULL store_image_url values
// across all seller profiles, keyed by the storage key with the owning user
// ID as the value. Used by the reconciliation worker to build the set of
// active keys that must never be deleted.
func (r *SellerRepositoryImpl) GetAllActiveStoreImageKeys(
	ctx context.Context,
	tx db.Tx,
) (map[string]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT user_id, store_image_url
		FROM seller_profiles
		WHERE store_image_url IS NOT NULL
	`)
	if err != nil {
		return nil, fmt.Errorf("get all active store image keys failed: %w", err)
	}
	defer rows.Close()

	activeKeys := make(map[string]uuid.UUID)
	for rows.Next() {
		var userID uuid.UUID
		var storeImageURL string
		if err := rows.Scan(&userID, &storeImageURL); err != nil {
			return nil, fmt.Errorf("scan active store image key failed: %w", err)
		}
		activeKeys[storeImageURL] = userID
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active store image keys failed: %w", err)
	}
	return activeKeys, nil
}

// GetClaimedStoreImageKeys returns every non-NULL cleanup claim with its
// lease timestamp. Used by the reconciliation worker to recover claims left
// behind by a crashed pass.
func (r *SellerRepositoryImpl) GetClaimedStoreImageKeys(
	ctx context.Context,
	tx db.Tx,
) ([]sellerrepo.StoreImageClaim, error) {
	rows, err := tx.Query(ctx, `
		SELECT user_id, store_image_cleanup_claim, store_image_cleanup_claim_at
		FROM seller_profiles
		WHERE store_image_cleanup_claim IS NOT NULL
	`)
	if err != nil {
		return nil, fmt.Errorf("get claimed store image keys failed: %w", err)
	}
	defer rows.Close()

	var claims []sellerrepo.StoreImageClaim
	for rows.Next() {
		var userID uuid.UUID
		var key string
		var claimedAt *time.Time
		if err := rows.Scan(&userID, &key, &claimedAt); err != nil {
			return nil, fmt.Errorf("scan claimed store image key failed: %w", err)
		}
		claim := sellerrepo.StoreImageClaim{UserID: userID, Key: key}
		if claimedAt != nil {
			claim.ClaimedAt = *claimedAt
		}
		claims = append(claims, claim)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate claimed store image keys failed: %w", err)
	}
	return claims, nil
}
