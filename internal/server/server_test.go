package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AI-Joe/coo/internal/config"
)

func TestHealthzReturnsOKJSON(t *testing.T) {
	srv, err := New(testConfig())
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	if got, want := rec.Body.String(), "{\"status\":\"ok\"}\n"; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
}

func TestHealthzRejectsNonGET(t *testing.T) {
	srv, err := New(testConfig())
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestHermesRoutesMountUnderPrefix(t *testing.T) {
	srv, err := NewWithDependencies(testConfig(), Dependencies{Hermes: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/help" {
			t.Fatalf("path = %q, want /help", r.URL.Path)
		}
		w.WriteHeader(http.StatusAccepted)
	})})
	if err != nil {
		t.Fatalf("NewWithDependencies returned error: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/hermes/help", nil)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusAccepted)
	}
}

func testConfig() config.Config {
	return config.Config{
		Timezone:                  "America/Los_Angeles",
		PublicBaseURL:             "https://REPLACE_WITH_TAILSCALE_HOSTNAME",
		InternalBaseURL:           "http://127.0.0.1:8080",
		HermesSharedSecret:        "hermes-secret-value",
		AllowedIMessageHandles:    []string{"REPLACE_WITH_JOE_HANDLE", "REPLACE_WITH_EMILY_HANDLE"},
		SystemICloudIDPlaceholder: "REPLACE_WITH_SYSTEM_ICLOUD_EMAIL",
		PostgresDSN:               "postgres://REPLACE_USER:REPLACE_PASSWORD@localhost:5432/bimp?sslmode=disable",
		MinIOEndpoint:             "localhost:9000",
		MinIOAccessKey:            "REPLACE_WITH_ACCESS_KEY",
		MinIOSecretKey:            "minio-secret-value",
		MinIOBucket:               "bimp-clips",
		TokenSecret:               "token-secret-value",
		TailscaleHostname:         "REPLACE_WITH_TAILSCALE_HOSTNAME",
		HTTPAddr:                  "127.0.0.1:8080",
	}
}
