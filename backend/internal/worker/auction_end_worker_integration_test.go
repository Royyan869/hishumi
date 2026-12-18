//go:build integration

package worker

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	shippingRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// P1-1 proof: the Auction End Worker must execute its real polling path
// (phase-1 SKIP LOCKED discovery + phase-2 per-auction EndAuctionInternal)
// against PostgreSQL. Direct service/entity calls are NOT a substitute;
// every test below drives w.checkEndingAuctions / w.findEndingAuctionIDs,
// the same code the background run() loop executes.

type auctionEndAccountStatusStub struct{}

func (auctionEndAccountStatusStub) EnsureActive(context.Context, uuid.UUID) error { return nil }
func (auctionEndAccountStatusStub) GetStatus(context.Context, uuid.UUID) (string, error) {
	return "active", nil
}
func (auctionEndAccountStatusStub) IsBanned(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

type auctionEndRoleCheckerStub struct{}

func (auctionEndRoleCheckerStub) IsAdmin(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}
func (auctionEndRoleCheckerStub) IsSeller(context.Context, uuid.UUID) (bool, error) {
	return true, nil
}
func (auctionEndRoleCheckerStub) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	return true, nil
}
func (auctionEndRoleCheckerStub) HasActiveSellerCapabilityTx(_ context.Context, _ db.Tx, _ uuid.UUID) (bool, error) {
	return true, nil
}
func (auctionEndRoleCheckerStub) HasSellerActiveAuctionAuthorityTx(_ context.Context, _ db.Tx, _ uuid.UUID) (bool, error) {
	return true, nil
}

func newAuctionEndTestService(logger *zap.Logger) *auctionApp.AuctionService {
	shippingSetupRepo := shippingRepo.NewShippingSetupRepository()
	coverageRepo := shippingRepo.NewShippingCoverageRepository()
	productShippingRepo := shippingRepo.NewProductShippingSetupRepository(shippingSetupRepo)
	return auctionApp.NewAuctionService(
		auctionEndAccountStatusStub{},
		nil,
		shippingSetupRepo,
		coverageRepo,
		productShippingRepo,
		outboxRepo.NewOutboxRepository(nil),
		nil,
		auctionEndRoleCheckerStub{},
		nil,
		logger,
	)
}

func newAuctionEndTestWorker(dbWrap *db.DB, svc *auctionApp.AuctionService, logger *zap.Logger) *AuctionEndWorker {
	return NewAuctionEndWorker(dbWrap, svc, logger, AuctionEndWorkerConfig{
		PollInterval: time.Hour, // never fires on its own; tests drive checkEndingAuctions directly
		BatchSize:    50,
	})
}

func seedAuctionEndUser(t *testing.T, ctx context.Context, tx db.Tx) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at) VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())`, id, "fb-"+id.String(), id.String()+"@test.invalid")
	require.NoError(t, err)
	return id
}

func seedAuctionEndProduct(t *testing.T, ctx context.Context, tx db.Tx, sellerID uuid.UUID) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	_, err := tx.Exec(ctx, `INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at) VALUES ($1, $2, 'Koi', 'desc', '[]', 'kohaku', 'unknown', '1_3_days', NOW(), NOW())`, productID, sellerID)
	require.NoError(t, err)
	return productID
}

// seedAuctionEndAuction inserts an active auction row. Pass winnerID/currentBid
// for a with-winner auction, or nil/nil for a no-bid auction.
func seedAuctionEndAuction(t *testing.T, ctx context.Context, tdb *testdb.TestDB, sellerID, productID uuid.UUID, startAt, endAt time.Time, winnerID *uuid.UUID, currentBid *int64) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, buy_now_price, start_at, end_at, current_bid, current_winner_id, status, created_at, updated_at, anti_snipe_extension_seconds)
		VALUES ($1, $2, $3, 10000, 1000, NULL, $4, $5, $6, $7, $8, NOW(), NOW(), 0)
	`, id, sellerID, productID, startAt, endAt, currentBid, winnerID, string(auctionEntity.StatusActive))
	require.NoError(t, err)
	return id
}

