package http

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	ratingApp "github.com/hishumi/backend/internal/commerce/order/rating/application"
	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	paymentmethodrepo "github.com/hishumi/backend/internal/commerce/paymentmethod/infrastructure/repository"
	"github.com/hishumi/backend/internal/commerce/seller/entity"
	sellerRepoImpl "github.com/hishumi/backend/internal/commerce/seller/infrastructure/repository"
	sellerRepo "github.com/hishumi/backend/internal/commerce/seller/repository"
	subscriptionApp "github.com/hishumi/backend/internal/commerce/subscription/application"
	subscriptionEntity "github.com/hishumi/backend/internal/commerce/subscription/entity"
	subscriptionRepo "github.com/hishumi/backend/internal/commerce/subscription/repository"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	userRepo "github.com/hishumi/backend/internal/identity/user/repository"
	paymentApp "github.com/hishumi/backend/internal/integration/payment/application"
	paymentRepository "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// SellerHandler handles HTTP requests for seller profile and subscription read operations.
//
// LEDGER LOCKDOWN: seller domain CANNOT access ledger directly
// All ledger operations MUST go through FinanceService
//
// RATING DOMAIN BOUNDARY: seller domain CANNOT access order_ratings table directly
// All rating operations MUST go through RatingReader interface (read-only access)
//
// SINGLE SOURCE OF TRUTH: Uses shared SellerOnboardingService for validation
type SellerHandler struct {
	subscriptionService *subscriptionApp.SubscriptionService
	db                  *db.DB
	log                 *zap.Logger
	financeService      *financeapp.FinanceService
	ratingReader        ratingApp.RatingReader // Interface-based access (read-only)
	userRepo            userRepo.UserRepository
	sellerRepo          sellerRepo.SellerRepository
	onboardingService   *subscriptionApp.SellerOnboardingService // ← SINGLE SOURCE OF TRUTH

	// Subscription payment initiation deps
	paymentRepo       subscriptionPaymentRepository
	paymentMethodRepo paymentMethodRepository
	snapService       subscriptionSnapService
	subRepo           subscriptionRepo.SellerSubscriptionRepository

	// withdrawalFeeProvider returns the canonical configured seller withdrawal
	// fee (admin-configurable, Rp0 allowed) for the seller earnings display
	// surface. Wired post-construction via SetWithdrawalFeeProvider.
	withdrawalFeeProvider financeapp.WithdrawalFeeProvider
}

type subscriptionPaymentRepository interface {
	FindPendingSubscriptionPayment(ctx context.Context, tx db.Tx, userID uuid.UUID) (*paymentRepository.Payment, error)
	CreatePayment(ctx context.Context, tx db.Tx, input paymentRepository.CreatePaymentInput) (*paymentRepository.Payment, error)
	UpdatePaymentURL(ctx context.Context, tx db.Tx, paymentID uuid.UUID, paymentURL string) error
	// MarkAsFailed terminalizes a superseded pending payment when the seller
	// changes the selected payment method (Owner decision: a different method
	// must not silently reuse the stale pending payment).
	MarkAsFailed(ctx context.Context, tx db.Tx, paymentID uuid.UUID, status string) error
}

// paymentMethodRepository defines the canonical payment method lookups
// required by subscription payment creation (PMF-02).
type paymentMethodRepository interface {
	GetByCode(ctx context.Context, tx db.Tx, code string) (*paymentmethodentity.Method, error)
	ListEnabled(ctx context.Context, tx db.Tx) ([]paymentmethodentity.Method, error)
}

// subscriptionSnapService is the canonical Snap creation surface consumed by
// subscription initiation. Implemented by *paymentApp.SnapService — the ONE
// Snap creation authority shared with product and billing payments.
type subscriptionSnapService interface {
	CreateSession(in paymentApp.SnapSessionInput) (string, error)
}

// NewSellerHandler creates a new SellerHandler.
func NewSellerHandler(
	subscriptionService *subscriptionApp.SubscriptionService,
	db *db.DB,
	log *zap.Logger,
	userRepo userRepo.UserRepository,
	sellerRepo sellerRepo.SellerRepository,
	onboardingService *subscriptionApp.SellerOnboardingService,
	paymentRepo *paymentRepository.PaymentRepository,
	snapService *paymentApp.SnapService,
	subRepo subscriptionRepo.SellerSubscriptionRepository,
) *SellerHandler {
	if log == nil {
		log = zap.NewNop()
	}

	// RATING DOMAIN BOUNDARY: Use factory to get rating reader interface
	ratingFactory := ratingApp.NewRatingDomainFactory()

	return &SellerHandler{
		subscriptionService: subscriptionService,
		db:                  db,
		log:                 log,
		financeService:      financeapp.NewFinanceService(),
		ratingReader:        ratingFactory.GetReader(),
		userRepo:            userRepo,
		sellerRepo:          sellerRepo,
		onboardingService:   onboardingService,
		paymentRepo:         paymentRepo,
		snapService:         snapService,
		subRepo:             subRepo,
	}
}

// SetPaymentMethodRepository wires the canonical payment method authority
// into the subscription payment initiation path (PMF-02). Must be called
// at boot; nil → subscription initiation rejects all requests.
func (h *SellerHandler) SetPaymentMethodRepository(repo paymentMethodRepository) {
	h.paymentMethodRepo = repo
}

// SetWithdrawalFeeProvider wires the canonical configured seller withdrawal
// fee authority into the seller earnings surface (same authority as
// WithdrawService). Must be called at boot; nil → earnings fail-closes.
func (h *SellerHandler) SetWithdrawalFeeProvider(p financeapp.WithdrawalFeeProvider) {
	h.withdrawalFeeProvider = p
}

