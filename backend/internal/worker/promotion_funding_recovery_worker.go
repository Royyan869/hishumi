package worker

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// PromotionFundingRecoveryWorker resumes durable promotion approval,
// funding-settlement, and finalization processes. Every resumed step is an
// idempotent domain-local command, so the worker is safe to run concurrently
// with request retries and the planned-finish worker.
type PromotionFundingRecoveryWorker struct {
	process  func(ctx context.Context, limit int) (int, int, error)
	interval time.Duration
	log      *zap.Logger
	stopCh   chan struct{}
	running  bool
}

func (w *PromotionFundingRecoveryWorker) IsRunning() bool { return w.running }

func NewPromotionFundingRecoveryWorker(
	process func(ctx context.Context, limit int) (int, int, error),
	interval time.Duration,
	log *zap.Logger,
) *PromotionFundingRecoveryWorker {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if log == nil {
		log = zap.NewNop()
	}
	return &PromotionFundingRecoveryWorker{
		process:  process,
		interval: interval,
		log:      log,
		stopCh:   make(chan struct{}),
	}
}

func (w *PromotionFundingRecoveryWorker) Start() {
	if w.running {
		return
	}
	w.running = true
	go func() {
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()
		for {
			select {
			case <-w.stopCh:
				return
			case <-ticker.C:
				if w.process == nil {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				_, failed, err := w.process(ctx, 50)
				cancel()
				if err != nil {
					w.log.Warn("promotion funding recovery scan failed", zap.Error(err))
				} else if failed > 0 {
					w.log.Warn("promotion funding recovery had failures", zap.Int("failed", failed))
				}
			}
		}
	}()
}

func (w *PromotionFundingRecoveryWorker) Stop() {
	if !w.running {
		return
	}
	w.running = false
	select {
	case <-w.stopCh:
	default:
		close(w.stopCh)
	}
}
