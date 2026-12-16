// Admin-side handler for the user verification lifecycle.
//
// Endpoints (mounted under /api/v1/admin in routes_core.go and gated by the
// CapUserVerificationReview capability):
//   - GET  /api/v1/admin/user-verifications/pending
//   - GET  /api/v1/admin/user-verifications/:user_id
//   - POST /api/v1/admin/user-verifications/:user_id/approve
//   - POST /api/v1/admin/user-verifications/:user_id/reject
//   - POST /api/v1/admin/user-verifications/:user_id/request-resubmission
//   - POST /api/v1/admin/user-verifications/:user_id/suspend
//   - POST /api/v1/admin/user-verifications/:user_id/revoke
//   - POST /api/v1/admin/user-verifications/:user_id/investigate
//   - POST /api/v1/admin/user-verifications/:user_id/restore
//   - POST /api/v1/admin/user-verifications/:user_id/bank-accounts/:bank_account_id/mark-reviewed
//   - GET  /api/v1/admin/user-verifications/:user_id/documents/:document_id/view-url
package http

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"

	bankaccountEntity "github.com/hishumi/backend/internal/finance/bankaccount/entity"
	verificationApp "github.com/hishumi/backend/internal/governance/verification/application"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
)

// AdminDocViewTTL is the lifetime of a KYC document presigned GET URL.
// 5 minutes is short enough to limit exposure if the URL leaks.
const AdminDocViewTTL = 5 * time.Minute

// BankAccountsReader is the minimal interface the admin verification handler
// needs to fetch payout destinations for display alongside KYC documents.
// The concrete implementation is *bankaccountrepo.BankAccountRepository.
type BankAccountsReader interface {
	ListActiveAccountsBySeller(ctx context.Context, tx db.Tx, userID uuid.UUID) ([]*bankaccountEntity.BankAccount, error)
}

// AdminVerificationHandler is the admin-facing handler for the global user
// verification lifecycle. Capability enforcement is delegated to the route
// group middleware (RequireCapability("seller.verification.review")).
type AdminVerificationHandler struct {
	verificationService *verificationApp.VerificationService
	docService          *verificationApp.VerificationDocumentService
	log                 *zap.Logger

	// Optional — wired via SetBankAccountReader after construction so that
	// existing tests remain unaffected. When nil, bank_accounts is returned
	// as an empty array rather than causing a 500.
	bankAcctDB     db.Transactor
	bankAcctReader BankAccountsReader

	// Optional — wired via SetPresigner after construction. When nil,
	// view_url in GetDetail responses is empty string; GetDocumentViewURL
	// returns 503. Wire via SetPresigner in serverboot.
	presigner S3Presigner
}

// SetBankAccountReader wires the optional bank account reader dependency.
// Call this in serverboot after NewAdminVerificationHandler.
func (h *AdminVerificationHandler) SetBankAccountReader(transactor db.Transactor, reader BankAccountsReader) {
	h.bankAcctDB = transactor
	h.bankAcctReader = reader
}

// SetPresigner wires the S3 presigner dependency.
// Call this in serverboot after NewAdminVerificationHandler.
func (h *AdminVerificationHandler) SetPresigner(p S3Presigner) {
	h.presigner = p
}

// NewAdminVerificationHandler creates the admin-facing verification handler.
func NewAdminVerificationHandler(
	verificationService *verificationApp.VerificationService,
	docService *verificationApp.VerificationDocumentService,
	log *zap.Logger,
) *AdminVerificationHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &AdminVerificationHandler{
		verificationService: verificationService,
		docService:          docService,
		log:                 log,
	}
}

// validAdminListStatuses is the set of statuses accepted by the ?status= query
// parameter on the list endpoint. not_submitted is excluded because those are
// placeholder rows the admin cannot meaningfully review.
var validAdminListStatuses = map[verificationEntity.Status]bool{
	verificationEntity.StatusPendingReview:      true,
	verificationEntity.StatusApproved:           true,
	verificationEntity.StatusNeedsResubmission:  true,
	verificationEntity.StatusRejected:           true,
	verificationEntity.StatusSuspended:          true,
	verificationEntity.StatusRevoked:            true,
	verificationEntity.StatusUnderInvestigation: true,
}

