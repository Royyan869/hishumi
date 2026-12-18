//go:build integration

package application

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type bidTransitionRow struct {
	EventType      string
	IdempotencyKey string
	Payload        map[string]any
}

func newBidTransitionService(database *db.DB) *AuctionService {
	service := NewAuctionService(
		noopAccountStatusForRevalidation{},
		nil,
		nil,
		nil,
		nil,
		outboxRepo.NewOutboxRepository(database),
		nil,
		auctionRoleCheckerStub{hasCapability: true},
		nil,
		zap.NewNop(),
	)
	// These tests exercise the pre-existing auction rules; the dedicated
	// integration test proves the KYC gate itself with the real authority.
	service.SetBidderKYCGuard(approvedBidderKYCStub{})
	// BLOCK ENFORCEMENT: canonical authority, exactly as production wires it.
	wireTestBlockGuard(service)
	service.SetCommerceGovRepository(commercegovrepo.NewRepository())
	return service
}

// approvedBidderKYCStub lets auction-semantics tests assume an approved bidder
// without seeding KYC rows for every fixture bidder.
type approvedBidderKYCStub struct{}

func (approvedBidderKYCStub) IsUserVerifiedTx(context.Context, db.Tx, uuid.UUID) (bool, error) {
	return true, nil
}

func seedBidTransitionFixture(
	t *testing.T,
	ctx context.Context,
	database *db.DB,
	sellerID, productID uuid.UUID,
	endAt time.Time,
) uuid.UUID {
	t.Helper()

	_, err := database.Pool().Exec(ctx, `
		INSERT INTO products (
			id, seller_id, title, description, media_urls, variety_custom,
			gender, preparation_time, created_at, updated_at
		)
		VALUES ($1, $2, 'Bid transition', 'desc', '[]', 'Koi',
			'unknown', '1_3_days', NOW(), NOW())
	`, productID, sellerID)
	require.NoError(t, err)

	auctionID := uuid.New()
	_, err = database.Pool().Exec(ctx, `
		INSERT INTO auctions (
			id, seller_id, product_id, start_price, bid_increment,
			start_at, end_at, status, created_at, updated_at,
			anti_snipe_extension_seconds
		)
		VALUES ($1, $2, $3, 10000, 1000,
			NOW() - INTERVAL '1 hour', $4, 'active', NOW(), NOW(), 0)
	`, auctionID, sellerID, productID, endAt)
	require.NoError(t, err)
	return auctionID
}

func loadBidTransitionEvents(t *testing.T, ctx context.Context, database *db.DB, auctionID uuid.UUID) []bidTransitionRow {
	t.Helper()

	rows, err := database.Pool().Query(ctx, `
		SELECT event_type, idempotency_key, payload
		FROM outbox
		WHERE payload->>'auction_id' = $1
		  AND event_type IN ('auction.bid.placed', 'auction.bid.updated', 'auction.extended')
		ORDER BY event_type, idempotency_key
	`, auctionID.String())
	require.NoError(t, err)
	defer rows.Close()

	var out []bidTransitionRow
	for rows.Next() {
		var row bidTransitionRow
		var payload []byte
		require.NoError(t, rows.Scan(&row.EventType, &row.IdempotencyKey, &payload))
		require.NoError(t, json.Unmarshal(payload, &row.Payload))
		out = append(out, row)
	}
	require.NoError(t, rows.Err())
	return out
}

func payloadInt64(t *testing.T, payload map[string]any, key string) int64 {
	t.Helper()
	value, ok := payload[key].(float64)
	require.True(t, ok, "payload %s must be numeric, got %T", key, payload[key])
	return int64(value)
}

func payloadString(t *testing.T, payload map[string]any, key string) string {
	t.Helper()
	value, ok := payload[key].(string)
	require.True(t, ok, "payload %s must be a string, got %T", key, payload[key])
	return value
}

