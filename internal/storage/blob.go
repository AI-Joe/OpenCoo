package storage

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

const defaultObjectExtension = ".mp4"

var allowedMediaTypes = map[string]struct{}{
	"video/mp4":       {},
	"video/quicktime": {},
	"audio/wav":       {},
	"audio/mpeg":      {},
}

var allowedOctetExtensions = map[string]struct{}{
	".mp4": {},
	".mov": {},
	".wav": {},
	".mp3": {},
}

type BlobStore interface {
	Put(ctx context.Context, key string, data io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
}

func ValidateMediaType(contentType, filename string) error {
	contentType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if _, ok := allowedMediaTypes[contentType]; ok {
		return nil
	}

	if contentType == "application/octet-stream" {
		ext := strings.ToLower(filepath.Ext(filename))
		if _, ok := allowedOctetExtensions[ext]; ok {
			return nil
		}
		return fmt.Errorf("unsupported media type %q for filename %q: octet-stream clips require .mp4, .mov, .wav, or .mp3", contentType, filename)
	}

	return fmt.Errorf("unsupported media type %q: allowed types are video/mp4, video/quicktime, audio/wav, audio/mpeg", contentType)
}

func NewObjectKey() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("generate object key: %w", err)
	}

	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80

	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x%s",
		id[0:4],
		id[4:6],
		id[6:8],
		id[8:10],
		id[10:16],
		defaultObjectExtension,
	), nil
}
