// OUTBOX WORKER — THE single consumer lifecycle for every claimable outbox
// event. Realtime WebSocket delivery is one registered effect
// (SetupRealtimeHandler); notification, projection, chat/negotiation and
// moderation effects run in the same canonical claim/retry/dead-letter
// lifecycle.
//
// Lifecycle: constructed and started unconditionally in
// internal/serverboot/dependencies.go (workerStartups).
package worker

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/google/uuid"
	negotiationConsumer "github.com/hishumi/backend/internal/commerce/negotiation/consumer"
	moderationRepo "github.com/hishumi/backend/internal/governance/moderation/infrastructure/repository"
	userRepositoryPkg "github.com/hishumi/backend/internal/identity/user/repository"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatConsumer "github.com/hishumi/backend/internal/interaction/chat/consumer"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/internal/presence"
	"github.com/hishumi/backend/internal/realtime"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

const (
	// DefaultOutboxPollInterval is how often the worker checks for pending outbox events.
	//
	// RUNTIME EVIDENCE (2026-09-30, negotiation proposal "hilang di chat"):
	// session created 20:05:00 → negotiation.started dispatched 20:05:55 →
	// chat_messages row 20:05:55, while the buyer's LAST GET /messages ran
	// 20:05:53 — 2 seconds BEFORE the row existed. Every hop succeeded; the
	// message was simply a minute late because of this poll interval. A chat,
	// notification or projection event must not be batched for a minute:
	// one indexed SELECT over pending rows per second is negligible.
	//
	// Cadence: 250ms keeps the single claim→effects hop (including the realtime
	// effect) under a second — end-to-end POST → message row → WS push stays
	// perceived-realtime without a second worker adding another hop.
	DefaultOutboxPollInterval = 250 * time.Millisecond

	// DefaultOutboxBatchSize is max events to process per batch
	DefaultOutboxBatchSize = 100

	// DefaultRealtimeLaneBatchSize bounds the realtime lane. Realtime frames are
	// delivered before any business event in the same tick, so a large business
	// backlog can never delay a chat/notification/order/auction signal.
	DefaultRealtimeLaneBatchSize = 25

	// MaxOutboxAttempts is maximum retry attempts before dead letter
	MaxOutboxAttempts = 20

	// OutboxBaseBackoff is the base backoff time for retries (1 second)
	OutboxBaseBackoff = 1 * time.Second

	// OutboxMaxBackoff is the maximum backoff time (1 hour)
	OutboxMaxBackoff = 1 * time.Hour

	// DefaultProcessingTimeout is how long an event can stay in 'processing' before being reset
	DefaultProcessingTimeout = 5 * time.Minute

	// DefaultStuckEventCheckInterval is how often to check for stuck events
	DefaultStuckEventCheckInterval = 1 * time.Minute
)

// =============================================================================
// OUTBOX WORKER
// =============================================================================

// OutboxWorker processes outbox events for reliable event delivery.
//
// PROCESSING FLOW (1 event = 1 transaction):
// 1. Fetch batch of event IDs in short transaction
// 2. For each event:
//   - Start new transaction
//   - Mark as processing
//   - Dispatch to handler
//   - On success: Mark as succeeded
//   - On failure: Mark with retry OR move to dead letter
//   - Commit transaction
//
// SAFETY:
// - Each event processed in its own transaction
// - FOR UPDATE SKIP LOCKED for concurrent worker support
// - Exponential backoff: base * 2^(attempt-1), capped at max
// - Handler registry pattern (no switch-case)
type OutboxWorker struct {
	db                      *dbpkg.DB
	outboxRepo              *repository.OutboxRepository
	inboxRepo               *repository.ConsumerInbox
	dispatcher              *OutboxDispatcher
	log                     *zap.Logger
	pollInterval            time.Duration
	batchSize               int
	realtimeBatchSize       int
	maxAttempts             int
	baseBackoff             time.Duration
	maxBackoff              time.Duration
	processingTimeout       time.Duration
	stuckEventCheckInterval time.Duration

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
	// Set via SetMetricsRecorder. The recorder MUST NOT influence retry/DLQ
	// decisions; it is invoked AFTER the canonical decision is made.
	metrics OutboxMetricsRecorder
}

// OutboxWorkerConfig holds worker configuration
type OutboxWorkerConfig struct {
	PollInterval            time.Duration // How often to check for pending events
	BatchSize               int           // Max business events to process per batch
	RealtimeBatchSize       int           // Max realtime events to process per tick (priority lane)
	MaxAttempts             int           // Maximum retry attempts before dead letter
	BaseBackoff             time.Duration // Base backoff for retry calculation
	MaxBackoff              time.Duration // Maximum backoff cap
	ProcessingTimeout       time.Duration // How long before resetting stuck 'processing' events
	StuckEventCheckInterval time.Duration // How often to check for stuck events
}

// DefaultOutboxWorkerConfig returns default configuration
func DefaultOutboxWorkerConfig() OutboxWorkerConfig {
	return OutboxWorkerConfig{
		PollInterval:            DefaultOutboxPollInterval,
		BatchSize:               DefaultOutboxBatchSize,
		RealtimeBatchSize:       DefaultRealtimeLaneBatchSize,
		MaxAttempts:             MaxOutboxAttempts,
		BaseBackoff:             OutboxBaseBackoff,
		MaxBackoff:              OutboxMaxBackoff,
		ProcessingTimeout:       DefaultProcessingTimeout,
		StuckEventCheckInterval: DefaultStuckEventCheckInterval,
	}
}

