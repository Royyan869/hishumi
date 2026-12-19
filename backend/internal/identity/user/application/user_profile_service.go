package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"strings"
	"time"

	firebaseauth "firebase.google.com/go/v4/auth"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	seller "github.com/hishumi/backend/internal/commerce/seller"
	sellerRepo "github.com/hishumi/backend/internal/commerce/seller/repository"
	subscriptionEntity "github.com/hishumi/backend/internal/commerce/subscription/entity"
	subscriptionRepo "github.com/hishumi/backend/internal/commerce/subscription/repository"
	"github.com/hishumi/backend/internal/governance/verification/publickyc"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	authRefreshRepo "github.com/hishumi/backend/internal/identity/auth/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/user/delivery/http/dto"
	userEntity "github.com/hishumi/backend/internal/identity/user/domain/entity"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	outboxInfra "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

var (
	ErrUserNotProvisioned          = errors.New("user not provisioned")
	ErrVerificationRefreshUpstream = errors.New("verification refresh upstream error")

	// ErrPublicProfileNotFound is the canonical not-found signal for the public
	// profile read (GET /users/:id). It is returned when no publicly displayable
	// row exists — the id is unknown, or the account is soft-deleted — so the
	// delivery layer answers 404 without revealing which case applied. It is a
	// domain outcome, distinct from repository/infrastructure failures, which
	// are returned wrapped and remain 5xx.
	ErrPublicProfileNotFound = errors.New("public profile not found")
)

type firebaseUserFetcher interface {
	GetUser(ctx context.Context, uid string) (*firebaseauth.UserRecord, error)
}

type userProfileDB interface {
	WithTx(ctx context.Context, fn func(tx db.Tx) error) error
	Pool() *pgxpool.Pool
}

type userProfileRepository interface {
	SoftDeleteUser(ctx context.Context, tx db.Tx, userID uuid.UUID) (alreadyDeleted bool, err error)
	GetPublicInfo(ctx context.Context, tx db.Tx, userID uuid.UUID, isOwnProfile bool) (*userEntity.UserPublicInfo, error)
	GetMyProfile(ctx context.Context, tx db.Tx, userID uuid.UUID) (*userEntity.MyProfileResponse, error)
	GetByIDForUpdate(ctx context.Context, tx db.Tx, userID uuid.UUID) (*userEntity.User, error)
	Update(ctx context.Context, tx db.Tx, user *userEntity.User) error
}

type refreshSessionRevoker interface {
	RevokeAllForUser(ctx context.Context, tx db.Tx, userID uuid.UUID) error
}

// SellerState is the canonical Seller state.
//
// SELLER IDENTITY is defined by ACTIVATION: a user is a Seller iff they own a
// seller_subscriptions row (active or expired). Owning a seller_profiles row is
// store DATA, never identity — saving store name/photo before payment must not
// make a user a Seller.
//
// MARKET AUTHORITY (HasMarketAuthority) is the canonical market verdict and
// MUST equal seller.SellerAuthorityVerdict(ActionMarketEntry, ...): account
// active AND seller_profiles row exists AND in-window active subscription. It
// is the same verdict RequireSellerMiddleware enforces; this snapshot only
// reports it, never grants it.
type SellerState struct {
	IsSeller              bool
	HasActiveSubscription bool
	SubscriptionStatus    *string
	Tier                  *string
	HasMarketAuthority    bool
	StoreName             *string
	StoreImageURL         *string
	StoreImageUpdatedAt   *time.Time
}

// SelfDeleteSessionEvictor is the minimal realtime eviction authority needed by
// account self-deletion, which revokes every refresh session for the user.
// Satisfied by *realtime.Hub. Nil is allowed for tests.
type SelfDeleteSessionEvictor interface {
	EvictUser(userID uuid.UUID)
}

