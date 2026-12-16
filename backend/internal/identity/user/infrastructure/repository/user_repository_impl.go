package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/user/domain/entity"
	"github.com/hishumi/backend/internal/identity/user/repository"
	"github.com/hishumi/backend/internal/util"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// userRepositoryImpl implements UserRepository interface.
type userRepositoryImpl struct {
	db *db.DB
}

// NewUserRepository creates a new UserRepository.
func NewUserRepository(database *db.DB) repository.UserRepository {
	return &userRepositoryImpl{db: database}
}

// LocaleVersionConflictError is returned when an explicit locale CAS carries
// a stale expected version. It is a plain application error (never a 40001 /
// 40P01 serialization failure), so db.WithTx does NOT retry it — the caller
// re-reads the current values and retries once with the fresh version.
// The HTTP layer maps this to 409 LOCALE_CONFLICT.
type LocaleVersionConflictError struct {
	// CurrentLang is the persisted preferred_lang, or nil when no
	// preference is established.
	CurrentLang *string
	// CurrentVersion is the persisted locale_version.
	CurrentVersion int64
}

func (e *LocaleVersionConflictError) Error() string {
	return "preferred_lang version conflict"
}

// ============================================================================
// USER QUERIES
// ============================================================================

func (r *userRepositoryImpl) GetByID(ctx context.Context, tx db.Tx, userID uuid.UUID) (*entity.User, error) {
	var user entity.User
	var firebaseUID sql.NullString
	var phoneNumber sql.NullString
	var emailVerifiedAt, phoneVerifiedAt, deletedAt sql.NullTime
	query := `
		SELECT
			id, firebase_uid, email, phone_number,
			phone_verified, account_status,
			email_verified_at, phone_verified_at,
			created_at, updated_at, deleted_at
		FROM users
		WHERE id = $1 AND deleted_at IS NULL
	`
	err := tx.QueryRow(ctx, query, userID).Scan(
		&user.ID, &firebaseUID, &user.Email, &phoneNumber,
		&user.PhoneVerified, &user.AccountStatus,
		&emailVerifiedAt, &phoneVerifiedAt,
		&user.CreatedAt, &user.UpdatedAt, &deletedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get user by ID: %w", err)
	}
	// Convert sql.NullString to *string
	user.FirebaseUID = nullStringToPtr(firebaseUID)
	user.PhoneNumber = nullStringToPtr(phoneNumber)
	user.EmailVerifiedAt = nullTimeToPtr(emailVerifiedAt)
	user.EmailVerified = user.EmailVerifiedAt != nil
	user.PhoneVerifiedAt = nullTimeToPtr(phoneVerifiedAt)
	user.DeletedAt = nullTimeToPtr(deletedAt)
	return &user, nil
}

func (r *userRepositoryImpl) GetByIDForUpdate(ctx context.Context, tx db.Tx, userID uuid.UUID) (*entity.User, error) {
	var user entity.User
	var firebaseUID sql.NullString
	var phoneNumber sql.NullString
	var emailVerifiedAt, phoneVerifiedAt, deletedAt sql.NullTime
	query := `
		SELECT
			id, firebase_uid, email, phone_number,
			phone_verified, account_status,
			email_verified_at, phone_verified_at,
			created_at, updated_at, deleted_at
		FROM users
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE
	`
	err := tx.QueryRow(ctx, query, userID).Scan(
		&user.ID, &firebaseUID, &user.Email, &phoneNumber,
		&user.PhoneVerified, &user.AccountStatus,
		&emailVerifiedAt, &phoneVerifiedAt,
		&user.CreatedAt, &user.UpdatedAt, &deletedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get user by ID for update: %w", err)
	}
	user.FirebaseUID = nullStringToPtr(firebaseUID)
	user.PhoneNumber = nullStringToPtr(phoneNumber)
	user.EmailVerifiedAt = nullTimeToPtr(emailVerifiedAt)
	user.EmailVerified = user.EmailVerifiedAt != nil
	user.PhoneVerifiedAt = nullTimeToPtr(phoneVerifiedAt)
	user.DeletedAt = nullTimeToPtr(deletedAt)
	return &user, nil
}

