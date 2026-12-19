// Package worker provides background workers for various async tasks.
// This file contains the projection worker that maintains read models.
//
// ⚠️  SCHEMA-ALIGNED STANDBY WORKER
// Schema and code are consistent as of migration 000142. Worker remains
// disabled pending dev/staging smoke-test validation.
//
// Canonical projection scope:
//   - order_summaries  — order list for buyer, seller, admin
//   - projection_tracker — idempotency guard for event consumption
//
// To enable: set env PROJECTION_WORKER=true (or omit DISABLE_PROJECTION_WORKER).
// See serverboot/dependencies.go for the env gate.
package worker

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/events"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/internal/projection"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

const (
	// DefaultProjectionPollInterval is how often the worker checks for new events
	DefaultProjectionPollInterval = 30 * time.Second

	// DefaultProjectionBatchSize is max events to process per poll
	DefaultProjectionBatchSize = 50
)

// =============================================================================
// PROJECTION WORKER
// =============================================================================

// ProjectionWorker maintains read models by consuming outbox events.
//
// DESIGN PRINCIPLES:
// - No business validation (events are already validated by domain)
// - No state transitions (projections are one-way: write model → read model)
// - No financial recalculation (copies data from write model)
// - Pure projection: denormalizes data for fast reads
//
// FLOW:
// 1. Poll outbox for succeeded events (events already delivered to external systems)
// 2. For each event, RE-QUERY write model for fresh data
// 3. Update the appropriate read model table
// 4. Mark event as processed in projection_tracker
//
// IDEMPOTENCY:
// - Single source of truth: projection_tracker table
// - Replaying same event yields same result (overwrite-based upsert)
// - 1 row per entity: projection is last-known-state only
type ProjectionWorker struct {
	db             *db.DB
	outboxRepo     *outboxRepo.OutboxRepository
	projectionRepo *projection.Repository
	log            *zap.Logger
	pollInterval   time.Duration
	batchSize      int

	mu      sync.RWMutex
	running bool
	stopCh  chan struct{}
	wg      sync.WaitGroup

	// Context for shutdown
	shutdownCtx context.Context
	cancelFn    context.CancelFunc

	// Worker identifier for logging (per-instance UUID, NOT a metric label).
	workerID string

	// metrics is an optional sink-only recorder. nil → silently skip metric emission.
	metrics ProjectionMetricsRecorder
}

// ProjectionWorkerConfig holds worker configuration
type ProjectionWorkerConfig struct {
	PollInterval time.Duration // How often to check for new events
	BatchSize    int           // Max events to process per batch
}

// DefaultProjectionWorkerConfig returns default configuration
func DefaultProjectionWorkerConfig() ProjectionWorkerConfig {
	return ProjectionWorkerConfig{
		PollInterval: DefaultProjectionPollInterval,
		BatchSize:    DefaultProjectionBatchSize,
	}
}

// NewProjectionWorker creates a new projection worker
func NewProjectionWorker(
	database *db.DB,
	log *zap.Logger,
	cfg ProjectionWorkerConfig,
) *ProjectionWorker {
	if log == nil {
		log = zap.NewNop()
	}

	if cfg.PollInterval == 0 {
		cfg.PollInterval = DefaultProjectionPollInterval
	}
	if cfg.BatchSize == 0 {
		cfg.BatchSize = DefaultProjectionBatchSize
	}

	workerID := fmt.Sprintf("projection-worker-%s", uuid.New().String()[:8])

	return &ProjectionWorker{
		db:             database,
		outboxRepo:     outboxRepo.NewOutboxRepository(database),
		projectionRepo: projection.NewRepository(database),
		log:            log.With(zap.String("worker", workerID)),
		pollInterval:   cfg.PollInterval,
		batchSize:      cfg.BatchSize,
		stopCh:         make(chan struct{}),
		workerID:       workerID,
	}
}

// SetMetricsRecorder attaches an optional metrics sink. Safe to call before Start.
// The recorder is sink-only and never influences projection state.
func (w *ProjectionWorker) SetMetricsRecorder(m ProjectionMetricsRecorder) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.metrics = m
}