// SellerProfileResponse represents the seller profile response.
type SellerProfileResponse struct {
	ID                  uuid.UUID   `json:"id"`
	UserID              uuid.UUID   `json:"user_id"`
	StoreName           string      `json:"store_name"`
	StoreImageURL       *string     `json:"store_image_url"`
	StoreImageUpdatedAt *string     `json:"store_image_updated_at,omitempty"`
	StoreImageVersion   int64       `json:"store_image_version"`
	Tier                entity.Tier `json:"tier"`
	CreatedAt           string      `json:"created_at"`
	UpdatedAt           string      `json:"updated_at"`
}

// SubscriptionResponse represents the seller subscription response.
type SubscriptionResponse struct {
	ID           uuid.UUID                 `json:"id"`
	UserID       uuid.UUID                 `json:"user_id"`
	Status       subscriptionEntity.Status `json:"status"`
	StartedAt    string                    `json:"started_at"`
	ExpiresAt    string                    `json:"expires_at"`
	DurationDays int                       `json:"duration_days"`
	AmountPaid   int64                     `json:"amount_paid"`
	Currency     string                    `json:"currency"`
	PaymentID    uuid.UUID                 `json:"payment_id"`
	CreatedAt    string                    `json:"created_at"`
	UpdatedAt    string                    `json:"updated_at"`
}

// SubscriptionConfigResponse represents the seller subscription pricing config.
type SubscriptionConfigResponse struct {
	ID                  uuid.UUID `json:"id"`
	YearlyFeeRupiah     int64     `json:"yearly_fee_rupiah"`
	DurationDays        int       `json:"duration_days"`
	RenewalReminderDays int       `json:"renewal_reminder_days"`
	Enabled             bool      `json:"enabled"`
	CreatedAt           string    `json:"created_at"`
}