func (r *userRepositoryImpl) GetByFirebaseUID(ctx context.Context, tx db.Tx, firebaseUID string) (*entity.User, error) {
	var user entity.User
	var boundUID sql.NullString
	var phoneNumber sql.NullString
	var emailVerifiedAt, phoneVerifiedAt, deletedAt sql.NullTime
	query := `
		SELECT
			id, firebase_uid, email, phone_number,
			phone_verified, account_status,
			email_verified_at, phone_verified_at,
			created_at, updated_at, deleted_at
		FROM users
		WHERE firebase_uid = $1 AND deleted_at IS NULL
	`
	err := tx.QueryRow(ctx, query, firebaseUID).Scan(
		&user.ID, &boundUID, &user.Email, &phoneNumber,
		&user.PhoneVerified, &user.AccountStatus,
		&emailVerifiedAt, &phoneVerifiedAt,
		&user.CreatedAt, &user.UpdatedAt, &deletedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get user by Firebase UID: %w", err)
	}
	user.FirebaseUID = nullStringToPtr(boundUID)
	user.PhoneNumber = nullStringToPtr(phoneNumber)
	user.EmailVerifiedAt = nullTimeToPtr(emailVerifiedAt)
	user.EmailVerified = user.EmailVerifiedAt != nil
	user.PhoneVerifiedAt = nullTimeToPtr(phoneVerifiedAt)
	user.DeletedAt = nullTimeToPtr(deletedAt)
	return &user, nil
}

func (r *userRepositoryImpl) GetByEmail(ctx context.Context, tx db.Tx, email string) (*entity.User, error) {
	var user entity.User
	var firebaseUID sql.NullString
	var phoneNumber sql.NullString
	var emailVerifiedAt, phoneVerifiedAt, deletedAt sql.NullTime
	query := `
		SELECT
			id, firebase_uid, email, phone_number,
			phone_verified, account_status,
			email_verified_at, phone_verified_at,
			created_at, updated_at, deleted_at
		FROM users
		WHERE LOWER(BTRIM(email)) = LOWER(BTRIM($1)) AND deleted_at IS NULL
		LIMIT 1
	`
	err := tx.QueryRow(ctx, query, email).Scan(
		&user.ID, &firebaseUID, &user.Email, &phoneNumber,
		&user.PhoneVerified, &user.AccountStatus,
		&emailVerifiedAt, &phoneVerifiedAt,
		&user.CreatedAt, &user.UpdatedAt, &deletedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get user by email: %w", err)
	}
	user.FirebaseUID = nullStringToPtr(firebaseUID)
	user.PhoneNumber = nullStringToPtr(phoneNumber)
	user.EmailVerifiedAt = nullTimeToPtr(emailVerifiedAt)
	user.EmailVerified = user.EmailVerifiedAt != nil
	user.PhoneVerifiedAt = nullTimeToPtr(phoneVerifiedAt)
	user.DeletedAt = nullTimeToPtr(deletedAt)
	return &user, nil
}

func (r *userRepositoryImpl) GetMultipleByIDs(ctx context.Context, tx db.Tx, userIDs []uuid.UUID) (map[uuid.UUID]*entity.User, error) {
	if len(userIDs) == 0 {
		return make(map[uuid.UUID]*entity.User), nil
	}

	query := `
		SELECT
			id, firebase_uid, email, phone_number,
			phone_verified, account_status,
			email_verified_at, phone_verified_at,
			created_at, updated_at, deleted_at
		FROM users
		WHERE id = ANY($1) AND deleted_at IS NULL
	`

	rows, err := tx.Query(ctx, query, userIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get multiple users: %w", err)
	}
	defer rows.Close()

	result := make(map[uuid.UUID]*entity.User)
	for rows.Next() {
		var user entity.User
		var firebaseUID sql.NullString
		var phoneNumber sql.NullString
		var emailVerifiedAt, phoneVerifiedAt, deletedAt sql.NullTime
		err := rows.Scan(
			&user.ID, &firebaseUID, &user.Email, &phoneNumber,
			&user.PhoneVerified, &user.AccountStatus,
			&emailVerifiedAt, &phoneVerifiedAt,
			&user.CreatedAt, &user.UpdatedAt, &deletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan user: %w", err)
		}
		user.FirebaseUID = nullStringToPtr(firebaseUID)
		user.PhoneNumber = nullStringToPtr(phoneNumber)
		user.EmailVerifiedAt = nullTimeToPtr(emailVerifiedAt)
		user.EmailVerified = user.EmailVerifiedAt != nil
		user.PhoneVerifiedAt = nullTimeToPtr(phoneVerifiedAt)
		user.DeletedAt = nullTimeToPtr(deletedAt)
		result[user.ID] = &user
	}

	return result, nil
}

// ============================================================================
// USER PROFILE QUERIES
// ============================================================================

