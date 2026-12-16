package worker

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderRepo "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

const (
	// DefaultAutoCompletePollInterval is how often the worker checks for orders to auto-complete
	DefaultAutoCompletePollInterval = 1 * time.Minute

	// DefaultAutoCompleteBatchSize is max orders to process per batch
	DefaultAutoCompleteBatchSize = 50
)

// OrderAutoCompleteWorker automatically completes orders after the auto-release deadline.
//
// BUSINESS RULE: Auto-complete timer starts when seller marks order as shipped.
// Buyer has 5 days to confirm.
//
// Buyer may extend once (+3 days) near expiry.
//
// CRITICAL SAFETY GUARDS (multi-layer protection):
//
// LAYER 1 - Database Query (repository):
// - no active Resolution Case (resolution_cases.closed_at IS NULL)
// - a holding escrow row exists (canonical escrow authority)
// - status = 'shipped' (timer starts at shipped)
//
// LAYER 2 - Completion Deadline Authority (OrderCompletionService.CompleteDueAutoRelease):
//   - Re-reads the CURRENT auto_release_at from the locked order row and compares
//     it with the database clock in the completion transaction.
//   - A buyer extension committed after selection makes completion fail closed
//     before any order/escrow/ledger mutation. Candidate selection is not
//     authorization.
//
// LAYER 3 - Entity Guards (order.ValidateComplete):
// - Returns error if Status is not "shipped"
// - The escrow release inside Complete validates the canonical escrow row
//
// LAYER 4 - Service Idempotency (OrderCompletionService.Complete):
// - Returns success if already completed (no-op on re-execution)
// - Ledger idempotency key "order_release_<order_id>" prevents double-release
//
// This multi-layer approach prevents auto-completing orders under active resolution even under race conditions.
type OrderAutoCompleteWorker struct {
	db           Transactor
	orderService *orderApp.OrderService
	orderRepo    orderrepository.OrderRepository
	log          *zap.Logger
	pollInterval time.Duration
	batchSize    int
	workerID     string // Unique identifier for this worker instance

	metrics WorkerLivenessRecorder // optional sink; nil = no-op

	mu      sync.RWMutex
	running bool
	stopCh  chan struct{}
	wg      sync.WaitGroup

	// Context for shutdown
	shutdownCtx context.Context
	cancelFn    context.CancelFunc
}

// OrderAutoCompleteConfig holds worker configuration
type OrderAutoCompleteConfig struct {
	PollInterval time.Duration // How often to check for completable orders
	BatchSize    int           // Max orders to process per batch
}

// DefaultOrderAutoCompleteConfig returns default configuration
func DefaultOrderAutoCompleteConfig() OrderAutoCompleteConfig {
	return OrderAutoCompleteConfig{
		PollInterval: DefaultAutoCompletePollInterval,
		BatchSize:    DefaultAutoCompleteBatchSize,
	}
}

// NewOrderAutoCompleteWorker creates a new order auto-complete worker
func NewOrderAutoCompleteWorker(
	db Transactor,
	orderService *orderApp.OrderService,
	log *zap.Logger,
	cfg OrderAutoCompleteConfig,
) *OrderAutoCompleteWorker {
	if log == nil {
		log = zap.NewNop()
	}

	if cfg.PollInterval == 0 {
		cfg.PollInterval = DefaultAutoCompletePollInterval
	}
	if cfg.BatchSize == 0 {
		cfg.BatchSize = DefaultAutoCompleteBatchSize
	}

	// Generate unique worker ID for logging
	workerID := uuid.New().String()[:8]

	return &OrderAutoCompleteWorker{
		db:           db,
		orderService: orderService,
		orderRepo:    orderRepo.NewOrderRepository(),
		log:          log,
		pollInterval: cfg.PollInterval,
		batchSize:    cfg.BatchSize,
		workerID:     workerID,
		stopCh:       make(chan struct{}),
	}
}

// SetMetricsRecorder attaches an optional liveness sink. Must be called before
// Start(). The recorder is sink-only and never influences completion decisions.
func (w *OrderAutoCompleteWorker) SetMetricsRecorder(r WorkerLivenessRecorder) {
	w.metrics = r
}

// Start begins processing auto-complete orders in the background
func (w *OrderAutoCompleteWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.running {
		w.log.Warn("Order auto-complete worker already running",
			zap.String("worker_id", w.workerID),
		)
		return
	}

	w.running = true
	w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())
	w.stopCh = make(chan struct{})

	if w.metrics != nil {
		w.metrics.SetWorkerRunning(WorkerNameOrderAutoComplete, true)
	}

	w.wg.Add(1)
	go w.run()

	w.log.Info("Order auto-complete worker started",
		zap.String("worker_id", w.workerID),
		zap.Duration("poll_interval", w.pollInterval),
		zap.Int("batch_size", w.batchSize),
	)
}

