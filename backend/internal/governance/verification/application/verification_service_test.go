package application_test

// CONTRACT UNIT — VerificationService behaviour against the CANONICAL
// concrete UserVerificationRepository, driven through a SQL-level mock
// db.Tx (the same pattern as the sibling package's
// verification_outbox_atomicity_test.go). The service hard-binds the
// concrete repository, so scenario control lives in the mock row/Exec
// layer — never in a fabricated repository interface. Assertion depth is
// preserved by capturing the exact persistence writes (INSERT/UPDATE
// arguments) the service performed.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hishumi/backend/internal/governance/verification/application"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	verificationrepo "github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/capability"
	"github.com/hishumi/backend/pkg/db"
)

// ---------------------------------------------------------------------------
// SQL-level mock tx: SELECT rows answer from the scenario record; Exec calls
// are recorded so tests can assert the exact persistence writes.
// ---------------------------------------------------------------------------

type recordedExec struct {
	sql  string
	args []any
}

type verificationServiceTx struct {
	record *entity.UserVerification // nil → pgx.ErrNoRows on every SELECT
	execs  []recordedExec
}

func (t *verificationServiceTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	t.execs = append(t.execs, recordedExec{sql: sql, args: args})
	// RowsAffected=1 so repository.Update's not-found guard passes.
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (t *verificationServiceTx) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	return nil, nil
}

func (t *verificationServiceTx) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	if t.record == nil {
		return verificationNoRowsRow{}
	}
	return &verificationScanRow{rec: t.record}
}

func (t *verificationServiceTx) Commit(context.Context) error   { return nil }
func (t *verificationServiceTx) Rollback(context.Context) error { return nil }

// singleUpdate returns the args of the ONE user_verifications UPDATE the
// service executed (repo.Update arg order: status, full_name, submitted_at,
// reviewed_at, reviewed_by, reason, updated_at, id).
func (t *verificationServiceTx) singleUpdate(t2 *testing.T) []any {
	t2.Helper()
	var updates []recordedExec
	for _, e := range t.execs {
		if strings.HasPrefix(strings.TrimSpace(e.sql), "UPDATE user_verifications") {
			updates = append(updates, e)
		}
	}
	if len(updates) != 1 {
		t2.Fatalf("expected exactly 1 user_verifications UPDATE, got %d (execs=%d)", len(updates), len(t.execs))
	}
	return updates[0].args
}

// singleInsert returns the args of the ONE user_verifications INSERT the
// service executed (repo.Create arg order: id, user_id, status, ...).
func (t *verificationServiceTx) singleInsert(t2 *testing.T) []recordedExec {
	t2.Helper()
	var inserts []recordedExec
	for _, e := range t.execs {
		if strings.HasPrefix(strings.TrimSpace(e.sql), "INSERT INTO user_verifications") {
			inserts = append(inserts, e)
		}
	}
	if len(inserts) != 1 {
		t2.Fatalf("expected exactly 1 user_verifications INSERT, got %d (execs=%d)", len(inserts), len(t.execs))
	}
	return inserts
}

type verificationNoRowsRow struct{}

func (verificationNoRowsRow) Scan(...any) error { return pgx.ErrNoRows }

// verificationScanRow fills the canonical 10-column scan shape of
// GetByUserID / GetForUpdate from the scenario record.
type verificationScanRow struct{ rec *entity.UserVerification }

func (r *verificationScanRow) Scan(dest ...any) error {
	if len(dest) != 10 {
		return errors.New("verification scan: expected 10 destinations")
	}
	rec := r.rec
	*dest[0].(*uuid.UUID) = rec.ID
	*dest[1].(*uuid.UUID) = rec.UserID
	*dest[2].(*entity.Status) = rec.Status
	*dest[3].(*string) = rec.FullName
	*dest[4].(**time.Time) = rec.SubmittedAt
	*dest[5].(**time.Time) = rec.ReviewedAt
	*dest[6].(**uuid.UUID) = rec.ReviewedBy
	*dest[7].(**string) = rec.Reason
	*dest[8].(*time.Time) = rec.CreatedAt
	*dest[9].(*time.Time) = rec.UpdatedAt
	return nil
}

// verificationServiceTransactor hands the SAME scenario tx to every WithTx.
type verificationServiceTransactor struct {
	tx *verificationServiceTx
}

func (m *verificationServiceTransactor) WithTx(_ context.Context, fn func(db.Tx) error) error {
	return fn(m.tx)
}

type allowAllAuthorizer struct{}

func (allowAllAuthorizer) HasCapability(context.Context, uuid.UUID, capability.Capability) (bool, error) {
	return true, nil
}

func newVerificationServiceForTest(tx *verificationServiceTx) *application.VerificationService {
	svc := application.NewVerificationService(
		&verificationServiceTransactor{tx: tx},
		verificationrepo.NewUserVerificationRepository(),
		nil, // auditLogger — nil-safe in writeAuditTx
		nil, // outboxRepo — nil-safe in emitEventTx
		&allowAllAuthorizer{},
	)
	svc.SetApprovalGuards(testEvidenceChecker{ok: true}, defaultTestNIKGuard())
	return svc
}

// ---------------------------------------------------------------------------

