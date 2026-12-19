// Package http provides HTTP handlers for admin payout operations.
package http

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/finance/application"
	withdrawrepo "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/internal/finance/worker"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/masking"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// WhitelistAuditRow is the read-only DTO returned by the whitelist audit endpoint.
type WhitelistAuditRow struct {
	ID        uuid.UUID  `json:"id"`
	SellerID  *uuid.UUID `json:"seller_id,omitempty"`
	Action    string     `json:"action"`
	ActorID   string     `json:"actor_id"`
	Reason    string     `json:"reason"`
	Source    string     `json:"source"`
	CreatedAt string     `json:"created_at"`
}

// AdminPayoutHandler handles HTTP requests for admin payout operations.
//
// This handler provides endpoints for:
// - Listing pending/approved/failed withdrawals
// - Viewing withdrawal details
// - Approving withdrawals (PROCESSING -> SUBMITTED)
// - Rejecting withdrawals (PROCESSING/REQUESTED -> FAILED)
// - Manual completion for exceptional cases
//
// All endpoints require admin role authentication and are audit logged.
type AdminPayoutHandler struct {
	withdrawService    *application.WithdrawService
	withdrawRepo       *withdrawrepo.WithdrawRepository
	whitelistAuditRepo withdrawrepo.WhitelistAuditRepository // nil when not wired
	db                 *db.DB
	adminAuditLogger   audit.Port
	log                *zap.Logger
	// payoutApprover optionally implements the provider approval step (Iris).
	// nil means provider approval is unavailable for the active gateway.
	payoutApprover worker.PayoutApprover
	// submissionResolver optionally performs provider-verified resolution of a
	// SUBMISSION_UNCERTAIN payout (query the provider, apply canonical
	// transition). nil means provider verification is unavailable.
	submissionResolver SubmissionResolver
}

// SubmissionResolver performs provider-verified resolution of a withdrawal
// whose submission outcome was previously unknown. It is implemented by the
// worker reconciliation service, which owns the trusted provider status query
// and the canonical transition path.
type SubmissionResolver interface {
	ResolveUncertainSubmission(ctx context.Context, withdrawal *withdrawrepo.Withdrawal) (*worker.SubmissionResolutionResult, error)
}

// SetPayoutApprover wires the provider approval capability. It is optional;
// when nil the approve-iris endpoint returns 503.
func (h *AdminPayoutHandler) SetPayoutApprover(approver worker.PayoutApprover) {
	h.payoutApprover = approver
}

// SetSubmissionResolver wires the provider-verified resolution capability. It
// is optional; when nil the verify-provider recovery action returns 503.
func (h *AdminPayoutHandler) SetSubmissionResolver(resolver SubmissionResolver) {
	h.submissionResolver = resolver
}

// NewAdminPayoutHandler creates a new admin payout handler.
// whitelistAuditRepo may be nil; the whitelist audit endpoint will return 503
// rather than panicking when it is not wired.
func NewAdminPayoutHandler(
	withdrawService *application.WithdrawService,
	database *db.DB,
	adminAuditLogger audit.Port,
	log *zap.Logger,
	whitelistAuditRepo withdrawrepo.WhitelistAuditRepository,
) *AdminPayoutHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &AdminPayoutHandler{
		withdrawService:    withdrawService,
		withdrawRepo:       withdrawrepo.NewWithdrawRepository(),
		whitelistAuditRepo: whitelistAuditRepo,
		db:                 database,
		adminAuditLogger:   adminAuditLogger,
		log:                log,
	}
}

// ============================================================================
// REQUEST/RESPONSE DTOs
// ============================================================================

// ApproveWithdrawalRequest represents the request body for approving a withdrawal.
type ApproveWithdrawalRequest struct {
	// Notes is optional admin notes about the approval
	Notes string `json:"notes"`
}

// ApproveIrisPayoutRequest is the explicit provider-approval request.
// OTP is optional and only required when the Iris account enforces it.
type ApproveIrisPayoutRequest struct {
	OTP string `json:"otp"`
}

// RecoverWithdrawalRequest is the explicit operator recovery command for a
// withdrawal whose automated lifecycle cannot advance (ambiguous submission or
// retry-exhausted failure).
//
//	action:
//	  "refund"           — restore the committed reservation to the seller and
//	                       mark the withdrawal FAILED. Only valid for a
//	                       FAILED_RETRYABLE payout (a definitive gateway
//	                       rejection). An ambiguous SUBMISSION_UNCERTAIN payout
//	                       must be resolved with "verify_provider" instead.
//	  "retry"            — requeue a FAILED_RETRYABLE payout for submission.
//	  "attach_reference" — record a provider reference_no on a
//	                       SUBMISSION_UNCERTAIN payout without changing status.
//	  "verify_provider"  — query the provider for a SUBMISSION_UNCERTAIN payout
//	                       and apply the canonical transition matching the
//	                       observed status (refund on failure, advance on
//	                       success/active). Refuses when the provider cannot be
//	                       queried or returns an unrecognized status.
type RecoverWithdrawalRequest struct {
	Action string `json:"action" binding:"required,oneof=refund retry attach_reference verify_provider"`
	Reason string `json:"reason" binding:"required,min=5,max=500"`
	// ProviderReferenceNo is required for action=attach_reference.
	ProviderReferenceNo string `json:"provider_reference_no"`
}

