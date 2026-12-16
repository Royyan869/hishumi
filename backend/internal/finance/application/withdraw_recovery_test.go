package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/capability"
	capentity "github.com/hishumi/backend/internal/platform/capability/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recoveryRow scans the 19-column FOR UPDATE projection used by
// WithdrawRepository.LockForUpdate.
type recoveryRow struct {
	w         repository.Withdrawal
	createdAt time.Time
	updatedAt time.Time
}

func (r *recoveryRow) Scan(dest ...any) error {
	*dest[0].(*uuid.UUID) = r.w.ID
	*dest[1].(*uuid.UUID) = r.w.SellerID
	*dest[2].(*int64) = r.w.Amount
	*dest[3].(*int64) = r.w.FeeAmount
	*dest[4].(*repository.WithdrawalStatus) = r.w.Status
	*dest[5].(*string) = r.w.IdempotencyKey
	*dest[6].(*string) = r.w.BankNameSnapshot
	*dest[7].(*string) = r.w.BankCodeSnapshot
	*dest[8].(*string) = r.w.AccountNumberSnapshot
	*dest[9].(*string) = r.w.AccountHolderSnapshot
	*dest[10].(*string) = r.w.ExternalReferenceID
	*dest[11].(*string) = r.w.GatewayReferenceNo
	*dest[12].(*string) = r.w.GatewayResponse
	*dest[13].(*string) = r.w.FailureReason
	*dest[14].(*int64) = r.w.SubmittedAt
	*dest[15].(*int64) = r.w.SettledAt
	*dest[16].(*int) = r.w.RetryCount
	*dest[17].(*time.Time) = r.createdAt
	*dest[18].(*time.Time) = r.updatedAt
	return nil
}

// recordingRecoveryAuthority counts canonical ledger restorations.
type recordingRecoveryAuthority struct {
	noopWithdrawalAuthority
	restoreCalls int
	restoreIDs   []uuid.UUID
}

func (a *recordingRecoveryAuthority) RecordWithdrawalRestore(
	_ context.Context, _ db.Tx, _ uuid.UUID, _, _ int64, withdrawalID uuid.UUID,
) error {
	a.restoreCalls++
	a.restoreIDs = append(a.restoreIDs, withdrawalID)
	return nil
}

type recoveryExecRecord struct {
	sql  string
	args []any
}

func adminCtxWithReview() context.Context {
	actor := &capentity.Actor{
		ID:           uuid.New(),
		Role:         "admin",
		Capabilities: []string{"finance.withdraw.review"},
	}
	return capability.WithActor(context.Background(), actor)
}

// buildRecoveryService wires a WithdrawService around a single fake withdrawal
// row. execTag controls the rows-affected returned by every UPDATE.
func buildRecoveryService(
	w repository.Withdrawal,
	authority withdrawalCanonicalAuthority,
	execTag pgconn.CommandTag,
) (*WithdrawService, *[]recoveryExecRecord) {
	execs := &[]recoveryExecRecord{}
	tx := &mockTx{
		QueryRowFunc: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &recoveryRow{w: w, createdAt: time.Unix(w.CreatedAt, 0), updatedAt: time.Unix(w.UpdatedAt, 0)}
		},
		ExecFunc: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			*execs = append(*execs, recoveryExecRecord{sql: sql, args: args})
			return execTag, nil
		},
	}
	mockedDB := &mockDB{
		WithTxFunc: func(_ context.Context, fn func(tx db.Tx) error) error {
			return fn(tx)
		},
	}
	svc := &WithdrawService{
		db:               mockedDB,
		withdrawRepo:     repository.NewWithdrawRepository(),
		adminAuditLogger: &mockAdminAuditLogger{},
	}
	svc.canonicalAuthority = authority
	return svc, execs
}

func baseWithdrawal(status repository.WithdrawalStatus) repository.Withdrawal {
	return repository.Withdrawal{
		ID:                  uuid.New(),
		SellerID:            uuid.New(),
		Amount:              100_000,
		FeeAmount:           5_000,
		Status:              status,
		RetryCount:          5,
		CreatedAt:           time.Now().Unix(),
		UpdatedAt:           time.Now().Unix(),
		ExternalReferenceID: "WD_ext_1",
	}
}