// UserProfileService handles cross-domain composition for user profiles
// It orchestrates between user, seller, and subscription domains
type UserProfileService struct {
	userRepo           userProfileRepository
	sellerRepo         sellerRepo.SellerRepository
	subscriptionRepo   subscriptionRepo.SellerSubscriptionRepository
	outboxRepo         *outboxInfra.OutboxRepository
	firebaseClient     firebaseUserFetcher
	db                 userProfileDB
	refreshSessionRepo refreshSessionRevoker
	commerceGovRepo    commercegov.Repository
	sessionEvictor     SelfDeleteSessionEvictor
	log                *zap.Logger
}

// NewUserProfileService creates a new UserProfileService
func NewUserProfileService(
	userRepo userProfileRepository,
	sellerRepo sellerRepo.SellerRepository,
	subscriptionRepo subscriptionRepo.SellerSubscriptionRepository,
	outboxRepo *outboxInfra.OutboxRepository,
	firebaseClient firebaseUserFetcher,
	database userProfileDB,
) *UserProfileService {
	return &UserProfileService{
		userRepo:           userRepo,
		sellerRepo:         sellerRepo,
		subscriptionRepo:   subscriptionRepo,
		outboxRepo:         outboxRepo,
		firebaseClient:     firebaseClient,
		db:                 database,
		refreshSessionRepo: authRefreshRepo.NewRefreshSessionRepository(),
		log:                zap.NewNop(),
	}
}

// SetRefreshSessionRevoker injects a custom refresh session revoker (for testing).
// If not set, NewUserProfileService defaults to the canonical RefreshSessionRepository.
func (s *UserProfileService) SetRefreshSessionRevoker(r refreshSessionRevoker) {
	s.refreshSessionRepo = r
}

// SetSessionEvictor wires the realtime eviction authority for account
// self-deletion. Nil-safe.
func (s *UserProfileService) SetSessionEvictor(evictor SelfDeleteSessionEvictor) {
	if s == nil {
		return
	}
	s.sessionEvictor = evictor
}

// SetCommerceGovRepository wires the canonical commerce restriction authority
// into the self-profile projection. It follows the sibling-service setter
// pattern because the repository is constructed after this service in the
// composition root. When unwired (tests/hosts), the projection omits
// commerce_restriction — production always wires it.
func (s *UserProfileService) SetCommerceGovRepository(repo commercegov.Repository) {
	s.commerceGovRepo = repo
}

// SetLogger wires the canonical logger used to report an unreadable commerce
// restriction status. It is supplemental observability; nil falls back to a
// no-op logger so hosts/tests never panic.
func (s *UserProfileService) SetLogger(l *zap.Logger) {
	if l == nil {
		l = zap.NewNop()
	}
	s.log = l
}

type VerificationSnapshot struct {
	PhoneVerified   bool
	PhoneNumber     *string
	PhoneVerifiedAt *time.Time
	EmailVerified   bool
	EmailVerifiedAt *time.Time
}

