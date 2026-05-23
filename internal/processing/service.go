package processing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/AI-Joe/coo/internal/alerts"
	"github.com/AI-Joe/coo/internal/domain"
	"github.com/AI-Joe/coo/internal/inference"
	"github.com/AI-Joe/coo/internal/repository"
	"github.com/AI-Joe/coo/internal/storage"
	"github.com/AI-Joe/coo/internal/tokens"
)

const (
	uploadStatusPending   = "pending"
	uploadStatusCompleted = "completed"
	uploadStatusFailed    = "failed"

	providerStub          = "stub"
	outboxEventAlertReady = "alert.created"
)

type clipRepository interface {
	GetByID(ctx context.Context, id string) (*domain.Clip, error)
}

type uploadRepository interface {
	GetByID(ctx context.Context, id string) (*domain.Upload, error)
	Update(ctx context.Context, upload *domain.Upload) error
}

type caregiverRepository interface {
	List(ctx context.Context) ([]*domain.Caregiver, error)
}

type analysisRepository interface {
	Create(ctx context.Context, analysis *domain.Analysis) error
}

type alertRepository interface {
	Create(ctx context.Context, alert *domain.Alert) error
}

type outboxRepository interface {
	Create(ctx context.Context, event *domain.OutboxEvent) error
}

type tokenGenerator interface {
	Generate(ctx context.Context, claims tokens.TokenClaims) (string, error)
}

type Service struct {
	clipRepo      clipRepository
	uploadRepo    uploadRepository
	caregiverRepo caregiverRepository
	analysisRepo  analysisRepository
	alertRepo     alertRepository
	alertEngine   *alerts.Engine
	outboxRepo    outboxRepository
	inference     inference.Provider
	storage       storage.BlobStore
	tokens        tokenGenerator
	reviewBaseURL string
}

func NewService(clipRepo *repository.ClipRepository, uploadRepo *repository.UploadRepository, caregiverRepo *repository.CaregiverRepository, analysisRepo *repository.AnalysisRepository, alertRepo *repository.AlertRepository, alertEngine *alerts.Engine, outboxRepo *repository.OutboxRepository, provider inference.Provider, blobStore storage.BlobStore, tokenService *tokens.TokenService, reviewBaseURL string) *Service {
	return &Service{
		clipRepo:      clipRepo,
		uploadRepo:    uploadRepo,
		caregiverRepo: caregiverRepo,
		analysisRepo:  analysisRepo,
		alertRepo:     alertRepo,
		alertEngine:   alertEngine,
		outboxRepo:    outboxRepo,
		inference:     provider,
		storage:       blobStore,
		tokens:        tokenService,
		reviewBaseURL: reviewBaseURL,
	}
}

func (s *Service) ProcessUpload(ctx context.Context, uploadID string) error {
	if strings.TrimSpace(uploadID) == "" {
		return errors.New("upload id is required")
	}
	if err := s.validate(); err != nil {
		return err
	}

	upload, err := s.uploadRepo.GetByID(ctx, uploadID)
	if err != nil {
		return fmt.Errorf("get upload %q: %w", uploadID, err)
	}
	if upload.Status != uploadStatusPending {
		return nil
	}
	if upload.ClipID == nil || strings.TrimSpace(*upload.ClipID) == "" {
		return s.failUpload(ctx, upload, nil, alerts.RuleUploadFailure, upload.ID, "upload has no clip")
	}

	clip, err := s.clipRepo.GetByID(ctx, *upload.ClipID)
	if err != nil {
		return s.failUpload(ctx, upload, nil, alerts.RuleUploadFailure, upload.ID, fmt.Sprintf("get clip: %v", err))
	}

	if err := s.ensureBlobExists(ctx, clip); err != nil {
		return s.failUpload(ctx, upload, clip, alerts.RuleUploadFailure, upload.ID, err.Error())
	}

	result, err := s.inference.Analyze(ctx, inference.AnalysisInput{
		ClipID:   clip.ID,
		Provider: providerStub,
		Metadata: clipMetadata(clip),
	})
	if err != nil {
		return s.failUpload(ctx, upload, clip, alerts.RuleFailedAnalysis, upload.ID, err.Error())
	}
	if result == nil {
		return s.failUpload(ctx, upload, clip, alerts.RuleFailedAnalysis, upload.ID, "inference returned no result")
	}

	analysis := analysisFromResult(clip.ID, result)
	if err := s.analysisRepo.Create(ctx, analysis); err != nil {
		return s.failUpload(ctx, upload, clip, alerts.RuleFailedAnalysis, upload.ID, fmt.Sprintf("create analysis: %v", err))
	}
	if strings.TrimSpace(result.Error) != "" {
		return s.failUpload(ctx, upload, clip, alerts.RuleFailedAnalysis, analysis.ID, result.Error)
	}

	if err := s.evaluateAndPublish(ctx, clip, upload.ID, caregiverID(upload), alerts.EvaluationInput{
		InfantID:        stringValue(clip.InfantID),
		RuleType:        alerts.RuleSustainedFussiness,
		SourceID:        analysis.ID,
		Label:           firstLabel(result.Labels),
		DurationSeconds: result.ObservedDurationSeconds,
	}); err != nil {
		return s.markFailed(ctx, upload, err.Error())
	}

	upload.Status = uploadStatusCompleted
	upload.ErrorMessage = nil
	if err := s.uploadRepo.Update(ctx, upload); err != nil {
		return fmt.Errorf("update upload completed: %w", err)
	}
	return nil
}

