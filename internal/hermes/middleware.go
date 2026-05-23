package hermes

import (
	"crypto/subtle"
	"net/http"
	"strings"

	obs "github.com/AI-Joe/coo/internal/logging"
)

const (
	hermesSecretHeader = "X-Hermes-Secret"
	senderHeader       = "X-IMessage-Sender"
)

func AuthMiddleware(sharedSecret string) func(http.Handler) http.Handler {
	secret := strings.TrimSpace(sharedSecret)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			provided := strings.TrimSpace(r.Header.Get(hermesSecretHeader))
			if secret == "" || provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(secret)) != 1 {
				obs.Info(r.Context(), "hermes_auth", obs.Attr("authenticated", false))
				http.Error(w, "hermes authentication failed", http.StatusUnauthorized)
				return
			}

			obs.Info(r.Context(), "hermes_auth", obs.Attr("authenticated", true))
			next.ServeHTTP(w, r)
		})
	}
}

func AllowlistMiddleware(allowedHandles []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedHandles))
	for _, handle := range allowedHandles {
		if normalized := normalizeHandle(handle); normalized != "" {
			allowed[normalized] = struct{}{}
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sender := r.Header.Get(senderHeader)
			_, ok := allowed[normalizeHandle(sender)]
			if !ok {
				obs.Info(r.Context(), "hermes_sender", obs.Attr("sender", sender), obs.Attr("allowed", false))
				http.Error(w, "sender not allowed", http.StatusForbidden)
				return
			}

			obs.Info(r.Context(), "hermes_sender", obs.Attr("sender", sender), obs.Attr("allowed", true))
			next.ServeHTTP(w, r)
		})
	}
}

func Chain(handler http.Handler, middleware ...func(http.Handler) http.Handler) http.Handler {
	for i := len(middleware) - 1; i >= 0; i-- {
		handler = middleware[i](handler)
	}
	return handler
}

func normalizeHandle(handle string) string {
	return strings.ToLower(strings.TrimSpace(handle))
}
