package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forSaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forSaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	moderationRepo "github.com/hishumi/backend/internal/governance/moderation/infrastructure/repository"
	userRepositoryPkg "github.com/hishumi/backend/internal/identity/user/repository"
	"github.com/hishumi/backend/internal/platform/capability/invariant"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// postModerationService is the moderation-authority surface for post
// enforcement. Implemented by *postApp.PostService; defined at the consumer
// boundary so the worker depends on a narrow contract, not a concrete type.
type postModerationService interface {
	SoftDeleteForModeration(ctx context.Context, tx db.Tx, postID uuid.UUID) error
	RestoreFromModeration(ctx context.Context, tx db.Tx, postID uuid.UUID) error
}

// commentModerationService is the moderation-authority surface for comment
// enforcement. Implemented by *postApp.CommentService; defined at the
// consumer boundary so the worker depends on a narrow contract.
type commentModerationService interface {
	SoftDeleteForModeration(ctx context.Context, tx db.Tx, commentID uuid.UUID) error
	RestoreFromModeration(ctx context.Context, tx db.Tx, commentID uuid.UUID) error
}

// forSaleModerationService is the moderation-authority surface used by the
// handler. Implemented by *forSaleApp.ForSaleService; defined at the consumer
// boundary so the worker depends on a narrow contract, not a concrete type.
type forSaleModerationService interface {
	Withdraw(ctx context.Context, tx db.Tx, forSaleID uuid.UUID) error
	RestoreFromModeration(ctx context.Context, tx db.Tx, forSaleID uuid.UUID) (forSaleApp.ModerationRestoreOutcome, error)
}

// auctionCanceller is the moderation-authority interface for auction enforcement.
// Implemented by *auctionApp.AuctionService; extracted here to allow test mocking.
type auctionCanceller interface {
	CancelForModeration(ctx context.Context, tx db.Tx, auctionID uuid.UUID) error
}

// ModerationEventHandler handles moderation removal and restoration events.
//
// STRICT BOUNDARY RULES:
// - Only soft-deletes/restores resources via their respective services
// - NO financial mutations
// - NO order/negotiation modifications
// - NO verification/rating changes
//
// Event types handled:
// - moderation.post.removed  -> soft delete content via PostService
// - moderation.comment.removed  -> soft delete comment via CommentService
// - moderation.for_sale.removed -> mark for_sale withdrawn via ForSaleService
// - moderation.auction.removed  -> cancel auction via AuctionService.CancelForModeration
// - moderation.user.suspended   -> suspend user account via UserRepository
// - moderation.{type}.restored  -> restore resource via respective service (appeal approved)
type ModerationEventHandler struct {
	db             Transactor // *db.DB satisfies this; interface enables test injection
	postService    postModerationService
	commentService commentModerationService
	forSaleService forSaleModerationService
	auctionService auctionCanceller // interface: *auctionApp.AuctionService satisfies this
	userRepo       userRepositoryPkg.UserRepository
	enfRepo        moderationRepo.EnforcementRepository
	log            *zap.Logger
}

// NewModerationEventHandler creates a new moderation event handler. M1-M5 required.
func NewModerationEventHandler(
	db Transactor,
	postService postModerationService,
	commentService commentModerationService,
	forSaleService forSaleModerationService,
	auctionService auctionCanceller,
	userRepo userRepositoryPkg.UserRepository,
	enfRepo moderationRepo.EnforcementRepository,
	log *zap.Logger,
) (*ModerationEventHandler, error) {
	if log == nil {
		log = zap.NewNop()
	}
	if db == nil {
		return nil, fmt.Errorf("moderation handler: db is required")
	}
	if postService == nil {
		return nil, fmt.Errorf("moderation handler: postService (M1) is required")
	}
	if commentService == nil {
		return nil, fmt.Errorf("moderation handler: commentService (M2) is required")
	}
	if forSaleService == nil {
		return nil, fmt.Errorf("moderation handler: forSaleService (M3) is required")
	}
	if auctionService == nil {
		return nil, fmt.Errorf("moderation handler: auctionService (M4) is required")
	}
	if userRepo == nil {
		return nil, fmt.Errorf("moderation handler: userRepo (M5) is required")
	}
	return &ModerationEventHandler{
		db:             db,
		postService:    postService,
		commentService: commentService,
		forSaleService: forSaleService,
		auctionService: auctionService,
		userRepo:       userRepo,
		enfRepo:        enfRepo,
		log:            log,
	}, nil
}

