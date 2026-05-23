package feedback

import (
	"net/http"
	"strings"

	obs "github.com/AI-Joe/coo/internal/logging"
)

const senderHeader = "X-IMessage-Sender"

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
				obs.Info(r.Context(), "imessage_feedback", obs.Attr("sender", sender), obs.Attr("allowed", false))
				http.Error(w, "sender not allowed", http.StatusForbidden)
				return
			}

			obs.Info(r.Context(), "imessage_feedback", obs.Attr("sender", sender), obs.Attr("allowed", true))
			next.ServeHTTP(w, r)
		})
	}
}

func normalizeHandle(handle string) string {
	return strings.ToLower(strings.TrimSpace(handle))
}
