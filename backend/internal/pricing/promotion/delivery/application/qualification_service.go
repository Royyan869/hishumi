package application

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/finance"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	deliveryentity "github.com/hishumi/backend/internal/pricing/promotion/delivery/entity"
	deliveryRepo "github.com/hishumi/backend/internal/pricing/promotion/delivery/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/internal/pricing/promotion/promotionlock"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

const (
	qualificationProcessStatusPending   = "pending"
	qualificationProcessStatusCompleted = "completed"
	qualificationProcessKind            = "qualification_charge"
	qualificationEventType              = "promotion.qualified_impression.recorded"
)

// RecordQualifiedViewInput is the QVI financial command. The client supplies
// ONLY evidence; contract, target, viewer, surface, and placement are derived
// from the server-issued ticket.
type RecordQualifiedViewInput struct {
	TicketID           uuid.UUID
	ViewerID           uuid.UUID
	EvidenceID         uuid.UUID
	MinVisibleFraction float64
	ContinuousMS       int64
	SampleCount        int
}

// QviRecorder is the financial qualification surface. It is intentionally
// separate from TicketIssuer so inclusion paths cannot call it.
type QviRecorder interface {
	RecordQualifiedView(ctx context.Context, input RecordQualifiedViewInput) (*deliveryentity.QualifiedImpression, bool, error)
}

var _ QviRecorder = (*DeliveryService)(nil)

type qualificationProcess struct {
	ID                    uuid.UUID
	TicketID              uuid.UUID
	QualifiedImpressionID uuid.UUID
	ContractID            uuid.UUID
	SellerID              uuid.UUID
	ChargeRupiah          int64
	IdempotencyKey        string
	Status                string
	Attempts              int
	LastError             string
	NextAttemptAt         time.Time
}

const qualificationProcessColumns = `id, ticket_id, qualified_impression_id, contract_id, seller_id,
	charge_rupiah, idempotency_key, status, attempts, COALESCE(last_error, ''), next_attempt_at`

