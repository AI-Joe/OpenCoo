package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/AI-Joe/coo/internal/config"
	obs "github.com/AI-Joe/coo/internal/logging"
	"github.com/AI-Joe/coo/internal/tokens"
)

const serverRateLimitWindow = time.Minute

type Server struct {
	config       Config
	mux          *http.ServeMux
	tokens       *tokens.TokenService
	blobs        blobStore
	clips        clipRepository
	uploads      uploadRepository
	analyses     analysisRepository
	feedback     feedbackRepository
	processing   processingService
	templatesDir string
	rateLimiter  *obs.RateLimiter
	hermes       http.Handler
}

type Config struct {
	HTTPAddr      string
	PublicBaseURL string
}

type Dependencies struct {
	BlobStore    blobStore
	Clips        clipRepository
	Uploads      uploadRepository
	Analyses     analysisRepository
	Feedback     feedbackRepository
	Processing   processingService
	TokenService *tokens.TokenService
	TemplatesDir string
	Hermes       http.Handler
}

type processingService interface {
	ProcessUpload(ctx context.Context, uploadID string) error
}

func New(cfg config.Config) (*Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	srv := newServer(cfg, Dependencies{TokenService: tokens.New(cfg.TokenSecret)})
	srv.routes()

	return srv, nil
}

func NewWithDependencies(cfg config.Config, deps Dependencies) (*Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	srv := newServer(cfg, deps)
	srv.routes()
	return srv, nil
}

func newServer(cfg config.Config, deps Dependencies) *Server {
	if deps.TokenService == nil {
		deps.TokenService = tokens.New(cfg.TokenSecret)
	}
	return &Server{
		config:       Config{HTTPAddr: cfg.HTTPAddr, PublicBaseURL: cfg.PublicBaseURL},
		mux:          http.NewServeMux(),
		tokens:       deps.TokenService,
		blobs:        deps.BlobStore,
		clips:        deps.Clips,
		uploads:      deps.Uploads,
		analyses:     deps.Analyses,
		feedback:     deps.Feedback,
		processing:   deps.Processing,
		templatesDir: deps.TemplatesDir,
		rateLimiter:  obs.NewRateLimiter(120, serverRateLimitWindow),
		hermes:       deps.Hermes,
	}
}

func (s *Server) Handler() http.Handler {
	return obs.Chain(
		s.mux,
		obs.RequestLogger(obs.Default()),
		s.rateLimiter.Middleware(),
		obs.LimitRequestBody(maxUploadSize+1024*1024),
	)
}

func (s *Server) Addr() string {
	return s.config.HTTPAddr
}

func (s *Server) routes() {
	s.mux.HandleFunc("/healthz", s.handleHealthz)
	s.mux.HandleFunc("/upload", s.handleUpload)
	s.mux.HandleFunc("/review/", s.handleReview)
	s.mux.HandleFunc("/feedback/", s.handleFeedback)
	if s.hermes != nil {
		s.mux.Handle("/upload-links", s.hermes)
		s.mux.Handle("/hermes/", http.StripPrefix(strings.TrimRight("/hermes/", "/"), s.hermes))
	}
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
