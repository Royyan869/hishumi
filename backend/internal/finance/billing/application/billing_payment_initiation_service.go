package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	billingrepo "github.com/hishumi/backend/internal/finance/billing/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
	"github.com/hishumi/backend/pkg/database"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// Canonical billing payment-intent errors surfaced to the HTTP layer.
var (
	// ErrPaymentIntentProcessing means an active capture payment owns the
	// billing's active slot. It must be finalized, never replaced.
	ErrPaymentIntentProcessing = errors.New("billing payment intent is being processed")

	// ErrPaymentIntentUnderReview means an active challenge payment owns the
	// billing's active slot.
	ErrPaymentIntentUnderReview = errors.New("billing payment intent is under review")

	// ErrPaymentIntentContention means the bounded two-shape restart exhausted
	// its attempts. The caller may retry; no provider call or row was made.
	ErrPaymentIntentContention = errors.New("billing payment intent contention; retry")

	// errPaymentIntentRestart is internal: rollback and restart with the
	// payment-first lock shape because an active payment appeared after billing
	// was acquired, or the row changed between hint and lock.
	errPaymentIntentRestart = errors.New("billing payment intent restart")
)

const maxPaymentIntentAttempts = 3

// PromotionFundingPaymentGuard is the consumer-side contract for the promotion
// contract application authority. The guard executes inside the caller's
// transaction and preserves the payment -> billing -> contract lock order.
type PromotionFundingPaymentGuard interface {
	LockPromotionContractForPayment(
		ctx context.Context,
		tx db.Tx,
		billing *billingentity.BillingTransaction,
		now time.Time,
	) (time.Time, error)
}

// BillingPaymentClaim is the result of a committed billing payment-intent
// claim. The caller creates/reuses the Snap session only after the claim
// transaction has committed.
type BillingPaymentClaim struct {
	Payment  *paymentrepo.Payment
	Deadline time.Time
}

type paymentIntentTransactor interface {
	WithTx(ctx context.Context, fn func(tx db.Tx) error) error
}

type billingPaymentBillingRepository interface {
	GetForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*billingentity.BillingTransaction, error)
}

type billingPaymentRepository interface {
	FindActiveBillingPayment(ctx context.Context, tx db.Tx, billingID uuid.UUID) (*paymentrepo.Payment, error)
	GetByIDForUpdate(ctx context.Context, tx db.Tx, paymentID uuid.UUID) (*paymentrepo.Payment, error)
	FindPendingBillingPayment(ctx context.Context, tx db.Tx, billingID uuid.UUID) (*paymentrepo.Payment, error)
	MarkAsFailed(ctx context.Context, tx db.Tx, paymentID uuid.UUID, status string) error
	CreatePayment(ctx context.Context, tx db.Tx, input paymentrepo.CreatePaymentInput) (*paymentrepo.Payment, error)
}

var (
	_ paymentIntentTransactor         = (*database.DB)(nil)
	_ billingPaymentBillingRepository = (*billingrepo.BillingRepository)(nil)
	_ billingPaymentRepository        = (*paymentrepo.PaymentRepository)(nil)
)

// BillingPaymentInitiationService owns billing payment-intent claim, reuse,
// locking and creation transactions. It never calls Snap or a payment gateway.
type BillingPaymentInitiationService struct {
	db             paymentIntentTransactor
	billingRepo    billingPaymentBillingRepository
	paymentRepo    billingPaymentRepository
	promotionGuard PromotionFundingPaymentGuard
}

// NewBillingPaymentInitiationService constructs the canonical billing
// payment-intent service from the existing repositories and promotion guard.
func NewBillingPaymentInitiationService(
	db *database.DB,
	billingRepo *billingrepo.BillingRepository,
	paymentRepo *paymentrepo.PaymentRepository,
	promotionGuard PromotionFundingPaymentGuard,
) *BillingPaymentInitiationService {
	return &BillingPaymentInitiationService{
		db:             db,
		billingRepo:    billingRepo,
		paymentRepo:    paymentRepo,
		promotionGuard: promotionGuard,
	}
}

// ClaimBillingPaymentIntent implements the canonical two-shape payment-intent
// protocol. It never calls the payment provider; the caller creates/reuses the
// Snap session only after this transaction has committed.
func (s *BillingPaymentInitiationService) ClaimBillingPaymentIntent(
	ctx context.Context,
	billingID uuid.UUID,
	userID uuid.UUID,
	method *paymentmethodentity.Method,
) (*BillingPaymentClaim, error) {
	var deadline time.Time
	payment, err := runBoundedPaymentIntent(func() (*paymentrepo.Payment, error) {
		active, err := s.findActiveBillingPaymentHint(ctx, billingID)
		if err != nil {
			return nil, err
		}

		var (
			claimed   *paymentrepo.Payment
			claimedAt time.Time
			claimErr  error
		)
		if active != nil {
			claimed, claimedAt, claimErr = s.claimBillingPaymentWithActive(ctx, billingID, userID, method, active.ID)
		} else {
			claimed, claimedAt, claimErr = s.claimBillingPaymentWithoutActive(ctx, billingID, userID, method)
		}
		if claimErr != nil {
			return nil, claimErr
		}
		deadline = claimedAt
		return claimed, nil
	})
	if err != nil {
		return nil, err
	}
	return &BillingPaymentClaim{
		Payment:  payment,
		Deadline: deadline,
	}, nil
}

