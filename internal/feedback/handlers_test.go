package feedback

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AI-Joe/coo/internal/domain"
)

func TestAllowlistMiddlewareAllowsKnownSender(t *testing.T) {
	nextCalled := false
	middleware := AllowlistMiddleware([]string{"caregiver@example.com"})
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodPost, "/feedback", nil)
	req.Header.Set(senderHeader, " Caregiver@Example.com ")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if !nextCalled {
		t.Fatal("next handler was not called")
	}
}

func TestAllowlistMiddlewareRejectsUnknownSender(t *testing.T) {
	nextCalled := false
	middleware := AllowlistMiddleware([]string{"caregiver@example.com"})
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	}))

	req := httptest.NewRequest(http.MethodPost, "/feedback", nil)
	req.Header.Set(senderHeader, "unknown@example.com")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	if nextCalled {
		t.Fatal("next handler was called")
	}
}

func TestHandleDONECreatesFeedbackRecord(t *testing.T) {
	ctx := context.Background()
	caregivers := &fakeCaregiverRepo{}
	feedbacks := &fakeFeedbackRepo{}
	alerts := &fakeAlertRepo{alerts: map[string]*domain.Alert{"alert-1": {ID: "alert-1", RuleType: "overdue_reminder", Severity: "info", Copy: "Reminder is overdue."}}}
	handler := &Handler{caregiverRepo: caregivers, feedbackRepo: feedbacks, alertRepo: alerts}
	cmd, err := Parse("DONE alert-1 back asleep")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	response, err := handler.HandleDONE(ctx, "caregiver@example.com", cmd)
	if err != nil {
		t.Fatalf("HandleDONE error = %v", err)
	}
	if response != "Marked done." {
		t.Fatalf("response = %q", response)
	}
	if len(feedbacks.created) != 1 {
		t.Fatalf("created feedback count = %d, want 1", len(feedbacks.created))
	}
	created := feedbacks.created[0]
	if created.Command == nil || *created.Command != "DONE" {
		t.Fatalf("feedback command = %v, want DONE", created.Command)
	}
	if created.Code == nil || *created.Code != "alert-1" {
		t.Fatalf("feedback code = %v, want alert-1", created.Code)
	}
	if created.Note == nil || *created.Note != "back asleep" {
		t.Fatalf("feedback note = %v, want back asleep", created.Note)
	}
	if created.CaregiverID == nil || *created.CaregiverID == "" {
		t.Fatalf("feedback caregiver id was not set")
	}
	if alerts.acknowledged != 1 {
		t.Fatalf("alert acknowledgements = %d, want 1", alerts.acknowledged)
	}
	if alerts.alerts["alert-1"].Status != "acknowledged" {
		t.Fatalf("alert status = %q, want acknowledged", alerts.alerts["alert-1"].Status)
	}
}

func TestHandleSNOOZEUpdatesAlert(t *testing.T) {
	ctx := context.Background()
	alert := &domain.Alert{ID: "alert-1", RuleType: "overdue_reminder", Severity: "info", Copy: "Reminder is overdue."}
	alerts := &fakeAlertRepo{alerts: map[string]*domain.Alert{"alert-1": alert}}
	feedbacks := &fakeFeedbackRepo{}
	handler := &Handler{caregiverRepo: &fakeCaregiverRepo{}, feedbackRepo: feedbacks, alertRepo: alerts}
	cmd, err := Parse("SNOOZE alert-1 20")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	before := time.Now().UTC().Add(19 * time.Minute)
	response, err := handler.HandleSNOOZE(ctx, "caregiver@example.com", cmd)
	after := time.Now().UTC().Add(21 * time.Minute)
	if err != nil {
		t.Fatalf("HandleSNOOZE error = %v", err)
	}
	if response != "Alert snoozed." {
		t.Fatalf("response = %q", response)
	}
	if len(feedbacks.created) != 1 {
		t.Fatalf("created feedback count = %d, want 1", len(feedbacks.created))
	}
	if alerts.snoozed != 1 {
		t.Fatalf("alert snoozes = %d, want 1", alerts.snoozed)
	}
	if alert.SuppressedUntil == nil {
		t.Fatal("SuppressedUntil was nil")
	}
	if alert.SuppressedUntil.Before(before) || alert.SuppressedUntil.After(after) {
		t.Fatalf("SuppressedUntil = %s, want between %s and %s", alert.SuppressedUntil, before, after)
	}
}

type fakeCaregiverRepo struct {
	items []*domain.Caregiver
}

func (r *fakeCaregiverRepo) Create(ctx context.Context, caregiver *domain.Caregiver) error {
	if caregiver.ID == "" {
		caregiver.ID = "caregiver-1"
	}
	r.items = append(r.items, caregiver)
	return nil
}

func (r *fakeCaregiverRepo) List(ctx context.Context) ([]*domain.Caregiver, error) {
	return r.items, nil
}

type fakeFeedbackRepo struct {
	created []*domain.Feedback
}

func (r *fakeFeedbackRepo) Create(ctx context.Context, feedback *domain.Feedback) error {
	r.created = append(r.created, feedback)
	return nil
}

type fakeReminderRepo struct {
	reminders map[string]*domain.Reminder
	created   []*domain.Reminder
	updated   int
}

func (r *fakeReminderRepo) Create(ctx context.Context, reminder *domain.Reminder) error {
	r.created = append(r.created, reminder)
	return nil
}

func (r *fakeReminderRepo) GetByID(ctx context.Context, id string) (*domain.Reminder, error) {
	return r.reminders[id], nil
}

func (r *fakeReminderRepo) Update(ctx context.Context, reminder *domain.Reminder) error {
	r.updated++
	r.reminders[reminder.ID] = reminder
	return nil
}

type fakeAlertRepo struct {
	alerts       map[string]*domain.Alert
	acknowledged int
	rejected     int
	snoozed      int
}

func (r *fakeAlertRepo) Acknowledge(ctx context.Context, id string) error {
	r.acknowledged++
	if alert := r.alerts[id]; alert != nil {
		alert.Status = "acknowledged"
	}
	return nil
}

func (r *fakeAlertRepo) Reject(ctx context.Context, id string) error {
	r.rejected++
	if alert := r.alerts[id]; alert != nil {
		alert.Status = "rejected"
	}
	return nil
}

func (r *fakeAlertRepo) Snooze(ctx context.Context, id string, suppressedUntil time.Time) error {
	r.snoozed++
	if alert := r.alerts[id]; alert != nil {
		until := suppressedUntil.UTC()
		alert.SuppressedUntil = &until
	}
	return nil
}