// Start begins processing outbox events in the background
func (w *ProjectionWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.running {
		w.log.Warn("Projection worker already running")
		return
	}

	w.running = true
	w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())
	w.stopCh = make(chan struct{})

	if w.metrics != nil {
		w.metrics.SetWorkerRunning(WorkerNameProjection, true)
	}

	w.wg.Add(1)
	go w.run()

	w.log.Info("Projection worker started",
		zap.Duration("poll_interval", w.pollInterval),
		zap.Int("batch_size", w.batchSize),
	)
}

// Stop gracefully shuts down the worker
func (w *ProjectionWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.running {
		return
	}

	w.log.Info("Stopping projection worker...")

	w.cancelFn()
	close(w.stopCh)

	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		w.log.Info("Projection worker stopped gracefully")
	case <-time.After(10 * time.Second):
		w.log.Warn("Projection worker shutdown timeout")
	}

	w.running = false
	if w.metrics != nil {
		w.metrics.SetWorkerRunning(WorkerNameProjection, false)
	}
}

// IsRunning returns true if the worker is currently running
func (w *ProjectionWorker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

// run is the main worker loop
func (w *ProjectionWorker) run() {
	defer w.wg.Done()

	w.processBatch()

	for {
		select {
		case <-w.shutdownCtx.Done():
			w.log.Info("Worker shutdown requested")
			return

		case <-time.After(w.pollInterval):
			w.processBatch()

		case <-w.stopCh:
			return
		}
	}
}

// processBatch processes a batch of succeeded outbox events
func (w *ProjectionWorker) processBatch() {
	ctx := context.Background()

	// Heartbeat after every poll attempt (including empty batches and fetch
	// errors). Staleness of this timestamp exposes a stuck projection worker.
	defer func() {
		if w.metrics != nil {
			w.metrics.RecordWorkerHeartbeat(WorkerNameProjection)
		}
	}()

	// Step 1: Fetch succeeded events that haven't been processed yet
	events, err := w.fetchUnprocessedEvents(ctx, w.batchSize)
	if err != nil {
		w.log.Error("Failed to fetch unprocessed events", zap.Error(err))
		return
	}

	if len(events) == 0 {
		return
	}

	w.log.Debug("Processing projection batch",
		zap.Int("count", len(events)),
		zap.String("worker_id", w.workerID),
	)

	// Step 2: Process each event
	var processed, skipped, failed int

	for _, event := range events {
		if err := w.processEvent(ctx, event); err != nil {
			if errors.Is(err, ErrAlreadyProcessed) {
				skipped++
				if w.metrics != nil {
					w.metrics.RecordProjectionEventProcessed(ProjectionResultSkipped)
				}
				continue
			}
			w.log.Error("Failed to process event",
				zap.String("event_id", event.ID.String()),
				zap.String("event_type", event.EventType),
				zap.Error(err),
			)
			failed++
			if w.metrics != nil {
				w.metrics.RecordProjectionEventProcessed(ProjectionResultFailed)
			}
			continue
		}
		processed++
		if w.metrics != nil {
			w.metrics.RecordProjectionEventProcessed(ProjectionResultProcessed)
		}
	}

	if processed > 0 || skipped > 0 || failed > 0 {
		w.log.Info("Projection batch processed",
			zap.Int("processed", processed),
			zap.Int("skipped", skipped),
			zap.Int("failed", failed),
		)
	}
}

// ErrAlreadyProcessed is returned when an event has already been processed
var ErrAlreadyProcessed = errors.New("event already processed")

// fetchUnprocessedEvents fetches succeeded outbox events that haven't been projected yet
func (w *ProjectionWorker) fetchUnprocessedEvents(
	ctx context.Context,
	limit int,
) ([]outboxRepo.Event, error) {
	var events []outboxRepo.Event

	err := w.db.WithTx(ctx, func(tx db.Tx) error {
		// Fetch succeeded events that are not in projection_tracker
		query := `
			SELECT o.id, o.event_type, o.event_version, o.producer, o.aggregate_type, o.aggregate_id,
			       o.occurred_at, o.payload, o.idempotency_key, COALESCE(o.correlation_id, ''),
			       COALESCE(o.causation_id, ''), o.status, o.retry_count,
			       COALESCE(o.next_attempt_at, o.created_at), o.created_at, o.updated_at
			FROM outbox o
			WHERE o.status = $1
			  AND NOT EXISTS (
				  SELECT 1 FROM projection_tracker pt
				  WHERE pt.outbox_event_id = o.id
			  )
			ORDER BY o.created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $2
		`

		rows, err := tx.Query(ctx, query, outboxRepo.StatusSucceeded, limit)
		if err != nil {
			return fmt.Errorf("fetch events failed: %w", err)
		}
		defer rows.Close()

		events, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (outboxRepo.Event, error) {
			var e outboxRepo.Event
			err := row.Scan(
				&e.ID, &e.EventType, &e.EventVersion, &e.Producer, &e.AggregateType, &e.AggregateID,
				&e.OccurredAt, &e.Payload, &e.IdempotencyKey, &e.CorrelationID,
				&e.CausationID, &e.Status, &e.RetryCount,
				&e.NextAttemptAt, &e.CreatedAt, &e.UpdatedAt,
			)
			return e, err
		})

		return err
	})

	return events, err
}

