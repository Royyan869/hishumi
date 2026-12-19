package application

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/pkg/db"
)

// InvalidateCreative is the canonical post-approval External creative
// governance authority. It locks the contract first, then the creative.
//
// Effects:
//   - creative.status = invalid with reason/actor/time;
//   - an active campaign is paused with TARGET_INELIGIBLE and its outstanding
//     tickets are invalidated;
//   - a prepared campaign remains prepared, but payment is blocked by the
//     creative guard;
//   - no allocation is released and no campaign is finalized.
//
// It never automatically resumes or activates anything.
func (s *PromotionContractService) InvalidateCreative(
	ctx context.Context,
	adminID, contractID uuid.UUID,
	reason string,
) error {
	if adminID == uuid.Nil || contractID == uuid.Nil {
		return fmt.Errorf("InvalidateCreative: admin_id and contract_id required")
	}
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return ErrPromotionReviewReasonRequired
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetForUpdate(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if c.Kind != entity.KindExternal {
			return fmt.Errorf("creative governance applies only to external campaigns")
		}
		creative, err := s.creatives.GetCreativeForUpdateByContract(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if creative == nil {
			return fmt.Errorf("external creative not found for contract %s", contractID)
		}
		if creative.Status == entity.CreativeStatusInvalid {
			return nil
		}
		now, err := s.repo.GetDBTime(ctx, tx)
		if err != nil {
			return err
		}
		fromStatus := c.Status
		creative.Status = entity.CreativeStatusInvalid
		creative.InvalidReason = &trimmed
		creative.InvalidatedAt = &now
		creative.InvalidatedBy = &adminID
		creative.UpdatedAt = now
		if err := s.creatives.UpdateCreativeStatus(ctx, tx, creative); err != nil {
			return err
		}
		didAutoPause := false
		if c.Status == entity.StatusActive {
			if err := s.delivery.InvalidateIssuedForContract(ctx, tx, c.ID); err != nil {
				return fmt.Errorf("invalidate outstanding delivery tickets on creative invalidation: %w", err)
			}
			c.Status = entity.StatusPaused
			c.PausedAt = &now
			c.PauseReason = entity.PauseTargetIneligible
			c.UpdatedAt = now
			if err := s.repo.Update(ctx, tx, c); err != nil {
				return err
			}
			didAutoPause = true
		}
		if didAutoPause {
			// Batch 6C: the active→paused transition commits atomically with
			// its notification. A prepared campaign stays prepared (no pause,
			// no event); a repeated invalidation is an early no-op above.
			if err := s.emitCampaignEvent(ctx, tx, "promotion.campaign.auto_paused", c, map[string]any{
				"contract_id":  c.ID.String(),
				"seller_id":    c.SellerID.String(),
				"kind":         string(c.Kind),
				"status":       string(c.Status),
				"pause_reason": string(c.PauseReason),
			}); err != nil {
				return err
			}
		}
		if err := s.recordReviewDecision(ctx, tx, c, fromStatus,
			"creative_invalidate", "admin", &adminID, &trimmed); err != nil {
			return err
		}
		invalidateEntry := audit.AdminEntry(
			adminID, audit.ActionPromotionCreativeInvalidated,
			audit.TargetTypePromotionCreative, creative.ID,
			map[string]any{
				"contract_id": c.ID.String(),
				"status":      string(c.Status),
				"auto_paused": didAutoPause,
			},
		)
		invalidateEntry.Reason = trimmed
		return s.recordAuditTx(ctx, tx, invalidateEntry)
	})
}

// RestoreCreative restores the SAME immutable creative content hash. It never
// auto-activates or auto-resumes the campaign; a paused seller must resume
// manually after this restore.
func (s *PromotionContractService) RestoreCreative(
	ctx context.Context,
	adminID, contractID uuid.UUID,
) error {
	if adminID == uuid.Nil || contractID == uuid.Nil {
		return fmt.Errorf("RestoreCreative: admin_id and contract_id required")
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetForUpdate(ctx, tx, contractID)
		if err != nil {
			return err
		}
		creative, err := s.creatives.GetCreativeForUpdateByContract(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if creative == nil {
			return fmt.Errorf("external creative not found for contract %s", contractID)
		}
		if creative.Status == entity.CreativeStatusActive {
			return nil
		}
		now, err := s.repo.GetDBTime(ctx, tx)
		if err != nil {
			return err
		}
		fromStatus := c.Status
		creative.Status = entity.CreativeStatusActive
		creative.InvalidReason = nil
		creative.InvalidatedAt = nil
		creative.InvalidatedBy = nil
		creative.UpdatedAt = now
		if err := s.creatives.UpdateCreativeStatus(ctx, tx, creative); err != nil {
			return err
		}
		if err := s.recordReviewDecision(ctx, tx, c, fromStatus,
			"creative_restore", "admin", &adminID, nil); err != nil {
			return err
		}
		return s.recordAuditTx(ctx, tx, audit.AdminEntry(
			adminID, audit.ActionPromotionCreativeRestored,
			audit.TargetTypePromotionCreative, creative.ID,
			map[string]any{"contract_id": c.ID.String(), "status": string(c.Status)},
		))
	})
}
