package config

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestLoadFromEnvRequiresAllKeys(t *testing.T) {
	env := validEnv()
	delete(env, EnvHermesSharedSecret)
	env[EnvTokenSecret] = ""

	_, err := LoadFromEnv(mapLookup(env))
	if err == nil {
		t.Fatal("expected missing keys error")
	}

	var missing MissingKeysError
	if !errors.As(err, &missing) {
		t.Fatalf("expected MissingKeysError, got %T", err)
	}

	want := []string{EnvHermesSharedSecret, EnvTokenSecret}
	if !reflect.DeepEqual(missing.Keys, want) {
		t.Fatalf("missing keys = %v, want %v", missing.Keys, want)
	}

	message := err.Error()
	if !strings.Contains(message, EnvHermesSharedSecret) || !strings.Contains(message, EnvTokenSecret) {
		t.Fatalf("error should name missing keys, got %q", message)
	}
	if strings.Contains(message, "token-secret-value") || strings.Contains(message, "hermes-secret-value") {
		t.Fatalf("error leaked secret value: %q", message)
	}
}

func TestLoadFromEnvParsesConfig(t *testing.T) {
	cfg, err := LoadFromEnv(mapLookup(validEnv()))
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}

	if cfg.Timezone != "America/Los_Angeles" {
		t.Fatalf("Timezone = %q", cfg.Timezone)
	}
	if cfg.HTTPAddr != defaultHTTPAddr {
		t.Fatalf("HTTPAddr = %q, want %q", cfg.HTTPAddr, defaultHTTPAddr)
	}
	wantHandles := []string{"REPLACE_WITH_JOE_HANDLE", "REPLACE_WITH_EMILY_HANDLE"}
	if !reflect.DeepEqual(cfg.AllowedIMessageHandles, wantHandles) {
		t.Fatalf("AllowedIMessageHandles = %v, want %v", cfg.AllowedIMessageHandles, wantHandles)
	}
}

func TestSafeSummaryRedactsSecretsAndHandles(t *testing.T) {
	cfg, err := LoadFromEnv(mapLookup(validEnv()))
	if err != nil {
		t.Fatalf("LoadFromEnv returned error: %v", err)
	}

	summary := cfg.SafeSummary()
	for _, key := range SecretKeys() {
		if got := summary[key]; got != "[REDACTED]" {
			t.Fatalf("summary[%s] = %q, want redacted", key, got)
		}
	}

	joined := strings.Join(mapValues(summary), " ")
	for _, leaked := range []string{"hermes-secret-value", "REPLACE_WITH_ACCESS_KEY", "minio-secret-value", "token-secret-value", "REPLACE_USER", "REPLACE_PASSWORD", "REPLACE_WITH_SYSTEM_ICLOUD_EMAIL", "REPLACE_WITH_JOE_HANDLE", "REPLACE_WITH_EMILY_HANDLE"} {
		if strings.Contains(joined, leaked) {
			t.Fatalf("safe summary leaked %q in %q", leaked, joined)
		}
	}
}

func validEnv() map[string]string {
	return map[string]string{
		EnvTimezone:                  "America/Los_Angeles",
		EnvPublicBaseURL:             "https://REPLACE_WITH_TAILSCALE_HOSTNAME",
		EnvInternalBaseURL:           "http://127.0.0.1:8080",
		EnvHermesSharedSecret:        "hermes-secret-value",
		EnvAllowedIMessageHandles:    "REPLACE_WITH_JOE_HANDLE, REPLACE_WITH_EMILY_HANDLE",
		EnvSystemICloudIDPlaceholder: "REPLACE_WITH_SYSTEM_ICLOUD_EMAIL",
		EnvPostgresDSN:               "postgres://REPLACE_USER:REPLACE_PASSWORD@localhost:5432/bimp?sslmode=disable",
		EnvMinIOEndpoint:             "localhost:9000",
		EnvMinIOAccessKey:            "REPLACE_WITH_ACCESS_KEY",
		EnvMinIOSecretKey:            "minio-secret-value",
		EnvMinIOBucket:               "bimp-clips",
		EnvTokenSecret:               "token-secret-value",
		EnvTailscaleHostname:         "REPLACE_WITH_TAILSCALE_HOSTNAME",
	}
}

func mapLookup(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func mapValues(values map[string]string) []string {
	items := make([]string, 0, len(values))
	for _, value := range values {
		items = append(items, value)
	}
	return items
}