func subscriptionConfigToResponse(
	config *subscriptionEntity.SellerSubscriptionConfig,
) *SubscriptionConfigResponse {
	return &SubscriptionConfigResponse{
		ID:                  config.ID,
		YearlyFeeRupiah:     config.YearlyFeeRupiah,
		DurationDays:        config.DurationDays,
		RenewalReminderDays: config.RenewalReminderDays,
		Enabled:             config.Enabled,
		CreatedAt:           config.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

// OnboardingRequest represents the seller onboarding request.
type OnboardingRequest struct {
	StoreName     string  `json:"store_name" binding:"required"`
	StoreImageURL *string `json:"store_image_url"`
}

// OnboardingResponse represents the seller onboarding response.
type OnboardingResponse struct {
	ProfileID            uuid.UUID   `json:"profile_id"`
	UserID               uuid.UUID   `json:"user_id"`
	StoreName            string      `json:"store_name"`
	Tier                 entity.Tier `json:"tier"`
	RequiresVerification []string    `json:"requires_verification"`
}

// GetProfile handles GET /api/v1/seller/profile
//
// Returns the seller profile for the authenticated user.
// If the user has no seller profile, returns 404.
func (h *SellerHandler) GetProfile(c *gin.Context) {
	ctx := c.Request.Context()

	// Get user ID from context (set by auth middleware)
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	// Get seller profile using SubscriptionService
	profile, err := h.subscriptionService.GetSellerProfile(ctx, userID)
	if err != nil {
		h.log.Error("Failed to get seller profile",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve seller profile")
		return
	}

	if profile == nil {
		response.NotFound(c, "Seller profile not found")
		return
	}

	// Map to response DTO
	var imageUpdatedAt *string
	if profile.StoreImageUpdatedAt != nil {
		s := profile.StoreImageUpdatedAt.Format("2006-01-02T15:04:05Z07:00")
		imageUpdatedAt = &s
	}
	resp := SellerProfileResponse{
		ID:                  profile.ID,
		UserID:              profile.UserID,
		StoreName:           profile.StoreName,
		StoreImageURL:       profile.StoreImageURL,
		StoreImageUpdatedAt: imageUpdatedAt,
		// StoreImageVersion is the optimistic-concurrency token the client
		// must echo back as expected_store_image_version on photo changes.
		// Without it on the read path no client can satisfy the write
		// contract (PATCH always 409s on photo changes).
		StoreImageVersion: profile.StoreImageVersion,
		Tier:              profile.Tier,
		CreatedAt:         profile.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:         profile.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}

	response.Success(c, resp)
}

// validateSellerStoreImageStorageKey validates the canonical store image storage key.
// Canonical form is exactly "images/stores/{userID}.jpg" owned by the caller.
// Absolute URLs (https://...), path traversal, or cross-user keys are rejected.
func validateSellerStoreImageStorageKey(raw string, userID uuid.UUID) error {
	expected := "images/stores/" + userID.String() + ".jpg"
	if raw != expected {
		return fmt.Errorf("store_image_url must be %s", expected)
	}
	// Defensive: reject traversal even though exact match already covers it.
	if len(raw) >= 2 {
		for i := 0; i+1 < len(raw); i++ {
			if raw[i] == '.' && raw[i+1] == '.' {
				return fmt.Errorf("store_image_url must be %s", expected)
			}
		}
	}
	return nil
}

// UpdateProfileRequest is the PATCH /seller/profile request body.
//
// StoreImageURL semantics: nil = no change; "" = clear (photo removal);
// non-empty = set to new key. When StoreImageURL is non-nil (photo change
// or removal), ExpectedStoreImageVersion is REQUIRED and must match the
// current store_image_version, otherwise the request is rejected with 409.
type UpdateProfileRequest struct {
	StoreName     *string `json:"store_name"`
	StoreImageURL *string `json:"store_image_url"`
	// ExpectedStoreImageVersion is the optimistic-concurrency token for
	// photo changes. Must equal the current store_image_version when
	// StoreImageURL is provided. Ignored for name-only updates.
	ExpectedStoreImageVersion *int64 `json:"expected_store_image_version"`
}

// UpdateProfile handles PATCH /api/v1/seller/profile
//
// Canonical seller/store identity writer. Updates store_name and/or store_image_url atomically.
// Requires an existing seller profile (must have onboarded). Validates canonical storage key
// "images/stores/{userID}.jpg" for image (not absolute URL).
// On success bumps store_image_updated_at when image changes.
func (h *SellerHandler) UpdateProfile(c *gin.Context) {
	ctx := c.Request.Context()
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}
	var req UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	if req.StoreName == nil && req.StoreImageURL == nil {
		response.BadRequest(c, "store_name or store_image_url is required")
		return
	}
	if req.StoreName != nil && *req.StoreName == "" {
		response.BadRequest(c, "store_name is required")
		return
	}
	if req.StoreImageURL != nil && *req.StoreImageURL != "" {
		if err := validateSellerStoreImageStorageKey(*req.StoreImageURL, userID); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
	}
	var updated *entity.SellerProfile
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		p, err := h.sellerRepo.UpdateSellerProfileTx(ctx, tx, userID, req.StoreName, req.StoreImageURL, req.ExpectedStoreImageVersion)
		if err != nil {
			return err
		}
		updated = p
		return nil
	})
	if err != nil {
		if err.Error() == "seller profile not found" {
			response.NotFound(c, "Seller profile not found")
			return
		}
		// Optimistic concurrency and cleanup-claim conflicts → 409.
		if errors.Is(err, sellerRepoImpl.ErrStaleStoreImageVersion) ||
			errors.Is(err, sellerRepoImpl.ErrStoreImageVersionRequired) ||
			errors.Is(err, sellerRepoImpl.ErrStoreImageKeyClaimed) {
			response.Error(c, 409, "STORE_IMAGE_CONFLICT", err.Error())
			return
		}
		if err.Error() == "store_name is required" || strings.HasPrefix(err.Error(), "store_image_url must") {
			response.BadRequest(c, err.Error())
			return
		}
		h.log.Error("Failed to update seller profile", zap.String("user_id", userID.String()), zap.Error(err))
		response.InternalServerError(c, "Failed to update seller profile")
		return
	}
	var imageUpdatedAt *string
	if updated.StoreImageUpdatedAt != nil {
		s := updated.StoreImageUpdatedAt.Format("2006-01-02T15:04:05Z07:00")
		imageUpdatedAt = &s
	}
	resp := SellerProfileResponse{
		ID:                  updated.ID,
		UserID:              updated.UserID,
		StoreName:           updated.StoreName,
		StoreImageURL:       updated.StoreImageURL,
		StoreImageUpdatedAt: imageUpdatedAt,
		StoreImageVersion:   updated.StoreImageVersion,
		Tier:                updated.Tier,
		CreatedAt:           updated.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:           updated.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	response.Success(c, resp)
}

// Onboarding handles POST /api/v1/seller/onboarding
//
// Creates or retrieves a seller profile for the authenticated user.
//
// STRICT MODE IDEMPOTENCY:
// - If profile exists: Return existing profile (IGNORE new store_name)
// - If profile doesn't exist: Create new profile after validation
// - Multiple concurrent requests with different store_name: First one wins
//
// Validation Requirements:
// - verified email
// - username exists
// - phone_number exists: User must have a phone number set
// - address exists: User must have a location set in their profile
//
// Returns:
// - 200: Profile created or already exists
// - 400: Validation failed with missing requirements
// - 401: User not authenticated
// - 500: Server error
//
// SINGLE SOURCE OF TRUTH: Uses shared SellerOnboardingService for validation
// ROW LOCKING: Uses GetByUserIDForUpdate to prevent race conditions
func (h *SellerHandler) Onboarding(c *gin.Context) {
	ctx := c.Request.Context()

	// Get user ID from context (set by auth middleware)
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	// Parse request body
	var req OnboardingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}

	// Validate store_name
	if req.StoreName == "" {
		response.BadRequest(c, "store_name is required")
		return
	}
	// Validate store_image_url if provided (optional field, null is valid)
	// Canonical: storage key "images/stores/{userID}.jpg", not absolute URL.
	if req.StoreImageURL != nil && *req.StoreImageURL != "" {
		if err := validateSellerStoreImageStorageKey(*req.StoreImageURL, userID); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
	}

	var existingProfile *entity.SellerProfile
	var missingRequirements []string

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		// STRICT MODE: Lock seller profile row to prevent concurrent onboarding
		// Step 1: Check if seller profile already exists (IDEMPOTENCY FIRST)
		profile, err := h.sellerRepo.GetByUserIDForUpdate(ctx, tx, userID)
		if err != nil {
			return err
		}
		existingProfile = profile

		// Step 2: If no existing profile, validate onboarding requirements
		// SINGLE SOURCE OF TRUTH: Uses shared SellerOnboardingService (already locks user row)
		if existingProfile == nil {
			missingRequirements = h.onboardingService.ValidateOnboardingWithoutProfile(ctx, tx, userID)

			// Step 3: If validation passed, create or fetch the seller profile
			// atomically. ON CONFLICT DO NOTHING prevents a race from turning
			// into a duplicate-key 500 when multiple requests validate at once.
			if len(missingRequirements) == 0 {
				profile, err := h.sellerRepo.EnsureProfileExistsTxWithImage(ctx, tx, userID, req.StoreName, req.StoreImageURL)
				if err != nil {
					return err
				}

				// Step 4: Seed the user_verifications lifecycle row at
				// status=not_submitted. Become Seller opens selling authority
				// (subscription gate); payout authority requires a separate
				// verification approval. Seeding here guarantees the
				// canonical lifecycle row exists exactly once per user and
				// keeps the WithdrawService gate well-defined (it reads
				// status=approved). ON CONFLICT DO NOTHING makes the seed
				// idempotent against any future path that may also seed.
				if _, err := tx.Exec(ctx, `
					INSERT INTO user_verifications (user_id, status)
					VALUES ($1, 'not_submitted')
					ON CONFLICT (user_id) DO NOTHING
				`, userID); err != nil {
					return err
				}

				existingProfile = profile
			}
		}

		return nil
	})

	if err != nil {
		h.log.Error("Failed to process seller onboarding",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to process onboarding")
		return
	}

	// If there are missing requirements, return them
	if len(missingRequirements) > 0 {
		resp := OnboardingResponse{
			RequiresVerification: missingRequirements,
		}
		response.ErrorWithDetails(c, 400, "MISSING_REQUIREMENTS", "Missing verification requirements", resp)
		return
	}

	// Return success with profile details
	resp := OnboardingResponse{
		ProfileID:            existingProfile.ID,
		UserID:               existingProfile.UserID,
		StoreName:            existingProfile.StoreName,
		Tier:                 existingProfile.Tier,
		RequiresVerification: []string{},
	}

	response.Success(c, resp)
}

