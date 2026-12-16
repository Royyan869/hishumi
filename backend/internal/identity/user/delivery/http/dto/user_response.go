package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pkg/publiccard"
)

// UserResponse represents the structured user response for /users/me and /users/sync
// This provides a consistent structure that the Flutter app can parse
type UserResponse struct {
	User    UserDTO    `json:"user"`
	Profile ProfileDTO `json:"profile"`
}

// UserDTO represents core user identity data
type UserDTO struct {
	ID            uuid.UUID `json:"id"`
	Email         *string   `json:"email"`
	PhoneNumber   *string   `json:"phone_number,omitempty"`
	EmailVerified bool      `json:"email_verified"`
	PhoneVerified bool      `json:"phone_verified"`
	AccountStatus string    `json:"account_status"` // active, suspended, banned
	Roles         []string  `json:"roles"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`

	// Verification timestamps (backend authority)
	PhoneVerifiedAt *time.Time `json:"phone_verified_at,omitempty"`
	EmailVerifiedAt *time.Time `json:"email_verified_at,omitempty"`

	// Seller tier (NOT a role)
	SellerTier *string `json:"seller_tier,omitempty"`

	// Seller state (derived from seller_subscriptions — the ONE authority)
	// These fields provide honest seller state to Flutter - no more guessing from role
	HasSellerProfile         bool    `json:"has_seller_profile"`                   // Is a Seller: owns a seller subscription (activated at least once). NOT mere seller_profiles existence.
	SellerSubscriptionStatus *string `json:"seller_subscription_status,omitempty"` // active, expired, none
	HasMarketAuthority       bool    `json:"has_market_authority"`                 // MARKET authority: active in-window subscription

	// Seller store identity — self projection of `seller_profiles` ownership.
	// This is store DATA, emitted only when the caller is a Seller (activated);
	// it is never Seller identity by itself. Same authority as the public
	// projection (PublicUserResponse.StoreName); it travels with the
	// authenticated session snapshot so the store name is available on the
	// first frame instead of behind a separate profile fetch.
	// Null/omitted when the user has no store data.
	StoreName           *string    `json:"store_name,omitempty"`
	StoreImageURL       *string    `json:"store_image_url,omitempty"`
	StoreImageUpdatedAt *time.Time `json:"store_image_updated_at,omitempty"`

	// Warning counts (calculated from active warnings)
	ActiveWarningCount int `json:"active_warning_count"`
	SevereWarningCount int `json:"severe_warning_count"`

	// Commerce restriction — SELF-ONLY projection of commerce_restrictions.
	// This object is the persistent status the user sees on their own profile;
	// it never appears on the public profile contract. Null means no row
	// exists. `status` distinguishes active, inactive (historical row with its
	// deadline), and unknown (the read failed; no deadline is claimed).
	CommerceRestriction *CommerceRestrictionDTO `json:"commerce_restriction"`
}

// CommerceRestrictionStatus is the explicit state of the self-only commerce
// restriction projection. It distinguishes an unreadable status from a
// confirmed inactive one; the client must never treat "unknown" as "inactive".
type CommerceRestrictionStatus string

const (
	CommerceRestrictionStatusActive   CommerceRestrictionStatus = "active"
	CommerceRestrictionStatusInactive CommerceRestrictionStatus = "inactive"
	CommerceRestrictionStatusUnknown  CommerceRestrictionStatus = "unknown"
)

// CommerceRestrictionDTO is the self-only commerce restriction status.
//
// The status verdict comes from the canonical commercegov rule
// (restricted_until > now). There is no user-facing reason column in
// commerce_restrictions; the internal commerce_violations.reason text is not a
// display string, so this contract deliberately carries no reason.
//
// Nil object means no restriction row exists. For active/inactive the
// historical/current deadline is carried; for unknown the deadline is omitted
// because it was not successfully read.
type CommerceRestrictionDTO struct {
	Status          CommerceRestrictionStatus `json:"status"`
	RestrictedUntil *time.Time                `json:"restricted_until,omitempty"`
}

// ProfileDTO represents user profile information
type ProfileDTO struct {
	ID            uuid.UUID  `json:"id"`
	UserID        uuid.UUID  `json:"user_id"`
	Username      string     `json:"username"`
	Bio           *string    `json:"bio,omitempty"`
	AvatarURL     *string    `json:"avatar_url,omitempty"`
	CoverPhotoURL *string    `json:"cover_photo_url,omitempty"`
	Gender        *string    `json:"gender,omitempty"`
	City          *string    `json:"city,omitempty"`
	Province      *string    `json:"province,omitempty"`
	PreferredLang string     `json:"preferred_lang,omitempty"`
	// LocaleVersion is the optimistic-concurrency revision counter for
	// preferred_lang. Always emitted (0 = baseline revision); establishment
	// is determined solely by preferred_lang presence, never by this value.
	LocaleVersion int64      `json:"locale_version"`
	LastActiveAt  *time.Time `json:"last_active_at,omitempty"`

	// Social stats
	FollowersCount int `json:"followers_count"`
	FollowingCount int `json:"following_count"`

	// Social media handles (optional; presence = visible)
	SocialMedia *SocialMediaDTO `json:"social_media,omitempty"`

	IsVerified *bool `json:"is_verified,omitempty"`
}

