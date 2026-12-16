package application

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/nikcrypto"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
)

// VerificationDocumentService handles verification document operations.
//
// KYC scope: identity_ktp + identity_selfie only.
// Business documents have been removed per owner decision; the canonical
// document_type_enum (baseline 000001) lists only these two types.
//
// NOTIFICATION CONTINUITY:
// Emits truthful outbox events for verification decision outcomes.
// All events are registered in notification_worker.go and produce
// CommerceCritical (push-capable) notifications to the user.
// NIKSubmitGuard is the early duplicate check used at submission. The final
// uniqueness guarantee is still enforced atomically at approval.
type NIKSubmitGuard interface {
	IsNIKBoundToOtherUserTx(ctx context.Context, tx db.Tx, fingerprint string, userID uuid.UUID) (bool, error)
}

type VerificationDocumentService struct {
	db         Transactor
	docRepo    *repository.VerificationDocumentRepository
	userRepo   *repository.UserVerificationRepository
	outboxRepo *outboxrepo.OutboxRepository

	nikCipher *nikcrypto.Cipher
	nikGuard  NIKSubmitGuard
}

// ErrKYCNotConfigured is returned when NIK protection keys are unavailable.
type ErrKYCNotConfigured struct{}

func (e *ErrKYCNotConfigured) Error() string {
	return "verification: NIK protection is not configured"
}

// ErrInvalidNIK is returned for a malformed NIK. It never carries the value.
type ErrInvalidNIK struct{}

func (e *ErrInvalidNIK) Error() string {
	return "verification: NIK must be exactly 16 digits"
}

// NewVerificationDocumentService creates a new VerificationDocumentService.
func NewVerificationDocumentService(
	db Transactor,
	docRepo *repository.VerificationDocumentRepository,
	userRepo *repository.UserVerificationRepository,
	outboxRepo *outboxrepo.OutboxRepository,
) *VerificationDocumentService {
	return &VerificationDocumentService{
		db:         db,
		docRepo:    docRepo,
		userRepo:   userRepo,
		outboxRepo: outboxRepo,
	}
}

// SetNIKProtection wires NIK encryption/fingerprinting and the early duplicate
// check. Verification submission fails closed when the cipher is not wired.
func (s *VerificationDocumentService) SetNIKProtection(cipher *nikcrypto.Cipher, guard NIKSubmitGuard) {
	s.nikCipher = cipher
	s.nikGuard = guard
}

