package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	midtransPayout "github.com/hishumi/backend/pkg/midtrans"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newContractTestGateway(t *testing.T, baseURL string) *MidtransPayoutGateway {
	t.Helper()
	gw, err := NewMidtransPayoutGateway(MidtransPayoutGatewayConfig{
		IrisOperatorKey: "test-only-operator-key",
		BankAccountID:   "registered-bank-account-id",
		IsProduction:    false,
		SimulateMode:    false,
		BaseURL:         baseURL,
	}, zap.NewNop())
	require.NoError(t, err)
	return gw
}

func validPayoutGatewayRequest() PayoutGatewayRequest {
	return PayoutGatewayRequest{
		ExternalReferenceID: "WD_G3_001",
		Amount:              95_000,
		Currency:            "IDR",
		BankCode:            "BCA",
		BankName:            "Bank Central Asia",
		AccountNumber:       "1234567890",
		AccountHolder:       "Seller Test",
		Note:                "WDTEST12345678901",
	}
}

// TestMidtransPayoutGateway_SubmitPayout_SendsCanonicalBankCode proves the HTTP
// request body uses the canonical bank code, never the display label.
func TestMidtransPayoutGateway_SubmitPayout_SendsCanonicalBankCode(t *testing.T) {
	var gotPath, gotAuth string
	var gotReq midtransPayout.IrisCreatePayoutRequest
	var decodeErr error

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		decodeErr = json.NewDecoder(r.Body).Decode(&gotReq)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"payouts":[{"status":"queued","external_id":"WD_G3_001","amount":"95000","reference_no":"REF_G3_001"}]}`))
	}))
	defer srv.Close()

	gw := newContractTestGateway(t, srv.URL)
	resp, err := gw.SubmitPayout(context.Background(), validPayoutGatewayRequest())

	require.NoError(t, err)
	require.NoError(t, decodeErr)
	require.NotNil(t, resp)
	assert.Equal(t, PayoutResponseStatusQueued, resp.Status,
		"a queued create response must NOT be treated as released/submitted")
	assert.Equal(t, "REF_G3_001", resp.GatewayReferenceID)
	assert.Equal(t, "/payouts", gotPath)
	assert.True(t, strings.HasPrefix(gotAuth, "Basic "), "operator key must be sent as Basic auth")

	require.Len(t, gotReq.Payouts, 1)
	item := gotReq.Payouts[0]
	assert.Equal(t, "bca", item.BeneficiaryBank,
		"request must send the canonical code, not the BankName label")
	assert.NotEqual(t, "bank central asia", item.BeneficiaryBank)
	assert.Equal(t, "95000", item.Amount)
	assert.Empty(t, item.ExternalID, "external_id is not part of the verified Iris schema")
	assert.Equal(t, "WDTEST12345678901", item.Notes)
	assert.LessOrEqual(t, len(item.Notes), 17)
	assert.Equal(t, "1234567890", item.BeneficiaryAccount)
	assert.Equal(t, "Seller Test", item.BeneficiaryName)
	assert.Equal(t, "registered-bank-account-id", item.BankAccountID,
		"every Iris payout (including aggregator) must send the registered bank_account_id")
}

// TestMidtransPayoutGateway_SubmitPayout_SendsFacilitatorBankAccountID proves a
// configured ID is forwarded. bank_account_id is required for both schemes; the
// helper above covers aggregator, this covers the facilitator spelling.
func TestMidtransPayoutGateway_SubmitPayout_SendsFacilitatorBankAccountID(t *testing.T) {
	var gotReq midtransPayout.IrisCreatePayoutRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"payouts":[{"status":"queued","reference_no":"REF-FAC"}]}`))
	}))
	defer srv.Close()

	gw, err := NewMidtransPayoutGateway(MidtransPayoutGatewayConfig{
		IrisOperatorKey: "test-only-operator-key",
		BankAccountID:   "facilitator-account-id",
		BaseURL:         srv.URL,
	}, zap.NewNop())
	require.NoError(t, err)

	_, err = gw.SubmitPayout(context.Background(), validPayoutGatewayRequest())
	require.NoError(t, err)
	require.Len(t, gotReq.Payouts, 1)
	assert.Equal(t, "facilitator-account-id", gotReq.Payouts[0].BankAccountID)
}

