//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	bankaccountApp "github.com/hishumi/backend/internal/finance/bankaccount/application"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestBankAccountReadAPIs_MaskAccountNumbersInJSON(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := uuid.New()
	otherUserID := uuid.New()
	longBankID := uuid.New()
	shortBankID := uuid.New()
	otherBankID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email)
			VALUES
				($1, $2, $3),
				($4, $5, $6)
		`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@masking.test",
			otherUserID, "fb-"+otherUserID.String(), otherUserID.String()+"@other.test"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO bank_accounts (
				id, user_id, bank_name, bank_code, account_number, account_holder_name,
				is_default, status
			) VALUES
				($1, $3, 'Bank Central Asia', 'BCA', '1234567890', 'Seller One', true, 'pending_review'),
				($2, $3, 'Bank Mandiri', 'MANDIRI', '1234', 'Seller One', false, 'pending_review'),
				($4, $5, 'Bank Negara Indonesia', 'BNI', '7777000011', 'Other User', false, 'approved')
		`, longBankID, shortBankID, sellerID, otherBankID, otherUserID)
		return err
	}))

	database := db.NewFromPool(tdb.Pool())
	svc := bankaccountApp.NewBankAccountService()
	svc.SetLogger(zap.NewNop())

	// Seller bank-account management endpoints (actual handlers + real JSON).
	sellerHandler := NewBankAccountHandler(svc, database, zap.NewNop())
	sellerRouter := gin.New()
	sellerRouter.Use(func(c *gin.Context) {
		c.Set("user_id", sellerID)
		c.Next()
	})
	sellerRouter.POST("/bank-accounts", sellerHandler.CreateBankAccount)
	sellerRouter.GET("/bank-accounts", sellerHandler.ListBankAccounts)
	sellerRouter.GET("/bank-accounts/:id", sellerHandler.GetBankAccount)

	// List returns masked values and never the raw numbers.
	req := httptest.NewRequest(http.MethodGet, "/bank-accounts", nil)
	w := httptest.NewRecorder()
	sellerRouter.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, "body=%s", w.Body.String())
	body := w.Body.String()
	require.NotContains(t, body, "1234567890")
	require.NotContains(t, body, `"1234"`)
	var sellerEnvelope struct {
		Data []struct {
			ID            string `json:"id"`
			AccountNumber string `json:"account_number"`
			CanSetPrimary bool   `json:"can_set_primary"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &sellerEnvelope))
	require.Len(t, sellerEnvelope.Data, 2)
	byID := map[string]string{}
	capabilityByID := map[string]bool{}
	for _, item := range sellerEnvelope.Data {
		byID[item.ID] = item.AccountNumber
		capabilityByID[item.ID] = item.CanSetPrimary
	}
	require.Equal(t, "******7890", byID[longBankID.String()])
	require.Equal(t, "****", byID[shortBankID.String()])
	require.False(t, capabilityByID[longBankID.String()], "default account must not offer set-primary")
	require.True(t, capabilityByID[shortBankID.String()], "pending non-default account may still set primary")
	require.NotContains(t, byID, otherBankID.String())

	// Get detail returns the same capability projection as list.
	detailReq := httptest.NewRequest(http.MethodGet, "/bank-accounts/"+shortBankID.String(), nil)
	detailW := httptest.NewRecorder()
	sellerRouter.ServeHTTP(detailW, detailReq)
	require.Equal(t, http.StatusOK, detailW.Code, "body=%s", detailW.Body.String())
	require.Contains(t, detailW.Body.String(), `"account_number":"****"`)
	require.Contains(t, detailW.Body.String(), `"can_set_primary":true`)
	require.NotContains(t, detailW.Body.String(), `"1234"`)
	var detailEnvelope struct {
		Data struct {
			AccountNumber string `json:"account_number"`
			CanSetPrimary bool   `json:"can_set_primary"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(detailW.Body.Bytes(), &detailEnvelope))
	require.Equal(t, "****", detailEnvelope.Data.AccountNumber)
	require.True(t, detailEnvelope.Data.CanSetPrimary)

	defaultDetailReq := httptest.NewRequest(http.MethodGet, "/bank-accounts/"+longBankID.String(), nil)
	defaultDetailW := httptest.NewRecorder()
	sellerRouter.ServeHTTP(defaultDetailW, defaultDetailReq)
	require.Equal(t, http.StatusOK, defaultDetailW.Code, "body=%s", defaultDetailW.Body.String())
	require.Contains(t, defaultDetailW.Body.String(), `"account_number":"******7890"`)
	require.Contains(t, defaultDetailW.Body.String(), `"can_set_primary":false`)
	require.NotContains(t, defaultDetailW.Body.String(), "1234567890")

	// Another user's account is not readable and exposes no capability.
	otherDetailReq := httptest.NewRequest(http.MethodGet, "/bank-accounts/"+otherBankID.String(), nil)
	otherDetailW := httptest.NewRecorder()
	sellerRouter.ServeHTTP(otherDetailW, otherDetailReq)
	require.Equal(t, http.StatusNotFound, otherDetailW.Code, "body=%s", otherDetailW.Body.String())

	// Create response is masked while the database stores the full number.
	createBody := []byte(`{
		"bank_name":"Bank Rakyat Indonesia",
		"bank_code":"BRI",
		"account_number":"9999888877776666",
		"account_holder_name":"Seller One",
		"is_default":false
	}`)
	createReq := httptest.NewRequest(http.MethodPost, "/bank-accounts", bytes.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createW := httptest.NewRecorder()
	sellerRouter.ServeHTTP(createW, createReq)
	require.Equal(t, http.StatusCreated, createW.Code, "body=%s", createW.Body.String())
	require.Contains(t, createW.Body.String(), `"account_number":"************6666"`)
	require.Contains(t, createW.Body.String(), `"can_set_primary":true`)
	require.NotContains(t, createW.Body.String(), "9999888877776666")
	var created struct {
		Data struct {
			ID            string `json:"id"`
			CanSetPrimary bool   `json:"can_set_primary"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(createW.Body.Bytes(), &created))
	require.True(t, created.Data.CanSetPrimary)
	createdID, err := uuid.Parse(created.Data.ID)
	require.NoError(t, err)

	// Admin pending queue endpoint (actual handler + real JSON envelope).
	adminHandler := NewAdminBankAccountHandler(svc, database, zap.NewNop())
	adminRouter := gin.New()
	adminRouter.GET("/bank-accounts/pending", adminHandler.ListPending)

	adminReq := httptest.NewRequest(http.MethodGet, "/bank-accounts/pending", nil)
	adminW := httptest.NewRecorder()
	adminRouter.ServeHTTP(adminW, adminReq)
	require.Equal(t, http.StatusOK, adminW.Code, "body=%s", adminW.Body.String())
	adminBody := adminW.Body.String()
	require.NotContains(t, adminBody, "1234567890")
	require.NotContains(t, adminBody, "9999888877776666")
	require.NotContains(t, adminBody, `"1234"`)
	var adminEnvelope struct {
		Data struct {
			Items []struct {
				ID            string `json:"id"`
				AccountNumber string `json:"account_number"`
			} `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(adminW.Body.Bytes(), &adminEnvelope))
	require.Len(t, adminEnvelope.Data.Items, 3)
	adminByID := map[string]string{}
	for _, item := range adminEnvelope.Data.Items {
		adminByID[item.ID] = item.AccountNumber
	}
	require.Equal(t, "******7890", adminByID[longBankID.String()])
	require.Equal(t, "****", adminByID[shortBankID.String()])
	require.Equal(t, "************6666", adminByID[createdID.String()])

	// Database keeps the full account numbers for cursor/payout integrity.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var storedLong, storedShort, storedCreated string
		if err := tx.QueryRow(ctx, `SELECT account_number FROM bank_accounts WHERE id = $1`, longBankID).Scan(&storedLong); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT account_number FROM bank_accounts WHERE id = $1`, shortBankID).Scan(&storedShort); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT account_number FROM bank_accounts WHERE id = $1`, createdID).Scan(&storedCreated); err != nil {
			return err
		}
		require.Equal(t, "1234567890", storedLong)
		require.Equal(t, "1234", storedShort)
		require.Equal(t, "9999888877776666", storedCreated)
		return nil
	}))
}
