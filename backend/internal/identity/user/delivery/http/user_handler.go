package http

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	userApp "github.com/hishumi/backend/internal/identity/user/application"
	userEntity "github.com/hishumi/backend/internal/identity/user/domain/entity"
	userRepo "github.com/hishumi/backend/internal/identity/user/infrastructure/repository"
	identityusername "github.com/hishumi/backend/internal/identity/username"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/pkg/blockcheck"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// UserHandler handles user profile endpoints
// CONTRACT V1: Public profile endpoints that return honest user data
type UserHandler struct {
	userProfileService *userApp.UserProfileService
	db                 *db.DB
	log                *zap.Logger
}

type updateProfileRequest struct {
	Username      *string `json:"username"`
	Bio           *string `json:"bio"`
	AvatarURL     *string `json:"avatar_url"`
	CoverPhotoURL *string `json:"cover_photo_url"`
	PhoneNumber   *string `json:"phone_number"`

	// PreferredLang is an explicit account-locale change ("id" or "en").
	// Presence of the field is the change authority: nil means "no locale
	// change", so unrelated profile updates never touch preferred_lang.
	// When present, ExpectedLocaleVersion is REQUIRED and must equal the
	// current locale_version (see GET /users/me); a missing or stale token
	// is rejected with 409 LOCALE_CONFLICT. The locale write always goes
	// through UpdatePreferredLangCAS, never through the generic profile
	// update path.
	PreferredLang *string `json:"preferred_lang"`
	// ExpectedLocaleVersion is the optimistic-concurrency token for
	// preferred_lang changes. Must equal the current locale_version when
	// PreferredLang is provided. Ignored for locale-less updates.
	ExpectedLocaleVersion *int64 `json:"expected_locale_version"`

	// Optional social media handles. Empty string clears the handle; presence
	// of a value is the visibility authority (no separate toggle).
	InstagramHandle *string `json:"instagram_handle"`
	FacebookHandle  *string `json:"facebook_handle"`
	TiktokHandle    *string `json:"tiktok_handle"`
	TwitterHandle   *string `json:"twitter_handle"`
}

type profileUpdateError struct {
	status  int
	code    string
	message string
}

type verificationRefreshResponse struct {
	PhoneVerified   bool       `json:"phone_verified"`
	PhoneNumber     *string    `json:"phone_number"`
	PhoneVerifiedAt *time.Time `json:"phone_verified_at,omitempty"`
	EmailVerified   bool       `json:"email_verified"`
	EmailVerifiedAt *time.Time `json:"email_verified_at,omitempty"`
}

func (e *profileUpdateError) Error() string {
	return e.message
}

// NewUserHandler creates a new UserHandler
func NewUserHandler(userProfileService *userApp.UserProfileService, database *db.DB, log *zap.Logger) *UserHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &UserHandler{
		userProfileService: userProfileService,
		db:                 database,
		log:                log,
	}
}