// NewOutboxWorker creates a new outbox worker
func NewOutboxWorker(
	db *dbpkg.DB,
	log *zap.Logger,
	cfg OutboxWorkerConfig,
) *OutboxWorker {
	if log == nil {
		log = zap.NewNop()
	}

	if cfg.PollInterval == 0 {
		cfg.PollInterval = DefaultOutboxPollInterval
	}
	if cfg.BatchSize == 0 {
		cfg.BatchSize = DefaultOutboxBatchSize
	}
	if cfg.RealtimeBatchSize == 0 {
		cfg.RealtimeBatchSize = DefaultRealtimeLaneBatchSize
	}
	if cfg.MaxAttempts == 0 {
		cfg.MaxAttempts = MaxOutboxAttempts
	}
	if cfg.BaseBackoff == 0 {
		cfg.BaseBackoff = OutboxBaseBackoff
	}
	if cfg.MaxBackoff == 0 {
		cfg.MaxBackoff = OutboxMaxBackoff
	}
	if cfg.ProcessingTimeout == 0 {
		cfg.ProcessingTimeout = DefaultProcessingTimeout
	}
	if cfg.StuckEventCheckInterval == 0 {
		cfg.StuckEventCheckInterval = DefaultStuckEventCheckInterval
	}

	workerID := fmt.Sprintf("worker-%s", uuid.New().String()[:8])

	inboxRepo := repository.NewConsumerInbox(db)
	dispatcher := NewOutboxDispatcher(log)
	dispatcher.SetInbox(inboxRepo)

	return &OutboxWorker{
		db:                      db,
		outboxRepo:              repository.NewOutboxRepository(db),
		inboxRepo:               inboxRepo,
		dispatcher:              dispatcher,
		log:                     log,
		pollInterval:            cfg.PollInterval,
		batchSize:               cfg.BatchSize,
		realtimeBatchSize:       cfg.RealtimeBatchSize,
		maxAttempts:             cfg.MaxAttempts,
		baseBackoff:             cfg.BaseBackoff,
		maxBackoff:              cfg.MaxBackoff,
		processingTimeout:       cfg.ProcessingTimeout,
		stuckEventCheckInterval: cfg.StuckEventCheckInterval,
		stopCh:                  make(chan struct{}),
		workerID:                workerID,
	}
}

// RegisterHandler registers a domain consumer handler for an event type.
func (w *OutboxWorker) RegisterHandler(eventType string, handler EventHandler) {
	w.dispatcher.Register(eventType, handler)
}

// SetMetricsRecorder attaches an optional metrics sink. Safe to call before
// Start. Passing nil disables emission. The recorder is sink-only and never
// influences canonical retry / dead-letter decisions.
func (w *OutboxWorker) SetMetricsRecorder(m OutboxMetricsRecorder) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.metrics = m
}

// Start begins processing outbox events in the background
func (w *OutboxWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.running {
		w.log.Warn("Outbox worker already running")
		return
	}

	w.running = true
	w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())
	w.stopCh = make(chan struct{})

	if w.metrics != nil {
		w.metrics.SetWorkerRunning(WorkerNameOutbox, true)
	}

	w.wg.Add(1)
	go w.run()

	w.log.Info("Outbox worker started",
		zap.Duration("poll_interval", w.pollInterval),
		zap.Int("batch_size", w.batchSize),
		zap.Int("max_attempts", w.maxAttempts),
		zap.Duration("base_backoff", w.baseBackoff),
		zap.Duration("max_backoff", w.maxBackoff),
		zap.Duration("processing_timeout", w.processingTimeout),
		zap.Duration("stuck_event_check_interval", w.stuckEventCheckInterval),
		zap.String("worker_id", w.workerID),
	)
}

// Stop gracefully shuts down the worker
func (w *OutboxWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.running {
		return
	}

	w.log.Info("Stopping outbox worker...")

	w.cancelFn()
	close(w.stopCh)

	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		w.log.Info("Outbox worker stopped gracefully")
	case <-time.After(10 * time.Second):
		w.log.Warn("Outbox worker shutdown timeout")
	}

	w.running = false
	if w.metrics != nil {
		w.metrics.SetWorkerRunning(WorkerNameOutbox, false)
	}
}

// IsRunning returns true if the worker is currently running
func (w *OutboxWorker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

// run is the main worker loop
func (w *OutboxWorker) run() {
	defer w.wg.Done()

	w.processOutboxBatch()

	// Use a persistent poll ticker so new events continue to be checked
	// after startup. This avoids recreating one-shot timers inside the select loop.
	pollTicker := time.NewTicker(w.pollInterval)
	defer pollTicker.Stop()

	// Start ticker for stuck event recovery
	stuckEventTicker := time.NewTicker(w.stuckEventCheckInterval)
	defer stuckEventTicker.Stop()

	for {
		select {
		case <-w.shutdownCtx.Done():
			w.log.Info("Worker shutdown requested")
			return

		case <-pollTicker.C:
			w.processOutboxBatch()

		case <-stuckEventTicker.C:
			w.recoverStuckEvents()

		case <-w.stopCh:
			return
		}
	}
}

// processOutboxBatch processes a batch of pending outbox events.
//
// TRANSACTION MODEL: 1 event = 1 transaction
// - Step 1: Fetch event IDs in short transaction (with row locks)
// - Step 2: For each event, process in its own transaction
func (w *OutboxWorker) processOutboxBatch() {
	ctx := context.Background()

	// Heartbeat AFTER every poll attempt, regardless of outcome, so staleness of
	// the heartbeat timestamp distinguishes "idle worker" from "stuck worker".
	defer func() {
		if w.metrics != nil {
			w.metrics.RecordWorkerHeartbeat(WorkerNameOutbox)
		}
	}()

	// LANES — ONE consumer lifecycle, two ordered claim lanes per tick.
	//
	// Realtime-owned event types are claimed and processed FIRST so a business
	// backlog (notification fan-out, audit events, retries) can never delay a
	// live frame. The business lane explicitly EXCLUDES the realtime types, so
	// no event can be claimed twice and the retry/dead-letter authority stays
	// singular.
	w.processLane(
		ctx,
		"realtime",
		w.realtimeBatchSize,
		repository.EventOwnershipScope{Include: realtime.DeliveredEventTypes},
	)
	w.processLane(
		ctx,
		"business",
		w.batchSize,
		repository.EventOwnershipScope{Exclude: realtime.DeliveredEventTypes},
	)
}

// processLane claims and processes one bounded lane in its own transactions.
//
// The claim happens in a short transaction; every event is then processed in
// its own transaction through the SAME retry/dead-letter path used by every
// other lane. A lane failure is isolated: it never blocks the other lane.
func (w *OutboxWorker) processLane(
	ctx context.Context,
	lane string,
	limit int,
	scope repository.EventOwnershipScope,
) {
	var events []repository.Event
	err := w.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		var err error
		// Atomic claim: status=processing is committed before handlers run.
		events, err = w.outboxRepo.ClaimBatch(ctx, tx, limit, scope)
		return err
	})
	if err != nil {
		w.log.Error("Failed to fetch pending events",
			zap.String("lane", lane),
			zap.Error(err),
		)
		return
	}
	if len(events) == 0 {
		return
	}

	w.log.Debug("Processing outbox lane",
		zap.String("lane", lane),
		zap.Int("count", len(events)),
		zap.String("worker_id", w.workerID),
	)

	var succeeded, failed, deadLetter int
	for _, event := range events {
		s, f, d := w.processSingleEvent(ctx, event)
		succeeded += s
		failed += f
		deadLetter += d
	}

	w.log.Info("Outbox lane processed",
		zap.String("lane", lane),
		zap.Int("processed", len(events)),
		zap.Int("succeeded", succeeded),
		zap.Int("failed", failed),
		zap.Int("dead_letter", deadLetter),
	)
}

