package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
)

func TestValidateMediaType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		contentType string
		filename    string
		wantErr     bool
	}{
		{name: "mp4", contentType: "video/mp4", filename: "clip.bin"},
		{name: "quicktime", contentType: "video/quicktime", filename: "clip.bin"},
		{name: "wav", contentType: "audio/wav", filename: "clip.bin"},
		{name: "mpeg", contentType: "audio/mpeg", filename: "clip.bin"},
		{name: "octet mp4", contentType: "application/octet-stream", filename: "clip.mp4"},
		{name: "octet mov", contentType: "application/octet-stream", filename: "clip.mov"},
		{name: "octet wav", contentType: "application/octet-stream", filename: "clip.wav"},
		{name: "octet mp3", contentType: "application/octet-stream", filename: "clip.mp3"},
		{name: "octet invalid extension", contentType: "application/octet-stream", filename: "clip.txt", wantErr: true},
		{name: "image rejected", contentType: "image/jpeg", filename: "clip.jpg", wantErr: true},
		{name: "empty rejected", contentType: "", filename: "clip.mp4", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateMediaType(tt.contentType, tt.filename)
			if tt.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("expected nil error, got %v", err)
			}
		})
	}
}

func TestNewObjectKey(t *testing.T) {
	t.Parallel()

	key, err := NewObjectKey()
	if err != nil {
		t.Fatalf("NewObjectKey returned error: %v", err)
	}
	pattern := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\.mp4$`)
	if !pattern.MatchString(key) {
		t.Fatalf("key %q is not UUID-like with safe extension", key)
	}

	otherKey, err := NewObjectKey()
	if err != nil {
		t.Fatalf("NewObjectKey returned error: %v", err)
	}
	if key == otherKey {
		t.Fatal("expected distinct object keys")
	}
}

func TestMinIOStoreValidateKey(t *testing.T) {
	t.Parallel()

	store := &MinIOStore{}
	validKeys := []string{
		"123e4567-e89b-42d3-a456-426614174000.mp4",
		"123e4567-e89b-42d3-a456-426614174000.mov",
		"123e4567-e89b-42d3-a456-426614174000.wav",
		"123e4567-e89b-42d3-a456-426614174000.mp3",
	}
	for _, key := range validKeys {
		if err := store.validateKey(key); err != nil {
			t.Fatalf("validateKey(%q) returned error: %v", key, err)
		}
	}

	invalidKeys := []string{
		"",
		"clip.mp4",
		"../123e4567-e89b-42d3-a456-426614174000.mp4",
		"123e4567-e89b-12d3-a456-426614174000.mp4",
		"123e4567-e89b-42d3-c456-426614174000.mp4",
		"123e4567-e89b-42d3-a456-426614174000.txt",
	}
	for _, key := range invalidKeys {
		if err := store.validateKey(key); err == nil {
			t.Fatalf("validateKey(%q) returned nil error", key)
		}
	}
}

func TestPrivateBucketPolicy(t *testing.T) {
	t.Parallel()

	policy := privateBucketPolicy("clips-test")
	var parsed struct {
		Version   string `json:"Version"`
		Statement []struct {
			Effect   string   `json:"Effect"`
			Action   []string `json:"Action"`
			Resource []string `json:"Resource"`
		} `json:"Statement"`
	}
	if err := json.Unmarshal([]byte(policy), &parsed); err != nil {
		t.Fatalf("privateBucketPolicy returned invalid JSON: %v", err)
	}
	if parsed.Version != "2012-10-17" {
		t.Fatalf("policy version = %q", parsed.Version)
	}
	if len(parsed.Statement) != 2 {
		t.Fatalf("policy statements = %d, want 2", len(parsed.Statement))
	}
	for _, statement := range parsed.Statement {
		if statement.Effect != "Deny" {
			t.Fatalf("statement effect = %q, want Deny", statement.Effect)
		}
	}
	if parsed.Statement[0].Action[0] != "s3:GetObject" || parsed.Statement[0].Resource[0] != "arn:aws:s3:::clips-test/*" {
		t.Fatalf("object deny statement = %+v", parsed.Statement[0])
	}
	if parsed.Statement[1].Action[0] != "s3:ListBucket" || parsed.Statement[1].Resource[0] != "arn:aws:s3:::clips-test" {
		t.Fatalf("list deny statement = %+v", parsed.Statement[1])
	}
}

func TestMinIOStoreIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	endpoint := startMinIOContainer(ctx, t)
	store, err := NewMinIOStore(endpoint, "minioadmin", "minioadmin", "clips-test", false, 1024)
	if err != nil {
		t.Fatalf("NewMinIOStore returned error: %v", err)
	}

	key, err := NewObjectKey()
	if err != nil {
		t.Fatalf("NewObjectKey returned error: %v", err)
	}
	payload := []byte("fake mp4 bytes")
	if err := store.Put(ctx, key, bytes.NewReader(payload), int64(len(payload)), "video/mp4"); err != nil {
		t.Fatalf("Put returned error: %v", err)
	}

	exists, err := store.Exists(ctx, key)
	if err != nil {
		t.Fatalf("Exists returned error: %v", err)
	}
	if !exists {
		t.Fatal("expected object to exist after Put")
	}

	reader, err := store.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	got, err := io.ReadAll(reader)
	if closeErr := reader.Close(); closeErr != nil {
		t.Fatalf("Close returned error: %v", closeErr)
	}
	if err != nil {
		t.Fatalf("ReadAll returned error: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("Get payload = %q, want %q", got, payload)
	}

	info, err := store.client.StatObject(ctx, store.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		t.Fatalf("StatObject returned error: %v", err)
	}
	wantChecksum := sha256.Sum256(payload)
	if gotChecksum := checksumFromMetadata(info.UserMetadata); gotChecksum != hex.EncodeToString(wantChecksum[:]) {
		t.Fatalf("checksum metadata = %q, want %q", gotChecksum, hex.EncodeToString(wantChecksum[:]))
	}

	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	exists, err = store.Exists(ctx, key)
	if err != nil {
		t.Fatalf("Exists after Delete returned error: %v", err)
	}
	if exists {
		t.Fatal("expected object not to exist after Delete")
	}

	oversizedKey, err := NewObjectKey()
	if err != nil {
		t.Fatalf("NewObjectKey returned error: %v", err)
	}
	if err := store.Put(ctx, oversizedKey, bytes.NewReader(make([]byte, 1025)), 1025, "video/mp4"); err == nil {
		t.Fatal("expected max size error")
	}
	badTypeKey, err := NewObjectKey()
	if err != nil {
		t.Fatalf("NewObjectKey returned error: %v", err)
	}
	if err := store.Put(ctx, badTypeKey, strings.NewReader("bad"), 3, "text/plain"); err == nil {
		t.Fatal("expected media type validation error")
	}
}

func startMinIOContainer(ctx context.Context, t *testing.T) string {
	t.Helper()

	if err := exec.CommandContext(ctx, "docker", "version").Run(); err != nil {
		t.Skipf("Docker unavailable; skipping MinIO integration test: %v", err)
	}

	run := exec.CommandContext(ctx, "docker", "run", "-d", "--rm",
		"-p", "127.0.0.1::9000",
		"-e", "MINIO_ROOT_USER=minioadmin",
		"-e", "MINIO_ROOT_PASSWORD=minioadmin",
		"quay.io/minio/minio:latest", "server", "/data")
	out, err := run.CombinedOutput()
	if err != nil {
		t.Skipf("could not start disposable MinIO container; skipping integration test: %v: %s", err, out)
	}
	containerID := strings.TrimSpace(string(out))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = exec.CommandContext(stopCtx, "docker", "rm", "-f", containerID).Run()
	})

	portOut, err := exec.CommandContext(ctx, "docker", "port", containerID, "9000/tcp").CombinedOutput()
	if err != nil {
		t.Fatalf("docker port failed: %v: %s", err, portOut)
	}
	parts := strings.Split(strings.TrimSpace(string(portOut)), ":")
	if len(parts) == 0 || parts[len(parts)-1] == "" {
		t.Fatalf("could not parse docker port output %q", portOut)
	}
	endpoint := "127.0.0.1:" + parts[len(parts)-1]

	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		store, err := NewMinIOStore(endpoint, "minioadmin", "minioadmin", "healthcheck", false, 1024)
		if err == nil {
			readyCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			_, existsErr := store.client.BucketExists(readyCtx, "healthcheck")
			cancel()
			if existsErr == nil {
				return endpoint
			}
		}
		if err != nil && !errors.Is(err, context.DeadlineExceeded) {
			t.Logf("waiting for MinIO: %v", err)
		}
		time.Sleep(500 * time.Millisecond)
	}

	t.Fatalf("MinIO container did not become ready at %s", endpoint)
	return ""
}

func checksumFromMetadata(metadata map[string]string) string {
	for key, value := range metadata {
		if strings.EqualFold(key, "x-amz-meta-"+checksumMetadataKey) || strings.EqualFold(key, checksumMetadataKey) {
			return value
		}
	}
	return ""
}
