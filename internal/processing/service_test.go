package processing

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/AI-Joe/coo/internal/alerts"
	"github.com/AI-Joe/coo/internal/domain"
	"github.com/AI-Joe/coo/internal/inference"
	"github.com/AI-Joe/coo/internal/tokens"
)

func TestProcessUploadHappyPathCreatesAnalysisAlertOutboxAndCompletesUpload(t *testing.T) {
	svc, repos := newTestService(t)

	if err := svc.ProcessUpload(context.Background(), "upload-1"); err != nil {
		t.Fatalf("ProcessUpload returned error: %v", err)
	}

	if repos.uploads.items["upload-1"].Status != uploadStatusCompleted {
		t.Fatalf("upload status = %q, want completed", repos.uploads.items["upload-1"].Status)
	}
	if got := len(repos.analyses.items); got != 1 {
		t.Fatalf("analysis count = %d, want 1", got)
	}
	analysis := repos.analyses.items[0]
	if analysis.ClipID == nil || *analysis.ClipID != "clip-1" {
		t.Fatalf("analysis clip id = %v, want clip-1", analysis.ClipID)
	}
	if len(analysis.Labels) != 1 || analysis.Labels[0] != "fussiness" {
		t.Fatalf("analysis labels = %v, want [fussiness]", analysis.Labels)
	}
	if got := len(repos.alerts.items); got != 1 {
		t.Fatalf("alert count = %d, want 1", got)
	}
	if repos.alerts.items[0].RuleType != string(alerts.RuleSustainedFussiness) {
		t.Fatalf("alert rule = %q, want sustained fussiness", repos.alerts.items[0].RuleType)
	}
	if got := len(repos.outbox.items); got != 1 {
		t.Fatalf("outbox count = %d, want 1", got)
	}
	if repos.outbox.items[0].EventType != outboxEventAlertReady {
		t.Fatalf("outbox event type = %q, want %q", repos.outbox.items[0].EventType, outboxEventAlertReady)
	}
	var payload map[string]string
	if err := json.Unmarshal(repos.outbox.items[0].Payload, &payload); err != nil {
		t.Fatalf("unmarshal outbox payload: %v", err)
	}
	if payload["recipient"] != "caregiver-1" {
		t.Fatalf("recipient = %q, want caregiver-1", payload["recipient"])
	}
	if payload["copy"] == "" {
		t.Fatalf("copy is empty")
	}
	if !strings.HasPrefix(payload["review_url"], "https://coo.tailnet.test/review/") {
		t.Fatalf("review_url = %q, want Tailscale review URL", payload["review_url"])
	}
}

func TestProcessUploadIdempotentAfterCompleted(t *testing.T) {
	svc, repos := newTestService(t)

	if err := svc.ProcessUpload(context.Background(), "upload-1"); err != nil {
		t.Fatalf("first ProcessUpload returned error: %v", err)
	}
	if err := svc.ProcessUpload(context.Background(), "upload-1"); err != nil {
		t.Fatalf("second ProcessUpload returned error: %v", err)
	}

	if got := len(repos.analyses.items); got != 1 {
		t.Fatalf("analysis count after second call = %d, want 1", got)
	}
	if got := len(repos.alerts.items); got != 1 {
		t.Fatalf("alert count after second call = %d, want 1", got)
	}
	if got := len(repos.outbox.items); got != 1 {
		t.Fatalf("outbox count after second call = %d, want 1", got)
	}
}

func TestProcessUploadInferenceFailureCreatesFailedAnalysisAlert(t *testing.T) {
	svc, repos := newTestService(t)
	svc.inference = failingInference{err: errors.New("provider timeout")}

	err := svc.ProcessUpload(context.Background(), "upload-1")
	if err == nil || !strings.Contains(err.Error(), "provider timeout") {
		t.Fatalf("ProcessUpload error = %v, want provider timeout", err)
	}
	if repos.uploads.items["upload-1"].Status != uploadStatusFailed {
		t.Fatalf("upload status = %q, want failed", repos.uploads.items["upload-1"].Status)
	}
	if got := len(repos.alerts.items); got != 1 {
		t.Fatalf("alert count = %d, want 1", got)
	}
	if repos.alerts.items[0].RuleType != string(alerts.RuleFailedAnalysis) {
		t.Fatalf("alert rule = %q, want failed_analysis", repos.alerts.items[0].RuleType)
	}
	if got := len(repos.outbox.items); got != 1 {
		t.Fatalf("outbox count = %d, want 1", got)
	}
}

func TestProcessUploadStorageFailureCreatesUploadFailureAlert(t *testing.T) {
	svc, repos := newTestService(t)
	svc.storage = fakeStore{existsErr: errors.New("object store unavailable")}

	err := svc.ProcessUpload(context.Background(), "upload-1")
	if err == nil || !strings.Contains(err.Error(), "object store unavailable") {
		t.Fatalf("ProcessUpload error = %v, want object store unavailable", err)
	}
	if repos.uploads.items["upload-1"].Status != uploadStatusFailed {
		t.Fatalf("upload status = %q, want failed", repos.uploads.items["upload-1"].Status)
	}
	if got := len(repos.alerts.items); got != 1 {
		t.Fatalf("alert count = %d, want 1", got)
	}
	if repos.alerts.items[0].RuleType != string(alerts.RuleUploadFailure) {
		t.Fatalf("alert rule = %q, want upload_failure", repos.alerts.items[0].RuleType)
	}
	if got := len(repos.outbox.items); got != 1 {
		t.Fatalf("outbox count = %d, want 1", got)
	}
	if got := len(repos.analyses.items); got != 0 {
		t.Fatalf("analysis count = %d, want 0", got)
	}
}