// processSingleEvent processes a single event in its own transaction.
//
// Returns (succeeded, failed, deadLetter) counts.
//
// METRICS: This function is the single point where we know both (a) the event
// type and (b) the terminal disposition the worker assigned. Metric emission
// happens here AFTER the transaction commits, so a rolled-back transaction
// (e.g. infra error) does NOT pollute the counters with phantom outcomes.
func (w *OutboxWorker) processSingleEvent(
	ctx context.Context,
	event repository.Event,
) (succeeded, failed, deadLetter int) {
	start := time.Now()

	var disposition string
	var attemptsAtTerminal int

	// The claim transaction has already committed status=processing. Handler
	// execution deliberately happens OUTSIDE any database transaction so
	// external effects are never performed while holding a DB transaction/lock.
	dispatchResult, dispatchErr := w.dispatcher.DispatchWithResult(ctx, event)

	err := w.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		if dispatchErr != nil {
			d, a, err := w.handleFailureInTx(ctx, tx, event, dispatchErr)
			disposition = d
			attemptsAtTerminal = a
			return err
		}
		if err := w.outboxRepo.MarkSucceeded(ctx, tx, event.ID); err != nil {
			return fmt.Errorf("mark succeeded failed: %w", err)
		}
		attemptsAtTerminal = event.RetryCount
		if dispatchResult == DispatchResultNoHandler {
			disposition = OutboxResultNoHandler
		} else {
			disposition = OutboxResultSucceeded
		}
		w.log.Debug("Event processed successfully",
			zap.String("event_id", event.ID.String()),
			zap.String("event_type", event.EventType),
			zap.String("dispatch_result", string(dispatchResult)),
		)
		return nil
	})

	duration := time.Since(start)

	if err != nil {
		// Ack transaction itself failed (e.g. DB infra). The row remains
		// processing and is recovered by the stuck-event recovery path.
		w.log.Error("Transaction failed for event",
			zap.String("event_id", event.ID.String()),
			zap.String("event_type", event.EventType),
			zap.Error(err),
		)
		return 0, 0, 0
	}

	// Disposition is set by processEventInTx for every committed path.
	if w.metrics != nil && disposition != "" {
		w.metrics.RecordOutboxEventProcessed(event.EventType, disposition)
		w.metrics.RecordOutboxProcessingDuration(disposition, duration)

		switch disposition {
		case OutboxResultSucceeded:
			w.metrics.RecordOutboxRetryAttemptsAtTerminal(OutboxResultSucceeded, attemptsAtTerminal)
		case OutboxResultDeadLetter:
			w.metrics.RecordOutboxDeadLetter(event.EventType)
			w.metrics.RecordOutboxRetryAttemptsAtTerminal(OutboxResultDeadLetter, attemptsAtTerminal)
		case OutboxResultFailedRetry:
			w.metrics.RecordOutboxHandlerFailure(event.EventType)
		case OutboxResultNoHandler:
			w.metrics.RecordOutboxNoHandler(event.EventType)
		}
	}

	switch disposition {
	case OutboxResultSucceeded, OutboxResultNoHandler:
		return 1, 0, 0
	case OutboxResultFailedRetry:
		return 0, 1, 0
	case OutboxResultDeadLetter:
		return 0, 0, 1
	default:
		// Skipped (e.g. invalid status transition — another worker raced us).
		return 0, 0, 0
	}
}

