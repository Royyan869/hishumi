package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	"github.com/hishumi/backend/internal/platform/featureflag"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	contractRepo "github.com/hishumi/backend/internal/pricing/promotion/contract/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
)

// ErrDeliveryDisabled is returned by delivery selection when the canonical
// platform gate (platform_configs key promotion_delivery_enabled) disables
// Promotion delivery. ONE gate authority: the same config key checked by
// DeliveryService.IssueTicket / RecordQualifiedView. When disabled there is
// NO promoted delivery, NO Delivery Ticket, NO Qualified Impression and
// NO Promotion charge anywhere in the system.
var ErrDeliveryDisabled = errors.New("promotion delivery is disabled")

// DeliveryCandidate is the MINIMUM canonical delivery representation: the
// identity and target facts a downstream delivery/distribution consumer needs
// to hydrate and render a promoted item.
//
// ContractID is the canonical contract identity (promotion_contracts.id).
// It deliberately carries NO lifecycle fields (status, planned window,
// planned_finish), NO funding fields, and NO operability fields: selection
// has already produced the single authority's verdict for the candidate
// window, and reconstructing any of those gates here would create a second
// authority. The hard billing authority remains Delivery Ticket issuance +
// Qualification (delivery/application), which re-validates everything inside
// its own locked transaction.
type DeliveryCandidate struct {
	ContractID uuid.UUID
	SellerID   uuid.UUID
	// Kind is the contract kind ("internal"/"external"). It travels with the
	// candidate because billability is kind-aware: an external contract bills
	// its external_ad target while an internal contract bills
	// for_sale/auction. It is copied from the already-selected contract row,
	// so no extra query is introduced.
	Kind       string
	TargetType string
	TargetID   uuid.UUID
}

// SelectionOperabilityChecker is the canonical target/seller operability
// authority the selection boundary defers to (the shared OperabilityCheckerImpl
// also used by contract queue management and delivery qualification).
type SelectionOperabilityChecker interface {
	CheckOperability(ctx context.Context, targetType string, targetID *uuid.UUID) (bool, string, error)
}

// SelectionFinanceQuery is the explicit Finance query contract used by
// selection to read the holder-scoped allocation balance.
type SelectionFinanceQuery interface {
	PromotionAllocationBalanceByAccount(ctx context.Context, accountID uuid.UUID) (int64, error)
}

// DeliveryHandoffService is the canonical contract-based delivery selection
// boundary: it turns "which promotion contracts should be considered for
// delivery right now?" into a concrete candidate list â€” and nothing more.
//
// Authority rule:
//   - Contract truth (status active, planned window) comes from
//     promotion_contracts â€” the single lifecycle authority.
//   - Target truth comes from the rolling queue
//     (promotion_contract_targets) resolved through the shared commerce
//     OperabilityChecker â€” Promotion never duplicates For Sale / Auction /
//     External Advertisement lifecycle state.
//   - Allocation sufficiency is read from the holder-scoped
//     PROMOTION_ALLOCATION ledger account balance (financial_accounts) â€”
//     ledger balance is the financial truth; mutable counters never are.
//
// Selection is read-only and RANDOMLY ordered among the eligible sample: age
// is never a priority, so no active contract is permanently starved. It is a
// distribution filter, NOT a billing authority: Delivery Ticket issuance and
// Qualification re-validate contract status, pacing, geography, target
// eligibility and allocation inside their own locked transactions.
type DeliveryHandoffService struct {
	db           *db.DB
	contracts    contractRepo.Repository
	targets      contractRepo.ContractTargetRepository
	creatives    contractRepo.CreativeRepository
	operability  SelectionOperabilityChecker
	featureFlags featureflag.Evaluator
	finance      SelectionFinanceQuery
}

// NewDeliveryHandoffService wires the canonical contract selection boundary.
// configService is the canonical promotion delivery gate authority â€” the same
// instance/key consumed by ticket issuance and qualification.
func NewDeliveryHandoffService(
	dbConn *db.DB,
	contracts contractRepo.Repository,
	targets contractRepo.ContractTargetRepository,
	operability SelectionOperabilityChecker,
	featureFlags featureflag.Evaluator,
) *DeliveryHandoffService {
	financeSvc := financeapp.NewFinanceService()
	financeSvc.SetDB(dbConn)
	return &DeliveryHandoffService{
		db:           dbConn,
		contracts:    contracts,
		targets:      targets,
		creatives:    contractRepoImpl.NewCreativeRepository(),
		operability:  operability,
		featureFlags: featureFlags,
		finance:      financeSvc,
	}
}

// candidatePoolFactor widens the RANDOM contract sample so eligibility
// filtering (allocation, operability) has enough candidates to fill the
// requested limit. It is a sampling bound, NOT an age/priority window: every
// active contract has a non-zero chance to appear on each selection.
const candidatePoolFactor = 3

