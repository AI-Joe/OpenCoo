package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/AI-Joe/coo/internal/domain"
	"github.com/AI-Joe/coo/internal/storage"
	"github.com/AI-Joe/coo/internal/tokens"
)

const maxUploadSize = 100 * 1024 * 1024

var (
	ErrUnsupportedMediaType = errors.New("unsupported media type")
	ErrUploadTooLarge       = errors.New("upload exceeds maximum size")
)

type blobStore interface {
	Put(ctx context.Context, key string, data io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
}

type clipRepository interface {
	Create(ctx context.Context, clip *domain.Clip) error
}

type uploadRepository interface {
	GetByID(ctx context.Context, id string) (*domain.Upload, error)
	Update(ctx context.Context, upload *domain.Upload) error
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.renderUpload(w, r.URL.Query().Get("token"))
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodGet+", "+http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.blobs == nil || s.clips == nil {
		http.Error(w, "upload dependencies unavailable", http.StatusServiceUnavailable)
		return
	}

	if err := r.ParseMultipartForm(maxUploadSize + 1024); err != nil {
		http.Error(w, "invalid multipart form", http.StatusBadRequest)
		return
	}
	token := strings.TrimSpace(firstNonEmpty(r.FormValue("token"), r.URL.Query().Get("token")))
	claims, err := s.tokens.Validate(r.Context(), token, tokens.ScopeUpload)
	if err != nil {
		writeTokenError(w, err)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "file is required", http.StatusBadRequest)
		return
	}
	defer file.Close()

	payload, contentType, err := readAndValidateUpload(file, header)
	if err != nil {
		switch {
		case errors.Is(err, ErrUnsupportedMediaType):
			http.Error(w, err.Error(), http.StatusUnsupportedMediaType)
		case errors.Is(err, ErrUploadTooLarge):
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		default:
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
		return
	}

	checksum := sha256.Sum256(payload)
	checksumHex := hex.EncodeToString(checksum[:])
	objectKey, err := storage.NewObjectKey()
	if err != nil {
		http.Error(w, "create object key", http.StatusInternalServerError)
		return
	}
	if err := s.blobs.Put(r.Context(), objectKey, bytes.NewReader(payload), int64(len(payload)), contentType); err != nil {
		http.Error(w, "store upload", http.StatusInternalServerError)
		return
	}

	size := int64(len(payload))
	clip := &domain.Clip{ObjectKey: objectKey, ContentType: &contentType, SizeBytes: &size, Checksum: &checksumHex}
	if err := s.clips.Create(r.Context(), clip); err != nil {
		_ = s.blobs.Delete(r.Context(), objectKey)
		http.Error(w, "create clip", http.StatusInternalServerError)
		return
	}
	if claims.UploadID != "" && s.uploads != nil {
		clipID := clip.ID
		if err := s.uploads.Update(r.Context(), &domain.Upload{ID: claims.UploadID, ClipID: &clipID, Status: "pending"}); err != nil {
			http.Error(w, "update upload", http.StatusInternalServerError)
			return
		}
		if s.processing != nil {
			if err := s.processing.ProcessUpload(r.Context(), claims.UploadID); err != nil {
				http.Error(w, "process upload", http.StatusInternalServerError)
				return
			}
		}
	}

	writeJSON(w, http.StatusCreated, map[string]string{"clip_id": clip.ID, "checksum": checksumHex})
}

func readAndValidateUpload(file multipart.File, header *multipart.FileHeader) ([]byte, string, error) {
	if header.Size > maxUploadSize {
		return nil, "", fmt.Errorf("%w: file exceeds 100MB limit", ErrUploadTooLarge)
	}
	payload, err := io.ReadAll(io.LimitReader(file, maxUploadSize+1))
	if err != nil {
		return nil, "", fmt.Errorf("read upload: %w", err)
	}
	if len(payload) > maxUploadSize {
		return nil, "", fmt.Errorf("%w: file exceeds 100MB limit", ErrUploadTooLarge)
	}
	contentType := strings.TrimSpace(header.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = http.DetectContentType(payload)
	}
	if err := storage.ValidateMediaType(contentType, filepath.Base(header.Filename)); err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrUnsupportedMediaType, err)
	}
	return payload, strings.ToLower(strings.Split(contentType, ";")[0]), nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeTokenError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, tokens.ErrExpiredToken), errors.Is(err, tokens.ErrScopeMismatch), errors.Is(err, tokens.ErrTokenUsed), errors.Is(err, tokens.ErrInvalidToken):
		http.Error(w, err.Error(), http.StatusUnauthorized)
	default:
		http.Error(w, "invalid token", http.StatusUnauthorized)
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
