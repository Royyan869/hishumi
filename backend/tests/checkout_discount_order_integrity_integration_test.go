//go:build integration

package tests

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	pricingtokenApp "github.com/hishumi/backend/internal/pricing/token/application"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func seedCheckoutDiscount(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	sellerID uuid.UUID,
	limit int,
) (uuid.UUID, string) {
	t.Helper()
	id := uuid.New()
	code := "SAVE" + strings.ToUpper(strings.ReplaceAll(id.String(), "-", "")[:8])
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO discounts
				(id, code, type, value, min_purchase, applies_to, seller_id,
				 valid_until, total_usage_limit, current_usage_count, is_active,
				 created_at, updated_at)
			VALUES
				($1, $2, 'percentage', 10, 0, 'for_sale', $3,
				 NOW() + INTERVAL '1 hour', $4, 0, true, NOW(), NOW())
		`, id, code, sellerID, limit)
		return err
	}))
	return id, code
}

func (f *checkoutHTTPFixture) newPricingTokenWithDiscount(
	t *testing.T,
	buyerID, addressID uuid.UUID,
	code string,
) uuid.UUID {
	t.Helper()
	var token uuid.UUID
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		res, err := f.pricingSvc.GenerateForForSale(f.ctx, tx, &pricingtokenApp.GenerateForForSaleRequest{
			UserID:          buyerID,
			ProductID:       f.productID,
			SourceType:      "for_sale",
			SourceID:        f.saleID,
			Quantity:        1,
			ShippingSetupID: &f.optionID,
			AddressID:       addressID,
			DiscountCode:    &code,
		})
		if err != nil {
			return err
		}
		token = res.Token
		return nil
	}))
	return token
}

func tokenDiscountID(t *testing.T, tdb *testdb.TestDB, token uuid.UUID) *uuid.UUID {
	t.Helper()
	var id *uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT discount_id FROM pricing_tokens WHERE token = $1`, token).Scan(&id))
	return id
}

func discountUsageState(t *testing.T, tdb *testdb.TestDB, discountID uuid.UUID, userID, orderID uuid.UUID) (usage, counter int) {
	t.Helper()
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM discount_usages WHERE discount_id = $1 AND user_id = $2 AND order_id = $3`,
		discountID, userID, orderID).Scan(&usage))
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT current_usage_count FROM discounts WHERE id = $1`, discountID).Scan(&counter))
	return usage, counter
}

type orderMoney struct {
	Subtotal        int64
	Shipping        int64
	BuyerFundedBase int64
	ServiceFee      int64
	Total           int64
}

func orderMoneyByToken(t *testing.T, tdb *testdb.TestDB, token uuid.UUID) orderMoney {
	t.Helper()
	var m orderMoney
	require.NoError(t, tdb.Pool().QueryRow(context.Background(), `
		SELECT subtotal, shipping_total, buyer_funded_base_amount,
		       service_fee_amount, total_payable_amount
		FROM orders WHERE pricing_token_id = $1
	`, token).Scan(&m.Subtotal, &m.Shipping, &m.BuyerFundedBase, &m.ServiceFee, &m.Total))
	return m
}

func tokenIsUnused(t *testing.T, tdb *testdb.TestDB, token uuid.UUID) bool {
	t.Helper()
	var used bool
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT is_used FROM pricing_tokens WHERE token = $1`, token).Scan(&used))
	return !used
}

// Test A (order path): a discounted preview persists discount_id, and the REAL
// POST /orders path consumes the quota exactly once with snapshot money.
func TestCheckoutDiscount_TokenRoundTripAndOrderConsumption(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)
	discountID, code := seedCheckoutDiscount(t, f.ctx, f.tdb, f.sellerID, 2)

	token := f.newPricingTokenWithDiscount(t, f.buyerID, f.addressID, code)
	storedID := tokenDiscountID(t, f.tdb, token)
	require.NotNil(t, storedID, "pricing_tokens.discount_id must survive CreateTx")
	require.Equal(t, discountID, *storedID)

	methods := f.listPreOrderMethods(t, token)
	require.NotEmpty(t, methods.Data.Methods)
	method := methods.Data.Methods[0]
	require.Equal(t, int64(4_000), method.BuyerPaymentFee)

	rec := f.postOrder(t, f.buyerID, token, method.QuoteVersion, "discount-order-1")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.Equal(t, 1, f.orderCount(t, token))

	var orderID uuid.UUID
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT id FROM orders WHERE pricing_token_id = $1`, token).Scan(&orderID))
	usage, counter := discountUsageState(t, f.tdb, discountID, f.buyerID, orderID)
	require.Equal(t, 1, usage, "exactly one discount_usages row")
	require.Equal(t, 1, counter, "current_usage_count increments exactly once")

	money := orderMoneyByToken(t, f.tdb, token)
	require.Equal(t, int64(100_000), money.Subtotal, "subtotal is P before discount")
	require.Equal(t, int64(15_000), money.Shipping, "shipping is not discounted")
	require.Equal(t, int64(105_000), money.BuyerFundedBase, "base is PD (90k) + S (15k)")
	require.Equal(t, int64(4_000), money.ServiceFee)
	require.Equal(t, int64(109_000), money.Total)
	require.Equal(t, method.FinalPayableAmount, money.Total,
		"order total equals the pre-order disclosed total")
	require.Equal(t, methods.Data.EscrowAmount, money.BuyerFundedBase,
		"order base equals the token escrow snapshot")
}