func (r *userRepositoryImpl) GetProfileByID(ctx context.Context, tx db.Tx, userID uuid.UUID) (*entity.UserProfile, error) {
	var profile entity.UserProfile

	var username, bio, avatarURL, coverPhotoURL, city, province, preferredLang sql.NullString
	var isVerified sql.NullBool
	var followersCount, followingCount sql.NullInt64
	var localeVersion int64
	var createdAt, updatedAt sql.NullTime
	var socialMediaRaw json.RawMessage

	query := `
		SELECT
			user_id, username, bio, avatar_url, cover_photo_url,
			city, province, preferred_lang, locale_version, is_verified,
			COALESCE((
				SELECT COUNT(*)
				FROM user_follows uf
				WHERE uf.following_id = user_profiles.user_id
			), 0) AS followers_count,
			COALESCE((
				SELECT COUNT(*)
				FROM user_follows uf
				WHERE uf.follower_id = user_profiles.user_id
			), 0) AS following_count,
			created_at, updated_at,
			COALESCE(social_media, '{}'::jsonb)
		FROM user_profiles
		WHERE user_id = $1
	`

	err := tx.QueryRow(ctx, query, userID).Scan(
		&profile.UserID,
		&username,
		&bio,
		&avatarURL,
		&coverPhotoURL,
		&city,
		&province,
		&preferredLang,
		&localeVersion,
		&isVerified,
		&followersCount,
		&followingCount,
		&createdAt,
		&updatedAt,
		&socialMediaRaw,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get profile by ID: %w", err)
	}

	profile.ID = userID
	profile.Username = nullStringToPtr(username)
	profile.Bio = nullStringToPtr(bio)
	profile.AvatarURL = nullStringToPtr(avatarURL)
	profile.CoverPhotoURL = nullStringToPtr(coverPhotoURL)
	profile.City = nullStringToPtr(city)
	profile.Province = nullStringToPtr(province)
	profile.PreferredLang = nullStringToPtr(preferredLang)
	profile.LocaleVersion = localeVersion
	profile.IsVerified = isVerified.Bool
	profile.FollowersCount = int(followersCount.Int64)
	profile.FollowingCount = int(followingCount.Int64)
	profile.CreatedAt = createdAt.Time
	profile.UpdatedAt = updatedAt.Time
	profile.SocialMedia = decodeSocialMedia(socialMediaRaw)

	return &profile, nil
}

// decodeSocialMedia unmarshals the user_profiles.social_media jsonb value into
// a map, tolerating NULL/empty/invalid values as "no social handles".
func decodeSocialMedia(raw []byte) map[string]interface{} {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil || len(m) == 0 {
		return nil
	}
	return m
}

func (r *userRepositoryImpl) GetPublicInfo(ctx context.Context, tx db.Tx, userID uuid.UUID, isOwnProfile bool) (*entity.UserPublicInfo, error) {
	var info entity.UserPublicInfo

	// PRIVACY: public-facing identity MUST mirror username only.
	// p.full_name is KYC/private data and MUST NOT be projected to any
	// public viewer surface (/users/{id} and any consumer of GetPublicInfo).
	//
	// E5.1 — u.account_status + (u.deleted_at IS NOT NULL) are projected so
	// the application layer can coarsen via viewercontext.CoarsenLifecycle
	// at the single canonical mapping site. is_deleted always scans as
	// false under the current WHERE u.deleted_at IS NULL filter; the
	// projection is preserved for forward-compat with a later batch that
	// may relax the filter (out of scope for E5.1). Raw account_status
	// values do not leave the service boundary — only the coarsened
	// public lifecycle string is emitted on the wire.
	query := `
		SELECT
			u.id,
			COALESCE(p.username, ''),
			p.bio,
			p.avatar_url,
			p.cover_photo_url,
			(u.email_verified_at IS NOT NULL),
			EXTRACT(EPOCH FROM u.created_at) AS created_at_epoch,
			u.account_status,
			(u.deleted_at IS NOT NULL) AS is_deleted,
			COALESCE(p.social_media, '{}'::jsonb)
		FROM users u
		LEFT JOIN user_profiles p ON u.id = p.user_id
		WHERE u.id = $1 AND u.deleted_at IS NULL
	`
	var socialMediaRaw json.RawMessage
	err := tx.QueryRow(ctx, query, userID).Scan(
		&info.UserID,
		&info.Username,
		&info.Bio,
		&info.AvatarURL,
		&info.CoverPhotoURL,
		&info.IsEmailVerified,
		&info.CreatedAt,
		&info.AccountStatus,
		&info.IsDeleted,
		&socialMediaRaw,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get public user info: %w", err)
	}

	// Get follower/following counts from derived queries
	followersCount, err := r.GetFollowersCount(ctx, tx, userID)
	if err == nil {
		info.FollowersCount = followersCount
	}
	followingCount, err := r.GetFollowingCount(ctx, tx, userID)
	if err == nil {
		info.FollowingCount = followingCount
	}

	// Optional social media handles (presence = visible).
	info.SocialMedia = decodeSocialMedia(socialMediaRaw)

	// Get user roles (public info)
	roles, err := r.GetRoles(ctx, tx, userID)
	if err == nil {
		info.Roles = roles
	}

	// NOTE: Seller state should be retrieved from seller domain (SellerRepository)
	// This repository only handles identity + profile
	//
	// ⚠️ ROLE IS NON-AUTHORITATIVE FOR SELLER OPERATIONS ⚠️
	// This field is for UI/display purposes only.
	// For authoritative seller capability checks, use:
	// - RoleChecker.HasActiveSellerCapability() (subscription-based)
	// - SellerRepository for profile existence
	info.IsSeller = false

	return &info, nil
}

