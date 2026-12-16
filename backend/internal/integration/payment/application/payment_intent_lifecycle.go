package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/midtrans"
)

// paymentIntentReuseDecision is the lifecycle verdict for an existing active
// payment row found for an order.
//
// The ONLY state that may be returned to the buyer as "ready to continue" is
// paymentIntentReuseReady (pending, not expired, non-empty URL) or
// paymentIntentReuseSettled (settlement/capture — already final). A pending row
// without a usable URL must be driven back through the gateway, never reported
// as a successful continuation. A challenge row is an active fraud-review hold:
// it blocks replacement but is never returned as continuable.
type paymentIntentReuseDecision int

const (
	// paymentIntentReuseNone means the row is not an active order intent.
	paymentIntentReuseNone paymentIntentReuseDecision = iota
	// paymentIntentReuseReady means the row has a usable redirect URL.
	paymentIntentReuseReady
	// paymentIntentReuseNeedsGatewaySession means the row is pending and
	// unexpired but carries no usable redirect URL.
	paymentIntentReuseNeedsGatewaySession
	// paymentIntentReuseExpired means the row is pending but its payment window
	// has closed, so it must be terminalized before a new intent is created.
	paymentIntentReuseExpired
	// paymentIntentReuseSettled means the payment already reached settlement or
	// capture; the money state is final.
	paymentIntentReuseSettled
	// paymentIntentReuseUnderReview means the payment is in the fraud-review hold
	// declared by payment_status_enum (challenge). It is ACTIVE for the unique
	// index, so it must never be replaced by a new insert, and it is not a
	// continuable intent: the caller must reject the attempt with a clear state
	// error rather than re-driving the gateway.
	paymentIntentReuseUnderReview
)

// decidePaymentIntentReuse classifies an existing active payment for reuse.
func decidePaymentIntentReuse(payment *paymentrepo.Payment, now time.Time) paymentIntentReuseDecision {
	if payment == nil {
		return paymentIntentReuseNone
	}
	if payment.IsSettled() {
		return paymentIntentReuseSettled
	}
	if payment.Status == paymentrepo.PaymentStatusChallenge {
		return paymentIntentReuseUnderReview
	}
	if !payment.IsPending() {
		return paymentIntentReuseNone
	}
	if !payment.ExpiredAt.After(now) {
		return paymentIntentReuseExpired
	}
	if !hasUsablePaymentURL(payment) {
		return paymentIntentReuseNeedsGatewaySession
	}
	return paymentIntentReuseReady
}

// hasUsablePaymentURL is true only for a non-empty redirect URL. nil and
// whitespace-only values are the exact residue of a gateway call that never
// produced a payable page.
func hasUsablePaymentURL(payment *paymentrepo.Payment) bool {
	if payment == nil || payment.PaymentURL == nil {
		return false
	}
	return strings.TrimSpace(*payment.PaymentURL) != ""
}

// isSnapExistingTransactionPossible reports a gateway refusal that proves a
// Snap transaction MAY already exist for this midtrans_order_id. Such a row
// cannot be safely re-created or silently reported as continuable.
func isSnapExistingTransactionPossible(err error) bool {
	var apiErr *midtrans.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.CreateSnapClassification() == midtrans.SnapCreateErrorClassExistingTransactionPossible
}

// waitForPersistedPayment gives a concurrent request a short, bounded window to
// observe the URL persisted by the request that won gateway initialization. It
// returns the freshly-read payment (including its authoritative status) when a
// usable URL appears. Callers must fail honestly when nil is returned.
func (s *PaymentInitiationService) waitForPersistedPayment(
	ctx context.Context,
	paymentID uuid.UUID,
) *paymentrepo.Payment {
	const attempts = 3
	const delay = 100 * time.Millisecond

	for attempt := 0; attempt < attempts; attempt++ {
		var payment *paymentrepo.Payment
		err := s.db.WithTx(ctx, func(tx db.Tx) error {
			var err error
			payment, err = s.paymentRepo.GetByID(ctx, tx, paymentID)
			return err
		})
		if err == nil && hasUsablePaymentURL(payment) {
			return payment
		}
		if attempt == attempts-1 {
			break
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
	return nil
}