// GetSubscription handles GET /api/v1/seller/subscription
//
// Returns the active subscription for the authenticated user.
// If the user has no active subscription, returns 404.
func (h *SellerHandler) GetSubscription(c *gin.Context) {
	ctx := c.Request.Context()

	// Get user ID from context (set by auth middleware)
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	// Get active subscription using SubscriptionService
	subscription, err := h.subscriptionService.GetActiveSubscription(ctx, userID)
	if err != nil {
		h.log.Error("Failed to get seller subscription",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve seller subscription")
		return
	}

	if subscription == nil {
		response.NotFound(c, "No active subscription found")
		return
	}

	// Map to response DTO
	resp := SubscriptionResponse{
		ID:           subscription.ID,
		UserID:       subscription.UserID,
		Status:       subscription.Status,
		StartedAt:    subscription.StartedAt.Format("2006-01-02T15:04:05Z07:00"),
		ExpiresAt:    subscription.ExpiresAt.Format("2006-01-02T15:04:05Z07:00"),
		DurationDays: subscription.DurationDays,
		AmountPaid:   subscription.AmountPaid.Int64(),
		Currency:     subscription.Currency,
		PaymentID:    subscription.PaymentID,
		CreatedAt:    subscription.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:    subscription.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}

	response.Success(c, resp)
}

// GetSubscriptionConfig handles GET /api/v1/seller/subscription/config
//
// Returns the currently active seller subscription config for authenticated users.
// This powers the seller onboarding package disclosure step.
func (h *SellerHandler) GetSubscriptionConfig(c *gin.Context) {
	ctx := c.Request.Context()

	var config *SubscriptionConfigResponse
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		entity, err := h.subRepo.GetActiveConfig(ctx, tx)
		if err != nil {
			return err
		}
		if entity != nil {
			config = subscriptionConfigToResponse(entity)
		}
		return nil
	})
	if err != nil {
		h.log.Error("Failed to get seller subscription config", zap.Error(err))
		response.InternalServerError(c, "Failed to retrieve subscription config")
		return
	}
	if config == nil {
		response.NotFound(c, "No active subscription config found")
		return
	}

	response.Success(c, gin.H{"config": config})
}

// ============================================================================
// SUBSCRIPTION PAYMENT INITIATION
// ============================================================================

// InitiateSubscriptionPaymentRequest is the request body for subscription
// payment initiation. payment_method_code is REQUIRED — there is no silent
// default, no first-enabled-method fallback, and no backend auto-selection.
type InitiateSubscriptionPaymentRequest struct {
	PaymentMethodCode string `json:"payment_method_code" binding:"required"`
}

// InitiateSubscriptionPaymentResponse represents the response for initiating
// a subscription payment via Midtrans Snap.
type InitiateSubscriptionPaymentResponse struct {
	PaymentID   uuid.UUID `json:"payment_id"`
	PaymentURL  string    `json:"payment_url"`
	GrossAmount int64     `json:"gross_amount"`
	ExpiredAt   string    `json:"expired_at"`
}

func buildInitiateSubscriptionPaymentResponse(payment *paymentRepository.Payment, paymentURL string) *InitiateSubscriptionPaymentResponse {
	return &InitiateSubscriptionPaymentResponse{
		PaymentID:   payment.ID,
		PaymentURL:  paymentURL,
		GrossAmount: payment.GrossAmount.Int64(),
		ExpiredAt:   payment.ExpiredAt.Format(time.RFC3339),
	}
}

// writeSubscriptionInitiationError maps canonical subscription-initiation
// errors to the correct HTTP status. It returns true when it has written a
// response, and false when the error is not a recognized client-input error
// (the caller then logs and returns 500).
//
// PMF-02: an unknown or disabled payment method is client input and must be
// 400, mirroring the canonical CreatePayment (PASS_18V) and billing payment
// handlers. Before this mapping both cases collapsed into 500 with the
// sentinel discarded by a non-wrapping error.
func writeSubscriptionInitiationError(c *gin.Context, err error, paymentMethodCode string) bool {
	switch {
	case errors.Is(err, paymentmethodrepo.ErrMethodNotFound):
		response.BadRequest(c, fmt.Sprintf("Unknown payment method: %s", paymentMethodCode))
		return true
	case errors.Is(err, paymentmethodentity.ErrMethodDisabled):
		response.BadRequest(c, fmt.Sprintf("Payment method is disabled: %s", paymentMethodCode))
		return true
	default:
		return false
	}
}

