package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

func (h *NotificationEventHandler) handleModerationPostRemoved(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ModerationRemovedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	resourceID, err := uuid.Parse(p.ResourceID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid resource_id: %w", err)
	}

	// Get content owner to notify
	var recipientID uuid.UUID
	err = h.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		return tx.QueryRow(ctx, "SELECT author_id FROM posts WHERE id = $1", resourceID).
			Scan(&recipientID)
	})
	if err != nil {
		return notificationInfo{}, fmt.Errorf("get content owner failed: %w", err)
	}

	// Navigation data for mobile
	data := map[string]interface{}{
		"targetId":   p.ResourceID,
		"targetType": "post",
	}

	// Notify content owner. Moderation decisions are admin-caused; until the
	// decision payload carries the deciding admin id, the canonical actor is
	// the system (never a nil identity).
	info, err := h.insertNotificationWithPolicy(ctx, recipientID, notificationentity.SystemActor(), notificationentity.TypeModerationPostRemoved, resourceID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Moderation content removed notification created",
		zap.String("recipient_id", recipientID.String()),
		zap.String("resource_id", p.ResourceID),
	)

	return info, nil
}

// handleModerationCommentRemoved processes moderation.comment.removed events.
// Notifies the comment author that their comment was removed due to moderation.
func (h *NotificationEventHandler) handleModerationCommentRemoved(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ModerationRemovedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	commentID, err := uuid.Parse(p.ResourceID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid resource_id: %w", err)
	}

	// Get comment author to notify
	var recipientID uuid.UUID
	var postID uuid.UUID
	err = h.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		return tx.QueryRow(ctx, "SELECT author_id, target_id FROM comments WHERE id = $1 AND target_type = 'post'", commentID).
			Scan(&recipientID, &postID)
	})
	if err != nil {
		return notificationInfo{}, fmt.Errorf("get comment author failed: %w", err)
	}

	// Navigation data for mobile
	data := map[string]interface{}{
		"targetId":   postID.String(),
		"targetType": "post",
		"commentId":  p.ResourceID,
	}

	// Notify comment author (admin-caused; system actor until the decision
	// payload carries the deciding admin id).
	info, err := h.insertNotificationWithPolicy(ctx, recipientID, notificationentity.SystemActor(), notificationentity.TypeModerationCommentRemoved, commentID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Moderation comment removed notification created",
		zap.String("recipient_id", recipientID.String()),
		zap.String("comment_id", p.ResourceID),
	)

	return info, nil
}

// handleModerationContentRestored processes moderation.post.restored events.
// Notifies the content owner that their content was restored after appeal.
func (h *NotificationEventHandler) handleModerationPostRestored(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ModerationRestoredPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	resourceID, err := uuid.Parse(p.ResourceID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid resource_id: %w", err)
	}

	// Get content owner to notify
	var recipientID uuid.UUID
	err = h.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		return tx.QueryRow(ctx, "SELECT author_id FROM posts WHERE id = $1", resourceID).
			Scan(&recipientID)
	})
	if err != nil {
		return notificationInfo{}, fmt.Errorf("get content owner failed: %w", err)
	}

	// Navigation data for mobile
	data := map[string]interface{}{
		"targetId":   p.ResourceID,
		"targetType": "post",
	}

	// Notify content owner (appeal accepted; Moderation category bypasses block checks)
	info, err := h.insertNotificationWithPolicy(ctx, recipientID, notificationentity.SystemActor(), notificationentity.TypeModerationPostRestored, resourceID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}
	return info, nil
}

// handleModerationCommentRestored processes moderation.comment.restored events.
// Notifies the comment author that their comment was restored after appeal.
func (h *NotificationEventHandler) handleModerationCommentRestored(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ModerationRestoredPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	commentID, err := uuid.Parse(p.ResourceID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid resource_id: %w", err)
	}

	// Get comment author to notify
	var recipientID uuid.UUID
	var postID uuid.UUID
	err = h.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		return tx.QueryRow(ctx, "SELECT author_id, target_id FROM comments WHERE id = $1 AND target_type = 'post'", commentID).
			Scan(&recipientID, &postID)
	})
	if err != nil {
		return notificationInfo{}, fmt.Errorf("get comment author failed: %w", err)
	}

	// Navigation data for mobile
	data := map[string]interface{}{
		"targetId":   postID.String(),
		"targetType": "post",
		"commentId":  p.ResourceID,
	}

	// Notify comment author (appeal accepted; Moderation category bypasses block checks)
	info, err := h.insertNotificationWithPolicy(ctx, recipientID, notificationentity.SystemActor(), notificationentity.TypeModerationCommentRestored, commentID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}
	return info, nil
}