func (r *userRepositoryImpl) GetPublicInfoMultiple(ctx context.Context, tx db.Tx, userIDs []uuid.UUID) (map[uuid.UUID]*entity.UserPublicInfo, error) {
	if len(userIDs) == 0 {
		return make(map[uuid.UUID]*entity.UserPublicInfo), nil
	}

	// Batch parity with GetPublicInfo: same lifecycle source, same redaction.
	// E5.1 — project raw lifecycle truth so service can coarsen consistently.
	// Slot-persistence preserved (no u.deleted_at IS NULL filter) so removed identities surface as Lifecycle="removed" rather than disappearing.
	query := `
		SELECT
			u.id,
			COALESCE(p.username, '') as username,
			p.avatar_url,
			u.account_status,
			(u.deleted_at IS NOT NULL) AS is_deleted
		FROM users u
		LEFT JOIN user_profiles p ON u.id = p.user_id
		WHERE u.id = ANY($1)
	`

	rows, err := tx.Query(ctx, query, userIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get public info for multiple users: %w", err)
	}
	defer rows.Close()

	result := make(map[uuid.UUID]*entity.UserPublicInfo)
	for rows.Next() {
		var info entity.UserPublicInfo
		var username sql.NullString
		var avatarURL sql.NullString
		var accountStatus string
		var isDeleted bool
		err := rows.Scan(&info.UserID, &username, &avatarURL, &accountStatus, &isDeleted)
		if err != nil {
			continue
		}

		info.Username = username.String
		if avatarURL.Valid && avatarURL.String != "" {
			s := avatarURL.String
			info.AvatarURL = &s
		}
		info.AccountStatus = accountStatus
		info.IsDeleted = isDeleted

		// Lifecycle redaction parity with single: unavailable/removed suppress avatar.
		// Username redaction is handled at service/card layer (blank yields empty username, never a synthetic), but avatar must not leak.
		// We keep Username as-is here; service/publiccard will coarsen and suppress as needed. For minimal parity, suppress avatar when not active.
		// To avoid importing viewercontext at repository layer, use inline coarsen: active only when account_status='active' and not deleted.
		isActive := accountStatus == "active" && !isDeleted
		// Note: suspended/banned also become unavailable (same as single's CoarsenLifecycle).
		if !isActive {
			info.AvatarURL = nil
		}

		result[info.UserID] = &info
	}

	return result, nil
}

func (r *userRepositoryImpl) GetMyProfile(ctx context.Context, tx db.Tx, userID uuid.UUID) (*entity.MyProfileResponse, error) {
	// Get user
	user, err := r.GetByID(ctx, tx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return nil, fmt.Errorf("user not found")
	}

	// Get profile
	profile, err := r.GetProfileByID(ctx, tx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get profile: %w", err)
	}

	// Get roles
	roles, err := r.GetRoles(ctx, tx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get roles: %w", err)
	}

	return &entity.MyProfileResponse{
		User:    user,
		Profile: profile,
		Roles:   roles,
	}, nil
}

// ============================================================================
// USER MUTATIONS
// ============================================================================

func (r *userRepositoryImpl) Create(ctx context.Context, tx db.Tx, user *entity.User) error {
	// Normalize email before database write
	normalizedEmail := util.NormalizeEmail(user.Email)
	if normalizedEmail != nil {
		user.Email = normalizedEmail
	} else {
		user.Email = nil
	}

	query := `
		INSERT INTO users (
			id, firebase_uid, email, phone_number,
			phone_verified, account_status,
			email_verified_at, phone_verified_at,
			created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, NOW(), NOW()
		)
		ON CONFLICT (firebase_uid) DO NOTHING
	`
	_, err := tx.Exec(ctx, query,
		user.ID, user.FirebaseUID, user.Email, user.PhoneNumber,
		user.PhoneVerified, user.AccountStatus,
		user.EmailVerifiedAt, user.PhoneVerifiedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create user: %w", err)
	}
	return nil
}

