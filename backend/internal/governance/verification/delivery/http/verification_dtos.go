package http

import (
	"time"

	"github.com/google/uuid"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
)

// ============================================================================
// User-facing request DTOs
// ============================================================================

// UploadURLRequest is the body for
// POST /api/v1/verification/documents/upload-url.
//
// The mobile client requests a short-lived presigned S3 PUT URL before
// uploading a KYC document. The backend generates the storage_key (so the
// client never constructs bucket paths) and embeds credentials in the URL
// (so no AWS key ever reaches the mobile app).
type UploadURLRequest struct {
	// DocumentType must be identity_ktp or identity_selfie.
	DocumentType verificationEntity.DocumentType `json:"document_type" binding:"required"`
	// ContentType must be image/jpeg, image/png, or image/webp.
	ContentType string `json:"content_type" binding:"required"`
}

// UploadURLResponse is returned by the upload-url endpoint.
type UploadURLResponse struct {
	// StorageKey is the S3 object key the client must PUT to. Keep this and
	// pass it as ktp_storage_key / selfie_storage_key to SubmitKYC.
	StorageKey string `json:"storage_key"`
	// UploadURL is the presigned PUT URL. Expires in ~15 min.
	// The PUT request must include Content-Type matching the requested type.
	UploadURL string `json:"upload_url"`
	// ExpiresAt is the UTC expiry timestamp for the presigned URL.
	ExpiresAt time.Time `json:"expires_at"`
}

// SubmitKYCRequest is the body for POST /api/v1/verification/submit.
//
// KYC scope (owner decision): individual identity only — KTP + selfie.
// Both documents must be uploaded to S3 via the upload-url endpoint before
// calling this endpoint. Pass the storage_key values returned by upload-url.
// No document URLs are accepted or stored — admin reads generate presigned
// GET URLs on demand.
type SubmitKYCRequest struct {
	FullName         string `json:"full_name" binding:"required,min=2,max=100"`
	NationalID       string `json:"national_id" binding:"required"`
	KTPStorageKey    string `json:"ktp_storage_key" binding:"required"`
	SelfieStorageKey string `json:"selfie_storage_key" binding:"required"`
}

// ============================================================================
// User-facing response DTOs
// ============================================================================

// SubmitKYCResponse is returned after a successful KYC submission.
// Both KTP + selfie documents are created atomically; the user lifecycle
// is driven to pending_review in the same transaction.
type SubmitKYCResponse struct {
	UserStatus verificationEntity.Status `json:"user_status"`
	Message    string                    `json:"message"`
}

// VerificationStatusResponse is the canonical status payload returned by
// GET /api/v1/verification/status. The top-level `status` field is
// the user-lifecycle state (8 canonical values); `documents` is the
// uploaded evidence array.
type VerificationStatusResponse struct {
	UserID      uuid.UUID                  `json:"user_id"`
	Status      verificationEntity.Status  `json:"status"` // canonical lifecycle status
	FullName    string                     `json:"full_name,omitempty"`
	SubmittedAt *time.Time                 `json:"submitted_at,omitempty"`
	ReviewedAt  *time.Time                 `json:"reviewed_at,omitempty"`
	Reason      *string                    `json:"reason,omitempty"`
	Documents   []VerificationDocumentItem `json:"documents"`
}

// VerificationDocumentItem is a single document summary line in the status
// response. We deliberately do NOT expose storage_key or any document read
// URL to non-admin callers at this layer (admin views mint short-lived
// presigned GET URLs on demand via the admin verification endpoints).
//
// Status is DERIVED from the user lifecycle. Documents carry no independent
// review state; user_verifications.status is the single authority.
type VerificationDocumentItem struct {
	ID           uuid.UUID                       `json:"id"`
	DocumentType verificationEntity.DocumentType `json:"document_type"`
	DocumentName string                          `json:"document_name"`
	Status       verificationEntity.Status       `json:"status"`
	SubmittedAt  time.Time                       `json:"submitted_at"`
}

// buildVerificationStatusResponse composes the status response from the
// canonical lifecycle row and the document evidence list. lifecycle may be
// nil for users with no KYC history (treated as not_submitted);
// docs may be empty.
func buildVerificationStatusResponse(
	userID uuid.UUID,
	lifecycle *verificationEntity.UserVerification,
	docs []*verificationEntity.VerificationDocument,
) VerificationStatusResponse {
	resp := VerificationStatusResponse{
		UserID:    userID,
		Status:    verificationEntity.StatusNotSubmitted,
		Documents: []VerificationDocumentItem{},
	}
	if lifecycle != nil {
		resp.Status = lifecycle.Status
		resp.FullName = lifecycle.FullName
		resp.SubmittedAt = lifecycle.SubmittedAt
		resp.ReviewedAt = lifecycle.ReviewedAt
		resp.Reason = lifecycle.Reason
	}
	for _, d := range docs {
		resp.Documents = append(resp.Documents, VerificationDocumentItem{
			ID:           d.ID,
			DocumentType: d.DocumentType,
			DocumentName: d.DocumentName,
			// Derived from the single authority — never stored per document.
			Status:      resp.Status,
			SubmittedAt: d.SubmittedAt,
		})
	}
	return resp
}

// ============================================================================
// Admin request / response DTOs
// ============================================================================

// AdminReviewDecisionRequest is the body for reject and request-resubmission
// routes. Reason is mandatory (enforced by the entity state machine).
type AdminReviewDecisionRequest struct {
	Reason string `json:"reason" binding:"required,min=3,max=500"`
}

// AdminApproveRequest is the body for the approve route. Reason is optional
// (recommended but not mandatory on approve).
type AdminApproveRequest struct {
	Reason string `json:"reason,omitempty"`
}

