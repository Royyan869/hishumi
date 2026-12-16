package serverboot

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// Canonical payment-intent errors surfaced to the HTTP layer.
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

	// Promotion review/funding guard errors for billing payment initiation.
	ErrPromotionNotApproved         = errors.New("promotion campaign is not approved")
	ErrPromotionNotPayable          = errors.New("promotion campaign is not payable")
	ErrPromotionCreativeInvalidated = errors.New("promotion creative is invalidated")

	// errPaymentIntentRestart is internal: rollback and restart with the
	// payment-first lock shape because an active payment appeared after billing
	// was acquired, or the row changed between hint and lock.
	errPaymentIntentRestart = errors.New("billing payment intent restart")
)

const maxPaymentIntentAttempts = 3

// claimBillingPaymentIntent implements the canonical two-shape payment-intent
// protocol. It never calls the payment provider; the caller creates/reuses the
// Snap session only after this transaction has committed.
func (h *CorePaymentHandler) claimBillingPaymentIntent(
	ctx context.Context,
	billingID uuid.UUID,
	userID uuid.UUID,
	method *paymentmethodentity.Method,
) (*paymentrepo.Payment, error) {
	return runBoundedPaymentIntent(func() (*paymentrepo.Payment, error) {
		active, err := h.findActiveBillingPaymentHint(ctx, billingID)
		if err != nil {
			return nil, err
		}

		if active != nil {
			return h.claimBillingPaymentWithActive(ctx, billingID, userID, method, active.ID)
		}
		return h.claimBillingPaymentWithoutActive(ctx, billingID, userID, method)
	})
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

func (h *CorePaymentHandler) findActiveBillingPaymentHint(
	ctx context.Context,
	billingID uuid.UUID,
) (*paymentrepo.Payment, error) {
	var active *paymentrepo.Payment
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		active, err = h.paymentRepo.FindActiveBillingPayment(ctx, tx, billingID)
		return err
	})
	return active, err
}

// claimBillingPaymentWithActive is Shape 1: an active payment is known, so it is
// locked before billing. The caller must never re-enter this with the billing
// lock already held.
func (h *CorePaymentHandler) claimBillingPaymentWithActive(
	ctx context.Context,
	billingID uuid.UUID,
	userID uuid.UUID,
	method *paymentmethodentity.Method,
	activePaymentID uuid.UUID,
) (*paymentrepo.Payment, error) {
	var out *paymentrepo.Payment
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		// Cutover freeze: first lock, before the payment row lock. Freeze-first
		// order is preserved on this shape.
		if err := cutover.AssertWritable(ctx, tx); err != nil {
			return err
		}
		payment, err := h.paymentRepo.GetByIDForUpdate(ctx, tx, activePaymentID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				// The row vanished between hint and lock; retry with a new hint.
				return errPaymentIntentRestart
			}
			return err
		}
		billing, err := h.billingRepo.GetForUpdate(ctx, tx, billingID)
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

		now, err := h.dbClockTx(ctx, tx)
		if err != nil {
			return err
		}
		deadline, err := h.lockPromotionContractForPayment(ctx, tx, billing, now)
		if err != nil {
			return err
		}

		if payment.Status == paymentrepo.PaymentStatusPending {
			// Keep the canonical continuation query in the path: it is the
			// authority that a pending row is still reusable (status pending
			// and not expired). We additionally compare against the DB clock so
			// a transaction-start NOW() cannot resurrect an expired row.
			pending, err := h.paymentRepo.FindPendingBillingPayment(ctx, tx, billingID)
			if err != nil {
				return err
			}
			canReuse := pending != nil && pending.ID == payment.ID && payment.ExpiredAt.After(now)
			if !canReuse {
				if err := h.paymentRepo.MarkAsFailed(ctx, tx, payment.ID, paymentrepo.PaymentStatusExpire); err != nil {
					return err
				}
			} else if payment.PaymentMethodCode != nil && *payment.PaymentMethodCode == method.Code {
				out = payment
				return nil
			} else {
				if err := h.paymentRepo.MarkAsFailed(ctx, tx, payment.ID, paymentrepo.PaymentStatusCancel); err != nil {
					return err
				}
			}
		}

		created, err := h.createBillingPaymentTx(ctx, tx, billing, userID, method, deadline, now)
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
		return nil, err
	}
	return out, nil
}