// RejectWithdrawalRequest represents the request body for rejecting a withdrawal.
type RejectWithdrawalRequest struct {
	// Reason is required - why the withdrawal is being rejected
	Reason string `json:"reason" binding:"required,min=1,max=500"`
}

// MarkWithdrawalProcessedRequest allows an optional manual payout reference.
type MarkWithdrawalProcessedRequest struct {
	ReferenceCode string `json:"reference_code"`
}

// WithdrawalDetail represents a withdrawal with full details for admin view.
type WithdrawalDetail struct {
	ID                    uuid.UUID `json:"id"`
	SellerID              uuid.UUID `json:"seller_id"`
	Amount                int64     `json:"amount"`             // Requested withdrawal amount (reserved from seller payable)
	FeeAmount             int64     `json:"fee_amount"`         // Flat withdrawal fee (PASS_18H: deducted from Amount, not added on top)
	NetPayoutAmount       int64     `json:"net_payout_amount"`  // Amount - FeeAmount — what actually reaches the seller's bank
	TotalDebitAmount      int64     `json:"total_debit_amount"` // Equal to Amount — the full reservation debited from seller payable
	Status                string    `json:"status"`
	BankNameSnapshot      string    `json:"bank_name_snapshot"`
	BankCodeSnapshot      string    `json:"bank_code_snapshot"`
	AccountNumberSnapshot string    `json:"account_number_snapshot"`
	AccountHolderSnapshot string    `json:"account_holder_snapshot"`
	ExternalReferenceID   string    `json:"external_reference_id,omitempty"`
	GatewayReferenceID    string    `json:"gateway_reference_id,omitempty"`
	// GatewayReferenceNo is the provider-assigned reference_no (Midtrans Iris).
	// Present when the provider returned one; used to verify ambiguous
	// submissions (SUBMISSION_UNCERTAIN) directly at the provider.
	GatewayReferenceNo string  `json:"gateway_reference_no,omitempty"`
	RetryCount         int     `json:"retry_count"`
	FailureReason      string  `json:"failure_reason,omitempty"`
	CreatedAt          string  `json:"created_at"`
	UpdatedAt          string  `json:"updated_at"`
	SubmittedAt        *string `json:"submitted_at,omitempty"`
	SettledAt          *string `json:"settled_at,omitempty"`

	// Seller info (denormalized for admin view)
	SellerEmail *string `json:"seller_email,omitempty"`
	// SellerUsername is the seller's personal username
	// (user_profiles.username — never the store name).
	SellerUsername *string `json:"seller_username,omitempty"`
	// SellerFarmName is the seller's store name (seller_profiles.store_name).
	SellerFarmName *string `json:"seller_farm_name,omitempty"`
	// SellerAvatar is the seller's personal avatar
	// (user_profiles.avatar_url), resolved to a browser-ready URL through
	// the mediaresolve authority. Omitted when empty or unresolvable — a
	// raw storage key is never leaked. Never a store image.
	SellerAvatar *string `json:"seller_avatar,omitempty"`
}

// WithdrawalListResponse represents a paginated list of withdrawals.
type WithdrawalListResponse struct {
	Withdrawals []WithdrawalDetail `json:"withdrawals"`
	Page        int                `json:"page"`
	PerPage     int                `json:"per_page"`
	Total       int64              `json:"total"`
	TotalPages  int                `json:"total_pages"`
}

// ============================================================================
// LIST WITHDRAWALS
// ============================================================================

// ListWithdrawals handles GET /api/v1/admin/payouts/withdrawals
//
// Returns a paginated list of withdrawals with optional filtering.
//
// Query parameters:
//   - page: page number (default: 1)
//   - page_size: items per page (default: 20, max: 100)
//   - status: filter by status (REQUESTED, PROCESSING, SUBMITTED, SETTLING, SETTLED, COMPLETED, FAILED, FAILED_RETRYABLE, FAILED_FINAL, PILOT_BLOCKED)
//   - seller_id: filter by seller ID
//   - sort_by: field to sort by (default: created_at)
//   - sort_order: "asc" or "desc" (default: "desc")
//   - stuck: "true" to return only SUBMITTED/SETTLING payouts older than 30 minutes (read-only, no auto-fix)
func (h *AdminPayoutHandler) ListWithdrawals(c *gin.Context) {
	ctx := c.Request.Context()

	// Get admin ID from context for audit logging
	actorID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	// stuck=true path: returns AWAITING_APPROVAL/SUBMITTED/SETTLING/
	// SUBMISSION_UNCERTAIN payouts older than threshold, no pagination.
	if c.Query("stuck") == "true" {
		h.listStuckWithdrawals(c, actorID)
		return
	}

	// Parse query parameters
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	statusStr := c.Query("status")
	sellerIDStr := c.Query("seller_id")
	sortBy := c.DefaultQuery("sort_by", "created_at")
	sortOrder := c.DefaultQuery("sort_order", "desc")

	// Validate pagination
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	// Parse seller ID if provided
	var sellerID *uuid.UUID
	if sellerIDStr != "" {
		if id, err := uuid.Parse(sellerIDStr); err == nil {
			sellerID = &id
		}
	}

	// Parse status filter
	var status *string
	if statusStr != "" {
		status = &statusStr
	}

	// Build filters
	filters := withdrawrepo.WithdrawalListFilters{
		Status:   status,
		SellerID: sellerID,
		SortBy:   sortBy,
		SortDesc: sortOrder == "desc",
		Page:     page,
		PageSize: pageSize,
	}

	// Query withdrawals
	var withdrawals []*withdrawrepo.Withdrawal
	var total int64
	var err error

	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		withdrawals, err = h.withdrawRepo.ListWithFilters(ctx, tx, filters)
		if err != nil {
			return err
		}
		total, err = h.withdrawRepo.CountWithFilters(ctx, tx, filters)
		return err
	})

	if err != nil {
		h.log.Error("Failed to list withdrawals", zap.Error(err))
		response.InternalServerError(c, "Failed to fetch withdrawals")
		return
	}

	// Convert to response DTOs
	items := make([]WithdrawalDetail, len(withdrawals))
	for i, w := range withdrawals {
		items[i] = h.withdrawalToDetail(w)
	}

	// Log admin action
	if err := h.adminAuditLogger.Record(ctx, audit.AdminEntry(actorID, "admin_withdrawals_listed", "withdrawal_list", uuid.Nil, map[string]interface{}{
		"page":      page,
		"page_size": pageSize,
		"total":     total,
		"status":    status,
	})); err != nil {
		response.InternalServerError(c, "Failed to record audit")
		return
	}

	response.SuccessWithMeta(c, gin.H{
		"withdrawals": items,
	}, &response.Meta{
		Page:       page,
		PerPage:    pageSize,
		Total:      int(total),
		TotalPages: int((total + int64(pageSize) - 1) / int64(pageSize)),
	})
}