// processEvent processes a single outbox event and updates the appropriate read model
func (w *ProjectionWorker) processEvent(
	ctx context.Context,
	event outboxRepo.Event,
) error {
	return w.db.WithTx(ctx, func(tx db.Tx) error {
		// Double-check if already processed (concurrency safety)
		alreadyProcessed, err := w.projectionRepo.IsEventProcessed(ctx, tx, event.ID)
		if err != nil {
			return fmt.Errorf("check event processed failed: %w", err)
		}
		if alreadyProcessed {
			return ErrAlreadyProcessed
		}

		// Route to appropriate handler based on event type
		// Handlers will RE-QUERY the write model for fresh data
		if err := w.handleEvent(ctx, tx, event); err != nil {
			return fmt.Errorf("handle event failed: %w", err)
		}

		// Mark event as processed
		if err := w.projectionRepo.MarkEventProcessed(ctx, tx, event.ID, event.EventType); err != nil {
			return fmt.Errorf("mark event processed failed: %w", err)
		}

		return nil
	})
}

// handleEvent routes events to the appropriate projection handler
func (w *ProjectionWorker) handleEvent(
	ctx context.Context,
	tx db.Tx,
	event outboxRepo.Event,
) error {
	switch {
	case isOrderEvent(event.EventType):
		return w.handleOrderEvent(ctx, tx, event)

	default:
		// Unknown event type - log but don't fail
		w.log.Debug("Unknown event type for projection, skipping",
			zap.String("event_type", event.EventType),
			zap.String("event_id", event.ID.String()),
		)
		return nil
	}
}

// =============================================================================
// ORDER EVENT HANDLERS
// =============================================================================

// isOrderEvent checks if an event is an order-related event
func isOrderEvent(eventType string) bool {
	switch eventType {
	case events.EventOrderCreated,
		events.EventOrderPaid,
		"order.shipped",
		events.EventOrderCompleted,
		"order.cancelled",
		"order.expired",
		"order.refunded",
		"order.partially_refunded":
		return true
	default:
		return false
	}
}