// handleFailureInTx handles event processing failure within transaction.
//
// Decides between retry and dead letter based on attempt count.
//
// Returns the disposition (failed_retry | dead_letter), the new attempt count,
// and any infra error that should roll back the transaction.
func (w *OutboxWorker) handleFailureInTx(
	ctx context.Context,
	tx dbpkg.Tx,
	event repository.Event,
	processErr error,
) (string, int, error) {
	newRetryCount := event.RetryCount + 1
	safeError := sanitizeOutboxError(processErr)

	// Check if should move to dead letter
	if newRetryCount >= w.maxAttempts {
		if err := w.outboxRepo.MoveToDeadLetter(ctx, tx, event.ID, newRetryCount, safeError); err != nil {
			return "", 0, fmt.Errorf("move to dead letter failed: %w", err)
		}

		// The outbox row now carries last_error/dead_letter_at for operator
		// inspection; the structured log preserves the same attribution at the
		// moment of transition. Paired with outbox_dead_letter_total counter
		// emission in processSingleEvent.
		w.log.Warn("Event moved to dead letter",
			zap.String("event_id", event.ID.String()),
			zap.String("event_type", event.EventType),
			zap.String("aggregate_type", event.AggregateType),
			zap.Int("attempts", newRetryCount),
			zap.Error(processErr),
		)

		return OutboxResultDeadLetter, newRetryCount, nil
	}

	// Calculate backoff: base * 2^(attempt-1), capped at max
	backoff := w.calculateBackoff(newRetryCount)
	nextAttemptAt := time.Now().Add(backoff)

	// Mark as failed with retry info
	if err := w.outboxRepo.MarkFailedWithRetry(ctx, tx, event.ID, newRetryCount, nextAttemptAt, safeError); err != nil {
		return "", 0, fmt.Errorf("mark failed failed: %w", err)
	}

	w.log.Info("Event processing failed, will retry",
		zap.String("event_id", event.ID.String()),
		zap.String("event_type", event.EventType),
		zap.Int("attempt", newRetryCount),
		zap.Duration("backoff", backoff),
		zap.Error(processErr),
	)

	return OutboxResultFailedRetry, newRetryCount, nil
}

// calculateBackoff calculates exponential backoff for retry.
//
// Formula: base * 2^(attempt-1), capped at maxBackoff
//
// Examples (with base=1s):
// - Attempt 1: 1s * 2^0 = 1s
// - Attempt 2: 1s * 2^1 = 2s
// - Attempt 3: 1s * 2^2 = 4s
// - Attempt 4: 1s * 2^3 = 8s
// - ...capped at maxBackoff (1 hour)
func (w *OutboxWorker) calculateBackoff(attempt int) time.Duration {
	// Calculate: base * 2^(attempt-1)
	// Use math.Pow for clarity and safety (no bit shift overflow)
	multiplier := math.Pow(2, float64(attempt-1))
	backoff := float64(w.baseBackoff) * multiplier

	// Cap at maxBackoff
	if backoff > float64(w.maxBackoff) {
		backoff = float64(w.maxBackoff)
	}

	return time.Duration(backoff)
}

// ManualProcess triggers immediate processing of pending events.
// Useful for testing or manual intervention.
func (w *OutboxWorker) ManualProcess(ctx context.Context) error {
	w.processOutboxBatch()
	return nil
}

// recoverStuckEvents resets events that have been stuck in 'processing' status.
//
// SELF-HEALING MECHANISM:
// This function runs periodically to detect and recover events that were
// left in 'processing' status due to worker crashes or failures.
//
// SAFETY:
// - Only resets events that have been stuck longer than processingTimeout
// - Increments retry_count to track recovery attempts
// - Logs recovery metrics for monitoring
func (w *OutboxWorker) recoverStuckEvents() {
	ctx := context.Background()

	res, err := w.outboxRepo.RecoverStuckEvents(ctx, w.processingTimeout, w.maxAttempts)
	if err != nil {
		w.log.Error("Failed to recover stuck events",
			zap.Error(err),
			zap.Duration("timeout", w.processingTimeout),
		)
		return
	}

	count := res.Requeued + res.DeadLetter
	if count > 0 {
		w.log.Info("Recovered stuck events",
			zap.Int("recovered_count", count),
			zap.Int("requeued", res.Requeued),
			zap.Int("dead_letter", res.DeadLetter),
			zap.Duration("processing_timeout", w.processingTimeout),
			zap.String("worker_id", w.workerID),
		)
		if w.metrics != nil {
			w.metrics.RecordOutboxStuckEventsRecovered(count)
		}
	}
}

// =============================================================================
// EVENT HANDLER INTERFACE
// =============================================================================

// EventHandler handles a specific outbox event type.
//
// Implementations should be idempotent and handle their own error recovery.
type EventHandler interface {
	// Handle processes the event. Return nil for success, error for retry.
	Handle(ctx context.Context, event platformevent.OutboxEvent) error
}

// =============================================================================
// OUTBOX DISPATCHER (REGISTRY PATTERN)
// =============================================================================

// OutboxDispatcher routes events to appropriate handlers using a registry pattern.
//
// NO SWITCH-CASE - uses handler registry for extensibility.
type OutboxDispatcher struct {
	handlers map[string]EventHandler
	inbox    *repository.ConsumerInbox
	log      *zap.Logger
}

// NewOutboxDispatcher creates a new outbox dispatcher
func NewOutboxDispatcher(log *zap.Logger) *OutboxDispatcher {
	if log == nil {
		log = zap.NewNop()
	}
	return &OutboxDispatcher{
		handlers: make(map[string]EventHandler),
		log:      log,
	}
}

// SetInbox attaches the durable consumer-idempotency inbox.
func (d *OutboxDispatcher) SetInbox(inbox *repository.ConsumerInbox) {
	d.inbox = inbox
}

func flattenHandlers(h EventHandler) []EventHandler {
	if f, ok := h.(*fanoutHandler); ok {
		var out []EventHandler
		for _, child := range f.handlers {
			out = append(out, flattenHandlers(child)...)
		}
		return out
	}
	return []EventHandler{h}
}

// Register registers a handler for a specific event type.
//
// DUPLICATE GUARD: If a handler is already registered for the same event type,
// Register panics at startup. Use RegisterFanout() to deliberately wire
// multiple handlers for the same event type.
func (d *OutboxDispatcher) Register(eventType string, handler EventHandler) {
	if existing, ok := d.handlers[eventType]; ok {
		// Allow re-registration of the exact same handler (idempotent Setup* calls).
		if existing == handler {
			return
		}
		panic(fmt.Sprintf(
			"DISPATCHER_DUPLICATE_REGISTRATION: event type %q already has a handler; "+
				"use RegisterFanout() to wire multiple handlers for the same event",
			eventType,
		))
	}
	d.handlers[eventType] = handler
	d.log.Debug("Registered event handler",
		zap.String("event_type", eventType),
	)
}