func TestPlaceBid_EmitsCanonicalLeadingOutbidTransitionAndPerBidInvalidation(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	service := newBidTransitionService(database)

	sellerID := uuid.New()
	bidderA := uuid.New()
	bidderB := uuid.New()
	bidderC := uuid.New()
	for _, id := range []uuid.UUID{sellerID, bidderA, bidderB, bidderC} {
		_, err := database.Pool().Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())
		`, id, "fb-"+id.String(), id.String()+"@test.invalid")
		require.NoError(t, err)
	}

	auctionID := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))

	place := func(bidderID uuid.UUID, amount int64, key string) {
		require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
			_, err := service.PlaceBid(ctx, tx, PlaceBidInput{
				AuctionID:      auctionID,
				BidderID:       bidderID,
				Amount:         amount,
				IdempotencyKey: key,
			})
			return err
		}))
	}

	place(bidderA, 10000, "bid-a-1")
	place(bidderB, 11000, "bid-b-1")
	place(bidderC, 12000, "bid-c-1")
	place(bidderA, 13000, "bid-a-2")

	events := loadBidTransitionEvents(t, ctx, database, auctionID)

	var placed []bidTransitionRow
	var updated []bidTransitionRow
	for _, event := range events {
		switch event.EventType {
		case "auction.bid.placed":
			placed = append(placed, event)
		case "auction.bid.updated":
			updated = append(updated, event)
		}
	}

	sort.Slice(placed, func(i, j int) bool {
		return payloadInt64(t, placed[i].Payload, "amount") < payloadInt64(t, placed[j].Payload, "amount")
	})
	require.Len(t, placed, 4, "one placed event per accepted bid")

	wantPrevious := []string{"", bidderA.String(), bidderB.String(), bidderC.String()}
	for i, event := range placed {
		got, _ := event.Payload["previous_winner_id"].(string)
		require.Equal(t, wantPrevious[i], got, "placed event %d previous leader", i)
	}

	sort.Slice(updated, func(i, j int) bool {
		return payloadInt64(t, updated[i].Payload, "current_bid") < payloadInt64(t, updated[j].Payload, "current_bid")
	})
	require.Len(t, updated, 4, "the per-bid invalidation must not be swallowed after the first bid")
	keys := map[string]struct{}{}
	for _, event := range updated {
		keys[event.IdempotencyKey] = struct{}{}
	}
	require.Len(t, keys, 4, "every accepted bid owns a distinct outbox idempotency key")

	wantCurrent := []string{bidderA.String(), bidderB.String(), bidderC.String(), bidderA.String()}
	wantAudience := [][]uuid.UUID{
		{bidderA},
		{bidderA, bidderB},
		{bidderA, bidderB, bidderC},
		{bidderA, bidderB, bidderC},
	}
	for i, event := range updated {
		require.Equal(t, wantCurrent[i], payloadString(t, event.Payload, "current_winner"))
		audience, ok := event.Payload["audience_user_ids"].([]any)
		require.True(t, ok, "bid.updated must carry the server-resolved participant audience")
		require.Len(t, audience, len(wantAudience[i]))
		for _, expected := range wantAudience[i] {
			require.Contains(t, audience, expected.String())
		}
	}

	// Invalid bid: no event, no transaction side effect.
	err := database.WithTx(ctx, func(tx db.Tx) error {
		_, err := service.PlaceBid(ctx, tx, PlaceBidInput{
			AuctionID:      auctionID,
			BidderID:       bidderB,
			Amount:         100,
			IdempotencyKey: "bid-invalid",
		})
		return err
	})
	require.Error(t, err)
	require.Len(t, loadBidTransitionEvents(t, ctx, database, auctionID), len(events))

	// Forced rollback after a valid in-tx bid leaves no outbox event behind.
	err = database.WithTx(ctx, func(tx db.Tx) error {
		_, placeErr := service.PlaceBid(ctx, tx, PlaceBidInput{
			AuctionID:      auctionID,
			BidderID:       bidderB,
			Amount:         14000,
			IdempotencyKey: "bid-rollback",
		})
		require.NoError(t, placeErr)
		return errors.New("force rollback")
	})
	require.Error(t, err)
	require.Len(t, loadBidTransitionEvents(t, ctx, database, auctionID), len(events))
}

func TestPlaceBid_AntiSnipingExtensionIsAuditOnlyAndBidUpdatedCarriesAudience(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	service := newBidTransitionService(database)

	sellerID := uuid.New()
	bidderA := uuid.New()
	bidderB := uuid.New()
	for _, id := range []uuid.UUID{sellerID, bidderA, bidderB} {
		_, err := database.Pool().Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())
		`, id, "fb-"+id.String(), id.String()+"@test.invalid")
		require.NoError(t, err)
	}

	auctionID := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(4*time.Minute))

	place := func(bidderID uuid.UUID, amount int64, key string) {
		require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
			_, err := service.PlaceBid(ctx, tx, PlaceBidInput{
				AuctionID:      auctionID,
				BidderID:       bidderID,
				Amount:         amount,
				IdempotencyKey: key,
			})
			return err
		}))
	}

	place(bidderA, 10000, "ext-a")

	// Simulate the clock moving close to the extended end so the next valid
	// bid lands inside the anti-snipe window again. This changes only test
	// timing; bid/settlement semantics remain canonical.
	_, err := database.Pool().Exec(ctx,
		`UPDATE auctions SET end_at = NOW() + INTERVAL '4 minutes' WHERE id = $1`, auctionID)
	require.NoError(t, err)

	place(bidderB, 11000, "ext-b")

	events := loadBidTransitionEvents(t, ctx, database, auctionID)
	var extended []bidTransitionRow
	for _, event := range events {
		if event.EventType == "auction.extended" {
			extended = append(extended, event)
		}
	}
	require.Len(t, extended, 2, "each anti-snipe extension must own an audit outbox row")
	keys := map[string]struct{}{}
	for _, event := range extended {
		keys[event.IdempotencyKey] = struct{}{}
		require.NotEmpty(t, payloadString(t, event.Payload, "new_end_at"))
	}
	require.Len(t, keys, 2, "second extension must not be swallowed by the first event key")

	// The only realtime invalidation for these bids is auction.bid.updated;
	// extension is audit-only. Both bids must still have their per-bid
	// participant audience on that canonical event.
	var updated []bidTransitionRow
	for _, event := range events {
		if event.EventType == "auction.bid.updated" {
			updated = append(updated, event)
		}
	}
	require.Len(t, updated, 2)
	for _, event := range updated {
		audience, ok := event.Payload["audience_user_ids"].([]any)
		require.True(t, ok)
		require.NotEmpty(t, audience)
	}

	// Extension is part of the same bid transaction: the auction itself is
	// still active and its end time moved, but no bidding/settlement semantics
	// are changed here.
	var endAt time.Time
	var status string
	require.NoError(t, database.Pool().QueryRow(ctx,
		`SELECT end_at, status::text FROM auctions WHERE id = $1`, auctionID,
	).Scan(&endAt, &status))
	require.True(t, endAt.After(time.Now().Add(5*time.Minute)))
	require.Equal(t, string(entity.StatusActive), status)
}