// moderationRemovedPayload represents the payload of a moderation.removed event.
type moderationRemovedPayload struct {
	DecisionID    string  `json:"decision_id,omitempty"`
	EnforcementID string  `json:"enforcement_id,omitempty"`
	CaseID        string  `json:"case_id"`
	ResourceType  string  `json:"resource_type"`
	ResourceID    string  `json:"resource_id"`
	DecisionNote  *string `json:"decision_note,omitempty"`
}

// moderationRestoredPayload represents the payload of a moderation.restored event.
//
// EnforcementID carries Enforcement #2 (created atomically with Decision #2
// for appeal reversals). Legacy events without it follow the untracked path:
// the listing mutation still runs, but no enforcement row transitions.
type moderationRestoredPayload struct {
	EnforcementID string `json:"enforcement_id,omitempty"`
	CaseID        string `json:"case_id"`
	AppealID      string `json:"appeal_id"`
	ResourceType  string `json:"resource_type"`
	ResourceID    string `json:"resource_id"`
}

// Handle processes a moderation removal or restoration event.
//
// Flow:
// 1. Determine event type (removed/restored)
// 2. Parse payload based on event type
// 3. Route to appropriate handler based on resource_type
// 4. Soft-delete or restore the resource via domain service
//
// Returns error only on critical failures (triggers retry).
// Idempotent: safe to retry on same resource.
func (h *ModerationEventHandler) Handle(ctx context.Context, event platformevent.OutboxEvent) error {
	h.log.Info("Handling moderation event",
		zap.String("event_type", event.EventType),
		zap.String("event_id", event.ID.String()),
	)

	// Determine if this is a removal or restoration event
	isRestoration := false
	if len(event.EventType) > 0 {
		// Event type format: moderation.{resource_type}.{action}
		// Extract the action part (last segment)
		parts := splitEventSuffix(event.EventType)
		if len(parts) > 0 && parts[len(parts)-1] == "restored" {
			isRestoration = true
		}
	}

	if isRestoration {
		return h.handleRestoration(ctx, event)
	}

	// Handle removal events
	var payload moderationRemovedPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		h.log.Error("Failed to parse moderation payload",
			zap.String("event_id", event.ID.String()),
			zap.Error(err),
		)
		// Don't retry on parse error - payload is malformed
		return nil
	}

	resourceID, err := uuid.Parse(payload.ResourceID)
	if err != nil {
		h.log.Error("Invalid resource ID in payload",
			zap.String("event_id", event.ID.String()),
			zap.String("resource_id", payload.ResourceID),
			zap.Error(err),
		)
		// Don't retry on invalid ID
		return nil
	}

	// Route based on resource type
	switch payload.ResourceType {
	case "post":
		return h.handlePostRemoved(ctx, resourceID, payload)

	case "comment":
		return h.handleCommentRemoved(ctx, resourceID, payload)

	case "for_sale":
		return h.handleForSaleRemoved(ctx, resourceID, payload)

	case "auction":
		return h.handleAuctionRemoved(ctx, resourceID, payload)

	case "user":
		return h.handleUserAction(ctx, resourceID, payload)

	default:
		h.log.Warn("Unknown resource type in moderation event",
			zap.String("resource_type", payload.ResourceType),
			zap.String("event_id", event.ID.String()),
		)
		// Don't fail - future resource types may be added
		return nil
	}
}

// handleRestoration processes restoration events.
func (h *ModerationEventHandler) handleRestoration(ctx context.Context, event platformevent.OutboxEvent) error {
	// Parse restoration payload
	var payload moderationRestoredPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		h.log.Error("Failed to parse moderation restoration payload",
			zap.String("event_id", event.ID.String()),
			zap.Error(err),
		)
		// Don't retry on parse error - payload is malformed
		return nil
	}

	resourceID, err := uuid.Parse(payload.ResourceID)
	if err != nil {
		h.log.Error("Invalid resource ID in restoration payload",
			zap.String("event_id", event.ID.String()),
			zap.String("resource_id", payload.ResourceID),
			zap.Error(err),
		)
		// Don't retry on invalid ID
		return nil
	}

	// Route based on resource type
	switch payload.ResourceType {
	case "post":
		return h.handlePostRestored(ctx, resourceID, payload)

	case "comment":
		return h.handleCommentRestored(ctx, resourceID, payload)

	case "for_sale":
		return h.handleForSaleRestored(ctx, resourceID, payload)

	case "auction":
		return h.handleAuctionRestored(ctx, resourceID, payload)

	case "user":
		return h.handleUserRestored(ctx, resourceID, payload)

	default:
		h.log.Warn("Unknown resource type in moderation restoration event",
			zap.String("resource_type", payload.ResourceType),
			zap.String("event_id", event.ID.String()),
		)
		// Don't fail - future resource types may be added
		return nil
	}
}