// GetPublicUser handles GET /api/v1/users/:id
func (h *UserHandler) GetPublicUser(c *gin.Context) {
	ctx := c.Request.Context()

	targetUserID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	userIDVal, exists := c.Get("user_id")
	var isOwnProfile bool
	var requestingUserID uuid.UUID
	if exists {
		requestingUserID, _ = userIDVal.(uuid.UUID)
		isOwnProfile = requestingUserID == targetUserID
	}

	// Block enforcement: hide profile from blocked user's viewer
	if !isOwnProfile && requestingUserID != uuid.Nil {
		var blocked bool
		_ = h.db.WithTx(ctx, func(tx db.Tx) error {
			var err error
			blocked, err = blockcheck.IsBidirectionallyBlocked(ctx, tx, requestingUserID, targetUserID)
			return err
		})
		if blocked {
			response.NotFound(c, "User not found")
			return
		}
	}

	resp, err := h.userProfileService.GetPublicProfile(ctx, targetUserID, isOwnProfile)
	if err != nil {
		// Unknown id and undisplayable (soft-deleted) account are one and the
		// same to the caller: a single generic, non-leaking 404. Genuine
		// repository/infrastructure failures stay 5xx.
		if errors.Is(err, userApp.ErrPublicProfileNotFound) {
			response.NotFound(c, "User not found")
			return
		}
		h.log.Error("Failed to get public user profile",
			zap.String("user_id", targetUserID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve user profile")
		return
	}

	response.Success(c, resp)
}

// GetMyProfile handles GET /api/v1/users/me
func (h *UserHandler) GetMyProfile(c *gin.Context) {
	ctx := c.Request.Context()

	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	resp, err := h.userProfileService.GetMyProfile(ctx, userID)
	if err != nil {
		h.log.Error("Failed to get user profile",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve user profile")
		return
	}

	response.Success(c, resp)
}

// UpdateMyProfile handles PATCH /api/v1/users/me/profile.
func (h *UserHandler) UpdateMyProfile(c *gin.Context) {
	ctx := c.Request.Context()

	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req updateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, fmt.Sprintf("Invalid request: %v", err))
		return
	}

	repo := userRepo.NewUserRepository(h.db)
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		currentProfile, err := repo.GetProfileByID(ctx, tx, userID)
		if err != nil {
			return err
		}

		currentUsername := currentUsernameValue(currentProfile)
		if !hasProfileUpdateFields(req) {
			if currentUsername == "" {
				return &profileUpdateError{
					status:  http.StatusBadRequest,
					code:    "USERNAME_REQUIRED",
					message: "Username is required to complete profile",
				}
			}
			return nil
		}

		input := &userEntity.UpdateProfileInput{}
		if req.Username != nil {
			normalizedUsername := identityusername.Normalize(*req.Username)
			if err := identityusername.ValidateFormat(normalizedUsername); err != nil {
				return &profileUpdateError{
					status:  http.StatusBadRequest,
					code:    "USERNAME_INVALID_FORMAT",
					message: err.Error(),
				}
			}
			if identityusername.IsReserved(normalizedUsername) {
				return &profileUpdateError{
					status:  http.StatusBadRequest,
					code:    "USERNAME_RESERVED",
					message: "This username is reserved and cannot be used",
				}
			}
			// Username is immutable after first establishment: once set, it can
			// never be changed through this endpoint (or any other path — there
			// is no rename capability anywhere in the codebase). This is a
			// deliberate safety property, not a missing feature: renaming would
			// silently break identity continuity across moderation cases,
			// resolution cases, and every other domain that resolves username live by
			// user_id, since none of them capture a historical snapshot. If
			// rename is ever approved as a feature, it must ship together with
			// username-history/admin-traceability infrastructure, not before.
			if currentUsername != "" && normalizedUsername != currentUsername {
				return &profileUpdateError{
					status:  http.StatusConflict,
					code:    "USERNAME_ALREADY_SET",
					message: "Username is already set and cannot be changed here",
				}
			}
			if currentUsername == "" {
				taken, err := repo.IsUsernameTaken(ctx, tx, normalizedUsername, userID)
				if err != nil {
					return err
				}
				if taken {
					return &profileUpdateError{
						status:  http.StatusConflict,
						code:    "USERNAME_UNAVAILABLE",
						message: "This username is already taken",
					}
				}
				input.Username = &normalizedUsername
			}
		}
		if req.Bio != nil {
			bio := strings.TrimSpace(*req.Bio)
			input.Bio = &bio
		}
		if req.PhoneNumber != nil {
			phoneNumber := strings.TrimSpace(*req.PhoneNumber)
			if phoneNumber != "" && !userEntity.IsValidPhoneNumber(phoneNumber) {
				return &profileUpdateError{
					status:  http.StatusBadRequest,
					code:    "INVALID_PHONE_NUMBER",
					message: "phone number must be a valid Indonesian number",
				}
			}
			currentUser, err := repo.GetByIDForUpdate(ctx, tx, userID)
			if err != nil {
				return err
			}
			if currentUser == nil {
				return fmt.Errorf("user not found")
			}
			// Owner canonical (Batch 06): phone verification is optional, but
			// any stored-number change invalidates the previous verification.
			// A semantically identical number (different +62/62/0 spelling) is
			// not a change and preserves its verified status. The persisted
			// representation is never silently rewritten when no change occurs.
			if userEntity.PhoneNumberChanged(currentUser.PhoneNumber, phoneNumber) {
				currentUser.PhoneNumber = &phoneNumber
				currentUser.PhoneVerified = false
				currentUser.PhoneVerifiedAt = nil
				if err := repo.Update(ctx, tx, currentUser); err != nil {
					return err
				}
			}
		}
		if req.AvatarURL != nil {
			avatarURL := strings.TrimSpace(*req.AvatarURL)
			if avatarURL != "" {
				if err := validateAvatarReference(avatarURL, userID); err != nil {
					return &profileUpdateError{
						status:  http.StatusBadRequest,
						code:    "INVALID_AVATAR_URL",
						message: err.Error(),
					}
				}
				// ONE persistence contract: persist the canonical storage key. An
				// absolute bucket/CDN/presigned URL identifies the SAME object and
				// normalizes to the key; an external absolute URL passes through
				// unchanged. Raw keys resolve fresh on every read (mediaresolve),
				// so a read URL persisted at upload time can never go stale.
				if normalized, err := mediaresolve.NormalizeStorageReference(avatarURL); err == nil {
					avatarURL = normalized
				}
			}
			input.AvatarURL = &avatarURL
		}
		if req.CoverPhotoURL != nil {
			coverURL := strings.TrimSpace(*req.CoverPhotoURL)
			if coverURL != "" {
				if err := validateCoverPhotoReference(coverURL, userID); err != nil {
					return &profileUpdateError{
						status:  http.StatusBadRequest,
						code:    "INVALID_COVER_PHOTO_URL",
						message: err.Error(),
					}
				}
				// Same one persistence contract as the avatar: normalize a
				// resolvable absolute URL to its canonical storage key.
				if normalized, err := mediaresolve.NormalizeStorageReference(coverURL); err == nil {
					coverURL = normalized
				}
			}
			input.CoverPhotoURL = &coverURL
		}
		if hasSocialMediaFields(req) {
			input.SocialMedia = &userEntity.SocialMedia{
				InstagramHandle: handleValue(req.InstagramHandle),
				FacebookHandle:  handleValue(req.FacebookHandle),
				TiktokHandle:    handleValue(req.TiktokHandle),
				TwitterHandle:   handleValue(req.TwitterHandle),
			}
		}
		if req.PreferredLang != nil {
			normalized, err := userEntity.NormalizePreferredLocale(*req.PreferredLang)
			if err != nil {
				return &profileUpdateError{
					status:  http.StatusBadRequest,
					code:    "INVALID_LOCALE",
					message: err.Error(),
				}
			}
			if req.ExpectedLocaleVersion == nil {
				// Missing concurrency token: reject with the current values
				// so the client can re-read and retry. Read in-tx for a
				// consistent snapshot. A missing row is the baseline
				// (no preference, version 0) — never a 404.
				prof, err := repo.GetProfileByID(ctx, tx, userID)
				if err != nil {
					return err
				}
				var curLang *string
				var curVer int64
				if prof != nil {
					curLang = prof.PreferredLang
					curVer = prof.LocaleVersion
				}
				return &userRepo.LocaleVersionConflictError{
					CurrentLang:    curLang,
					CurrentVersion: curVer,
				}
			}
			if _, _, err := repo.UpdatePreferredLangCAS(ctx, tx, userID, normalized, *req.ExpectedLocaleVersion); err != nil {
				return err
			}
		}

		if !hasEffectiveProfileUpdate(input) {
			return nil
		}

		_, err = repo.UpdateProfile(ctx, tx, userID, input)
		return err
	})
	if err != nil {
		var updateErr *profileUpdateError
		if errors.As(err, &updateErr) {
			response.Error(c, updateErr.status, updateErr.code, updateErr.message)
			return
		}
		var casConflict *userRepo.LocaleVersionConflictError
		if errors.As(err, &casConflict) {
			details := gin.H{"locale_version": casConflict.CurrentVersion, "preferred_lang": nil}
			if casConflict.CurrentLang != nil {
				details["preferred_lang"] = *casConflict.CurrentLang
			}
			response.ErrorWithDetails(c, http.StatusConflict, "LOCALE_CONFLICT",
				"preferred_lang changed concurrently; re-read and retry with the current locale_version", details)
			return
		}

		h.log.Error("Failed to update profile",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to update profile")
		return
	}

	profile, err := h.userProfileService.GetMyProfile(ctx, userID)
	if err != nil {
		h.log.Error("Failed to load updated profile",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve updated profile")
		return
	}

	response.Success(c, profile)
}

func currentUserID(c *gin.Context) (uuid.UUID, bool) {
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return uuid.Nil, false
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return uuid.Nil, false
	}
	return userID, true
}

