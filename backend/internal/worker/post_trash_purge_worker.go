package worker

// PostTrashPurgeWorker — scheduled permanent deletion of owner-deleted Posts.
//
// A Post deleted by its owner lives in Trash for 30 days (entity.TrashRetention).
// After the window closes, this worker hard-deletes it and the related data
// that has no meaning without it. The repository owns the exact data-handling
// rules (comments, likes, hashtags, mentions, occurrences, notifications,
// media-row references); moderation evidence is preserved.
//
// Idempotent and concurrency-safe:
//   - phase 1 selects a batch FOR UPDATE SKIP LOCKED in a short transaction;
//   - each row is then processed in its own transaction and re-verified under
//     FOR UPDATE before any mutation.
//
// Lifecycle: Start() / Stop() / IsRunning() satisfy serverboot.Worker.

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

const (
	// DefaultPostTrashPurgeInterval is how often the retention sweep runs.
	DefaultPostTrashPurgeInterval = 6 * time.Hour

	// DefaultPostTrashPurgeBatchSize is the max Posts processed per cycle.
	DefaultPostTrashPurgeBatchSize = 100

	postTrashPurgeTimeout = 5 * time.Minute
)

// PostTrashPurgeConfig controls the retention sweep cadence and batch size.
// The 30-day retention itself is owned by entity.TrashRetention, not config.
type PostTrashPurgeConfig struct {
	PollInterval time.Duration
	BatchSize    int
}

// DefaultPostTrashPurgeConfig returns the canonical configuration.
func DefaultPostTrashPurgeConfig() PostTrashPurgeConfig {
	return PostTrashPurgeConfig{
		PollInterval: DefaultPostTrashPurgeInterval,
		BatchSize:    DefaultPostTrashPurgeBatchSize,
	}
}

// PostTrashPurgeWorker permanently deletes expired owner-deleted Posts.
type PostTrashPurgeWorker struct {
	db   *dbpkg.DB
	repo *postrepo.PostRepositoryImpl
	log  *zap.Logger
	cfg  PostTrashPurgeConfig

	mu          sync.RWMutex
	running     bool
	shutdownCtx context.Context
	cancelFn    context.CancelFunc
	wg          sync.WaitGroup
}

// NewPostTrashPurgeWorker creates the worker.
func NewPostTrashPurgeWorker(
	database *dbpkg.DB,
	log *zap.Logger,
	cfg PostTrashPurgeConfig,
) *PostTrashPurgeWorker {
	if log == nil {
		log = zap.NewNop()
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = DefaultPostTrashPurgeInterval
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = DefaultPostTrashPurgeBatchSize
	}
	return &PostTrashPurgeWorker{
		db:   database,
		repo: postrepo.NewPostRepository(),
		log:  log,
		cfg:  cfg,
	}
}

// Start begins the sweep loop in the background. Idempotent.
func (w *PostTrashPurgeWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.running {
		w.log.Warn("PostTrashPurgeWorker already running")
		return
	}

	w.running = true
	w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())
	w.wg.Add(1)
	go w.run()

	w.log.Info("PostTrashPurgeWorker started",
		zap.Duration("interval", w.cfg.PollInterval),
		zap.Int("batch_size", w.cfg.BatchSize),
		zap.Duration("retention", entity.TrashRetention),
	)
}

// Stop signals the worker to stop and waits for the current cycle to finish.
func (w *PostTrashPurgeWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.running {
		return
	}

	w.cancelFn()
	w.wg.Wait()
	w.running = false

	w.log.Info("PostTrashPurgeWorker stopped")
}

// IsRunning reports whether the sweep loop is active.
func (w *PostTrashPurgeWorker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

func (w *PostTrashPurgeWorker) run() {
	defer w.wg.Done()

	// Sweep once immediately so downtime does not delay an expired Post.
	w.runSweep(w.shutdownCtx)

	ticker := time.NewTicker(w.cfg.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-w.shutdownCtx.Done():
			return
		case <-ticker.C:
			w.runSweep(w.shutdownCtx)
		}
	}
}

func (w *PostTrashPurgeWorker) runSweep(ctx context.Context) {
	start := time.Now()
	sweepCtx, cancel := context.WithTimeout(ctx, postTrashPurgeTimeout)
	defer cancel()

	purged, err := w.SweepExpired(sweepCtx)
	if err != nil {
		w.log.Error("PostTrashPurgeWorker: sweep failed", zap.Error(err))
		return
	}

	w.log.Info("PostTrashPurgeWorker cycle complete",
		zap.Int("purged", purged),
		zap.Duration("elapsed", time.Since(start)),
	)
}

// SweepExpired permanently deletes one batch of owner-deleted Posts whose
// 30-day retention window has elapsed. Exported for tests and ops tooling.
func (w *PostTrashPurgeWorker) SweepExpired(ctx context.Context) (int, error) {
	if w.db == nil {
		return 0, fmt.Errorf("post trash purge requires a database")
	}

	cutoff := time.Now().Add(-entity.TrashRetention)

	var ids []uuid.UUID
	err := w.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		var e error
		ids, e = w.repo.ListPurgeableIDs(ctx, tx, cutoff, w.cfg.BatchSize)
		return e
	})
	if err != nil {
		return 0, fmt.Errorf("select purgeable posts: %w", err)
	}

	purged := 0
	for _, id := range ids {
		var deleted bool
		err := w.db.WithTx(ctx, func(tx dbpkg.Tx) error {
			var e error
			deleted, e = w.repo.HardDelete(ctx, tx, id, cutoff)
			return e
		})
		if err != nil {
			w.log.Warn("PostTrashPurgeWorker: purge row failed",
				zap.String("post_id", id.String()),
				zap.Error(err),
			)
			continue
		}
		if deleted {
			purged++
		}
	}

	return purged, nil
}