func (r *userRepositoryImpl) Update(ctx context.Context, tx db.Tx, user *entity.User) error {
	// Normalize email before database write
	normalizedEmail := util.NormalizeEmail(user.Email)
	if normalizedEmail != nil {
		user.Email = normalizedEmail
	} else {
		user.Email = nil
	}

	query := `
		UPDATE users
		SET
			email = $2,
			phone_number = $3,
			phone_verified = $4,
			account_status = $5,
			email_verified_at = $6,
			phone_verified_at = $7,
			updated_at = NOW()
		WHERE id = $1
	`
	_, err := tx.Exec(ctx, query,
		user.ID, user.Email, user.PhoneNumber,
		user.PhoneVerified, user.AccountStatus,
		user.EmailVerifiedAt, user.PhoneVerifiedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}
	return nil
}

func (r *userRepositoryImpl) SoftDeleteUser(ctx context.Context, tx db.Tx, userID uuid.UUID) (alreadyDeleted bool, err error) {
	query := `UPDATE users SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`
	tag, err := tx.Exec(ctx, query, userID)
	if err != nil {
		return false, fmt.Errorf("failed to soft-delete user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return true, nil
	}
	return false, nil
}

func (r *userRepositoryImpl) UpdateProfile(ctx context.Context, tx db.Tx, userID uuid.UUID, input *entity.UpdateProfileInput) (*entity.UserProfile, error) {
	// Build update query dynamically based on provided fields
	updateFields := []string{}
	updateValues := []interface{}{}
	argCount := 1

	if input.Bio != nil {
		updateFields = append(updateFields, fmt.Sprintf("bio = $%d", argCount))
		updateValues = append(updateValues, *input.Bio)
		argCount++
	}
	if input.City != nil {
		updateFields = append(updateFields, fmt.Sprintf("city = $%d", argCount))
		updateValues = append(updateValues, *input.City)
		argCount++
	}
	if input.Province != nil {
		updateFields = append(updateFields, fmt.Sprintf("province = $%d", argCount))
		updateValues = append(updateValues, *input.Province)
		argCount++
	}
	if input.AvatarURL != nil {
		updateFields = append(updateFields, fmt.Sprintf("avatar_url = $%d", argCount))
		updateValues = append(updateValues, *input.AvatarURL)
		argCount++
	}
	if input.CoverPhotoURL != nil {
		updateFields = append(updateFields, fmt.Sprintf("cover_photo_url = $%d", argCount))
		// Empty string is the canonical "clear the cover" signal → store NULL.
		updateValues = append(updateValues, nullableStringValue(input.CoverPhotoURL))
		argCount++
	}
	if input.Username != nil {
		updateFields = append(updateFields, fmt.Sprintf("username = $%d", argCount))
		updateValues = append(updateValues, *input.Username)
		argCount++
	}
	if input.Gender != nil {
		updateFields = append(updateFields, fmt.Sprintf("gender = $%d", argCount))
		updateValues = append(updateValues, *input.Gender)
		argCount++
	}
	if input.SocialMedia != nil {
		raw, err := json.Marshal(input.SocialMedia.ToMap())
		if err != nil {
			return nil, fmt.Errorf("marshal social media: %w", err)
		}
		updateFields = append(updateFields, fmt.Sprintf("social_media = $%d::jsonb", argCount))
		updateValues = append(updateValues, string(raw))
		argCount++
	}

	if len(updateFields) == 0 {
		return nil, fmt.Errorf("no fields to update")
	}

	// Add updated_at and user_id
	updateFields = append(updateFields, fmt.Sprintf("updated_at = NOW()"))
	updateValues = append(updateValues, userID)

	query := fmt.Sprintf(`
		UPDATE user_profiles
		SET %s
		WHERE user_id = $%d
		RETURNING id, username, bio, avatar_url, cover_photo_url, city, province, preferred_lang
	`, joinFields(updateFields), argCount)

	var profileID uuid.UUID
	var username, bio, avatarURL, coverPhotoURL, city, province, preferredLang sql.NullString
	err := tx.QueryRow(ctx, query, updateValues...).Scan(
		&profileID, &username, &bio, &avatarURL, &coverPhotoURL, &city, &province, &preferredLang,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			// Profile doesn't exist, create it
			return r.createProfileFromUpdate(ctx, tx, userID, input)
		}
		return nil, fmt.Errorf("failed to update profile: %w", err)
	}

	// Return updated profile
	return &entity.UserProfile{
		ID:            profileID,
		UserID:        userID,
		Username:      nullStringToPtr(username),
		Bio:           nullStringToPtr(bio),
		AvatarURL:     nullStringToPtr(avatarURL),
		CoverPhotoURL: nullStringToPtr(coverPhotoURL),
		City:          nullStringToPtr(city),
		Province:      nullStringToPtr(province),
		PreferredLang: nullStringToPtr(preferredLang),
	}, nil
}

