package hermes

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/AI-Joe/coo/internal/config"
	obs "github.com/AI-Joe/coo/internal/logging"
)

const maxHermesRequestSize = 1 << 20

type Handler struct {
	client Client
}

func NewHandler(client Client) *Handler {
	return &Handler{client: client}
}

func NewMux(client Client, sharedSecret string, allowedHandles []string) http.Handler {
	h := NewHandler(client)
	mux := http.NewServeMux()
	mux.HandleFunc("/messages", h.HandleSendMessage)
	mux.HandleFunc("/upload-links", h.HandleCreateUploadLink)
	mux.HandleFunc("/commands", h.HandleSubmitCommand)
	mux.HandleFunc("/help", h.HandleGetHelp)
	return obs.Chain(
		mux,
		obs.RequestLogger(obs.Default()),
		obs.NewRateLimiter(60, time.Minute).Middleware(),
		obs.LimitRequestBody(maxHermesRequestSize),
		AuthMiddleware(sharedSecret),
		AllowlistMiddleware(allowedHandles),
	)
}

func NewMuxFromConfig(client Client, cfg config.Config) http.Handler {
	return NewMux(client, cfg.HermesSharedSecret, cfg.AllowedIMessageHandles)
}

func (h *Handler) HandleSendMessage(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if h.client == nil {
		http.Error(w, "hermes client unavailable", http.StatusServiceUnavailable)
		return
	}

	var message Message
	if err := decodeJSON(r, &message); err != nil {
		http.Error(w, "invalid message request", http.StatusBadRequest)
		return
	}
	message.Recipient = strings.TrimSpace(message.Recipient)
	message.Body = strings.TrimSpace(message.Body)
	if message.Recipient == "" || message.Body == "" {
		http.Error(w, "recipient and body are required", http.StatusBadRequest)
		return
	}
	if err := h.client.SendMessage(r.Context(), message); err != nil {
		http.Error(w, "send message", http.StatusBadGateway)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
}

func (h *Handler) HandleCreateUploadLink(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if h.client == nil {
		http.Error(w, "hermes client unavailable", http.StatusServiceUnavailable)
		return
	}

	sender := requestSender(r)
	link, err := h.client.CreateUploadLink(r.Context(), sender)
	if err != nil {
		http.Error(w, "create upload link", http.StatusBadGateway)
		return
	}
	if strings.TrimSpace(link.URL) == "" {
		http.Error(w, "empty upload link", http.StatusBadGateway)
		return
	}

	writeJSON(w, http.StatusCreated, link)
}

func (h *Handler) HandleSubmitCommand(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if h.client == nil {
		http.Error(w, "hermes client unavailable", http.StatusServiceUnavailable)
		return
	}

	var request struct {
		Command string `json:"command"`
	}
	if err := decodeJSON(r, &request); err != nil {
		http.Error(w, "invalid command request", http.StatusBadRequest)
		return
	}
	command := strings.TrimSpace(request.Command)
	if command == "" {
		http.Error(w, "command is required", http.StatusBadRequest)
		return
	}
	response, err := h.client.SubmitCommand(r.Context(), requestSender(r), command)
	if err != nil {
		http.Error(w, "submit command", http.StatusBadGateway)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"response": response})
}

func (h *Handler) HandleGetHelp(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	if h.client == nil {
		http.Error(w, "hermes client unavailable", http.StatusServiceUnavailable)
		return
	}

	response, err := h.client.GetHelp(r.Context(), requestSender(r))
	if err != nil {
		http.Error(w, "get help", http.StatusBadGateway)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"response": response})
}

func requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return true
	}
	w.Header().Set("Allow", method)
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	return false
}

func requestSender(r *http.Request) string {
	return normalizeHandle(r.Header.Get(senderHeader))
}

func decodeJSON(r *http.Request, value any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return errors.New("request body must contain one JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
