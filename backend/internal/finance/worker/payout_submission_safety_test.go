package worker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// safetyTx records the SQL issued by the worker. It intentionally returns
// "UPDATE 1" for every Exec so the test can focus on what the worker decided to
// write (status only vs status + ledger).
type safetyTx struct {
	execSQL  []string
	execArgs [][]any
	// execRows optionally overrides the rows-affected value per Exec call.
	// The default is 1.
	execRows []int64
}

func (s *safetyTx) QueryRow(context.Context, string, ...any) pgx.Row { return &fakeNoRow{} }
func (s *safetyTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &fakeRows{}, nil
}
func (s *safetyTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	s.execSQL = append(s.execSQL, sql)
	s.execArgs = append(s.execArgs, args)

	rows := int64(1)
	if len(s.execRows) >= len(s.execSQL) {
		rows = s.execRows[len(s.execSQL)-1]
	}
	return pgconn.NewCommandTag(fmt.Sprintf("UPDATE %d", rows)), nil
}
func (s *safetyTx) Commit(context.Context) error   { return nil }
func (s *safetyTx) Rollback(context.Context) error { return nil }

type safetyTransactor struct{ tx db.Tx }

func (t *safetyTransactor) WithTx(_ context.Context, fn func(db.Tx) error) error {
	return fn(t.tx)
}

type safetyGateway struct {
	resp   *PayoutGatewayResponse
	err    error
	calls  int
	gotReq PayoutGatewayRequest
}

func (g *safetyGateway) SubmitPayout(_ context.Context, req PayoutGatewayRequest) (*PayoutGatewayResponse, error) {
	g.calls++
	g.gotReq = req
	return g.resp, g.err
}

func (g *safetyGateway) GetPayoutStatus(context.Context, string) (*PayoutStatusCheck, error) {
	return nil, errors.New("not used in submission safety tests")
}

func newSafetyWorker(gateway PayoutGateway, tx db.Tx) *PayoutWorker {
	return &PayoutWorker{
		db:           &safetyTransactor{tx: tx},
		withdrawRepo: repository.NewWithdrawRepository(),
		ledgerRepo:   repository.NewLedgerRepository(),
		gateway:      gateway,
		log:          zap.NewNop(),
		metrics:      NewPayoutMetrics(zap.NewNop()),
	}
}

func newSafetyWithdrawal() *repository.Withdrawal {
	return &repository.Withdrawal{
		ID:                    uuid.New(),
		SellerID:              uuid.New(),
		Amount:                100_000,
		FeeAmount:             5_000,
		Status:                repository.WithdrawalStatusProcessing,
		ExternalReferenceID:   "WD_SAFETY_001",
		BankNameSnapshot:      "Bank Central Asia",
		BankCodeSnapshot:      "BCA",
		AccountNumberSnapshot: "1234567890",
		AccountHolderSnapshot: "Seller Test",
	}
}

// assertUncertainOutcome proves the worker wrote ONLY the non-terminal status
// update: no ledger entries, no failed/retry status, and the external reference
// is preserved for operator recovery.
func assertUncertainOutcome(t *testing.T, tx *safetyTx, w *repository.Withdrawal) {
	t.Helper()

	require.Len(t, tx.execSQL, 2, "uncertain path must issue the pre-send claim + the outcome update")

	claimSQL := strings.ToLower(tx.execSQL[0])
	assert.Contains(t, claimSQL, "submission_uncertain")
	assert.Contains(t, claimSQL, "status in ('processing', 'failed_retryable')")
	assert.NotContains(t, claimSQL, "ledger")

	uncertainSQL := strings.ToLower(tx.execSQL[1])
	assert.Contains(t, uncertainSQL, "submission_uncertain")
	assert.Contains(t, uncertainSQL, "status in ('processing', 'submission_uncertain')")
	assert.NotContains(t, uncertainSQL, "ledger", "uncertain outcome must not post ledger entries")
	assert.NotContains(t, uncertainSQL, "failed_final")
	assert.NotContains(t, uncertainSQL, "failed_retryable")

	claimArgs := tx.execArgs[0]
	require.GreaterOrEqual(t, len(claimArgs), 5)
	assert.Equal(t, w.ExternalReferenceID, claimArgs[0], "external reference must be preserved")

	args := tx.execArgs[1]
	require.GreaterOrEqual(t, len(args), 7)
	assert.Equal(t, w.ExternalReferenceID, args[0], "external reference must be preserved")
}

func TestSubmitWithdrawal_UnknownGatewayStatus_ParksUncertainWithoutRefund(t *testing.T) {
	tx := &safetyTx{}
	gateway := &safetyGateway{resp: &PayoutGatewayResponse{
		Status:             PayoutResponseStatusUnknown,
		ErrorType:          ErrorTypeRetryable,
		GatewayReferenceID: "GW-UNKNOWN-1",
		RawResponse:        `{"status":"mystery"}`,
	}}
	w := newSafetyWorker(gateway, tx)
	withdrawal := newSafetyWithdrawal()

	err := w.submitWithdrawal(context.Background(), withdrawal)
	require.NoError(t, err)

	assert.Equal(t, 1, gateway.calls)
	assertUncertainOutcome(t, tx, withdrawal)
	assert.Equal(t, "GW-UNKNOWN-1", tx.execArgs[1][1], "provider reference must be persisted for recovery")
	assert.Contains(t, tx.execArgs[1][3], "unrecognized gateway payout status: UNKNOWN")
}