func hasProfileUpdateFields(req updateProfileRequest) bool {
	return req.Username != nil ||
		req.Bio != nil ||
		req.AvatarURL != nil ||
		req.CoverPhotoURL != nil ||
		req.PhoneNumber != nil ||
		req.PreferredLang != nil ||
		hasSocialMediaFields(req)
}

// hasSocialMediaFields reports whether the request mentions any social handle
// field. When true the whole social object is replaced (empty = cleared).
func hasSocialMediaFields(req updateProfileRequest) bool {
	return req.InstagramHandle != nil ||
		req.FacebookHandle != nil ||
		req.TiktokHandle != nil ||
		req.TwitterHandle != nil
}

// handleValue trims a handle and normalizes empty/whitespace to nil (cleared).
func handleValue(v *string) *string {
	if v == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*v)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func hasEffectiveProfileUpdate(input *userEntity.UpdateProfileInput) bool {
	// NOTE: PreferredLang is deliberately absent here. Locale changes never
	// flow through UpdateProfile — they go exclusively through
	// UpdatePreferredLangCAS above. This keeps the generic path from ever
	// becoming an alternative locale writer.
	return input.Username != nil ||
		input.Bio != nil ||
		input.AvatarURL != nil ||
		input.CoverPhotoURL != nil ||
		input.SocialMedia != nil
}