// listStuckWithdrawals handles the stuck=true branch of ListWithdrawals.
// Returns AWAITING_APPROVAL/SUBMITTED/SETTLING/SUBMISSION_UNCERTAIN payouts
// older than 30 minutes. Read-only; no auto-fix and no retry/refund is
// performed here.
func (h *AdminPayoutHandler) listStuckWithdrawals(c *gin.Context, actorID uuid.UUID) {
	reqCtx := c.Request.Context()
	const stuckThreshold = 30 * time.Minute
	cutoff := time.Now().Add(-stuckThreshold)

	var stuck []*withdrawrepo.Withdrawal
	err := h.db.WithTx(reqCtx, func(tx db.Tx) error {
		var e error
		stuck, e = h.withdrawRepo.GetStuckPayouts(reqCtx, tx, cutoff, 200)
		return e
	})
	if err != nil {
		h.log.Error("Failed to query stuck withdrawals", zap.Error(err))
		response.InternalServerError(c, "Failed to fetch stuck withdrawals")
		return
	}

	items := make([]WithdrawalDetail, len(stuck))
	for i, w := range stuck {
		items[i] = h.withdrawalToDetail(w)
	}

	if err := h.adminAuditLogger.Record(reqCtx, audit.AdminEntry(actorID, "admin_stuck_withdrawals_listed", "withdrawal_list", uuid.Nil, map[string]interface{}{
		"stuck_threshold_minutes": int(stuckThreshold.Minutes()),
		"count":                   len(stuck),
	})); err != nil {
		response.InternalServerError(c, "Failed to record audit")
		return
	}

	response.Success(c, gin.H{
		"withdrawals":             items,
		"stuck_threshold_minutes": int(stuckThreshold.Minutes()),
		"count":                   len(stuck),
		"note":                    "read-only visibility — no auto-fix applied; AWAITING_APPROVAL means Iris created the payout but no approver has released it; SUBMISSION_UNCERTAIN means the provider outcome was never determined and must be verified before retry or refund",
	})
}

// ============================================================================
// WITHDRAWAL DETAILS
// ============================================================================

// GetWithdrawalDetails handles GET /api/v1/admin/payouts/withdrawals/:id
//
// Returns detailed information about a specific withdrawal.
func (h *AdminPayoutHandler) GetWithdrawalDetails(c *gin.Context) {
	ctx := c.Request.Context()

	// Get admin ID from context
	actorID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	// Parse withdrawal ID
	withdrawalID, err := middleware.GetUUIDParam(c, "id")
	if err != nil {
		response.BadRequest(c, "Invalid withdrawal ID")
		return
	}

	// Get withdrawal
	var withdrawal *withdrawrepo.Withdrawal
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		withdrawal, err = h.withdrawRepo.GetByID(ctx, tx, withdrawalID)
		return err
	})

	if err != nil {
		h.log.Error("Failed to get withdrawal", zap.Error(err))
		response.InternalServerError(c, "Failed to fetch withdrawal")
		return
	}

	if withdrawal == nil {
		response.NotFound(c, "Withdrawal not found")
		return
	}

	// Log admin action
	if err := h.adminAuditLogger.Record(ctx, audit.AdminEntry(actorID, "admin_withdrawal_viewed", "withdrawal", withdrawalID, map[string]interface{}{
		"status":    withdrawal.Status,
		"amount":    withdrawal.Amount,
		"seller_id": withdrawal.SellerID,
	})); err != nil {
		response.InternalServerError(c, "Failed to record audit")
		return
	}

	detail := h.withdrawalToDetail(withdrawal)

	response.Success(c, gin.H{
		"withdrawal": detail,
	})
}

// ============================================================================
// APPROVE WITHDRAWAL
// ============================================================================

