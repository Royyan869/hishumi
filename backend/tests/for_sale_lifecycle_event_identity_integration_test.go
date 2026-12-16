//go:build integration

package tests

// STEP 7E — unique lifecycle event identity (end-to-end producer proof).
//
// Business truth:
//   - for_sale.sold / for_sale.withdrawn identify ONE lifecycle transition,
//     not merely one listing row;
//   - after a listing is restored to active, the next terminal transition must
//     emit a NEW outbox event (the old key must not swallow it);
//   - re-delivery of the SAME transition stays idempotent;
//   - a restored listing never reactivates old terminal negotiation sessions;
//   - sessions with order_id are never cancelled by listing closure.
//
// The tests drive the REAL producers (order creation for SOLD,
// ForSaleService.Withdraw for WITHDRAWN) and the REAL consumer handler against
// Postgres, then inspect the canonical outbox rows.

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	forsaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forsaleImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	negotiationConsumer "github.com/hishumi/backend/internal/commerce/negotiation/consumer"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	negotiationImpl "github.com/hishumi/backend/internal/commerce/negotiation/infrastructure/repository"
	productRepo "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	platformconfigRepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	platformevents "github.com/hishumi/backend/internal/platform/events"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	pricingtokenApp "github.com/hishumi/backend/internal/pricing/token/application"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

type lifecycleOutboxEvent struct {
	ID             uuid.UUID
	IdempotencyKey string
	Payload        []byte
}

func lifecycleEventsForListing(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	eventType string,
	forSaleID uuid.UUID,
) []lifecycleOutboxEvent {
	t.Helper()

	rows, err := tdb.Pool().Query(ctx, `
		SELECT id, idempotency_key, payload
		FROM outbox
		WHERE event_type = $1 AND aggregate_id = $2
		ORDER BY created_at, id
	`, eventType, forSaleID)
	require.NoError(t, err)
	defer rows.Close()

	var events []lifecycleOutboxEvent
	for rows.Next() {
		var e lifecycleOutboxEvent
		require.NoError(t, rows.Scan(&e.ID, &e.IdempotencyKey, &e.Payload))
		events = append(events, e)
	}
	require.NoError(t, rows.Err())
	return events
}

func lifecycleObligationCount(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	sessionID uuid.UUID,
) int {
	t.Helper()

	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox
		WHERE event_type = 'negotiation.for_sale_closed_message' AND aggregate_id = $1
	`, sessionID).Scan(&count))
	return count
}

func lifecycleSessionStatusByRoom(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	roomID uuid.UUID,
) negotiationEntity.NegotiationStatus {
	t.Helper()

	var status string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT status::text FROM negotiation_sessions
		WHERE chat_room_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, roomID).Scan(&status))
	return negotiationEntity.NegotiationStatus(status)
}

func insertLifecycleIdentitySession(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	forSaleID, buyerID, sellerID, roomID uuid.UUID,
	status negotiationEntity.NegotiationStatus,
	orderID *uuid.UUID,
) *negotiationEntity.NegotiationSession {
	t.Helper()

	session := negotiationEntity.NewNegotiationSession(
		negotiationEntity.NegotiationResourceForSale, forSaleID, buyerID, sellerID,
	)
	session.SetChatRoomID(roomID)
	require.NoError(t, session.SetCurrentPrice(400_000))

	switch status {
	case negotiationEntity.NegotiationStatusAccepted:
		require.NoError(t, session.AcceptWithPrice())
	case negotiationEntity.NegotiationStatusCancelled:
		require.NoError(t, session.Cancel())
	case negotiationEntity.NegotiationStatusActive:
		// no transition
	default:
		t.Fatalf("unsupported fixture session status: %s", status)
	}

	if orderID != nil {
		session.OrderID = orderID
	}

	repo := negotiationImpl.NewNegotiationRepository()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return repo.CreateSession(ctx, tx, session)
	}))
	if orderID != nil {
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			return repo.UpdateSession(ctx, tx, session)
		}))
	}
	return session
}

func insertLifecycleIdentityOrder(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	buyerID, sellerID, forSaleID uuid.UUID,
) uuid.UUID {
	t.Helper()

	orderID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id, quantity, unit_price,
			subtotal, shipping_total, commission_percent, commission_amount, status,
			created_at, updated_at, seller_store_name_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone
		)
		VALUES ($1, $2, $3, 'for_sale', $4, 1, 400000, 400000, 0, 5, 20000, 'pending_payment', NOW(), NOW(), 'Lifecycle Seed Store',
			'Lifecycle Seller', '081234567890', 'Lifecycle Buyer', '081298765432')
	`, orderID, buyerID, sellerID, forSaleID)
	require.NoError(t, err)
	return orderID
}

