package alerts

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestEngineEvaluateRules(t *testing.T) {
	now := time.Now().UTC()
	due15 := now.Add(-15 * time.Minute)
	due14 := now.Add(-14 * time.Minute)

	tests := []struct {
		name      string
		input     EvaluationInput
		wantAlert bool
		severity  string
	}{
		{
			name: "fussiness 600s alerts",
			input: EvaluationInput{
				InfantID:        "infant-1",
				RuleType:        RuleSustainedFussiness,
				SourceID:        "analysis-600",
				Label:           "fussiness",
				DurationSeconds: 600,
			},
			wantAlert: true,
			severity:  severityCheck,
		},
		{
			name: "fussiness 599s nil",
			input: EvaluationInput{
				InfantID:        "infant-1",
				RuleType:        RuleSustainedFussiness,
				SourceID:        "analysis-599",
				Label:           "fussiness",
				DurationSeconds: 599,
			},
			wantAlert: false,
		},
		{
			name: "failed analysis alerts",
			input: EvaluationInput{
				InfantID:     "infant-1",
				RuleType:     RuleFailedAnalysis,
				SourceID:     "analysis-failed",
				ErrorMessage: "provider timeout",
			},
			wantAlert: true,
			severity:  severityWarning,
		},
		{
			name: "upload failure alerts",
			input: EvaluationInput{
				InfantID:     "infant-1",
				RuleType:     RuleUploadFailure,
				SourceID:     "upload-failed",
				ErrorMessage: "object store error",
			},
			wantAlert: true,
			severity:  severityWarning,
		},
		{
			name: "reminder 15min overdue alerts",
			input: EvaluationInput{
				InfantID:     "infant-1",
				RuleType:     RuleReminderOverdue,
				SourceID:     "reminder-15",
				ReminderType: "feeding",
				DueAt:        &due15,
			},
			wantAlert: true,
			severity:  severityCheck,
		},
		{
			name: "reminder 14min overdue nil",
			input: EvaluationInput{
				InfantID:     "infant-1",
				RuleType:     RuleReminderOverdue,
				SourceID:     "reminder-14",
				ReminderType: "feeding",
				DueAt:        &due14,
			},
			wantAlert: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := NewEngine("America/Los_Angeles")
			alert, err := engine.Evaluate(context.Background(), tt.input)
			if err != nil {
				t.Fatalf("Evaluate returned error: %v", err)
			}
			if tt.wantAlert && alert == nil {
				t.Fatal("Evaluate returned nil alert")
			}
			if !tt.wantAlert && alert != nil {
				t.Fatalf("Evaluate returned alert = %+v, want nil", alert)
			}
			if alert == nil {
				return
			}
			if alert.CreatedAt.Location() != time.UTC {
				t.Fatalf("CreatedAt location = %v, want UTC", alert.CreatedAt.Location())
			}
			if alert.Severity != tt.severity {
				t.Fatalf("Severity = %q, want %q", alert.Severity, tt.severity)
			}
			if alert.SuppressionKey != buildSuppressionKey(tt.input) {
				t.Fatalf("SuppressionKey = %q, want %q", alert.SuppressionKey, buildSuppressionKey(tt.input))
			}
			if alert.SuppressedUntil == nil || alert.SuppressedUntil.Sub(alert.CreatedAt) != suppressionWindow {
				t.Fatalf("SuppressedUntil = %v, CreatedAt = %v", alert.SuppressedUntil, alert.CreatedAt)
			}
			if strings.TrimSpace(alert.Copy) == "" {
				t.Fatal("Copy is empty")
			}
		})
	}
}