func (h *SellerHandler) initiateSubscriptionPaymentTx(c *gin.Context, ctx context.Context, tx db.Tx, userID uuid.UUID, paymentMethodCode string) (*InitiateSubscriptionPaymentResponse, error) {
	// Step 1: Validate onboarding — seller_profile must exist.
	// Mobile calls POST /seller/onboarding first (identity before authority).
	if err := h.onboardingService.ValidateOnboarding(ctx, tx, userID); err != nil {
		return nil, err
	}

	// Step 2: Load active subscription config (admin-seeded principal)
	config, err := h.subRepo.GetActiveConfig(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("get active config: %w", err)
	}
	if config == nil {
		response.Error(c, 503, "NO_ACTIVE_CONFIG",
			"Konfigurasi langganan tidak tersedia")
		return nil, nil
	}

	// Step 2b: Load and validate payment method (PMF-02).
	// payment_method_code is REQUIRED — no silent default, no fallback.
	// Failures are wrapped with the canonical sentinels so the HTTP layer can
	// map unknown/disabled methods to 400 (the PMF-01 and PASS_18V pattern)
	// instead of collapsing every failure into a 500.
	if h.paymentMethodRepo == nil {
		return nil, fmt.Errorf("payment method repository not configured")
	}
	method, err := h.paymentMethodRepo.GetByCode(ctx, tx, paymentMethodCode)
	if err != nil {
		if errors.Is(err, paymentmethodrepo.ErrMethodNotFound) {
			return nil, fmt.Errorf("%w: %s", paymentmethodrepo.ErrMethodNotFound, paymentMethodCode)
		}
		return nil, fmt.Errorf("load payment method: %w", err)
	}
	if !method.Enabled {
		return nil, fmt.Errorf("%w: %s", paymentmethodentity.ErrMethodDisabled, method.Code)
	}

	// Step 2c: Calculate payment-method fee from canonical authority.
	// F = CalculateFee(A, method), where A = subscription principal.
	principal := config.YearlyFeeRupiah
	fee, err := paymentmethodentity.CalculateFee(money.New(principal), *method)
	if err != nil {
		return nil, fmt.Errorf("calculate payment fee: %w", err)
	}

	// Step 3: Idempotency — return existing pending payment if found.
	existingPayment, err := h.paymentRepo.FindPendingSubscriptionPayment(ctx, tx, userID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("find pending subscription payment: %w", err)
	}

	if existingPayment != nil {
		sameMethod := existingPayment.PaymentMethodCode != nil &&
			*existingPayment.PaymentMethodCode == method.Code
		if sameMethod {
			// Idempotent reuse of the immutable M1/F1 snapshot.
			if existingPayment.PaymentURL != nil && *existingPayment.PaymentURL != "" {
				return buildInitiateSubscriptionPaymentResponse(existingPayment, *existingPayment.PaymentURL), nil
			}
			paymentURL, snapErr := h.createSubscriptionSnapSession(existingPayment, method.MidtransChannels)
			if snapErr != nil {
				return nil, snapErr
			}
			if err := h.paymentRepo.UpdatePaymentURL(ctx, tx, existingPayment.ID, paymentURL); err != nil {
				return nil, fmt.Errorf("update payment URL: %w", err)
			}
			return buildInitiateSubscriptionPaymentResponse(existingPayment, paymentURL), nil
		}

		// Owner decision (pending subscription method change): a DIFFERENT
		// method must not silently reuse the stale pending payment. Terminalize
		// the superseded payment (immutable history, no duplicate settlement)
		// and create a fresh canonical payment below.
		if err := h.paymentRepo.MarkAsFailed(ctx, tx, existingPayment.ID, paymentRepository.PaymentStatusCancel); err != nil {
			return nil, fmt.Errorf("supersede stale pending subscription payment: %w", err)
		}
	}

	// Step 4: Create payment row with immutable snapshot (PMF-02).
	// gross_amount = A + F, service_fee_amount = F, payment_method_code = M,
	// subscription_duration_days = purchased entitlement length.
	paymentNumber := fmt.Sprintf("PAY-SUB-%d", time.Now().UnixNano())
	midtransOrderID := fmt.Sprintf("LAB-SUB-%s", uuid.New().String())
	grossAmount := money.New(principal).Add(fee) // A + F
	expiredAt := time.Now().Add(24 * time.Hour)  // 24h payment window
	// OWNER DECISION: snapshot the purchased duration at initiation. A later
	// config change must not alter an already-purchased entitlement.
	durationDays := config.DurationDays

	refID := userID // reference_id = userID for subscriptions
	payment, err := h.paymentRepo.CreatePayment(ctx, tx, paymentRepository.CreatePaymentInput{
		UserID:                   userID,
		PaymentNumber:            paymentNumber,
		MidtransOrderID:          midtransOrderID,
		GrossAmount:              grossAmount,
		ServiceFeeAmount:         fee,
		ReferenceType:            paymentRepository.ReferenceTypeSubscription,
		ReferenceID:              &refID,
		ExpiredAt:                expiredAt,
		PaymentMethodCode:        &paymentMethodCode,
		SubscriptionDurationDays: &durationDays,
	})
	if err != nil {
		return nil, fmt.Errorf("create payment: %w", err)
	}

	// Step 5: Create the Snap session through the ONE canonical authority.
	// Gateway gross MUST equal payment.GrossAmount — NOT config directly.
	paymentURL, err := h.createSubscriptionSnapSession(payment, method.MidtransChannels)
	if err != nil {
		return nil, err
	}

	// Step 6: Store redirect URL on payment row
	if err := h.paymentRepo.UpdatePaymentURL(ctx, tx, payment.ID, paymentURL); err != nil {
		return nil, fmt.Errorf("update payment URL: %w", err)
	}

	return buildInitiateSubscriptionPaymentResponse(payment, paymentURL), nil
}

// createSubscriptionSnapSession creates the subscription's Midtrans Snap session
// through the canonical SnapService (ONE Snap creation authority). Channels come
// only from the canonical method row.
func (h *SellerHandler) createSubscriptionSnapSession(
	payment *paymentRepository.Payment,
	channels []string,
) (string, error) {
	if h.snapService == nil {
		return "", fmt.Errorf("snap service not configured")
	}
	return h.snapService.CreateSession(paymentApp.SnapSessionInput{
		MidtransOrderID: payment.MidtransOrderID,
		GrossAmount:     payment.GrossAmount.Int64(),
		ExpiredAt:       payment.ExpiredAt,
		OrderNumber:     payment.PaymentNumber,
		ItemName:        "Langganan Penjual 1 Tahun",
		EnabledPayments: channels,
		Now:             time.Now(),
	})
}

