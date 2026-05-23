package notifications

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/AI-Joe/coo/internal/domain"
)

const (
	DefaultInterval   = 5 * time.Second
	DefaultMaxRetries = 5
	defaultBatchSize  = 10
	maxBackoff        = 15 * time.Minute
)

type Message struct {
	Recipient string
	Body      string
}

type HermesClient interface {
	SendMessage(ctx context.Context, message Message) error
}

type outboxRepository interface {
	ClaimPending(ctx context.Context, limit int) ([]*domain.OutboxEvent, error)
	MarkDelivered(ctx context.Context, id string) error
	MarkFailed(ctx context.Context, id string, errorMsg string) error
	ScheduleRetry(ctx context.Context, id string, nextRetry time.Time) error
}

type Worker struct {
	outboxRepo   outboxRepository
	hermesClient HermesClient
	interval     time.Duration
	maxRetries   int

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func NewWorker(outboxRepo outboxRepository, hermesClient HermesClient) *Worker {
	return &Worker{
		outboxRepo:   outboxRepo,
		hermesClient: hermesClient,
		interval:     DefaultInterval,
		maxRetries:   DefaultMaxRetries,
	}
}

func (w *Worker) Start(ctx context.Context) {
	w.mu.Lock()
	if w.done != nil {
		w.mu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	w.cancel = cancel
	w.done = make(chan struct{})
	done := w.done
	interval := w.interval
	if interval <= 0 {
		interval = DefaultInterval
	}
	w.mu.Unlock()

	go func() {
		defer close(done)
		w.poll(runCtx)

		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				w.poll(runCtx)
			}
		}
	}()
}

func (w *Worker) Stop() {
	w.mu.Lock()
	cancel := w.cancel
	done := w.done
	w.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (w *Worker) poll(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	events, err := w.outboxRepo.ClaimPending(ctx, defaultBatchSize)
	if err != nil {
		log.Printf("claim pending outbox events: %v", err)
		return
	}
	for _, event := range events {
		if ctx.Err() != nil {
			return
		}
		w.process(ctx, event)
	}
}

func (w *Worker) process(ctx context.Context, event *domain.OutboxEvent) {
	message, err := RenderMessage(event)
	if err == nil {
		err = w.hermesClient.SendMessage(ctx, message)
	}
	if err == nil {
		if err := w.outboxRepo.MarkDelivered(ctx, event.ID); err != nil {
			log.Printf("mark outbox event delivered %s: %v", event.ID, err)
		}
		return
	}

	if event.RetryCount+1 >= w.effectiveMaxRetries() {
		if markErr := w.outboxRepo.MarkFailed(ctx, event.ID, err.Error()); markErr != nil {
			log.Printf("mark outbox event failed %s: %v", event.ID, markErr)
		}
		return
	}
	if retryErr := w.outboxRepo.ScheduleRetry(ctx, event.ID, time.Now().UTC().Add(backoff(event.RetryCount+1))); retryErr != nil {
		log.Printf("schedule outbox event retry %s: %v", event.ID, retryErr)
	}
}

func (w *Worker) effectiveMaxRetries() int {
	if w.maxRetries <= 0 {
		return DefaultMaxRetries
	}
	return w.maxRetries
}

func backoff(retryCount int) time.Duration {
	if retryCount <= 0 {
		return time.Minute
	}
	delay := time.Minute << (retryCount - 1)
	if delay > maxBackoff {
		return maxBackoff
	}
	return delay
}

var ErrHermesUnavailable = errors.New("hermes unavailable")
