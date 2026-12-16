package worker

// CleanupWorker — hygiene layer for notification infrastructure tables.
//
// Responsibilities (daily, non-blocking):
//   1. Delete notification_delivery_log rows older than the retention window
//      (default 30 days). Logs are observability artifacts; deletion does NOT
//      affect notification records or delivery semantics.
//   2. Delete expired push_retry_queue rows (expires_at < NOW()) as a safety
//      net for any entries that the PushRetryWorker missed (e.g. crash before
//      delete). Active retry entries are never touched.
//
// Lifecycle: Start() / Stop() / IsRunning() satisfy serverboot.Worker.

import (
	"context"
	"sync"
	"time"

	dbpkg "github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

const (
	// DefaultCleanupRetention is the default log retention period.
	DefaultCleanupRetention = 30 * 24 * time.Hour

	// DefaultCleanupInterval is how often cleanup runs.
	DefaultCleanupInterval = 24 * time.Hour
)

// CleanupWorker handles periodic cleanup of old notification delivery logs
// and expired push retry queue entries.
type CleanupWorker struct {
	db  *dbpkg.DB
	log *zap.Logger

	retention       time.Duration
	cleanupInterval time.Duration

	mu          sync.RWMutex
	running     bool
	shutdownCtx context.Context
	cancelFn    context.CancelFunc
	wg          sync.WaitGroup
}

// NewCleanupWorker creates a new CleanupWorker with default retention (30d) and
// interval (24h).
func NewCleanupWorker(db *dbpkg.DB, log *zap.Logger) *CleanupWorker {
	if log == nil {
		log = zap.NewNop()
	}
	return &CleanupWorker{
		db:              db,
		log:             log,
		retention:       DefaultCleanupRetention,
		cleanupInterval: DefaultCleanupInterval,
	}
}

// SetRetention overrides the log retention period. Call before Start.
func (w *CleanupWorker) SetRetention(retention time.Duration) {
	w.retention = retention
}

// SetCleanupInterval overrides how often cleanup runs. Call before Start.
func (w *CleanupWorker) SetCleanupInterval(interval time.Duration) {
	w.cleanupInterval = interval
}

// Start begins the cleanup worker loop in the background.
// Idempotent: calling Start on an already-running worker is a no-op.
func (w *CleanupWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.running {
		w.log.Warn("CleanupWorker already running")
		return
	}

	w.running = true
	w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())
	w.wg.Add(1)
	go w.run()

	w.log.Info("CleanupWorker started",
		zap.Duration("retention", w.retention),
		zap.Duration("cleanup_interval", w.cleanupInterval),
	)
}

// Stop signals the worker to stop and waits for the current cycle to finish.
func (w *CleanupWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.running {
		return
	}

	w.cancelFn()
	w.wg.Wait()
	w.running = false

	w.log.Info("CleanupWorker stopped")
}

// IsRunning returns true if the worker loop is active.
func (w *CleanupWorker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

func (w *CleanupWorker) run() {
	defer w.wg.Done()

	// Run once immediately on startup.
	w.runCleanup(w.shutdownCtx)

	ticker := time.NewTicker(w.cleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-w.shutdownCtx.Done():
			return
		case <-ticker.C:
			w.runCleanup(w.shutdownCtx)
		}
	}
}

// runCleanup executes all cleanup operations and logs the summary.
func (w *CleanupWorker) runCleanup(ctx context.Context) {
	start := time.Now()

	cleanupCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	logCount := w.cleanupDeliveryLogs(cleanupCtx)
	retryCount := w.cleanupPushRetryQueue(cleanupCtx)

	w.log.Info("CleanupWorker cycle complete",
		zap.Int64("delivery_logs_deleted", logCount),
		zap.Int64("retry_entries_expired", retryCount),
		zap.Duration("elapsed", time.Since(start)),
	)
}

// cleanupDeliveryLogs removes notification_delivery_log rows older than retention.
// Returns number of rows deleted (negative on error).
func (w *CleanupWorker) cleanupDeliveryLogs(ctx context.Context) int64 {
	cutoff := time.Now().Add(-w.retention)

	result, err := w.db.Pool().Exec(ctx,
		`DELETE FROM notification_delivery_log WHERE created_at < $1`,
		cutoff,
	)
	if err != nil {
		w.log.Error("CleanupWorker: failed to delete delivery logs",
			zap.Time("cutoff", cutoff),
			zap.Error(err),
		)
		return -1
	}

	return result.RowsAffected()
}

// cleanupPushRetryQueue removes only non-terminal expired work and old
// provider_accepted history. permanently_failed rows are durable operator
// records and are NEVER deleted here; manual replay/purge is an explicit
// operator action.
func (w *CleanupWorker) cleanupPushRetryQueue(ctx context.Context) int64 {
	// 1) Expired NON-TERMINAL work is converted into a durable terminal record,
	// never deleted. Rows are locked with SKIP LOCKED so a worker holding a row
	// (or a live processing lease) cannot lose it.
	terminalized, err := w.db.Pool().Exec(ctx, `
		WITH expired AS (
			SELECT id
			FROM push_retry_queue
			WHERE (
				(status IN ('pending', 'retry_pending') AND expires_at <= NOW())
				OR (status = 'processing' AND expires_at <= NOW() AND next_attempt_at <= NOW())
			)
			FOR UPDATE SKIP LOCKED
		)
		UPDATE push_retry_queue q
		SET status = 'permanently_failed',
		    last_error = CASE
		        WHEN q.status = 'processing'
		            THEN 'retry window exceeded: processing lease expired'
		        ELSE 'retry window exceeded'
		    END,
		    updated_at = NOW()
		FROM expired
		WHERE q.id = expired.id
	`)
	if err != nil {
		w.log.Error("CleanupWorker: failed to terminalize expired retry entries", zap.Error(err))
		return -1
	}

	// 2) Provider-accepted history is bounded; terminal failures are never
	// deleted here.
	accepted, err := w.db.Pool().Exec(ctx, `
		DELETE FROM push_retry_queue
		WHERE status = 'provider_accepted'
		  AND updated_at < NOW() - INTERVAL '30 days'
	`)
	if err != nil {
		w.log.Error("CleanupWorker: failed to delete old provider_accepted rows", zap.Error(err))
		return -1
	}

	return terminalized.RowsAffected() + accepted.RowsAffected()
}

// RunFullCleanup runs all cleanup operations synchronously.
// Useful for testing or ad-hoc ops runs. Returns row counts per table.
func (w *CleanupWorker) RunFullCleanup(ctx context.Context) map[string]int64 {
	return map[string]int64{
		"delivery_logs":    w.cleanupDeliveryLogs(ctx),
		"push_retry_queue": w.cleanupPushRetryQueue(ctx),
	}
}

// CleanupOldLogs satisfies the DeliveryLogCleaner interface used in tests.
func (w *CleanupWorker) CleanupOldLogs(ctx context.Context, retention time.Duration) (int64, error) {
	orig := w.retention
	w.retention = retention
	defer func() { w.retention = orig }()

	count := w.cleanupDeliveryLogs(ctx)
	if count < 0 {
		return 0, nil // error already logged
	}
	return count, nil
}
