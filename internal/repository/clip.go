package repository

import (
	"context"
	"database/sql"

	"github.com/AI-Joe/coo/internal/domain"
)

type ClipRepository struct {
	db *sql.DB
}

func NewClipRepository(db *sql.DB) *ClipRepository {
	return &ClipRepository{db: db}
}

func (r *ClipRepository) Create(ctx context.Context, clip *domain.Clip) error {
	return scanClip(r.db.QueryRowContext(ctx, `
		INSERT INTO clips (infant_id, object_key, content_type, size_bytes, checksum, deleted_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, infant_id, object_key, content_type, size_bytes, checksum, created_at, updated_at, deleted_at`, stringValue(clip.InfantID), clip.ObjectKey, stringValue(clip.ContentType), int64Value(clip.SizeBytes), stringValue(clip.Checksum), timeValue(clip.DeletedAt)), clip)
}

func (r *ClipRepository) GetByID(ctx context.Context, id string) (*domain.Clip, error) {
	clip := new(domain.Clip)
	err := scanClip(r.db.QueryRowContext(ctx, `
		SELECT id, infant_id, object_key, content_type, size_bytes, checksum, created_at, updated_at, deleted_at
		FROM clips
		WHERE id = $1`, id), clip)
	if err != nil {
		return nil, err
	}
	return clip, nil
}

func (r *ClipRepository) List(ctx context.Context) ([]*domain.Clip, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, infant_id, object_key, content_type, size_bytes, checksum, created_at, updated_at, deleted_at
		FROM clips
		ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var clips []*domain.Clip
	for rows.Next() {
		clip := new(domain.Clip)
		if err := scanClip(rows, clip); err != nil {
			return nil, err
		}
		clips = append(clips, clip)
	}
	return clips, rows.Err()
}

func (r *ClipRepository) Update(ctx context.Context, clip *domain.Clip) error {
	return scanClip(r.db.QueryRowContext(ctx, `
		UPDATE clips
		SET infant_id = $2, object_key = $3, content_type = $4, size_bytes = $5, checksum = $6, deleted_at = $7, updated_at = NOW()
		WHERE id = $1
		RETURNING id, infant_id, object_key, content_type, size_bytes, checksum, created_at, updated_at, deleted_at`, clip.ID, stringValue(clip.InfantID), clip.ObjectKey, stringValue(clip.ContentType), int64Value(clip.SizeBytes), stringValue(clip.Checksum), timeValue(clip.DeletedAt)), clip)
}

func (r *ClipRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM clips WHERE id = $1", id)
	return err
}

func scanClip(row scanner, clip *domain.Clip) error {
	var infantID, contentType, checksum sql.NullString
	var sizeBytes sql.NullInt64
	var deletedAt sql.NullTime
	if err := row.Scan(&clip.ID, &infantID, &clip.ObjectKey, &contentType, &sizeBytes, &checksum, &clip.CreatedAt, &clip.UpdatedAt, &deletedAt); err != nil {
		return err
	}
	clip.InfantID = stringPtr(infantID)
	clip.ContentType = stringPtr(contentType)
	clip.SizeBytes = int64Ptr(sizeBytes)
	clip.Checksum = stringPtr(checksum)
	clip.DeletedAt = timePtr(deletedAt)
	clip.CreatedAt = clip.CreatedAt.UTC()
	clip.UpdatedAt = clip.UpdatedAt.UTC()
	return nil
}
