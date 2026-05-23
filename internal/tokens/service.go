package tokens

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/AI-Joe/coo/internal/domain"
)

const (
	ScopeUpload   = "upload"
	ScopeReview   = "review"
	ScopeFeedback = "feedback"

	uploadTTL   = 30 * time.Minute
	reviewTTL   = 30 * time.Minute
	feedbackTTL = 24 * time.Hour
)

var (
	ErrInvalidToken  = errors.New("invalid token")
	ErrExpiredToken  = errors.New("token expired")
	ErrScopeMismatch = errors.New("token scope mismatch")
	ErrTokenUsed     = errors.New("upload token already used")
)

type TokenService struct {
	secret []byte
	repo   TokenRepository
	now    func() time.Time
}

type TokenRepository interface {
	Create(ctx context.Context, token *domain.TokenRecord) error
	GetByHash(ctx context.Context, hash string) (*domain.TokenRecord, error)
	MarkUsed(ctx context.Context, hash string) error
	DeleteExpired(ctx context.Context, now time.Time) error
}

type TokenClaims struct {
	Scope       string    `json:"scope"`
	CaregiverID string    `json:"caregiver_id"`
	UploadID    string    `json:"upload_id"`
	ExpiresAt   time.Time `json:"expires_at"`
}

func New(secret string) *TokenService {
	return NewWithClock([]byte(secret), time.Now)
}

func NewWithRepository(secret string, repo TokenRepository) *TokenService {
	return NewWithClockAndRepository([]byte(secret), time.Now, repo)
}

func NewWithClock(secret []byte, now func() time.Time) *TokenService {
	return NewWithClockAndRepository(secret, now, nil)
}

func NewWithClockAndRepository(secret []byte, now func() time.Time, repo TokenRepository) *TokenService {
	if now == nil {
		now = time.Now
	}
	if repo == nil {
		repo = newMemoryTokenRepository()
	}
	return &TokenService{secret: append([]byte(nil), secret...), repo: repo, now: now}
}

func (s *TokenService) Generate(ctx context.Context, claims TokenClaims) (string, error) {
	if len(s.secret) == 0 {
		return "", errors.New("token secret is required")
	}
	if !validScope(claims.Scope) {
		return "", fmt.Errorf("unsupported token scope %q", claims.Scope)
	}
	if claims.ExpiresAt.IsZero() {
		claims.ExpiresAt = s.now().UTC().Add(defaultTTL(claims.Scope))
	} else {
		claims.ExpiresAt = claims.ExpiresAt.UTC()
	}

	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("marshal token claims: %w", err)
	}
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	signature := s.sign(encodedPayload)
	token := encodedPayload + "." + base64.RawURLEncoding.EncodeToString(signature)
	if err := s.repo.Create(ctx, &domain.TokenRecord{
		Scope:       claims.Scope,
		Hash:        Hash(token),
		UploadID:    stringPointer(claims.UploadID),
		CaregiverID: stringPointer(claims.CaregiverID),
		ExpiresAt:   claims.ExpiresAt,
	}); err != nil {
		return "", fmt.Errorf("store token: %w", err)
	}
	return token, nil
}

func (s *TokenService) Validate(ctx context.Context, token string, expectedScope string) (*TokenClaims, error) {
	if len(s.secret) == 0 {
		return nil, errors.New("token secret is required")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, ErrInvalidToken
	}

	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalidToken
	}
	if !hmac.Equal(signature, s.sign(parts[0])) {
		return nil, ErrInvalidToken
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, ErrInvalidToken
	}
	var claims TokenClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, ErrInvalidToken
	}
	if claims.Scope != expectedScope {
		return nil, ErrScopeMismatch
	}
	now := s.now().UTC()
	if !now.Before(claims.ExpiresAt) {
		_ = s.repo.DeleteExpired(ctx, now)
		return nil, ErrExpiredToken
	}
	hash := Hash(token)
	record, err := s.repo.GetByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrInvalidToken
		}
		return nil, err
	}
	if record.Scope != claims.Scope || record.Scope != expectedScope || !stringPointerEqual(record.UploadID, claims.UploadID) || !stringPointerEqual(record.CaregiverID, claims.CaregiverID) {
		return nil, ErrInvalidToken
	}
	if !now.Before(record.ExpiresAt) {
		_ = s.repo.DeleteExpired(ctx, now)
		return nil, ErrExpiredToken
	}
	if err := s.repo.DeleteExpired(ctx, now); err != nil {
		return nil, err
	}
	if claims.Scope == ScopeUpload {
		if record.Used {
			return nil, ErrTokenUsed
		}
		if err := s.repo.MarkUsed(ctx, hash); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, ErrTokenUsed
			}
			return nil, err
		}
	}

	return &claims, nil
}

func (s *TokenService) sign(payload string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}

func Hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

type memoryTokenRepository struct {
	mu      sync.Mutex
	records map[string]*domain.TokenRecord
}

func newMemoryTokenRepository() *memoryTokenRepository {
	return &memoryTokenRepository{records: make(map[string]*domain.TokenRecord)}
}

func (r *memoryTokenRepository) Create(_ context.Context, token *domain.TokenRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copy := *token
	r.records[token.Hash] = &copy
	return nil
}

func (r *memoryTokenRepository) GetByHash(_ context.Context, hash string) (*domain.TokenRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	token, ok := r.records[hash]
	if !ok {
		return nil, sql.ErrNoRows
	}
	copy := *token
	return &copy, nil
}

func (r *memoryTokenRepository) MarkUsed(_ context.Context, hash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	token, ok := r.records[hash]
	if !ok || token.Used {
		return sql.ErrNoRows
	}
	token.Used = true
	return nil
}

func (r *memoryTokenRepository) DeleteExpired(_ context.Context, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for hash, token := range r.records {
		if !now.UTC().Before(token.ExpiresAt) {
			delete(r.records, hash)
		}
	}
	return nil
}

func stringPointer(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func stringPointerEqual(stored *string, claim string) bool {
	if stored == nil {
		return claim == ""
	}
	return *stored == claim
}

func validScope(scope string) bool {
	switch scope {
	case ScopeUpload, ScopeReview, ScopeFeedback:
		return true
	default:
		return false
	}
}

func defaultTTL(scope string) time.Duration {
	switch scope {
	case ScopeFeedback:
		return feedbackTTL
	case ScopeReview:
		return reviewTTL
	default:
		return uploadTTL
	}
}
