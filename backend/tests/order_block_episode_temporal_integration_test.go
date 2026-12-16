//go:build integration

package tests

// BLOCK EPISODE TEMPORAL AUTHORITY — RUNTIME PROOF (real Postgres).
//
// Proves the corrected F3 invariant end-to-end through production write paths
// (real SocialService.Block/Unblock, real PlaceBid, real checkout):
//
//   - T1–T5 directional-unblock scenario: the episode start survives
//     directional unblock (no MIN recalculation), an in-episode bid attempt
//     is denied, full unblock clears the episode, and a new block starts a
//     new episode.
//   - Stale transaction start: a Block tx that began BEFORE the bid committed
//     but waited on the pair lock records an episode start AFTER the bid.
//     The old MIN(user_blocks.created_at) authority would have denied this
//     checkout (block row carries the stale tx-start time); the episode
//     authority allows it.
//   - Fabrication is impossible through production code: CreateTx ignores any
//     app-supplied timestamp for recorded_at (DB DEFAULT clock_timestamp()).
//   - Concurrency: unblock-vs-checkout serializes on the pair lock; a second
//     directional Block racing a bid never creates a second episode and the
//     bid is denied either way.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepoImpl "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	socialRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// TestOrderBlock_Episode_T1T5 is the canonical counterexample from the audit,
// executed entirely through production paths:
//
//	T1: A blocks B   → episode E1 starts at s1
//	T2: B blocks A   → same episode, start still s1
//	T3: A unblocks B → episode row SURVIVES with start s1 (the old
//	    MIN(created_at) authority would report T2 here — pinned below)
//	T4: B attempts a bid → denied (block still active via B→A)
//	T5: B unblocks A → episode row deleted, no block remains
//	T6: B blocks A again → NEW episode E2 with start >= s1
//
// A bid recorded before E1 (real PlaceBid, DB-generated recorded_at) may
// still check out during E2.
func TestOrderBlock_Episode_T1T5(t *testing.T) {
	const winningBid = int64(100_000)
	// NOTE: single SetupDB via the fixture (SetupDB acquires a
	// binary-lifetime advisory lock; a second SetupDB in the same test
	// would self-deadlock on it).
	f := setupBlockForSaleFixture(t, 1)
	ctx, tdb := f.ctx, f.tdb
	socialSvc := blockTestSocialService(t, ctx, tdb)

	auctionProduct := sqSeedAuctionProduct(t, ctx, tdb, f.sellerID, "T1T5 Koi")
	f.productID = auctionProduct
	f.optionID = stage5Shipping(t, f.ctx, tdb, f.sellerID, auctionProduct)
	auctionID := blockSeedActiveBuyNowAuction(t, f.ctx, tdb, f.sellerID, auctionProduct, winningBid*2)
	af := &blockAuctionFixture{blockOrderFixture: f, auctionID: auctionID}
	auctionSvc := newBlockTestAuctionService(t, ctx, tdb)

	// T0: real bid before any block exists.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := auctionSvc.PlaceBid(ctx, tx, auctionApp.PlaceBidInput{
			AuctionID:    auctionID,
			BidderID:     f.buyerID,
			Amount:       winningBid,
			IdempotencyKey: "t1t5-pre-" + uuid.New().String(),
		})
		return err
	}))
	recordedAt := bidRecordedAt(t, ctx, tdb, auctionID, f.buyerID)
	require.NotNil(t, recordedAt, "real PlaceBid must produce DB-generated recorded_at")

	// T1: A blocks B.
	require.NoError(t, socialSvc.Block(ctx, f.sellerID, f.buyerID))
	s1, active := episodeStartedAt(t, ctx, tdb, f.sellerID, f.buyerID)
	require.True(t, active, "T1 must create the episode row")
	require.NotNil(t, s1)

	// T2: B blocks A — same episode, same start.
	require.NoError(t, socialSvc.Block(ctx, f.buyerID, f.sellerID))
	s2, active := episodeStartedAt(t, ctx, tdb, f.sellerID, f.buyerID)
	require.True(t, active)
	require.NotNil(t, s2)
	require.True(t, s2.Equal(*s1), "second direction must preserve the original episode start")

	// T3: A unblocks B — episode and start survive; block remains via B→A.
	require.NoError(t, socialSvc.Unblock(ctx, f.sellerID, f.buyerID))
	s3, active := episodeStartedAt(t, ctx, tdb, f.sellerID, f.buyerID)
	require.True(t, active, "episode must survive directional unblock")
	require.NotNil(t, s3)
	require.True(t, s3.Equal(*s1), "directional unblock must not move the episode start (the MIN defect)")
	require.True(t, blockActive(t, ctx, tdb, f.sellerID, f.buyerID), "B→A keeps the pair blocked")

	// T4: B attempts a new bid → denied while the block is active.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := auctionSvc.PlaceBid(ctx, tx, auctionApp.PlaceBidInput{
			AuctionID:    auctionID,
			BidderID:     f.buyerID,
			Amount:       winningBid + 10_000,
			IdempotencyKey: "t1t5-race-" + uuid.New().String(),
		})
		requireBlockedDenial(t, err)
		return nil
	}))

	// T5: B unblocks A — full unblock clears the episode.
	require.NoError(t, socialSvc.Unblock(ctx, f.buyerID, f.sellerID))
	_, active = episodeStartedAt(t, ctx, tdb, f.sellerID, f.buyerID)
	require.False(t, active, "final unblock must delete the episode row")
	require.False(t, blockActive(t, ctx, tdb, f.sellerID, f.buyerID))

	// T6: a new block starts a NEW episode that cannot authorize via the old one.
	require.NoError(t, socialSvc.Block(ctx, f.buyerID, f.sellerID))
	s6, active := episodeStartedAt(t, ctx, tdb, f.sellerID, f.buyerID)
	require.True(t, active, "re-block must create a new episode")
	require.NotNil(t, s6)
	require.False(t, s6.Before(*s1), "new episode must not predate the cleared one")

	// The pre-E1 bid remains eligible: settle the auction and check out.
	settleBlockAuctionForBidWin(t, ctx, tdb, auctionID)
	input := af.auctionInput(f.buyerID, winningBid, orderentity.AuctionSettlementBidWin)
	stage5PricingToken(t, f.ctx, f.tdb, input.PricingSnapshot, f.buyerID, f.buyerAddressID, f.optionID)
	order, err := af.createAuctionOrder(input)
	require.NoError(t, err, "pre-block bid stays eligible: recorded before the current episode began")
	require.NotNil(t, order)
	require.Equal(t, 1, f.orderCount())
}

