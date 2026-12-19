//go:build integration

package tests

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	pricingtokenApp "github.com/hishumi/backend/internal/pricing/token/application"
	"github.com/hishumi/backend/pkg/db"
)

func ap04InstallAuctionBindFailureTrigger(t *testing.T, f *checkoutHTTPFixture) func() {
	t.Helper()
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(f.ctx, `
			CREATE OR REPLACE FUNCTION ap04_fail_auction_bind() RETURNS trigger AS $$
			BEGIN
				IF NEW.order_id IS NOT NULL AND OLD.order_id IS NULL THEN
					RAISE EXCEPTION 'injected auction bind failure';
				END IF;
				RETURN NEW;
			END;
			$$ LANGUAGE plpgsql;
		`); err != nil {
			return err
		}
		_, err := tx.Exec(f.ctx, `
			CREATE TRIGGER ap04_fail_auction_bind_trigger
			BEFORE UPDATE ON auctions
			FOR EACH ROW EXECUTE FUNCTION ap04_fail_auction_bind();
		`)
		return err
	}))
	drop := func() {
		_ = f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
			_, _ = tx.Exec(f.ctx, `DROP TRIGGER IF EXISTS ap04_fail_auction_bind_trigger ON auctions`)
			_, _ = tx.Exec(f.ctx, `DROP FUNCTION IF EXISTS ap04_fail_auction_bind()`)
			return nil
		})
	}
	t.Cleanup(drop)
	return drop
}

func ap04InstallAuctionOrderCreatedOutboxFailureTrigger(t *testing.T, f *checkoutHTTPFixture) func() {
	t.Helper()
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(f.ctx, `
			CREATE OR REPLACE FUNCTION ap04_fail_auction_order_created_outbox() RETURNS trigger AS $$
			BEGIN
				IF NEW.event_type = 'auction.order.created' THEN
					RAISE EXCEPTION 'injected auction.order.created outbox failure';
				END IF;
				RETURN NEW;
			END;
			$$ LANGUAGE plpgsql;
		`); err != nil {
			return err
		}
		_, err := tx.Exec(f.ctx, `
			CREATE TRIGGER ap04_fail_auction_order_created_outbox_trigger
			BEFORE INSERT ON outbox
			FOR EACH ROW EXECUTE FUNCTION ap04_fail_auction_order_created_outbox();
		`)
		return err
	}))
	drop := func() {
		_ = f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
			_, _ = tx.Exec(f.ctx, `DROP TRIGGER IF EXISTS ap04_fail_auction_order_created_outbox_trigger ON outbox`)
			_, _ = tx.Exec(f.ctx, `DROP FUNCTION IF EXISTS ap04_fail_auction_order_created_outbox()`)
			return nil
		})
	}
	t.Cleanup(drop)
	return drop
}

func ap04Count(t *testing.T, f *checkoutHTTPFixture, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, query, args...).Scan(&n))
	return n
}

