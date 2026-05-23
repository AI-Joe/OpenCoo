package repository

import (
	"context"
	"database/sql"

	"github.com/AI-Joe/coo/internal/domain"
)

type UploadRepository struct{ db *sql.DB }

func NewUploadRepository(db *sql.DB) *UploadRepository { return &UploadRepository{db: db} }

func (r *UploadRepository) Create(ctx context.Context, upload *domain.Upload) error {
	return scanUpload(r.db.QueryRowContext(ctx, `
		INSERT INTO uploads (clip_id, caregiver_id, token_hash, status, error_message)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, clip_id, caregiver_id, token_hash, status, error_message, created_at, updated_at`, stringValue(upload.ClipID), stringValue(upload.CaregiverID), stringValue(upload.TokenHash), upload.Status, stringValue(upload.ErrorMessage)), upload)
}

func (r *UploadRepository) GetByID(ctx context.Context, id string) (*domain.Upload, error) {
	upload := new(domain.Upload)
	err := scanUpload(r.db.QueryRowContext(ctx, `SELECT id, clip_id, caregiver_id, token_hash, status, error_message, created_at, updated_at FROM uploads WHERE id = $1`, id), upload)
	if err != nil {
		return nil, err
	}
	return upload, nil
}

func (r *UploadRepository) List(ctx context.Context) ([]*domain.Upload, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, clip_id, caregiver_id, token_hash, status, error_message, created_at, updated_at FROM uploads ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var uploads []*domain.Upload
	for rows.Next() {
		upload := new(domain.Upload)
		if err := scanUpload(rows, upload); err != nil {
			return nil, err
		}
		uploads = append(uploads, upload)
	}
	return uploads, rows.Err()
}

func (r *UploadRepository) Update(ctx context.Context, upload *domain.Upload) error {
	return scanUpload(r.db.QueryRowContext(ctx, `
		UPDATE uploads
		SET clip_id = $2, caregiver_id = $3, token_hash = $4, status = $5, error_message = $6, updated_at = NOW()
		WHERE id = $1
		RETURNING id, clip_id, caregiver_id, token_hash, status, error_message, created_at, updated_at`, upload.ID, stringValue(upload.ClipID), stringValue(upload.CaregiverID), stringValue(upload.TokenHash), upload.Status, stringValue(upload.ErrorMessage)), upload)
}

func (r *UploadRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM uploads WHERE id = $1", id)
	return err
}

func scanUpload(row scanner, upload *domain.Upload) error {
	var clipID, caregiverID, tokenHash, errorMessage sql.NullString
	if err := row.Scan(&upload.ID, &clipID, &caregiverID, &tokenHash, &upload.Status, &errorMessage, &upload.CreatedAt, &upload.UpdatedAt); err != nil {
		return err
	}
	upload.ClipID = stringPtr(clipID)
	upload.CaregiverID = stringPtr(caregiverID)
	upload.TokenHash = stringPtr(tokenHash)
	upload.ErrorMessage = stringPtr(errorMessage)
	upload.CreatedAt = upload.CreatedAt.UTC()
	upload.UpdatedAt = upload.UpdatedAt.UTC()
	return nil
}