func (s *Service) validate() error {
	switch {
	case s.clipRepo == nil:
		return errors.New("clip repository is required")
	case s.uploadRepo == nil:
		return errors.New("upload repository is required")
	case s.caregiverRepo == nil:
		return errors.New("caregiver repository is required")
	case s.analysisRepo == nil:
		return errors.New("analysis repository is required")
	case s.alertRepo == nil:
		return errors.New("alert repository is required")
	case s.alertEngine == nil:
		return errors.New("alert engine is required")
	case s.outboxRepo == nil:
		return errors.New("outbox repository is required")
	case s.inference == nil:
		return errors.New("inference provider is required")
	case s.storage == nil:
		return errors.New("blob store is required")
	case s.tokens == nil:
		return errors.New("token service is required")
	case strings.TrimSpace(s.reviewBaseURL) == "":
		return errors.New("review base url is required")
	default:
		return nil
	}
}

func (s *Service) ensureBlobExists(ctx context.Context, clip *domain.Clip) error {
	exists, err := s.storage.Exists(ctx, clip.ObjectKey)
	if err != nil {
		return fmt.Errorf("storage check failed: %w", err)
	}
	if !exists {
		return fmt.Errorf("storage object %q not found", clip.ObjectKey)
	}
	return nil
}

func (s *Service) failUpload(ctx context.Context, upload *domain.Upload, clip *domain.Clip, rule alerts.RuleType, sourceID string, message string) error {
	alertErr := s.evaluateAndPublish(ctx, clip, upload.ID, caregiverID(upload), alerts.EvaluationInput{
		InfantID:     infantIDForFailure(clip),
		RuleType:     rule,
		SourceID:     sourceID,
		ErrorMessage: message,
	})
	statusErr := s.markFailed(ctx, upload, message)
	return errors.Join(errors.New(message), alertErr, statusErr)
}

func (s *Service) markFailed(ctx context.Context, upload *domain.Upload, message string) error {
	upload.Status = uploadStatusFailed
	upload.ErrorMessage = &message
	if err := s.uploadRepo.Update(ctx, upload); err != nil {
		return fmt.Errorf("update upload failed: %w", err)
	}
	return nil
}

func (s *Service) evaluateAndPublish(ctx context.Context, clip *domain.Clip, reviewUploadID string, caregiverID string, input alerts.EvaluationInput) error {
	if strings.TrimSpace(input.SourceID) == "" {
		input.SourceID = "unknown"
	}
	alert, err := s.alertEngine.Evaluate(ctx, input)
	if err != nil {
		return fmt.Errorf("evaluate alert: %w", err)
	}
	if alert == nil {
		return nil
	}

	domainAlert := alertToDomain(alert)
	if err := s.alertRepo.Create(ctx, domainAlert); err != nil {
		return fmt.Errorf("create alert: %w", err)
	}
	if err := s.outboxRepo.Create(ctx, s.alertOutboxEvent(ctx, domainAlert, clip, reviewUploadID, caregiverID)); err != nil {
		return fmt.Errorf("create outbox event: %w", err)
	}
	return nil
}

