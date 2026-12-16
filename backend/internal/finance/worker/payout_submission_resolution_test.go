package worker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// ============================================================================
// FAKES
// ============================================================================

// resolutionWithdrawalRow scans the withdrawal projections used by
// GetByExternalReference / GetByGatewayReferenceNo (19 columns) and GetByID
// (21 columns, with username/farm_name).
//
// The 19-column projection (used by the canonical transition load) reports the
// pre-transition status; the 21-column GetByID projection (used by the
// post-transition reload) reports postStatus. This mirrors the real DB where
// the transition changes the persisted status.
type resolutionWithdrawalRow struct {
	w          repository.Withdrawal
	postStatus repository.WithdrawalStatus
}

func (r *resolutionWithdrawalRow) Scan(dest ...any) error {
	now := time.Now()
	setStr := func(i int, v string) { *dest[i].(*string) = v }

	if len(dest) == 24 {
		*dest[0].(*uuid.UUID) = r.w.ID
		*dest[1].(*uuid.UUID) = r.w.SellerID
		setStr(2, r.w.SellerUsername)
		setStr(3, r.w.SellerFarmName)
		setStr(4, r.w.SellerAvatar)
		*dest[5].(*int64) = r.w.Amount
		*dest[6].(*int64) = r.w.FeeAmount
		*dest[7].(*repository.WithdrawalStatus) = r.postStatus
		setStr(8, r.w.IdempotencyKey)
		setStr(9, r.w.BankNameSnapshot)
		setStr(10, r.w.BankCodeSnapshot)
		setStr(11, r.w.AccountNumberSnapshot)
		setStr(12, r.w.AccountHolderSnapshot)
		setStr(13, r.w.ExternalReferenceID)
		setStr(14, r.w.GatewayReferenceNo)
		setStr(15, r.w.GatewayResponse)
		setStr(16, r.w.FailureReason)
		*dest[17].(*int64) = r.w.SubmittedAt
		*dest[18].(*int64) = r.w.SettledAt
		*dest[19].(*int) = r.w.RetryCount
		*dest[20].(*time.Time) = now
		*dest[21].(*time.Time) = now
		setStr(22, r.w.SellerAccountStatus)
		*dest[23].(*bool) = r.w.SellerDeleted
		return nil
	}

	// 19-column projection (canonical transition load → pre-transition status).
	*dest[0].(*uuid.UUID) = r.w.ID
	*dest[1].(*uuid.UUID) = r.w.SellerID
	*dest[2].(*int64) = r.w.Amount
	*dest[3].(*int64) = r.w.FeeAmount
	*dest[4].(*repository.WithdrawalStatus) = r.w.Status
	setStr(5, r.w.IdempotencyKey)
	setStr(6, r.w.BankNameSnapshot)
	setStr(7, r.w.BankCodeSnapshot)
	setStr(8, r.w.AccountNumberSnapshot)
	setStr(9, r.w.AccountHolderSnapshot)
	setStr(10, r.w.ExternalReferenceID)
	setStr(11, r.w.GatewayReferenceNo)
	setStr(12, r.w.GatewayResponse)
	setStr(13, r.w.FailureReason)
	*dest[14].(*int64) = r.w.SubmittedAt
	*dest[15].(*int64) = r.w.SettledAt
	*dest[16].(*int) = r.w.RetryCount
	*dest[17].(*time.Time) = now
	*dest[18].(*time.Time) = now
	return nil
}

// resolutionTx is a fake db.Tx that serves the withdrawal projections and the
// ledger writes exercised by the canonical transition path.
type resolutionTx struct {
	w            repository.Withdrawal
	postStatus   repository.WithdrawalStatus
	fixedAcct    uuid.UUID
	execSQL      []string
	execArgs     [][]any
	capturedIdem string
}

func newResolutionTx(w repository.Withdrawal) *resolutionTx {
	return &resolutionTx{w: w, postStatus: w.Status, fixedAcct: uuid.New()}
}

func (s *resolutionTx) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "FROM withdrawals"):
		return &resolutionWithdrawalRow{w: s.w, postStatus: s.postStatus}
	case strings.Contains(sql, "SELECT account_type FROM financial_accounts WHERE id"):
		return &singleStringRow{val: "WITHDRAWAL_COMMITTED"}
	case strings.Contains(sql, "financial_accounts"):
		return &fspyUUIDRow{id: s.fixedAcct}
	case strings.Contains(sql, "idempotency_key"):
		if len(args) > 0 {
			if k, ok := args[0].(string); ok {
				s.capturedIdem = k
			}
		}
		return &fakeNoRow{}
	case strings.Contains(sql, "financial_transactions"):
		return &fspyUUIDRow{id: uuid.New()}
	default:
		return &fakeNoRow{}
	}
}