// handleModerationForSaleRemoved processes moderation.for_sale.removed events.
// Notifies the For Sale seller that their sale was removed due to moderation.
func (h *NotificationEventHandler) handleModerationForSaleRemoved(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ModerationRemovedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	forSaleID, err := uuid.Parse(p.ResourceID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid resource_id: %w", err)
	}

	// Get For Sale seller to notify
	var sellerID uuid.UUID
	err = h.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		return tx.QueryRow(ctx, "SELECT seller_id FROM for_sales WHERE id = $1", forSaleID).
			Scan(&sellerID)
	})
	if err != nil {
		return notificationInfo{}, fmt.Errorf("get For Sale seller failed: %w", err)
	}

	// Navigation data for mobile — For Sale is withdrawn so no deep-link to it
	data := map[string]interface{}{
		"targetId":   p.ResourceID,
		"targetType": "for_sale",
	}

	// Notify For Sale seller (admin-caused; system actor until the
	// decision payload carries the deciding admin id).
	info, err := h.insertNotificationWithPolicy(ctx, sellerID, notificationentity.SystemActor(), notificationentity.TypeModerationForSaleRemoved, forSaleID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Moderation For Sale removed notification created",
		zap.String("recipient_id", sellerID.String()),
		zap.String("for_sale_id", p.ResourceID),
	)

	return info, nil
}

// handleModerationForSaleRestored processes moderation.for_sale.restored events.
// Notifies the For Sale seller that their appeal was approved and they can re-list.
func (h *NotificationEventHandler) handleModerationForSaleRestored(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ModerationRestoredPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	forSaleID, err := uuid.Parse(p.ResourceID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid resource_id: %w", err)
	}

	// Get For Sale seller to notify
	var sellerID uuid.UUID
	err = h.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		return tx.QueryRow(ctx, "SELECT seller_id FROM for_sales WHERE id = $1", forSaleID).
			Scan(&sellerID)
	})
	if err != nil {
		return notificationInfo{}, fmt.Errorf("get For Sale seller failed: %w", err)
	}

	// Navigation data for mobile
	data := map[string]interface{}{
		"targetId":   p.ResourceID,
		"targetType": "for_sale",
	}

	// Notify For Sale seller (appeal accepted; admin-caused).
	info, err := h.insertNotificationWithPolicy(ctx, sellerID, notificationentity.SystemActor(), notificationentity.TypeModerationForSaleRestored, forSaleID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Moderation For Sale restored notification created",
		zap.String("recipient_id", sellerID.String()),
		zap.String("for_sale_id", p.ResourceID),
	)

	return info, nil
}

// handleModerationUserSuspended processes moderation.user.suspended events.
// Notifies the user that their account was suspended due to moderation.
func (h *NotificationEventHandler) handleModerationUserSuspended(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ModerationRemovedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	userID, err := uuid.Parse(p.ResourceID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid resource_id: %w", err)
	}

	// Notify suspended user (admin-caused; Moderation category bypasses block
	// + suspended filters).
	info, err := h.insertNotificationWithPolicy(ctx, userID, notificationentity.SystemActor(), notificationentity.TypeModerationUserSuspended, userID, nil)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Moderation user suspended notification created",
		zap.String("user_id", userID.String()),
	)

	return info, nil
}

// handleModerationUserRestored processes moderation.user.restored events.
// Notifies the user that their account was restored after appeal.
func (h *NotificationEventHandler) handleModerationUserRestored(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ModerationRestoredPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	userID, err := uuid.Parse(p.ResourceID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid resource_id: %w", err)
	}

	// Notify restored user (appeal accepted; admin-caused).
	info, err := h.insertNotificationWithPolicy(ctx, userID, notificationentity.SystemActor(), notificationentity.TypeModerationUserRestored, userID, nil)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Moderation user restored notification created",
		zap.String("user_id", userID.String()),
	)

	return info, nil
}

