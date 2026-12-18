package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type guardTestRow struct {
	status   entity.Status
	fullName string
}

func (r *guardTestRow) Scan(dest ...any) error {
	*dest[0].(*uuid.UUID) = uuid.New()
	*dest[1].(*uuid.UUID) = uuid.New()
	*dest[2].(*entity.Status) = r.status
	*dest[3].(*string) = r.fullName
	return nil
}

type guardTestTx struct {
	row   *guardTestRow
	execs []string
}

func (t *guardTestTx) QueryRow(context.Context, string, ...any) pgx.Row { return t.row }
func (t *guardTestTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}
func (t *guardTestTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	t.execs = append(t.execs, sql)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}
func (t *guardTestTx) Commit(context.Context) error   { return nil }
func (t *guardTestTx) Rollback(context.Context) error { return nil }

type guardTestDB struct {
	tx   *guardTestTx
	used bool
}

func (d *guardTestDB) WithTx(_ context.Context, fn func(tx db.Tx) error) error {
	d.used = true
	return fn(d.tx)
}

type guardEvidence bool

func (g guardEvidence) HasRequiredKYCEvidenceTx(context.Context, db.Tx, uuid.UUID) (bool, error) {
	return bool(g), nil
}

type guardNIK struct {
	fingerprint string
	bound       bool
	bindCalls   int
	markCalls   int
}

func (g *guardNIK) GetNIKStateTx(context.Context, db.Tx, uuid.UUID) (*entity.NIKState, error) {
	fp := g.fingerprint
	return &entity.NIKState{Fingerprint: &fp}, nil
}
func (g *guardNIK) BindNIKTx(context.Context, db.Tx, string, uuid.UUID, time.Time) (bool, error) {
	g.bindCalls++
	return g.bound, nil
}
func (g *guardNIK) MarkNIKVerifiedTx(context.Context, db.Tx, uuid.UUID, time.Time) error {
	g.markCalls++
	return nil
}

func newGuardService(db *guardTestDB, evidence bool, nik NIKApprovalGuard) *VerificationService {
	svc := NewVerificationService(db, repository.NewUserVerificationRepository(), nil, nil, verificationAllowAllAuthorizer{})
	svc.SetApprovalGuards(guardEvidence(evidence), nik)
	return svc
}

func TestApproveVerification_SelfApprovalForbiddenWithoutTx(t *testing.T) {
	db := &guardTestDB{tx: &guardTestTx{row: &guardTestRow{status: entity.StatusPendingReview, fullName: "Seller Test"}}}
	svc := newGuardService(db, true, &guardNIK{fingerprint: "fp", bound: true})
	userID := uuid.New()

	err := svc.ApproveVerification(context.Background(), userID, userID)
	var target *ErrSelfApprovalForbidden
	if !errors.As(err, &target) {
		t.Fatalf("want ErrSelfApprovalForbidden, got %v", err)
	}
	if db.used {
		t.Fatal("self-approval must be rejected before opening the transaction")
	}
}

func TestApproveVerification_GuardsRequired(t *testing.T) {
	db := &guardTestDB{tx: &guardTestTx{row: &guardTestRow{status: entity.StatusPendingReview, fullName: "Seller Test"}}}
	svc := NewVerificationService(db, repository.NewUserVerificationRepository(), nil, nil, verificationAllowAllAuthorizer{})

	err := svc.ApproveVerification(context.Background(), uuid.New(), uuid.New())
	var target *ErrKYCApprovalNotConfigured
	if !errors.As(err, &target) {
		t.Fatalf("want ErrKYCApprovalNotConfigured, got %v", err)
	}
}

func TestApproveVerification_EvidenceIncomplete(t *testing.T) {
	db := &guardTestDB{tx: &guardTestTx{row: &guardTestRow{status: entity.StatusPendingReview, fullName: "Seller Test"}}}
	nik := &guardNIK{fingerprint: "fp", bound: true}
	svc := newGuardService(db, false, nik)

	err := svc.ApproveVerification(context.Background(), uuid.New(), uuid.New())
	var target *ErrEvidenceIncomplete
	if !errors.As(err, &target) {
		t.Fatalf("want ErrEvidenceIncomplete, got %v", err)
	}
	if nik.bindCalls != 0 {
		t.Fatal("NIK must not be bound when evidence is incomplete")
	}
}

func TestApproveVerification_NIKRequired(t *testing.T) {
	db := &guardTestDB{tx: &guardTestTx{row: &guardTestRow{status: entity.StatusPendingReview, fullName: "Seller Test"}}}
	nik := &guardNIK{fingerprint: "", bound: true}
	svc := newGuardService(db, true, nik)

	err := svc.ApproveVerification(context.Background(), uuid.New(), uuid.New())
	var target *ErrNIKRequired
	if !errors.As(err, &target) {
		t.Fatalf("want ErrNIKRequired, got %v", err)
	}
}

func TestApproveVerification_DuplicateNIKRejected(t *testing.T) {
	db := &guardTestDB{tx: &guardTestTx{row: &guardTestRow{status: entity.StatusPendingReview, fullName: "Seller Test"}}}
	nik := &guardNIK{fingerprint: "fp", bound: false}
	svc := newGuardService(db, true, nik)

	err := svc.ApproveVerification(context.Background(), uuid.New(), uuid.New())
	var target *ErrNIKAlreadyVerified
	if !errors.As(err, &target) {
		t.Fatalf("want ErrNIKAlreadyVerified, got %v", err)
	}
	if nik.markCalls != 0 {
		t.Fatal("must not stamp verified when binding is owned by another identity")
	}
	if len(db.tx.execs) != 0 {
		t.Fatal("must not update the verification row when NIK binding fails")
	}
}

func TestApproveVerification_BindsNIKAndApproves(t *testing.T) {
	db := &guardTestDB{tx: &guardTestTx{row: &guardTestRow{status: entity.StatusPendingReview, fullName: "Seller Test"}}}
	nik := &guardNIK{fingerprint: "fp", bound: true}
	svc := newGuardService(db, true, nik)

	if err := svc.ApproveVerification(context.Background(), uuid.New(), uuid.New()); err != nil {
		t.Fatalf("ApproveVerification: %v", err)
	}
	if nik.bindCalls != 1 || nik.markCalls != 1 {
		t.Fatalf("bind=%d mark=%d, want 1/1", nik.bindCalls, nik.markCalls)
	}
	if len(db.tx.execs) == 0 {
		t.Fatal("expected verification UPDATE after successful guards")
	}
}
