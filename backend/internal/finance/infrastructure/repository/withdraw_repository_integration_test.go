//go:build integration

// Package repository_test proves WithdrawRepository's JOIN queries (GetByID,
// GetBySellerID, GetEligibleForSubmission, GetPendingSettlement, and the
// filtered list query) run against the live schema without the
// "column reference ... is ambiguous" error that previously blocked the
// payout worker. withdrawals, user_profiles, and seller_profiles all define
// created_at/updated_at, so any unqualified reference to those columns in a
// query joining all three is rejected by Postgres at parse time — regardless
// of whether matching profile rows exist. This is the regression guard for
// the PASS 1B payout fix.
package repository_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	financerepo "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func setupWithdrawTest(t *testing.T) (*testdb.TestDB, *financerepo.WithdrawRepository, func()) {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	return tdb, financerepo.NewWithdrawRepository(), cleanup
}

func createWithdrawTestRow(
	t *testing.T,
	ctx context.Context,
	tx db.Tx,
	repo *financerepo.WithdrawRepository,
	id uuid.UUID,
	sellerID uuid.UUID,
	amount int64,
	feeAmount int64,
	status financerepo.WithdrawalStatus,
) error {
	t.Helper()
	if _, err := tx.Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email)
		VALUES ($1, $2, $3)
		ON CONFLICT (id) DO NOTHING
	`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@withdraw.test"); err != nil {
		t.Fatalf("seed withdrawal seller: %v", err)
	}
	bankAccountID := uuid.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO bank_accounts (
			id, user_id, bank_name, bank_code, account_number, account_holder_name,
			is_default, status
		) VALUES ($1, $2, 'Bank Central Asia', 'BCA', '1234567890', 'Test Seller', false, 'approved')
	`, bankAccountID, sellerID); err != nil {
		t.Fatalf("seed withdrawal bank account: %v", err)
	}
	return repo.Create(ctx, tx, id, sellerID, bankAccountID, amount, feeAmount, status)
}

// TestWithdrawRepository_GetEligibleForSubmission_NoAmbiguousColumn is the
// direct regression test for the payout worker break: previously this query
// failed with "column reference \"created_at\" is ambiguous" on every poll
// cycle, so no withdrawal could ever be submitted to the gateway.
func TestWithdrawRepository_GetEligibleForSubmission_NoAmbiguousColumn(t *testing.T) {
	tdb, repo, cleanup := setupWithdrawTest(t)
	defer cleanup()
	ctx := context.Background()

	id := uuid.New()
	sellerID := uuid.New()
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return createWithdrawTestRow(t, ctx, tx, repo, id, sellerID, 100000, 5000, financerepo.WithdrawalStatusProcessing)
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	var results []*financerepo.Withdrawal
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		results, err = repo.GetEligibleForSubmission(ctx, tx, 10)
		return err
	})
	if err != nil {
		t.Fatalf("GetEligibleForSubmission: %v (ambiguous column regression if this mentions created_at/updated_at)", err)
	}

	found := false
	for _, w := range results {
		if w.ID == id {
			found = true
			if w.Amount != 100000 {
				t.Fatalf("amount mismatch: got %d", w.Amount)
			}
		}
	}
	if !found {
		t.Fatalf("expected withdrawal %s to be eligible for submission, got %d results", id, len(results))
	}
}

// TestWithdrawRepository_SubmissionUncertain_ExcludedFromSubmitAndRetry proves
// the two properties that prevent a double payout: an ambiguous submission is
// neither re-selected for submission (PROCESSING) nor selected for automatic
// retry (FAILED_RETRYABLE).
func TestWithdrawRepository_SubmissionUncertain_ExcludedFromSubmitAndRetry(t *testing.T) {
	tdb, repo, cleanup := setupWithdrawTest(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := uuid.New()
	uncertainID := uuid.New()
	processingID := uuid.New()
	retryableID := uuid.New()

	for id, status := range map[uuid.UUID]financerepo.WithdrawalStatus{
		uncertainID:  financerepo.WithdrawalStatusSubmissionUncertain,
		processingID: financerepo.WithdrawalStatusProcessing,
		retryableID:  financerepo.WithdrawalStatusFailedRetryable,
	} {
		if err := tdb.WithTx(ctx, func(tx db.Tx) error {
			return createWithdrawTestRow(t, ctx, tx, repo, id, sellerID, 100000, 5000, status)
		}); err != nil {
			t.Fatalf("Create(%s): %v", status, err)
		}
	}

	var eligible []*financerepo.Withdrawal
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		eligible, err = repo.GetEligibleForSubmission(ctx, tx, 10)
		return err
	}); err != nil {
		t.Fatalf("GetEligibleForSubmission: %v", err)
	}
	assertOnlyID(t, eligible, processingID, "submission eligibility")

	var retryable []*financerepo.Withdrawal
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		retryable, err = repo.GetRetryableWithdrawals(ctx, tx, 10)
		return err
	}); err != nil {
		t.Fatalf("GetRetryableWithdrawals: %v", err)
	}
	assertOnlyID(t, retryable, retryableID, "retry eligibility")
}