// claimBillingPaymentWithoutActive is Shape 2: no active payment is known.
// It locks billing first and re-reads the active set under the billing lock. If
// an active payment appears, it rolls back and asks the caller to restart with
// Shape 1.
func (h *CorePaymentHandler) claimBillingPaymentWithoutActive(
	ctx context.Context,
	billingID uuid.UUID,
	userID uuid.UUID,
	method *paymentmethodentity.Method,
) (*paymentrepo.Payment, error) {
	var out *paymentrepo.Payment
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		// Cutover freeze: first lock, before the billing row lock.
		// If an active payment appears under the billing lock the
		// transaction still rolls back and restarts with Shape 1.
		if err := cutover.AssertWritable(ctx, tx); err != nil {
			return err
		}
		billing, err := h.billingRepo.GetForUpdate(ctx, tx, billingID)
		if err != nil {
			return err
		}
		if billing.PayerID != userID {
			return auth.ErrOwnerRequired
		}
		if billing.Status != billingentity.StatusPending {
			return fmt.Errorf("billing is not pending")
		}

		active, err := h.paymentRepo.FindActiveBillingPayment(ctx, tx, billingID)
		if err != nil {
			return err
		}
		if active != nil {
			// NEVER lock/update the discovered payment while holding billing.
			return errPaymentIntentRestart
		}

		now, err := h.dbClockTx(ctx, tx)
		if err != nil {
			return err
		}
		deadline, err := h.lockPromotionContractForPayment(ctx, tx, billing, now)
		if err != nil {
			return err
		}

		created, err := h.createBillingPaymentTx(ctx, tx, billing, userID, method, deadline, now)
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
		return nil, err
	}
	return out, nil
}

func (h *CorePaymentHandler) dbClockTx(ctx context.Context, tx db.Tx) (time.Time, error) {
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return time.Time{}, fmt.Errorf("read database clock: %w", err)
	}
	return now, nil
}

func (h *CorePaymentHandler) currentDBTime(ctx context.Context) (time.Time, error) {
	var now time.Time
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		now, err = h.dbClockTx(ctx, tx)
		return err
	})
	return now, err
}

// lockPromotionContractForPayment locks the contract row after billing (canonical
// payment -> billing -> contract order) and validates the current schema's
// paymentability guard: status prepared and funding deadline open.
//
// The approved_at/approval_source/creative-eligibility guard lands with the
// Promotion review migration; this payment-intent scope must not guess columns
// that do not exist yet.
func (h *CorePaymentHandler) lockPromotionContractForPayment(
	ctx context.Context,
	tx db.Tx,
	billing *billingentity.BillingTransaction,
	now time.Time,
) (time.Time, error) {
	if billing.Type != billingentity.TypePromotionContractFunding {
		return now.Add(24 * time.Hour), nil
	}

	var status, kind, approvalSource string
	var approvedAt *time.Time
	var deadline *time.Time
	err := tx.QueryRow(ctx, `
		SELECT status::text, kind::text, funding_expires_at, approved_at,
		       COALESCE(approval_source, '')
		FROM promotion_contracts
		WHERE id = $1
		FOR UPDATE
	`, billing.TargetID).Scan(&status, &kind, &deadline, &approvedAt, &approvalSource)
	if err != nil {
		return time.Time{}, fmt.Errorf("lock promotion contract for payment: %w", err)
	}
	if status != "prepared" {
		return time.Time{}, ErrPromotionNotPayable
	}
	// Approval authority is required: a billing row alone never authorizes
	// payment. Explicit Admin approval or a legacy implicit approval is valid.
	if approvedAt == nil || (approvalSource != "admin" && approvalSource != "legacy_implicit") {
		return time.Time{}, ErrPromotionNotApproved
	}
	if deadline == nil || !deadline.After(now) {
		return time.Time{}, ErrPromotionNotPayable
	}
	// External creative must still be active (creative status + live media).
	if kind == "external" {
		var ok int
		err := tx.QueryRow(ctx, `
			SELECT 1
			FROM promotion_contract_targets t
			JOIN promotion_contract_creatives cc ON cc.id = t.target_id
			WHERE t.contract_id = $1
			  AND t.target_type = 'external_creative'
			  AND cc.status = 'active'
			  AND cc.normalized_destination_url <> ''
			  AND EXISTS (
			      SELECT 1
			      FROM promotion_contract_creative_media m
			      JOIN promotion_creative_media_assets a ON a.id = m.asset_id
			      WHERE m.creative_id = cc.id
			        AND a.media_type IN ('image', 'video')
			  )
			LIMIT 1
		`, billing.TargetID).Scan(&ok)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return time.Time{}, ErrPromotionCreativeInvalidated
			}
			return time.Time{}, fmt.Errorf("lock promotion creative: %w", err)
		}
	}
	return *deadline, nil
}

func (h *CorePaymentHandler) createBillingPaymentTx(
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

	created, err := h.paymentRepo.CreatePayment(ctx, tx, paymentrepo.CreatePaymentInput{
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
