package tokens

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestGenerateValidateToken(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	svc := NewWithClock([]byte("secret"), func() time.Time { return now })

	token, err := svc.Generate(context.Background(), TokenClaims{Scope: ScopeReview, CaregiverID: "caregiver-1", UploadID: "upload-1"})
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	claims, err := svc.Validate(context.Background(), token, ScopeReview)
	if err != nil {
		t.Fatalf("Validate returned error: %v", err)
	}
	if claims.Scope != ScopeReview || claims.CaregiverID != "caregiver-1" || claims.UploadID != "upload-1" {
		t.Fatalf("claims = %#v", claims)
	}
	if got, want := claims.ExpiresAt, now.Add(reviewTTL); !got.Equal(want) {
		t.Fatalf("ExpiresAt = %v, want %v", got, want)
	}
}

func TestValidateRejectsExpiredToken(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	svc := NewWithClock([]byte("secret"), func() time.Time { return now })
	token, err := svc.Generate(context.Background(), TokenClaims{Scope: ScopeReview, ExpiresAt: now.Add(-time.Second)})
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	_, err = svc.Validate(context.Background(), token, ScopeReview)
	if !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("Validate error = %v, want %v", err, ErrExpiredToken)
	}
}

func TestValidateRejectsScopeMismatch(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	svc := NewWithClock([]byte("secret"), func() time.Time { return now })
	token, err := svc.Generate(context.Background(), TokenClaims{Scope: ScopeReview})
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	_, err = svc.Validate(context.Background(), token, ScopeFeedback)
	if !errors.Is(err, ErrScopeMismatch) {
		t.Fatalf("Validate error = %v, want %v", err, ErrScopeMismatch)
	}
}

func TestUploadTokenReuseRejected(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	svc := NewWithClock([]byte("secret"), func() time.Time { return now })
	token, err := svc.Generate(context.Background(), TokenClaims{Scope: ScopeUpload})
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if _, err := svc.Validate(context.Background(), token, ScopeUpload); err != nil {
		t.Fatalf("first Validate returned error: %v", err)
	}
	_, err = svc.Validate(context.Background(), token, ScopeUpload)
	if !errors.Is(err, ErrTokenUsed) {
		t.Fatalf("second Validate error = %v, want %v", err, ErrTokenUsed)
	}
}

func TestGenerateStoresHashedToken(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	repo := newMemoryTokenRepository()
	svc := NewWithClockAndRepository([]byte("secret"), func() time.Time { return now }, repo)

	token, err := svc.Generate(context.Background(), TokenClaims{Scope: ScopeFeedback, CaregiverID: "caregiver-1", UploadID: "upload-1"})
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	hash := Hash(token)
	record, err := repo.GetByHash(context.Background(), hash)
	if err != nil {
		t.Fatalf("GetByHash returned error: %v", err)
	}
	if record.Hash != hash || record.Hash == token {
		t.Fatalf("stored hash = %q, token = %q", record.Hash, token)
	}
	if _, err := repo.GetByHash(context.Background(), token); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("GetByHash with raw token err = %v, want sql.ErrNoRows", err)
	}
}

func TestUploadTokenReuseRejectedAcrossServiceInstances(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	repo := newMemoryTokenRepository()
	svc := NewWithClockAndRepository([]byte("secret"), func() time.Time { return now }, repo)
	token, err := svc.Generate(context.Background(), TokenClaims{Scope: ScopeUpload})
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if _, err := svc.Validate(context.Background(), token, ScopeUpload); err != nil {
		t.Fatalf("first Validate returned error: %v", err)
	}

	restarted := NewWithClockAndRepository([]byte("secret"), func() time.Time { return now }, repo)
	_, err = restarted.Validate(context.Background(), token, ScopeUpload)
	if !errors.Is(err, ErrTokenUsed) {
		t.Fatalf("Validate after restart error = %v, want %v", err, ErrTokenUsed)
	}
}
