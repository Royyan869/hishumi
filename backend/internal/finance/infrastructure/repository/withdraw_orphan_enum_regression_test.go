//go:build integration

// P0 regression: LEFT JOIN users miss must not raise SQLSTATE 22P02.
// withdrawals.seller_id has no FK to users, so orphan sellers are real
// (legacy rows, deleted users). Every JOIN query must return
// SellerAccountStatus == "" (fail-closed) instead of erroring.
package repository_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	financerepo "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func mustTx(t *testing.T, tdb *testdb.TestDB, fn func(tx db.Tx) error) {
	t.Helper()
	ctx := context.Background()
	if err := tdb.WithTx(ctx, func(tx db.Tx) error { return fn(tx) }); err != nil {
		t.Fatalf("tx failed: %v", err)
	}
}

// TestWithdraw_OrphanSeller_OldPatternFailsOnRealEnum proves the root cause
// on real PostgreSQL: COALESCE over the enum without ::text raises 22P02
// when the LEFT JOIN misses (u.account_status IS NULL).
func TestWithdraw_OrphanSeller_OldPatternFailsOnRealEnum(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var s string
		orphan := uuid.New()
		return tx.QueryRow(ctx, `
			SELECT COALESCE(u.account_status, '')
			FROM (SELECT $1::uuid AS sid) x
			LEFT JOIN users u ON u.id = x.sid
		`, orphan).Scan(&s)
	})
	if err == nil {
		t.Fatalf("expected old COALESCE(enum,'') pattern to fail on orphan join, got nil error")
	}
	if !strings.Contains(err.Error(), "22P02") {
		t.Fatalf("expected SQLSTATE 22P02, got: %v", err)
	}
}

