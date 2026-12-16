package application

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
	deliveryentity "github.com/hishumi/backend/internal/pricing/promotion/delivery/entity"
	deliveryRepo "github.com/hishumi/backend/internal/pricing/promotion/delivery/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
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

// RecordQualifiedView is the ONLY production path that creates a billable
// Qualified Viewable Impression and moves promotion money.
//
// Pre-flight reads (pool): ticket ownership + idempotent QVI + target
// operability. The transaction then re-validates everything that can move
// money under the canonical lock order contract -> ticket -> allocation.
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
		return existing, true, nil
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

	var qualified *deliveryentity.QualifiedImpression
	var duplicate bool
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		// Cutover freeze: first lock in the transaction.
		if err := cutover.AssertWritable(ctx, tx); err != nil {
			return err
		}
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
		// its stored kind is the authority. External bills external_creative;
		// internal bills for_sale/auction. The placement must also accept the
		// ticket's target type.
		if !promoentity.IsBillableForContractKind(string(c.Kind), ticket.TargetType) {
			return ErrTargetTypeNotBillable
		}
		if !placementAcceptsTarget(ticket.Placement, string(ticket.TargetType)) {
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

		if err := s.finance.RecordQualifiedImpression(ctx, tx, qi.ID, c.ID, c.SellerID, charge); err != nil {
			return fmt.Errorf("promotion qualified view charge failed: %w", err)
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
	return qualified, duplicate, nil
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
