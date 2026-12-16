package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/pkg/db"
)

type stubBidderKYCGuard struct {
	approved bool
	err      error
	called   bool
	userID   uuid.UUID
}

func (g *stubBidderKYCGuard) IsUserVerifiedTx(
	_ context.Context, _ db.Tx, userID uuid.UUID,
) (bool, error) {
	g.called = true
	g.userID = userID
	return g.approved, g.err
}

// stubBidAccumulationRepo is the canonical completed-purchase accumulation
// authority the Bid path now consumes (the same interface used by Buy).
type stubBidAccumulationRepo struct {
	orderrepository.OrderRepository
	prior   int64
	err     error
	called  bool
	buyerID uuid.UUID
}

func (r *stubBidAccumulationRepo) SumCompletedBuyerFundedBaseTx(
	_ context.Context, _ db.Tx, buyerID, _ uuid.UUID,
) (int64, error) {
	r.called = true
	r.buyerID = buyerID
	return r.prior, r.err
}

func newBidKYCTestService(prior int64, guard BidderKYCGuard) (*AuctionService, *stubBidAccumulationRepo) {
	repo := &stubBidAccumulationRepo{prior: prior}
	return &AuctionService{orderRepo: repo, bidderKYCGuard: guard}, repo
}

func TestEnforceBidderKYC_ApprovedAllowsAtThreshold(t *testing.T) {
	guard := &stubBidderKYCGuard{approved: true}
	svc, repo := newBidKYCTestService(500_000, guard)
	bidderID := uuid.New()

	require.NoError(t, svc.enforceBidderKYC(context.Background(), &idempotencySpyTx{}, bidderID, 500_000))
	assert.True(t, guard.called)
	assert.Equal(t, bidderID, guard.userID)
	assert.True(t, repo.called)

	// The read-only preflight consumes the SAME rule: approved → not required.
	required, err := svc.EvaluateBidderKYC(context.Background(), &idempotencySpyTx{}, bidderID, 500_000)
	require.NoError(t, err)
	assert.False(t, required)
}

func TestEvaluateBidderKYC_AllNonApprovedStatesRequireKYCAtThreshold(t *testing.T) {
	for _, state := range []string{
		"not_submitted", "pending_review", "needs_resubmission", "rejected",
		"suspended", "revoked", "under_investigation", "missing_row",
	} {
		t.Run(state, func(t *testing.T) {
			guard := &stubBidderKYCGuard{approved: false}
			svc, _ := newBidKYCTestService(500_000, guard)
			required, err := svc.EvaluateBidderKYC(context.Background(), &idempotencySpyTx{}, uuid.New(), 500_000)
			require.NoError(t, err)
			assert.True(t, required)
		})
	}
}

func TestEvaluateBidderKYC_BelowThresholdNeedsNoKYC(t *testing.T) {
	// 700k completed + 200k proposed bid = 900k — below Rp1,000,000.
	guard := &stubBidderKYCGuard{approved: false}
	svc, _ := newBidKYCTestService(700_000, guard)

	required, err := svc.EvaluateBidderKYC(context.Background(), &idempotencySpyTx{}, uuid.New(), 200_000)
	require.NoError(t, err)
	assert.False(t, required, "a below-threshold bid must not require KYC")
	assert.False(t, guard.called, "the KYC authority is not needed below the threshold")

	require.NoError(t, svc.enforceBidderKYC(context.Background(), &idempotencySpyTx{}, uuid.New(), 200_000))
}

