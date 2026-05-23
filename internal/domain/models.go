package domain

import "time"

type Infant struct {
	ID          string
	Name        string
	DateOfBirth *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Caregiver struct {
	ID         string
	HandleHash string
	Label      *string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type Clip struct {
	ID          string
	InfantID    *string
	ObjectKey   string
	ContentType *string
	SizeBytes   *int64
	Checksum    *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time
}

type Upload struct {
	ID           string
	ClipID       *string
	CaregiverID  *string
	TokenHash    *string
	Status       string
	ErrorMessage *string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type TokenRecord struct {
	ID          string
	Scope       string
	Hash        string
	UploadID    *string
	CaregiverID *string
	Used        bool
	ExpiresAt   time.Time
	CreatedAt   time.Time
}

type Analysis struct {
	ID                      string
	ClipID                  *string
	Labels                  []string
	ObservedDurationSeconds *int
	Confidence              *float64
	Summary                 *string
	Provider                *string
	RawMediaRemote          bool
	AdvisoryOnly            bool
	CreatedAt               time.Time
	UpdatedAt               time.Time
}

type Alert struct {
	ID              string
	InfantID        *string
	RuleType        string
	Severity        string
	Copy            string
	Status          string
	SuppressionKey  *string
	SuppressedUntil *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type Notification struct {
	ID            string
	AlertID       *string
	OutboxEventID *string
	Status        string
	DeliveredAt   *time.Time
	FailedAt      *time.Time
	RetryCount    int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Feedback struct {
	ID          string
	AlertID     *string
	CaregiverID *string
	Command     *string
	Code        *string
	Note        *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type OutboxEvent struct {
	ID          string
	EventType   string
	Payload     []byte
	Status      string
	RetryCount  int
	NextRetryAt *time.Time
	DeliveredAt *time.Time
	FailedAt    *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Reminder struct {
	ID           string
	InfantID     *string
	CaregiverID  *string
	ReminderType string
	DueAt        time.Time
	Status       string
	SnoozedUntil *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
