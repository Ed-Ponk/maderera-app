package worker

import (
	"context"
	"sync"
	"time"

	"maderera/backend/internal/notifications/usecases"
)

type OutboxWorker struct {
	uc       *usecases.ProcessOutboxUseCase
	interval time.Duration
	stopCh   chan struct{}
	wg       sync.WaitGroup
	mu       sync.Mutex
	running  bool
}

func NewOutboxWorker(uc *usecases.ProcessOutboxUseCase, interval time.Duration) *OutboxWorker {
	if interval <= 0 {
		interval = 1 * time.Second
	}
	return &OutboxWorker{
		uc:       uc,
		interval: interval,
		stopCh:   make(chan struct{}),
	}
}

func (w *OutboxWorker) Start(ctx context.Context) {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.stopCh = make(chan struct{})
	w.mu.Unlock()

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-w.stopCh:
				return
			case <-ticker.C:
				_, _ = w.uc.Execute(ctx, 50)
			}
		}
	}()
}

func (w *OutboxWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.running {
		return
	}
	close(w.stopCh)
	w.wg.Wait()
	w.running = false
}

func (w *OutboxWorker) TriggerOnce(ctx context.Context) (int, error) {
	return w.uc.Execute(ctx, 50)
}