// splitEventSuffix splits an event type by dots and returns the parts.
func splitEventSuffix(eventType string) []string {
	parts := make([]string, 0)
	current := ""
	for _, c := range eventType {
		if c == '.' {
			if current != "" {
				parts = append(parts, current)
				current = ""
			}
		} else {
			current += string(c)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}

// parseEnforcementID extracts the enforcement_id from a payload.
// Returns nil if the payload has no enforcement_id (legacy events).
func parseEnforcementID(payload moderationRemovedPayload) *uuid.UUID {
	if payload.EnforcementID == "" {
		return nil
	}
	id, err := uuid.Parse(payload.EnforcementID)
	if err != nil {
		return nil
	}
	return &id
}

// enforceLifecycle runs the canonical enforcement lifecycle within a transaction:
//
//	MarkProcessing → target mutation → MarkSucceeded
//
// If enforcementID is nil (legacy event), the lifecycle is skipped.
// If MarkProcessing fails, the tx rolls back (infra error).
// If target mutation fails, the tx rolls back and outbox retries.
// If MarkSucceeded fails (extremely rare), the tx rolls back and outbox retries.
//
// Returns any error from the lifecycle (caller must decide tx outcome).
func (h *ModerationEventHandler) enforceLifecycle(
	ctx context.Context,
	tx db.Tx,
	enforcementID *uuid.UUID,
	targetFn func() error,
) error {
	if enforcementID == nil {
		return targetFn()
	}
	if h.enfRepo == nil {
		return fmt.Errorf("moderation enforcement unavailable: event carries enforcement_id but enforcement repository is not configured")
	}

	// Step 1: Mark enforcement as processing.
	if err := h.enfRepo.MarkProcessing(ctx, tx, *enforcementID); err != nil {
		return fmt.Errorf("mark enforcement processing failed: %w", err)
	}

	// Step 2: Execute target-domain mutation.
	if err := targetFn(); err != nil {
		return err
	}

	// Step 3: Mark enforcement as succeeded.
	if err := h.enfRepo.MarkSucceeded(ctx, tx, *enforcementID); err != nil {
		return fmt.Errorf("mark enforcement succeeded failed: %w", err)
	}

	return nil
}

// handlePostRemoved soft-deletes content via PostService.
//
// CANONICAL ENFORCEMENT LIFECYCLE: MarkProcessing → soft-delete → MarkSucceeded
// All within one transaction for atomicity. If any step fails, the entire
// transaction rolls back and the outbox worker retries.
//
// Idempotent: calling on already-deleted content returns nil.
func (h *ModerationEventHandler) handlePostRemoved(
	ctx context.Context,
	postID uuid.UUID,
	payload moderationRemovedPayload,
) error {
	h.log.Info("Soft-deleting content due to moderation removal",
		zap.String("post_id", postID.String()),
		zap.String("case_id", payload.CaseID),
	)

	// Defensive: constructor rejects nil, but a zero-value handler must not
	// silently acknowledge enforcement. Return an error so the outbox
	// retry/DLQ lifecycle handles it.
	if h.postService == nil {
		return fmt.Errorf("moderation enforcement unavailable: postService is not configured")
	}

	enforcementID := parseEnforcementID(payload)

	// Canonical enforcement lifecycle within a single transaction:
	// MarkProcessing → soft-delete → MarkSucceeded
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.enforceLifecycle(ctx, tx, enforcementID, func() error {
			return h.postService.SoftDeleteForModeration(ctx, tx, postID)
		})
	})

	if err != nil {
		h.log.Error("Failed to soft-delete content for moderation",
			zap.String("post_id", postID.String()),
			zap.String("case_id", payload.CaseID),
			zap.Error(err),
		)
		return fmt.Errorf("soft-delete content failed: %w", err)
	}

	h.log.Info("Successfully soft-deleted content for moderation",
		zap.String("post_id", postID.String()),
		zap.String("case_id", payload.CaseID),
	)

	return nil
}

