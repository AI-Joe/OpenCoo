package repository

import (
	"context"
	"database/sql"

	"github.com/AI-Joe/coo/internal/domain"
)

type ReminderRepository struct{ db *sql.DB }

func NewReminderRepository(db *sql.DB) *ReminderRepository { return &ReminderRepository{db: db} }

func (r *ReminderRepository) Create(ctx context.Context, reminder *domain.Reminder) error {
	return scanReminder(r.db.QueryRowContext(ctx, `
		INSERT INTO reminders (infant_id, caregiver_id, reminder_type, due_at, status, snoozed_until)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, infant_id, caregiver_id, reminder_type, due_at, status, snoozed_until, created_at, updated_at`, stringValue(reminder.InfantID), stringValue(reminder.CaregiverID), reminder.ReminderType, reminder.DueAt.UTC(), reminder.Status, timeValue(reminder.SnoozedUntil)), reminder)
}

func (r *ReminderRepository) GetByID(ctx context.Context, id string) (*domain.Reminder, error) {
	reminder := new(domain.Reminder)
	err := scanReminder(r.db.QueryRowContext(ctx, `SELECT id, infant_id, caregiver_id, reminder_type, due_at, status, snoozed_until, created_at, updated_at FROM reminders WHERE id = $1`, id), reminder)
	if err != nil {
		return nil, err
	}
	return reminder, nil
}

func (r *ReminderRepository) List(ctx context.Context) ([]*domain.Reminder, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, infant_id, caregiver_id, reminder_type, due_at, status, snoozed_until, created_at, updated_at FROM reminders ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var reminders []*domain.Reminder
	for rows.Next() {
		reminder := new(domain.Reminder)
		if err := scanReminder(rows, reminder); err != nil {
			return nil, err
		}
		reminders = append(reminders, reminder)
	}
	return reminders, rows.Err()
}

func (r *ReminderRepository) Update(ctx context.Context, reminder *domain.Reminder) error {
	return scanReminder(r.db.QueryRowContext(ctx, `
		UPDATE reminders
		SET infant_id = $2, caregiver_id = $3, reminder_type = $4, due_at = $5, status = $6, snoozed_until = $7, updated_at = NOW()
		WHERE id = $1
		RETURNING id, infant_id, caregiver_id, reminder_type, due_at, status, snoozed_until, created_at, updated_at`, reminder.ID, stringValue(reminder.InfantID), stringValue(reminder.CaregiverID), reminder.ReminderType, reminder.DueAt.UTC(), reminder.Status, timeValue(reminder.SnoozedUntil)), reminder)
}

func (r *ReminderRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM reminders WHERE id = $1", id)
	return err
}

func scanReminder(row scanner, reminder *domain.Reminder) error {
	var infantID, caregiverID sql.NullString
	var snoozedUntil sql.NullTime
	if err := row.Scan(&reminder.ID, &infantID, &caregiverID, &reminder.ReminderType, &reminder.DueAt, &reminder.Status, &snoozedUntil, &reminder.CreatedAt, &reminder.UpdatedAt); err != nil {
		return err
	}
	reminder.InfantID = stringPtr(infantID)
	reminder.CaregiverID = stringPtr(caregiverID)
	reminder.DueAt = reminder.DueAt.UTC()
	reminder.SnoozedUntil = timePtr(snoozedUntil)
	reminder.CreatedAt = reminder.CreatedAt.UTC()
	reminder.UpdatedAt = reminder.UpdatedAt.UTC()
	return nil
}