// TestWithdrawRepository_MarkSubmissionUncertain_RefusesKnownOutcome proves the
// state guard: a PROCESSING row can be parked as SUBMISSION_UNCERTAIN with its
// references preserved, the already-claimed UNCERTAIN row can be enriched, and
// a SUBMITTED row (known outcome) is never downgraded.
func TestWithdrawRepository_MarkSubmissionUncertain_RefusesKnownOutcome(t *testing.T) {
	tdb, repo, cleanup := setupWithdrawTest(t)
	defer cleanup()
	ctx := context.Background()

	id := uuid.New()
	sellerID := uuid.New()
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return createWithdrawTestRow(t, ctx, tx, repo, id, sellerID, 100000, 5000, financerepo.WithdrawalStatusProcessing)
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	var rows int64
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		rows, err = repo.MarkSubmissionUncertain(ctx, tx, id, "WD_EXT_1", "REF-1", `{"status":"mystery"}`, "outcome unknown")
		return err
	}); err != nil {
		t.Fatalf("MarkSubmissionUncertain: %v", err)
	}
	if rows != 1 {
		t.Fatalf("expected 1 row updated, got %d", rows)
	}

	var got *financerepo.Withdrawal
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		got, err = repo.GetByID(ctx, tx, id)
		return err
	}); err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != financerepo.WithdrawalStatusSubmissionUncertain {
		t.Fatalf("status = %s, want SUBMISSION_UNCERTAIN", got.Status)
	}
	if got.ExternalReferenceID != "WD_EXT_1" || got.GatewayReferenceNo != "REF-1" {
		t.Fatalf("references not preserved: external=%q gateway=%q", got.ExternalReferenceID, got.GatewayReferenceNo)
	}
	if got.SubmittedAt == 0 {
		t.Fatalf("submitted_at must record the submission attempt")
	}

	// A second call enriches the already-claimed UNCERTAIN row.
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		rows, err = repo.MarkSubmissionUncertain(ctx, tx, id, "WD_EXT_2", "REF-2", "", "second")
		return err
	}); err != nil {
		t.Fatalf("second MarkSubmissionUncertain: %v", err)
	}
	if rows != 1 {
		t.Fatalf("expected 1 row updated on SUBMISSION_UNCERTAIN row, got %d", rows)
	}

	// A row with a known outcome (SUBMITTED) must never be downgraded.
	submittedID := uuid.New()
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return createWithdrawTestRow(t, ctx, tx, repo, submittedID, sellerID, 100000, 5000, financerepo.WithdrawalStatusSubmitted)
	}); err != nil {
		t.Fatalf("Create(SUBMITTED): %v", err)
	}
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		rows, err = repo.MarkSubmissionUncertain(ctx, tx, submittedID, "WD_EXT_3", "REF-3", "", "must not apply")
		return err
	}); err != nil {
		t.Fatalf("MarkSubmissionUncertain(SUBMITTED): %v", err)
	}
	if rows != 0 {
		t.Fatalf("expected 0 rows updated on SUBMITTED row, got %d", rows)
	}
}

// TestWithdrawRepository_ClaimSubmission_AtMostOnce proves the pre-send claim:
// exactly one caller can move PROCESSING/FAILED_RETRYABLE into
// SUBMISSION_UNCERTAIN, and a second caller gets 0 rows so it cannot submit.
func TestWithdrawRepository_ClaimSubmission_AtMostOnce(t *testing.T) {
	tdb, repo, cleanup := setupWithdrawTest(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := uuid.New()
	processingID := uuid.New()
	retryableID := uuid.New()

	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return createWithdrawTestRow(t, ctx, tx, repo, processingID, sellerID, 100000, 5000, financerepo.WithdrawalStatusProcessing)
	}); err != nil {
		t.Fatalf("Create(PROCESSING): %v", err)
	}
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return createWithdrawTestRow(t, ctx, tx, repo, retryableID, sellerID, 100000, 5000, financerepo.WithdrawalStatusFailedRetryable)
	}); err != nil {
		t.Fatalf("Create(FAILED_RETRYABLE): %v", err)
	}

	var rows int64
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		rows, err = repo.ClaimSubmission(ctx, tx, processingID, "WD_CLAIM_1", "attempt started")
		return err
	}); err != nil {
		t.Fatalf("first ClaimSubmission: %v", err)
	}
	if rows != 1 {
		t.Fatalf("first claim: expected 1 row, got %d", rows)
	}

	// Second caller loses the claim.
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		rows, err = repo.ClaimSubmission(ctx, tx, processingID, "WD_CLAIM_1", "attempt started")
		return err
	}); err != nil {
		t.Fatalf("second ClaimSubmission: %v", err)
	}
	if rows != 0 {
		t.Fatalf("second claim: expected 0 rows, got %d", rows)
	}

	// A retryable row can also be claimed exactly once.
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		rows, err = repo.ClaimSubmission(ctx, tx, retryableID, "WD_CLAIM_2", "retry attempt started")
		return err
	}); err != nil {
		t.Fatalf("ClaimSubmission(FAILED_RETRYABLE): %v", err)
	}
	if rows != 1 {
		t.Fatalf("retryable claim: expected 1 row, got %d", rows)
	}
}

