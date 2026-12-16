package application

// Proof that document rows are evidence only and that resubmission is decided
// solely by the user lifecycle authority:
//
//   - needs_resubmission → submit succeeds (no stale per-document guard);
//   - approved / pending_review → submit fails at the lifecycle state machine;
//   - submission never reads a stored document status.

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
)

type docLifecycleExec struct {
	sql  string
	args []any
}

type docLifecycleTx struct {
	status  entity.Status
	execs   []docLifecycleExec
	queries []string
}

func (t *docLifecycleTx) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return &docLifecycleRow{status: t.status}
}

func (t *docLifecycleTx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	t.queries = append(t.queries, sql)
	return nil, nil
}

func (t *docLifecycleTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	t.execs = append(t.execs, docLifecycleExec{sql: sql, args: args})
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (t *docLifecycleTx) Commit(context.Context) error   { return nil }
func (t *docLifecycleTx) Rollback(context.Context) error { return nil }

type docLifecycleRow struct {
	status entity.Status
}

// Scan fills the 10-column UserVerification scan shape.
func (r *docLifecycleRow) Scan(dest ...any) error {
	*dest[0].(*uuid.UUID) = uuid.New()
	*dest[1].(*uuid.UUID) = uuid.New()
	*dest[2].(*entity.Status) = r.status
	*dest[7].(*any) = []uuid.UUID{}
	return nil
}

type docLifecycleDB struct {
	tx *docLifecycleTx
}

func (d *docLifecycleDB) WithTx(_ context.Context, fn func(tx db.Tx) error) error {
	return fn(d.tx)
}

func newDocLifecycleService(t *testing.T, tx *docLifecycleTx) *VerificationDocumentService {
	t.Helper()
	svc := NewVerificationDocumentService(
		&docLifecycleDB{tx: tx},
		repository.NewVerificationDocumentRepository(),
		repository.NewUserVerificationRepository(),
		nil, // outbox — nil-safe
	)
	svc.SetNIKProtection(testNIKCipher(t), nil)
	return svc
}

func validKYCKeys(userID uuid.UUID) (string, string) {
	return "kyc/" + userID.String() + "/identity_ktp/ktp.jpg",
		"kyc/" + userID.String() + "/identity_selfie/selfie.jpg"
}

func TestSubmitKYCDocuments_ResubmissionFromNeedsResubmission_Succeeds(t *testing.T) {
	userID := uuid.New()
	tx := &docLifecycleTx{status: entity.StatusNeedsResubmission}
	svc := newDocLifecycleService(t, tx)
	ktp, selfie := validKYCKeys(userID)

	if err := svc.SubmitKYCDocuments(
		context.Background(), userID, "Test Name", "1234567890123456", ktp, selfie,
	); err != nil {
		t.Fatalf("resubmission from needs_resubmission must succeed, got: %v", err)
	}

	var inserts, updates, nikUpdates int
	var submittedStatus entity.Status
	for _, e := range tx.execs {
		trimmed := strings.TrimSpace(e.sql)
		switch {
		case strings.HasPrefix(trimmed, "INSERT INTO verification_documents"):
			inserts++
		case strings.HasPrefix(trimmed, "UPDATE user_verifications") && strings.Contains(trimmed, "SET status = $1"):
			updates++
			submittedStatus = e.args[0].(entity.Status)
		case strings.HasPrefix(trimmed, "UPDATE user_verifications") && strings.Contains(trimmed, "national_id_ciphertext"):
			nikUpdates++
		}
	}

	if inserts != 2 {
		t.Errorf("expected 2 evidence INSERTs (KTP + selfie), got %d", inserts)
	}
	if updates != 1 {
		t.Errorf("expected 1 lifecycle UPDATE, got %d", updates)
	}
	if nikUpdates != 1 {
		t.Errorf("expected 1 NIK UPDATE, got %d", nikUpdates)
	}
	if submittedStatus != entity.StatusPendingReview {
		t.Errorf("lifecycle status = %s, want pending_review", submittedStatus)
	}

	// Negative proof: the removed document-level duplicate guard must not read
	// verification_documents before submitting.
	for _, q := range tx.queries {
		if strings.Contains(q, "verification_documents") {
			t.Errorf("submission must not read document review state, got query: %s", q)
		}
	}
}

func TestSubmitKYCDocuments_ApprovedLifecycle_RejectedWithoutDocumentWrites(t *testing.T) {
	userID := uuid.New()
	tx := &docLifecycleTx{status: entity.StatusApproved}
	svc := newDocLifecycleService(t, tx)
	ktp, selfie := validKYCKeys(userID)

	err := svc.SubmitKYCDocuments(
		context.Background(), userID, "Test Name", "1234567890123456", ktp, selfie,
	)
	if err == nil {
		t.Fatal("approved lifecycle must reject a new submission")
	}

	for _, e := range tx.execs {
		if strings.HasPrefix(strings.TrimSpace(e.sql), "INSERT INTO verification_documents") {
			t.Fatal("no document row may be written when the lifecycle rejects submission")
		}
	}
}
