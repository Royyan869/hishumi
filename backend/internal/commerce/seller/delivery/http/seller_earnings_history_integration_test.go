//go:build integration

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type seededEarningOrder struct {
	ID          uuid.UUID
	OrderNumber string
}

func seedEarningOrder(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	buyerID, sellerID uuid.UUID,
	orderNumber, sourceType, status string,
	subtotal, shipping, commission, buyerFundedBase int64,
) seededEarningOrder {
	t.Helper()
	orderID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO orders (
				id, buyer_id, seller_id, source_type, source_id, quantity, unit_price,
				subtotal, shipping_total, commission_percent, commission_amount,
				buyer_funded_base_amount, status, seller_store_name_snapshot,
				sender_name, sender_phone, recipient_name, recipient_phone,
				created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, $5, 1, $6,
				$6, $7, 4, $8,
				$9, $10, 'Earnings Store',
				'Earnings Seller', '081234567890', 'Earnings Buyer', '081234567891',
				NOW(), NOW()
			)
		`, orderID, buyerID, sellerID, sourceType, uuid.New(), subtotal, shipping, commission, buyerFundedBase, status)
		return err
	}))
	return seededEarningOrder{ID: orderID, OrderNumber: orderNumber}
}

func TestGetEarningsHistory_LedgerDerivedPerOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO financial_accounts (
				id, user_id, account_type, balance, currency, name, is_active, created_at, updated_at
			) VALUES
				($1, NULL, $2, 10000000, 'IDR', 'Gateway Clearing', true, NOW(), NOW()),
				($3, NULL, $4, 0, 'IDR', 'Platform Revenue', true, NOW(), NOW())
		`, uuid.New(), finance.AccountGatewayClearing, uuid.New(), finance.AccountPlatformRevenue)
		return err
	}))

	sellerID := uuid.New()
	buyerID := uuid.New()
	otherSellerID := uuid.New()
	financeSvc := financeapp.NewFinanceService()

	forSale := seedEarningOrder(t, ctx, tdb, buyerID, sellerID, "ORD-FS-001", "for_sale", "completed", 100_000, 20_000, 5_000, 120_000)
	auction := seedEarningOrder(t, ctx, tdb, buyerID, sellerID, "ORD-AUC-001", "auction", "completed", 200_000, 10_000, 10_000, 210_000)
	refunded := seedEarningOrder(t, ctx, tdb, buyerID, sellerID, "ORD-FS-REFUND", "for_sale", "refunded", 50_000, 0, 2_000, 50_000)
	partial := seedEarningOrder(t, ctx, tdb, buyerID, sellerID, "ORD-FS-PARTIAL", "for_sale", "partially_refunded", 30_000, 10_000, 0, 40_000)
	pending := seedEarningOrder(t, ctx, tdb, buyerID, sellerID, "ORD-FS-PENDING", "for_sale", "paid", 25_000, 0, 1_000, 25_000)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if err := financeSvc.RecordOrderRelease(ctx, tx, forSale.ID, sellerID, 120_000, 5_000, 115_000); err != nil {
			return err
		}
		return financeSvc.RecordOrderRelease(ctx, tx, auction.ID, sellerID, 210_000, 10_000, 200_000)
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if err := financeSvc.RecordOrderRelease(ctx, tx, refunded.ID, sellerID, 50_000, 2_000, 48_000); err != nil {
			return err
		}
		// PARKED ledger mechanics (SELLER EARNINGS FINALITY forbids post-release
		// refunds in production): exercises the AfterRelease=true booking shape
		// directly to pin the read model, not a supported production scenario.
		_, err := financeSvc.RecordRefundReversal(ctx, tx, financeapp.RecordRefundReversalInput{
			RefundID:            uuid.New(),
			OrderID:             refunded.ID,
			BuyerID:             buyerID,
			SellerID:            sellerID,
			RefundAmount:        50_000,
			SellerComponent:     48_000,
			CommissionComponent: 2_000,
			OrderGross:          50_000,
			CumulativeRefunded:  50_000,
			AfterRelease:        true,
		})
		return err
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := financeSvc.RecordPartialRefundRelease(ctx, tx, financeapp.RecordPartialRefundReleaseInput{
			RefundID:   uuid.New(),
			OrderID:    partial.ID,
			SellerID:   sellerID,
			Remainder:  10_000,
			SellerNet:  9_600,
			Commission: 400,
		})
		return err
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email)
			VALUES ($1, $2, $3)
			ON CONFLICT (id) DO NOTHING
		`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@earnings-history.test"); err != nil {
			return err
		}
		bankAccountID := uuid.New()
		if _, err := tx.Exec(ctx, `
			INSERT INTO bank_accounts (
				id, user_id, bank_name, bank_code, account_number, account_holder_name,
				is_default, status
			) VALUES ($1, $2, 'Bank Central Asia', 'BCA', '1234567890', 'Test Seller', false, 'approved')
		`, bankAccountID, sellerID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO withdrawals (id, seller_id, bank_account_id, amount, fee_amount, status, created_at, updated_at)
			VALUES ($1, $2, $3, 50000, 5000, 'SETTLED', NOW(), NOW())
		`, uuid.New(), sellerID, bankAccountID)
		return err
	}))

	handler := NewSellerHandler(nil, db.NewFromPool(tdb.Pool()), zap.NewNop(), nil, nil, nil, nil, nil, nil)
	handler.SetWithdrawalFeeProvider(fixedSellerWithdrawalFee{fee: 5_000})

	type historyItem struct {
		OrderID         string `json:"order_id"`
		OrderNumber     string `json:"order_number"`
		SourceType      string `json:"source_type"`
		Status          string `json:"status"`
		FinancialStatus string `json:"financial_status"`
		CreditedAt      int64  `json:"credited_at"`
		NetAmount       int64  `json:"net_amount"`
	}
	type historyPage struct {
		Earnings   []historyItem `json:"earnings"`
		NextOffset *int          `json:"next_offset"`
	}

	callHistory := func(t *testing.T, query string) historyPage {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/seller/earnings/history"+query, nil)
		c.Set("user_id", sellerID)
		handler.GetEarningsHistory(c)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var envelope struct {
			Data historyPage `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
		return envelope.Data
	}

	page := callHistory(t, "")
	require.Len(t, page.Earnings, 4)
	require.Nil(t, page.NextOffset)

	byOrder := make(map[string]historyItem, len(page.Earnings))
	for _, item := range page.Earnings {
		byOrder[item.OrderID] = item
	}

	fs, ok := byOrder[forSale.ID.String()]
	require.True(t, ok)
	require.Equal(t, "for_sale", fs.SourceType)
	require.Equal(t, "completed", fs.Status)
	require.Equal(t, "released", fs.FinancialStatus)
	require.Equal(t, int64(115_000), fs.NetAmount)
	require.NotZero(t, fs.CreditedAt)

	auc, ok := byOrder[auction.ID.String()]
	require.True(t, ok)
	require.Equal(t, "auction", auc.SourceType)
	require.Equal(t, int64(200_000), auc.NetAmount)

	refundedItem, ok := byOrder[refunded.ID.String()]
	require.True(t, ok)
	require.Equal(t, int64(0), refundedItem.NetAmount)
	require.Equal(t, "refunded", refundedItem.FinancialStatus)

	partialItem, ok := byOrder[partial.ID.String()]
	require.True(t, ok)
	require.Equal(t, int64(9_600), partialItem.NetAmount)
	require.Equal(t, "refund_adjusted", partialItem.FinancialStatus)

	_, pendingPresent := byOrder[pending.ID.String()]
	require.False(t, pendingPresent, "an order with no release is not credited earnings")

	// Withdrawal is not an earnings row and must not reduce lifetime earnings.
	totalNet := int64(0)
	for _, item := range page.Earnings {
		totalNet += item.NetAmount
	}
	require.Equal(t, int64(324_600), totalNet)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/seller/earnings", nil)
	c.Set("user_id", sellerID)
	handler.GetEarnings(c)
	require.Equal(t, http.StatusOK, w.Code)
	var earningsEnvelope struct {
		Data struct {
			LifetimeEarnings int64 `json:"lifetime_earnings"`
			AvailableBalance int64 `json:"available_balance"`
			TotalWithdrawn   int64 `json:"total_withdrawn"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &earningsEnvelope))
	require.Equal(t, totalNet, earningsEnvelope.Data.LifetimeEarnings,
		"history sum must reconcile with lifetime earnings exactly")
	require.Equal(t, totalNet-50_000, earningsEnvelope.Data.AvailableBalance,
		"withdrawal reduces available balance, not lifetime earnings")
	require.Equal(t, int64(50_000), earningsEnvelope.Data.TotalWithdrawn)

	// Pagination: page 1 proves has-more, page 2 returns the remainder.
	first := callHistory(t, "?limit=2&offset=0")
	require.Len(t, first.Earnings, 2)
	require.NotNil(t, first.NextOffset)
	require.Equal(t, 2, *first.NextOffset)

	second := callHistory(t, "?limit=2&offset=2")
	require.Len(t, second.Earnings, 2)
	require.Nil(t, second.NextOffset)

	// Detail uses the same authorities and explains the full order snapshot.
	type detail struct {
		ProductPrice            int64  `json:"product_price"`
		DiscountAmount          int64  `json:"discount_amount"`
		DiscountedProductAmount int64  `json:"discounted_product_amount"`
		ShippingTotal           int64  `json:"shipping_total"`
		SellerServiceFee        int64  `json:"seller_service_fee"`
		NetAmount               int64  `json:"net_amount"`
		HasRefundAdjustment     bool   `json:"has_refund_adjustment"`
		FinancialStatus         string `json:"financial_status"`
	}

	callDetail := func(t *testing.T, orderID uuid.UUID, userID uuid.UUID) (int, detail) {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/seller/earnings/history/"+orderID.String(), nil)
		c.Params = gin.Params{{Key: "order_id", Value: orderID.String()}}
		c.Set("user_id", userID)
		handler.GetEarningDetail(c)

		var envelope struct {
			Data detail `json:"data"`
		}
		if w.Code == http.StatusOK {
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
		}
		return w.Code, envelope.Data
	}

	status, fsDetail := callDetail(t, forSale.ID, sellerID)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, int64(100_000), fsDetail.ProductPrice)
	require.Equal(t, int64(0), fsDetail.DiscountAmount)
	require.Equal(t, int64(100_000), fsDetail.DiscountedProductAmount)
	require.Equal(t, int64(20_000), fsDetail.ShippingTotal)
	require.Equal(t, int64(5_000), fsDetail.SellerServiceFee,
		"seller service fee must be the seller-side commission, never the buyer payment fee")
	require.Equal(t, int64(115_000), fsDetail.NetAmount)
	require.False(t, fsDetail.HasRefundAdjustment)
	require.Equal(t, "released", fsDetail.FinancialStatus)

	status, refundedDetail := callDetail(t, refunded.ID, sellerID)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, int64(0), refundedDetail.SellerServiceFee)
	require.Equal(t, int64(0), refundedDetail.NetAmount)
	require.True(t, refundedDetail.HasRefundAdjustment)
	require.Equal(t, "refunded", refundedDetail.FinancialStatus)

	status, _ = callDetail(t, forSale.ID, otherSellerID)
	require.Equal(t, http.StatusNotFound, status, "another seller cannot read this order's earnings")

	status, _ = callDetail(t, pending.ID, sellerID)
	require.Equal(t, http.StatusNotFound, status, "an unreleased order has no earning detail")
}