// Stop gracefully shuts down the worker
func (w *OrderAutoCompleteWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.running {
		return
	}

	w.log.Info("Stopping order auto-complete worker...",
		zap.String("worker_id", w.workerID),
	)

	w.cancelFn()
	close(w.stopCh)

	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		w.log.Info("Order auto-complete worker stopped gracefully",
			zap.String("worker_id", w.workerID),
		)
	case <-time.After(10 * time.Second):
		w.log.Warn("Order auto-complete worker shutdown timeout",
			zap.String("worker_id", w.workerID),
		)
	}

	w.running = false
	if w.metrics != nil {
		w.metrics.SetWorkerRunning(WorkerNameOrderAutoComplete, false)
	}
}

// IsRunning returns true if the worker is currently running
func (w *OrderAutoCompleteWorker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

// run is the main worker loop
func (w *OrderAutoCompleteWorker) run() {
	defer w.wg.Done()

	// Initial processing on startup
	w.processAutoCompleteOrders()

	for {
		select {
		case <-w.shutdownCtx.Done():
			w.log.Info("Worker shutdown requested",
				zap.String("worker_id", w.workerID),
			)
			return

		case <-time.After(w.pollInterval):
			w.processAutoCompleteOrders()

		case <-w.stopCh:
			return
		}
	}
}

// processAutoCompleteOrders finds and completes orders that are due for auto-completion.
// Uses FOR UPDATE SKIP LOCKED for concurrent worker support.
func (w *OrderAutoCompleteWorker) processAutoCompleteOrders() {
	start := time.Now()
	ctx := context.Background()

	// Find orders due for auto-completion
	orderIDs, err := w.findOrdersForAutoComplete(ctx, w.batchSize)
	if err != nil {
		w.log.Error("worker_error",
			zap.String("worker", "order_auto_complete"),
			zap.String("worker_id", w.workerID),
			zap.Error(err),
		)
		return
	}

	if len(orderIDs) == 0 {
		return
	}

	w.log.Info("Processing auto-complete orders",
		zap.String("worker_id", w.workerID),
		zap.Int("count", len(orderIDs)),
	)

	// Process each order in its own transaction for isolation
	var processed, skipped, errors int

	for _, orderID := range orderIDs {
		// Enforce max loop duration - break if exceeded
		if time.Since(start) > maxWorkerLoopDuration {
			w.log.Info("worker_loop_max_duration_reached",
				zap.String("worker", "order_auto_complete"),
				zap.String("worker_id", w.workerID),
				zap.Duration("duration", time.Since(start)),
				zap.Int("remaining", len(orderIDs)-processed-skipped-errors),
			)
			break
		}

		result, err := w.processOrder(ctx, orderID)
		if err != nil {
			w.log.Error("worker_error",
				zap.String("worker", "order_auto_complete"),
				zap.String("worker_id", w.workerID),
				zap.String("order_id", orderID.String()),
				zap.Error(err),
			)
			errors++
		} else {
			switch result {
			case "success":
				processed++
			case "skip":
				skipped++
			}
		}
	}

	// Log worker run metrics
	durationMs := int(time.Since(start).Milliseconds())
	w.log.Info("worker_run",
		zap.String("worker", "order_auto_complete"),
		zap.String("worker_id", w.workerID),
		zap.Int("batch_size", w.batchSize),
		zap.Int("processed_count", processed),
		zap.Int("skipped_count", skipped),
		zap.Int("errors", errors),
		zap.Int("duration_ms", durationMs),
	)

	// Heartbeat after a successful polling cycle (order ID fetch succeeded).
	// Intentionally placed here (not defer) so a fetch error that returns
	// early does NOT advance the heartbeat.
	if w.metrics != nil {
		w.metrics.RecordWorkerHeartbeat(WorkerNameOrderAutoComplete)
	}
}

// findOrdersForAutoComplete returns IDs of orders that are due for auto-completion.
// Uses repository method which uses FOR UPDATE SKIP LOCKED to support concurrent workers.
//
// Query conditions (in repository):
// - status = 'shipped'
// - a holding escrow row exists (canonical escrow authority)
// - no active Resolution Case (resolution_cases.closed_at IS NULL)
// - auto_release_at <= NOW()
func (w *OrderAutoCompleteWorker) findOrdersForAutoComplete(
	ctx context.Context,
	limit int,
) ([]uuid.UUID, error) {
	var orderIDs []uuid.UUID

	// Use repository method to fetch order IDs with locking
	err := w.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		orderIDs, err = w.orderRepo.FindOrdersForAutoComplete(ctx, tx, limit)
		return err
	})

	return orderIDs, err
}

