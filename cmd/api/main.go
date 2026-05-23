package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/AI-Joe/coo/internal/alerts"
	"github.com/AI-Joe/coo/internal/config"
	"github.com/AI-Joe/coo/internal/domain"
	"github.com/AI-Joe/coo/internal/feedback"
	"github.com/AI-Joe/coo/internal/hermes"
	"github.com/AI-Joe/coo/internal/inference"
	obs "github.com/AI-Joe/coo/internal/logging"
	"github.com/AI-Joe/coo/internal/notifications"
	"github.com/AI-Joe/coo/internal/processing"
	"github.com/AI-Joe/coo/internal/repository"
	"github.com/AI-Joe/coo/internal/server"
	"github.com/AI-Joe/coo/internal/storage"
	"github.com/AI-Joe/coo/internal/tokens"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	startupTimeout  = 15 * time.Second
	shutdownTimeout = 10 * time.Second
	maxUploadBytes  = 100 * 1024 * 1024
	migrationsPath  = "internal/repository/migrations"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Printf("configuration error: %v", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	app, err := buildApp(ctx, cfg)
	if err != nil {
		log.Printf("startup error: %v", err)
		os.Exit(1)
	}
	defer app.close()

	app.outbox.Start(ctx)

	httpServer := &http.Server{Addr: app.server.Addr(), Handler: app.server.Handler()}
	serverErr := make(chan error, 1)
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	log.Printf("bimp api listening on %s", app.server.Addr())
	select {
	case err := <-serverErr:
		log.Printf("server stopped: %v", err)
		os.Exit(1)
	case <-ctx.Done():
		log.Printf("shutdown requested")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("server shutdown error: %v", err)
			os.Exit(1)
		}
	}
}

type app struct {
	db     *sql.DB
	server *server.Server
	outbox *notifications.Worker
}

func (a *app) close() {
	if a.outbox != nil {
		a.outbox.Stop()
	}
	if a.db != nil {
		if err := a.db.Close(); err != nil {
			log.Printf("close postgres: %v", err)
		}
	}
}

func buildApp(parent context.Context, cfg config.Config) (*app, error) {
	startupCtx, cancel := context.WithTimeout(parent, startupTimeout)
	defer cancel()

	db, err := sql.Open("pgx", cfg.PostgresDSN)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := db.PingContext(startupCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := repository.NewMigrator(db, migrationsPath).Up(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	blobs, err := storage.NewMinIOStore(cfg.MinIOEndpoint, cfg.MinIOAccessKey, cfg.MinIOSecretKey, cfg.MinIOBucket, false, maxUploadBytes)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create minio blob store: %w", err)
	}

	infants := repository.NewInfantRepository(db)
	caregivers := repository.NewCaregiverRepository(db)
	clips := repository.NewClipRepository(db)
	uploads := repository.NewUploadRepository(db)
	analyses := repository.NewAnalysisRepository(db)
	alertRepo := repository.NewAlertRepository(db)
	feedbackRepo := repository.NewFeedbackRepository(db)
	outboxRepo := repository.NewOutboxRepository(db)
	reminders := repository.NewReminderRepository(db)
	tokenRepo := repository.NewTokenRepository(db)
	notificationOutbox := notifications.NewOutboxRepository(db)

	tokenService := tokens.NewWithRepository(cfg.TokenSecret, tokenRepo)
	alertEngine := alerts.NewEngine(cfg.Timezone)
	provider := inference.NewStubProvider()
	processingService := processing.NewService(clips, uploads, caregivers, analyses, alertRepo, alertEngine, outboxRepo, provider, blobs, tokenService, cfg.PublicBaseURL)
	feedbackHandler := feedback.NewHandler(infants, caregivers, feedbackRepo, reminders, alertRepo)
	hermesClient := &appHermesClient{
		publicBaseURL:   cfg.PublicBaseURL,
		uploads:         uploads,
		tokens:          tokenService,
		feedbackHandler: feedbackHandler,
	}
	hermesMux := hermes.NewMuxFromConfig(hermesClient, cfg)
	outboxWorker := notifications.NewWorker(notificationOutbox, notificationHermesClient{client: hermesClient})

	srv, err := server.NewWithDependencies(cfg, server.Dependencies{
		BlobStore:    blobs,
		Clips:        clips,
		Uploads:      uploads,
		Analyses:     analyses,
		Feedback:     feedbackRepo,
		Processing:   processingService,
		TokenService: tokenService,
		Hermes:       hermesMux,
	})
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create server: %w", err)
	}

	return &app{db: db, server: srv, outbox: outboxWorker}, nil
}

type appHermesClient struct {
	publicBaseURL   string
	uploads         *repository.UploadRepository
	tokens          *tokens.TokenService
	feedbackHandler *feedback.Handler
}

func (c *appHermesClient) SendMessage(ctx context.Context, message hermes.Message) error {
	if strings.TrimSpace(message.Recipient) == "" || strings.TrimSpace(message.Body) == "" {
		return errors.New("recipient and body are required")
	}
	obs.Info(ctx, "hermes_outbound_message_queued", obs.Attr("recipient_hash", hashRecipient(message.Recipient)))
	return nil
}

func (c *appHermesClient) CreateUploadLink(ctx context.Context, sender string) (hermes.UploadLink, error) {
	upload := &domain.Upload{Status: "pending"}
	if err := c.uploads.Create(ctx, upload); err != nil {
		return hermes.UploadLink{}, err
	}
	token, err := c.tokens.Generate(ctx, tokens.TokenClaims{Scope: tokens.ScopeUpload, CaregiverID: sender, UploadID: upload.ID})
	if err != nil {
		return hermes.UploadLink{}, err
	}
	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])
	if err := c.uploads.Update(ctx, &domain.Upload{ID: upload.ID, TokenHash: &tokenHash, Status: "pending"}); err != nil {
		return hermes.UploadLink{}, err
	}
	return hermes.UploadLink{URL: strings.TrimRight(c.publicBaseURL, "/") + "/upload?token=" + token, Token: token}, nil
}

func (c *appHermesClient) SubmitCommand(ctx context.Context, sender string, input string) (string, error) {
	cmd, err := feedback.Parse(input)
	if err != nil {
		return err.Error(), err
	}
	return c.feedbackHandler.Handle(ctx, sender, cmd)
}

func (c *appHermesClient) GetHelp(context.Context, string) (string, error) {
	return feedback.HelpText, nil
}

type notificationHermesClient struct {
	client *appHermesClient
}

func (c notificationHermesClient) SendMessage(ctx context.Context, message notifications.Message) error {
	return c.client.SendMessage(ctx, hermes.Message{Recipient: message.Recipient, Body: message.Body})
}

func hashRecipient(recipient string) string {
	hash := sha256.Sum256([]byte(strings.TrimSpace(recipient)))
	return hex.EncodeToString(hash[:8])
}
