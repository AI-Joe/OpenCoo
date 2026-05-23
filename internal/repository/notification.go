package repository

import (
	"context"
	"database/sql"

	"github.com/AI-Joe/coo/internal/domain"
)

type NotificationRepository struct{ db *sql.DB }

func NewNotificationRepository(db *sql.DB) *NotificationRepository {
	return &NotificationRepository{db: db}
}

func (r *NotificationRepository) Create(ctx context.Context, notification *domain.Notification) error {
	return scanNotification(r.db.QueryRowContext(ctx, `
		INSERT INTO notifications (alert_id, outbox_event_id, status, delivered_at, failed_at, retry_count)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, alert_id, outbox_event_id, status, delivered_at, failed_at, retry_count, created_at, updated_at`, stringValue(notification.AlertID), stringValue(notification.OutboxEventID), notification.Status, timeValue(notification.DeliveredAt), timeValue(notification.FailedAt), notification.RetryCount), notification)
}

func (r *NotificationRepository) GetByID(ctx context.Context, id string) (*domain.Notification, error) {
	notification := new(domain.Notification)
	err := scanNotification(r.db.QueryRowContext(ctx, `SELECT id, alert_id, outbox_event_id, status, delivered_at, failed_at, retry_count, created_at, updated_at FROM notifications WHERE id = $1`, id), notification)
	if err != nil {
		return nil, err
	}
	return notification, nil
}

func (r *NotificationRepository) List(ctx context.Context) ([]*domain.Notification, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, alert_id, outbox_event_id, status, delivered_at, failed_at, retry_count, created_at, updated_at FROM notifications ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var notifications []*domain.Notification
	for rows.Next() {
		notification := new(domain.Notification)
		if err := scanNotification(rows, notification); err != nil {
			return nil, err
		}
		notifications = append(notifications, notification)
	}
	return notifications, rows.Err()
}

func (r *NotificationRepository) Update(ctx context.Context, notification *domain.Notification) error {
	return scanNotification(r.db.QueryRowContext(ctx, `
		UPDATE notifications
		SET alert_id = $2, outbox_event_id = $3, status = $4, delivered_at = $5, failed_at = $6, retry_count = $7, updated_at = NOW()
		WHERE id = $1
		RETURNING id, alert_id, outbox_event_id, status, delivered_at, failed_at, retry_count, created_at, updated_at`, notification.ID, stringValue(notification.AlertID), stringValue(notification.OutboxEventID), notification.Status, timeValue(notification.DeliveredAt), timeValue(notification.FailedAt), notification.RetryCount), notification)
}

func (r *NotificationRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM notifications WHERE id = $1", id)
	return err
}

func scanNotification(row scanner, notification *domain.Notification) error {
	var alertID, outboxEventID sql.NullString
	var deliveredAt, failedAt sql.NullTime
	if err := row.Scan(&notification.ID, &alertID, &outboxEventID, &notification.Status, &deliveredAt, &failedAt, &notification.RetryCount, &notification.CreatedAt, &notification.UpdatedAt); err != nil {
		return err
	}
	notification.AlertID = stringPtr(alertID)
	notification.OutboxEventID = stringPtr(outboxEventID)
	notification.DeliveredAt = timePtr(deliveredAt)
	notification.FailedAt = timePtr(failedAt)
	notification.CreatedAt = notification.CreatedAt.UTC()
	notification.UpdatedAt = notification.UpdatedAt.UTC()
	return nil
}
