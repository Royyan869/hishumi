// Package application implements the canonical Promotion Contract lifecycle.
//
// BOUNDARY:
//   - The contract is the LIFECYCLE authority (status, seller slot, funding
//     state, planned finish). It is NOT a financial authority.
//   - All money movement delegates to FinanceService ledger operations
//     (RecordPromotionCreditAllocation / RecordPromotionAllocationRelease).
//   - All lifecycle-sensitive time comes from the DB clock (GetDBTime).
package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	billingapp "github.com/hishumi/backend/internal/finance/billing/application"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	ledgerRepoImpl "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	configapp "github.com/hishumi/backend/internal/platform/config/application"
	idemrepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	contractRepo "github.com/hishumi/backend/internal/pricing/promotion/contract/repository"
	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
	deliveryRepo "github.com/hishumi/backend/internal/pricing/promotion/delivery/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"
)

// maxContractDurationDays is the largest whole-day duration whose planned
// finish derivation (planned_start + duration_days x 24h) is exactly
// representable in a Go time.Duration (int64 nanoseconds, ~292 years).
//
// This is a TECHNICAL representation-safety bound derived from the actual
// arithmetic of this implementation Ã¢â‚¬â€ NOT a HiShumi business/product duration
// policy. The only business rule is duration_days > 0 (a whole-number number
// of promotion days). Without this guard the duration x 24h multiplication
// silently wraps in int64 and could persist a contract whose planned_finish
// does not correspond to its duration; rejecting the unrepresentable range
// keeps creation fail-closed before any financial mutation. Rejections above
// this bound are overflow guards, never a product duration maximum.
const maxContractDurationDays = math.MaxInt64 / int64(24*time.Hour)

// normalizeCityIDs trims, drops blank entries, and dedupes deterministically.
// It is the single normalizer used by both validation and persistence so the
// validated selection and the stored selection never diverge.
func normalizeCityIDs(cityIDs []string) []string {
	seen := make(map[string]struct{}, len(cityIDs))
	out := make([]string, 0, len(cityIDs))
	for _, raw := range cityIDs {
		cid := strings.TrimSpace(raw)
		if cid == "" {
			continue
		}
		if _, ok := seen[cid]; ok {
			continue
		}
		seen[cid] = struct{}{}
		out = append(out, cid)
	}
	return out
}

// validateGeographySelection is the single geography-validation authority
// shared by Create and PreviewFunding (canonical Ã‚Â§8.4):
//   - nationwide selected  -> no city/regency IDs may be supplied;
//   - city targeting       -> at least one distinct ID, with no upper bound.
//
// An empty selection is invalid and MUST NOT be inferred as nationwide.
func validateGeographySelection(cityIDs []string, nationwide bool) error {
	ids := normalizeCityIDs(cityIDs)
	if nationwide {
		if len(ids) > 0 {
			return ErrPromotionGeographyContradictory
		}
		return nil
	}
	if len(ids) == 0 {
		return ErrPromotionGeographyRequired
	}
	return nil
}

// validateContractDuration is the single duration-validation authority shared
// by Create and PreviewFunding.
//
// Owner decision: there is NO maximum duration for either kind Ã¢â‚¬â€ Internal and
// External are bounded only by the technical representation guard above. The
// former 30-day internal cap is removed. The whole-day positivity rule remains.
func validateContractDuration(_ entity.Kind, durationDays int64) error {
	if durationDays <= 0 || durationDays > maxContractDurationDays {
		return ErrPromotionDurationInvalid
	}
	return nil
}

// SellerEligibilityGate is the seller governance authority the contract
// domain defers to at creation. The concrete wiring (active account, seller
// capability, subscription) is provided by the delivery/boot layer.
type SellerEligibilityGate interface {
	EnsureCanPromote(ctx context.Context, tx db.Tx, sellerID uuid.UUID) error
}

// PromotionTargetInput identifies one product/target for the promotion queue
// supplied as part of the promotion configuration. It is the same
// (target_type, target_id) pair the canonical AddTarget path validates.
type PromotionTargetInput struct {
	TargetType string
	TargetID   uuid.UUID
}

// CreatePromotionInput captures the canonical seller inputs for a new
// Promotion contract.
type CreatePromotionInput struct {
	SellerID     uuid.UUID
	Kind         entity.Kind
	BudgetRupiah int64
	DurationDays int64 // pacing boundary length in whole days
	// CityIDs is the explicit city/regency targeting set. It MUST be non-empty
	// unless Nationwide is true (canonical Ã‚Â§8.4: an empty selection is invalid
	// and MUST NOT silently mean nationwide).
	CityIDs []string
	// Nationwide is the explicit `Seluruh Indonesia` selection. When true,
	// CityIDs MUST be empty; when false, at least one CityID is required.
	Nationwide bool
	// Targets is the initial product queue. It MUST contain at least one valid
	// entry: the queue is part of the promotion configuration and is persisted
	// atomically with contract creation, so a promotion can never be funded or
	// activated without a known queue (Owner canonical flow: queue before
	// payment). Refill after activation still uses the canonical AddTarget path.
	Targets []PromotionTargetInput
	// IdempotencyKey is the caller-supplied submission key. The HTTP layer
	// requires it; the service-scoped claim is the authority for replay.
	IdempotencyKey string
	// Creative is required for External campaigns and forbidden for Internal.
	// It carries the campaign-owned creative and ordered media storage keys.
	Creative *entity.ExternalCreativeInput
}

// ValidatedCreativeMedia is the server-owned media identity produced by the
// canonical S3 media validator. Client URLs/metadata are never trusted.
type ValidatedCreativeMedia struct {
	MediaType  string
	StorageKey string
	URL        string
	Metadata   json.RawMessage
}

// CreativeMediaValidator validates one actual object before the creative is
// persisted. It is a read-only authority; failure rolls back before any row.
type CreativeMediaValidator func(
	ctx context.Context,
	userID uuid.UUID,
	storageKey string,
	mediaType string,
) (*ValidatedCreativeMedia, error)

// FundingPreview is the canonical read-only projection of promotion funding
// sufficiency. It answers the question: "can this promotion proceed, and if
// not, how much must the seller pay?"
//
// AUTHORITY: this is a READ-ONLY projection. It acquires NO locks, creates
// NO contracts, and performs NO financial mutations. The balance is read from
// the current PROMOTION_CREDIT ledger account (non-locking snapshot). The
// actual allocation at approval time uses FOR UPDATE and may differ if another
// transaction commits between PreviewFunding and Approve Ã¢â‚¬â€ the caller must
// treat this as informational guidance, not a binding reservation.
type FundingPreview struct {
	// RequiredCost is the minimum budget the seller must fund for this
	// promotion (equal to BudgetRupiah when above minimum; otherwise
	// the minimum required budget). Unit: whole Rupiah.
	RequiredCost int64 `json:"required_cost"`

	// AvailableFunding is the seller's current PROMOTION_CREDIT at the
	// time of this read. Unit: whole Rupiah.
	AvailableFunding int64 `json:"available_funding"`

	// CreditApplied is the portion of RequiredCost that PROMOTION_CREDIT will
	// cover at contract creation, i.e. min(RequiredCost, AvailableFunding).
	// Equivalent to RequiredCost - Shortage. Unit: whole Rupiah.
	CreditApplied int64 `json:"credit_applied"`

	// Shortage is max(RequiredCost - AvailableFunding, 0). Unit: whole Rupiah.
	// When zero, the promotion may proceed to allocation without payment.
	Shortage int64 `json:"shortage"`

	// PaymentRequired is true when the seller must pay before allocation.
	// Equivalent to Shortage > 0.
	PaymentRequired bool `json:"payment_required"`

	// EstimatedImpressions is the informational estimate of how many Qualified
	// Impressions the budget can approximately buy at the current platform CPM,
	// computed by the single canonical authority
	// finance.PromotionEstimatedImpressions (no second formula). It is NOT a
	// guarantee and NOT a financial authority.
	EstimatedImpressions int64 `json:"estimated_impressions"`
}

// promotionFundingWindow is the Owner-locked window during which an approved
// prepared contract may receive its direct payment. It runs from the DB-clock
// approval instant (approved_at), never from created_at, and is not paused by
// platform disablement.
const promotionFundingWindow = 24 * time.Hour

// FinalizePromotionInput triggers canonical finalization (seller stop or
// planned-finish completion both use this same boundary).
type FinalizePromotionInput struct {
	SellerID   uuid.UUID
	ContractID uuid.UUID
}

// Domain errors.
var (
	ErrPromotionKindInvalid = errors.New("promotion kind invalid")

	// ErrPromotionBudgetInvalid is returned for non-positive budgets.
	ErrPromotionBudgetInvalid = errors.New("promotion budget must be a positive Rupiah integer")

	// ErrPromotionDurationInvalid is returned for non-positive durations or
	// durations beyond the technical time.Duration representation bound
	// (fail-closed overflow guard Ã¢â‚¬â€ see maxContractDurationDays). It is NOT a
	// business/product duration cap.
	ErrPromotionDurationInvalid = errors.New("promotion duration invalid")

	ErrPromotionContractNotFound = errors.New("promotion contract not found")
	ErrPromotionContractNotOwned = errors.New("promotion contract not owned by seller")
	ErrPromotionAlreadyFinalized = errors.New("promotion is already finalized")
	ErrPromotionDisabled         = errors.New("promotion is disabled by platform policy")
	ErrPromotionBillingNotConfig = errors.New("promotion billing authority is not configured")

	// ErrPromotionGeographyRequired is returned when neither a city/regency
	// nor the explicit nationwide selection is provided (canonical Ã‚Â§8.4).
	ErrPromotionGeographyRequired = errors.New("promotion geography selection required: choose at least one city/regency or Seluruh Indonesia")

	// ErrPromotionGeographyContradictory is returned when nationwide is
	// combined with explicit city/regency IDs.
	ErrPromotionGeographyContradictory = errors.New("promotion geography selection invalid: nationwide cannot be combined with selected cities")

	// ErrPromotionIdempotencyKeyRequired is returned when a submission has no
	// Idempotency-Key.
	ErrPromotionIdempotencyKeyRequired = errors.New("promotion submission requires an idempotency key")

	// ErrPromotionIdempotencyConflict is returned when the same seller-scoped
	// key is replayed with a different normalized payload.
	ErrPromotionIdempotencyConflict = errors.New("promotion submission idempotency conflict")

	// ErrPromotionNotPendingReview is returned when approve/reject is attempted
	// on a campaign that is not waiting for review.
	ErrPromotionNotPendingReview = errors.New("promotion campaign is not pending review")

	// ErrPromotionReviewReasonRequired is returned when reject has no reason.
	ErrPromotionReviewReasonRequired = errors.New("promotion review reason is required")

	// ErrPromotionNotApproved is returned when payment/activation is attempted
	// before the campaign has a valid approval record.
	ErrPromotionNotApproved = errors.New("promotion campaign is not approved")

	// ErrPromotionNotPayable is returned when the billing/status/deadline
	// guard rejects a payment initiation or activation.
	ErrPromotionNotPayable = errors.New("promotion campaign is not payable")

	// ErrPromotionCreativeInvalidated is returned when an External creative is
	// not active and payment/activation must fail closed.
	ErrPromotionCreativeInvalidated = errors.New("promotion creative is invalidated")

	// ErrPromotionTargetMutationBeforeActive is returned when the Internal
	// queue is mutated before activation.
	ErrPromotionTargetMutationBeforeActive = errors.New("promotion target queue cannot be mutated before activation")

	// ErrPromotionCreativeRequired is returned when an External submission has
	// no creative/media.
	ErrPromotionCreativeRequired = errors.New("external promotion creative is required")

	// ErrPromotionCreativeInvalid wraps creative content validation failures.
	ErrPromotionCreativeInvalid = errors.New("external promotion creative is invalid")

	// ErrPromotionStorageKeyImmutable is returned when a new campaign tries to
	// attach a storage_key already owned by another creative asset.
	ErrPromotionStorageKeyImmutable = errors.New("promotion storage key is already attached")

	// ErrPromotionMediaValidationUnavailable is returned when the media
	// validation authority is not wired. Validation is fail-closed.
	ErrPromotionMediaValidationUnavailable = errors.New("promotion media validation unavailable")
)