// syncPreferredLangRequest is the initial-sync contract: a device offers its
// local preference, and the server adopts it ONLY when no server preference
// has been established yet. Unlike PATCH /me/profile (explicit change),
// this endpoint can never overwrite an existing value — the distinction is
// structural (separate route, handler, and repository statement), not a flag.
type syncPreferredLangRequest struct {
	PreferredLang string `json:"preferred_lang" binding:"required"`
}

// SyncMyProfileLocale handles POST /api/v1/users/me/profile/locale/sync
//
// Initial preference synchronization: sets user_profiles.preferred_lang to
// the offered locale only when it is still NULL, atomically. If the server
// already holds a preference (set by this or another device), that value is
// preserved and returned as the effective preference. Invalid locales are
// rejected with HTTP 400 and never persisted.
func (h *UserHandler) SyncMyProfileLocale(c *gin.Context) {
	ctx := c.Request.Context()

	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req syncPreferredLangRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, fmt.Sprintf("Invalid request: %v", err))
		return
	}

	normalized, err := userEntity.NormalizePreferredLocale(req.PreferredLang)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_LOCALE", err.Error())
		return
	}

	repo := userRepo.NewUserRepository(h.db)
	var effective string
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var syncErr error
		effective, syncErr = repo.SyncPreferredLangIfNull(ctx, tx, userID, normalized)
		return syncErr
	})
	if err != nil {
		h.log.Error("Failed to sync preferred locale",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to sync preferred locale")
		return
	}

	response.Success(c, gin.H{"preferred_lang": effective})
}

