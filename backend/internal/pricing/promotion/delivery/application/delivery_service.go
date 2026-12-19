// Package application implements the canonical Promotion delivery boundary:
// Delivery Ticket issuance (Model A Ã¢â‚¬â€ NO money movement) and server-side
// Qualification producing an immutable Qualified Impression whose exact
// charge flows through FinanceService (PROMOTION_ALLOCATION -> PLATFORM_REVENUE).
package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/internal/pkg/blockcheck"
	"github.com/hishumi/backend/internal/platform/featureflag"
	"github.com/hishumi/backend/internal/platform/outbox"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	contractapp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepo "github.com/hishumi/backend/internal/pricing/promotion/contract/repository"
	deliveryentity "github.com/hishumi/backend/internal/pricing/promotion/delivery/entity"
	deliveryRepo "github.com/hishumi/backend/internal/pricing/promotion/delivery/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// ============================================================================
// CANONICAL LOCK ORDER (single consistent order for every promotion path)
// ============================================================================
//
//	1. promotion_contracts row            (FOR UPDATE)
//	2. promotion_delivery_tickets row     (FOR UPDATE)
//	3. Finance-owned allocation account   (FOR UPDATE, inside FinanceService)
//	4. Finance-owned PROMOTION_CREDIT     (FOR UPDATE, release path only)
//
// Every promotion state transition (create, activate, finalize, issue,
// qualify) acquires the CONTRACT row lock first, so all transitions of one
// contract serialize on that row. Ticket rows are always locked after their
// contract; finance rows are always touched after the contract lock.
// Therefore no lock cycle exists between promotion paths, and the Qualify vs
// Finalize race resolves to exactly two legal outcomes:
//
//	Outcome A: qualify wins the contract lock -> charge commits -> finalize
//	           later reads the updated allocation and releases the exact
//	           remainder.
//	Outcome B: finalize wins the contract lock -> tickets invalidated +
//	           allocation released + status finalized -> qualify observes a
//	           non-active contract (or invalidated ticket) and never charges.
//
// There is NO outcome where a ticket charges after the allocation was
// released, because release and charge both require the contract lock first.
// ============================================================================

// DefaultTicketTTL is the server-derived expiry window for an issued ticket.
// Expiry is checked against the DB clock at qualification time; client
// timestamps are never trusted.
const DefaultTicketTTL = 15 * time.Minute

// V1 QVI scope: placements that may bill. Surface/placement are assigned by
// the backend bridge, never by the client.
//
// Feed was the only surface in the first release. Commerce (Marketplace For
// Sale / Auction) is now in V1 scope by Owner decision; the DB CHECKs in
// migration 000203 admit the same closed set.
const (
	SurfaceFeed        = "feed"
	PlacementFeedSlot1 = "feed_slot_1"
	PlacementFeedSlot2 = "feed_slot_2"

	SurfaceMarketplace          = "marketplace"
	PlacementMarketplaceForSale = "marketplace_for_sale"
	PlacementMarketplaceAuction = "marketplace_auction"

	SurfaceLegacy   = "legacy"
	PlacementLegacy = "legacy"
)

// V1Placements is the closed set of billable placements.
var V1Placements = map[string]struct{}{
	PlacementFeedSlot1:          {},
	PlacementFeedSlot2:          {},
	PlacementMarketplaceForSale: {},
	PlacementMarketplaceAuction: {},
}

// PlacementTargetTypes narrows which promoted targets may appear on a given
// placement. This is a rendering/type-safety rule, not a monetization rule: a
// For Sale card must never appear in the Auction tab, and vice versa. An
// external creative is eligible for BOTH commerce tabs because it is a
// generic business/brand/service ad, not a commerce listing.
var PlacementTargetTypes = map[string]map[string]struct{}{
	PlacementFeedSlot1:          {},
	PlacementFeedSlot2:          {},
	PlacementMarketplaceForSale: {string(promoentity.TargetTypeForSale): {}, string(promoentity.TargetTypeExternalAd): {}},
	PlacementMarketplaceAuction: {string(promoentity.TargetTypeAuction): {}, string(promoentity.TargetTypeExternalAd): {}},
}

// placementAcceptsTarget reports whether a placement may host a target type.
// An empty set means "no restriction" (feed accepts any billable kind-target
// pair).
func placementAcceptsTarget(placement, targetType string) bool {
	allowed, ok := PlacementTargetTypes[placement]
	if !ok || len(allowed) == 0 {
		return true
	}
	_, ok = allowed[targetType]
	return ok
}

