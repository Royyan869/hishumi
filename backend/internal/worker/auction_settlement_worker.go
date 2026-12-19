package worker

import (
	"context"
	"encoding/json"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"sync"
	"time"

	"github.com/google/uuid"
	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepo "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	commercegov "github.com/hishumi/backend/internal/commerce/governance/commercegov"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

const (
	// DefaultAuctionSettlementPollInterval is how often the worker checks for
	// expired settlements.
	DefaultAuctionSettlementPollInterval = 5 * time.Minute

	// DefaultAuctionSettlementBatchSize is max auctions to process per poll.
	DefaultAuctionSettlementBatchSize = 50
)

// AuctionSettlementWorker detects auctions whose canonical settlement
// shipping deadline (auction.end_at + 24h) has passed without shipping being
// resolved, classifies the defaulting party, records the canonical commerce
// violation + restriction, and AUTO-RESCHEDULES the auction (scheduled,
// start=now).
//
// SETTLEMENT DEADLINE LOGIC:
//  1. Find auctions in waiting_settlement with end_at + 24h <= NOW().
//  2. Per auction (own transaction, FOR UPDATE):
//     a. Skip if no longer waiting_settlement (already settled/cancelled).
//     b. Skip if shipping_resolved_at IS NOT NULL (shipping phase resolved;
//     payment phase is handled by the payment-expiry machinery).
//     c. Reconcile the current seller quote obligation against the latest
//     normal shipping coverage for the winner's current primary address.
//     If a quote is still required AND seller_quote_provided = false:
//     seller violation (seller_shipping_default) -> auction reschedules.
//     d. Else: buyer shipping violation (buyer_shipping_timeout) -> auction reschedules.
//     EXCEPTION: when the buyer is currently under an active commerce
//     restriction, checkout is forbidden by the platform itself. No new
//     violation is recorded (the same restriction is never extended for an
//     action the system blocked); the auction still reschedules.
//  3. Violation insert + restriction upsert + reschedule transition + outbox event
//     are committed atomically in the auction's own transaction (the
//     restricted-buyer exception writes no violation and emits no event).
//
// WORKER PATTERN:
//   - Phase 1: Short transaction to fetch IDs with SKIP LOCKED
//   - Phase 2: Process each auction in its own transaction
type AuctionSettlementWorker struct {
	db            *db.DB
	auctionSvc    *auctionApp.AuctionService
	auctionRepo   *auctionRepo.AuctionRepository
	violationRepo commercegov.Repository
	outboxRepo    *outboxrepo.OutboxRepository
	log           *zap.Logger
	pollInterval  time.Duration
	batchSize     int

	mu      sync.RWMutex
	running bool
	stopCh  chan struct{}
	wg      sync.WaitGroup

	// Context for shutdown
	shutdownCtx context.Context
	cancelFn    context.CancelFunc
}

// AuctionSettlementWorkerConfig holds worker configuration.
type AuctionSettlementWorkerConfig struct {
	PollInterval time.Duration // How often to check for expired settlements
	BatchSize    int           // Max auctions to process per poll
}

// DefaultAuctionSettlementWorkerConfig returns default configuration.
func DefaultAuctionSettlementWorkerConfig() AuctionSettlementWorkerConfig {
	return AuctionSettlementWorkerConfig{
		PollInterval: DefaultAuctionSettlementPollInterval,
		BatchSize:    DefaultAuctionSettlementBatchSize,
	}
}

// NewAuctionSettlementWorker creates a new auction settlement worker.
func NewAuctionSettlementWorker(
	db *db.DB,
	auctionService *auctionApp.AuctionService,
	violationRepo commercegov.Repository,
	outboxRepo *outboxrepo.OutboxRepository,
	log *zap.Logger,
	cfg AuctionSettlementWorkerConfig,
) *AuctionSettlementWorker {
	if log == nil {
		log = zap.NewNop()
	}

	if cfg.PollInterval == 0 {
		cfg.PollInterval = DefaultAuctionSettlementPollInterval
	}
	if cfg.BatchSize == 0 {
		cfg.BatchSize = DefaultAuctionSettlementBatchSize
	}

	return &AuctionSettlementWorker{
		db:            db,
		auctionSvc:    auctionService,
		auctionRepo:   auctionRepo.NewAuctionRepository(),
		violationRepo: violationRepo,
		outboxRepo:    outboxRepo,
		log:           log,
		pollInterval:  cfg.PollInterval,
		batchSize:     cfg.BatchSize,
		stopCh:        make(chan struct{}),
	}
}

// Start begins detecting expired settlements in the background.
func (w *AuctionSettlementWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.running {
		w.log.Warn("Auction settlement worker already running")
		return
	}

	w.running = true
	w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())
	w.stopCh = make(chan struct{})

	w.wg.Add(1)
	go w.run()

	w.log.Info("Auction settlement worker started",
		zap.Duration("poll_interval", w.pollInterval),
		zap.Int("batch_size", w.batchSize),
	)
}

