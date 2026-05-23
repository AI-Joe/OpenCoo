package config

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

const (
	EnvTimezone                  = "BIMP_TIMEZONE"
	EnvPublicBaseURL             = "BIMP_PUBLIC_BASE_URL"
	EnvInternalBaseURL           = "BIMP_INTERNAL_BASE_URL"
	EnvHermesSharedSecret        = "BIMP_HERMES_SHARED_SECRET"
	EnvAllowedIMessageHandles    = "BIMP_ALLOWED_IMESSAGE_HANDLES"
	EnvSystemICloudIDPlaceholder = "BIMP_SYSTEM_ICLOUD_ID_PLACEHOLDER"
	EnvPostgresDSN               = "BIMP_POSTGRES_DSN"
	EnvMinIOEndpoint             = "BIMP_MINIO_ENDPOINT"
	EnvMinIOAccessKey            = "BIMP_MINIO_ACCESS_KEY"
	EnvMinIOSecretKey            = "BIMP_MINIO_SECRET_KEY"
	EnvMinIOBucket               = "BIMP_MINIO_BUCKET"
	EnvTokenSecret               = "BIMP_TOKEN_SECRET"
	EnvTailscaleHostname         = "BIMP_TAILSCALE_HOSTNAME"
	EnvHTTPAddr                  = "BIMP_HTTP_ADDR"
)

const defaultHTTPAddr = "127.0.0.1:8080"

var requiredKeys = []string{
	EnvTimezone,
	EnvPublicBaseURL,
	EnvInternalBaseURL,
	EnvHermesSharedSecret,
	EnvAllowedIMessageHandles,
	EnvSystemICloudIDPlaceholder,
	EnvPostgresDSN,
	EnvMinIOEndpoint,
	EnvMinIOAccessKey,
	EnvMinIOSecretKey,
	EnvMinIOBucket,
	EnvTokenSecret,
	EnvTailscaleHostname,
}

var secretKeys = map[string]struct{}{
	EnvHermesSharedSecret: {},
	EnvMinIOAccessKey:     {},
	EnvMinIOSecretKey:     {},
	EnvTokenSecret:        {},
}

type Config struct {
	Timezone                  string
	PublicBaseURL             string
	InternalBaseURL           string
	HermesSharedSecret        string
	AllowedIMessageHandles    []string
	SystemICloudIDPlaceholder string
	PostgresDSN               string
	MinIOEndpoint             string
	MinIOAccessKey            string
	MinIOSecretKey            string
	MinIOBucket               string
	TokenSecret               string
	TailscaleHostname         string
	HTTPAddr                  string
}

type MissingKeysError struct {
	Keys []string
}

func (e MissingKeysError) Error() string {
	if len(e.Keys) == 0 {
		return "missing required environment variables"
	}
	return "missing required environment variables: " + strings.Join(e.Keys, ", ")
}

func Load() (Config, error) {
	return LoadFromEnv(os.LookupEnv)
}

func LoadFromEnv(lookup func(string) (string, bool)) (Config, error) {
	var missing []string
	values := make(map[string]string, len(requiredKeys))

	for _, key := range requiredKeys {
		value, ok := lookup(key)
		value = strings.TrimSpace(value)
		if !ok || value == "" {
			missing = append(missing, key)
			continue
		}
		values[key] = value
	}

	if len(missing) > 0 {
		return Config{}, MissingKeysError{Keys: missing}
	}

	allowedHandles := splitCSV(values[EnvAllowedIMessageHandles])
	if len(allowedHandles) == 0 {
		return Config{}, MissingKeysError{Keys: []string{EnvAllowedIMessageHandles}}
	}

	return Config{
		Timezone:                  values[EnvTimezone],
		PublicBaseURL:             values[EnvPublicBaseURL],
		InternalBaseURL:           values[EnvInternalBaseURL],
		HermesSharedSecret:        values[EnvHermesSharedSecret],
		AllowedIMessageHandles:    allowedHandles,
		SystemICloudIDPlaceholder: values[EnvSystemICloudIDPlaceholder],
		PostgresDSN:               values[EnvPostgresDSN],
		MinIOEndpoint:             values[EnvMinIOEndpoint],
		MinIOAccessKey:            values[EnvMinIOAccessKey],
		MinIOSecretKey:            values[EnvMinIOSecretKey],
		MinIOBucket:               values[EnvMinIOBucket],
		TokenSecret:               values[EnvTokenSecret],
		TailscaleHostname:         values[EnvTailscaleHostname],
		HTTPAddr:                  httpAddr(values),
	}, nil
}

func httpAddr(values map[string]string) string {
	if addr := strings.TrimSpace(values[EnvHTTPAddr]); addr != "" {
		return addr
	}
	return defaultHTTPAddr
}

func (c Config) Validate() error {
	values := map[string]string{
		EnvTimezone:                  c.Timezone,
		EnvPublicBaseURL:             c.PublicBaseURL,
		EnvInternalBaseURL:           c.InternalBaseURL,
		EnvHermesSharedSecret:        c.HermesSharedSecret,
		EnvAllowedIMessageHandles:    strings.Join(c.AllowedIMessageHandles, ","),
		EnvSystemICloudIDPlaceholder: c.SystemICloudIDPlaceholder,
		EnvPostgresDSN:               c.PostgresDSN,
		EnvMinIOEndpoint:             c.MinIOEndpoint,
		EnvMinIOAccessKey:            c.MinIOAccessKey,
		EnvMinIOSecretKey:            c.MinIOSecretKey,
		EnvMinIOBucket:               c.MinIOBucket,
		EnvTokenSecret:               c.TokenSecret,
		EnvTailscaleHostname:         c.TailscaleHostname,
	}

	var missing []string
	for _, key := range requiredKeys {
		if strings.TrimSpace(values[key]) == "" {
			missing = append(missing, key)
		}
	}

	if len(missing) > 0 {
		return MissingKeysError{Keys: missing}
	}

	if strings.TrimSpace(c.HTTPAddr) == "" {
		return errors.New("HTTPAddr is required")
	}

	return nil
}

func (c Config) SafeSummary() map[string]string {
	return map[string]string{
		EnvTimezone:                  c.Timezone,
		EnvPublicBaseURL:             c.PublicBaseURL,
		EnvInternalBaseURL:           c.InternalBaseURL,
		EnvHermesSharedSecret:        redactedValue(c.HermesSharedSecret),
		EnvAllowedIMessageHandles:    fmt.Sprintf("%d configured", len(c.AllowedIMessageHandles)),
		EnvSystemICloudIDPlaceholder: redactedValue(c.SystemICloudIDPlaceholder),
		EnvPostgresDSN:               redactedValue(c.PostgresDSN),
		EnvMinIOEndpoint:             c.MinIOEndpoint,
		EnvMinIOAccessKey:            redactedValue(c.MinIOAccessKey),
		EnvMinIOSecretKey:            redactedValue(c.MinIOSecretKey),
		EnvMinIOBucket:               c.MinIOBucket,
		EnvTokenSecret:               redactedValue(c.TokenSecret),
		EnvTailscaleHostname:         c.TailscaleHostname,
	}
}

func RequiredKeys() []string {
	keys := append([]string(nil), requiredKeys...)
	return keys
}

func SecretKeys() []string {
	keys := make([]string, 0, len(secretKeys))
	for key := range secretKeys {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item != "" {
			items = append(items, item)
		}
	}
	return items
}

func redactedValue(value string) string {
	if value == "" {
		return ""
	}
	return "[REDACTED]"
}