type testRepos struct {
	clips      *fakeClipRepo
	uploads    *fakeUploadRepo
	caregivers *fakeCaregiverRepo
	analyses   *fakeAnalysisRepo
	alerts     *fakeAlertRepo
	outbox     *fakeOutboxRepo
}

func newTestService(t *testing.T) (*Service, testRepos) {
	t.Helper()

	infantID := "infant-1"
	contentType := "video/mp4"
	sizeBytes := int64(1234)
	checksum := "sha256:test"
	clipID := "clip-1"
	repos := testRepos{
		clips: &fakeClipRepo{items: map[string]*domain.Clip{
			clipID: {
				ID:          clipID,
				InfantID:    &infantID,
				ObjectKey:   "clips/test.mp4",
				ContentType: &contentType,
				SizeBytes:   &sizeBytes,
				Checksum:    &checksum,
			},
		}},
		uploads: &fakeUploadRepo{items: map[string]*domain.Upload{
			"upload-1": {ID: "upload-1", ClipID: &clipID, Status: uploadStatusPending},
		}},
		caregivers: &fakeCaregiverRepo{items: []*domain.Caregiver{{ID: "caregiver-1"}}},
		analyses:   &fakeAnalysisRepo{},
		alerts:     &fakeAlertRepo{},
		outbox:     &fakeOutboxRepo{},
	}

	return &Service{
		clipRepo:      repos.clips,
		uploadRepo:    repos.uploads,
		caregiverRepo: repos.caregivers,
		analysisRepo:  repos.analyses,
		alertRepo:     repos.alerts,
		alertEngine:   alerts.NewEngine("UTC"),
		outboxRepo:    repos.outbox,
		inference:     inference.NewStubProvider(),
		storage:       fakeStore{exists: true},
		tokens:        tokens.New("secret"),
		reviewBaseURL: "https://coo.tailnet.test",
	}, repos
}

type fakeClipRepo struct {
	items map[string]*domain.Clip
}

func (r *fakeClipRepo) GetByID(_ context.Context, id string) (*domain.Clip, error) {
	clip, ok := r.items[id]
	if !ok {
		return nil, errors.New("clip not found")
	}
	copy := *clip
	return &copy, nil
}

type fakeUploadRepo struct {
	items map[string]*domain.Upload
}

func (r *fakeUploadRepo) GetByID(_ context.Context, id string) (*domain.Upload, error) {
	upload, ok := r.items[id]
	if !ok {
		return nil, errors.New("upload not found")
	}
	copy := *upload
	return &copy, nil
}

func (r *fakeUploadRepo) Update(_ context.Context, upload *domain.Upload) error {
	copy := *upload
	r.items[upload.ID] = &copy
	return nil
}

type fakeCaregiverRepo struct {
	items []*domain.Caregiver
}

func (r *fakeCaregiverRepo) List(context.Context) ([]*domain.Caregiver, error) {
	return r.items, nil
}

type fakeAnalysisRepo struct {
	items []*domain.Analysis
}

func (r *fakeAnalysisRepo) Create(_ context.Context, analysis *domain.Analysis) error {
	copy := *analysis
	copy.ID = "analysis-" + string(rune('1'+len(r.items)))
	r.items = append(r.items, &copy)
	analysis.ID = copy.ID
	return nil
}

type fakeAlertRepo struct {
	items []*domain.Alert
}

func (r *fakeAlertRepo) Create(_ context.Context, alert *domain.Alert) error {
	copy := *alert
	copy.ID = "alert-" + string(rune('1'+len(r.items)))
	r.items = append(r.items, &copy)
	alert.ID = copy.ID
	return nil
}

type fakeOutboxRepo struct {
	items []*domain.OutboxEvent
}

func (r *fakeOutboxRepo) Create(_ context.Context, event *domain.OutboxEvent) error {
	copy := *event
	copy.ID = "outbox-" + string(rune('1'+len(r.items)))
	r.items = append(r.items, &copy)
	event.ID = copy.ID
	return nil
}

type failingInference struct {
	err error
}

func (f failingInference) Analyze(context.Context, inference.AnalysisInput) (*inference.AnalysisResult, error) {
	return nil, f.err
}

func (f failingInference) Capabilities() []inference.Capability {
	return []inference.Capability{inference.CapabilityText}
}

type fakeStore struct {
	exists    bool
	existsErr error
}

func (s fakeStore) Put(context.Context, string, io.Reader, int64, string) error {
	return nil
}

func (s fakeStore) Get(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("not implemented")
}

func (s fakeStore) Delete(context.Context, string) error {
	return nil
}

func (s fakeStore) Exists(context.Context, string) (bool, error) {
	return s.exists, s.existsErr
}