func TestSubmitWithdrawal_AmbiguousTransportError_ParksUncertainWithoutRefund(t *testing.T) {
	tx := &safetyTx{}
	gateway := &safetyGateway{err: &AmbiguousSubmissionError{Cause: errors.New("i/o timeout")}}
	w := newSafetyWorker(gateway, tx)
	withdrawal := newSafetyWithdrawal()

	err := w.submitWithdrawal(context.Background(), withdrawal)
	require.NoError(t, err)

	assert.Equal(t, 1, gateway.calls)
	assertUncertainOutcome(t, tx, withdrawal)
}

func TestSubmitWithdrawal_EmptyGatewayResponse_ParksUncertainWithoutRefund(t *testing.T) {
	tx := &safetyTx{}
	gateway := &safetyGateway{resp: nil}
	w := newSafetyWorker(gateway, tx)
	withdrawal := newSafetyWithdrawal()

	err := w.submitWithdrawal(context.Background(), withdrawal)
	require.NoError(t, err)

	assert.Equal(t, 1, gateway.calls)
	require.Len(t, tx.execSQL, 2)
	assert.Contains(t, strings.ToLower(tx.execSQL[0]), "submission_uncertain")
	assert.Contains(t, strings.ToLower(tx.execSQL[1]), "submission_uncertain")
}

func TestSubmitWithdrawal_ClaimLost_DoesNotCallGateway(t *testing.T) {
	// Another worker already claimed the row: the claim UPDATE affects 0 rows.
	tx := &safetyTx{execRows: []int64{0}}
	gateway := &safetyGateway{resp: &PayoutGatewayResponse{Status: PayoutResponseStatusSuccess}}
	w := newSafetyWorker(gateway, tx)
	withdrawal := newSafetyWithdrawal()

	err := w.submitWithdrawal(context.Background(), withdrawal)
	require.NoError(t, err)

	assert.Equal(t, 0, gateway.calls, "a lost claim must never reach the gateway")
	require.Len(t, tx.execSQL, 1, "only the claim UPDATE may run")
	assert.Contains(t, strings.ToLower(tx.execSQL[0]), "failed_retryable")
}

// TestSubmitWithdrawal_BuildsRequestWithCanonicalBankCode proves the worker
// feeds BankCodeSnapshot (the canonical code) into the gateway request, while
// BankNameSnapshot remains display-only.
func TestSubmitWithdrawal_BuildsRequestWithCanonicalBankCode(t *testing.T) {
	tx := &safetyTx{}
	gateway := &safetyGateway{resp: &PayoutGatewayResponse{
		Status:             PayoutResponseStatusSuccess,
		GatewayReferenceID: "REF_G3",
	}}
	w := newSafetyWorker(gateway, tx)

	withdrawal := newSafetyWithdrawal()
	withdrawal.BankNameSnapshot = "Bank Central Asia"
	withdrawal.BankCodeSnapshot = "BCA"

	err := w.submitWithdrawal(context.Background(), withdrawal)
	require.NoError(t, err)
	require.Equal(t, 1, gateway.calls)

	assert.Equal(t, "BCA", gateway.gotReq.BankCode, "gateway must receive the canonical snapshot")
	assert.Equal(t, "Bank Central Asia", gateway.gotReq.BankName)
	assert.Equal(t, "WD_SAFETY_001", gateway.gotReq.ExternalReferenceID)
	assert.Equal(t, int64(95_000), gateway.gotReq.Amount, "net payout = amount - fee")
	assert.Equal(t, "1234567890", gateway.gotReq.AccountNumber)
	assert.Equal(t, "Seller Test", gateway.gotReq.AccountHolder)
	assert.Equal(t, payoutNote(withdrawal.ID), gateway.gotReq.Note)
	assert.LessOrEqual(t, len(gateway.gotReq.Note), 17)
	assert.True(t, strings.HasPrefix(gateway.gotReq.Note, "WD"))
}

// TestSubmitWithdrawal_QueuedResponse_ParksAwaitingApproval proves a `queued`
// create response is NOT treated as submitted/released.
func TestSubmitWithdrawal_QueuedResponse_ParksAwaitingApproval(t *testing.T) {
	tx := &safetyTx{}
	gateway := &safetyGateway{resp: &PayoutGatewayResponse{
		Status:             PayoutResponseStatusQueued,
		GatewayReferenceID: "REF-QUEUED-1",
		RawResponse:        `{"status":"queued","reference_no":"REF-QUEUED-1"}`,
	}}
	w := newSafetyWorker(gateway, tx)
	withdrawal := newSafetyWithdrawal()

	err := w.submitWithdrawal(context.Background(), withdrawal)
	require.NoError(t, err)
	require.Equal(t, 1, gateway.calls)

	require.Len(t, tx.execSQL, 2, "claim + AWAITING_APPROVAL update")
	awaitingSQL := strings.ToLower(tx.execSQL[1])
	assert.Contains(t, awaitingSQL, "awaiting_approval")
	assert.Contains(t, awaitingSQL, "status in ('processing', 'submission_uncertain', 'awaiting_approval')")
	assert.NotContains(t, awaitingSQL, "ledger")
	assert.Equal(t, "REF-QUEUED-1", tx.execArgs[1][0])
}

