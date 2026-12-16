package application

import (
	"errors"
	"testing"
	"time"

	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/pkg/midtrans"
	"github.com/stretchr/testify/require"
)

func paymentWithIntentState(status string, url *string, expiredAt time.Time) *paymentrepo.Payment {
	return &paymentrepo.Payment{
		Status:        status,
		PaymentURL:    url,
		ExpiredAt:     expiredAt,
		PaymentNumber: "PAY-TEST",
	}
}

func stringPointer(value string) *string { return &value }

func TestDecidePaymentIntentReuse(t *testing.T) {
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
	future := now.Add(30 * time.Minute)
	past := now.Add(-time.Second)

	tests := []struct {
		name    string
		payment *paymentrepo.Payment
		want    paymentIntentReuseDecision
	}{
		{
			name:    "no payment row",
			payment: nil,
			want:    paymentIntentReuseNone,
		},
		{
			name:    "pending with usable URL is ready",
			payment: paymentWithIntentState(paymentrepo.PaymentStatusPending, stringPointer("https://gateway.example/pay"), future),
			want:    paymentIntentReuseReady,
		},
		{
			name:    "pending without URL must initialize the gateway",
			payment: paymentWithIntentState(paymentrepo.PaymentStatusPending, nil, future),
			want:    paymentIntentReuseNeedsGatewaySession,
		},
		{
			name:    "pending with empty URL must initialize the gateway",
			payment: paymentWithIntentState(paymentrepo.PaymentStatusPending, stringPointer(""), future),
			want:    paymentIntentReuseNeedsGatewaySession,
		},
		{
			name:    "pending with whitespace URL must initialize the gateway",
			payment: paymentWithIntentState(paymentrepo.PaymentStatusPending, stringPointer("   "), future),
			want:    paymentIntentReuseNeedsGatewaySession,
		},
		{
			name:    "pending past expiry must be expired",
			payment: paymentWithIntentState(paymentrepo.PaymentStatusPending, stringPointer("https://gateway.example/pay"), past),
			want:    paymentIntentReuseExpired,
		},
		{
			name:    "pending without URL past expiry is still expired",
			payment: paymentWithIntentState(paymentrepo.PaymentStatusPending, nil, past),
			want:    paymentIntentReuseExpired,
		},
		{
			name:    "settlement is final regardless of URL",
			payment: paymentWithIntentState(paymentrepo.PaymentStatusSettlement, nil, past),
			want:    paymentIntentReuseSettled,
		},
		{
			name:    "capture is final regardless of URL",
			payment: paymentWithIntentState(paymentrepo.PaymentStatusCapture, nil, past),
			want:    paymentIntentReuseSettled,
		},
		{
			name:    "challenge is an active fraud-review hold, never continuable",
			payment: paymentWithIntentState(paymentrepo.PaymentStatusChallenge, stringPointer("https://gateway.example/pay"), future),
			want:    paymentIntentReuseUnderReview,
		},
		{
			name:    "challenge without URL is still a review hold, not an initializable intent",
			payment: paymentWithIntentState(paymentrepo.PaymentStatusChallenge, nil, future),
			want:    paymentIntentReuseUnderReview,
		},
		{
			name:    "challenge past expiry is still a review hold (no invented terminal transition)",
			payment: paymentWithIntentState(paymentrepo.PaymentStatusChallenge, nil, past),
			want:    paymentIntentReuseUnderReview,
		},
		{
			name:    "non-active status is not reusable",
			payment: paymentWithIntentState(paymentrepo.PaymentStatusDeny, stringPointer("https://gateway.example/pay"), future),
			want:    paymentIntentReuseNone,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, decidePaymentIntentReuse(tt.payment, now))
		})
	}
}

func TestIsSnapExistingTransactionPossible(t *testing.T) {
	require.True(t, isSnapExistingTransactionPossible(&midtrans.APIError{
		StatusCode: 406,
		Body:       `{"error_messages":["transaction_details.order_id has been paid and utilized"]}`,
	}))
	require.True(t, isSnapExistingTransactionPossible(&midtrans.APIError{
		StatusCode: 400,
		Body:       `{"error_messages":["duplicate order id"]}`,
	}))
	require.False(t, isSnapExistingTransactionPossible(&midtrans.APIError{
		StatusCode: 400,
		Body:       `{"error_messages":["validation error"]}`,
	}))
	require.False(t, isSnapExistingTransactionPossible(errors.New("dial timeout")))
	require.False(t, isSnapExistingTransactionPossible(nil))
}

func TestHasUsablePaymentURL(t *testing.T) {
	require.False(t, hasUsablePaymentURL(nil))
	require.False(t, hasUsablePaymentURL(&paymentrepo.Payment{}))
	require.False(t, hasUsablePaymentURL(&paymentrepo.Payment{PaymentURL: stringPointer("")}))
	require.False(t, hasUsablePaymentURL(&paymentrepo.Payment{PaymentURL: stringPointer("  ")}))
	require.True(t, hasUsablePaymentURL(&paymentrepo.Payment{PaymentURL: stringPointer("https://gateway.example/pay")}))
}
