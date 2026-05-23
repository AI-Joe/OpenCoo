package notifications

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"text/template"

	"github.com/AI-Joe/coo/internal/domain"
)

const (
	EventTypeAlert    = "alert.notification"
	EventTypeReminder = "reminder.notification"
)

var (
	alertTemplate    = template.Must(template.New("alert").Parse("Alert: {{.Copy}}. Review: {{.ReviewURL}}"))
	reminderTemplate = template.Must(template.New("reminder").Parse("Reminder: {{.ReminderType}} due at {{.DueTime}}"))
)

func RenderMessage(event *domain.OutboxEvent) (Message, error) {
	switch event.EventType {
	case EventTypeAlert, "alert.created":
		var payload struct {
			Recipient string `json:"recipient"`
			Copy      string `json:"copy"`
			ReviewURL string `json:"review_url"`
		}
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			return Message{}, err
		}
		body, err := render(alertTemplate, payload)
		if err != nil {
			return Message{}, err
		}
		return Message{Recipient: payload.Recipient, Body: body}, validateMessage(payload.Recipient, body)
	case EventTypeReminder, "reminder.due":
		var payload struct {
			Recipient    string `json:"recipient"`
			ReminderType string `json:"reminder_type"`
			DueTime      string `json:"due_time"`
		}
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			return Message{}, err
		}
		body, err := render(reminderTemplate, payload)
		if err != nil {
			return Message{}, err
		}
		return Message{Recipient: payload.Recipient, Body: body}, validateMessage(payload.Recipient, body)
	default:
		return Message{}, errors.New("unsupported notification event type")
	}
}

func render(tmpl *template.Template, data any) (string, error) {
	var body bytes.Buffer
	if err := tmpl.Execute(&body, data); err != nil {
		return "", err
	}
	return body.String(), nil
}

func validateMessage(recipient, body string) error {
	if strings.TrimSpace(recipient) == "" {
		return errors.New("message recipient is required")
	}
	if strings.TrimSpace(body) == "" {
		return errors.New("message body is required")
	}
	return nil
}