// handleCommentRemoved soft-deletes comment via CommentService.
//
// CANONICAL ENFORCEMENT LIFECYCLE: MarkProcessing → soft-delete → MarkSucceeded
// All within one transaction for atomicity.
//
// Idempotent: calling on already-deleted comment returns nil.
func (h *ModerationEventHandler) handleCommentRemoved(
	ctx context.Context,
	commentID uuid.UUID,
	payload moderationRemovedPayload,
) error {
	h.log.Info("Soft-deleting comment due to moderation removal",
		zap.String("comment_id", commentID.String()),
		zap.String("case_id", payload.CaseID),
	)

	// Defensive: constructor rejects nil, but a zero-value handler must not
	// silently acknowledge enforcement. Return an error so the outbox
	// retry/DLQ lifecycle handles it.
	if h.commentService == nil {
		return fmt.Errorf("moderation enforcement unavailable: commentService is not configured")
	}

	enforcementID := parseEnforcementID(payload)

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.enforceLifecycle(ctx, tx, enforcementID, func() error {
			return h.commentService.SoftDeleteForModeration(ctx, tx, commentID)
		})
	})

	if err != nil {
		h.log.Error("Failed to soft-delete comment for moderation",
			zap.String("comment_id", commentID.String()),
			zap.String("case_id", payload.CaseID),
			zap.Error(err),
		)
		return fmt.Errorf("soft-delete comment failed: %w", err)
	}

	h.log.Info("Successfully soft-deleted comment for moderation",
		zap.String("comment_id", commentID.String()),
		zap.String("case_id", payload.CaseID),
	)

	return nil
}

// handlePostRestored restores content via PostService.
//
// Creates its own transaction for the restore operation.
// Idempotent: calling on already-restored content returns nil.
func (h *ModerationEventHandler) handlePostRestored(
	ctx context.Context,
	postID uuid.UUID,
	payload moderationRestoredPayload,
) error {
	h.log.Info("Restoring content due to approved appeal",
		zap.String("post_id", postID.String()),
		zap.String("case_id", payload.CaseID),
		zap.String("appeal_id", payload.AppealID),
	)

	// Defensive: constructor rejects nil (see handlePostRemoved).
	if h.postService == nil {
		return fmt.Errorf("moderation enforcement unavailable: postService is not configured")
	}

	// Execute restoration in a new transaction
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.postService.RestoreFromModeration(ctx, tx, postID)
	})

	if err != nil {
		h.log.Error("Failed to restore content for approved appeal",
			zap.String("post_id", postID.String()),
			zap.String("case_id", payload.CaseID),
			zap.String("appeal_id", payload.AppealID),
			zap.Error(err),
		)
		// Return error to trigger retry
		return fmt.Errorf("restore content failed: %w", err)
	}

	h.log.Info("Successfully restored content for approved appeal",
		zap.String("post_id", postID.String()),
		zap.String("case_id", payload.CaseID),
		zap.String("appeal_id", payload.AppealID),
	)

	return nil
}

// handleCommentRestored restores comment via CommentService.
//
// Creates its own transaction for the restore operation.
// Idempotent: calling on already-restored comment returns nil.
func (h *ModerationEventHandler) handleCommentRestored(
	ctx context.Context,
	commentID uuid.UUID,
	payload moderationRestoredPayload,
) error {
	h.log.Info("Restoring comment due to approved appeal",
		zap.String("comment_id", commentID.String()),
		zap.String("case_id", payload.CaseID),
		zap.String("appeal_id", payload.AppealID),
	)

	// Defensive: constructor rejects nil (see handlePostRemoved).
	if h.commentService == nil {
		return fmt.Errorf("moderation enforcement unavailable: commentService is not configured")
	}

	// Execute restoration in a new transaction
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.commentService.RestoreFromModeration(ctx, tx, commentID)
	})

	if err != nil {
		h.log.Error("Failed to restore comment for approved appeal",
			zap.String("comment_id", commentID.String()),
			zap.String("case_id", payload.CaseID),
			zap.String("appeal_id", payload.AppealID),
			zap.Error(err),
		)
		// Return error to trigger retry
		return fmt.Errorf("restore comment failed: %w", err)
	}

	h.log.Info("Successfully restored comment for approved appeal",
		zap.String("comment_id", commentID.String()),
		zap.String("case_id", payload.CaseID),
		zap.String("appeal_id", payload.AppealID),
	)

	return nil
}