func scanQualificationProcess(row interface{ Scan(...any) error }) (*qualificationProcess, error) {
	var p qualificationProcess
	err := row.Scan(
		&p.ID, &p.TicketID, &p.QualifiedImpressionID, &p.ContractID, &p.SellerID,
		&p.ChargeRupiah, &p.IdempotencyKey, &p.Status, &p.Attempts, &p.LastError, &p.NextAttemptAt,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// RecordQualifiedView is the ONLY production path that creates a billable
// Qualified Viewable Impression and coordinates its promotion charge.
//
// Boundary: the Promotion-local transaction writes the Qualified Impression,
// consumed ticket, durable qualification process, transactional outbox event,
// and mandatory audit record atomically. Finance then books the ledger charge
// in its own local transaction through QualificationFinancePort using the
// Qualified Impression id as idempotency identity. A pending process is
// retried by ProcessDueQualificationProcesses after restart/failure.
func (s *DeliveryService) RecordQualifiedView(
	ctx context.Context,
	input RecordQualifiedViewInput,
) (*deliveryentity.QualifiedImpression, bool, error) {
	if input.TicketID == uuid.Nil {
		return nil, false, fmt.Errorf("RecordQualifiedView: ticket_id required")
	}
	if input.ViewerID == uuid.Nil {
		return nil, false, fmt.Errorf("RecordQualifiedView: viewer_id required")
	}
	if input.EvidenceID == uuid.Nil {
		return nil, false, fmt.Errorf("RecordQualifiedView: evidence_id required")
	}
	if err := validateEvidence(input.MinVisibleFraction, input.ContinuousMS, input.SampleCount); err != nil {
		return nil, false, err
	}

	// Pre-flight: resolve the ticket through the pool and enforce viewer
	// ownership BEFORE any idempotent QVI lookup. Knowing a ticket id must
	// never let another viewer read/claim its QVI.
	probe, err := s.tickets.ReadTicket(ctx, input.TicketID)
	if err != nil {
		if errors.Is(err, deliveryRepo.ErrTicketNotFound) {
			return nil, false, ErrTicketNotFound
		}
		return nil, false, err
	}
	if probe.ViewerID != input.ViewerID {
		return nil, false, ErrTicketViewerMismatch
	}

	existing, err := s.tickets.ReadQualifiedImpressionByTicket(ctx, input.TicketID)
	if err == nil {
		return s.completeExistingQualification(ctx, existing)
	}
	if !errors.Is(err, deliveryRepo.ErrQualifiedImpressionNotFound) {
		return nil, false, fmt.Errorf("read existing qualified impression: %w", err)
	}

	// Canonical target eligibility pre-flight (pool read, outside the tx).
	operable, reason, err := s.eligibility.CheckOperability(ctx, probe.TargetType, &probe.TargetID)
	if err != nil {
		return nil, false, fmt.Errorf("target eligibility check failed: %w", err)
	}
	if !operable {
		return nil, false, &ErrTargetIneligible{Reason: reason}
	}

	// Serialize every qualification/charge of this contract with finalization
	// and funding lifecycle processes via the durable per-contract lease.
	lockOwner, err := promotionlock.Acquire(ctx, s.db, probe.ContractID, qualificationProcessKind, 5*time.Second)
	if err != nil {
		return nil, false, err
	}
	defer promotionlock.Release(ctx, s.db, probe.ContractID, lockOwner)

	// Re-check under the lease: a concurrent request may have committed the QVI
	// while this caller waited for the contract lock.
	var lockedExisting *deliveryentity.QualifiedImpression
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		q, err := s.tickets.GetQualifiedImpressionByTicket(ctx, tx, input.TicketID)
		if err == nil {
			lockedExisting = q
			return nil
		}
		if errors.Is(err, deliveryRepo.ErrQualifiedImpressionNotFound) {
			return nil
		}
		return err
	}); err != nil {
		return nil, false, err
	}
	if lockedExisting != nil {
		return s.completeExistingQualificationLocked(ctx, lockedExisting)
	}

	// Allocation sufficiency pre-check through the Finance query port. This is
	// the same pre-delivery rejection semantic as before; the authoritative
	// check remains Finance's locked local charge command. Obvious non-billable
	// states skip the pre-check so the canonical local validation error keeps
	// precedence (e.g. invalidated ticket / finalized contract / expired ticket).
	var sellerID uuid.UUID
	var prospectiveCharge int64
	skipPrecheck := false
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		ticket, err := s.tickets.GetByID(ctx, tx, input.TicketID)
		if err != nil {
			return err
		}
		c, err := s.contracts.GetByID(ctx, tx, probe.ContractID)
		if err != nil {
			return err
		}
		if !ticket.Status.CanQualify() || !c.Status.IsDelivering() ||
			ticket.Surface != SurfaceFeed && ticket.Surface != SurfaceMarketplace {
			skipPrecheck = true
			return nil
		}
		if _, ok := V1Placements[ticket.Placement]; !ok {
			skipPrecheck = true
			return nil
		}
		now, err := s.contracts.GetDBTime(ctx, tx)
		if err != nil {
			return err
		}
		if ticket.ExpiresAt.IsZero() || !ticket.ExpiresAt.After(now) {
			skipPrecheck = true
			return nil
		}
		if c.PlannedFinish.IsZero() || !now.Before(c.PlannedFinish) {
			skipPrecheck = true
			return nil
		}
		n, err := s.tickets.CountQualifiedImpressions(ctx, tx, c.ID)
		if err != nil {
			return fmt.Errorf("count qualified impressions: %w", err)
		}
		charge, err := finance.PromotionCharge(n+1, c.CPMRupiah)
		if err != nil {
			return fmt.Errorf("compute promotion charge: %w", err)
		}
		sellerID = c.SellerID
		prospectiveCharge = charge
		return nil
	}); err != nil {
		return nil, false, err
	}
	if !skipPrecheck && prospectiveCharge > 0 {
		balance, err := s.finance.PromotionAllocationBalance(ctx, probe.ContractID, sellerID)
		if err != nil {
			return nil, false, fmt.Errorf("read promotion allocation balance: %w", err)
		}
		if balance < prospectiveCharge {
			return nil, false, financeapp.ErrPromotionAllocationInsufficient
		}
	}

	var qualified *deliveryentity.QualifiedImpression
	var process *qualificationProcess
	var duplicate bool
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		enabled, err := s.promotionDeliveryEnabled(ctx, tx)
		if err != nil {
			return err
		}
		if !enabled {
			return ErrDeliveryDisabled
		}

		// Discover the contract id without a lock; ticket contract_id is
		// immutable. All money validation reads the locked row below.
		probe, err := s.tickets.GetByID(ctx, tx, input.TicketID)
		if err != nil {
			if errors.Is(err, deliveryRepo.ErrTicketNotFound) {
				return ErrTicketNotFound
			}
			return err
		}

		// Lock order step 1: contract first.
		c, err := s.contracts.GetForUpdate(ctx, tx, probe.ContractID)
		if err != nil {
			return err
		}
		now, err := s.contracts.GetDBTime(ctx, tx)
		if err != nil {
			return fmt.Errorf("read db time: %w", err)
		}

		// Lock order step 2: ticket. All validation reads this locked row.
		ticket, err := s.tickets.GetForUpdate(ctx, tx, input.TicketID)
		if err != nil {
			if errors.Is(err, deliveryRepo.ErrTicketNotFound) {
				return ErrTicketNotFound
			}
			return err
		}

		if ticket.ViewerID != input.ViewerID {
			return ErrTicketViewerMismatch
		}

		if !ticket.Status.CanQualify() {
			if ticket.Status == deliveryentity.TicketStatusConsumed {
				existing, err := s.tickets.GetQualifiedImpressionByTicket(ctx, tx, ticket.ID)
				if err == nil {
					qualified = existing
					duplicate = true
					return nil
				}
				if !errors.Is(err, deliveryRepo.ErrQualifiedImpressionNotFound) {
					return fmt.Errorf("resolve consumed ticket QVI: %w", err)
				}
			}
			return ErrTicketNotIssued
		}

		if ticket.Surface != SurfaceFeed && ticket.Surface != SurfaceMarketplace {
			return ErrPlacementNotBillable
		}
		if _, ok := V1Placements[ticket.Placement]; !ok {
			return ErrPlacementNotBillable
		}
		// KIND-AWARE BILLABILITY: the contract was loaded FOR UPDATE above, so
		// its stored kind is the authority. External bills external_ad;
		// internal bills for_sale/auction. The placement must also accept the
		// ticket's target type.
		if !promoentity.IsBillableForContractKind(string(c.Kind), ticket.TargetType) {
			return ErrTargetTypeNotBillable
		}
		if !placementAcceptsTarget(ticket.Placement, string(ticket.TargetType)) {
			return ErrPlacementNotBillable
		}
		if c.Placement != "" && ticket.Placement != c.Placement {
			return ErrPlacementNotBillable
		}
		if !ticket.ExpiresAt.After(now) {
			return ErrTicketExpired
		}
		if err := validateEvidence(input.MinVisibleFraction, input.ContinuousMS, input.SampleCount); err != nil {
			return err
		}
		serverElapsed := now.Sub(ticket.IssuedAt)
		if serverElapsed < time.Second {
			return ErrEvidenceInsufficient
		}
		if input.ContinuousMS > serverElapsed.Milliseconds() {
			// The client cannot claim more continuous visibility than the
			// server-observed lifetime of the ticket. This is the server-side
			// bound on untrusted client duration; client timestamps are never
			// accepted.
			return ErrEvidenceInsufficient
		}
		if ticket.ViewerID == c.SellerID {
			return ErrTicketSelfDelivery
		}
		eligible, err := s.viewerRelationshipEligible(ctx, tx, ticket.ViewerID, c.SellerID)
		if err != nil {
			return err
		}
		if !eligible {
			return ErrViewerIneligible
		}
		if !c.Status.IsDelivering() {
			return ErrContractNotActive
		}
		if c.PlannedFinish.IsZero() || !now.Before(c.PlannedFinish) {
			return ErrContractNotActive
		}

		operable, reason, err := s.eligibility.CheckOperabilityTx(ctx, tx, now, ticket.TargetType, &ticket.TargetID)
		if err != nil {
			return fmt.Errorf("target eligibility tx revalidation failed: %w", err)
		}
		if !operable {
			return &ErrTargetIneligible{Reason: reason}
		}

		if s.geographies != nil {
			viewerCityID, viewerHasPrimary, _ := s.resolveViewerCityTx(ctx, tx, ticket.ViewerID)
			eligible, err := s.isGeographicallyEligible(ctx, tx, c.ID, viewerCityID, viewerHasPrimary)
			if err != nil {
				return err
			}
			if !eligible {
				return ErrGeoIneligible
			}
		}

		n, err := s.tickets.CountQualifiedImpressions(ctx, tx, c.ID)
		if err != nil {
			return fmt.Errorf("count qualified impressions: %w", err)
		}
		n++

		charge, err := finance.PromotionCharge(n, c.CPMRupiah)
		if err != nil {
			return fmt.Errorf("compute promotion charge: %w", err)
		}

		qi := &deliveryentity.QualifiedImpression{
			ID:                  uuid.New(),
			TicketID:            ticket.ID,
			ContractID:          c.ID,
			AllocationAccountID: c.AllocationAccountID,
			TargetType:          ticket.TargetType,
			TargetID:            ticket.TargetID,
			Surface:             ticket.Surface,
			Placement:           ticket.Placement,
			EvidenceID:          input.EvidenceID,
			MinVisibleFraction:  input.MinVisibleFraction,
			ContinuousMS:        input.ContinuousMS,
			SampleCount:         input.SampleCount,
			SequenceN:           n,
			ChargeRupiah:        charge,
			ServerOccurredAt:    now,
			CreatedAt:           now,
		}
		if err := s.tickets.CreateQualifiedImpression(ctx, tx, qi); err != nil {
			if errors.Is(err, deliveryRepo.ErrQualifiedImpressionExists) {
				existing, readErr := s.tickets.GetQualifiedImpressionByTicket(ctx, tx, ticket.ID)
				if readErr == nil {
					qualified = existing
					duplicate = true
					return nil
				}
			}
			if errors.Is(err, deliveryRepo.ErrEvidenceAlreadyUsed) {
				return ErrEvidenceReplay
			}
			return fmt.Errorf("create qualified impression: %w", err)
		}

		proc, err := s.insertQualificationProcessTx(ctx, tx, qi, c.SellerID)
		if err != nil {
			return err
		}
		process = proc
		if err := s.emitQualifiedImpressionOutboxTx(ctx, tx, qi, c.SellerID); err != nil {
			return err
		}
		if err := s.recordQualificationAuditTx(ctx, tx, input.ViewerID, qi, c.SellerID); err != nil {
			return err
		}
		if err := s.tickets.MarkConsumed(ctx, tx, ticket.ID, now); err != nil {
			return err
		}

		qualified = qi
		s.log.Info("promotion_qualified_view_recorded",
			zap.String("qi_id", qi.ID.String()),
			zap.String("ticket_id", qi.TicketID.String()),
			zap.String("contract_id", qi.ContractID.String()),
			zap.String("surface", qi.Surface),
			zap.String("placement", qi.Placement),
			zap.Float64("min_visible_fraction", qi.MinVisibleFraction),
			zap.Int64("continuous_ms", qi.ContinuousMS),
			zap.Int("sample_count", qi.SampleCount),
			zap.Int64("sequence_n", qi.SequenceN),
			zap.Int64("charge_rupiah", qi.ChargeRupiah),
		)
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	if duplicate {
		return s.completeExistingQualificationLocked(ctx, qualified)
	}
	if process == nil {
		return nil, false, fmt.Errorf("RecordQualifiedView: qualification process was not created")
	}
	if err := s.completeQualificationCharge(ctx, process); err != nil {
		return nil, false, fmt.Errorf("promotion qualified view charge failed: %w", err)
	}
	return qualified, false, nil
}

