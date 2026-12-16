package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAttachProviderReference_SQLShape verifies the operator recovery method
// only touches SUBMISSION_UNCERTAIN rows and records the supplied reference.
func TestAttachProviderReference_SQLShape(t *testing.T) {
	repo := NewWithdrawRepository()
	tx := newExecCapture(1)

	rows, err := repo.AttachProviderReference(context.Background(), tx, uuid.New(), "IRIS-REF-9", `{"status":"queued"}`)
	require.NoError(t, err)
	assert.Equal(t, int64(1), rows)
	assert.Contains(t, tx.capturedSQL, "gateway_reference_no = $1")
	assert.Contains(t, tx.capturedSQL, "status = 'SUBMISSION_UNCERTAIN'",
		"only ambiguous submissions may receive a late provider reference")
	assert.Equal(t, "IRIS-REF-9", tx.capturedArgs[0])
}

// TestAttachProviderReference_NoRowsPropagates verifies a 0-row update (the
// status guard excluded the row) is surfaced to the caller so it can report a
// concurrent status change instead of silently succeeding.
func TestAttachProviderReference_NoRowsPropagates(t *testing.T) {
	repo := NewWithdrawRepository()
	tx := newExecCapture(0)

	rows, err := repo.AttachProviderReference(context.Background(), tx, uuid.New(), "IRIS-REF-9", "")
	require.NoError(t, err)
	assert.Equal(t, int64(0), rows)
}