// ErrPromotionApprovalPreconditionFailed is returned when current operational
// preconditions fail at approval time. The campaign remains pending_review; no
// money moves and it is never auto-rejected.
type ErrPromotionApprovalPreconditionFailed struct {
	Reason string
}

func (e *ErrPromotionApprovalPreconditionFailed) Error() string {
	return fmt.Sprintf("promotion approval precondition failed: %s", e.Reason)
}

// SubmitResult is the canonical submission outcome. Created=false is a replay
// of the same seller-scoped idempotency key.
type SubmitResult struct {
	Contract *entity.Contract
	Created  bool
}

// ErrPromotionBudgetBelowMinimum is returned when budget < configured
// minimum_daily_budget x duration_days, or when that multiplication itself
// overflows int64 (then Required is math.MaxInt64 Ã¢â‚¬â€ the requirement is not
// representable, so no budget can ever satisfy it; fail-closed).
type ErrPromotionBudgetBelowMinimum struct {
	Budget   int64
	Required int64
}

func (e *ErrPromotionBudgetBelowMinimum) Error() string {
	return fmt.Sprintf("promotion budget %d below minimum required budget %d", e.Budget, e.Required)
}

// ErrPromotionSellerSlotOccupied is returned when the seller already holds a
// non-finalized contract of the same kind (DB partial unique index is the
// final authority; this is the mapped application error).
type ErrPromotionSellerSlotOccupied struct {
	SellerID uuid.UUID
	Kind     entity.Kind
}

func (e *ErrPromotionSellerSlotOccupied) Error() string {
	return fmt.Sprintf("seller %s already has a non-finalized %s promotion contract", e.SellerID, e.Kind)
}

// OutboxInserter is the canonical transactional outbox boundary. The contract
// service owns the event payload; the transport owns persistence.
type OutboxInserter interface {
	Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error
}

// PromotionContractService owns the canonical contract lifecycle.
type PromotionContractService struct {
	db          *db.DB
	repo        contractRepo.Repository
	targets     contractRepo.ContractTargetRepository
	geographies contractRepo.ContractGeographyRepository
	history     contractRepo.ReviewHistoryRepository
	creatives   contractRepo.CreativeRepository
	idempotency *idemrepo.Repository
	delivery    deliveryRepo.Repository
	ledger      *ledgerRepoImpl.LedgerRepository
	finance     *financeapp.FinanceService
	billing     *billingapp.BillingService
	config      *configapp.ConfigService
	gate        SellerEligibilityGate
	operability TargetOperabilityAdapter
	media       CreativeMediaValidator
	outbox      OutboxInserter
	log         *zap.Logger

	// operabilitySweepMu guards operabilitySweepAfter, the keyset cursor for
	// the no-operable-target safety sweep. The cursor makes the sweep walk
	// every active contract across cycles without a mutable SQL offset.
	operabilitySweepMu    sync.Mutex
	operabilitySweepAfter uuid.UUID
}

// TargetOperabilityAdapter checks canonical target operability for queue management.
type TargetOperabilityAdapter interface {
	CheckOperability(ctx context.Context, targetType string, targetID *uuid.UUID) (bool, string, error)
	ValidateOwnership(ctx context.Context, sellerID uuid.UUID, targetType string, targetID *uuid.UUID) error
}

// NewPromotionContractService wires the canonical contract service.
// gate may be nil (nil gate skips the eligibility pre-check); production
// wiring must supply the real seller governance gate before any HTTP path is
// opened. deliveryRepo is used at finalization to invalidate outstanding
// delivery tickets (Phase 3 boundary) so a finalized contract can never let
// an old ticket charge.
func NewPromotionContractService(
	db *db.DB,
	financeService *financeapp.FinanceService,
	configService *configapp.ConfigService,
	gate SellerEligibilityGate,
	delivery deliveryRepo.Repository,
) *PromotionContractService {
	return &PromotionContractService{
		db:          db,
		repo:        contractRepoImpl.NewContractRepository(),
		targets:     contractRepoImpl.NewContractTargetRepository(),
		geographies: contractRepoImpl.NewContractGeographyRepository(),
		history:     contractRepoImpl.NewReviewHistoryRepository(),
		creatives:   contractRepoImpl.NewCreativeRepository(),
		idempotency: idemrepo.NewRepository(),
		delivery:    delivery,
		ledger:      ledgerRepoImpl.NewLedgerRepository(),
		finance:     financeService,
		config:      configService,
		gate:        gate,
		log:         zap.NewNop(),
	}
}

// SetOutbox wires the canonical transactional outbox producer. The event is
// written in the same transaction as the state transition.
func (s *PromotionContractService) SetOutbox(outbox OutboxInserter) {
	s.outbox = outbox
}

// SetCreativeMediaValidator wires the canonical final-byte media validator.
// External submission fails closed when it is unset.
func (s *PromotionContractService) SetCreativeMediaValidator(v CreativeMediaValidator) {
	s.media = v
}

// SetTargetOperability wires the operability adapter for queue validation.
func (s *PromotionContractService) SetTargetOperability(adapter TargetOperabilityAdapter) {
	s.operability = adapter
}

// SetBillingService wires the canonical billing authority used to create the
// single funding obligation for a contract with an amount due. Production must
// supply it; a nil billing authority fails closed before any financial movement.
func (s *PromotionContractService) SetBillingService(billing *billingapp.BillingService) {
	s.billing = billing
}

// SetLogger wires a structured logger (optional).
func (s *PromotionContractService) SetLogger(logger *zap.Logger) {
	if logger != nil {
		s.log = logger
	}
}

// ============================================================================
// CREATE Ã¢â‚¬â€ contract + allocation in ONE transaction boundary
// ============================================================================

// Create submits a campaign for Admin review. It is kept as the seller-facing
// entry point name; the canonical lifecycle is Submit.
func (s *PromotionContractService) Create(
	ctx context.Context,
	input CreatePromotionInput,
) (*entity.Contract, error) {
	result, err := s.Submit(ctx, input)
	if err != nil {
		return nil, err
	}
	return result.Contract, nil
}

// Submit creates a campaign in pending_review. It performs NO credit movement,
// NO billing, NO funded allocation, and NO delivery activation. Submission is
// the only producer of a review candidate; approval is the only producer of a
// funding snapshot.
//
// Canonical sequence (single db.WithTx):
//  1. platform Promotion gate + seller eligibility + input validation
//  2. read-only config/geography resolution
//  3. idempotency claim (FIRST WRITE; seller-scoped key)
//  4. zero-balance PROMOTION_ALLOCATION container (FK compatibility only)
//  5. contract row (pending_review, zero funding snapshot, NULL deadline)
//  6. target queue + geography
//  7. submit review history
//  8. submitted outbox event
func (s *PromotionContractService) Submit(
	ctx context.Context,
	input CreatePromotionInput,
) (*SubmitResult, error) {
	if input.SellerID == uuid.Nil {
		return nil, fmt.Errorf("SubmitPromotion: seller_id required")
	}
	if !input.Kind.IsValid() {
		return nil, ErrPromotionKindInvalid
	}
	if input.BudgetRupiah <= 0 {
		return nil, ErrPromotionBudgetInvalid
	}
	if err := validateContractDuration(input.Kind, input.DurationDays); err != nil {
		return nil, err
	}
	if len(input.Targets) == 0 && input.Kind == entity.KindInternal {
		return nil, ErrQueueEmpty
	}
	if input.Kind == entity.KindExternal {
		// External is one campaign-owned creative; client targets are never
		// accepted. Exactly one external_creative target is created server-side.
		if len(input.Targets) > 0 {
			return nil, ErrExternalSingleTarget
		}
		if input.Creative == nil || len(input.Creative.Media) == 0 {
			return nil, ErrPromotionCreativeRequired
		}
	} else {
		if input.Creative != nil {
			return nil, fmt.Errorf("internal promotion must not carry a creative")
		}
		if len(input.Targets) > entity.MaxTargetsPerContract {
			return nil, ErrQueueFull
		}
	}
	if err := validateGeographySelection(input.CityIDs, input.Nationwide); err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.IdempotencyKey) == "" {
		return nil, ErrPromotionIdempotencyKeyRequired
	}

	// Media validation is read-only and runs BEFORE the transaction. It reads
	// the exact final object bytes; no row is written on failure.
	var validatedMedia []ValidatedCreativeMedia
	var creativeTemplate *entity.Creative
	var err error
	if input.Kind == entity.KindExternal {
		if s.media == nil {
			return nil, ErrPromotionMediaValidationUnavailable
		}
		validatedMedia = make([]ValidatedCreativeMedia, 0, len(input.Creative.Media))
		entityMedia := make([]entity.ExternalCreativeMediaInput, 0, len(input.Creative.Media))
		for _, m := range input.Creative.Media {
			mediaType := creativeMediaTypeFromStorageKey(m.StorageKey)
			v, err := s.media(ctx, input.SellerID, strings.TrimSpace(m.StorageKey), mediaType)
			if err != nil {
				return nil, err
			}
			if v == nil || v.StorageKey == "" || v.URL == "" {
				return nil, fmt.Errorf("%w: validator returned an empty media identity", ErrPromotionCreativeInvalid)
			}
			validatedMedia = append(validatedMedia, *v)
			entityMedia = append(entityMedia, entity.ExternalCreativeMediaInput{
				MediaType:  promoentity.ExternalProductMediaType(v.MediaType),
				StorageKey: v.StorageKey,
				URL:        v.URL,
				Metadata:   v.Metadata,
			})
		}
		templateInput := *input.Creative
		templateInput.Media = entityMedia
		creativeTemplate, err = entity.NewExternalCreative(uuid.New(), templateInput, time.Now().UTC())
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrPromotionCreativeInvalid, err)
		}
	}

	fingerprint, err := submissionFingerprint(input)
	if err != nil {
		return nil, err
	}

	var result *SubmitResult
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		// Cutover freeze: first lock in the transaction. While frozen the
		// submission is rejected and nothing is written.
		if err := cutover.AssertWritable(ctx, tx); err != nil {
			return err
		}
		enabled, err := s.config.IsPromotionDeliveryEnabledResult(ctx, tx)
		if err != nil {
			return fmt.Errorf("promotion platform gate: %w", err)
		}
		if !enabled {
			return ErrPromotionDisabled
		}
		if s.gate != nil {
			if err := s.gate.EnsureCanPromote(ctx, tx, input.SellerID); err != nil {
				return err
			}
		}

		minDaily, err := s.config.GetPromotionMinDailyBudget(ctx, tx)
		if err != nil {
			return fmt.Errorf("read promotion minimum daily budget: %w", err)
		}
		required, overflow := mulNonNeg(minDaily, input.DurationDays)
		if overflow {
			return &ErrPromotionBudgetBelowMinimum{Budget: input.BudgetRupiah, Required: math.MaxInt64}
		}
		if input.BudgetRupiah < required {
			return &ErrPromotionBudgetBelowMinimum{Budget: input.BudgetRupiah, Required: required}
		}

		cpm, err := s.config.GetPromotionCPM(ctx, tx)
		if err != nil {
			return fmt.Errorf("read promotion cpm: %w", err)
		}
		if cpm <= 0 {
			return fmt.Errorf("promotion cpm config must be positive (got %d)", cpm)
		}

		var geos []entity.ContractGeography
		if !input.Nationwide {
			geos, err = s.canonicalizeCityIDs(ctx, tx, input.CityIDs)
			if err != nil {
				return err
			}
		}

		// THE CLAIM IS THE FIRST WRITE. No entity/outbox row may exist before it.
		candidateID := uuid.New()
		idemKey := promotionSubmitIdempotencyKey(input.SellerID, input.IdempotencyKey)
		rec, created, err := s.idempotency.GetOrCreate(
			ctx, tx, idemKey, promotionSubmitOperation, candidateID, fingerprint,
		)
		if err != nil {
			if strings.Contains(err.Error(), "different payload") ||
				strings.Contains(err.Error(), "different operation") {
				return ErrPromotionIdempotencyConflict
			}
			return fmt.Errorf("promotion submission idempotency claim: %w", err)
		}
		if !created {
			existing, err := s.repo.GetByID(ctx, tx, rec.EntityID)
			if err != nil {
				return err
			}
			if existing.SellerID != input.SellerID {
				return ErrPromotionIdempotencyConflict
			}
			result = &SubmitResult{Contract: existing, Created: false}
			return nil
		}
		contractID := rec.EntityID

		now, err := s.repo.GetDBTime(ctx, tx)
		if err != nil {
			return fmt.Errorf("read db time: %w", err)
		}

		// A zero-balance container exists only for FK compatibility. It is NOT
		// a funding fact and carries no ledger entry.
		allocationID, err := s.ledger.GetOrCreateHolderAccount(
			ctx, tx, finance.AccountPromotionAllocation, "promotion", input.SellerID, contractID,
		)
		if err != nil {
			return fmt.Errorf("create promotion allocation container: %w", err)
		}

		contract := &entity.Contract{
			ID:                  contractID,
			SellerID:            input.SellerID,
			Kind:                input.Kind,
			Status:              entity.StatusPendingReview,
			BudgetRupiah:        input.BudgetRupiah,
			CPMRupiah:           cpm,
			DurationDays:        input.DurationDays,
			CreditAppliedRupiah: 0,
			AmountDueRupiah:     0,
			FundingExpiresAt:    time.Time{},
			AllocationAccountID: allocationID,
			SubmittedAt:         now,
			CreatedAt:           now,
			UpdatedAt:           now,
		}
		if err := s.repo.Create(ctx, tx, contract); err != nil {
			if isSellerSlotUniqueViolation(err) {
				return &ErrPromotionSellerSlotOccupied{SellerID: input.SellerID, Kind: input.Kind}
			}
			return fmt.Errorf("create promotion contract row: %w", err)
		}

		if input.Kind == entity.KindExternal {
			if err := s.createExternalCreativeTx(ctx, tx, contract, creativeTemplate, validatedMedia, now); err != nil {
				return err
			}
		} else {
			for _, tgt := range input.Targets {
				if _, err := s.appendTargetTx(ctx, tx, contract, tgt.TargetType, tgt.TargetID); err != nil {
					return err
				}
			}
		}

		if len(geos) > 0 {
			for i := range geos {
				geos[i].ContractID = contractID
			}
			if err := s.geographies.ReplaceGeographies(ctx, tx, contractID, geos); err != nil {
				return fmt.Errorf("persist promotion geographies: %w", err)
			}
		}

		if err := s.recordReviewDecision(ctx, tx, contract, entity.StatusPendingReview,
			"submit", "seller", &input.SellerID, nil); err != nil {
			return err
		}
		if err := s.emitCampaignEvent(ctx, tx, "promotion.campaign.submitted", contract, map[string]any{
			"contract_id": contract.ID.String(),
			"seller_id":   contract.SellerID.String(),
			"kind":        string(contract.Kind),
			"status":      string(contract.Status),
		}); err != nil {
			return err
		}

		result = &SubmitResult{Contract: contract, Created: true}
		s.log.Info("promotion_campaign_submitted",
			zap.String("contract_id", contract.ID.String()),
			zap.String("seller_id", contract.SellerID.String()),
			zap.String("kind", string(contract.Kind)),
			zap.Int64("budget_rupiah", contract.BudgetRupiah),
			zap.Int64("cpm_rupiah", contract.CPMRupiah),
		)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

