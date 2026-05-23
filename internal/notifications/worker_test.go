package notifications

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/AI-Joe/coo/internal/domain"
)

type FakeHermesClient struct {
	Messages []Message

	mu       sync.Mutex
	failures int
	err      error
}

func (f *FakeHermesClient) SendMessage(ctx context.Context, message Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failures > 0 {
		f.failures--
		if f.err != nil {
			return f.err
		}
		return ErrHermesUnavailable
	}
	f.Messages = append(f.Messages, message)
	return nil
}

func (f *FakeHermesClient) sentCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.Messages)
}

func (f *FakeHermesClient) message(index int) Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Messages[index]
}

type fakeOutboxRepository struct {
	mu     sync.Mutex
	events map[string]*domain.OutboxEvent
}

func newFakeOutboxRepository(events ...*domain.OutboxEvent) *fakeOutboxRepository {
	repo := &fakeOutboxRepository{events: make(map[string]*domain.OutboxEvent)}
	for _, event := range events {
		repo.events[event.ID] = cloneEvent(event)
	}
	return repo
}

func (r *fakeOutboxRepository) ClaimPending(ctx context.Context, limit int) ([]*domain.OutboxEvent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	pending := make([]*domain.OutboxEvent, 0, limit)
	for _, event := range r.events {
		if len(pending) == limit {
			break
		}
		if event.Status != "pending" {
			continue
		}
		if event.NextRetryAt != nil && event.NextRetryAt.After(now) {
			continue
		}
		event.Status = "processing"
		pending = append(pending, cloneEvent(event))
	}
	return pending, nil
}

func (r *fakeOutboxRepository) MarkDelivered(ctx context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	event := r.events[id]
	now := time.Now().UTC()
	event.Status = "delivered"
	event.DeliveredAt = &now
	event.FailedAt = nil
	return nil
}

func (r *fakeOutboxRepository) MarkFailed(ctx context.Context, id string, errorMsg string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	event := r.events[id]
	now := time.Now().UTC()
	event.Status = "failed"
	event.FailedAt = &now
	return nil
}

func (r *fakeOutboxRepository) ScheduleRetry(ctx context.Context, id string, nextRetry time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	event := r.events[id]
	event.Status = "pending"
	event.RetryCount++
	next := nextRetry.UTC()
	event.NextRetryAt = &next
	return nil
}

func (r *fakeOutboxRepository) event(id string) *domain.OutboxEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return cloneEvent(r.events[id])
}

func TestWorkerDeliversPendingEvent(t *testing.T) {
	event := alertEvent("event-1", 0, nil)
	repo := newFakeOutboxRepository(event)
	hermes := &FakeHermesClient{}
	worker := NewWorker(repo, hermes)
	worker.interval = time.Hour

	worker.Start(context.Background())
	waitFor(t, func() bool { return hermes.sentCount() == 1 })
	worker.Stop()

	message := hermes.message(0)
	if message.Recipient != "caregiver-1" {
		t.Fatalf("recipient = %q, want caregiver-1", message.Recipient)
	}
	if message.Body != "Alert: Please review the check-in. Review: review-token-1" {
		t.Fatalf("body = %q", message.Body)
	}
	if got := repo.event(event.ID).Status; got != "delivered" {
		t.Fatalf("status = %q, want delivered", got)
	}
}

func TestWorkerRetriesOnFailure(t *testing.T) {
	event := reminderEvent("event-1", 0, nil)
	repo := newFakeOutboxRepository(event)
	hermes := &FakeHermesClient{failures: 1, err: errors.New("temporary hermes failure")}
	worker := NewWorker(repo, hermes)
	worker.interval = time.Hour

	worker.Start(context.Background())
	waitFor(t, func() bool { return repo.event(event.ID).RetryCount == 1 })
	worker.Stop()

	got := repo.event(event.ID)
	if got.Status != "pending" {
		t.Fatalf("status = %q, want pending", got.Status)
	}
	if got.NextRetryAt == nil {
		t.Fatal("NextRetryAt is nil")
	}
	delay := time.Until(*got.NextRetryAt)
	if delay < 50*time.Second || delay > 70*time.Second {
		t.Fatalf("retry delay = %s, want about 1m", delay)
	}
}

func TestWorkerDedupesDeliveredEvents(t *testing.T) {
	event := alertEvent("event-1", 0, nil)
	repo := newFakeOutboxRepository(event)
	hermes := &FakeHermesClient{}
	worker := NewWorker(repo, hermes)
	worker.interval = time.Hour

	worker.Start(context.Background())
	waitFor(t, func() bool { return repo.event(event.ID).Status == "delivered" })
	worker.Stop()

	worker.poll(context.Background())
	if got := hermes.sentCount(); got != 1 {
		t.Fatalf("sent count = %d, want 1", got)
	}
}

func TestWorkerRespectsMaxRetries(t *testing.T) {
	event := alertEvent("event-1", 4, nil)
	repo := newFakeOutboxRepository(event)
	hermes := &FakeHermesClient{failures: 1}
	worker := NewWorker(repo, hermes)
	worker.interval = time.Hour
	worker.maxRetries = 5

	worker.Start(context.Background())
	waitFor(t, func() bool { return repo.event(event.ID).Status == "failed" })
	worker.Stop()

	got := repo.event(event.ID)
	if got.RetryCount != 4 {
		t.Fatalf("retry count = %d, want unchanged 4", got.RetryCount)
	}
	if got.FailedAt == nil {
		t.Fatal("FailedAt is nil")
	}
}

func TestWorkerStopsGracefully(t *testing.T) {
	repo := newFakeOutboxRepository()
	hermes := &FakeHermesClient{}
	worker := NewWorker(repo, hermes)
	worker.interval = 10 * time.Millisecond

	worker.Start(context.Background())
	worker.Stop()
}

func alertEvent(id string, retryCount int, nextRetryAt *time.Time) *domain.OutboxEvent {
	return &domain.OutboxEvent{
		ID:          id,
		EventType:   EventTypeAlert,
		Status:      "pending",
		RetryCount:  retryCount,
		NextRetryAt: nextRetryAt,
		Payload:     []byte(`{"recipient":"caregiver-1","copy":"Please review the check-in","review_url":"review-token-1"}`),
	}
}

func reminderEvent(id string, retryCount int, nextRetryAt *time.Time) *domain.OutboxEvent {
	return &domain.OutboxEvent{
		ID:          id,
		EventType:   EventTypeReminder,
		Status:      "pending",
		RetryCount:  retryCount,
		NextRetryAt: nextRetryAt,
		Payload:     []byte(`{"recipient":"caregiver-1","reminder_type":"nap","due_time":"2026-05-22T15:00:00Z"}`),
	}
}

func cloneEvent(event *domain.OutboxEvent) *domain.OutboxEvent {
	clone := *event
	clone.Payload = append([]byte(nil), event.Payload...)
	if event.NextRetryAt != nil {
		next := *event.NextRetryAt
		clone.NextRetryAt = &next
	}
	if event.DeliveredAt != nil {
		delivered := *event.DeliveredAt
		clone.DeliveredAt = &delivered
	}
	if event.FailedAt != nil {
		failed := *event.FailedAt
		clone.FailedAt = &failed
	}
	return &clone
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("condition was not met before deadline")
}