func TestEngineEvaluateSuppressesDuplicatesWithinThirtyMinutes(t *testing.T) {
	engine := NewEngine("UTC")
	input := EvaluationInput{
		InfantID:        "infant-1",
		RuleType:        RuleSustainedFussiness,
		SourceID:        "analysis-duplicate",
		Label:           "crying",
		DurationSeconds: 600,
	}

	first, err := engine.Evaluate(context.Background(), input)
	if err != nil {
		t.Fatalf("first Evaluate returned error: %v", err)
	}
	if first == nil {
		t.Fatal("first Evaluate returned nil alert")
	}

	second, err := engine.Evaluate(context.Background(), input)
	if err != nil {
		t.Fatalf("second Evaluate returned error: %v", err)
	}
	if second != nil {
		t.Fatalf("second Evaluate returned alert = %+v, want nil", second)
	}
}

func TestEngineEvaluateSuppressesConcurrentDuplicates(t *testing.T) {
	engine := NewEngine("UTC")
	input := EvaluationInput{
		InfantID:        "infant-1",
		RuleType:        RuleSustainedFussiness,
		SourceID:        "analysis-concurrent",
		Label:           "crying",
		DurationSeconds: 600,
	}

	const workers = 64
	var wg sync.WaitGroup
	alerts := make(chan *Alert, workers)
	errs := make(chan error, workers)
	for range workers {
		wg.Go(func() {
			alert, err := engine.Evaluate(context.Background(), input)
			if err != nil {
				errs <- err
				return
			}
			alerts <- alert
		})
	}
	wg.Wait()
	close(alerts)
	close(errs)

	for err := range errs {
		t.Fatalf("Evaluate returned error: %v", err)
	}
	alertCount := 0
	for alert := range alerts {
		if alert != nil {
			alertCount++
		}
	}
	if alertCount != 1 {
		t.Fatalf("alert count = %d, want 1", alertCount)
	}
}

func TestReminderCopyRendersEngineTimezone(t *testing.T) {
	dueAt := time.Now().UTC().Add(-15 * time.Minute)
	engine := NewEngine("America/Los_Angeles")
	alert, err := engine.Evaluate(context.Background(), EvaluationInput{
		InfantID:     "infant-1",
		RuleType:     RuleReminderOverdue,
		SourceID:     "reminder-timezone",
		ReminderType: "nap",
		DueAt:        &dueAt,
	})
	if err != nil {
		t.Fatalf("Evaluate returned error: %v", err)
	}
	if alert == nil {
		t.Fatal("Evaluate returned nil alert")
	}
	location, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatalf("LoadLocation returned error: %v", err)
	}
	expectedDueTime := dueAt.In(location).Format("2006-01-02 15:04 MST")
	if !strings.Contains(alert.Copy, expectedDueTime) {
		t.Fatalf("Copy = %q, want rendered Los Angeles time", alert.Copy)
	}
}

func TestAlertCopyContainsNoBannedDiagnosisTerms(t *testing.T) {
	dueAt := time.Now().UTC().Add(-15 * time.Minute)
	engine := NewEngine("UTC")
	inputs := []EvaluationInput{
		{InfantID: "infant-1", RuleType: RuleSustainedFussiness, SourceID: "copy-fussiness", Label: "fussiness", DurationSeconds: 600},
		{InfantID: "infant-1", RuleType: RuleFailedAnalysis, SourceID: "copy-analysis", ErrorMessage: "error"},
		{InfantID: "infant-1", RuleType: RuleUploadFailure, SourceID: "copy-upload", ErrorMessage: "error"},
		{InfantID: "infant-1", RuleType: RuleReminderOverdue, SourceID: "copy-reminder", ReminderType: "feeding", DueAt: &dueAt},
	}
	banned := []string{"gas", "colic", "reflux", "fever", "sick", "diagnosis", "disease"}

	for _, input := range inputs {
		alert, err := engine.Evaluate(context.Background(), input)
		if err != nil {
			t.Fatalf("Evaluate(%s) returned error: %v", input.RuleType, err)
		}
		if alert == nil {
			t.Fatalf("Evaluate(%s) returned nil alert", input.RuleType)
		}
		copy := strings.ToLower(alert.Copy)
		for _, term := range banned {
			if strings.Contains(copy, term) {
				t.Fatalf("copy for %s contains banned term %q: %q", input.RuleType, term, alert.Copy)
			}
		}
	}
}
