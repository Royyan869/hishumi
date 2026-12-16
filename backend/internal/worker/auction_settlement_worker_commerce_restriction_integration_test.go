//go:build integration

package worker

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// seedSettlementAuctionFixture creates a winner-bearing auction whose
// canonical settlement deadline (end_at + 24h) has already passed and whose
// shipping was never resolved — the exact state the settlement worker classifies.
func seedSettlementAuctionFixture(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
) (dbWrap *db.DB, sellerID, buyerID, auctionID uuid.UUID) {
	t.Helper()

	dbWrap = db.NewFromPool(tdb.Pool())
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		sellerID = uuid.New()
		buyerID = uuid.New()
		for _, id := range []uuid.UUID{sellerID, buyerID} {
			if _, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at) VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())`, id, "fb-"+id.String(), id.String()+"@test.invalid"); err != nil {
				return err
			}
		}

		productID := uuid.New()
		if _, err := tx.Exec(ctx, `INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at) VALUES ($1, $2, 'Koi', 'desc', '[]', 'kohaku', 'unknown', '1_3_days', NOW(), NOW())`, productID, sellerID); err != nil {
			return err
		}

		auctionID = uuid.New()
		endAt := time.Now().Add(-25 * time.Hour)
		startAt := endAt.Add(-24 * time.Hour)
		_, err := tx.Exec(ctx, `
			INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, buy_now_price, start_at, end_at, current_bid, current_winner_id, status, created_at, updated_at, anti_snipe_extension_seconds)
			VALUES ($1, $2, $3, 10000, 1000, NULL, $4, $5, 10000, $6, 'waiting_settlement', NOW(), NOW(), 0)
		`, auctionID, sellerID, productID, startAt, endAt, buyerID)
		return err
	}))

	return dbWrap, sellerID, buyerID, auctionID
}

// seedSettlementRestriction records a prior violation + active restriction for
// userID through the production authority.
func seedSettlementRestriction(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	userID uuid.UUID,
) *commercegov.Restriction {
	t.Helper()

	repo := commercegovrepo.NewRepository()
	var restriction *commercegov.Restriction
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, r, err := commercegov.RecordViolationAndRestrict(ctx, tx, repo, commercegov.RecordInput{
			UserID:        userID,
			ViolationType: commercegov.ViolationBuyerBNR,
			SourceType:    commercegov.SourceTypeAuction,
			SourceID:      uuid.New(),
			Reason:        "integration fixture: prior independent buyer violation",
		})
		if err != nil {
			return err
		}
		restriction = r
		return nil
	}))
	require.NotNil(t, restriction)
	return restriction
}

func newSettlementRestrictionWorker(dbWrap *db.DB) *AuctionSettlementWorker {
	// RescheduleAfterSettlementFailure needs only the auction repository and
	// the (nil-safe) quote invalidator, both provided by the constructor.
	svc := auctionApp.NewAuctionService(nil, nil, nil, nil, nil, nil, nil, nil, nil, zap.NewNop())
	return NewAuctionSettlementWorker(
		dbWrap,
		svc,
		commercegovrepo.NewRepository(),
		outboxRepo.NewOutboxRepository(nil),
		zap.NewNop(),
		AuctionSettlementWorkerConfig{PollInterval: time.Hour, BatchSize: 50},
	)
}

// A. A buyer who is under an active commerce restriction cannot checkout.
// Settlement must return the auction to the market WITHOUT recording a new
// violation or extending the restriction the system is already enforcing.
func TestAuctionSettlementWorker_RestrictedBuyer_NoNewViolationOrExtension(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	dbWrap, sellerID, buyerID, auctionID := seedSettlementAuctionFixture(t, ctx, tdb)
	restriction := seedSettlementRestriction(t, ctx, tdb, buyerID)

	w := newSettlementRestrictionWorker(dbWrap)
	require.NoError(t, w.processExpiredSettlement(ctx, auctionID))

	var status string
	var winnerID *uuid.UUID
	var currentBid *int64
	var startAt, endAt time.Time
	var shippingResolvedAt *time.Time
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT status, current_winner_id, current_bid, start_at, end_at, shipping_resolved_at
		FROM auctions WHERE id=$1
	`, auctionID).Scan(&status, &winnerID, &currentBid, &startAt, &endAt, &shippingResolvedAt))
	assert.Equal(t, string(auctionEntity.StatusScheduled), status, "auction must return to the market")
	assert.Nil(t, winnerID, "reschedule must clear the winner")
	assert.Nil(t, currentBid, "reschedule must clear the bid")
	assert.Nil(t, shippingResolvedAt, "no false shipping resolution may be persisted")
	assert.WithinDuration(t, time.Now(), startAt, time.Minute, "rescheduled run starts now")
	assert.True(t, endAt.After(time.Now()), "rescheduled run has a future end")

	var newViolations int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM commerce_violations WHERE user_id=$1 AND source_id=$2`, buyerID, auctionID).Scan(&newViolations))
	assert.Zero(t, newViolations, "blocked checkout must not create a new violation")

	var totalViolations int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM commerce_violations WHERE user_id=$1`, buyerID).Scan(&totalViolations))
	assert.Equal(t, 1, totalViolations, "only the pre-existing independent violation remains")

	var restrictedUntil time.Time
	var violationCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT restricted_until, violation_count FROM commerce_restrictions WHERE user_id=$1`, buyerID).Scan(&restrictedUntil, &violationCount))
	assert.WithinDuration(t, restriction.RestrictedUntil, restrictedUntil, time.Second, "restriction deadline must not be extended")
	assert.Equal(t, restriction.ViolationCount, violationCount, "violation count must not change")

	var settlementEvents int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1 AND event_type='auction.settlement_failed'`, auctionID).Scan(&settlementEvents))
	assert.Zero(t, settlementEvents, "no false settlement-failed event for a platform-blocked checkout")

	var sellerRestrictions int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM commerce_restrictions WHERE user_id=$1`, sellerID).Scan(&sellerRestrictions))
	assert.Zero(t, sellerRestrictions, "the seller must not be penalized")
}

// B. Regression: when checkout is available (buyer not restricted), the
// existing business rule still records buyer_shipping_timeout and applies the
// canonical 7-day restriction.
func TestAuctionSettlementWorker_UnrestrictedBuyer_StillRecordsViolation(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	dbWrap, _, buyerID, auctionID := seedSettlementAuctionFixture(t, ctx, tdb)

	w := newSettlementRestrictionWorker(dbWrap)
	require.NoError(t, w.processExpiredSettlement(ctx, auctionID))

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM auctions WHERE id=$1`, auctionID).Scan(&status))
	assert.Equal(t, string(auctionEntity.StatusScheduled), status, "auction must return to the market")

	var violationType string
	require.NoError(t, pool.QueryRow(ctx, `SELECT violation_type FROM commerce_violations WHERE user_id=$1 AND source_id=$2`, buyerID, auctionID).Scan(&violationType))
	assert.Equal(t, string(commercegov.ViolationBuyerShippingTimeout), violationType)

	var violationCount int
	var restrictedUntil time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT violation_count, restricted_until FROM commerce_restrictions WHERE user_id=$1`, buyerID).Scan(&violationCount, &restrictedUntil))
	assert.Equal(t, 1, violationCount)
	assert.True(t, restrictedUntil.After(time.Now()), "the canonical restriction must be applied")

	var settlementEvents int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1 AND event_type='auction.settlement_failed'`, auctionID).Scan(&settlementEvents))
	assert.Equal(t, 1, settlementEvents, "the normal settlement-failed event must still be emitted")
}

