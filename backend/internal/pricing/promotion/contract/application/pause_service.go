package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// ============================================================================
// PAUSE / RESUME â€” Shared lifecycle for BOTH promotion kinds
// ============================================================================
//
// Owner decisions D1â€“D3:
//   - Pause/Resume applies to Internal and External alike (one engine).
//   - While paused: NO delivery, NO new billable impression.
//   - Paused time does NOT consume purchased duration: resume shifts
//     planned_finish forward by the total paused duration.
//
// Money rule: pause and resume move NO money. The allocation stays where the
// funding path put it; only finalization releases it (exactly once, guarded by
// the per-contract ledger idempotency key).
//
// Lock order is the canonical promotion order â€” contract row first, then
// tickets â€” so pause serializes against ticket issuance and qualification the
// same way finalization already does. There is no new locking primitive.
// ============================================================================

var (
	// ErrPromotionNotPausable is returned when pause is attempted on a
	// contract that is not actively delivering.
	ErrPromotionNotPausable = errors.New("promotion contract is not active and cannot be paused")

	// ErrPromotionNotResumable is returned when resume is attempted on a
	// contract that is not paused.
	ErrPromotionNotResumable = errors.New("promotion contract is not paused and cannot be resumed")

	// ErrPromotionResumeIneligible is returned when a paused contract does not
	// currently satisfy the delivery preconditions (object operable, seller
	// eligible, allocation available, window still open). The seller can Stop
	// instead; nothing is finalized implicitly.
	ErrPromotionResumeIneligible = errors.New("promotion contract cannot resume: delivery preconditions are not met")

	// ErrPromotionPauseClockSkew is returned when the DB clock reports a
	// pause start in the future (clock anomaly). Fail closed rather than
	// computing a negative paused duration.
	ErrPromotionPauseClockSkew = errors.New("promotion pause timestamp is in the future")
)

// PauseInput identifies the contract to pause and the caller requesting it.
type PauseInput struct {
	SellerID   uuid.UUID
	ContractID uuid.UUID
}

// ResumeInput identifies the contract to resume and the caller requesting it.
type ResumeInput struct {
	SellerID   uuid.UUID
	ContractID uuid.UUID
}

// Pause transitions an active contract to paused.
//
// Canonical sequence (single db.WithTx):
//  1. lock the contract row;
//  2. enforce ownership and the active state;
//  3. invalidate every outstanding issued Delivery Ticket â€” this is the hard
//     guarantee that no ticket issued before the pause can ever qualify and
//     charge after it;
//  4. record started_at + status='paused' + the canonical pause reason
//     (SELLER_REQUESTED for this seller path).
//
// Because qualification locks the SAME contract row first, the only two
// outcomes are: (a) the qualification committed before the pause (charge was
// legitimate and is already reflected in the allocation), or (b) the pause
// committed first and the ticket is invalid / the contract is not active, so
// no charge happens. There is no third outcome.
func (s *PromotionContractService) Pause(ctx context.Context, input PauseInput) error {
	if input.SellerID == uuid.Nil || input.ContractID == uuid.Nil {
		return fmt.Errorf("PausePromotion: seller_id and contract_id required")
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.pauseTx(ctx, tx, input.ContractID, &input.SellerID, entity.PauseSellerRequested)
	})
}

// AdminStopInput identifies the contract an admin is terminating.
type AdminStopInput struct {
	ContractID uuid.UUID
	// AdminID is the acting Admin. System/test callers may leave it nil; the
	// history then records a system actor rather than fabricating an Admin.
	AdminID uuid.UUID
}

// StopByAdmin terminates a running contract on the platform's behalf.
//
// It runs the SAME canonical finalization boundary as the seller stop path
// (one finalization authority) minus the ownership check, recording
// ADMIN_STOPPED. A paused contract is stoppable: the seller may be unable to
// resume (object ineligible), and leaving the allocation locked forever would
// be worse than a truthful admin termination.
func (s *PromotionContractService) StopByAdmin(ctx context.Context, input AdminStopInput) error {
	if input.ContractID == uuid.Nil {
		return fmt.Errorf("StopByAdmin: contract_id required")
	}
	action := ""
	actorType := "system"
	var actorID *uuid.UUID
	if input.AdminID != uuid.Nil {
		action = "admin_stop"
		actorType = "admin"
		actorID = &input.AdminID
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.finalizeWithFundingLock(ctx, tx, input.ContractID, nil,
			entity.TerminalAdminStopped, action, actorType, actorID)
	})
}