// ApproveWithdrawal handles POST /api/v1/admin/payouts/withdrawals/:id/approve
//
// Approves a withdrawal request, transitioning it from pending to approved
// in the canonical finance flow. The payout worker remains dormant;
// approved means the reserved amount has been committed for manual payout.
//
// SLICE 3: MIGRATED to capability-based auth with finance.withdraw.review
// This action is audit logged.
func (h *AdminPayoutHandler) ApproveWithdrawal(c *gin.Context) {
	ctx := c.Request.Context()

	// SLICE 3: Handler-level defense - check capability explicitly
	// This provides defense-in-depth even if middleware is bypassed
	actor := middleware.GetActorFromContext(c)
	if actor == nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	if !actor.HasCapability("finance.withdraw.review") {
		response.Forbidden(c, "Insufficient permissions: finance.withdraw.review required")
		return
	}

	// Get admin ID from context
	actorID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	// Parse withdrawal ID
	withdrawalID, err := middleware.GetUUIDParam(c, "id")
	if err != nil {
		response.BadRequest(c, "Invalid withdrawal ID")
		return
	}

	// Parse request body (notes are optional)
	var req ApproveWithdrawalRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// Allow empty body for approval
		req = ApproveWithdrawalRequest{Notes: ""}
	}

	withdrawal, err := h.withdrawService.GetWithdrawal(ctx, withdrawalID)
	if err != nil || withdrawal == nil {
		response.NotFound(c, "Withdrawal not found")
		return
	}
	statusBefore := withdrawal.Status

	if err := h.withdrawService.ApproveWithdraw(ctx, actorID, withdrawalID); err != nil {
		var bankBlocked *application.ErrWithdrawalBankAccountNotApproved
		if errors.As(err, &bankBlocked) {
			response.Conflict(c, "Withdrawal cannot be approved: linked bank account is not approved for payout")
			return
		}
		if strings.Contains(err.Error(), "cannot approve") {
			h.log.Warn("Invalid status for approval",
				zap.String("withdrawal_id", withdrawalID.String()),
				zap.String("status", string(withdrawal.Status)),
			)
			response.BadRequest(c, "Cannot approve withdrawal in current status: "+string(withdrawal.Status))
			return
		}
		h.log.Error("Failed to approve withdrawal", zap.Error(err))
		response.InternalServerError(c, "Failed to approve withdrawal")
		return
	}

	// Log admin action (non-transactional; service logs atomically within tx)
	if err := h.adminAuditLogger.Record(ctx, audit.AdminEntry(actorID, "admin_withdrawal_approved", "withdrawal", withdrawalID, map[string]interface{}{
		"amount":        withdrawal.Amount,
		"seller_id":     withdrawal.SellerID.String(),
		"admin_notes":   req.Notes,
		"status_before": statusBefore,
		"status_after":  withdrawrepo.WithdrawalStatusProcessing,
	})); err != nil {
		response.InternalServerError(c, "Failed to record audit")
		return
	}

	response.Success(c, gin.H{
		"message":       "Withdrawal approved and payout committed for manual execution",
		"withdrawal_id": withdrawalID.String(),
		"status":        string(withdrawrepo.WithdrawalStatusProcessing),
	})
}

// ============================================================================
// APPROVE IRIS PAYOUT (PROVIDER APPROVAL)
// ============================================================================

// ApproveIrisPayout handles POST /api/v1/admin/payouts/withdrawals/:id/approve-iris
//
// This is an EXPLICIT provider approval action: it calls Iris
// POST /payouts/approve with the Approver key and the withdrawal's reference_no.
// OTP is optional and supplied by the operator when the Iris account requires
// it. A failed or ambiguous approval response NEVER refunds the payout; the
// withdrawal stays AWAITING_APPROVAL until an authoritative notification or a
// later successful approval.
func (h *AdminPayoutHandler) ApproveIrisPayout(c *gin.Context) {
	ctx := c.Request.Context()

	actor := middleware.GetActorFromContext(c)
	if actor == nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	if !actor.HasCapability("finance.withdraw.review") {
		response.Forbidden(c, "Insufficient permissions: finance.withdraw.review required")
		return
	}

	actorID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	withdrawalID, err := middleware.GetUUIDParam(c, "id")
	if err != nil {
		response.BadRequest(c, "Invalid withdrawal ID")
		return
	}

	var req ApproveIrisPayoutRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		response.BadRequest(c, "Invalid request body")
		return
	}

	if h.payoutApprover == nil {
		response.Error(c, 503, "IRIS_APPROVAL_NOT_CONFIGURED",
			"Provider approval is not available for the active payout gateway")
		return
	}

	var w *withdrawrepo.Withdrawal
	if err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var e error
		w, e = h.withdrawRepo.GetByID(ctx, tx, withdrawalID)
		return e
	}); err != nil || w == nil {
		response.NotFound(c, "Withdrawal not found")
		return
	}

	if w.Status != withdrawrepo.WithdrawalStatusAwaitingApproval {
		response.Conflict(c, "Withdrawal is not awaiting provider approval (status="+string(w.Status)+")")
		return
	}
	if w.GatewayReferenceNo == "" {
		response.Conflict(c, "Withdrawal has no provider reference_no")
		return
	}

	if err := h.payoutApprover.ApprovePayout(ctx, []string{w.GatewayReferenceNo}, req.OTP); err != nil {
		// Do NOT refund and do NOT change status on approval failure/ambiguity.
		h.log.Warn("Iris payout approval not confirmed",
			zap.String("withdrawal_id", withdrawalID.String()),
			zap.String("reference_no", w.GatewayReferenceNo),
			zap.Error(err),
		)
		response.Error(c, 502, "IRIS_APPROVAL_FAILED",
			"Iris approval was not confirmed; withdrawal remains AWAITING_APPROVAL. Verify at the provider before retrying.")
		return
	}

	var rows int64
	if err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var e error
		rows, e = h.withdrawRepo.UpdateStatusWithCheck(
			ctx, tx, withdrawalID,
			withdrawrepo.WithdrawalStatusAwaitingApproval,
			withdrawrepo.WithdrawalStatusSubmitted,
		)
		if e != nil {
			return e
		}
		if rows == 0 {
			return nil
		}
		return h.adminAuditLogger.RecordTx(ctx, tx, audit.AdminEntry(actorID, audit.ActionWithdrawApproved, audit.TargetTypeWithdrawal, withdrawalID, map[string]interface{}{
			"provider":     "midtrans_iris",
			"reference_no": w.GatewayReferenceNo,
			"source":       "explicit_provider_approval",
		}))
	}); err != nil {
		h.log.Error("Failed to persist Iris approval state", zap.Error(err))
		response.InternalServerError(c, "Provider approved but local status update failed; verify the payout state")
		return
	}

	response.Success(c, gin.H{
		"message":          "Iris payout approval accepted",
		"withdrawal_id":    withdrawalID.String(),
		"reference_no":     w.GatewayReferenceNo,
		"status":           string(withdrawrepo.WithdrawalStatusSubmitted),
		"already_advanced": rows == 0,
	})
}