// Domain errors.
var (
	// ErrContractNotActive is returned when a ticket is issued or qualified
	// against a contract that is not in the active state (finalized,
	// finalizing, prepared). Only active contracts may issue/qualify.
	ErrContractNotActive = errors.New("promotion contract is not active")

	// ErrTicketNotFound is returned when the ticket id does not exist.
	ErrTicketNotFound = errors.New("promotion delivery ticket not found")

	// ErrTicketNotIssued is returned when a ticket is not in the 'issued'
	// state (already consumed or invalidated). A consumed ticket is the
	// idempotent signal that its one Qualified Impression already exists.
	ErrTicketNotIssued = errors.New("promotion delivery ticket is not in issued state")

	// ErrTicketExpired is returned when a ticket's server-derived expiry has
	// passed at qualification time (DB clock authority).
	ErrTicketExpired = errors.New("promotion delivery ticket expired")

	// ErrTicketSelfDelivery is returned when the ticket's bound viewer is the
	// contract's seller: seller self-delivery is never billable.
	ErrTicketSelfDelivery = errors.New("seller self-delivery is not billable")

	// ErrDeliveryDisabled is returned when the platform-wide canonical config
	// gate disables promotion delivery.
	ErrDeliveryDisabled = errors.New("promotion delivery is disabled")

	// ErrPacingThrottled is returned when pacing envelope throttles issuance.
	ErrPacingThrottled = errors.New("promotion pacing throttled: over envelope")

	// ErrGeoIneligible is returned when viewer's canonical city is not in contract's allowed set.
	ErrGeoIneligible = errors.New("viewer geography ineligible for promotion contract")

	// ErrViewerIneligible is returned when the canonical viewer relationship
	// authority (block/mute) says the viewer must not receive promoted content
	// from the contract's seller. Ticket issuance and qualification both
	// refuse, so an ineligible viewer can never produce a billable delivery.
	ErrViewerIneligible = errors.New("viewer blocked or muted the promotion seller")

	// ErrTicketViewerMismatch is returned when the authenticated viewer does
	// not own the ticket. It is checked before any idempotent QVI lookup.
	ErrTicketViewerMismatch = errors.New("delivery ticket belongs to a different viewer")

	// ErrEvidenceInsufficient is returned when client viewability evidence is
	// malformed or does not meet the 50% / 1000ms baseline. Evidence is only
	// ever a claim; this error means the claim cannot even be considered.
	ErrEvidenceInsufficient = errors.New("viewability evidence does not meet the QVI baseline")

	// ErrEvidenceReplay is returned when the same evidence identity is used
	// for a different ticket.
	ErrEvidenceReplay = errors.New("viewability evidence already used for another ticket")

	// ErrPlacementNotBillable is returned when a ticket's surface/placement
	// is outside the V1 billable Feed placements.
	ErrPlacementNotBillable = errors.New("delivery placement is not billable in V1")

	// ErrTargetTypeNotBillable is returned when issuance is attempted for a
	// target type outside the V1 QVI scope (External Advertisement).
	ErrTargetTypeNotBillable = errors.New("target type is not billable in V1")

	// ErrAllocationExhausted is returned when ticket issuance is attempted for
	// an active contract with no funded allocation remaining. Issuance is the
	// pre-delivery gate; qualification remains the final financial authority.
	ErrAllocationExhausted = errors.New("promotion allocation is exhausted")
)

// ErrTargetIneligible is returned when the canonical commerce authority
// reports the ticket's target as no longer operable at qualification time.
type ErrTargetIneligible struct {
	Reason string
}

func (e *ErrTargetIneligible) Error() string {
	return fmt.Sprintf("promotion target ineligible: %s", e.Reason)
}

// IssueTicketInput captures the canonical ticket issuance inputs. Money rule
// (Model A): issuance moves NO money Ã¢â‚¬â€ no ledger transaction, no allocation
// reservation, no balance mutation.
type IssueTicketInput struct {
	ContractID uuid.UUID
	TargetType promoentity.TargetType
	TargetID   uuid.UUID
	// ViewerID binds the audience identity. It is NOT NULL: seller
	// self-delivery must be detectable at qualification.
	ViewerID uuid.UUID
	// Viewer geography Ã¢â‚¬â€ canonical primary address city_id, empty when viewer has no primary.
	ViewerCityID     string
	ViewerHasPrimary bool
	// Surface / Placement are server-assigned delivery context. V1 requires
	// SurfaceFeed and one of the V1 Feed placements.
	Surface   string
	Placement string
	// TTL is the server-derived ticket lifetime (expires_at = DB now + TTL).
	// Zero uses DefaultTicketTTL.
	TTL time.Duration
}

