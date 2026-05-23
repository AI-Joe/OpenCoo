package repository

import (
	"context"
	"database/sql"

	"github.com/AI-Joe/coo/internal/domain"
)

type InfantRepository struct {
	db *sql.DB
}

func NewInfantRepository(db *sql.DB) *InfantRepository {
	return &InfantRepository{db: db}
}

func (r *InfantRepository) Create(ctx context.Context, infant *domain.Infant) error {
	return scanInfant(r.db.QueryRowContext(ctx, `
		INSERT INTO infants (name, date_of_birth)
		VALUES ($1, $2)
		RETURNING id, name, date_of_birth, created_at, updated_at`, infant.Name, timeValue(infant.DateOfBirth)), infant)
}

func (r *InfantRepository) GetByID(ctx context.Context, id string) (*domain.Infant, error) {
	infant := new(domain.Infant)
	err := scanInfant(r.db.QueryRowContext(ctx, `
		SELECT id, name, date_of_birth, created_at, updated_at
		FROM infants
		WHERE id = $1`, id), infant)
	if err != nil {
		return nil, err
	}
	return infant, nil
}

func (r *InfantRepository) List(ctx context.Context) ([]*domain.Infant, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, date_of_birth, created_at, updated_at
		FROM infants
		ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var infants []*domain.Infant
	for rows.Next() {
		infant := new(domain.Infant)
		if err := scanInfant(rows, infant); err != nil {
			return nil, err
		}
		infants = append(infants, infant)
	}
	return infants, rows.Err()
}

func (r *InfantRepository) Update(ctx context.Context, infant *domain.Infant) error {
	return scanInfant(r.db.QueryRowContext(ctx, `
		UPDATE infants
		SET name = $2, date_of_birth = $3, updated_at = NOW()
		WHERE id = $1
		RETURNING id, name, date_of_birth, created_at, updated_at`, infant.ID, infant.Name, timeValue(infant.DateOfBirth)), infant)
}

func (r *InfantRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM infants WHERE id = $1", id)
	return err
}

func scanInfant(row scanner, infant *domain.Infant) error {
	var dateOfBirth sql.NullTime
	if err := row.Scan(&infant.ID, &infant.Name, &dateOfBirth, &infant.CreatedAt, &infant.UpdatedAt); err != nil {
		return err
	}
	infant.DateOfBirth = timePtr(dateOfBirth)
	infant.CreatedAt = infant.CreatedAt.UTC()
	infant.UpdatedAt = infant.UpdatedAt.UTC()
	return nil
}
