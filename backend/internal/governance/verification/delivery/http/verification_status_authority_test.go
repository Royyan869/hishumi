package http

// Positive proof for the canonical verification model:
//
//	user_verifications.status is the ONE review authority.
//	verification_documents stores immutable evidence only.
//
// Every per-document status returned by the API must be derived from the
// user lifecycle. A divergent document status cannot be injected by a
// caller or by a stored document row.

import (
	"testing"
	"time"

	"github.com/google/uuid"

	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
)

var allVerificationStatuses = []verificationEntity.Status{
	verificationEntity.StatusNotSubmitted,
	verificationEntity.StatusPendingReview,
	verificationEntity.StatusNeedsResubmission,
	verificationEntity.StatusApproved,
	verificationEntity.StatusRejected,
	verificationEntity.StatusSuspended,
	verificationEntity.StatusRevoked,
	verificationEntity.StatusUnderInvestigation,
}

func evidenceDocs(userID uuid.UUID) []*verificationEntity.VerificationDocument {
	now := time.Now()
	return []*verificationEntity.VerificationDocument{
		{
			ID:           uuid.New(),
			UserID:       userID,
			DocumentType: verificationEntity.DocumentTypeIdentityKTP,
			StorageKey:   "kyc/" + userID.String() + "/identity_ktp/ktp.jpg",
			DocumentName: "KTP_Test",
			SubmittedAt:  now,
			CreatedAt:    now,
			UpdatedAt:    now,
		},
		{
			ID:           uuid.New(),
			UserID:       userID,
			DocumentType: verificationEntity.DocumentTypeIdentitySelfie,
			StorageKey:   "kyc/" + userID.String() + "/identity_selfie/selfie.jpg",
			DocumentName: "Selfie_Test",
			SubmittedAt:  now,
			CreatedAt:    now,
			UpdatedAt:    now,
		},
	}
}

func TestBuildVerificationStatusResponse_DerivesDocumentStatusFromLifecycle(t *testing.T) {
	userID := uuid.New()

	for _, status := range allVerificationStatuses {
		status := status
		t.Run(string(status), func(t *testing.T) {
			lifecycle := &verificationEntity.UserVerification{
				ID:     uuid.New(),
				UserID: userID,
				Status: status,
			}

			resp := buildVerificationStatusResponse(userID, lifecycle, evidenceDocs(userID))

			if resp.Status != status {
				t.Fatalf("top-level status = %s, want %s", resp.Status, status)
			}
			if len(resp.Documents) != 2 {
				t.Fatalf("documents = %d, want 2", len(resp.Documents))
			}
			for i, doc := range resp.Documents {
				if doc.Status != status {
					t.Errorf("documents[%d].status = %s, want %s (must mirror lifecycle)",
						i, doc.Status, status)
				}
			}
		})
	}
}

func TestBuildVerificationStatusResponse_NoLifecycle_DocumentsNotSubmitted(t *testing.T) {
	userID := uuid.New()

	resp := buildVerificationStatusResponse(userID, nil, evidenceDocs(userID))

	if resp.Status != verificationEntity.StatusNotSubmitted {
		t.Fatalf("top-level status = %s, want not_submitted", resp.Status)
	}
	for i, doc := range resp.Documents {
		if doc.Status != verificationEntity.StatusNotSubmitted {
			t.Errorf("documents[%d].status = %s, want not_submitted", i, doc.Status)
		}
	}
}

func TestBuildAdminVerificationDetailResponse_DerivesDocumentStatus(t *testing.T) {
	userID := uuid.New()
	docs := []AdminVerificationDocumentItem{
		{ID: uuid.New(), DocumentType: verificationEntity.DocumentTypeIdentityKTP},
		{ID: uuid.New(), DocumentType: verificationEntity.DocumentTypeIdentitySelfie},
	}
	lifecycle := &verificationEntity.UserVerification{
		ID:     uuid.New(),
		UserID: userID,
		Status: verificationEntity.StatusApproved,
	}

	resp := buildAdminVerificationDetailResponseWithDocs(
		userID, nil, nil, lifecycle, docs, nil,
	)

	if resp.Status != verificationEntity.StatusApproved {
		t.Fatalf("top-level status = %s, want approved", resp.Status)
	}
	for i, doc := range resp.Documents {
		if doc.Status != verificationEntity.StatusApproved {
			t.Errorf("documents[%d].status = %s, want approved (derived)", i, doc.Status)
		}
	}
}