// QualificationFinancePort is the explicit consumer-side Finance contract for
// Qualified Impression charging. Every method executes inside Finance's own
// local transaction; Promotion never shares a database transaction with the
// ledger.
type QualificationFinancePort interface {
	PromotionAllocationBalance(ctx context.Context, contractID, sellerID uuid.UUID) (int64, error)
	PromotionAllocationBalanceByAccount(ctx context.Context, accountID uuid.UUID) (int64, error)
	RecordQualifiedImpressionLocal(ctx context.Context, qualifiedImpressionID, promotionID, sellerID uuid.UUID, charge int64) error
}

// OutboxInserter is the canonical transactional outbox boundary for delivery
// events written in the same Promotion-local transaction as the QVI state.
type OutboxInserter interface {
	Append(ctx context.Context, tx db.Tx, env outbox.Envelope) error
}

// DeliveryService owns the canonical ticket issuance and qualification
// boundary.
type DeliveryService struct {
	db           *db.DB
	contracts    contractRepo.Repository
	tickets      deliveryRepo.Repository
	geographies  contractRepo.ContractGeographyRepository
	finance      QualificationFinancePort
	featureFlags featureflag.Evaluator
	eligibility  TargetEligibility
	identity     identityquery.Reader
	outbox       OutboxInserter
	auditPort    audit.Port
	log          *zap.Logger
}

// TicketIssuer is the canonical Delivery Ticket issuance surface consumed by
// the presentation bridges (feed / search). It is implemented ONLY by
// DeliveryService. It deliberately exposes NO qualification method: inclusion
// paths cannot move money even by accident. `QviRecorder` is the separate
// financial command surface.
type TicketIssuer interface {
	IssueTicket(ctx context.Context, input IssueTicketInput) (*deliveryentity.DeliveryTicket, error)
}

// NewDeliveryService wires the canonical delivery service.
func NewDeliveryService(
	dbConn *db.DB,
	contracts contractRepo.Repository,
	tickets deliveryRepo.Repository,
	financeService *financeapp.FinanceService,
	featureFlags featureflag.Evaluator,
	eligibility TargetEligibility,
) *DeliveryService {
	if financeService != nil {
		financeService.SetDB(dbConn)
	}
	var outboxInserter OutboxInserter
	var auditPort audit.Port
	var identityReader identityquery.Reader
	if dbConn != nil {
		outboxInserter = outboxRepo.NewOutboxRepository(dbConn)
		auditPort = audit.NewSQLPortFromDB(dbConn)
		identityReader = identityquery.NewPostgresReader(dbConn)
	}
	return &DeliveryService{
		db:           dbConn,
		contracts:    contracts,
		tickets:      tickets,
		geographies:  nil,
		finance:      financeService,
		featureFlags: featureFlags,
		eligibility:  eligibility,
		identity:     identityReader,
		outbox:       outboxInserter,
		auditPort:    auditPort,
		log:          zap.NewNop(),
	}
}

// SetOutbox wires the canonical transactional outbox producer. Production
// must supply the canonical repository; the constructor defaults to the same
// DB-backed producer for integration/test compositions.
func (s *DeliveryService) SetOutbox(outbox OutboxInserter) {
	s.outbox = outbox
}

// SetAuditPort overrides the canonical AuditPort (tests/fakes). Production
// uses the DB-backed SQLPort created by the constructor.
func (s *DeliveryService) SetAuditPort(port audit.Port) {
	s.auditPort = port
}

// SetIdentityQuery overrides the Identity owner-domain query contract used for
// viewer geography resolution.
func (s *DeliveryService) SetIdentityQuery(reader identityquery.Reader) {
	s.identity = reader
}

// SetGeographyRepository wires the geography repository for geo eligibility.
func (s *DeliveryService) SetGeographyRepository(r contractRepo.ContractGeographyRepository) {
	s.geographies = r
}

// SetLogger wires a structured logger (optional).
func (s *DeliveryService) SetLogger(logger *zap.Logger) {
	if logger != nil {
		s.log = logger
	}
}

func (s *DeliveryService) promotionDeliveryEnabled(ctx context.Context, tx db.Tx) (bool, error) {
	if s.featureFlags == nil {
		return false, errors.New("delivery service feature flag evaluator is missing")
	}
	return s.featureFlags.Evaluate(ctx, tx, featureflag.FlagPromotionDeliveryEnabled)
}

