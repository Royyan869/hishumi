package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// VerificationDocumentRepository handles verification document persistence.
//
// Documents are immutable evidence rows. Review state is NOT stored here:
// user_verifications.status is the single authority and the API derives the
// per-document status from it at read time. This repository therefore exposes
// no status writer.
//
// Evidence is deliberately separated from identity uniqueness: one verified
// identity for one account is enforced by verified_nik_bindings (HMAC
// fingerprint primary key), never by the presence of these image rows. Image
// retention after verification is an unresolved Owner/legal decision — this
// repository must not invent a deletion lifecycle. In particular, evidence
// that is still required for an open dispute, investigation, or legal hold
// must not be deleted.
type VerificationDocumentRepository struct{}

// NewVerificationDocumentRepository creates a new VerificationDocumentRepository.
func NewVerificationDocumentRepository() *VerificationDocumentRepository {
	return &VerificationDocumentRepository{}
}

// GetByUserID retrieves all verification documents for a user.
func (r *VerificationDocumentRepository) GetByUserID(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) ([]*entity.VerificationDocument, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, user_id, document_type, storage_key, document_name,
		       submitted_at, created_at, updated_at
		FROM verification_documents
		WHERE user_id = $1
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("verification_document: get by user failed: %w", err)
	}
	defer rows.Close()

	var docs []*entity.VerificationDocument
	for rows.Next() {
		doc, scanErr := r.scanRow(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		docs = append(docs, doc)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("verification_document: scan failed: %w", rows.Err())
	}

	return docs, nil
}

// Create creates a new verification document.
func (r *VerificationDocumentRepository) Create(
	ctx context.Context,
	tx db.Tx,
	doc *entity.VerificationDocument,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO verification_documents (
			id, user_id, document_type, storage_key, document_name,
			submitted_at, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, doc.ID, doc.UserID, doc.DocumentType,
		nullableString(doc.StorageKey), doc.DocumentName,
		doc.SubmittedAt, doc.CreatedAt, doc.UpdatedAt)

	if err != nil {
		return fmt.Errorf("verification_document: create failed: %w", err)
	}

	return nil
}

// scanRow scans a verification document from a pgx.Rows cursor.
func (r *VerificationDocumentRepository) scanRow(rows pgx.Rows) (*entity.VerificationDocument, error) {
	var doc entity.VerificationDocument
	var storageKey *string

	err := rows.Scan(
		&doc.ID, &doc.UserID, &doc.DocumentType, &storageKey, &doc.DocumentName,
		&doc.SubmittedAt, &doc.CreatedAt, &doc.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("verification_document: scan row failed: %w", err)
	}

	if storageKey != nil {
		doc.StorageKey = *storageKey
	}

	return &doc, nil
}

// HasRequiredKYCEvidenceTx reports whether the user has both canonical
// evidence types. Approval must not proceed on an empty/incomplete evidence
// set. This is an existence check only; it does not introduce a document-level
// review authority.
func (r *VerificationDocumentRepository) HasRequiredKYCEvidenceTx(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (bool, error) {
	var complete bool
	err := tx.QueryRow(ctx, `
		SELECT COUNT(DISTINCT document_type) = 2
		FROM verification_documents
		WHERE user_id = $1
		  AND document_type IN ('identity_ktp', 'identity_selfie')
	`, userID).Scan(&complete)
	if err != nil {
		return false, fmt.Errorf("verification_document: evidence check failed: %w", err)
	}
	return complete, nil
}

// nullableString converts an empty string to nil for nullable TEXT columns.
func nullableString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