func (r *userRepositoryImpl) createProfileFromUpdate(ctx context.Context, tx db.Tx, userID uuid.UUID, input *entity.UpdateProfileInput) (*entity.UserProfile, error) {
	// Concurrent creation safety: two writers racing to create the same
	// profile row (e.g. an explicit PATCH whose UPDATE found no row, versus
	// an initial locale sync) serialize on the unique (user_id) index. The
	// loser falls into DO UPDATE, which applies exactly the provided
	// fields — so an explicit update always lands its own fields, while a
	// racing initial sync still preserves an established value through its
	// own conditional statement. Only (user_id) is arbitrated: any other
	// unique violation (e.g. username) still fails loudly.
	cols := []string{"user_id"}
	placeholders := []string{"$1"}
	values := []interface{}{userID}
	setClauses := []string{}
	argCount := 2

	// addColumn includes an explicitly provided field in both the INSERT and
	// the DO UPDATE branches. Absent fields are omitted entirely: they stay
	// NULL on insert and are never touched on conflict.
	addColumn := func(name string, value interface{}, cast string) {
		cols = append(cols, name)
		placeholders = append(placeholders, fmt.Sprintf("$%d%s", argCount, cast))
		values = append(values, value)
		setClauses = append(setClauses, fmt.Sprintf("%s = $%d%s", name, argCount, cast))
		argCount++
	}

	if input.Bio != nil {
		addColumn("bio", nullableStringValue(input.Bio), "")
	}
	if input.City != nil {
		addColumn("city", nullableStringValue(input.City), "")
	}
	if input.Province != nil {
		addColumn("province", nullableStringValue(input.Province), "")
	}
	if input.AvatarURL != nil {
		addColumn("avatar_url", nullableStringValue(input.AvatarURL), "")
	}
	if input.CoverPhotoURL != nil {
		addColumn("cover_photo_url", nullableStringValue(input.CoverPhotoURL), "")
	}
	if input.Username != nil {
		addColumn("username", nullableStringValue(input.Username), "")
	}
	if input.Gender != nil {
		addColumn("gender", nullableStringValue(input.Gender), "")
	}
	if input.SocialMedia != nil {
		raw, err := json.Marshal(input.SocialMedia.ToMap())
		if err != nil {
			return nil, fmt.Errorf("marshal social media: %w", err)
		}
		addColumn("social_media", string(raw), "::jsonb")
	}

	insertQuery := fmt.Sprintf(`
		INSERT INTO user_profiles (%s, created_at, updated_at)
		VALUES (%s, NOW(), NOW())
		ON CONFLICT (user_id) DO UPDATE SET %s, updated_at = NOW()
		RETURNING id, username, bio, avatar_url, cover_photo_url, city, province, preferred_lang
	`, joinFields(cols), joinFields(placeholders), joinFields(setClauses))

	var profileID uuid.UUID
	var username, bio, avatarURL, coverPhotoURL, city, province, preferredLang sql.NullString

	err := tx.QueryRow(ctx, insertQuery, values...).Scan(&profileID, &username, &bio, &avatarURL, &coverPhotoURL, &city, &province, &preferredLang)

	if err != nil {
		return nil, fmt.Errorf("failed to create profile: %w", err)
	}

	return &entity.UserProfile{
		ID:            profileID,
		UserID:        userID,
		Username:      nullStringToPtr(username),
		Bio:           nullStringToPtr(bio),
		AvatarURL:     nullStringToPtr(avatarURL),
		CoverPhotoURL: nullStringToPtr(coverPhotoURL),
		City:          nullStringToPtr(city),
		Province:      nullStringToPtr(province),
		PreferredLang: nullStringToPtr(preferredLang),
	}, nil
}

