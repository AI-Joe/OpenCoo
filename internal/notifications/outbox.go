package notifications

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/AI-Joe/coo/internal/domain"
	"github.com/AI-Joe/coo/internal/logging"
)

type OutboxRepository struct{ db *sql.DB }

func NewOutboxRepository(db *sql.DB) *OutboxRepository { return &OutboxRepository{db: db} }

func (r *OutboxRepository) Create(ctx context.Context, event *domain.OutboxEvent) error {
	return scanOutboxEvent(r.db.QueryRowContext(ctx, `
		INSERT INTO outbox_events (event_type, payload, status, retry_count, next_retry_at, delivered_at, failed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, event_type, payload, status, retry_count, next_retry_at, delivered_at, failed_at, created_at, updated_at`, event.EventType, payloadValue(event.Payload), event.Status, event.RetryCount, timeValue(event.NextRetryAt), timeValue(event.DeliveredAt), timeValue(event.FailedAt)), event)
}

func (r *OutboxRepository) ClaimPending(ctx context.Context, limit int) ([]*domain.OutboxEvent, error) {
	if limit <= 0 {
		return nil, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `
		SELECT id, event_type, payload, status, retry_count, next_retry_at, delivered_at, failed_at, created_at, updated_at
		FROM outbox_events
		WHERE status = 'pending' AND (next_retry_at IS NULL OR next_retry_at <= NOW())
		ORDER BY created_at, id
		LIMIT $1
		FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}

	events := make([]*domain.OutboxEvent, 0, limit)
	for rows.Next() {
		event := new(domain.OutboxEvent)
		if err := scanOutboxEvent(rows, event); err != nil {
			rows.Close()
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	for _, event := range events {
		result, err := tx.ExecContext(ctx, `
			UPDATE outbox_events
			SET status = 'processing', updated_at = NOW()
			WHERE id = $1`, event.ID)
		if err != nil {
			return nil, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return nil, err
		}
		if count == 0 {
			return nil, fmt.Errorf("claim pending: no rows affected")
		}
		event.Status = "processing"
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return events, nil
}

func (r *OutboxRepository) MarkDelivered(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE outbox_events
		SET status = 'delivered', delivered_at = NOW(), failed_at = NULL, error_message = NULL, updated_at = NOW()
		WHERE id = $1`, id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("mark delivered: no rows affected")
	}
	return nil
}

func (r *OutboxRepository) MarkFailed(ctx context.Context, id string, errorMsg string) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE outbox_events
		SET status = 'failed', failed_at = NOW(), error_message = $2, updated_at = NOW()
		WHERE id = $1`, id, redactedErrorMessage(errorMsg))
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("mark failed: no rows affected")
	}
	return nil
}

func (r *OutboxRepository) ScheduleRetry(ctx context.Context, id string, nextRetry time.Time) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE outbox_events
		SET status = 'pending', retry_count = retry_count + 1, next_retry_at = $2, updated_at = NOW()
		WHERE id = $1`, id, nextRetry.UTC())
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("schedule retry: no rows affected")
	}
	return nil
}

func redactedErrorMessage(errorMsg string) string {
	redacted, ok := logging.Redact("error", errorMsg).(string)
	if !ok {
		return ""
	}
	return redacted
}

func payloadValue(payload []byte) any {
	if payload == nil {
		return nil
	}
	return string(payload)
}

func timeValue(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.UTC()
}

func timePtr(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	converted := value.Time.UTC()
	return &converted
}

type scanner interface {
	Scan(dest ...any) error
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