// Test C (order path): last quota with two already-generated tokens. Only one
// order may commit; the loser leaves no order/usage/counter residue.
func TestCheckoutDiscount_LastQuotaConcurrentOrders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)
	discountID, code := seedCheckoutDiscount(t, f.ctx, f.tdb, f.sellerID, 1)

	tokenA := f.newPricingTokenWithDiscount(t, f.buyerID, f.addressID, code)
	tokenB := f.newPricingTokenWithDiscount(t, f.buyerID, f.addressID, code)
	require.Equal(t, discountID, *tokenDiscountID(t, f.tdb, tokenA))
	require.Equal(t, discountID, *tokenDiscountID(t, f.tdb, tokenB))

	methodsA := f.listPreOrderMethods(t, tokenA)
	methodsB := f.listPreOrderMethods(t, tokenB)
	quoteA := methodsA.Data.Methods[0].QuoteVersion
	quoteB := methodsB.Data.Methods[0].QuoteVersion

	start := make(chan struct{})
	type result struct {
		token uuid.UUID
		rec   *httptest.ResponseRecorder
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for i, pair := range []struct {
		token uuid.UUID
		quote string
	}{
		{tokenA, quoteA},
		{tokenB, quoteB},
	} {
		wg.Add(1)
		go func(idx int, token uuid.UUID, quote string) {
			defer wg.Done()
			<-start
			rec := f.postOrder(t, f.buyerID, token, quote, fmt.Sprintf("discount-concurrent-%d", idx))
			results <- result{token: token, rec: rec}
		}(i, pair.token, pair.quote)
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	failures := 0
	var successToken uuid.UUID
	var failedToken uuid.UUID
	for r := range results {
		if r.rec.Code == http.StatusCreated {
			successes++
			successToken = r.token
		} else {
			failures++
			failedToken = r.token
			require.Contains(t, r.rec.Body.String(), "TOTAL_USAGE_LIMIT_EXCEEDED",
				"loser must be rejected by discount quota, got %s", r.rec.Body.String())
		}
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, failures)
	require.True(t, tokenIsUnused(t, f.tdb, failedToken),
		"rejected order must leave its token unconsumed")

	var orderID uuid.UUID
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT id FROM orders WHERE pricing_token_id = $1`, successToken).Scan(&orderID))
	usage, counter := discountUsageState(t, f.tdb, discountID, f.buyerID, orderID)
	require.Equal(t, 1, usage)
	require.Equal(t, 1, counter)

	var totalOrders int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COUNT(*) FROM orders WHERE source_id = $1 AND source_type = 'for_sale'`,
		f.saleID).Scan(&totalOrders))
	require.Equal(t, 1, totalOrders, "rejected order must not leave an order row")
}

// Test D (order path): a discount deactivated after preview is rejected at
// consumption, and the order/usage/counter all roll back.
func TestCheckoutDiscount_InactiveAtOrderRollsBack(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)
	discountID, code := seedCheckoutDiscount(t, f.ctx, f.tdb, f.sellerID, 2)

	token := f.newPricingTokenWithDiscount(t, f.buyerID, f.addressID, code)
	require.Equal(t, discountID, *tokenDiscountID(t, f.tdb, token))
	methods := f.listPreOrderMethods(t, token)
	quote := methods.Data.Methods[0].QuoteVersion

	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx,
			`UPDATE discounts SET is_active = false, updated_at = NOW() WHERE id = $1`, discountID)
		return err
	}))
	var stockBefore int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT quantity_available FROM for_sales WHERE id = $1`, f.saleID).Scan(&stockBefore))

	rec := f.postOrder(t, f.buyerID, token, quote, "discount-inactive-order")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "DISCOUNT_INACTIVE")
	require.Equal(t, 0, f.orderCount(t, token), "order must roll back")
	require.True(t, tokenIsUnused(t, f.tdb, token), "token must remain unconsumed")
	require.Equal(t, 0, countDiscountUsages(t, f.tdb, discountID), "no usage row")
	require.Equal(t, 0, currentUsageCount(t, f.tdb, discountID), "no counter increment")
	var stockAfter int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT quantity_available FROM for_sales WHERE id = $1`, f.saleID).Scan(&stockAfter))
	require.Equal(t, stockBefore, stockAfter, "late pricing failure must roll back stock mutation")
}

func countDiscountUsages(t *testing.T, tdb *testdb.TestDB, discountID uuid.UUID) int {
	t.Helper()
	var count int
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM discount_usages WHERE discount_id = $1`, discountID).Scan(&count))
	return count
}

func currentUsageCount(t *testing.T, tdb *testdb.TestDB, discountID uuid.UUID) int {
	t.Helper()
	var count int
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT current_usage_count FROM discounts WHERE id = $1`, discountID).Scan(&count))
	return count
}