// TestWithdraw_OrphanSeller_FixedPatternReturnsEmpty proves the fix:
// same orphan join with ::text returns ”.
func TestWithdraw_OrphanSeller_FixedPatternReturnsEmpty(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var s string
		orphan := uuid.New()
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(u.account_status::text, '')
			FROM (SELECT $1::uuid AS sid) x
			LEFT JOIN users u ON u.id = x.sid
		`, orphan).Scan(&s); err != nil {
			return err
		}
		if s != "" {
			t.Fatalf("expected empty account status for orphan, got %q", s)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("fixed pattern failed: %v", err)
	}
}

// TestWithdraw_OrphanSeller_AllJoinQueriesSucceed covers all 7 fixed queries
// with a real orphan seller_id row.
func TestWithdraw_OrphanSeller_AllJoinQueriesSucceed(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := financerepo.NewWithdrawRepository()

	orphan := uuid.New()
	requestedID := uuid.New()
	processingID := uuid.New()
	submittedID := uuid.New()

	mustTx(t, tdb, func(tx db.Tx) error {
		if err := createWithdrawTestRow(t, ctx, tx, repo, requestedID, orphan, 30000, 1500, financerepo.WithdrawalStatusRequested); err != nil {
			return err
		}
		if err := createWithdrawTestRow(t, ctx, tx, repo, processingID, orphan, 40000, 2000, financerepo.WithdrawalStatusProcessing); err != nil {
			return err
		}
		return createWithdrawTestRow(t, ctx, tx, repo, submittedID, orphan, 50000, 2500, financerepo.WithdrawalStatusSubmitted)
	})
	// Reconciliation candidate needs submitted_at>0, gateway_reference_no!='',
	// submitted_at <= cutoff.
	// Deterministic "newest" order: the three Creates above run inside one
	// transaction and rapid time.Now() calls can share a microsecond, which
	// makes ORDER BY created_at DESC LIMIT 1 arbitrary. Pin explicit
	// timestamps so the newest-first assertion does not depend on clock
	// granularity.
	mustTx(t, tdb, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE withdrawals SET submitted_at = $1, gateway_reference_no = 'REF-ORPHAN-1'
			WHERE id = $2
		`, time.Now().Add(-time.Hour).Unix(), submittedID)
		if err != nil {
			return err
		}
		base := time.Now().Add(-time.Hour)
		for i, id := range []uuid.UUID{requestedID, processingID, submittedID} {
			if _, err := tx.Exec(ctx, `
				UPDATE withdrawals SET created_at = $1, updated_at = $1
				WHERE id = $2
			`, base.Add(time.Duration(i)*time.Second), id); err != nil {
				return err
			}
		}
		return nil
	})

	assertSeller := func(label string, got *financerepo.Withdrawal) {
		t.Helper()
		if got == nil {
			t.Fatalf("%s: got nil withdrawal", label)
		}
		if got.SellerAccountStatus != "active" {
			t.Fatalf("%s: SellerAccountStatus = %q, want active", label, got.SellerAccountStatus)
		}
		if got.SellerDeleted {
			t.Fatalf("%s: SellerDeleted = true, want false", label)
		}
	}

	// 1. ListWithFilters (admin list endpoint path).
	var listed []*financerepo.Withdrawal
	mustTx(t, tdb, func(tx db.Tx) error {
		var err error
		listed, err = repo.ListWithFilters(ctx, tx, financerepo.WithdrawalListFilters{Page: 1, PageSize: 20})
		return err
	})
	found := map[uuid.UUID]*financerepo.Withdrawal{}
	for _, w := range listed {
		found[w.ID] = w
	}
	for _, id := range []uuid.UUID{requestedID, processingID, submittedID} {
		w, ok := found[id]
		if !ok {
			t.Fatalf("ListWithFilters: missing orphan withdrawal %s (%d rows)", id, len(listed))
		}
		assertSeller("ListWithFilters", w)
	}

	// 2. GetByID (admin detail path).
	var byID *financerepo.Withdrawal
	mustTx(t, tdb, func(tx db.Tx) error {
		var err error
		byID, err = repo.GetByID(ctx, tx, requestedID)
		return err
	})
	assertSeller("GetByID", byID)

	// 3. GetBySellerID.
	var bySeller []*financerepo.Withdrawal
	mustTx(t, tdb, func(tx db.Tx) error {
		var err error
		bySeller, err = repo.GetBySellerID(ctx, tx, orphan)
		return err
	})
	if len(bySeller) != 3 {
		t.Fatalf("GetBySellerID: got %d rows, want 3", len(bySeller))
	}
	for _, w := range bySeller {
		assertSeller("GetBySellerID", w)
	}

	// 4. GetActiveBySellerID (all three rows are in-flight; newest first).
	var active *financerepo.Withdrawal
	mustTx(t, tdb, func(tx db.Tx) error {
		var err error
		active, err = repo.GetActiveBySellerID(ctx, tx, orphan)
		return err
	})
	if active == nil || active.ID != submittedID {
		t.Fatalf("GetActiveBySellerID: got %+v, want newest in-flight %s", active, submittedID)
	}
	assertSeller("GetActiveBySellerID", active)

	// 5. Worker: GetEligibleForSubmission.
	var eligible []*financerepo.Withdrawal
	mustTx(t, tdb, func(tx db.Tx) error {
		var err error
		eligible, err = repo.GetEligibleForSubmission(ctx, tx, 10)
		return err
	})
	efound := false
	for _, w := range eligible {
		if w.ID == processingID {
			efound = true
			assertSeller("GetEligibleForSubmission", w)
		}
	}
	if !efound {
		t.Fatalf("GetEligibleForSubmission: missing orphan PROCESSING row")
	}

	// 6. Worker: GetPendingSettlement.
	var pending []*financerepo.Withdrawal
	mustTx(t, tdb, func(tx db.Tx) error {
		var err error
		pending, err = repo.GetPendingSettlement(ctx, tx, 10)
		return err
	})
	pfound := false
	for _, w := range pending {
		if w.ID == submittedID {
			pfound = true
			assertSeller("GetPendingSettlement", w)
		}
	}
	if !pfound {
		t.Fatalf("GetPendingSettlement: missing orphan SUBMITTED row")
	}

	// 7. Worker: GetReconciliationCandidates.
	var recon []*financerepo.Withdrawal
	mustTx(t, tdb, func(tx db.Tx) error {
		var err error
		recon, err = repo.GetReconciliationCandidates(ctx, tx, time.Now().Unix(), 10)
		return err
	})
	rfound := false
	for _, w := range recon {
		if w.ID == submittedID {
			rfound = true
			assertSeller("GetReconciliationCandidates", w)
		}
	}
	if !rfound {
		t.Fatalf("GetReconciliationCandidates: missing orphan candidate row")
	}

	// Count path stays healthy.
	var total int64
	mustTx(t, tdb, func(tx db.Tx) error {
		var err error
		total, err = repo.CountWithFilters(ctx, tx, financerepo.WithdrawalListFilters{Page: 1, PageSize: 20})
		return err
	})
	if total < 3 {
		t.Fatalf("CountWithFilters: got %d, want >= 3", total)
	}
}

// TestWithdraw_ActiveSeller_StatusAndAvatarPassThrough proves the privacy
// invariant is preserved: a real active user still reads 'active' and the
// persisted avatar reference still passes through (fail-closed only applies
// to unknown/suspended/deleted).
func TestWithdraw_ActiveSeller_StatusAndAvatarPassThrough(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := financerepo.NewWithdrawRepository()

	seller := uuid.New()
	id := uuid.New()
	mustTx(t, tdb, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email) VALUES ($1, $2, $3)`,
			seller, seller.String(), seller.String()+"@test.local"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_profiles (user_id, username, avatar_url) VALUES ($1, $2, $3)`,
			seller, "seller1", "https://cdn.example.com/a.jpg"); err != nil {
			return err
		}
		return createWithdrawTestRow(t, ctx, tx, repo, id, seller, 30000, 1500, financerepo.WithdrawalStatusRequested)
	})

	var got *financerepo.Withdrawal
	mustTx(t, tdb, func(tx db.Tx) error {
		var err error
		got, err = repo.GetByID(ctx, tx, id)
		return err
	})
	if got.SellerAccountStatus != "active" {
		t.Fatalf("SellerAccountStatus = %q, want active", got.SellerAccountStatus)
	}
	if got.SellerDeleted {
		t.Fatalf("SellerDeleted = true, want false")
	}
	if got.SellerAvatar != "https://cdn.example.com/a.jpg" {
		t.Fatalf("SellerAvatar = %q, want persisted reference", got.SellerAvatar)
	}
}