// InitiateSubscriptionPayment handles POST /api/v1/seller/subscription/initiate
//
// Creates a Midtrans Snap payment for a seller subscription purchase or renewal.
//
// Flow:
//  1. Validates onboarding (seller_profile must already exist via POST /seller/onboarding)
//  2. Loads active subscription config (admin-seeded principal A)
//  3. Loads and validates the REQUIRED payment_method_code (unknown/disabled → 400)
//  4. Calculates the canonical payment-method fee F = CalculateFee(A, method)
//  5. Returns the existing pending payment if one exists (idempotent reuse of its
//     immutable M1/F1 snapshot — a newly selected method does NOT supersede it)
//  6. Creates payment row + Midtrans Snap token with the A+F snapshot
//  7. Returns payment_url for client redirect
//
// Renewal is intentionally not window-gated here: the canonical renewal
// stacking logic lives in SubscriptionPaymentService, which appends the new
// entitlement interval at the chain end.
//
// The actual subscription activation happens asynchronously via Midtrans webhook
// → PaymentWebhookService STEP 8f → SubscriptionPaymentService.ProcessSuccessfulPayment.
func (h *SellerHandler) InitiateSubscriptionPayment(c *gin.Context) {
	ctx := c.Request.Context()

	// Auth: extract userID from context
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	// Parse request body — payment_method_code is REQUIRED (PMF-02).
	var req InitiateSubscriptionPaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "payment_method_code is required")
		return
	}

	var result *InitiateSubscriptionPaymentResponse

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		initResult, err := h.initiateSubscriptionPaymentTx(c, ctx, tx, userID, req.PaymentMethodCode)
		if err != nil {
			var onboardingErr *subscriptionApp.ErrOnboardingIncomplete
			if errors.As(err, &onboardingErr) {
				response.ErrorWithDetails(c, 400, "MISSING_REQUIREMENTS",
					"Missing verification requirements",
					map[string]interface{}{"requires_verification": onboardingErr.MissingRequirements})
				return nil
			}
			return err
		}

		result = initResult
		return nil
	})

	if err != nil {
		// Canonical input-validation mapping: an unknown or disabled payment
		// method is a client error, not a server fault. The sentinels are the
		// same ones used by the canonical CreatePayment / billing payment handlers.
		if writeSubscriptionInitiationError(c, err, req.PaymentMethodCode) {
			return
		}
		h.log.Error("Failed to initiate subscription payment",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to initiate subscription payment")
		return
	}

	// If result is nil, the response was already sent inside the tx (error responses)
	if result != nil {
		response.Success(c, result)
	}
}

// ============================================================================
// SUBSCRIPTION PAYMENT METHOD DISCLOSURE (PMF-02)
// ============================================================================

// SubscriptionPaymentMethodOption is one selectable payment method for a
// subscription payment, carrying the backend-calculated fee and gross amount
// for the CURRENT active subscription principal A. Vocabulary mirrors the
// payment snapshot columns (service_fee_amount, gross_amount) so the client
// renders exactly what will be snapshotted at initiation.
type SubscriptionPaymentMethodOption struct {
	MethodCode       string                                   `json:"method_code"`
	DisplayName      string                                   `json:"display_name"`
	ServiceFeeAmount int64                                    `json:"service_fee_amount"`
	GrossAmount      int64                                    `json:"gross_amount"`
	FeeDisclosure    paymentmethodentity.PaymentFeeDisclosure `json:"fee_disclosure"`
}

// SubscriptionPaymentMethodsResponse is the disclosure payload for the seller
// method picker: the principal A plus every enabled method with F and A+F.
type SubscriptionPaymentMethodsResponse struct {
	PrincipalAmount int64                             `json:"principal_amount"`
	Currency        string                            `json:"currency"`
	Methods         []SubscriptionPaymentMethodOption `json:"methods"`
}

// buildSubscriptionPaymentMethodOptions computes, per enabled method, the
// canonical fee F = CalculateFee(A, method) and the resulting gross A+F for the
// subscription principal A. Methods with an invalid fee formula are skipped
// (onInvalid receives the code and cause) rather than failing the whole list,
// matching GET /payments/methods. Pure function, so the fee math is provable
// without a database.
func buildSubscriptionPaymentMethodOptions(
	principal money.Money,
	methods []paymentmethodentity.Method,
	onInvalid func(code string, err error),
) []SubscriptionPaymentMethodOption {
	options := make([]SubscriptionPaymentMethodOption, 0, len(methods))
	for _, m := range methods {
		fee, err := paymentmethodentity.CalculateFee(principal, m)
		if err != nil {
			if onInvalid != nil {
				onInvalid(m.Code, err)
			}
			continue
		}
		options = append(options, SubscriptionPaymentMethodOption{
			MethodCode:       m.Code,
			DisplayName:      m.DisplayName,
			ServiceFeeAmount: fee.Int64(),
			GrossAmount:      principal.Add(fee).Int64(),
			FeeDisclosure:    paymentmethodentity.NewPaymentFeeDisclosure(principal, m),
		})
	}
	return options
}

// GetSubscriptionPaymentMethods handles GET /api/v1/seller/subscription/payment-methods
//
// This is the subscription-scoped sibling of GET /payments/methods (which is
// order-scoped and computes the fee on an order's buyer base). The seller must
// explicitly choose a method before POST /seller/subscription/initiate, and the
// client never computes a fee — the backend is the sole fee authority.
//
// Fee authority: F = CalculateFee(A, method) where A = the active
// seller_subscription_configs.yearly_fee_rupiah. Disabled methods are excluded
// by ListEnabled, so a method returned here is always acceptable to initiation.
//
// Requires an authenticated account only (no seller authority, no onboarding)
// so the upgrade wizard can render the picker before onboarding completes.
func (h *SellerHandler) GetSubscriptionPaymentMethods(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var result *SubscriptionPaymentMethodsResponse

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		config, err := h.subRepo.GetActiveConfig(ctx, tx)
		if err != nil {
			return fmt.Errorf("get active config: %w", err)
		}
		if config == nil {
			response.Error(c, 503, "NO_ACTIVE_CONFIG",
				"Konfigurasi langganan tidak tersedia")
			return nil
		}

		if h.paymentMethodRepo == nil {
			return fmt.Errorf("payment method repository not configured")
		}
		methods, err := h.paymentMethodRepo.ListEnabled(ctx, tx)
		if err != nil {
			return fmt.Errorf("list enabled payment methods: %w", err)
		}

		principal := money.New(config.YearlyFeeRupiah)
		options := buildSubscriptionPaymentMethodOptions(principal, methods, func(code string, err error) {
			h.log.Warn("Skipping payment method with invalid fee formula",
				zap.String("method_code", code),
				zap.Error(err),
			)
		})

		result = &SubscriptionPaymentMethodsResponse{
			PrincipalAmount: principal.Int64(),
			Currency:        "IDR",
			Methods:         options,
		}
		return nil
	})

	if err != nil {
		h.log.Error("Failed to list subscription payment methods",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to load payment methods")
		return
	}

	if result != nil {
		response.Success(c, result)
	}
}