// AdminVerificationListItem is one entry in the admin review queue.
// Username is the user's public display handle (from user_profiles).
// It is omitted when the user has no profile row. Email, phone, and
// firebase_uid are never included.
type AdminVerificationListItem struct {
	ID          uuid.UUID                 `json:"id"`
	UserID      uuid.UUID                 `json:"user_id"`
	Username    *string                   `json:"username,omitempty"`
	StoreName   *string                   `json:"store_name,omitempty"`
	Status      verificationEntity.Status `json:"status"`
	SubmittedAt *time.Time                `json:"submitted_at,omitempty"`
	CreatedAt   time.Time                 `json:"created_at"`
	UpdatedAt   time.Time                 `json:"updated_at"`
}

// AdminVerificationDocumentItem extends VerificationDocumentItem with a
// view_url field (short-lived presigned S3 GET URL), which is intentionally
// omitted from the user-facing response but exposed to admin reviewers.
// No permanent document URL is stored — view_url is generated on demand.
//
// Status is DERIVED from the user lifecycle (the single authority); it is
// never stored on the document row.
type AdminVerificationDocumentItem struct {
	ID           uuid.UUID                       `json:"id"`
	DocumentType verificationEntity.DocumentType `json:"document_type"`
	DocumentName string                          `json:"document_name"`
	ViewURL      string                          `json:"view_url"`
	Status       verificationEntity.Status       `json:"status"`
	SubmittedAt  time.Time                       `json:"submitted_at"`
}

// AdminBankAccountInfo is a single registered payout destination shown in the
// admin verification detail so the reviewer can cross-check the declared KYC
// legal name against the bank account holder name. Review state lives on the
// bank_accounts row itself (pending_review / approved / rejected / deleted).
type AdminBankAccountInfo struct {
	ID                string `json:"id"`
	BankName          string `json:"bank_name"`
	BankCode          string `json:"bank_code"`
	AccountNumber     string `json:"account_number"`
	AccountHolderName string `json:"account_holder_name"`
	IsDefault         bool   `json:"is_default"`
	Status            string `json:"status"`
}

// DuplicateIdentityBindingInfo signals to the reviewer that the NIK
// fingerprint submitted by this account is already permanently bound to a
// different account. Only the bound account id and binding time are exposed;
// the HMAC fingerprint and NIK value never leave the persistence layer.
type DuplicateIdentityBindingInfo struct {
	BoundUserID uuid.UUID `json:"bound_user_id"`
	VerifiedAt  time.Time `json:"verified_at"`
}

// AdminVerificationDetailResponse is returned by GET
// /api/v1/admin/user-verifications/:user_id. It mirrors
// VerificationStatusResponse but exposes view_url (presigned GET) to the
// reviewer and includes the user's registered bank accounts for identity
// cross-check.
type AdminVerificationDetailResponse struct {
	UserID       uuid.UUID                       `json:"user_id"`
	Username     *string                         `json:"username,omitempty"`
	StoreName    *string                         `json:"store_name,omitempty"`
	Status       verificationEntity.Status       `json:"status"`
	FullName     string                          `json:"full_name,omitempty"`
	SubmittedAt  *time.Time                      `json:"submitted_at,omitempty"`
	ReviewedAt   *time.Time                      `json:"reviewed_at,omitempty"`
	Reason       *string                         `json:"reason,omitempty"`
	NIKLast4     *string                         `json:"national_id_last4,omitempty"`
	Documents    []AdminVerificationDocumentItem `json:"documents"`
	BankAccounts []AdminBankAccountInfo          `json:"bank_accounts"`
	// DuplicateIdentityBinding is non-nil only when this account's submitted
	// NIK is already bound to another verified account (including a deleted
	// one). The reviewer can open the bound account's existing sanction
	// surfaces by its id; no sanction rows are duplicated here.
	DuplicateIdentityBinding *DuplicateIdentityBindingInfo `json:"duplicate_identity_binding,omitempty"`
}

// DocumentViewURLResponse is returned by the admin document view-url endpoint.
// The view_url is a short-lived presigned S3 GET URL (default 5 min TTL).
type DocumentViewURLResponse struct {
	ViewURL   string    `json:"view_url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// buildAdminVerificationDetailResponseWithDocs composes the admin detail
// response when the caller has already resolved document URLs (e.g. presigned
// GET URLs). Use this variant from GetDetail where presigning happens in the
// handler before calling this function.
func buildAdminVerificationDetailResponseWithDocs(
	userID uuid.UUID,
	username *string,
	storeName *string,
	lifecycle *verificationEntity.UserVerification,
	docs []AdminVerificationDocumentItem,
	bankAccounts []AdminBankAccountInfo,
) AdminVerificationDetailResponse {
	if bankAccounts == nil {
		bankAccounts = []AdminBankAccountInfo{}
	}
	if docs == nil {
		docs = []AdminVerificationDocumentItem{}
	}
	resp := AdminVerificationDetailResponse{
		UserID:       userID,
		Username:     username,
		StoreName:    storeName,
		Status:       verificationEntity.StatusNotSubmitted,
		Documents:    docs,
		BankAccounts: bankAccounts,
	}
	if lifecycle != nil {
		resp.Status = lifecycle.Status
		resp.FullName = lifecycle.FullName
		resp.SubmittedAt = lifecycle.SubmittedAt
		resp.ReviewedAt = lifecycle.ReviewedAt
		resp.Reason = lifecycle.Reason
	}
	// Derive every document status from the lifecycle authority. Callers
	// supply evidence metadata only; a divergent per-document status cannot
	// be introduced here.
	for i := range resp.Documents {
		resp.Documents[i].Status = resp.Status
	}
	return resp
}