// ListPending handles GET /api/v1/admin/user-verifications/pending.
//
// Accepts an optional ?status= query parameter to filter by any canonical
// verification status. When absent, defaults to pending_review (preserving
// backward-compatible behavior). Invalid status values return 400.
func (h *AdminVerificationHandler) ListPending(c *gin.Context) {
	ctx := c.Request.Context()

	// Determine target status: explicit ?status= or default to pending_review.
	statusParam := c.Query("status")
	targetStatus := verificationEntity.StatusPendingReview
	if statusParam != "" {
		candidate := verificationEntity.Status(statusParam)
		if !validAdminListStatuses[candidate] {
			response.BadRequest(c, "Invalid status filter. Valid values: pending_review, approved, needs_resubmission, rejected, suspended, revoked, under_investigation")
			return
		}
		targetStatus = candidate
	}

	// Page-based navigation.
	page := 1
	if pageStr := c.Query("page"); pageStr != "" {
		if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
			page = p
		}
	}
	pageSize := 20
	if psStr := c.Query("page_size"); psStr != "" {
		if ps, err := strconv.Atoi(psStr); err == nil && ps > 0 && ps <= 100 {
			pageSize = ps
		}
	}
	offset := (page - 1) * pageSize

	pending, err := h.verificationService.ListVerificationsByStatusWithUsername(ctx, targetStatus, pageSize, offset)
	if err != nil {
		h.log.Error("verification admin: list by status failed",
			zap.String("status", string(targetStatus)), zap.Error(err))
		response.InternalServerError(c, "Failed to load verifications")
		return
	}

	total, err := h.verificationService.CountVerificationsByStatus(ctx, targetStatus)
	if err != nil {
		h.log.Error("verification admin: count by status failed",
			zap.String("status", string(targetStatus)), zap.Error(err))
		response.InternalServerError(c, "Failed to load verifications")
		return
	}
	totalPages := 0
	if total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}

	items := make([]AdminVerificationListItem, 0, len(pending))
	for _, v := range pending {
		items = append(items, AdminVerificationListItem{
			ID:          v.ID,
			UserID:      v.UserID,
			Username:    v.Username,
			StoreName:   v.StoreName,
			Status:      v.Status,
			SubmittedAt: v.SubmittedAt,
			CreatedAt:   v.CreatedAt,
			UpdatedAt:   v.UpdatedAt,
		})
	}
	response.Success(c, gin.H{
		"items":       items,
		"count":       total,
		"page":        page,
		"page_size":   pageSize,
		"total_pages": totalPages,
	})
}

