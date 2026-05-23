package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/AI-Joe/coo/internal/domain"
)

type AlertRepository struct{ db *sql.DB }

func NewAlertRepository(db *sql.DB) *AlertRepository { return &AlertRepository{db: db} }

func (r *AlertRepository) Create(ctx context.Context, alert *domain.Alert) error {
	if alert.Status == "" {
		alert.Status = "pending"
	}
	return scanAlert(r.db.QueryRowContext(ctx, `
		INSERT INTO alerts (infant_id, rule_type, severity, copy, status, suppression_key, suppressed_until)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, infant_id, rule_type, severity, copy, status, suppression_key, suppressed_until, created_at, updated_at`, stringValue(alert.InfantID), alert.RuleType, alert.Severity, alert.Copy, alert.Status, stringValue(alert.SuppressionKey), timeValue(alert.SuppressedUntil)), alert)
}

func (r *AlertRepository) GetByID(ctx context.Context, id string) (*domain.Alert, error) {
	alert := new(domain.Alert)
	err := scanAlert(r.db.QueryRowContext(ctx, `SELECT id, infant_id, rule_type, severity, copy, status, suppression_key, suppressed_until, created_at, updated_at FROM alerts WHERE id = $1`, id), alert)
	if err != nil {
		return nil, err
	}
	return alert, nil
}

func (r *AlertRepository) List(ctx context.Context) ([]*domain.Alert, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, infant_id, rule_type, severity, copy, status, suppression_key, suppressed_until, created_at, updated_at FROM alerts ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var alerts []*domain.Alert
	for rows.Next() {
		alert := new(domain.Alert)
		if err := scanAlert(rows, alert); err != nil {
			return nil, err
		}
		alerts = append(alerts, alert)
	}
	return alerts, rows.Err()
}

func (r *AlertRepository) Update(ctx context.Context, alert *domain.Alert) error {
	if alert.Status == "" {
		alert.Status = "pending"
	}
	return scanAlert(r.db.QueryRowContext(ctx, `
		UPDATE alerts
		SET infant_id = $2, rule_type = $3, severity = $4, copy = $5, status = $6, suppression_key = $7, suppressed_until = $8, updated_at = NOW()
		WHERE id = $1
		RETURNING id, infant_id, rule_type, severity, copy, status, suppression_key, suppressed_until, created_at, updated_at`, alert.ID, stringValue(alert.InfantID), alert.RuleType, alert.Severity, alert.Copy, alert.Status, stringValue(alert.SuppressionKey), timeValue(alert.SuppressedUntil)), alert)
}

func (r *AlertRepository) Acknowledge(ctx context.Context, id string) error {
	return r.setStatus(ctx, id, "acknowledged")
}

func (r *AlertRepository) Reject(ctx context.Context, id string) error {
	return r.setStatus(ctx, id, "rejected")
}

func (r *AlertRepository) Snooze(ctx context.Context, id string, suppressedUntil time.Time) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE alerts
		SET suppressed_until = $2, updated_at = NOW()
		WHERE id = $1`, id, suppressedUntil.UTC())
	if err != nil {
		return err
	}
	return requireRowsAffected(result)
}

func (r *AlertRepository) setStatus(ctx context.Context, id string, status string) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE alerts
		SET status = $2, updated_at = NOW()
		WHERE id = $1`, id, status)
	if err != nil {
		return err
	}
	return requireRowsAffected(result)
}

func requireRowsAffected(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *AlertRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM alerts WHERE id = $1", id)
	return err
}

func scanAlert(row scanner, alert *domain.Alert) error {
	var infantID, suppressionKey sql.NullString
	var suppressedUntil sql.NullTime
	if err := row.Scan(&alert.ID, &infantID, &alert.RuleType, &alert.Severity, &alert.Copy, &alert.Status, &suppressionKey, &suppressedUntil, &alert.CreatedAt, &alert.UpdatedAt); err != nil {
		return err
	}
	alert.InfantID = stringPtr(infantID)
	alert.SuppressionKey = stringPtr(suppressionKey)
	alert.SuppressedUntil = timePtr(suppressedUntil)
	alert.CreatedAt = alert.CreatedAt.UTC()
	alert.UpdatedAt = alert.UpdatedAt.UTC()
	return nil
}