// handleModerationWarningIssued processes moderation.warning.issued events.
// Notifies the user that they received a warning for policy violations.
func (h *NotificationEventHandler) handleModerationWarningIssued(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p struct {
		WarningID string `json:"warning_id"`
		UserID    string `json:"user_id"`
		Level     string `json:"level"`
		Reason    string `json:"reason"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	userID, err := uuid.Parse(p.UserID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid user_id: %w", err)
	}

	warningID, err := uuid.Parse(p.WarningID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid warning_id: %w", err)
	}

	// Notify warned user (admin-caused; Moderation category bypasses block +
	// suspended filters).
	info, err := h.insertNotificationWithPolicy(ctx, userID, notificationentity.SystemActor(), notificationentity.TypeModerationWarningIssued, warningID, map[string]interface{}{
		"level":  p.Level,
		"reason": p.Reason,
	})
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Moderation warning issued notification created",
		zap.String("user_id", userID.String()),
		zap.String("warning_id", warningID.String()),
		zap.String("level", p.Level),
	)

	return info, nil
}

// handleModerationReportSubmitted processes moderation.report.submitted events.
//
// Phase 2B admin-work fanout: a new Report notifies admins holding BOTH
// moderation.case.read AND moderation.case.resolve, so every recipient can
// open the case detail and act on it. Reporters receive no notification.
//
// Payload/data is metadata minimum per owner rule: report/case IDs for the
// deep link, subject type + reason code for triage context, timestamp.
// No reason_note, no evidence, no reporter identity.
func (h *NotificationEventHandler) handleModerationReportSubmitted(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ReportSubmittedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	reportID, err := uuid.Parse(p.ReportID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid report_id: %w", err)
	}
	if _, err := uuid.Parse(p.CaseID); err != nil {
		return notificationInfo{}, fmt.Errorf("invalid case_id: %w", err)
	}

	// Navigation data: deep link to /moderation/cases/:id (admin work queue).
	data := map[string]interface{}{
		"reportId":    p.ReportID,
		"caseId":      p.CaseID,
		"subjectType": p.SubjectType,
		"reasonCode":  p.ReasonCode,
		"createdAt":   p.CreatedAt,
	}

	adminIDs, err := h.listIntersectionAdmins(ctx, "moderation.report.submitted",
		"moderation.case.read", "moderation.case.resolve")
	if err != nil {
		return notificationInfo{}, err
	}
	if len(adminIDs) == 0 {
		// Legitimate zero-recipient ACK: the case stays visible in the admin
		// work queue (GET /admin/governance/cases); only the nudge is skipped.
		return notificationInfo{}, nil
	}

	// Reporter identity is intentionally absent from the payload; the system
	// is the canonical actor for admin-work notifications.
	var lastInfo notificationInfo
	var delivered, failed int
	for _, adminID := range adminIDs {
		info, insertErr := h.insertNotificationWithAudience(
			ctx,
			adminID, notificationentity.SystemActor(),
			notificationentity.TypeModerationReportSubmitted,
			reportID,
			data,
			notificationentity.AudienceAdminWork,
		)
		if insertErr != nil {
			failed++
			h.log.Error("moderation.report.submitted: admin fanout insert failed",
				zap.String("report_id", p.ReportID),
				zap.String("admin_id", adminID.String()),
				zap.Error(insertErr),
			)
			continue
		}
		delivered++
		lastInfo = info
	}

	if failed > 0 {
		return notificationInfo{}, fmt.Errorf("moderation.report.submitted: %d of %d admin fanout inserts failed for report %s", failed, delivered+failed, p.ReportID)
	}

	h.log.Debug("Moderation report submitted admin fanout created",
		zap.String("report_id", p.ReportID),
		zap.String("case_id", p.CaseID),
		zap.Int("delivered", delivered),
	)

	return lastInfo, nil
}

// handleModerationAppealSubmitted processes moderation.appeal.submitted events.
//
// Phase 2B admin-work fanout: a new Appeal notifies admins holding BOTH
// moderation.appeal.read AND moderation.appeal.review. Payload/data is
// metadata minimum: no appeal message content.
func (h *NotificationEventHandler) handleModerationAppealSubmitted(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p AppealSubmittedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	appealID, err := uuid.Parse(p.AppealID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid appeal_id: %w", err)
	}
	if _, err := uuid.Parse(p.DecisionID); err != nil {
		return notificationInfo{}, fmt.Errorf("invalid decision_id: %w", err)
	}

	// Navigation data: deep link to the appeals queue (appeal detail by ID).
	data := map[string]interface{}{
		"appealId":   p.AppealID,
		"decisionId": p.DecisionID,
		"createdAt":  p.CreatedAt,
	}

	adminIDs, err := h.listIntersectionAdmins(ctx, "moderation.appeal.submitted",
		"moderation.appeal.read", "moderation.appeal.review")
	if err != nil {
		return notificationInfo{}, err
	}
	if len(adminIDs) == 0 {
		// Legitimate zero-recipient ACK: the appeal stays visible in the admin
		// appeals queue (GET /admin/appeals); only the nudge is skipped.
		return notificationInfo{}, nil
	}

	var lastInfo notificationInfo
	var delivered, failed int
	for _, adminID := range adminIDs {
		info, insertErr := h.insertNotificationWithAudience(
			ctx,
			adminID, notificationentity.SystemActor(),
			notificationentity.TypeModerationAppealSubmitted,
			appealID,
			data,
			notificationentity.AudienceAdminWork,
		)
		if insertErr != nil {
			failed++
			h.log.Error("moderation.appeal.submitted: admin fanout insert failed",
				zap.String("appeal_id", p.AppealID),
				zap.String("admin_id", adminID.String()),
				zap.Error(insertErr),
			)
			continue
		}
		delivered++
		lastInfo = info
	}

	if failed > 0 {
		return notificationInfo{}, fmt.Errorf("moderation.appeal.submitted: %d of %d admin fanout inserts failed for appeal %s", failed, delivered+failed, p.AppealID)
	}

	h.log.Debug("Moderation appeal submitted admin fanout created",
		zap.String("appeal_id", p.AppealID),
		zap.String("decision_id", p.DecisionID),
		zap.Int("delivered", delivered),
	)

	return lastInfo, nil
}