// C. Regression: an independently defaulting seller is still penalized even
// when the buyer happens to be restricted. The exemption is scoped to the
// buyer's own checkout failure, not to the whole settlement.
func TestAuctionSettlementWorker_SellerDefault_StillRecordsSellerViolation(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	dbWrap, sellerID, buyerID, auctionID := seedSettlementAuctionFixture(t, ctx, tdb)
	restriction := seedSettlementRestriction(t, ctx, tdb, buyerID)
	_, err := pool.Exec(ctx, `UPDATE auctions SET seller_action_required=true WHERE id=$1`, auctionID)
	require.NoError(t, err)

	w := newSettlementRestrictionWorker(dbWrap)
	require.NoError(t, w.processExpiredSettlement(ctx, auctionID))

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM auctions WHERE id=$1`, auctionID).Scan(&status))
	assert.Equal(t, string(auctionEntity.StatusScheduled), status, "auction must return to the market")

	var sellerViolations int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM commerce_violations WHERE user_id=$1 AND source_id=$2 AND violation_type=$3`, sellerID, auctionID, string(commercegov.ViolationSellerShippingDefault)).Scan(&sellerViolations))
	assert.Equal(t, 1, sellerViolations, "seller's independent default must still be recorded")

	var buyerViolations int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM commerce_violations WHERE user_id=$1 AND source_id=$2`, buyerID, auctionID).Scan(&buyerViolations))
	assert.Zero(t, buyerViolations, "the restricted buyer must not receive a second violation for this auction")

	var buyerUntil time.Time
	var buyerCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT restricted_until, violation_count FROM commerce_restrictions WHERE user_id=$1`, buyerID).Scan(&buyerUntil, &buyerCount))
	assert.WithinDuration(t, restriction.RestrictedUntil, buyerUntil, time.Second)
	assert.Equal(t, restriction.ViolationCount, buyerCount)

	var sellerCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT violation_count FROM commerce_restrictions WHERE user_id=$1`, sellerID).Scan(&sellerCount))
	assert.Equal(t, 1, sellerCount, "seller restriction must be created")

	var settlementEvents int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1 AND event_type='auction.settlement_failed'`, auctionID).Scan(&settlementEvents))
	assert.Equal(t, 1, settlementEvents)
}