// handleOrderEvent processes order events by RE-QUERYING the write model.
// The event's aggregate_id contains the order_id to query.
// Fresh data is fetched from the orders table to ensure accuracy.
func (w *ProjectionWorker) handleOrderEvent(
	ctx context.Context,
	tx db.Tx,
	event outboxRepo.Event,
) error {
	// Extract order_id from event's aggregate_id (the entity being projected)
	orderID := event.AggregateID

	// RE-QUERY write model for fresh data
	// This ensures projection has accurate data regardless of payload version
	var summary projection.OrderSummary

	query := `
		SELECT o.id, o.buyer_id, o.seller_id, o.source_type, o.source_id,
		       o.status,
		       o.subtotal, o.shipping_total, o.commission_amount,
		       o.service_fee_amount, o.total_payable_amount,
		       o.buyer_funded_base_amount,
		       o.media_snapshot,
		       -- refunded_amount = canonical refund-domain total (gateway-succeeded refunds only);
		       -- orders.refunded_amount was never written and is purged.
		       COALESCE((SELECT SUM(COALESCE(rf.refunded_product_amount, rf.final_refund_amount)
		                            + COALESCE(rf.refunded_shipping_amount, 0))
		                 FROM refunds rf
		                 WHERE rf.order_id = o.id
		                   AND rf.gateway_status = 'succeeded'), 0),
		       o.shipping_option_name, o.shipping_transport_type,
		       o.auto_release_at, o.created_at, o.updated_at
		FROM orders o
		WHERE o.id = $1
	`

	err := tx.QueryRow(ctx, query, orderID).Scan(
		&summary.ID, &summary.BuyerID, &summary.SellerID, &summary.SourceType, &summary.SourceID,
		&summary.Status,
		&summary.Subtotal, &summary.ShippingTotal, &summary.CommissionAmount,
		&summary.ServiceFeeAmount, &summary.TotalPayableAmount,
		&summary.BuyerFundedBaseAmount, &summary.MediaSnapshot, &summary.RefundedAmount,
		&summary.ShippingSetupName, &summary.ShippingTransportType,
		&summary.AutoReleaseAt, &summary.CreatedAt, &summary.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			// Order may have been deleted - skip projection
			w.log.Debug("Order not found in write model, skipping projection",
				zap.String("order_id", orderID.String()),
			)
			return nil
		}
		return fmt.Errorf("query order from write model failed: %w", err)
	}

	// Upsert to read model (overwrite-based)
	if err := w.projectionRepo.UpsertOrderSummary(ctx, tx, &summary); err != nil {
		return fmt.Errorf("upsert order summary failed: %w", err)
	}

	w.log.Debug("Order summary projected",
		zap.String("order_id", orderID.String()),
		zap.String("event_type", event.EventType),
		zap.String("status", summary.Status),
	)

	return nil
}

// =============================================================================
// LEDGER EVENT HANDLERS
// =============================================================================

// =============================================================================
// MANUAL PROCESSING
// =============================================================================

// ManualProcess triggers immediate processing of pending events.
// Useful for testing or manual catch-up after downtime.
func (w *ProjectionWorker) ManualProcess(ctx context.Context) error {
	w.processBatch()
	return nil
}

// ReprocessEvent reprocesses a specific event.
// Useful for rebuilding projections after data fix.
func (w *ProjectionWorker) ReprocessEvent(
	ctx context.Context,
	eventID uuid.UUID,
) error {
	return w.db.WithTx(ctx, func(tx db.Tx) error {
		// Fetch the event
		var event outboxRepo.Event
		query := `
			SELECT id, event_type, event_version, producer, aggregate_type, aggregate_id,
			       occurred_at, payload, idempotency_key, COALESCE(correlation_id, ''),
			       COALESCE(causation_id, ''), status, retry_count,
			       COALESCE(next_attempt_at, created_at), created_at, updated_at
			FROM outbox WHERE id = $1
		`

		err := tx.QueryRow(ctx, query, eventID).Scan(
			&event.ID, &event.EventType, &event.EventVersion, &event.Producer, &event.AggregateType, &event.AggregateID,
			&event.OccurredAt, &event.Payload, &event.IdempotencyKey, &event.CorrelationID,
			&event.CausationID, &event.Status, &event.RetryCount,
			&event.NextAttemptAt, &event.CreatedAt, &event.UpdatedAt,
		)
		if err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("event not found: %s", eventID)
			}
			return fmt.Errorf("fetch event failed: %w", err)
		}

		// Delete from projection_tracker to allow reprocessing
		_, err = tx.Exec(ctx, `DELETE FROM projection_tracker WHERE outbox_event_id = $1`, eventID)
		if err != nil {
			return fmt.Errorf("delete from tracker failed: %w", err)
		}

		// Process the event (will re-query write model)
		if err := w.handleEvent(ctx, tx, event); err != nil {
			return fmt.Errorf("handle event failed: %w", err)
		}

		// Mark as processed
		if err := w.projectionRepo.MarkEventProcessed(ctx, tx, event.ID, event.EventType); err != nil {
			return fmt.Errorf("mark event processed failed: %w", err)
		}

		w.log.Info("Event reprocessed",
			zap.String("event_id", eventID.String()),
			zap.String("event_type", event.EventType),
		)

		return nil
	})
}

