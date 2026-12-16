//go:build integration

package application

// WS-AUCTION Q1 (Option B) + E4/E11 integration proof against the disposable
// test database. Controlled fixtures, no sleeps, no wall-clock simulation of
// expiry: the subscription verdict comes from the Tx checker stub (expired =
// HasActiveSellerCapabilityTx false), exactly the seam REQUIRED-1 moved
// inside the mutation transaction.

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/commerce/auction/entity"
	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func newQ1BidService(database *db.DB, checker auctionRoleCheckerStub, withCommerceGov bool) *AuctionService {
	svc := NewAuctionService(
		noopAccountStatusForRevalidation{},
		nil,
		nil,
		nil,
		nil,
		outboxRepo.NewOutboxRepository(database),
		nil,
		checker,
		nil,
		zap.NewNop(),
	)
	svc.SetBidderKYCGuard(approvedBidderKYCStub{})
	if withCommerceGov {
		svc.SetCommerceGovRepository(commercegovrepo.NewRepository())
	}
	// BLOCK ENFORCEMENT: canonical authority, exactly as production wires it.
	wireTestBlockGuard(svc)
	return svc
}

func seedQ1Users(t *testing.T, ctx context.Context, database *db.DB, ids ...uuid.UUID) {
	t.Helper()
	for _, id := range ids {
		_, err := database.Pool().Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())
		`, id, "fb-"+id.String(), id.String()+"@test.invalid")
		require.NoError(t, err)
	}
}

func auctionBidCount(t *testing.T, ctx context.Context, database *db.DB, auctionID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, database.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM auction_bids WHERE auction_id = $1`, auctionID).Scan(&n))
	return n
}

func outboxCountFor(t *testing.T, ctx context.Context, database *db.DB, auctionID uuid.UUID, eventType string) int {
	t.Helper()
	var n int
	require.NoError(t, database.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox WHERE aggregate_id = $1 AND event_type = $2`, auctionID, eventType).Scan(&n))
	return n
}

// E6+E9: an active auction keeps accepting bids after the seller's
// subscription expires, and the pre-expiry bid stays valid.
func TestPlaceBid_Q1_SubscriptionExpired_StillAcceptsAndPreservesPriorBids(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())

	sellerID, bidderA, bidderB := uuid.New(), uuid.New(), uuid.New()
	seedQ1Users(t, ctx, database, sellerID, bidderA, bidderB)
	auctionID := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))

	preExpiry := newQ1BidService(database,
		auctionRoleCheckerStub{hasCapability: true, accountAuthorityOverride: boolPtr(true)}, false)
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		_, err := preExpiry.PlaceBid(ctx, tx, PlaceBidInput{
			AuctionID: auctionID, BidderID: bidderA, Amount: 10000, IdempotencyKey: "q1-pre-1",
		})
		return err
	}))

	expired := newQ1BidService(database,
		auctionRoleCheckerStub{hasCapability: false, accountAuthorityOverride: boolPtr(true)}, false)
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		_, err := expired.PlaceBid(ctx, tx, PlaceBidInput{
			AuctionID: auctionID, BidderID: bidderB, Amount: 11000, IdempotencyKey: "q1-post-1",
		})
		return err
	}))

	var currentBid int64
	var winner uuid.UUID
	require.NoError(t, database.Pool().QueryRow(ctx,
		`SELECT current_bid, current_winner_id FROM auctions WHERE id = $1`, auctionID).Scan(&currentBid, &winner))
	assert.Equal(t, int64(11000), currentBid)
	assert.Equal(t, bidderB, winner)
	assert.Equal(t, 2, auctionBidCount(t, ctx, database, auctionID), "pre-expiry bid must remain valid")

	var preAmount int64
	require.NoError(t, database.Pool().QueryRow(ctx,
		`SELECT amount FROM auction_bids WHERE auction_id = $1 AND bidder_id = $2`, auctionID, bidderA).Scan(&preAmount))
	assert.Equal(t, int64(10000), preAmount)
}

// E8: account denial (not subscription expiry) still blocks bids on a live auction.
func TestPlaceBid_Q1_SellerAccountDenied_Blocked(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())

	sellerID, bidder := uuid.New(), uuid.New()
	seedQ1Users(t, ctx, database, sellerID, bidder)
	auctionID := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))

	svc := newQ1BidService(database,
		auctionRoleCheckerStub{hasCapability: false, accountAuthorityOverride: boolPtr(false)}, false)
	err := database.WithTx(ctx, func(tx db.Tx) error {
		_, err := svc.PlaceBid(ctx, tx, PlaceBidInput{
			AuctionID: auctionID, BidderID: bidder, Amount: 10000, IdempotencyKey: "q1-deny-1",
		})
		return err
	})
	require.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	assert.Equal(t, 0, auctionBidCount(t, ctx, database, auctionID))
}

// Final decisions 1-2 (Option A): a seller-side commerce restriction does NOT
// block bids on a live auction. Restriction bites at market-entry (Create,
// Relist, activation) and through the settlement-violation machinery — the run
// keeps accepting bids and the winner still settles.
func TestPlaceBid_Q1_SellerRestricted_Accepts(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())

	sellerID, bidder := uuid.New(), uuid.New()
	seedQ1Users(t, ctx, database, sellerID, bidder)
	auctionID := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))
	seedActiveRestriction(t, ctx, tdb, sellerID, auctionID)

	svc := newQ1BidService(database,
		auctionRoleCheckerStub{hasCapability: false, accountAuthorityOverride: boolPtr(true)}, true)
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		_, err := svc.PlaceBid(ctx, tx, PlaceBidInput{
			AuctionID: auctionID, BidderID: bidder, Amount: 10000, IdempotencyKey: "q1-srest-1",
		})
		return err
	}))

	var currentBid int64
	require.NoError(t, database.Pool().QueryRow(ctx,
		`SELECT current_bid FROM auctions WHERE id = $1`, auctionID).Scan(&currentBid))
	assert.Equal(t, int64(10000), currentBid)
	assert.Equal(t, 1, auctionBidCount(t, ctx, database, auctionID))
}

// Bidder-side restriction still blocks: the bidder's own new action is denied
// inside the bid tx, independent of the seller-side Option A exception.
func TestPlaceBid_Q1_BidderRestricted_Blocked(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())

	sellerID, bidder := uuid.New(), uuid.New()
	seedQ1Users(t, ctx, database, sellerID, bidder)
	auctionID := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))
	seedActiveRestriction(t, ctx, tdb, bidder, auctionID)

	svc := newQ1BidService(database,
		auctionRoleCheckerStub{hasCapability: true, accountAuthorityOverride: boolPtr(true)}, true)
	err := database.WithTx(ctx, func(tx db.Tx) error {
		_, err := svc.PlaceBid(ctx, tx, PlaceBidInput{
			AuctionID: auctionID, BidderID: bidder, Amount: 10000, IdempotencyKey: "q1-brest-1",
		})
		return err
	})
	require.ErrorIs(t, err, auth.ErrCommerceRestricted)
	assert.Equal(t, 0, auctionBidCount(t, ctx, database, auctionID))
}

// E4: scheduled auction with an expired seller lapses on activation — never
// active, and (Q2) emits no per-auction event.
func TestActivateScheduledAuction_SubscriptionExpired_LapsesWithoutAuctionEvent(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	dbWrap, sellerID, productID, auctionID := seedScheduledAuctionFixture(t, ctx, tdb, entity.StatusScheduled)
	seedShippingValidForRevalidation(t, ctx, tdb, sellerID, productID)

	svc := newRestrictionWiredService(t)
	svc.roleChecker = auctionRoleCheckerStub{hasCapability: false}
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		return svc.ActivateScheduledAuction(ctx, tx, ActivateScheduledAuctionInput{AuctionID: auctionID})
	}))

	var status string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM auctions WHERE id = $1`, auctionID).Scan(&status))
	assert.Equal(t, string(entity.StatusLapsed), status)

	var total int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox WHERE aggregate_id = $1`, auctionID).Scan(&total))
	assert.Equal(t, 0, total, "lapse must not emit a per-auction event (Q2: global subscription event only)")
}

// E5: a renewed seller (authority valid at check time) activates normally.
func TestActivateScheduledAuction_RenewedSeller_Activates(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	dbWrap, sellerID, productID, auctionID := seedScheduledAuctionFixture(t, ctx, tdb, entity.StatusScheduled)
	seedShippingValidForRevalidation(t, ctx, tdb, sellerID, productID)

	svc := newRestrictionWiredService(t)
	svc.roleChecker = auctionRoleCheckerStub{hasCapability: true}
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		return svc.ActivateScheduledAuction(ctx, tx, ActivateScheduledAuctionInput{AuctionID: auctionID})
	}))

	var status string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM auctions WHERE id = $1`, auctionID).Scan(&status))
	assert.Equal(t, string(entity.StatusActive), status)
	database := db.NewFromPool(tdb.Pool())
	assert.Equal(t, 1, outboxCountFor(t, ctx, database, auctionID, "auction.activated"))
}

