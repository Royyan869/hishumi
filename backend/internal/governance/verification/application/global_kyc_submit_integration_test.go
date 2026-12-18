//go:build integration

package application

import (
	"bytes"
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestSubmitKYCDocuments_PersistsEncryptedNIKAndEvidence(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	userID := uuid.New()
	if _, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, role)
		VALUES ($1, $2, $3, 'active', 'user')
	`, userID, "fb-"+userID.String(), userID.String()+"@example.test"); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	repo := repository.NewUserVerificationRepository()
	docRepo := repository.NewVerificationDocumentRepository()
	svc := NewVerificationDocumentService(tdb, docRepo, repo, nil)
	svc.SetNIKProtection(testNIKCipher(t), repo)

	nik := "1234567890123456"
	ktp := "kyc/" + userID.String() + "/identity_ktp/ktp.jpg"
	selfie := "kyc/" + userID.String() + "/identity_selfie/selfie.jpg"
	if err := svc.SubmitKYCDocuments(ctx, userID, "  Test Name  ", nik, ktp, selfie); err != nil {
		t.Fatalf("SubmitKYCDocuments: %v", err)
	}

	var status string
	var ciphertext, nonce []byte
	var fingerprint, last4 *string
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT status::text, national_id_ciphertext, national_id_nonce,
		       national_id_fingerprint, national_id_last4
		FROM user_verifications WHERE user_id = $1
	`, userID).Scan(&status, &ciphertext, &nonce, &fingerprint, &last4); err != nil {
		t.Fatalf("read verification row: %v", err)
	}
	if status != "pending_review" {
		t.Fatalf("status = %s, want pending_review", status)
	}
	if bytes.Contains(ciphertext, []byte(nik)) {
		t.Fatal("stored ciphertext must not contain plaintext NIK")
	}
	if len(nonce) != 12 {
		t.Fatalf("nonce length = %d, want 12", len(nonce))
	}
	if fingerprint == nil || len(*fingerprint) != 64 {
		t.Fatalf("fingerprint = %#v, want 64 hex chars", fingerprint)
	}
	if last4 == nil || *last4 != "3456" {
		t.Fatalf("last4 = %#v, want 3456", last4)
	}

	var fullName string
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT full_name FROM user_verifications WHERE user_id = $1
	`, userID).Scan(&fullName); err != nil {
		t.Fatalf("read canonical full_name: %v", err)
	}
	if fullName != "Test Name" {
		t.Fatalf("full_name = %q, want %q", fullName, "Test Name")
	}

	var docLabelWithName int
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM verification_documents
		WHERE user_id = $1 AND document_name LIKE '%Test Name%'
	`, userID).Scan(&docLabelWithName); err != nil {
		t.Fatalf("check document labels: %v", err)
	}
	if docLabelWithName != 0 {
		t.Fatalf("canonical full_name leaked into %d document labels", docLabelWithName)
	}

	var docCount int
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(DISTINCT document_type) FROM verification_documents WHERE user_id=$1
	`, userID).Scan(&docCount); err != nil {
		t.Fatalf("document count: %v", err)
	}
	if docCount != 2 {
		t.Fatalf("document types = %d, want 2", docCount)
	}

	var has bool
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var checkErr error
		has, checkErr = docRepo.HasRequiredKYCEvidenceTx(ctx, tx, userID)
		return checkErr
	}); err != nil {
		t.Fatalf("evidence check: %v", err)
	}
	if !has {
		t.Fatal("submitted KTP + selfie must satisfy evidence gate")
	}
}
