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
	bankaccountHTTP "github.com/hishumi/backend/internal/finance/bankaccount/delivery/http"
	bankaccountRepo "github.com/hishumi/backend/internal/finance/bankaccount/infrastructure/repository"
	verificationApp "github.com/hishumi/backend/internal/governance/verification/application"
	verificationRepo "github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/capability"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type noKYCAllowAllAuthorizer struct{}

func (noKYCAllowAllAuthorizer) HasCapability(context.Context, uuid.UUID, capability.Capability) (bool, error) {
	return true, nil
}

func TestAdminVerificationDetail_NoKYCRow_ReturnsNotSubmittedWithMaskedOwnedBankAccounts(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	adminID := uuid.New()
	noKYCUser := uuid.New()
	otherUser := uuid.New()
	noKYCBank := uuid.New()
	rejectBank := uuid.New()
	otherUserBank := uuid.New()

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, account_status, role)
			VALUES
				($1, $2, $3, 'active', 'admin'),
				($4, $5, $6, 'active', 'user'),
				($7, $8, $9, 'active', 'user')
		`, adminID, "fb-"+adminID.String(), adminID.String()+"@admin.test",
			noKYCUser, "fb-"+noKYCUser.String(), noKYCUser.String()+"@nokyc.test",
			otherUser, "fb-"+otherUser.String(), otherUser.String()+"@other.test"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_profiles (user_id, username) VALUES
				($1, 'nokyc_seller'),
				($2, 'other_seller')
		`, noKYCUser, otherUser); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO seller_profiles (user_id, store_name) VALUES
				($1, 'No KYC Farm'),
				($2, 'Other Farm')
		`, noKYCUser, otherUser); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO bank_accounts (
				id, user_id, bank_name, bank_code, account_number, account_holder_name,
				is_default, status
			) VALUES
				($1, $4, 'Bank Central Asia', 'BCA', '1234567890', 'No KYC Holder', true, 'pending_review'),
				($2, $4, 'Bank Mandiri', 'MANDIRI', '5555666677', 'No KYC Holder', false, 'pending_review'),
				($3, $5, 'Bank Negara Indonesia', 'BNI', '9999000011', 'Other Holder', true, 'pending_review')
		`, noKYCBank, rejectBank, otherUserBank, noKYCUser, otherUser)
		return err
	}))

	database := db.NewFromPool(tdb.Pool())
	userRepo := verificationRepo.NewUserVerificationRepository()
	verifSvc := verificationApp.NewVerificationService(database, userRepo, nil, nil, noKYCAllowAllAuthorizer{})
	docSvc := verificationApp.NewVerificationDocumentService(
		database,
		verificationRepo.NewVerificationDocumentRepository(),
		userRepo,
		nil,
	)
	handler := NewAdminVerificationHandler(verifSvc, docSvc, zap.NewNop())
	handler.SetBankAccountReader(database, bankaccountRepo.NewBankAccountRepository())

	bankSvc := bankaccountApp.NewBankAccountService()
	bankSvc.SetLogger(zap.NewNop())
	bankSvc.SetReviewDependencies(verifSvc, noKYCAllowAllAuthorizer{}, nil)
	bankHandler := bankaccountHTTP.NewAdminBankAccountHandler(bankSvc, database, zap.NewNop())

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", adminID)
		c.Next()
	})
	r.GET("/user-verifications/:user_id", handler.GetDetail)
	r.POST("/user-verifications/:user_id/bank-accounts/:bank_account_id/approve", bankHandler.Approve)
	r.POST("/user-verifications/:user_id/bank-accounts/:bank_account_id/reject", bankHandler.Reject)

	// GET detail for a real user with no KYC lifecycle row: 200 not_submitted.
	detailReq := httptest.NewRequest(http.MethodGet, "/user-verifications/"+noKYCUser.String(), nil)
	detailW := httptest.NewRecorder()
	r.ServeHTTP(detailW, detailReq)
	require.Equal(t, http.StatusOK, detailW.Code, "body=%s", detailW.Body.String())
	body := detailW.Body.String()
	require.NotContains(t, body, "1234567890")
	require.NotContains(t, body, "5555666677")
	require.NotContains(t, body, "9999000011")

	var detailEnvelope struct {
		Data struct {
			Status       string  `json:"status"`
			FullName     string  `json:"full_name"`
			Username     *string `json:"username"`
			StoreName    *string `json:"store_name"`
			BankAccounts []struct {
				ID            string `json:"id"`
				AccountNumber string `json:"account_number"`
				Status        string `json:"status"`
			} `json:"bank_accounts"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(detailW.Body.Bytes(), &detailEnvelope))
	require.Equal(t, "not_submitted", detailEnvelope.Data.Status)
	require.Empty(t, detailEnvelope.Data.FullName, "no fabricated KYC name")
	require.NotNil(t, detailEnvelope.Data.Username)
	require.Equal(t, "nokyc_seller", *detailEnvelope.Data.Username)
	require.NotNil(t, detailEnvelope.Data.StoreName)
	require.Equal(t, "No KYC Farm", *detailEnvelope.Data.StoreName)
	require.Len(t, detailEnvelope.Data.BankAccounts, 2, "only the requested user's bank accounts")
	byID := map[string]string{}
	for _, ba := range detailEnvelope.Data.BankAccounts {
		byID[ba.ID] = ba.AccountNumber
	}
	require.Equal(t, "******7890", byID[noKYCBank.String()])
	require.Equal(t, "******6677", byID[rejectBank.String()])
	_, otherListed := byID[otherUserBank.String()]
	require.False(t, otherListed, "other user's bank account must not leak into detail")

	// No KYC row was fabricated by the read.
	var verificationRows int
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM user_verifications WHERE user_id = $1`, noKYCUser).Scan(&verificationRows)
	}))
	require.Zero(t, verificationRows)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM user_verifications`).Scan(&verificationRows)
	}))
	require.Zero(t, verificationRows)

	// Ownership isolation: approving another user's bank under this user_id is 404.
	crossReq := httptest.NewRequest(http.MethodPost,
		"/user-verifications/"+noKYCUser.String()+"/bank-accounts/"+otherUserBank.String()+"/approve",
		bytes.NewReader([]byte(`{}`)))
	crossReq.Header.Set("Content-Type", "application/json")
	crossW := httptest.NewRecorder()
	r.ServeHTTP(crossW, crossReq)
	require.Equal(t, http.StatusNotFound, crossW.Code, "body=%s", crossW.Body.String())

	// Approve is still blocked because KYC is not approved.
	approveReq := httptest.NewRequest(http.MethodPost,
		"/user-verifications/"+noKYCUser.String()+"/bank-accounts/"+noKYCBank.String()+"/approve",
		bytes.NewReader([]byte(`{}`)))
	approveReq.Header.Set("Content-Type", "application/json")
	approveW := httptest.NewRecorder()
	r.ServeHTTP(approveW, approveReq)
	require.Equal(t, http.StatusConflict, approveW.Code, "body=%s", approveW.Body.String())

	var noKYCStatus string
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT status::text FROM bank_accounts WHERE id = $1`, noKYCBank).Scan(&noKYCStatus)
	}))
	require.Equal(t, "pending_review", noKYCStatus)

	// Reject behavior is unchanged and requires no KYC approval.
	rejectReq := httptest.NewRequest(http.MethodPost,
		"/user-verifications/"+noKYCUser.String()+"/bank-accounts/"+rejectBank.String()+"/reject",
		bytes.NewReader([]byte(`{"reason":"account holder mismatch"}`)))
	rejectReq.Header.Set("Content-Type", "application/json")
	rejectW := httptest.NewRecorder()
	r.ServeHTTP(rejectW, rejectReq)
	require.Equal(t, http.StatusOK, rejectW.Code, "body=%s", rejectW.Body.String())

	var rejectedStatus string
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT status::text FROM bank_accounts WHERE id = $1`, rejectBank).Scan(&rejectedStatus)
	}))
	require.Equal(t, "rejected", rejectedStatus)

	// Rejection still did not fabricate a KYC lifecycle row.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM user_verifications`).Scan(&verificationRows)
	}))
	require.Zero(t, verificationRows)
}