const (
	promotionSubmitOperation = "promotion.campaign.submit"
)

func promotionSubmitIdempotencyKey(sellerID uuid.UUID, rawKey string) string {
	return fmt.Sprintf("promotion.submit:%s:%s", sellerID.String(), strings.TrimSpace(rawKey))
}

// createExternalCreativeTx creates the one campaign-owned creative, its
// immutable media assets/associations, and the external_creative target.
// The caller already validated media bytes outside the transaction.
func (s *PromotionContractService) createExternalCreativeTx(
	ctx context.Context,
	tx db.Tx,
	contract *entity.Contract,
	template *entity.Creative,
	validated []ValidatedCreativeMedia,
	now time.Time,
) error {
	if template == nil || len(validated) == 0 {
		return ErrPromotionCreativeRequired
	}
	storageKeys := make([]string, 0, len(validated))
	assets := make([]*entity.CreativeMediaAsset, 0, len(validated))
	for i, v := range validated {
		existing, err := s.creatives.GetAssetByStorageKey(ctx, tx, v.StorageKey)
		if err != nil {
			return err
		}
		if existing != nil {
			// Global attach-once: a new campaign may not re-attach an asset.
			return ErrPromotionStorageKeyImmutable
		}
		asset := &entity.CreativeMediaAsset{
			ID:          uuid.New(),
			OwnerUserID: contract.SellerID,
			MediaType:   promoentity.ExternalProductMediaType(validated[i].MediaType),
			StorageKey:  v.StorageKey,
			URL:         v.URL,
			Metadata:    v.Metadata,
			Origin:      "upload",
			CreatedAt:   now,
		}
		if err := s.creatives.CreateAsset(ctx, tx, asset); err != nil {
			if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "23505") {
				return ErrPromotionStorageKeyImmutable
			}
			return err
		}
		storageKeys = append(storageKeys, asset.StorageKey)
		assets = append(assets, asset)
	}

	creative := &entity.Creative{
		ID:                       uuid.New(),
		ContractID:               contract.ID,
		ObjectName:               template.ObjectName,
		Headline:                 template.Headline,
		Description:              template.Description,
		CTAType:                  template.CTAType,
		DestinationURL:           template.DestinationURL,
		NormalizedDestinationURL: template.NormalizedDestinationURL,
		Status:                   entity.CreativeStatusActive,
		CreatedAt:                now,
		UpdatedAt:                now,
	}
	creative.ContentHash = entity.ComputeCreativeContentHash(creative, storageKeys)
	if err := s.creatives.CreateCreative(ctx, tx, creative); err != nil {
		return fmt.Errorf("create promotion creative: %w", err)
	}
	for i, asset := range assets {
		if err := s.creatives.AddCreativeMedia(ctx, tx, &entity.CreativeMedia{
			ID:         uuid.New(),
			CreativeID: creative.ID,
			AssetID:    asset.ID,
			SortOrder:  i,
			CreatedAt:  now,
		}); err != nil {
			return err
		}
	}

	target := &entity.ContractTarget{
		ID:         uuid.New(),
		ContractID: contract.ID,
		TargetType: promoentity.TargetTypeExternalCreative,
		TargetID:   creative.ID,
		Position:   0,
		AddedAt:    now,
	}
	if err := s.targets.AddTarget(ctx, tx, target); err != nil {
		return fmt.Errorf("create external creative target: %w", err)
	}
	return nil
}

// creativeMediaTypeFromStorageKey derives the server-owned media type from the
// upload namespace/extension. The client never supplies a trusted media type.
func creativeMediaTypeFromStorageKey(storageKey string) string {
	lower := strings.ToLower(strings.TrimSpace(storageKey))
	if strings.Contains(lower, "/videos/") || strings.HasSuffix(lower, ".mp4") {
		return string(promoentity.ExternalProductMediaTypeVideo)
	}
	return string(promoentity.ExternalProductMediaTypeImage)
}