func TestRecoverWithdrawal_Refund_SubmissionUncertain_RejectedRequiresProviderVerification(t *testing.T) {
	authority := &recordingRecoveryAuthority{}
	svc, execs := buildRecoveryService(baseWithdrawal(repository.WithdrawalStatusSubmissionUncertain), authority, pgconn.NewCommandTag("UPDATE 1"))

	_, err := svc.RecoverWithdrawal(adminCtxWithReview(), uuid.New(), RecoverWithdrawalInput{
		WithdrawalID: uuid.New(),
		Action:       RecoveryActionRefund,
		Reason:       "attempt blind refund of ambiguous submission",
	})

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrRecoveryNotAllowed)
	assert.Equal(t, 0, authority.restoreCalls, "an ambiguous submission must never be refunded without provider verification")
	assert.Empty(t, *execs, "no status update may run for a rejected refund")
}

func TestRecoverWithdrawal_Refund_FailedRetryable_PostsRestore(t *testing.T) {
	w := baseWithdrawal(repository.WithdrawalStatusFailedRetryable)
	authority := &recordingRecoveryAuthority{}
	svc, _ := buildRecoveryService(w, authority, pgconn.NewCommandTag("UPDATE 1"))

	res, err := svc.RecoverWithdrawal(adminCtxWithReview(), uuid.New(), RecoverWithdrawalInput{
		WithdrawalID: w.ID,
		Action:       RecoveryActionRefund,
		Reason:       "gateway rejected; returning funds",
	})

	require.NoError(t, err)
	assert.Equal(t, repository.WithdrawalStatusFailed, res.ToStatus)
	assert.Equal(t, 1, authority.restoreCalls)
}

func TestRecoverWithdrawal_Refund_NotAllowedFromSubmitted(t *testing.T) {
	authority := &recordingRecoveryAuthority{}
	svc, _ := buildRecoveryService(baseWithdrawal(repository.WithdrawalStatusSubmitted), authority, pgconn.NewCommandTag("UPDATE 1"))

	_, err := svc.RecoverWithdrawal(adminCtxWithReview(), uuid.New(), RecoverWithdrawalInput{
		WithdrawalID: uuid.New(),
		Action:       RecoveryActionRefund,
		Reason:       "attempt refund of in-flight payout",
	})

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrRecoveryNotAllowed)
	assert.Equal(t, 0, authority.restoreCalls)
}

func TestRecoverWithdrawal_Retry_FailedRetryable_Requeues(t *testing.T) {
	w := baseWithdrawal(repository.WithdrawalStatusFailedRetryable)
	svc, execs := buildRecoveryService(w, &recordingRecoveryAuthority{}, pgconn.NewCommandTag("UPDATE 1"))

	res, err := svc.RecoverWithdrawal(adminCtxWithReview(), uuid.New(), RecoverWithdrawalInput{
		WithdrawalID: w.ID,
		Action:       RecoveryActionRetry,
		Reason:       "gateway was down; manual requeue",
	})

	require.NoError(t, err)
	assert.Equal(t, repository.WithdrawalStatusProcessing, res.ToStatus)
	assert.False(t, res.LedgerPosted)

	var sawReset, sawStatus bool
	for _, e := range *execs {
		if strings.Contains(e.sql, "retry_count = 0") {
			sawReset = true
		}
		if strings.Contains(e.sql, "SET status = $1") && len(e.args) > 1 {
			sawStatus = true
			assert.Equal(t, repository.WithdrawalStatusProcessing, e.args[0])
		}
	}
	assert.True(t, sawReset, "retry must reset the retry budget")
	assert.True(t, sawStatus, "retry must requeue the row to PROCESSING")
}

