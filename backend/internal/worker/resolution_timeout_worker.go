package worker

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"
)

// ResolutionTimeoutService is the canonical 24h seller-response enforcement.
type ResolutionTimeoutService interface {
	EscalateTimeoutCases(ctx context.Context, limit int) (int, error)
}

// ResolutionTimeoutWorker moves expired seller windows to admin review.
type ResolutionTimeoutWorker struct {
	service  ResolutionTimeoutService
	log      *zap.Logger
	interval time.Duration
	batch    int
	stop     chan struct{}
	done     chan struct{}
	mu       sync.Mutex
	running  bool
}

func NewResolutionTimeoutWorker(service ResolutionTimeoutService, log *zap.Logger) *ResolutionTimeoutWorker {
	if log == nil {
		log = zap.NewNop()
	}
	return &ResolutionTimeoutWorker{
		service: service, log: log,
		interval: time.Minute, batch: 50,
		stop: make(chan struct{}), done: make(chan struct{}),
	}
}

func (w *ResolutionTimeoutWorker) Start() {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.stop = make(chan struct{})
	w.done = make(chan struct{})
	w.mu.Unlock()
	go w.run()
}

func (w *ResolutionTimeoutWorker) Stop() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	close(w.stop)
	w.running = false
	w.mu.Unlock()
	select {
	case <-w.done:
	case <-time.After(10 * time.Second):
		w.log.Warn("resolution timeout worker shutdown timeout")
	}
}

func (w *ResolutionTimeoutWorker) IsRunning() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.running
}

func (w *ResolutionTimeoutWorker) run() {
	defer close(w.done)
	t := time.NewTicker(w.interval)
	defer t.Stop()
	w.tick()
	for {
		select {
		case <-w.stop:
			return
		case <-t.C:
			w.tick()
		}
	}
}

func (w *ResolutionTimeoutWorker) tick() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	n, err := w.service.EscalateTimeoutCases(ctx, w.batch)
	if err != nil {
		w.log.Error("resolution timeout sweep failed", zap.Error(err))
		return
	}
	if n > 0 {
		w.log.Info("resolution cases escalated after seller timeout", zap.Int("count", n))
	}
}
