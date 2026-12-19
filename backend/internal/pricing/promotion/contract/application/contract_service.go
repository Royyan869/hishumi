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
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/finance"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	billingapp "github.com/hishumi/backend/internal/finance/billing/application"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/featureflag"
	geographyPlatform "github.com/hishumi/backend/internal/platform/geography"
	idemrepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	contractRepo "github.com/hishumi/backend/internal/pricing/promotion/contract/repository"
	deliveryRepo "github.com/hishumi/backend/internal/pricing/promotion/delivery/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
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
	// Placement optionally binds an External Advertisement to one closed V1
	// placement; empty means the campaign may be rendered on any compatible
	// placement (validated again at ticket issuance).
	Placement string
	// Targets is the initial internal product queue. It MUST contain at least
	// one valid entry for internal contracts; External Advertisements never
	// accept client targets (the campaign config is the single model).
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

// PromotionConfigAuthority is the explicit Platform Config contract consumed
// by the contract lifecycle. Consumers read numeric policy only through these
// owner-domain getters and never inspect platform_configs directly.
type PromotionConfigAuthority interface {
	GetPromotionMinDailyBudget(ctx context.Context, tx db.Tx) (int64, error)
	GetPromotionCPM(ctx context.Context, tx db.Tx) (int64, error)
}