// runBoundedPaymentIntent is the restart boundary: only the internal
// errPaymentIntentRestart is retried; every other error is returned unchanged.
// Exhaustion returns ErrPaymentIntentContention with no provider call.
func runBoundedPaymentIntent(
	attempt func() (*paymentrepo.Payment, error),
) (*paymentrepo.Payment, error) {
	var lastErr error
	for i := 0; i < maxPaymentIntentAttempts; i++ {
		payment, err := attempt()
		if err == nil {
			return payment, nil
		}
		if errors.Is(err, errPaymentIntentRestart) {
			lastErr = err
			continue
		}
		return nil, err
	}
	if lastErr != nil {
		return nil, fmt.Errorf("%w: %v", ErrPaymentIntentContention, lastErr)
	}
	return nil, ErrPaymentIntentContention
}

func (s *BillingPaymentInitiationService) findActiveBillingPaymentHint(
	ctx context.Context,
	billingID uuid.UUID,
) (*paymentrepo.Payment, error) {
	var active *paymentrepo.Payment
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		active, err = s.paymentRepo.FindActiveBillingPayment(ctx, tx, billingID)
		return err
	})
	return active, err
}

// claimBillingPaymentWithActive is Shape 1: an active payment is known, so it is
// locked before billing. The caller must never re-enter this with the billing
// lock already held.
func (s *BillingPaymentInitiationService) claimBillingPaymentWithActive(
	ctx context.Context,
	billingID uuid.UUID,
	userID uuid.UUID,
	method *paymentmethodentity.Method,
	activePaymentID uuid.UUID,
) (*paymentrepo.Payment, time.Time, error) {
	var out *paymentrepo.Payment
	var deadline time.Time
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Cutover freeze: first lock, before the payment row lock. Freeze-first
		// order is preserved on this shape.
		if err := cutover.AssertWritable(ctx, tx); err != nil {
			return err
		}
		payment, err := s.paymentRepo.GetByIDForUpdate(ctx, tx, activePaymentID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				// The row vanished between hint and lock; retry with a new hint.
				return errPaymentIntentRestart
			}
			return err
		}
		billing, err := s.billingRepo.GetForUpdate(ctx, tx, billingID)
		if err != nil {
			return err
		}
		if billing.PayerID != userID {
			return auth.ErrOwnerRequired
		}
		if billing.Status != billingentity.StatusPending {
			return fmt.Errorf("billing is not pending")
		}
		if payment.ReferenceType != paymentrepo.ReferenceTypeBilling ||
			payment.ReferenceID == nil ||
			*payment.ReferenceID != billingID {
			return errPaymentIntentRestart
		}

		if payment.Status == paymentrepo.PaymentStatusCapture {
			return ErrPaymentIntentProcessing
		}
		if payment.Status == paymentrepo.PaymentStatusChallenge {
			return ErrPaymentIntentUnderReview
		}

		now, err := s.dbClockTx(ctx, tx)
		if err != nil {
			return err
		}
		deadline, err = s.fundingDeadline(ctx, tx, billing, now)
		if err != nil {
			return err
		}

		if payment.Status == paymentrepo.PaymentStatusPending {
			// Keep the canonical continuation query in the path: it is the
			// authority that a pending row is still reusable (status pending
			// and not expired). We additionally compare against the DB clock so
			// a transaction-start NOW() cannot resurrect an expired row.
			pending, err := s.paymentRepo.FindPendingBillingPayment(ctx, tx, billingID)
			if err != nil {
				return err
			}
			canReuse := pending != nil && pending.ID == payment.ID && payment.ExpiredAt.After(now)
			if !canReuse {
				if err := s.paymentRepo.MarkAsFailed(ctx, tx, payment.ID, paymentrepo.PaymentStatusExpire); err != nil {
					return err
				}
			} else if payment.PaymentMethodCode != nil && *payment.PaymentMethodCode == method.Code {
				out = payment
				return nil
			} else {
				if err := s.paymentRepo.MarkAsFailed(ctx, tx, payment.ID, paymentrepo.PaymentStatusCancel); err != nil {
					return err
				}
			}
		}

		created, err := s.createBillingPaymentTx(ctx, tx, billing, userID, method, deadline, now)
		if err != nil {
			if paymentrepo.IsUniqueViolation(err) {
				return errPaymentIntentRestart
			}
			return err
		}
		out = created
		return nil
	})
	if err != nil {
		return nil, time.Time{}, err
	}
	return out, deadline, nil
}

