package worker

import (
	"context"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"sync"
	"time"

	"github.com/google/uuid"
	supportRepo "github.com/hishumi/backend/internal/governance/support/repository"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// =============================================================================
// SLA ESCALATION WORKER — TIMELY RESPONSE NOTIFICATIONS
// =============================================================================
//
// This worker enforces SLA policies for support tickets:
// - First Response: Warning at 45min, Breach at 60min
// - Resolution: Warning at 75% SLA, Breach at 100% SLA
//
// IDEMPOTENCY VIA EVENT LAYER:
// - Checks outbox table for existing events before emitting
// - Only 1 warning per ticket per stage
// - Only 1 breach per ticket per stage
// - No database state in domain entities
//
// EVENTS EMITTED: none (ticket.sla.* emission removed; admin SLA display is
// computed on-the-fly via ComputeSLAMetrics/Simple, not from outbox events).
// =============================================================================

const (
	// DefaultSLAEscalationPollInterval is how often to check for SLA violations
	DefaultSLAEscalationPollInterval = 5 * time.Minute
	// DefaultSLAEscalationBatchSize is the default number of tickets to process per batch
	DefaultSLAEscalationBatchSize = 50
)

// SLA thresholds for support tickets
const (
	// First response SLA thresholds
	TicketFirstResponseWarningThreshold = 45 * time.Minute
	TicketFirstResponseBreachThreshold  = 60 * time.Minute

	// Resolution SLA thresholds (24 hour resolution SLA)
	TicketResolutionWarningThreshold = 18 * time.Hour // 75% of 24 hours
	TicketResolutionBreachThreshold  = 24 * time.Hour // 100% of 24 hours
)

// SLAEscalationRepository defines the interface for SLA escalation operations.
//
// TYPED BOUNDARY: returns strongly-typed rows (TicketSLARow)
// rather than map[string]interface{}. This eliminates an entire class of
// runtime panic on type drift: the worker can no longer be crashed by a
// scan that returns uuid.UUID where the worker expected string, or
// *time.Time where it expected time.Time.
type SLAEscalationRepository interface {
	// FindTicketsForSLACheck finds tickets that need SLA checking.
	// Returns tickets that are in open states and haven't been resolved/closed.
	FindTicketsForSLACheck(ctx context.Context, tx db.Tx, limit int) ([]supportRepo.TicketSLARow, error)
}

// SLAEscalationWorker enforces SLA policies for support tickets.
//
// This worker processes support tickets:
// 1. First response warnings and breaches
// 2. Resolution warnings and breaches
//
// All events are emitted to the outbox for notification processing.
// IDEMPOTENCY: Checks outbox table for existing events before emitting.
type SLAEscalationWorker struct {
	db        Transactor
	repo      SLAEscalationRepository
	outbox    OutboxInserter
	log       *zap.Logger
	batchSize int

	// Worker lifecycle
	mu      sync.RWMutex
	running bool
	stopCh  chan struct{}
	wg      sync.WaitGroup

	// Context for shutdown
	shutdownCtx context.Context
	cancelFn    context.CancelFunc

	// Worker identifier for logging
	workerID string

	// Poll interval for periodic processing
	pollInterval time.Duration
}

// NewSLAEscalationWorker creates a new SLA escalation worker.
func NewSLAEscalationWorker(
	db Transactor,
	repo SLAEscalationRepository,
	outbox OutboxInserter,
	log *zap.Logger,
) *SLAEscalationWorker {
	if log == nil {
		log = zap.NewNop()
	}

	workerID := fmt.Sprintf("sla-escalation-worker-%s", uuid.New().String()[:8])

	return &SLAEscalationWorker{
		db:           db,
		repo:         repo,
		outbox:       outbox,
		log:          log,
		batchSize:    DefaultSLAEscalationBatchSize,
		pollInterval: DefaultSLAEscalationPollInterval,
		stopCh:       make(chan struct{}),
		workerID:     workerID,
	}
}

// Start begins processing SLA escalations in the background.
func (w *SLAEscalationWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.running {
		w.log.Warn("SLAEscalationWorker already running",
			zap.String("worker_id", w.workerID),
		)
		return
	}

	w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())
	w.stopCh = make(chan struct{})
	w.running = true

	w.wg.Add(1)
	go w.run()

	w.log.Info("SLAEscalationWorker started",
		zap.String("worker_id", w.workerID),
		zap.Duration("poll_interval", w.pollInterval),
		zap.Int("batch_size", w.batchSize),
	)
}

// Stop gracefully shuts down the worker.
func (w *SLAEscalationWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.running {
		return
	}

	w.log.Info("SLAEscalationWorker stopping",
		zap.String("worker_id", w.workerID),
	)

	// Signal shutdown
	w.cancelFn()
	close(w.stopCh)

	// Wait for run loop to exit
	w.wg.Wait()

	w.running = false

	w.log.Info("SLAEscalationWorker stopped",
		zap.String("worker_id", w.workerID),
	)
}