func assertOnlyID(t *testing.T, got []*financerepo.Withdrawal, want uuid.UUID, label string) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("%s: expected exactly 1 row, got %d", label, len(got))
	}
	if got[0].ID != want {
		t.Fatalf("%s: got %s, want %s", label, got[0].ID, want)
	}
}

// TestWithdrawRepository_GetByID_NoAmbiguousColumn covers the same JOIN shape
// used by GetByID.
func TestWithdrawRepository_GetByID_NoAmbiguousColumn(t *testing.T) {
	tdb, repo, cleanup := setupWithdrawTest(t)
	defer cleanup()
	ctx := context.Background()

	id := uuid.New()
	sellerID := uuid.New()
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return createWithdrawTestRow(t, ctx, tx, repo, id, sellerID, 50000, 1000, financerepo.WithdrawalStatusRequested)
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	var found *financerepo.Withdrawal
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		found, err = repo.GetByID(ctx, tx, id)
		return err
	})
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if found.ID != id {
		t.Fatalf("ID mismatch: got %v want %v", found.ID, id)
	}
}

// TestWithdrawRepository_GetBySellerID_NoAmbiguousColumn covers the same JOIN
// shape used by GetBySellerID.
func TestWithdrawRepository_GetBySellerID_NoAmbiguousColumn(t *testing.T) {
	tdb, repo, cleanup := setupWithdrawTest(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := uuid.New()
	id := uuid.New()
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return createWithdrawTestRow(t, ctx, tx, repo, id, sellerID, 75000, 2000, financerepo.WithdrawalStatusSettled)
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	var results []*financerepo.Withdrawal
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		results, err = repo.GetBySellerID(ctx, tx, sellerID)
		return err
	})
	if err != nil {
		t.Fatalf("GetBySellerID: %v", err)
	}
	if len(results) != 1 || results[0].ID != id {
		t.Fatalf("expected 1 result with ID %v, got %+v", id, results)
	}
}

// TestWithdrawRepository_GetPendingSettlement_NoAmbiguousColumn covers the
// same JOIN shape used by GetPendingSettlement.
func TestWithdrawRepository_GetPendingSettlement_NoAmbiguousColumn(t *testing.T) {
	tdb, repo, cleanup := setupWithdrawTest(t)
	defer cleanup()
	ctx := context.Background()

	id := uuid.New()
	sellerID := uuid.New()
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return createWithdrawTestRow(t, ctx, tx, repo, id, sellerID, 20000, 500, financerepo.WithdrawalStatusSubmitted)
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	var results []*financerepo.Withdrawal
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		results, err = repo.GetPendingSettlement(ctx, tx, 10)
		return err
	})
	if err != nil {
		t.Fatalf("GetPendingSettlement: %v", err)
	}
	found := false
	for _, w := range results {
		if w.ID == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected withdrawal %s in pending settlement results", id)
	}
}