// SellerEarningsResponse represents the canonical seller earnings response.
//
// Money fields are integer Rupiah units.
type SellerEarningsResponse struct {
	LifetimeEarnings    int64 `json:"lifetime_earnings"`
	AvailableBalance    int64 `json:"available_balance"`
	TotalWithdrawn      int64 `json:"total_withdrawn"`
	WithdrawalFeeAmount int64 `json:"withdrawal_fee_amount"`
}

// GetEarnings handles GET /api/v1/seller/earnings
//
// Returns the canonical seller earnings snapshot:
//   - lifetime_earnings: net released earnings after commission, minus
//     post-release refund_reversal debits
//   - available_balance: current SELLER_PAYABLE balance (withdrawable)
//   - total_withdrawn: gross amount of completed/settled withdrawals
//   - withdrawal_fee_amount: configured withdrawal fee
//
// Authority: FinanceService.GetSellerEarningsSnapshot. The handler owns no
// financial formula.
func (h *SellerHandler) GetEarnings(c *gin.Context) {
	ctx := c.Request.Context()

	// Get user ID from context (set by auth middleware)
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var snapshot *financeapp.SellerEarningsSnapshot
	var withdrawalFee int64

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		// Canonical configured seller withdrawal fee (same authority as
		// WithdrawService; admin-configurable, Rp0 allowed).
		if h.withdrawalFeeProvider == nil {
			return fmt.Errorf("seller earnings: withdrawal fee provider not configured")
		}
		withdrawalFee = h.withdrawalFeeProvider.GetSellerWithdrawalFee(ctx, tx)

		var err error
		snapshot, err = h.financeService.GetSellerEarningsSnapshot(ctx, tx, userID)
		if err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		h.log.Error("Failed to get seller earnings",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve seller earnings")
		return
	}

	response.Success(c, SellerEarningsResponse{
		LifetimeEarnings:    snapshot.LifetimeEarnings,
		AvailableBalance:    snapshot.AvailableBalance,
		TotalWithdrawn:      snapshot.TotalWithdrawn,
		WithdrawalFeeAmount: withdrawalFee,
	})
}

// SellerEarningHistoryItemResponse is one credited order in the seller's
// earnings history. Seller-only surface.
type SellerEarningHistoryItemResponse struct {
	OrderID         uuid.UUID `json:"order_id"`
	OrderNumber     *string   `json:"order_number,omitempty"`
	SourceType      string    `json:"source_type"`
	Status          string    `json:"status"`
	FinancialStatus string    `json:"financial_status"`
	CreditedAt      int64     `json:"credited_at"`
	NetAmount       int64     `json:"net_amount"`
}

// SellerEarningsHistoryResponse is the paginated seller earnings history.
type SellerEarningsHistoryResponse struct {
	Earnings   []SellerEarningHistoryItemResponse `json:"earnings"`
	NextOffset *int                               `json:"next_offset,omitempty"`
}

// SellerEarningDetailResponse is the seller-facing per-order earnings detail.
// Amounts come from the ledger (net/fee) and the immutable order snapshot
// (price/discount/shipping) — the same authorities used by Order Details.
type SellerEarningDetailResponse struct {
	OrderID                 uuid.UUID `json:"order_id"`
	OrderNumber             *string   `json:"order_number,omitempty"`
	SourceType              string    `json:"source_type"`
	Status                  string    `json:"status"`
	FinancialStatus         string    `json:"financial_status"`
	CreditedAt              int64     `json:"credited_at"`
	ProductPrice            int64     `json:"product_price"`
	DiscountAmount          int64     `json:"discount_amount"`
	DiscountedProductAmount int64     `json:"discounted_product_amount"`
	ShippingTotal           int64     `json:"shipping_total"`
	SellerServiceFee        int64     `json:"seller_service_fee"`
	NetAmount               int64     `json:"net_amount"`
	HasRefundAdjustment     bool      `json:"has_refund_adjustment"`
}

// GetEarningsHistory handles GET /api/v1/seller/earnings/history.
//
// Returns only orders whose net earnings were actually credited to
// SELLER_PAYABLE (order_release, partial_refund_release, and refund_reversal
// adjustments). Withdrawals are a payout-lifecycle metric, never earnings, and
// are excluded by the ledger read model.
func (h *SellerHandler) GetEarningsHistory(c *gin.Context) {
	ctx := c.Request.Context()

	userID, ok := sellerUserID(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	limit, offset := 20, 0
	if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			response.BadRequest(c, "limit must be a positive integer")
			return
		}
		limit = parsed
	}
	if raw := c.Query("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			response.BadRequest(c, "offset must be a non-negative integer")
			return
		}
		offset = parsed
	}

	var page *financeapp.SellerEarningsHistoryPage
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		page, err = h.financeService.ListSellerEarningsHistory(ctx, tx, userID, limit, offset)
		return err
	})
	if err != nil {
		h.log.Error("Failed to list seller earnings history",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve seller earnings history")
		return
	}

	items := make([]SellerEarningHistoryItemResponse, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, SellerEarningHistoryItemResponse{
			OrderID:         item.OrderID,
			OrderNumber:     item.OrderNumber,
			SourceType:      item.SourceType,
			Status:          item.OrderStatus,
			FinancialStatus: item.FinancialStatus,
			CreditedAt:      item.CreditedAt,
			NetAmount:       item.NetAmount,
		})
	}

	response.Success(c, SellerEarningsHistoryResponse{
		Earnings:   items,
		NextOffset: page.NextOffset,
	})
}

