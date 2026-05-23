package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

const (
	defaultMaxObjectSize = 100 * 1024 * 1024
	checksumMetadataKey  = "checksum"
)

var objectKeyPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\.(mp4|mov|wav|mp3)$`)

type MinIOStore struct {
	client  *minio.Client
	bucket  string
	maxSize int64
}

func NewMinIOStore(endpoint, accessKey, secretKey, bucket string, useSSL bool, maxSize int64) (*MinIOStore, error) {
	endpoint = strings.TrimSpace(endpoint)
	bucket = strings.TrimSpace(bucket)
	if endpoint == "" {
		return nil, fmt.Errorf("minio endpoint is required")
	}
	if accessKey == "" {
		return nil, fmt.Errorf("minio access key is required")
	}
	if secretKey == "" {
		return nil, fmt.Errorf("minio secret key is required")
	}
	if bucket == "" {
		return nil, fmt.Errorf("minio bucket is required")
	}
	if maxSize <= 0 {
		maxSize = defaultMaxObjectSize
	}

	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("create minio client: %w", err)
	}

	return &MinIOStore{client: client, bucket: bucket, maxSize: maxSize}, nil
}

func (s *MinIOStore) Put(ctx context.Context, key string, data io.Reader, size int64, contentType string) error {
	if err := s.validateKey(key); err != nil {
		return err
	}
	if data == nil {
		return fmt.Errorf("data reader is required")
	}
	if size < 0 {
		return fmt.Errorf("object size must be non-negative")
	}
	if size > s.maxSize {
		return fmt.Errorf("object size %d exceeds maximum %d", size, s.maxSize)
	}
	if err := ValidateMediaType(contentType, key); err != nil {
		return err
	}
	if err := s.ensureBucket(ctx); err != nil {
		return err
	}

	payload, err := io.ReadAll(io.LimitReader(data, size+1))
	if err != nil {
		return fmt.Errorf("read object %q: %w", key, err)
	}
	if int64(len(payload)) != size {
		return fmt.Errorf("object size mismatch: declared %d bytes, read %d bytes", size, len(payload))
	}
	checksum := sha256.Sum256(payload)

	_, err = s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(payload), size, minio.PutObjectOptions{
		ContentType:  contentType,
		UserMetadata: map[string]string{checksumMetadataKey: hex.EncodeToString(checksum[:])},
	})
	if err != nil {
		return fmt.Errorf("put object %q: %w", key, err)
	}

	return nil
}

func (s *MinIOStore) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := s.validateKey(key); err != nil {
		return nil, err
	}

	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("get object %q: %w", key, err)
	}
	return object, nil
}

func (s *MinIOStore) Delete(ctx context.Context, key string) error {
	if err := s.validateKey(key); err != nil {
		return err
	}

	if err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("delete object %q: %w", key, err)
	}
	return nil
}

func (s *MinIOStore) Exists(ctx context.Context, key string) (bool, error) {
	if err := s.validateKey(key); err != nil {
		return false, err
	}

	_, err := s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err == nil {
		return true, nil
	}
	if minio.ToErrorResponse(err).Code == "NoSuchKey" || minio.ToErrorResponse(err).Code == "NoSuchBucket" {
		return false, nil
	}
	return false, fmt.Errorf("stat object %q: %w", key, err)
}

func (s *MinIOStore) ensureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("check bucket %q: %w", s.bucket, err)
	}
	if !exists {
		if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{}); err != nil {
			return fmt.Errorf("create bucket %q: %w", s.bucket, err)
		}
	}

	policy, err := s.client.GetBucketPolicy(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("get bucket policy %q: %w", s.bucket, err)
	}
	desiredPolicy := privateBucketPolicy(s.bucket)
	if strings.TrimSpace(policy) == desiredPolicy {
		return nil
	}
	if err := s.client.SetBucketPolicy(ctx, s.bucket, desiredPolicy); err != nil {
		return fmt.Errorf("set private bucket policy %q: %w", s.bucket, err)
	}

	return nil
}

func (s *MinIOStore) validateKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("object key is required")
	}
	if !objectKeyPattern.MatchString(key) {
		return fmt.Errorf("object key must be an opaque UUID ending in .mp4, .mov, .wav, or .mp3")
	}
	return nil
}

func privateBucketPolicy(bucket string) string {
	return fmt.Sprintf(`{"Version":"2012-10-17","Statement":[{"Effect":"Deny","Principal":{"AWS":["*"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::%s/*"]},{"Effect":"Deny","Principal":{"AWS":["*"]},"Action":["s3:ListBucket"],"Resource":["arn:aws:s3:::%s"]}]}`, bucket, bucket)
}