// ============================================================================
// RECOVER WITHDRAWAL (OPERATOR RESOLUTION)
// ============================================================================

// RecoverWithdrawal handles POST /api/v1/admin/payouts/withdrawals/:id/recover
//
// This is the explicit operator path for withdrawals the automated lifecycle
// can no longer advance: an ambiguous submission (SUBMISSION_UNCERTAIN) or a
// failure that exhausted the retry budget (FAILED_RETRYABLE).
//
// For a SUBMISSION_UNCERTAIN payout the action MUST be "verify_provider": the
// provider is queried through the trusted status path and the matching
// canonical transition is applied. A blind refund of an ambiguous submission is
// no longer permitted — it could pay the seller twice. The remaining actions
// (refund / retry / attach_reference) are delegated to WithdrawService, which
// runs the status guard and any ledger movement atomically under a row lock and
// writes an audit record.
func (h *AdminPayoutHandler) RecoverWithdrawal(c *gin.Context) {
	ctx := c.Request.Context()

	actor := middleware.GetActorFromContext(c)
	if actor == nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	if !actor.HasCapability("finance.withdraw.review") {
		response.Forbidden(c, "Insufficient permissions: finance.withdraw.review required")
		return
	}

	actorID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	withdrawalID, err := middleware.GetUUIDParam(c, "id")
	if err != nil {
		response.BadRequest(c, "Invalid withdrawal ID")
		return
	}

	var req RecoverWithdrawalRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	if req.Action == "verify_provider" {
		h.resolveUncertainAtProvider(c, actorID, withdrawalID, req.Reason)
		return
	}

	result, err := h.withdrawService.RecoverWithdrawal(ctx, actorID, application.RecoverWithdrawalInput{
		WithdrawalID:        withdrawalID,
		Action:              application.WithdrawalRecoveryAction(req.Action),
		Reason:              req.Reason,
		ProviderReferenceNo: req.ProviderReferenceNo,
	})
	if err != nil {
		switch {
		case errors.Is(err, application.ErrRecoveryNotAllowed):
			h.log.Warn("Recovery action rejected for current state",
				zap.String("withdrawal_id", withdrawalID.String()),
				zap.String("action", req.Action),
				zap.Error(err),
			)
			response.Conflict(c, err.Error())
		case errors.Is(err, application.ErrRecoveryInvalidAction),
			errors.Is(err, application.ErrRecoveryReasonRequired),
			errors.Is(err, application.ErrRecoveryProviderReferenceRequired):
			response.BadRequest(c, err.Error())
		default:
			h.log.Error("Failed to recover withdrawal", zap.Error(err),
				zap.String("withdrawal_id", withdrawalID.String()),
			)
			response.InternalServerError(c, "Failed to apply withdrawal recovery")
		}
		return
	}

	// Non-transactional admin audit mirror (the authoritative audit record is
	// written atomically inside RecoverWithdrawal).
	if err := h.adminAuditLogger.Record(ctx, audit.AdminEntry(actorID, "admin_withdrawal_recovered", "withdrawal", withdrawalID, map[string]interface{}{
		"action":        result.Action,
		"from_status":   result.FromStatus,
		"to_status":     result.ToStatus,
		"ledger_posted": result.LedgerPosted,
	})); err != nil {
		response.InternalServerError(c, "Failed to record audit")
		return
	}

	response.Success(c, gin.H{
		"message":       "Withdrawal recovery applied",
		"withdrawal_id": result.WithdrawalID.String(),
		"action":        result.Action,
		"from_status":   result.FromStatus,
		"to_status":     result.ToStatus,
		"ledger_posted": result.LedgerPosted,
	})
}

