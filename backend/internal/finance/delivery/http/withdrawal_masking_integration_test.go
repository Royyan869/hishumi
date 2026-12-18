//go:build integration

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	financeApp "github.com/hishumi/backend/internal/finance/application"
	bankaccountRepo "github.com/hishumi/backend/internal/finance/bankaccount/infrastructure/repository"
	withdrawRepo "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestWithdrawalReadAPIs_MaskAccountNumberSnapshotsInJSON(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := uuid.New()
	bankAccountID := uuid.New()
	longWithdrawalID := uuid.New()
	shortWithdrawalID := uuid.New()
	now := time.Now().UTC()

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, account_status, role)
			VALUES ($1, $2, $3, 'active', 'user')
		`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@seller.test"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_profiles (user_id, username) VALUES ($1, 'masked_seller')
		`, sellerID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO seller_profiles (user_id, store_name) VALUES ($1, 'Masked Farm')
		`, sellerID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO bank_accounts (
				id, user_id, bank_name, bank_code, account_number, account_holder_name,
				is_default, status
			) VALUES ($1, $2, 'Bank Central Asia', 'BCA', '1234567890', 'Masked Holder', true, 'approved')
		`, bankAccountID, sellerID); err != nil {
			return err
		}
		for _, row := range []struct {
			id            uuid.UUID
			accountNumber string
		}{
			{longWithdrawalID, "1234567890"},
			{shortWithdrawalID, "1234"},
		} {
			if _, err := tx.Exec(ctx, `
				INSERT INTO withdrawals (
					id, seller_id, bank_account_id, amount, fee_amount, status, idempotency_key,
					bank_name_snapshot, bank_code_snapshot, account_number_snapshot, account_holder_snapshot,
					external_reference_id, gateway_reference_no, gateway_response, failure_reason,
					submitted_at, settled_at, retry_count, created_at, updated_at
				) VALUES (
					$1, $2, $3, 100000, 5000, 'PROCESSING', $4,
					'Bank Central Asia', 'BCA', $5, 'Masked Holder',
					'', '', '', '', 0, 0, 0, $6, $6
				)
			`, row.id, sellerID, bankAccountID, "mask-"+row.id.String(), row.accountNumber, now); err != nil {
				return err
			}
		}
		return nil
	}))

	database := db.NewFromPool(tdb.Pool())
	withdrawRepoInstance := withdrawRepo.NewWithdrawRepository()
	svc := financeApp.NewWithdrawService(
		database,
		withdrawRepoInstance,
		bankaccountRepo.NewBankAccountRepository(),
		nil, nil, nil, nil, nil,
	)

	// Seller withdrawal history.
	sellerHandler := NewWithdrawalHandlerUnified(svc, database, zap.NewNop())
	sellerRouter := gin.New()
	sellerRouter.Use(func(c *gin.Context) {
		c.Set("user_id", sellerID)
		c.Next()
	})
	sellerRouter.GET("/withdraw/history", sellerHandler.ListWithdrawals)

	sellerReq := httptest.NewRequest(http.MethodGet, "/withdraw/history", nil)
	sellerW := httptest.NewRecorder()
	sellerRouter.ServeHTTP(sellerW, sellerReq)
	require.Equal(t, http.StatusOK, sellerW.Code, "body=%s", sellerW.Body.String())
	sellerBody := sellerW.Body.String()
	require.NotContains(t, sellerBody, "1234567890")
	require.NotContains(t, sellerBody, `"1234"`)
	var sellerEnvelope struct {
		Data struct {
			Withdrawals []struct {
				WithdrawalID          string `json:"withdrawal_id"`
				AccountNumberSnapshot string `json:"account_number_snapshot"`
			} `json:"withdrawals"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(sellerW.Body.Bytes(), &sellerEnvelope))
	require.Len(t, sellerEnvelope.Data.Withdrawals, 2)
	sellerByID := map[string]string{}
	for _, item := range sellerEnvelope.Data.Withdrawals {
		sellerByID[item.WithdrawalID] = item.AccountNumberSnapshot
	}
	require.Equal(t, "******7890", sellerByID[longWithdrawalID.String()])
	require.Equal(t, "****", sellerByID[shortWithdrawalID.String()])

	// Admin withdrawal list and detail.
	adminID := uuid.New()
	adminHandler := NewAdminPayoutHandler(svc, database, recoverTestAuditLogger{}, zap.NewNop(), nil)
	adminRouter := gin.New()
	adminRouter.Use(func(c *gin.Context) {
		c.Set("user_id", adminID)
		c.Next()
	})
	adminRouter.GET("/admin/payouts/withdrawals", adminHandler.ListWithdrawals)
	adminRouter.GET("/admin/payouts/withdrawals/:id", adminHandler.GetWithdrawalDetails)

	listReq := httptest.NewRequest(http.MethodGet, "/admin/payouts/withdrawals?page=1&page_size=20", nil)
	listW := httptest.NewRecorder()
	adminRouter.ServeHTTP(listW, listReq)
	require.Equal(t, http.StatusOK, listW.Code, "body=%s", listW.Body.String())
	listBody := listW.Body.String()
	require.NotContains(t, listBody, "1234567890")
	require.NotContains(t, listBody, `"1234"`)
	var listEnvelope struct {
		Data struct {
			Withdrawals []struct {
				ID                    string `json:"id"`
				AccountNumberSnapshot string `json:"account_number_snapshot"`
			} `json:"withdrawals"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(listW.Body.Bytes(), &listEnvelope))
	require.Len(t, listEnvelope.Data.Withdrawals, 2)
	adminByID := map[string]string{}
	for _, item := range listEnvelope.Data.Withdrawals {
		adminByID[item.ID] = item.AccountNumberSnapshot
	}
	require.Equal(t, "******7890", adminByID[longWithdrawalID.String()])
	require.Equal(t, "****", adminByID[shortWithdrawalID.String()])

	detailReq := httptest.NewRequest(http.MethodGet, "/admin/payouts/withdrawals/"+longWithdrawalID.String(), nil)
	detailW := httptest.NewRecorder()
	adminRouter.ServeHTTP(detailW, detailReq)
	require.Equal(t, http.StatusOK, detailW.Code, "body=%s", detailW.Body.String())
	require.Contains(t, detailW.Body.String(), `"account_number_snapshot":"******7890"`)
	require.NotContains(t, detailW.Body.String(), "1234567890")

	// Database snapshots stay full and immutable for payout/internal use.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var storedLong, storedShort string
		if err := tx.QueryRow(ctx, `SELECT account_number_snapshot FROM withdrawals WHERE id = $1`, longWithdrawalID).Scan(&storedLong); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT account_number_snapshot FROM withdrawals WHERE id = $1`, shortWithdrawalID).Scan(&storedShort); err != nil {
			return err
		}
		require.Equal(t, "1234567890", storedLong)
		require.Equal(t, "1234", storedShort)
		return nil
	}))
}
