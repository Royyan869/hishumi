package worker

import (
	"context"
	"sync"
	"time"

	searchES "github.com/hishumi/backend/internal/discovery/search/infrastructure/elasticsearch"
	"go.uber.org/zap"
)

// SearchAuctionsReconcileWorker keeps the Elasticsearch Auction index
// convergent with PostgreSQL via the shared watermark-free full sweep
// (searchES.RunDocSweep) — the same mechanism as the Users and For Sale
// workers, with the Auction doc source and keep-set. Freshness target
// 30–60 seconds (one cycle).
//
// This worker maintains the hishumi-auctions index that SearchAuctions
// queries: text matching is Elasticsearch-authoritative (S3 cutover
// complete); PostgreSQL only re-validates eligibility and loads display
// truth.
type SearchAuctionsReconcileWorker struct {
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

// NewSearchAuctionsReconcileWorker constructs the worker. nil logger is
// safe.
func NewSearchAuctionsReconcileWorker(
	db Transactor,
	index *searchES.Index,
	logger *zap.Logger,
	interval time.Duration,
) *SearchAuctionsReconcileWorker {
	if logger == nil {
		logger = zap.NewNop()
	}
	if interval <= 0 {
		interval = DefaultSearchReconcileInterval
	}
	return &SearchAuctionsReconcileWorker{
		db:       db,
		index:    index,
		log:      logger,
		interval: interval,
	}
}

// Start begins the reconcile loop. Idempotent: already running → no-op.
// The first cycle runs immediately to repair any backlog accumulated
// while this instance was down.
func (w *SearchAuctionsReconcileWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running {
		w.log.Warn("SearchAuctionsReconcileWorker already running")
		return
	}
	w.running = true
	w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())
	w.wg.Add(1)
	go w.run()
	w.log.Info("SearchAuctionsReconcileWorker started", zap.Duration("interval", w.interval))
}

// Stop signals shutdown and waits for the in-flight cycle. Safe before
// Start or after Stop.
func (w *SearchAuctionsReconcileWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.running {
		return
	}
	w.cancelFn()
	w.wg.Wait()
	w.running = false
	w.log.Info("SearchAuctionsReconcileWorker stopped")
}

// IsRunning reports whether the loop is active.
func (w *SearchAuctionsReconcileWorker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

func (w *SearchAuctionsReconcileWorker) run() {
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
func (w *SearchAuctionsReconcileWorker) RunOnce(ctx context.Context) {
	if err := w.index.EnsureAlias(ctx, searchES.AuctionsAlias, searchES.AuctionsIndexDefinition()); err != nil {
		w.log.Error("search reconcile: ensure auctions alias failed", zap.Error(err))
		return
	}
	stats, err := searchES.RunDocSweep(ctx, w.db, w.index, searchES.AuctionsAlias,
		searchES.AuctionDocSourcePager, searchES.AuctionDocKeepSet, 500, w.log)
	if err != nil {
		w.log.Error("search reconcile: auctions sweep failed — next cycle re-reads from the start",
			zap.Int("upserted", stats.Upserted),
			zap.Int("deleted", stats.Deleted),
			zap.Int("stale_version_skipped", stats.Stale),
			zap.Error(err))
		return
	}
	w.log.Info("search reconcile: auctions cycle complete",
		zap.Int("upserted", stats.Upserted),
		zap.Int("deleted", stats.Deleted),
		zap.Int("stale_version_skipped", stats.Stale),
	)
}
