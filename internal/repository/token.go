package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/AI-Joe/coo/internal/domain"
)

type TokenRepository struct{ db *sql.DB }

func NewTokenRepository(db *sql.DB) *TokenRepository { return &TokenRepository{db: db} }

func (r *TokenRepository) Create(ctx context.Context, token *domain.TokenRecord) error {
	return scanTokenRecord(r.db.QueryRowContext(ctx, `
		INSERT INTO token_records (scope, hash, upload_id, caregiver_id, used, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, scope, hash, upload_id, caregiver_id, used, expires_at, created_at`, token.Scope, token.Hash, stringValue(token.UploadID), stringValue(token.CaregiverID), token.Used, token.ExpiresAt.UTC()), token)
}

func (r *TokenRepository) GetByHash(ctx context.Context, hash string) (*domain.TokenRecord, error) {
	token := new(domain.TokenRecord)
	err := scanTokenRecord(r.db.QueryRowContext(ctx, `
		SELECT id, scope, hash, upload_id, caregiver_id, used, expires_at, created_at
		FROM token_records
		WHERE hash = $1`, hash), token)
	if err != nil {
		return nil, err
	}
	return token, nil
}

func (r *TokenRepository) MarkUsed(ctx context.Context, hash string) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE token_records
		SET used = true
		WHERE hash = $1 AND used = false`, hash)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *TokenRepository) DeleteExpired(ctx context.Context, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM token_records WHERE expires_at <= $1`, now.UTC())
	return err
}

func scanTokenRecord(row scanner, token *domain.TokenRecord) error {
	var uploadID, caregiverID sql.NullString
	if err := row.Scan(&token.ID, &token.Scope, &token.Hash, &uploadID, &caregiverID, &token.Used, &token.ExpiresAt, &token.CreatedAt); err != nil {
		return err
	}
	token.UploadID = stringPtr(uploadID)
	token.CaregiverID = stringPtr(caregiverID)
	token.ExpiresAt = token.ExpiresAt.UTC()
	token.CreatedAt = token.CreatedAt.UTC()
	return nil
}
