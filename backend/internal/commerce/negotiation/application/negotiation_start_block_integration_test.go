//go:build integration

package application_test

// BLOCK CONVERGENCE — NEGOTIATION START (runtime proof against real Postgres).
//
// Proves the bilateral Block invariant at NegotiationService.StartNegotiation
// with the check inside the session-insert transaction (lock + check +
// insert in one tx):
//
//   - no block → start succeeds (baseline);
//   - block in either direction → start denied with
//     ErrNegotiationBlockedByRelationship, and no session row is created;
//   - block-authority unwired → start fails closed;
//   - serialization: a start tx holding the pair lock commits before a racing
//     Block; a Block committed first makes a later start fail;
//   - an existing session still counters and accepts after Block (lifecycle
//     preserved); only a NEW start is denied.

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	negotiationApp "github.com/hishumi/backend/internal/commerce/negotiation/application"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	outboxImpl "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	socialApp "github.com/hishumi/backend/internal/social/graph/application"
	socialRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

func startTestNegotiation(t *testing.T, ctx context.Context, svc *negotiationApp.NegotiationService, forSaleID, buyerID, roomID, roomOther uuid.UUID, price int64) (*negotiationEntity.NegotiationSession, error) {
	t.Helper()
	return svc.StartNegotiation(ctx, negotiationApp.StartNegotiationRequest{
		ResourceType:           negotiationEntity.NegotiationResourceForSale,
		ForSaleID:              forSaleID,
		BuyerID:                buyerID,
		InitialPrice:           price,
		RoomID:                 roomID,
		RoomOtherParticipantID: roomOther,
	})
}

