package feedback

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/AI-Joe/coo/internal/domain"
	"github.com/AI-Joe/coo/internal/repository"
)

type infantRepository interface {
	List(context.Context) ([]*domain.Infant, error)
}

type caregiverRepository interface {
	Create(context.Context, *domain.Caregiver) error
	List(context.Context) ([]*domain.Caregiver, error)
}

type feedbackRepository interface {
	Create(context.Context, *domain.Feedback) error
}

type reminderRepository interface {
	Create(context.Context, *domain.Reminder) error
	GetByID(context.Context, string) (*domain.Reminder, error)
	Update(context.Context, *domain.Reminder) error
}

type alertRepository interface {
	Acknowledge(context.Context, string) error
	Reject(context.Context, string) error
	Snooze(context.Context, string, time.Time) error
}

type Handler struct {
	infantRepo    infantRepository
	caregiverRepo caregiverRepository
	feedbackRepo  feedbackRepository
	reminderRepo  reminderRepository
	alertRepo     alertRepository
}

func NewHandler(infantRepo *repository.InfantRepository, caregiverRepo *repository.CaregiverRepository, feedbackRepo *repository.FeedbackRepository, reminderRepo *repository.ReminderRepository, alertRepo *repository.AlertRepository) *Handler {
	return &Handler{infantRepo: infantRepo, caregiverRepo: caregiverRepo, feedbackRepo: feedbackRepo, reminderRepo: reminderRepo, alertRepo: alertRepo}
}

func (h *Handler) Handle(ctx context.Context, sender string, cmd *Command) (string, error) {
	if cmd == nil {
		return "I could not read that command. Send HELP for options.", errors.New("nil command")
	}

	switch cmd.Name {
	case "HELP":
		return h.HandleHELP(ctx, sender, cmd)
	case "FEED":
		return h.HandleFEED(ctx, sender, cmd)
	case "DIAPER":
		return h.HandleDIAPER(ctx, sender, cmd)
	case "REMIND":
		return h.HandleREMIND(ctx, sender, cmd)
	case "DONE":
		return h.HandleDONE(ctx, sender, cmd)
	case "NO":
		return h.HandleNO(ctx, sender, cmd)
	case "SNOOZE":
		return h.HandleSNOOZE(ctx, sender, cmd)
	default:
		return "I did not recognize that command. Send HELP for options.", fmt.Errorf("unknown command %q", cmd.Name)
	}
}

func (h *Handler) HandleHELP(ctx context.Context, sender string, cmd *Command) (string, error) {
	return HelpText, nil
}

func (h *Handler) HandleFEED(ctx context.Context, sender string, cmd *Command) (string, error) {
	caregiver, err := h.ensureCaregiver(ctx, sender)
	if err != nil {
		return "I could not record that feed right now.", err
	}
	if _, err := h.findInfant(ctx, cmd.Args["infant"]); err != nil {
		return "I could not match that infant name.", err
	}
	note := joinParts("type="+cmd.Args["type"], optionalPart("amount", cmd.Args["amount"]), optionalPart("note", cmd.Args["note"]))
	if err := h.createFeedback(ctx, caregiver, cmd.Name, "", note); err != nil {
		return "I could not record that feed right now.", err
	}
	return "Feed recorded.", nil
}

func (h *Handler) HandleDIAPER(ctx context.Context, sender string, cmd *Command) (string, error) {
	caregiver, err := h.ensureCaregiver(ctx, sender)
	if err != nil {
		return "I could not record that diaper update right now.", err
	}
	if _, err := h.findInfant(ctx, cmd.Args["infant"]); err != nil {
		return "I could not match that infant name.", err
	}
	note := joinParts("type="+cmd.Args["type"], optionalPart("note", cmd.Args["note"]))
	if err := h.createFeedback(ctx, caregiver, cmd.Name, "", note); err != nil {
		return "I could not record that diaper update right now.", err
	}
	return "Diaper update recorded.", nil
}

func (h *Handler) HandleREMIND(ctx context.Context, sender string, cmd *Command) (string, error) {
	caregiver, err := h.ensureCaregiver(ctx, sender)
	if err != nil {
		return "I could not create that reminder right now.", err
	}
	infant, err := h.findInfant(ctx, cmd.Args["infant"])
	if err != nil {
		return "I could not match that infant name.", err
	}
	duration, err := time.ParseDuration(cmd.Args["duration"])
	if err != nil || duration <= 0 {
		return "I could not create that reminder right now.", fmt.Errorf("invalid duration %q", cmd.Args["duration"])
	}
	reminder := &domain.Reminder{InfantID: &infant.ID, CaregiverID: &caregiver.ID, ReminderType: cmd.Args["type"], DueAt: time.Now().UTC().Add(duration), Status: "pending"}
	if h.reminderRepo == nil {
		return "I could not create that reminder right now.", errors.New("reminder repository is nil")
	}
	if err := h.reminderRepo.Create(ctx, reminder); err != nil {
		return "I could not create that reminder right now.", err
	}
	return "Reminder set.", nil
}

