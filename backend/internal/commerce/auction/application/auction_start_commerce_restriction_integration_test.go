//go:build integration

package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/auction/entity"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// newRestrictionWiredService builds the canonical auction service with the
// REAL commerce restriction repository wired, so the restriction gate executes
// (it fails open when the repository is nil).
func newRestrictionWiredService(t *testing.T) *AuctionService {
	t.Helper()
	svc := newRevalidationService(nil)
	svc.SetCommerceGovRepository(commercegovrepo.NewRepository())
	return svc
}

// seedActiveRestriction records a canonical seller violation + restriction
// through the production authority, so the fixture cannot drift from the real
// EXTEND/duration rules.
func seedActiveRestriction(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	userID, sourceID uuid.UUID,
) *commercegov.Restriction {
	t.Helper()

	repo := commercegovrepo.NewRepository()
	var restriction *commercegov.Restriction
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, r, err := commercegov.RecordViolationAndRestrict(ctx, tx, repo, commercegov.RecordInput{
			UserID:        userID,
			ViolationType: commercegov.ViolationSellerShippingDefault,
			SourceType:    commercegov.SourceTypeAuction,
			SourceID:      sourceID,
			Reason:        "integration fixture: active seller restriction",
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

// failAuctionUpdateTx wraps the real transaction and forces the auction
// persistence step to fail. Production persistence failure must surface, not
// be swallowed as a successful lapse.
type failAuctionUpdateTx struct {
	db.Tx
}

func (f failAuctionUpdateTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.HasPrefix(strings.TrimSpace(sql), "UPDATE auctions") {
		return pgconn.CommandTag{}, errors.New("forced auction persistence failure")
	}
	return f.Tx.Exec(ctx, sql, args...)
}

func seedScheduledAuctionFixture(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	status entity.Status,
) (dbWrap *db.DB, sellerID, productID, auctionID uuid.UUID) {
	t.Helper()

	dbWrap = db.NewFromPool(tdb.Pool())
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		sellerID = seedRevalidationUser(t, ctx, tx)
		productID = uuid.New()
		_, err := tx.Exec(ctx, `INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at) VALUES ($1, $2, 'Koi', 'desc', '[]', 'kohaku', 'unknown', '1_3_days', NOW(), NOW())`, productID, sellerID)
		return err
	}))

	startPast := time.Now().Add(-10 * time.Second)
	end := startPast.Add(24 * time.Hour)
	auctionID = seedRevalidationAuction(t, ctx, tdb, sellerID, productID, status, startPast, end, nil, nil)
	seedShippingValidForRevalidation(t, ctx, tdb, sellerID, productID)

	return dbWrap, sellerID, productID, auctionID
}

