package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hishumi/backend/internal/platform/logger"
	midtransPayout "github.com/hishumi/backend/pkg/midtrans"
	"go.uber.org/zap"
)

// ============================================================================
// MIDTRANS PAYOUT GATEWAY ADAPTER
// ============================================================================
//
// This adapter bridges the Midtrans PayoutClient with our internal PayoutGateway interface.
// It maps between our internal request/response formats and Midtrans-specific formats.
//
// DESIGN DECISIONS:
// - Amount unit: internal PayoutGatewayRequest.Amount is a Rupiah integer
//   (PASS_18H canonical unit — no cents/sen subunit). Sent to Iris as-is.
// - Bank code mapping: uses Midtrans NormalizeBankCode for compatibility
// - Status mapping: maps Midtrans statuses to internal gateway statuses
// - Error classification: determines if errors are retryable or permanent
//
// ============================================================================

// MidtransPayoutGatewayConfig configures the Midtrans Iris payout gateway.
type MidtransPayoutGatewayConfig struct {
	// IrisOperatorKey is the Midtrans Iris operator credential.
	// NOT the same as MIDTRANS_SERVER_KEY — Iris uses separate credentials.
	// Required when SimulateMode=false. Missing key → explicit error at init.
	IrisOperatorKey string

	// IrisApproverKey is used to approve queued payouts via POST /payouts/approve.
	// Optional if the Iris account has auto-approve enabled.
	IrisApproverKey string

	// IsProduction indicates if using production Iris URLs.
	// Production gate requires PAYOUT_ENABLE_PRODUCTION=true in config.
	IsProduction bool

	// SimulateMode enables simulation without real API calls (for testing/mock gateway).
	// When true, Iris credentials are not required.
	SimulateMode bool

	// BaseURL optionally overrides the Iris API base URL. Empty selects the
	// environment URL. Used by sandbox verification harnesses/tests.
	BaseURL string

	// BankAccountID is the ID of the platform bank account registered in Iris
	// (the disbursement source account). Midtrans requires it on every
	// POST /payouts for both aggregator and facilitator schemes. It must be the
	// registered account's bank_account_id — never a fabricated value, the
	// seller's account number, or the seller ID.
	BankAccountID string
}

// MidtransPayoutGateway implements PayoutGateway using Midtrans Disbursement API
type MidtransPayoutGateway struct {
	client *midtransPayout.PayoutClient
	config MidtransPayoutGatewayConfig
	log    *zap.Logger
}

// NewMidtransPayoutGateway creates a Midtrans Iris payout gateway.
// Returns an error if Iris credentials are missing and SimulateMode is false.
func NewMidtransPayoutGateway(config MidtransPayoutGatewayConfig, log *zap.Logger) (*MidtransPayoutGateway, error) {
	if log == nil {
		log = zap.NewNop()
	}

	// Fail-closed: require Iris credentials when not in simulation mode.
	// Mid-server-* keys are NOT accepted by Iris (proven HTTP 401, TASK 58).
	if !config.SimulateMode && config.IrisOperatorKey == "" {
		return nil, fmt.Errorf("Midtrans Iris credentials missing: MIDTRANS_IRIS_OPERATOR_KEY must be set when GatewayProvider=midtrans_payout and SimulateMode=false")
	}

	payoutCfg := &midtransPayout.PayoutClientConfig{
		IrisOperatorKey: config.IrisOperatorKey,
		IrisApproverKey: config.IrisApproverKey,
		IsProduction:    config.IsProduction,
		BaseURL:         config.BaseURL,
	}

	wrapperLog := &logger.Logger{Logger: log}
	client := midtransPayout.NewPayoutClient(payoutCfg, wrapperLog)

	return &MidtransPayoutGateway{
		client: client,
		config: config,
		log:    log,
	}, nil
}