// PromotionContractService owns the canonical contract lifecycle.
type PromotionContractService struct {
	db               *db.DB
	repo             contractRepo.Repository
	targets          contractRepo.ContractTargetRepository
	geographies      contractRepo.ContractGeographyRepository
	history          contractRepo.ReviewHistoryRepository
	creatives        contractRepo.CreativeRepository
	idempotency      *idemrepo.Repository
	delivery         deliveryRepo.Repository
	promotionFinance PromotionFinancePort
	billing          *billingapp.BillingService
	config           PromotionConfigAuthority
	featureFlags     featureflag.Evaluator
	// canonicalGeography is the Platform Geography owner read contract. It is
	// the ONLY way this service resolves canonical city/regency vocabulary.
	canonicalGeography geographyPlatform.Repository
	gate               SellerEligibilityGate
	operability        TargetOperabilityAdapter
	media              CreativeMediaValidator
	outbox             OutboxInserter
	auditPort          audit.Port
	log                *zap.Logger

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
	configService PromotionConfigAuthority,
	featureFlags featureflag.Evaluator,
	gate SellerEligibilityGate,
	delivery deliveryRepo.Repository,
	geographyRepo geographyPlatform.Repository,
) *PromotionContractService {
	var promotionFinance PromotionFinancePort
	if financeService != nil {
		financeService.SetDB(db)
		promotionFinance = financeService
	}
	return &PromotionContractService{
		db:                 db,
		repo:               contractRepoImpl.NewContractRepository(),
		targets:            contractRepoImpl.NewContractTargetRepository(),
		geographies:        contractRepoImpl.NewContractGeographyRepository(),
		history:            contractRepoImpl.NewReviewHistoryRepository(),
		creatives:          contractRepoImpl.NewCreativeRepository(),
		idempotency:        idemrepo.NewRepository(),
		delivery:           delivery,
		promotionFinance:   promotionFinance,
		config:             configService,
		featureFlags:       featureFlags,
		canonicalGeography: geographyRepo,
		gate:               gate,
		auditPort:          audit.NewSQLPortFromDB(db),
		log:                zap.NewNop(),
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
	if billing != nil && s.db != nil {
		billing.SetDB(s.db)
		billing.SetPromotionFundingOrchestrator(s)
	}
}

// SetLogger wires a structured logger (optional).
func (s *PromotionContractService) SetLogger(logger *zap.Logger) {
	if logger != nil {
		s.log = logger
	}
}

// SetAuditPort overrides the canonical AuditPort (tests/fakes). Production
// defaults to the SQLPort over the same database so mandatory lifecycle audit
// entries are written atomically inside the contract transaction.
func (s *PromotionContractService) SetAuditPort(port audit.Port) {
	s.auditPort = port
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
		// External Advertisement is one campaign-owned configuration. Client
		// target selection is never accepted; the campaign itself owns its
		// creative, destination URL, CTA, targeting, placement, and budget.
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
	placement, err := normalizePromotionPlacement(input.Placement)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.IdempotencyKey) == "" {
		return nil, ErrPromotionIdempotencyKeyRequired
	}

	// Media validation is read-only and runs BEFORE the transaction. It reads
	// the exact final object bytes; no row is written on failure.
	var validatedMedia []ValidatedCreativeMedia
	var creativeTemplate *entity.Creative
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
				MediaType:  promoentity.CreativeMediaType(v.MediaType),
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
		if s.featureFlags == nil {
			return errors.New("promotion contract: feature flag evaluator is not configured")
		}
		enabled, err := s.featureFlags.Evaluate(ctx, tx, featureflag.FlagPromotionDeliveryEnabled)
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

		// The Finance-owned allocation account is opened via the Finance
		// local command after this Promotion transaction commits. The contract
		// row starts with the nil UUID placeholder (no cross-domain FK/write).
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
			AllocationAccountID: uuid.Nil,
			SubmittedAt:         now,
			Placement:           placement,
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
		if err := s.recordAuditTx(ctx, tx, audit.UserEntry(
			input.SellerID,
			audit.ActionPromotionContractSubmitted,
			audit.TargetTypePromotionContract,
			contract.ID,
			map[string]any{
				"kind":          string(contract.Kind),
				"status":        string(contract.Status),
				"budget_rupiah": contract.BudgetRupiah,
				"duration_days": contract.DurationDays,
			},
		)); err != nil {
			return fmt.Errorf("audit promotion submission: %w", err)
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
	if result != nil && result.Contract != nil && result.Contract.AllocationAccountID == uuid.Nil {
		if s.promotionFinance == nil {
			return nil, fmt.Errorf("promotion finance port is not configured")
		}
		allocationID, err := s.promotionFinance.EnsurePromotionAllocationAccount(
			ctx, result.Contract.ID, result.Contract.SellerID,
		)
		if err != nil {
			return nil, fmt.Errorf("create promotion allocation account: %w", err)
		}
		if err := s.db.WithTx(ctx, func(tx db.Tx) error {
			return s.repo.SetAllocationAccountID(ctx, tx, result.Contract.ID, allocationID)
		}); err != nil {
			return nil, fmt.Errorf("bind promotion allocation account: %w", err)
		}
		result.Contract.AllocationAccountID = allocationID
	}
	return result, nil
}

const (
	promotionSubmitOperation = "promotion.campaign.submit"
)

func promotionSubmitIdempotencyKey(sellerID uuid.UUID, rawKey string) string {
	return fmt.Sprintf("promotion.submit:%s:%s", sellerID.String(), strings.TrimSpace(rawKey))
}

// createExternalCreativeTx creates the one campaign-owned External creative
// configuration (immutable media assets/associations) inside the contract
// transaction. External Advertisement has NO row in promotion_contract_targets;
// it is a configuration model, not a user-selected target.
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
			MediaType:   promoentity.CreativeMediaType(validated[i].MediaType),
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
	return nil
}