// RegisterMultiple registers a handler for multiple event types.
func (d *OutboxDispatcher) RegisterMultiple(eventTypes []string, handler EventHandler) {
	for _, eventType := range eventTypes {
		d.Register(eventType, handler)
	}
}

// RegisterFanout registers multiple handlers for a single event type.
// Handlers execute sequentially in the order provided. If any handler returns
// an error, execution stops and the error propagates (triggering outbox retry).
//
// This is the ONLY way to wire multiple consumers for the same event type.
// Register() will panic if a handler already exists for the event type.
func (d *OutboxDispatcher) RegisterFanout(eventType string, handlers ...EventHandler) {
	if len(handlers) == 0 {
		return
	}
	if len(handlers) == 1 {
		d.handlers[eventType] = handlers[0]
		d.log.Debug("Registered event handler (fanout with single handler)",
			zap.String("event_type", eventType),
		)
		return
	}
	d.handlers[eventType] = &fanoutHandler{handlers: handlers}
	d.log.Info("Registered fanout handler",
		zap.String("event_type", eventType),
		zap.Int("handler_count", len(handlers)),
	)
}

// fanoutHandler executes multiple EventHandlers sequentially for a single event.
// If any handler fails, execution stops and the error is returned (outbox retry
// will re-invoke ALL handlers; each handler MUST be idempotent).
type fanoutHandler struct {
	handlers []EventHandler
}

func (f *fanoutHandler) Handle(ctx context.Context, event platformevent.OutboxEvent) error {
	for i, h := range f.handlers {
		if err := h.Handle(ctx, event); err != nil {
			return fmt.Errorf("fanout handler %d/%d failed: %w", i+1, len(f.handlers), err)
		}
	}
	return nil
}

// DispatchResult describes which branch the dispatcher took.
// It exists so the outbox worker can distinguish "handler delivered" from
// "acknowledged no-handler event" without changing the at-least-once delivery
// contract for acknowledged events.
type DispatchResult string

const (
	// DispatchResultHandled means a registered handler returned nil.
	DispatchResultHandled DispatchResult = "handled"
	// DispatchResultNoHandler means the event type is explicitly acknowledged in
	// AcknowledgedNoHandlerEvents as intentionally handlerless (audit /
	// observability only). Such an event is a canonical success and the worker
	// emits a separate observability signal for it.
	//
	// An UNACKNOWLEDGED handlerless event never produces this result: it returns
	// an error so it cannot be silently marked delivered.
	DispatchResultNoHandler DispatchResult = "no_handler"
)

// Dispatch routes an event to the registered handler.
//
// Returns nil if:
// - Handler processed successfully
// - No handler registered (logs warning, treats as success)
//
// Returns error if:
// - Handler failed (triggers retry logic)
//
// Kept for callers that don't care about the no-handler distinction.
func (d *OutboxDispatcher) Dispatch(ctx context.Context, event repository.Event) error {
	_, err := d.DispatchWithResult(ctx, event)
	return err
}

// DispatchWithResult is the same as Dispatch but also reports which branch was
// taken so the worker can attribute the outcome in metrics.
func (d *OutboxDispatcher) DispatchWithResult(ctx context.Context, event repository.Event) (DispatchResult, error) {
	d.log.Debug("Dispatching event",
		zap.String("event_id", event.ID.String()),
		zap.String("event_type", event.EventType),
		zap.String("aggregate_type", event.AggregateType),
	)

	handler, exists := d.handlers[event.EventType]
	if !exists {
		// NO-HANDLER SAFETY: a claimed event with no handler is a success ONLY
		// when it is explicitly acknowledged as intentionally handlerless
		// (AcknowledgedNoHandlerEvents — audit / observability events). Any other
		// unhandled event is a configuration defect and must never be swallowed:
		// returning an error routes it through the canonical retry → backoff →
		// dead_letter path, where it is visible instead of silently delivered.
		if entry, acknowledged := AcknowledgedNoHandlerEvents[event.EventType]; acknowledged {
			d.log.Debug("No handler registered for acknowledged no-handler event type",
				zap.String("event_type", event.EventType),
				zap.String("event_id", event.ID.String()),
				zap.String("class", string(entry.Class)),
			)
			return DispatchResultNoHandler, nil
		}

		d.log.Error("No handler registered for unacknowledged event type",
			zap.String("event_type", event.EventType),
			zap.String("event_id", event.ID.String()),
		)
		return DispatchResultNoHandler, fmt.Errorf(
			"no handler registered for event type %q and it is not an acknowledged no-handler event",
			event.EventType,
		)
	}

	// Convert repository.Event to the canonical consumer envelope.
	outboxEvent := platformevent.OutboxEvent{
		ID:             event.ID,
		AggregateType:  event.AggregateType,
		AggregateID:    event.AggregateID,
		EventType:      event.EventType,
		EventVersion:   event.EventVersion,
		Producer:       event.Producer,
		OccurredAt:     event.OccurredAt,
		RecordedAt:     event.CreatedAt,
		Payload:        event.Payload,
		CorrelationID:  event.CorrelationID,
		CausationID:    event.CausationID,
		IdempotencyKey: event.IdempotencyKey,
	}

	// Each handler in a fanout has its own durable consumer-inbox identity. If
	// an earlier handler succeeded before a later one failed, retries skip the
	// completed consumer and only rerun the unfinished one.
	for i, consumerHandler := range flattenHandlers(handler) {
		consumerName := fmt.Sprintf("%s#%d", event.EventType, i)
		if d.inbox != nil {
			processed, err := d.inbox.IsProcessed(ctx, consumerName, event.ID)
			if err != nil {
				return DispatchResultHandled, fmt.Errorf("consumer inbox check failed for %s: %w", consumerName, err)
			}
			if processed {
				d.log.Debug("Consumer inbox skipped duplicate delivery",
					zap.String("consumer", consumerName),
					zap.String("event_id", event.ID.String()),
				)
				continue
			}
		}
		if err := consumerHandler.Handle(ctx, outboxEvent); err != nil {
			return DispatchResultHandled, fmt.Errorf("handler failed for event type %s: %w", event.EventType, err)
		}
		if d.inbox != nil {
			if err := d.inbox.MarkProcessed(ctx, consumerName, event.ID, event.EventType); err != nil {
				return DispatchResultHandled, fmt.Errorf("consumer inbox mark failed for %s: %w", consumerName, err)
			}
		}
	}

	return DispatchResultHandled, nil
}

