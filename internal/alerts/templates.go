package alerts

import (
	"bytes"
	"fmt"
	"text/template"
	"time"
)

const (
	sustainedFussinessCopy = "Sustained fussiness detected for {{.Duration}}. Consider checking on the baby."
	failedAnalysisCopy     = "Analysis could not be completed. The clip is stored for review."
	uploadFailureCopy      = "Upload processing failed. Please try again or check the system status."
	reminderOverdueCopy    = "Reminder overdue: {{.ReminderType}} was due at {{.DueTime}}."
)

var copyTemplates = map[RuleType]*template.Template{
	RuleSustainedFussiness: template.Must(template.New(string(RuleSustainedFussiness)).Parse(sustainedFussinessCopy)),
	RuleFailedAnalysis:     template.Must(template.New(string(RuleFailedAnalysis)).Parse(failedAnalysisCopy)),
	RuleUploadFailure:      template.Must(template.New(string(RuleUploadFailure)).Parse(uploadFailureCopy)),
	RuleReminderOverdue:    template.Must(template.New(string(RuleReminderOverdue)).Parse(reminderOverdueCopy)),
}

type copyData struct {
	Duration     string
	ReminderType string
	DueTime      string
}

func renderCopy(ruleType RuleType, data copyData) (string, error) {
	tmpl, ok := copyTemplates[ruleType]
	if !ok {
		return "", fmt.Errorf("missing alert copy template for rule type: %s", ruleType)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func formatDuration(seconds int) string {
	return (time.Duration(seconds) * time.Second).String()
}

func formatDueTime(dueAt time.Time, timezone string) string {
	location, err := time.LoadLocation(timezone)
	if err != nil {
		location = time.UTC
	}
	return dueAt.In(location).Format("2006-01-02 15:04 MST")
}