// submissionFingerprint hashes the NORMALIZED business inputs, not raw JSON.
// Target order and media order are business truth; geography is a set.
func submissionFingerprint(input CreatePromotionInput) (string, error) {
	type target struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	}
	targets := make([]target, 0, len(input.Targets))
	for _, t := range input.Targets {
		targets = append(targets, target{Type: t.TargetType, ID: t.TargetID.String()})
	}
	cities := append([]string(nil), normalizeCityIDs(input.CityIDs)...)
	sort.Strings(cities)
	type mediaKey struct {
		Key string `json:"key"`
	}
	var media []mediaKey
	var creative *struct {
		ObjectName     string     `json:"object_name"`
		Headline       string     `json:"headline"`
		Description    *string    `json:"description,omitempty"`
		CTA            string     `json:"cta_type"`
		DestinationURL string     `json:"destination_url"`
		Media          []mediaKey `json:"media,omitempty"`
	}
	if input.Creative != nil {
		description := input.Creative.Description
		media = make([]mediaKey, 0, len(input.Creative.Media))
		for _, m := range input.Creative.Media {
			media = append(media, mediaKey{Key: strings.TrimSpace(m.StorageKey)})
		}
		creative = &struct {
			ObjectName     string     `json:"object_name"`
			Headline       string     `json:"headline"`
			Description    *string    `json:"description,omitempty"`
			CTA            string     `json:"cta_type"`
			DestinationURL string     `json:"destination_url"`
			Media          []mediaKey `json:"media,omitempty"`
		}{
			ObjectName:     strings.TrimSpace(input.Creative.ObjectName),
			Headline:       strings.TrimSpace(input.Creative.Headline),
			Description:    description,
			CTA:            strings.ToUpper(strings.TrimSpace(input.Creative.CTAType)),
			DestinationURL: strings.TrimSpace(input.Creative.DestinationURL),
			Media:          media,
		}
	}
	canonical := struct {
		Kind       string   `json:"kind"`
		Budget     int64    `json:"budget"`
		Duration   int64    `json:"duration"`
		Nationwide bool     `json:"nationwide"`
		Cities     []string `json:"cities"`
		Targets    []target `json:"targets"`
		Creative   any      `json:"creative,omitempty"`
	}{
		Kind:       string(input.Kind),
		Budget:     input.BudgetRupiah,
		Duration:   input.DurationDays,
		Nationwide: input.Nationwide,
		Cities:     cities,
		Targets:    targets,
		Creative:   creative,
	}
	b, err := json.Marshal(canonical)
	if err != nil {
		return "", fmt.Errorf("fingerprint promotion submission: %w", err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// ============================================================================
// ADMIN REVIEW Ã¢â‚¬â€ approve / reject / pending queue
// ============================================================================

// Approve is the ONLY producer of the funding snapshot. It locks the contract
// first, revalidates current operational preconditions, reads the DB clock
// AFTER the lock, applies credit atomically, persists the approval snapshot,
// creates the single funding billing when due > 0, records review history, and
// emits the approved event Ã¢â‚¬â€ all in one transaction.
//
// Approval-time ineligibility returns ErrPromotionApprovalPreconditionFailed
// and leaves the campaign pending_review. It never auto-rejects.
func (s *PromotionContractService) Approve(
	ctx context.Context,
	adminID uuid.UUID,
	contractID uuid.UUID,
) (*entity.Contract, error) {
	if adminID == uuid.Nil {
		return nil, fmt.Errorf("ApprovePromotion: admin_id required")
	}
	if contractID == uuid.Nil {
		return nil, fmt.Errorf("ApprovePromotion: contract_id required")
	}

	var approved *entity.Contract
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Cutover freeze: first lock in the transaction.
		if err := cutover.AssertWritable(ctx, tx); err != nil {
			return err
		}
		c, err := s.repo.GetForUpdate(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if c.Status != entity.StatusPendingReview {
			return ErrPromotionNotPendingReview
		}

		eligible, err := s.fundingEligible(ctx, tx, c)
		if err != nil {
			return fmt.Errorf("approval eligibility evaluation: %w", err)
		}
		if !eligible {
			return &ErrPromotionApprovalPreconditionFailed{
				Reason: "seller or promoted target/creative is not currently eligible",
			}
		}

		// DB clock AFTER the contract lock: clock_timestamp is the statement
		// instant, not the transaction-start NOW() that a long lock wait can
		// make stale.
		now, err := s.repo.GetDBTime(ctx, tx)
		if err != nil {
			return fmt.Errorf("read db time: %w", err)
		}

		applied, allocationID, err := s.finance.ApplyPromotionCreditToBudget(
			ctx, tx, c.ID, c.SellerID, c.BudgetRupiah,
		)
		if err != nil {
			return fmt.Errorf("apply promotion credit at approval: %w", err)
		}
		due := c.BudgetRupiah - applied
		if due < 0 {
			return fmt.Errorf("promotion approval: credit applied (%d) exceeds budget (%d)", applied, c.BudgetRupiah)
		}

		c.AllocationAccountID = allocationID
		c.CreditAppliedRupiah = applied
		c.AmountDueRupiah = due
		c.ApprovedAt = &now
		c.ApprovedBy = &adminID
		c.ReviewedAt = &now
		c.ApprovalSource = entity.ApprovalSourceAdmin
		c.FundingExpiresAt = now.Add(promotionFundingWindow)
		c.UpdatedAt = now
		if due > 0 {
			c.Status = entity.StatusPrepared
			c.PlannedStart = time.Time{}
			c.PlannedFinish = time.Time{}
		} else {
			c.Status = entity.StatusActive
			c.PlannedStart = now
			c.PlannedFinish = now.Add(time.Duration(c.DurationDays) * 24 * time.Hour)
		}
		if err := s.repo.Approve(ctx, tx, c); err != nil {
			return err
		}

		if due > 0 {
			if s.billing == nil {
				return ErrPromotionBillingNotConfig
			}
			if _, err := s.billing.CreateBillingTransaction(
				ctx, tx,
				auth.SystemCallerID, // system-created obligation on approval
				c.SellerID,
				c.ID,
				billingentity.TypePromotionContractFunding,
				money.New(due),
				0,
			); err != nil {
				return fmt.Errorf("create promotion contract funding billing: %w", err)
			}
		}

		if err := s.recordReviewDecision(ctx, tx, c, entity.StatusPendingReview,
			"approve", "admin", &adminID, nil); err != nil {
			return err
		}
		requiresPayment := due > 0
		if err := s.emitCampaignEvent(ctx, tx, "promotion.campaign.approved", c, map[string]any{
			"contract_id":        c.ID.String(),
			"seller_id":          c.SellerID.String(),
			"kind":               string(c.Kind),
			"status":             string(c.Status),
			"requires_payment":   requiresPayment,
			"amount_due_rupiah":  due,
			"funding_expires_at": c.FundingExpiresAt.UTC().Format(time.RFC3339),
			"activated":          !requiresPayment,
		}); err != nil {
			return err
		}

		approved = c
		s.log.Info("promotion_campaign_approved",
			zap.String("contract_id", c.ID.String()),
			zap.String("seller_id", c.SellerID.String()),
			zap.String("admin_id", adminID.String()),
			zap.String("status", string(c.Status)),
			zap.Int64("credit_applied_rupiah", applied),
			zap.Int64("amount_due_rupiah", due),
			zap.Time("approved_at", now),
			zap.Time("funding_expires_at", c.FundingExpiresAt),
		)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return approved, nil
}

// Reject is terminal for the campaign. It writes no billing/ledger/credit and
// frees the seller slot.
func (s *PromotionContractService) Reject(
	ctx context.Context,
	adminID uuid.UUID,
	contractID uuid.UUID,
	reason string,
) (*entity.Contract, error) {
	if adminID == uuid.Nil {
		return nil, fmt.Errorf("RejectPromotion: admin_id required")
	}
	if contractID == uuid.Nil {
		return nil, fmt.Errorf("RejectPromotion: contract_id required")
	}
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return nil, ErrPromotionReviewReasonRequired
	}

	var rejected *entity.Contract
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Cutover freeze: first lock in the transaction.
		if err := cutover.AssertWritable(ctx, tx); err != nil {
			return err
		}
		c, err := s.repo.GetForUpdate(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if c.Status != entity.StatusPendingReview {
			return ErrPromotionNotPendingReview
		}
		now, err := s.repo.GetDBTime(ctx, tx)
		if err != nil {
			return fmt.Errorf("read db time: %w", err)
		}
		from := c.Status
		c.Status = entity.StatusRejected
		c.RejectedAt = &now
		c.RejectedBy = &adminID
		c.ReviewedAt = &now
		c.ReviewReason = &trimmed
		c.UpdatedAt = now
		if err := s.repo.Reject(ctx, tx, c); err != nil {
			return err
		}
		if err := s.recordReviewDecision(ctx, tx, c, from,
			"reject", "admin", &adminID, &trimmed); err != nil {
			return err
		}
		if err := s.emitCampaignEvent(ctx, tx, "promotion.campaign.rejected", c, map[string]any{
			"contract_id":      c.ID.String(),
			"seller_id":        c.SellerID.String(),
			"kind":             string(c.Kind),
			"status":           string(c.Status),
			"rejection_reason": trimmed,
		}); err != nil {
			return err
		}
		rejected = c
		s.log.Info("promotion_campaign_rejected",
			zap.String("contract_id", c.ID.String()),
			zap.String("seller_id", c.SellerID.String()),
			zap.String("admin_id", adminID.String()),
		)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rejected, nil
}

// GetCreative returns the campaign-owned creative and its ordered media assets.
func (s *PromotionContractService) GetCreative(
	ctx context.Context,
	contractID uuid.UUID,
) (*entity.Creative, []*entity.CreativeMediaAsset, error) {
	if contractID == uuid.Nil {
		return nil, nil, fmt.Errorf("GetCreative: contract_id required")
	}
	var creative *entity.Creative
	var assets []*entity.CreativeMediaAsset
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		creative, err = s.creatives.GetCreativeByContract(ctx, tx, contractID)
		if err != nil || creative == nil {
			return err
		}
		assets, err = s.creatives.ListCreativeAssetsInOrder(ctx, tx, creative.ID)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return creative, assets, nil
}

// listPendingReviews is the Admin review queue projection. Read-only.
func (s *PromotionContractService) ListPendingReviews(ctx context.Context, limit, offset int) ([]*entity.Contract, error) {
	var out []*entity.Contract
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		out, err = s.repo.ListByStatus(ctx, tx, entity.StatusPendingReview, limit, offset)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ReviewHistory returns the canonical review/authority history.
func (s *PromotionContractService) ReviewHistory(ctx context.Context, contractID uuid.UUID) ([]*contractRepo.ReviewHistoryEntry, error) {
	if contractID == uuid.Nil {
		return nil, fmt.Errorf("ReviewHistory: contract_id required")
	}
	var out []*contractRepo.ReviewHistoryEntry
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		out, err = s.history.ListByContract(ctx, tx, contractID)
		return err
	})
	return out, err
}

func (s *PromotionContractService) recordReviewDecision(
	ctx context.Context,
	tx db.Tx,
	c *entity.Contract,
	from entity.Status,
	action, actorType string,
	actorUserID *uuid.UUID,
	reason *string,
) error {
	if s.history == nil {
		return nil
	}
	entry := &contractRepo.ReviewHistoryEntry{
		ID:          uuid.New(),
		ContractID:  c.ID,
		FromStatus:  string(from),
		ToStatus:    string(c.Status),
		Action:      action,
		ActorType:   actorType,
		ActorUserID: actorUserID,
		Reason:      reason,
		CreatedAt:   c.UpdatedAt,
	}
	if err := s.history.Insert(ctx, tx, entry); err != nil {
		return err
	}
	return nil
}

// emitCampaignEvent writes the notification event in the SAME transaction as
// the state transition. A nil outbox (unit composition) is a no-op; production
// wiring supplies the canonical OutboxRepository.
func (s *PromotionContractService) emitCampaignEvent(
	ctx context.Context,
	tx db.Tx,
	eventType string,
	c *entity.Contract,
	payload map[string]any,
) error {
	if s.outbox == nil {
		return nil
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal %s payload: %w", eventType, err)
	}
	if err := s.outbox.Append(ctx, tx, outboxpkg.NewEnvelope(eventType, c.ID, b)); err != nil {
		return fmt.Errorf("insert %s outbox event: %w", eventType, err)
	}
	return nil
}

// emitCampaignActivated notifies the seller that a prepared campaign has been
// funded and is now delivering. It runs in the SAME transaction as the
// prepared→active transition; a nil outbox is a no-op (unit composition).
// Fully credit-funded approvals never reach this path: approval already emits
// the approved-and-active event, so no second activation event is produced.
func (s *PromotionContractService) emitCampaignActivated(
	ctx context.Context,
	tx db.Tx,
	c *entity.Contract,
) error {
	return s.emitCampaignEvent(ctx, tx, "promotion.campaign.activated", c, map[string]any{
		"contract_id": c.ID.String(),
		"seller_id":   c.SellerID.String(),
		"kind":        string(c.Kind),
		"status":      string(c.Status),
	})
}

// ============================================================================
// PREVIEW FUNDING Ã¢â‚¬â€ read-only shortage projection (no mutations)
// ============================================================================

// PreviewFunding returns the canonical funding sufficiency projection for a
// proposed promotion. It applies the same input validation as Create (kind,
// budget positivity, duration positivity, minimum daily budget, explicit
// geography selection, and canonical Geography Master vocabulary) but performs
// NO financial mutations, NO contract creation, and NO locking.
//
// The PROMOTION_CREDIT is read via a non-locking snapshot. If the balance
// changes between this call and the subsequent approval, approval will
// independently re-read the balance under lock and compute the actual amount.
// PreviewFunding is informational guidance, not a reservation.
//
// AUTHORITY: single canonical funding projection. There is no second
// calculation path. The shortage formula is:
//
//	shortage = max(required_cost - available_funding, 0)
func (s *PromotionContractService) PreviewFunding(
	ctx context.Context,
	input CreatePromotionInput,
) (*FundingPreview, error) {
	if input.SellerID == uuid.Nil {
		return nil, fmt.Errorf("PreviewFunding: seller_id required")
	}
	if !input.Kind.IsValid() {
		return nil, ErrPromotionKindInvalid
	}
	if input.BudgetRupiah <= 0 {
		return nil, ErrPromotionBudgetInvalid
	}
	if err := validateContractDuration(input.Kind, input.DurationDays); err != nil {
		return nil, err
	}
	// Pre-payment queue gate: Internal requires a valid queue. External is one
	// campaign-owned creative, validated at submit; preview only needs its
	// presence.
	if input.Kind == entity.KindExternal {
		if input.Creative == nil || len(input.Creative.Media) == 0 {
			return nil, ErrPromotionCreativeRequired
		}
	} else if err := s.validateQueueConfig(ctx, input.SellerID, input.Kind, input.Targets); err != nil {
		return nil, err
	}
	// Geography gate: mirrors Create exactly (canonical Ã‚Â§8.4). PreviewFunding
	// must reject the same invalid selections so the UI never previews a
	// promotion it cannot create.
	if err := validateGeographySelection(input.CityIDs, input.Nationwide); err != nil {
		return nil, err
	}

	var preview *FundingPreview
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Minimum daily budget rule Ã¢â‚¬â€ same authority as Create.
		minDaily, err := s.config.GetPromotionMinDailyBudget(ctx, tx)
		if err != nil {
			return fmt.Errorf("read promotion minimum daily budget: %w", err)
		}
		required, overflow := mulNonNeg(minDaily, input.DurationDays)
		if overflow {
			return &ErrPromotionBudgetBelowMinimum{
				Budget:   input.BudgetRupiah,
				Required: math.MaxInt64,
			}
		}
		if input.BudgetRupiah < required {
			return &ErrPromotionBudgetBelowMinimum{
				Budget:   input.BudgetRupiah,
				Required: required,
			}
		}

		// Vocabulary parity with Create: every city/regency ID must resolve
		// against the ONE canonical Geography Master now, so PreviewFunding can
		// never accept an ID that Create would later reject. Read-only.
		if !input.Nationwide {
			if _, err := s.canonicalizeCityIDs(ctx, tx, input.CityIDs); err != nil {
				return err
			}
		}

		// Read the seller's current PROMOTION_CREDIT Ã¢â‚¬â€ non-locking, read-only.
		var availableFunding int64
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE((
				SELECT balance FROM financial_accounts
				WHERE account_type = $1 AND user_id = $2 AND holder_id IS NULL
			), 0)
		`, finance.AccountPromotionCredit, input.SellerID).Scan(&availableFunding); err != nil {
			return fmt.Errorf("read promotion credit: %w", err)
		}

		requiredCost := input.BudgetRupiah
		shortage := requiredCost - availableFunding
		if shortage < 0 {
			shortage = 0
		}

		// Estimated impressions from the single canonical calculator, using the
		// same platform CPM authority Create snapshots. No second formula.
		cpm, err := s.config.GetPromotionCPM(ctx, tx)
		if err != nil {
			return fmt.Errorf("read promotion cpm: %w", err)
		}
		estimatedImpressions, _ := finance.PromotionEstimatedImpressions(requiredCost, cpm)

		preview = &FundingPreview{
			RequiredCost:         requiredCost,
			AvailableFunding:     availableFunding,
			CreditApplied:        requiredCost - shortage,
			Shortage:             shortage,
			PaymentRequired:      shortage > 0,
			EstimatedImpressions: estimatedImpressions,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return preview, nil
}

// ============================================================================
// CONTRACT FUNDING FINALIZER Ã¢â‚¬â€ shared by webhook and discovery
// ============================================================================

// FinalizePromotionContractFunding is the single Promotion funding/activation
// authority. Billing delegates here after the payment row has been settled in
// the same db.Tx. It either funds+activates the contract or records a refund
// liability when the contract can no longer be funded.
func (s *PromotionContractService) FinalizePromotionContractFunding(
	ctx context.Context,
	tx db.Tx,
	billing *billingentity.BillingTransaction,
	paymentID *uuid.UUID,
	paymentMethodCode *string,
	serviceFeeAmount int64,
) (billingapp.PromotionFundingOutcome, error) {
	if billing == nil {
		return billingapp.PromotionFundingNoChange, fmt.Errorf("promotion funding finalizer: billing is required")
	}
	if billing.Type != billingentity.TypePromotionContractFunding {
		return billingapp.PromotionFundingNoChange, fmt.Errorf("promotion funding finalizer: unexpected billing type %s", billing.Type)
	}
	if billing.TargetID == uuid.Nil {
		return billingapp.PromotionFundingNoChange, fmt.Errorf("promotion funding finalizer: billing target_id required")
	}
	if billing.GrossAmount.Int64() <= 0 {
		return billingapp.PromotionFundingNoChange, fmt.Errorf("promotion funding finalizer: billing amount must be positive")
	}
	if billing.PlatformFeePercent != 0 || billing.PlatformFeeAmount.Int64() != 0 {
		return billingapp.PromotionFundingNoChange, fmt.Errorf("promotion funding finalizer: billing must not carry a platform fee")
	}

	c, err := s.repo.GetForUpdate(ctx, tx, billing.TargetID)
	if err != nil {
		return billingapp.PromotionFundingNoChange, err
	}
	if c.SellerID != billing.PayerID {
		return billingapp.PromotionFundingNoChange, ErrPromotionContractNotOwned
	}
	now, err := s.repo.GetDBTime(ctx, tx)
	if err != nil {
		return billingapp.PromotionFundingNoChange, fmt.Errorf("read db time: %w", err)
	}
	allocationBal, err := s.ledger.GetAccountBalanceForUpdate(ctx, tx, c.AllocationAccountID)
	if err != nil {
		return billingapp.PromotionFundingNoChange, fmt.Errorf("lock promotion allocation: %w", err)
	}

	switch c.Status {
	case entity.StatusActive:
		if allocationBal.Int64() != c.BudgetRupiah {
			return billingapp.PromotionFundingNoChange, fmt.Errorf("active contract %s has partial allocation %d/%d", c.ID, allocationBal.Int64(), c.BudgetRupiah)
		}
		return billingapp.PromotionFundingNoChange, nil
	case entity.StatusFinalized:
		if billing.Status == billingentity.StatusPending {
			return billingapp.PromotionFundingRefundOnly, s.recordLateCaptureRefund(ctx, tx, billing, paymentID)
		}
		return billingapp.PromotionFundingNoChange, nil
	case entity.StatusPrepared:
		// A prepared campaign is payable ONLY through an explicit approval
		// record (admin or legacy_implicit). A billing alone is never proof.
		if c.ApprovedAt == nil || !c.ApprovalSource.IsValid() {
			return billingapp.PromotionFundingNoChange, ErrPromotionNotApproved
		}
		deadlinePassed := !now.Before(c.FundingExpiresAt)
		eligible, err := s.fundingEligible(ctx, tx, c)
		if err != nil {
			// Governance/DB errors are retryable and must not silently become
			// refund liabilities.
			return billingapp.PromotionFundingNoChange, err
		}

		// Recovery: the direct payment was already applied but activation did
		// not commit (should be impossible with the finalizer transaction).
		if allocationBal.Int64() == c.BudgetRupiah {
			if !deadlinePassed && eligible {
				if err := s.activatePrepared(ctx, tx, c, now); err != nil {
					return billingapp.PromotionFundingNoChange, err
				}
				if err := s.emitCampaignActivated(ctx, tx, c); err != nil {
					return billingapp.PromotionFundingNoChange, err
				}
				return billingapp.PromotionFundingPaid, nil
			}
			// Fully funded but cannot start: finalization split moves unused
			// direct payment to refund pending; no separate late-capture
			// liability (that would double count). The payment itself was
			// received, so the billing is paid; the refund liability is the
			// unused allocation remainder.
			//
			// The campaign never delivered, so the truthful cause is the
			// deadline when elapsed, otherwise the loss of eligibility.
			reason := entity.TerminalFundingFailed
			if deadlinePassed {
				reason = entity.TerminalPaymentExpired
			}
			if err := s.runFinalization(ctx, tx, c, billing, true, reason); err != nil {
				return billingapp.PromotionFundingNoChange, err
			}
			return billingapp.PromotionFundingPaid, nil
		}
		if allocationBal.Int64() != c.CreditAppliedRupiah {
			return billingapp.PromotionFundingNoChange, fmt.Errorf("prepared contract %s has unexpected allocation %d (credit=%d)", c.ID, allocationBal.Int64(), c.CreditAppliedRupiah)
		}
		if deadlinePassed || !eligible {
			if err := s.recordLateCaptureRefund(ctx, tx, billing, paymentID); err != nil {
				return billingapp.PromotionFundingNoChange, err
			}
			// Truthful cause: elapsed deadline vs post-capture ineligibility.
			reason := entity.TerminalFundingFailed
			if deadlinePassed {
				reason = entity.TerminalPaymentExpired
			}
			if err := s.runFinalization(ctx, tx, c, billing, false, reason); err != nil {
				return billingapp.PromotionFundingNoChange, err
			}
			return billingapp.PromotionFundingRefundOnly, nil
		}
		if billing.GrossAmount.Int64() != c.AmountDueRupiah {
			return billingapp.PromotionFundingNoChange, fmt.Errorf("promotion funding amount mismatch: billing=%d due=%d", billing.GrossAmount.Int64(), c.AmountDueRupiah)
		}
		if err := s.finance.RecordPromotionContractFunding(ctx, tx, c.ID, c.SellerID, c.AmountDueRupiah); err != nil {
			return billingapp.PromotionFundingNoChange, err
		}
		allocationAfter, err := s.ledger.GetAccountBalanceForUpdate(ctx, tx, c.AllocationAccountID)
		if err != nil {
			return billingapp.PromotionFundingNoChange, fmt.Errorf("read funded allocation: %w", err)
		}
		if allocationAfter.Int64() != c.BudgetRupiah {
			return billingapp.PromotionFundingNoChange, fmt.Errorf("funded allocation mismatch: got %d want %d", allocationAfter.Int64(), c.BudgetRupiah)
		}
		if err := s.activatePrepared(ctx, tx, c, now); err != nil {
			return billingapp.PromotionFundingNoChange, err
		}
		if err := s.emitCampaignActivated(ctx, tx, c); err != nil {
			return billingapp.PromotionFundingNoChange, err
		}
		return billingapp.PromotionFundingPaid, nil
	default:
		return billingapp.PromotionFundingNoChange, fmt.Errorf("promotion funding finalizer: contract status %s cannot be funded", c.Status)
	}
}

// RecordPromotionLateCapture records a refund liability for a gateway capture
// that arrived after the contract/payment became terminal. It never activates,
// allocates, or credits Kredit Promosi.
func (s *PromotionContractService) RecordPromotionLateCapture(
	ctx context.Context,
	tx db.Tx,
	billing *billingentity.BillingTransaction,
	paymentID uuid.UUID,
	serviceFeeAmount int64,
) error {
	if billing == nil {
		return fmt.Errorf("promotion late capture: billing is required")
	}
	if paymentID == uuid.Nil {
		return fmt.Errorf("promotion late capture: payment_id required")
	}
	return s.recordLateCaptureRefund(ctx, tx, billing, &paymentID)
}

func (s *PromotionContractService) recordLateCaptureRefund(
	ctx context.Context,
	tx db.Tx,
	billing *billingentity.BillingTransaction,
	paymentID *uuid.UUID,
) error {
	if paymentID == nil || *paymentID == uuid.Nil {
		return fmt.Errorf("promotion late capture refund: payment_id required")
	}
	return s.finance.RecordPromotionLateCaptureRefund(
		ctx, tx, *paymentID, billing.TargetID, billing.PayerID, billing.GrossAmount.Int64(),
	)
}

func (s *PromotionContractService) activatePrepared(
	ctx context.Context,
	tx db.Tx,
	c *entity.Contract,
	now time.Time,
) error {
	if c.ApprovedAt == nil || !c.ApprovalSource.IsValid() {
		return ErrPromotionNotApproved
	}
	if c.Status != entity.StatusPrepared {
		return ErrPromotionNotPayable
	}
	c.Status = entity.StatusActive
	c.PlannedStart = now
	c.PlannedFinish = now.Add(time.Duration(c.DurationDays) * 24 * time.Hour)
	if err := s.repo.Update(ctx, tx, c); err != nil {
		return fmt.Errorf("activate promotion contract: %w", err)
	}
	s.log.Info("promotion_contract_activated",
		zap.String("contract_id", c.ID.String()),
		zap.String("seller_id", c.SellerID.String()),
		zap.Time("planned_start", c.PlannedStart),
		zap.Time("planned_finish", c.PlannedFinish),
	)
	return nil
}

// fundingEligible revalidates the canonical Start preconditions that can
// change after creation.
func (s *PromotionContractService) fundingEligible(
	ctx context.Context,
	tx db.Tx,
	c *entity.Contract,
) (bool, error) {
	if s.gate != nil {
		if err := s.gate.EnsureCanPromote(ctx, tx, c.SellerID); err != nil {
			if errors.Is(err, auth.ErrMarketAuthorityRequired) {
				return false, nil
			}
			return false, err
		}
	}
	checker := func(tt promoentity.TargetType, tid *uuid.UUID) (bool, string, error) {
		if s.operability == nil {
			return true, "", nil
		}
		return s.operability.CheckOperability(ctx, string(tt), tid)
	}
	target, err := s.targets.ResolveEffectiveTarget(ctx, tx, c.ID, checker)
	if err != nil {
		return false, err
	}
	return target != nil, nil
}

// ============================================================================
// FINALIZE Ã¢â‚¬â€ seller stop / planned-finish completion boundary
// ============================================================================

// Finalize runs the canonical finalization boundary:
//
//	freeze issuance: invalidate every outstanding 'issued' Delivery Ticket
//	  (Phase 3 boundary) so a finalized contract can never let an old ticket
//	  produce a Qualified Impression or a charge
//	Ã¢â€ â€™ release remaining allocation exactly once (amount read from the ACTUAL
//	  allocation ledger balance, never from a mutable contract counter)
//	Ã¢â€ â€™ status finalized
//
// Prepared contracts are finalizable too (seller Stop or the 24h funding
// deadline). They have no tickets, so finalization only releases the
// credit-origin allocation.
//
// Release uses FinanceService.RecordPromotionAllocationRelease whose ledger
// idempotency key is per contract, so a duplicate/concurrent finalization can
// never release twice (the row lock serializes duplicates first).
//
// Lock order (contract row first) makes the Qualify vs Finalize race legal:
// either the qualify committed its charge before finalize observed the
// updated allocation (exact remainder released), or finalize invalidated the
// tickets first and the qualify observes a finalized contract / invalidated
// ticket and never charges. There is no third outcome.
func (s *PromotionContractService) Finalize(ctx context.Context, input FinalizePromotionInput) error {
	if input.SellerID == uuid.Nil || input.ContractID == uuid.Nil {
		return fmt.Errorf("FinalizePromotion: seller_id and contract_id required")
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.finalizeWithFundingLock(ctx, tx, input.ContractID, &input.SellerID,
			entity.TerminalSellerStopped, "withdraw", "seller", &input.SellerID)
	})
}

// FinalizeBySystem is the system-triggered finalization entry used by the
// planned-finish finalization worker. It runs the SAME canonical finalization
// boundary as the seller path (one finalization authority, no duplicated
// logic) minus the seller-ownership check: the worker acts on behalf of the
// platform, not on behalf of a caller. Concurrency safety is inherited from
// the boundary itself Ã¢â‚¬â€ the contract row lock serializes concurrent triggers
// (worker vs worker, worker vs seller stop), the status check makes the
// second arrival a no-op, and the ledger release idempotency key
// (promotion_allocation_release_<contract_id>) guarantees the remaining
// allocation is released EXACTLY ONCE no matter how many processes observe
// the same contract.
//
// reason distinguishes the two system boundaries: the clock reaching
// planned_finish (SCHEDULE_COMPLETED) versus every target becoming
// permanently inoperable (TARGET_INELIGIBLE). A paused contract is never
// selected by either due-query, so pause time can never terminate a campaign.
func (s *PromotionContractService) FinalizeBySystem(ctx context.Context, contractID uuid.UUID, reason entity.TerminalReason) error {
	if contractID == uuid.Nil {
		return fmt.Errorf("FinalizeBySystem: contract_id required")
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.finalizeWithFundingLock(ctx, tx, contractID, nil, reason, "", "", nil)
	})
}

// finalizeWithFundingLock acquires the funding billing row before the contract
// row so finalization and the payment callback share the lock order:
// payment -> billing -> contract -> allocation.
func (s *PromotionContractService) finalizeWithFundingLock(
	ctx context.Context,
	tx db.Tx,
	contractID uuid.UUID,
	sellerID *uuid.UUID,
	reason entity.TerminalReason,
	historyAction string,
	actorType string,
	actorID *uuid.UUID,
) error {
	// Cutover freeze: first lock in the transaction. Covers Finalize,
	// Cancel, AdminStop, and FinalizeBySystem through this single boundary.
	if err := cutover.AssertWritable(ctx, tx); err != nil {
		return err
	}
	c0, err := s.repo.GetByID(ctx, tx, contractID)
	if err != nil {
		return err
	}
	if sellerID != nil && c0.SellerID != *sellerID {
		return ErrPromotionContractNotOwned
	}

	var billing *billingentity.BillingTransaction
	if c0.AmountDueRupiah > 0 {
		if s.billing == nil {
			return ErrPromotionBillingNotConfig
		}
		billing, err = s.billing.LockFundingByContract(ctx, tx, contractID)
		if err != nil {
			return fmt.Errorf("lock promotion funding billing: %w", err)
		}
	}

	c, err := s.repo.GetForUpdate(ctx, tx, contractID)
	if err != nil {
		return err
	}
	if sellerID != nil && c.SellerID != *sellerID {
		return ErrPromotionContractNotOwned
	}
	fromStatus := c.Status
	billingPaid := billing != nil && billing.Status == billingentity.StatusPaid
	if err := s.runFinalization(ctx, tx, c, billing, billingPaid, reason); err != nil {
		return err
	}
	if historyAction != "" {
		if err := s.recordReviewDecision(ctx, tx, c, fromStatus,
			historyAction, actorType, actorID, nil); err != nil {
			return err
		}
	}
	return nil
}

// FinalizeDueContracts finalizes every contract whose trigger has arrived:
// prepared contracts at funding_expires_at, active contracts at
// planned_finish. The seller must never have to finalize manually just to
// recover unused allocation.
//
// It is an ORCHESTRATION entry, not a second finalization authority: each
// due contract is delegated to the canonical FinalizeBySystem boundary in
// its own transaction. A failure on one contract is logged and skipped so a
// single bad row cannot stall the queue; the next cycle retries it because
// the due query re-selects non-finalized past-finish contracts.
// Returns the number of contracts actually finalized this run.
func (s *PromotionContractService) FinalizeDueContracts(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		return 0, fmt.Errorf("FinalizeDueContracts: limit must be positive (got %d)", limit)
	}
	var due []uuid.UUID
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		now, err := s.repo.GetDBTime(ctx, tx)
		if err != nil {
			return fmt.Errorf("read db time: %w", err)
		}
		due, err = s.repo.ListDueForFinalization(ctx, tx, now, limit)
		return err
	})
	if err != nil {
		return 0, err
	}

	finalized := 0
	for _, id := range due {
		// The due query selects both boundaries: a prepared contract whose
		// funding window elapsed, and an active contract whose planned window
		// finished. Read the row (cheap, pool-backed, read-only) to pick the
		// truthful terminal reason instead of collapsing both into one.
		reason, reasonErr := s.dueTerminalReason(ctx, id)
		if reasonErr != nil {
			s.log.Warn("promotion_due_reason_read_failed",
				zap.String("contract_id", id.String()),
				zap.Error(reasonErr),
			)
			continue
		}
		if err := s.FinalizeBySystem(ctx, id, reason); err != nil {
			if errors.Is(err, ErrPromotionAlreadyFinalized) {
				// Concurrent trigger (another worker/process or a seller stop)
				// won the race Ã¢â‚¬â€ the contract is finalized exactly once, which
				// is the required outcome.
				continue
			}
			s.log.Warn("promotion_planned_finish_finalization_failed",
				zap.String("contract_id", id.String()),
				zap.Error(err),
			)
			continue
		}
		finalized++
		s.log.Info("promotion_planned_finish_finalized",
			zap.String("contract_id", id.String()),
			zap.String("terminal_reason", reason.String()),
		)
	}
	return finalized, nil
}

// dueTerminalReason resolves WHY a due contract is terminating:
//   - prepared Ã¢â€ â€™ its 24h funding window elapsed        Ã¢â€ â€™ PAYMENT_EXPIRED
//   - active   Ã¢â€ â€™ its planned delivery window finished   Ã¢â€ â€™ SCHEDULE_COMPLETED
//
// Any other status is a CONTRADICTION: the due query only selects prepared and
// active rows. Returning a "closest" reason would write a false history, so it
// fails closed instead. The caller logs and skips the row; the authoritative
// finalization boundary re-reads the row FOR UPDATE anyway.
func (s *PromotionContractService) dueTerminalReason(ctx context.Context, contractID uuid.UUID) (entity.TerminalReason, error) {
	var status entity.Status
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetByID(ctx, tx, contractID)
		if err != nil {
			return err
		}
		status = c.Status
		return nil
	})
	if err != nil {
		return "", err
	}
	switch status {
	case entity.StatusPrepared:
		return entity.TerminalPaymentExpired, nil
	case entity.StatusActive:
		return entity.TerminalScheduleCompleted, nil
	default:
		return "", fmt.Errorf("promotion due reason: status %q is not a finalization trigger (contract %s)", status, contractID)
	}
}

// FinalizeContractsWithoutOperableTargets is the canonical safety sweep for
// contracts that lost every deliverable target. It is an ORCHESTRATION entry
// only: each candidate is delegated to the SAME canonical finalization
// boundary (inside its own transaction), never a second finalization path.
//
// A contract is finalized only when it is active AND it has no operable target
// AND every inoperable reason is permanent. Temporary conditions (e.g.
// seller_inactive, for_sale_hidden) never finalize. A keyset cursor walks
// active contracts by id across cycles so a large active set is observed over
// time instead of starving the tail.
func (s *PromotionContractService) FinalizeContractsWithoutOperableTargets(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		return 0, fmt.Errorf("FinalizeContractsWithoutOperableTargets: limit must be positive (got %d)", limit)
	}

	s.operabilitySweepMu.Lock()
	after := s.operabilitySweepAfter
	s.operabilitySweepMu.Unlock()

	var ids []uuid.UUID
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		ids, err = s.repo.ListActiveContractIDsAfter(ctx, tx, after, limit)
		return err
	}); err != nil {
		return 0, err
	}

	finalized := 0
	processed := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		done, err := s.finalizeIfNoPermanentInoperableTargets(ctx, id)
		if err != nil {
			// One bad row must not stall the sweep; the next full pass retries
			// it because the contract stays active.
			s.log.Warn("promotion_no_operable_target_finalization_failed",
				zap.String("contract_id", id.String()),
				zap.Error(err),
			)
		} else if done {
			finalized++
		}
		processed++
	}

	s.operabilitySweepMu.Lock()
	switch {
	case processed == 0:
		// No progress (empty page or immediate cancellation): keep the cursor.
		s.operabilitySweepAfter = after
	case processed < len(ids):
		// Cancelled mid-page: resume after the last attempted id.
		s.operabilitySweepAfter = ids[processed-1]
	case len(ids) < limit:
		// Reached the end of the active set: wrap to the beginning next cycle.
		s.operabilitySweepAfter = uuid.Nil
	default:
		s.operabilitySweepAfter = ids[len(ids)-1]
	}
	s.operabilitySweepMu.Unlock()

	return finalized, nil
}

// sweepOutcome is the result of one operability-sweep evaluation.
type sweepOutcome int

const (
	// sweepKeep means the contract still has a deliverable target or a
	// temporary condition that may recover Ã¢â‚¬â€ leave it untouched.
	sweepKeep sweepOutcome = iota
	// sweepFinalize means the contract is permanently undeliverable.
	sweepFinalize
	// sweepPause means the promoted OBJECT is (temporarily, by policy)
	// ineligible. Per Owner decision D12 this PAUSES the campaign instead of
	// terminating it, so the remaining duration and allocation are preserved
	// and the seller can resume after re-approval.
	sweepPause
)

// finalizeIfNoPermanentInoperableTargets evaluates one contract and applies
// the canonical consequence.
//
// Kind-aware rule (D12):
//   - INTERNAL: every permanently inoperable target Ã¢â€ â€™ finalize with
//     TARGET_INELIGIBLE (unchanged behaviour).
//   - EXTERNAL: an ineligible promoted object Ã¢â€ â€™ PAUSE. A running campaign is
//     never terminated because its object became hidden/rejected/unapproved.
//
// The evaluation is read-only and does NOT hold the contract row before
// acting, so the canonical billing Ã¢â€ â€™ contract Ã¢â€ â€™ ticket Ã¢â€ â€™ allocation lock order
// is preserved. A target that recovers between evaluation and the transition
// is still handled by that boundary: outstanding tickets are invalidated, the
// release is idempotent, and pause/resume are state-guarded.
func (s *PromotionContractService) finalizeIfNoPermanentInoperableTargets(ctx context.Context, contractID uuid.UUID) (bool, error) {
	outcome, err := s.evaluateOperabilityOutcome(ctx, contractID)
	if err != nil {
		return false, err
	}
	switch outcome {
	case sweepKeep:
		return false, nil
	case sweepPause:
		if err := s.PauseBySystem(ctx, contractID); err != nil {
			if errors.Is(err, ErrPromotionNotPausable) {
				// A concurrent transition already moved it out of active.
				return false, nil
			}
			return false, err
		}
		s.log.Info("promotion_paused_object_ineligible",
			zap.String("contract_id", contractID.String()),
		)
		return false, nil
	case sweepFinalize:
		if err := s.FinalizeBySystem(ctx, contractID, entity.TerminalTargetIneligible); err != nil {
			if errors.Is(err, ErrPromotionAlreadyFinalized) {
				// A concurrent trigger won; the contract is finalized exactly once.
				return false, nil
			}
			return false, err
		}
		s.log.Info("promotion_finalized_no_operable_target",
			zap.String("contract_id", contractID.String()),
		)
		return true, nil
	default:
		return false, nil
	}
}

// evaluateOperabilityOutcome is the read-only decision core for the sweep.
//
// Rules:
//   - not active Ã¢â€ â€™ keep (paused/prepared/finalized are governed elsewhere);
//   - at least one operable target Ã¢â€ â€™ keep;
//   - zero targets Ã¢â€ â€™ finalize (nothing can ever recover);
//   - EXTERNAL with only OBJECT-ineligibility reasons Ã¢â€ â€™ PAUSE (D12);
//   - EXTERNAL with a reversible non-object reason (e.g. seller_inactive) Ã¢â€ â€™
//     keep, exactly like internal;
//   - INTERNAL: finalize only when every reason is permanent.
func (s *PromotionContractService) evaluateOperabilityOutcome(ctx context.Context, contractID uuid.UUID) (sweepOutcome, error) {
	var c *entity.Contract
	var targets []*entity.ContractTarget
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		c, err = s.repo.GetByID(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if c.Status != entity.StatusActive {
			return nil
		}
		targets, err = s.targets.ListTargets(ctx, tx, c.ID)
		return err
	})
	if err != nil {
		return sweepKeep, err
	}
	if c == nil || c.Status != entity.StatusActive {
		return sweepKeep, nil
	}
	if len(targets) == 0 {
		// Zero targets is permanent: nothing can recover.
		return sweepFinalize, nil
	}
	if s.operability == nil {
		// No authority wired: cannot prove inoperability. Keep the contract.
		return sweepKeep, nil
	}

	hasReversible := false
	objectIneligible := false
	for _, t := range targets {
		operable, reason, err := s.operability.CheckOperability(ctx, string(t.TargetType), &t.TargetID)
		if err != nil {
			return sweepKeep, err
		}
		if operable {
			// At least one deliverable target remains: keep the contract.
			return sweepKeep, nil
		}
		if promoentity.IsObjectIneligibilityReason(reason) {
			objectIneligible = true
		}
		if promoentity.IsReversibleReason(reason) {
			hasReversible = true
		}
	}

	// D12: an External campaign whose promoted object became ineligible is
	// PAUSED, never terminated. Its allocation and remaining duration are
	// preserved; the seller resumes manually after re-approval.
	if c.Kind == entity.KindExternal && objectIneligible {
		return sweepPause, nil
	}

	// Any reversible reason means a target may come back, so do not finalize.
	if hasReversible {
		return sweepKeep, nil
	}
	return sweepFinalize, nil
}

// runFinalization is the single canonical finalization core shared by the
// seller stop path (Finalize), the planned-finish system path
// (FinalizeBySystem), the payment-expiry path, and the no-operable-target
// sweep. Caller must have already loaded the contract row FOR UPDATE inside
// the caller's transaction.
//
// reason is recorded on the contract as its truthful terminal cause. It is
// required: every caller knows exactly which boundary it is crossing, and an
// unrecorded finalization would leave an unexplainable terminal row.
func (s *PromotionContractService) runFinalization(
	ctx context.Context,
	tx db.Tx,
	c *entity.Contract,
	billing *billingentity.BillingTransaction,
	billingPaid bool,
	reason entity.TerminalReason,
) error {
	if c.Status.IsFinalized() || c.Status == entity.StatusFinalizing {
		return ErrPromotionAlreadyFinalized
	}
	if !reason.IsValid() {
		return fmt.Errorf("promotion finalization: invalid terminal reason %q", reason)
	}
	// STATUSÃ¢â€ â€REASON COHERENCE: a terminal reason must be a truthful cause of
	// leaving THIS state. Without this guard a caller could record e.g.
	// SCHEDULE_COMPLETED on a contract that was paused, inventing history.
	if !reason.IsValidForStatus(c.Status) {
		return fmt.Errorf("promotion finalization: reason %q is not valid for status %q", reason, c.Status)
	}

	// Freeze outstanding tickets BEFORE any release: an issued ticket can
	// never charge after finalization (Phase 3 boundary).
	if err := s.delivery.InvalidateIssuedForContract(ctx, tx, c.ID); err != nil {
		return fmt.Errorf("invalidate outstanding delivery tickets: %w", err)
	}

	now, err := s.repo.GetDBTime(ctx, tx)
	if err != nil {
		return fmt.Errorf("read db time: %w", err)
	}

	// Remaining allocation comes from the ledger account balance (FOR
	// UPDATE) Ã¢â‚¬â€ the only financial truth.
	allocationBal, err := s.ledger.GetAccountBalanceForUpdate(ctx, tx, c.AllocationAccountID)
	if err != nil {
		return fmt.Errorf("read allocation balance for finalization: %w", err)
	}
	remaining := allocationBal.Int64()

	// Closing an unstarted contract's pending funding obligation is part of
	// the same finalization boundary.
	if c.Status == entity.StatusPrepared && billing != nil && !billingPaid {
		if s.billing == nil {
			return ErrPromotionBillingNotConfig
		}
		if err := s.billing.MarkFailed(ctx, tx, billing.ID); err != nil {
			return fmt.Errorf("close promotion funding billing: %w", err)
		}
	}

	// directFunded is the portion of the allocation that came from a verified
	// direct payment (as opposed to Kredit Promosi). It must be inferred from
	// the funding snapshot plus the ACTUAL allocation balance, because the
	// ledger is the only financial truth.
	//
	// PAUSED IS A DELIVERING STATE for this inference: a paused campaign has
	// already been fully funded and has already started delivering, exactly
	// like an active one. Pause moves no money, so the split arithmetic is
	// identical Ã¢â‚¬â€ treating it as "unknown" would make a paused campaign
	// impossible to stop and would strand the seller's allocation.
	directFunded := int64(0)
	if billingPaid {
		switch {
		case c.Status == entity.StatusActive, c.Status == entity.StatusPaused:
			directFunded = c.AmountDueRupiah
		case c.Status == entity.StatusPrepared && allocationBal.Int64() == c.BudgetRupiah:
			directFunded = c.AmountDueRupiah
		case c.Status == entity.StatusPrepared && allocationBal.Int64() == c.CreditAppliedRupiah:
			// Payment received but never applied; the caller records the
			// refund liability separately.
			directFunded = 0
		default:
			return fmt.Errorf("promotion finalization: cannot infer direct funding for status=%s allocation=%d", c.Status, allocationBal.Int64())
		}
	}
	totalFunded := c.CreditAppliedRupiah + directFunded
	spent := totalFunded - remaining
	if spent < 0 {
		return fmt.Errorf("promotion finalization: negative spent (%d funded, %d remaining)", totalFunded, remaining)
	}
	creditConsumed := spent
	if creditConsumed > c.CreditAppliedRupiah {
		creditConsumed = c.CreditAppliedRupiah
	}
	creditRemaining := c.CreditAppliedRupiah - creditConsumed
	directConsumed := spent - creditConsumed
	directRemaining := directFunded - directConsumed
	if directRemaining < 0 {
		return fmt.Errorf("promotion finalization: direct remainder negative (funded=%d consumed=%d)", directFunded, directConsumed)
	}
	if creditRemaining+directRemaining != remaining {
		return fmt.Errorf("promotion finalization split mismatch: credit=%d refund=%d allocation=%d",
			creditRemaining, directRemaining, remaining)
	}

	if creditRemaining > 0 || directRemaining > 0 {
		if err := s.finance.RecordPromotionAllocationReleaseSplit(
			ctx, tx, c.ID, c.SellerID, creditRemaining, directRemaining,
		); err != nil {
			return fmt.Errorf("release remaining allocation: %w", err)
		}
	}

	c.Status = entity.StatusFinalized
	c.FinalizedAt = &now
	c.TerminalReason = reason
	if err := s.repo.Update(ctx, tx, c); err != nil {
		return err
	}

	// Batch 6C: terminal lifecycle notifications. The event is inserted in the
	// SAME transaction as the finalized row, so a state transition can never
	// commit without its notification and a failed insert rolls the transition
	// back. Silent reasons (SELLER_STOPPED, FUNDING_FAILED, TARGET_INELIGIBLE)
	// produce no event by policy.
	var finalEvent string
	switch reason {
	case entity.TerminalPaymentExpired:
		finalEvent = "promotion.campaign.funding_expired"
	case entity.TerminalScheduleCompleted:
		finalEvent = "promotion.campaign.completed"
	case entity.TerminalAdminStopped:
		finalEvent = "promotion.campaign.admin_stopped"
	}
	if finalEvent != "" {
		if err := s.emitCampaignEvent(ctx, tx, finalEvent, c, map[string]any{
			"contract_id":     c.ID.String(),
			"seller_id":       c.SellerID.String(),
			"kind":            string(c.Kind),
			"status":          string(c.Status),
			"terminal_reason": reason.String(),
		}); err != nil {
			return err
		}
	}

	s.log.Info("promotion_contract_finalized",
		zap.String("contract_id", c.ID.String()),
		zap.String("seller_id", c.SellerID.String()),
		zap.String("kind", string(c.Kind)),
		zap.String("terminal_reason", reason.String()),
		zap.Int64("released_to_credit", creditRemaining),
		zap.Int64("moved_to_refund_pending", directRemaining),
	)
	return nil
}

// GetCreditBalance returns the seller's current Kredit Promosi balance
// (read-only projection from the ledger).
func (s *PromotionContractService) GetCreditBalance(ctx context.Context, sellerID uuid.UUID) (int64, error) {
	if sellerID == uuid.Nil {
		return 0, fmt.Errorf("GetCreditBalance: seller_id required")
	}
	var balance int64
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT COALESCE((
				SELECT balance FROM financial_accounts
				WHERE account_type = $1 AND user_id = $2 AND holder_id IS NULL
			), 0)
		`, finance.AccountPromotionCredit, sellerID).Scan(&balance)
	})
	if err != nil {
		return 0, fmt.Errorf("read promotion credit: %w", err)
	}
	return balance, nil
}