func (s *DeliveryService) isGeographicallyEligible(ctx context.Context, tx db.Tx, contractID uuid.UUID, viewerCityID string, viewerHasPrimary bool) (bool, error) {
	if s.geographies == nil {
		return true, nil
	}
	hasRestriction, err := s.geographies.HasGeographicRestriction(ctx, tx, contractID)
	if err != nil {
		return false, err
	}
	if !hasRestriction {
		return true, nil
	}
	if !viewerHasPrimary || viewerCityID == "" {
		return false, nil
	}
	return s.geographies.IsCityAllowed(ctx, tx, contractID, viewerCityID)
}

func (s *DeliveryService) resolveViewerCityTx(ctx context.Context, tx db.Tx, viewerID uuid.UUID) (string, bool, error) {
	if viewerID == uuid.Nil || s.identity == nil {
		return "", false, nil
	}
	cityID, hasPrimary, err := s.identity.GetPrimaryCheckoutCity(ctx, tx, viewerID)
	if err != nil || !hasPrimary || cityID == "" {
		return "", false, nil
	}
	return cityID, true, nil
}

// viewerRelationshipEligible delegates the viewer<->seller block/mute verdict
// to the shared canonical authority. Promotion owns no block/mute rule; it
// only consumes the authority's answer. Errors are fail-closed for promotion
// delivery (no verdict means no delivery/charge).
func (s *DeliveryService) viewerRelationshipEligible(
	ctx context.Context,
	q blockcheck.Querier,
	viewerID, sellerID uuid.UUID,
) (bool, error) {
	ineligible, err := blockcheck.IneligibleSet(ctx, q, viewerID, []uuid.UUID{sellerID})
	if err != nil {
		return false, fmt.Errorf("viewer relationship eligibility: %w", err)
	}
	return !ineligible[sellerID], nil
}

// enforcePacingEnvelope implements V1 pacing: time-based envelope with
// tolerance, bounded catch-up, traffic-aware throttling. Returns
// ErrPacingThrottled if over the envelope.
//
// The arithmetic lives in ONE place â€” contract/application.EvaluatePacing â€” so
// the delivery path, the tests, and any future placement all share the same
// formula. Paused time is excluded there (Owner decisions D2/D3): a suspended
// contract must not have its pause counted as delivery time.
//
// Fail-open on an unreadable impression count is deliberate V1 behaviour: a
// metrics read failure must never block delivery.
func (s *DeliveryService) enforcePacingEnvelope(ctx context.Context, tx db.Tx, c *entity.Contract, now time.Time) error {
	if c.PlannedStart.IsZero() || c.PlannedFinish.IsZero() {
		return ErrContractNotActive
	}

	n, err := s.tickets.CountQualifiedImpressions(ctx, tx, c.ID)
	if err != nil {
		return nil
	}

	result, ok := contractapp.EvaluatePacing(
		contractapp.PacingInputFromContract(c, now, int64(n)),
	)
	if !ok {
		return ErrContractNotActive
	}
	if result.Throttle {
		return ErrPacingThrottled
	}
	return nil
}

// ============================================================================
// ISSUE Ã¢â‚¬â€ authorization only, NO money movement (Model A)
// ============================================================================