// PauseBySystem pauses a contract on the platform's behalf (Owner decision
// D12: an ineligible promoted object pauses the campaign). It runs the SAME
// canonical pause boundary as the seller path â€” one pause authority, no
// duplicated logic â€” minus the ownership check, and records
// TARGET_INELIGIBLE as the pause reason.
func (s *PromotionContractService) PauseBySystem(ctx context.Context, contractID uuid.UUID) error {
	if contractID == uuid.Nil {
		return fmt.Errorf("PauseBySystem: contract_id required")
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		if err := s.pauseTx(ctx, tx, contractID, nil, entity.PauseTargetIneligible); err != nil {
			return err
		}
		c, err := s.repo.GetByID(ctx, tx, contractID)
		if err != nil {
			return err
		}
		return s.emitCampaignEvent(ctx, tx, "promotion.campaign.auto_paused", c, map[string]any{
			"contract_id":  c.ID.String(),
			"seller_id":    c.SellerID.String(),
			"kind":         string(c.Kind),
			"status":       string(c.Status),
			"pause_reason": string(c.PauseReason),
		})
	})
}

// pauseTx is the single pause implementation. sellerID is nil for the system
// path (auto-pause), which acts on behalf of the platform rather than a caller.
// reason is the canonical cause persisted with the pause; the two callers are
// the only pause transition authorities in the system.
func (s *PromotionContractService) pauseTx(
	ctx context.Context,
	tx db.Tx,
	contractID uuid.UUID,
	sellerID *uuid.UUID,
	reason entity.PauseReason,
) error {
	// Cutover freeze: first lock in the transaction. Covers Pause and
	// PauseBySystem through this single boundary.
	if err := cutover.AssertWritable(ctx, tx); err != nil {
		return err
	}
	if !reason.IsValid() {
		return fmt.Errorf("pause promotion contract: invalid pause reason %q", reason)
	}

	c, err := s.repo.GetForUpdate(ctx, tx, contractID)
	if err != nil {
		return err
	}
	if sellerID != nil && c.SellerID != *sellerID {
		return ErrPromotionContractNotOwned
	}
	if !c.Status.CanPause() {
		return ErrPromotionNotPausable
	}

	now, err := s.repo.GetDBTime(ctx, tx)
	if err != nil {
		return fmt.Errorf("read db time: %w", err)
	}

	// Freeze delivery BEFORE recording the pause: an issued ticket must never
	// survive a pause (D2 â€” no billable impression while paused).
	if err := s.delivery.InvalidateIssuedForContract(ctx, tx, c.ID); err != nil {
		return fmt.Errorf("invalidate outstanding delivery tickets on pause: %w", err)
	}

	c.Status = entity.StatusPaused
	c.PausedAt = &now
	c.PauseReason = reason
	c.UpdatedAt = now

	if err := s.repo.Update(ctx, tx, c); err != nil {
		return err
	}

	s.log.Info("promotion_contract_paused",
		zap.String("contract_id", c.ID.String()),
		zap.String("seller_id", c.SellerID.String()),
		zap.String("kind", string(c.Kind)),
		zap.String("pause_reason", reason.String()),
		zap.Time("paused_at", now),
	)
	return nil
}

// Resume transitions a paused contract back to active and restores the
// purchased delivery window.
//
// Canonical sequence (single db.WithTx):
//  1. lock the contract row; enforce ownership and the paused state;
//  2. pausedDur = DB now âˆ’ paused_at;
//  3. re-validate EVERY delivery precondition (they may have changed while
//     paused) â€” refuse rather than silently finalize;
//  4. total_paused_seconds += pausedDur;
//  5. planned_finish += pausedDur  (D3: pause never consumes purchased time);
//  6. status='active', paused_at=NULL, pause_reason cleared.
//
// No allocation, ledger, or billing row is touched, so resume is structurally
// incapable of double-charging or overspending.
func (s *PromotionContractService) Resume(ctx context.Context, input ResumeInput) error {
	if input.SellerID == uuid.Nil || input.ContractID == uuid.Nil {
		return fmt.Errorf("ResumePromotion: seller_id and contract_id required")
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.resumeTx(ctx, tx, input.ContractID, &input.SellerID)
	})
}

