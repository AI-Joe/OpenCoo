package repository

import (
	"context"
	"database/sql"

	"github.com/AI-Joe/coo/internal/domain"
)

type FeedbackRepository struct{ db *sql.DB }

func NewFeedbackRepository(db *sql.DB) *FeedbackRepository { return &FeedbackRepository{db: db} }

func (r *FeedbackRepository) Create(ctx context.Context, feedback *domain.Feedback) error {
	return scanFeedback(r.db.QueryRowContext(ctx, `
		INSERT INTO feedback (alert_id, caregiver_id, command, code, note)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, alert_id, caregiver_id, command, code, note, created_at, updated_at`, stringValue(feedback.AlertID), stringValue(feedback.CaregiverID), stringValue(feedback.Command), stringValue(feedback.Code), stringValue(feedback.Note)), feedback)
}

func (r *FeedbackRepository) GetByID(ctx context.Context, id string) (*domain.Feedback, error) {
	feedback := new(domain.Feedback)
	err := scanFeedback(r.db.QueryRowContext(ctx, `SELECT id, alert_id, caregiver_id, command, code, note, created_at, updated_at FROM feedback WHERE id = $1`, id), feedback)
	if err != nil {
		return nil, err
	}
	return feedback, nil
}

func (r *FeedbackRepository) List(ctx context.Context) ([]*domain.Feedback, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, alert_id, caregiver_id, command, code, note, created_at, updated_at FROM feedback ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var feedbackItems []*domain.Feedback
	for rows.Next() {
		feedback := new(domain.Feedback)
		if err := scanFeedback(rows, feedback); err != nil {
			return nil, err
		}
		feedbackItems = append(feedbackItems, feedback)
	}
	return feedbackItems, rows.Err()
}

func (r *FeedbackRepository) Update(ctx context.Context, feedback *domain.Feedback) error {
	return scanFeedback(r.db.QueryRowContext(ctx, `
		UPDATE feedback
		SET alert_id = $2, caregiver_id = $3, command = $4, code = $5, note = $6, updated_at = NOW()
		WHERE id = $1
		RETURNING id, alert_id, caregiver_id, command, code, note, created_at, updated_at`, feedback.ID, stringValue(feedback.AlertID), stringValue(feedback.CaregiverID), stringValue(feedback.Command), stringValue(feedback.Code), stringValue(feedback.Note)), feedback)
}

func (r *FeedbackRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM feedback WHERE id = $1", id)
	return err
}

func scanFeedback(row scanner, feedback *domain.Feedback) error {
	var alertID, caregiverID, command, code, note sql.NullString
	if err := row.Scan(&feedback.ID, &alertID, &caregiverID, &command, &code, &note, &feedback.CreatedAt, &feedback.UpdatedAt); err != nil {
		return err
	}
	feedback.AlertID = stringPtr(alertID)
	feedback.CaregiverID = stringPtr(caregiverID)
	feedback.Command = stringPtr(command)
	feedback.Code = stringPtr(code)
	feedback.Note = stringPtr(note)
	feedback.CreatedAt = feedback.CreatedAt.UTC()
	feedback.UpdatedAt = feedback.UpdatedAt.UTC()
	return nil
}
