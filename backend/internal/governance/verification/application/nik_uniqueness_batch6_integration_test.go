//go:build integration

package application

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// BATCH 6 — NIK UNIQUENESS: approval-level proofs
//
// The canonical binding (verified_nik_bindings.fingerprint PRIMARY KEY,
// BindNIKTx inside the approval transaction) is the only NIK authority.
// These tests exercise the FULL ApproveVerification path — not just the
// repository primitive — for the two scenarios the batch calls out:
// concurrent approvals and account deletion.
// ============================================================================

func TestApproveVerification_ConcurrentApprovalsAllowExactlyOneApproved(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	repo := repository.NewUserVerificationRepository()
	docRepo := repository.NewVerificationDocumentRepository()
	svc := NewVerificationService(tdb, repo, nil, nil, verificationAllowAllAuthorizer{})
	svc.SetApprovalGuards(docRepo, repo)

	fingerprint := strings.Repeat("f", 64)
	userA := approvalPendingUser(t, tdb, repo, fingerprint)
	userB := approvalPendingUser(t, tdb, repo, fingerprint)
	adminID := approvalTestUser(t, tdb)

	start := make(chan struct{})
	type result struct {
		user uuid.UUID
		err  error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for _, u := range []uuid.UUID{userA, userB} {
		wg.Add(1)
		go func(userID uuid.UUID) {
			defer wg.Done()
			<-start
			results <- result{user: userID, err: svc.ApproveVerification(ctx, userID, adminID)}
		}(u)
	}
	close(start)
	wg.Wait()
	close(results)

	var wins, losses int
	var winner uuid.UUID
	for r := range results {
		if r.err == nil {
			wins++
			winner = r.user
		} else {
			var dup *ErrNIKAlreadyVerified
			if !errors.As(r.err, &dup) {
				t.Fatalf("loser must fail with ErrNIKAlreadyVerified, got %v", r.err)
			}
			losses++
		}
	}
	require.Equal(t, 1, wins, "exactly one concurrent approval must succeed")
	require.Equal(t, 1, losses, "exactly one concurrent approval must be rejected")

	// The binding belongs to the winner.
	var owner uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT user_id FROM verified_nik_bindings WHERE fingerprint = $1
	`, fingerprint).Scan(&owner))
	require.Equal(t, winner, owner, "binding must belong to the approved account")

	// The loser is unchanged: still pending_review, nik_verified_at NULL.
	loser := userA
	if winner == userA {
		loser = userB
	}
	var status string
	var nikAt *string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT status::text, nik_verified_at::text FROM user_verifications WHERE user_id = $1
	`, loser).Scan(&status, &nikAt))
	require.Equal(t, string(entity.StatusPendingReview), status, "loser must stay pending_review")
	require.Nil(t, nikAt, "loser nik_verified_at must remain NULL")

	var winnerStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT status::text FROM user_verifications WHERE user_id = $1
	`, winner).Scan(&winnerStatus))
	require.Equal(t, string(entity.StatusApproved), winnerStatus, "winner must be approved")
}

func TestApproveVerification_BindingSurvivesSoftAndHardDelete(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	repo := repository.NewUserVerificationRepository()
	docRepo := repository.NewVerificationDocumentRepository()
	svc := NewVerificationService(tdb, repo, nil, nil, verificationAllowAllAuthorizer{})
	svc.SetApprovalGuards(docRepo, repo)

	fingerprint := strings.Repeat("9", 64)
	userA := approvalPendingUser(t, tdb, repo, fingerprint)
	userB := approvalPendingUser(t, tdb, repo, fingerprint)
	adminID := approvalTestUser(t, tdb)

	require.NoError(t, svc.ApproveVerification(ctx, userA, adminID), "approve A")

	// Soft delete A (the only supported account deletion path).
	_, err := tdb.Pool().Exec(ctx, `UPDATE users SET deleted_at = NOW() WHERE id = $1`, userA)
	require.NoError(t, err)

	err = svc.ApproveVerification(ctx, userB, adminID)
	var dup *ErrNIKAlreadyVerified
	require.True(t, errors.As(err, &dup), "B must be rejected while A is soft-deleted, got %v", err)

	// Hard delete A: user_verifications cascades, the binding must not.
	_, err = tdb.Pool().Exec(ctx, `DELETE FROM users WHERE id = $1`, userA)
	require.NoError(t, err)

	var owner uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT user_id FROM verified_nik_bindings WHERE fingerprint = $1
	`, fingerprint).Scan(&owner), "binding must survive hard delete")
	require.Equal(t, userA, owner, "binding must still belong to deleted account A")

	err = svc.ApproveVerification(ctx, userB, adminID)
	require.True(t, errors.As(err, &dup), "B must still be rejected after A is hard-deleted, got %v", err)

	var statusB string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT status::text FROM user_verifications WHERE user_id = $1
	`, userB).Scan(&statusB))
	require.Equal(t, string(entity.StatusPendingReview), statusB, "B must stay pending_review")
}
