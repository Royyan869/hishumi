package application

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/capability"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ---------------------------------------------------------------------------
// OUTBOX ATOMICITY — emitEventTx failure must roll back the transaction
// ---------------------------------------------------------------------------
//
// Regression guard for Batch 5 fix: verification lifecycle events are
// STRICT_EVENT_ATOMIC. If InsertEvent fails, the entire transaction fails
// and the status flip does not commit.

type verificationMockDB struct {
	txFactory func() db.Tx
}

func (m *verificationMockDB) WithTx(ctx context.Context, fn func(tx db.Tx) error) error {
	return fn(m.txFactory())
}

// verificationOutboxFailTx is a mock tx that succeeds for all SQL except
// INSERT INTO outbox, which returns a simulated failure.
type verificationOutboxFailTx struct {
	outboxInsertCalled bool
	updateCalled       bool
}

func (t *verificationOutboxFailTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	// GetForUpdate — return a pending verification
	return &verificationMockRow{}
}

func (t *verificationOutboxFailTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return nil, nil
}

func (t *verificationOutboxFailTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "INSERT INTO outbox") {
		t.outboxInsertCalled = true
		return pgconn.CommandTag{}, fmt.Errorf("simulated outbox write failure")
	}
	if strings.Contains(sql, "UPDATE") || strings.Contains(sql, "INSERT") {
		t.updateCalled = true
	}
	return pgconn.NewCommandTag("1"), nil
}

func (t *verificationOutboxFailTx) Commit(ctx context.Context) error   { return nil }
func (t *verificationOutboxFailTx) Rollback(ctx context.Context) error { return nil }

// verificationMockRow returns a pending-review UserVerification with
// the 9-column scan shape used by UserVerificationRepository.GetForUpdate.
type verificationMockRow struct{}

func (r *verificationMockRow) Scan(dest ...any) error {
	// 9 columns: id, user_id, status, submitted_at, reviewed_at, reviewed_by, reason, created_at, updated_at
	for i, d := range dest {
		switch i {
		case 0: // id
			*d.(*uuid.UUID) = uuid.New()
		case 1: // user_id
			*d.(*uuid.UUID) = uuid.New()
		case 2: // status
			*d.(*entity.Status) = entity.StatusPendingReview
		case 3: // full_name
			*d.(*string) = "Budi Santoso"
		}
		// Remaining fields stay zero-valued (nil pointers / zero times)
	}
	return nil
}

type verificationMockAuditLogger struct{}

var _ audit.AdminAuditLogger = (*verificationMockAuditLogger)(nil)

func (m *verificationMockAuditLogger) Log(ctx context.Context, actorID uuid.UUID, actionType string, targetType string, targetID uuid.UUID, metadata map[string]interface{}) error {
	return nil
}

func (m *verificationMockAuditLogger) LogSafe(ctx context.Context, actorID uuid.UUID, actionType string, targetType string, targetID uuid.UUID, metadata map[string]interface{}) {
}

func (m *verificationMockAuditLogger) LogTx(ctx context.Context, tx db.Tx, actorID uuid.UUID, actionType string, targetType string, targetID uuid.UUID, metadata map[string]interface{}) error {
	return nil
}

type verificationAllowAllAuthorizer struct{}

func (verificationAllowAllAuthorizer) HasCapability(_ context.Context, _ uuid.UUID, _ capability.Capability) (bool, error) {
	return true, nil
}

// ---------------------------------------------------------------------------
// LIFECYCLE-LEVEL OUTBOX ATOMICITY — ApproveVerification (Batch 5 regression)
// ---------------------------------------------------------------------------

func TestApproveVerification_OutboxFailure_RollsBackTransaction(t *testing.T) {
	spy := &verificationOutboxFailTx{}

	svc := NewVerificationService(
		&verificationMockDB{txFactory: func() db.Tx { return spy }},
		repository.NewUserVerificationRepository(),
		&verificationMockAuditLogger{},
		outboxrepo.NewOutboxRepository(nil),
		verificationAllowAllAuthorizer{},
	)
	svc.SetApprovalGuards(alwaysEvidence{}, &stubNIKApproval{fingerprint: "outbox-test", bound: true})

	err := svc.ApproveVerification(context.Background(), uuid.New(), uuid.New())

	if err == nil {
		t.Fatal("ApproveVerification must return error when outbox insert fails (STRICT_EVENT_ATOMIC)")
	}
	if !spy.outboxInsertCalled {
		t.Fatal("outbox insert was never attempted — test wiring error")
	}
	if !strings.Contains(err.Error(), "outbox seller.verification.approved") {
		t.Errorf("error should reference outbox event type, got: %v", err)
	}
}
