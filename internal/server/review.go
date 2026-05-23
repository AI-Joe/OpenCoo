package server

import (
	"context"
	"embed"
	"html/template"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/AI-Joe/coo/internal/domain"
	"github.com/AI-Joe/coo/internal/tokens"
)

//go:embed templates/*.html
var defaultTemplates embed.FS

type analysisRepository interface {
	List(ctx context.Context) ([]*domain.Analysis, error)
}

type feedbackRepository interface {
	Create(ctx context.Context, feedback *domain.Feedback) error
}

type reviewPageData struct {
	Summary       string
	FeedbackToken string
}

type uploadPageData struct {
	Token string
}

func (s *Server) handleReview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, "/review/")
	claims, err := s.tokens.Validate(r.Context(), token, tokens.ScopeReview)
	if err != nil {
		writeTokenError(w, err)
		return
	}

	summary, err := s.analysisSummary(r.Context(), claims.UploadID)
	if err != nil {
		http.Error(w, "load review", http.StatusInternalServerError)
		return
	}
	feedbackToken, err := s.tokens.Generate(r.Context(), tokens.TokenClaims{Scope: tokens.ScopeFeedback, CaregiverID: claims.CaregiverID, UploadID: claims.UploadID})
	if err != nil {
		http.Error(w, "create feedback token", http.StatusInternalServerError)
		return
	}

	s.renderReview(w, reviewPageData{Summary: summary, FeedbackToken: feedbackToken})
}

func (s *Server) handleFeedback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, "/feedback/")
	claims, err := s.tokens.Validate(r.Context(), token, tokens.ScopeFeedback)
	if err != nil {
		writeTokenError(w, err)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid feedback", http.StatusBadRequest)
		return
	}
	code := strings.TrimSpace(r.FormValue("code"))
	if code == "" {
		http.Error(w, "feedback code is required", http.StatusBadRequest)
		return
	}
	note := strings.TrimSpace(r.FormValue("note"))
	command := "review_feedback"
	feedback := &domain.Feedback{CaregiverID: &claims.CaregiverID, Command: &command, Code: &code, Note: stringPtr(note)}
	if s.feedback != nil {
		if err := s.feedback.Create(r.Context(), feedback); err != nil {
			http.Error(w, "record feedback", http.StatusInternalServerError)
			return
		}
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "recorded"})
}

func (s *Server) analysisSummary(ctx context.Context, uploadID string) (string, error) {
	if s.uploads == nil || s.analyses == nil {
		return "Analysis is not available yet.", nil
	}
	upload, err := s.uploads.GetByID(ctx, uploadID)
	if err != nil {
		return "", err
	}
	if upload.ClipID == nil || strings.TrimSpace(*upload.ClipID) == "" {
		return "Analysis is not available yet.", nil
	}
	analyses, err := s.analyses.List(ctx)
	if err != nil {
		return "", err
	}
	for _, analysis := range analyses {
		if analysis.ClipID != nil && *analysis.ClipID == *upload.ClipID && analysis.Summary != nil && *analysis.Summary != "" {
			return *analysis.Summary, nil
		}
	}
	return "Analysis is not available yet.", nil
}

func (s *Server) renderReview(w http.ResponseWriter, data reviewPageData) {
	tmpl, err := s.parseTemplate("review.html")
	if err != nil {
		http.Error(w, "load review template", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = tmpl.Execute(w, data)
}

func (s *Server) renderUpload(w http.ResponseWriter, token string) {
	tmpl, err := s.parseTemplate("upload.html")
	if err != nil {
		http.Error(w, "load upload template", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = tmpl.Execute(w, uploadPageData{Token: token})
}

func (s *Server) parseTemplate(name string) (*template.Template, error) {
	if s.templatesDir != "" {
		return template.ParseFiles(s.templatePath(name))
	}
	return template.ParseFS(defaultTemplates, filepath.Join("templates", name))
}

func (s *Server) templatePath(name string) string {
	if s.templatesDir != "" {
		return filepath.Join(s.templatesDir, name)
	}
	return filepath.Join("internal", "server", "templates", name)
}

func stringPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
