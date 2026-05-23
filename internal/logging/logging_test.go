package logging

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRedactHidesSecrets(t *testing.T) {
	for key, value := range map[string]string{
		"token":         "abc123",
		"Authorization": "Bearer abc123",
		"database_dsn":  "postgres://user:pass@example/db",
		"url":           "https://example.test/upload?token=abc123",
	} {
		if got := Redact(key, value); got != redacted {
			t.Fatalf("Redact(%q) = %q, want %q", key, got, redacted)
		}
	}
}

func TestLimitRequestBodyRejectsOversizedBody(t *testing.T) {
	handler := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := r.Body.Read(make([]byte, 8))
		if err == nil {
			t.Fatalf("Read returned nil error for oversized body")
		}
	}), LimitRequestBody(4))

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("12345"))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
}

func TestRateLimiterRejectsAfterLimit(t *testing.T) {
	limiter := NewRateLimiter(1, time.Minute)
	handler := Chain(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }), limiter.Middleware())

	for i, want := range []int{http.StatusNoContent, http.StatusTooManyRequests} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "192.0.2.1:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("request %d status = %d, want %d", i+1, rec.Code, want)
		}
	}
}
