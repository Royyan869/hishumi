package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/pkg/db"
)

type stubApprovedBankAccountResetter struct {
	calls  int
	tx     db.Tx
	userID uuid.UUID
	err    error
}

func (s *stubApprovedBankAccountResetter) ResetApprovedBankAccountsForUserTx(
	_ context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (int64, error) {
	s.calls++
	s.tx = tx
	s.userID = userID
	return 0, s.err
}

func TestSubmitKYCDocuments_NameChange_ResetsApprovedBankAccountsInSameTx(t *testing.T) {
	userID := uuid.New()
	tx := &docLifecycleTx{status: entity.StatusRejected, fullName: "Nama A"}
	svc := newDocLifecycleService(t, tx)
	resetter := &stubApprovedBankAccountResetter{}
	svc.SetApprovedBankAccountResetter(resetter)
	ktp, selfie := validKYCKeys(userID)

	if err := svc.SubmitKYCDocuments(
		context.Background(), userID, "  Nama B  ", "1234567890123456", ktp, selfie,
	); err != nil {
		t.Fatalf("SubmitKYCDocuments: %v", err)
	}

	if resetter.calls != 1 {
		t.Fatalf("reset calls = %d, want 1", resetter.calls)
	}
	if resetter.tx != tx {
		t.Fatal("bank-account reset must receive the same transaction as the KYC name update")
	}
	if resetter.userID != userID {
		t.Fatalf("reset user_id = %s, want %s", resetter.userID, userID)
	}
	var lifecycleUpdate *docLifecycleExec
	for i := range tx.execs {
		sql := strings.TrimSpace(tx.execs[i].sql)
		if strings.HasPrefix(sql, "UPDATE user_verifications") && strings.Contains(sql, "full_name") {
			lifecycleUpdate = &tx.execs[i]
		}
	}
	if lifecycleUpdate == nil {
		t.Fatal("missing KYC lifecycle UPDATE with full_name")
	}
	if got, ok := lifecycleUpdate.args[1].(string); !ok || got != "Nama B" {
		t.Fatalf("updated full_name = %#v, want trimmed Nama B", lifecycleUpdate.args[1])
	}
}

func TestSubmitKYCDocuments_SameNameAfterTrim_DoesNotResetApprovedBankAccounts(t *testing.T) {
	userID := uuid.New()
	tx := &docLifecycleTx{status: entity.StatusRejected, fullName: "Nama A"}
	svc := newDocLifecycleService(t, tx)
	resetter := &stubApprovedBankAccountResetter{}
	svc.SetApprovedBankAccountResetter(resetter)
	ktp, selfie := validKYCKeys(userID)

	if err := svc.SubmitKYCDocuments(
		context.Background(), userID, "  Nama A  ", "1234567890123456", ktp, selfie,
	); err != nil {
		t.Fatalf("SubmitKYCDocuments: %v", err)
	}

	if resetter.calls != 0 {
		t.Fatalf("reset calls = %d, want 0 when trimmed name is unchanged", resetter.calls)
	}
}

func TestSubmitKYCDocuments_FirstSubmission_DoesNotResetApprovedBankAccounts(t *testing.T) {
	userID := uuid.New()
	tx := &docLifecycleTx{noRow: true}
	svc := newDocLifecycleService(t, tx)
	resetter := &stubApprovedBankAccountResetter{}
	svc.SetApprovedBankAccountResetter(resetter)
	ktp, selfie := validKYCKeys(userID)

	if err := svc.SubmitKYCDocuments(
		context.Background(), userID, "Nama A", "1234567890123456", ktp, selfie,
	); err != nil {
		t.Fatalf("SubmitKYCDocuments: %v", err)
	}
	if resetter.calls != 0 {
		t.Fatalf("reset calls = %d, want 0 on first submission", resetter.calls)
	}
}

func TestSubmitKYCDocuments_NameChange_ResetFailureIsReturned(t *testing.T) {
	userID := uuid.New()
	tx := &docLifecycleTx{status: entity.StatusRejected, fullName: "Nama A"}
	svc := newDocLifecycleService(t, tx)
	resetter := &stubApprovedBankAccountResetter{err: errors.New("forced reset failure")}
	svc.SetApprovedBankAccountResetter(resetter)
	ktp, selfie := validKYCKeys(userID)

	err := svc.SubmitKYCDocuments(
		context.Background(), userID, "Nama B", "1234567890123456", ktp, selfie,
	)
	if err == nil {
		t.Fatal("name change must fail when approved bank-account reset fails")
	}
	if !strings.Contains(err.Error(), "reset approved bank accounts") {
		t.Fatalf("error = %v, want reset failure context", err)
	}
	if resetter.calls != 1 {
		t.Fatalf("reset calls = %d, want 1", resetter.calls)
	}
}

func TestSubmitKYCDocuments_NameChange_FailsClosedWithoutResetter(t *testing.T) {
	userID := uuid.New()
	tx := &docLifecycleTx{status: entity.StatusRejected, fullName: "Nama A"}
	svc := newDocLifecycleService(t, tx)
	ktp, selfie := validKYCKeys(userID)

	err := svc.SubmitKYCDocuments(
		context.Background(), userID, "Nama B", "1234567890123456", ktp, selfie,
	)
	if err == nil {
		t.Fatal("name change must fail closed when bank-account resetter is not configured")
	}
	if !strings.Contains(err.Error(), "bank-account reset is not configured") {
		t.Fatalf("error = %v, want missing-resetter configuration error", err)
	}
}