func countNegotiationSessions(t *testing.T, ctx context.Context, h *negotiationLinkageTestHarness, forSaleID, buyerID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM negotiation_sessions WHERE for_sale_id = $1 AND buyer_id = $2`,
		forSaleID, buyerID).Scan(&n))
	return n
}

func seedBlockNegotiationFixture(t *testing.T, ctx context.Context, h *negotiationLinkageTestHarness) (buyerID, sellerID, forSaleID, roomID uuid.UUID) {
	t.Helper()
	buyerID = insertLinkageTestUser(t, ctx, h.tdb)
	sellerID = insertLinkageTestUser(t, ctx, h.tdb)
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		forSaleID = insertLinkageTestForSale(t, ctx, tx, h.forSaleRepo, sellerID)
		roomID = insertLinkageTestDirectRoom(t, ctx, tx, buyerID, sellerID)
		return nil
	}))
	return buyerID, sellerID, forSaleID, roomID
}

func insertLinkageBlock(t *testing.T, ctx context.Context, h *negotiationLinkageTestHarness, blockerID, blockedID uuid.UUID) {
	t.Helper()
	_, err := h.tdb.Pool().Exec(ctx,
		`INSERT INTO user_blocks (blocker_id, blocked_id) VALUES ($1, $2)`,
		blockerID, blockedID)
	require.NoError(t, err)
}

// No block → start succeeds.
func TestNegotiationStart_Block_NoBlock_Succeeds(t *testing.T) {
	h, cleanup := setupNegotiationLinkageHarness(t)
	defer cleanup()
	ctx := context.Background()

	buyerID, sellerID, forSaleID, roomID := seedBlockNegotiationFixture(t, ctx, h)
	session, err := startTestNegotiation(t, ctx, h.svc, forSaleID, buyerID, roomID, sellerID, 400000)
	require.NoError(t, err)
	require.NotNil(t, session)
	require.Equal(t, 1, countNegotiationSessions(t, ctx, h, forSaleID, buyerID))
}

// Seller blocks buyer → start denied, no session created.
func TestNegotiationStart_Block_SellerBlocksBuyer_Denied(t *testing.T) {
	h, cleanup := setupNegotiationLinkageHarness(t)
	defer cleanup()
	ctx := context.Background()

	buyerID, sellerID, forSaleID, roomID := seedBlockNegotiationFixture(t, ctx, h)
	insertLinkageBlock(t, ctx, h, sellerID, buyerID)

	_, err := startTestNegotiation(t, ctx, h.svc, forSaleID, buyerID, roomID, sellerID, 400000)
	require.Error(t, err)
	var blockedErr *negotiationApp.ErrNegotiationBlockedByRelationship
	require.ErrorAs(t, err, &blockedErr)
	require.Equal(t, 0, countNegotiationSessions(t, ctx, h, forSaleID, buyerID), "denied start must create no session")
}

// Buyer blocks seller → same denial (bilateral, no directional exemption).
func TestNegotiationStart_Block_BuyerBlocksSeller_Denied(t *testing.T) {
	h, cleanup := setupNegotiationLinkageHarness(t)
	defer cleanup()
	ctx := context.Background()

	buyerID, sellerID, forSaleID, roomID := seedBlockNegotiationFixture(t, ctx, h)
	insertLinkageBlock(t, ctx, h, buyerID, sellerID)

	_, err := startTestNegotiation(t, ctx, h.svc, forSaleID, buyerID, roomID, sellerID, 400000)
	require.Error(t, err)
	var blockedErr *negotiationApp.ErrNegotiationBlockedByRelationship
	require.ErrorAs(t, err, &blockedErr)
	require.Equal(t, 0, countNegotiationSessions(t, ctx, h, forSaleID, buyerID))
}

// Unwired block authority → start fails closed (never an implicit pass).
func TestNegotiationStart_Block_AuthorityUnwired_FailsClosed(t *testing.T) {
	h, cleanup := setupNegotiationLinkageHarness(t)
	defer cleanup()
	ctx := context.Background()

	buyerID, sellerID, forSaleID, roomID := seedBlockNegotiationFixture(t, ctx, h)
	unwired := negotiationApp.NewNegotiationService(
		h.realDB, h.forSaleRepo, outboxImpl.NewOutboxRepository(h.realDB), nil, nil, zap.NewNop())

	_, err := startTestNegotiation(t, ctx, unwired, forSaleID, buyerID, roomID, sellerID, 400000)
	require.Error(t, err)
	require.Contains(t, err.Error(), "relationship block authority not wired")
	require.Equal(t, 0, countNegotiationSessions(t, ctx, h, forSaleID, buyerID))
}

// Serialization, start-first: StartNegotiation contends on the canonical pair
// lock inside its own insert transaction. Holding that same lock in an outer
// tx stalls StartNegotiation; releasing it lets the start commit. This proves
// check and insert share one lock-holding tx (no check/insert interleave
// with a concurrent Block), without self-deadlocking the test.
func TestNegotiationStart_Block_Concurrency_StartFirst_BlockWaits(t *testing.T) {
	h, cleanup := setupNegotiationLinkageHarness(t)
	defer cleanup()
	ctx := context.Background()

	buyerID, sellerID, forSaleID, roomID := seedBlockNegotiationFixture(t, ctx, h)

	done := make(chan error, 1)
	require.NoError(t, h.realDB.WithTx(ctx, func(tx db.Tx) error {
		// Hold the canonical pair lock in an outer tx.
		if err := socialRepo.NewSocialRepository().AcquireFollowLock(ctx, tx, buyerID, sellerID); err != nil {
			return err
		}
		go func() {
			_, err := startTestNegotiation(t, ctx, h.svc, forSaleID, buyerID, roomID, sellerID, 400000)
			done <- err
		}()
		// While the lock is held, StartNegotiation must not complete: it
		// blocks acquiring the same lock inside its insert tx.
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("StartNegotiation completed while the pair lock was held elsewhere")
			}
			return err
		case <-time.After(500 * time.Millisecond):
		}
		return nil // commit releases the lock; the start proceeds
	}))
	require.NoError(t, <-done, "start must commit once the lock is released")
	require.Equal(t, 1, countNegotiationSessions(t, ctx, h, forSaleID, buyerID), "session committed first must stand")
}

// Serialization, block-first: a committed Block makes a later start fail.
func TestNegotiationStart_Block_Concurrency_BlockFirst_StartDenied(t *testing.T) {
	h, cleanup := setupNegotiationLinkageHarness(t)
	defer cleanup()
	ctx := context.Background()

	buyerID, sellerID, forSaleID, roomID := seedBlockNegotiationFixture(t, ctx, h)
	socialSvc := socialApp.NewSocialService(h.realDB, socialRepo.NewSocialRepository(), outboxImpl.NewOutboxRepository(h.realDB))
	require.NoError(t, socialSvc.Block(ctx, sellerID, buyerID))

	_, err := startTestNegotiation(t, ctx, h.svc, forSaleID, buyerID, roomID, sellerID, 400000)
	require.Error(t, err)
	var blockedErr *negotiationApp.ErrNegotiationBlockedByRelationship
	require.ErrorAs(t, err, &blockedErr)
	require.Equal(t, 0, countNegotiationSessions(t, ctx, h, forSaleID, buyerID))
}

// Existing sessions keep their lifecycle after Block: counter + accept still
// work on a pre-block session.
func TestNegotiationStart_Block_ExistingSession_CounterAndAcceptPreserved(t *testing.T) {
	h, cleanup := setupNegotiationLinkageHarness(t)
	defer cleanup()
	ctx := context.Background()

	buyerID, sellerID, forSaleID, roomID := seedBlockNegotiationFixture(t, ctx, h)
	session, err := startTestNegotiation(t, ctx, h.svc, forSaleID, buyerID, roomID, sellerID, 400000)
	require.NoError(t, err)

	insertLinkageBlock(t, ctx, h, sellerID, buyerID)

	countered, err := h.svc.SendCounterOffer(ctx, negotiationApp.SendCounterOfferRequest{
		SessionID: session.ID, RoomID: roomID, SenderID: sellerID, Price: 390000,
	})
	require.NoError(t, err, "counter on a pre-block session must survive Block")
	require.NotNil(t, countered)

	accepted, err := h.svc.AcceptNegotiation(ctx, negotiationApp.AcceptNegotiationRequest{
		SessionID: session.ID, RoomID: roomID, ActorID: buyerID,
	})
	require.NoError(t, err, "accept on a pre-block session must survive Block")
	require.NotNil(t, accepted)
	require.Equal(t, negotiationEntity.NegotiationStatusAccepted, accepted.Status)
}