func TestRecoverWithdrawal_Retry_NotAllowedFromSubmissionUncertain(t *testing.T) {
	svc, _ := buildRecoveryService(baseWithdrawal(repository.WithdrawalStatusSubmissionUncertain), &recordingRecoveryAuthority{}, pgconn.NewCommandTag("UPDATE 1"))

	_, err := svc.RecoverWithdrawal(adminCtxWithReview(), uuid.New(), RecoverWithdrawalInput{
		WithdrawalID: uuid.New(),
		Action:       RecoveryActionRetry,
		Reason:       "unsafe requeue attempt",
	})

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrRecoveryNotAllowed, "ambiguous submissions must never be auto-requeued")
}

func TestRecoverWithdrawal_AttachReference_RequiresReference(t *testing.T) {
	svc, _ := buildRecoveryService(baseWithdrawal(repository.WithdrawalStatusSubmissionUncertain), &recordingRecoveryAuthority{}, pgconn.NewCommandTag("UPDATE 1"))

	_, err := svc.RecoverWithdrawal(adminCtxWithReview(), uuid.New(), RecoverWithdrawalInput{
		WithdrawalID: uuid.New(),
		Action:       RecoveryActionAttachReference,
		Reason:       "found reference in dashboard",
	})

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrRecoveryProviderReferenceRequired)
}

func TestRecoverWithdrawal_AttachReference_SubmissionUncertain(t *testing.T) {
	w := baseWithdrawal(repository.WithdrawalStatusSubmissionUncertain)
	w.GatewayReferenceNo = ""
	svc, execs := buildRecoveryService(w, &recordingRecoveryAuthority{}, pgconn.NewCommandTag("UPDATE 1"))

	res, err := svc.RecoverWithdrawal(adminCtxWithReview(), uuid.New(), RecoverWithdrawalInput{
		WithdrawalID:        w.ID,
		Action:              RecoveryActionAttachReference,
		Reason:              "reference found in Iris dashboard",
		ProviderReferenceNo: "IRIS-REF-123",
	})

	require.NoError(t, err)
	assert.Equal(t, repository.WithdrawalStatusSubmissionUncertain, res.ToStatus)
	assert.False(t, res.LedgerPosted)
	require.NotEmpty(t, *execs)
	assert.Contains(t, (*execs)[0].sql, "status = 'SUBMISSION_UNCERTAIN'")
	assert.Equal(t, "IRIS-REF-123", (*execs)[0].args[0])
}

func TestRecoverWithdrawal_InvalidAction(t *testing.T) {
	svc, _ := buildRecoveryService(baseWithdrawal(repository.WithdrawalStatusFailedRetryable), &recordingRecoveryAuthority{}, pgconn.NewCommandTag("UPDATE 1"))

	_, err := svc.RecoverWithdrawal(adminCtxWithReview(), uuid.New(), RecoverWithdrawalInput{
		WithdrawalID: uuid.New(),
		Action:       WithdrawalRecoveryAction("explode"),
		Reason:       "bad action",
	})

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrRecoveryInvalidAction)
}

func TestRecoverWithdrawal_ReasonRequired(t *testing.T) {
	svc, _ := buildRecoveryService(baseWithdrawal(repository.WithdrawalStatusFailedRetryable), &recordingRecoveryAuthority{}, pgconn.NewCommandTag("UPDATE 1"))

	_, err := svc.RecoverWithdrawal(adminCtxWithReview(), uuid.New(), RecoverWithdrawalInput{
		WithdrawalID: uuid.New(),
		Action:       RecoveryActionRetry,
		Reason:       "   ",
	})

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrRecoveryReasonRequired)
}

func TestRecoverWithdrawal_MissingCapability(t *testing.T) {
	svc, _ := buildRecoveryService(baseWithdrawal(repository.WithdrawalStatusFailedRetryable), &recordingRecoveryAuthority{}, pgconn.NewCommandTag("UPDATE 1"))

	_, err := svc.RecoverWithdrawal(context.Background(), uuid.New(), RecoverWithdrawalInput{
		WithdrawalID: uuid.New(),
		Action:       RecoveryActionRetry,
		Reason:       "no capability",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "forbidden")
}