// processOrder processes a single order for auto-completion.
// Returns result status: "success", "skip", or error.
// Runs within its own transaction with db.WithTx for retry support.
//
// MULTI-LAYER SAFETY (defended in depth):
// 1. Query layer: due candidates only; orders with active resolution cases excluded
// 2. Completion layer: locked auto_release_at is re-checked against DB NOW()
// 3. Entity layer: ValidateComplete checks status
// 4. Service layer: completion is idempotent - already completed is a no-op
//
// System caller ID bypasses ownership check for auto-completion.
func (w *OrderAutoCompleteWorker) processOrder(ctx context.Context, orderID uuid.UUID) (string, error) {
	var result string
	err := w.db.WithTx(ctx, func(tx db.Tx) error {
		// Rollout-visibility snapshot at pickup time. Non-authoritative — the
		// canonical decision still lives in OrderCompletionService.Complete,
		// which re-locks the row via GetForUpdate. Logged once per pickup,
		// not on every tick, so this is not metrics spam.
		if order, err := w.orderRepo.GetByID(ctx, tx, orderID); err == nil && order != nil {
			autoReleaseAt := ""
			if order.AutoReleaseAt != nil {
				autoReleaseAt = order.AutoReleaseAt.UTC().Format(time.RFC3339Nano)
			}
			w.log.Info("auto_release_eligible",
				zap.String("worker", "order_auto_complete"),
				zap.String("worker_id", w.workerID),
				zap.String("order_id", orderID.String()),
				zap.String("auto_release_at", autoReleaseAt),
				zap.String("order_status", string(order.Status)),
			)
		}

		// CompleteDueAutoRelease is the ONLY auto-release authority:
		// - LAYER 1: Query already excluded orders with active resolution cases
		// - LAYER 2: the locked order's CURRENT auto_release_at is compared
		//   with the database clock inside the completion transaction. A buyer
		//   extension committed after selection makes this fail closed.
		// - LAYER 3: order.ValidateComplete() and the resolution/refund guards
		//   still apply; the escrow release validates the canonical escrow row
		// - LAYER 4: Service returns success if already completed (idempotent)
		//
		// The worker selection is a hint, not authorization to release money.
		if err := w.orderService.CompleteDueAutoRelease(ctx, tx, orderID); err != nil {
			var notDue *orderEntity.AutoReleaseNotDueError
			if errors.As(err, &notDue) {
				// The buyer extended the deadline (or the deadline was not yet
				// reached when this transaction read the locked row). No order,
				// escrow, or ledger change occurred. This is a normal skip.
				result = "skip"
				w.log.Info("auto_release_skipped_deadline_not_reached",
					zap.String("worker", "order_auto_complete"),
					zap.String("worker_id", w.workerID),
					zap.String("order_id", orderID.String()),
					zap.Time("deadline", notDue.Deadline),
					zap.Time("checked_at", notDue.CheckedAt),
				)
				return nil
			}
			return fmt.Errorf("failed to complete order: %w", err)
		}

		result = "success"

		w.log.Debug("Order auto-completed successfully",
			zap.String("worker_id", w.workerID),
			zap.String("order_id", orderID.String()),
		)

		return nil
	})

	return result, err
}

// ManualProcess triggers immediate processing of orders due for auto-completion.
// Useful for testing or manual intervention.
func (w *OrderAutoCompleteWorker) ManualProcess(ctx context.Context) error {
	orderIDs, err := w.findOrdersForAutoComplete(ctx, w.batchSize)
	if err != nil {
		return fmt.Errorf("failed to find orders for auto-complete: %w", err)
	}

	if len(orderIDs) == 0 {
		w.log.Info("No orders found for auto-complete",
			zap.String("worker_id", w.workerID),
		)
		return nil
	}

	w.log.Info("Manual auto-complete processing",
		zap.String("worker_id", w.workerID),
		zap.Int("count", len(orderIDs)),
	)

	for _, orderID := range orderIDs {
		if _, err := w.processOrder(ctx, orderID); err != nil {
			w.log.Error("Failed to auto-complete order",
				zap.String("worker_id", w.workerID),
				zap.String("order_id", orderID.String()),
				zap.Error(err),
			)
		}
	}

	return nil
}