// TestAP04_Checkout_AuctionBindFailure_CompensatesPricingDiscountAndOrder proves
// a failure in the Auction domain leaves no fake Order in the Order domain and
// compensates PricingToken + Discount usage in their own local transactions.
func TestAP04_Checkout_AuctionBindFailure_CompensatesPricingDiscountAndOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	discountID, code := seedCheckoutDiscount(t, f.ctx, f.tdb, f.sellerID, 2)
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE discounts SET applies_to = 'both' WHERE id = $1`, discountID)
		return err
	}))

	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "AP04 Bind Failure Koi")
	const winningBid int64 = 120_000
	auctionID := seedCanonicalBidWinAuction(t, f, f.sellerID, auctionProduct, f.buyerID, winningBid)
	optionID := stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)

	var token uuid.UUID
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		res, err := f.pricingSvc.GenerateForAuction(f.ctx, tx, &pricingtokenApp.GenerateForAuctionRequest{
			UserID:          f.buyerID,
			AuctionID:       auctionID,
			AddressID:       f.addressID,
			ShippingSetupID: optionID,
			DiscountCode:    &code,
		})
		if err != nil {
			return err
		}
		token = res.Token
		return nil
	}))
	require.NotNil(t, tokenDiscountID(t, f.tdb, token))

	dropTrigger := ap04InstallAuctionBindFailureTrigger(t, f)
	rec := f.postBidWinOrder(t, f.buyerID, auctionProduct, auctionID, f.addressID, optionID, token, "ap04-bind-failure")
	require.NotEqual(t, http.StatusCreated, rec.Code, "injected Auction failure must fail checkout: %s", rec.Body.String())
	dropTrigger()

	require.Equal(t, 0, ap04Count(t, f, `SELECT COUNT(*) FROM orders WHERE source_type='auction' AND source_id=$1`, auctionID),
		"failed checkout must not leave an Order row")
	require.Equal(t, 0, ap04Count(t, f, `SELECT COUNT(*) FROM order_items WHERE product_id=$1`, auctionProduct),
		"failed checkout must not leave order items")
	require.Equal(t, 0, ap04Count(t, f, `SELECT COUNT(*) FROM order_checkout_intents`),
		"compensated checkout intent must be removed")
	require.Equal(t, 0, ap04Count(t, f, `SELECT COUNT(*) FROM outbox WHERE event_type='order.created'`),
		"failed checkout must not emit order.created")

	require.True(t, tokenIsUnused(t, f.tdb, token), "pricing token must be released after Auction failure")
	require.Equal(t, 0, ap04Count(t, f, `SELECT COUNT(*) FROM discount_usages WHERE discount_id=$1`, discountID),
		"failed checkout must not retain discount usage")
	require.Equal(t, 0, ap04Count(t, f, `SELECT current_usage_count FROM discounts WHERE id=$1`, discountID),
		"failed checkout must not retain discount quota consumption")

	var auctionOrderID *uuid.UUID
	var status string
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT order_id, status::text FROM auctions WHERE id=$1`, auctionID).Scan(&auctionOrderID, &status))
	require.Nil(t, auctionOrderID, "failed checkout must leave auction unbound")
	require.Equal(t, "waiting_settlement", status)
	require.NotNil(t, discountID)
}

// TestAP04_Checkout_ConfirmFailure_RecoveryCompletesOnce proves a pending
// checkout after Order commit can be recovered by the durable intent worker,
// emitting exactly one auction.order.created event and never duplicating the
// Order on request retry or repeated recovery.
func TestAP04_Checkout_ConfirmFailure_RecoveryCompletesOnce(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "AP04 Recovery Koi")
	const winningBid int64 = 130_000
	auctionID := seedCanonicalBidWinAuction(t, f, f.sellerID, auctionProduct, f.buyerID, winningBid)
	optionID := stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)
	token, _ := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)

	dropTrigger := ap04InstallAuctionOrderCreatedOutboxFailureTrigger(t, f)
	rec := f.postBidWinOrder(t, f.buyerID, auctionProduct, auctionID, f.addressID, optionID, token, "ap04-recovery-key")
	require.NotEqual(t, http.StatusCreated, rec.Code, "injected confirm failure must surface to caller: %s", rec.Body.String())
	dropTrigger()

	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM orders WHERE source_type='auction' AND source_id=$1`, auctionID),
		"Order local transaction committed before the failed confirmation")
	require.Equal(t, 0, ap04Count(t, f, `SELECT COUNT(*) FROM outbox WHERE event_type='auction.order.created'`))
	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM order_checkout_intents WHERE status='pending'`))

	// Make the pending intent due and run the recovery path.
	var intentID uuid.UUID
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT id FROM order_checkout_intents WHERE status='pending'`).Scan(&intentID))
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE order_checkout_intents SET next_attempt_at = NOW() - INTERVAL '1 second' WHERE id=$1`, intentID)
		return err
	}))
	processed, failed, err := f.deps.CheckoutOrchestrator.ProcessDueOnce(f.ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 1, processed)
	require.Equal(t, 0, failed)

	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM order_checkout_intents WHERE status='completed'`))
	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM outbox WHERE event_type='auction.order.created'`))
	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM orders WHERE source_type='auction' AND source_id=$1`, auctionID))

	// Recovery is idempotent.
	processed, failed, err = f.deps.CheckoutOrchestrator.ProcessDueOnce(f.ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 0, processed)
	require.Equal(t, 0, failed)

	// Client retry of the same request returns the same single order and does
	// not create a second order/event.
	replay := f.postBidWinOrder(t, f.buyerID, auctionProduct, auctionID, f.addressID, optionID, token, "ap04-recovery-key")
	require.Equal(t, http.StatusCreated, replay.Code, replay.Body.String())
	var replayBody struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(replay.Body.Bytes(), &replayBody))
	require.NotEmpty(t, replayBody.Data.ID)
	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM orders WHERE source_type='auction' AND source_id=$1`, auctionID))
	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM outbox WHERE event_type='auction.order.created'`))
	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM outbox WHERE event_type='order.created'`))
}