func TestEvaluateBidderKYC_ReadFailureAndMissingDependenciesFailClosed(t *testing.T) {
	readErr := errors.New("db unavailable")

	t.Run("accumulation read error", func(t *testing.T) {
		svc, _ := newBidKYCTestService(0, &stubBidderKYCGuard{approved: true})
		svc.orderRepo.(*stubBidAccumulationRepo).err = readErr
		_, err := svc.EvaluateBidderKYC(context.Background(), &idempotencySpyTx{}, uuid.New(), 1_000_000)
		require.ErrorIs(t, err, readErr)
	})

	t.Run("kcy authority read error", func(t *testing.T) {
		svc, _ := newBidKYCTestService(500_000, &stubBidderKYCGuard{err: readErr})
		_, err := svc.EvaluateBidderKYC(context.Background(), &idempotencySpyTx{}, uuid.New(), 500_000)
		require.ErrorIs(t, err, readErr)
	})

	t.Run("missing guard at threshold", func(t *testing.T) {
		svc, _ := newBidKYCTestService(500_000, nil)
		_, err := svc.EvaluateBidderKYC(context.Background(), &idempotencySpyTx{}, uuid.New(), 500_000)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "KYC guard not configured")
	})

	t.Run("missing accumulation repository", func(t *testing.T) {
		svc := &AuctionService{bidderKYCGuard: &stubBidderKYCGuard{approved: true}}
		_, err := svc.EvaluateBidderKYC(context.Background(), &idempotencySpyTx{}, uuid.New(), 1_000_000)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "accumulation repository not configured")
	})
}

func TestEnforceBidderKYC_AllNonApprovedStatesDenied(t *testing.T) {
	for _, state := range []string{
		"not_submitted", "pending_review", "needs_resubmission", "rejected",
		"suspended", "revoked", "under_investigation", "missing_row",
	} {
		t.Run(state, func(t *testing.T) {
			// The canonical authority returns false for every non-approved
			// lifecycle state and for a missing row.
			guard := &stubBidderKYCGuard{approved: false}
			svc, _ := newBidKYCTestService(500_000, guard)
			err := svc.enforceBidderKYC(context.Background(), &idempotencySpyTx{}, uuid.New(), 500_000)
			require.ErrorIs(t, err, verificationEntity.ErrKYCRequired)
		})
	}
}

func TestEnforceBidderKYC_ReadFailurePropagates(t *testing.T) {
	readErr := errors.New("db unavailable")
	guard := &stubBidderKYCGuard{err: readErr}
	svc, _ := newBidKYCTestService(500_000, guard)

	err := svc.enforceBidderKYC(context.Background(), &idempotencySpyTx{}, uuid.New(), 500_000)
	require.Error(t, err)
	assert.ErrorIs(t, err, readErr)
	assert.NotErrorIs(t, err, verificationEntity.ErrKYCRequired)
}

func TestEnforceBidderKYC_FailsClosedWithoutGuardAtThreshold(t *testing.T) {
	svc, _ := newBidKYCTestService(500_000, nil)
	err := svc.enforceBidderKYC(context.Background(), &idempotencySpyTx{}, uuid.New(), 500_000)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "KYC guard not configured")
}

// The KYC decision consumes the caller-supplied candidate bid amount and adds
// it to the DB accumulation — never a client-computed lifetime total.
func TestEvaluateBidderKYC_UsesProposedBidAmount(t *testing.T) {
	guard := &stubBidderKYCGuard{approved: false}
	svc, repo := newBidKYCTestService(700_000, guard)
	bidderID := uuid.New()

	required, err := svc.EvaluateBidderKYC(context.Background(), &idempotencySpyTx{}, bidderID, 200_000)
	require.NoError(t, err)
	assert.False(t, required)
	assert.Equal(t, bidderID, repo.buyerID)

	required, err = svc.EvaluateBidderKYC(context.Background(), &idempotencySpyTx{}, bidderID, 300_000)
	require.NoError(t, err)
	assert.True(t, required, "700k + 300k reaches the canonical threshold")
}

// Idempotent replay changes nothing, so it returns the persisted bid even if
// the user's KYC changed later; it never inserts a new bid.
func TestPlaceBid_ReplayReturnsPersistedBidWithoutMutation(t *testing.T) {
	svc := newMinimalAuctionService() // no KYC guard: replay must not need it
	existingID := uuid.New()
	spy := &idempotencySpyTx{row: &bidRowFound{id: existingID, amount: 15_000}}

	got, err := svc.PlaceBid(context.Background(), spy, PlaceBidInput{
		AuctionID:      uuid.New(),
		BidderID:       uuid.New(),
		Amount:         15_000,
		IdempotencyKey: "retry-key",
	})

	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, existingID, got.ID)
}