// TestMidtransPayoutGateway_SubmitPayout_MissingBankAccountID_FailsClosedBeforeHTTP
// proves a non-simulated gateway with no configured bank_account_id refuses to
// submit and never reaches Iris (so no ambiguous/partial request is created).
//
// The refusal is classified RETRYABLE, not PERMANENT: a local configuration gap
// is not a provider rejection of this payout. A permanent classification would
// make the worker post a ledger refund, i.e. a mass refund triggered purely by
// misconfiguration (see TestSubmitWithdrawal_MissingBankAccountID_NoRefundNoSettle).
func TestMidtransPayoutGateway_SubmitPayout_MissingBankAccountID_FailsClosedBeforeHTTP(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"payouts":[{"status":"queued","reference_no":"REF-NO-ID"}]}`))
	}))
	defer srv.Close()

	gw, err := NewMidtransPayoutGateway(MidtransPayoutGatewayConfig{
		IrisOperatorKey: "test-only-operator-key",
		IsProduction:    false,
		SimulateMode:    false,
		BaseURL:         srv.URL,
	}, zap.NewNop())
	require.NoError(t, err)

	resp, err := gw.SubmitPayout(context.Background(), validPayoutGatewayRequest())
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, 0, calls, "a missing bank_account_id must not reach the HTTP server")
	assert.Equal(t, PayoutResponseStatusFailed, resp.Status)
	assert.Equal(t, ErrorTypeRetryable, resp.ErrorType,
		"a local config gap must not be a permanent provider failure (which would refund)")
	assert.False(t, resp.IsSuccess(), "a missing bank_account_id must never look like success")
	assert.Contains(t, resp.Message, "bank_account_id")
}

// TestMidtransPayoutGateway_SubmitPayout_RejectsInvalidBankCodeBeforeHTTP proves
// G13: a display label (or any unsupported code) is rejected before the request
// is sent, and the result is a definitive permanent failure (safe to refund).
func TestMidtransPayoutGateway_SubmitPayout_RejectsInvalidBankCodeBeforeHTTP(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"payouts":[{"status":"queued","external_id":"WD_G3_001"}]}`))
	}))
	defer srv.Close()

	gw := newContractTestGateway(t, srv.URL)
	req := validPayoutGatewayRequest()
	req.BankCode = "Bank Central Asia"

	resp, err := gw.SubmitPayout(context.Background(), req)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, 0, calls, "invalid request must not reach the HTTP server")
	assert.Equal(t, PayoutResponseStatusFailed, resp.Status)
	assert.Equal(t, ErrorTypePermanent, resp.ErrorType)
	assert.Contains(t, resp.Message, "unsupported bank_code")
}