// resolveUncertainAtProvider handles the verify_provider recovery action: it
// queries the provider for the definitive status of a SUBMISSION_UNCERTAIN
// payout and applies the matching canonical transition (through the worker
// reconciliation service). It NEVER posts a payout.
//
// Outcomes:
//   - provider failed/rejected → canonical refund transition applied, 200.
//   - provider active/success   → canonical transition applied, 200.
//   - provider unknown/empty    → no transition, 409 (manual review).
//   - query error               → no transition, 502.
//   - missing reference_no      → no transition, 409 (attach reference first).
func (h *AdminPayoutHandler) resolveUncertainAtProvider(
	c *gin.Context,
	actorID uuid.UUID,
	withdrawalID uuid.UUID,
	reason string,
) {
	ctx := c.Request.Context()

	if h.submissionResolver == nil {
		response.Error(c, 503, "PROVIDER_VERIFICATION_NOT_CONFIGURED",
			"Provider status verification is not available for the active payout gateway")
		return
	}

	var w *withdrawrepo.Withdrawal
	if err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var e error
		w, e = h.withdrawRepo.GetByID(ctx, tx, withdrawalID)
		return e
	}); err != nil || w == nil {
		response.NotFound(c, "Withdrawal not found")
		return
	}

	if w.Status != withdrawrepo.WithdrawalStatusSubmissionUncertain {
		response.Conflict(c, "Provider verification is only available for SUBMISSION_UNCERTAIN withdrawals (status="+string(w.Status)+")")
		return
	}
	if strings.TrimSpace(w.GatewayReferenceNo) == "" {
		response.Conflict(c, "Withdrawal has no provider reference_no; attach the provider reference before verifying")
		return
	}

	result, err := h.submissionResolver.ResolveUncertainSubmission(ctx, w)
	if err != nil {
		if errors.Is(err, worker.ErrSubmissionResolutionMissingReference) {
			response.Conflict(c, err.Error())
			return
		}
		h.log.Error("Provider-verified submission resolution failed",
			zap.String("withdrawal_id", withdrawalID.String()),
			zap.Error(err),
		)
		response.Error(c, 502, "PROVIDER_VERIFICATION_FAILED",
			"Provider status could not be verified; the withdrawal remains non-final. Retry once the provider is reachable.")
		return
	}

	if err := h.adminAuditLogger.Record(ctx, audit.AdminEntry(actorID, "admin_withdrawal_provider_verified", "withdrawal", withdrawalID, map[string]interface{}{
		"reason":          reason,
		"resolution":      result.Resolution,
		"provider_status": result.ProviderStatus,
		"local_status":    result.LocalStatus,
	})); err != nil {
		response.InternalServerError(c, "Failed to record audit")
		return
	}

	if result.Resolution == worker.SubmissionResolutionUnknown {
		response.Conflict(c, "Provider returned an unrecognized or empty status ("+result.ProviderStatus+"); no transition applied — manual review required")
		return
	}

	response.Success(c, gin.H{
		"message":         "Provider status verified; withdrawal resolved via canonical transition",
		"withdrawal_id":   withdrawalID.String(),
		"resolution":      result.Resolution,
		"provider_status": result.ProviderStatus,
		"status":          result.LocalStatus,
	})
}

// ============================================================================
// REJECT WITHDRAWAL
// ============================================================================

// RejectWithdrawal handles POST /api/v1/admin/payouts/withdrawals/:id/reject
//
// Rejects a withdrawal request, returning funds to the seller's payable
// account. Works for both pending reservations and approved-but-not-completed
// manual payouts.
//
// SLICE 3: MIGRATED to capability-based auth with finance.withdraw.review
// This action is audit logged and requires a reason.
func (h *AdminPayoutHandler) RejectWithdrawal(c *gin.Context) {
	ctx := c.Request.Context()

	// SLICE 3: Handler-level defense - check capability explicitly
	// This provides defense-in-depth even if middleware is bypassed
	actor := middleware.GetActorFromContext(c)
	if actor == nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	if !actor.HasCapability("finance.withdraw.review") {
		response.Forbidden(c, "Insufficient permissions: finance.withdraw.review required")
		return
	}

	// Get admin ID from context
	actorID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	// Parse withdrawal ID
	withdrawalID, err := middleware.GetUUIDParam(c, "id")
	if err != nil {
		response.BadRequest(c, "Invalid withdrawal ID")
		return
	}

	// Parse request body
	var req RejectWithdrawalRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	withdrawal, err := h.withdrawService.GetWithdrawal(ctx, withdrawalID)
	if err != nil || withdrawal == nil {
		response.NotFound(c, "Withdrawal not found")
		return
	}
	statusBefore := withdrawal.Status

	if err := h.withdrawService.RejectWithdraw(ctx, actorID, withdrawalID); err != nil {
		if strings.Contains(err.Error(), "cannot reject") {
			h.log.Warn("Invalid status for rejection",
				zap.String("withdrawal_id", withdrawalID.String()),
				zap.String("status", string(withdrawal.Status)),
			)
			response.BadRequest(c, "Cannot reject withdrawal in current status: "+string(withdrawal.Status))
			return
		}
		h.log.Error("Failed to reject withdrawal", zap.Error(err))
		response.InternalServerError(c, "Failed to reject withdrawal")
		return
	}

	// Log admin action
	if err := h.adminAuditLogger.Record(ctx, audit.AdminEntry(actorID, "admin_withdrawal_rejected", "withdrawal", withdrawalID, map[string]interface{}{
		"amount":        withdrawal.Amount,
		"seller_id":     withdrawal.SellerID.String(),
		"reason":        req.Reason,
		"status_before": statusBefore,
		"status_after":  withdrawrepo.WithdrawalStatusFailed,
	})); err != nil {
		response.InternalServerError(c, "Failed to record audit")
		return
	}

	response.Success(c, gin.H{
		"message":       "Withdrawal rejected and funds returned to seller",
		"withdrawal_id": withdrawalID.String(),
		"status":        string(withdrawrepo.WithdrawalStatusFailed),
	})
}