// SyncPreferredLangIfNull atomically establishes the account locale ONLY when
// user_profiles.preferred_lang is still NULL — the initial-sync semantic.
//
// One conditional statement covers all three states, so concurrent syncs
// serialize on the unique (user_id) index and the row lock instead of racing:
//   - no profile row      → INSERT with the new preference at version 1;
//   - NULL preference     → UPDATE the preference and bump version by one
//     (and only then bump updated_at);
//   - established value   → no-op: value, version and updated_at untouched.
//
// It never reads-then-writes and never overwrites an established preference.
// lang must already be normalized (entity.NormalizePreferredLocale); the
// database stores the canonical lowercase value verbatim. Returns the
// effective persisted preference.
func (r *userRepositoryImpl) SyncPreferredLangIfNull(ctx context.Context, tx db.Tx, userID uuid.UUID, lang string) (string, error) {
	const query = `
		INSERT INTO user_profiles (user_id, preferred_lang, locale_version, created_at, updated_at)
		VALUES ($1, $2, 1, NOW(), NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			preferred_lang = COALESCE(user_profiles.preferred_lang, EXCLUDED.preferred_lang),
			locale_version = user_profiles.locale_version + CASE
				WHEN user_profiles.preferred_lang IS NULL THEN 1
				ELSE 0
			END,
			updated_at = CASE
				WHEN user_profiles.preferred_lang IS NULL THEN NOW()
				ELSE user_profiles.updated_at
			END
		RETURNING preferred_lang
	`

	var effective sql.NullString
	if err := tx.QueryRow(ctx, query, userID, lang).Scan(&effective); err != nil {
		return "", fmt.Errorf("failed to sync preferred language: %w", err)
	}
	if !effective.Valid || effective.String == "" {
		return "", fmt.Errorf("failed to sync preferred language: no effective value")
	}
	return effective.String, nil
}

// UpdatePreferredLangCAS is the explicit-change Compare-And-Swap writer for
// the account locale. lang must already be normalized (see
// entity.NormalizePreferredLocale).
//
// A missing profile row is equivalent to the baseline (NULL, version 0):
// expected 0 creates the row at version 1, any other expected version
// conflicts without writing. An existing row is locked with FOR UPDATE, so
// the expected-version check and the write below it are atomic within the
// transaction; a mismatch returns *LocaleVersionConflictError carrying the
// current values. The version is bumped by exactly one only when the
// language actually changes; a same-value write succeeds without a bump.
//
// An insert that loses a concurrent insert race (unique violation) is
// absorbed via ON CONFLICT DO NOTHING plus a single locked re-read — it
// never surfaces as an error and never overwrites the winner.
func (r *userRepositoryImpl) UpdatePreferredLangCAS(ctx context.Context, tx db.Tx, userID uuid.UUID, lang string, expectedVersion int64) (string, int64, error) {
	const lockQuery = `
		SELECT preferred_lang, locale_version
		FROM user_profiles
		WHERE user_id = $1
		FOR UPDATE
	`

	var currentLang sql.NullString
	var currentVersion int64
	err := tx.QueryRow(ctx, lockQuery, userID).Scan(&currentLang, &currentVersion)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", 0, fmt.Errorf("failed to lock profile for locale CAS: %w", err)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		// No row: the baseline is (NULL, 0). Anything but expected 0 is
		// stale by definition — conflict without writing anything.
		if expectedVersion != 0 {
			return "", 0, &LocaleVersionConflictError{CurrentLang: nil, CurrentVersion: 0}
		}
		var insLang sql.NullString
		var insVersion int64
		insErr := tx.QueryRow(ctx, `
			INSERT INTO user_profiles (user_id, preferred_lang, locale_version, created_at, updated_at)
			VALUES ($1, $2, 1, NOW(), NOW())
			ON CONFLICT (user_id) DO NOTHING
			RETURNING preferred_lang, locale_version
		`, userID, lang).Scan(&insLang, &insVersion)
		if insErr != nil && !errors.Is(insErr, pgx.ErrNoRows) {
			return "", 0, fmt.Errorf("failed to insert profile for locale CAS: %w", insErr)
		}
		if insErr == nil {
			return insLang.String, insVersion, nil
		}
		// Lost the insert race: re-read once under lock. The winner has
		// committed by now (the speculative insert waited for it), so this
		// read observes the true current values.
		err = tx.QueryRow(ctx, lockQuery, userID).Scan(&currentLang, &currentVersion)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", 0, fmt.Errorf("user profile missing after insert conflict")
			}
			return "", 0, fmt.Errorf("failed to re-read profile for locale CAS: %w", err)
		}
		if currentVersion != expectedVersion {
			return "", 0, &LocaleVersionConflictError{
				CurrentLang:    nullStringToPtr(currentLang),
				CurrentVersion: currentVersion,
			}
		}
		// Falls through to the update below: the winning row carries the
		// baseline version the caller expected.
	}

	if currentVersion != expectedVersion {
		return "", 0, &LocaleVersionConflictError{
			CurrentLang:    nullStringToPtr(currentLang),
			CurrentVersion: currentVersion,
		}
	}

	changed := !currentLang.Valid || currentLang.String != lang
	newVersion := currentVersion
	if changed {
		newVersion = currentVersion + 1
	}
	var outLang sql.NullString
	var outVersion int64
	updErr := tx.QueryRow(ctx, `
		UPDATE user_profiles
		SET preferred_lang = $1,
			locale_version = $2,
			updated_at = CASE WHEN $3 THEN NOW() ELSE updated_at END
		WHERE user_id = $4
		RETURNING preferred_lang, locale_version
	`, lang, newVersion, changed, userID).Scan(&outLang, &outVersion)
	if updErr != nil {
		return "", 0, fmt.Errorf("failed to update locale with CAS: %w", updErr)
	}
	return outLang.String, outVersion, nil
}

