package entity

import (
	"time"

	"github.com/google/uuid"
)

// DocumentType represents the type of verification document.
//
// KYC scope (owner decision): individual identity only.
//   - identity_ktp: Indonesian KTP/e-KTP photo.
//   - identity_selfie: Selfie or selfie-with-KTP (proof-of-person).
//
// Business documents (NPWP/SIUP/NIB/business_other) are NOT part of launch
// KYC and have been removed. They are not stored in the DB enum either
// (document_type_enum in the canonical baseline 000001 lists only the two
// identity types above).
type DocumentType string

const (
	// DocumentTypeIdentityKTP is the Indonesian national identity card photo.
	DocumentTypeIdentityKTP DocumentType = "identity_ktp"
	// DocumentTypeIdentitySelfie is a selfie / selfie-with-KTP proving the
	// submitter is the same person as the KTP holder.
	DocumentTypeIdentitySelfie DocumentType = "identity_selfie"
)

// AllowedKYCDocumentTypes is the canonical set of document types accepted
// at the submission endpoint. Any type outside this set is rejected.
var AllowedKYCDocumentTypes = map[DocumentType]bool{
	DocumentTypeIdentityKTP:    true,
	DocumentTypeIdentitySelfie: true,
}

// VerificationDocument represents an uploaded verification document.
//
// A document is immutable evidence for ONE user verification submission.
// It carries NO independent review lifecycle: user_verifications.status is
// the single review authority, and the per-document status exposed by the API
// is derived from that lifecycle at read time. Keeping a second stored status
// per document produced a competing authority (account approved while
// documents stayed pending forever) and is explicitly forbidden.
//
// KYC PII note: StorageKey is the raw S3 object key
// (e.g. kyc/{userID}/identity_ktp/{ts}.jpg). Documents live in a private S3
// bucket. Admin reads generate short-lived presigned GET URLs from StorageKey;
// no permanent public URL is stored or exposed (the canonical verification_documents
// table has storage_key only — no document_url column).
type VerificationDocument struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	DocumentType DocumentType
	StorageKey   string // S3 object key; admin reads generate presigned GET URLs
	DocumentName string
	SubmittedAt  time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NewVerificationDocument creates a new verification document.
// storageKey is the raw S3 object key persisted on the row; no URL is stored
// because KYC docs live in a private S3 bucket — admin reads use presigned
// GET URLs generated on demand from the storage_key (see AdminVerificationHandler).
func NewVerificationDocument(
	userID uuid.UUID,
	docType DocumentType,
	storageKey string,
	documentName string,
) *VerificationDocument {
	now := time.Now()
	return &VerificationDocument{
		ID:           uuid.New(),
		UserID:       userID,
		DocumentType: docType,
		StorageKey:   storageKey,
		DocumentName: documentName,
		SubmittedAt:  now,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}
