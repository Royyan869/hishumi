//go:build integration

package tests

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	"github.com/hishumi/backend/pkg/db"
)

// P1-2: Auction Settlement → Order E2E through the real production path.
//
// Every test below drives POST /orders on a real gin router wired by
// serverboot.InitServices (real OrderHandler → real OrderCreationService →
// real PostgreSQL). No service/entity shortcut, no mocks.
//
// Canonical paths proven (order_handler.go, OrderSourceAuction branch):
//   - bid-win: ended/waiting_settlement + winner → winner-only checkout,
//     order created UNBOUND (no payment_method_code), auction keeps
//     waiting_settlement with order_id bound; payment settles it later.
//   - buy-now: active + buy_now_price → method bound at creation,
//     BeginBuyNowCommitment reserves active -> waiting_settlement with
//     settlement_method = buy_now and clears any prior bid-winner.
// Duplicate protection is layered and all asserted database-backed:
//   - (buyer, idempotency_key) → same order returned, no second row.
//   - auction.order_id already bound → ErrAlreadySettled for any new attempt.
//   - pricing token single-use → CodeTokenAlreadyUsed class of failures.

func auctionE2EOrderCount(t *testing.T, f *checkoutHTTPFixture, auctionID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COUNT(*) FROM orders WHERE source_type = 'auction' AND source_id = $1`, auctionID).Scan(&n))
	return n
}

type auctionE2EAuctionState struct {
	status          string
	orderID         *uuid.UUID
	settlement      *string
	currentWinnerID *uuid.UUID
}

func auctionE2EAuction(t *testing.T, f *checkoutHTTPFixture, auctionID uuid.UUID) auctionE2EAuctionState {
	t.Helper()
	var s auctionE2EAuctionState
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT status::text, order_id, settlement_method, current_winner_id FROM auctions WHERE id = $1`,
		auctionID).Scan(&s.status, &s.orderID, &s.settlement, &s.currentWinnerID))
	return s
}

// seedCanonicalBidWinAuction mirrors what EndAuctionInternal leaves behind
// for a won auction: waiting_settlement + winner + winning bid. The raw-SQL
// seed helper does not record settlement_method, so it is stamped here — a
// real won auction always carries bid_win from PlaceBid.
func seedCanonicalBidWinAuction(t *testing.T, f *checkoutHTTPFixture, sellerID, productID, winnerID uuid.UUID, winningBid int64) uuid.UUID {
	t.Helper()
	auctionID := sqSeedWaitingSettlementAuction(t, f.ctx, f.tdb, sellerID, productID, winnerID, winningBid)
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx,
			`UPDATE auctions SET settlement_method = 'bid_win', updated_at = NOW() WHERE id = $1`, auctionID)
		return err
	}))
	return auctionID
}

func auctionE2EOrderRow(t *testing.T, f *checkoutHTTPFixture, orderID uuid.UUID) (buyer, seller, sourceType string, sourceID uuid.UUID) {
	t.Helper()
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT buyer_id::text, seller_id::text, source_type::text, source_id FROM orders WHERE id = $1`,
		orderID).Scan(&buyer, &seller, &sourceType, &sourceID))
	return buyer, seller, sourceType, sourceID
}

func auctionE2ECreatedOrderID(t *testing.T, recBody []byte) uuid.UUID {
	t.Helper()
	var created recipientCreatedOrderEnvelope
	require.NoError(t, json.Unmarshal(recBody, &created))
	orderID, err := uuid.Parse(created.Data.ID)
	require.NoError(t, err)
	return orderID
}

// A. Bid Win → Order: the winner checks out through POST /orders; the order
// persists with the canonical auction relations and the auction stays
// waiting_settlement with the order bound (payment settles it later).
func TestAuctionSettlement_BidWin_CreatesOrderAndBindsAuction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "E2E Bid Win Koi")
	const winningBid int64 = 100_000
	auctionID := seedCanonicalBidWinAuction(t, f, f.sellerID, auctionProduct, f.buyerID, winningBid)
	optionID := stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)

	token, escrow := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)
	rec := f.postBidWinOrder(t, f.buyerID, auctionProduct, auctionID, f.addressID, optionID, token, "e2e-bidwin-create")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	orderID := auctionE2ECreatedOrderID(t, rec.Body.Bytes())

	buyer, seller, sourceType, sourceID := auctionE2EOrderRow(t, f, orderID)
	assert.Equal(t, f.buyerID.String(), buyer, "order buyer must be the auction winner")
	assert.Equal(t, f.sellerID.String(), seller, "order seller must be the auction seller")
	assert.Equal(t, "auction", sourceType)
	assert.Equal(t, auctionID, sourceID, "order must reference the settled auction")
	assert.Equal(t, 1, auctionE2EOrderCount(t, f, auctionID))

	fee, total := f.orderAmounts(t, token)
	assert.Equal(t, int64(0), fee, "bid-win order binds no method at creation")
	assert.Equal(t, escrow, total)

	st := auctionE2EAuction(t, f, auctionID)
	assert.Equal(t, string(auctionEntity.StatusWaitingSettlement), st.status, "auction stays waiting_settlement until payment settles")
	require.NotNil(t, st.orderID, "auction.order_id must be bound in the same transaction")
	assert.Equal(t, orderID, *st.orderID)
	require.NotNil(t, st.settlement)
	assert.Equal(t, "bid_win", *st.settlement)

	var created int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COUNT(*) FROM outbox WHERE event_type = 'auction.order.created' AND aggregate_id = $1`, orderID).Scan(&created))
	assert.Equal(t, 1, created, "exactly one auction.order.created event must be emitted")
}