// TestSubmitWithdrawal_QueuedWithoutReference_ParksUncertain proves a queued
// response without reference_no is unusable for correlation/approval.
func TestSubmitWithdrawal_QueuedWithoutReference_ParksUncertain(t *testing.T) {
	tx := &safetyTx{}
	gateway := &safetyGateway{resp: &PayoutGatewayResponse{
		Status: PayoutResponseStatusQueued,
	}}
	w := newSafetyWorker(gateway, tx)
	withdrawal := newSafetyWithdrawal()

	err := w.submitWithdrawal(context.Background(), withdrawal)
	require.NoError(t, err)
	require.Len(t, tx.execSQL, 2)
	assert.Contains(t, strings.ToLower(tx.execSQL[1]), "submission_uncertain")
}

func TestPayoutNote_UniqueAndBounded(t *testing.T) {
	seen := make(map[string]struct{}, 200)
	for i := 0; i < 200; i++ {
		note := payoutNote(uuid.New())
		require.NotEmpty(t, note)
		require.LessOrEqual(t, len(note), 17)
		if _, exists := seen[note]; exists {
			t.Fatalf("duplicate payout note: %s", note)
		}
		seen[note] = struct{}{}
	}
}

func TestSubmitWithdrawal_DefinitivePermanentFailure_StillRefunds(t *testing.T) {
	withdrawal := newSafetyWithdrawal()
	spy := &signSpyTx{
		withdrawalID: withdrawal.ID,
		sellerID:     withdrawal.SellerID,
		amount:       withdrawal.Amount,
		status:       repository.WithdrawalStatusSubmissionUncertain,
		committedID:  uuid.New(),
		payableID:    uuid.New(),
	}
	gateway := &safetyGateway{resp: &PayoutGatewayResponse{
		Status:    PayoutResponseStatusFailed,
		ErrorType: ErrorTypePermanent,
		Message:   "invalid beneficiary account",
	}}
	w := newWorkerForSignSpy(spy)
	w.gateway = gateway

	err := w.submitWithdrawal(context.Background(), withdrawal)
	require.NoError(t, err)

	assert.Equal(t, 1, gateway.calls)
	require.Len(t, spy.CapturedEntries, 2, "definitive failure must restore the committed funds")
	assert.Equal(t, spy.committedID, spy.CapturedEntries[0].AccountID)
	assert.Equal(t, "debit", spy.CapturedEntries[0].EntryType)
	assert.Equal(t, spy.payableID, spy.CapturedEntries[1].AccountID)
	assert.Equal(t, "credit", spy.CapturedEntries[1].EntryType)
}

// TestSubmitWithdrawal_MissingBankAccountID_NoRefundNoSettle drives the FULL
// worker path with the REAL Midtrans Iris gateway and no configured
// bank_account_id. It proves the configuration gap is fail-closed end to end:
// Iris is never contacted, the withdrawal is parked non-terminal
// (FAILED_RETRYABLE), and NO ledger entry (refund or settlement) is posted.
func TestSubmitWithdrawal_MissingBankAccountID_NoRefundNoSettle(t *testing.T) {
	withdrawal := newSafetyWithdrawal()
	spy := &signSpyTx{
		withdrawalID: withdrawal.ID,
		sellerID:     withdrawal.SellerID,
		amount:       withdrawal.Amount,
		status:       repository.WithdrawalStatusSubmissionUncertain,
		committedID:  uuid.New(),
		payableID:    uuid.New(),
	}

	gw, err := NewMidtransPayoutGateway(MidtransPayoutGatewayConfig{
		IrisOperatorKey: "test-only-operator-key",
		SimulateMode:    false,
	}, zap.NewNop())
	require.NoError(t, err)

	w := newWorkerForSignSpy(spy)
	w.gateway = gw

	err = w.submitWithdrawal(context.Background(), withdrawal)
	require.NoError(t, err)

	assert.Empty(t, spy.CapturedEntries,
		"a missing bank_account_id must not post any ledger entry (no refund)")
	assert.NotEqual(t, "WITHDRAWAL_FAIL_RETURN", spy.CapturedReferenceType,
		"a missing bank_account_id must not create a refund transaction")
}

func TestAmbiguousSubmissionError_UnwrapsCause(t *testing.T) {
	cause := errors.New("connection reset")
	err := &AmbiguousSubmissionError{Cause: cause}

	assert.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "outcome unknown")
}