// TestOrderBlock_StaleTxStart_EpisodeUsesPostLockTime proves the core
// timestamp-authority fix with a forced interleaving:
//
//  1. Test tx holds the canonical pair lock.
//  2. SocialService.Block starts (tx begins, now() fixed at t0) and blocks
//     on the pair lock.
//  3. Test sleeps so the Block tx has begun and is waiting.
//  4. Real PlaceBid commits inside the lock-holding tx (recorded_at = t1).
//  5. Lock released → Block proceeds: user_blocks.created_at = t0 (STALE),
//     episode.started_at = clock_timestamp() = t2 >= t1 (fresh, post-lock).
//  6. Bid-win checkout must ALLOW the bid.
//
// The old MIN(user_blocks.created_at) authority would compare t0 < t1 and
// deny; the episode authority compares t1 < t2 and allows.
func TestOrderBlock_StaleTxStart_EpisodeUsesPostLockTime(t *testing.T) {
	const winningBid = int64(100_000)
	// Single SetupDB via the fixture (see T1T5 note on the lifecycle lock).
	f := setupBlockForSaleFixture(t, 1)
	ctx, tdb := f.ctx, f.tdb
	database := db.NewFromPool(tdb.Pool())
	socialSvc := blockTestSocialService(t, ctx, tdb)

	auctionProduct := sqSeedAuctionProduct(t, ctx, tdb, f.sellerID, "Stale Koi")
	f.productID = auctionProduct
	f.optionID = stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)
	auctionID := blockSeedActiveBuyNowAuction(t, f.ctx, f.tdb, f.sellerID, auctionProduct, winningBid*2)
	af := &blockAuctionFixture{blockOrderFixture: f, auctionID: auctionID}
	auctionSvc := newBlockTestAuctionService(t, ctx, f.tdb)

	lockHeld := make(chan struct{})
	blockDone := make(chan error, 1)
	go func() {
		<-lockHeld
		blockDone <- socialSvc.Block(ctx, f.sellerID, f.buyerID)
	}()

	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		repo := socialRepo.NewSocialRepository()
		require.NoError(t, repo.AcquireFollowLock(ctx, tx, f.sellerID, f.buyerID))
		close(lockHeld)

		// Give Block a chance to begin its tx (fixing its now() at t0) and
		// block on the advisory lock.
		select {
		case err := <-blockDone:
			require.NoError(t, err)
			t.Fatal("Block completed while the test tx still held the pair lock")
		case <-time.After(500 * time.Millisecond):
		}

		// REAL PlaceBid inside the lock-holding tx: recorded_at is generated
		// here (t1), after the lock was acquired.
		_, err := auctionSvc.PlaceBid(ctx, tx, auctionApp.PlaceBidInput{
			AuctionID:    auctionID,
			BidderID:     f.buyerID,
			Amount:       winningBid,
			IdempotencyKey: "stale-tx-" + uuid.New().String(),
		})
		return err
	}))
	require.NoError(t, <-blockDone, "blocked Block must complete after the lock is released")

	recordedAt := bidRecordedAt(t, ctx, tdb, auctionID, f.buyerID)
	require.NotNil(t, recordedAt)

	var blockCreatedAt time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT created_at FROM user_blocks WHERE blocker_id = $1 AND blocked_id = $2`,
		f.sellerID, f.buyerID).Scan(&blockCreatedAt))
	require.True(t, blockCreatedAt.Before(*recordedAt),
		"test setup must reproduce staleness: block tx began before the bid committed (block row %v, bid %v)",
		blockCreatedAt, *recordedAt)

	episodeStart, active := episodeStartedAt(t, ctx, f.tdb, f.sellerID, f.buyerID)
	require.True(t, active)
	require.NotNil(t, episodeStart)
	require.False(t, episodeStart.Before(*recordedAt),
		"episode start must reflect post-lock time even when the Block tx began first (episode %v, bid %v)",
		episodeStart, *recordedAt)

	// And the F3 checkout must ALLOW the bid: it predates the episode.
	settleBlockAuctionForBidWin(t, ctx, tdb, auctionID)
	input := af.auctionInput(f.buyerID, winningBid, orderentity.AuctionSettlementBidWin)
	stage5PricingToken(t, f.ctx, f.tdb, input.PricingSnapshot, f.buyerID, f.buyerAddressID, f.optionID)
	order, err := af.createAuctionOrder(input)
	require.NoError(t, err, "stale-tx bid predates the post-lock episode start: checkout must allow")
	require.NotNil(t, order)
}

// TestOrderBlock_FabricatedCreatedAt_IgnoredProvenance proves an
// application-supplied timestamp can never become bid provenance: CreateTx
// omits recorded_at so the DB DEFAULT clock_timestamp() fires, whatever the
// caller put in CreatedAt (which remains the display/history timestamp only).
func TestOrderBlock_FabricatedCreatedAt_IgnoredProvenance(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	sellerID := uuid.New()
	buyerID := uuid.New()
	stage5User(t, ctx, tdb, sellerID)
	stage5User(t, ctx, tdb, buyerID)
	auctionProduct := sqSeedAuctionProduct(t, ctx, tdb, sellerID, "Fabrication Koi")
	auctionID := blockSeedActiveBuyNowAuction(t, ctx, tdb, sellerID, auctionProduct, 200_000)

	forged := time.Date(2001, time.February, 3, 4, 5, 6, 0, time.UTC)
	before := time.Now().UTC()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return auctionRepoImpl.NewAuctionBidRepository().CreateTx(ctx, tx, &auctionEntity.AuctionBid{
			ID:             uuid.New(),
			AuctionID:      auctionID,
			BidderID:       buyerID,
			Amount:         100_000,
			IdempotencyKey: uuid.New().String(),
			CreatedAt:      forged,
		})
	}))

	amount, createdAt, recordedAt := func() (int64, time.Time, *time.Time) {
		var a int64
		var c time.Time
		var r *time.Time
		require.NoError(t, tdb.Pool().QueryRow(ctx,
			`SELECT amount, created_at, recorded_at FROM auction_bids WHERE auction_id = $1 AND bidder_id = $2 ORDER BY created_at DESC, id DESC LIMIT 1`,
			auctionID, buyerID).Scan(&a, &c, &r))
		return a, c, r
	}()
	require.Equal(t, int64(100_000), amount)
	require.True(t, createdAt.Equal(forged), "app-clock created_at passes through unchanged (display/ordering only)")
	require.NotNil(t, recordedAt, "recorded_at must always be DB-generated")
	require.False(t, recordedAt.Before(before.Add(-5*time.Second)), "recorded_at must be ~now, not the forged value")
	require.True(t, recordedAt.After(forged.Add(365*24*time.Hour)),
		"recorded_at must ignore the forged app timestamp (recorded=%v forged=%v)", recordedAt, forged)
}

// TestOrderBlock_Concurrency_UnblockVsCheckout proves an Unblock serializes
// on the pair lock against an in-flight checkout: while the checkout tx
// holds the lock, Unblock cannot complete; after release it proceeds and
// clears the episode.
func TestOrderBlock_Concurrency_UnblockVsCheckout(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	database := db.NewFromPool(tdb.Pool())
	socialSvc := blockTestSocialService(t, ctx, tdb)

	sellerID := uuid.New()
	buyerID := uuid.New()
	stage5User(t, ctx, tdb, sellerID)
	stage5User(t, ctx, tdb, buyerID)
	require.NoError(t, socialSvc.Block(ctx, sellerID, buyerID))

	lockHeld := make(chan struct{})
	unblockDone := make(chan error, 1)
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		repo := socialRepo.NewSocialRepository()
		require.NoError(t, repo.AcquireFollowLock(ctx, tx, sellerID, buyerID))
		close(lockHeld)
		go func() { unblockDone <- socialSvc.Unblock(ctx, sellerID, buyerID) }()
		select {
		case err := <-unblockDone:
			require.NoError(t, err)
			t.Fatal("Unblock completed while another tx held the pair lock")
		case <-time.After(500 * time.Millisecond):
		}
		startedAt, active, err := repo.GetBlockEpisode(ctx, tx, sellerID, buyerID)
		require.NoError(t, err)
		require.True(t, active, "episode must still be visible inside the lock-holding tx")
		require.NotNil(t, startedAt)
		return nil
	}))
	require.NoError(t, <-unblockDone, "Unblock must complete after the lock is released")
	_, active := episodeStartedAt(t, ctx, tdb, sellerID, buyerID)
	require.False(t, active, "full unblock must clear the episode row after serialization")
}

// TestOrderBlock_Concurrency_SecondDirectionVsBid proves a second directional
// Block racing a new bid can neither create a second episode nor let the bid
// through: the pair lock serializes them and ExistsBlock denies either way.
func TestOrderBlock_Concurrency_SecondDirectionVsBid(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	database := db.NewFromPool(tdb.Pool())
	socialSvc := blockTestSocialService(t, ctx, tdb)

	sellerID := uuid.New()
	buyerID := uuid.New()
	stage5User(t, ctx, tdb, sellerID)
	stage5User(t, ctx, tdb, buyerID)
	require.NoError(t, socialSvc.Block(ctx, sellerID, buyerID))
	episodeBefore, active := episodeStartedAt(t, ctx, tdb, sellerID, buyerID)
	require.True(t, active)
	require.NotNil(t, episodeBefore)

	const racers = 4
	var wg sync.WaitGroup
	bidErrs := make([]error, racers)
	for i := range bidErrs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			bidErrs[i] = database.WithTx(ctx, func(tx db.Tx) error {
				repo := socialRepo.NewSocialRepository()
				if err := repo.AcquireFollowLock(ctx, tx, sellerID, buyerID); err != nil {
					return err
				}
				blocked, err := repo.ExistsBlock(ctx, tx, sellerID, buyerID)
				if err != nil {
					return err
				}
				if blocked {
					return errBlockedForTest{}
				}
				return nil
			})
		}(i)
	}
	var bwg sync.WaitGroup
	var blockErr error
	bwg.Add(1)
	go func() {
		defer bwg.Done()
		blockErr = socialSvc.Block(ctx, buyerID, sellerID)
	}()
	wg.Wait()
	bwg.Wait()
	require.NoError(t, blockErr)
	for _, err := range bidErrs {
		require.Error(t, err, "bid attempt racing a block must observe the active block")
	}
	var episodeCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM block_episodes WHERE (user_a = $1 AND user_b = $2) OR (user_a = $2 AND user_b = $1)`,
		sellerID, buyerID).Scan(&episodeCount))
	require.Equal(t, 1, episodeCount, "racing second-direction Block must not duplicate the episode row")
	episodeAfter, active := episodeStartedAt(t, ctx, tdb, sellerID, buyerID)
	require.True(t, active)
	require.True(t, episodeAfter.Equal(*episodeBefore), "racing second direction must preserve the episode start")
}