// creativeMediaTypeFromStorageKey derives the server-owned media type from the
// upload namespace/extension. The client never supplies a trusted media type.
func creativeMediaTypeFromStorageKey(storageKey string) string {
	lower := strings.ToLower(strings.TrimSpace(storageKey))
	if strings.Contains(lower, "/videos/") || strings.HasSuffix(lower, ".mp4") {
		return string(promoentity.CreativeMediaTypeVideo)
	}
	return string(promoentity.CreativeMediaTypeImage)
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
		Placement  string   `json:"placement,omitempty"`
		Cities     []string `json:"cities"`
		Targets    []target `json:"targets"`
		Creative   any      `json:"creative,omitempty"`
	}{
		Kind:       string(input.Kind),
		Budget:     input.BudgetRupiah,
		Duration:   input.DurationDays,
		Nationwide: input.Nationwide,
		Placement:  strings.TrimSpace(input.Placement),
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
		rejectEntry := audit.AdminEntry(
			adminID,
			audit.ActionPromotionContractRejected,
			audit.TargetTypePromotionContract,
			c.ID,
			map[string]any{
				"kind":      string(c.Kind),
				"status":    string(c.Status),
				"seller_id": c.SellerID.String(),
			},
		)
		rejectEntry.Reason = trimmed
		if err := s.recordAuditTx(ctx, tx, rejectEntry); err != nil {
			return fmt.Errorf("audit promotion rejection: %w", err)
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

// recordAuditTx writes a mandatory lifecycle audit entry inside the caller's
// business transaction. Any failure is returned so the business mutation rolls
// back atomically (AuditPort / DC-11).
func (s *PromotionContractService) recordAuditTx(ctx context.Context, tx db.Tx, entry audit.Entry) error {
	if s.auditPort == nil {
		return errors.New("promotion audit port is not configured")
	}
	if entry.SourceDomain == "" {
		entry.SourceDomain = "pricing.promotion"
	}
	return s.auditPort.RecordTx(ctx, tx, entry)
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
	if _, err := normalizePromotionPlacement(input.Placement); err != nil {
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

		// Read the seller's current Kredit Promosi balance through the Finance
		// query contract (own local read transaction; no direct table access).
		if s.promotionFinance == nil {
			return fmt.Errorf("promotion finance port is not configured")
		}
		availableFunding, err := s.promotionFinance.PromotionCreditBalance(ctx, input.SellerID)
		if err != nil {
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

// fundingEligible revalidates the canonical Start preconditions that can
// change after creation.
func (s *PromotionContractService) fundingEligible(
	ctx context.Context,
	tx db.Tx,
	c *entity.Contract,
) (bool, error) {
	if s.gate != nil {
		if err := s.gate.EnsureCanPromote(ctx, tx, c.SellerID); err != nil {
			if errors.Is(err, auth.ErrMarketAuthorityRequired) || errors.Is(err, auth.ErrCommerceRestricted) {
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
	target, err := s.resolveTargetForContract(ctx, tx, c, checker)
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
	var creative *entity.Creative
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		c, err = s.repo.GetByID(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if c.Status != entity.StatusActive {
			return nil
		}
		if c.Kind == entity.KindExternal {
			creative, err = s.creatives.GetCreativeByContract(ctx, tx, c.ID)
			return err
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
	// External Advertisement has no target queue: evaluate its campaign-owned
	// creative configuration as the single promoted subject.
	if c.Kind == entity.KindExternal {
		if s.operability == nil {
			return sweepKeep, nil
		}
		if creative == nil {
			return sweepFinalize, nil
		}
		operable, reason, err := s.operability.CheckOperability(ctx, string(promoentity.TargetTypeExternalAd), &creative.ID)
		if err != nil {
			return sweepKeep, err
		}
		if operable {
			return sweepKeep, nil
		}
		if promoentity.IsObjectIneligibilityReason(reason) {
			return sweepPause, nil
		}
		if promoentity.IsReversibleReason(reason) {
			return sweepKeep, nil
		}
		return sweepFinalize, nil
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

// GetCreditBalance returns the seller's current Kredit Promosi balance
// (read-only projection from the ledger).
func (s *PromotionContractService) GetCreditBalance(ctx context.Context, sellerID uuid.UUID) (int64, error) {
	if sellerID == uuid.Nil {
		return 0, fmt.Errorf("GetCreditBalance: seller_id required")
	}
	if s.promotionFinance == nil {
		return 0, fmt.Errorf("promotion finance port is not configured")
	}
	balance, err := s.promotionFinance.PromotionCreditBalance(ctx, sellerID)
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
	var c *entity.Contract
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		c, err = s.repo.GetByID(ctx, tx, contractID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if c.SellerID != sellerID {
		return nil, ErrPromotionContractNotOwned
	}
	if c.AmountDueRupiah == 0 {
		return nil, nil
	}
	if s.billing == nil {
		return nil, ErrPromotionBillingNotConfig
	}
	out, err = s.billing.PromotionFundingBillingLocal(ctx, contractID)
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
	ErrExternalNoTargetMutation  = errors.New("external promotion target cannot be changed after creation")
	ErrQueueContractNotFound     = errors.New("promotion contract not found for queue operation")
	ErrPromotionPlacementInvalid = errors.New("invalid promotion placement")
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
		// External Advertisement is a configuration aggregate, not a target
		// queue; client target selection is never valid for it.
		return ErrExternalNoTargetMutation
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
		c, err := s.repo.GetByID(ctx, tx, contractID)
		if err != nil {
			return err
		}
		checker := func(tt promoentity.TargetType, tid *uuid.UUID) (bool, string, error) {
			if s.operability == nil {
				return true, "", nil
			}
			return s.operability.CheckOperability(ctx, string(tt), tid)
		}
		t, err := s.resolveTargetForContract(ctx, tx, c, checker)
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

// resolveTargetForContract resolves the canonical effective promoted subject
// for any contract kind: internal rolling queue, or the campaign-owned
// External Advertisement creative (never a target row).
func (s *PromotionContractService) resolveTargetForContract(
	ctx context.Context,
	tx db.Tx,
	c *entity.Contract,
	checker func(targetType promoentity.TargetType, targetID *uuid.UUID) (bool, string, error),
) (*entity.ContractTarget, error) {
	if c.Kind == entity.KindExternal {
		creative, err := s.creatives.GetCreativeByContract(ctx, tx, c.ID)
		if err != nil || creative == nil {
			return nil, err
		}
		ok, _, err := checker(promoentity.TargetTypeExternalAd, &creative.ID)
		if err != nil || !ok {
			return nil, nil
		}
		return &entity.ContractTarget{
			ID:         creative.ID,
			ContractID: c.ID,
			TargetType: promoentity.TargetTypeExternalAd,
			TargetID:   creative.ID,
		}, nil
	}
	return s.targets.ResolveEffectiveTarget(ctx, tx, c.ID, checker)
}

// normalizePromotionPlacement validates the optional closed placement
// selection on a campaign configuration.
func normalizePromotionPlacement(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", nil
	}
	switch p {
	case "feed_slot_1", "feed_slot_2", "marketplace_for_sale", "marketplace_auction":
		return p, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrPromotionPlacementInvalid, raw)
	}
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
// to canonical geography snapshots through the Platform Geography owner read
// contract. Validation (non-empty, not nationwide) is owned by
// validateGeographySelection above; this helper normalizes/dedupes and asks
// the Geography Master for the canonical name/parent of each regency. Viewer
// location authority (addresses) is NOT vocabulary.
func (s *PromotionContractService) canonicalizeCityIDs(ctx context.Context, tx db.Tx, cityIDs []string) ([]entity.ContractGeography, error) {
	ids := normalizeCityIDs(cityIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	if s.canonicalGeography == nil {
		return nil, fmt.Errorf("canonical geography repository is not configured")
	}
	var out []entity.ContractGeography
	for _, cid := range ids {
		city, err := s.canonicalGeography.GetByCode(ctx, tx, cid)
		if err != nil {
			if errors.Is(err, geographyPlatform.ErrGeographyNotFound) {
				return nil, fmt.Errorf("invalid city_id %s: not in canonical geography vocabulary", cid)
			}
			return nil, fmt.Errorf("resolve canonical geography %s: %w", cid, err)
		}
		if city == nil || city.Level != geographyPlatform.LevelRegency {
			return nil, fmt.Errorf("invalid city_id %s: not in canonical geography vocabulary", cid)
		}
		if city.Name == "" || city.ParentCode == nil || *city.ParentCode == "" {
			return nil, fmt.Errorf("invalid city_id %s: canonical geography missing city_name or province_id", cid)
		}
		out = append(out, entity.ContractGeography{
			CityID:     cid,
			CityName:   city.Name,
			ProvinceID: *city.ParentCode,
		})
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