// candidateTypeDiversityFactor widens the sample further when the caller narrows
// to specific target types (Commerce tabs). Because the sampling is RANDOM, a
// tab that accepts only one commerce listing type could otherwise receive a
// sample containing none of them and deliver nothing despite eligible
// contracts. This is still a sampling bound, never a priority order.
const candidateTypeDiversityFactor = 3

// SelectForDelivery returns up to limit delivery candidates, each backed by
// an active contract inside its planned window with a resolved operable
// queue target and non-zero allocation. Contracts without an operable target
// are skipped (rolling queue semantics â€” unavailable targets never block a
// contract's other entries).
func (s *DeliveryHandoffService) SelectForDelivery(ctx context.Context, limit int) ([]DeliveryCandidate, error) {
	return s.SelectForDeliveryTargets(ctx, limit, nil)
}

// SelectForDeliveryTargets is SelectForDelivery narrowed to a set of target
// types. It is the SAME selection authority, not a second selector: the only
// difference is that candidate contracts resolving to an excluded target type
// are dropped BEFORE the limit is applied.
//
// WHY: a placement that may only host certain target types (Commerce For Sale
// vs Auction) must not have its candidate budget consumed by contracts it can
// never show. Without this filter a caller asking for N candidates could
// receive N for_sale candidates on the Auction tab and deliver nothing, even
// though an eligible auction contract existed.
//
// A nil/empty allowed set means "no restriction" (Feed semantics).
//
// Financial authority is untouched: allocation sufficiency, the platform
// delivery gate, and operability resolution remain identical.
func (s *DeliveryHandoffService) SelectForDeliveryTargets(
	ctx context.Context,
	limit int,
	allowedTargetTypes []string,
) ([]DeliveryCandidate, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("delivery selection limit must be positive (got %d)", limit)
	}

	// An explicitly empty (non-nil) allow-list means the caller accepts nothing;
	// return early rather than sampling the whole table for no reason.
	if allowedTargetTypes != nil && len(allowedTargetTypes) == 0 {
		return nil, nil
	}
	allowed := make(map[string]struct{}, len(allowedTargetTypes))
	for _, tt := range allowedTargetTypes {
		allowed[tt] = struct{}{}
	}

	var candidates []DeliveryCandidate
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		now, err := s.contracts.GetDBTime(ctx, tx)
		if err != nil {
			return fmt.Errorf("read selection time authority: %w", err)
		}

		// CANONICAL DELIVERY GATE (single authority): when promotion delivery
		// is disabled at platform level, selection produces nothing, so the
		// feed/search bridges cannot distribute promoted cards, no Delivery
		// Ticket can be issued and no Qualified Impression can bill.
		if s.featureFlags == nil {
			return fmt.Errorf("promotion delivery gate: %w", errors.New("feature flag evaluator is not configured"))
		}
		enabled, err := s.featureFlags.Evaluate(ctx, tx, featureflag.FlagPromotionDeliveryEnabled)
		if err != nil {
			return fmt.Errorf("promotion delivery gate: %w", err)
		}
		if !enabled {
			return ErrDeliveryDisabled
		}

		// Widen the sample so target-type filtering cannot starve the result.
		// The bound stays a sampling/perf limit, never a priority order.
		pool := limit * candidatePoolFactor
		if len(allowed) > 0 {
			pool = limit * candidatePoolFactor * candidateTypeDiversityFactor
		}
		contracts, err := s.listCandidateContracts(ctx, tx, now, pool)
		if err != nil {
			return err
		}

		out := make([]DeliveryCandidate, 0, limit)
		for _, c := range contracts {
			if len(out) >= limit {
				break
			}
			// Allocation sufficiency: ledger account balance (financial
			// truth), never a mutable counter.
			hasFunds, err := s.allocationHasBalance(ctx, tx, c.AllocationAccountID)
			if err != nil {
				return err
			}
			if !hasFunds {
				continue
			}
			// Rolling queue resolution: first operable entry, skipping
			// inoperable targets without duplicating commerce authority.
			// External Advertisement has no target queue; its promoted object
			// is the campaign-owned creative configuration.
			target, err := s.resolveEffectiveTarget(ctx, tx, c)
			if err != nil {
				return err
			}
			if target == nil {
				continue
			}
			// Target-type narrowing happens BEFORE the limit is consumed, so a
			// mismatched candidate never costs an eligible one its slot.
			if len(allowed) > 0 {
				if _, ok := allowed[string(target.TargetType)]; !ok {
					continue
				}
			}
			out = append(out, DeliveryCandidate{
				ContractID: c.ID,
				SellerID:   c.SellerID,
				Kind:       string(c.Kind),
				TargetType: string(target.TargetType),
				TargetID:   target.TargetID,
			})
		}
		candidates = out
		return nil
	})
	if err != nil {
		return nil, err
	}
	return candidates, nil
}