func (s *DeliveryService) insertQualificationProcessTx(
	ctx context.Context,
	tx db.Tx,
	qi *deliveryentity.QualifiedImpression,
	sellerID uuid.UUID,
) (*qualificationProcess, error) {
	p := &qualificationProcess{
		ID:                    uuid.New(),
		TicketID:              qi.TicketID,
		QualifiedImpressionID: qi.ID,
		ContractID:            qi.ContractID,
		SellerID:              sellerID,
		ChargeRupiah:          qi.ChargeRupiah,
		IdempotencyKey:        "promotion_qi_process_" + qi.ID.String(),
		Status:                qualificationProcessStatusPending,
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO promotion_qualification_processes (
			id, ticket_id, qualified_impression_id, contract_id, seller_id,
			charge_rupiah, idempotency_key, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (qualified_impression_id) DO NOTHING
	`, p.ID, p.TicketID, p.QualifiedImpressionID, p.ContractID, p.SellerID,
		p.ChargeRupiah, p.IdempotencyKey, p.Status)
	if err != nil {
		return nil, fmt.Errorf("insert qualification process: %w", err)
	}
	if tag.RowsAffected() == 0 {
		existing, err := s.loadQualificationProcessByQIIDTx(ctx, tx, qi.ID)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			return nil, fmt.Errorf("insert qualification process: conflict without existing row")
		}
		return existing, nil
	}
	return p, nil
}

func (s *DeliveryService) emitQualifiedImpressionOutboxTx(
	ctx context.Context,
	tx db.Tx,
	qi *deliveryentity.QualifiedImpression,
	sellerID uuid.UUID,
) error {
	if s.outbox == nil {
		return errors.New("promotion delivery outbox is not configured")
	}
	payload := map[string]any{
		"qualified_impression_id": qi.ID.String(),
		"ticket_id":               qi.TicketID.String(),
		"contract_id":             qi.ContractID.String(),
		"seller_id":               sellerID.String(),
		"target_type":             string(qi.TargetType),
		"target_id":               qi.TargetID.String(),
		"surface":                 qi.Surface,
		"placement":               qi.Placement,
		"sequence_n":              qi.SequenceN,
		"charge_rupiah":           qi.ChargeRupiah,
		"occurred_at":             qi.ServerOccurredAt.UTC().Format(time.RFC3339),
	}
	if err := s.outbox.Append(ctx, tx, outboxpkg.NewEnvelope(qualificationEventType, qi.ID, payload)); err != nil {
		return fmt.Errorf("append %s outbox event: %w", qualificationEventType, err)
	}
	return nil
}

func (s *DeliveryService) recordQualificationAuditTx(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	qi *deliveryentity.QualifiedImpression,
	sellerID uuid.UUID,
) error {
	if s.auditPort == nil {
		return errors.New("promotion qualification audit port is not configured")
	}
	entry := audit.UserEntry(
		viewerID,
		audit.ActionPromotionQualifiedImpressionRecord,
		audit.TargetTypePromotionQualifiedImpression,
		qi.ID,
		map[string]any{
			"ticket_id":            qi.TicketID.String(),
			"contract_id":          qi.ContractID.String(),
			"seller_id":            sellerID.String(),
			"target_type":          string(qi.TargetType),
			"target_id":            qi.TargetID.String(),
			"surface":              qi.Surface,
			"placement":            qi.Placement,
			"evidence_id":          qi.EvidenceID.String(),
			"min_visible_fraction": qi.MinVisibleFraction,
			"continuous_ms":        qi.ContinuousMS,
			"sample_count":         qi.SampleCount,
			"sequence_n":           qi.SequenceN,
			"charge_rupiah":        qi.ChargeRupiah,
		},
	)
	entry.SourceDomain = "pricing.promotion"
	if err := s.auditPort.RecordTx(ctx, tx, entry); err != nil {
		return fmt.Errorf("audit promotion qualified impression: %w", err)
	}
	return nil
}

func (s *DeliveryService) loadQualificationProcessByIDTx(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
) (*qualificationProcess, error) {
	p, err := scanQualificationProcess(tx.QueryRow(ctx, `
		SELECT `+qualificationProcessColumns+`
		FROM promotion_qualification_processes WHERE id = $1
	`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("load qualification process: %w", err)
	}
	return p, nil
}

func (s *DeliveryService) loadQualificationProcessByQIIDTx(
	ctx context.Context,
	tx db.Tx,
	qiID uuid.UUID,
) (*qualificationProcess, error) {
	p, err := scanQualificationProcess(tx.QueryRow(ctx, `
		SELECT `+qualificationProcessColumns+`
		FROM promotion_qualification_processes WHERE qualified_impression_id = $1
	`, qiID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("load qualification process by qi: %w", err)
	}
	return p, nil
}

func (s *DeliveryService) loadQualificationProcessByID(ctx context.Context, id uuid.UUID) (*qualificationProcess, error) {
	var out *qualificationProcess
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		p, err := s.loadQualificationProcessByIDTx(ctx, tx, id)
		if err != nil {
			return err
		}
		out = p
		return nil
	})
	return out, err
}

func (s *DeliveryService) ensureQualificationProcessForExisting(
	ctx context.Context,
	qi *deliveryentity.QualifiedImpression,
) (*qualificationProcess, error) {
	var out *qualificationProcess
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		p, err := s.loadQualificationProcessByQIIDTx(ctx, tx, qi.ID)
		if err != nil {
			return err
		}
		if p != nil {
			out = p
			return nil
		}
		c, err := s.contracts.GetByID(ctx, tx, qi.ContractID)
		if err != nil {
			return fmt.Errorf("load contract for qualification process: %w", err)
		}
		p, err = s.insertQualificationProcessTx(ctx, tx, qi, c.SellerID)
		if err != nil {
			return err
		}
		out = p
		return nil
	})
	return out, err
}

func (s *DeliveryService) completeExistingQualification(
	ctx context.Context,
	qi *deliveryentity.QualifiedImpression,
) (*deliveryentity.QualifiedImpression, bool, error) {
	lockOwner, err := promotionlock.Acquire(ctx, s.db, qi.ContractID, qualificationProcessKind, 5*time.Second)
	if err != nil {
		return nil, false, err
	}
	defer promotionlock.Release(ctx, s.db, qi.ContractID, lockOwner)
	return s.completeExistingQualificationLocked(ctx, qi)
}

func (s *DeliveryService) completeExistingQualificationLocked(
	ctx context.Context,
	qi *deliveryentity.QualifiedImpression,
) (*deliveryentity.QualifiedImpression, bool, error) {
	proc, err := s.ensureQualificationProcessForExisting(ctx, qi)
	if err != nil {
		return nil, false, err
	}
	if proc.Status == qualificationProcessStatusCompleted {
		return qi, true, nil
	}
	if proc.Status != qualificationProcessStatusPending {
		return nil, false, fmt.Errorf("qualification process %s is in terminal status %s", proc.ID, proc.Status)
	}
	if err := s.completeQualificationCharge(ctx, proc); err != nil {
		return nil, false, fmt.Errorf("promotion qualified view charge failed: %w", err)
	}
	return qi, true, nil
}

func (s *DeliveryService) completeQualificationCharge(ctx context.Context, proc *qualificationProcess) error {
	if proc == nil {
		return errors.New("qualification process is nil")
	}
	if proc.ChargeRupiah > 0 {
		if err := s.finance.RecordQualifiedImpressionLocal(
			ctx, proc.QualifiedImpressionID, proc.ContractID, proc.SellerID, proc.ChargeRupiah,
		); err != nil {
			s.recordQualificationFailure(ctx, proc.ID, err)
			return err
		}
	}
	if err := s.markQualificationProcessCompleted(ctx, proc.ID); err != nil {
		s.recordQualificationFailure(ctx, proc.ID, err)
		return err
	}
	return nil
}

func (s *DeliveryService) markQualificationProcessCompleted(ctx context.Context, id uuid.UUID) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE promotion_qualification_processes
			SET status = $2, last_error = NULL, updated_at = clock_timestamp()
			WHERE id = $1 AND status = $3
		`, id, qualificationProcessStatusCompleted, qualificationProcessStatusPending)
		if err != nil {
			return fmt.Errorf("mark qualification process completed: %w", err)
		}
		if tag.RowsAffected() > 0 {
			return nil
		}
		var status string
		if err := tx.QueryRow(ctx, `
			SELECT status FROM promotion_qualification_processes WHERE id = $1
		`, id).Scan(&status); err != nil {
			return fmt.Errorf("load qualification process status: %w", err)
		}
		if status == qualificationProcessStatusCompleted {
			return nil
		}
		return fmt.Errorf("qualification process %s is not pending (status %s)", id, status)
	})
}