// SubmitPayout submits a payout request to Midtrans
//
// # Implements PayoutGateway.SubmitPayout
//
// ACTIVATION GUARD: This gateway is experimental and should only be used
// with explicit operator awareness. In simulation mode, it's safe for testing.
// Outside simulation mode, it requires proper configuration and verification.
func (m *MidtransPayoutGateway) SubmitPayout(ctx context.Context, req PayoutGatewayRequest) (*PayoutGatewayResponse, error) {
	// G13: validate before any gateway call. A validation failure is a
	// definitive rejection: no HTTP request is made, so a refund is safe.
	if err := ValidatePayoutRequest(req); err != nil {
		m.log.Error("MidtransPayoutGateway: request validation failed",
			zap.String("external_ref", req.ExternalReferenceID),
			zap.Error(err),
		)
		return &PayoutGatewayResponse{
			Status:    PayoutResponseStatusFailed,
			ErrorType: ErrorTypePermanent,
			Message:   err.Error(),
		}, nil
	}

	m.log.Info("MidtransPayoutGateway: submitting payout",
		zap.String("external_ref", req.ExternalReferenceID),
		zap.Int64("amount", req.Amount),
		zap.String("bank_code", req.BankCode),
		zap.String("bank_name", req.BankName),
		zap.Bool("simulate_mode", m.config.SimulateMode),
		zap.Bool("production_mode", m.config.IsProduction),
	)

	// If simulation mode is enabled, return simulated response
	if m.config.SimulateMode {
		return m.simulatePayout(ctx, req)
	}

	// CONTRACT: Midtrans Iris requires bank_account_id on every POST /payouts,
	// including the aggregator scheme (the only scheme the Sandbox supports).
	// Never issue a payout without the registered source account ID; fail closed
	// before any HTTP call so no ambiguous/partial request is created.
	//
	// CLASSIFICATION: this is a LOCAL configuration gap, not a provider
	// rejection of this payout — Iris never sees the request. It is reported as
	// RETRYABLE so the worker parks the withdrawal non-terminal
	// (FAILED_RETRYABLE) without posting any ledger entry. Classifying it as a
	// permanent provider failure would make the worker "return funds to the
	// seller", i.e. a mass refund triggered purely by misconfiguration.
	if strings.TrimSpace(m.config.BankAccountID) == "" {
		m.log.Error("MidtransPayoutGateway: bank_account_id not configured — refusing to submit",
			zap.String("external_ref", req.ExternalReferenceID),
		)
		return &PayoutGatewayResponse{
			Status:    PayoutResponseStatusFailed,
			ErrorType: ErrorTypeRetryable,
			Message:   "midtrans Iris bank_account_id is not configured (MIDTRANS_IRIS_BANK_ACCOUNT_ID)",
		}, nil
	}

	// Production gate: hard-block unless explicitly enabled
	if !m.config.SimulateMode && m.config.IsProduction {
		m.log.Error("MidtransPayoutGateway: production payout blocked — not verified for production use",
			zap.String("external_ref", req.ExternalReferenceID),
		)
		return nil, fmt.Errorf("midtrans Iris production payout not enabled: set PAYOUT_ENABLE_PRODUCTION=true and verify against production Iris endpoint first")
	}

	if !m.config.SimulateMode {
		m.log.Warn("MidtransPayoutGateway: submitting to real Iris sandbox",
			zap.String("external_ref", req.ExternalReferenceID),
			zap.String("iris_base", "app.sandbox.midtrans.com/iris/api/v1"),
		)
	}

	// req.Amount is already a Rupiah integer (PASS_18H) — Iris expects amount as a
	// plain full-IDR-unit string, so no conversion is needed here.
	amountIDR := fmt.Sprintf("%d", req.Amount)

	// Normalize the CANONICAL bank code (not the display name) to Iris
	// beneficiary_bank format. req.BankName is display-only.
	bankCode := midtransPayout.NormalizeBankCode(strings.TrimSpace(req.BankCode))

	irisItem := &midtransPayout.IrisPayoutItem{
		// ExternalID is deliberately not sent: the verified Iris schema does not
		// define it. Correlation uses the provider's reference_no response and
		// the notification payload.
		Amount:             amountIDR,
		BeneficiaryBank:    bankCode,
		BeneficiaryAccount: req.AccountNumber,
		BeneficiaryName:    req.AccountHolder,
		Notes:              req.Note,
		BankAccountID:      m.config.BankAccountID,
	}

	if email, ok := req.Metadata["email"]; ok {
		irisItem.BeneficiaryEmail = email
	}
	if phone, ok := req.Metadata["phone"]; ok {
		irisItem.PhoneNumber = phone
	}

	midtransResp, err := m.client.SubmitPayout(ctx, irisItem)
	if err != nil {
		// The request may have reached Iris. Preserve that uncertainty so the
		// worker withholds both retry and refund.
		var ambiguous *midtransPayout.AmbiguousSubmissionError
		if errors.As(err, &ambiguous) {
			m.log.Error("MidtransPayoutGateway: submission outcome unknown",
				zap.String("external_ref", req.ExternalReferenceID),
				zap.Error(err),
			)
			return nil, &AmbiguousSubmissionError{Cause: err}
		}

		// Iris definitively rejected the request; no payout was created, so a
		// permanent failure (and refund) is safe.
		var rejected *midtransPayout.PayoutRejectedError
		if errors.As(err, &rejected) {
			m.log.Warn("MidtransPayoutGateway: payout rejected before creation",
				zap.String("external_ref", req.ExternalReferenceID),
				zap.Int("status_code", rejected.StatusCode),
			)
			return &PayoutGatewayResponse{
				Status:      PayoutResponseStatusFailed,
				ErrorType:   ErrorTypePermanent,
				Message:     rejected.Error(),
				RawResponse: rejected.Body,
			}, nil
		}

		// Pre-flight/dial failures: no payout was sent, retry is safe.
		m.log.Error("MidtransPayoutGateway: Iris submission failed before send",
			zap.String("external_ref", req.ExternalReferenceID),
			zap.Error(err),
		)
		return nil, err
	}

	return m.mapResponse(midtransResp)
}