func clipMetadata(clip *domain.Clip) map[string]string {
	metadata := map[string]string{
		"label":    "fussiness",
		"duration": "600",
	}
	if clip.SizeBytes != nil {
		metadata["size_bytes"] = strconv.FormatInt(*clip.SizeBytes, 10)
	}
	if clip.ContentType != nil {
		metadata["content_type"] = *clip.ContentType
	}
	if clip.Checksum != nil {
		metadata["checksum"] = *clip.Checksum
	}
	return metadata
}

func analysisFromResult(clipID string, result *inference.AnalysisResult) *domain.Analysis {
	duration := result.ObservedDurationSeconds
	confidence := result.Confidence
	summary := result.Summary
	if strings.TrimSpace(result.Error) != "" {
		summary = result.Error
	}
	provider := result.Provider
	return &domain.Analysis{
		ClipID:                  &clipID,
		Labels:                  append([]string(nil), result.Labels...),
		ObservedDurationSeconds: &duration,
		Confidence:              &confidence,
		Summary:                 &summary,
		Provider:                &provider,
		RawMediaRemote:          result.RawMediaRemote,
		AdvisoryOnly:            result.AdvisoryOnly,
	}
}

func alertToDomain(alert *alerts.Alert) *domain.Alert {
	infantID := alert.InfantID
	suppressionKey := alert.SuppressionKey
	return &domain.Alert{
		InfantID:        &infantID,
		RuleType:        string(alert.RuleType),
		Severity:        alert.Severity,
		Copy:            alert.Copy,
		SuppressionKey:  &suppressionKey,
		SuppressedUntil: alert.SuppressedUntil,
	}
}

func (s *Service) alertOutboxEvent(ctx context.Context, alert *domain.Alert, clip *domain.Clip, uploadID string, caregiverID string) *domain.OutboxEvent {
	recipient := s.alertRecipient(ctx, alert, caregiverID)
	reviewURL := s.reviewURL(ctx, recipient, uploadID)
	payload := map[string]string{
		"alert_id":   alert.ID,
		"copy":       alert.Copy,
		"recipient":  recipient,
		"review_url": reviewURL,
		"rule_type":  alert.RuleType,
		"severity":   alert.Severity,
	}
	if alert.InfantID != nil {
		payload["infant_id"] = *alert.InfantID
	}
	if clip != nil {
		payload["clip_id"] = clip.ID
	}
	encoded, _ := json.Marshal(payload)
	return &domain.OutboxEvent{
		EventType: outboxEventAlertReady,
		Payload:   encoded,
		Status:    "pending",
	}
}

func (s *Service) alertRecipient(ctx context.Context, alert *domain.Alert, caregiverID string) string {
	if strings.TrimSpace(caregiverID) != "" {
		return caregiverID
	}
	if alert.InfantID == nil || strings.TrimSpace(*alert.InfantID) == "" || s.caregiverRepo == nil {
		return ""
	}
	caregivers, err := s.caregiverRepo.List(ctx)
	if err != nil || len(caregivers) == 0 {
		return ""
	}
	return caregivers[0].ID
}

func (s *Service) reviewURL(ctx context.Context, caregiverID, uploadID string) string {
	if s.tokens == nil || strings.TrimSpace(uploadID) == "" || strings.TrimSpace(s.reviewBaseURL) == "" {
		return ""
	}
	token, err := s.tokens.Generate(ctx, tokens.TokenClaims{Scope: tokens.ScopeReview, CaregiverID: caregiverID, UploadID: uploadID})
	if err != nil {
		return ""
	}
	return strings.TrimRight(s.reviewBaseURL, "/") + "/review/" + token
}

func firstLabel(labels []string) string {
	if len(labels) == 0 {
		return ""
	}
	return labels[0]
}

func infantIDForFailure(clip *domain.Clip) string {
	if clip == nil {
		return ""
	}
	return stringValue(clip.InfantID)
}

func caregiverID(upload *domain.Upload) string {
	if upload == nil || upload.CaregiverID == nil {
		return ""
	}
	return *upload.CaregiverID
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
