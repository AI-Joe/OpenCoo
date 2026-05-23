package server

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AI-Joe/coo/internal/domain"
	"github.com/AI-Joe/coo/internal/tokens"
)

func TestUploadRejectsInvalidFileType(t *testing.T) {
	srv := testUploadServer(t)
	token := uploadToken(t, srv.tokens)
	body, contentType := multipartBody(t, token, "clip.txt", "text/plain", []byte("not media"))
	req := httptest.NewRequest(http.MethodPost, "/upload", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want %d; body %q", rec.Code, http.StatusUnsupportedMediaType, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "minio") {
		t.Fatalf("response exposes storage details: %q", rec.Body.String())
	}
}

func TestUploadRejectsOversizedFile(t *testing.T) {
	srv := testUploadServer(t)
	token := uploadToken(t, srv.tokens)
	body, contentType := multipartBody(t, token, "clip.mp4", "video/mp4", bytes.Repeat([]byte{0}, maxUploadSize+1))
	req := httptest.NewRequest(http.MethodPost, "/upload", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d; body %q", rec.Code, http.StatusRequestEntityTooLarge, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "100MB") {
		t.Fatalf("body = %q, want 100MB limit message", rec.Body.String())
	}
}

func TestReviewDoesNotExposeRawObjectURL(t *testing.T) {
	svc := tokens.NewWithClock([]byte("secret"), func() time.Time { return time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC) })
	srv, err := NewWithDependencies(testConfig(), Dependencies{
		TokenService: svc,
		Uploads:      fakeUploads{items: map[string]*domain.Upload{"upload-1": {ID: "upload-1", ClipID: stringPtr("clip-1")}}},
		Analyses: fakeAnalyses{items: []*domain.Analysis{{
			ClipID:  stringPtr("clip-1"),
			Summary: stringPtr("Everything looks calm."),
		}}},
	})
	if err != nil {
		t.Fatalf("NewWithDependencies returned error: %v", err)
	}
	token, err := svc.Generate(context.Background(), tokens.TokenClaims{Scope: tokens.ScopeReview, CaregiverID: "caregiver-1", UploadID: "upload-1"})
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/review/"+token, nil)
	rec := httptest.NewRecorder()

	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body %q", rec.Code, http.StatusOK, rec.Body.String())
	}
	for _, forbidden := range []string{"minio", "localhost:9000", "http://", "https://"} {
		if strings.Contains(strings.ToLower(rec.Body.String()), forbidden) {
			t.Fatalf("review body exposes %q: %q", forbidden, rec.Body.String())
		}
	}
}

func testUploadServer(t *testing.T) *Server {
	t.Helper()
	svc := tokens.NewWithClock([]byte("secret"), func() time.Time { return time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC) })
	srv, err := NewWithDependencies(testConfig(), Dependencies{TokenService: svc, BlobStore: &fakeBlobStore{}, Clips: &fakeClipRepository{}})
	if err != nil {
		t.Fatalf("NewWithDependencies returned error: %v", err)
	}
	return srv
}

func uploadToken(t *testing.T, svc *tokens.TokenService) string {
	t.Helper()
	token, err := svc.Generate(context.Background(), tokens.TokenClaims{Scope: tokens.ScopeUpload, CaregiverID: "caregiver-1", UploadID: "upload-1"})
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	return token
}

func multipartBody(t *testing.T, token, filename, contentType string, payload []byte) (*bytes.Buffer, string) {
	t.Helper()
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	if err := writer.WriteField("token", token); err != nil {
		t.Fatalf("WriteField returned error: %v", err)
	}
	part, err := writer.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="file"; filename="` + filename + `"`},
		"Content-Type":        {contentType},
	})
	if err != nil {
		t.Fatalf("CreatePart returned error: %v", err)
	}
	if _, err := part.Write(payload); err != nil {
		t.Fatalf("part Write returned error: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("writer Close returned error: %v", err)
	}
	return body, writer.FormDataContentType()
}

type fakeBlobStore struct{ puts int }

func (s *fakeBlobStore) Put(context.Context, string, io.Reader, int64, string) error {
	s.puts++
	return nil
}

func (s *fakeBlobStore) Get(context.Context, string) (io.ReadCloser, error) { return nil, nil }
func (s *fakeBlobStore) Delete(context.Context, string) error               { return nil }
func (s *fakeBlobStore) Exists(context.Context, string) (bool, error)       { return false, nil }

type fakeClipRepository struct{ clips []*domain.Clip }

func (r *fakeClipRepository) Create(_ context.Context, clip *domain.Clip) error {
	clip.ID = "clip-1"
	r.clips = append(r.clips, clip)
	return nil
}

type fakeAnalyses struct{ items []*domain.Analysis }

func (r fakeAnalyses) List(context.Context) ([]*domain.Analysis, error) { return r.items, nil }

type fakeUploads struct{ items map[string]*domain.Upload }

func (r fakeUploads) Create(context.Context, *domain.Upload) error { return nil }

func (r fakeUploads) GetByID(_ context.Context, id string) (*domain.Upload, error) {
	upload := r.items[id]
	if upload == nil {
		return nil, http.ErrMissingFile
	}
	return upload, nil
}

func (r fakeUploads) Update(context.Context, *domain.Upload) error { return nil }