// Stop gracefully shuts down the worker.
func (w *AuctionSettlementWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.running {
		return
	}

	w.log.Info("Stopping auction settlement worker...")

	w.cancelFn()
	close(w.stopCh)

	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		w.log.Info("Auction settlement worker stopped gracefully")
	case <-time.After(10 * time.Second):
		w.log.Warn("Auction settlement worker shutdown timeout")
	}

	w.running = false
}

// IsRunning returns true if the worker is currently running.
func (w *AuctionSettlementWorker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

// run is the main worker loop.
func (w *AuctionSettlementWorker) run() {
	defer w.wg.Done()

	w.checkExpiredSettlements()

	for {
		select {
		case <-w.shutdownCtx.Done():
			w.log.Info("Worker shutdown requested")
			return

		case <-time.After(w.pollInterval):
			w.checkExpiredSettlements()

		case <-w.stopCh:
			return
		}
	}
}

// checkExpiredSettlements finds and processes expired auction settlements.
//
// PATTERN:
// Phase 1: Short transaction to fetch IDs with SKIP LOCKED
// Phase 2: Process each auction in its own transaction
func (w *AuctionSettlementWorker) checkExpiredSettlements() {
	ctx := context.Background()

	// Phase 1: Short tx just to fetch IDs with SKIP LOCKED.
	auctionIDs, err := w.findExpiredSettlementAuctionIDs(ctx, w.batchSize)
	if err != nil {
		w.log.Error("Failed to find expired settlement auction IDs", zap.Error(err))
		return
	}

	if len(auctionIDs) == 0 {
		return
	}

	w.log.Info("Found expired settlements", zap.Int("count", len(auctionIDs)))

	// Phase 2: Process each auction in its own transaction.
	for _, auctionID := range auctionIDs {
		if err := w.processExpiredSettlement(ctx, auctionID); err != nil {
			w.log.Error("Failed to process expired settlement",
				zap.String("auction_id", auctionID.String()),
				zap.Error(err),
			)
		}
	}
}

// findExpiredSettlementAuctionIDs returns IDs of auctions in
// waiting_settlement whose canonical shipping deadline (end_at + 24h) has
// passed and whose shipping has NOT yet been resolved.
// Phase 1: Short transaction to fetch IDs with SKIP LOCKED.
func (w *AuctionSettlementWorker) findExpiredSettlementAuctionIDs(
	ctx context.Context,
	limit int,
) ([]uuid.UUID, error) {
	var auctionIDs []uuid.UUID

	// Short transaction to fetch and lock IDs.
	err := w.db.WithTx(ctx, func(tx db.Tx) error {
		// SETTLEMENT-METHOD AWARE: this worker is the BID-WIN shipping-timeout
		// authority only. A Buy Now reservation also sits in waiting_settlement
		// with shipping_resolved_at NULL, but its failure is owned by the order
		// payment-expiry path (releaseAuctionOrderBinding) — and per the owner
		// decision a failed Buy Now incurs NO buyer/seller violation. Exclude
		// buy_now reservations so this worker can never mis-attribute a
		// shipping default for a Buy Now purchase.
		query := `
			SELECT id
			FROM auctions
			WHERE status = 'waiting_settlement'
			  AND shipping_resolved_at IS NULL
			  AND settlement_method IS DISTINCT FROM 'buy_now'
			  AND end_at + INTERVAL '24 hours' <= NOW()
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		`

		rows, err := tx.Query(ctx, query, limit)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			auctionIDs = append(auctionIDs, id)
		}

		return rows.Err()
	})

	return auctionIDs, err
}

