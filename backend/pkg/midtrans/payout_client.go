package midtrans

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/hishumi/backend/internal/platform/logger"
	"go.uber.org/zap"
)

// ============================================================================
// MIDTRANS IRIS PAYOUT CLIENT
// ============================================================================
//
// Handles OUTBOUND payouts (platform → seller) via Midtrans Iris.
// Iris is Midtrans's dedicated disbursement product — separate from the
// Core API / Snap that handles INCOMING payments (buyer → platform).
//
// TASK 58 RUNTIME EVIDENCE:
// - api.sandbox.midtrans.com/v2/disbursements → HTTP 404 (wrong URL)
// - app.sandbox.midtrans.com/iris/api/v1/payouts → HTTP 401 (correct URL, needs Iris key)
// - app.sandbox.midtrans.com/iris/api/v1/balance → HTTP 401 (confirms Iris base URL)
//
// IRIS CREDENTIALS:
// - Iris uses SEPARATE credentials from Core API / Snap.
// - Mid-server-* keys are REJECTED by Iris (HTTP 401).
// - Operator key: creates payouts (MIDTRANS_IRIS_OPERATOR_KEY)
// - Approver key: approves queued payouts (MIDTRANS_IRIS_APPROVER_KEY)
//
// IRIS API:
// - Sandbox base: https://app.sandbox.midtrans.com/iris/api/v1
// - Production base: https://app.midtrans.com/iris/api/v1
//   (production base assumed from sandbox URL pattern — NOT runtime-verified)
// - Payout creation:  POST /payouts   (operator key)
// - Payout approval:  POST /payouts/approve  (approver key)
// - Status check:     GET  /payouts/{reference_no}
// - Balance:          GET  /balance
//
// ============================================================================

const (
	// Midtrans Iris sandbox base — runtime-proven reachable (TASK 58)
	sandboxIrisBase = "https://app.sandbox.midtrans.com/iris/api/v1"

	// Midtrans Iris production base — assumed from sandbox URL pattern.
	// NOT runtime-verified. Production gate requires PAYOUT_ENABLE_PRODUCTION=true.
	productionIrisBase = "https://app.midtrans.com/iris/api/v1"

	sandboxPayoutURL    = sandboxIrisBase + "/payouts"
	productionPayoutURL = productionIrisBase + "/payouts"

	sandboxPayoutStatusURL    = sandboxIrisBase
	productionPayoutStatusURL = productionIrisBase
)

// PayoutCircuitBreaker implements circuit breaker for payout API calls
// Payouts have different failure modes than payment collection
type PayoutCircuitBreaker struct {
	mu            sync.RWMutex
	state         CircuitState
	failures      int
	lastFailTime  time.Time
	halfOpenCount int
	openUntil     time.Time
}

// newPayoutCircuitBreaker creates a new circuit breaker for payouts
func newPayoutCircuitBreaker() *PayoutCircuitBreaker {
	return &PayoutCircuitBreaker{
		state:    CircuitClosed,
		failures: 0,
	}
}

// allowRequest returns true if request should proceed
func (cb *PayoutCircuitBreaker) allowRequest() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	now := time.Now()

	if cb.state == CircuitOpen {
		if now.After(cb.openUntil) {
			cb.state = CircuitHalfOpen
			cb.halfOpenCount = 0
			return true
		}
		return false
	}

	if cb.state == CircuitHalfOpen {
		if cb.halfOpenCount < halfOpenAttempts {
			cb.halfOpenCount++
			return true
		}
		return false
	}

	return true
}

// onSuccess records a successful payout request
func (cb *PayoutCircuitBreaker) onSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == CircuitHalfOpen {
		cb.state = CircuitClosed
	}
	cb.failures = 0
	cb.halfOpenCount = 0
}

// onFailure records a failed payout request
func (cb *PayoutCircuitBreaker) onFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failures++
	cb.lastFailTime = time.Now()

	if cb.failures >= maxFailures {
		cb.state = CircuitOpen
		cb.openUntil = time.Now().Add(openTimeout)
	}
}