// SubmitKYCDocuments submits the canonical minimal KYC evidence set —
// an identity_ktp document AND an identity_selfie document — in a single
// atomic transaction.
//
// Both documents must be uploaded to S3 via backend-issued presigned PUT URLs
// (POST /verification/documents/upload-url) before calling this method.
// The caller supplies only the S3 object keys (storage_key fields); no
// document_url is stored — admin reads generate short-lived presigned GET
// URLs on demand from the storage_key.
//
// The user-level lifecycle is driven to pending_review inside the same tx.
// Allowed source states: not_submitted, rejected, needs_resubmission.
// States pending_review / approved / suspended / revoked / under_investigation
// all reject new submissions (returned as InvalidTransitionError → 409 HTTP).
//
// NIK is normalized, encrypted, fingerprinted, and stored on the row while it
// is pending_review. The deterministic fingerprint is checked early against
// the permanent binding ledger; the final atomic guarantee is enforced at
// approval. There is NO document-level duplicate guard: the lifecycle is the
// single review authority.
//
// Emits the KYC submitted event (wire name seller.verification.submitted retained for notification
// worker compatibility; the subject is the user id).
func (s *VerificationDocumentService) SubmitKYCDocuments(
	ctx context.Context,
	userID uuid.UUID,
	fullName string,
	nationalID string,
	ktpStorageKey string,
	selfieStorageKey string,
) error {
	// Validate storage key ownership + document-type namespace before opening
	// a transaction. The backend is the sole key generator
	// (POST /verification/documents/upload-url embeds userID and docType in the
	// path), so a string-prefix check is sufficient to reject client-constructed
	// keys or cross-user keys.
	ktpPrefix := fmt.Sprintf("kyc/%s/identity_ktp/", userID.String())
	selfiePrefix := fmt.Sprintf("kyc/%s/identity_selfie/", userID.String())
	if !strings.HasPrefix(ktpStorageKey, ktpPrefix) {
		return fmt.Errorf("verification: ktp_storage_key namespace or ownership invalid")
	}
	if !strings.HasPrefix(selfieStorageKey, selfiePrefix) {
		return fmt.Errorf("verification: selfie_storage_key namespace or ownership invalid")
	}

	if s.nikCipher == nil {
		return &ErrKYCNotConfigured{}
	}
	nik, err := nikcrypto.NormalizeNIK(nationalID)
	if err != nil {
		return &ErrInvalidNIK{}
	}
	ciphertext, nonce, err := s.nikCipher.EncryptNIK(nik)
	if err != nil {
		return fmt.Errorf("verification: encrypt NIK failed: %w", err)
	}
	fingerprint := s.nikCipher.Fingerprint(nik)
	last4 := nikcrypto.Last4(nik)

	return s.db.WithTx(ctx, func(tx db.Tx) error {
		// Early duplicate feedback. This is deliberately not the final
		// guarantee: two pending submissions may race, so approval re-checks
		// under the permanent binding PRIMARY KEY.
		if s.nikGuard != nil {
			bound, err := s.nikGuard.IsNIKBoundToOtherUserTx(ctx, tx, fingerprint, userID)
			if err != nil {
				return fmt.Errorf("verification: NIK duplicate check failed: %w", err)
			}
			if bound {
				return &ErrNIKAlreadyVerified{}
			}
		}

		// Drive the user-level lifecycle BEFORE persisting documents so any
		// invalid-transition error short-circuits without leaving orphan rows.
		if err := s.driveUserLifecycleSubmitTx(ctx, tx, userID); err != nil {
			return err
		}

		if err := s.userRepo.SetPendingNIKTx(
			ctx, tx, userID, ciphertext, nonce, fingerprint, last4, time.Now(),
		); err != nil {
			return err
		}

		// Create KTP document (storage_key only; admin reads via presigned GET).
		ktpDoc := entity.NewVerificationDocument(
			userID,
			entity.DocumentTypeIdentityKTP,
			ktpStorageKey,
			fmt.Sprintf("KTP_%s", fullName),
		)
		if err := s.docRepo.Create(ctx, tx, ktpDoc); err != nil {
			return fmt.Errorf("verification: create KTP document failed: %w", err)
		}

		// Create selfie document.
		selfieDoc := entity.NewVerificationDocument(
			userID,
			entity.DocumentTypeIdentitySelfie,
			selfieStorageKey,
			fmt.Sprintf("Selfie_%s", fullName),
		)
		if err := s.docRepo.Create(ctx, tx, selfieDoc); err != nil {
			return fmt.Errorf("verification: create selfie document failed: %w", err)
		}

		return nil
	})
}

// ListDocuments retrieves all verification documents for a user.
func (s *VerificationDocumentService) ListDocuments(
	ctx context.Context,
	userID uuid.UUID,
) ([]*entity.VerificationDocument, error) {
	var docs []*entity.VerificationDocument
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		docs, err = s.docRepo.GetByUserID(ctx, tx, userID)
		return err
	})

	if err != nil {
		return nil, err
	}

	return docs, nil
}

// driveUserLifecycleSubmitTx transitions the user_verifications row to
// pending_review via the canonical entity.Submit state machine and emits
// the KYC submitted outbox event in the same tx.
//
// Allowed source states: not_submitted, rejected, needs_resubmission.
// Any other state returns InvalidTransitionError → 409 at the HTTP layer.
//
// If the user has no lifecycle row, creates one defensively.
func (s *VerificationDocumentService) driveUserLifecycleSubmitTx(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) error {
	v, err := s.userRepo.GetForUpdate(ctx, tx, userID)
	if err != nil {
		return fmt.Errorf("verification: get user lifecycle for update: %w", err)
	}

	if v == nil {
		v = entity.NewUserVerification(userID)
		if err := v.Submit(); err != nil {
			return err
		}
		if err := s.userRepo.Create(ctx, tx, v); err != nil {
			return err
		}
	} else {
		if err := v.Submit(); err != nil {
			return err
		}
		if err := s.userRepo.Update(ctx, tx, v); err != nil {
			return err
		}
	}

	if s.outboxRepo != nil {
		// seller_id is the protected notification-worker wire contract; the
		// subject of the event is the global user id.
		payload := map[string]interface{}{
			"seller_id": userID.String(),
			"status":    string(v.Status),
		}
		payloadBytes, _ := json.Marshal(payload)
		_ = s.outboxRepo.InsertEvent(ctx, tx, EventUserVerificationSubmitted, userID, payloadBytes)
	}

	return nil
}