// C. Bid Win duplicate protection, database-backed:
//   - same idempotency key + same token replays to the SAME order (201, 1 row);
//   - a fresh token + fresh key on the bound auction is rejected (already
//     settled), still exactly 1 order.
func TestAuctionSettlement_BidWin_RepeatedSettlement_NoDuplicateOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "E2E Bid Win Idempotent Koi")
	const winningBid int64 = 120_000
	auctionID := seedCanonicalBidWinAuction(t, f, f.sellerID, auctionProduct, f.buyerID, winningBid)
	optionID := stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)

	token, _ := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)
	// Minted BEFORE settlement: the canonical token authority refuses to
	// mint for an already-settled auction, so the second attempt's token
	// must exist upfront to reach the handler-layer guard via HTTP.
	freshToken, _ := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)
	first := f.postBidWinOrder(t, f.buyerID, auctionProduct, auctionID, f.addressID, optionID, token, "e2e-bidwin-idem")
	require.Equal(t, http.StatusCreated, first.Code, first.Body.String())
	firstOrderID := auctionE2ECreatedOrderID(t, first.Body.Bytes())

	replay := f.postBidWinOrder(t, f.buyerID, auctionProduct, auctionID, f.addressID, optionID, token, "e2e-bidwin-idem")
	require.Equal(t, http.StatusCreated, replay.Code, replay.Body.String())
	assert.Equal(t, firstOrderID, auctionE2ECreatedOrderID(t, replay.Body.Bytes()), "replay must return the same order")
	assert.Equal(t, 1, auctionE2EOrderCount(t, f, auctionID))
	second := f.postBidWinOrder(t, f.buyerID, auctionProduct, auctionID, f.addressID, optionID, freshToken, "e2e-bidwin-second")
	assert.NotEqual(t, http.StatusCreated, second.Code, "a new settlement on a bound auction must be rejected: %s", second.Body.String())
	assert.Equal(t, 1, auctionE2EOrderCount(t, f, auctionID), "no second order may exist for the auction")

	st := auctionE2EAuction(t, f, auctionID)
	require.NotNil(t, st.orderID)
	assert.Equal(t, firstOrderID, *st.orderID, "auction binding must still point at the first order")
}

// B. Buy Now → Order: active auction with a buy-now price; the order binds
// the buyer-selected method and the auction is RESERVED (waiting_settlement
// + buy_now, prior winner cleared) — not ended.
func TestAuctionSettlement_BuyNow_CreatesOrderAndReservesAuction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	buyNowProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "E2E Buy Now Koi")
	const buyNowPrice int64 = 200_000
	auctionID := sqSeedActiveBuyNowAuction(t, f.ctx, f.tdb, f.sellerID, buyNowProduct, 50_000, buyNowPrice)
	optionID := stage5Shipping(t, f.ctx, f.tdb, f.sellerID, buyNowProduct)

	token, _ := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)
	methods := f.listPreOrderMethods(t, token)
	require.NotEmpty(t, methods.Data.Methods)
	name, phone := "Pembeli Buy Now", "081234567890"
	rec := f.postAuctionBuyNowWithRecipient(t, f.buyerID, buyNowProduct, auctionID, f.addressID, optionID,
		token, methods.Data.Methods[0].QuoteVersion, "e2e-buynow-create", &name, &phone)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	orderID := auctionE2ECreatedOrderID(t, rec.Body.Bytes())

	buyer, seller, sourceType, sourceID := auctionE2EOrderRow(t, f, orderID)
	assert.Equal(t, f.buyerID.String(), buyer)
	assert.Equal(t, f.sellerID.String(), seller)
	assert.Equal(t, "auction", sourceType)
	assert.Equal(t, auctionID, sourceID)
	assert.Equal(t, 1, auctionE2EOrderCount(t, f, auctionID))

	require.NotNil(t, f.orderPaymentMethod(t, token), "buy-now order must bind the buyer-selected method at creation")

	st := auctionE2EAuction(t, f, auctionID)
	assert.Equal(t, string(auctionEntity.StatusWaitingSettlement), st.status, "buy-now must RESERVE the auction, not end it")
	require.NotNil(t, st.orderID)
	assert.Equal(t, orderID, *st.orderID)
	require.NotNil(t, st.settlement)
	assert.Equal(t, "buy_now", *st.settlement)
	assert.Nil(t, st.currentWinnerID, "buy-now must never attribute the sale to a bidder identity")
}

