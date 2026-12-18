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
	"go.uber.org/zap/zaptest/observer"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	shippingRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

type auctionStartAccountStatusStub struct{}

func (auctionStartAccountStatusStub) EnsureActive(context.Context, uuid.UUID) error { return nil }
func (auctionStartAccountStatusStub) GetStatus(context.Context, uuid.UUID) (string, error) {
	return "active", nil
}
func (auctionStartAccountStatusStub) IsBanned(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

type auctionStartRoleCheckerStub struct{}

func (auctionStartRoleCheckerStub) IsAdmin(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}
func (auctionStartRoleCheckerStub) IsSeller(context.Context, uuid.UUID) (bool, error) {
	return true, nil
}
func (auctionStartRoleCheckerStub) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	return true, nil
}

func (auctionStartRoleCheckerStub) HasActiveSellerCapabilityTx(_ context.Context, _ db.Tx, _ uuid.UUID) (bool, error) {
	return true, nil
}

func (auctionStartRoleCheckerStub) HasSellerActiveAuctionAuthorityTx(_ context.Context, _ db.Tx, _ uuid.UUID) (bool, error) {
	return true, nil
}

// seedAuctionStartRestrictionFixture creates a scheduled auction whose start
// time has passed, plus valid shipping coverage.
func seedAuctionStartRestrictionFixture(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
) (sellerID, productID, auctionID uuid.UUID) {
	t.Helper()

	dbWrap := db.NewFromPool(tdb.Pool())
	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		sellerID = uuid.New()
		_, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at) VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@test.invalid")
		if err != nil {
			return err
		}
		productID = uuid.New()
		_, err = tx.Exec(ctx, `INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at) VALUES ($1, $2, 'Koi', 'desc', '[]', 'kohaku', 'unknown', '1_3_days', NOW(), NOW())`, productID, sellerID)
		return err
	}))

	startPast := time.Now().Add(-10 * time.Second)
	end := startPast.Add(24 * time.Hour)
	auctionID = uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, buy_now_price, start_at, end_at, current_bid, current_winner_id, status, created_at, updated_at, anti_snipe_extension_seconds)
		VALUES ($1, $2, $3, 10000, 1000, NULL, $4, $5, NULL, NULL, $6, NOW(), NOW(), 0)
	`, auctionID, sellerID, productID, startPast, end, string(auctionEntity.StatusScheduled))
	require.NoError(t, err)

	require.NoError(t, dbWrap.WithTx(ctx, func(tx db.Tx) error {
		optionID := uuid.New()
		if _, err := tx.Exec(ctx, `
			INSERT INTO shipping_options (id, seller_id, name, transport_type, is_active, created_at, updated_at, internal_purpose)
			VALUES ($1, $2, $3, 'train', true, NOW(), NOW(), '')
		`, optionID, sellerID, "JNE-"+optionID.String()[:8]); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO shipping_coverages (id, shipping_option_id, province_code, province_name, province_rate, is_available, created_at)
			VALUES ($1, $2, '31', 'DKI Jakarta', $3, true, NOW())
		`, uuid.New(), optionID, int64(15_000)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO product_shipping_options (product_id, shipping_option_id, sort_order, created_at)
			VALUES ($1, $2, 0, NOW())
		`, productID, optionID)
		return err
	}))

	return sellerID, productID, auctionID
}

func seedAuctionStartRestriction(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	sellerID, auctionID uuid.UUID,
) {
	t.Helper()

	repo := commercegovrepo.NewRepository()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := commercegov.RecordViolationAndRestrict(ctx, tx, repo, commercegov.RecordInput{
			UserID:        sellerID,
			ViolationType: commercegov.ViolationSellerShippingDefault,
			SourceType:    commercegov.SourceTypeAuction,
			SourceID:      auctionID,
			Reason:        "integration fixture: active seller restriction",
		})
		return err
	}))
}

func newAuctionStartRestrictionService(logger *zap.Logger) *auctionApp.AuctionService {
	shippingSetupRepo := shippingRepo.NewShippingSetupRepository()
	coverageRepo := shippingRepo.NewShippingCoverageRepository()
	productShippingRepo := shippingRepo.NewProductShippingSetupRepository(shippingSetupRepo)
	svc := auctionApp.NewAuctionService(
		auctionStartAccountStatusStub{},
		nil,
		shippingSetupRepo,
		coverageRepo,
		productShippingRepo,
		outboxRepo.NewOutboxRepository(nil),
		nil,
		auctionStartRoleCheckerStub{},
		nil,
		logger,
	)
	svc.SetCommerceGovRepository(commercegovrepo.NewRepository())
	return svc
}

// B. The worker must handle the business denial terminally: the auction
// becomes lapsed, no transient failure is logged, and the next poll no longer
// selects it.
func TestAuctionStartWorker_CommerceRestrictedSeller_LapsesAndStopsPolling(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()
	dbWrap := db.NewFromPool(pool)

	sellerID, _, auctionID := seedAuctionStartRestrictionFixture(t, ctx, tdb)
	seedAuctionStartRestriction(t, ctx, tdb, sellerID, auctionID)

	core, observed := observer.New(zap.InfoLevel)
	logger := zap.New(core)
	w := NewAuctionStartWorker(dbWrap, newAuctionStartRestrictionService(logger), logger, AuctionStartWorkerConfig{
		PollInterval: time.Hour,
		BatchSize:    50,
	})

	w.checkStartingAuctions()

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM auctions WHERE id=$1`, auctionID).Scan(&status))
	assert.Equal(t, string(auctionEntity.StatusLapsed), status, "restricted seller's auction must lapse")

	var handled bool
	for _, entry := range observed.All() {
		if entry.Message == "Seller commerce restricted, lapsing scheduled auction" {
			handled = true
		}
		if entry.Level == zap.ErrorLevel && entry.Message == "Failed to start auction" {
			t.Fatalf("business denial must not be logged as a transient failure: %+v", entry.ContextMap())
		}
	}
	assert.True(t, handled, "worker must log the handled business denial at info level")

	// The handled auction is gone from the worker's candidate set ...
	ids, err := w.findStartingAuctionIDs(ctx, 50)
	require.NoError(t, err)
	assert.NotContains(t, ids, auctionID, "lapsed auction must not be selected again")

	// ... and a second poll produces no repeated failure log.
	w.checkStartingAuctions()
	var errorLogs int
	for _, entry := range observed.All() {
		if entry.Level == zap.ErrorLevel && entry.Message == "Failed to start auction" {
			errorLogs++
		}
	}
	assert.Zero(t, errorLogs, "no repeated failure log after the terminal lapse")
}

var _ auth.RoleChecker = auctionStartRoleCheckerStub{}
var _ auctionApp.AuctionAuthorityChecker = auctionStartRoleCheckerStub{}
var _ auth.AccountStatusChecker = auctionStartAccountStatusStub{}