// RebuildAll rebuilds projections from scratch by querying all write model data.
// This is a heavy operation - use sparingly.
//
// RACE CONDITION SAFETY:
// - Records max(outbox.id) BEFORE rebuilding
// - Only marks events ≤ recorded max as processed
// - Events that come in during rebuild will be processed by worker normally
func (w *ProjectionWorker) RebuildAll(ctx context.Context) error {
	w.log.Info("Starting full projection rebuild...")

	// Step 0: Record the max outbox event ID BEFORE any changes
	// This prevents race condition where new events arrive during rebuild
	var maxOutboxID uuid.UUID
	err := w.db.Pool().QueryRow(ctx, `
		SELECT COALESCE(
			(SELECT id FROM outbox WHERE status = 'succeeded' ORDER BY created_at DESC LIMIT 1),
			'00000000-0000-0000-0000-000000000000'::uuid
		)
	`).Scan(&maxOutboxID)
	if err != nil {
		return fmt.Errorf("get max outbox id failed: %w", err)
	}

	w.log.Info("Recorded max outbox ID for rebuild",
		zap.String("max_outbox_id", maxOutboxID.String()),
	)

	// Step 1: Clear projection_tracker
	if err := w.truncateProjectionTracker(ctx); err != nil {
		return fmt.Errorf("clear tracker failed: %w", err)
	}

	// Step 2: Rebuild order_summaries from orders table
	if err := w.rebuildOrderSummaries(ctx); err != nil {
		return fmt.Errorf("rebuild order summaries failed: %w", err)
	} // Step 3: Mark only events EXISTING at rebuild time as processed
	// New events that arrived during rebuild will be processed by worker normally
	if err := w.markOutboxProcessedUpTo(ctx, maxOutboxID); err != nil {
		return fmt.Errorf("mark outbox processed failed: %w", err)
	}

	w.log.Info("Full projection rebuild completed")
	return nil
}

func (w *ProjectionWorker) truncateProjectionTracker(ctx context.Context) error {
	_, err := w.db.Pool().Exec(ctx, `TRUNCATE TABLE projection_tracker`)
	return err
}

func (w *ProjectionWorker) rebuildOrderSummaries(ctx context.Context) error {
	w.log.Info("Rebuilding order_summaries...")

	// Query all orders and insert into order_summaries.
	// The column set MUST mirror projection.Repository.UpsertOrderSummary:
	// a full rebuild must not silently zero service_fee_amount /
	// total_payable_amount (schema authority: 000095).
	query := `
		INSERT INTO order_summaries (
			id, buyer_id, seller_id, source_type, source_id,
			status,
			subtotal, shipping_total, commission_amount,
			service_fee_amount, total_payable_amount,
			buyer_funded_base_amount, media_snapshot, refunded_amount,
			shipping_option_name, shipping_transport_type,
			auto_release_at, created_at, updated_at
		)
		SELECT o.id, o.buyer_id, o.seller_id, o.source_type, o.source_id,
		       o.status,
		       o.subtotal, o.shipping_total, o.commission_amount,
		       o.service_fee_amount, o.total_payable_amount,
		       o.buyer_funded_base_amount,
		       o.media_snapshot,
		       -- refunded_amount = canonical refund-domain total (gateway-succeeded refunds only);
		       -- orders.refunded_amount was never written and is purged.
		       COALESCE((SELECT SUM(COALESCE(rf.refunded_product_amount, rf.final_refund_amount)
		                            + COALESCE(rf.refunded_shipping_amount, 0))
		                 FROM refunds rf
		                 WHERE rf.order_id = o.id
		                   AND rf.gateway_status = 'succeeded'), 0),
		       o.shipping_option_name, o.shipping_transport_type,
		       o.auto_release_at, o.created_at, o.updated_at
		FROM orders o
		ON CONFLICT (id) DO UPDATE SET
			buyer_id = EXCLUDED.buyer_id,
			seller_id = EXCLUDED.seller_id,
			source_type = EXCLUDED.source_type,
			source_id = EXCLUDED.source_id,
			status = EXCLUDED.status,
			subtotal = EXCLUDED.subtotal,
			shipping_total = EXCLUDED.shipping_total,
			commission_amount = EXCLUDED.commission_amount,
			service_fee_amount = EXCLUDED.service_fee_amount,
			total_payable_amount = EXCLUDED.total_payable_amount,
			buyer_funded_base_amount = EXCLUDED.buyer_funded_base_amount,
			refunded_amount = EXCLUDED.refunded_amount,
			media_snapshot = EXCLUDED.media_snapshot,
			shipping_option_name = EXCLUDED.shipping_option_name,
			shipping_transport_type = EXCLUDED.shipping_transport_type,
			auto_release_at = EXCLUDED.auto_release_at,
			updated_at = EXCLUDED.updated_at
	`

	_, err := w.db.Pool().Exec(ctx, query)
	return err
}