// =============================================================================
// DEFAULT NO-OP HANDLERS
// These handlers safely acknowledge events without side effects.
// They prevent "unknown event type" warnings while workflows are inactive.
// =============================================================================

// PaymentEventHandler handles payment-related events
type PaymentEventHandler struct {
	log *zap.Logger
}

func NewPaymentEventHandler(log *zap.Logger) *PaymentEventHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &PaymentEventHandler{log: log}
}

func (h *PaymentEventHandler) Handle(ctx context.Context, event platformevent.OutboxEvent) error {
	h.log.Debug("Handling payment event",
		zap.String("event_type", event.EventType),
		zap.String("event_id", event.ID.String()),
	)
	// NO-OP HANDLER: Payment events are currently logged only.
	// Future: Add notification/webhook logic when payment workflows are active.
	return nil
}

// UserEventHandler handles user-related events
type UserEventHandler struct {
	log *zap.Logger
}

func NewUserEventHandler(log *zap.Logger) *UserEventHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &UserEventHandler{log: log}
}

func (h *UserEventHandler) Handle(ctx context.Context, event platformevent.OutboxEvent) error {
	h.log.Debug("Handling user event",
		zap.String("event_type", event.EventType),
		zap.String("event_id", event.ID.String()),
	)
	// NO-OP HANDLER: User events are currently logged only.
	// Future: Add email/analytics/sync logic when user workflows are active.
	return nil
}

// =============================================================================
// WORKER SETUP HELPER
// =============================================================================

// SetupDefaultHandlers registers all default event handlers with the dispatcher.
//
// This is a convenience method for worker initialization.
// Custom handlers can be registered after calling this.
func (w *OutboxWorker) SetupDefaultHandlers() {
	w.dispatcher.RegisterMultiple([]string{
		"payment.completed",
		"payment.expired",
		"payment.failed",
	}, NewPaymentEventHandler(w.log))

	w.dispatcher.RegisterMultiple([]string{
		"user.created",
		"user.role_changed",
	}, NewUserEventHandler(w.log))

	w.log.Info("Default event handlers registered")
}

// RealtimeEffect is the canonical WebSocket-delivery effect of the outbox
// lifecycle. It is an EffectHandler, not a consumer: the outbox worker owns the
// claim, retry and dead-letter decisions; this type only formats/routes the
// already-claimed event through realtime.Dispatcher.
type RealtimeEffect struct {
	dispatcher *realtime.Dispatcher
	log        *zap.Logger
}

// NewRealtimeEffect creates the WS delivery effect for the canonical worker.
func NewRealtimeEffect(dispatcher *realtime.Dispatcher, log *zap.Logger) *RealtimeEffect {
	if log == nil {
		log = zap.NewNop()
	}
	return &RealtimeEffect{dispatcher: dispatcher, log: log}
}

// Handle formats and delivers the event with its stable outbox event ID.
// Returning an error routes the row through the canonical retry/dead-letter
// path; a missing live recipient is NOT an error (dispatch attempted, no
// connection is a documented drop recovered by REST reconciliation).
func (h *RealtimeEffect) Handle(ctx context.Context, event platformevent.OutboxEvent) error {
	if h == nil || h.dispatcher == nil {
		return fmt.Errorf("realtime effect has no dispatcher")
	}
	if err := h.dispatcher.Dispatch(ctx, event.ID, event.EventType, event.Payload); err != nil {
		h.log.Error("Realtime dispatch failed",
			zap.String("event_id", event.ID.String()),
			zap.String("event_type", event.EventType),
			zap.Error(err),
		)
		return err
	}
	return nil
}

// SetupRealtimeHandler registers the single realtime delivery effect for the
// event types that carry a WebSocket effect today. These are effect-handler
// registrations on the canonical outbox consumer, not an ownership declaration
// and not a second worker.
func (w *OutboxWorker) SetupRealtimeHandler(dispatcher *realtime.Dispatcher) *OutboxWorker {
	effect := NewRealtimeEffect(dispatcher, w.log)
	// ONE catalog: the realtime lane and the effect registration cannot drift.
	for _, eventType := range realtime.DeliveredEventTypes {
		existing, ok := w.dispatcher.handlers[eventType]
		if !ok {
			w.dispatcher.Register(eventType, effect)
			continue
		}
		if existing == effect {
			continue
		}
		// Realtime runs FIRST so a realtime delivery failure cannot force a
		// previously-successful business effect to re-run. A later business
		// effect failure may re-send an idempotent realtime frame; consumers
		// treat it as an invalidation signal and converge from REST.
		w.dispatcher.handlers[eventType] = &fanoutHandler{
			handlers: []EventHandler{effect, existing},
		}
		w.log.Info("Realtime effect composed with existing handler (fanout)",
			zap.String("event_type", eventType),
		)
	}
	w.log.Info("Realtime WS delivery effect registered on the canonical outbox consumer")
	return w
}

// SetupPresenceLastSeenHandler registers the canonical durable retry handler
// for presence.last_seen_record.
func (w *OutboxWorker) SetupPresenceLastSeenHandler(presenceService *presence.Service) *OutboxWorker {
	w.dispatcher.Register(events.EventUserPresenceLastSeenRecord, NewPresenceLastSeenHandler(presenceService, w.log))
	w.log.Info("Presence last_seen retry handler registered")
	return w
}