// ApprovePayout approves queued Iris payouts using the Approver key. The OTP is
// optional and only required when the Iris account enforces it.
//
// A failure/ambiguous response never implies the payout failed: callers must
// leave the withdrawal awaiting approval and must not refund.
func (m *MidtransPayoutGateway) ApprovePayout(
	ctx context.Context,
	referenceNos []string,
	otp string,
) error {
	if m.config.IrisApproverKey == "" {
		return fmt.Errorf("Midtrans Iris approver credentials missing: MIDTRANS_IRIS_APPROVER_KEY not set")
	}
	resp, err := m.client.ApprovePayouts(ctx, referenceNos, otp)
	if err != nil {
		m.log.Warn("MidtransPayoutGateway: approval failed or ambiguous",
			zap.Int("reference_count", len(referenceNos)),
			zap.Error(err),
		)
		return err
	}
	if resp == nil || resp.Status != "ok" {
		return fmt.Errorf("unexpected Iris approval response")
	}
	m.log.Info("MidtransPayoutGateway: payout approved",
		zap.Int("reference_count", len(referenceNos)),
	)
	return nil
}

// mapResponse converts an Iris PayoutResponse to internal PayoutGatewayResponse.
func (m *MidtransPayoutGateway) mapResponse(resp *midtransPayout.PayoutResponse) (*PayoutGatewayResponse, error) {
	gatewayResp := &PayoutGatewayResponse{
		// Iris uses reference_no as the gateway-assigned ID; no separate "id" field
		GatewayReferenceID: resp.ReferenceNo,
		Status:             PayoutResponseStatus(resp.MapToGatewayStatus()),
		ErrorType:          PayoutErrorType(resp.GetErrorType()),
	}
	if midtransPayout.CanonicalPayoutStatus(resp.Status) == midtransPayout.PayoutStatusRejected {
		// A provider rejection is never retryable.
		gatewayResp.ErrorType = ErrorTypePermanent
	}

	rawJSON, err := json.Marshal(resp)
	if err != nil {
		m.log.Warn("Failed to marshal Iris response", zap.Error(err))
		gatewayResp.RawResponse = fmt.Sprintf("ERROR: %v", err)
	} else {
		gatewayResp.RawResponse = string(rawJSON)
	}

	// Map canonical status strings to human-readable messages. The canonical
	// mapper accepts both the Iris spellings (queued/processed/completed/failed)
	// and the legacy callback spellings (PENDING/SUCCESS/FAILED).
	switch midtransPayout.CanonicalPayoutStatus(resp.Status) {
	case midtransPayout.PayoutStatusQueued:
		gatewayResp.Message = "Payout queued in Midtrans Iris, awaiting approval"
	case midtransPayout.PayoutStatusApproved:
		gatewayResp.Message = "Payout approved in Midtrans Iris, awaiting processing"
	case midtransPayout.PayoutStatusProcessed:
		gatewayResp.Message = "Payout processed by Midtrans Iris"
	case midtransPayout.PayoutStatusCompleted:
		gatewayResp.Message = "Payout completed by Midtrans Iris"
	case midtransPayout.PayoutStatusFailed, midtransPayout.PayoutStatusRejected:
		gatewayResp.Message = resp.FailedReason
		if gatewayResp.Message == "" && len(resp.ErrorMessages) > 0 {
			gatewayResp.Message = resp.ErrorMessages[0]
		}
	}

	m.log.Debug("MidtransPayoutGateway: Iris response mapped",
		zap.String("iris_status", resp.Status),
		zap.String("gateway_status", string(gatewayResp.Status)),
		zap.String("reference_no", gatewayResp.GatewayReferenceID),
		zap.String("error_type", string(gatewayResp.ErrorType)),
	)

	return gatewayResp, nil
}