// GetFundingBilling returns the single funding obligation for an owned
// contract. Returns (nil, nil) when the contract has no amount due.
func (s *PromotionContractService) GetFundingBilling(
	ctx context.Context,
	sellerID, contractID uuid.UUID,
) (*billingentity.BillingTransaction, error) {
	if sellerID == uuid.Nil || contractID == uuid.Nil {
		return nil, fmt.Errorf("GetFundingBilling: seller_id and contract_id required")
	}
	var out *billingentity.BillingTransaction
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetByID(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if c.SellerID != sellerID {
			return ErrPromotionContractNotOwned
		}
		if c.AmountDueRupiah == 0 {
			return nil
		}
		if s.billing == nil {
			return ErrPromotionBillingNotConfig
		}
		out, err = s.billing.GetFundingByContract(ctx, tx, contractID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Get returns a contract owned by the seller (read-only).
func (s *PromotionContractService) Get(ctx context.Context, sellerID, contractID uuid.UUID) (*entity.Contract, error) {
	if sellerID == uuid.Nil || contractID == uuid.Nil {
		return nil, fmt.Errorf("GetPromotion: seller_id and contract_id required")
	}
	var out *entity.Contract
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetByID(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if c.SellerID != sellerID {
			return ErrPromotionContractNotOwned
		}
		out = c
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// List returns every contract owned by the seller, newest first (read-only).
// Seller scoping is enforced by the query itself Ã¢â‚¬â€ a caller can only ever see
// contracts bound to the seller id they supply, so an HTTP handler passing the
// authenticated caller id can never read another seller's contracts.
func (s *PromotionContractService) List(ctx context.Context, sellerID uuid.UUID) ([]*entity.Contract, error) {
	if sellerID == uuid.Nil {
		return nil, fmt.Errorf("ListPromotions: seller_id required")
	}
	var out []*entity.Contract
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		out, err = s.repo.ListBySeller(ctx, tx, sellerID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *PromotionContractService) GetGeographyCityIDs(ctx context.Context, contractID uuid.UUID) ([]string, error) {
	var out []string
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		geos, err := s.geographies.ListByContract(ctx, tx, contractID)
		if err != nil {
			return err
		}
		for _, g := range geos {
			out = append(out, g.CityID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}

// ============================================================================
// TARGET QUEUE Ã¢â‚¬â€ Internal rolling queue max 10, External same authority
// ============================================================================

var (
	ErrQueueEmpty            = errors.New("promotion queue must contain at least one target")
	ErrQueueFull             = errors.New("promotion target queue is full (max 10)")
	ErrQueueDuplicate        = errors.New("target already in promotion queue")
	ErrQueueNotInternal      = errors.New("target queue only for internal promotions")
	ErrQueueExternalMismatch = errors.New("external promotion target type mismatch")

	// ErrExternalSingleTarget is returned when more than one target is
	// supplied for an external contract. An external campaign promotes
	// exactly ONE object: there is no product queue, no 10-product ceiling,
	// no refill, and no replace (owner decision D11).
	ErrExternalSingleTarget = errors.New("an external promotion promotes exactly one object")

	// ErrExternalNoTargetMutation is returned when Add/RemoveTarget is
	// attempted on an external contract. Its single object is fixed for the
	// life of the campaign; changing it requires a new campaign.
	ErrExternalNoTargetMutation = errors.New("external promotion target cannot be changed after creation")
	ErrQueueContractNotFound    = errors.New("promotion contract not found for queue operation")
)

// validateTargetKind enforces the contract-kind Ã¢â€ â€ target-type authority: an
// internal promotion may queue For Sale / Auction targets; an external
// promotion may queue internal targets only.
func validateTargetKind(kind entity.Kind, targetType string) error {
	switch kind {
	case entity.KindInternal:
		if targetType != "for_sale" && targetType != "auction" {
			return ErrQueueExternalMismatch
		}
	case entity.KindExternal:
		if targetType != string(promoentity.TargetTypeExternalCreative) {
			return ErrQueueExternalMismatch
		}
	default:
		return ErrPromotionKindInvalid
	}
	return nil
}

// validateTargetEligibility defers to the canonical commerce operability
// authority (ownership + eligibility). A nil adapter skips the check, exactly
// like the existing AddTarget path used by narrowly-scoped composition wiring.
func (s *PromotionContractService) validateTargetEligibility(ctx context.Context, sellerID uuid.UUID, targetType string, targetID uuid.UUID) error {
	if s.operability == nil {
		return nil
	}
	if err := s.operability.ValidateOwnership(ctx, sellerID, targetType, &targetID); err != nil {
		return fmt.Errorf("target ownership: %w", err)
	}
	operable, reason, err := s.operability.CheckOperability(ctx, targetType, &targetID)
	if err != nil {
		return err
	}
	if !operable {
		return fmt.Errorf("target not operable: %s", reason)
	}
	return nil
}

// validateQueueConfig validates a candidate promotion queue BEFORE any funding
// or payment: non-empty, kind-matched, duplicate-free, and each target
// canonically eligible. It is the single queue validation authority, shared by
// PreviewFunding (the funding gate) and, via appendTargetTx, by Create and
// AddTarget.
//
// Capacity differs by kind:
//   - INTERNAL: the rolling queue, at most MaxTargetsPerContract (10);
//   - EXTERNAL: EXACTLY ONE target. There is no queue, no refill and no
//     replace Ã¢â‚¬â€ the contract promotes a single external creative
//     (migration 000202 enforces the same rule structurally).
func (s *PromotionContractService) validateQueueConfig(ctx context.Context, sellerID uuid.UUID, kind entity.Kind, targets []PromotionTargetInput) error {
	if len(targets) == 0 {
		return ErrQueueEmpty
	}
	if kind == entity.KindExternal {
		if len(targets) > 1 {
			return ErrExternalSingleTarget
		}
	} else if len(targets) > entity.MaxTargetsPerContract {
		return ErrQueueFull
	}
	seen := make(map[uuid.UUID]struct{}, len(targets))
	for _, tgt := range targets {
		if tgt.TargetType == "" || tgt.TargetID == uuid.Nil {
			return fmt.Errorf("target_type and target_id are required for every queue entry")
		}
		if err := validateTargetKind(kind, tgt.TargetType); err != nil {
			return err
		}
		if _, dup := seen[tgt.TargetID]; dup {
			return ErrQueueDuplicate
		}
		seen[tgt.TargetID] = struct{}{}
		if err := s.validateTargetEligibility(ctx, sellerID, tgt.TargetType, tgt.TargetID); err != nil {
			return err
		}
	}
	return nil
}

// appendTargetTx validates and inserts one queue entry at the next position
// inside an existing contract transaction. It is the single insert path used by
// both Create (initial queue) and AddTarget (refill); the caller must hold the
// contract row FOR UPDATE.
func (s *PromotionContractService) appendTargetTx(ctx context.Context, tx db.Tx, c *entity.Contract, targetType string, targetID uuid.UUID) (*entity.ContractTarget, error) {
	if targetType == "" {
		return nil, fmt.Errorf("AddTarget: target_type required")
	}
	if err := validateTargetKind(c.Kind, targetType); err != nil {
		return nil, err
	}
	if err := s.validateTargetEligibility(ctx, c.SellerID, targetType, targetID); err != nil {
		return nil, err
	}
	n, err := s.targets.CountTargets(ctx, tx, c.ID)
	if err != nil {
		return nil, err
	}
	if n >= entity.MaxTargetsPerContract {
		return nil, ErrQueueFull
	}
	now, err := s.repo.GetDBTime(ctx, tx)
	if err != nil {
		return nil, err
	}
	ct := &entity.ContractTarget{
		ID:         uuid.New(),
		ContractID: c.ID,
		TargetType: promoEntityTargetType(targetType),
		TargetID:   targetID,
		Position:   n,
		AddedAt:    now,
	}
	if err := s.targets.AddTarget(ctx, tx, ct); err != nil {
		if isQueueDuplicateViolation(err) {
			return nil, ErrQueueDuplicate
		}
		return nil, err
	}
	return ct, nil
}

type AddTargetInput struct {
	SellerID   uuid.UUID
	ContractID uuid.UUID
	TargetType string
	TargetID   uuid.UUID
}

func (s *PromotionContractService) AddTarget(ctx context.Context, input AddTargetInput) (*entity.ContractTarget, error) {
	if input.SellerID == uuid.Nil || input.ContractID == uuid.Nil || input.TargetID == uuid.Nil {
		return nil, fmt.Errorf("AddTarget: seller, contract and target required")
	}
	if input.TargetType == "" {
		return nil, fmt.Errorf("AddTarget: target_type required")
	}
	var created *entity.ContractTarget
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Cutover freeze: first lock in the transaction.
		if err := cutover.AssertWritable(ctx, tx); err != nil {
			return err
		}
		c, err := s.repo.GetForUpdate(ctx, tx, input.ContractID)
		if err != nil {
			return err
		}
		if c.SellerID != input.SellerID {
			return ErrPromotionContractNotOwned
		}
		if c.Status != entity.StatusActive && c.Status != entity.StatusPaused {
			return ErrPromotionTargetMutationBeforeActive
		}
		// An external campaign has no queue: its single object is fixed at
		// creation, so there is no refill and no replace (D11).
		if c.Kind == entity.KindExternal {
			return ErrExternalNoTargetMutation
		}
		ct, err := s.appendTargetTx(ctx, tx, c, input.TargetType, input.TargetID)
		if err != nil {
			return err
		}
		created = ct
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

type RemoveTargetInput struct {
	SellerID   uuid.UUID
	ContractID uuid.UUID
	TargetID   uuid.UUID
}

func (s *PromotionContractService) RemoveTarget(ctx context.Context, input RemoveTargetInput) error {
	if input.SellerID == uuid.Nil || input.ContractID == uuid.Nil || input.TargetID == uuid.Nil {
		return fmt.Errorf("RemoveTarget: ids required")
	}
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Cutover freeze: first lock in the transaction.
		if err := cutover.AssertWritable(ctx, tx); err != nil {
			return err
		}
		c, err := s.repo.GetForUpdate(ctx, tx, input.ContractID)
		if err != nil {
			return err
		}
		if c.SellerID != input.SellerID {
			return ErrPromotionContractNotOwned
		}
		if c.Status != entity.StatusActive && c.Status != entity.StatusPaused {
			return ErrPromotionTargetMutationBeforeActive
		}
		// Removing the single object would leave an external campaign with
		// nothing to deliver. Its object is immutable for the campaign's life.
		if c.Kind == entity.KindExternal {
			return ErrExternalNoTargetMutation
		}
		return s.targets.RemoveTarget(ctx, tx, c.ID, input.TargetID)
	}); err != nil {
		return err
	}

	// F5: after the removal commits, an active contract that just lost every
	// deliverable target finalizes immediately (canonical Ã‚Â§11.5) through the
	// canonical FinalizeBySystem boundary. The removal is NOT rolled back if
	// finalization fails; the safety sweep retries it.
	if _, err := s.finalizeIfNoPermanentInoperableTargets(ctx, input.ContractID); err != nil {
		s.log.Warn("promotion_remove_target_finalization_failed",
			zap.String("contract_id", input.ContractID.String()),
			zap.Error(err),
		)
	}
	return nil
}

func (s *PromotionContractService) ListTargets(ctx context.Context, sellerID, contractID uuid.UUID) ([]*entity.ContractTarget, error) {
	if sellerID == uuid.Nil || contractID == uuid.Nil {
		return nil, fmt.Errorf("ListTargets: ids required")
	}
	var out []*entity.ContractTarget
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetByID(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if c.SellerID != sellerID {
			return ErrPromotionContractNotOwned
		}
		list, err := s.targets.ListTargets(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		out = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ResolveEffectiveTarget returns the first operable queue entry, skipping unavailable.
func (s *PromotionContractService) ResolveEffectiveTarget(ctx context.Context, contractID uuid.UUID) (*entity.ContractTarget, error) {
	var resolved *entity.ContractTarget
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		checker := func(tt promoentity.TargetType, tid *uuid.UUID) (bool, string, error) {
			if s.operability == nil {
				return true, "", nil
			}
			return s.operability.CheckOperability(ctx, string(tt), tid)
		}
		t, err := s.targets.ResolveEffectiveTarget(ctx, tx, contractID, checker)
		if err != nil {
			return err
		}
		resolved = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resolved, nil
}

// Geography helpers Ã¢â‚¬â€ canonical targeting

func (s *PromotionContractService) ListGeographies(ctx context.Context, tx db.Tx, contractID uuid.UUID) ([]*entity.ContractGeography, error) {
	return s.geographies.ListByContract(ctx, tx, contractID)
}

func (s *PromotionContractService) HasGeographicRestriction(ctx context.Context, tx db.Tx, contractID uuid.UUID) (bool, error) {
	return s.geographies.HasGeographicRestriction(ctx, tx, contractID)
}

func (s *PromotionContractService) IsCityAllowed(ctx context.Context, tx db.Tx, contractID uuid.UUID, cityID string) (bool, error) {
	return s.geographies.IsCityAllowed(ctx, tx, contractID, cityID)
}

// canonicalizeCityIDs resolves an already-validated, non-empty city selection
// to canonical geography snapshots. Validation (non-empty, not nationwide) is
// owned by validateGeographySelection above; this helper only
// normalizes/dedupes and resolves IDs against the canonical_geographies
// vocabulary. Viewer location authority (addresses) is NOT vocabulary.
func (s *PromotionContractService) canonicalizeCityIDs(ctx context.Context, tx db.Tx, cityIDs []string) ([]entity.ContractGeography, error) {
	ids := normalizeCityIDs(cityIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	var out []entity.ContractGeography
	for _, cid := range ids {
		var cityName, provinceID string
		err := tx.QueryRow(ctx,
			`SELECT name, parent_code FROM canonical_geographies WHERE code = $1 AND level = 'regency'`,
			cid,
		).Scan(&cityName, &provinceID)
		if err != nil {
			return nil, fmt.Errorf("invalid city_id %s: not in canonical geography vocabulary", cid)
		}
		if cityName == "" || provinceID == "" {
			return nil, fmt.Errorf("invalid city_id %s: canonical geography missing city_name or province_id", cid)
		}
		out = append(out, entity.ContractGeography{CityID: cid, CityName: cityName, ProvinceID: provinceID})
	}
	return out, nil
}

func promoEntityTargetType(s string) promoentity.TargetType {
	return promoentity.TargetType(s)
}

func isQueueDuplicateViolation(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if strings.Contains(pgErr.ConstraintName, "promotion_contract_targets_unique_target") {
			return true
		}
		if strings.Contains(pgErr.Message, "promotion_contract_targets_unique_target") {
			return true
		}
	}
	return strings.Contains(err.Error(), "promotion_contract_targets_unique_target")
}

// mulNonNeg computes a*b for non-negative int64s, reporting overflow instead
// of silently wrapping. Fail-closed: callers reject on overflow.
func mulNonNeg(a, b int64) (int64, bool) {
	if a <= 0 || b <= 0 {
		return 0, false
	}
	if a > math.MaxInt64/b {
		return 0, true
	}
	return a * b, false
}

// isSellerSlotUniqueViolation reports whether err is a PostgreSQL unique
// violation on one of the seller-slot partial unique indexes
// (ux_promotion_contracts_one_nonfinalized_{internal,external}_per_seller).
func isSellerSlotUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	const prefix = "ux_promotion_contracts_one_nonfinalized_"
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == "23505" && strings.HasPrefix(pgErr.ConstraintName, prefix) {
			return true
		}
		if pgErr.ConstraintName == "" && pgErr.Code == "23505" && strings.Contains(pgErr.Message, prefix) {
			return true
		}
		return false
	}
	return strings.Contains(err.Error(), prefix)
}