// GetDetail handles GET /api/v1/admin/user-verifications/:user_id.
//
// Returns the full verification lifecycle row plus submitted documents.
// When a presigner is configured, ViewURL in each AdminVerificationDocumentItem
// is minted as a short-lived presigned GET URL (AdminDocViewTTL) so KYC
// evidence is never served via permanent public URLs. ViewURL stays empty
// when the presigner is unavailable or a document lacks a storage_key;
// admins refresh expired links via GetDocumentViewURL.
func (h *AdminVerificationHandler) GetDetail(c *gin.Context) {
	ctx := c.Request.Context()
	userID, err := h.parseUserID(c)
	if err != nil {
		return
	}

	identity, err := h.verificationService.GetVerificationWithUsername(ctx, userID)
	if err != nil {
		if msg := err.Error(); containsAny(msg, "no record found") {
			response.NotFound(c, "User verification record not found")
			return
		}
		h.log.Error("verification admin: get detail failed",
			zap.String("user_id", userID.String()), zap.Error(err))
		response.InternalServerError(c, "Failed to load verification detail")
		return
	}
	if identity == nil {
		response.NotFound(c, "User verification record not found")
		return
	}

	docs, err := h.docService.ListDocuments(ctx, userID)
	if err != nil {
		h.log.Warn("verification admin: list documents failed",
			zap.String("user_id", userID.String()), zap.Error(err))
		docs = nil
	}

	// Fetch registered bank accounts for identity cross-check (fail-open).
	var bankAccounts []AdminBankAccountInfo
	if h.bankAcctDB != nil && h.bankAcctReader != nil {
		_ = h.bankAcctDB.WithTx(ctx, func(tx db.Tx) error {
			accounts, err := h.bankAcctReader.ListActiveAccountsBySeller(ctx, tx, userID)
			if err != nil {
				h.log.Warn("verification admin: list bank accounts failed",
					zap.String("user_id", userID.String()), zap.Error(err))
				return nil // non-fatal
			}
			for _, ba := range accounts {
				bankAccounts = append(bankAccounts, AdminBankAccountInfo{
					ID:                  ba.ID.String(),
					BankName:            ba.BankName,
					BankCode:            ba.BankCode,
					AccountNumber:       ba.AccountNumber,
					AccountHolderName:   ba.AccountHolderName,
					IsDefault:           ba.IsDefault,
					IsReviewedForPayout: identity.HasReviewedBankAccount(ba.ID),
				})
			}
			return nil
		})
	}

	// Generate presigned GET URLs for documents (fail-open: view_url is empty
	// string when presigner unavailable or storage_key missing; admin can
	// refresh via GetDocumentViewURL).
	var docItems []AdminVerificationDocumentItem
	for _, d := range docs {
		var docURL string
		if h.presigner != nil && d.StorageKey != "" {
			if url, presignErr := h.presigner.PresignGET(d.StorageKey, AdminDocViewTTL); presignErr == nil {
				docURL = url
			} else {
				h.log.Warn("verification admin: presign GET failed",
					zap.String("doc_id", d.ID.String()), zap.Error(presignErr))
			}
		}
		// Status is derived from the lifecycle by the response builder — the
		// document row carries evidence metadata only.
		docItems = append(docItems, AdminVerificationDocumentItem{
			ID:           d.ID,
			DocumentType: d.DocumentType,
			DocumentName: d.DocumentName,
			ViewURL:      docURL,
			SubmittedAt:  d.SubmittedAt,
		})
	}
	if docItems == nil {
		docItems = []AdminVerificationDocumentItem{}
	}

	resp := buildAdminVerificationDetailResponseWithDocs(
		userID,
		identity.Username,
		identity.StoreName,
		&identity.UserVerification,
		docItems,
		bankAccounts,
	)
	resp.NIKLast4 = identity.NIKLast4
	// Anti-abuse signal (fail-open): when this account's submitted NIK is
	// already bound to another account — including a deleted one — surface the
	// bound account so the reviewer can check its sanction history via the
	// existing user_id-keyed surfaces. Never blocks the detail view.
	if conflict, err := h.verificationService.ResolveConflictingBinding(ctx, userID); err != nil {
		h.log.Warn("verification admin: resolve conflicting binding failed",
			zap.String("user_id", userID.String()), zap.Error(err))
	} else if conflict != nil {
		resp.DuplicateIdentityBinding = &DuplicateIdentityBindingInfo{
			BoundUserID: conflict.UserID,
			VerifiedAt:  conflict.VerifiedAt,
		}
	}
	response.Success(c, resp)
}

// GetDocumentViewURL handles
// GET /api/v1/admin/user-verifications/:user_id/documents/:document_id/view-url.
//
// Returns a fresh short-lived presigned GET URL for a single KYC document.
// Useful when the URL embedded in GetDetail has expired (AdminDocViewTTL = 5 min).
func (h *AdminVerificationHandler) GetDocumentViewURL(c *gin.Context) {
	ctx := c.Request.Context()
	userID, err := h.parseUserID(c)
	if err != nil {
		return
	}

	docIDStr := c.Param("document_id")
	docID, err := uuid.Parse(docIDStr)
	if err != nil {
		response.BadRequest(c, "Invalid document_id")
		return
	}

	if h.presigner == nil {
		h.log.Error("verification admin: view-url: presigner not configured")
		response.Error(c, 503, "PRESIGNER_NOT_CONFIGURED", "Document view URL service not configured")
		return
	}

	// Fetch the document to verify it belongs to the user and get storage_key.
	docs, err := h.docService.ListDocuments(ctx, userID)
	if err != nil {
		h.log.Error("verification admin: view-url: list documents failed",
			zap.String("user_id", userID.String()), zap.Error(err))
		response.InternalServerError(c, "Failed to fetch document")
		return
	}

	var storageKey string
	for _, d := range docs {
		if d.ID == docID {
			storageKey = d.StorageKey
			break
		}
	}
	if storageKey == "" {
		response.NotFound(c, "Document not found or has no storage key")
		return
	}

	// Guard: storage_key must be inside the kyc/ namespace. ListDocuments above
	// already enforces user ownership; this check additionally prevents
	// presigning non-KYC paths in case of future data corruption or model drift.
	if !strings.HasPrefix(storageKey, "kyc/") {
		h.log.Error("verification admin: view-url: storage key outside KYC namespace",
			zap.String("doc_id", docIDStr))
		response.Error(c, 403, "INVALID_KEY_NAMESPACE", "Document is not in the KYC storage namespace")
		return
	}

	viewURL, err := h.presigner.PresignGET(storageKey, AdminDocViewTTL)
	if err != nil {
		h.log.Error("verification admin: view-url: presign failed",
			zap.String("doc_id", docIDStr), zap.Error(err))
		response.InternalServerError(c, "Failed to generate view URL")
		return
	}

	response.Success(c, DocumentViewURLResponse{
		ViewURL:   viewURL,
		ExpiresAt: time.Now().Add(AdminDocViewTTL),
	})
}