func requireForSaleState(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	forSaleID uuid.UUID,
	wantStatus forsaleEntity.ForSaleStatus,
	wantLifecycleSequence int64,
) {
	t.Helper()

	var status string
	var lifecycleSequence int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT status::text, lifecycle_seq FROM for_sales WHERE id = $1
	`, forSaleID).Scan(&status, &lifecycleSequence))
	require.Equal(t, string(wantStatus), status)
	require.Equal(t, wantLifecycleSequence, lifecycleSequence)
}

func handleLifecycleEvent(
	t *testing.T,
	ctx context.Context,
	handler *negotiationConsumer.ForSaleLifecycleEventHandler,
	eventType string,
	event lifecycleOutboxEvent,
) {
	t.Helper()
	require.NoError(t, handler.Handle(ctx, platformevent.OutboxEvent{
		ID:        event.ID,
		EventType: eventType,
		Payload:   event.Payload,
	}))
}

func insertLifecycleIdentityAddress(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	id, userID uuid.UUID,
) {
	t.Helper()

	// Full canonical BPS chain (normalized, dots removed): DKI Jakarta ->
	// Jakarta Pusat -> Gambir -> Gambir. addresses.* geography FKs are
	// enforced on write, so fixtures cannot use empty codes.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO addresses (
				id, user_id, nickname,
				province_id, province_name,
				city_id, city_name,
				district_id, district_name,
				village_id, village_name,
				street_address, postal_code,
				latitude, longitude, notes,
				is_primary, is_available_for_checkout,
				created_at, updated_at
			)
			VALUES (
				$1, $2, 'Addr',
				'31', 'DKI Jakarta',
				'3171', 'Jakarta Pusat',
				'317101', 'Gambir',
				'3171011001', 'Gambir',
				'St.', '10110',
				NULL, NULL, 'lifecycle identity',
				true, true, NOW(), NOW()
			)
		`, id, userID)
		return err
	}))
}

func newLifecycleIdentitySoldFixture(t *testing.T) *shippingRateFixture {
	t.Helper()

	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)

	sellerID := uuid.New()
	buyerID := uuid.New()
	stage5User(t, ctx, tdb, sellerID)
	stage5User(t, ctx, tdb, buyerID)
	seedShippingRateSellerProfile(t, ctx, tdb, sellerID)
	seedShippingRatePlatformConfig(t, ctx, tdb)

	insertLifecycleIdentityAddress(t, ctx, tdb, uuid.New(), sellerID)
	buyerAddressID := uuid.New()
	insertLifecycleIdentityAddress(t, ctx, tdb, buyerAddressID, buyerID)

	productID, saleID := sqActiveForSale(
		t, ctx, tdb, sellerID, "Sold Identity Koi "+uuid.NewString()[:8], 1,
	)
	optionID := stage5Shipping(t, ctx, tdb, sellerID, productID)

	orderSvc := newStage5OrderService()
	orderSvc.SetProfileContactResolver(rateProfileContactResolver{})

	return &shippingRateFixture{
		ctx:            ctx,
		tdb:            tdb,
		cleanup:        cleanup,
		sellerID:       sellerID,
		buyerID:        buyerID,
		buyerAddressID: buyerAddressID,
		productID:      productID,
		saleID:         saleID,
		optionID:       optionID,
		pricingSvc:     pricingtokenApp.NewPricingTokenService(platformconfigApp.NewConfigService(platformconfigRepo.NewPlatformConfigRepository())),
		orderSvc:       orderSvc,
	}
}