// simulatePayout simulates a payout without making real API calls
// This is used for testing when SimulateMode is enabled
func (m *MidtransPayoutGateway) simulatePayout(ctx context.Context, req PayoutGatewayRequest) (*PayoutGatewayResponse, error) {
	// Simulate network latency
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(100 * time.Millisecond):
	}

	// Check for invalid bank codes (even in simulation)
	bankCode := midtransPayout.NormalizeBankCode(strings.TrimSpace(req.BankCode))
	if !midtransPayout.IsValidBankCode(bankCode) {
		return &PayoutGatewayResponse{
			Status:             PayoutResponseStatusFailed,
			GatewayReferenceID: "SIM_" + req.ExternalReferenceID,
			Message:            fmt.Sprintf("Invalid bank code: %s", req.BankCode),
			ErrorType:          ErrorTypePermanent,
			RawResponse:        `{"simulated": true, "reason": "invalid_bank_code"}`,
		}, nil
	}

	// Simulate success
	resp := &PayoutGatewayResponse{
		Status:             PayoutResponseStatusSuccess,
		GatewayReferenceID: "SIM_MIDTRANS_" + req.ExternalReferenceID,
		Message:            "Payout submitted successfully (simulated)",
		ErrorType:          "",
		RawResponse: fmt.Sprintf(`{
			"simulated": true,
			"external_id": "%s",
			"status": "PENDING",
			"amount": %d,
			"bank_code": "%s"
		}`, req.ExternalReferenceID, req.Amount, bankCode),
	}

	m.log.Info("MidtransPayoutGateway: simulated payout",
		zap.String("external_ref", req.ExternalReferenceID),
		zap.String("gateway_ref", resp.GatewayReferenceID),
	)

	return resp, nil
}

// ============================================================================
// STATUS CHECK (for reconciliation)
// ============================================================================

// GetPayoutStatus checks the status of a payout by Midtrans reference_no.
//
// PAYOUT-01B: The Iris API uses reference_no (not external_id) as the
// path parameter for status queries.
//
// This is used by the future reconciliation worker.
func (m *MidtransPayoutGateway) GetPayoutStatus(ctx context.Context, referenceNo string) (*PayoutStatusCheck, error) {
	if m.config.SimulateMode {
		return &PayoutStatusCheck{
			GatewayReferenceID: referenceNo,
			Status:             string(midtransPayout.PayoutStatusProcessed),
			RawResponse:        `{"simulated": true, "status": "processed"}`,
		}, nil
	}

	statusResp, err := m.client.GetPayoutStatus(ctx, referenceNo)
	if err != nil {
		return nil, err
	}

	errorCode := ""
	errorMessage := statusResp.FailedReason
	if statusResp.ErrorDetails != nil {
		errorCode = statusResp.ErrorDetails.Code
		if errorMessage == "" {
			errorMessage = statusResp.ErrorDetails.Message
		}
	}

	return &PayoutStatusCheck{
		ExternalReferenceID: statusResp.ExternalID,
		GatewayReferenceID:  statusResp.ReferenceNo,
		// Canonical vocabulary only: queued|approved|rejected|processed|completed|failed|unknown.
		Status:       string(midtransPayout.CanonicalPayoutStatus(statusResp.Status)),
		ErrorCode:    errorCode,
		ErrorMessage: errorMessage,
		// Amount is a string in Iris; omit cents conversion — not used by reconciliation
		RawResponse: fmt.Sprintf("%+v", statusResp),
	}, nil
}

// PayoutStatusCheck represents the result of a status check.
//
// Status is ALWAYS a canonical PayoutStatus value (queued|approved|rejected|
// processed|completed|failed|unknown), never an internal withdrawal status
// such as SETTLING.
type PayoutStatusCheck struct {
	ExternalReferenceID string
	GatewayReferenceID  string
	Status              string
	ErrorCode           string
	ErrorMessage        string
	Amount              int64
	RawResponse         string
}

// ============================================================================
// BANK CODE VALIDATION
// ============================================================================

// IsValidBankCode checks if a bank code is supported by Midtrans
func (m *MidtransPayoutGateway) IsValidBankCode(bankCode string) bool {
	return midtransPayout.IsValidBankCode(bankCode)
}

// GetSupportedBankCodes returns a list of supported bank codes
func (m *MidtransPayoutGateway) GetSupportedBankCodes() []string {
	return midtransPayout.GetSupportedBankCodes()
}

// ============================================================================
// HEALTH CHECK
// ============================================================================