func (h *Handler) HandleDONE(ctx context.Context, sender string, cmd *Command) (string, error) {
	return h.handleAlertFeedback(ctx, sender, cmd, "note", "Marked done.", h.acknowledgeAlert)
}

func (h *Handler) HandleNO(ctx context.Context, sender string, cmd *Command) (string, error) {
	return h.handleAlertFeedback(ctx, sender, cmd, "correction", "Correction recorded.", h.rejectAlert)
}

func (h *Handler) HandleSNOOZE(ctx context.Context, sender string, cmd *Command) (string, error) {
	minutes, err := strconv.Atoi(cmd.Args["minutes"])
	if err != nil || minutes <= 0 {
		return "I could not record that response right now.", fmt.Errorf("invalid snooze minutes %q", cmd.Args["minutes"])
	}
	duration := time.Duration(minutes) * time.Minute
	return h.handleAlertFeedback(ctx, sender, cmd, "", "Alert snoozed.", func(ctx context.Context, code string) error {
		return h.snoozeAlert(ctx, code, duration)
	})
}

func (h *Handler) handleAlertFeedback(ctx context.Context, sender string, cmd *Command, noteKey string, response string, updateAlert func(context.Context, string) error) (string, error) {
	caregiver, err := h.ensureCaregiver(ctx, sender)
	if err != nil {
		return "I could not record that response right now.", err
	}
	code := cmd.Args["code"]
	note := ""
	if noteKey != "" {
		note = cmd.Args[noteKey]
	}
	if err := h.createFeedback(ctx, caregiver, cmd.Name, code, note); err != nil {
		return "I could not record that response right now.", err
	}
	if err := updateAlert(ctx, code); err != nil {
		return "I recorded your response, but could not update the alert right now.", err
	}
	return response, nil
}

func (h *Handler) ensureCaregiver(ctx context.Context, sender string) (*domain.Caregiver, error) {
	if h.caregiverRepo == nil {
		return nil, errors.New("caregiver repository is nil")
	}
	hash := hashHandle(sender)
	if hash == "" {
		return nil, errors.New("sender is empty")
	}
	caregivers, err := h.caregiverRepo.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, caregiver := range caregivers {
		if caregiver.HandleHash == hash {
			return caregiver, nil
		}
	}
	caregiver := &domain.Caregiver{HandleHash: hash}
	if err := h.caregiverRepo.Create(ctx, caregiver); err != nil {
		return nil, err
	}
	return caregiver, nil
}

func (h *Handler) findInfant(ctx context.Context, name string) (*domain.Infant, error) {
	if h.infantRepo == nil {
		return nil, errors.New("infant repository is nil")
	}
	infants, err := h.infantRepo.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, infant := range infants {
		if strings.EqualFold(infant.Name, name) || infant.ID == name {
			return infant, nil
		}
	}
	return nil, fmt.Errorf("infant %q not found", name)
}

func (h *Handler) createFeedback(ctx context.Context, caregiver *domain.Caregiver, command string, code string, note string) error {
	if h.feedbackRepo == nil {
		return errors.New("feedback repository is nil")
	}
	feedback := &domain.Feedback{CaregiverID: &caregiver.ID, Command: &command}
	if code != "" {
		feedback.Code = &code
		feedback.AlertID = &code
	}
	if strings.TrimSpace(note) != "" {
		feedback.Note = &note
	}
	return h.feedbackRepo.Create(ctx, feedback)
}

func (h *Handler) acknowledgeAlert(ctx context.Context, code string) error {
	if h.alertRepo == nil {
		return errors.New("alert repository is nil")
	}
	return h.alertRepo.Acknowledge(ctx, code)
}

func (h *Handler) rejectAlert(ctx context.Context, code string) error {
	if h.alertRepo == nil {
		return errors.New("alert repository is nil")
	}
	return h.alertRepo.Reject(ctx, code)
}

func (h *Handler) snoozeAlert(ctx context.Context, code string, duration time.Duration) error {
	if h.alertRepo == nil {
		return errors.New("alert repository is nil")
	}
	return h.alertRepo.Snooze(ctx, code, time.Now().UTC().Add(duration))
}

func hashHandle(handle string) string {
	normalized := normalizeHandle(handle)
	if normalized == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

func joinParts(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, "; ")
}

func optionalPart(key, value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	return key + "=" + value
}
