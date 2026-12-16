package worker

import (
	"context"
	"sync"
	"time"

	searchES "github.com/hishumi/backend/internal/discovery/search/infrastructure/elasticsearch"
	"go.uber.org/zap"
)

const (
	// DefaultSearchReconcileInterval is the reconcile cycle period for
	// every search domain. The Owner freshness target is 30–60 seconds;
	// one cycle rewrites every live document and removes every orphan,
	// so any committed change is reflected after at most one cycle.
	DefaultSearchReconcileInterval = 30 * time.Second
)

// SearchUsersReconcileWorker keeps the Elasticsearch Users index
// convergent with PostgreSQL via the shared watermark-free full sweep
// (searchES.RunDocSweep). See that function for the consistency model.
type SearchUsersReconcileWorker struct {
	db       Transactor
	index    *searchES.Index
	log      *zap.Logger
	interval time.Duration

	mu          sync.RWMutex
	running     bool
	shutdownCtx context.Context
	cancelFn    context.CancelFunc
	wg          sync.WaitGroup
}

// NewSearchUsersReconcileWorker constructs the worker. nil logger is safe.
func NewSearchUsersReconcileWorker(
	db Transactor,
	index *searchES.Index,
	logger *zap.Logger,
	interval time.Duration,
) *SearchUsersReconcileWorker {
	if logger == nil {
		logger = zap.NewNop()
	}
	if interval <= 0 {
		interval = DefaultSearchReconcileInterval
	}
	return &SearchUsersReconcileWorker{
		db:       db,
		index:    index,
		log:      logger,
		interval: interval,
	}
}

// Start begins the reconcile loop. Idempotent: already running → no-op.
// The first cycle runs immediately to repair any backlog accumulated
// while this instance was down.
func (w *SearchUsersReconcileWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running {
		w.log.Warn("SearchUsersReconcileWorker already running")
		return
	}
	w.running = true
	w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())
	w.wg.Add(1)
	go w.run()
	w.log.Info("SearchUsersReconcileWorker started", zap.Duration("interval", w.interval))
}

// Stop signals shutdown and waits for the in-flight cycle. Safe before
// Start or after Stop.
func (w *SearchUsersReconcileWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.running {
		return
	}
	w.cancelFn()
	w.wg.Wait()
	w.running = false
	w.log.Info("SearchUsersReconcileWorker stopped")
}

// IsRunning reports whether the loop is active.
func (w *SearchUsersReconcileWorker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

func (w *SearchUsersReconcileWorker) run() {
	defer w.wg.Done()
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	w.RunOnce(w.shutdownCtx)
	for {
		select {
		case <-w.shutdownCtx.Done():
			return
		case <-ticker.C:
			w.RunOnce(w.shutdownCtx)
		}
	}
}

// RunOnce executes one full reconcile cycle. Exported for integration
// tests and operational tooling.
func (w *SearchUsersReconcileWorker) RunOnce(ctx context.Context) {
	if err := w.index.EnsureAlias(ctx, searchES.UsersAlias, searchES.UsersIndexDefinition()); err != nil {
		w.log.Error("search reconcile: ensure users alias failed", zap.Error(err))
		return
	}
	stats, err := searchES.RunDocSweep(ctx, w.db, w.index, searchES.UsersAlias,
		searchES.UserDocSourcePager, searchES.UserDocKeepSet, 500, w.log)
	if err != nil {
		w.log.Error("search reconcile: users sweep failed — next cycle re-reads from the start",
			zap.Int("upserted", stats.Upserted),
			zap.Int("deleted", stats.Deleted),
			zap.Int("stale_version_skipped", stats.Stale),
			zap.Error(err))
		return
	}
	w.log.Info("search reconcile: users cycle complete",
		zap.Int("upserted", stats.Upserted),
		zap.Int("deleted", stats.Deleted),
		zap.Int("stale_version_skipped", stats.Stale),
	)
}