func (s *DeliveryService) recordQualificationFailure(ctx context.Context, id uuid.UUID, cause error) {
	msg := ""
	if cause != nil {
		msg = cause.Error()
	}
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE promotion_qualification_processes
			SET attempts = attempts + 1,
			    last_error = $2,
			    next_attempt_at = clock_timestamp(),
			    updated_at = clock_timestamp()
			WHERE id = $1 AND status = $3
		`, id, msg, qualificationProcessStatusPending)
		return err
	}); err != nil {
		s.log.Warn("record qualification process failure failed",
			zap.String("process_id", id.String()),
			zap.Error(err),
		)
	}
}

// ProcessDueQualificationProcesses retries pending Qualified Impression charge
// processes from durable Promotion state. Finance's ledger idempotency key
// makes every retry a no-op after the charge already committed.
func (s *DeliveryService) ProcessDueQualificationProcesses(ctx context.Context, limit int) (int, int, error) {
	if limit <= 0 {
		limit = 50
	}
	var ids []uuid.UUID
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id
			FROM promotion_qualification_processes
			WHERE status = $1 AND next_attempt_at <= clock_timestamp()
			ORDER BY next_attempt_at ASC
			LIMIT $2
		`, qualificationProcessStatusPending, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return rows.Err()
	}); err != nil {
		return 0, 0, err
	}
	processed, failed := 0, 0
	for _, id := range ids {
		processed++
		if err := s.resumeQualificationProcess(ctx, id); err != nil {
			if errors.Is(err, promotionlock.ErrBusy) {
				continue
			}
			failed++
		}
	}
	return processed, failed, nil
}

