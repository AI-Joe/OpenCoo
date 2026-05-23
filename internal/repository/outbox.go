package repository

import (
	"context"
	"database/sql"

	"github.com/AI-Joe/coo/internal/domain"
)

type OutboxRepository struct{ db *sql.DB }

func NewOutboxRepository(db *sql.DB) *OutboxRepository { return &OutboxRepository{db: db} }

func (r *OutboxRepository) Create(ctx context.Context, event *domain.OutboxEvent) error {
	return scanOutboxEvent(r.db.QueryRowContext(ctx, `
		INSERT INTO outbox_events (event_type, payload, status, retry_count, next_retry_at, delivered_at, failed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, event_type, payload, status, retry_count, next_retry_at, delivered_at, failed_at, created_at, updated_at`, event.EventType, payloadValue(event.Payload), event.Status, event.RetryCount, timeValue(event.NextRetryAt), timeValue(event.DeliveredAt), timeValue(event.FailedAt)), event)
}

func (r *OutboxRepository) GetByID(ctx context.Context, id string) (*domain.OutboxEvent, error) {
	event := new(domain.OutboxEvent)
	err := scanOutboxEvent(r.db.QueryRowContext(ctx, `SELECT id, event_type, payload, status, retry_count, next_retry_at, delivered_at, failed_at, created_at, updated_at FROM outbox_events WHERE id = $1`, id), event)
	if err != nil {
		return nil, err
	}
	return event, nil
}

func (r *OutboxRepository) List(ctx context.Context) ([]*domain.OutboxEvent, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, event_type, payload, status, retry_count, next_retry_at, delivered_at, failed_at, created_at, updated_at FROM outbox_events ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []*domain.OutboxEvent
	for rows.Next() {
		event := new(domain.OutboxEvent)
		if err := scanOutboxEvent(rows, event); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (r *OutboxRepository) Update(ctx context.Context, event *domain.OutboxEvent) error {
	return scanOutboxEvent(r.db.QueryRowContext(ctx, `
		UPDATE outbox_events
		SET event_type = $2, payload = $3, status = $4, retry_count = $5, next_retry_at = $6, delivered_at = $7, failed_at = $8, updated_at = NOW()
		WHERE id = $1
		RETURNING id, event_type, payload, status, retry_count, next_retry_at, delivered_at, failed_at, created_at, updated_at`, event.ID, event.EventType, payloadValue(event.Payload), event.Status, event.RetryCount, timeValue(event.NextRetryAt), timeValue(event.DeliveredAt), timeValue(event.FailedAt)), event)
}

func (r *OutboxRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM outbox_events WHERE id = $1", id)
	return err
}

func payloadValue(payload []byte) any {
	if payload == nil {
		return nil
	}
	return string(payload)
}

func scanOutboxEvent(row scanner, event *domain.OutboxEvent) error {
	var payload []byte
	var nextRetryAt, deliveredAt, failedAt sql.NullTime
	if err := row.Scan(&event.ID, &event.EventType, &payload, &event.Status, &event.RetryCount, &nextRetryAt, &deliveredAt, &failedAt, &event.CreatedAt, &event.UpdatedAt); err != nil {
		return err
	}
	event.Payload = append([]byte(nil), payload...)
	event.NextRetryAt = timePtr(nextRetryAt)
	event.DeliveredAt = timePtr(deliveredAt)
	event.FailedAt = timePtr(failedAt)
	event.CreatedAt = event.CreatedAt.UTC()
	event.UpdatedAt = event.UpdatedAt.UTC()
	return nil
}