// handleForSaleRemoved handles For Sale enforcement.
//
// CANONICAL ENFORCEMENT LIFECYCLE: MarkProcessing → Withdraw → MarkSucceeded
// All within one transaction for atomicity.
//
// IDEMPOTENT: Safe to retry - Withdraw() validates For Sale state.
// InvalidTransitionError (already terminal) is handled INSIDE enforceLifecycle
// so that the lifecycle always passes through processing → succeeded.
func (h *ModerationEventHandler) handleForSaleRemoved(
	ctx context.Context,
	forSaleID uuid.UUID,
	payload moderationRemovedPayload,
) error {
	h.log.Info("Handling For Sale moderation removal",
		zap.String("for_sale_id", forSaleID.String()),
		zap.String("case_id", payload.CaseID),
		zap.String("decision_note", fmt.Sprintf("%v", payload.DecisionNote)),
	)

	// Defensive: constructor rejects nil (see handlePostRemoved).
	if h.forSaleService == nil {
		return fmt.Errorf("moderation enforcement unavailable: forSaleService is not configured")
	}

	enforcementID := parseEnforcementID(payload)

	// Canonical enforcement lifecycle within a single transaction.
	// InvalidTransitionError is caught INSIDE the target function so that
	// MarkProcessing → MarkSucceeded always executes atomically.
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.enforceLifecycle(ctx, tx, enforcementID, func() error {
			withdrawErr := h.forSaleService.Withdraw(ctx, tx, forSaleID)
			if withdrawErr != nil {
				// IDEMPOTENCY: If For Sale is already in a terminal state
				// (withdrawn/sold), Withdraw() returns InvalidTransitionError.
				// The sale is no longer purchasable, which is the moderation intent.
				var ite *forSaleEntity.InvalidTransitionError
				if errors.As(withdrawErr, &ite) {
					h.log.Info("For Sale already in terminal state, treating as idempotent",
						zap.String("for_sale_id", forSaleID.String()),
						zap.String("case_id", payload.CaseID),
						zap.String("current_status", string(ite.CurrentStatus)),
						zap.String("target_status", string(ite.TargetStatus)),
					)
					return nil // Skip mutation, lifecycle proceeds to MarkSucceeded
				}
				return withdrawErr // Real failure — TX rolls back, outbox retries
			}
			return nil
		})
	})

	if err != nil {
		h.log.Error("Failed to withdraw For Sale for moderation",
			zap.String("for_sale_id", forSaleID.String()),
			zap.String("case_id", payload.CaseID),
			zap.Error(err),
		)
		return fmt.Errorf("withdraw For Sale failed: %w", err)
	}

	h.log.Info("Successfully withdrew For Sale for moderation",
		zap.String("for_sale_id", forSaleID.String()),
		zap.String("case_id", payload.CaseID),
	)

	return nil
}

// handleAuctionRemoved handles auction moderation enforcement.
//
// CANONICAL ENFORCEMENT LIFECYCLE: MarkProcessing → CancelForModeration → MarkSucceeded
// All within one transaction for atomicity.
//
// IDEMPOTENT: Non-cancellable states (ended, cancelled) return
// InvalidTransitionError which is handled INSIDE enforceLifecycle so that
// the lifecycle always passes through processing → succeeded.
func (h *ModerationEventHandler) handleAuctionRemoved(
	ctx context.Context,
	auctionID uuid.UUID,
	payload moderationRemovedPayload,
) error {
	h.log.Info("Handling auction moderation removal",
		zap.String("auction_id", auctionID.String()),
		zap.String("case_id", payload.CaseID),
	)

	// Defensive: constructor rejects nil (see handlePostRemoved).
	if h.auctionService == nil {
		return fmt.Errorf("moderation enforcement unavailable: auctionService is not configured")
	}

	enforcementID := parseEnforcementID(payload)

	// Canonical enforcement lifecycle within a single transaction.
	// InvalidTransitionError is caught INSIDE the target function so that
	// MarkProcessing → MarkSucceeded always executes atomically.
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.enforceLifecycle(ctx, tx, enforcementID, func() error {
			cancelErr := h.auctionService.CancelForModeration(ctx, tx, auctionID)
			if cancelErr != nil {
				// IDEMPOTENCY: Non-cancellable states (ended, cancelled) cannot
				// transition to cancelled. Auction is no longer active.
				var ite *auctionEntity.InvalidTransitionError
				if errors.As(cancelErr, &ite) {
					h.log.Info("Auction already in terminal state, treating as idempotent",
						zap.String("auction_id", auctionID.String()),
						zap.String("case_id", payload.CaseID),
						zap.String("current_status", string(ite.CurrentStatus)),
					)
					return nil // Skip mutation, lifecycle proceeds to MarkSucceeded
				}
				return cancelErr // Real failure — TX rolls back, outbox retries
			}
			return nil
		})
	})

	if err != nil {
		h.log.Error("Failed to cancel auction for moderation",
			zap.String("auction_id", auctionID.String()),
			zap.String("case_id", payload.CaseID),
			zap.Error(err),
		)
		return fmt.Errorf("cancel auction failed: %w", err)
	}

	h.log.Info("Successfully cancelled auction for moderation",
		zap.String("auction_id", auctionID.String()),
		zap.String("case_id", payload.CaseID),
	)

	return nil
}