// Approve handles POST /api/v1/admin/user-verifications/:user_id/approve.
// Reason is optional; if provided it is recorded in the audit log metadata
// but the state-machine transition is approve-only (no rejection_reason on
// approved rows).
func (h *AdminVerificationHandler) Approve(c *gin.Context) {
	ctx := c.Request.Context()
	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}
	userID, err := h.parseUserID(c)
	if err != nil {
		return
	}

	// Body optional — bind best-effort and ignore EOF / malformed.
	var req AdminApproveRequest
	_ = c.ShouldBindJSON(&req)

	if err := h.verificationService.ApproveVerification(ctx, userID, adminID); err != nil {
		h.handleTransitionError(c, userID, adminID, "approve", err)
		return
	}

	response.SuccessWithMessage(c, "User verification approved", gin.H{
		"user_id": userID,
		"status":  verificationEntity.StatusApproved,
	})
}

// Reject handles POST /api/v1/admin/user-verifications/:user_id/reject.
// Reason is MANDATORY.
func (h *AdminVerificationHandler) Reject(c *gin.Context) {
	ctx := c.Request.Context()
	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}
	userID, err := h.parseUserID(c)
	if err != nil {
		return
	}

	var req AdminReviewDecisionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "REASON_REQUIRED", "Reason is required for rejection")
		return
	}

	if err := h.verificationService.RejectVerification(ctx, userID, adminID, req.Reason); err != nil {
		h.handleTransitionError(c, userID, adminID, "reject", err)
		return
	}

	response.SuccessWithMessage(c, "User verification rejected", gin.H{
		"user_id": userID,
		"status":  verificationEntity.StatusRejected,
		"reason":  req.Reason,
	})
}

// RequestResubmission handles POST /api/v1/admin/user-verifications/:user_id/request-resubmission.
// Reason is MANDATORY.
func (h *AdminVerificationHandler) RequestResubmission(c *gin.Context) {
	ctx := c.Request.Context()
	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}
	userID, err := h.parseUserID(c)
	if err != nil {
		return
	}

	var req AdminReviewDecisionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "REASON_REQUIRED", "Reason is required for resubmission request")
		return
	}

	if err := h.verificationService.RequestResubmission(ctx, userID, adminID, req.Reason); err != nil {
		h.handleTransitionError(c, userID, adminID, "request_resubmission", err)
		return
	}

	response.SuccessWithMessage(c, "Resubmission requested", gin.H{
		"user_id": userID,
		"status":  verificationEntity.StatusNeedsResubmission,
		"reason":  req.Reason,
	})
}

// Suspend handles POST /api/v1/admin/user-verifications/:user_id/suspend.
// Reason is MANDATORY. Reversible trust pause — closes selling + payout authority.
func (h *AdminVerificationHandler) Suspend(c *gin.Context) {
	ctx := c.Request.Context()
	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}
	userID, err := h.parseUserID(c)
	if err != nil {
		return
	}

	var req AdminReviewDecisionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "REASON_REQUIRED", "Reason is required for suspension")
		return
	}

	if err := h.verificationService.SuspendVerification(ctx, userID, adminID, req.Reason); err != nil {
		h.handleTransitionError(c, userID, adminID, "suspend", err)
		return
	}

	response.SuccessWithMessage(c, "User verification suspended", gin.H{
		"user_id": userID,
		"status":  verificationEntity.StatusSuspended,
		"reason":  req.Reason,
	})
}