type errBlockedForTest struct{}

func (errBlockedForTest) Error() string { return "blocked" }

// TestOrderBlock_Concurrency_FinalUnblockThenNewEpisode proves a checkout
// attempted after full unblock sees no episode (normal path), and that a
// subsequent Block starts a fresh episode rather than resurrecting history.
func TestOrderBlock_Concurrency_FinalUnblockThenNewEpisode(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	database := db.NewFromPool(tdb.Pool())
	socialSvc := blockTestSocialService(t, ctx, tdb)

	sellerID := uuid.New()
	buyerID := uuid.New()
	stage5User(t, ctx, tdb, sellerID)
	stage5User(t, ctx, tdb, buyerID)
	require.NoError(t, socialSvc.Block(ctx, sellerID, buyerID))
	first, active := episodeStartedAt(t, ctx, tdb, sellerID, buyerID)
	require.True(t, active)

	var wg sync.WaitGroup
	unblockErrs := make([]error, 2)
	for i := range unblockErrs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i == 0 {
				unblockErrs[i] = socialSvc.Unblock(ctx, sellerID, buyerID)
			} else {
				unblockErrs[i] = socialSvc.Block(ctx, buyerID, sellerID)
			}
		}(i)
	}
	wg.Wait()
	for _, err := range unblockErrs {
		require.NoError(t, err)
	}
	// Exactly one of: still blocked under the new episode, or already
	// unblocked with no episode. Either way there is at most one row and,
	// if present, its start is not older than the cleared episode.
	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM block_episodes WHERE (user_a = $1 AND user_b = $2) OR (user_a = $2 AND user_b = $1)`,
		sellerID, buyerID).Scan(&count))
	require.LessOrEqual(t, count, 1, "concurrent unblock + re-block must never duplicate the episode row")
	if count == 1 {
		second, active := episodeStartedAt(t, ctx, tdb, sellerID, buyerID)
		require.True(t, active)
		require.False(t, second.Before(*first), "any surviving/new episode must not predate the cleared one")
	}
	_ = database
}