// handleUserAction handles user enforcement.
//
// CANONICAL ENFORCEMENT LIFECYCLE: MarkProcessing → suspend user → MarkSucceeded
// All within one transaction for atomicity.
//
// IDEMPOTENT: Only updates if not already suspended.
func (h *ModerationEventHandler) handleUserAction(
	ctx context.Context,
	userID uuid.UUID,
	payload moderationRemovedPayload,
) error {
	h.log.Info("Handling user moderation action",
		zap.String("user_id", userID.String()),
		zap.String("case_id", payload.CaseID),
		zap.String("decision_note", fmt.Sprintf("%v", payload.DecisionNote)),
	)

	// Defensive: constructor rejects nil (see handlePostRemoved).
	if h.userRepo == nil {
		return fmt.Errorf("moderation enforcement unavailable: userRepo is not configured")
	}

	enforcementID := parseEnforcementID(payload)

	// Canonical enforcement lifecycle within a single transaction.
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.enforceLifecycle(ctx, tx, enforcementID, func() error {
			// Serialize this suspension against the canonical full-access admin
			// invariant. The lock is taken BEFORE the read-modify-write so a
			// moderation suspension cannot interleave with a concurrent
			// suspend/ban/demotion/capability-revocation and together drop the
			// full-access admin count to zero.
			if err := invariant.Lock(ctx, tx); err != nil {
				return err
			}

			// Lock user for update
			user, err := h.userRepo.GetByIDForUpdate(ctx, tx, userID)
			if err != nil {
				return fmt.Errorf("failed to lock user: %w", err)
			}

			// IDEMPOTENCY CHECK: Only update if not already suspended
			if user.AccountStatus == "suspended" {
				h.log.Info("User already suspended, skipping update",
					zap.String("user_id", userID.String()),
				)
				return nil // Already suspended - idempotent
			}

			// Update account status to suspended
			user.AccountStatus = "suspended"
			user.UpdatedAt = time.Now()

			// Persist the change
			if err := h.userRepo.Update(ctx, tx, user); err != nil {
				return fmt.Errorf("failed to update user status: %w", err)
			}

			// INVARIANT: the system must always retain at least one active
			// full-access admin. Recomputed from this transaction's own visible
			// state after the suspension, so a failure rolls the whole enforcement
			// transaction back and surfaces invariant.ErrLastFullAccessAdmin to
			// the outbox worker.
			return invariant.Verify(ctx, tx)
		})
	})

	if err != nil {
		h.log.Error("Failed to suspend user for moderation",
			zap.String("user_id", userID.String()),
			zap.String("case_id", payload.CaseID),
			zap.Error(err),
		)
		return fmt.Errorf("suspend user failed: %w", err)
	}

	h.log.Info("Successfully suspended user for moderation",
		zap.String("user_id", userID.String()),
		zap.String("case_id", payload.CaseID),
	)

	return nil
}