// ============================================================================
// MARK WITHDRAWAL AS PROCESSED (MANUAL COMPLETION)
// ============================================================================

// MarkWithdrawalProcessed handles POST /api/v1/admin/payouts/withdrawals/:id/mark-processed
//
// Marks a withdrawal as processed after manual bank transfer.
//
// CRITICAL: This endpoint is for MANUAL COMPLETION ONLY, used when:
// 1. External bank transfer was done manually (outside the payment gateway)
// 2. Exceptional recovery requiring admin intervention
//
// SLICE 3: MIGRATED to capability-based auth with finance.withdraw.review
// This action is audit logged.
func (h *AdminPayoutHandler) MarkWithdrawalProcessed(c *gin.Context) {
	ctx := c.Request.Context()

	// SLICE 3: Handler-level defense - check capability explicitly
	actor := middleware.GetActorFromContext(c)
	if actor == nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	if !actor.HasCapability("finance.withdraw.review") {
		response.Forbidden(c, "Insufficient permissions: finance.withdraw.review required")
		return
	}

	// Get admin ID from context
	actorID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	// Parse withdrawal ID
	withdrawalID, err := middleware.GetUUIDParam(c, "id")
	if err != nil {
		response.BadRequest(c, "Invalid withdrawal ID")
		return
	}

	withdrawal, err := h.withdrawService.GetWithdrawal(ctx, withdrawalID)
	if err != nil || withdrawal == nil {
		response.NotFound(c, "Withdrawal not found")
		return
	}

	var req MarkWithdrawalProcessedRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		req = MarkWithdrawalProcessedRequest{}
	}

	if err := h.withdrawService.MarkProcessed(ctx, actorID, withdrawalID); err != nil {
		if strings.Contains(err.Error(), "cannot process") || strings.Contains(err.Error(), "cannot manually complete") {
			h.log.Warn("Invalid status for manual completion",
				zap.String("withdrawal_id", withdrawalID.String()),
				zap.String("status", string(withdrawal.Status)),
			)
			response.BadRequest(c, "Cannot mark withdrawal as processed in current status: "+string(withdrawal.Status))
			return
		}
		h.log.Error("Failed to mark withdrawal as processed", zap.Error(err))
		response.InternalServerError(c, "Failed to mark withdrawal as processed")
		return
	}

	// Log admin action
	if err := h.adminAuditLogger.Record(ctx, audit.AdminEntry(actorID, "admin_withdrawal_marked_processed", "withdrawal", withdrawalID, map[string]interface{}{
		"amount":            withdrawal.Amount,
		"seller_id":         withdrawal.SellerID.String(),
		"completion_method": "manual",
	})); err != nil {
		response.InternalServerError(c, "Failed to record audit")
		return
	}

	response.Success(c, gin.H{
		"message":       "Withdrawal marked as processed (manually completed)",
		"withdrawal_id": withdrawalID.String(),
		"status":        string(withdrawrepo.WithdrawalStatusCompleted),
	})
}

// ============================================================================
// HELPER FUNCTIONS
// ============================================================================

// encodeWhitelistAuditCursor encodes the keyset position (created_at, id) of
// the last row of a page into an opaque token. Opaque on purpose: callers must
// treat it as a continuation token, never construct one.
func encodeWhitelistAuditCursor(rec withdrawrepo.WhitelistAuditRecord) string {
	raw := rec.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + rec.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// decodeWhitelistAuditCursor decodes an opaque continuation token produced by
// encodeWhitelistAuditCursor. Returns an error on any malformed input.
func decodeWhitelistAuditCursor(token string) (*withdrawrepo.WhitelistAuditCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, fmt.Errorf("malformed cursor")
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("malformed cursor")
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return nil, fmt.Errorf("malformed cursor")
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return nil, fmt.Errorf("malformed cursor")
	}
	return &withdrawrepo.WhitelistAuditCursor{CreatedAt: createdAt, ID: id}, nil
}