func seedAuctionEndBid(t *testing.T, ctx context.Context, tdb *testdb.TestDB, auctionID, bidderID uuid.UUID, amount int64, key string) {
	t.Helper()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO auction_bids (auction_id, bidder_id, amount, idempotency_key)
		VALUES ($1, $2, $3, $4)
	`, auctionID, bidderID, amount, key)
	require.NoError(t, err)
}

func auctionEndStatus(t *testing.T, ctx context.Context, tdb *testdb.TestDB, auctionID uuid.UUID) string {
	t.Helper()
	var status string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM auctions WHERE id=$1`, auctionID).Scan(&status))
	return status
}

func auctionEndOutboxCount(t *testing.T, ctx context.Context, tdb *testdb.TestDB, auctionID uuid.UUID, eventType string) int {
	t.Helper()
	var n int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1 AND event_type=$2`, auctionID, eventType).Scan(&n))
	return n
}

// 1. Due auction without winner: active + end_at past, no bids.
// Canonical outcome: ended + auction.ended outbox event.
func TestAuctionEndWorker_DueAuctionWithoutWinner_Ends(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	dbWrap := db.NewFromPool(tdb.Pool())

	var sellerID, productID, auctionID uuid.UUID
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		sellerID = seedAuctionEndUser(t, ctx, tx)
		productID = seedAuctionEndProduct(t, ctx, tx, sellerID)
		return nil
	}))
	endExpired := time.Now().Add(-10 * time.Second)
	auctionID = seedAuctionEndAuction(t, ctx, tdb, sellerID, productID, endExpired.Add(-24*time.Hour), endExpired, nil, nil)

	// Phase-1 discovery must see the due candidate before processing.
	w := newAuctionEndTestWorker(dbWrap, newAuctionEndTestService(zap.NewNop()), zap.NewNop())
	ids, err := w.findEndingAuctionIDs(ctx, 50)
	require.NoError(t, err)
	require.Contains(t, ids, auctionID, "due auction must be discoverable by the worker")

	// Real worker execution path (same call the poll loop makes).
	w.checkEndingAuctions()

	assert.Equal(t, string(auctionEntity.StatusEnded), auctionEndStatus(t, ctx, tdb, auctionID), "due auction without winner must end")
	assert.Equal(t, 1, auctionEndOutboxCount(t, ctx, tdb, auctionID, "auction.ended"), "exactly one auction.ended event must be emitted")

	// Processed auction leaves the candidate set.
	ids, err = w.findEndingAuctionIDs(ctx, 50)
	require.NoError(t, err)
	assert.NotContains(t, ids, auctionID)
}

// 2. Due auction with winner: active + end_at past + current_winner_id.
// Canonical outcome: waiting_settlement + auction.waiting_settlement event.
func TestAuctionEndWorker_DueAuctionWithWinner_WaitingSettlement(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	dbWrap := db.NewFromPool(tdb.Pool())

	var sellerID, winnerID, productID, auctionID uuid.UUID
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		sellerID = seedAuctionEndUser(t, ctx, tx)
		winnerID = seedAuctionEndUser(t, ctx, tx)
		productID = seedAuctionEndProduct(t, ctx, tx, sellerID)
		return nil
	}))
	bid := int64(20000)
	endExpired := time.Now().Add(-10 * time.Second)
	auctionID = seedAuctionEndAuction(t, ctx, tdb, sellerID, productID, endExpired.Add(-24*time.Hour), endExpired, &winnerID, &bid)
	seedAuctionEndBid(t, ctx, tdb, auctionID, winnerID, bid, "end-proof-1")

	w := newAuctionEndTestWorker(dbWrap, newAuctionEndTestService(zap.NewNop()), zap.NewNop())
	w.checkEndingAuctions()

	assert.Equal(t, string(auctionEntity.StatusWaitingSettlement), auctionEndStatus(t, ctx, tdb, auctionID), "due auction with winner must enter waiting_settlement")
	assert.Equal(t, 1, auctionEndOutboxCount(t, ctx, tdb, auctionID, "auction.waiting_settlement"), "exactly one auction.waiting_settlement event must be emitted")
	assert.Equal(t, 0, auctionEndOutboxCount(t, ctx, tdb, auctionID, "auction.ended"))

	var sellerActionRequired bool
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT seller_action_required FROM auctions WHERE id=$1`, auctionID).Scan(&sellerActionRequired))
	assert.False(t, sellerActionRequired, "without shipping deps the quote evaluation fails open to false")
}