func (w *ProjectionWorker) markCurrentOutboxProcessed(ctx context.Context) error {
	w.log.Info("Marking current outbox events as processed...")

	query := `
		INSERT INTO projection_tracker (outbox_event_id, event_type, processed_at)
		SELECT id, event_type, NOW()
		FROM outbox
		WHERE status = 'succeeded'
		ON CONFLICT (outbox_event_id) DO NOTHING
	`

	_, err := w.db.Pool().Exec(ctx, query)
	return err
}

// markOutboxProcessedUpTo marks only events with id <= maxID as processed.
// This prevents race condition where new events arrive during rebuild.
func (w *ProjectionWorker) markOutboxProcessedUpTo(ctx context.Context, maxID uuid.UUID) error {
	w.log.Info("Marking outbox events as processed",
		zap.String("up_to_id", maxID.String()),
	)

	query := `
		INSERT INTO projection_tracker (outbox_event_id, event_type, processed_at)
		SELECT id, event_type, NOW()
		FROM outbox
		WHERE status = 'succeeded'
		  AND id <= $1
		ON CONFLICT (outbox_event_id) DO NOTHING
	`

	_, err := w.db.Pool().Exec(ctx, query, maxID)
	return err
}

// GetProjectionStatus returns the current status of the projection
func (w *ProjectionWorker) GetProjectionStatus(
	ctx context.Context,
) (*ProjectionStatus, error) {
	var status ProjectionStatus

	// Get last processed event time
	err := w.db.Pool().QueryRow(ctx, `
		SELECT COALESCE(MAX(processed_at), '1970-01-01'::timestamptz)
		FROM projection_tracker
	`).Scan(&status.LastProcessedAt)
	if err != nil {
		return nil, fmt.Errorf("get last processed time failed: %w", err)
	}

	// Count unprocessed events
	err = w.db.Pool().QueryRow(ctx, `
		SELECT COUNT(*)
		FROM outbox o
		WHERE o.status = $1
		  AND NOT EXISTS (
			  SELECT 1 FROM projection_tracker pt
			  WHERE pt.outbox_event_id = o.id
		  )
	`, outboxRepo.StatusSucceeded).Scan(&status.PendingCount)
	if err != nil {
		return nil, fmt.Errorf("get pending count failed: %w", err)
	}

	// Count total processed
	err = w.db.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM projection_tracker
	`).Scan(&status.ProcessedCount)
	if err != nil {
		return nil, fmt.Errorf("get processed count failed: %w", err)
	}

	// Count projection table sizes
	err = w.db.Pool().QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM order_summaries) as orders
	`).Scan(&status.OrderCount)
	if err != nil {
		return nil, fmt.Errorf("get projection counts failed: %w", err)
	}

	return &status, nil
}

// ProjectionStatus represents the current status of the projection
type ProjectionStatus struct {
	LastProcessedAt time.Time
	PendingCount    int
	ProcessedCount  int
	OrderCount      int
}