// SocialMediaDTO represents the optional social media handles a user exposes
// publicly. Presence of a value is the visibility authority.
type SocialMediaDTO struct {
	InstagramHandle *string `json:"instagram_handle,omitempty"`
	FacebookHandle  *string `json:"facebook_handle,omitempty"`
	TwitterHandle   *string `json:"twitter_handle,omitempty"`
	TiktokHandle    *string `json:"tiktok_handle,omitempty"`
}

// PublicMapLocationDTO is the map location a user EXPLICITLY chose to share.
//
// It is NOT the address text and NOT the redacted origin line: it is a
// clickable pin so another user can open the shared place. It exists only when
// the owner opted in AND a pinpoint exists; otherwise the field is omitted
// (nil) and no map affordance is rendered. Label is the owner's own place name
// and may be empty, in which case the client supplies a neutral fallback.
type PublicMapLocationDTO struct {
	Label     string  `json:"label,omitempty"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// SyncUserResponse represents the response from /users/sync endpoint
type SyncUserResponse struct {
	User            UserDTO    `json:"user"`
	Profile         ProfileDTO `json:"profile"`
	Created         bool       `json:"created"`
	ProfileComplete bool       `json:"profile_complete"`
	Username        string     `json:"username"`
	AccessToken     string     `json:"access_token,omitempty"` // Platform JWT for API access
}

// PublicUserResponse represents a simplified public profile response.
// Used when viewing another user's profile (not your own).
//
// PUBLIC BOUNDARY:
//   - The legacy users.* KYC boolean flags were removed (Batch 2) and are
//     NOT exposed cross-user. Per-user verification telemetry other than
//     the canonical fact below never crosses this surface.
//   - `is_kyc_verified` is the ONE canonical public KYC fact. It is derived
//     server-side from `user_verifications.status == approved` (owner column
//     `user_id`) and is identical for buyers and sellers. No NIK, document,
//     review, rejection, suspension, or lifecycle detail crosses this surface.
//   - `is_seller` is derived from seller identity (a seller_subscriptions row
//     exists — activated at least once), NEVER from seller_profiles existence and
//     NOT from market capability. Expired sellers remain sellers for display/
//     showcase; only market actions (create for_sale/auction) require
//     has-market-authority. This is the only publicly-safe identity flag this
//     surface emits.
//
// E5.1 — Identity is the canonical public-card seam per ADR-006. It carries
// the publiccard.UserCard with lifecycle populated via
// publiccard.NewWithLifecycle from viewercontext.CoarsenLifecycle. New
// consumers MUST read identity.* (and in particular identity.lifecycle for
// the public lifecycle state).
type PublicUserResponse struct {
	UserID         uuid.UUID `json:"id"`
	Username       string    `json:"username"`
	Bio            *string   `json:"bio,omitempty"`
	AvatarURL      *string   `json:"avatar_url,omitempty"`
	CoverPhotoURL  *string   `json:"cover_photo_url,omitempty"`
	FollowersCount int       `json:"followers_count"`
	FollowingCount int       `json:"following_count"`
	IsSeller       bool      `json:"is_seller"`
	// IsKYCVerified is the canonical public KYC indicator derived from
	// user_verifications.status == approved. Missing rows and every
	// non-approved state project as false.
	IsKYCVerified bool                 `json:"is_kyc_verified"`
	Roles         []string             `json:"roles"`
	CreatedAt     time.Time            `json:"created_at"`
	Identity      *publiccard.UserCard `json:"identity"`

	// Optional social media handles the target exposes publicly. Omitted when
	// the target has none (presence = visible).
	SocialMedia *SocialMediaDTO `json:"social_media,omitempty"`

	// SellerTier is the public seller reputation badge.
	// Emitted ONLY when ENABLE_PUBLIC_SELLER_TIER_PROFILE=true AND both
	// user-identity lifecycle and seller-trust lifecycle are "active".
	// Values: "pro", "elite". Basic tier is never emitted (nil = no badge).
	SellerTier *string `json:"seller_tier,omitempty"`

	// Seller store identity — public projection of seller_profiles ownership.
	// NULL when no seller profile or when identity lifecycle is degraded.
	// Never falls back to avatar_url.
	StoreName           *string    `json:"store_name,omitempty"`
	StoreImageURL       *string    `json:"store_image_url,omitempty"`
	StoreImageUpdatedAt *time.Time `json:"store_image_updated_at,omitempty"`

	// PublicOriginLine is the buyer-facing origin of the target's PRIMARY
	// address ("City, Province"), resolved by the canonical redaction rule
	// (identity/address). It is the ONLY public location rendering on this
	// surface: street, district, recipient and phone never cross the wire.
	// NULL when the target has no primary address or the identity is degraded.
	PublicOriginLine *string `json:"public_origin_line,omitempty"`

	// PublicMapLocation is the map location the target EXPLICITLY chose to
	// share (owner opt-in). Omitted when not shared, so the client renders no
	// map affordance. Coordinates here are a published pin, never the address
	// text and never an implicit leak of delivery coordinates.
	PublicMapLocation *PublicMapLocationDTO `json:"public_map_location,omitempty"`
}