// IssueTicket creates a server-side delivery authorization for one potential
// delivery. It locks the contract row (canonical lock order), requires an
// active contract, rejects seller self-delivery at issuance, and derives
// issued_at / expires_at from the DB clock.
//
// Money boundary: this method performs NO ledger transaction, NO allocation
// reservation, NO balance mutation. The ticket is authorization/state only.
func (s *DeliveryService) IssueTicket(ctx context.Context, input IssueTicketInput) (*deliveryentity.DeliveryTicket, error) {
	if input.ContractID == uuid.Nil {
		return nil, fmt.Errorf("IssueTicket: contract_id required")
	}
	if input.TargetID == uuid.Nil {
		return nil, fmt.Errorf("IssueTicket: target_id required")
	}
	if input.ViewerID == uuid.Nil {
		return nil, fmt.Errorf("IssueTicket: viewer_id required (audience binding)")
	}
	// Delivery Ticket / QVI validation accepts the internal target types plus
	// the internal external_ad delivery subject.
	if !input.TargetType.IsValidDeliverySubject() {
		return nil, fmt.Errorf("IssueTicket: invalid target type %q", input.TargetType)
	}
	// Billability is KIND-AWARE: an external contract bills its
	// external_ad subject, an internal contract bills for_sale/auction.
	// The contract row is loaded below inside the tx, so the kind used for this
	// decision is the authoritative stored value â€” never a caller claim.
	if input.Surface != SurfaceFeed && input.Surface != SurfaceMarketplace {
		return nil, ErrPlacementNotBillable
	}
	if _, ok := V1Placements[input.Placement]; !ok {
		return nil, ErrPlacementNotBillable
	}
	ttl := input.TTL
	if ttl <= 0 {
		ttl = DefaultTicketTTL
	}

	var created *deliveryentity.DeliveryTicket
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// CANONICAL DELIVERY GATE
		enabled, err := s.promotionDeliveryEnabled(ctx, tx)
		if err != nil {
			return err
		}
		if !enabled {
			return ErrDeliveryDisabled
		}

		// Lock order step 1: contract row first.
		c, err := s.contracts.GetForUpdate(ctx, tx, input.ContractID)
		if err != nil {
			return err
		}
		now, err := s.contracts.GetDBTime(ctx, tx)
		if err != nil {
			return fmt.Errorf("read db time: %w", err)
		}
		if !c.Status.IsDelivering() {
			return ErrContractNotActive
		}
		// Delivery requires a positive funded allocation. Issuance is a
		// pre-delivery gate; qualification remains the final financial
		// authority and fails closed if the allocation is consumed in between.
		if s.finance == nil {
			return fmt.Errorf("promotion finance query port is not configured")
		}
		allocationBalance, err := s.finance.PromotionAllocationBalanceByAccount(ctx, c.AllocationAccountID)
		if err != nil {
			return fmt.Errorf("read promotion allocation at ticket issuance: %w", err)
		}
		if allocationBalance <= 0 {
			return ErrAllocationExhausted
		}
		// KIND-AWARE BILLABILITY (authoritative stored kind, not a caller
		// claim): an external contract may only bill an external_ad
		// target; an internal contract may only bill for_sale/auction.
		if !promoentity.IsBillableForContractKind(string(c.Kind), input.TargetType) {
			return ErrTargetTypeNotBillable
		}
		// Placement must accept this target type (a For Sale card never
		// appears in the Auction tab, and vice versa).
		if !placementAcceptsTarget(input.Placement, string(input.TargetType)) {
			return ErrPlacementNotBillable
		}
		// Configured campaign placement (when specified) is binding.
		if c.Placement != "" && input.Placement != c.Placement {
			return ErrPlacementNotBillable
		}
		if c.SellerID == input.ViewerID {
			return ErrTicketSelfDelivery
		}
		// Canonical viewer relationship eligibility: a blocked (either
		// direction) or muted (viewer -> seller) viewer never receives a
		// Delivery Ticket, so the card can never be delivered or qualified.
		eligible, err := s.viewerRelationshipEligible(ctx, tx, input.ViewerID, c.SellerID)
		if err != nil {
			return err
		}
		if !eligible {
			return ErrViewerIneligible
		}
		// Geographic eligibility Ã¢â‚¬â€ empty geography = nationwide, otherwise viewer city must be allowed
		if eligible, err := s.isGeographicallyEligible(ctx, tx, c.ID, input.ViewerCityID, input.ViewerHasPrimary); err != nil {
			return err
		} else if !eligible {
			return ErrGeoIneligible
		}
		// Pacing envelope: time-based envelope + bounded catch-up + traffic-aware throttling.
		// High early traffic must not exhaust budget. We check expected spend vs actual.
		if err := s.enforcePacingEnvelope(ctx, tx, c, now); err != nil {
			return err
		}

		ticket := &deliveryentity.DeliveryTicket{
			ID:         uuid.New(),
			ContractID: c.ID,
			TargetType: input.TargetType,
			TargetID:   input.TargetID,
			ViewerID:   input.ViewerID,
			Surface:    input.Surface,
			Placement:  input.Placement,
			Status:     deliveryentity.TicketStatusIssued,
			IssuedAt:   now,
			ExpiresAt:  now.Add(ttl),
			CreatedAt:  now,
		}
		if err := s.tickets.CreateTicket(ctx, tx, ticket); err != nil {
			return err
		}
		created = ticket
		s.log.Info("promotion_delivery_ticket_issued",
			zap.String("ticket_id", ticket.ID.String()),
			zap.String("contract_id", ticket.ContractID.String()),
			zap.String("target_type", string(ticket.TargetType)),
			zap.String("target_id", ticket.TargetID.String()),
			zap.String("viewer_id", ticket.ViewerID.String()),
			zap.Time("expires_at", ticket.ExpiresAt),
		)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}
