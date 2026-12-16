package http

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
)

// TestRecipientContactRejection_CanonicalCodes proves every order-contact
// sentinel (including the wrapped error the creation service returns) maps to a
// 400-class machine-readable code instead of a generic 500.
func TestRecipientContactRejection_CanonicalCodes(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		code    string
		message string
	}{
		{
			name:    "name required",
			err:     fmt.Errorf("recipient snapshot invalid (buyer_id=x): %w", orderentity.ErrRecipientNameRequired),
			code:    "RECIPIENT_NAME_REQUIRED",
			message: "Nama penerima wajib diisi.",
		},
		{
			name:    "phone required",
			err:     fmt.Errorf("recipient snapshot invalid (buyer_id=x): %w", orderentity.ErrRecipientPhoneRequired),
			code:    "RECIPIENT_PHONE_REQUIRED",
			message: "Nomor HP penerima wajib diisi.",
		},
		{
			name:    "phone invalid",
			err:     fmt.Errorf("recipient snapshot invalid (buyer_id=x): %w", orderentity.ErrRecipientPhoneInvalid),
			code:    "RECIPIENT_PHONE_INVALID",
			message: "Format nomor HP penerima tidak valid.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, message, ok := recipientContactRejection(tc.err)
			require.True(t, ok)
			require.Equal(t, tc.code, code)
			require.Equal(t, tc.message, message)
		})
	}
}

func TestRecipientContactRejection_IgnoresUnrelatedErrors(t *testing.T) {
	code, message, ok := recipientContactRejection(fmt.Errorf("some other failure"))
	require.False(t, ok)
	require.Empty(t, code)
	require.Empty(t, message)
}
