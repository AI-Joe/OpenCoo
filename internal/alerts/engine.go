package alerts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

type RuleType string

const (
	RuleSustainedFussiness RuleType = "sustained_fussiness"
	RuleFailedAnalysis     RuleType = "failed_analysis"
	RuleUploadFailure      RuleType = "upload_failure"
	RuleReminderOverdue    RuleType = "reminder_overdue"
)

const (
	severityCheck       = "check"
	severityWarning     = "warning"
	suppressionWindow   = 30 * time.Minute
	fussinessThreshold  = 600
	reminderGracePeriod = 15 * time.Minute
	defaultEngineZone   = "UTC"
)

type Alert struct {
	ID              string
	InfantID        string
	RuleType        RuleType
	Severity        string
	Copy            string
	SuppressionKey  string
	SuppressedUntil *time.Time
	CreatedAt       time.Time
}

type EvaluationInput struct {
	InfantID        string
	RuleType        RuleType
	SourceID        string
	Label           string
	DurationSeconds int
	ErrorMessage    string
	ReminderType    string
	DueAt           *time.Time
}

type Engine struct {
	timezone     string
	suppressions map[string]time.Time // in-memory suppression cache
	mu           sync.RWMutex
}

func NewEngine(timezone string) *Engine {
	if strings.TrimSpace(timezone) == "" {
		timezone = defaultEngineZone
	}
	return &Engine{
		timezone:     timezone,
		suppressions: make(map[string]time.Time),
	}
}

func (e *Engine) Evaluate(ctx context.Context, input EvaluationInput) (*Alert, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	suppressionKey := buildSuppressionKey(input)
	alert, err := e.evaluate(input, now, suppressionKey)
	if err != nil || alert == nil {
		return alert, err
	}

	if e.reserveSuppression(suppressionKey, now, *alert.SuppressedUntil) {
		return nil, nil
	}
	return alert, nil
}

func (e *Engine) evaluate(input EvaluationInput, now time.Time, suppressionKey string) (*Alert, error) {
	severity := ""
	data := copyData{}

	switch input.RuleType {
	case RuleSustainedFussiness:
		label := strings.ToLower(strings.TrimSpace(input.Label))
		if label != "crying" && label != "fussiness" {
			return nil, nil
		}
		if input.DurationSeconds < fussinessThreshold {
			return nil, nil
		}
		severity = severityCheck
		data.Duration = formatDuration(input.DurationSeconds)
	case RuleFailedAnalysis:
		if strings.TrimSpace(input.ErrorMessage) == "" {
			return nil, nil
		}
		severity = severityWarning
	case RuleUploadFailure:
		if strings.TrimSpace(input.ErrorMessage) == "" {
			return nil, nil
		}
		severity = severityWarning
	case RuleReminderOverdue:
		if input.DueAt == nil {
			return nil, nil
		}
		if now.Sub(input.DueAt.UTC()) < reminderGracePeriod {
			return nil, nil
		}
		severity = severityCheck
		data.ReminderType = strings.TrimSpace(input.ReminderType)
		data.DueTime = formatDueTime(*input.DueAt, e.timezone)
	default:
		return nil, fmt.Errorf("unknown alert rule type: %s", input.RuleType)
	}

	copy, err := renderCopy(input.RuleType, data)
	if err != nil {
		return nil, err
	}

	suppressedUntil := now.Add(suppressionWindow)
	return &Alert{
		ID:              alertID(input, now),
		InfantID:        input.InfantID,
		RuleType:        input.RuleType,
		Severity:        severity,
		Copy:            copy,
		SuppressionKey:  suppressionKey,
		SuppressedUntil: &suppressedUntil,
		CreatedAt:       now,
	}, nil
}

func (e *Engine) reserveSuppression(key string, now time.Time, suppressedUntil time.Time) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	for cachedKey, cachedUntil := range e.suppressions {
		if !now.Before(cachedUntil) {
			delete(e.suppressions, cachedKey)
		}
	}

	if currentUntil, ok := e.suppressions[key]; ok && now.Before(currentUntil) {
		e.suppressions[key] = now.Add(suppressionWindow).UTC()
		return true
	}

	e.suppressions[key] = suppressedUntil.UTC()
	return false
}

func buildSuppressionKey(input EvaluationInput) string {
	return input.InfantID + ":" + string(input.RuleType) + ":" + input.SourceID
}

func alertID(input EvaluationInput, createdAt time.Time) string {
	material := buildSuppressionKey(input) + ":" + strconv.FormatInt(createdAt.UnixNano(), 10)
	sum := sha256.Sum256([]byte(material))
	return hex.EncodeToString(sum[:])
}
