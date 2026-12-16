//go:build integration

package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// WITHDRAWAL SELLER + KYC GATES — Batch 5C proof
//
// RequestWithdrawal enforces, in order, GUARD 0 (account active), GUARD 1
// (seller identity: canonical IsSeller), GUARD 2 (KYC approved), then the
// financial gates. Every rejection below asserts the financial side effects
// are absent: no withdrawals row, no ledger reservation.
// ============================================================================

type stubSellerIdentity struct {
	isSeller bool
	err      error
}

func (s stubSellerIdentity) IsAdmin(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

func (s stubSellerIdentity) IsSeller(context.Context, uuid.UUID) (bool, error) {
	return s.isSeller, s.err
}

func (s stubSellerIdentity) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

type stubVerificationResult struct {
	verified bool
	reviewed bool
	err      error
}

func (g stubVerificationResult) IsUserVerifiedTx(context.Context, db.Tx, uuid.UUID) (bool, error) {
	return g.verified, g.err
}

func (g stubVerificationResult) IsReviewedBankAccountTx(context.Context, db.Tx, uuid.UUID, uuid.UUID) (bool, error) {
	return g.reviewed, g.err
}

type errAuthority struct{ err error }

func (a errAuthority) AssertSellerWithdrawalAllowed(context.Context, db.Tx, uuid.UUID, int64) (*SellerWithdrawableSummary, error) {
	return nil, a.err
}

func (a errAuthority) RecordWithdrawalRequest(context.Context, db.Tx, uuid.UUID, int64, int64, uuid.UUID) error {
	return a.err
}

func (a errAuthority) RecordWithdrawalCommit(context.Context, db.Tx, uuid.UUID, int64, int64, uuid.UUID) error {
	return a.err
}

func (a errAuthority) RecordWithdrawalReject(context.Context, db.Tx, uuid.UUID, int64, int64, uuid.UUID) error {
	return a.err
}

func (a errAuthority) RecordWithdrawalRestore(context.Context, db.Tx, uuid.UUID, int64, int64, uuid.UUID) error {
	return a.err
}

func (a errAuthority) RecordWithdrawalComplete(context.Context, db.Tx, uuid.UUID, int64, int64, uuid.UUID) error {
	return a.err
}

func assertNoWithdrawalSideEffects(t *testing.T, ctx context.Context, tdb *testdb.TestDB, sellerID uuid.UUID) {
	t.Helper()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		require.Equal(t, int64(0), countWithdrawalsBySeller(t, ctx, tx, sellerID))
		require.Equal(t, int64(0), countLedgerTransactionsByPrefix(t, ctx, tx, "withdrawal_request_"))
		require.Equal(t, int64(0), countLedgerEntries(t, ctx, tx))
		return nil
	}))
}

func TestWithdrawGates_RealDB_NonSellerRejectedWithoutSideEffects(t *testing.T) {
	tdb, svc, sellerID, _, cleanup := setupWithdrawalIntegrationService(t, 500000)
	defer cleanup()

	svc.roleChecker = stubSellerIdentity{isSeller: false}
	svc.verificationService = stubVerificationResult{verified: true, reviewed: true}

	ctx := context.Background()
	_, err := svc.RequestWithdrawal(ctx, CanonicalRequestWithdrawalInput{SellerID: sellerID, Amount: 100000})
	var notSeller *ErrSellerIdentityRequired
	require.True(t, errors.As(err, &notSeller), "never-seller must be rejected, got: %v", err)
	require.Equal(t, sellerID, notSeller.SellerID)

	assertNoWithdrawalSideEffects(t, ctx, tdb, sellerID)
}

func TestWithdrawGates_RealDB_SellerIdentityReadErrorFailsClosed(t *testing.T) {
	tdb, svc, sellerID, _, cleanup := setupWithdrawalIntegrationService(t, 500000)
	defer cleanup()

	svc.roleChecker = stubSellerIdentity{err: errors.New("seller identity store unavailable")}
	svc.verificationService = stubVerificationResult{verified: true, reviewed: true}

	ctx := context.Background()
	_, err := svc.RequestWithdrawal(ctx, CanonicalRequestWithdrawalInput{SellerID: sellerID, Amount: 100000})
	require.Error(t, err)
	require.Contains(t, err.Error(), "check seller identity")
	var notSeller *ErrSellerIdentityRequired
	require.False(t, errors.As(err, &notSeller), "read failure must not masquerade as a business denial")

	assertNoWithdrawalSideEffects(t, ctx, tdb, sellerID)
}