// GetEarningDetail handles GET /api/v1/seller/earnings/history/:order_id.
func (h *SellerHandler) GetEarningDetail(c *gin.Context) {
	ctx := c.Request.Context()

	userID, ok := sellerUserID(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	orderID, err := uuid.Parse(c.Param("order_id"))
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}

	var item *financeapp.SellerEarningHistoryItem
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		item, err = h.financeService.GetSellerEarningDetail(ctx, tx, userID, orderID)
		return err
	})
	if err != nil {
		if errors.Is(err, financeapp.ErrSellerEarningNotFound) {
			response.NotFound(c, "Earning not found")
			return
		}
		h.log.Error("Failed to get seller earning detail",
			zap.String("user_id", userID.String()),
			zap.String("order_id", orderID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve seller earning detail")
		return
	}

	response.Success(c, SellerEarningDetailResponse{
		OrderID:                 item.OrderID,
		OrderNumber:             item.OrderNumber,
		SourceType:              item.SourceType,
		Status:                  item.OrderStatus,
		FinancialStatus:         item.FinancialStatus,
		CreditedAt:              item.CreditedAt,
		ProductPrice:            item.ProductPrice,
		DiscountAmount:          item.DiscountAmount,
		DiscountedProductAmount: item.DiscountedProductAmount,
		ShippingTotal:           item.ShippingTotal,
		SellerServiceFee:        item.SellerServiceFee,
		NetAmount:               item.NetAmount,
		HasRefundAdjustment:     item.HasRefundAdjustment,
	})
}

func sellerUserID(c *gin.Context) (uuid.UUID, bool) {
	value, exists := c.Get("user_id")
	if !exists {
		return uuid.Nil, false
	}
	userID, ok := value.(uuid.UUID)
	return userID, ok
}

// SellerPerformanceResponse represents the seller performance response.
//
// Seller Performance is a READ PROJECTION over canonical domain authorities —
// it owns no metric and no new aggregation:
//   - tier / fulfillment / cancelled-timeout → SellerReputationState (rolling 90d)
//   - rating / review count / star distribution → RatingReader (order_ratings)
type SellerPerformanceResponse struct {
	Tier             string  `json:"tier"`
	FulfillmentRate  float64 `json:"fulfillment_rate"`
	CompletedOrders  int64   `json:"completed_orders"`
	CancelledTimeout int64   `json:"cancelled_timeout"`
	AverageRating    float64 `json:"average_rating"`
	ReviewCount      int64   `json:"review_count"`
	OneStarCount     int64   `json:"one_star_count"`
	TwoStarCount     int64   `json:"two_star_count"`
	ThreeStarCount   int64   `json:"three_star_count"`
	FourStarCount    int64   `json:"four_star_count"`
	FiveStarCount    int64   `json:"five_star_count"`
}

// GetPerformance handles GET /api/v1/seller/performance
//
// Projects the seller's trust/reputation and order-execution quality from
// canonical authorities only:
//
//   - tier                 → seller_profiles.tier (reputation worker authority)
//   - fulfillment_rate     → seller_reputation_state.rolling_fulfillment_rate (90d)
//   - completed_orders     → seller_reputation_state.rolling_completed_orders (90d)
//   - cancelled_timeout    → seller_reputation_state.rolling_cancelled_timeout (90d)
//   - average_rating       → RatingReader.GetRatingSummary (canonical rating domain)
//   - review_count + stars → RatingReader.GetRatingSummary star distribution
//
// No `status='cancelled'` logic, no all-time completed orders, no response_time.
func (h *SellerHandler) GetPerformance(c *gin.Context) {
	ctx := c.Request.Context()

	// Get user ID from context (set by auth middleware)
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var stats SellerPerformanceResponse

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		// 1. Reputation authority (rolling 90-day) — fulfillment + trust.
		// seller_reputation_state is keyed by the canonical commerce seller
		// identity (users.id = the authenticated userID), matching the
		// reputation worker's aggregation.
		//
		// Tier is read ONLY from seller_profiles.tier — the single canonical
		// current-tier authority. seller_reputation_state.current_tier is a
		// denormalized snapshot owned by the same worker and is NOT treated as
		// an independent tier authority here.
		profile, err := h.sellerRepo.GetByUserID(ctx, tx, userID)
		if err != nil {
			return err
		}
		if profile != nil {
			stats.Tier = string(profile.Tier)

			state, err := h.sellerRepo.GetReputationState(ctx, tx, userID)
			if err != nil {
				return err
			}
			if state != nil {
				stats.FulfillmentRate = state.RollingFulfillmentRate
				stats.CompletedOrders = int64(state.RollingCompletedOrders)
				stats.CancelledTimeout = int64(state.RollingCancelledTimeout)
			}
		}

		// 2. Rating authority (canonical RatingReader — read-only).
		// order_ratings is keyed by user id (orders.user_id = users.id).
		ratingSummary, err := h.ratingReader.GetRatingSummary(ctx, tx, userID)
		if err != nil {
			return err
		}
		stats.AverageRating = ratingSummary.AverageRating
		stats.ReviewCount = int64(ratingSummary.TotalRatings)
		stats.OneStarCount = int64(ratingSummary.OneStarCount)
		stats.TwoStarCount = int64(ratingSummary.TwoStarCount)
		stats.ThreeStarCount = int64(ratingSummary.ThreeStarCount)
		stats.FourStarCount = int64(ratingSummary.FourStarCount)
		stats.FiveStarCount = int64(ratingSummary.FiveStarCount)

		return nil
	})

	if err != nil {
		h.log.Error("Failed to get seller performance",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve seller performance")
		return
	}

	response.Success(c, stats)
}