// SetupModerationHandlers registers moderation event handlers.
//
// This must be called after worker creation and requires:
//   - PostService for content soft-deletes
//   - CommentService for comment soft-deletes
//   - ForSaleService for for_sale withdrawal
//   - AuctionService for auction cancellation
//   - UserRepository for user suspension
//   - notifHandler: the NotificationEventHandler (returned by SetupNotificationHandlers).
//     Must be called AFTER SetupNotificationHandlers so notifHandler is non-nil.
//
// Fanout ordering (enforcement events):
//
//	ModerationEventHandler (enforcement) → NotificationEventHandler (notification)
//
// SetupModerationWSEvictionHandler, if called after this, composes WS eviction
// as a third handler for moderation.user.suspended only.
//
// Usage:
//
//	import contentapp "github.com/hishumi/backend/internal/social/post/application"
//	import forsaleapp "github.com/hishumi/backend/internal/commerce/forsale/application"
//	import auctionapp "github.com/hishumi/backend/internal/commerce/auction/application"
//	import userrepo "github.com/hishumi/backend/internal/identity/user/repository"
//	worker.SetupModerationHandlers(db, contentService, commentService, forSaleService, auctionService, userRepo, notifHandler)
func (w *OutboxWorker) SetupModerationHandlers(
	db Transactor,
	contentService postModerationService,
	commentService commentModerationService,
	forSaleService forSaleModerationService,
	auctionService auctionCanceller,
	userRepo userRepositoryPkg.UserRepository,
	enfRepo moderationRepo.EnforcementRepository,
	notifHandler EventHandler,
) (*OutboxWorker, error) {
	// Fail-fast: never register a partially functional enforcement handler.
	// A nil notification handler means SetupNotificationHandlers was not
	// called first, which would silently drop user notifications.
	if notifHandler == nil {
		return nil, fmt.Errorf("moderation setup: notification handler is required (call SetupNotificationHandlers first)")
	}
	handler, err := NewModerationEventHandler(db, contentService, commentService, forSaleService, auctionService, userRepo, enfRepo, w.log)
	if err != nil {
		return nil, fmt.Errorf("moderation setup: %w", err)
	}

	// Enforcement + notification fanout: enforcement FIRST, notification SECOND.
	// SetupModerationWSEvictionHandler composes WS eviction as THIRD for .suspended.
	for _, eventType := range []string{
		"moderation.post.removed",
		"moderation.comment.removed",
		"moderation.for_sale.removed",
		"moderation.auction.removed",
		"moderation.user.suspended",
		"moderation.post.restored",
		"moderation.comment.restored",
		"moderation.for_sale.restored",
		"moderation.auction.restored",
		"moderation.user.restored",
	} {
		w.dispatcher.RegisterFanout(eventType, handler, notifHandler)
	}

	w.log.Info("Moderation event handlers registered (with enforcement + notification fanout)")
	return w, nil
}

// SetupRefundFailedAlertHandler registers the money.refund_failed event handler.
//
// O1A: Converts gateway refund failures into CRITICAL operator alerts.
// Previously audit-only (NoHandlerAuditOnly); now surfaces in system_alerts
// table for admin visibility.
//
// FANOUT-READY: If SetupNotificationHandlers was called before this (i.e.
// money.refund_failed already has a notification handler), this method
// composes both handlers via fanout so neither overwrites the other.
// Alert creation runs FIRST, then admin notification fanout.
//
// IDEMPOTENCY: AlertService deduplicates by refund_id within 60-min window.
func (w *OutboxWorker) SetupRefundFailedAlertHandler(alertService RefundFailedAlertCreator) *OutboxWorker {
	alertHandler := NewRefundFailedAlertHandler(alertService, w.log)

	const eventType = "money.refund_failed"
	if existing, ok := w.dispatcher.handlers[eventType]; ok {
		// Notification handler already registered — compose via fanout.
		// Alert creation runs first (domain side-effect), then notification.
		w.dispatcher.handlers[eventType] = &fanoutHandler{
			handlers: []EventHandler{alertHandler, existing},
		}
		w.log.Info("Refund failed alert handler composed with existing notification handler (fanout)")
	} else {
		w.dispatcher.Register(eventType, alertHandler)
		w.log.Info("Refund failed alert handler registered (O1A: operator visibility)")
	}
	return w
}

// SetupNegotiationHandlers registers negotiation event handlers for chat integration.
//
// ❗ CRITICAL: Chat domain consumes negotiation events to create:
// - negotiation.started: Creates chat room + initial proposal message
// - negotiation.message_sent: Creates proposal message in existing room
//
// IDEMPOTENCY STRATEGY:
// - Uses event ID as idempotency key
// - Database constraints prevent duplicates
// - Safe for retry without creating duplicates
//
// NO CROSS-DOMAIN WRITE:
// - Chat handler does NOT write to negotiation_sessions table
// - Only creates chat_rooms and chat_messages
//
// Usage:
//
//	import chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
//	worker.SetupNegotiationHandlers(db, chatService, notifHandler)
func (w *OutboxWorker) SetupNegotiationHandlers(
	db *dbpkg.DB,
	chatService *chatApp.Service,
	notificationHandler EventHandler,
) *OutboxWorker {
	// Create handlers for both event types
	negotiationStartedHandler := chatConsumer.NewNegotiationStartedHandler(db, chatService, w.log)
	negotiationMessageSentHandler := chatConsumer.NewNegotiationMessageSentHandler(db, chatService, w.log)

	// FANOUT: negotiation.started and negotiation.message_sent need BOTH:
	// 1. Chat-domain handler (creates room / sends proposal message) — runs FIRST
	// 2. Notification handler (sends push notification to counterparty) — runs SECOND
	//
	// Domain side-effect (chat room) must exist before notification fires,
	// because the notification data.chatRoomId reference is only valid after
	// the room is created.
	w.dispatcher.RegisterFanout("negotiation.started",
		negotiationStartedHandler,
		notificationHandler,
	)
	w.dispatcher.RegisterFanout("negotiation.message_sent",
		negotiationMessageSentHandler,
		notificationHandler,
	)

	// for_sale.sold + for_sale.withdrawn — WIRED to ONE canonical negotiation
	// consumer (owner decision, Step 7A). A For Sale that becomes unavailable
	// closes exactly the sessions that can no longer continue:
	// active, and accepted without order_id. Settled (order_id) and terminal
	// sessions are protected. The same handler instance is registered for both
	// event types so SOLD and WITHDRAWN cannot drift into two business rules.
	forSaleLifecycleHandler := negotiationConsumer.NewForSaleLifecycleEventHandler(db, w.log)
	w.dispatcher.RegisterMultiple(
		[]string{events.EventForSaleSold, events.EventForSaleWithdrawn},
		forSaleLifecycleHandler,
	)

	// Step 7C: the lifecycle handler records one durable delivery obligation
	// per cancelled session in the closure transaction. This consumer sends
	// the system message; its outbox row is the delivery state authority.
	var closedMessageSender negotiationConsumer.ForSaleClosedMessageSender
	if chatService != nil {
		closedMessageSender = chatService
	}
	w.SetupNegotiationClosedMessageHandler(closedMessageSender)

	w.log.Info("Negotiation event handlers registered (chat + notification fanout + for_sale sold/withdrawn lifecycle + durable closed-message delivery)")
	return w
}

