//go:build integration

package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func approvalTestUser(t *testing.T, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, role)
		VALUES ($1, $2, $3, 'active', 'user')
	`, id, "fb-"+id.String(), id.String()+"@example.test")
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

func approvalPendingUser(t *testing.T, tdb *testdb.TestDB, repo *repository.UserVerificationRepository, fingerprint string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	userID := approvalTestUser(t, tdb)
	if _, err := tdb.Pool().Exec(ctx, `
		INSERT INTO user_verifications (id, user_id, status, full_name)
		VALUES ($1, $2, 'pending_review', 'Budi Santoso')
	`, uuid.New(), userID); err != nil {
		t.Fatalf("insert pending verification: %v", err)
	}
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return repo.SetPendingNIKTx(
			ctx, tx, userID,
			[]byte("ciphertext"), []byte("123456789012"),
			fingerprint, "3456", time.Now(),
		)
	}); err != nil {
		t.Fatalf("SetPendingNIKTx: %v", err)
	}
	for _, docType := range []string{"identity_ktp", "identity_selfie"} {
		if _, err := tdb.Pool().Exec(ctx, `
			INSERT INTO verification_documents (id, user_id, document_type, document_name, storage_key)
			VALUES ($1, $2, $3, $4, $5)
		`, uuid.New(), userID, docType, docType+"_test",
			"kyc/"+userID.String()+"/"+docType+"/test.jpg"); err != nil {
			t.Fatalf("insert %s: %v", docType, err)
		}
	}
	return userID
}

func TestApproveVerification_GlobalNIKBinding_AtomicAndPermanent(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	repo := repository.NewUserVerificationRepository()
	docRepo := repository.NewVerificationDocumentRepository()
	svc := NewVerificationService(tdb, repo, nil, nil, verificationAllowAllAuthorizer{})
	svc.SetApprovalGuards(docRepo, repo)

	fingerprint := strings.Repeat("c", 64)
	userA := approvalPendingUser(t, tdb, repo, fingerprint)
	userB := approvalPendingUser(t, tdb, repo, fingerprint)
	adminID := uuid.New()
	if _, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, role)
		VALUES ($1, $2, $3, 'active', 'admin')
	`, adminID, "fb-"+adminID.String(), adminID.String()+"@example.test"); err != nil {
		t.Fatalf("insert admin: %v", err)
	}

	if err := svc.ApproveVerification(ctx, userA, adminID); err != nil {
		t.Fatalf("approve user A: %v", err)
	}

	var status string
	var verifiedAt *time.Time
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT status::text, nik_verified_at FROM user_verifications WHERE user_id=$1
	`, userA).Scan(&status, &verifiedAt); err != nil {
		t.Fatalf("read user A: %v", err)
	}
	if status != string(entity.StatusApproved) {
		t.Fatalf("user A status = %s, want approved", status)
	}
	if verifiedAt == nil {
		t.Fatal("user A nik_verified_at must be set")
	}

	var owner uuid.UUID
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT user_id FROM verified_nik_bindings WHERE fingerprint=$1
	`, fingerprint).Scan(&owner); err != nil {
		t.Fatalf("read binding: %v", err)
	}
	if owner != userA {
		t.Fatalf("binding owner = %s, want %s", owner, userA)
	}

	err := svc.ApproveVerification(ctx, userB, adminID)
	var duplicate *ErrNIKAlreadyVerified
	if !errors.As(err, &duplicate) {
		t.Fatalf("approve user B: want ErrNIKAlreadyVerified, got %v", err)
	}

	var statusB string
	var verifiedAtB *time.Time
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT status::text, nik_verified_at FROM user_verifications WHERE user_id=$1
	`, userB).Scan(&statusB, &verifiedAtB); err != nil {
		t.Fatalf("read user B: %v", err)
	}
	if statusB != string(entity.StatusPendingReview) {
		t.Fatalf("user B status = %s, want pending_review (approval must roll back)", statusB)
	}
	if verifiedAtB != nil {
		t.Fatal("user B nik_verified_at must remain NULL after rejected approval")
	}
}