func (s *resolutionTx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "financial_accounts") && strings.Contains(sql, "FOR UPDATE") {
		return &fakeAccountRows{id: s.fixedAcct}, nil
	}
	return &fakeRows{}, nil
}

func (s *resolutionTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	s.execSQL = append(s.execSQL, sql)
	s.execArgs = append(s.execArgs, args)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (s *resolutionTx) Commit(context.Context) error   { return nil }
func (s *resolutionTx) Rollback(context.Context) error { return nil }

// resolutionGateway returns a configurable provider status/error. GetPayoutStatus
// counts calls; SubmitPayout must never be called.
type resolutionGateway struct {
	status *PayoutStatusCheck
	err    error
	calls  int
}

func (g *resolutionGateway) SubmitPayout(context.Context, PayoutGatewayRequest) (*PayoutGatewayResponse, error) {
	return nil, errors.New("resolution must never submit a payout")
}

func (g *resolutionGateway) GetPayoutStatus(context.Context, string) (*PayoutStatusCheck, error) {
	g.calls++
	return g.status, g.err
}

func newResolutionService(gateway PayoutGateway, tx db.Tx) *PayoutReconciliationService {
	return &PayoutReconciliationService{
		withdrawRepo:   repository.NewWithdrawRepository(),
		ledgerRepo:     &LedgerRepositoryWrapper{LedgerRepository: repository.NewLedgerRepository()},
		db:             &safetyTransactor{tx: tx},
		gateway:        gateway,
		webhookHandler: NewWebhookHandler(repository.NewWithdrawRepository(), repository.NewLedgerRepository(), nil, zap.NewNop()),
		log:            zap.NewNop(),
	}
}

func uncertainWithdrawal() repository.Withdrawal {
	return repository.Withdrawal{
		ID:                  uuid.New(),
		SellerID:            uuid.New(),
		Amount:              100_000,
		FeeAmount:           5_000,
		Status:              repository.WithdrawalStatusSubmissionUncertain,
		ExternalReferenceID: "WD_UNCERTAIN_001",
		GatewayReferenceNo:  "REF-UNCERTAIN-1",
		SubmittedAt:         time.Now().Unix(),
	}
}

func hasExecContaining(sqls []string, substr string) bool {
	for _, s := range sqls {
		if strings.Contains(s, substr) {
			return true
		}
	}
	return false
}

// hasStatusArg reports whether any Exec set the status column to want (MarkFailed
// passes the target status as a parameter, not a SQL literal).
func hasStatusArg(args [][]any, want repository.WithdrawalStatus) bool {
	for _, a := range args {
		if len(a) > 0 {
			if s, ok := a[0].(repository.WithdrawalStatus); ok && s == want {
				return true
			}
		}
	}
	return false
}

// ============================================================================
// TESTS
// ============================================================================

func TestResolveUncertainSubmission_ProviderCompleted_AppliesSettlement(t *testing.T) {
	w := uncertainWithdrawal()
	tx := newResolutionTx(w)
	tx.postStatus = repository.WithdrawalStatusSettled
	gateway := &resolutionGateway{status: &PayoutStatusCheck{Status: string("completed")}}
	svc := newResolutionService(gateway, tx)

	res, err := svc.ResolveUncertainSubmission(context.Background(), &w)
	require.NoError(t, err)

	assert.Equal(t, 1, gateway.calls)
	assert.Equal(t, SubmissionResolutionSettled, res.Resolution)
	assert.Equal(t, repository.WithdrawalStatusSettled, res.LocalStatus)
	assert.Equal(t, "withdraw_settle_"+w.ID.String(), tx.capturedIdem, "success must post the canonical settlement ledger")
	assert.True(t, hasExecContaining(tx.execSQL, "SET status = 'SETTLED'"), "row must be marked SETTLED")
}

func TestResolveUncertainSubmission_ProviderQueued_AdvancesAwaitingApproval(t *testing.T) {
	w := uncertainWithdrawal()
	tx := newResolutionTx(w)
	tx.postStatus = repository.WithdrawalStatusAwaitingApproval
	gateway := &resolutionGateway{status: &PayoutStatusCheck{Status: string("queued")}}
	svc := newResolutionService(gateway, tx)

	res, err := svc.ResolveUncertainSubmission(context.Background(), &w)
	require.NoError(t, err)

	assert.Equal(t, SubmissionResolutionActive, res.Resolution)
	assert.Equal(t, repository.WithdrawalStatusAwaitingApproval, res.LocalStatus)
	assert.True(t, hasExecContaining(tx.execSQL, "status = 'AWAITING_APPROVAL'"))
	assert.Empty(t, tx.capturedIdem, "an active payout must not post any ledger movement")
}

func TestResolveUncertainSubmission_ProviderProcessed_AdvancesSettling(t *testing.T) {
	w := uncertainWithdrawal()
	tx := newResolutionTx(w)
	tx.postStatus = repository.WithdrawalStatusSettling
	gateway := &resolutionGateway{status: &PayoutStatusCheck{Status: string("processed")}}
	svc := newResolutionService(gateway, tx)

	res, err := svc.ResolveUncertainSubmission(context.Background(), &w)
	require.NoError(t, err)

	assert.Equal(t, SubmissionResolutionActive, res.Resolution)
	assert.Equal(t, repository.WithdrawalStatusSettling, res.LocalStatus)
	assert.True(t, hasExecContaining(tx.execSQL, "status = 'SETTLING'"))
}

func TestResolveUncertainSubmission_ProviderFailed_ReturnsFunds(t *testing.T) {
	w := uncertainWithdrawal()
	tx := newResolutionTx(w)
	tx.postStatus = repository.WithdrawalStatusFailedFinal
	gateway := &resolutionGateway{status: &PayoutStatusCheck{Status: string("failed")}}
	svc := newResolutionService(gateway, tx)

	res, err := svc.ResolveUncertainSubmission(context.Background(), &w)
	require.NoError(t, err)

	assert.Equal(t, SubmissionResolutionFailed, res.Resolution)
	assert.Equal(t, repository.WithdrawalStatusFailedFinal, res.LocalStatus)
	assert.Equal(t, "withdrawal_gateway_restore_"+w.ID.String(), tx.capturedIdem, "failure must post the canonical restoration ledger")
	assert.True(t, hasStatusArg(tx.execArgs, repository.WithdrawalStatusFailedFinal), "row must be marked FAILED_FINAL")
}

func TestResolveUncertainSubmission_ProviderUnknown_NoTransition(t *testing.T) {
	w := uncertainWithdrawal()
	tx := newResolutionTx(w)
	gateway := &resolutionGateway{status: &PayoutStatusCheck{Status: string("mystery")}}
	svc := newResolutionService(gateway, tx)

	res, err := svc.ResolveUncertainSubmission(context.Background(), &w)
	require.NoError(t, err)

	assert.Equal(t, SubmissionResolutionUnknown, res.Resolution)
	assert.Equal(t, repository.WithdrawalStatusSubmissionUncertain, res.LocalStatus, "unknown status must leave the row non-final")
	assert.Empty(t, tx.execSQL, "unknown status must apply no transition")
	assert.Empty(t, tx.capturedIdem, "unknown status must post no ledger")
}

func TestResolveUncertainSubmission_QueryError_NoTransition(t *testing.T) {
	w := uncertainWithdrawal()
	tx := newResolutionTx(w)
	gateway := &resolutionGateway{err: errors.New("provider unreachable")}
	svc := newResolutionService(gateway, tx)

	_, err := svc.ResolveUncertainSubmission(context.Background(), &w)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "query provider status")

	assert.Empty(t, tx.execSQL, "a query failure must not apply any transition")
	assert.Empty(t, tx.capturedIdem, "a query failure must post no ledger")
}

func TestResolveUncertainSubmission_MissingReference_NoQuery(t *testing.T) {
	w := uncertainWithdrawal()
	w.GatewayReferenceNo = ""
	tx := newResolutionTx(w)
	gateway := &resolutionGateway{status: &PayoutStatusCheck{Status: string("failed")}}
	svc := newResolutionService(gateway, tx)

	_, err := svc.ResolveUncertainSubmission(context.Background(), &w)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrSubmissionResolutionMissingReference)
	assert.Equal(t, 0, gateway.calls, "a payout without a reference must never be queried")
}

func TestResolveUncertainSubmission_WrongStatus_Rejected(t *testing.T) {
	w := uncertainWithdrawal()
	w.Status = repository.WithdrawalStatusSubmitted
	tx := newResolutionTx(w)
	gateway := &resolutionGateway{status: &PayoutStatusCheck{Status: string("failed")}}
	svc := newResolutionService(gateway, tx)

	_, err := svc.ResolveUncertainSubmission(context.Background(), &w)
	require.Error(t, err)
	assert.Equal(t, 0, gateway.calls, "only SUBMISSION_UNCERTAIN may be verified")
	assert.Empty(t, tx.execSQL)
}
