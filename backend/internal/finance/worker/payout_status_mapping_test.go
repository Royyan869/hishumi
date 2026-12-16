package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	midtransPayout "github.com/hishumi/backend/pkg/midtrans"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestMapGatewayStatusToCallback_CanonicalVocabulary(t *testing.T) {
	tests := []struct {
		raw  string
		want WebhookStatus
	}{
		{"completed", WebhookStatusSuccess},
		{"COMPLETED", WebhookStatusSuccess},
		{"success", WebhookStatusSuccess},
		{"processed", WebhookStatusPending},
		{"PENDING", WebhookStatusPending},
		{"queued", WebhookStatusQueued},
		{"approved", WebhookStatusApproved},
		{"APPROVED", WebhookStatusApproved},
		{"rejected", WebhookStatusRejected},
		{"REJECTED", WebhookStatusRejected},
		{"failed", WebhookStatusFailed},
		{"FAILED", WebhookStatusFailed},
		{"unknown", WebhookStatusUnknown},
		{"SETTLED", WebhookStatusUnknown},
		{"SETTLING", WebhookStatusUnknown},
		{"", WebhookStatusUnknown},
		{"mystery", WebhookStatusUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			callback := MapGatewayStatusToCallback("WD_1", "REF_1", tt.raw, "")
			assert.Equal(t, tt.want, callback.Status)
		})
	}
}

func TestParseMidtransWebhook_CanonicalVocabulary(t *testing.T) {
	tests := []struct {
		raw  string
		want WebhookStatus
	}{
		{"SUCCESS", WebhookStatusSuccess},
		{"completed", WebhookStatusSuccess},
		{"COMPLETED", WebhookStatusSuccess},
		{"PENDING", WebhookStatusPending},
		{"processed", WebhookStatusPending},
		{"QUEUED", WebhookStatusQueued},
		{"APPROVED", WebhookStatusApproved},
		{"approved", WebhookStatusApproved},
		{"REJECTED", WebhookStatusRejected},
		{"rejected", WebhookStatusRejected},
		{"FAILED", WebhookStatusFailed},
		{"failed", WebhookStatusFailed},
		{"unknown", WebhookStatusUnknown},
		{"SETTLED", WebhookStatusUnknown},
		{"mystery", WebhookStatusUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			payload, err := json.Marshal(map[string]string{
				"external_id": "WD_1",
				"id":          "REF_1",
				"status":      tt.raw,
			})
			require.NoError(t, err)

			callback, err := ParseWebhookPayload(payload)
			require.NoError(t, err)
			assert.Equal(t, tt.want, callback.Status)
			assert.Equal(t, "WD_1", callback.ExternalReferenceID)
		})
	}
}

// TestMidtransPayoutGateway_GetPayoutStatus_Canonical proves the reconciliation
// input is canonical, so MapGatewayStatusToCallback no longer receives an
// internal status such as SETTLING/SETTLED.
func TestMidtransPayoutGateway_GetPayoutStatus_Canonical(t *testing.T) {
	tests := []struct {
		rawStatus     string
		wantCanonical midtransPayout.PayoutStatus
		wantCallback  WebhookStatus
	}{
		{"queued", midtransPayout.PayoutStatusQueued, WebhookStatusQueued},
		{"approved", midtransPayout.PayoutStatusApproved, WebhookStatusApproved},
		{"rejected", midtransPayout.PayoutStatusRejected, WebhookStatusRejected},
		{"processed", midtransPayout.PayoutStatusProcessed, WebhookStatusPending},
		{"completed", midtransPayout.PayoutStatusCompleted, WebhookStatusSuccess},
		{"COMPLETED", midtransPayout.PayoutStatusCompleted, WebhookStatusSuccess},
		{"SUCCESS", midtransPayout.PayoutStatusCompleted, WebhookStatusSuccess},
		{"PENDING", midtransPayout.PayoutStatusProcessed, WebhookStatusPending},
		{"failed", midtransPayout.PayoutStatusFailed, WebhookStatusFailed},
		{"mystery", midtransPayout.PayoutStatusUnknown, WebhookStatusUnknown},
		{"SETTLING", midtransPayout.PayoutStatusUnknown, WebhookStatusUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.rawStatus, func(t *testing.T) {
			var gotPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"status":%q,"external_id":"WD_1","reference_no":"REF_1"}`, tt.rawStatus)
			}))
			defer srv.Close()

			gw, err := NewMidtransPayoutGateway(MidtransPayoutGatewayConfig{
				IrisOperatorKey: "test-only-operator-key",
				IsProduction:    false,
				SimulateMode:    false,
				BaseURL:         srv.URL,
			}, zap.NewNop())
			require.NoError(t, err)

			status, err := gw.GetPayoutStatus(context.Background(), "REF_1")
			require.NoError(t, err)
			assert.Equal(t, "/payouts/REF_1", gotPath)
			assert.Equal(t, string(tt.wantCanonical), status.Status)

			callback := MapGatewayStatusToCallback("WD_1", "REF_1", status.Status, "")
			assert.Equal(t, tt.wantCallback, callback.Status)
		})
	}
}