// A. A restricted seller's scheduled auction must LAPSE: never live, no
// auction.activated event, restriction untouched, and the worker's phase-1
// predicate no longer matches it.
func TestActivateScheduledAuction_CommerceRestrictedSeller_Lapses(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	dbWrap, sellerID, _, auctionID := seedScheduledAuctionFixture(t, ctx, tdb, entity.StatusScheduled)
	restriction := seedActiveRestriction(t, ctx, tdb, sellerID, auctionID)

	svc := newRestrictionWiredService(t)
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		return svc.ActivateScheduledAuction(ctx, tx, ActivateScheduledAuctionInput{AuctionID: auctionID})
	}))

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM auctions WHERE id=$1`, auctionID).Scan(&status))
	assert.Equal(t, string(entity.StatusLapsed), status, "restricted seller's auction must lapse, not stay scheduled")

	var activatedCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1 AND event_type='auction.activated'`, auctionID).Scan(&activatedCount))
	assert.Zero(t, activatedCount, "a lapsed auction must never emit auction.activated")

	var cancelledCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1 AND event_type='auction.cancelled'`, auctionID).Scan(&cancelledCount))
	assert.Zero(t, cancelledCount, "restriction lapse must not be recorded as a cancellation")

	// Restriction remains intact: same deadline, same violation count, still active.
	var restrictedUntil time.Time
	var violationCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT restricted_until, violation_count FROM commerce_restrictions WHERE user_id=$1`, sellerID).Scan(&restrictedUntil, &violationCount))
	assert.WithinDuration(t, restriction.RestrictedUntil, restrictedUntil, time.Second, "restriction deadline must not change")
	assert.Equal(t, restriction.ViolationCount, violationCount, "violation count must not change")

	var stillRestricted bool
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		var err error
		stillRestricted, _, err = commercegov.IsUserRestricted(ctx, tx, commercegovrepo.NewRepository(), sellerID)
		return err
	}))
	assert.True(t, stillRestricted, "restriction must remain active after the lapse")

	// B (phase-1 half): the worker's selection predicate no longer matches.
	var selectedCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM auctions WHERE id=$1 AND status='scheduled' AND start_at <= NOW()`, auctionID).Scan(&selectedCount))
	assert.Zero(t, selectedCount, "terminal lapse must remove the auction from the worker's candidate set")
}

// C. Regresi: wiring the real restriction repository must not block an
// eligible seller's normal scheduled → active transition.
func TestActivateScheduledAuction_UnrestrictedSeller_WiredRepo_Activates(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	dbWrap, _, _, auctionID := seedScheduledAuctionFixture(t, ctx, tdb, entity.StatusScheduled)

	svc := newRestrictionWiredService(t)
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		return svc.ActivateScheduledAuction(ctx, tx, ActivateScheduledAuctionInput{AuctionID: auctionID})
	}))

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM auctions WHERE id=$1`, auctionID).Scan(&status))
	assert.Equal(t, string(entity.StatusActive), status, "unrestricted seller must still go live")

	var activatedCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1 AND event_type='auction.activated'`, auctionID).Scan(&activatedCount))
	assert.Equal(t, 1, activatedCount, "normal activation must still emit auction.activated")
}

// C. Relist must keep passing through the same restriction gate — the lapse
// fix must not open a bypass.
func TestRelist_CommerceRestrictedSeller_StillBlocked(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	dbWrap, sellerID, _, auctionID := seedScheduledAuctionFixture(t, ctx, tdb, entity.StatusEnded)
	seedActiveRestriction(t, ctx, tdb, sellerID, auctionID)

	svc := newRestrictionWiredService(t)
	var relistErr error
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		_, relistErr = svc.Relist(ctx, tx, RelistInput{
			AuctionID:    auctionID,
			CallerID:     sellerID,
			StartMode:    entity.StartModeNow,
			EndAt:        time.Now().Add(24 * time.Hour),
			StartPrice:   10_000,
			BidIncrement: 1_000,
		})
		return nil
	}))

	require.Error(t, relistErr)
	assert.ErrorIs(t, relistErr, auth.ErrCommerceRestricted, "relist must remain blocked by an active restriction")

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM auctions WHERE id=$1`, auctionID).Scan(&status))
	assert.Equal(t, string(entity.StatusEnded), status, "blocked relist must not mutate the auction")

	var scheduledCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE aggregate_id=$1 AND event_type='auction.scheduled'`, auctionID).Scan(&scheduledCount))
	assert.Zero(t, scheduledCount, "blocked relist must not emit auction.scheduled")
}

// D. A persistence failure while lapsed must NOT be swallowed and must not
// claim the auction lapsed. The transaction rolls back, leaving it scheduled.
func TestActivateScheduledAuction_CommerceRestrictedSeller_PersistFailureNotSwallowed(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	dbWrap, sellerID, _, auctionID := seedScheduledAuctionFixture(t, ctx, tdb, entity.StatusScheduled)
	restriction := seedActiveRestriction(t, ctx, tdb, sellerID, auctionID)

	svc := newRestrictionWiredService(t)
	err := dbWrap.WithTx(ctx, func(tx db.Tx) error {
		return svc.ActivateScheduledAuction(ctx, failAuctionUpdateTx{Tx: tx}, ActivateScheduledAuctionInput{AuctionID: auctionID})
	})
	require.Error(t, err, "persistence failure must surface")
	assert.Contains(t, err.Error(), "forced auction persistence failure")

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM auctions WHERE id=$1`, auctionID).Scan(&status))
	assert.Equal(t, string(entity.StatusScheduled), status, "failed persistence must roll back, not claim lapsed")

	var restrictedUntil time.Time
	var violationCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT restricted_until, violation_count FROM commerce_restrictions WHERE user_id=$1`, sellerID).Scan(&restrictedUntil, &violationCount))
	assert.WithinDuration(t, restriction.RestrictedUntil, restrictedUntil, time.Second, "restriction must remain unchanged after rollback")
	assert.Equal(t, restriction.ViolationCount, violationCount)
}