// Revoke handles POST /api/v1/admin/user-verifications/:user_id/revoke.
// Reason is MANDATORY. Terminal trust withdrawal — no recovery path.
func (h *AdminVerificationHandler) Revoke(c *gin.Context) {
	ctx := c.Request.Context()
	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}
	userID, err := h.parseUserID(c)
	if err != nil {
		return
	}

	var req AdminReviewDecisionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "REASON_REQUIRED", "Reason is required for revocation")
		return
	}

	if err := h.verificationService.RevokeVerification(ctx, userID, adminID, req.Reason); err != nil {
		h.handleTransitionError(c, userID, adminID, "revoke", err)
		return
	}

	response.SuccessWithMessage(c, "User verification revoked", gin.H{
		"user_id": userID,
		"status":  verificationEntity.StatusRevoked,
		"reason":  req.Reason,
	})
}

// Investigate handles POST /api/v1/admin/user-verifications/:user_id/investigate.
// Reason is MANDATORY. Payout authority closed; selling authority preserved (Option C).
func (h *AdminVerificationHandler) Investigate(c *gin.Context) {
	ctx := c.Request.Context()
	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}
	userID, err := h.parseUserID(c)
	if err != nil {
		return
	}

	var req AdminReviewDecisionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, 400, "REASON_REQUIRED", "Reason is required for investigation")
		return
	}

	if err := h.verificationService.InvestigateVerification(ctx, userID, adminID, req.Reason); err != nil {
		h.handleTransitionError(c, userID, adminID, "investigate", err)
		return
	}

	response.SuccessWithMessage(c, "User verification under investigation", gin.H{
		"user_id": userID,
		"status":  verificationEntity.StatusUnderInvestigation,
		"reason":  req.Reason,
	})
}

// Restore handles POST /api/v1/admin/user-verifications/:user_id/restore.
// Reason is optional. Restores from suspended or under_investigation to approved.
func (h *AdminVerificationHandler) Restore(c *gin.Context) {
	ctx := c.Request.Context()
	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}
	userID, err := h.parseUserID(c)
	if err != nil {
		return
	}

	// Body optional — bind best-effort and ignore EOF / malformed.
	var req AdminApproveRequest
	_ = c.ShouldBindJSON(&req)

	if err := h.verificationService.RestoreVerification(ctx, userID, adminID); err != nil {
		h.handleTransitionError(c, userID, adminID, "restore", err)
		return
	}

	response.SuccessWithMessage(c, "User verification restored", gin.H{
		"user_id": userID,
		"status":  verificationEntity.StatusApproved,
	})
}

// MarkBankAccountReviewed handles
// POST /api/v1/admin/user-verifications/:user_id/bank-accounts/:bank_account_id/mark-reviewed.
//
// Appends bank_account_id to the user's reviewed_bank_account_ids, allowing
// payout to that account without a full re-KYC cycle. Use this when a user
// adds a new bank account post-approval and an admin has verified that the
// account belongs to the same KYC-approved identity.
//
// Gate: user must be in approved status; account must be active + owned by user.
// Idempotent: marking an already-reviewed account returns 200 (no-op, no duplicate audit).
func (h *AdminVerificationHandler) MarkBankAccountReviewed(c *gin.Context) {
	ctx := c.Request.Context()
	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}
	userID, err := h.parseUserID(c)
	if err != nil {
		return
	}

	bankAccountIDStr := c.Param("bank_account_id")
	bankAccountID, err := uuid.Parse(bankAccountIDStr)
	if err != nil {
		response.BadRequest(c, "Invalid bank_account_id")
		return
	}

	if err := h.verificationService.MarkBankAccountReviewed(ctx, userID, bankAccountID, adminID); err != nil {
		var authErr *verificationApp.ErrVerificationAuthorityRequired
		if errors.As(err, &authErr) {
			response.Forbidden(c, "Missing seller.verification.review capability")
			return
		}
		var notApproved *verificationApp.ErrMarkReviewedNotApproved
		if errors.As(err, &notApproved) {
			response.Error(c, 409, "USER_NOT_APPROVED",
				"User must have an approved KYC status to mark bank accounts as reviewed for payout")
			return
		}
		var notFound *verificationApp.ErrBankAccountNotFoundForUser
		if errors.As(err, &notFound) {
			response.NotFound(c, "Bank account not found or not active for this user")
			return
		}
		if msg := err.Error(); containsAny(msg, "no record found") {
			response.NotFound(c, "User verification record not found")
			return
		}
		h.log.Error("verification admin: mark bank account reviewed failed",
			zap.String("user_id", userID.String()),
			zap.String("bank_account_id", bankAccountID.String()),
			zap.String("admin_id", adminID.String()),
			zap.Error(err))
		response.InternalServerError(c, "Failed to mark bank account as reviewed for payout")
		return
	}

	response.SuccessWithMessage(c, "Bank account marked as reviewed for payout", gin.H{
		"user_id":         userID,
		"bank_account_id": bankAccountID,
	})
}

