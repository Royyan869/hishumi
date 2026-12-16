package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type awaitingExecCapture struct {
	TestDbTx
	sql  string
	args []any
}

func (e *awaitingExecCapture) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	e.sql = sql
	e.args = args
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func TestMarkAwaitingApproval_SQLShape(t *testing.T) {
	tx := &awaitingExecCapture{}
	repo := NewWithdrawRepository()
	ref := "REF-1"

	rows, err := repo.MarkAwaitingApproval(context.Background(), tx, uuid.New(), ref, `{"status":"queued"}`)
	require.NoError(t, err)
	assert.Equal(t, int64(1), rows)
	assert.Contains(t, tx.sql, "status = 'AWAITING_APPROVAL'")
	assert.Contains(t, tx.sql, "status IN ('PROCESSING', 'SUBMISSION_UNCERTAIN', 'AWAITING_APPROVAL')")
	assert.Equal(t, ref, tx.args[0])
}

func TestMarkApprovedAtProvider_SQLShape(t *testing.T) {
	tx := &awaitingExecCapture{}
	repo := NewWithdrawRepository()
	ref := "REF-1"

	rows, err := repo.MarkApprovedAtProvider(context.Background(), tx, uuid.New(), ref, `{"status":"approved"}`)
	require.NoError(t, err)
	assert.Equal(t, int64(1), rows)
	assert.Contains(t, tx.sql, "status = 'SUBMITTED'")
	assert.Contains(t, tx.sql, "status IN ('PROCESSING', 'SUBMISSION_UNCERTAIN', 'AWAITING_APPROVAL')")
	assert.Equal(t, ref, tx.args[0])
}

func TestGetByGatewayReferenceNo_QueriesReferenceNo(t *testing.T) {
	var capturedSQL string
	tx := &TestDbTx{
		QueryRowFunc: func(_ context.Context, sql string, _ ...any) pgx.Row {
			capturedSQL = sql
			return &mockRow{err: errors.New("not found in SQL-shape test")}
		},
	}

	_, err := NewWithdrawRepository().GetByGatewayReferenceNo(context.Background(), tx, "REF-1")
	require.Error(t, err)
	assert.Contains(t, capturedSQL, "gateway_reference_no = $1",
		"Iris notifications must be correlated by gateway_reference_no")
}

func TestGetReconciliationCandidates_IncludesAwaitingApproval(t *testing.T) {
	var capturedSQL string
	tx := &TestDbTx{
		QueryFunc: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
			capturedSQL = sql
			return &mockRows{}, nil
		},
	}

	_, err := NewWithdrawRepository().GetReconciliationCandidates(context.Background(), tx, 100, 10)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "AWAITING_APPROVAL")
	assert.Contains(t, capturedSQL, "SUBMISSION_UNCERTAIN")
	assert.Contains(t, capturedSQL, "gateway_reference_no != ''")
}

func TestGetActiveBySellerID_IncludesAwaitingApproval(t *testing.T) {
	var capturedSQL string
	tx := &TestDbTx{
		QueryRowFunc: func(_ context.Context, sql string, _ ...any) pgx.Row {
			capturedSQL = sql
			return &mockRow{err: errors.New("no rows")}
		},
	}

	_, _ = NewWithdrawRepository().GetActiveBySellerID(context.Background(), tx, uuid.New())
	assert.True(t, strings.Contains(capturedSQL, "AWAITING_APPROVAL"))
}
