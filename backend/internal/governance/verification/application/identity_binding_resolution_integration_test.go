//go:build integration

package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// TestResolveConflictingBinding_SurfacesDeletedOwnerForReview proves the
// canonical anti-abuse resolution path: a NIK fingerprint verified by account
// A stays bound to A after A is soft-deleted, and a second account B that
// submits the same NIK resolves to A's binding so reviewers can reach A's
// sanction records through the existing user_id-keyed queries.
func TestResolveConflictingBinding_SurfacesDeletedOwnerForReview(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	repo := repository.NewUserVerificationRepository()
	svc := NewVerificationService(tdb, repo, nil, nil, verificationAllowAllAuthorizer{})

	fingerprint := strings.Repeat("d", 64)
	userA := approvalPendingUser(t, tdb, repo, fingerprint)
	userB := approvalPendingUser(t, tdb, repo, fingerprint)

	// Bind the fingerprint to A via direct approval-path insert (same
	// statement semantics as BindNIKTx at approval).
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := repo.BindNIKTx(ctx, tx, fingerprint, userA, time.Now())
		return err
	}); err != nil {
		t.Fatalf("bind A: %v", err)
	}

	// Sanction rows keyed by A's user_id (the only sanction authority).
	violationID := uuid.New()
	if _, err := tdb.Pool().Exec(ctx, `
		INSERT INTO commerce_violations (id, user_id, violation_type, source_type, source_id, reason)
		VALUES ($1, $2, 'test', 'test', $3, 'resolution proof')
	`, violationID, userA, uuid.New()); err != nil {
		t.Fatalf("insert violation: %v", err)
	}
	if _, err := tdb.Pool().Exec(ctx, `
		INSERT INTO commerce_restrictions (user_id, restricted_until, last_violation_id)
		VALUES ($1, now() + interval '1 day', $2)
	`, userA, violationID); err != nil {
		t.Fatalf("insert restriction: %v", err)
	}

	// Soft-delete A, mirroring SelfDeleteAccount (deleted_at only, no purge).
	if _, err := tdb.Pool().Exec(ctx,
		`UPDATE users SET deleted_at = NOW() WHERE id = $1`, userA); err != nil {
		t.Fatalf("soft-delete A: %v", err)
	}

	// B's submission conflicts with A's permanent binding.
	conflict, err := svc.ResolveConflictingBinding(ctx, userB)
	if err != nil {
		t.Fatalf("resolve conflict for B: %v", err)
	}
	if conflict == nil {
		t.Fatal("expected conflicting binding for B, got nil")
	}
	if conflict.UserID != userA {
		t.Fatalf("conflict owner = %s, want deleted account %s", conflict.UserID, userA)
	}

	// A's sanction records remain reachable through the resolved binding.
	var count int
	if err := tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM commerce_restrictions WHERE user_id = $1`,
		conflict.UserID).Scan(&count); err != nil {
		t.Fatalf("read restrictions of bound owner: %v", err)
	}
	if count != 1 {
		t.Fatalf("restrictions for bound owner = %d, want 1", count)
	}
	if err := tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM commerce_violations WHERE user_id = $1`,
		conflict.UserID).Scan(&count); err != nil {
		t.Fatalf("read violations of bound owner: %v", err)
	}
	if count != 1 {
		t.Fatalf("violations for bound owner = %d, want 1", count)
	}

	// The owner itself reports no conflict.
	self, err := svc.ResolveConflictingBinding(ctx, userA)
	if err != nil {
		t.Fatalf("resolve for owner A: %v", err)
	}
	if self != nil {
		t.Fatal("owner must not conflict with its own binding")
	}
}

// TestResolveConflictingBinding_NoNIKSubmittedReturnsNil locks the
// fail-open contract: accounts that never submitted a NIK (including all
// non-KYC accounts, which must never be multi-account profiled) resolve to
// nil without error.
func TestResolveConflictingBinding_NoNIKSubmittedReturnsNil(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	repo := repository.NewUserVerificationRepository()
	svc := NewVerificationService(tdb, repo, nil, nil, verificationAllowAllAuthorizer{})

	userID := approvalTestUser(t, tdb)
	if _, err := tdb.Pool().Exec(ctx, `
		INSERT INTO user_verifications (id, user_id, status, full_name)
		VALUES ($1, $2, 'pending_review', 'Budi Santoso')
	`, uuid.New(), userID); err != nil {
		t.Fatalf("insert pending verification: %v", err)
	}

	got, err := svc.ResolveConflictingBinding(ctx, userID)
	if err != nil {
		t.Fatalf("resolve without NIK: %v", err)
	}
	if got != nil {
		t.Fatal("account without submitted NIK must resolve to nil")
	}
}

// TestFindBindingByFingerprint_AbsentReturnsNil locks the read-path contract
// for never-verified fingerprints.
func TestFindBindingByFingerprint_AbsentReturnsNil(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	repo := repository.NewUserVerificationRepository()

	var got *repository.IdentityBinding
	if err := tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		got, err = repo.FindBindingByFingerprint(ctx, tx, strings.Repeat("e", 64))
		return err
	}); err != nil {
		t.Fatalf("find absent binding: %v", err)
	}
	if got != nil {
		t.Fatal("absent fingerprint must resolve to nil")
	}
}