// claimBillingPaymentWithoutActive is Shape 2: no active payment is known.
// It locks billing first and re-reads the active set under the billing lock. If
// an active payment appears, it rolls back and asks the caller to restart with
// Shape 1.
func (s *BillingPaymentInitiationService) claimBillingPaymentWithoutActive(
	ctx context.Context,
	billingID uuid.UUID,
	userID uuid.UUID,
	method *paymentmethodentity.Method,
) (*paymentrepo.Payment, time.Time, error) {
	var out *paymentrepo.Payment
	var deadline time.Time
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Cutover freeze: first lock, before the billing row lock.
		// If an active payment appears under the billing lock the
		// transaction still rolls back and restarts with Shape 1.
		if err := cutover.AssertWritable(ctx, tx); err != nil {
			return err
		}
		billing, err := s.billingRepo.GetForUpdate(ctx, tx, billingID)
		if err != nil {
			return err
		}
		if billing.PayerID != userID {
			return auth.ErrOwnerRequired
		}
		if billing.Status != billingentity.StatusPending {
			return fmt.Errorf("billing is not pending")
		}

		active, err := s.paymentRepo.FindActiveBillingPayment(ctx, tx, billingID)
		if err != nil {
			return err
		}
		if active != nil {
			// NEVER lock/update the discovered payment while holding billing.
			return errPaymentIntentRestart
		}

		now, err := s.dbClockTx(ctx, tx)
		if err != nil {
			return err
		}
		deadline, err = s.fundingDeadline(ctx, tx, billing, now)
		if err != nil {
			return err
		}

		created, err := s.createBillingPaymentTx(ctx, tx, billing, userID, method, deadline, now)
		if err != nil {
			if paymentrepo.IsUniqueViolation(err) {
				return errPaymentIntentRestart
			}
			return err
		}
		out = created
		return nil
	})
	if err != nil {
		return nil, time.Time{}, err
	}
	return out, deadline, nil
}

func (s *BillingPaymentInitiationService) dbClockTx(ctx context.Context, tx db.Tx) (time.Time, error) {
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return time.Time{}, fmt.Errorf("read database clock: %w", err)
	}
	return now, nil
}

// CurrentDBTime returns PostgreSQL's current timestamp. Callers use it for
// post-claim payment lifecycle checks (e.g. whether a persisted URL is still
// fresh) without trusting the application clock.
func (s *BillingPaymentInitiationService) CurrentDBTime(ctx context.Context) (time.Time, error) {
	var now time.Time
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		now, err = s.dbClockTx(ctx, tx)
		return err
	})
	return now, err
}

// fundingDeadline returns the payment expiry deadline. Promotion contract
// funding delegates to the canonical promotion guard inside the claim
// transaction; all other billing types keep the existing DB-now + 24h window.
func (s *BillingPaymentInitiationService) fundingDeadline(
	ctx context.Context,
	tx db.Tx,
	billing *billingentity.BillingTransaction,
	now time.Time,
) (time.Time, error) {
	if billing.Type != billingentity.TypePromotionContractFunding {
		return now.Add(24 * time.Hour), nil
	}
	if s.promotionGuard == nil {
		return time.Time{}, fmt.Errorf("promotion funding payment guard not configured")
	}
	return s.promotionGuard.LockPromotionContractForPayment(ctx, tx, billing, now)
}

func (s *BillingPaymentInitiationService) createBillingPaymentTx(
	ctx context.Context,
	tx db.Tx,
	billing *billingentity.BillingTransaction,
	userID uuid.UUID,
	method *paymentmethodentity.Method,
	deadline time.Time,
	now time.Time,
) (*paymentrepo.Payment, error) {
	paymentFee, err := paymentmethodentity.CalculateFee(billing.GrossAmount, *method)
	if err != nil {
		return nil, fmt.Errorf("calculate payment fee: %w", err)
	}
	grossMoney := billing.GrossAmount.Add(paymentFee)
	if grossMoney.Int64() <= 0 {
		return nil, fmt.Errorf("gross amount must be positive")
	}

	paymentNumber := fmt.Sprintf("PAY-BILL-%d", time.Now().UnixNano())
	midtransOrderID := fmt.Sprintf("LAB-BILL-%s", uuid.New().String())
	referenceID := billing.ID
	methodCode := method.Code

	created, err := s.paymentRepo.CreatePayment(ctx, tx, paymentrepo.CreatePaymentInput{
		UserID:            userID,
		PaymentNumber:     paymentNumber,
		MidtransOrderID:   midtransOrderID,
		GrossAmount:       grossMoney,
		ServiceFeeAmount:  paymentFee,
		ReferenceType:     paymentrepo.ReferenceTypeBilling,
		ReferenceID:       &referenceID,
		PriceSnapshotID:   nil,
		ExpiredAt:         deadline,
		PaymentMethodCode: &methodCode,
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}