// 3. Not-yet-due auction: active + end_at future. Worker must not touch it.
func TestAuctionEndWorker_NotYetDueAuction_Skipped(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	dbWrap := db.NewFromPool(tdb.Pool())

	var sellerID, productID, auctionID uuid.UUID
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		sellerID = seedAuctionEndUser(t, ctx, tx)
		productID = seedAuctionEndProduct(t, ctx, tx, sellerID)
		return nil
	}))
	auctionID = seedAuctionEndAuction(t, ctx, tdb, sellerID, productID, time.Now().Add(-time.Hour), time.Now().Add(time.Hour), nil, nil)

	w := newAuctionEndTestWorker(dbWrap, newAuctionEndTestService(zap.NewNop()), zap.NewNop())
	ids, err := w.findEndingAuctionIDs(ctx, 50)
	require.NoError(t, err)
	assert.NotContains(t, ids, auctionID, "future auction must not be discoverable")

	w.checkEndingAuctions()

	assert.Equal(t, string(auctionEntity.StatusActive), auctionEndStatus(t, ctx, tdb, auctionID), "not-yet-due auction must stay active")
	assert.Equal(t, 0, auctionEndOutboxCount(t, ctx, tdb, auctionID, "auction.ended"))
	assert.Equal(t, 0, auctionEndOutboxCount(t, ctx, tdb, auctionID, "auction.waiting_settlement"))
}

// 4. Repeated polling is safe: second poll emits nothing new.
func TestAuctionEndWorker_RepeatedPolling_Idempotent(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	dbWrap := db.NewFromPool(tdb.Pool())

	var sellerID, productID, auctionID uuid.UUID
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		sellerID = seedAuctionEndUser(t, ctx, tx)
		productID = seedAuctionEndProduct(t, ctx, tx, sellerID)
		return nil
	}))
	endExpired := time.Now().Add(-10 * time.Second)
	auctionID = seedAuctionEndAuction(t, ctx, tdb, sellerID, productID, endExpired.Add(-24*time.Hour), endExpired, nil, nil)

	w := newAuctionEndTestWorker(dbWrap, newAuctionEndTestService(zap.NewNop()), zap.NewNop())
	w.checkEndingAuctions()
	require.Equal(t, string(auctionEntity.StatusEnded), auctionEndStatus(t, ctx, tdb, auctionID))

	w.checkEndingAuctions()
	assert.Equal(t, string(auctionEntity.StatusEnded), auctionEndStatus(t, ctx, tdb, auctionID), "second poll must not move an ended auction")
	assert.Equal(t, 1, auctionEndOutboxCount(t, ctx, tdb, auctionID, "auction.ended"), "second poll must not duplicate the lifecycle event")
}

// 5. Concurrent polling is safe: the SKIP LOCKED + per-auction FOR UPDATE
// discipline in the worker allows exactly one transition for one due auction.
func TestAuctionEndWorker_ConcurrentPolling_SingleTransition(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	dbWrap := db.NewFromPool(tdb.Pool())

	var sellerID, productID, auctionID uuid.UUID
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		sellerID = seedAuctionEndUser(t, ctx, tx)
		productID = seedAuctionEndProduct(t, ctx, tx, sellerID)
		return nil
	}))
	endExpired := time.Now().Add(-10 * time.Second)
	auctionID = seedAuctionEndAuction(t, ctx, tdb, sellerID, productID, endExpired.Add(-24*time.Hour), endExpired, nil, nil)

	w := newAuctionEndTestWorker(dbWrap, newAuctionEndTestService(zap.NewNop()), zap.NewNop())

	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.checkEndingAuctions()
		}()
	}
	wg.Wait()

	assert.Equal(t, string(auctionEntity.StatusEnded), auctionEndStatus(t, ctx, tdb, auctionID))
	assert.Equal(t, 1, auctionEndOutboxCount(t, ctx, tdb, auctionID, "auction.ended"), "concurrent polls must produce exactly one lifecycle event")
}

var _ auth.RoleChecker = auctionEndRoleCheckerStub{}
var _ auctionApp.AuctionAuthorityChecker = auctionEndRoleCheckerStub{}
var _ auth.AccountStatusChecker = auctionEndAccountStatusStub{}