// ListWhitelistAudit handles GET /admin/payouts/whitelist/audit
//
// Returns a keyset page of the read-only, append-only history of every
// whitelist mutation: WHITELIST_INITIALIZED, SELLER_ADDED, SELLER_REMOVED.
// Optional query params: seller_id=<uuid> to filter by seller, limit
// (default 50, max 200), cursor=<opaque token> to continue from the previous
// page. The log is ordered (created_at DESC, id DESC); there is deliberately
// no total and no page number because the log is append-only.
// Requires: finance.withdraw.read capability.
func (h *AdminPayoutHandler) ListWhitelistAudit(c *gin.Context) {
	if !middleware.HasCapability(c, "finance.withdraw.read") {
		response.Forbidden(c, "finance.withdraw.read capability required")
		return
	}
	if h.whitelistAuditRepo == nil {
		response.Error(c, 503, "service_unavailable", "whitelist audit repository not available in this environment")
		return
	}

	limit := 50
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 200 {
			limit = parsed
		}
	}

	var cursor *withdrawrepo.WhitelistAuditCursor
	if token := strings.TrimSpace(c.Query("cursor")); token != "" {
		parsed, err := decodeWhitelistAuditCursor(token)
		if err != nil {
			response.BadRequest(c, "invalid cursor")
			return
		}
		cursor = parsed
	}

	// Fetch one extra row to decide has_more without a COUNT query.
	var (
		records []withdrawrepo.WhitelistAuditRecord
		err     error
	)

	sellerStr := strings.TrimSpace(c.Query("seller_id"))
	if sellerStr != "" {
		sellerID, parseErr := uuid.Parse(sellerStr)
		if parseErr != nil {
			response.BadRequest(c, "invalid seller_id: must be a valid UUID")
			return
		}
		records, err = h.whitelistAuditRepo.ListBySeller(c.Request.Context(), sellerID, limit+1, cursor)
	} else {
		records, err = h.whitelistAuditRepo.List(c.Request.Context(), limit+1, cursor)
	}

	if err != nil {
		h.log.Error("Failed to query whitelist audit log", zap.Error(err))
		response.InternalServerError(c, "failed to retrieve whitelist audit log")
		return
	}

	hasMore := len(records) > limit
	if hasMore {
		records = records[:limit]
	}

	rows := make([]WhitelistAuditRow, 0, len(records))
	for _, rec := range records {
		rows = append(rows, WhitelistAuditRow{
			ID:        rec.ID,
			SellerID:  rec.SellerID,
			Action:    rec.Action,
			ActorID:   rec.ActorID,
			Reason:    rec.Reason,
			Source:    rec.Source,
			CreatedAt: rec.CreatedAt.Format(time.RFC3339),
		})
	}

	var nextCursor interface{}
	if hasMore && len(records) > 0 {
		nextCursor = encodeWhitelistAuditCursor(records[len(records)-1])
	}

	c.JSON(200, gin.H{
		"audit_log":   rows,
		"limit":       limit,
		"has_more":    hasMore,
		"next_cursor": nextCursor,
	})
}

// resolveWithdrawalAvatar projects a persisted seller avatar reference onto
// a browser-ready URL through the mediaresolve authority, gated on seller
// lifecycle: accountStatus must be exactly "active" and deleted must be
// false. Unknown/empty status fails closed (nil).
//
//   - status != "active" or deleted -> nil (redacted)
//   - empty input                   -> nil (field omitted)
//   - resolution fails              -> nil (a raw storage key is NEVER
//     leaked; the global mediaresolve fail-open default is intentionally
//     NOT used here)
//
// Non-avatar identity (username, farm name) is untouched: redaction applies
// to the avatar only.
func resolveWithdrawalAvatar(raw, accountStatus string, deleted bool) *string {
	if accountStatus != "active" || deleted {
		return nil
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if resolved, err := mediaresolve.ResolveMediaReadURL(trimmed); err == nil {
		if out := strings.TrimSpace(resolved); out != "" {
			return &out
		}
	}
	return nil
}

// withdrawalToDetail converts a repository Withdrawal to a handler WithdrawalDetail.
func (h *AdminPayoutHandler) withdrawalToDetail(w *withdrawrepo.Withdrawal) WithdrawalDetail {
	detail := WithdrawalDetail{
		ID:                    w.ID,
		SellerID:              w.SellerID,
		Amount:                w.Amount,
		FeeAmount:             w.FeeAmount,
		NetPayoutAmount:       w.Amount - w.FeeAmount,
		TotalDebitAmount:      w.Amount,
		Status:                string(w.Status),
		BankNameSnapshot:      w.BankNameSnapshot,
		BankCodeSnapshot:      w.BankCodeSnapshot,
		AccountNumberSnapshot: masking.MaskAccountNumber(w.AccountNumberSnapshot),
		AccountHolderSnapshot: w.AccountHolderSnapshot,
		ExternalReferenceID:   w.ExternalReferenceID,
		GatewayReferenceID:    w.ExternalReferenceID, // ExternalReferenceID is the gateway ref
		GatewayReferenceNo:    w.GatewayReferenceNo,
		RetryCount:            w.RetryCount,
		FailureReason:         w.FailureReason,
		CreatedAt:             time.Unix(w.CreatedAt, 0).Format(time.RFC3339),
		UpdatedAt:             time.Unix(w.UpdatedAt, 0).Format(time.RFC3339),
	}

	if w.SellerUsername != "" {
		sellerUsername := w.SellerUsername
		detail.SellerUsername = &sellerUsername
	}

	if w.SellerFarmName != "" {
		sellerFarmName := w.SellerFarmName
		detail.SellerFarmName = &sellerFarmName
	}

	// SellerAvatar is the seller's personal avatar only (never store
	// image), projected to a browser-ready URL. Owner-locked privacy rule
	// (Phase 2D.3D.1B): only account_status='active' AND not deleted
	// sellers emit an avatar; suspended, banned, deleted, or unknown-status
	// sellers omit the field. Empty or unresolvable references also omit —
	// a raw storage key is never leaked.
	detail.SellerAvatar = resolveWithdrawalAvatar(w.SellerAvatar, w.SellerAccountStatus, w.SellerDeleted)

	if w.SubmittedAt > 0 {
		submittedAt := time.Unix(w.SubmittedAt, 0).Format(time.RFC3339)
		detail.SubmittedAt = &submittedAt
	}

	if w.SettledAt > 0 {
		settledAt := time.Unix(w.SettledAt, 0).Format(time.RFC3339)
		detail.SettledAt = &settledAt
	}

	return detail
}
