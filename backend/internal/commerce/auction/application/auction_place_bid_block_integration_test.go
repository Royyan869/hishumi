//go:build integration

package application

// BLOCK CONVERGENCE — BID PLACEMENT (runtime proof against real Postgres).
//
// Proves the bilateral Block invariant at the AuctionService.PlaceBid
// mutation boundary (lock + check + insert in one tx):
//
//   - no block → bid accepted (baseline);
//   - block in either direction → bid denied with the stable denial, and the
//     denial leaves no bid row, no auction mutation, and no outbox event;
//   - block-check infrastructure failure → bid fails closed;
//   - a bid committed before Block remains valid (row + winner intact);
//   - serialization: a bid tx holding the pair lock commits before a racing
//     Block; a Block committed first makes a later bid fail.
//
// The canonical social repository is the authority, exactly as production
// wires it. Only identity-irrelevant gates are stubbed (account status,
// seller market authority, KYC approval).

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	commerceShared "github.com/hishumi/backend/internal/commerce/shared"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	socialApp "github.com/hishumi/backend/internal/social/graph/application"
	socialRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// failingBlockAuthorityStub simulates a block-authority infrastructure
// failure: every read errors, so the mutation must fail closed.
type failingBlockAuthorityStub struct{}

func (failingBlockAuthorityStub) AcquireFollowLock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) error {
	return nil
}

func (failingBlockAuthorityStub) ExistsBlock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error) {
	return false, assert.AnError
}

