package application

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
)

func TestSubmitKYCDocuments_EncryptsNIKAndStoresLast4(t *testing.T) {
	userID := uuid.New()
	tx := &docLifecycleTx{status: entity.StatusNeedsResubmission}
	svc := newDocLifecycleService(t, tx)
	nik := "1234567890123456"
	ktp, selfie := validKYCKeys(userID)

	if err := svc.SubmitKYCDocuments(
		context.Background(), userID, "Test Name", nik, ktp, selfie,
	); err != nil {
		t.Fatalf("SubmitKYCDocuments: %v", err)
	}

	var nikExec, lifecycleExec *docLifecycleExec
	for i := range tx.execs {
		sql := tx.execs[i].sql
		if strings.Contains(sql, "national_id_ciphertext") {
			nikExec = &tx.execs[i]
		}
		if strings.Contains(sql, "SET status = $1") && strings.Contains(sql, "full_name") {
			lifecycleExec = &tx.execs[i]
		}
	}
	if lifecycleExec == nil {
		t.Fatal("missing lifecycle persistence write with full_name")
	}
	if got, ok := lifecycleExec.args[1].(string); !ok || got != "Test Name" {
		t.Fatalf("canonical full_name arg = %#v, want Test Name", lifecycleExec.args[1])
	}
	if nikExec == nil {
		t.Fatal("missing NIK persistence write")
	}
	if len(nikExec.args) < 6 {
		t.Fatalf("NIK write args = %d, want at least 6", len(nikExec.args))
	}
	ciphertext, ok := nikExec.args[1].([]byte)
	if !ok || len(ciphertext) == 0 {
		t.Fatalf("ciphertext arg = %#v", nikExec.args[1])
	}
	if bytes.Contains(ciphertext, []byte(nik)) {
		t.Fatal("stored ciphertext must not contain plaintext NIK")
	}
	nonce, ok := nikExec.args[2].([]byte)
	if !ok || len(nonce) != 12 {
		t.Fatalf("nonce = %#v, want 12 bytes", nikExec.args[2])
	}
	fingerprint, ok := nikExec.args[3].(string)
	if !ok || len(fingerprint) != 64 {
		t.Fatalf("fingerprint = %#v, want 64 hex chars", nikExec.args[3])
	}
	last4, ok := nikExec.args[4].(string)
	if !ok || last4 != "3456" {
		t.Fatalf("last4 = %#v, want 3456", nikExec.args[4])
	}
}

func TestSubmitKYCDocuments_InvalidNIKRejectedBeforeTx(t *testing.T) {
	userID := uuid.New()
	tx := &docLifecycleTx{status: entity.StatusNotSubmitted}
	svc := newDocLifecycleService(t, tx)
	ktp, selfie := validKYCKeys(userID)

	err := svc.SubmitKYCDocuments(
		context.Background(), userID, "Test Name", "123", ktp, selfie,
	)
	var target *ErrInvalidNIK
	if !errors.As(err, &target) {
		t.Fatalf("want ErrInvalidNIK, got %v", err)
	}
	if len(tx.execs) != 0 {
		t.Fatal("invalid NIK must be rejected before any write")
	}
}

func TestSubmitKYCDocuments_EarlyDuplicateRejected(t *testing.T) {
	userID := uuid.New()
	tx := &docLifecycleTx{status: entity.StatusNotSubmitted}
	svc := newDocLifecycleService(t, tx)
	guard := &stubNIKSubmitGuard{bound: true}
	svc.SetNIKProtection(testNIKCipher(t), guard)
	ktp, selfie := validKYCKeys(userID)

	err := svc.SubmitKYCDocuments(
		context.Background(), userID, "Test Name", "1234567890123456", ktp, selfie,
	)
	var target *ErrNIKAlreadyVerified
	if !errors.As(err, &target) {
		t.Fatalf("want ErrNIKAlreadyVerified, got %v", err)
	}
	if guard.calls != 1 {
		t.Fatalf("guard calls = %d, want 1", guard.calls)
	}
	if len(tx.execs) != 0 {
		t.Fatal("early duplicate must be rejected before lifecycle/document writes")
	}
}