// RefreshVerificationSnapshot synchronizes user verification fields from
// Firebase-backed identity truth into PostgreSQL.
//
// Email sync is monotonic: once email_verified_at is set, it is not cleared.
//
// Phone sync (Owner canonical, Batch 06): Firebase is the OTP proof, but the
// stored users.phone_number is the number being verified. A stored-number
// change already clears verification, and this refresh may only restore
// PhoneVerified=true when Firebase's phone represents the SAME stored number.
// A different Firebase phone never verifies and never overwrites the stored
// number; it only clears the stale verified state. The one exception is a
// never-set stored number (nil): a first OTP success may establish it, because
// there is no user-entered value to preserve.
func (s *UserProfileService) RefreshVerificationSnapshot(
	ctx context.Context,
	userID uuid.UUID,
	firebaseEmailVerified *bool,
) (*VerificationSnapshot, error) {
	if s.firebaseClient == nil {
		return nil, fmt.Errorf("%w: firebase client unavailable", ErrVerificationRefreshUpstream)
	}

	var snapshot *VerificationSnapshot
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		user, err := s.userRepo.GetByIDForUpdate(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("get user for update: %w", err)
		}
		if user == nil {
			return ErrUserNotProvisioned
		}

		if user.FirebaseUID == nil {
			// Unbound account: no provider identity to read verification truth
			// from. Never invent one — report the upstream as unavailable.
			return fmt.Errorf("%w: account has no bound Firebase identity", ErrVerificationRefreshUpstream)
		}
		fbUser, err := s.firebaseClient.GetUser(ctx, *user.FirebaseUID)
		if err != nil {
			return fmt.Errorf("%w: get firebase user: %v", ErrVerificationRefreshUpstream, err)
		}

		now := time.Now()
		firebasePhone := strings.TrimSpace(fbUser.PhoneNumber)

		switch {
		case firebasePhone == "":
			// Firebase has no verified phone: it can never justify a verified
			// status for any stored number.
			user.PhoneVerified = false
			user.PhoneVerifiedAt = nil

		case user.PhoneNumber == nil:
			// No stored number yet. A Firebase OTP success establishes it as
			// the first verified number (there is no user-entered value to
			// overwrite).
			storedPhone := firebasePhone
			user.PhoneNumber = &storedPhone
			user.PhoneVerified = true
			if user.PhoneVerifiedAt == nil {
				user.PhoneVerifiedAt = &now
			}

		case userEntity.SamePhoneNumber(*user.PhoneNumber, firebasePhone):
			// Firebase proves the SAME stored number. Keep the user's stored
			// representation and preserve the original verified timestamp.
			user.PhoneVerified = true
			if user.PhoneVerifiedAt == nil {
				user.PhoneVerifiedAt = &now
			}

		default:
			// Firebase proves a DIFFERENT number. Never transfer verification
			// to the stored number and never silently replace it with Firebase's
			// value; only the stale verified state is cleared.
			user.PhoneVerified = false
			user.PhoneVerifiedAt = nil
		}

		if firebaseEmailVerified != nil && *firebaseEmailVerified && user.EmailVerifiedAt == nil {
			user.EmailVerifiedAt = &now
			user.EmailVerified = true
		}

		if err := s.userRepo.Update(ctx, tx, user); err != nil {
			return fmt.Errorf("update user verification snapshot: %w", err)
		}

		snapshot = &VerificationSnapshot{
			PhoneVerified:   user.PhoneVerified,
			PhoneNumber:     user.PhoneNumber,
			PhoneVerifiedAt: user.PhoneVerifiedAt,
			EmailVerified:   user.EmailVerifiedAt != nil,
			EmailVerifiedAt: user.EmailVerifiedAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return snapshot, nil
}

// SelfDeleteAccount soft-deletes the caller's account and emits a user.deleted
// outbox event within the same transaction.  The caller is responsible for
// revoking the Firebase credential after this call returns successfully.
//
// Idempotency: if deleted_at is already set the method returns nil (no-op).
func (s *UserProfileService) SelfDeleteAccount(ctx context.Context, userID uuid.UUID) error {
	tx, err := s.db.Pool().Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	alreadyDeleted, err := s.userRepo.SoftDeleteUser(ctx, tx, userID)
	if err != nil {
		return fmt.Errorf("soft delete user: %w", err)
	}
	if alreadyDeleted {
		return nil // idempotent
	}

	// Revoke all active refresh sessions atomically with deleted_at.
	// Uses the same tx as SoftDeleteUser + outbox to guarantee
	// deleted_at + revoked sessions + event commit or rollback together.
	// Existing RevokeAllForUser is transaction-aware (tx.Exec) — verified
	// in refresh_session_repository.go:293.
	if s.refreshSessionRepo != nil {
		if err := s.refreshSessionRepo.RevokeAllForUser(ctx, tx, userID); err != nil {
			return fmt.Errorf("revoke refresh sessions: %w", err)
		}
	}

	payload, err := json.Marshal(map[string]string{"user_id": userID.String()})
	if err != nil {
		return fmt.Errorf("marshal user.deleted payload: %w", err)
	}
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventUserDeleted, userID, payload)); err != nil {
		return fmt.Errorf("insert user.deleted outbox event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// Realtime authority: every session was revoked in the committed tx, so no
	// live socket may keep receiving events.
	if s.sessionEvictor != nil {
		s.sessionEvictor.EvictUser(userID)
	}
	return nil
}

// GetPublicProfile retrieves a public user profile with seller state.
// This is the service layer method that composes user + seller data.
//
// The read runs through the canonical db.WithTx seam (never Pool().Begin) so
// the DB authority is the injected userProfileDB, matching every other
// transactional read/write in this service. A missing row or soft-deleted
// account yields the single, non-leaking ErrPublicProfileNotFound signal the
// delivery layer maps to 404; genuine repository/infrastructure failures are
// returned wrapped (and remain 5xx).
func (s *UserProfileService) GetPublicProfile(ctx context.Context, targetUserID uuid.UUID, isOwnProfile bool) (*dto.PublicUserResponse, error) {
	var resp *dto.PublicUserResponse
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Get user public info from user repository
		publicInfo, err := s.userRepo.GetPublicInfo(ctx, tx, targetUserID, isOwnProfile)
		if err != nil {
			return fmt.Errorf("failed to get public info: %w", err)
		}
		if publicInfo == nil {
			// Unknown id and soft-deleted (undisplayable) account collapse to
			// ONE honest, non-leaking not-found: the caller must never learn
			// which case applied.
			return ErrPublicProfileNotFound
		}

		// Get seller state (cross-domain composition). The caller is reachable
		// here only for non-deleted rows (GetPublicInfo filters deleted_at),
		// so the account input of the canonical market verdict is the raw
		// account_status carried inside the service boundary (never on wire).
		sellerState, err := s.getSellerState(ctx, tx, targetUserID, publicInfo.AccountStatus == "active")
		if err != nil {
			// Log but don't fail - seller state is not critical for public profile
			sellerState = &SellerState{}
		}

		// Parse CreatedAt from string to time.Time
		var createdAt time.Time
		if publicInfo.CreatedAt != "" {
			parsedTime, err := time.Parse(time.RFC3339, publicInfo.CreatedAt)
			if err == nil {
				createdAt = parsedTime
			}
		}

		// E5.1 — Coarsen raw lifecycle truth at the single canonical mapping site
		// per docs/05-rollout/search-lifecycle-overlay-topology.md §11. Raw
		// account_status enum values never leave this layer; only the coarsened
		// public lifecycle string ({active, unavailable, removed}) is emitted on
		// the wire via publiccard.NewWithLifecycle.
		//
		// Under the current GetPublicInfo SQL filter (WHERE u.deleted_at IS NULL)
		// IsDeleted always scans as false; suspended/banned accounts produce
		// "unavailable", everyone else "active". "removed" is reserved for a
		// future filter-relaxation batch (out of scope for E5.1).
		lifecycle := string(viewercontext.CoarsenLifecycle(publicInfo.AccountStatus, publicInfo.IsDeleted))
		// Avatar/cover/store suppression for unavailable lore: identity active only exposes media.
		// The persisted reference (storage key or fresh/expired read URL) is projected onto
		// its canonical readable URL once, and that same value feeds the flat field and the
		// identity card, so they can never disagree.
		var avatarForResponse *string
		var coverForResponse *string
		if lifecycle == "active" {
			avatarForResponse = mediaresolve.ResolveOptional(publicInfo.AvatarURL)
			coverForResponse = mediaresolve.ResolveOptional(publicInfo.CoverPhotoURL)
		}
		// Canonical public KYC projection. One read, one predicate:
		// user_verifications.status == approved. Buyer/seller have no
		// separate rule because the authority is keyed by user_id only.
		verified, err := publickyc.LoadVerified(ctx, tx, []uuid.UUID{targetUserID})
		if err != nil {
			return fmt.Errorf("failed to project public KYC verification: %w", err)
		}
		isKYCVerified := verified[targetUserID]

		identityCard := publiccard.NewWithLifecycle(
			publicInfo.UserID,
			publicInfo.Username,
			avatarForResponse,
			lifecycle,
		)
		identityCard.IsKYCVerified = isKYCVerified

		// Seller public fields — suppressed when lifecycle degraded OR when the
		// user is not a Seller (never activated). Store DATA does not leak as
		// Seller identity before activation. NULL means no store image; never
		// fallback to avatar_url. Store image is persisted as canonical
		// storage_key and resolved once via mediaresolve.
		var pubStoreName *string
		var pubStoreImageURL *string
		var pubStoreImageUpdatedAt *time.Time
		if lifecycle == "active" && sellerState.IsSeller {
			pubStoreName = sellerState.StoreName
			pubStoreImageURL = mediaresolve.ResolveOptional(sellerState.StoreImageURL)
			pubStoreImageUpdatedAt = sellerState.StoreImageUpdatedAt
		}

		// Buyer-facing public origin ("City, Province") of the target's sender
		// address — one redaction rule, one address authority, so the profile line
		// and the commerce seller-card line can never disagree. Suppressed on
		// degraded identities like every other public seller field.
		var pubOriginLine *string
		if lifecycle == "active" {
			if line := publicOriginLineFor(ctx, tx, targetUserID); line != "" {
				pubOriginLine = &line
			}
		}

		// Optional shared map location — the owner's EXPLICIT opt-in only.
		// A stored pinpoint never publishes itself. Suppressed on degraded
		// identities like every other public profile field.
		var pubMapLocation *dto.PublicMapLocationDTO
		if lifecycle == "active" {
			pubMapLocation = publicMapLocationFor(ctx, tx, targetUserID)
		}

		// Optional social media handles — publicly visible whenever present.
		// Suppressed on degraded identities like every other public profile field.
		var pubSocialMedia *dto.SocialMediaDTO
		if lifecycle == "active" {
			pubSocialMedia = socialMediaDTOFromMap(publicInfo.SocialMedia)
		}

		// Build response.
		//
		// PUBLIC BOUNDARY: the legacy users.* KYC boolean flags were
		// removed (Batch 2) and are intentionally NOT projected onto the
		// public profile. The ONLY public KYC fact is the canonical
		// boolean below, sourced from user_verifications.status == approved.
		//
		// E5.1 — Identity is the canonical public-card seam per ADR-006. Flat
		// New consumers MUST read identity.* (in particular identity.lifecycle for
		// the public lifecycle state).
		resp = &dto.PublicUserResponse{
			UserID:         publicInfo.UserID,
			Username:       publicInfo.Username,
			Bio:            publicInfo.Bio,
			AvatarURL:      avatarForResponse,
			CoverPhotoURL:  coverForResponse,
			FollowersCount: publicInfo.FollowersCount,
			FollowingCount: publicInfo.FollowingCount,
			// OWNER TRUTH: Seller display is ACTIVATION-gated. A user is a seller
			// iff they own a seller subscription (activated at least once); simply
			// saving a store profile does NOT make them a seller. Expired sellers
			// remain sellers for display/showcase; only market actions
			// (create for_sale/auction) require an ACTIVE subscription.
			IsSeller:            sellerState.IsSeller,
			IsKYCVerified:       isKYCVerified,
			Roles:               publicInfo.Roles,
			CreatedAt:           createdAt,
			Identity:            &identityCard,
			SellerTier:          publicSellerTier(lifecycle, sellerState),
			StoreName:           pubStoreName,
			StoreImageURL:       pubStoreImageURL,
			StoreImageUpdatedAt: pubStoreImageUpdatedAt,
			PublicOriginLine:    pubOriginLine,
			PublicMapLocation:   pubMapLocation,
			SocialMedia:         pubSocialMedia,
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return resp, nil
}

// GetMyProfile retrieves the complete profile for the authenticated user
// This includes user, profile, roles, and seller state
func (s *UserProfileService) GetMyProfile(ctx context.Context, userID uuid.UUID) (*dto.UserResponse, error) {
	var resp *dto.UserResponse
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Get user profile from repository
		myProfile, err := s.userRepo.GetMyProfile(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("failed to get my profile: %w", err)
		}
		if myProfile == nil || myProfile.User == nil {
			return fmt.Errorf("user not found")
		}

		// Get seller state (cross-domain composition). The account gate is an
		// input of the canonical market verdict, evaluated from the loaded
		// user row (no extra query, same transaction).
		sellerState, err := s.getSellerState(ctx, tx, userID, myProfile.User.IsActive())
		if err != nil {
			// Log but don't fail - seller state is supplemental
			sellerState = &SellerState{}
		}

		// Convert entities to DTOs
		userDTO := s.entityToUserDTO(myProfile.User, myProfile.Roles, sellerState)
		profileDTO := s.entityToProfileDTO(myProfile.Profile)

		resp = &dto.UserResponse{
			User:    *userDTO,
			Profile: *profileDTO,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// ISOLATED READ: the restriction projection runs in its OWN transaction
	// AFTER the auth-critical profile snapshot has committed. A failure here is
	// reported as an explicit "unknown" status and never fails /users/me — the
	// banner is supplemental, not an authentication authority.
	resp.User.CommerceRestriction = s.readCommerceRestriction(ctx, userID)

	return resp, nil
}

// getSellerState retrieves seller capability state from seller and subscription domains
// This is the cross-domain composition logic
func (s *UserProfileService) getSellerState(ctx context.Context, tx db.Tx, userID uuid.UUID, accountActive bool) (*SellerState, error) {
	state := &SellerState{
		IsSeller:              false,
		HasActiveSubscription: false,
		HasMarketAuthority:    false,
	}

	// Store DATA (name/photo/tier) is captured for projection only. Owning a
	// seller_profiles row is NOT Seller identity — it never sets IsSeller here.
	// It IS, however, one input of the canonical market-authority verdict.
	sellerProfile, err := s.sellerRepo.GetByUserID(ctx, tx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to check seller profile: %w", err)
	}
	hasSellerProfile := sellerProfile != nil
	if sellerProfile != nil {
		if sellerProfile.Tier != "" {
			tier := string(sellerProfile.Tier)
			state.Tier = &tier
		}
		if sellerProfile.StoreName != "" {
			n := sellerProfile.StoreName
			state.StoreName = &n
		}
		if sellerProfile.StoreImageURL != nil && strings.TrimSpace(*sellerProfile.StoreImageURL) != "" {
			state.StoreImageURL = sellerProfile.StoreImageURL
		}
		if sellerProfile.StoreImageUpdatedAt != nil {
			state.StoreImageUpdatedAt = sellerProfile.StoreImageUpdatedAt
		}
	}

	// Market authority comes from the current ACTIVE INTERVAL only (a row that is
	// status = 'active' and inside its [started_at, expires_at) window).
	activeSubscription, err := s.subscriptionRepo.GetLatestByUserID(ctx, tx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to check seller subscription: %w", err)
	}

	if activeSubscription != nil {
		state.HasActiveSubscription = activeSubscription.Status == subscriptionEntity.StatusActive
	}

	// SELLER IDENTITY = ACTIVATION (ONE authority). A user is a Seller iff a
	// seller_subscriptions row exists — i.e. they successfully paid activation at
	// least once. The reported subscription state is the most recent row's status
	// ('active' | 'expired'). A user who has never successfully paid has NO row
	// and is reported as 'none' — a plain user, never 'expired' and never a Seller.
	mostRecent, err := s.subscriptionRepo.GetMostRecentByUserID(ctx, tx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to load latest seller subscription: %w", err)
	}

	if mostRecent != nil {
		status := string(mostRecent.Status)
		state.SubscriptionStatus = &status
		state.IsSeller = true
	} else {
		none := "none"
		state.SubscriptionStatus = &none
		state.IsSeller = false
	}

	// Market authority: the ONE canonical verdict — account active AND seller
	// profile exists AND an ACTIVE, in-window subscription interval.
	// Never-paid users have no interval and therefore no market authority; a
	// subscription without a saved profile, or an inactive account, likewise
	// yields no authority. Identical to RequireSellerMiddleware enforcement.
	state.HasMarketAuthority = seller.SellerAuthorityVerdict(
		seller.ActionMarketEntry,
		accountActive,
		hasSellerProfile,
		state.HasActiveSubscription,
	)

	return state, nil
}

// readCommerceRestriction projects the user's own commerce restriction row in
// a transaction separate from GetMyProfile's auth-critical snapshot.
//
// The status verdict and deadline come from commercegov (the canonical
// authority) — this method never re-evaluates `restricted_until > now` itself.
// A row that exists but has expired is projected as "inactive" with its
// historical deadline. A read failure is projected as "unknown" (no deadline)
// and logged; it is never converted into a confirmed "inactive" answer and
// never fails the profile response.
func (s *UserProfileService) readCommerceRestriction(
	ctx context.Context,
	userID uuid.UUID,
) *dto.CommerceRestrictionDTO {
	if s.commerceGovRepo == nil {
		// Tests/hosts only: production always wires the authority.
		return nil
	}

	var out *dto.CommerceRestrictionDTO
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		restriction, active, err := commercegov.GetRestrictionStatus(ctx, tx, s.commerceGovRepo, userID)
		if err != nil {
			return err
		}
		if restriction == nil {
			return nil
		}

		status := dto.CommerceRestrictionStatusInactive
		if active {
			status = dto.CommerceRestrictionStatusActive
		}
		until := restriction.RestrictedUntil
		out = &dto.CommerceRestrictionDTO{
			Status:          status,
			RestrictedUntil: &until,
		}
		return nil
	})
	if err != nil {
		s.log.Warn(
			"commerce restriction status unavailable",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		return &dto.CommerceRestrictionDTO{
			Status: dto.CommerceRestrictionStatusUnknown,
		}
	}

	return out
}

// entityToUserDTO converts user entity to DTO with seller state
func (s *UserProfileService) entityToUserDTO(user *userEntity.User, roles []string, sellerState *SellerState) *dto.UserDTO {
	dto := &dto.UserDTO{
		ID:                       user.ID,
		Email:                    user.Email,
		PhoneNumber:              user.PhoneNumber,
		EmailVerified:            user.EmailVerified,
		PhoneVerified:            user.PhoneVerified,
		AccountStatus:            string(user.AccountStatus),
		Roles:                    roles,
		CreatedAt:                user.CreatedAt,
		UpdatedAt:                user.UpdatedAt,
		PhoneVerifiedAt:          user.PhoneVerifiedAt,
		EmailVerifiedAt:          user.EmailVerifiedAt,
		HasSellerProfile:         sellerState.IsSeller,
		SellerSubscriptionStatus: sellerState.SubscriptionStatus,
		HasMarketAuthority:       sellerState.HasMarketAuthority,
		SellerTier:               sellerState.Tier,
	}

	// Store DATA travels with the self snapshot ONLY when the caller is a Seller
	// (activated). Saving store data before activation must not surface as a
	// Seller identity. The store image is resolved through the mediaresolve
	// authority — never fabricated.
	if sellerState.IsSeller {
		dto.StoreName = sellerState.StoreName
		dto.StoreImageURL = mediaresolve.ResolveOptional(sellerState.StoreImageURL)
		dto.StoreImageUpdatedAt = sellerState.StoreImageUpdatedAt
	}
	return dto
}

// resolveSelfAvatar projects the owner's persisted avatar reference onto a
// browser-ready URL through the mediaresolve authority for the /users/me
// self envelope.
//
//   - nil/empty input     -> nil (field omitted)
//   - resolution succeeds -> resolved CDN/presigned/external URL
//   - resolution fails    -> nil (a raw storage key is NEVER leaked; the
//     global mediaresolve fail-open default is intentionally NOT used here)
func resolveSelfAvatar(raw *string) *string {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil
	}
	if resolved, err := mediaresolve.ResolveMediaReadURL(trimmed); err == nil {
		if out := strings.TrimSpace(resolved); out != "" {
			return &out
		}
	}
	return nil
}

// entityToProfileDTO converts user profile entity to DTO
func (s *UserProfileService) entityToProfileDTO(profile *userEntity.UserProfile) *dto.ProfileDTO {
	if profile == nil {
		return &dto.ProfileDTO{}
	}

	// Convert *string to string for PreferredLang
	preferredLang := ""
	if profile.PreferredLang != nil {
		preferredLang = *profile.PreferredLang
	}

	// Convert bool to *bool for IsVerified
	var isVerified *bool
	if profile.IsVerified {
		isVerified = &profile.IsVerified
	}

	dto := &dto.ProfileDTO{
		ID:             profile.ID,
		UserID:         profile.UserID,
		Username:       stringValue(profile.Username),
		Bio:            profile.Bio,
		AvatarURL:      resolveSelfAvatar(profile.AvatarURL),
		CoverPhotoURL:  mediaresolve.ResolveOptional(profile.CoverPhotoURL),
		Gender:         profile.Gender,
		City:           profile.City,
		Province:       profile.Province,
		PreferredLang:  preferredLang,
		LocaleVersion:  profile.LocaleVersion,
		LastActiveAt:   profile.LastActiveAt,
		FollowersCount: profile.FollowersCount,
		FollowingCount: profile.FollowingCount,
		IsVerified:     isVerified,
		SocialMedia:    socialMediaDTOFromMap(profile.SocialMedia),
	}

	return dto
}

// socialMediaDTOFromMap converts the persisted user_profiles.social_media
// jsonb map into the wire DTO. Returns nil when no handle is present so the
// object is omitted (presence = visible).
func socialMediaDTOFromMap(m map[string]interface{}) *dto.SocialMediaDTO {
	if len(m) == 0 {
		return nil
	}
	out := &dto.SocialMediaDTO{
		InstagramHandle: mapStringValue(m, "instagram_handle"),
		FacebookHandle:  mapStringValue(m, "facebook_handle"),
		TwitterHandle:   mapStringValue(m, "twitter_handle"),
		TiktokHandle:    mapStringValue(m, "tiktok_handle"),
	}
	if out.InstagramHandle == nil && out.FacebookHandle == nil &&
		out.TwitterHandle == nil && out.TiktokHandle == nil {
		return nil
	}
	return out
}

// mapStringValue returns a trimmed non-empty string from a JSON map, else nil.
func mapStringValue(m map[string]interface{}, key string) *string {
	v, ok := m[key]
	if !ok {
		return nil
	}
	s, ok := v.(string)
	if !ok {
		return nil
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

func stringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// publicSellerTier returns the seller tier for public profile display, or nil
// when the badge should be hidden.
//
// Delegates to publiccard.GatedSellerTier — the single canonical 4-gate policy
// shared by profile, for_sale, and auction surfaces:
//  1. Feature flag ENABLE_PUBLIC_SELLER_TIER_PROFILE is set to true/1/yes
//  2. User-identity lifecycle is "active" (not suspended/banned/deleted)
//  3. Seller has market authority (HasProfile + HasActiveSubscription)
//  4. Tier is "pro" or "elite" (Basic is never shown publicly)
//
// Gate 3 maps HasMarketAuthority to the "active"/"unavailable" trust lifecycle
// string that GatedSellerTier expects. Behaviorally identical to the previous
// inline implementation; unified here to prevent future policy divergence.
func publicSellerTier(userLifecycle string, seller *SellerState) *string {
	// Coarsen seller state into the string primitives GatedSellerTier expects.
	tier := ""
	if seller != nil && seller.Tier != nil {
		tier = *seller.Tier
	}
	// Gate 3 for profile surface: market authority (profile + active subscription).
	// Coarsen to "active" / "unavailable" so the shared gate can evaluate it.
	trustLifecycle := "unavailable"
	if seller != nil && seller.HasMarketAuthority {
		trustLifecycle = "active"
	}
	return publiccard.GatedSellerTier(tier, userLifecycle, trustLifecycle)
}
