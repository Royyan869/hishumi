package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// FindActiveBillingPayment returns the ONE active payment intent for a billing.
//
// The status set is EXACTLY the predicate of idx_active_payment_per_billing:
// pending | capture | challenge. The lookup intentionally does NOT filter on
// expired_at: an expired pending row still owns the active slot and must be
// terminalized explicitly before a replacement is created.
func (r *PaymentRepository) FindActiveBillingPayment(
	ctx context.Context,
	tx db.Tx,
	billingID uuid.UUID,
) (*Payment, error) {
	return r.findActiveBillingPayment(ctx, tx, billingID, false)
}

// FindActiveBillingPaymentForUpdate is the locking variant of
// FindActiveBillingPayment. Callers must use it only after choosing the
// payment-first lock order; it is never called while holding the billing lock.
func (r *PaymentRepository) FindActiveBillingPaymentForUpdate(
	ctx context.Context,
	tx db.Tx,
	billingID uuid.UUID,
) (*Payment, error) {
	return r.findActiveBillingPayment(ctx, tx, billingID, true)
}

func (r *PaymentRepository) findActiveBillingPayment(
	ctx context.Context,
	tx db.Tx,
	billingID uuid.UUID,
	forUpdate bool,
) (*Payment, error) {
	query := `
		SELECT id, user_id, payment_number, midtrans_order_id,
		       gross_amount, service_fee_amount,
		       status, reference_type, reference_id, price_snapshot_id,
		       payment_url, transaction_id, payment_type,
		       paid_at, expired_at, created_at, updated_at, payment_method_code,
		       subscription_duration_days
		FROM payments
		WHERE reference_type = $1
		  AND reference_id = $2
		  AND status IN ('pending', 'capture', 'challenge')
		ORDER BY created_at DESC
		LIMIT 1`
	if forUpdate {
		query += `
		FOR UPDATE`
	}

	payment, err := scanPayment(tx.QueryRow(ctx, query, ReferenceTypeBilling, billingID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find active billing payment: %w", err)
	}
	return payment, nil
}
