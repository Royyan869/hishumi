package worker

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// PromotionQualificationRecoveryWorker invokes
// ProcessDueQualificationProcesses to retry durable Qualified Impression
// charge processes that remain pending after a Finance failure or process
// restart. Every retry executes Finance's idempotent local command using the
// Qualified Impression id, so a committed charge is never duplicated.
type PromotionQualificationRecoveryWorker struct {
	process  func(ctx context.Context, limit int) (int, int, error)
	interval time.Duration
	log      *zap.Logger
	stopCh   chan struct{}
	running  bool
}

func (w *PromotionQualificationRecoveryWorker) IsRunning() bool { return w.running }

func NewPromotionQualificationRecoveryWorker(
	process func(ctx context.Context, limit int) (int, int, error),
	interval time.Duration,
	log *zap.Logger,
) *PromotionQualificationRecoveryWorker {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if log == nil {
		log = zap.NewNop()
	}
	return &PromotionQualificationRecoveryWorker{
		process:  process,
		interval: interval,
		log:      log,
		stopCh:   make(chan struct{}),
	}
}

func (w *PromotionQualificationRecoveryWorker) Start() {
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
					w.log.Warn("promotion qualification recovery scan failed", zap.Error(err))
				} else if failed > 0 {
					w.log.Warn("promotion qualification recovery had failures", zap.Int("failed", failed))
				}
			}
		}
	}()
}

func (w *PromotionQualificationRecoveryWorker) Stop() {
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
