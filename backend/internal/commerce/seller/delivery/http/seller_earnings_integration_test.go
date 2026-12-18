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

type fixedSellerWithdrawalFee struct{ fee int64 }

func (f fixedSellerWithdrawalFee) GetSellerWithdrawalFee(context.Context, db.Tx) int64 {
	return f.fee
}

func TestGetEarnings_CanonicalContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO financial_accounts (
				id, user_id, account_type, balance, currency, name, is_active, created_at, updated_at
			) VALUES
				($1, NULL, $2, 1000000, 'IDR', 'Gateway Clearing', true, NOW(), NOW()),
				($3, NULL, $4, 0, 'IDR', 'Platform Revenue', true, NOW(), NOW())
		`, uuid.New(), finance.AccountGatewayClearing, uuid.New(), finance.AccountPlatformRevenue); err != nil {
			return err
		}
		return nil
	}))

	sellerID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return financeapp.NewFinanceService().RecordOrderRelease(
			ctx, tx, uuid.New(), sellerID, 120_000, 5_000, 115_000,
		)
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email)
			VALUES ($1, $2, $3)
			ON CONFLICT (id) DO NOTHING
		`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@earnings.test"); err != nil {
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

	getEarnings := func(t *testing.T, userID uuid.UUID) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req, err := http.NewRequest(http.MethodGet, "/api/v1/seller/earnings", nil)
		require.NoError(t, err)
		c.Request = req
		c.Set("user_id", userID)

		handler.GetEarnings(c)
		require.Equal(t, http.StatusOK, w.Code)

		var envelope struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
		return envelope.Data
	}

	t.Run("canonical fields and values", func(t *testing.T) {
		data := getEarnings(t, sellerID)
		require.Equal(t, float64(115_000), data["lifetime_earnings"])
		require.Equal(t, float64(115_000), data["available_balance"])
		require.Equal(t, float64(50_000), data["total_withdrawn"])
		require.Equal(t, float64(5_000), data["withdrawal_fee_amount"])

		for _, obsolete := range []string{
			"total_earned",
			"pending_balance",
			"gross_payable",
			"withdrawable_balance",
		} {
			_, exists := data[obsolete]
			require.False(t, exists, "obsolete field %s must not be emitted", obsolete)
		}
	})

	t.Run("missing seller payable account returns zero snapshot", func(t *testing.T) {
		data := getEarnings(t, uuid.New())
		require.Equal(t, float64(0), data["lifetime_earnings"])
		require.Equal(t, float64(0), data["available_balance"])
		require.Equal(t, float64(0), data["total_withdrawn"])
		require.Equal(t, float64(5_000), data["withdrawal_fee_amount"])
	})

	t.Run("transaction error is not masked as a zero snapshot", func(t *testing.T) {
		canceled, cancel := context.WithCancel(context.Background())
		cancel()

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req, err := http.NewRequestWithContext(canceled, http.MethodGet, "/api/v1/seller/earnings", nil)
		require.NoError(t, err)
		c.Request = req
		c.Set("user_id", sellerID)

		handler.GetEarnings(c)
		require.Equal(t, http.StatusInternalServerError, w.Code)
	})
}