// E11: settlement-failure recovery still reschedules, and the deferred
// activation gate lapses the run while the seller stays expired (Q3).
func TestRescheduleAfterSettlementFailure_DeferredLapsePreserved(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())

	sellerID, winnerID := uuid.New(), uuid.New()
	seedQ1Users(t, ctx, database, sellerID, winnerID)
	productID := uuid.New()
	_, err := database.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at)
		VALUES ($1, $2, 'Deferred lapse', 'desc', '[]', 'kohaku', 'unknown', '1_3_days', NOW(), NOW())
	`, productID, sellerID)
	require.NoError(t, err)
	currentBid := int64(10000)
	startPast := time.Now().Add(-48 * time.Hour)
	endPast := time.Now().Add(-24 * time.Hour)
	auctionID := seedRevalidationAuction(t, ctx, tdb, sellerID, productID,
		entity.StatusWaitingSettlement, startPast, endPast, &winnerID, &currentBid)
	seedShippingValidForRevalidation(t, ctx, tdb, sellerID, productID)

	expired := newQ1BidService(database,
		auctionRoleCheckerStub{hasCapability: false, accountAuthorityOverride: boolPtr(true)}, false)
	expired.SetCommerceGovRepository(commercegovrepo.NewRepository())

	// Recovery runs without an authority gate (existing behavior, Q3):
	// drive it through the service seam that owns it.
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		auction, lerr := expired.auctionRepo.GetForUpdate(ctx, tx, auctionID)
		require.NoError(t, lerr)
		require.NoError(t, expired.RescheduleAfterSettlementFailure(ctx, tx, auction))
		return nil
	}))
	var status string
	require.NoError(t, database.Pool().QueryRow(ctx, `SELECT status FROM auctions WHERE id = $1`, auctionID).Scan(&status))
	assert.Equal(t, string(entity.StatusScheduled), status, "settlement failure must still reschedule (Q3)")

	// Deferred enforcement: the next activation lapses while expired.
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		return expired.ActivateScheduledAuction(ctx, tx, ActivateScheduledAuctionInput{AuctionID: auctionID})
	}))
	require.NoError(t, database.Pool().QueryRow(ctx, `SELECT status FROM auctions WHERE id = $1`, auctionID).Scan(&status))
	assert.Equal(t, string(entity.StatusLapsed), status, "rescheduled run must lapse while the seller stays expired")
}
