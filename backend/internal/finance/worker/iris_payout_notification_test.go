package worker

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseIrisPayoutNotification_Statuses(t *testing.T) {
	tests := []struct {
		status string
		want   WebhookStatus
	}{
		{"queued", WebhookStatusQueued},
		{"approved", WebhookStatusApproved},
		{"rejected", WebhookStatusRejected},
		{"processed", WebhookStatusPending},
		{"completed", WebhookStatusSuccess},
		{"failed", WebhookStatusFailed},
		{"COMPLETED", WebhookStatusSuccess},
		{"mystery", WebhookStatusUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			payload := []byte(`{"reference_no":"REF-1","amount":"10000.00","status":"` + tt.status + `","updated_at":"2026-10-24T10:00:00Z"}`)
			cb, err := ParseIrisPayoutNotification(payload)
			require.NoError(t, err)
			assert.Equal(t, tt.want, cb.Status)
			assert.Equal(t, "REF-1", cb.GatewayReferenceID)
			assert.Empty(t, cb.ExternalReferenceID, "Iris payload has no external_id")
			assert.Equal(t, time.Date(2026, 10, 24, 10, 0, 0, 0, time.UTC).Unix(), cb.Timestamp)
		})
	}
}

func TestParseIrisPayoutNotification_ErrorMessage(t *testing.T) {
	payload := []byte(`{
		"reference_no":"REF-FAIL",
		"amount":"10000.00",
		"status":"failed",
		"error_code":"009",
		"error_message":"Bank balance is not enough"
	}`)
	cb, err := ParseIrisPayoutNotification(payload)
	require.NoError(t, err)
	assert.Equal(t, WebhookStatusFailed, cb.Status)
	assert.Contains(t, cb.Message, "009")
	assert.Contains(t, cb.Message, "Bank balance is not enough")
}

func TestParseIrisPayoutNotification_MissingFields(t *testing.T) {
	cases := []string{
		`{"status":"completed"}`,
		`{"reference_no":"REF-1"}`,
		`not-json`,
	}
	for _, payload := range cases {
		_, err := ParseIrisPayoutNotification([]byte(payload))
		assert.Error(t, err, "payload should be rejected: %s", payload)
	}
}
