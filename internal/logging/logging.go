package logging

import (
	"context"
	"log/slog"
	"os"
	"strings"
)

const redacted = "[REDACTED]"

var defaultLogger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{ReplaceAttr: replaceSecretAttr}))

func Default() *slog.Logger {
	return defaultLogger
}

func Attr(key string, value any) slog.Attr {
	return slog.Any(key, Redact(key, value))
}

func Redact(key string, value any) any {
	if value == nil {
		return nil
	}
	if sensitiveKey(key) {
		return redacted
	}
	text, ok := value.(string)
	if !ok {
		return value
	}
	if text == "" {
		return text
	}
	return redactString(text)
}

func replaceSecretAttr(_ []string, attr slog.Attr) slog.Attr {
	if attr.Value.Kind() == slog.KindGroup {
		return attr
	}
	return Attr(attr.Key, attr.Value.Any())
}

func sensitiveKey(key string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(key, "-", "_"))
	for _, marker := range []string{"secret", "token", "password", "passwd", "credential", "authorization", "cookie", "dsn", "api_key", "access_key", "sender", "handle"} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

func redactString(value string) string {
	lower := strings.ToLower(value)
	if strings.Contains(lower, "bearer ") || strings.Contains(lower, "basic ") {
		return redacted
	}
	for _, marker := range []string{"token=", "secret=", "password=", "passwd=", "authorization=", "access_key="} {
		if strings.Contains(lower, marker) {
			return redacted
		}
	}
	return value
}

func Info(ctx context.Context, msg string, attrs ...slog.Attr) {
	Default().LogAttrs(ctx, slog.LevelInfo, msg, attrs...)
}
