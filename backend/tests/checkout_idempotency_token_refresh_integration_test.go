//go:build integration

package tests

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

// SAME-KEY / NEW-TOKEN IDEMPOTENCY RECOVERY.
//
// Scenario: the first POST /orders (key K, token A) creates the order but the
// client never receives the response. The preview token expires, the client
// re-previews (token B) and retries with the SAME key K.
//
// Canonical contract: K identifies the purchase intent. The retry must return
// the existing order (no second order, stored snapshot untouched, token B
// left unused), while the same key with a DIFFERENT intent stays rejected.
func TestForSaleIdempotencyRecovery_SameKeyNewToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	const key = "token-refresh-recovery"

	// Request 1 (K, A) creates the order.
	tokenA := f.newPricingToken(t, f.buyerID, f.addressID)
	methodsA := f.listPreOrderMethods(t, tokenA)
	first := f.postOrder(t, f.buyerID, tokenA, methodsA.Data.Methods[0].QuoteVersion, key)
	require.Equal(t, http.StatusCreated, first.Code, first.Body.String())
	var firstOrder struct {
		Data struct {
			ID              string `json:"id"`
			OrderNumber     string `json:"order_number"`
			Status          string `json:"status"`
			Subtotal        int64  `json:"subtotal"`
			ShippingTotal   int64  `json:"shipping_total"`
			BuyerFundedBase int64  `json:"buyer_funded_base_amount"`
			CreatedAt       string `json:"created_at"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(first.Body.Bytes(), &firstOrder))
	require.NotEmpty(t, firstOrder.Data.ID)

	// Retry (K, B): fresh token for the same intent must recover the order.
	tokenB := f.newPricingToken(t, f.buyerID, f.addressID)
	methodsB := f.listPreOrderMethods(t, tokenB)
	retry := f.postOrder(t, f.buyerID, tokenB, methodsB.Data.Methods[0].QuoteVersion, key)
	require.Equal(t, http.StatusCreated, retry.Code, retry.Body.String())
	var recovered struct {
		Data struct {
			ID              string `json:"id"`
			Subtotal        int64  `json:"subtotal"`
			ShippingTotal   int64  `json:"shipping_total"`
			BuyerFundedBase int64  `json:"buyer_funded_base_amount"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(retry.Body.Bytes(), &recovered))
	require.Equal(t, firstOrder.Data.ID, recovered.Data.ID, "same intent + same key must return the existing order")
	require.Equal(t, firstOrder.Data.Subtotal, recovered.Data.Subtotal)
	require.Equal(t, firstOrder.Data.ShippingTotal, recovered.Data.ShippingTotal)
	require.Equal(t, firstOrder.Data.BuyerFundedBase, recovered.Data.BuyerFundedBase)

	// Exactly one order under the key; it is still bound to token A with its
	// stored snapshot and recipient intact.
	var keyCount int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COUNT(*) FROM orders WHERE buyer_id=$1 AND idempotency_key=$2`,
		f.buyerID, key).Scan(&keyCount))
	require.Equal(t, 1, keyCount, "recovery must not create a second order")
	var boundToken uuid.UUID
	var subtotal, shippingTotal, fundedBase int64
	var recipientName string
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT pricing_token_id, subtotal, shipping_total, buyer_funded_base_amount, recipient_name
		 FROM orders WHERE id=$1`, firstOrder.Data.ID).
		Scan(&boundToken, &subtotal, &shippingTotal, &fundedBase, &recipientName))
	require.Equal(t, tokenA, boundToken, "stored order keeps the original token")
	require.Equal(t, firstOrder.Data.Subtotal, subtotal)
	require.Equal(t, firstOrder.Data.ShippingTotal, shippingTotal)
	require.Equal(t, firstOrder.Data.BuyerFundedBase, fundedBase)
	require.Equal(t, "Budi Penerima", recipientName)

	// Token B is deliberately left unused: consuming it here would link a
	// second token to the same order (UNIQUE idx_pricing_tokens_order_id) and
	// record discount quota for an order never created from it.
	var tokenBUsed bool
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT is_used FROM pricing_tokens WHERE token=$1`, tokenB).Scan(&tokenBUsed))
	require.False(t, tokenBUsed, "recovery must not consume the new token")

	// Same key with a DIFFERENT intent (different delivery address) stays
	// rejected and persists nothing.
	otherAddressID := uuid.New()
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `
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
				$1, $2, 'Lain',
				'31', 'DKI Jakarta',
				'3171', 'Kota Administrasi Jakarta Pusat',
				'317101', 'Gambir',
				'3171011001', 'Gambir',
				'Jl. Lain 99', '54321',
				NULL, NULL, 'tulis ulang di satpam', false, true, NOW(), NOW()
			)
		`, otherAddressID, f.buyerID)
		return err
	}))
	tokenC := f.newPricingToken(t, f.buyerID, otherAddressID)
	methodsC := f.listPreOrderMethods(t, tokenC)
	diverged := f.postOrderWithAddress(t, f.buyerID, otherAddressID, tokenC,
		methodsC.Data.Methods[0].QuoteVersion, key)
	require.Equal(t, http.StatusConflict, diverged.Code, diverged.Body.String())
	var divergedBody struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(diverged.Body.Bytes(), &divergedBody))
	require.Equal(t, "DUPLICATE_IDEMPOTENCY_KEY", divergedBody.Error.Code)
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COUNT(*) FROM orders WHERE buyer_id=$1 AND idempotency_key=$2`,
		f.buyerID, key).Scan(&keyCount))
	require.Equal(t, 1, keyCount, "divergent intent must not create an order")

	// Concurrent retries of the same recovery converge on the one order.
	const riders = 8
	var wg sync.WaitGroup
	codes := make([]int, riders)
	ids := make([]string, riders)
	for i := 0; i < riders; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rec := f.postOrder(t, f.buyerID, tokenB, methodsB.Data.Methods[0].QuoteVersion, key)
			codes[i] = rec.Code
			var body struct {
				Data struct {
					ID string `json:"id"`
				} `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err == nil {
				ids[i] = body.Data.ID
			}
		}(i)
	}
	wg.Wait()
	for i := 0; i < riders; i++ {
		require.Equal(t, http.StatusCreated, codes[i], "concurrent retry %d must recover", i)
		require.Equal(t, firstOrder.Data.ID, ids[i], "concurrent retry %d must return the same order", i)
	}
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COUNT(*) FROM orders WHERE buyer_id=$1 AND idempotency_key=$2`,
		f.buyerID, key).Scan(&keyCount))
	require.Equal(t, 1, keyCount, "concurrent retries must not duplicate the order")

	// Stock moved exactly once (first creation consumed one unit of two).
	var stock int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT quantity_available FROM for_sales WHERE id=$1`, f.saleID).Scan(&stock))
	require.Equal(t, 1, stock, "only the first creation may consume stock")
}