// C. Buy Now duplicate protection: replay returns the same order; a fresh
// attempt on the reserved auction is rejected; exactly one order persists.
func TestAuctionSettlement_BuyNow_RepeatedSettlement_NoDuplicateOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	buyNowProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "E2E Buy Now Idempotent Koi")
	const buyNowPrice int64 = 250_000
	auctionID := sqSeedActiveBuyNowAuction(t, f.ctx, f.tdb, f.sellerID, buyNowProduct, 50_000, buyNowPrice)
	optionID := stage5Shipping(t, f.ctx, f.tdb, f.sellerID, buyNowProduct)

	token, _ := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)
	methods := f.listPreOrderMethods(t, token)
	require.NotEmpty(t, methods.Data.Methods)
	// Minted BEFORE settlement (see bid-win test above).
	freshToken, _ := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)
	freshMethods := f.listPreOrderMethods(t, freshToken)
	require.NotEmpty(t, freshMethods.Data.Methods)
	name, phone := "Pembeli Buy Now", "081234567890"
	first := f.postAuctionBuyNowWithRecipient(t, f.buyerID, buyNowProduct, auctionID, f.addressID, optionID,
		token, methods.Data.Methods[0].QuoteVersion, "e2e-buynow-idem", &name, &phone)
	require.Equal(t, http.StatusCreated, first.Code, first.Body.String())
	firstOrderID := auctionE2ECreatedOrderID(t, first.Body.Bytes())

	replay := f.postAuctionBuyNowWithRecipient(t, f.buyerID, buyNowProduct, auctionID, f.addressID, optionID,
		token, methods.Data.Methods[0].QuoteVersion, "e2e-buynow-idem", &name, &phone)
	require.Equal(t, http.StatusCreated, replay.Code, replay.Body.String())
	assert.Equal(t, firstOrderID, auctionE2ECreatedOrderID(t, replay.Body.Bytes()))
	assert.Equal(t, 1, auctionE2EOrderCount(t, f, auctionID))
	second := f.postAuctionBuyNowWithRecipient(t, f.buyerID, buyNowProduct, auctionID, f.addressID, optionID,
		freshToken, freshMethods.Data.Methods[0].QuoteVersion, "e2e-buynow-second", &name, &phone)
	assert.NotEqual(t, http.StatusCreated, second.Code, "a fresh buy-now on a reserved auction must be rejected: %s", second.Body.String())
	assert.Equal(t, 1, auctionE2EOrderCount(t, f, auctionID))
}

// D. Concurrent buy-now checkouts race on the auction FOR UPDATE lock inside
// the single handler transaction: exactly one wins, the loser is rejected,
// and exactly one order row persists.
func TestAuctionSettlement_BuyNow_ConcurrentCheckouts_SingleOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	buyNowProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "E2E Buy Now Race Koi")
	const buyNowPrice int64 = 300_000
	auctionID := sqSeedActiveBuyNowAuction(t, f.ctx, f.tdb, f.sellerID, buyNowProduct, 50_000, buyNowPrice)
	optionID := stage5Shipping(t, f.ctx, f.tdb, f.sellerID, buyNowProduct)

	tokenA, _ := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)
	methodsA := f.listPreOrderMethods(t, tokenA)
	require.NotEmpty(t, methodsA.Data.Methods)
	tokenB, _ := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)
	methodsB := f.listPreOrderMethods(t, tokenB)
	require.NotEmpty(t, methodsB.Data.Methods)

	name, phone := "Pembeli Buy Now", "081234567890"
	var wg sync.WaitGroup
	codes := make([]int, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		rec := f.postAuctionBuyNowWithRecipient(t, f.buyerID, buyNowProduct, auctionID, f.addressID, optionID,
			tokenA, methodsA.Data.Methods[0].QuoteVersion, "e2e-buynow-race-a", &name, &phone)
		codes[0] = rec.Code
	}()
	go func() {
		defer wg.Done()
		rec := f.postAuctionBuyNowWithRecipient(t, f.buyerID, buyNowProduct, auctionID, f.addressID, optionID,
			tokenB, methodsB.Data.Methods[0].QuoteVersion, "e2e-buynow-race-b", &name, &phone)
		codes[1] = rec.Code
	}()
	wg.Wait()

	created := 0
	for _, c := range codes {
		if c == http.StatusCreated {
			created++
		}
	}
	assert.Equal(t, 1, created, "exactly one concurrent checkout must succeed, codes=%v", codes)
	assert.Equal(t, 1, auctionE2EOrderCount(t, f, auctionID), "exactly one order may exist for the auction")
}
