package midtrans

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCanonicalPayoutStatus(t *testing.T) {
	tests := []struct {
		raw  string
		want PayoutStatus
	}{
		{"queued", PayoutStatusQueued},
		{"QUEUED", PayoutStatusQueued},
		{"approved", PayoutStatusApproved},
		{"APPROVED", PayoutStatusApproved},
		{"rejected", PayoutStatusRejected},
		{"REJECTED", PayoutStatusRejected},
		{" processed ", PayoutStatusProcessed},
		{"PENDING", PayoutStatusProcessed},
		{"pending", PayoutStatusProcessed},
		{"completed", PayoutStatusCompleted},
		{"COMPLETED", PayoutStatusCompleted},
		{"SUCCESS", PayoutStatusCompleted},
		{"success", PayoutStatusCompleted},
		{"failed", PayoutStatusFailed},
		{"FAILED", PayoutStatusFailed},
		{"", PayoutStatusUnknown},
		{"unknown", PayoutStatusUnknown},
		// Internal withdrawal statuses are not raw Iris/callback values and
		// must never be interpreted as success/failure.
		{"SETTLED", PayoutStatusUnknown},
		{"SETTLING", PayoutStatusUnknown},
		{"SUBMITTED", PayoutStatusUnknown},
		{"mystery", PayoutStatusUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			assert.Equal(t, tt.want, CanonicalPayoutStatus(tt.raw))
		})
	}
}

func TestPayoutStatus_Terminality(t *testing.T) {
	assert.True(t, PayoutStatusCompleted.IsTerminal())
	assert.True(t, PayoutStatusCompleted.IsSuccess())
	assert.False(t, PayoutStatusCompleted.IsFailure())

	assert.True(t, PayoutStatusFailed.IsTerminal())
	assert.True(t, PayoutStatusFailed.IsFailure())
	assert.False(t, PayoutStatusFailed.IsSuccess())

	assert.True(t, PayoutStatusRejected.IsTerminal())
	assert.True(t, PayoutStatusRejected.IsFailure())
	assert.False(t, PayoutStatusRejected.IsSuccess())

	assert.False(t, PayoutStatusQueued.IsTerminal())
	assert.True(t, PayoutStatusQueued.IsPending())
	assert.False(t, PayoutStatusApproved.IsTerminal())
	assert.True(t, PayoutStatusApproved.IsPending())
	assert.False(t, PayoutStatusProcessed.IsTerminal())
	assert.True(t, PayoutStatusProcessed.IsPending())

	assert.False(t, PayoutStatusUnknown.IsTerminal())
	assert.False(t, PayoutStatusUnknown.IsSuccess())
	assert.False(t, PayoutStatusUnknown.IsFailure())
	assert.False(t, PayoutStatusUnknown.IsPending())
}

func TestPayoutResponse_MapToGatewayStatus(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{"queued", "QUEUED"},
		{"QUEUED", "QUEUED"},
		{"approved", "PENDING"},
		{"APPROVED", "PENDING"},
		{"rejected", "FAILED"},
		{"REJECTED", "FAILED"},
		{"processed", "PENDING"},
		{"PENDING", "PENDING"},
		{"completed", "SUCCESS"},
		{"COMPLETED", "SUCCESS"},
		{"SUCCESS", "SUCCESS"},
		{"failed", "FAILED"},
		{"FAILED", "FAILED"},
		{"", "UNKNOWN"},
		{"SETTLED", "UNKNOWN"},
		{"mystery", "UNKNOWN"},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			resp := &PayoutResponse{Status: tt.raw}
			assert.Equal(t, tt.want, resp.MapToGatewayStatus())
		})
	}
}

func TestPayoutResponse_TerminalPredicates(t *testing.T) {
	assert.True(t, (&PayoutResponse{Status: "completed"}).IsSuccess())
	assert.True(t, (&PayoutResponse{Status: "SUCCESS"}).IsSuccess())
	assert.False(t, (&PayoutResponse{Status: "processed"}).IsSuccess(),
		"processed is non-terminal and must not be treated as success")

	assert.True(t, (&PayoutResponse{Status: "queued"}).IsPending())
	assert.True(t, (&PayoutResponse{Status: "approved"}).IsPending())
	assert.True(t, (&PayoutResponse{Status: "processed"}).IsPending())
	assert.True(t, (&PayoutResponse{Status: "PENDING"}).IsPending())
	assert.False(t, (&PayoutResponse{Status: "completed"}).IsPending())

	assert.True(t, (&PayoutResponse{Status: "failed"}).IsFailed())
	assert.True(t, (&PayoutResponse{Status: "FAILED"}).IsFailed())
	assert.True(t, (&PayoutResponse{Status: "rejected"}).IsFailed())
	assert.True(t, (&PayoutResponse{Status: "REJECTED"}).IsFailed())
	assert.False(t, (&PayoutResponse{Status: "mystery"}).IsFailed())
}

func TestPayoutWebhookPayload_MapToInternalStatus(t *testing.T) {
	tests := []struct {
		raw  string
		want WebhookStatus
	}{
		{"SUCCESS", WebhookStatusSuccess},
		{"completed", WebhookStatusSuccess},
		{"PENDING", WebhookStatusPending},
		{"processed", WebhookStatusPending},
		{"queued", WebhookStatusPending},
		{"approved", WebhookStatusPending},
		{"FAILED", WebhookStatusFailed},
		{"failed", WebhookStatusFailed},
		{"rejected", WebhookStatusRejected},
		{"REJECTED", WebhookStatusRejected},
		{"", WebhookStatusUnknown},
		{"SETTLED", WebhookStatusUnknown},
		{"mystery", WebhookStatusUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			payload := &PayoutWebhookPayload{Status: tt.raw}
			assert.Equal(t, tt.want, payload.MapToInternalStatus())
		})
	}
}