func TestVerificationService_IsUserVerified(t *testing.T) {
	t.Run("returns false when record not found", func(t *testing.T) {
		tx := &verificationServiceTx{}
		service := newVerificationServiceForTest(tx)

		verified, err := service.IsUserVerified(context.Background(), uuid.New())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if verified {
			t.Error("expected verified to be false when record not found")
		}
	})

	t.Run("returns false when status is not_submitted", func(t *testing.T) {
		userID := uuid.New()
		tx := &verificationServiceTx{record: entity.NewUserVerification(userID)}
		service := newVerificationServiceForTest(tx)

		verified, err := service.IsUserVerified(context.Background(), userID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if verified {
			t.Error("expected verified to be false for not_submitted user")
		}
	})

	t.Run("returns false when status is pending_review", func(t *testing.T) {
		userID := uuid.New()
		v := entity.NewUserVerification(userID)
		_ = v.Submit()
		tx := &verificationServiceTx{record: v}
		service := newVerificationServiceForTest(tx)

		verified, err := service.IsUserVerified(context.Background(), userID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if verified {
			t.Error("expected verified to be false for pending_review user")
		}
	})

	t.Run("returns false when status is rejected", func(t *testing.T) {
		userID := uuid.New()
		v := entity.NewUserVerification(userID)
		_ = v.Submit()
		_ = v.Reject(uuid.New(), "invalid")
		tx := &verificationServiceTx{record: v}
		service := newVerificationServiceForTest(tx)

		verified, err := service.IsUserVerified(context.Background(), userID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if verified {
			t.Error("expected verified to be false for rejected user")
		}
	})

	t.Run("returns true when status is approved", func(t *testing.T) {
		userID := uuid.New()
		v := entity.NewUserVerification(userID)
		_ = v.Submit()
		_ = v.Approve(uuid.New())
		tx := &verificationServiceTx{record: v}
		service := newVerificationServiceForTest(tx)

		verified, err := service.IsUserVerified(context.Background(), userID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !verified {
			t.Error("expected verified to be true for approved user")
		}
	})
}

func TestVerificationService_ApproveVerification(t *testing.T) {
	t.Run("approves pending_review verification", func(t *testing.T) {
		userID := uuid.New()
		adminID := uuid.New()
		v := entity.NewUserVerification(userID)
		v.FullName = "Seller Test"
		_ = v.Submit()
		tx := &verificationServiceTx{record: v}
		service := newVerificationServiceForTest(tx)

		err := service.ApproveVerification(context.Background(), userID, adminID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		args := tx.singleUpdate(t)
		if status := args[0].(entity.Status); status != entity.StatusApproved {
			t.Errorf("expected UPDATE status %s, got %s", entity.StatusApproved, status)
		}
		reviewedBy := args[4].(*uuid.UUID)
		if reviewedBy == nil || *reviewedBy != adminID {
			t.Errorf("expected reviewed_by %s, got %v", adminID, reviewedBy)
		}
	})

	t.Run("returns error when record not found", func(t *testing.T) {
		tx := &verificationServiceTx{}
		service := newVerificationServiceForTest(tx)

		err := service.ApproveVerification(context.Background(), uuid.New(), uuid.New())
		if err == nil {
			t.Error("expected error when record not found")
		}
	})

	t.Run("returns error when status is not pending_review", func(t *testing.T) {
		userID := uuid.New()
		tx := &verificationServiceTx{record: entity.NewUserVerification(userID)} // not_submitted
		service := newVerificationServiceForTest(tx)

		err := service.ApproveVerification(context.Background(), userID, uuid.New())
		if err == nil {
			t.Error("expected error when status is not pending_review")
		}
	})
}

func TestVerificationService_RejectVerification(t *testing.T) {
	t.Run("rejects pending_review verification", func(t *testing.T) {
		userID := uuid.New()
		adminID := uuid.New()
		reason := "document unclear"
		v := entity.NewUserVerification(userID)
		_ = v.Submit()
		tx := &verificationServiceTx{record: v}
		service := newVerificationServiceForTest(tx)

		err := service.RejectVerification(context.Background(), userID, adminID, reason)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		args := tx.singleUpdate(t)
		if status := args[0].(entity.Status); status != entity.StatusRejected {
			t.Errorf("expected UPDATE status %s, got %s", entity.StatusRejected, status)
		}
		gotReason := args[5].(*string)
		if gotReason == nil || *gotReason != reason {
			t.Errorf("expected rejection reason %q, got %v", reason, gotReason)
		}
	})

	t.Run("returns error when record not found", func(t *testing.T) {
		tx := &verificationServiceTx{}
		service := newVerificationServiceForTest(tx)

		err := service.RejectVerification(context.Background(), uuid.New(), uuid.New(), "test")
		if err == nil {
			t.Error("expected error when record not found")
		}
	})
}

func TestVerificationService_GetStatus(t *testing.T) {
	t.Run("returns not_submitted when record not found", func(t *testing.T) {
		tx := &verificationServiceTx{}
		service := newVerificationServiceForTest(tx)

		status, err := service.GetStatus(context.Background(), uuid.New())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if status != entity.StatusNotSubmitted {
			t.Errorf("expected status %s, got %s", entity.StatusNotSubmitted, status)
		}
	})

	t.Run("returns actual status when record exists", func(t *testing.T) {
		userID := uuid.New()
		v := entity.NewUserVerification(userID)
		_ = v.Submit()
		tx := &verificationServiceTx{record: v}
		service := newVerificationServiceForTest(tx)

		status, err := service.GetStatus(context.Background(), userID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if status != entity.StatusPendingReview {
			t.Errorf("expected status %s, got %s", entity.StatusPendingReview, status)
		}
	})
}