// listCandidateContracts returns a RANDOM sample of active contracts inside
// their planned delivery window, bounded by pool.
//
// FAIRNESS: random ordering is the fairness authority. No contract can be
// permanently excluded by age (the former `ORDER BY created_at ASC` starved
// every contract beyond the oldest pool while older contracts stayed active).
// The pool is a sampling/performance bound, not a priority order: every active
// contract has a non-zero chance to appear on each selection, and the sample
// is re-drawn on every call.
func (s *DeliveryHandoffService) listCandidateContracts(
	ctx context.Context,
	tx db.Tx,
	now time.Time,
	pool int,
) ([]*entity.Contract, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, seller_id, kind, status, budget_rupiah, cpm_rupiah,
		       duration_days, credit_applied_rupiah, amount_due_rupiah, funding_expires_at,
		       planned_start, planned_finish, allocation_account_id,
		       finalized_at, paused_at, total_paused_seconds, pause_reason, terminal_reason,
		       created_at, updated_at
		FROM promotion_contracts
		WHERE status = 'active'
		  AND planned_start IS NOT NULL
		  AND planned_finish IS NOT NULL
		  AND planned_start <= $1
		  AND planned_finish > $1
		ORDER BY random()
		LIMIT $2
	`, now, pool)
	if err != nil {
		return nil, fmt.Errorf("select promotion contract candidates: %w", err)
	}
	defer rows.Close()

	var out []*entity.Contract
	for rows.Next() {
		var c entity.Contract
		var kind, status string
		var plannedStart, plannedFinish *time.Time
		var pauseReason, terminalReason *string
		if err := rows.Scan(
			&c.ID, &c.SellerID, &kind, &status,
			&c.BudgetRupiah, &c.CPMRupiah,
			&c.DurationDays, &c.CreditAppliedRupiah, &c.AmountDueRupiah, &c.FundingExpiresAt,
			&plannedStart, &plannedFinish, &c.AllocationAccountID,
			&c.FinalizedAt, &c.PausedAt, &c.TotalPausedSeconds, &pauseReason, &terminalReason,
			&c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan promotion contract candidate: %w", err)
		}
		if plannedStart != nil {
			c.PlannedStart = *plannedStart
		}
		if plannedFinish != nil {
			c.PlannedFinish = *plannedFinish
		}
		if pauseReason != nil {
			c.PauseReason = entity.PauseReason(*pauseReason)
		}
		if terminalReason != nil {
			c.TerminalReason = entity.TerminalReason(*terminalReason)
		}
		c.Kind = entity.Kind(kind)
		c.Status = entity.Status(status)
		out = append(out, &c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate promotion contract candidates: %w", err)
	}
	return out, nil
}

// allocationHasBalance reports whether the holder-scoped allocation account
// still carries a positive ledger balance (PROMOTION_ALLOCATION is the
// financial truth for usable budget).
func (s *DeliveryHandoffService) allocationHasBalance(ctx context.Context, _ db.Tx, allocationAccountID uuid.UUID) (bool, error) {
	if s.finance == nil {
		return false, fmt.Errorf("promotion finance query port is not configured")
	}
	balance, err := s.finance.PromotionAllocationBalanceByAccount(ctx, allocationAccountID)
	if err != nil {
		return false, fmt.Errorf("read promotion allocation balance: %w", err)
	}
	return balance > 0, nil
}

// resolveEffectiveTarget returns the first operable promoted subject for the
// contract, or nil when none is operable. Internal contracts resolve their
// rolling target queue; External Advertisements resolve their single
// campaign-owned creative configuration (never a target row).
func (s *DeliveryHandoffService) resolveEffectiveTarget(ctx context.Context, tx db.Tx, c *entity.Contract) (*entity.ContractTarget, error) {
	checker := func(tt promoentity.TargetType, tid *uuid.UUID) (bool, string, error) {
		if s.operability == nil {
			return true, "", nil
		}
		return s.operability.CheckOperability(ctx, string(tt), tid)
	}
	if c.Kind == entity.KindExternal {
		if s.creatives == nil {
			return nil, nil
		}
		creative, err := s.creatives.GetCreativeByContract(ctx, tx, c.ID)
		if err != nil || creative == nil {
			return nil, err
		}
		ok, _, err := checker(promoentity.TargetTypeExternalAd, &creative.ID)
		if err != nil || !ok {
			return nil, nil
		}
		return &entity.ContractTarget{
			ID:         creative.ID,
			ContractID: c.ID,
			TargetType: promoentity.TargetTypeExternalAd,
			TargetID:   creative.ID,
			Position:   0,
		}, nil
	}
	return s.targets.ResolveEffectiveTarget(ctx, tx, c.ID, checker)
}