// handleForSaleRestored handles For Sale restoration (appeal approved).
//
// ENFORCEMENT (when the restored event carries enforcement_id):
// MarkProcessing → RestoreFromModeration → MarkSucceeded or MarkDeferred.
//   - Activated / AlreadyActive → MarkSucceeded (restoration achieved).
//   - Held (deferred listing, or withdrawn with business-invalid origin),
//     sold, missing row → MarkDeferred with the machine-readable reason:
//     execution completed, the listing deliberately stays as-is. The event
//     is consumed — never retried.
//
// Infrastructure failures return an error: the tx rolls back, enforcement
// stays processing, and outbox redelivery retries (MarkProcessing and
// MarkDeferred/MarkSucceeded are guarded and idempotent on redelivery).
//
// Without enforcement_id (legacy events) the listing mutation runs untracked,
// preserving the previous behavior.
//
// Outbox success and enforcement outcome stay distinct: outbox succeeded means
// the event was handled; the enforcement row records whether the listing was
// restored or deliberately held.
func (h *ModerationEventHandler) handleForSaleRestored(
	ctx context.Context,
	forSaleID uuid.UUID,
	payload moderationRestoredPayload,
) error {
	h.log.Info("Restoring For Sale due to approved appeal",
		zap.String("for_sale_id", forSaleID.String()),
		zap.String("case_id", payload.CaseID),
		zap.String("appeal_id", payload.AppealID),
	)

	// Defensive: constructor rejects nil (see handlePostRemoved).
	if h.forSaleService == nil {
		return fmt.Errorf("moderation enforcement unavailable: forSaleService is not configured")
	}

	var enforcementID *uuid.UUID
	if payload.EnforcementID != "" {
		id, err := uuid.Parse(payload.EnforcementID)
		if err != nil {
			h.log.Error("Invalid enforcement ID in restoration payload",
				zap.String("event_enforcement_id", payload.EnforcementID),
				zap.Error(err),
			)
			// Don't retry on malformed payload — same contract as resource_id.
			return nil
		}
		enforcementID = &id
	}

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		if enforcementID == nil {
			_, rerr := h.forSaleService.RestoreFromModeration(ctx, tx, forSaleID)
			return rerr
		}
		if h.enfRepo == nil {
			return fmt.Errorf("moderation enforcement unavailable: event carries enforcement_id but enforcement repository is not configured")
		}
		if err := h.enfRepo.MarkProcessing(ctx, tx, *enforcementID); err != nil {
			return fmt.Errorf("mark enforcement processing failed: %w", err)
		}
		outcome, rerr := h.forSaleService.RestoreFromModeration(ctx, tx, forSaleID)
		if rerr != nil {
			if isNonRetryableRestoreError(rerr) || errors.Is(rerr, commerceshared.ErrListingOriginNotConfigured) {
				// Deliberate hold (sold, missing row, or withdrawn with
				// business-invalid origin): record deferred and consume.
				if derr := h.enfRepo.MarkDeferred(ctx, tx, *enforcementID, rerr.Error()); derr != nil {
					return fmt.Errorf("mark enforcement deferred failed: %w", derr)
				}
				h.log.Warn("For Sale restoration held (not retryable) — enforcement deferred",
					zap.String("for_sale_id", forSaleID.String()),
					zap.String("case_id", payload.CaseID),
					zap.Error(rerr),
				)
				return nil
			}
			return fmt.Errorf("restore For Sale failed: %w", rerr)
		}
		switch outcome {
		case forSaleApp.ModerationRestoreActivated, forSaleApp.ModerationRestoreAlreadyActive:
			if err := h.enfRepo.MarkSucceeded(ctx, tx, *enforcementID); err != nil {
				return fmt.Errorf("mark enforcement succeeded failed: %w", err)
			}
		case forSaleApp.ModerationRestoreHeld:
			// Deferred-listing audited no-op: never activated, held by policy.
			if err := h.enfRepo.MarkDeferred(ctx, tx, *enforcementID, "restoration not applicable: listing deferred; origin healing required"); err != nil {
				return fmt.Errorf("mark enforcement deferred failed: %w", err)
			}
		default:
			return fmt.Errorf("unknown moderation restore outcome %q", outcome)
		}
		return nil
	})

	if err != nil {
		// GUARD: sold For Sale (or unknown status) without enforcement tracking
		// is not applicable — do not retry. (With enforcement_id the same
		// classification already consumed the event inside the transaction.)
		// A business-invalid origin on a legacy event is likewise consumed:
		// the listing stays withdrawn and there is no enforcement row to
		// record — retrying would loop forever without ever activating.
		if enforcementID == nil && (isNonRetryableRestoreError(err) || errors.Is(err, commerceshared.ErrListingOriginNotConfigured)) {
			h.log.Warn("For Sale not eligible for moderation restore (sold, unexpected status, or invalid origin) — skipping",
				zap.String("for_sale_id", forSaleID.String()),
				zap.String("case_id", payload.CaseID),
				zap.Error(err),
			)
			return nil
		}
		h.log.Error("Failed to restore For Sale for moderation",
			zap.String("for_sale_id", forSaleID.String()),
			zap.String("case_id", payload.CaseID),
			zap.Error(err),
		)
		return fmt.Errorf("restore For Sale failed: %w", err)
	}

	h.log.Info("Successfully restored For Sale from moderation",
		zap.String("for_sale_id", forSaleID.String()),
		zap.String("case_id", payload.CaseID),
	)

	return nil
}