// parseUserID extracts the :user_id path parameter; emits 400 and logs
// nothing if parse fails. Returns ok=false (via err non-nil) to let callers
// short-circuit.
func (h *AdminVerificationHandler) parseUserID(c *gin.Context) (uuid.UUID, error) {
	raw := c.Param("user_id")
	id, err := uuid.Parse(raw)
	if err != nil {
		response.BadRequest(c, "Invalid user_id")
		return uuid.Nil, err
	}
	return id, nil
}

// handleTransitionError maps service-layer errors from approve / reject /
// request_resubmission to canonical HTTP status codes.
//
//   - WrongStatusError  → 409 INVALID_STATE  (e.g. trying to approve a row
//     that is not pending_review)
//   - MissingReasonError → 400 REASON_REQUIRED (defensive — handler already
//     binds on the body but the entity also enforces)
//   - "no record found" → 404 NOT_FOUND
//   - anything else      → 500
func (h *AdminVerificationHandler) handleTransitionError(
	c *gin.Context,
	userID, adminID uuid.UUID,
	op string,
	err error,
) {
	var authErr *verificationApp.ErrVerificationAuthorityRequired
	if errors.As(err, &authErr) {
		response.Forbidden(c, "Missing seller.verification.review capability")
		return
	}
	var selfApproval *verificationApp.ErrSelfApprovalForbidden
	if errors.As(err, &selfApproval) {
		response.Error(c, 403, "SELF_APPROVAL_FORBIDDEN", "You cannot approve your own identity verification")
		return
	}
	var alreadyVerified *verificationApp.ErrNIKAlreadyVerified
	if errors.As(err, &alreadyVerified) {
		response.Error(c, 409, "NIK_ALREADY_VERIFIED", "This NIK is already bound to another verified account")
		return
	}
	var nikRequired *verificationApp.ErrNIKRequired
	if errors.As(err, &nikRequired) {
		response.Error(c, 409, "NIK_REQUIRED", "This submission has no NIK; request resubmission before approval")
		return
	}
	var incomplete *verificationApp.ErrEvidenceIncomplete
	if errors.As(err, &incomplete) {
		response.Error(c, 409, "EVIDENCE_INCOMPLETE", "KTP and selfie evidence are required before approval")
		return
	}
	var notConfigured *verificationApp.ErrKYCApprovalNotConfigured
	if errors.As(err, &notConfigured) {
		response.Error(c, 503, "KYC_NOT_CONFIGURED", "Identity verification approval is temporarily unavailable")
		return
	}
	var wrong *verificationEntity.WrongStatusError
	if errors.As(err, &wrong) {
		response.Error(c, 409, "INVALID_STATE",
			"Cannot "+op+" from current status: "+string(wrong.CurrentStatus))
		return
	}
	var invalidTransition *verificationEntity.InvalidTransitionError
	if errors.As(err, &invalidTransition) {
		response.Error(c, 409, "INVALID_STATE", invalidTransition.Error())
		return
	}
	var missingReason *verificationEntity.MissingReasonError
	if errors.As(err, &missingReason) {
		response.Error(c, 400, "REASON_REQUIRED", missingReason.Error())
		return
	}

	if msg := err.Error(); containsAny(msg, "no record found") {
		response.NotFound(c, "User verification record not found")
		return
	}

	h.log.Error("verification admin: transition failed",
		zap.String("op", op),
		zap.String("user_id", userID.String()),
		zap.String("admin_id", adminID.String()),
		zap.Error(err))
	response.InternalServerError(c, "Failed to "+op+" verification")
}