// TestWithdrawRepository_ListWithFilters_EmptyReturnsNoError is the direct
// regression test for the admin Withdrawals page HTTP 500: the default
// ORDER BY clause referenced the unqualified "created_at" column, which is
// ambiguous once this query LEFT JOINs user_profiles and seller_profiles
// (both of which also define created_at/updated_at). Postgres rejects that
// at parse time, so ListWithFilters failed on every single call — including
// against an empty table — not just when rows existed.
func TestWithdrawRepository_ListWithFilters_EmptyReturnsNoError(t *testing.T) {
	tdb, repo, cleanup := setupWithdrawTest(t)
	defer cleanup()
	ctx := context.Background()

	filters := financerepo.WithdrawalListFilters{
		SortBy:   "created_at",
		SortDesc: true,
		Page:     1,
		PageSize: 20,
	}

	var results []*financerepo.Withdrawal
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		results, err = repo.ListWithFilters(ctx, tx, filters)
		return err
	})
	if err != nil {
		t.Fatalf("ListWithFilters on empty table: %v (ambiguous column regression if this mentions created_at/updated_at)", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected 0 results on empty table, got %d", len(results))
	}

	var total int64
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		total, err = repo.CountWithFilters(ctx, tx, filters)
		return err
	})
	if err != nil {
		t.Fatalf("CountWithFilters on empty table: %v", err)
	}
	if total != 0 {
		t.Fatalf("expected count 0 on empty table, got %d", total)
	}
}

// TestWithdrawRepository_ListWithFilters_WithDataNoAmbiguousColumn proves the
// same query succeeds once a row exists, using every whitelisted sort column
// (the bug affected created_at/updated_at specifically, since those are the
// columns shared by all three joined tables).
func TestWithdrawRepository_ListWithFilters_WithDataNoAmbiguousColumn(t *testing.T) {
	tdb, repo, cleanup := setupWithdrawTest(t)
	defer cleanup()
	ctx := context.Background()

	id := uuid.New()
	sellerID := uuid.New()
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return createWithdrawTestRow(t, ctx, tx, repo, id, sellerID, 30000, 1500, financerepo.WithdrawalStatusRequested)
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	for _, sortBy := range []string{"created_at", "updated_at", "amount", "status", "submitted_at", "settled_at"} {
		filters := financerepo.WithdrawalListFilters{
			SortBy:   sortBy,
			SortDesc: true,
			Page:     1,
			PageSize: 20,
		}
		var results []*financerepo.Withdrawal
		err := tdb.WithTx(ctx, func(tx db.Tx) error {
			var err error
			results, err = repo.ListWithFilters(ctx, tx, filters)
			return err
		})
		if err != nil {
			t.Fatalf("ListWithFilters sort_by=%s: %v", sortBy, err)
		}
		found := false
		for _, w := range results {
			if w.ID == id {
				found = true
			}
		}
		if !found {
			t.Fatalf("sort_by=%s: expected withdrawal %s in results, got %d rows", sortBy, id, len(results))
		}
	}

	var total int64
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		total, err = repo.CountWithFilters(ctx, tx, financerepo.WithdrawalListFilters{Page: 1, PageSize: 20})
		return err
	})
	if err != nil {
		t.Fatalf("CountWithFilters: %v", err)
	}
	if total < 1 {
		t.Fatalf("expected count >= 1, got %d", total)
	}
}

// TestWithdrawRepository_ListWithFilters_StatusFilterNoAmbiguousColumn is the
// direct regression test for the admin Withdrawals page HTTP 500. The WHERE
// clause applied an unqualified "status" predicate, but this query LEFT JOINs
// seller_profiles, which also defines a "status" column, so Postgres rejected
// the filtered query at parse time with "column reference \"status\" is
// ambiguous". The admin UI always sends a status filter (default REQUESTED),
// which is why the page failed on every load even though the unfiltered
// ListWithFilters regression tests above passed.
func TestWithdrawRepository_ListWithFilters_StatusFilterNoAmbiguousColumn(t *testing.T) {
	tdb, repo, cleanup := setupWithdrawTest(t)
	defer cleanup()
	ctx := context.Background()

	id := uuid.New()
	sellerID := uuid.New()
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return createWithdrawTestRow(t, ctx, tx, repo, id, sellerID, 30000, 1500, financerepo.WithdrawalStatusRequested)
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	status := string(financerepo.WithdrawalStatusRequested)
	filters := financerepo.WithdrawalListFilters{
		Status:   &status,
		SortBy:   "created_at",
		SortDesc: true,
		Page:     1,
		PageSize: 20,
	}

	var results []*financerepo.Withdrawal
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		results, err = repo.ListWithFilters(ctx, tx, filters)
		return err
	})
	if err != nil {
		t.Fatalf("ListWithFilters status=REQUESTED: %v (ambiguous column regression if this mentions status)", err)
	}
	found := false
	for _, w := range results {
		if w.ID == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected withdrawal %s in status-filtered results, got %d rows", id, len(results))
	}

	var total int64
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		total, err = repo.CountWithFilters(ctx, tx, filters)
		return err
	})
	if err != nil {
		t.Fatalf("CountWithFilters status=REQUESTED: %v", err)
	}
	if total < 1 {
		t.Fatalf("expected count >= 1 for status=REQUESTED, got %d", total)
	}
}