func (failingBlockAuthorityStub) GetBlockEpisode(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (*time.Time, bool, error) {
	return nil, false, assert.AnError
}

func newBlockBidService(t *testing.T, database *db.DB) *AuctionService {
	t.Helper()
	svc := NewAuctionService(
		noopAccountStatusForRevalidation{},
		nil,
		nil,
		nil,
		nil,
		outboxRepo.NewOutboxRepository(database),
		nil,
		auctionRoleCheckerStub{hasCapability: true, accountAuthorityOverride: boolPtr(true)},
		nil,
		zap.NewNop(),
	)
	svc.SetBidderKYCGuard(approvedBidderKYCStub{})
	// BLOCK ENFORCEMENT: canonical authority, exactly as production wires it.
	wireTestBlockGuard(svc)
	svc.SetCommerceGovRepository(commercegovrepo.NewRepository())
	return svc
}

func insertTestBlock(t *testing.T, ctx context.Context, database *db.DB, blockerID, blockedID uuid.UUID) {
	t.Helper()
	_, err := database.Pool().Exec(ctx,
		`INSERT INTO user_blocks (blocker_id, blocked_id) VALUES ($1, $2)`,
		blockerID, blockedID)
	require.NoError(t, err)
}

func bidCountFor(t *testing.T, ctx context.Context, database *db.DB, auctionID uuid.UUID) int {
	t.Helper()
	return auctionBidCount(t, ctx, database, auctionID)
}

func outboxCountForAuction(t *testing.T, ctx context.Context, database *db.DB, auctionID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, database.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox WHERE aggregate_id = $1`, auctionID).Scan(&n))
	return n
}

func currentBidState(t *testing.T, ctx context.Context, database *db.DB, auctionID uuid.UUID) (*int64, *uuid.UUID) {
	t.Helper()
	var bid *int64
	var winner *uuid.UUID
	require.NoError(t, database.Pool().QueryRow(ctx,
		`SELECT current_bid, current_winner_id FROM auctions WHERE id = $1`, auctionID).Scan(&bid, &winner))
	return bid, winner
}

func seedBlockBidFixture(t *testing.T, ctx context.Context, database *db.DB) (sellerID, bidderID, auctionID uuid.UUID) {
	t.Helper()
	sellerID, bidderID = uuid.New(), uuid.New()
	seedQ1Users(t, ctx, database, sellerID, bidderID)
	auctionID = seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))
	return sellerID, bidderID, auctionID
}

func placeTestBid(t *testing.T, ctx context.Context, database *db.DB, svc *AuctionService, auctionID, bidderID uuid.UUID, amount int64, key string) error {
	t.Helper()
	return database.WithTx(ctx, func(tx db.Tx) error {
		_, err := svc.PlaceBid(ctx, tx, PlaceBidInput{
			AuctionID:      auctionID,
			BidderID:       bidderID,
			Amount:         amount,
			IdempotencyKey: key,
		})
		return err
	})
}

// No block → bid accepted.
func TestPlaceBid_Block_NoBlock_Succeeds(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	svc := newBlockBidService(t, database)

	sellerID, bidderID, auctionID := seedBlockBidFixture(t, ctx, database)
	_ = sellerID

	require.NoError(t, placeTestBid(t, ctx, database, svc, auctionID, bidderID, 10000, "noblock-1"))
	require.Equal(t, 1, bidCountFor(t, ctx, database, auctionID))
	bid, winner := currentBidState(t, ctx, database, auctionID)
	require.NotNil(t, bid)
	require.Equal(t, int64(10000), *bid)
	require.NotNil(t, winner)
	require.Equal(t, bidderID, *winner)
}

// Seller blocks bidder → bid denied, no side effects.
func TestPlaceBid_Block_SellerBlocksBidder_Denied(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	svc := newBlockBidService(t, database)

	sellerID, bidderID, auctionID := seedBlockBidFixture(t, ctx, database)
	insertTestBlock(t, ctx, database, sellerID, bidderID)

	err := placeTestBid(t, ctx, database, svc, auctionID, bidderID, 10000, "blocked-1")
	require.Error(t, err)
	var blockedErr *commerceShared.BlockedByRelationshipError
	require.ErrorAs(t, err, &blockedErr, "denial must be the stable typed denial, never a generic error")

	require.Equal(t, 0, bidCountFor(t, ctx, database, auctionID), "denied bid must persist no row")
	bid, winner := currentBidState(t, ctx, database, auctionID)
	require.Nil(t, bid, "denied bid must not move the auction")
	require.Nil(t, winner)
	require.Equal(t, 0, outboxCountForAuction(t, ctx, database, auctionID), "denied bid must emit no outbox event")
}

// Bidder blocks seller → same denial (bilateral, no directional exemption).
func TestPlaceBid_Block_BidderBlocksSeller_Denied(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	svc := newBlockBidService(t, database)

	sellerID, bidderID, auctionID := seedBlockBidFixture(t, ctx, database)
	insertTestBlock(t, ctx, database, bidderID, sellerID)

	err := placeTestBid(t, ctx, database, svc, auctionID, bidderID, 10000, "blocked-2")
	require.Error(t, err)
	var blockedErr *commerceShared.BlockedByRelationshipError
	require.ErrorAs(t, err, &blockedErr)
	require.Equal(t, 0, bidCountFor(t, ctx, database, auctionID))
}

// Block-authority failure → bid fails closed (never an implicit pass).
func TestPlaceBid_Block_AuthorityFailure_FailsClosed(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	svc := newBlockBidService(t, database)
	svc.SetBlockGuard(failingBlockAuthorityStub{})

	_, bidderID, auctionID := seedBlockBidFixture(t, ctx, database)

	err := placeTestBid(t, ctx, database, svc, auctionID, bidderID, 10000, "failclosed-1")
	require.Error(t, err)
	var blockedErr *commerceShared.BlockedByRelationshipError
	require.NotErrorAs(t, err, &blockedErr, "infrastructure failure is not a block denial (500-class, not 403)")
	require.Equal(t, 0, bidCountFor(t, ctx, database, auctionID))
	require.Equal(t, 0, outboxCountForAuction(t, ctx, database, auctionID))
}

// A bid committed before Block remains valid: row + winner intact, and a
// later bid from the now-blocked bidder is denied.
func TestPlaceBid_Block_PreBlockBid_RemainsValid(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	svc := newBlockBidService(t, database)

	sellerID, bidderID, auctionID := seedBlockBidFixture(t, ctx, database)
	require.NoError(t, placeTestBid(t, ctx, database, svc, auctionID, bidderID, 10000, "preblock-1"))

	insertTestBlock(t, ctx, database, sellerID, bidderID)

	require.Equal(t, 1, bidCountFor(t, ctx, database, auctionID), "pre-block bid must not be deleted by Block")
	bid, winner := currentBidState(t, ctx, database, auctionID)
	require.NotNil(t, bid)
	require.Equal(t, int64(10000), *bid)
	require.NotNil(t, winner)
	require.Equal(t, bidderID, *winner)

	err := placeTestBid(t, ctx, database, svc, auctionID, bidderID, 11000, "postblock-1")
	require.Error(t, err)
	var blockedErr *commerceShared.BlockedByRelationshipError
	require.ErrorAs(t, err, &blockedErr)
	require.Equal(t, 1, bidCountFor(t, ctx, database, auctionID))
}

// Serialization, bid-first: a bid tx holding the pair lock commits before a
// racing Block; the Block waits and commits after; the bid stands.
func TestPlaceBid_Block_Concurrency_BidFirst_BlockWaits(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	svc := newBlockBidService(t, database)

	sellerID, bidderID, auctionID := seedBlockBidFixture(t, ctx, database)
	socialSvc := socialApp.NewSocialService(database, socialRepo.NewSocialRepository(), outboxRepo.NewOutboxRepository(database))

	lockHeld := make(chan struct{})
	bidPlaced := make(chan struct{})
	allowCommit := make(chan struct{})
	blockResult := make(chan error, 1)
	go func() {
		<-lockHeld
		blockResult <- socialSvc.Block(ctx, sellerID, bidderID)
	}()
	// Once the bid is placed (still uncommitted), the racing Block must still
	// be waiting on the pair lock; only then release the bid tx to commit.
	go func() {
		<-bidPlaced
		select {
		case berr := <-blockResult:
			blockResult <- berr
		case <-time.After(300 * time.Millisecond):
		}
		close(allowCommit)
	}()

	err := database.WithTx(ctx, func(tx db.Tx) error {
		// Hold the canonical pair lock, exactly as the bid mutation does.
		if lerr := socialRepo.NewSocialRepository().AcquireFollowLock(ctx, tx, bidderID, sellerID); lerr != nil {
			return lerr
		}
		close(lockHeld)
		// Give Block a chance to start and block on the advisory lock.
		select {
		case berr := <-blockResult:
			require.NoError(t, berr)
			t.Fatal("Block must not complete while the bid tx still holds the pair lock")
		case <-time.After(500 * time.Millisecond):
		}
		if _, perr := svc.PlaceBid(ctx, tx, PlaceBidInput{
			AuctionID:      auctionID,
			BidderID:       bidderID,
			Amount:         10000,
			IdempotencyKey: "race-bid-first",
		}); perr != nil {
			return perr
		}
		close(bidPlaced)
		<-allowCommit
		return nil
	})
	require.NoError(t, err)
	require.NoError(t, <-blockResult, "racing Block must complete after the bid tx commits")

	require.Equal(t, 1, bidCountFor(t, ctx, database, auctionID), "bid committed first must stand")
	var blockRows int
	require.NoError(t, database.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM user_blocks WHERE (blocker_id = $1 AND blocked_id = $2) OR (blocker_id = $2 AND blocked_id = $1)`,
		sellerID, bidderID).Scan(&blockRows))
	require.Equal(t, 1, blockRows, "racing Block must commit after the bid tx")
}

// Serialization, block-first: a committed Block makes a later bid fail.
func TestPlaceBid_Block_Concurrency_BlockFirst_BidDenied(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	svc := newBlockBidService(t, database)

	sellerID, bidderID, auctionID := seedBlockBidFixture(t, ctx, database)
	socialSvc := socialApp.NewSocialService(database, socialRepo.NewSocialRepository(), outboxRepo.NewOutboxRepository(database))
	require.NoError(t, socialSvc.Block(ctx, sellerID, bidderID))

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = placeTestBid(t, ctx, database, svc, auctionID, bidderID, int64(10000+i*1000), "race-block-first")
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		require.Error(t, err)
		var blockedErr *commerceShared.BlockedByRelationshipError
		require.ErrorAs(t, err, &blockedErr)
	}
	require.Equal(t, 0, bidCountFor(t, ctx, database, auctionID))
}
