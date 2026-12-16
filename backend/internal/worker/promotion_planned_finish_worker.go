package worker

import (
	"context"
	"sync"
	"time"

	contractApp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"go.uber.org/zap"
)

const (
	// DefaultPromotionFinalizationInterval is how often the worker scans for
	// contracts whose planned delivery window has reached planned_finish.
	DefaultPromotionFinalizationInterval = 1 * time.Minute

	// DefaultPromotionFinalizationBatchSize is the max contracts finalized
	// per cycle. Finalization of each contract is its own transaction, so a
	// large backlog drains a batch per cycle without long-lived transactions.
	DefaultPromotionFinalizationBatchSize = 100
)

// PromotionFinalizationWorker triggers AUTOMATIC finalization at planned
// finish (Owner business truth: planned-finish completion finalizes the
// contract and releases unused allocation to Kredit Promosi (with the direct
// remainder moved to PROMOTION_REFUND_PENDING) —
// the seller must never have to finalize manually just to recover funds).
//
// AUTHORITY: this worker is an ORCHESTRATION TRIGGER ONLY. It contains NO
// finalization logic, NO ledger writes and NO release logic of its own — it
// only observes which contracts are due and delegates each one to the single
// canonical PromotionContractService.FinalizeBySystem boundary (which shares
// the exact same finalization core as the seller stop path).
//
// CONCURRENCY: the contract row lock (FOR UPDATE) inside the canonical
// boundary serializes concurrent triggers. If two workers/processes observe
// the same contract, exactly one finalizes it; the second observes the
// finalized status and is a no-op. The ledger release idempotency key
// (promotion_allocation_release_<contract_id>) guarantees the remaining
// allocation is released EXACTLY ONCE regardless of process count.
type PromotionFinalizationWorker struct {
	finalizer ContractFinalizer
	logger    *zap.Logger
	interval  time.Duration
	batchSize int

	// frozenCheck reports the cutover freeze flag. When set and frozen, runOnce
	// skips the cycle (the per-contract boundaries also guard independently).
	// Wired by serverboot to the canonical freeze authority; nil means always run.
	frozenCheck func(ctx context.Context) (bool, error)

	mu          sync.RWMutex
	running     bool
	shutdownCtx context.Context
	cancelFn    context.CancelFunc
	wg          sync.WaitGroup
}

// ContractFinalizer is the orchestration surface the worker consumes. It is
// implemented by the canonical PromotionContractService: FinalizeDueContracts
// handles planned-finish/funding-deadline contracts, and
// FinalizeContractsWithoutOperableTargets handles active contracts whose
// targets are all permanently inoperable. Both delegate to the single
// canonical finalization boundary.
type ContractFinalizer interface {
	FinalizeDueContracts(ctx context.Context, limit int) (int, error)
	FinalizeContractsWithoutOperableTargets(ctx context.Context, limit int) (int, error)
}

// compile-time proof the canonical service satisfies the orchestration surface.
var _ ContractFinalizer = (*contractApp.PromotionContractService)(nil)

// NewPromotionFinalizationWorker wires the planned-finish finalization worker.
func NewPromotionFinalizationWorker(
	finalizer ContractFinalizer,
	logger *zap.Logger,
) *PromotionFinalizationWorker {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &PromotionFinalizationWorker{
		finalizer: finalizer,
		logger:    logger,
		interval:  DefaultPromotionFinalizationInterval,
		batchSize: DefaultPromotionFinalizationBatchSize,
	}
}

// Start begins the finalization loop.
func (w *PromotionFinalizationWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running {
		return
	}
	w.running = true
	w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())
	w.wg.Add(1)
	go w.loop()
}

// Stop gracefully stops the loop.
func (w *PromotionFinalizationWorker) Stop() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	w.running = false
	w.cancelFn()
	w.mu.Unlock()
	w.wg.Wait()
}

// IsRunning reports whether the finalization loop is active.
func (w *PromotionFinalizationWorker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

func (w *PromotionFinalizationWorker) loop() {
	defer w.wg.Done()
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-w.shutdownCtx.Done():
			return
		case <-ticker.C:
			w.runOnce()
		}
	}
}

// SetFrozenCheck wires the cutover freeze authority. When the check reports
// frozen, runOnce skips the cycle without touching any contract.
func (w *PromotionFinalizationWorker) SetFrozenCheck(fn func(ctx context.Context) (bool, error)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.frozenCheck = fn
}

func (w *PromotionFinalizationWorker) runOnce() {
	ctx, cancel := context.WithTimeout(w.shutdownCtx, w.interval)
	defer cancel()

	w.mu.RLock()
	frozenCheck := w.frozenCheck
	w.mu.RUnlock()
	if frozenCheck != nil {
		frozen, err := frozenCheck(ctx)
		if err != nil {
			w.logger.Error("promotion_freeze_check_failed", zap.Error(err))
			return
		}
		if frozen {
			w.logger.Info("promotion_finalization_skipped_cutover_freeze")
			return
		}
	}

	total := 0

	finalized, err := w.finalizer.FinalizeDueContracts(ctx, w.batchSize)
	if err != nil {
		w.logger.Error("promotion_planned_finish_cycle_failed", zap.Error(err))
	} else {
		total += finalized
	}

	// Safety net: an active contract that lost every deliverable target must
	// finalize without waiting for planned_finish. Permanent target loss only;
	// temporary conditions never finalize.
	operabilityFinalized, err := w.finalizer.FinalizeContractsWithoutOperableTargets(ctx, w.batchSize)
	if err != nil {
		w.logger.Error("promotion_no_operable_target_cycle_failed", zap.Error(err))
	} else {
		total += operabilityFinalized
	}

	if total > 0 {
		w.logger.Info("promotion_planned_finish_cycle_completed",
			zap.Int("finalized_count", total),
		)
	}
}