// ============================================================================
// ROLE QUERIES
// ============================================================================

func (r *userRepositoryImpl) GetRoles(ctx context.Context, tx db.Tx, userID uuid.UUID) ([]string, error) {
	// FIXED: Query role from users table, not user_roles table
	// The users table has a 'role' column that stores the user's role
	var role string
	query := `SELECT role FROM users WHERE id = $1`
	err := tx.QueryRow(ctx, query, userID).Scan(&role)
	if err != nil {
		return nil, fmt.Errorf("failed to get role: %w", err)
	}

	// Return role as a slice for compatibility with existing code
	return []string{role}, nil
}

func (r *userRepositoryImpl) HasRole(ctx context.Context, tx db.Tx, userID uuid.UUID, role string) (bool, error) {
	// FIXED: Query role from users table, not user_roles table
	var userRole string
	query := `SELECT role FROM users WHERE id = $1`
	err := tx.QueryRow(ctx, query, userID).Scan(&userRole)
	if err != nil {
		return false, fmt.Errorf("failed to check role: %w", err)
	}
	return userRole == role, nil
}

// ============================================================================
// FOLLOW COUNT OPERATIONS (Derived from user_follows)
// ============================================================================

func (r *userRepositoryImpl) GetFollowersCount(ctx context.Context, tx db.Tx, userID uuid.UUID) (int, error) {
	var count int
	query := `SELECT COUNT(*) FROM user_follows WHERE following_id = $1`
	err := tx.QueryRow(ctx, query, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to get followers count: %w", err)
	}
	return count, nil
}

func (r *userRepositoryImpl) GetFollowingCount(ctx context.Context, tx db.Tx, userID uuid.UUID) (int, error) {
	var count int
	query := `SELECT COUNT(*) FROM user_follows WHERE follower_id = $1`
	err := tx.QueryRow(ctx, query, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to get following count: %w", err)
	}
	return count, nil
}

// ============================================================================
// USERNAME OPERATIONS
// ============================================================================

func (r *userRepositoryImpl) GetUsername(ctx context.Context, tx db.Tx, userID uuid.UUID) (string, error) {
	var username sql.NullString
	err := tx.QueryRow(ctx, `
		SELECT username FROM user_profiles WHERE user_id = $1
	`, userID).Scan(&username)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", nil
		}
		return "", fmt.Errorf("failed to get username: %w", err)
	}
	return username.String, nil
}

func (r *userRepositoryImpl) IsUsernameTaken(ctx context.Context, tx db.Tx, username string, excludeUserID uuid.UUID) (bool, error) {
	var existingUserID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT user_id FROM user_profiles WHERE LOWER(username) = $1
	`, username).Scan(&existingUserID)
	if err == nil {
		// Username exists, but check if it's the same user (for updates)
		if existingUserID != excludeUserID {
			return true, nil
		}
	}
	if err != nil && err != pgx.ErrNoRows {
		return false, fmt.Errorf("failed to check username: %w", err)
	}
	return false, nil
}

// ============================================================================
// HELPERS
// ============================================================================

func joinFields(fields []string) string {
	result := ""
	for i, f := range fields {
		if i > 0 {
			result += ", "
		}
		result += f
	}
	return result
}

func nullStringToPtr(ns sql.NullString) *string {
	if ns.Valid {
		return &ns.String
	}
	return nil
}

func nullTimeToPtr(nt sql.NullTime) *time.Time {
	if nt.Valid {
		return &nt.Time
	}
	return nil
}

func nullStringPtr(ns sql.NullString) *string {
	if ns.Valid {
		return &ns.String
	}
	return nil
}

// nullableStringValue maps a pointer to a bindable value: nil for empty
// (clear → SQL NULL) or the string itself. Used for optional text columns
// where an explicit "" means "clear this field".
func nullableStringValue(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

// sqlToNullString maps a pointer to a SQL nullable string. An empty-string
// pointer maps to NULL: an explicit "" is the canonical "clear this field"
// signal for optional text columns (avatar_url, cover_photo_url, bio, ...),
// so the persisted value is a true NULL rather than an empty string.
func sqlToNullString(s *string) sql.NullString {
	if s == nil || *s == "" {
		return sql.NullString{Valid: false}
	}
	return sql.NullString{String: *s, Valid: true}
}