// IsRunning returns true if the worker is currently running.
func (w *SLAEscalationWorker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

// run is the main worker loop.
func (w *SLAEscalationWorker) run() {
	defer w.wg.Done()

	// Create ticker for periodic sweeps
	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	// Do immediate sweep on startup
	w.processSweep()

	for {
		select {
		case <-w.shutdownCtx.Done():
			w.log.Debug("SLAEscalationWorker shutdown requested",
				zap.String("worker_id", w.workerID),
			)
			return

		case <-ticker.C:
			w.processSweep()

		case <-w.stopCh:
			w.log.Debug("SLAEscalationWorker stop signal received",
				zap.String("worker_id", w.workerID),
			)
			return
		}
	}
}

// processSweep executes one sweep of all SLA checks.
func (w *SLAEscalationWorker) processSweep() {
	w.log.Debug("SLAEscalationWorker starting sweep",
		zap.String("worker_id", w.workerID),
	)

	startTime := time.Now()

	ctx := w.shutdownCtx

	// Process support tickets
	if err := w.ProcessTicketsSLA(ctx); err != nil {
		w.log.Error("Ticket SLA processing failed", zap.Error(err))
	}

	duration := time.Since(startTime)

	w.log.Debug("SLAEscalationWorker sweep completed",
		zap.String("worker_id", w.workerID),
		zap.Duration("duration", duration),
	)
}

// ProcessTicketsSLA checks SLA compliance for support tickets.
func (w *SLAEscalationWorker) ProcessTicketsSLA(ctx context.Context) error {
	// Find tickets that need SLA checking
	var tickets []supportRepo.TicketSLARow
	var err error

	err = w.db.WithTx(ctx, func(tx db.Tx) error {
		tickets, err = w.repo.FindTicketsForSLACheck(ctx, tx, w.batchSize)
		return err
	})
	if err != nil {
		return fmt.Errorf("find tickets for SLA check failed: %w", err)
	}

	if len(tickets) == 0 {
		return nil // No work to do
	}

	w.log.Debug("Checking SLA for tickets",
		zap.Int("count", len(tickets)),
	)

	// Process each ticket
	for _, ticket := range tickets {
		if err := w.checkTicketSLA(ctx, ticket); err != nil {
			w.log.Error("Failed to check ticket SLA",
				zap.String("ticket_id", ticket.ID.String()),
				zap.Error(err),
			)
			// Continue processing other tickets
		}
	}

	return nil
}

// checkTicketSLA checks SLA for a single ticket and sends events.
func (w *SLAEscalationWorker) checkTicketSLA(ctx context.Context, ticket supportRepo.TicketSLARow) error {
	// Defensive validation: a zero UUID indicates upstream scan drift; bail
	// out deterministically instead of emitting events keyed to the nil UUID.
	if ticket.ID == uuid.Nil {
		return fmt.Errorf("ticket row has nil UUID — refusing to process")
	}

	// OBSOLETE: ticket.sla.* event emission was removed. The SLA escalation
	// worker's ticket path is gated OFF (DISABLE_SLA_ESCALATION_WORKER=true)
	// and had no registered consumer handler. Admin SLA display is computed
	// on-the-fly via ComputeSLAMetrics/Simple, not from outbox events.

	return nil
}

// eventExists checks if an SLA event has already been emitted for a given entity.
// Uses the outbox table as the source of truth for idempotency.
//
// RACE-SAFE: Uses exact idempotency_key match instead of LIKE pattern.
// PERFORMANT: Limits query to events from the last 7 days.
func (w *SLAEscalationWorker) eventExists(ctx context.Context, eventType string, entityID uuid.UUID) bool {
	var exists bool

	err := w.db.WithTx(ctx, func(tx db.Tx) error {
		// Check outbox table for existing event with exact idempotency key match
		// Uses exact match for race-safe idempotency check
		// Limits to last 7 days for performance
		query := `
			SELECT EXISTS(
				SELECT 1
				FROM outbox
				WHERE idempotency_key = $1
				AND created_at >= NOW() - INTERVAL '7 days'
				LIMIT 1
			)
		`

		// Build exact idempotency key: {event_type}.{entity_id}
		// For example: "ticket.sla.warning.first_response.123e4567-e89b-12d3-a456-426614174000"
		idempotencyKey := fmt.Sprintf("%s.%s", eventType, entityID.String())

		return tx.QueryRow(ctx, query, idempotencyKey).Scan(&exists)
	})

	if err != nil {
		w.log.Warn("Failed to check event existence, assuming not exists",
			zap.String("event_type", eventType),
			zap.String("entity_id", entityID.String()),
			zap.Error(err),
		)
		return false
	}

	return exists
}

// emitEvent emits an event to the outbox for notification processing.
func (w *SLAEscalationWorker) emitEvent(ctx context.Context, eventType string, payload map[string]any, idempotencyKey string) error {
	// Emit to outbox
	if err := w.db.WithTx(ctx, func(tx db.Tx) error {
		return w.outbox.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(eventType, uuid.Nil, payload, idempotencyKey))
	}); err != nil {
		return fmt.Errorf("insert outbox event failed: %w", err)
	}
	w.log.Debug("SLA event emitted",
		zap.String("event_type", eventType),
		zap.String("idempotency_key", idempotencyKey),
	)
	return nil
}