// TestAP04_Checkout_ConcurrentSameKey_CreatesSingleOrder proves concurrent
// duplicate requests with the same idempotency key serialize on the durable
// intent lease, converge on the same order, and consume token/discount once.
func TestAP04_Checkout_ConcurrentSameKey_CreatesSingleOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)
	discountID, code := seedCheckoutDiscount(t, f.ctx, f.tdb, f.sellerID, 2)
	token := f.newPricingTokenWithDiscount(t, f.buyerID, f.addressID, code)
	methods := f.listPreOrderMethods(t, token)
	quote := methods.Data.Methods[0].QuoteVersion

	const riders = 4
	codes := make([]int, riders)
	bodies := make([][]byte, riders)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < riders; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			rec := f.postOrder(t, f.buyerID, token, quote, "ap04-same-key-concurrent")
			codes[idx] = rec.Code
			bodies[idx] = append([]byte(nil), rec.Body.Bytes()...)
		}(i)
	}
	close(start)
	wg.Wait()

	var orderID string
	for i := 0; i < riders; i++ {
		require.Equal(t, http.StatusCreated, codes[i], string(bodies[i]))
		var body struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(bodies[i], &body))
		require.NotEmpty(t, body.Data.ID)
		if orderID == "" {
			orderID = body.Data.ID
		}
		require.Equal(t, orderID, body.Data.ID, "concurrent same-key requests must return one order")
	}
	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM orders`))
	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM order_checkout_intents WHERE status='completed'`))
	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM outbox WHERE event_type='order.created'`))
	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM outbox WHERE event_type='pricing.token.consumed'`))
	require.False(t, tokenIsUnused(t, f.tdb, token))
	require.Equal(t, 1, ap04Count(t, f, `SELECT COUNT(*) FROM discount_usages WHERE discount_id=$1`, discountID))
	require.Equal(t, 1, ap04Count(t, f, `SELECT current_usage_count FROM discounts WHERE id=$1`, discountID))
}

// TestAP04_Checkout_PricingFailure_NoCallerStateResidue proves a Pricing domain
// failure (discount inactive after preview) leaves Order stock, Order rows,
// checkout intent, token, usage and outbox clean.
func TestAP04_Checkout_PricingFailure_NoCallerStateResidue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)
	discountID, code := seedCheckoutDiscount(t, f.ctx, f.tdb, f.sellerID, 2)
	token := f.newPricingTokenWithDiscount(t, f.buyerID, f.addressID, code)
	methods := f.listPreOrderMethods(t, token)
	quote := methods.Data.Methods[0].QuoteVersion

	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE discounts SET is_active=false WHERE id=$1`, discountID)
		return err
	}))
	var stockBefore int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, `SELECT quantity_available FROM for_sales WHERE id=$1`, f.saleID).Scan(&stockBefore))

	rec := f.postOrder(t, f.buyerID, token, quote, "ap04-discount-inactive")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "DISCOUNT_INACTIVE")

	var stockAfter int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, `SELECT quantity_available FROM for_sales WHERE id=$1`, f.saleID).Scan(&stockAfter))
	require.Equal(t, stockBefore, stockAfter, "Pricing failure must not mutate Order/ForSale stock")
	require.Equal(t, 0, ap04Count(t, f, `SELECT COUNT(*) FROM orders`))
	require.Equal(t, 0, ap04Count(t, f, `SELECT COUNT(*) FROM order_checkout_intents`))
	require.Equal(t, 0, ap04Count(t, f, `SELECT COUNT(*) FROM outbox WHERE event_type='order.created'`))
	require.True(t, tokenIsUnused(t, f.tdb, token))
	require.Equal(t, 0, ap04Count(t, f, `SELECT COUNT(*) FROM discount_usages WHERE discount_id=$1`, discountID))
	require.Equal(t, 0, ap04Count(t, f, `SELECT current_usage_count FROM discounts WHERE id=$1`, discountID))
}
