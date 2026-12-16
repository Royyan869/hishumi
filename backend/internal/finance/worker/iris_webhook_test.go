package worker

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestWebhookHandler_QueuedFromUncertain_MarksAwaitingApproval(t *testing.T) {
	handler := NewWebhookHandler(repository.NewWithdrawRepository(), repository.NewLedgerRepository(), nil, zap.NewNop())
	tx := &safetyTx{}
	w := &repository.Withdrawal{
		ID:                  uuid.New(),
		SellerID:            uuid.New(),
		Amount:              100_000,
		Status:              repository.WithdrawalStatusSubmissionUncertain,
		ExternalReferenceID: "WD_1",
	}

	err := handler.handleQueuedCallback(context.Background(), tx, w, WebhookCallback{
		GatewayReferenceID: "REF-QUEUED-1",
		Status:             WebhookStatusQueued,
		RawPayload:         `{"reference_no":"REF-QUEUED-1","status":"queued"}`,
	})
	require.NoError(t, err)
	require.Len(t, tx.execSQL, 1)
	assert.Contains(t, strings.ToLower(tx.execSQL[0]), "awaiting_approval")
	assert.Equal(t, "REF-QUEUED-1", tx.execArgs[0][0])
}

func TestWebhookHandler_ApprovedFromAwaitingApproval_MarksSubmitted(t *testing.T) {
	handler := NewWebhookHandler(repository.NewWithdrawRepository(), repository.NewLedgerRepository(), nil, zap.NewNop())
	tx := &safetyTx{}
	w := &repository.Withdrawal{
		ID:                 uuid.New(),
		SellerID:           uuid.New(),
		Amount:             100_000,
		Status:             repository.WithdrawalStatusAwaitingApproval,
		GatewayReferenceNo: "REF-1",
	}

	err := handler.handleApprovedCallback(context.Background(), tx, w, WebhookCallback{
		GatewayReferenceID: "REF-1",
		Status:             WebhookStatusApproved,
		RawPayload:         `{"reference_no":"REF-1","status":"approved"}`,
	})
	require.NoError(t, err)
	require.Len(t, tx.execSQL, 1)
	assert.Contains(t, strings.ToLower(tx.execSQL[0]), "status = 'submitted'")
}

func TestWebhookHandler_OutOfOrderQueuedAfterSubmitted_IsDuplicate(t *testing.T) {
	handler := NewWebhookHandler(repository.NewWithdrawRepository(), repository.NewLedgerRepository(), nil, zap.NewNop())
	w := &repository.Withdrawal{
		ID:                 uuid.New(),
		Status:             repository.WithdrawalStatusSubmitted,
		GatewayReferenceNo: "REF-1",
	}

	err := handler.handleQueuedCallback(context.Background(), &safetyTx{}, w, WebhookCallback{
		GatewayReferenceID: "REF-1",
		Status:             WebhookStatusQueued,
	})
	assert.ErrorIs(t, err, ErrDuplicateCallback)
}

func TestWebhookHandler_RejectedFromAwaitingApproval_Refunds(t *testing.T) {
	handler := NewWebhookHandler(repository.NewWithdrawRepository(), repository.NewLedgerRepository(), nil, zap.NewNop())
	withdrawalID := uuid.New()
	spy := &signSpyTx{
		withdrawalID: withdrawalID,
		sellerID:     uuid.New(),
		amount:       100_000,
		status:       repository.WithdrawalStatusAwaitingApproval,
		committedID:  uuid.New(),
		payableID:    uuid.New(),
	}
	w := &repository.Withdrawal{
		ID:                 withdrawalID,
		SellerID:           spy.sellerID,
		Amount:             100_000,
		Status:             repository.WithdrawalStatusAwaitingApproval,
		GatewayReferenceNo: "REF-1",
	}

	err := handler.handleFailedCallback(context.Background(), spy, w, WebhookCallback{
		GatewayReferenceID: "REF-1",
		Status:             WebhookStatusRejected,
		Message:            "rejected by approver",
		RawPayload:         `{"reference_no":"REF-1","status":"rejected"}`,
	})
	require.NoError(t, err)
	require.Len(t, spy.CapturedEntries, 2, "rejection must return committed funds to seller payable")
}

// refLookupSpyTx captures the lookup SQL used by HandleCallback.
type refLookupSpyTx struct {
	*signSpyTx
	lookupSQL string
}

func (s *refLookupSpyTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "gateway_reference_no = $1") {
		s.lookupSQL = sql
	}
	return s.signSpyTx.QueryRow(ctx, sql, args...)
}

func TestWebhookHandler_CorrelatesByGatewayReferenceNo(t *testing.T) {
	handler := NewWebhookHandler(repository.NewWithdrawRepository(), repository.NewLedgerRepository(), nil, zap.NewNop())
	withdrawalID := uuid.New()
	spy := &refLookupSpyTx{signSpyTx: &signSpyTx{
		withdrawalID: withdrawalID,
		sellerID:     uuid.New(),
		amount:       100_000,
		status:       repository.WithdrawalStatusAwaitingApproval,
		committedID:  uuid.New(),
		payableID:    uuid.New(),
	}}

	err := handler.HandleCallback(context.Background(), spy, WebhookCallback{
		// Iris notifications have no external_id; only reference_no.
		GatewayReferenceID: "REF-ONLY-1",
		Status:             WebhookStatusApproved,
		RawPayload:         `{"reference_no":"REF-ONLY-1","status":"approved"}`,
	})
	require.NoError(t, err)
	assert.Contains(t, spy.lookupSQL, "gateway_reference_no = $1",
		"Iris callback must be correlated by gateway_reference_no")
}