func TestWithdrawGates_RealDB_KYCNotApprovedRejectedWithoutSideEffects(t *testing.T) {
	for _, tc := range []struct {
		name     string
		verified bool
	}{
		{"not_submitted", false},
		{"pending_review", false},
		{"rejected", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tdb, svc, sellerID, _, cleanup := setupWithdrawalIntegrationService(t, 500000)
			defer cleanup()

			svc.verificationService = stubVerificationResult{verified: tc.verified, reviewed: true}

			ctx := context.Background()
			_, err := svc.RequestWithdrawal(ctx, CanonicalRequestWithdrawalInput{SellerID: sellerID, Amount: 100000})
			var notVerified *ErrSellerNotVerified
			require.True(t, errors.As(err, &notVerified), "non-approved KYC must be rejected, got: %v", err)

			assertNoWithdrawalSideEffects(t, ctx, tdb, sellerID)
		})
	}
}

func TestWithdrawGates_RealDB_KYCReadErrorFailsClosed(t *testing.T) {
	tdb, svc, sellerID, _, cleanup := setupWithdrawalIntegrationService(t, 500000)
	defer cleanup()

	svc.verificationService = stubVerificationResult{err: errors.New("verification store unavailable")}

	ctx := context.Background()
	_, err := svc.RequestWithdrawal(ctx, CanonicalRequestWithdrawalInput{SellerID: sellerID, Amount: 100000})
	require.Error(t, err)
	require.Contains(t, err.Error(), "check seller verification")
	var notVerified *ErrSellerNotVerified
	require.False(t, errors.As(err, &notVerified), "read failure must not masquerade as a business denial")

	assertNoWithdrawalSideEffects(t, ctx, tdb, sellerID)
}

func TestWithdrawGates_RealDB_AuthorityReadErrorFailsClosed(t *testing.T) {
	tdb, svc, sellerID, _, cleanup := setupWithdrawalIntegrationService(t, 500000)
	defer cleanup()

	svc.verificationService = stubVerificationResult{verified: true, reviewed: true}
	svc.SetCanonicalAuthority(errAuthority{err: errors.New("payable store unavailable")})

	ctx := context.Background()
	_, err := svc.RequestWithdrawal(ctx, CanonicalRequestWithdrawalInput{SellerID: sellerID, Amount: 100000})
	require.Error(t, err)

	assertNoWithdrawalSideEffects(t, ctx, tdb, sellerID)
}

func TestWithdrawGates_RealDB_CanonicalSellerIdentityEndToEnd(t *testing.T) {
	tdb, svc, sellerID, _, cleanup := setupWithdrawalIntegrationService(t, 500000)
	defer cleanup()
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())

	realChecker := auth.NewRoleCheckerDB(database, &mockAdminAuditLogger{})

	// An expired subscription still owns a subscription row: seller identity
	// holds, so payout stays available after expiry.
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO seller_subscriptions (
			user_id, status, started_at, expires_at, duration_days, amount_paid, payment_id
		) VALUES (
			$1, 'expired', NOW() - INTERVAL '60 days', NOW() - INTERVAL '30 days', 30, 99000, $2
		)
	`, sellerID, uuid.New())
	require.NoError(t, err)

	svc.roleChecker = realChecker
	svc.verificationService = stubVerificationResult{verified: true, reviewed: true}
	out, err := svc.RequestWithdrawal(ctx, CanonicalRequestWithdrawalInput{SellerID: sellerID, Amount: 100000})
	require.NoError(t, err, "expired seller with approved KYC must be allowed to withdraw")
	require.NotNil(t, out)

	// A user with no subscription row is not a seller, even with balance.
	neverSeller := uuid.New()
	_, err = svc.RequestWithdrawal(ctx, CanonicalRequestWithdrawalInput{SellerID: neverSeller, Amount: 100000})
	var notSeller *ErrSellerIdentityRequired
	require.True(t, errors.As(err, &notSeller), "never-seller must be rejected by the canonical identity query")
}
