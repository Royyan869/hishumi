//go:build integration

package worker

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/event"
	"github.com/stretchr/testify/require"
)

// Phase 2B.4 ? real PostgreSQL proof for the outbid notification authority.
//
// It proves:
//   - only the displaced leader receives auction.bid.outbid;
//   - the notification entity is the CAUSING BID, so two legitimate outbids of
//     the same bidder on the same auction are distinct;
//   - retrying the same outbox event is a notification no-op (no duplicate
//     notification, no duplicate notification.created outbox row);
//   - the canonical notification.created realtime row is emitted only when a
//     notification row was actually inserted.
func TestAuctionOutbidNotification_IsTransitionScopedAndIdempotent(t *testing.T) {
	ctx := context.Background()
	f := newNotifRealtimeFixture(t)
	appDB := f.appDB

	auctionID := uuid.New()
	productID := uuid.New()
	sellerID := f.sender
	previousLeaderID := f.recipient
	newLeaderID := f.bystander

	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO products (
			id, seller_id, title, description, gender, variety_custom,
			preparation_time, created_at, updated_at
		)
		VALUES ($1, $2, 'Outbid proof', 'Outbid proof', 'unknown', 'Koi',
			'1_3_days', NOW(), NOW())
	`, productID, sellerID)
	require.NoError(t, err)

	_, err = appDB.Pool().Exec(ctx, `
		INSERT INTO auctions (
			id, seller_id, product_id, start_price, bid_increment,
			start_at, end_at, current_bid, current_winner_id, status,
			created_at, updated_at, anti_snipe_extension_seconds
		)
		VALUES ($1, $2, $3, 10000, 1000,
			NOW() - INTERVAL '1 hour', NOW() + INTERVAL '1 hour',
			150000, $4, 'active', NOW(), NOW(), 0)
	`, auctionID, sellerID, productID, newLeaderID)
	require.NoError(t, err)

	firstBidID := uuid.New()
	secondBidID := uuid.New()

	makePayload := func(bidID uuid.UUID) []byte {
		payload, err := json.Marshal(AuctionBidPayload{
			BidID:            bidID.String(),
			AuctionID:        auctionID.String(),
			BidderID:         newLeaderID.String(),
			Amount:           175000,
			PreviousWinnerID: previousLeaderID.String(),
		})
		require.NoError(t, err)
		return payload
	}

	eventID := uuid.New()
	handle := func(bidID uuid.UUID) {
		require.NoError(t, f.handler.Handle(ctx, event.OutboxEvent{
			ID:            eventID,
			AggregateType: "auction",
			AggregateID:   auctionID,
			EventType:     "auction.bid.placed",
			Payload:       makePayload(bidID),
		}))
	}

	handle(firstBidID)

	var total int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM notifications WHERE recipient_id = ANY($1)`,
		[]uuid.UUID{sellerID, previousLeaderID, newLeaderID},
	).Scan(&total))
	require.Equal(t, 2, total, "seller + displaced leader only")

	var outbidEntity uuid.UUID
	var outbidActorKind string
	require.NoError(t, appDB.Pool().QueryRow(ctx, `
		SELECT entity_id, actor_kind::text
		FROM notifications
		WHERE recipient_id = $1 AND type = 'auction.bid.outbid'
	`, previousLeaderID).Scan(&outbidEntity, &outbidActorKind))
	require.Equal(t, firstBidID, outbidEntity, "dedupe identity is the causing bid")
	require.Equal(t, "anonymized", outbidActorKind)

	var bidderNotifications int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM notifications WHERE recipient_id = $1 AND type = 'auction.bid.outbid'`,
		newLeaderID,
	).Scan(&bidderNotifications))
	require.Zero(t, bidderNotifications, "new leader must never receive an outbid notification")

	var createdEvents int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox WHERE event_type = 'notification.created'`,
	).Scan(&createdEvents))
	require.Equal(t, 2, createdEvents, "one notification.created per inserted notification")

	// Same outbox event retry: both inserts dedup, push/realtime obligations do
	// not multiply.
	handle(firstBidID)
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM notifications WHERE recipient_id = ANY($1)`,
		[]uuid.UUID{sellerID, previousLeaderID, newLeaderID},
	).Scan(&total))
	require.Equal(t, 2, total, "retry must not duplicate notifications")
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox WHERE event_type = 'notification.created'`,
	).Scan(&createdEvents))
	require.Equal(t, 2, createdEvents, "retry must not duplicate notification.created")

	// A second, legitimate outbid of the same leader by the same actor must be
	// distinguishable because its causing bid is different.
	handle(secondBidID)
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM notifications WHERE recipient_id = ANY($1)`,
		[]uuid.UUID{sellerID, previousLeaderID, newLeaderID},
	).Scan(&total))
	require.Equal(t, 3, total, "second outbid is a distinct notification")
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM notifications WHERE recipient_id = $1 AND type = 'auction.bid.outbid'`,
		previousLeaderID,
	).Scan(&bidderNotifications))
	require.Equal(t, 2, bidderNotifications)
}
