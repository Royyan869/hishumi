package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/moderation/entity"
	"github.com/hishumi/backend/internal/governance/moderation/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
)

// Transactor represents the ability to execute functions within transactions.
type Transactor interface {
	WithTx(ctx context.Context, fn func(tx db.Tx) error) error
}

// OutboxInserter is declared in decision_service.go (same contract).
// Satisfied by *outboxRepo.OutboxRepository.

// Canonical outbox event emitted when a Report is durably stored.
const EventReportSubmitted = "moderation.report.submitted"

// reportSubmittedPayload is the metadata-minimum outbox payload for a new
// Report. Owner rule (Phase 2B): no reason_note (free text), no evidence
// snapshot, no reporter identity — only routing metadata + deep-link keys.
type reportSubmittedPayload struct {
	ReportID    string `json:"report_id"`
	CaseID      string `json:"case_id"`
	SubjectType string `json:"subject_type"`
	ReasonCode  string `json:"reason_code"`
	CreatedAt   string `json:"created_at"`
}

// ReportService is the canonical Report intake service.
//
// SLICE 2+3: The single authority for Report creation. It replaces the rejected
// CreateCase → GovernanceCase → moderation_cases intake path.
//
// Report is an immutable historical intake record: after creation there is no
// update path for reporter_id, subject_type, subject_id, reason_code,
// reason_note, evidence_snapshot, or created_at.
//
// SLICE 3: Report creation atomically correlates to a Case. The Case is
// found or created within the same transaction as the Report insert.
type ReportService struct {
	db         Transactor
	repo       repository.ReportRepository
	caseRepo   repository.CaseRepository
	outboxRepo OutboxInserter
}

// NewReportService creates the canonical Report service.
func NewReportService(db Transactor, repo repository.ReportRepository, caseRepo repository.CaseRepository, outboxRepo OutboxInserter) *ReportService {
	return &ReportService{db: db, repo: repo, caseRepo: caseRepo, outboxRepo: outboxRepo}
}

// CreateReportInput is the validated input for creating a Report.
type CreateReportInput struct {
	ReporterID  uuid.UUID
	SubjectType entity.ReportTargetType
	SubjectID   uuid.UUID
	ReasonCode  entity.ReportReasonCode
	ReasonNote  *string
}