// getState returns the current circuit state
func (cb *PayoutCircuitBreaker) getState() CircuitState {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// ============================================================================
// IRIS PAYOUT REQUEST / RESPONSE TYPES
// ============================================================================
//
// Field names match Midtrans Iris API (task 59 spec).
// Amount is a string in Iris (not a number).
// Payouts are submitted as an array (Iris batch format).
//
// NOTE: Iris status values are documented (Midtrans docs) but UNVERIFIED at
// runtime (Iris sandbox credentials unavailable). Status values from docs:
//   "queued"     — submitted, awaiting execution
//   "processed"  — sent to bank, NON-TERMINAL
//   "completed"  — received by beneficiary, TERMINAL SUCCESS
//   "failed"     — disbursement failed
// Status mapping to internal values is in MapToGatewayStatus().
//
// ============================================================================

// IrisPayoutItem is a single payout in an Iris batch request
type IrisPayoutItem struct {
	BeneficiaryName    string `json:"beneficiary_name"`
	BeneficiaryAccount string `json:"beneficiary_account"`
	BeneficiaryBank    string `json:"beneficiary_bank"`
	// Amount is a string in Iris API (not a number)
	Amount string `json:"amount"`
	Notes  string `json:"notes,omitempty"`
	// ExternalID is NOT part of the verified Iris create-payout schema. It is
	// kept only for backward compatibility; the current adapter does not send it.
	ExternalID       string `json:"external_id,omitempty"`
	BeneficiaryEmail string `json:"beneficiary_email,omitempty"`
	PhoneNumber      string `json:"phone_number,omitempty"`
	// BankAccountID is the ID of the platform bank account registered in Iris
	// (the disbursement SOURCE account), returned as bank_account_id when the
	// account is registered. Midtrans requires it on every POST /payouts for
	// both aggregator and facilitator accounts. It is NOT the beneficiary's
	// account number. omitempty only guards against an accidental empty string;
	// the gateway rejects an empty ID before any request is sent.
	BankAccountID string `json:"bank_account_id,omitempty"`
}

// IrisCreatePayoutRequest is POST /payouts body
type IrisCreatePayoutRequest struct {
	Payouts []IrisPayoutItem `json:"payouts"`
}

// IrisPayoutResponseItem is one payout record in Iris response
type IrisPayoutResponseItem struct {
	Status             string `json:"status"`
	ExternalID         string `json:"external_id"`
	Amount             string `json:"amount"`
	BeneficiaryName    string `json:"beneficiary_name"`
	BeneficiaryAccount string `json:"beneficiary_account"`
	BeneficiaryBank    string `json:"beneficiary_bank"`
	Notes              string `json:"notes,omitempty"`
	ReferenceNo        string `json:"reference_no,omitempty"`
	FailedReason       string `json:"failed_reason,omitempty"`
	CreatedAt          string `json:"created_at,omitempty"`
	UpdatedAt          string `json:"updated_at,omitempty"`
}

// IrisCreatePayoutResponse is POST /payouts response body
type IrisCreatePayoutResponse struct {
	Payouts []IrisPayoutResponseItem `json:"payouts"`
}

// PayoutRequest is the legacy alias kept for gateway adapter compatibility.
// New code should build IrisCreatePayoutRequest directly.
type PayoutRequest = IrisPayoutItem

// PayoutResponse wraps a single Iris payout result for gateway adapter use.
type PayoutResponse struct {
	// Status — Iris values: "queued", "processed", "completed", "failed" (documented, runtime-unconfirmed)
	Status     string `json:"status"`
	ID         string `json:"id"`
	ExternalID string `json:"external_id"`
	// Amount is a string (Iris format)
	Amount          string `json:"amount"`
	BeneficiaryBank string `json:"beneficiary_bank"`
	ReferenceNo     string `json:"reference_no,omitempty"`
	FailedReason    string `json:"failed_reason,omitempty"`
	Notes           string `json:"notes,omitempty"`
	CreatedAt       string `json:"created_at,omitempty"`
	// ErrorMessages preserved for error classification
	ErrorMessages []string `json:"error_messages,omitempty"`
}

// PayoutStatusResponse is GET /payouts/{reference_no} response.
// PAYOUT-01B: Updated to match actual Midtrans Iris API contract.
type PayoutStatusResponse struct {
	Status             string `json:"status"`
	ExternalID         string `json:"external_id"`
	Amount             string `json:"amount"`
	BeneficiaryName    string `json:"beneficiary_name"`
	BeneficiaryAccount string `json:"beneficiary_account"`
	BeneficiaryBank    string `json:"beneficiary_bank"`
	ReferenceNo        string `json:"reference_no,omitempty"`
	FailedReason       string `json:"failed_reason,omitempty"`
	CreatedAt          string `json:"created_at,omitempty"`
	UpdatedAt          string `json:"updated_at,omitempty"`
	// PAYOUT-01B: error_details is present when status is "failed"
	ErrorDetails *IrisErrorDetail `json:"error_details,omitempty"`
}

// IrisErrorDetail represents structured error information from the Iris API.
// Present when payout status is "failed".
type IrisErrorDetail struct {
	Message string `json:"message"`
	Code    string `json:"code"`
}

// AmbiguousSubmissionError indicates that a payout request may have been
// received by Iris, but its outcome could not be determined. Callers MUST NOT
// retry or refund: the payout may already exist.
type AmbiguousSubmissionError struct {
	Cause error
}

func (e *AmbiguousSubmissionError) Error() string {
	if e == nil || e.Cause == nil {
		return "midtrans Iris payout submission outcome unknown"
	}
	return fmt.Sprintf("midtrans Iris payout submission outcome unknown: %v", e.Cause)
}

func (e *AmbiguousSubmissionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// PayoutRejectedError indicates Iris definitively rejected the request before
// creating a payout. Retrying the same request is pointless; the payout does
// not exist at Iris.
type PayoutRejectedError struct {
	StatusCode int
	Body       string
}

func (e *PayoutRejectedError) Error() string {
	return fmt.Sprintf("midtrans Iris payout rejected: status %d, body: %s", e.StatusCode, e.Body)
}

// AmbiguousApprovalError indicates that an approval request may have been
// applied by Iris, but the response could not be determined. Callers MUST NOT
// refund or retry destructively: the payout may already be approved.
type AmbiguousApprovalError struct {
	Cause error
}

func (e *AmbiguousApprovalError) Error() string {
	if e == nil || e.Cause == nil {
		return "midtrans Iris approval outcome unknown"
	}
	return fmt.Sprintf("midtrans Iris approval outcome unknown: %v", e.Cause)
}

func (e *AmbiguousApprovalError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// PayoutClient is the Midtrans Iris payout client
type PayoutClient struct {
	irisOperatorKey string
	irisApproverKey string
	isProduction    bool
	httpClient      *http.Client
	log             *logger.Logger
	cb              *PayoutCircuitBreaker
	approvalCB      *PayoutCircuitBreaker

	// baseURLOverride optionally replaces the environment-selected Iris base
	// URL. Empty in production; set by sandbox verification harnesses/tests.
	baseURLOverride string
}

// PayoutClientConfig configures the Iris payout client
type PayoutClientConfig struct {
	// IrisOperatorKey is the Midtrans Iris Creator key (creates payouts).
	// Obtained from the Iris dashboard — NOT the same as Mid-server-* Core API key.
	IrisOperatorKey string
	// IrisApproverKey is the Midtrans Iris Approver key (approves/rejects payouts).
	IrisApproverKey string
	IsProduction    bool

	// BaseURL optionally overrides the Iris API base URL (for sandbox
	// verification harnesses/tests). Empty selects sandbox/production.
	BaseURL string
}

// NewPayoutClient creates a Midtrans Iris payout client.
func NewPayoutClient(cfg *PayoutClientConfig, log *logger.Logger) *PayoutClient {
	if cfg == nil {
		cfg = &PayoutClientConfig{}
	}

	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		MaxConnsPerHost:     0,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
		ForceAttemptHTTP2:   true,
	}

	return &PayoutClient{
		irisOperatorKey: cfg.IrisOperatorKey,
		irisApproverKey: cfg.IrisApproverKey,
		isProduction:    cfg.IsProduction,
		baseURLOverride: cfg.BaseURL,
		httpClient: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
		log:        log,
		cb:         newPayoutCircuitBreaker(),
		approvalCB: newPayoutCircuitBreaker(),
	}
}

// SubmitPayout submits a single payout to Midtrans Iris POST /payouts.
// The item is wrapped in the Iris batch envelope automatically.
func (c *PayoutClient) SubmitPayout(ctx context.Context, req *IrisPayoutItem) (*PayoutResponse, error) {
	if c.irisOperatorKey == "" {
		return nil, fmt.Errorf("Midtrans Iris credentials missing: MIDTRANS_IRIS_OPERATOR_KEY not set")
	}

	if !c.cb.allowRequest() {
		c.log.Warn("Midtrans Iris payout circuit breaker is open",
			zap.String("state", c.cb.getState().String()),
		)
		return nil, fmt.Errorf("midtrans Iris payout circuit breaker is %s - service unavailable", c.cb.getState())
	}

	// Iris expects batch format: {"payouts": [...]}
	batchReq := IrisCreatePayoutRequest{Payouts: []IrisPayoutItem{*req}}

	jsonData, err := json.Marshal(batchReq)
	if err != nil {
		return nil, fmt.Errorf("marshal Iris payout request: %w", err)
	}

	c.log.Info("Submitting payout to Midtrans Iris",
		zap.String("external_id", req.ExternalID),
		zap.String("amount", req.Amount),
		zap.String("beneficiary_bank", req.BeneficiaryBank),
		zap.String("beneficiary_account", maskAccountNumber(req.BeneficiaryAccount)),
	)

	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.getPayoutURL(), bytes.NewBuffer(jsonData))
	if err != nil {
		c.cb.onFailure()
		return nil, fmt.Errorf("create Iris payout request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.SetBasicAuth(c.irisOperatorKey, "")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		c.cb.onFailure()
		wrapped := fmt.Errorf("send Iris payout request: %w", err)
		if isRequestDefinitelyNotSent(err) {
			// The connection was never established, so no payout can exist.
			return nil, wrapped
		}
		// The request may have been written before the failure. The outcome is
		// unknown; the caller must not retry or refund.
		return nil, &AmbiguousSubmissionError{Cause: wrapped}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.cb.onFailure()
		return nil, &AmbiguousSubmissionError{
			Cause: fmt.Errorf("read Iris payout response: %w", err),
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.cb.onFailure()
		c.log.Error("Midtrans Iris payout API error",
			zap.Int("status_code", resp.StatusCode),
			zap.String("response", string(body)),
			zap.String("external_id", req.ExternalID),
		)

		switch {
		case resp.StatusCode == http.StatusTooManyRequests:
			// Rate limited: Iris did not process this request. A retry is safe.
			return nil, fmt.Errorf("midtrans Iris payout rate limited: status %d, body: %s", resp.StatusCode, string(body))
		case isDefinitiveRejection(resp.StatusCode):
			return nil, &PayoutRejectedError{StatusCode: resp.StatusCode, Body: string(body)}
		default:
			// 5xx, 408, 409, 400 and any other unexpected status: the request
			// may have created a payout. Fail closed.
			return nil, &AmbiguousSubmissionError{
				Cause: fmt.Errorf("midtrans Iris payout API error: status %d, body: %s", resp.StatusCode, string(body)),
			}
		}
	}

	var batchResp IrisCreatePayoutResponse
	if err := json.Unmarshal(body, &batchResp); err != nil {
		return nil, &AmbiguousSubmissionError{
			Cause: fmt.Errorf("unmarshal Iris payout response: %w", err),
		}
	}

	if len(batchResp.Payouts) == 0 {
		return nil, &AmbiguousSubmissionError{
			Cause: fmt.Errorf("Iris payout response contained no payout items"),
		}
	}

	c.cb.onSuccess()

	item := batchResp.Payouts[0]
	payoutResp := &PayoutResponse{
		Status:          item.Status,
		ExternalID:      item.ExternalID,
		Amount:          item.Amount,
		BeneficiaryBank: item.BeneficiaryBank,
		ReferenceNo:     item.ReferenceNo,
		FailedReason:    item.FailedReason,
		Notes:           item.Notes,
		CreatedAt:       item.CreatedAt,
	}

	c.log.Info("Payout submitted to Midtrans Iris",
		zap.String("external_id", payoutResp.ExternalID),
		zap.String("reference_no", payoutResp.ReferenceNo),
		zap.String("status", payoutResp.Status),
	)

	return payoutResp, nil
}

// IrisApprovePayoutsRequest is POST /payouts/approve body.
type IrisApprovePayoutsRequest struct {
	ReferenceNos []string `json:"reference_nos"`
	OTP          string   `json:"otp,omitempty"`
}

// IrisApprovePayoutsResponse is the Iris approval response.
type IrisApprovePayoutsResponse struct {
	Status string `json:"status"`
}

// ApprovePayouts approves one or more queued payouts using the Iris Approver
// key. The OTP is optional and only required when the Iris account enforces it.
//
// The caller MUST NOT refund a payout when this method returns an error:
// approval failure/ambiguity does not prove that the payout failed.
func (c *PayoutClient) ApprovePayouts(
	ctx context.Context,
	referenceNos []string,
	otp string,
) (*IrisApprovePayoutsResponse, error) {
	if c.irisApproverKey == "" {
		return nil, fmt.Errorf("Midtrans Iris approver credentials missing: MIDTRANS_IRIS_APPROVER_KEY not set")
	}
	if len(referenceNos) == 0 {
		return nil, fmt.Errorf("reference_nos is required")
	}

	if !c.approvalCB.allowRequest() {
		return nil, fmt.Errorf("midtrans Iris approval circuit breaker is %s - approval unavailable", c.approvalCB.getState())
	}

	body, err := json.Marshal(IrisApprovePayoutsRequest{
		ReferenceNos: referenceNos,
		OTP:          otp,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal Iris approval request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.getApproveURL(), bytes.NewBuffer(body))
	if err != nil {
		c.approvalCB.onFailure()
		return nil, fmt.Errorf("create Iris approval request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.SetBasicAuth(c.irisApproverKey, "")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		c.approvalCB.onFailure()
		wrapped := fmt.Errorf("send Iris approval request: %w", err)
		if isRequestDefinitelyNotSent(err) {
			return nil, wrapped
		}
		return nil, &AmbiguousApprovalError{Cause: wrapped}
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		c.approvalCB.onFailure()
		return nil, &AmbiguousApprovalError{
			Cause: fmt.Errorf("read Iris approval response: %w", err),
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.approvalCB.onFailure()
		c.log.Error("Midtrans Iris approval API error",
			zap.Int("status_code", resp.StatusCode),
			zap.Int("reference_count", len(referenceNos)),
		)
		switch {
		case resp.StatusCode == http.StatusTooManyRequests:
			return nil, fmt.Errorf("midtrans Iris approval rate limited: status %d", resp.StatusCode)
		case isDefinitiveRejection(resp.StatusCode):
			return nil, &PayoutRejectedError{StatusCode: resp.StatusCode, Body: string(respBody)}
		default:
			// 5xx/400/408/409: the approval may have been applied.
			return nil, &AmbiguousApprovalError{
				Cause: fmt.Errorf("midtrans Iris approval API error: status %d, body: %s", resp.StatusCode, string(respBody)),
			}
		}
	}

	var approved IrisApprovePayoutsResponse
	if err := json.Unmarshal(respBody, &approved); err != nil {
		return nil, &AmbiguousApprovalError{
			Cause: fmt.Errorf("unmarshal Iris approval response: %w", err),
		}
	}
	if approved.Status != "ok" {
		return nil, &AmbiguousApprovalError{
			Cause: fmt.Errorf("unexpected Iris approval status %q", approved.Status),
		}
	}

	c.approvalCB.onSuccess()
	return &approved, nil
}

// GetPayoutStatus checks payout status via GET /payouts/{reference_no}.
//
// PAYOUT-01B: The Iris API uses reference_no (not external_id) as the path
// parameter. reference_no is the Midtrans-assigned unique identifier returned
// in the payout creation response.
//
// IMPORTANT: Do not call immediately after payout creation — Midtrans docs
// require a 10-minute buffer for status accuracy.
func (c *PayoutClient) GetPayoutStatus(ctx context.Context, referenceNo string) (*PayoutStatusResponse, error) {
	if c.irisOperatorKey == "" {
		return nil, fmt.Errorf("Midtrans Iris credentials missing: MIDTRANS_IRIS_OPERATOR_KEY not set")
	}

	if !c.cb.allowRequest() {
		return nil, fmt.Errorf("midtrans Iris payout circuit breaker is %s - service unavailable", c.cb.getState())
	}

	// Correct endpoint: GET /payouts/{reference_no} (NOT /payouts/{external_id})
	url := fmt.Sprintf("%s/payouts/%s", c.getPayoutStatusURL(), referenceNo)

	c.log.Debug("Checking Iris payout status",
		zap.String("reference_no", referenceNo),
	)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		c.cb.onFailure()
		return nil, fmt.Errorf("create Iris status request: %w", err)
	}

	httpReq.Header.Set("Accept", "application/json")
	httpReq.SetBasicAuth(c.irisOperatorKey, "")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		c.cb.onFailure()
		return nil, fmt.Errorf("send Iris status request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.cb.onFailure()
		return nil, fmt.Errorf("read Iris status response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		c.cb.onFailure()
		return nil, fmt.Errorf("midtrans Iris status API error: status %d, body: %s", resp.StatusCode, string(body))
	}

	var statusResp PayoutStatusResponse
	if err := json.Unmarshal(body, &statusResp); err != nil {
		return nil, fmt.Errorf("unmarshal Iris status response: %w", err)
	}

	c.cb.onSuccess()
	return &statusResp, nil
}

// ============================================================================
// HELPER METHODS
// ============================================================================

// isDefinitiveRejection reports whether an HTTP status proves Iris rejected the
// request without creating a payout.
//
// Deliberately conservative: 400, 408, 409 and unknown 4xx statuses are NOT
// treated as definitive because they can also mean a duplicate/partially
// processed request. Only statuses that unambiguously reject the request are
// listed here.
func isDefinitiveRejection(statusCode int) bool {
	switch statusCode {
	case http.StatusUnauthorized, // 401
		http.StatusForbidden,             // 403
		http.StatusNotFound,              // 404
		http.StatusMethodNotAllowed,      // 405
		http.StatusRequestEntityTooLarge, // 413
		http.StatusUnsupportedMediaType,  // 415
		http.StatusUnprocessableEntity:   // 422
		return true
	default:
		return false
	}
}

// isRequestDefinitelyNotSent reports whether a transport error occurred before
// the HTTP request could be written to the connection.
//
// Only dial and DNS failures qualify. A TLS handshake or read/write failure is
// treated as ambiguous even when it happens early, because a proxy or a
// half-open connection can make "not sent" impossible to prove.
func isRequestDefinitelyNotSent(err error) bool {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}

	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return true
	}

	return false
}

// getPayoutURL returns the payout API URL based on environment.
func (c *PayoutClient) getPayoutURL() string {
	if c.baseURLOverride != "" {
		return strings.TrimRight(c.baseURLOverride, "/") + "/payouts"
	}
	if c.isProduction {
		return productionPayoutURL
	}
	return sandboxPayoutURL
}

// getPayoutStatusURL returns the payout status API base URL based on environment.
func (c *PayoutClient) getPayoutStatusURL() string {
	if c.baseURLOverride != "" {
		return strings.TrimRight(c.baseURLOverride, "/")
	}
	if c.isProduction {
		return productionPayoutStatusURL
	}
	return sandboxPayoutStatusURL
}

// getApproveURL returns the payout approval URL based on environment.
func (c *PayoutClient) getApproveURL() string {
	return strings.TrimRight(c.getPayoutStatusURL(), "/") + "/payouts/approve"
}

// maskAccountNumber masks an account number for logging
func maskAccountNumber(accountNumber string) string {
	if len(accountNumber) <= 4 {
		return "****"
	}
	return accountNumber[:2] + "****" + accountNumber[len(accountNumber)-2:]
}

// ============================================================================
// STATUS MAPPING
// ============================================================================
//
// Iris status values (verified against Midtrans docs, runtime-unconfirmed):
//   "queued"     → PENDING  (submitted, awaiting execution)
//   "processed"  → PENDING  (sent to bank, non-terminal per docs)
//   "completed"  → SUCCESS  (received by beneficiary, terminal)
//   "failed"     → FAILED
//
// PAYOUT-01B: Corrected mapping. "processed" is NOT terminal.
// Reference: https://docs.midtrans.com/reference/get-payout-details
//
// ============================================================================

// IsPending returns true if the payout is queued or processed (non-terminal).
func (r *PayoutResponse) IsPending() bool {
	return CanonicalPayoutStatus(r.Status).IsPending()
}

// IsSuccess returns true only for terminal success (completed/SUCCESS).
func (r *PayoutResponse) IsSuccess() bool {
	return CanonicalPayoutStatus(r.Status).IsSuccess()
}

// IsFailed returns true only for terminal failure (failed/FAILED).
func (r *PayoutResponse) IsFailed() bool {
	return CanonicalPayoutStatus(r.Status).IsFailure()
}

// MapToGatewayStatus maps a raw Iris/callback status to the internal gateway
// response status through the single canonical vocabulary.
//
//   - queued / processed / PENDING → PENDING (non-terminal)
//   - completed / SUCCESS          → SUCCESS (terminal success)
//   - failed / FAILED              → FAILED  (terminal failure)
//   - anything else                → UNKNOWN (no success/failure claim)
//
// Official docs: https://docs.midtrans.com/reference/get-payout-details
func (r *PayoutResponse) MapToGatewayStatus() string {
	switch CanonicalPayoutStatus(r.Status) {
	case PayoutStatusQueued:
		// Created at Iris but not released by an approver yet.
		return "QUEUED"
	case PayoutStatusApproved, PayoutStatusProcessed:
		return "PENDING"
	case PayoutStatusCompleted:
		return "SUCCESS"
	case PayoutStatusFailed, PayoutStatusRejected:
		return "FAILED"
	default:
		return "UNKNOWN"
	}
}

// GetErrorType returns whether the failure is retryable.
// Uses FailedReason field (Iris uses failed_reason, not error_messages).
func (r *PayoutResponse) GetErrorType() string {
	if r.FailedReason != "" && isPermanentError(r.FailedReason) {
		return "PERMANENT"
	}
	for _, msg := range r.ErrorMessages {
		if isPermanentError(msg) {
			return "PERMANENT"
		}
	}
	return "RETRYABLE"
}

// isPermanentError checks if an error message indicates a permanent failure
func isPermanentError(msg string) bool {
	permanentPatterns := []string{
		"invalid account",
		"account not found",
		"account closed",
		"account number",
		"bank code",
		"validation",
		"unauthorized",
	}

	msgLower := toLowerPayout(msg)
	for _, pattern := range permanentPatterns {
		if containsPayout(msgLower, pattern) {
			return true
		}
	}
	return false
}

func toLowerPayout(s string) string {
	result := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			result[i] = c + 32
		} else {
			result[i] = c
		}
	}
	return string(result)
}

func containsPayout(s, substr string) bool {
	return len(s) >= len(substr) && indexOfSubstringPayout(s, substr) >= 0
}

func indexOfSubstringPayout(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		match := true
		for j := 0; j < len(substr); j++ {
			if s[i+j] != substr[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// ============================================================================
// BANK CODE MAPPING
// ============================================================================

// MidtransBankCodes maps internal bank codes to Iris beneficiary_bank values.
// Bank code strings are the same in Iris; only the field name changed (bank_code → beneficiary_bank).
var MidtransBankCodes = map[string]string{
	// Bank codes - must match Midtrans expected values
	"bca":      "bca",
	"mandiri":  "mandiri",
	"bri":      "bri",
	"bni":      "bni",
	"cimb":     "cimb",
	"permata":  "permata",
	"danamon":  "danamon",
	"muamalat": "muamalat",
	"syariah":  "bsi",
	"bsi":      "bsi",
	"jago":     "jago",
	"ocbc":     "ocbc",
	"btn":      "btn",
}

// NormalizeBankCode normalizes a bank code to Midtrans format
func NormalizeBankCode(bankCode string) string {
	normalized := toLowerPayout(bankCode)
	if code, ok := MidtransBankCodes[normalized]; ok {
		return code
	}
	return normalized
}

// IsValidBankCode checks if a bank code is supported by Midtrans
func IsValidBankCode(bankCode string) bool {
	normalized := NormalizeBankCode(bankCode)
	_, ok := MidtransBankCodes[normalized]
	return ok
}

// GetSupportedBankCodes returns a list of supported bank codes
func GetSupportedBankCodes() []string {
	codes := make([]string, 0, len(MidtransBankCodes))
	for code := range MidtransBankCodes {
		codes = append(codes, code)
	}
	return codes
}