func TestForSaleSold_EventIdentitySurvivesRestore(t *testing.T) {
	ctx := context.Background()
	f := newLifecycleIdentitySoldFixture(t)
	defer f.cleanup()

	appDB := db.NewFromPool(f.tdb.Pool())
	handler := negotiationConsumer.NewForSaleLifecycleEventHandler(appDB, zap.NewNop())

	activeBuyer := uuid.New()
	acceptedBuyer := uuid.New()
	orderedBuyer := uuid.New()
	oldTerminalBuyer := uuid.New()
	newBuyer := uuid.New()
	for _, id := range []uuid.UUID{activeBuyer, acceptedBuyer, orderedBuyer, oldTerminalBuyer, newBuyer} {
		stage5User(t, ctx, f.tdb, id)
	}

	activeRoom := sqSeedRoom(t, ctx, f.tdb, activeBuyer, f.sellerID)
	acceptedRoom := sqSeedRoom(t, ctx, f.tdb, acceptedBuyer, f.sellerID)
	orderedRoom := sqSeedRoom(t, ctx, f.tdb, orderedBuyer, f.sellerID)
	oldTerminalRoom := sqSeedRoom(t, ctx, f.tdb, oldTerminalBuyer, f.sellerID)
	newRoom := sqSeedRoom(t, ctx, f.tdb, newBuyer, f.sellerID)

	activeSession := insertLifecycleIdentitySession(t, ctx, f.tdb, f.saleID, activeBuyer, f.sellerID, activeRoom,
		negotiationEntity.NegotiationStatusActive, nil)
	acceptedSession := insertLifecycleIdentitySession(t, ctx, f.tdb, f.saleID, acceptedBuyer, f.sellerID, acceptedRoom,
		negotiationEntity.NegotiationStatusAccepted, nil)
	orderedSessionOrderID := insertLifecycleIdentityOrder(t, ctx, f.tdb, orderedBuyer, f.sellerID, f.saleID)
	orderedSession := insertLifecycleIdentitySession(t, ctx, f.tdb, f.saleID, orderedBuyer, f.sellerID, orderedRoom,
		negotiationEntity.NegotiationStatusAccepted, &orderedSessionOrderID)
	oldTerminalSession := insertLifecycleIdentitySession(t, ctx, f.tdb, f.saleID, oldTerminalBuyer, f.sellerID, oldTerminalRoom,
		negotiationEntity.NegotiationStatusCancelled, nil)

	// FIRST SOLD TRANSITION — real order-creation producer.
	token, _ := generateShippingRateToken(t, f)
	require.NoError(t, f.tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := f.pricingSvc.ValidateForOrderLocked(
			ctx, tx, token.Token, f.buyerID, f.productID,
			"for_sale", f.saleID, 1, f.buyerAddressID, f.optionID,
		)
		return err
	}))
	_, err := createShippingRateOrder(t, f, orderSnapshotFromShippingToken(t, token))
	require.NoError(t, err)
	requireForSaleState(t, ctx, f.tdb, f.saleID, forsaleEntity.ForSaleStatusSold, 1)

	events := lifecycleEventsForListing(t, ctx, f.tdb, platformevents.EventForSaleSold, f.saleID)
	require.Len(t, events, 1, "first sold transition must emit exactly one event")
	require.Equal(t, "for_sale.sold."+f.saleID.String()+".1", events[0].IdempotencyKey)

	handleLifecycleEvent(t, ctx, handler, platformevents.EventForSaleSold, events[0])
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		lifecycleSessionStatusByRoom(t, ctx, f.tdb, activeRoom))
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		lifecycleSessionStatusByRoom(t, ctx, f.tdb, acceptedRoom))
	require.Equal(t, negotiationEntity.NegotiationStatusAccepted,
		lifecycleSessionStatusByRoom(t, ctx, f.tdb, orderedRoom),
		"accepted session with order_id must be preserved")
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		lifecycleSessionStatusByRoom(t, ctx, f.tdb, oldTerminalRoom))
	require.Equal(t, 1, lifecycleObligationCount(t, ctx, f.tdb, activeSession.ID))
	require.Equal(t, 1, lifecycleObligationCount(t, ctx, f.tdb, acceptedSession.ID))
	require.Equal(t, 0, lifecycleObligationCount(t, ctx, f.tdb, orderedSession.ID))
	require.Equal(t, 0, lifecycleObligationCount(t, ctx, f.tdb, oldTerminalSession.ID))

	// RE-DELIVERY of the same transition is idempotent.
	handleLifecycleEvent(t, ctx, handler, platformevents.EventForSaleSold, events[0])
	require.Equal(t, 1, lifecycleObligationCount(t, ctx, f.tdb, activeSession.ID),
		"a re-delivered transition must not create a second obligation")
	require.Equal(t, 1, lifecycleObligationCount(t, ctx, f.tdb, acceptedSession.ID),
		"a re-delivered transition must not create a second obligation")
	var totalObligations int
	require.NoError(t, f.tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox WHERE event_type = $1
	`, platformevents.EventNegotiationForSaleClosedMessage).Scan(&totalObligations))
	require.Equal(t, 2, totalObligations,
		"only the two actually-closed sessions may produce obligations")

	// RESTORE the listing (canonical sold -> active stock restore path).
	require.NoError(t, f.tdb.WithTx(ctx, func(tx db.Tx) error {
		repo := forsaleImpl.NewForSaleRepository()
		sale, err := repo.GetForUpdate(ctx, tx, f.saleID)
		if err != nil {
			return err
		}
		if err := sale.RestoreQuantity(1); err != nil {
			return err
		}
		return repo.UpdateStock(ctx, tx, sale)
	}))
	requireForSaleState(t, ctx, f.tdb, f.saleID, forsaleEntity.ForSaleStatusActive, 1)
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		lifecycleSessionStatusByRoom(t, ctx, f.tdb, activeRoom),
		"restore must not reactivate an old terminal session")

	// New negotiation after restore.
	newSession := insertLifecycleIdentitySession(t, ctx, f.tdb, f.saleID, newBuyer, f.sellerID, newRoom,
		negotiationEntity.NegotiationStatusActive, nil)

	// STALE REDELIVERY: event 1 is no longer the current lifecycle transition.
	// It must be a successful no-op and must not cancel the new session.
	handleLifecycleEvent(t, ctx, handler, platformevents.EventForSaleSold, events[0])
	require.Equal(t, negotiationEntity.NegotiationStatusActive,
		lifecycleSessionStatusByRoom(t, ctx, f.tdb, newRoom),
		"a stale SOLD event must not cancel a session created after restore")
	require.Equal(t, 0, lifecycleObligationCount(t, ctx, f.tdb, newSession.ID),
		"a stale SOLD event must not create a closure obligation")

	// SECOND SOLD TRANSITION — real producer again.
	token2, _ := generateShippingRateToken(t, f)
	require.NoError(t, f.tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := f.pricingSvc.ValidateForOrderLocked(
			ctx, tx, token2.Token, f.buyerID, f.productID,
			"for_sale", f.saleID, 1, f.buyerAddressID, f.optionID,
		)
		return err
	}))
	_, err = createShippingRateOrder(t, f, orderSnapshotFromShippingToken(t, token2))
	require.NoError(t, err)
	requireForSaleState(t, ctx, f.tdb, f.saleID, forsaleEntity.ForSaleStatusSold, 2)

	events = lifecycleEventsForListing(t, ctx, f.tdb, platformevents.EventForSaleSold, f.saleID)
	require.Len(t, events, 2, "second sold transition must emit a second event")
	require.Equal(t, "for_sale.sold."+f.saleID.String()+".2", events[1].IdempotencyKey)
	require.NotEqual(t, events[0].IdempotencyKey, events[1].IdempotencyKey,
		"a new transition after restore must have a new identity")

	handleLifecycleEvent(t, ctx, handler, platformevents.EventForSaleSold, events[1])
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		lifecycleSessionStatusByRoom(t, ctx, f.tdb, newRoom),
		"the session created after restore must be closed by the new event")
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		lifecycleSessionStatusByRoom(t, ctx, f.tdb, activeRoom),
		"the old terminal session must remain cancelled")
	require.Equal(t, negotiationEntity.NegotiationStatusAccepted,
		lifecycleSessionStatusByRoom(t, ctx, f.tdb, orderedRoom),
		"the order-backed session must never be cancelled by listing closure")
	require.Equal(t, 1, lifecycleObligationCount(t, ctx, f.tdb, newSession.ID))
}

func TestForSaleWithdrawn_EventIdentitySurvivesRestore(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	sellerID := uuid.New()
	stage5User(t, ctx, tdb, sellerID)
	// GEO-2.2A F2 fail-closed contract: moderation restoration activates only
	// with a valid primary origin. This test proves lifecycle-event identity
	// across a genuine withdrawn -> active restore, so the fixture seeds the
	// seller's real primary address (valid BPS chain, available for checkout).
	insertLifecycleIdentityAddress(t, ctx, tdb, uuid.New(), sellerID)
	_, saleID := sqActiveForSale(t, ctx, tdb, sellerID, "Withdraw Identity Koi", 1)

	appDB := db.NewFromPool(tdb.Pool())
	forsaleSvc := forsaleApp.NewForSaleService(forsaleApp.ForSaleServiceDependencies{
		ForSaleRepo: forsaleImpl.NewForSaleRepository(),
		ProductRepo: productRepo.NewProductRepository(),
		OutboxRepo:  outboxRepo.NewOutboxRepository(appDB),
		ChatRepo:    chatRepo.NewChatRepository(),
		AddressRepo: addressRepoImpl.NewAddressRepository(),
	})
	handler := negotiationConsumer.NewForSaleLifecycleEventHandler(appDB, zap.NewNop())

	activeBuyer := uuid.New()
	acceptedBuyer := uuid.New()
	orderedBuyer := uuid.New()
	oldTerminalBuyer := uuid.New()
	newBuyer := uuid.New()
	for _, id := range []uuid.UUID{activeBuyer, acceptedBuyer, orderedBuyer, oldTerminalBuyer, newBuyer} {
		stage5User(t, ctx, tdb, id)
	}

	activeRoom := sqSeedRoom(t, ctx, tdb, activeBuyer, sellerID)
	acceptedRoom := sqSeedRoom(t, ctx, tdb, acceptedBuyer, sellerID)
	orderedRoom := sqSeedRoom(t, ctx, tdb, orderedBuyer, sellerID)
	oldTerminalRoom := sqSeedRoom(t, ctx, tdb, oldTerminalBuyer, sellerID)
	newRoom := sqSeedRoom(t, ctx, tdb, newBuyer, sellerID)

	activeSession := insertLifecycleIdentitySession(t, ctx, tdb, saleID, activeBuyer, sellerID, activeRoom,
		negotiationEntity.NegotiationStatusActive, nil)
	acceptedSession := insertLifecycleIdentitySession(t, ctx, tdb, saleID, acceptedBuyer, sellerID, acceptedRoom,
		negotiationEntity.NegotiationStatusAccepted, nil)
	orderedSessionOrderID := insertLifecycleIdentityOrder(t, ctx, tdb, orderedBuyer, sellerID, saleID)
	orderedSession := insertLifecycleIdentitySession(t, ctx, tdb, saleID, orderedBuyer, sellerID, orderedRoom,
		negotiationEntity.NegotiationStatusAccepted, &orderedSessionOrderID)
	oldTerminalSession := insertLifecycleIdentitySession(t, ctx, tdb, saleID, oldTerminalBuyer, sellerID, oldTerminalRoom,
		negotiationEntity.NegotiationStatusCancelled, nil)

	// FIRST WITHDRAWN TRANSITION — real seller producer.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return forsaleSvc.Withdraw(ctx, tx, saleID)
	}))
	requireForSaleState(t, ctx, tdb, saleID, forsaleEntity.ForSaleStatusWithdrawn, 1)

	events := lifecycleEventsForListing(t, ctx, tdb, platformevents.EventForSaleWithdrawn, saleID)
	require.Len(t, events, 1, "first withdrawn transition must emit exactly one event")
	require.Equal(t, "for_sale.withdrawn."+saleID.String()+".1", events[0].IdempotencyKey)

	handleLifecycleEvent(t, ctx, handler, platformevents.EventForSaleWithdrawn, events[0])
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		lifecycleSessionStatusByRoom(t, ctx, tdb, activeRoom))
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		lifecycleSessionStatusByRoom(t, ctx, tdb, acceptedRoom))
	require.Equal(t, negotiationEntity.NegotiationStatusAccepted,
		lifecycleSessionStatusByRoom(t, ctx, tdb, orderedRoom),
		"accepted session with order_id must be preserved")
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		lifecycleSessionStatusByRoom(t, ctx, tdb, oldTerminalRoom))
	require.Equal(t, 1, lifecycleObligationCount(t, ctx, tdb, activeSession.ID))
	require.Equal(t, 1, lifecycleObligationCount(t, ctx, tdb, acceptedSession.ID))
	require.Equal(t, 0, lifecycleObligationCount(t, ctx, tdb, orderedSession.ID))
	require.Equal(t, 0, lifecycleObligationCount(t, ctx, tdb, oldTerminalSession.ID))

	// RE-DELIVERY of the same transition is idempotent.
	handleLifecycleEvent(t, ctx, handler, platformevents.EventForSaleWithdrawn, events[0])
	require.Equal(t, 1, lifecycleObligationCount(t, ctx, tdb, activeSession.ID),
		"a re-delivered transition must not create a second obligation")
	require.Equal(t, 1, lifecycleObligationCount(t, ctx, tdb, acceptedSession.ID),
		"a re-delivered transition must not create a second obligation")
	var totalObligations int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox WHERE event_type = $1
	`, platformevents.EventNegotiationForSaleClosedMessage).Scan(&totalObligations))
	require.Equal(t, 2, totalObligations,
		"only the two actually-closed sessions may produce obligations")

	// CANONICAL MODERATION RESTORE: withdrawn -> active.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		outcome, err := forsaleSvc.RestoreFromModeration(ctx, tx, saleID)
		if err != nil {
			return err
		}
		if outcome != forsaleApp.ModerationRestoreActivated {
			return fmt.Errorf("moderation restore outcome = %q, want %q", outcome, forsaleApp.ModerationRestoreActivated)
		}
		return nil
	}))
	requireForSaleState(t, ctx, tdb, saleID, forsaleEntity.ForSaleStatusActive, 1)
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		lifecycleSessionStatusByRoom(t, ctx, tdb, activeRoom),
		"restore must not reactivate an old terminal session")

	// New negotiation after restore.
	newSession := insertLifecycleIdentitySession(t, ctx, tdb, saleID, newBuyer, sellerID, newRoom,
		negotiationEntity.NegotiationStatusActive, nil)

	// STALE REDELIVERY: event 1 is no longer the current lifecycle transition.
	// It must be a successful no-op and must not cancel the new session.
	handleLifecycleEvent(t, ctx, handler, platformevents.EventForSaleWithdrawn, events[0])
	require.Equal(t, negotiationEntity.NegotiationStatusActive,
		lifecycleSessionStatusByRoom(t, ctx, tdb, newRoom),
		"a stale WITHDRAWN event must not cancel a session created after restore")
	require.Equal(t, 0, lifecycleObligationCount(t, ctx, tdb, newSession.ID),
		"a stale WITHDRAWN event must not create a closure obligation")

	// SECOND WITHDRAWN TRANSITION — real producer again.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return forsaleSvc.Withdraw(ctx, tx, saleID)
	}))
	requireForSaleState(t, ctx, tdb, saleID, forsaleEntity.ForSaleStatusWithdrawn, 2)

	events = lifecycleEventsForListing(t, ctx, tdb, platformevents.EventForSaleWithdrawn, saleID)
	require.Len(t, events, 2, "second withdrawn transition must emit a second event")
	require.Equal(t, "for_sale.withdrawn."+saleID.String()+".2", events[1].IdempotencyKey)
	require.NotEqual(t, events[0].IdempotencyKey, events[1].IdempotencyKey,
		"a new transition after restore must have a new identity")

	handleLifecycleEvent(t, ctx, handler, platformevents.EventForSaleWithdrawn, events[1])
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		lifecycleSessionStatusByRoom(t, ctx, tdb, newRoom),
		"the session created after restore must be closed by the new event")
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		lifecycleSessionStatusByRoom(t, ctx, tdb, activeRoom),
		"the old terminal session must remain cancelled")
	require.Equal(t, negotiationEntity.NegotiationStatusAccepted,
		lifecycleSessionStatusByRoom(t, ctx, tdb, orderedRoom),
		"the order-backed session must never be cancelled by listing closure")
	require.Equal(t, 1, lifecycleObligationCount(t, ctx, tdb, newSession.ID))
}