// HealthCheck returns the health status of the Midtrans gateway
func (m *MidtransPayoutGateway) HealthCheck(ctx context.Context) error {
	// In simulation mode, always healthy
	if m.config.SimulateMode {
		return nil
	}

	// In production, we could do a lightweight API call here
	// For now, just return nil as the circuit breaker handles failures
	return nil
}

// GetStatus returns the current status of the gateway
//
// HONESTY: This method returns accurate information about the verification status
// of the Midtrans payout integration. Operators should NOT treat this gateway
// as production-ready until all assumptions are verified.
func (m *MidtransPayoutGateway) GetStatus() map[string]interface{} {
	status := map[string]interface{}{
		"type":                "midtrans_payout",
		"provider":            "midtrans",
		"disbursement":        true,
		"production":          m.config.IsProduction,
		"simulate_mode":       m.config.SimulateMode,
		"verification_status": "unverified", // CRITICAL: Not yet verified against real Midtrans API
		"experimental":        true,
		"safe_for_production": false,
	}

	// Verification items updated from TASK 58/59 runtime evidence
	verificationItems := map[string]interface{}{
		"iris_base_url_sandbox":    "RUNTIME-PROVEN: app.sandbox.midtrans.com/iris/api/v1",
		"iris_endpoint_payouts":    "RUNTIME-PROVEN: /payouts returns 401 (exists, needs Iris key)",
		"auth_mechanism":           "RUNTIME-PROVEN: Basic auth format correct; Iris key type required",
		"iris_operator_key_set":    m.config.IrisOperatorKey != "",
		"iris_approver_key_set":    m.config.IrisApproverKey != "",
		"iris_bank_account_id_set": m.config.BankAccountID != "",
		"request_schema":           "DOCUMENTED: beneficiary_name/account/bank, amount, notes<=17 unique, optional beneficiary_email, required bank_account_id (registered Iris source account; aggregator + facilitator)",
		"status_values":            "DOCUMENTED: queued/approved/rejected/processed/completed/failed + unknown; runtime-unconfirmed",
		"webhook_signature":        "DOCUMENTED: Iris-Signature = hex(SHA512(raw_payload + merchant_key)); runtime-unconfirmed",
		"production_url":           "ASSUMED from sandbox pattern — not runtime-verified",
	}
	status["verification_items"] = verificationItems

	warnings := []string{
		"Iris status values (queued/approved/rejected/processed/completed/failed) are documented but not runtime-verified",
		"Production URL assumed from sandbox pattern — verify before enabling production",
		"Iris webhook signature contract is implemented from official docs but not confirmed by a live test notification",
		"DO NOT enable production without completing sandbox validation with real Iris credentials",
	}
	status["warnings"] = warnings

	return status
}

// ============================================================================
// HELPER FUNCTIONS
// ============================================================================

// ValidatePayoutRequest validates a payout request before submission.
// Returns an error if the request is invalid.
//
// Only requirements supported by the existing application contract and the
// current Iris request builder are enforced. Optional fields (beneficiary
// email/phone) are deliberately not required.
func ValidatePayoutRequest(req PayoutGatewayRequest) error {
	if req.ExternalReferenceID == "" {
		return fmt.Errorf("external_reference_id is required")
	}

	if req.Amount <= 0 {
		return fmt.Errorf("amount must be positive: %d", req.Amount)
	}

	// Application-level floor, matching WithdrawService.MinWithdrawalAmount.
	const minAmountIDR = int64(10000)
	if req.Amount < minAmountIDR {
		return fmt.Errorf("amount must be at least %d IDR: %d", minAmountIDR, req.Amount)
	}

	// Iris requires notes <=17 characters and unique per payout.
	if strings.TrimSpace(req.Note) == "" {
		return fmt.Errorf("note is required")
	}
	if len(req.Note) > 17 {
		return fmt.Errorf("note must be at most 17 characters: got %d", len(req.Note))
	}

	// BankCode is the canonical payout-rail value (e.g. "BCA"); BankName is a
	// display label and must never be used as beneficiary_bank.
	bankCode := strings.TrimSpace(req.BankCode)
	if bankCode == "" {
		return fmt.Errorf("bank_code is required (canonical payout-rail code, e.g. BCA)")
	}
	if !midtransPayout.IsValidBankCode(bankCode) {
		return fmt.Errorf("unsupported bank_code %q (expected a canonical code such as BCA/BNI; bank name is display-only)", req.BankCode)
	}

	if req.AccountNumber == "" {
		return fmt.Errorf("account_number is required")
	}

	if strings.TrimSpace(req.AccountHolder) == "" {
		return fmt.Errorf("account_holder is required")
	}

	return nil
}
