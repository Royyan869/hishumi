package application

import (
	"context"

	"github.com/google/uuid"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	"github.com/hishumi/backend/internal/finance/billing/entity"
	billingrepo "github.com/hishumi/backend/internal/finance/billing/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// PromotionFundingOutcome is the billing status decision returned by the
// Promotion funding finalizer.
type PromotionFundingOutcome string

const (
	// PromotionFundingPaid means the contract is fully funded and active.
	PromotionFundingPaid PromotionFundingOutcome = "paid"
	// PromotionFundingRefundOnly means the payment was received but the
	// contract could not be funded; the principal is a refund liability.
	PromotionFundingRefundOnly PromotionFundingOutcome = "refund_only"
	// PromotionFundingNoChange means the billing/contract is already terminal
	// or already funded; no state change is needed.
	PromotionFundingNoChange PromotionFundingOutcome = "no_change"
)

// PromotionFundingSettlementRequest is the idempotent billing-owned request
// consumed by the Promotion funding orchestrator. Billing never mutates the
// promotion contract or ledger in its own transaction; it delegates the
// cross-domain process to the orchestrator, which drives local commands.
type PromotionFundingSettlementRequest struct {
	BillingID          uuid.UUID
	PaymentID          *uuid.UUID
	PaymentMethodCode  *string
	ServiceFeeAmount   int64
	SettledFromPending bool
	LateCapture        bool
}

// PromotionFundingLateCaptureRequest asks the orchestrator to record a
// refund-only late gateway capture for a terminal billing attempt.
type PromotionFundingLateCaptureRequest struct {
	BillingID        uuid.UUID
	PaymentID        uuid.UUID
	ServiceFeeAmount int64
}

// PromotionFundingOrchestrator is the consumer-side port implemented by the
// Promotion contract lifecycle authority. Every cross-domain step runs through
// its own domain-local command; the caller tx is never shared across domains.
type PromotionFundingOrchestrator interface {
	SettlePromotionFunding(ctx context.Context, req PromotionFundingSettlementRequest) (bool, error)
	RecordPromotionLateCaptureFunding(ctx context.Context, req PromotionFundingLateCaptureRequest) error
}

// BillingService handles billing transaction state transitions for non-order
// payments.
type BillingService struct {
	billingRepo          *billingrepo.BillingRepository
	financeService       *financeapp.FinanceService
	roleChecker          auth.RoleChecker
	accountStatusChecker auth.AccountStatusChecker
	ownership            *auth.OwnershipValidator
	db                   *db.DB
	fundingOrchestrator  PromotionFundingOrchestrator
}

// NewBillingService creates a new BillingService.
func NewBillingService(roleChecker auth.RoleChecker, accountStatusChecker auth.AccountStatusChecker) *BillingService {
	return &BillingService{
		billingRepo:          billingrepo.NewBillingRepository(),
		financeService:       financeapp.NewFinanceService(),
		roleChecker:          roleChecker,
		accountStatusChecker: accountStatusChecker,
		ownership:            auth.NewOwnershipValidator(),
	}
}

// SetDB attaches the database handle used by billing-owned local commands.
func (s *BillingService) SetDB(database *db.DB) {
	if s != nil && database != nil {
		s.db = database
		if s.financeService != nil {
			s.financeService.SetDB(database)
		}
	}
}

// SetPromotionFundingOrchestrator wires the Promotion funding orchestrator.
// Production must supply it before billing settlement is reachable.
func (s *BillingService) SetPromotionFundingOrchestrator(orchestrator PromotionFundingOrchestrator) {
	s.fundingOrchestrator = orchestrator
}

// SetPromotionContractFundingFinalizer is the canonical wiring entry used by
// existing composition and tests. The Promotion lifecycle service implements
// the orchestrator port; wiring it guarantees every cross-domain step uses
// domain-local commands instead of a shared transaction.
func (s *BillingService) SetPromotionContractFundingFinalizer(orchestrator PromotionFundingOrchestrator) {
	s.fundingOrchestrator = orchestrator
}

// CreateBillingTransaction creates a new pending billing transaction.
// AUTHORIZATION: Only the payer can create a billing transaction for themselves.
func (s *BillingService) CreateBillingTransaction(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	payerID uuid.UUID,
	targetID uuid.UUID,
	billingType entity.Type,
	grossAmount money.Money,
	platformFeePercent int64,
) (*entity.BillingTransaction, error) {
	// Validate caller
	if err := auth.ValidateCaller(callerID); err != nil {
		return nil, err
	}

	// ACCOUNT STATUS: the caller must be active. No system-caller bypass.
	if err := s.accountStatusChecker.EnsureActive(ctx, callerID); err != nil {
		return nil, err
	}

	// AUTHORIZATION: PayerID must match CallerID (users can only create billing for themselves).
	if callerID != payerID {
		return nil, auth.ErrOwnerRequired
	}

	billing, err := entity.NewBillingTransaction(payerID, targetID, billingType, grossAmount, platformFeePercent)
	if err != nil {
		return nil, err
	}

	if err := s.billingRepo.CreateBillingTransaction(ctx, tx, billing); err != nil {
		return nil, err
	}

	return billing, nil
}

// CreatePromotionFundingBilling creates the funding obligation for an approved
// Promotion contract on behalf of the seller. It is an internal domain command:
// authorization happens at the Promotion admin approval boundary, and this
// method never accepts or relies on a SystemCallerID bypass.
func (s *BillingService) CreatePromotionFundingBilling(
	ctx context.Context,
	tx db.Tx,
	payerID uuid.UUID,
	contractID uuid.UUID,
	grossAmount money.Money,
) (*entity.BillingTransaction, error) {
	if payerID == uuid.Nil || contractID == uuid.Nil {
		return nil, auth.ErrInvalidCaller
	}
	billing, err := entity.NewBillingTransaction(
		payerID,
		contractID,
		entity.TypePromotionContractFunding,
		grossAmount,
		0,
	)
	if err != nil {
		return nil, err
	}
	if err := s.billingRepo.CreateBillingTransaction(ctx, tx, billing); err != nil {
		return nil, err
	}
	return billing, nil
}

// MarkPaid processes a successful billing payment through the orchestrator.
//
// Returns (newlyMarkedPaid bool, err error).
// newlyMarkedPaid=false means the billing was already paid before this call;
// callers MUST short-circuit and skip any post-payment side-effects when false.
func (s *BillingService) MarkPaid(
	ctx context.Context,
	tx db.Tx,
	billingID uuid.UUID,
) (bool, error) {
	return s.MarkPaidWithPayment(ctx, tx, billingID, nil, nil, 0)
}

// MarkPaidWithPayment processes a successful billing payment through the ONE
// canonical billing settlement authority.
//
// The caller must already hold the payment row (webhook/discovery do). This
// wrapper is the idempotent funding path used by direct callers/tests; it does
// not classify a second distinct settlement because it cannot know whether the
// caller just transitioned a pending payment. Webhook and discovery use
// SettleBillingPayment with settledFromPending=true for that distinction.
func (s *BillingService) MarkPaidWithPayment(
	ctx context.Context,
	tx db.Tx,
	billingID uuid.UUID,
	paymentID *uuid.UUID,
	paymentMethodCode *string,
	serviceFeeAmount int64,
) (bool, error) {
	return s.SettleBillingPayment(
		ctx, tx, billingID, paymentID, paymentMethodCode, serviceFeeAmount, false, false,
	)
}

// GetFundingByContract returns the single funding billing for a contract,
// if one exists (read-only projection).
func (s *BillingService) GetFundingByContract(
	ctx context.Context,
	tx db.Tx,
	contractID uuid.UUID,
) (*entity.BillingTransaction, error) {
	return s.billingRepo.GetFundingByContract(ctx, tx, contractID)
}

// LockFundingByContract locks and returns the single funding billing for a
// contract, if one exists. It is used by payment-aware finalization so the
// billing row is acquired before the contract row.
func (s *BillingService) LockFundingByContract(
	ctx context.Context,
	tx db.Tx,
	contractID uuid.UUID,
) (*entity.BillingTransaction, error) {
	return s.billingRepo.GetFundingForUpdateByContract(ctx, tx, contractID)
}

// MarkFailed marks a billing transaction as failed.
func (s *BillingService) MarkFailed(
	ctx context.Context,
	tx db.Tx,
	billingID uuid.UUID,
) error {
	billing, err := s.billingRepo.GetForUpdate(ctx, tx, billingID)
	if err != nil {
		return err
	}

	// Check idempotency - already failed?
	if billing.Status == entity.StatusFailed {
		return nil // Already processed
	}

	if err := billing.MarkFailed(); err != nil {
		return err
	}

	return s.billingRepo.UpdateStatus(ctx, tx, billing)
}

// GetBillingTransaction retrieves a billing transaction without locking.
func (s *BillingService) GetBillingTransaction(
	ctx context.Context,
	tx db.Tx,
	billingID uuid.UUID,
) (*entity.BillingTransaction, error) {
	return s.billingRepo.GetByID(ctx, tx, billingID)
}

// GetBillingTransactionsByPayer retrieves all billing transactions for a payer.
func (s *BillingService) GetBillingTransactionsByPayer(
	ctx context.Context,
	tx db.Tx,
	payerID uuid.UUID,
	limit int,
) ([]*entity.BillingTransaction, error) {
	return s.billingRepo.GetByPayerID(ctx, tx, payerID, limit)
}

// GetBillingTransactionsByTarget retrieves billing transactions by target ID.
func (s *BillingService) GetBillingTransactionsByTarget(
	ctx context.Context,
	tx db.Tx,
	targetID uuid.UUID,
) ([]*entity.BillingTransaction, error) {
	return s.billingRepo.GetByTargetID(ctx, tx, targetID)
}