// isNonRetryableRestoreError returns true if the restore error should not
// trigger a retry (sold inventory, unknown status, or not-found with no-op intent).
func isNonRetryableRestoreError(err error) bool {
	if err == nil {
		return false
	}
	// IDENTITY FIRST: a missing For Sale row is terminal for moderation
	// restore. Classify the producer's sentinel, never its message.
	if errors.Is(err, forSaleEntity.ErrForSaleNotFound) {
		return true
	}
	// MarkActiveFromModeration still returns untyped terminal rejections, so
	// these two canonical phrases remain the classification contract.
	msg := err.Error()
	return strings.Contains(msg, "status is sold") ||
		strings.Contains(msg, "unexpected status")
}

// handleAuctionRestored handles auction restoration (appeal approved).
//
// INTENTIONALLY UNSUPPORTED: Auction restoration via moderation appeal is not
// implemented. Auctions that are cancelled by moderation cannot be automatically
// restarted because:
//   - Auction timing is deterministic (scheduled start/end times must be reset)
//   - Bid state cannot be safely reconstructed
//   - Settlement windows may have passed
//
// Seller action required: create a new auction after the appeal is resolved.
//
// This is NOT a silent no-op bug — it is an explicit, documented decision.
// The notification (moderation.auction.restored) informs the seller the appeal
// succeeded; the seller understands they must re-list.
func (h *ModerationEventHandler) handleAuctionRestored(
	ctx context.Context,
	auctionID uuid.UUID,
	payload moderationRestoredPayload,
) error {
	h.log.Info("Auction moderation appeal approved — seller must create new auction (restoration intentionally unsupported)",
		zap.String("auction_id", auctionID.String()),
		zap.String("case_id", payload.CaseID),
		zap.String("appeal_id", payload.AppealID),
	)
	return nil
}

// handleUserRestored handles user restoration (appeal approved).
//
// ENFORCEMENT: Reactivate user account by setting account_status = 'active'.
// This restores user capabilities and allows normal actions.
//
// IDEMPOTENT: Only updates if not already active.
func (h *ModerationEventHandler) handleUserRestored(
	ctx context.Context,
	userID uuid.UUID,
	payload moderationRestoredPayload,
) error {
	h.log.Info("Restoring user due to approved appeal",
		zap.String("user_id", userID.String()),
		zap.String("case_id", payload.CaseID),
		zap.String("appeal_id", payload.AppealID),
	)

	// Defensive: constructor rejects nil (see handlePostRemoved).
	if h.userRepo == nil {
		return fmt.Errorf("moderation enforcement unavailable: userRepo is not configured")
	}

	// Execute restoration in a new transaction
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		// Lock user for update
		user, err := h.userRepo.GetByIDForUpdate(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("failed to lock user: %w", err)
		}

		// IDEMPOTENCY CHECK: Only update if not already active
		if user.AccountStatus == "active" {
			h.log.Info("User already active, skipping update",
				zap.String("user_id", userID.String()),
			)
			return nil // Already active - idempotent
		}

		// BAN PERMANENCE GUARD: Moderation restoration MUST NOT revive
		// banned accounts. Ban reversal requires explicit admin unban
		// with governance.user.unban capability.
		if user.AccountStatus == "banned" {
			h.log.Warn("Cannot restore banned user via moderation appeal — requires explicit admin unban",
				zap.String("user_id", userID.String()),
				zap.String("case_id", payload.CaseID),
				zap.String("appeal_id", payload.AppealID),
			)
			return nil // Do not retry — this is a policy decision, not a transient error
		}

		// Update account status to active
		user.AccountStatus = "active"
		user.UpdatedAt = time.Now()

		// Persist the change
		if err := h.userRepo.Update(ctx, tx, user); err != nil {
			return fmt.Errorf("failed to update user status: %w", err)
		}

		return nil
	})

	if err != nil {
		h.log.Error("Failed to restore user for approved appeal",
			zap.String("user_id", userID.String()),
			zap.String("case_id", payload.CaseID),
			zap.String("appeal_id", payload.AppealID),
			zap.Error(err),
		)
		// Return error to trigger retry
		return fmt.Errorf("restore user failed: %w", err)
	}

	h.log.Info("Successfully restored user for approved appeal",
		zap.String("user_id", userID.String()),
		zap.String("case_id", payload.CaseID),
		zap.String("appeal_id", payload.AppealID),
	)

	return nil
}
