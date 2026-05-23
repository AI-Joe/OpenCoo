package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/AI-Joe/coo/internal/domain"
)

func TestMigratorAndRepositoriesCRUD(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	migrator := NewMigrator(db, "migrations")
	if err := migrator.Up(); err != nil {
		t.Fatalf("Up returned error: %v", err)
	}
	version, err := migrator.Version()
	if err != nil {
		t.Fatalf("Version returned error: %v", err)
	}
	if version != 2 {
		t.Fatalf("version = %d, want 2", version)
	}

	infant, caregivers := createInfantAndCaregivers(t, ctx, db)
	if len(caregivers) != 2 {
		t.Fatalf("caregivers count = %d, want 2", len(caregivers))
	}

	testRepositoriesCRUD(t, ctx, db, infant, caregivers)

	if err := migrator.Down(); err != nil {
		t.Fatalf("Down returned error: %v", err)
	}
	version, err = migrator.Version()
	if err != nil {
		t.Fatalf("Version after Down returned error: %v", err)
	}
	if version != 0 {
		t.Fatalf("version after Down = %d, want 0", version)
	}
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("BIMP_TEST_POSTGRES_DSN")
	if dsn == "" {
		dsn = os.Getenv("BIMP_POSTGRES_DSN")
	}
	if dsn == "" {
		t.Skip("set BIMP_TEST_POSTGRES_DSN or BIMP_POSTGRES_DSN to run Postgres integration tests")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("sql.Open returned error: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Skipf("Postgres integration database unavailable: %v", err)
	}

	schema := fmt.Sprintf("repository_test_%d", time.Now().UnixNano())
	if _, err := db.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() { _, _ = db.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE") })

	if _, err := db.ExecContext(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatalf("set search_path: %v", err)
	}
	if _, err := db.ExecContext(ctx, "SET TIME ZONE 'UTC'"); err != nil {
		t.Fatalf("set time zone: %v", err)
	}

	return db
}

func createInfantAndCaregivers(t *testing.T, ctx context.Context, db *sql.DB) (*domain.Infant, []*domain.Caregiver) {
	t.Helper()

	infants := NewInfantRepository(db)
	caregivers := NewCaregiverRepository(db)

	dob := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	infant := &domain.Infant{Name: "Test Infant", DateOfBirth: &dob}
	if err := infants.Create(ctx, infant); err != nil {
		t.Fatalf("create infant: %v", err)
	}

	labelOne := "Caregiver One"
	labelTwo := "Caregiver Two"
	items := []*domain.Caregiver{
		{HandleHash: "sha256:caregiver-one-placeholder", Label: &labelOne},
		{HandleHash: "sha256:caregiver-two-placeholder", Label: &labelTwo},
	}
	for _, caregiver := range items {
		if err := caregivers.Create(ctx, caregiver); err != nil {
			t.Fatalf("create caregiver: %v", err)
		}
	}

	return infant, items
}

func testRepositoriesCRUD(t *testing.T, ctx context.Context, db *sql.DB, infant *domain.Infant, caregivers []*domain.Caregiver) {
	t.Helper()

	infants := NewInfantRepository(db)
	caregiverRepo := NewCaregiverRepository(db)
	clips := NewClipRepository(db)
	uploads := NewUploadRepository(db)
	analyses := NewAnalysisRepository(db)
	alerts := NewAlertRepository(db)
	notifications := NewNotificationRepository(db)
	feedbackRepo := NewFeedbackRepository(db)
	outbox := NewOutboxRepository(db)
	reminders := NewReminderRepository(db)
	tokens := NewTokenRepository(db)

	infant.Name = "Updated Infant"
	if err := infants.Update(ctx, infant); err != nil {
		t.Fatalf("update infant: %v", err)
	}
	assertGetList(t, func() (string, error) {
		got, err := infants.GetByID(ctx, infant.ID)
		if err != nil {
			return "", err
		}
		return got.Name, nil
	}, "Updated Infant")

	newLabel := "Updated Caregiver"
	caregivers[0].Label = &newLabel
	if err := caregiverRepo.Update(ctx, caregivers[0]); err != nil {
		t.Fatalf("update caregiver: %v", err)
	}
	if listed, err := caregiverRepo.List(ctx); err != nil || len(listed) != 2 {
		t.Fatalf("caregiver list length = %d, err = %v", len(listed), err)
	}

	contentType := "video/mp4"
	sizeBytes := int64(42)
	checksum := "sha256:test"
	clip := &domain.Clip{InfantID: &infant.ID, ObjectKey: "clips/test.mp4", ContentType: &contentType, SizeBytes: &sizeBytes, Checksum: &checksum}
	if err := clips.Create(ctx, clip); err != nil {
		t.Fatalf("create clip: %v", err)
	}
	clip.ObjectKey = "clips/updated.mp4"
	if err := clips.Update(ctx, clip); err != nil {
		t.Fatalf("update clip: %v", err)
	}
	assertGetList(t, func() (string, error) {
		got, err := clips.GetByID(ctx, clip.ID)
		if err != nil {
			return "", err
		}
		return got.ObjectKey, nil
	}, "clips/updated.mp4")

	tokenHash := "sha256:upload-token"
	upload := &domain.Upload{ClipID: &clip.ID, TokenHash: &tokenHash, Status: "pending"}
	if err := uploads.Create(ctx, upload); err != nil {
		t.Fatalf("create upload: %v", err)
	}
	upload.Status = "complete"
	if err := uploads.Update(ctx, upload); err != nil {
		t.Fatalf("update upload: %v", err)
	}

	expiresAt := time.Now().UTC().Add(time.Hour)
	token := &domain.TokenRecord{Scope: "upload", Hash: "token-hash", UploadID: &upload.ID, CaregiverID: &caregivers[0].ID, ExpiresAt: expiresAt}
	if err := tokens.Create(ctx, token); err != nil {
		t.Fatalf("create token: %v", err)
	}
	gotToken, err := tokens.GetByHash(ctx, token.Hash)
	if err != nil {
		t.Fatalf("get token: %v", err)
	}
	if gotToken.Scope != "upload" || gotToken.Used {
		t.Fatalf("token = %#v", gotToken)
	}
	if err := tokens.MarkUsed(ctx, token.Hash); err != nil {
		t.Fatalf("mark token used: %v", err)
	}
	if err := tokens.MarkUsed(ctx, token.Hash); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("second mark token used err = %v, want sql.ErrNoRows", err)
	}
	if err := tokens.DeleteExpired(ctx, expiresAt.Add(time.Second)); err != nil {
		t.Fatalf("delete expired tokens: %v", err)
	}

	duration := 30
	confidence := 0.75
	summary := "observed calm motion"
	provider := "stub"
	analysis := &domain.Analysis{ClipID: &clip.ID, Labels: []string{"calm", "awake"}, ObservedDurationSeconds: &duration, Confidence: &confidence, Summary: &summary, Provider: &provider, AdvisoryOnly: true}
	if err := analyses.Create(ctx, analysis); err != nil {
		t.Fatalf("create analysis: %v", err)
	}
	analysis.Labels = []string{"calm"}
	if err := analyses.Update(ctx, analysis); err != nil {
		t.Fatalf("update analysis: %v", err)
	}

	alert := &domain.Alert{InfantID: &infant.ID, RuleType: "upload_failed", Severity: "low", Copy: "Please retry the upload."}
	if err := alerts.Create(ctx, alert); err != nil {
		t.Fatalf("create alert: %v", err)
	}
	alert.Severity = "medium"
	if err := alerts.Update(ctx, alert); err != nil {
		t.Fatalf("update alert: %v", err)
	}

	event := &domain.OutboxEvent{EventType: "alert.created", Payload: []byte(`{"alert_id":"placeholder"}`), Status: "pending"}
	if err := outbox.Create(ctx, event); err != nil {
		t.Fatalf("create outbox event: %v", err)
	}
	event.Status = "delivered"
	if err := outbox.Update(ctx, event); err != nil {
		t.Fatalf("update outbox event: %v", err)
	}

	notification := &domain.Notification{AlertID: &alert.ID, OutboxEventID: &event.ID, Status: "pending"}
	if err := notifications.Create(ctx, notification); err != nil {
		t.Fatalf("create notification: %v", err)
	}
	notification.Status = "sent"
	if err := notifications.Update(ctx, notification); err != nil {
		t.Fatalf("update notification: %v", err)
	}

	command := "ack"
	feedback := &domain.Feedback{AlertID: &alert.ID, CaregiverID: &caregivers[0].ID, Command: &command}
	if err := feedbackRepo.Create(ctx, feedback); err != nil {
		t.Fatalf("create feedback: %v", err)
	}
	note := "noted"
	feedback.Note = &note
	if err := feedbackRepo.Update(ctx, feedback); err != nil {
		t.Fatalf("update feedback: %v", err)
	}

	dueAt := time.Now().UTC().Add(time.Hour)
	reminder := &domain.Reminder{InfantID: &infant.ID, CaregiverID: &caregivers[1].ID, ReminderType: "check_in", DueAt: dueAt, Status: "pending"}
	if err := reminders.Create(ctx, reminder); err != nil {
		t.Fatalf("create reminder: %v", err)
	}
	reminder.Status = "done"
	if err := reminders.Update(ctx, reminder); err != nil {
		t.Fatalf("update reminder: %v", err)
	}

	deleteInOrder(t, ctx, reminder.ID, feedback.ID, notification.ID, event.ID, alert.ID, analysis.ID, upload.ID, clip.ID, infant.ID, caregivers[0].ID, caregivers[1].ID, reminders, feedbackRepo, notifications, outbox, alerts, analyses, uploads, clips, infants, caregiverRepo)
}

func assertGetList(t *testing.T, get func() (string, error), want string) {
	t.Helper()
	got, err := get()
	if err != nil {
		t.Fatalf("get returned error: %v", err)
	}
	if got != want {
		t.Fatalf("get value = %q, want %q", got, want)
	}
}

func deleteInOrder(t *testing.T, ctx context.Context, reminderID, feedbackID, notificationID, eventID, alertID, analysisID, uploadID, clipID, infantID, caregiverOneID, caregiverTwoID string, reminders *ReminderRepository, feedback *FeedbackRepository, notifications *NotificationRepository, outbox *OutboxRepository, alerts *AlertRepository, analyses *AnalysisRepository, uploads *UploadRepository, clips *ClipRepository, infants *InfantRepository, caregivers *CaregiverRepository) {
	t.Helper()

	steps := []struct {
		name string
		id   string
		fn   func(context.Context, string) error
	}{
		{"reminder", reminderID, reminders.Delete},
		{"feedback", feedbackID, feedback.Delete},
		{"notification", notificationID, notifications.Delete},
		{"outbox", eventID, outbox.Delete},
		{"alert", alertID, alerts.Delete},
		{"analysis", analysisID, analyses.Delete},
		{"upload", uploadID, uploads.Delete},
		{"clip", clipID, clips.Delete},
		{"infant", infantID, infants.Delete},
		{"caregiver one", caregiverOneID, caregivers.Delete},
		{"caregiver two", caregiverTwoID, caregivers.Delete},
	}

	for _, step := range steps {
		if err := step.fn(ctx, step.id); err != nil {
			t.Fatalf("delete %s: %v", step.name, err)
		}
	}

	if _, err := infants.GetByID(ctx, infantID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("get deleted infant err = %v, want sql.ErrNoRows", err)
	}
}
