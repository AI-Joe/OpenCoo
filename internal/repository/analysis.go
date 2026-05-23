package repository

import (
	"context"
	"database/sql"

	"github.com/AI-Joe/coo/internal/domain"
	"github.com/jackc/pgx/v5/pgtype"
)

type AnalysisRepository struct{ db *sql.DB }

func NewAnalysisRepository(db *sql.DB) *AnalysisRepository { return &AnalysisRepository{db: db} }

func (r *AnalysisRepository) Create(ctx context.Context, analysis *domain.Analysis) error {
	return scanAnalysis(r.db.QueryRowContext(ctx, `
		INSERT INTO analyses (clip_id, labels, observed_duration_seconds, confidence, summary, provider, raw_media_remote, advisory_only)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, clip_id, labels, observed_duration_seconds, confidence, summary, provider, raw_media_remote, advisory_only, created_at, updated_at`, stringValue(analysis.ClipID), labelsValue(analysis.Labels), intValue(analysis.ObservedDurationSeconds), float64Value(analysis.Confidence), stringValue(analysis.Summary), stringValue(analysis.Provider), analysis.RawMediaRemote, analysis.AdvisoryOnly), analysis)
}

func (r *AnalysisRepository) GetByID(ctx context.Context, id string) (*domain.Analysis, error) {
	analysis := new(domain.Analysis)
	err := scanAnalysis(r.db.QueryRowContext(ctx, `SELECT id, clip_id, labels, observed_duration_seconds, confidence, summary, provider, raw_media_remote, advisory_only, created_at, updated_at FROM analyses WHERE id = $1`, id), analysis)
	if err != nil {
		return nil, err
	}
	return analysis, nil
}

func (r *AnalysisRepository) List(ctx context.Context) ([]*domain.Analysis, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, clip_id, labels, observed_duration_seconds, confidence, summary, provider, raw_media_remote, advisory_only, created_at, updated_at FROM analyses ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var analyses []*domain.Analysis
	for rows.Next() {
		analysis := new(domain.Analysis)
		if err := scanAnalysis(rows, analysis); err != nil {
			return nil, err
		}
		analyses = append(analyses, analysis)
	}
	return analyses, rows.Err()
}

func (r *AnalysisRepository) Update(ctx context.Context, analysis *domain.Analysis) error {
	return scanAnalysis(r.db.QueryRowContext(ctx, `
		UPDATE analyses
		SET clip_id = $2, labels = $3, observed_duration_seconds = $4, confidence = $5, summary = $6, provider = $7, raw_media_remote = $8, advisory_only = $9, updated_at = NOW()
		WHERE id = $1
		RETURNING id, clip_id, labels, observed_duration_seconds, confidence, summary, provider, raw_media_remote, advisory_only, created_at, updated_at`, analysis.ID, stringValue(analysis.ClipID), labelsValue(analysis.Labels), intValue(analysis.ObservedDurationSeconds), float64Value(analysis.Confidence), stringValue(analysis.Summary), stringValue(analysis.Provider), analysis.RawMediaRemote, analysis.AdvisoryOnly), analysis)
}

func (r *AnalysisRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM analyses WHERE id = $1", id)
	return err
}

func labelsValue(labels []string) any {
	if labels == nil {
		return nil
	}
	return pgtype.FlatArray[string](labels)
}

func scanAnalysis(row scanner, analysis *domain.Analysis) error {
	var clipID, summary, provider sql.NullString
	var labels pgtype.FlatArray[string]
	var observedDurationSeconds sql.NullInt64
	var confidence sql.NullFloat64
	if err := row.Scan(&analysis.ID, &clipID, &labels, &observedDurationSeconds, &confidence, &summary, &provider, &analysis.RawMediaRemote, &analysis.AdvisoryOnly, &analysis.CreatedAt, &analysis.UpdatedAt); err != nil {
		return err
	}
	analysis.ClipID = stringPtr(clipID)
	analysis.Labels = append([]string(nil), labels...)
	analysis.ObservedDurationSeconds = intPtr(observedDurationSeconds)
	analysis.Confidence = float64Ptr(confidence)
	analysis.Summary = stringPtr(summary)
	analysis.Provider = stringPtr(provider)
	analysis.CreatedAt = analysis.CreatedAt.UTC()
	analysis.UpdatedAt = analysis.UpdatedAt.UTC()
	return nil
}
