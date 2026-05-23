package repository

import (
	"context"
	"database/sql"

	"github.com/AI-Joe/coo/internal/domain"
)

type CaregiverRepository struct {
	db *sql.DB
}

func NewCaregiverRepository(db *sql.DB) *CaregiverRepository {
	return &CaregiverRepository{db: db}
}

func (r *CaregiverRepository) Create(ctx context.Context, caregiver *domain.Caregiver) error {
	return scanCaregiver(r.db.QueryRowContext(ctx, `
		INSERT INTO caregivers (handle_hash, label)
		VALUES ($1, $2)
		RETURNING id, handle_hash, label, created_at, updated_at`, caregiver.HandleHash, stringValue(caregiver.Label)), caregiver)
}

func (r *CaregiverRepository) GetByID(ctx context.Context, id string) (*domain.Caregiver, error) {
	caregiver := new(domain.Caregiver)
	err := scanCaregiver(r.db.QueryRowContext(ctx, `
		SELECT id, handle_hash, label, created_at, updated_at
		FROM caregivers
		WHERE id = $1`, id), caregiver)
	if err != nil {
		return nil, err
	}
	return caregiver, nil
}

func (r *CaregiverRepository) List(ctx context.Context) ([]*domain.Caregiver, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, handle_hash, label, created_at, updated_at
		FROM caregivers
		ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var caregivers []*domain.Caregiver
	for rows.Next() {
		caregiver := new(domain.Caregiver)
		if err := scanCaregiver(rows, caregiver); err != nil {
			return nil, err
		}
		caregivers = append(caregivers, caregiver)
	}
	return caregivers, rows.Err()
}

func (r *CaregiverRepository) Update(ctx context.Context, caregiver *domain.Caregiver) error {
	return scanCaregiver(r.db.QueryRowContext(ctx, `
		UPDATE caregivers
		SET handle_hash = $2, label = $3, updated_at = NOW()
		WHERE id = $1
		RETURNING id, handle_hash, label, created_at, updated_at`, caregiver.ID, caregiver.HandleHash, stringValue(caregiver.Label)), caregiver)
}

func (r *CaregiverRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM caregivers WHERE id = $1", id)
	return err
}

func scanCaregiver(row scanner, caregiver *domain.Caregiver) error {
	var label sql.NullString
	if err := row.Scan(&caregiver.ID, &caregiver.HandleHash, &label, &caregiver.CreatedAt, &caregiver.UpdatedAt); err != nil {
		return err
	}
	caregiver.Label = stringPtr(label)
	caregiver.CreatedAt = caregiver.CreatedAt.UTC()
	caregiver.UpdatedAt = caregiver.UpdatedAt.UTC()
	return nil
}