// validateAvatarReference enforces the canonical avatar persistence contract:
// the persisted value is a VERSIONED, caller-owned storage key
// (images/avatars/{userID}/{version}.jpg or .png), or an absolute URL
// (legacy/backfill values, resolved through the existing mediaresolve read
// path). A caller may never claim another user's identity key.
func validateAvatarReference(ref string, userID uuid.UUID) error {
	// Versioned, caller-owned storage key — the canonical persistence contract.
	if mediaresolve.IsOwnedVersionedIdentityKey(ref, userID, true) {
		return nil
	}
	// Absolute URL — allowed for legacy values and external references.
	if _, err := parseAbsoluteURL(ref); err == nil {
		return nil
	}
	return fmt.Errorf("avatar_url must be the caller's versioned storage key images/avatars/%s/{version}.jpg or .png or a valid absolute URL", userID)
}

// validateCoverPhotoReference enforces the canonical cover-photo persistence
// contract: the persisted value is a VERSIONED, caller-owned storage key
// (images/profile-covers/{userID}/{version}.jpg), or an absolute URL
// (legacy/backfill values, resolved through the existing mediaresolve read
// path). A caller may never claim another user's identity key.
func validateCoverPhotoReference(ref string, userID uuid.UUID) error {
	// Versioned, caller-owned storage key — the canonical persistence contract.
	if mediaresolve.IsOwnedVersionedIdentityKey(ref, userID, false) {
		return nil
	}
	// Absolute URL — allowed for legacy values and external references.
	if _, err := parseAbsoluteURL(ref); err == nil {
		return nil
	}
	return fmt.Errorf("cover_photo_url must be the caller's versioned storage key images/profile-covers/%s/{version}.jpg or a valid absolute URL", userID)
}

func currentUsernameValue(profile *userEntity.UserProfile) string {
	if profile == nil || profile.Username == nil {
		return ""
	}
	return strings.TrimSpace(*profile.Username)
}

func parseAbsoluteURL(raw string) (*url.URL, error) {
	parsed, err := url.ParseRequestURI(raw)
	if err != nil {
		return nil, err
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("absolute URL required")
	}
	return parsed, nil
}

// RefreshMyVerification handles POST /api/v1/users/me/verification/refresh.
// It syncs verification snapshot truth from Firebase-backed identity authority.
func (h *UserHandler) RefreshMyVerification(c *gin.Context) {
	ctx := c.Request.Context()

	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var emailVerified *bool
	if actor := middleware.GetActorFromContext(c); actor != nil {
		v := actor.EmailVerified
		emailVerified = &v
	}

	snapshot, err := h.userProfileService.RefreshVerificationSnapshot(ctx, userID, emailVerified)
	if err != nil {
		switch {
		case errors.Is(err, userApp.ErrUserNotProvisioned):
			response.Error(c, http.StatusNotFound, "USER_NOT_PROVISIONED", "User is not provisioned")
			return
		case errors.Is(err, userApp.ErrVerificationRefreshUpstream):
			response.Error(c, http.StatusBadGateway, "UPSTREAM_VERIFICATION_UNAVAILABLE", "Verification refresh upstream unavailable")
			return
		default:
			h.log.Error("Failed to refresh verification snapshot",
				zap.String("user_id", userID.String()),
				zap.Error(err),
			)
			response.InternalServerError(c, "Failed to refresh verification snapshot")
			return
		}
	}

	response.Success(c, verificationRefreshResponse{
		PhoneVerified:   snapshot.PhoneVerified,
		PhoneNumber:     snapshot.PhoneNumber,
		PhoneVerifiedAt: snapshot.PhoneVerifiedAt,
		EmailVerified:   snapshot.EmailVerified,
		EmailVerifiedAt: snapshot.EmailVerifiedAt,
	})
}

// DeleteMyAccount handles DELETE /api/v1/users/me.
// Soft-deletes the authenticated user and emits a user.deleted outbox event.
// The mobile client is expected to call Firebase currentUser.delete() after
// a 204 response from this endpoint.
func (h *UserHandler) DeleteMyAccount(c *gin.Context) {
	ctx := c.Request.Context()

	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	if err := h.userProfileService.SelfDeleteAccount(ctx, userID); err != nil {
		h.log.Error("Failed to delete account",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to delete account")
		return
	}

	c.Status(http.StatusNoContent)
}

func nullStringPtr(ns sql.NullString) *string {
	if ns.Valid {
		return &ns.String
	}
	return nil
}
