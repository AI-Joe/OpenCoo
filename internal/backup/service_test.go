package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AI-Joe/coo/internal/config"
)

func TestBackupRunsScriptWithConfigAndDestination(t *testing.T) {
	scriptDir := t.TempDir()
	recordPath := filepath.Join(t.TempDir(), "env")
	writeScript(t, scriptDir, backupScript, recordEnvScript(recordPath,
		config.EnvPostgresDSN,
		config.EnvMinIOEndpoint,
		config.EnvMinIOAccessKey,
		config.EnvMinIOSecretKey,
		config.EnvMinIOBucket,
		"BIMP_BACKUP_DIR",
	))

	destination := t.TempDir()
	result, err := NewService(testConfig(), scriptDir).Backup(context.Background(), destination)
	if err != nil {
		t.Fatalf("Backup returned error: %v", err)
	}
	if result.Script != filepath.Join(scriptDir, backupScript) {
		t.Fatalf("script = %q", result.Script)
	}
	assertRecordedEnv(t, recordPath, map[string]string{
		config.EnvPostgresDSN:    "postgres://user:pass@localhost:5432/bimp?sslmode=disable",
		config.EnvMinIOEndpoint:  "localhost:9000",
		config.EnvMinIOAccessKey: "access-key",
		config.EnvMinIOSecretKey: "secret-key",
		config.EnvMinIOBucket:    "bimp-clips",
		"BIMP_BACKUP_DIR":       destination,
	})
}

func TestRestoreRunsScriptWithSource(t *testing.T) {
	scriptDir := t.TempDir()
	recordPath := filepath.Join(t.TempDir(), "env")
	writeScript(t, scriptDir, restoreScript, recordEnvScript(recordPath, "BIMP_RESTORE_DIR"))

	source := t.TempDir()
	if _, err := NewService(testConfig(), scriptDir).Restore(context.Background(), source); err != nil {
		t.Fatalf("Restore returned error: %v", err)
	}
	assertRecordedEnv(t, recordPath, map[string]string{"BIMP_RESTORE_DIR": source})
}

func TestApplyRetentionRunsScriptWithoutDeletingAuditOrFeedback(t *testing.T) {
	scriptDir := t.TempDir()
	recordPath := filepath.Join(t.TempDir(), "env")
	writeScript(t, scriptDir, retentionScript, recordEnvScript(recordPath,
		config.EnvPostgresDSN,
		config.EnvMinIOEndpoint,
		config.EnvMinIOAccessKey,
		config.EnvMinIOSecretKey,
		config.EnvMinIOBucket,
	))

	result, err := NewService(testConfig(), scriptDir).ApplyRetention(context.Background())
	if err != nil {
		t.Fatalf("ApplyRetention returned error: %v", err)
	}
	if !strings.Contains(result.Output, "recorded") {
		t.Fatalf("output = %q, want marker", result.Output)
	}
	assertRecordedEnv(t, recordPath, map[string]string{
		config.EnvPostgresDSN:    "postgres://user:pass@localhost:5432/bimp?sslmode=disable",
		config.EnvMinIOEndpoint:  "localhost:9000",
		config.EnvMinIOAccessKey: "access-key",
		config.EnvMinIOSecretKey: "secret-key",
		config.EnvMinIOBucket:    "bimp-clips",
	})
}

func TestBackupRejectsRelativeDestination(t *testing.T) {
	_, err := NewService(testConfig(), t.TempDir()).Backup(context.Background(), "backups")
	if err == nil {
		t.Fatal("expected relative destination error")
	}
	if !strings.Contains(err.Error(), "absolute host path") {
		t.Fatalf("error = %q", err.Error())
	}
}

func TestRunReturnsScriptOutputOnFailure(t *testing.T) {
	scriptDir := t.TempDir()
	writeScript(t, scriptDir, retentionScript, "#!/usr/bin/env bash\nprintf 'boom' >&2\nexit 7\n")

	result, err := NewService(testConfig(), scriptDir).ApplyRetention(context.Background())
	if err == nil {
		t.Fatal("expected script failure")
	}
	if result.Output != "boom" {
		t.Fatalf("output = %q, want boom", result.Output)
	}
	if !strings.Contains(err.Error(), "boom") {
		t.Fatalf("error = %q, want script output", err.Error())
	}
}

func writeScript(t *testing.T, dir string, name string, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write script: %v", err)
	}
}

func recordEnvScript(recordPath string, keys ...string) string {
	var builder strings.Builder
	builder.WriteString("#!/usr/bin/env bash\nset -euo pipefail\n")
	builder.WriteString("{\n")
	for _, key := range keys {
		builder.WriteString("printf '%s=%s\\n' ")
		builder.WriteString(shellQuote(key))
		builder.WriteString(" \"${")
		builder.WriteString(key)
		builder.WriteString(":-}\"\n")
	}
	builder.WriteString("} > ")
	builder.WriteString(shellQuote(recordPath))
	builder.WriteString("\nprintf 'recorded'\n")
	return builder.String()
}

func assertRecordedEnv(t *testing.T, path string, want map[string]string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read recorded env: %v", err)
	}
	got := parseEnvLines(string(content))
	for key, value := range want {
		if got[key] != value {
			t.Fatalf("%s = %q, want %q in %q", key, got[key], value, content)
		}
	}
}

func parseEnvLines(content string) map[string]string {
	values := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(content), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok {
			values[key] = value
		}
	}
	return values
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func testConfig() config.Config {
	return config.Config{
		Timezone:                  "America/Los_Angeles",
		PublicBaseURL:             "https://example.test",
		InternalBaseURL:           "http://127.0.0.1:8080",
		HermesSharedSecret:        "hermes-secret",
		AllowedIMessageHandles:    []string{"joe", "emily"},
		SystemICloudIDPlaceholder: "system@example.test",
		PostgresDSN:               "postgres://user:pass@localhost:5432/bimp?sslmode=disable",
		MinIOEndpoint:             "localhost:9000",
		MinIOAccessKey:            "access-key",
		MinIOSecretKey:            "secret-key",
		MinIOBucket:               "bimp-clips",
		TokenSecret:               "token-secret",
		TailscaleHostname:         "coo.tailnet.test",
		HTTPAddr:                  "127.0.0.1:8080",
	}
}