func (s *DeliveryService) resumeQualificationProcess(ctx context.Context, id uuid.UUID) error {
	proc, err := s.loadQualificationProcessByID(ctx, id)
	if err != nil {
		return err
	}
	if proc == nil || proc.Status != qualificationProcessStatusPending {
		return nil
	}
	lockOwner, err := promotionlock.Acquire(ctx, s.db, proc.ContractID, qualificationProcessKind, 5*time.Second)
	if err != nil {
		return err
	}
	defer promotionlock.Release(ctx, s.db, proc.ContractID, lockOwner)

	proc, err = s.loadQualificationProcessByID(ctx, id)
	if err != nil {
		return err
	}
	if proc == nil || proc.Status != qualificationProcessStatusPending {
		return nil
	}
	return s.completeQualificationCharge(ctx, proc)
}

func validateEvidence(minVisibleFraction float64, continuousMS int64, sampleCount int) error {
	if math.IsNaN(minVisibleFraction) || math.IsInf(minVisibleFraction, 0) {
		return ErrEvidenceInsufficient
	}
	if minVisibleFraction < 0.5 || minVisibleFraction > 1.0 {
		return ErrEvidenceInsufficient
	}
	if continuousMS < 1000 {
		return ErrEvidenceInsufficient
	}
	if sampleCount < 2 {
		return ErrEvidenceInsufficient
	}
	return nil
}