// SetupNegotiationClosedMessageHandler registers the canonical consumer for
// negotiation.for_sale_closed_message delivery obligations created atomically
// with SOLD/WITHDRAWN negotiation closure (Step 7C).
//
// The sender parameter is the canonical system-message API
// (*chatApp.Service in production). Exposed separately so delivery-failure
// proofs can register a controlled sender without replacing global wiring.
func (w *OutboxWorker) SetupNegotiationClosedMessageHandler(
	sender negotiationConsumer.ForSaleClosedMessageSender,
) *OutboxWorker {
	handler := negotiationConsumer.NewNegotiationClosedMessageHandler(sender, w.log)
	w.dispatcher.Register(events.EventNegotiationForSaleClosedMessage, handler)
	w.log.Info("Negotiation closed-message delivery handler registered")
	return w
}

// SetupOrderChatLinkHandler registers the order.chat_link_requested handler.
//
// This handler exists so chat_rooms mutation is OUT of the canonical order
// transaction (RUNTIME-INVARIANTS §1.2 — a transaction MUST NOT span two
// domain authorities). The order tx emits order.chat_link_requested in the
// same commit as order.created; this consumer performs the linkage
// idempotently after the order has been durably committed.
//
// Failure semantics: eventual consistency. Linkage failure does NOT roll back
// the order. Outbox retries the consumer; persistent failure surfaces via the
// outbox_dead_letter_total metric.
//
// Usage:
//
//	import chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
//	worker.SetupOrderChatLinkHandler(chatService)
func (w *OutboxWorker) SetupOrderChatLinkHandler(
	chatService *chatApp.Service,
) *OutboxWorker {
	handler := chatConsumer.NewOrderChatLinkHandler(chatService, w.log)

	w.dispatcher.Register(events.EventOrderChatLinkRequested, handler)

	w.log.Info("Order chat-link event handler registered (decoupled chat linkage)")
	return w
}

// SetupAuctionSettlementFailedHandler registers the notification consumer for
// auction.settlement_failed events (emitted by AuctionSettlementWorker when a
// settlement deadline passes and the auction auto-reschedules). The canonical
// violation + restriction are recorded inline in the worker's transaction;
// this fanout only delivers notifications.
func (w *OutboxWorker) SetupAuctionSettlementFailedHandler(notifHandler EventHandler) *OutboxWorker {
	w.dispatcher.Register("auction.settlement_failed", notifHandler)
	w.log.Info("Auction settlement-failed notification handler registered")
	return w
}

// SetupWSEvictionHandler registers the user.banned → WS session eviction handler.
//
// CHAT-3: event-driven eviction. When a user is banned the outbox worker picks
// up the user.banned event and calls hub.EvictUser() to close their active WS
// sessions immediately (ADR-005 — NOT polling-based).
//
// A ban carries no transaction authority: eviction is the only user.banned
// business effect. Order, escrow, refund, and resolution lifecycles never
// change because an account was banned (owner decision, Task 06).
func (w *OutboxWorker) SetupWSEvictionHandler(hub WSHub) *OutboxWorker {
	evictionHandler := NewWSEvictionHandler(hub, w.log)
	w.dispatcher.Register("user.banned", evictionHandler)
	w.log.Info("WS eviction handler registered for user.banned events")
	return w
}

// SetupModerationWSEvictionHandler registers WS session eviction for
// moderation.user.suspended events. Mirrors SetupWSEvictionHandler (which
// handles user.banned) but parses the moderation payload format.
//
// FANOUT-READY: If SetupModerationHandlers was called before this (i.e.
// moderation.user.suspended already has a handler), this method composes
// both handlers via fanout so neither overwrites the other.
func (w *OutboxWorker) SetupModerationWSEvictionHandler(hub WSHub) *OutboxWorker {
	evictionHandler := NewModerationWSEvictionHandler(hub, w.log)

	const eventType = "moderation.user.suspended"
	if existing, ok := w.dispatcher.handlers[eventType]; ok {
		// ModerationEventHandler already registered — compose via fanout.
		// Suspension handler runs first (sets account_status), then WS eviction.
		w.dispatcher.handlers[eventType] = &fanoutHandler{
			handlers: []EventHandler{existing, evictionHandler},
		}
		w.log.Info("WS eviction handler composed with moderation.user.suspended handler (fanout)")
	} else {
		w.dispatcher.Register(eventType, evictionHandler)
		w.log.Info("WS eviction handler registered for moderation.user.suspended events")
	}
	return w
}