func TestValidatePayoutRequest(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*PayoutGatewayRequest)
		wantErr string
	}{
		{"valid lower-case code", func(*PayoutGatewayRequest) {}, ""},
		{"valid upper-case code", func(r *PayoutGatewayRequest) { r.BankCode = "BCA" }, ""},
		{"valid code with whitespace", func(r *PayoutGatewayRequest) { r.BankCode = " bca " }, ""},
		{"missing external ref", func(r *PayoutGatewayRequest) { r.ExternalReferenceID = "" }, "external_reference_id"},
		{"zero amount", func(r *PayoutGatewayRequest) { r.Amount = 0 }, "amount must be positive"},
		{"below application floor", func(r *PayoutGatewayRequest) { r.Amount = 9_999 }, "at least"},
		{"missing bank code", func(r *PayoutGatewayRequest) { r.BankCode = "" }, "bank_code is required"},
		{"bank name used as code", func(r *PayoutGatewayRequest) { r.BankCode = "Bank Central Asia" }, "unsupported bank_code"},
		{"missing account number", func(r *PayoutGatewayRequest) { r.AccountNumber = "" }, "account_number"},
		{"missing account holder", func(r *PayoutGatewayRequest) { r.AccountHolder = "" }, "account_holder"},
		{"missing note", func(r *PayoutGatewayRequest) { r.Note = "" }, "note is required"},
		{"note too long", func(r *PayoutGatewayRequest) { r.Note = "123456789012345678" }, "at most 17"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validPayoutGatewayRequest()
			tt.mutate(&req)
			err := ValidatePayoutRequest(req)
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

// TestMidtransPayoutGateway_SubmitPayout_FailedBodyClassification proves a
// definitive 2xx "failed" body is classified as failure (permanent when the
// reason is permanent), not as an unknown/ambiguous outcome.
func TestMidtransPayoutGateway_SubmitPayout_FailedBodyClassification(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus PayoutResponseStatus
		wantError  PayoutErrorType
	}{
		{
			name:       "permanent failure reason",
			body:       `{"payouts":[{"status":"failed","external_id":"WD_G3_001","failed_reason":"invalid account"}]}`,
			wantStatus: PayoutResponseStatusFailed,
			wantError:  ErrorTypePermanent,
		},
		{
			name:       "uppercase legacy failure is canonicalized",
			body:       `{"payouts":[{"status":"FAILED","external_id":"WD_G3_001","failed_reason":"invalid account"}]}`,
			wantStatus: PayoutResponseStatusFailed,
			wantError:  ErrorTypePermanent,
		},
		{
			name:       "retryable failure without permanent reason",
			body:       `{"payouts":[{"status":"failed","external_id":"WD_G3_001"}]}`,
			wantStatus: PayoutResponseStatusFailed,
			wantError:  ErrorTypeRetryable,
		},
		{
			name:       "unknown status is not failure",
			body:       `{"payouts":[{"status":"mystery","external_id":"WD_G3_001"}]}`,
			wantStatus: PayoutResponseStatusUnknown,
			wantError:  ErrorTypeRetryable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			gw := newContractTestGateway(t, srv.URL)
			resp, err := gw.SubmitPayout(context.Background(), validPayoutGatewayRequest())
			require.NoError(t, err)
			require.NotNil(t, resp)
			assert.Equal(t, tt.wantStatus, resp.Status)
			assert.Equal(t, tt.wantError, resp.ErrorType)
		})
	}
}

// TestMidtransPayoutGateway_GetPayoutStatus_PreservesErrorDetails proves the
// provider's error_code/error_message are carried into reconciliation.
func TestMidtransPayoutGateway_GetPayoutStatus_PreservesErrorDetails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"status":"failed",
			"external_id":"WD_G3_001",
			"reference_no":"REF-1",
			"failed_reason":"Bank balance is not enough",
			"error_details":{"code":"009","message":"Bank balance is not enough"}
		}`))
	}))
	defer srv.Close()

	gw := newContractTestGateway(t, srv.URL)
	status, err := gw.GetPayoutStatus(context.Background(), "REF-1")
	require.NoError(t, err)
	require.NotNil(t, status)
	assert.Equal(t, "failed", status.Status)
	assert.Equal(t, "009", status.ErrorCode)
	assert.Equal(t, "Bank balance is not enough", status.ErrorMessage)
}

// TestMidtransPayoutGateway_SubmitPayout_ValidationBeforeSimulation proves the
// G13 validation also runs in simulation mode.
func TestMidtransPayoutGateway_SubmitPayout_ValidationBeforeSimulation(t *testing.T) {
	gw, err := NewMidtransPayoutGateway(MidtransPayoutGatewayConfig{
		SimulateMode: true,
	}, zap.NewNop())
	require.NoError(t, err)

	req := validPayoutGatewayRequest()
	req.BankCode = "Bank Central Asia"

	resp, err := gw.SubmitPayout(context.Background(), req)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, PayoutResponseStatusFailed, resp.Status)
	assert.Equal(t, ErrorTypePermanent, resp.ErrorType)
}