func (s *PromotionContractService) resumeTx(
	ctx context.Context,
	tx db.Tx,
	contractID uuid.UUID,
	sellerID *uuid.UUID,
) error {
	// Cutover freeze: first lock in the transaction.
	if err := cutover.AssertWritable(ctx, tx); err != nil {
		return err
	}
	c, err := s.repo.GetForUpdate(ctx, tx, contractID)
	if err != nil {
		return err
	}
	if sellerID != nil && c.SellerID != *sellerID {
		return ErrPromotionContractNotOwned
	}
	if !c.Status.CanResume() {
		return ErrPromotionNotResumable
	}
	if c.PausedAt == nil {
		// Defensive: the DB CHECK forbids a paused row without a timestamp,
		// so this can only mean a corrupted row. Fail closed.
		return ErrPromotionPauseClockSkew
	}

	now, err := s.repo.GetDBTime(ctx, tx)
	if err != nil {
		return fmt.Errorf("read db time: %w", err)
	}
	pausedDur := now.Sub(*c.PausedAt)
	if pausedDur < 0 {
		return ErrPromotionPauseClockSkew
	}

	// Re-validate every precondition that could have changed while paused.
	if err := s.resumeEligible(ctx, tx, c); err != nil {
		return err
	}

	restoredFinish := c.PlannedFinish.Add(pausedDur)
	if !now.Before(restoredFinish) {
		// Even after restoring the window, there is no delivery time left.
		return ErrPromotionResumeIneligible
	}

	c.PlannedFinish = restoredFinish
	c.TotalPausedSeconds += int64(pausedDur / time.Second)
	c.Status = entity.StatusActive
	c.PausedAt = nil
	c.PauseReason = ""
	c.UpdatedAt = now

	if err := s.repo.Update(ctx, tx, c); err != nil {
		return err
	}

	s.log.Info("promotion_contract_resumed",
		zap.String("contract_id", c.ID.String()),
		zap.String("seller_id", c.SellerID.String()),
		zap.String("kind", string(c.Kind)),
		zap.Duration("paused_duration", pausedDur),
		zap.Int64("total_paused_seconds", c.TotalPausedSeconds),
		zap.Time("planned_finish", c.PlannedFinish),
	)
	return nil
}

// resumeEligible re-checks the delivery preconditions a paused contract must
// satisfy before it may deliver again. It deliberately REFUSES instead of
// finalizing: the seller retains the choice to Stop explicitly.
func (s *PromotionContractService) resumeEligible(
	ctx context.Context,
	tx db.Tx,
	c *entity.Contract,
) error {
	// Seller governance (account, subscription interval).
	if s.gate != nil {
		if err := s.gate.EnsureCanPromote(ctx, tx, c.SellerID); err != nil {
			return fmt.Errorf("%w: seller eligibility: %v", ErrPromotionResumeIneligible, err)
		}
	}

	// The promoted object must still be operable (external creative active
	// with media, for_sale active/public/in stock, auction scheduled/active).
	checker := func(tt promoentity.TargetType, tid *uuid.UUID) (bool, string, error) {
		if s.operability == nil {
			return true, "", nil
		}
		return s.operability.CheckOperability(ctx, string(tt), tid)
	}
	target, err := s.targets.ResolveEffectiveTarget(ctx, tx, c.ID, checker)
	if err != nil {
		return fmt.Errorf("%w: target operability: %v", ErrPromotionResumeIneligible, err)
	}
	if target == nil {
		return fmt.Errorf("%w: no operable target", ErrPromotionResumeIneligible)
	}

	// Remaining allocation must still be positive (a contract that spent its
	// entire budget cannot deliver again).
	balance, err := s.ledger.GetAccountBalanceForUpdate(ctx, tx, c.AllocationAccountID)
	if err != nil {
		return fmt.Errorf("read promotion allocation balance: %w", err)
	}
	if balance.Int64() <= 0 {
		return fmt.Errorf("%w: allocation exhausted", ErrPromotionResumeIneligible)
	}
	return nil
}