// processExpiredSettlement processes a single expired settlement within its
// own transaction. Phase 2: each auction is processed in a separate
// transaction. Deterministic and idempotent: only one transaction can
// transition the auction because the row is locked FOR UPDATE and the status
// is re-verified after the lock is acquired.
func (w *AuctionSettlementWorker) processExpiredSettlement(
	ctx context.Context,
	auctionID uuid.UUID,
) error {
	return w.db.WithTx(ctx, func(tx db.Tx) error {
		// Load the auction FOR UPDATE (serializes against a concurrent
		// checkout order creation / duplicate worker).
		auction, err := w.auctionRepo.GetForUpdate(ctx, tx, auctionID)
		if err != nil {
			return err
		}

		// Double-check status (may have been settled by a checkout order now).
		if auction.Status != entity.StatusWaitingSettlement {
			w.log.Info("Auction no longer in waiting_settlement, skipping",
				zap.String("auction_id", auctionID.String()),
				zap.String("current_status", string(auction.Status)),
			)
			return nil
		}

		// Shipping phase already resolved — the payment phase owns the auction
		// now (payment expiry auto-reschedules it). Do NOT classify a shipping
		// failure.
		if auction.ShippingResolvedAt != nil {
			w.log.Info("Auction shipping already resolved, skipping deadline enforcement",
				zap.String("auction_id", auctionID.String()),
				zap.String("shipping_resolved_at", auction.ShippingResolvedAt.Format(time.RFC3339)),
			)
			return nil
		}

		// Verify the canonical deadline has actually passed (belt-and-
		// suspenders; the phase-1 query already filtered on it). Single
		// deadline predicate shared with the preview + POST /orders checks.
		if !auction.SettlementDeadlinePassed(time.Now()) {
			w.log.Info("Auction settlement deadline not yet reached, skipping",
				zap.String("auction_id", auctionID.String()),
			)
			return nil
		}

		// Reconcile the seller quote obligation against the CURRENT normal
		// shipping coverage. The stored seller_action_required bit was computed
		// at auction end and is not authority after the seller edits shipping.
		// If the latest coverage reaches the winner's current primary address,
		// the seller must not be treated as defaulting for not quoting.
		sellerQuoteRequired, evaluable, err := w.auctionSvc.EvaluateSellerQuoteRequirement(ctx, tx, auction)
		if err != nil {
			return fmt.Errorf("failed to evaluate current seller shipping obligation: %w", err)
		}
		if !evaluable {
			// No usable winner address: preserve the lifecycle classification
			// that was recorded when the auction ended.
			sellerQuoteRequired = auction.SellerActionRequired
		}

		// Classify the defaulting party from the reconciled obligation and the
		// canonical quote flag.
		var violatedUserID uuid.UUID
		var violationType commercegov.ViolationType
		var reason string
		switch {
		case sellerQuoteRequired && !auction.SellerQuoteProvided:
			// Case A: seller is currently required to provide a private quote
			// and did not within end_at + 24h.
			violatedUserID = auction.SellerID
			violationType = commercegov.ViolationSellerShippingDefault
			reason = "seller failed to provide required private shipping quote before settlement deadline"
		default:
			// Case B: buyer failed to resolve shipping within end_at + 24h
			// (or Case A where the seller has provided a quote and the buyer
			// failed to accept/resolve).
			if auction.WinnerID() == nil {
				w.log.Warn("Auction in waiting_settlement without winner; treating as buyer timeout but no winner to restrict",
					zap.String("auction_id", auctionID.String()),
				)
				violatedUserID = auction.SellerID
				violationType = commercegov.ViolationSellerShippingDefault
				reason = "auction in waiting_settlement with no winner; auto-rescheduled"
				break
			}
			violatedUserID = *auction.WinnerID()
			violationType = commercegov.ViolationBuyerShippingTimeout
			reason = "buyer failed to resolve shipping before settlement deadline"
		}

		// If the buyer is the party that would be penalized and an active
		// commerce restriction currently forbids checkout, the platform itself
		// made the failure unavoidable. Do not record a new violation or extend
		// the same restriction for an action the system blocked; the existing
		// restriction remains fully enforced. The auction still returns to the
		// market so the seller is not left with a stuck settlement.
		if violationType == commercegov.ViolationBuyerShippingTimeout {
			restricted, _, restrictionErr := commercegov.IsUserRestricted(ctx, tx, w.violationRepo, violatedUserID)
			if restrictionErr != nil {
				return restrictionErr
			}
			if restricted {
				w.log.Info("Buyer checkout blocked by active commerce restriction; rescheduling without a new violation",
					zap.String("auction_id", auction.ID.String()),
					zap.String("buyer_id", violatedUserID.String()),
				)

				if err := w.auctionSvc.RescheduleAfterSettlementFailure(ctx, tx, auction); err != nil {
					return err
				}

				return nil
			}
		}

		// Record the canonical violation + apply/extend the restriction
		// (atomic with the auction transition below).
		violation, restriction, err := commercegov.RecordViolationAndRestrict(
			ctx, tx, w.violationRepo, commercegov.RecordInput{
				UserID:        violatedUserID,
				ViolationType: violationType,
				SourceType:    commercegov.SourceTypeAuction,
				SourceID:      auction.ID,
				Reason:        reason,
				Metadata: map[string]any{
					"deadline":               auction.SettlementDeadline().Format(time.RFC3339),
					"end_at":                 auction.EndAt.Format(time.RFC3339),
					"seller_action_required": sellerQuoteRequired,
					"seller_quote_provided":  auction.SellerQuoteProvided,
				},
			},
		)
		if err != nil {
			return err
		}

		// Capture pre-transition identity for the event payload (the reschedule
		// clears CurrentWinnerID).
		var priorWinnerID uuid.UUID
		if auction.WinnerID() != nil {
			priorWinnerID = *auction.WinnerID()
		}

		// AUTO-RESCHEDULE the auction (clears order binding, shipping
		// resolution, seller flags, current bid + winner; re-enters the market
		// at start=now) and persist.
		if err := w.auctionSvc.RescheduleAfterSettlementFailure(ctx, tx, auction); err != nil {
			return err
		}

		// Emit the canonical settlement-failed event for downstream
		// notification consumers.
		if err := w.emitSettlementFailedEvent(ctx, tx, auction, violation, restriction, priorWinnerID); err != nil {
			return err
		}

		w.log.Warn("Auction settlement deadline reached - auction auto-rescheduled",
			zap.String("auction_id", auctionID.String()),
			zap.String("violated_user_id", violatedUserID.String()),
			zap.String("violation_type", string(violationType)),
			zap.String("restricted_until", restriction.RestrictedUntil.Format(time.RFC3339)),
		)

		return nil
	})
}

// emitSettlementFailedEvent emits the auction.settlement_failed outbox event.
// payload shape:
//
//	{ "auction_id", "violated_user_id", "violation_type", "seller_id",
//	  "winner_id", "violation_id", "restricted_until", "timestamp" }
func (w *AuctionSettlementWorker) emitSettlementFailedEvent(
	ctx context.Context,
	tx db.Tx,
	auction *entity.Auction,
	violation *commercegov.Violation,
	restriction *commercegov.Restriction,
	winnerID uuid.UUID,
) error {
	payload := map[string]interface{}{
		"auction_id":       auction.ID.String(),
		"violated_user_id": violation.UserID.String(),
		"violation_type":   string(violation.ViolationType),
		"seller_id":        auction.SellerID.String(),
		"winner_id":        winnerID.String(),
		"violation_id":     violation.ID.String(),
		"restricted_until": restriction.RestrictedUntil.Format(time.RFC3339),
		"timestamp":        time.Now().UTC().Format(time.RFC3339),
	}
	payloadBytes, _ := json.Marshal(payload)

	return w.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("auction.settlement_failed", auction.ID, payloadBytes))
}
