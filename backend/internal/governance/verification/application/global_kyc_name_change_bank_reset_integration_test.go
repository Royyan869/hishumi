//go:build integration

package application

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	bankaccountapp "github.com/hishumi/backend/internal/finance/bankaccount/application"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/pkg/testdb"
)

func setupStage2KYCNameChangeService(t *testing.T) (*testdb.TestDB, *VerificationDocumentService, func()) {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)

	repo := repository.NewUserVerificationRepository()
	docRepo := repository.NewVerificationDocumentRepository()
	bankSvc := bankaccountapp.NewBankAccountService()
	svc := NewVerificationDocumentService(tdb, docRepo, repo, nil)
	svc.SetNIKProtection(testNIKCipher(t), repo)
	svc.SetApprovedBankAccountResetter(bankSvc)
	return tdb, svc, cleanup
}

func seedStage2User(t *testing.T, tdb *testdb.TestDB, userID uuid.UUID) {
	t.Helper()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, role)
		VALUES ($1, $2, $3, 'active', 'user')
	`, userID, "fb-"+userID.String(), userID.String()+"@example.test")
	if err != nil {
		t.Fatalf("seed user %s: %v", userID, err)
	}
}

func seedStage2KYCRow(
	t *testing.T,
	tdb *testdb.TestDB,
	userID uuid.UUID,
	status string,
	fullName string,
) {
	t.Helper()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO user_verifications (id, user_id, status, full_name)
		VALUES ($1, $2, $3::public.seller_verification_status_enum, $4)
	`, uuid.New(), userID, status, fullName)
	if err != nil {
		t.Fatalf("seed KYC row for %s: %v", userID, err)
	}
}