// CreateReport creates a new immutable Report.
//
// Business rules:
//   - Subject type must be canonical (content|comment|for_sale|auction|user).
//     chat_message and fixed_price_sale are rejected.
//   - reason_code must be from the locked taxonomy.
//   - reason_note is optional free text (NOT a replacement for reason_code).
//   - The subject must exist in its canonical target domain
//     (application-level existence validation — polymorphic, no single FK).
//   - Self-report is DENIED (Owner decision, Business Truth §6): a user may
//     not report their own content/comment/for_sale/auction/profile.
//   - Same reporter + same subject → duplicate rejected (DB unique index is
//     the race-safe final guard; ErrDuplicateReport for early UX).
//   - Different reporter + same subject → valid.
//
// SLICE 3: Report creation atomically correlates to a Case. The Case is
// found (if open exists) or created (if none) within the same transaction.
func (s *ReportService) CreateReport(ctx context.Context, input CreateReportInput) (*entity.Report, error) {
	// Canonical target type validation (backend is the authority).
	if !input.SubjectType.IsValid() {
		return nil, &entity.ErrInvalidReportTarget{SubjectType: string(input.SubjectType)}
	}

	// Locked reason taxonomy validation (backend is the authority).
	if !input.ReasonCode.IsValid() {
		return nil, &entity.ErrInvalidReasonCode{ReasonCode: string(input.ReasonCode)}
	}

	var report *entity.Report
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Validate subject existence + build the minimal immutable evidence
		// snapshot of the subject at report time.
		snapshot, err := s.repo.ValidateTarget(ctx, tx, input.SubjectType, input.SubjectID)
		if err != nil {
			var notFound *repository.ErrReportTargetNotFound
			if errors.As(err, &notFound) {
				return err
			}
			return fmt.Errorf("failed to validate report target: %w", err)
		}

		// Self-report DENY (Owner decision, Business Truth §6).
		// A user may not report their own subject.
		if snapshot.AuthorID != "" && snapshot.AuthorID == input.ReporterID.String() {
			return &ErrSelfReportDenied{SubjectType: input.SubjectType}
		}

		// Early duplicate check for UX; the unique index remains the final guard.
		hasReported, err := s.repo.HasUserReported(ctx, tx, input.ReporterID, input.SubjectType, input.SubjectID)
		if err != nil {
			return fmt.Errorf("failed to check existing report: %w", err)
		}
		if hasReported {
			return &repository.ErrDuplicateReport{
				ReporterID:  input.ReporterID,
				SubjectType: input.SubjectType,
				SubjectID:   input.SubjectID,
			}
		}

		// SLICE 3: Find or create Case for this subject.
		// This happens WITHIN the same transaction as Report insert,
		// ensuring atomicity: Report + Case correlation is all-or-nothing.
		kase, err := s.caseRepo.FindOrCreateOpenCase(ctx, tx, input.SubjectType, input.SubjectID)
		if err != nil {
			return fmt.Errorf("failed to correlate case: %w", err)
		}

		report = entity.NewReport(
			input.ReporterID,
			input.SubjectType,
			input.SubjectID,
			input.ReasonCode,
			input.ReasonNote,
			snapshot,
		)
		// Set CaseID before insert — Report is immutable after insert.
		report.CaseID = &kase.ID

		if err := s.repo.Create(ctx, tx, report); err != nil {
			return err
		}

		// Phase 2B: emit moderation.report.submitted atomically with the Report
		// insert. The outbox row commits only if the Report commits; a failed
		// transaction produces no event. Idempotency key is the stable
		// report ID (one submission → one event).
		if s.outboxRepo != nil {
			outPayload, err := json.Marshal(reportSubmittedPayload{
				ReportID:    report.ID.String(),
				CaseID:      kase.ID.String(),
				SubjectType: string(report.SubjectType),
				ReasonCode:  string(report.ReasonCode),
				CreatedAt:   report.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
			})
			if err != nil {
				return fmt.Errorf("build report submitted payload failed: %w", err)
			}
			if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(EventReportSubmitted, report.ID, outPayload)); err != nil {
				return fmt.Errorf("insert report submitted outbox event failed: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}

// GetReport retrieves a Report by ID. Returns (nil, nil) when not found.
func (s *ReportService) GetReport(ctx context.Context, reportID uuid.UUID) (*entity.Report, error) {
	var report *entity.Report
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		report, err = s.repo.GetByID(ctx, tx, reportID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}

// ListReportsByReporter retrieves Reports created by a specific reporter.
func (s *ReportService) ListReportsByReporter(ctx context.Context, reporterID uuid.UUID, limit, offset int) ([]*entity.Report, error) {
	var reports []*entity.Report
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		reports, err = s.repo.ListByReporter(ctx, tx, reporterID, limit, offset)
		return err
	})
	if err != nil {
		return nil, err
	}
	return reports, nil
}

// ErrSelfReportDenied is returned when a user tries to report their own subject.
// Owner decision (Business Truth §6): self-report is DENIED for v1.
type ErrSelfReportDenied struct {
	SubjectType entity.ReportTargetType
}

func (e *ErrSelfReportDenied) Error() string {
	return "you cannot report your own " + string(e.SubjectType)
}

// IsDuplicateReport reports whether err is a duplicate-report domain error.
func IsDuplicateReport(err error) bool {
	if err == nil {
		return false
	}
	var dup *repository.ErrDuplicateReport
	if errors.As(err, &dup) {
		return true
	}
	return strings.Contains(err.Error(), "already reported")
}
