package worker

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newSubmissionUncertainWithdrawal(amount int64) (*gatewaySuccessSpyTx, *repository.Withdrawal) {
	spyTx := &gatewaySuccessSpyTx{
		withdrawalID: uuid.New(),
		sellerID:     uuid.New(),
		amount:       amount,
		fixedAcct:    uuid.New(),
	}
	return spyTx, &repository.Withdrawal{
		ID:                  spyTx.withdrawalID,
		SellerID:            spyTx.sellerID,
		Amount:              spyTx.amount,
		FeeAmount:           5_000,
		Status:              repository.WithdrawalStatusSubmissionUncertain,
		ExternalReferenceID: "WD_UNCERTAIN_001",
		GatewayReferenceNo:  "REF-UNCERTAIN-1",
		SubmittedAt:         time.Now().Unix(),
	}
}

// TestWebhookHandler_GatewaySuccess_FromSubmissionUncertain proves that an
// ambiguous submission can still reach the canonical terminal success path when
// the provider later sends an authoritative success callback.
func TestWebhookHandler_GatewaySuccess_FromSubmissionUncertain(t *testing.T) {
	outbox := &spyOutboxEmitter{}
	handler := NewWebhookHandler(
		repository.NewWithdrawRepository(),
		repository.NewLedgerRepository(),
		outbox,
		zap.NewNop(),
	)

	spyTx, withdrawal := newSubmissionUncertainWithdrawal(200_000)
	callback := WebhookCallback{
		ExternalReferenceID: withdrawal.ExternalReferenceID,
		GatewayReferenceID:  withdrawal.GatewayReferenceNo,
		Status:              WebhookStatusSuccess,
		Message:             "Payout completed",
		Timestamp:           time.Now().Unix(),
		RawPayload:          `{"status":"SUCCESS"}`,
	}

	err := handler.handleSuccessCallback(context.Background(), spyTx, withdrawal, callback)
	require.NoError(t, err, "SUBMISSION_UNCERTAIN must be resolvable by an authoritative success callback")

	require.Len(t, outbox.Events, 1)
	assert.Equal(t, "withdrawal.completed", outbox.Events[0].EventType)
	assert.Equal(t, string(repository.WithdrawalStatusSettled), outbox.Events[0].Payload["status"])
	assert.Equal(t, "withdraw_settle_"+withdrawal.ID.String(), spyTx.CapturedIdempotencyKey)
}

// TestWebhookHandler_GatewayFailed_FromSubmissionUncertain proves that an
// authoritative failure callback can safely refund an ambiguous submission.
func TestWebhookHandler_GatewayFailed_FromSubmissionUncertain(t *testing.T) {
	outbox := &spyOutboxEmitter{}
	handler := NewWebhookHandler(
		repository.NewWithdrawRepository(),
		repository.NewLedgerRepository(),
		outbox,
		zap.NewNop(),
	)

	spyTx, withdrawal := newSubmissionUncertainWithdrawal(200_000)
	callback := WebhookCallback{
		ExternalReferenceID: withdrawal.ExternalReferenceID,
		GatewayReferenceID:  withdrawal.GatewayReferenceNo,
		Status:              WebhookStatusFailed,
		Message:             "Bank rejected the transfer",
		Timestamp:           time.Now().Unix(),
		RawPayload:          `{"status":"FAILED"}`,
	}

	err := handler.handleFailedCallback(context.Background(), spyTx, withdrawal, callback)
	require.NoError(t, err, "SUBMISSION_UNCERTAIN must be resolvable by an authoritative failure callback")

	require.Len(t, outbox.Events, 1)
	assert.Equal(t, "withdrawal.failed", outbox.Events[0].EventType)
	assert.Equal(t, string(repository.WithdrawalStatusFailedFinal), outbox.Events[0].Payload["status"])
	assert.Equal(t, "withdrawal_gateway_restore_"+withdrawal.ID.String(), spyTx.CapturedIdempotencyKey)
}

// TestWebhookHandler_GatewayPending_FromSubmissionUncertain proves that a
// pending callback is accepted as the first authoritative evidence that the
// payout exists, moving the row to the existing SETTLING state.
func TestWebhookHandler_GatewayPending_FromSubmissionUncertain(t *testing.T) {
	handler := NewWebhookHandler(
		repository.NewWithdrawRepository(),
		repository.NewLedgerRepository(),
		nil,
		zap.NewNop(),
	)

	spyTx, withdrawal := newSubmissionUncertainWithdrawal(200_000)
	callback := WebhookCallback{
		ExternalReferenceID: withdrawal.ExternalReferenceID,
		GatewayReferenceID:  withdrawal.GatewayReferenceNo,
		Status:              WebhookStatusPending,
		Timestamp:           time.Now().Unix(),
		RawPayload:          `{"status":"PENDING"}`,
	}

	err := handler.handlePendingCallback(context.Background(), spyTx, withdrawal, callback)
	require.NoError(t, err, "SUBMISSION_UNCERTAIN -> SETTLING must be allowed")
}
