package worker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	"github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// An invalid fee snapshot must never consume the at-most-once submission
// claim, reach the gateway, or be classified as a provider failure: the
// worker skips the withdrawal (nil error) and leaves the row PROCESSING for
// the stuck-payout monitor and operator review.
func TestSubmitWithdrawal_InvalidFeeSnapshotSkipsWithoutClaimOrGateway(t *testing.T) {
	cases := []struct {
		name   string
		amount int64
		fee    int64
	}{
		{name: "fee equals gross", amount: 10_000, fee: 10_000},
		{name: "fee exceeds gross", amount: 15_000, fee: 20_000},
		{name: "net below minimum", amount: 10_000, fee: 5_000},
		{name: "net 9999", amount: 14_999, fee: 5_000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx := &safetyTx{}
			gateway := &safetyGateway{resp: &PayoutGatewayResponse{
				Status:    PayoutResponseStatusSuccess,
				ErrorType: "",
			}}
			w := newSafetyWorker(gateway, tx)
			withdrawal := newSafetyWithdrawal()
			withdrawal.Amount = tc.amount
			withdrawal.FeeAmount = tc.fee

			err := w.submitWithdrawal(context.Background(), withdrawal)
			require.NoError(t, err, "invalid fee must be skipped, not reported as a submission error")
			assert.Equal(t, 0, gateway.calls, "invalid fee must never reach the gateway")
			assert.Empty(t, tx.execSQL, "invalid fee must not consume the submission claim or write anything")
		})
	}
}

func TestSubmitWithdrawal_ValidFeeSendsNetToGateway(t *testing.T) {
	cases := []struct {
		name       string
		amount     int64
		fee        int64
		wantAmount int64
	}{
		{name: "standard fee sends net", amount: 100_000, fee: 5_000, wantAmount: 95_000},
		{name: "zero fee sends gross", amount: 100_000, fee: 0, wantAmount: 100_000},
		{name: "net at minimum sends", amount: 15_000, fee: 5_000, wantAmount: 10_000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx := &safetyTx{}
			gateway := &safetyGateway{resp: &PayoutGatewayResponse{
				Status:             PayoutResponseStatusSuccess,
				GatewayReferenceID: "GW-FEE-1",
				RawResponse:        `{}`,
			}}
			w := newSafetyWorker(gateway, tx)
			withdrawal := newSafetyWithdrawal()
			withdrawal.Amount = tc.amount
			withdrawal.FeeAmount = tc.fee

			err := w.submitWithdrawal(context.Background(), withdrawal)
			require.NoError(t, err)
			require.Equal(t, 1, gateway.calls)
			require.Equal(t, tc.wantAmount, gateway.gotReq.Amount,
				"gateway must receive the canonical net payout, never the gross")
		})
	}
}

// blockedEvidenceTx records UPDATE statements while serving the happy-path
// SELECT shapes the settlement path needs.
type blockedEvidenceTx struct {
	gatewaySuccessSpyTx
	execSQL  []string
	execArgs [][]any
}

func (s *blockedEvidenceTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	s.execSQL = append(s.execSQL, sql)
	s.execArgs = append(s.execArgs, args)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func newBlockedHandler(spy *spyOutboxEmitter) *WebhookHandler {
	return NewWebhookHandler(
		repository.NewWithdrawRepository(),
		repository.NewLedgerRepository(),
		spy,
		zap.NewNop(),
	)
}

// Gateway SUCCESS with an invalid fee snapshot must post no journal, emit no
// completion event, change no status — but the gateway evidence must stay
// durable on the row for operator review, and replays must converge without
// duplicate writes.
func TestHandleSuccessCallback_InvalidFeeBlockedDurably(t *testing.T) {
	cases := []struct {
		name   string
		amount int64
		fee    int64
	}{
		{name: "fee equals gross", amount: 5_000, fee: 5_000},
		{name: "fee exceeds gross", amount: 10_000, fee: 20_000},
		{name: "net below minimum", amount: 10_000, fee: 5_000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spy := &spyOutboxEmitter{}
			handler := newBlockedHandler(spy)
			withdrawalID := uuid.New()

			tx := &blockedEvidenceTx{gatewaySuccessSpyTx: gatewaySuccessSpyTx{
				withdrawalID: withdrawalID,
				fixedAcct:    uuid.New(),
			}}
			withdrawal := &repository.Withdrawal{
				ID:                  withdrawalID,
				SellerID:            uuid.New(),
				Amount:              tc.amount,
				FeeAmount:           tc.fee,
				Status:              repository.WithdrawalStatusSubmitted,
				ExternalReferenceID: "WD_BLOCKED_001",
				SubmittedAt:         time.Now().Unix(),
			}
			callback := WebhookCallback{
				ExternalReferenceID: "WD_BLOCKED_001",
				GatewayReferenceID:  "GW_BLOCKED_001",
				Status:              WebhookStatusSuccess,
				Message:             "Payout settled",
				RawPayload:          `{"status":"SUCCESS","ref":"GW_BLOCKED_001"}`,
			}

			err := handler.handleSuccessCallback(context.Background(), tx, withdrawal, callback)
			require.Error(t, err, "invalid fee must block settlement")
			var feeErr *finance.WithdrawalFeeError
			require.True(t, errors.As(err, &feeErr), "block must surface the typed canonical error, got %T", err)

			assert.Empty(t, spy.Events, "blocked settlement must emit no completion event")
			assert.Empty(t, tx.CapturedIdempotencyKey, "blocked settlement must never reach the ledger")

			require.Len(t, tx.execSQL, 1, "exactly one durable evidence write")
			require.Contains(t, strings.ToLower(tx.execSQL[0]), "failure_reason")
			require.NotContains(t, tx.execSQL[0], "'SETTLED'", "status must not change")
			require.NotContains(t, strings.ToLower(tx.execSQL[0]), "ledger")
			recorded := tx.execArgs[0][1].(string)
			require.Contains(t, recorded, finance.SettlementBlockedMarker)

			// Replay with the marker already present: same blocked outcome,
			// no duplicate evidence write, still no ledger and no event.
			withdrawal.FailureReason = recorded
			before := len(tx.execSQL)
			err = handler.handleSuccessCallback(context.Background(), tx, withdrawal, callback)
			require.Error(t, err)
			require.True(t, errors.As(err, &feeErr))
			require.Len(t, tx.execSQL, before, "replay must not duplicate the evidence write")
			assert.Empty(t, spy.Events)
			assert.Empty(t, tx.CapturedIdempotencyKey)
		})
	}
}