func seedStage2BankAccount(
	t *testing.T,
	tdb *testdb.TestDB,
	id uuid.UUID,
	userID uuid.UUID,
	status string,
	accountNumber string,
	holderName string,
	isDefault bool,
) {
	t.Helper()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO bank_accounts (
			id, user_id, bank_name, bank_code, account_number, account_holder_name,
			is_default, status, deleted_at
		)
		VALUES (
			$1, $2, 'Bank Central Asia', 'BCA', $3, $4,
			$5, $6::public.bank_account_status_enum,
			CASE WHEN $6 = 'deleted' THEN NOW() ELSE NULL END
		)
	`, id, userID, accountNumber, holderName, isDefault, status)
	if err != nil {
		t.Fatalf("seed bank account %s: %v", id, err)
	}
}

func stage2BankStatuses(t *testing.T, tdb *testdb.TestDB, userID uuid.UUID) map[uuid.UUID]string {
	t.Helper()
	rows, err := tdb.Pool().Query(context.Background(), `
		SELECT id, status::text
		FROM bank_accounts
		WHERE user_id = $1
	`, userID)
	if err != nil {
		t.Fatalf("query bank account statuses: %v", err)
	}
	defer rows.Close()

	statuses := make(map[uuid.UUID]string)
	for rows.Next() {
		var id uuid.UUID
		var status string
		if err := rows.Scan(&id, &status); err != nil {
			t.Fatalf("scan bank account status: %v", err)
		}
		statuses[id] = status
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate bank account statuses: %v", err)
	}
	return statuses
}

func stage2KYCNameAndStatus(t *testing.T, tdb *testdb.TestDB, userID uuid.UUID) (string, string) {
	t.Helper()
	var fullName, status string
	if err := tdb.Pool().QueryRow(context.Background(), `
		SELECT full_name, status::text
		FROM user_verifications
		WHERE user_id = $1
	`, userID).Scan(&fullName, &status); err != nil {
		t.Fatalf("read KYC name/status: %v", err)
	}
	return fullName, status
}

func installStage2DeferredUpdateFailure(
	t *testing.T,
	tdb *testdb.TestDB,
	table string,
	condition string,
) func() {
	t.Helper()
	ctx := context.Background()
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")
	functionName := "test_fail_update_" + suffix
	triggerName := "trg_test_fail_update_" + suffix

	_, err := tdb.Pool().Exec(ctx, fmt.Sprintf(`
		CREATE FUNCTION public.%s() RETURNS trigger
		LANGUAGE plpgsql AS $fn$
		BEGIN
			IF %s THEN
				RAISE EXCEPTION 'forced unit test update failure';
			END IF;
			RETURN NEW;
		END;
		$fn$;
	`, functionName, condition))
	if err != nil {
		t.Fatalf("create failure trigger function: %v", err)
	}

	_, err = tdb.Pool().Exec(ctx, fmt.Sprintf(`
		CREATE CONSTRAINT TRIGGER %s
		AFTER UPDATE ON public.%s
		DEFERRABLE INITIALLY DEFERRED
		FOR EACH ROW EXECUTE FUNCTION public.%s();
	`, triggerName, table, functionName))
	if err != nil {
		_, _ = tdb.Pool().Exec(ctx, fmt.Sprintf(`DROP FUNCTION IF EXISTS public.%s()`, functionName))
		t.Fatalf("create deferred failure trigger: %v", err)
	}

	return func() {
		_, dropErr := tdb.Pool().Exec(ctx, fmt.Sprintf(
			`DROP TRIGGER IF EXISTS %s ON public.%s`, triggerName, table,
		))
		if dropErr != nil {
			t.Errorf("drop failure trigger: %v", dropErr)
		}
		_, dropErr = tdb.Pool().Exec(ctx, fmt.Sprintf(`DROP FUNCTION IF EXISTS public.%s()`, functionName))
		if dropErr != nil {
			t.Errorf("drop failure trigger function: %v", dropErr)
		}
	}
}

func TestSubmitKYCDocuments_NameChange_ResetsAllApprovedBankAccountsAtomically(t *testing.T) {
	tdb, svc, cleanup := setupStage2KYCNameChangeService(t)
	defer cleanup()

	ctx := context.Background()
	userID := uuid.New()
	otherUserID := uuid.New()
	seedStage2User(t, tdb, userID)
	seedStage2User(t, tdb, otherUserID)
	seedStage2KYCRow(t, tdb, userID, "rejected", "Nama A")

	approved1 := uuid.New()
	approved2 := uuid.New()
	rejected := uuid.New()
	pending := uuid.New()
	deleted := uuid.New()
	otherApproved := uuid.New()

	seedStage2BankAccount(t, tdb, approved1, userID, "approved", "1111111111", "Nama A", true)
	seedStage2BankAccount(t, tdb, approved2, userID, "approved", "2222222222", "Nama A", false)
	seedStage2BankAccount(t, tdb, rejected, userID, "rejected", "3333333333", "Nama A", false)
	seedStage2BankAccount(t, tdb, pending, userID, "pending_review", "4444444444", "Nama A", false)
	seedStage2BankAccount(t, tdb, deleted, userID, "deleted", "5555555555", "Nama A", false)
	seedStage2BankAccount(t, tdb, otherApproved, otherUserID, "approved", "6666666666", "Nama Lain", true)

	ktp, selfie := validKYCKeys(userID)
	if err := svc.SubmitKYCDocuments(
		ctx, userID, "  Nama B  ", "1234567890123456", ktp, selfie,
	); err != nil {
		t.Fatalf("SubmitKYCDocuments: %v", err)
	}

	fullName, status := stage2KYCNameAndStatus(t, tdb, userID)
	if fullName != "Nama B" {
		t.Fatalf("KYC full_name = %q, want %q", fullName, "Nama B")
	}
	if status != "pending_review" {
		t.Fatalf("KYC status = %s, want pending_review", status)
	}

	statuses := stage2BankStatuses(t, tdb, userID)
	want := map[uuid.UUID]string{
		approved1: "pending_review",
		approved2: "pending_review",
		rejected:  "rejected",
		pending:   "pending_review",
		deleted:   "deleted",
	}
	for id, wantStatus := range want {
		if got := statuses[id]; got != wantStatus {
			t.Errorf("bank account %s status = %q, want %q", id, got, wantStatus)
		}
	}
	if len(statuses) != len(want) {
		t.Fatalf("user bank account count = %d, want %d", len(statuses), len(want))
	}

	otherStatuses := stage2BankStatuses(t, tdb, otherUserID)
	if got := otherStatuses[otherApproved]; got != "approved" {
		t.Fatalf("other user's approved account status = %q, want approved", got)
	}
}

func TestSubmitKYCDocuments_SameNameAfterTrim_DoesNotResetBankAccounts(t *testing.T) {
	tdb, svc, cleanup := setupStage2KYCNameChangeService(t)
	defer cleanup()

	ctx := context.Background()
	userID := uuid.New()
	otherUserID := uuid.New()
	seedStage2User(t, tdb, userID)
	seedStage2User(t, tdb, otherUserID)
	seedStage2KYCRow(t, tdb, userID, "rejected", "Nama A")

	approved1 := uuid.New()
	approved2 := uuid.New()
	rejected := uuid.New()
	pending := uuid.New()
	otherApproved := uuid.New()
	seedStage2BankAccount(t, tdb, approved1, userID, "approved", "1111111111", "Nama A", true)
	seedStage2BankAccount(t, tdb, approved2, userID, "approved", "2222222222", "Nama A", false)
	seedStage2BankAccount(t, tdb, rejected, userID, "rejected", "3333333333", "Nama A", false)
	seedStage2BankAccount(t, tdb, pending, userID, "pending_review", "4444444444", "Nama A", false)
	seedStage2BankAccount(t, tdb, otherApproved, otherUserID, "approved", "6666666666", "Nama Lain", true)

	ktp, selfie := validKYCKeys(userID)
	if err := svc.SubmitKYCDocuments(
		ctx, userID, "  Nama A  ", "1234567890123456", ktp, selfie,
	); err != nil {
		t.Fatalf("SubmitKYCDocuments: %v", err)
	}

	fullName, status := stage2KYCNameAndStatus(t, tdb, userID)
	if fullName != "Nama A" {
		t.Fatalf("KYC full_name = %q, want %q", fullName, "Nama A")
	}
	if status != "pending_review" {
		t.Fatalf("KYC status = %s, want pending_review", status)
	}

	statuses := stage2BankStatuses(t, tdb, userID)
	want := map[uuid.UUID]string{
		approved1: "approved",
		approved2: "approved",
		rejected:  "rejected",
		pending:   "pending_review",
	}
	for id, wantStatus := range want {
		if got := statuses[id]; got != wantStatus {
			t.Errorf("bank account %s status = %q, want %q", id, got, wantStatus)
		}
	}
	if got := stage2BankStatuses(t, tdb, otherUserID)[otherApproved]; got != "approved" {
		t.Fatalf("other user's approved account status = %q, want approved", got)
	}
}

func TestSubmitKYCDocuments_FirstSubmission_DoesNotResetBankAccounts(t *testing.T) {
	tdb, svc, cleanup := setupStage2KYCNameChangeService(t)
	defer cleanup()

	ctx := context.Background()
	userID := uuid.New()
	seedStage2User(t, tdb, userID)

	approved := uuid.New()
	rejected := uuid.New()
	seedStage2BankAccount(t, tdb, approved, userID, "approved", "1111111111", "Nama A", true)
	seedStage2BankAccount(t, tdb, rejected, userID, "rejected", "2222222222", "Nama A", false)

	ktp, selfie := validKYCKeys(userID)
	if err := svc.SubmitKYCDocuments(
		ctx, userID, "  Nama A  ", "1234567890123456", ktp, selfie,
	); err != nil {
		t.Fatalf("SubmitKYCDocuments: %v", err)
	}

	fullName, status := stage2KYCNameAndStatus(t, tdb, userID)
	if fullName != "Nama A" {
		t.Fatalf("KYC full_name = %q, want %q", fullName, "Nama A")
	}
	if status != "pending_review" {
		t.Fatalf("KYC status = %s, want pending_review", status)
	}

	statuses := stage2BankStatuses(t, tdb, userID)
	if got := statuses[approved]; got != "approved" {
		t.Fatalf("approved account status = %q, want approved (no reset on first submission)", got)
	}
	if got := statuses[rejected]; got != "rejected" {
		t.Fatalf("rejected account status = %q, want rejected", got)
	}
}

func TestSubmitKYCDocuments_NameChange_ResetFailureRollsBackNameChange(t *testing.T) {
	tdb, svc, cleanup := setupStage2KYCNameChangeService(t)
	defer cleanup()

	ctx := context.Background()
	userID := uuid.New()
	seedStage2User(t, tdb, userID)
	seedStage2KYCRow(t, tdb, userID, "rejected", "Nama A")
	approved := uuid.New()
	seedStage2BankAccount(t, tdb, approved, userID, "approved", "1111111111", "Nama A", true)

	dropTrigger := installStage2DeferredUpdateFailure(
		t,
		tdb,
		"bank_accounts",
		fmt.Sprintf("OLD.user_id = '%s'::uuid AND OLD.status = 'approved'", userID),
	)
	defer dropTrigger()

	ktp, selfie := validKYCKeys(userID)
	err := svc.SubmitKYCDocuments(
		ctx, userID, "Nama B", "1234567890123456", ktp, selfie,
	)
	if err == nil {
		t.Fatal("SubmitKYCDocuments must fail when approved bank-account reset fails")
	}

	fullName, status := stage2KYCNameAndStatus(t, tdb, userID)
	if fullName != "Nama A" {
		t.Fatalf("KYC full_name = %q after failed reset, want rollback to %q", fullName, "Nama A")
	}
	if status != "rejected" {
		t.Fatalf("KYC status = %s after failed reset, want rollback to rejected", status)
	}
	if got := stage2BankStatuses(t, tdb, userID)[approved]; got != "approved" {
		t.Fatalf("approved account status = %q after failed reset, want unchanged approved", got)
	}
}

func TestSubmitKYCDocuments_NameChange_NameUpdateFailureRollsBackBankReset(t *testing.T) {
	tdb, svc, cleanup := setupStage2KYCNameChangeService(t)
	defer cleanup()

	ctx := context.Background()
	userID := uuid.New()
	seedStage2User(t, tdb, userID)
	seedStage2KYCRow(t, tdb, userID, "rejected", "Nama A")
	approved := uuid.New()
	seedStage2BankAccount(t, tdb, approved, userID, "approved", "1111111111", "Nama A", true)

	dropTrigger := installStage2DeferredUpdateFailure(
		t,
		tdb,
		"user_verifications",
		fmt.Sprintf(
			"NEW.user_id = '%s'::uuid AND OLD.full_name IS DISTINCT FROM NEW.full_name",
			userID,
		),
	)
	defer dropTrigger()

	ktp, selfie := validKYCKeys(userID)
	err := svc.SubmitKYCDocuments(
		ctx, userID, "Nama B", "1234567890123456", ktp, selfie,
	)
	if err == nil {
		t.Fatal("SubmitKYCDocuments must fail when the KYC full_name update fails")
	}

	fullName, status := stage2KYCNameAndStatus(t, tdb, userID)
	if fullName != "Nama A" {
		t.Fatalf("KYC full_name = %q after failed update, want rollback to %q", fullName, "Nama A")
	}
	if status != "rejected" {
		t.Fatalf("KYC status = %s after failed update, want rollback to rejected", status)
	}
	if got := stage2BankStatuses(t, tdb, userID)[approved]; got != "approved" {
		t.Fatalf("approved account status = %q after failed name update, want rollback to approved", got)
	}
}
